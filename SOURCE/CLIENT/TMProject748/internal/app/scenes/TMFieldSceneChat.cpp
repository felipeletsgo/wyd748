#include "pch.h"
#include "TMFieldScene.h"
#include "TMGlobal.h"
#include "ObjectManager.h"
#include "SControl.h"
#include "SControlContainer.h"
#include "TMUtil.h"
#include "../../application/IndexedPartyMessage.h"
#include "../../application/ChatListRows.h"
#include "../../wire/PlayerMobName.h"

void TMFieldScene::SetWhisper(char cOn)
{
	m_cWhisper = cOn;
	if (m_pChatWhisper)
	{
		m_pChatWhisper->m_bSelected = cOn != 0;
		m_pChatWhisper->Update();
	}
	if (m_pChatWhisper_C)
	{
		m_pChatWhisper_C->m_bSelected = cOn != 0;
		m_pChatWhisper_C->Update();
	}
}

void TMFieldScene::SetPartyChat(char cOn)
{
	m_cPartyChat = cOn;
	if (m_pChatParty)
	{
		m_pChatParty->m_bSelected = cOn != 0;
		m_pChatParty->Update();
	}
	if (m_pChatParty_C)
	{
		m_pChatParty_C->m_bSelected = cOn != 0;
		m_pChatParty_C->Update();
	}
}

void TMFieldScene::SetGuildChat(char cOn)
{
	m_cGuildChat = cOn;
	if (m_pChatGuild)
	{
		m_pChatGuild->m_bSelected = cOn != 0;
		m_pChatGuild->Update();
	}
	if (m_pChatGuild_C)
	{
		m_pChatGuild_C->m_bSelected = cOn != 0;
		m_pChatGuild_C->Update();
	}
}

void TMFieldScene::SetKingDomChat(char cOn)
{
	if (m_pKingDomGuild)
	{
		m_pKingDomGuild->m_bSelected = cOn != 0;
		m_pKingDomGuild->Update();
	}
}

int TMFieldScene::OnPacketMessageChat(MSG_MessageChat* pStd)
{
	// The 7.48 native handler (FUN_00481dd6) verifies both optional UI controls
	// before consuming party chat; FieldScene2 can legitimately leave them unbound.
	if (!pStd || !m_pChatList || !m_pPartyList || m_pPartyList->m_nNumItem <= 0)
		return 0;

	if (!g_pObjectManager->GetHumanByID(pStd->Header.ID))
	{
		auto pPartyList = m_pPartyList;
		for (int i = 0; i < pPartyList->m_nNumItem; ++i)
		{
			auto pPartyItem = (SListBoxPartyItem*)pPartyList->m_pItemList[i];
			if (pPartyItem->m_dwCharID == pStd->Header.ID)
			{
				pStd->String[sizeof(pStd->String) - 2] = 0;
				pStd->String[sizeof(pStd->String) - 1] = 0;

				auto pChatList = m_pChatList;

				char szMsg[128]{};
				snprintf(szMsg, sizeof(szMsg), "[%s]> %s", pPartyItem->GetText(), pStd->String);

				pChatList->AddItem(new SListBoxItem(szMsg, 0xFFAAFFAA, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

				m_dwChatTime = g_pTimerManager->GetServerTime();
				return 0;
			}
		}
	}

	return 0;
}

int TMFieldScene::OnPacketMessageChat_Index(MSG_MessageChat* pStd)
{
	// Keep the indexed form on the same native 7.48 lifecycle contract: packets
	// may arrive while the chat/party controls are absent during scene transitions.
	if (!pStd || !m_pChatList || !m_pPartyList)
		return 0;

	if (pStd->Header.Size != sizeof(MSG_MessageChat))
		return 0;

	char str[128]{};
	if (!party_message::Decode(pStd->String, sizeof(pStd->String), g_pMessageStringTable, str))
		return 0;

	if (m_pPartyList->m_nNumItem <= 0)
		return 0;

	if (!g_pObjectManager->GetHumanByID(pStd->Header.ID))
	{
		auto pPartyList = m_pPartyList;
		for (int i = 0; i < pPartyList->m_nNumItem; ++i)
		{
			auto pPartyItem = (SListBoxPartyItem*)pPartyList->m_pItemList[i];
			if (pPartyItem->m_dwCharID == pStd->Header.ID)
			{
				auto pChatList = m_pChatList;

				char szMsg[128]{};
				snprintf(szMsg, sizeof(szMsg), "[%s]> %s", pPartyItem->GetText(), str);

				pChatList->AddItem(new SListBoxItem(szMsg, 0xFFAAFFAA, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

				m_dwChatTime = g_pTimerManager->GetServerTime();
				return 0;
			}
		}
	}

	return 0;
}

int TMFieldScene::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)
{
	if (g_pObjectManager->GetHumanByID(pMsg->Header.ID))
		return 0;

	auto pChatList = m_pChatList;
	pMsg->MobName[15] = 0;
	pMsg->String[sizeof(pMsg->String) - 2] = 0;
	pMsg->String[sizeof(pMsg->String) - 1] = 0;

	int nIndex = 0;
	unsigned int dwColor = 0xFFFFFF00;
	bool bDrawText = true;

	char szMsg[128]{};
	if (pMsg->String[0] == '-' && pMsg->Color == kWhisperChannelColor)
	{
		if (m_pChatGuild && !m_pChatGuild->m_bSelected)
			bDrawText = false;

		dwColor = 0xFFAAFFFF;
		nIndex = 1;
		if (pMsg->String[1] == '-')
		{
			dwColor = 0xFF00FFFF;
			nIndex = 2;
		}

		sprintf(szMsg, "[%s]> %s", pMsg->MobName, &pMsg->String[nIndex]);
	}
	else if (pMsg->Color == 7)
	{
		dwColor = 0xFFBBBBBB;
		nIndex = 0;
		sprintf(szMsg, "[%s]> %s", pMsg->MobName, pMsg->String);
	}
	else if (pMsg->String[0] == '=' && pMsg->Color == kWhisperPartyColor)
	{
		if (m_pChatParty && !m_pChatParty->m_bSelected)
			bDrawText = false;

		// A party list can still be unbound while the Field resource is opening.
		// The server may already deliver 0x334; do not dereference it or show
		// the raw '=' prefix as ordinary chat in that partial state.
		if (!m_pPartyList)
			return 1;

		if (m_pPartyList->m_nNumItem > 1)
		{
			dwColor = 0xFFFF99FF;
			nIndex = 1;
		}

		sprintf(szMsg, "[%s]> %s", pMsg->MobName, &pMsg->String[nIndex]);
	}
	else if (pMsg->String[0] == '@' && pMsg->Color == kWhisperChannelColor)
	{
		if (pMsg->String[1] == '@')
		{
			dwColor = 0xF0F60AFF;
			nIndex = 2;
		}
		else
		{
			dwColor = 0xFF00AAFF;
			nIndex = 1;
		}

		sprintf(szMsg, "[%s]> %s", pMsg->MobName, &pMsg->String[nIndex]);
	}
	else if (pMsg->String[0] == '!')
	{
		SYSTEMTIME sysTime{};
		GetLocalTime(&sysTime);

		if (m_pHelpList[3])
		{
			m_pHelpList[3]->AddItem(new SListBoxItem((char*)" ", 0xFFFFFFFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

			sprintf(szMsg, g_pMessageStringTable[226], pMsg->MobName);
			char szTime[128]{};
			sprintf(szTime, "%s [%02d:%02d:%02d]", szMsg, sysTime.wHour, sysTime.wMinute, sysTime.wSecond);
			m_pHelpList[3]->AddItem(new SListBoxItem(szTime, 0xFFFFFFFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

			sprintf(szMsg, "%s", &pMsg->String[1]);
			m_pHelpList[3]->AddItem(new SListBoxItem(szMsg, 0xFFFFFFCC, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));
		}

		if (m_pHelpMemo)
			m_pHelpMemo->SetVisible(1);

		return 1;
	}
	else
	{
		if (m_pChatWhisper && !m_pChatWhisper->m_bSelected)
			bDrawText = false;

		sprintf(szMsg, "[%s]> %s", pMsg->MobName, pMsg->String);
	}

	if (!bDrawText)
		return 1;

	const auto messageLength = strlen(pMsg->String);
	if (messageLength <= 43)
	{
		sprintf(szMsg, "[%s]> %s", pMsg->MobName, &pMsg->String[nIndex]);

		if(pChatList)
			pChatList->AddItem(new SListBoxItem(szMsg, dwColor, 0.0, 0.0, 280.0f, 16.0f, 0, 0x77777777, 1, 0));
	}
	else
	{
		char szMsg3[44]{};
		const int split = IsClearString(pMsg->String, 42) ? 43 : 42;
		memcpy(szMsg3, pMsg->String, split);

		sprintf(szMsg, "[%s]> %s", pMsg->MobName, &szMsg3[nIndex]);

		if(pChatList)
			pChatList->AddItem(new SListBoxItem(szMsg, dwColor, 0.0f, 0.0f, 280.0f, 16.0f, 0, 0x77777777, 1, 0));

		if (pChatList)
			pChatList->AddItem(new SListBoxItem(&pMsg->String[split], dwColor, 0.0f, 0.0f, 280.0f, 16.0f, 0, 0x77777777, 1, 0));
	}

	m_dwChatTime = g_pTimerManager->GetServerTime();
	return 1;
}

void TMFieldScene::SysMsgChat(char* str)
{
	auto pEdit = m_pEditChat;
	auto pChatList = m_pChatListnotice;

	pChatList->AddItem(new SListBoxItem(str, 0xFFFFAAAA, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));
	pEdit->SetText(nullptr);
	if (!g_nKeyType)
		m_pControlContainer->SetFocusedControl(nullptr);
}

bool TMFieldScene::InsertInChatList(SListBox* pChatList, STRUCT_MOB *pMobData, SEditableText* pEditChat, unsigned int dwColor, int colorId, unsigned int startId)
{
	MSG_MessageWhisper stMsgWhisper{};
	stMsgWhisper.Header.ID = g_pObjectManager->m_dwCharID;
	stMsgWhisper.Header.Type = MSG_MessageWhisper_Opcode;
	stMsgWhisper.Color = colorId;

	sprintf(stMsgWhisper.MobName, "");
	snprintf(stMsgWhisper.String, sizeof(stMsgWhisper.String), "%s", pEditChat->GetText());
	BASE_TransCurse(stMsgWhisper.String);

	if (!SendPacket({stMsgWhisper.Header.Type, reinterpret_cast<char*>(&stMsgWhisper), sizeof(stMsgWhisper)}))
		return false;
	pEditChat->SetText(nullptr);

	// Rows are created only when the list exists and only for rows with text
	// (the second row of a short message was allocated and never owned).
	char playerName[16]{};
	player_mob_name::Decode(pMobData->MobName, playerName);
	const size_t len = strlen(stMsgWhisper.String) + strlen(playerName);
	const size_t maxLen = 55;
	char istrText[128]{};
	const char* tail = "";
	float rowWidth = 300.0f;
	if (len <= maxLen)
	{
		sprintf(istrText, "[%s]> %s", playerName, &stMsgWhisper.String[startId]);
	}
	else
	{
		char head[128]{};
		tail = chat_rows::Split(stMsgWhisper.String,
			chat_rows::CutAt(maxLen, IsClearString(stMsgWhisper.String, maxLen - 1) != 0), head);
		sprintf(istrText, "[%s]> %s", playerName, &head[startId]);
		rowWidth = 280.0f;
	}

	chat_rows::Add(pChatList, istrText, tail, [&](const char* row) {
		return new SListBoxItem(row, dwColor, 0.0f, 0.0f, rowWidth, 16.0f, 0, 0x77777777, 1, 0);
	});
	return true;
}
