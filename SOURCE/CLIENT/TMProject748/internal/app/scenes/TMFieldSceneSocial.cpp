#include "pch.h"
#include "../../application/BoundedText.h"
#include "TMFieldScene.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "WYD748Assets.h"
#include "HumanVisualPolicy.h"
#include <WinInet.h>
#include <mutex>
#include <optional>
#include <vector>
#include "GuildMarkDownload.h"
#include "TMHuman.h"
#include "TMObjectContainer.h"

namespace
{
// A download only fetches bytes on its own thread. The texture is created by
// PumpGuildMarkDownloads on the render thread, and a request never points at a
// TMHuman, which may be destroyed while the download is in flight.
struct GuildMarkRequest
{
	int markIndex;
	int guildKey;
	char url[192];
	char data[640];
	DWORD size;
};

// C-12: the completion queue is process-lifetime, so a download thread that
// finishes during shutdown never touches a destroyed mutex or vector.
using GuildMarkQueue = guild_mark_download::CompletionQueue<GuildMarkRequest>;
// Identity of the latest queued or active request and the last failure,
// so a missing mark is retried after guild_mark_download::RetryMs.
guild_mark_download::PendingSlots<GuildMarkRequest, 64> g_guildMarkRequests;
GuildMarkRequest* g_guildMarkPending[64]{};
std::optional<unsigned int> g_guildMarkFailedAt[64];
std::optional<unsigned int> g_guildMarkUsedAt[64];
constexpr unsigned int GuildMarkIdleMs = 1000;

DWORD WINAPI DownloadGuildMark(void* pArg)
{
	auto request = static_cast<GuildMarkRequest*>(pArg);
	HINTERNET session = InternetOpenA("WYD", INTERNET_OPEN_TYPE_PRECONFIG, nullptr, nullptr, 0);
	if (session)
	{
		DWORD timeout = guild_mark_download::TimeoutMs;
		const bool configured =
			InternetSetOptionA(session, INTERNET_OPTION_CONNECT_TIMEOUT, &timeout, sizeof(timeout)) &&
			InternetSetOptionA(session, INTERNET_OPTION_RECEIVE_TIMEOUT, &timeout, sizeof(timeout)) &&
			InternetSetOptionA(session, INTERNET_OPTION_SEND_TIMEOUT, &timeout, sizeof(timeout));
		HINTERNET file = configured ? InternetOpenUrlA(session, request->url, nullptr, 0,
			INTERNET_FLAG_RELOAD | INTERNET_FLAG_NO_CACHE_WRITE | INTERNET_FLAG_SECURE |
			INTERNET_FLAG_NO_AUTO_REDIRECT | INTERNET_FLAG_NO_UI | INTERNET_FLAG_NO_COOKIES, 0) : nullptr;
		if (file)
		{
			DWORD status = 0;
			DWORD statusSize = sizeof(status);
			if (HttpQueryInfoA(file, HTTP_QUERY_STATUS_CODE | HTTP_QUERY_FLAG_NUMBER,
				&status, &statusSize, nullptr) && status == HTTP_STATUS_OK)
			{
				request->size = static_cast<DWORD>(guild_mark_download::ReadBitmap(
					request->data, sizeof(request->data), [file](char* output, std::size_t capacity) {
						DWORD received = 0;
						return InternetReadFile(file, output, static_cast<DWORD>(capacity), &received)
							? static_cast<int>(received) : -1;
					}));
			}
			InternetCloseHandle(file);
		}
		InternetCloseHandle(session);
	}
	GuildMarkQueue::Shared().Push(request);
	return 0;
}

void RequestGuildMark(int markIndex, int guildKey, const char* fileName)
{
	auto request = std::make_unique<GuildMarkRequest>();
	request->markIndex = markIndex;
	request->guildKey = guildKey;
	sprintf_s(request->url, "%s%s", guild_mark_download::Address, fileName);
	g_guildMarkPending[markIndex] = request.get();
	g_guildMarkRequests.Replace(markIndex, std::move(request));
}

void StartGuildMarkDownloads()
{
	while (auto request = g_guildMarkRequests.Take())
	{
		auto* job = request.release();
		HANDLE thread = CreateThread(nullptr, 0, DownloadGuildMark, job, 0, nullptr);
		if (thread)
			CloseHandle(thread);
		else
			GuildMarkQueue::Shared().Push(job);
	}
}
}

void TMFieldScene::PumpGuildMarkDownloads()
{
	const std::vector<GuildMarkRequest*> done = GuildMarkQueue::Shared().Drain();
	for (auto request : done)
	{
		g_guildMarkRequests.Complete();
		const int index = request->markIndex;
		const bool current = g_guildMarkPending[index] == request;
		if (current)
			g_guildMarkPending[index] = nullptr;
		auto& slot = g_pTextureManager->m_stGuildMark[index];
		if (current && slot.nGuild == request->guildKey && !slot.HasImage())
		{
			if (request->size != 0 && Guildmark_IsCorrectBMP(request->data) &&
				g_pTextureManager->LoadGuildTexture(index, request->data) == 1)
			{
				g_guildMarkFailedAt[index].reset();
				++m_nGuildMarkCount;
			}
			else
				g_guildMarkFailedAt[index] = timeGetTime();
		}
		delete request;
	}
	StartGuildMarkDownloads();
}

void TMFieldScene::SetVisibleParty()
{
	if (!m_pPartyPanel)
		return;

	const int visible = m_pPartyPanel->m_bVisible == 0;
	if (visible)
		PositionCompatPartyPanel();
	m_pPartyPanel->SetVisible(visible);
	if (m_pPartyBtn)
		m_pPartyBtn->SetSelected(visible == 0);
}

void TMFieldScene::SetVisibleServerWar()
{
	if (!m_pControlContainer || !m_pInputGoldPanel)
		return;

	const unsigned int textControlID = TMT_INPUT_GOLD;
	const unsigned int editControlID = TME_INPUT_GOLD;
	auto pText = static_cast<SText*>(m_pControlContainer->FindControl(textControlID));
	auto pEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(editControlID));
	if (!pText || !pEdit)
		return;

	m_nCoinMsgType = kDeclareServerWarPromptMode;
	pText->SetText(g_pMessageStringTable[374], 0);
	pEdit->SetText((char*)"");
	m_pControlContainer->SetFocusedControl(pEdit);
	m_pInputGoldPanel->SetVisible(1);
}

void TMFieldScene::SetVisibleRefuseServerWar()
{
	if (!m_pControlContainer || !m_pInputGoldPanel)
		return;

	const unsigned int textControlID = TMT_INPUT_GOLD;
	const unsigned int editControlID = TME_INPUT_GOLD;
	auto pText = static_cast<SText*>(m_pControlContainer->FindControl(textControlID));
	auto pEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(editControlID));
	if (!pText || !pEdit)
		return;

	m_nCoinMsgType = kRefuseServerWarPromptMode;
	pText->SetText(g_pMessageStringTable[375], 0);
	pEdit->SetText((char*)"");
	m_pControlContainer->SetFocusedControl(pEdit);
	m_pInputGoldPanel->SetVisible(1);
}

void TMFieldScene::VisibleInputGuildName()
{
	auto pInputGoldPanel = (SControl*)m_pInputGoldPanel;
	auto pText = (SText*)m_pControlContainer->FindControl(65888);
	auto pEdit = (SEditableText*)m_pControlContainer->FindControl(65889);
	if (pText && pEdit)
	{
		m_nCoinMsgType = 8;
		pText->SetText(g_pMessageStringTable[363], 0);
		pEdit->m_nMaxStringLen = sizeof(m_szGuildPromptTarget) - 1;
		pEdit->SetText((char*)"");
		m_pControlContainer->SetFocusedControl(pEdit);
		pInputGoldPanel->SetVisible(1);

		auto pInputBG2 = (SPanel*)m_pControlContainer->FindControl(574);
		if (pInputBG2)
			pInputBG2->SetVisible(1);

	}
}

int TMFieldScene::OnPacketREQParty(MSG_REQParty* pStd)
{
	auto pPartyList = m_pPartyList;
	if (!pStd || !pPartyList || !m_pMyHuman)
		return 0;

	pStd->Leader.Name[15] = 0;

	auto pPartyItem = new SListBoxPartyItem(pStd->Leader.Name,
		0xFFFFFFFF,
		0.0f,
		0.0f,
		104.0f,
		20.0f,
		pStd->Leader.ID,
		pStd->Leader.Class,
		pStd->Leader.Level,
		pStd->Leader.Hp,
		// PARTY retains the native member name MaxHp.
		pStd->Leader.MaxHp);

	if (!pStd->Leader.PartyIndex)
		pPartyItem->m_nState = 1;
	if (pPartyList->m_nNumItem > 0)
		pPartyList->Empty();

	pPartyList->AddItem(pPartyItem);

	if (m_pPartyPanel && !m_pPartyPanel->IsVisible())
		SetVisibleParty();

	auto pNode = (TMHuman*)g_pObjectManager->GetHumanByID(pStd->Leader.ID);
	if (pNode)
		pNode->SetInMiniMap(0xAAFFFF00);
	auto pChatList = m_pChatList;

	char szMsg[128]{};
	_snprintf_s(szMsg, _TRUNCATE, g_pMessageStringTable[62], pStd->Leader.Name);

	if (pChatList)
		pChatList->AddItem(new SListBoxItem(szMsg, 0xFFCCAAFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

	if (!m_bAutoParty)
	{
		_snprintf_s(szMsg, _TRUNCATE, g_pMessageStringTable[63], pStd->Leader.Name);

		if (pChatList)
			pChatList->AddItem(new SListBoxItem(szMsg, 0xFFCCAAFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

	}
	else
	{
		MSG_CNFParty2 stCnfParty{};

		stCnfParty.Header.ID = m_pMyHuman->m_dwID;
		stCnfParty.Header.Type = MSG_CNFParty2_Opcode;
		stCnfParty.LeaderID = pStd->Leader.ID;
		bounded_text::Copy(stCnfParty.LeaderName, pStd->Leader.Name, sizeof(pStd->Leader.Name));

		if (pNode)
			pNode->m_bParty = 1;

		SendPacket({reinterpret_cast<MSG_STANDARD*>(&stCnfParty)->Type, reinterpret_cast<char*>(&stCnfParty), sizeof(stCnfParty)});
	}

	m_dwChatTime = g_pTimerManager->GetServerTime();

	GetSoundAndPlay(33, 0, 0);

	return 1;
}

int TMFieldScene::OnPacketAddParty(MSG_AddParty* pStd)
{
	auto pPartyList = m_pPartyList;
	if (!pStd || !pPartyList)
		return 0;

	pStd->Party.Name[15] = 0;
	for (int i = 0; i < pPartyList->m_nNumItem; ++i)
	{
		auto pPartyItem = (SListBoxPartyItem*)pPartyList->m_pItemList[i];
		if (pPartyItem->m_dwCharID == pStd->Party.ID)
		{
			m_pPartyList->DeleteItem(pPartyItem);
			break;
		}
	}

	unsigned int dwColor = 0xFFFFFFFF;
	if (!pStd->Party.PartyIndex)
		dwColor = 0xFFAAAAFF;

	auto pPartyItem = new SListBoxPartyItem(pStd->Party.Name,
		dwColor,
		0.0f,
		0.0f,
		114.0f,
		20.0f,
		pStd->Party.ID,
		pStd->Party.Class,
		pStd->Party.Level,
		pStd->Party.Hp,
		// PARTY retains the native member name MaxHp.
		pStd->Party.MaxHp);

	if (!pStd->Party.PartyIndex)
		pPartyItem->m_nState = 2;

	pPartyList->AddItem(pPartyItem);

	auto pNode = (TMHuman*)g_pObjectManager->GetHumanByID(pStd->Party.ID);
	if (pNode)
	{
		pNode->m_bParty = 1;
		pNode->SetInMiniMap(0xAAFFFF00);
	}
	// Roster refreshes can arrive repeatedly while the party remains active.
	// Preserve the visibility chosen by the player instead of reopening the
	// panel for every MSG_AddParty update.

	return 1;
}

int TMFieldScene::OnPacketRemoveParty(MSG_RemoveParty* pStd)
{
	if (!pStd || !m_pPartyList)
		return 0;

	auto pPartyList = m_pPartyList;

	if (!pStd->Parm)
	{
		m_pMyHuman->m_bParty = 0;

		for (int i = 0; i < pPartyList->m_nNumItem; ++i)
		{
			auto pNode = (TMHuman*)g_pObjectManager->GetHumanByID(static_cast<SListBoxPartyItem*>(pPartyList->m_pItemList[i])->m_dwCharID);
			if (pNode)
			{
				pNode->m_bParty = 0;
				if (pNode)
				{
					if (_locationCheck(pNode->m_vecFromPos, 8, 15) || _locationCheck(pNode->m_vecFromPos, 8, 16) ||
						_locationCheck(pNode->m_vecFromPos, 9, 15) || _locationCheck(pNode->m_vecFromPos, 9, 16))
					{
						if (pNode->m_cMantua == 1)
							pNode->SetInMiniMap(0xAA0000FF);
						if (pNode->m_cMantua == 2)
							pNode->SetInMiniMap(0xAAFF0000);
					}
					else if (pNode->m_pInMiniMap)
						SAFE_DELETE(pNode->m_pInMiniMap);
				}
			}
		}

		pPartyList->Empty();
	}
	else
	{
		for (int inItemIndex = 0; inItemIndex < pPartyList->m_nNumItem; ++inItemIndex)
		{
			auto pPartyItem = (SListBoxPartyItem*)pPartyList->m_pItemList[inItemIndex];
			if (pPartyItem->m_dwCharID == pStd->Parm)
			{
				auto pNode = (TMHuman*)g_pObjectManager->GetHumanByID(pPartyItem->m_dwCharID);
				if (pNode)
				{
					pNode->m_bParty = 0;
					if (_locationCheck(pNode->m_vecFromPos, 8, 15) || _locationCheck(pNode->m_vecFromPos, 8, 16) ||
						_locationCheck(pNode->m_vecFromPos, 9, 15) || _locationCheck(pNode->m_vecFromPos, 9, 16))
					{
						if (pNode->m_cMantua == 1)
							pNode->SetInMiniMap(0xAA0000FF);
						if (pNode->m_cMantua == 2)
							pNode->SetInMiniMap(0xAAFF0000);
					}
					else if (pNode->m_pInMiniMap)
						SAFE_DELETE(pNode->m_pInMiniMap);
				}

				pPartyList->DeleteItem(inItemIndex);
				break;
			}
		}
	}

	if (pPartyList->m_nNumItem == 1)
	{
		pPartyList->Empty();
		m_pMyHuman->m_bParty = 0;
	}

	return 1;
}

int TMFieldScene::OnPacketReqChallange(MSG_STANDARD* pStd)
{
	if (pStd == nullptr || m_pMessageBox == nullptr)
		return 0;

	// The response contains only a header. Bind the dialog to the queued NPC.
	const auto npcID = m_pendingChallengeNPC;
	m_pendingChallengeNPC = 0;
	if (!m_pMessageBox->IsVisible() && IsNpcInInteractionRange(npcID))
	{
		m_pMessageBox->SetMessage(g_pMessageStringTable[407], 60, 0);
		m_pMessageBox->m_npcTarget = npcID;
		m_pMessageBox->SetVisible(1);
	}

	return 1;
}

int TMFieldScene::OnPacketGuildDisable(MSG_STANDARDPARM* pStd)
{
	if (!pStd || (pStd->Parm != 0 && pStd->Parm != 1))
		return 0;
	m_cGuildOnOff = pStd->Parm == 0;
	if (m_pBtnGuildOnOff)
		m_pBtnGuildOnOff->SetSelected(pStd->Parm == 1 ? 1 : 0);

	return 1;
}

int TMFieldScene::Guildmark_Create(stGuildMarkInfo* pMark)
{
	if (!pMark || !pMark->pGuildMark || pMark->nGuild < 0)
		return 0;

	const int guildKey = pMark->nGuild + (pMark->nGuildChannel << 16);
	const unsigned int now = timeGetTime();
	auto& slots = g_pTextureManager->m_stGuildMark;
	int nMarkIndex = pMark->pGuildMark->m_GCPanel.nMarkIndex;
	if (!guild_mark_label::Shows(slots, nMarkIndex, pMark->nGuild, pMark->nGuildChannel))
		nMarkIndex = Guildmark_Find_ArrayIndex(guildKey);
	if (nMarkIndex == -1)
	{
		nMarkIndex = Guildmark_Find_EmptyArrayIndex();
		if (nMarkIndex == -1)
			nMarkIndex = Guildmark_DeleteIdleGuildmark(now);
		if (nMarkIndex == -1)
		{
			pMark->pGuildMark->m_GCPanel.nMarkIndex = -1;
			return 0;
		}
		slots[nMarkIndex].nGuild = guildKey;
		g_guildMarkPending[nMarkIndex] = nullptr;
		g_guildMarkFailedAt[nMarkIndex].reset();
	}

	g_guildMarkUsedAt[nMarkIndex] = now;
	pMark->nMarkIndex = nMarkIndex;
	Guildmark_Link(pMark->pGuildMark, nMarkIndex, pMark->sGuildIndex);
	const auto failedAt = g_guildMarkFailedAt[nMarkIndex];
	if (!slots[nMarkIndex].HasImage() && !g_guildMarkPending[nMarkIndex] &&
		(!failedAt || now - *failedAt >= guild_mark_download::RetryMs))
	{
		Guildmark_MakeFileName(pMark->strMarkFileName, pMark->nGuild, 0, pMark->nGuildChannel);
		RequestGuildMark(nMarkIndex, guildKey, pMark->strMarkFileName);
	}
	return 1;
}

void TMFieldScene::RefreshGuildMarkLabel(stGuildMarkInfo& mark, bool visible)
{
	if (!mark.pGuildMark)
		return;

	const bool bound = visible && !mark.bHideGuildmark && Guildmark_Create(&mark);
	mark.pGuildMark->SetVisible(bound &&
		g_pTextureManager->m_stGuildMark[mark.pGuildMark->m_GCPanel.nMarkIndex].HasImage());
}

void TMFieldScene::Guildmark_MakeFileName(char* szStr, int nGuild, int nChief, int nChannel)
{
	if (szStr)
		sprintf(szStr, "%c%02d%02d%04d.bmp", 'b', g_pObjectManager->m_nServerGroupIndex, nChannel, nGuild);
}

int TMFieldScene::Guildmark_Find_ArrayIndex(int nGuild)
{
	for (int i = 0; i < 64; ++i)
	{
		if (g_pTextureManager->m_stGuildMark[i].nGuild == nGuild)
			return i;
	}

	return -1;
}

int TMFieldScene::Guildmark_Find_EmptyArrayIndex()
{
	for (int i = 0; i < 64; ++i)
	{
		if (g_pTextureManager->m_stGuildMark[i].nGuild == -1)
			return i;
	}

	return -1;
}

int TMFieldScene::Guildmark_DeleteIdleGuildmark(unsigned int now)
{
	int oldestIndex = -1;
	unsigned int oldestAge = 0;
	for (int i = 0; i < 64; ++i)
	{
		const auto& slot = g_pTextureManager->m_stGuildMark[i];
		if (!slot.nGuild)
			continue;

		const auto usedAt = g_guildMarkUsedAt[i];
		const unsigned int demandAge = usedAt ? now - *usedAt : UINT_MAX;
		const unsigned int drawAge = slot.dwLastRenderTime ? now - slot.dwLastRenderTime : UINT_MAX;
		const unsigned int age = (std::min)(demandAge, drawAge);
		// Keep slots needed by recent labels, including marks still downloading.
		if (age < GuildMarkIdleMs || age <= oldestAge)
			continue;
		oldestIndex = i;
		oldestAge = age;
	}

	if (oldestIndex != -1)
	{
		auto& slot = g_pTextureManager->m_stGuildMark[oldestIndex];
		if (slot.HasImage())
			--m_nGuildMarkCount;
		g_pTextureManager->ReleaseGuildTexture(oldestIndex);
		slot.nGuild = -1;
		slot.dwLastRenderTime = 0;
	}
	return oldestIndex;
}

int TMFieldScene::Guildmark_IsCorrectBMP(char* szMarkBuffer)
{
	if (!szMarkBuffer)
		return 0;

	BITMAPFILEHEADER header;
	memcpy(&header, szMarkBuffer, sizeof(BITMAPFILEHEADER));

	if (header.bfType != 19778)
		return 0;
	if (header.bfSize != 630 && header.bfSize != 632)
		return 0;
	// The native mark has a 54-byte header; a larger offset would copy past
	// the info header from a downloaded (untrusted) buffer.
	if (header.bfOffBits != sizeof(BITMAPFILEHEADER) + sizeof(BITMAPINFOHEADER))
		return 0;

	BITMAPINFOHEADER info;
	memcpy(&info, &szMarkBuffer[sizeof(BITMAPFILEHEADER)], sizeof(info));
	if (info.biWidth == 16 && info.biHeight == 12)
		return info.biBitCount == 24 && info.biCompression == BI_RGB;

	return 0;
}

void TMFieldScene::Guildmark_Link(SPanel* pPanel, int nMarkIndex, int nGuildIndex)
{
	if (pPanel)
	{
		pPanel->m_GCPanel.nMarkIndex = nMarkIndex;
		if (nGuildIndex == 509 || nGuildIndex == 9)
			pPanel->m_GCPanel.nMarkLayout = 1;
		else if ((nGuildIndex < 526 || nGuildIndex > 531) && (nGuildIndex < 3 || nGuildIndex > 8))
			pPanel->m_GCPanel.nMarkLayout = 3;
		else
			pPanel->m_GCPanel.nMarkLayout = 2;
	}
}
