#include "pch.h"
#include "../../application/ActionMessage.h"
#include "../../application/BoundedText.h"
#include "TMFieldScene.h"
#include "../../ui/ResourceBarProjection.h"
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
	DWORD size{};
	DWORD status{};
};

// C-12: the completion queue is process-lifetime, so a download thread that
// finishes during shutdown never touches a destroyed mutex or vector.
using GuildMarkQueue = guild_mark_download::CompletionQueue<GuildMarkRequest>;
// Identity of the latest queued or active request and last completion,
// so a visible mark is rechecked after guild_mark_download::RetryMs.
guild_mark_download::PendingSlots<GuildMarkRequest, 64> g_guildMarkRequests;
GuildMarkRequest* g_guildMarkPending[64]{};
std::optional<unsigned int> g_guildMarkCheckedAt[64];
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
				&status, &statusSize, nullptr))
				request->status = status;
			if (request->status == HTTP_STATUS_OK)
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
		if (current && slot.nGuild == request->guildKey)
		{
			g_guildMarkCheckedAt[index] = timeGetTime();
			const auto action = guild_mark_download::Decide(request->status, request->data,
				request->size, slot.bitmap.data());
			if (action != guild_mark_download::Refresh::Keep)
				g_pTextureManager->ReleaseGuildTexture(index);
			if (action == guild_mark_download::Refresh::Replace)
				g_pTextureManager->LoadGuildTexture(index, request->data);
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
	GetSoundAndPlay(51, 0, 0);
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

void TMFieldScene::VisibleInputGuildName(const TMHuman& target)
{
	if (!m_pControlContainer || !m_pInputGoldPanel)
		return;

	auto pText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_INPUT_GOLD));
	auto pEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(TME_INPUT_GOLD));
	if (!pText || !pEdit)
		return;

	// B_IG_OK mode 8 resolves this identity again before it sends.
	m_dwGuildPromptTargetID = target.m_dwID;
	strncpy_s(m_szGuildPromptTarget, target.m_szName, _TRUNCATE);
	m_nCoinMsgType = 8;
	pText->SetText(g_pMessageStringTable[363], 0);
	pEdit->m_nMaxStringLen = sizeof(m_szGuildPromptTarget) - 1;
	pEdit->SetText((char*)"");
	m_pControlContainer->SetFocusedControl(pEdit);
	m_pInputGoldPanel->SetVisible(1);

	if (auto background = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_INPUT_BG2)))
		background->SetVisible(1);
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

	// Invitations remain provisional until AddParty updates the roster.
    pPartyItem->m_nState = 1;
	if (pPartyList->m_nNumItem > 0)
		pPartyList->Empty();

	pPartyList->AddItem(pPartyItem);

	if (m_pPartyPanel && !m_pPartyPanel->IsVisible())
		SetVisibleParty();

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

		SendPacket({reinterpret_cast<MSG_STANDARD*>(&stCnfParty)->Type, reinterpret_cast<char*>(&stCnfParty), sizeof(stCnfParty)});
	}

	g_pTimerManager->GetServerTime();

	GetSoundAndPlay(33, 0, 0);

	return 1;
}

void TMFieldScene::ProjectPartyMember(unsigned id, TMHuman* actor, PartyUpdate update)
{
	if (!m_pPartyList || !id || (actor && actor->m_dwID != id))
		return;

	for (int i = 0; i < m_pPartyList->m_nNumItem; ++i)
	{
		auto* row = static_cast<SListBoxPartyItem*>(m_pPartyList->m_pItemList[i]);
		if (!row || row->m_dwCharID != id || row->m_nState == 1)
			continue;

		const bool self = actor && actor == m_pMyHuman;
		const bool retiring = actor && !self && (actor->m_cDeleted || actor->m_sDelayDel || actor->m_dwDelayDel ||
			actor->m_nWillDie == 0 || actor->m_nWillDie == 2);
		const bool present = actor && !retiring && update != PartyUpdate::Departure;
		const bool leader = row->m_nState == 2 || row->m_nState == 4;
		row->m_nState = present ? (leader ? 2 : 0) : (leader ? 4 : 3);
		const unsigned color = !present ? 0xFF777777 : leader ? 0xFFAAAAFF : 0xFFFFFFFF;
		if (row->m_GCText.dwColor != color)
		{
			row->m_GCText.dwColor = color;
			if (row->m_GCText.pFont)
				row->m_GCText.pFont->SetText(row->m_GCText.strString, color, 0);
		}
		if (!actor)
			return;

		actor->m_bParty = present;
		const bool dead = update == PartyUpdate::Death || actor->m_cDie || actor->m_stScore.CurHP <= 0 ||
			(!self && (actor->m_nWillDie == 1 || actor->m_nWillDie == 4));
		auto* bar = row->m_pHpProgress;
		if (present && update != PartyUpdate::Roster)
			resource_ui::Project(bar, dead ? 0 : actor->m_stScore.CurHP, actor->m_stScore.MaxHP);
		if (!self)
		{
			if (present && !dead && bar && bar->GetCurrentProgress() > 0 && m_pMiniMapPanel)
			{
				actor->SetInMiniMap(0xAAFFFF00);
				if (actor->m_pInMiniMap)
					actor->m_pInMiniMap->SetVisible(1);
			}
			else
				SAFE_DELETE(actor->m_pInMiniMap);
		}
		return;
	}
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

	auto* actor = m_pMyHuman && m_pMyHuman->m_dwID == pStd->Party.ID ? m_pMyHuman :
		(g_pObjectManager ? g_pObjectManager->GetHumanByID(pStd->Party.ID) : nullptr);
	ProjectPartyMember(pStd->Party.ID, actor, PartyUpdate::Roster);
	// Roster refreshes can arrive repeatedly while the party remains active.
	// Preserve the visibility chosen by the player instead of reopening the
	// panel for every MSG_AddParty update.

	return 1;
}

int TMFieldScene::OnPacketRemoveParty(MSG_RemoveParty* pStd)
{
	if (!pStd || !m_pPartyList)
		return 0;

	const auto clearMember = [this](unsigned int memberID)
	{
		auto* member = m_pMyHuman;
		if (!member || member->m_dwID != memberID)
			member = g_pObjectManager ? g_pObjectManager->GetHumanByID(memberID) : nullptr;
		if (!member)
			return;

		member->m_bParty = 0;
		const auto& pos = member->m_vecFromPos;
		const bool castle = _locationCheck(pos, 8, 15) || _locationCheck(pos, 8, 16) ||
			_locationCheck(pos, 9, 15) || _locationCheck(pos, 9, 16);
		if (castle && member->m_cMantua == 1)
			member->SetInMiniMap(0xAA0000FF);
		else if (castle && member->m_cMantua == 2)
			member->SetInMiniMap(0xAAFF0000);
		else
			SAFE_DELETE(member->m_pInMiniMap);
	};

	auto* partyList = m_pPartyList;
	for (int index = 0; index < partyList->m_nNumItem; ++index)
	{
		auto* row = static_cast<SListBoxPartyItem*>(partyList->m_pItemList[index]);
		if (!row)
			continue;

		if (pStd->Parm == 0)
			clearMember(row->m_dwCharID);
		else if (row->m_dwCharID == pStd->Parm)
		{
			clearMember(row->m_dwCharID);
			partyList->DeleteItem(index);
			return 1;
		}
	}

	// The server sends zero to clear the roster. A targeted removal can leave
	// one member in a managed party or during reconnect.
	if (pStd->Parm == 0)
	{
		if (m_pMyHuman)
			m_pMyHuman->m_bParty = 0;
		partyList->Empty();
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
		m_pMessageBox->SetMessage(action_message::Text(g_pMessageStringTable, action_message::Key::CityBidHelp), 60, 0);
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
		g_guildMarkCheckedAt[nMarkIndex].reset();
	}

	g_guildMarkUsedAt[nMarkIndex] = now;
	pMark->nMarkIndex = nMarkIndex;
	Guildmark_Link(pMark->pGuildMark, nMarkIndex, pMark->sGuildIndex);
	if (guild_mark_download::Due(now, g_guildMarkCheckedAt[nMarkIndex], g_guildMarkPending[nMarkIndex] != nullptr))
	{
		sprintf_s(pMark->strMarkFileName, "b%02d%02d%04d.bmp",
			g_pObjectManager->m_nServerGroupIndex, pMark->nGuildChannel, pMark->nGuild);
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
		if (slot.nGuild < 0)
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
		g_pTextureManager->ReleaseGuildTexture(oldestIndex);
		slot.nGuild = -1;
		slot.dwLastRenderTime = 0;
		g_guildMarkPending[oldestIndex] = nullptr;
		g_guildMarkRequests.Replace(oldestIndex, nullptr);
		g_guildMarkCheckedAt[oldestIndex].reset();
		g_guildMarkUsedAt[oldestIndex].reset();
	}
	return oldestIndex;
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
