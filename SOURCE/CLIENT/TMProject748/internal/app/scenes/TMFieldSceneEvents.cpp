#include "pch.h"
#include "../../wire/FieldNoticeContract.h"
#include "TMFieldScene.h"
#include "FieldActionPolicy.h"
#include "DirShow.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectMesh.h"
#include "TMEffectParticle.h"
#include "TMFont3.h"
#include "TMItem.h"
#include "WYD748Assets.h"
#include "TMHuman.h"
#include "TMObjectContainer.h"
#include "TMSkinMesh.h"
#include "../../application/InstanceTimerProjection.h"
#include "../../application/FieldCoinInputPolicy.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../wire/GamblePacket.h"

#include <utility>

namespace
{
	bool WYD748_ParseDecimal(const char* text, int maximum, int* value)
	{
		if (!text || !text[0] || !value || maximum < 0)
			return false;

		int parsed = 0;
		for (const unsigned char* cursor = reinterpret_cast<const unsigned char*>(text); *cursor; ++cursor)
		{
			if (*cursor < '0' || *cursor > '9')
				return false;

			const int digit = *cursor - '0';
			if (parsed > (maximum - digit) / 10)
				return false;
			parsed = parsed * 10 + digit;
		}

		*value = parsed;
		return true;
	}
}

void TMFieldScene::PGTVisible(unsigned int dwServerTime)
{
	if (!g_pTimerManager || !m_pMyHuman || !m_pPGTPanel || !m_pPGTText || !m_pBtnPGTParty || !m_pBtnPGTGuild ||
		!m_pBtnPGTTrade || !m_pBtnPGTChallenge || !m_pBtnPGT1_V_1 ||
		!m_pBtnPGT5_V_5 || !m_pBtnPGT10_V_10 || !m_pBtnPGTAll_V_All ||
		!m_pBtnPGTGuildDrop || !m_pBtnPGTGuildWar || !m_pBtnPGTGuildAlly ||
		!m_pBtnPGTGuildInvite || !m_pBtnPGTGICommon || !m_pBtnPGTGIChief1 ||
		!m_pBtnPGTGIChief2 || !m_pBtnPGTGIChief3)
		return;

	auto pOver = m_pMouseOverHuman;
	// A04-09: players are IDs 1..999; NPC tests elsewhere use ">= 1000".
	if (pOver && (pOver->m_dwID <= 0 || pOver->m_dwID >= 1000))
		return;

	// A03-04 family: wrap-safe "now < last menu + 500".
	if (!pOver || pOver->m_bMouseOver != 1 || field_time::Before(dwServerTime, m_dwPGTTime, 500))
		return;

	m_dwOpID = pOver->m_dwID;
	auto pPGTText = m_pPGTText;

	char szStr[128]{};
	sprintf(szStr, g_pMessageStringTable[60], pOver->m_szName);
	pPGTText->SetText((char*)"", 0);

	RECT rt;
	rt.left = 2564;
	rt.top = 1689;
	rt.right = 2579;
	rt.bottom = 1711;

	POINT pt;
	pt.x = (int)m_pMyHuman->m_vecPosition.x;
	pt.y = (int)m_pMyHuman->m_vecPosition.y;
	PtInRect(&rt, pt);

	m_pBtnPGTGuild->SetVisible(1);
	m_pBtnPGTParty->SetVisible(1);
	m_pBtnPGTTrade->SetVisible(1);
	m_pBtnPGTGuildDrop->SetVisible(0);
	m_pBtnPGTGuildWar->SetVisible(0);
	m_pBtnPGTGuildAlly->SetVisible(0);
	m_pBtnPGTGuildInvite->SetVisible(0);
	m_pBtnPGT1_V_1->SetVisible(0);
	m_pBtnPGT5_V_5->SetVisible(0);
	m_pBtnPGT10_V_10->SetVisible(0);
	m_pBtnPGTAll_V_All->SetVisible(0);
	m_pBtnPGTChallenge->SetVisible(1);
	m_pBtnPGTGICommon->SetVisible(0);
	m_pBtnPGTGIChief1->SetVisible(0);
	m_pBtnPGTGIChief2->SetVisible(0);
	m_pBtnPGTGIChief3->SetVisible(0);
	m_pPGTOver = pOver;
	m_pPGTPanel->SetVisible(1);
	m_dwPGTTime = g_pTimerManager->GetServerTime();
}

void TMFieldScene::SetVisibleGamble(int bShow, char cType)
{
	SGridControl::m_sLastMouseOverIndex = -1;
	if (!m_pGambleStore)
		return;

	if (bShow)
	{
		if (!m_pReelPanel || !m_pReelPanel2)
			return;
		if (cType != 1 && cType != 2)
			return;
		CloseInventoryPeers(m_pGambleStore);
		if (m_pSkillPanel && m_pSkillPanel->m_bVisible == 1)
			SetVisibleSkill();
		if (m_pCPanel && m_pCPanel->m_bVisible == 1)
			SetVisibleCharInfo();
		if (m_pInvenPanel)
			m_pInvenPanel->SetVisible(0);
		if (m_cGambleType != cType || !m_pGambleStore->IsVisible())
		{
			StopGambleRequestAnimation();
			m_gambleRequestPanel = 0;
		}
		m_cGambleType = static_cast<unsigned char>(cType);
		PositionCompatGamblePanel();
		m_pGambleStore->SetVisible(1);
		m_pReelPanel->SetVisible(cType == 1);
		m_pReelPanel2->SetVisible(cType == 2);
		if (m_pGridHelm)
			m_pGridHelm->m_eGridType = TMEGRIDTYPE::GRID_TRADENONE;
		SetEquipGridState(0);
	}
	else
	{
		m_pGambleStore->SetVisible(0);
		if (m_pReelPanel)
		{
			m_pReelPanel->SetVisible(0);
			m_pReelPanel->m_bRoling = false;
			m_pReelPanel->m_dwStopTime = 0;
		}
		if (m_pReelPanel2)
		{
			m_pReelPanel2->SetVisible(0);
			m_pReelPanel2->m_bRoling = false;
			m_pReelPanel2->m_dwStopTime = 0;
		}
		m_cGambleType = 0;
		m_gambleRequestPanel = 0;
		if (g_pDevice)
			g_pDevice->m_nWidthShift = 0;
		SetEquipGridState(1);
	}
}

void TMFieldScene::StartGambleRequest(int balance)
{
	if (!g_pObjectManager || !g_pSocketManager ||
		(m_cGambleType != 1 && m_cGambleType != 2) ||
		!m_pGambleStore || !m_pGambleStore->IsVisible() || !gamble_bet::IsValid(m_nBet) || balance < m_nBet)
		return;

	const auto connection = g_pSocketManager->ConnectionGeneration();
	auto& pending = g_pObjectManager->m_gambleReply;
	if (pending.Waiting(connection))
		return;

	SReelPanel* reel = m_cGambleType == 1 ? m_pReelPanel : m_pReelPanel2;
	if (!reel || !reel->IsVisible() || reel->m_dwStopTime || reel->m_bRoling)
		return;

	MSG_DoJackpotBet request{};
	request.Header.ID = g_pObjectManager->m_dwCharID;
	request.Header.Type = MSG_DoJackpotBet_Opcode;
	request.GambleType = m_cGambleType;
	request.Bet = m_nBet;
	if (!QueueClientPacket(reinterpret_cast<char*>(&request), sizeof(request)))
		return;

	pending.Begin(connection, timeGetTime());
	m_gambleRequestPanel = m_cGambleType;
	reel->m_dwBatCoin = m_nBet;
	reel->SetRoll(true, 0, 0, 0, 3000);
	GetSoundAndPlay(338, 0, 0);
}

void TMFieldScene::StopGambleRequestAnimation()
{
	if (!m_gambleRequestPanel)
		return;
	SReelPanel* reel = m_gambleRequestPanel == 1 ? m_pReelPanel : m_pReelPanel2;
	if (reel)
	{
		reel->m_bRoling = false;
		reel->m_dwStopTime = 0;
	}
}

void TMFieldScene::UpdateFieldActionTimeouts()
{
	if (!g_pObjectManager || !g_pSocketManager)
		return;

	const auto connection = g_pSocketManager->ConnectionGeneration();
	auto& composition = g_pObjectManager->m_compositionReply;
	auto& gamble = g_pObjectManager->m_gambleReply;
	if (!composition.Waiting(connection))
		m_compositionRequestPanel = 0;
	if (m_gambleRequestPanel && !gamble.Waiting(connection))
	{
		StopGambleRequestAnimation();
		m_gambleRequestPanel = 0;
	}
	if (!composition.Waiting(connection) && !gamble.Waiting(connection))
		return;

	const auto now = timeGetTime();
	const bool compositionOverdue = composition.WarnIfOverdue(connection, now);
	const bool gambleOverdue = gamble.WarnIfOverdue(connection, now);
	if (gambleOverdue)
		StopGambleRequestAnimation();
	if ((compositionOverdue || gambleOverdue) && m_pChatListnotice)
	{
		const char* text = ui_text::RowOr(g_UIString, ui_text::kFieldActionPending,
			"Result pending. Reconnect if it does not arrive.");
		m_pChatListnotice->AddItem(new SListBoxItem(text, 0xFFCCAAFF, 0.0f, 0.0f,
			300.0f, 16.0f, 0, 0x77777777, 1, 0));
	}
}

void TMFieldScene::OnFieldActionRejected(field_action_notice::Rejection action)
{
	if (!g_pObjectManager || !g_pSocketManager)
		return;

	const auto connection = g_pSocketManager->ConnectionGeneration();
	if (action == field_action_notice::Rejection::Composition &&
		g_pObjectManager->m_compositionReply.Finish(connection))
		m_compositionRequestPanel = 0;
	if (action == field_action_notice::Rejection::Gamble &&
		g_pObjectManager->m_gambleReply.Finish(connection))
	{
		StopGambleRequestAnimation();
		m_gambleRequestPanel = 0;
	}
}

void TMFieldScene::InitializeFireWorkControls()
{
	if (!m_pControlContainer || m_pFireWorkPanel)
		return;
	m_pFireWorkPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(8705));
	if (!m_pFireWorkPanel)
		return;

	// FUN_00435b13 creates these 100 children; they are not stored in the RC.
	for (int i = 0; i < 100; ++i)
	{
		m_pFireWorkButton[i] = new SButton(375, 25.0f * (i % 10) + 3.0f,
			25.0f * (i / 10) + 3.0f, 24.0f, 24.0f, 0x77777777u, 1, (char*)"");
		m_pFireWorkButton[i]->SetControlID(8706 + i);
		m_pFireWorkButton[i]->SetEventListener(m_pControlContainer);
		m_pFireWorkPanel->AddChild(m_pFireWorkButton[i]);
	}
	m_pFireWorkPanel->m_bModal = 1;
	m_pControlContainer->m_pModalControl[5] = m_pFireWorkPanel;
	m_pFireWorkPanel->SetVisible(0);
	m_pFireWorkPanel->SetPos((g_pDevice->m_dwScreenWidth - m_pFireWorkPanel->m_nWidth) / 2.0f,
		(g_pDevice->m_dwScreenHeight - m_pFireWorkPanel->m_nHeight) / 2.0f);
}

void TMFieldScene::UpdateFireWorkButton(int nIndex)
{
	if (nIndex >= 0 && nIndex <= 99 && m_pFireWorkPanel)
	{
		if (m_pFireWorkButton[nIndex])
		{
			m_pFireWorkButton[nIndex]->m_bSelected = m_pFireWorkButton[nIndex]->m_bSelected == 0;
			m_pFireWorkButton[nIndex]->Update();
		}
	}
}

void TMFieldScene::ApplyFireWorkPreset(int preset)
{
	// Smile, heart, star, question mark, and exclamation mark.
	static constexpr unsigned short rows[][10] = {
		{ 0x0FC, 0x102, 0x201, 0x285, 0x201, 0x285, 0x279, 0x201, 0x102, 0x0FC },
		{ 0x000, 0x1CE, 0x3FF, 0x3FF, 0x3FF, 0x1FE, 0x0FC, 0x078, 0x030, 0x000 },
		{ 0x030, 0x030, 0x078, 0x3FF, 0x1FE, 0x0FC, 0x0FC, 0x0CC, 0x186, 0x000 },
		{ 0x078, 0x0FC, 0x0CC, 0x0C0, 0x060, 0x030, 0x030, 0x000, 0x030, 0x030 },
		{ 0x030, 0x030, 0x030, 0x030, 0x030, 0x030, 0x000, 0x000, 0x030, 0x030 },
	};
	if (!m_pFireWorkPanel || !m_pFireWorkPanel->IsVisible() ||
		preset < 0 || preset >= static_cast<int>(std::size(rows)))
		return;

	for (int cell = 0; cell < 100; ++cell)
	{
		if (auto button = m_pFireWorkButton[cell])
		{
			button->m_bSelected = (rows[preset][cell / 10] & (1u << (cell % 10))) != 0;
			button->Update();
		}
	}
}

void TMFieldScene::ClearFireWork()
{
	if (m_pFireWorkPanel)
	{
		for (int i = 0; i < 100; ++i)
		{
			m_pFireWorkButton[i]->m_bSelected = 0;
			m_pFireWorkButton[i]->Update();
		}
	}
}

void TMFieldScene::UseFireWork()
{
	if (!m_pFireWorkPanel || !m_pMyHuman || !g_pObjectManager)
		return;

	if (m_nFireWorkCellX < 0 || m_nFireWorkCellY < 0)
		return;

	unsigned int dwServerTime = g_pTimerManager->GetServerTime();

	if (m_dwUseItemTime && dwServerTime - m_dwUseItemTime < 200)
		return;

	if (!m_pGridInv)
		return;

	auto pItem = m_pGridInv->GetItem(m_nFireWorkCellX, m_nFireWorkCellY);
	if (!pItem || !pItem->m_pItem || !pItem->m_pGridControl || pItem->m_pItem->sIndex != 3442)
		return;

	auto pMyHuman = m_pMyHuman;

	int SourPos = m_pGridInv->CheckPos(pItem->m_pGridControl->m_eItemType);
	if (SourPos == -1)
		SourPos = pItem->m_nCellIndexX + 9 * pItem->m_nCellIndexY;
	// MSG_UseItem2 shares the native Carry address space with MSG_UseItem.
	if (SourPos < 0 || SourPos >= MAX_CARRY - 1)
		return;

	int nType = BASE_GetItemAbility(pItem->m_pItem, 38);

	MSG_UseItem2 stUseItem{};
	stUseItem.Header.ID = g_pObjectManager->m_dwCharID;
	stUseItem.Header.Type = MSG_UseItem2_Opcode;
	stUseItem.SourType = 1;
	stUseItem.SourPos = SourPos;

	if (nType == 15)
	{
		stUseItem.DestType = 0;
		stUseItem.DestPos = 14;
	}

	stUseItem.ItemID = 0;
	stUseItem.GridX = (int)pMyHuman->m_vecPosition.x;
	stUseItem.GridY = (int)pMyHuman->m_vecPosition.y;
	for (int i = 0; i < 100; ++i)
	{
		if (m_pFireWorkButton[i]->m_bSelected)
			BASE_SetBit(stUseItem.Parm, i);
	}

	if (!QueueClientPacket(reinterpret_cast<char*>(&stUseItem), sizeof(stUseItem)))
		return;
	m_pFireWorkPanel->SetVisible(0);
	m_nFireWorkCellX = -1;
	m_nFireWorkCellY = -1;
	m_dwUseItemTime = dwServerTime;

	int nSoundIndex = 41;
	if (nType >= 11 && nType <= 13)
		nSoundIndex = 54;

	if (nType != 19)
		GetSoundAndPlay(nSoundIndex, 0, 0);
}

void TMFieldScene::TotoSelect()
{
	if (!m_pTotoPanel || !m_pTotoNumber_Edit || !m_pTotoScoreA_Edit ||
		!m_pTotoScoreB_Edit || !m_pTotoTime_Txt || !m_pTotoTeamA_Txt ||
		!m_pTotoTeamB_Txt)
	{
		m_nTotoNum = 0;
		return;
	}

	int totoNumber = 0;
	const bool validNumber = WYD748_ParseDecimal(m_pTotoNumber_Edit->GetText(), 80, &totoNumber);
	m_pTotoNumber_Edit->SetText((char*)"");
	m_pTotoScoreA_Edit->SetText((char*)"");
	m_pTotoScoreB_Edit->SetText((char*)"");

	if (!validNumber || totoNumber < 1 || totoNumber > 80)
	{
		m_nTotoNum = 0;
		return;
	}

	STRUCT_TOTOLIST& toto = g_pTOTOList[totoNumber - 1];
	char matchFallback[96]{};
	sprintf_s(matchFallback, ui_text::RowOr(g_UIString, ui_text::kTotoMatch, "Match %d"), totoNumber);
	m_pTotoTime_Txt->SetText(toto.szTime[0] ? toto.szTime : matchFallback, 0);
	char teamA[64]{}, teamB[64]{};
	strcpy_s(teamA, toto.szTeamA[0] ? toto.szTeamA : ui_text::RowOr(g_UIString, ui_text::kTotoTeamA, "Team A"));
	strcpy_s(teamB, toto.szTeamB[0] ? toto.szTeamB : ui_text::RowOr(g_UIString, ui_text::kTotoTeamB, "Team B"));
	m_pTotoTeamA_Txt->SetText(teamA, 0);
	m_pTotoTeamB_Txt->SetText(teamB, 0);
	m_nTotoNum = totoNumber;
}

void TMFieldScene::TotoBuy()
{
	if (!m_pTotoPanel || !m_pTotoScoreA_Edit || !m_pTotoScoreB_Edit ||
		m_nTotoNum < 1 || m_nTotoNum > 80 ||
		m_stToto.Header.Size != sizeof(m_stToto) ||
		m_stToto.Header.Type != MSG_BuyToto_Opcode ||
		m_stToto.TargetID == 0 || m_stToto.TargetCarryPos < 0 ||
		m_stToto.MyCarryPos < 0 || m_stToto.MyCarryPos >= 63 ||
		!g_pSocketManager || !g_pSocketManager->Sock)
	{
		return;
	}

	int scoreA = 0;
	int scoreB = 0;
	if (!WYD748_ParseDecimal(m_pTotoScoreA_Edit->GetText(), 127, &scoreA) ||
		!WYD748_ParseDecimal(m_pTotoScoreB_Edit->GetText(), 127, &scoreB))
	{
		return;
	}

	m_stToto.Gindex = m_nTotoNum;
	m_stToto.A_Score = scoreA;
	m_stToto.B_Score = scoreB;
	SendOneMessage((char*)&m_stToto, sizeof(m_stToto));
	TotoClose();
}

void TMFieldScene::TotoClose()
{
	if (!m_pTotoPanel)
		return;

	if (m_pTotoPanel->IsVisible())
	{
		if (m_pControlContainer)
			m_pControlContainer->SetFocusedControl(nullptr);

		m_pTotoPanel->SetVisible(0);
		m_nTotoNum = 0;
	}
}

void TMFieldScene::SetQuestStatus(bool bStart)
{
	if (bStart == 1)
		m_dwQuestStartTime = timeGetTime();
	else
		m_dwQuestStartTime = 0;

	if (m_pQuestRemainTime)
		m_pQuestRemainTime->SetVisible(bStart);
}

int TMFieldScene::OnPacketLongMessagePanel(const MSG_STANDARD* packet)
{
	field_notice::LongPanel panel{};
	if (!packet || !field_notice::ReadLongPanel(packet, packet->Size, panel))
		return 0;

	if (panel.mode == 10)
	{
		for (int i = 0; i < 4; ++i)
			strncpy_s(m_szEventTextTemp[i], panel.lines[i], _TRUNCATE);
		m_dwEventStartTime = 0;

		return 1;
	}
	if (m_pQuizPanel)
	{
		if (!panel.mode && m_pQuizCaption)
			m_pQuizCaption->SetText(g_pMessageStringTable[260], 0);
		else if (panel.mode == 1 && m_pQuizCaption)
			m_pQuizCaption->SetText(g_pMessageStringTable[259], 0);

		for (int j = 0; j < 4; ++j)
		{
			if (m_pChatListnotice)
				m_pChatListnotice->AddItem(new SListBoxItem(panel.lines[j], 0xFFCCAAFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));
			if (m_pQuizText[j])
				m_pQuizText[j]->SetText(panel.lines[j], 0);
		}

		m_dwQuizStart = g_pTimerManager->GetServerTime();
		m_pQuizPanel->SetVisible(1);

		GetSoundAndPlay(33, 0, 0);
	}
	return 1;
}

int TMFieldScene::OnPacketClearMenu(MSG_STANDARD* pStd)
{
	SetVisibleCargo(0);
	return 1;
}

int TMFieldScene::OnPacketCastleState(MSG_STANDARDPARM* pStd)
{
	g_bCastleWar2 = pStd->Parm;

	DS_SOUND_MANAGER::m_nCastleIndex = -1;
	if (!g_bCastleWar2)
	{
		DS_SOUND_MANAGER::m_nMusicIndex = -1;
		DS_SOUND_MANAGER::m_nCastleIndex = -1;
	}

	return 1;
}

int TMFieldScene::OnPacketStartTime(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pTimerManager)
		return 0;
	m_nLastTime = pStd->Parm;
	if (m_nLastTime <= 0)
	{
		m_instanceQuestion.Clear();
		if (m_pInstanceQuestionPanel)
			m_pInstanceQuestionPanel->SetVisible(0, 1);
		m_nLastTime = 0;
		m_bRankTimeOn = 0;
		if (m_pRankTimeText)
			m_pRankTimeText->SetVisible(0);
		return 1;
	}

	m_dwStartRankTime = g_pTimerManager->GetServerTime();
	m_bRankTimeOn = 1;
	return 1;
}

// 0x3A1 is the authoritative instance and quest-zone timer. The compact
// FrameMove dropped this HUD refresh, so the countdown never appeared; once
// the server sends a timer it stays visible until it expires or a zero packet
// clears it.
void TMFieldScene::UpdateInstanceTimerHud(unsigned int dwServerTime)
{
	if (!m_pRankTimeText || !m_bRankTimeOn)
		return;
	const int remaining = instance_timer::Remaining(m_nLastTime, m_dwStartRankTime, dwServerTime);
	if (remaining <= 0)
	{
		m_bRankTimeOn = 0;
		m_pRankTimeText->SetVisible(0);
		return;
	}
	char szTime[32]{};
	sprintf_s(szTime, "%02d : %02d", remaining / 60, remaining % 60);
	m_pRankTimeText->SetText(szTime, 0);
	m_pRankTimeText->SetVisible(1);
}

int TMFieldScene::OnPacketRemainCount(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pTimerManager)
		return 0;
	if (pStd->Parm == 0 && !m_bRankTimeOn)
	{
		m_bInstanceRemainOn = 0;
		if (m_pRemainText)
			m_pRemainText->SetVisible(0);
		return 1;
	}
	char szText[128]{};
	// Native 7.48 FUN_00489260 formats 0x3B0 as "%d Left". Nightmare
	// sends protected NPC survivors here, not a hostile-monster kill quota.
	sprintf(szText, ui_text::RowOr(g_UIString, ui_text::kTotoRemaining, "%d Left"), pStd->Parm);
	m_dwRemainTime = g_pTimerManager->GetServerTime();
	m_bInstanceRemainOn = 1;
	if (m_pRemainText)
	{
		if (g_pDevice)
			m_pRemainText->SetPos((float)g_pDevice->m_dwScreenWidth - RenderDevice::UiPx(200.0f),
				30.0f * RenderDevice::m_fUIScaleY);
		m_pRemainText->SetText(szText, 0);
		m_pRemainText->SetVisible(1);
	}
	return 1;
}

int TMFieldScene::OnPacketWarInfo(MSG_STANDARDPARM3* pStd)
{
	switch (pStd->Header.Size)
	{
	case sizeof(MSG_STANDARDPARM):
		g_pObjectManager->m_usWarGuild = pStd->Parm1;
		if (!pStd->Parm1)
			g_pObjectManager->m_usWarGuild = -1;
		break;
	case sizeof(MSG_STANDARDPARM2):
		g_pObjectManager->m_usWarGuild = pStd->Parm1;
		if (!pStd->Parm1)
			g_pObjectManager->m_usWarGuild = -1;
		m_cWarClan = pStd->Parm2;
		break;
	case sizeof(MSG_STANDARDPARM3):
		g_pObjectManager->m_usWarGuild = pStd->Parm1;
		if (!pStd->Parm1)
			g_pObjectManager->m_usWarGuild = -1;
		m_cWarClan = pStd->Parm2;
		g_pObjectManager->m_usAllyGuild = pStd->Parm3;
		break;
	}

	return 1;
}

int TMFieldScene::OnPacketRemainNPCCount(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pTimerManager)
		return 0;
	if (pStd->Parm == 0)
	{
		m_bInstanceRemainOn = 0;
		if (m_pRemainText)
			m_pRemainText->SetVisible(0);
		return 1;
	}
	char szText[128]{};
	sprintf(szText, "%d / %d", pStd->Parm & 0xFF, pStd->Parm >> 16);

	m_dwRemainTime = g_pTimerManager->GetServerTime();
	m_bInstanceRemainOn = 1;
	if (m_pRemainText)
	{
		if (g_pDevice)
			m_pRemainText->SetPos((float)g_pDevice->m_dwScreenWidth - RenderDevice::UiPx(200.0f),
				30.0f * RenderDevice::m_fUIScaleY);
		m_pRemainText->SetText(szText, 0);
		m_pRemainText->SetVisible(1);
	}
	return 1;
}

int TMFieldScene::OnPacketRESULTGAMBLE(MSG_ResultGamble* pStd)
{
	if (!pStd || pStd->Header.Size != sizeof(MSG_ResultGamble))
		return 0;

	for (unsigned int result : pStd->Result)
		if (result >= 19)
			return 0;
	for (unsigned int stop : pStd->StopPosition)
		if (stop >= 22)
			return 0;

	// Retain the server snapshot even if the player closed the panel.
	if (m_pReelPanel)
		m_pReelPanel->SetJackpot(pStd->Jackpot);
	if (m_pReelPanel2)
		m_pReelPanel2->SetJackpot(pStd->Jackpot);

	if (!g_pObjectManager || !g_pSocketManager ||
		!g_pObjectManager->m_gambleReply.Finish(g_pSocketManager->ConnectionGeneration()))
		return 1;
	const auto pendingType = std::exchange(m_gambleRequestPanel, 0);
	if ((pendingType != 1 && pendingType != 2) || pendingType != m_cGambleType ||
		!m_pGambleStore || !m_pGambleStore->IsVisible())
		return 1;

	SReelPanel* reel = pendingType == 1 ? m_pReelPanel : m_pReelPanel2;
	if (!reel || !reel->IsVisible())
		return 1;

	for (char line = 0; line < 5; ++line)
		if (pStd->Result[line] > 0)
			reel->SetResult(line);
	if (pStd->Prize > 0)
		reel->m_nPresent = pStd->Prize;

	reel->SetRoll(false,
		pStd->StopPosition[0],
		pStd->StopPosition[1],
		pStd->StopPosition[2],
		3000);
	return 1;
}

int TMFieldScene::OnPacketREQArray(MSG_STANDARD* pStd)
{
	if (!pStd || !m_pMyHuman)
		return 0;

	MSG_REQArray response = *reinterpret_cast<MSG_REQArray*>(pStd);

	int category = response.Category;
	if (category < 0 || category >= MAX_BONE_ANIMATION_LIST)
		category = 0;

	const stBoneAni& animation = MeshManager::m_BoneAnimationList[category];
	int byteOffset = response.ByteOffset;
	if (byteOffset < 0 || static_cast<unsigned int>(byteOffset) >= animation.numBoneBytes)
		byteOffset = 0;

	INT32 value = 0;
	if (animation.pBone && animation.numBoneBytes != 0)
	{
		const auto bytes = reinterpret_cast<const std::int8_t*>(animation.pBone);
		value = static_cast<INT32>(bytes[byteOffset]);
	}

	response.Header.Type = MSG_CNFArray_Opcode;
	response.Header.ID = static_cast<WORD>(m_pMyHuman->m_dwID);
	response.Value = value;
	SendOneMessage(reinterpret_cast<char*>(&response), sizeof(response));
	return 1;
}

void TMFieldScene::InitializeQuizEventControls()
{
	if (!m_pControlContainer || !g_pDevice || m_pQuizBG) return;
	// Keep timed instance questions independent of confirmations and notices.
	// Use the TMScene notice geometry: the constructor centres the scaled width.
	m_pInstanceQuestionPanel = new SMessagePanel("", 150.0f, 80.0f, 480.0f, 28.0f, 0);
	m_pInstanceQuestionPanel->SetControlID(-1);
	m_pInstanceQuestionPanel->m_bSelectEnable = 0;
	m_pInstanceQuestionPanel->SetVisible(0, 1);
	m_pControlContainer->AddItem(m_pInstanceQuestionPanel);
	// Keep the 7.48 runtime control IDs (896..900), but render the extension with
	// the native NewUI message-box atlas used by SMessageBox (sets 164/165).
	// Coordinates below are pixels: UI mode 2 does not scale controls.
	m_pQuizBG = new SPanel(164, 0.0f, 0.0f, 360.0f, 82.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pQuizBG->SetControlID(896);
	m_pQuizBG->m_bSelectEnable = 0;
	m_pControlContainer->AddItem(m_pQuizBG);

	const float topMargin = 16.0f * RenderDevice::m_fUIScaleY;
	m_pQuizBG->SetPos(
		(static_cast<float>(g_pDevice->m_dwScreenWidth) - m_pQuizBG->m_nWidth) * 0.5f,
		topMargin);

	m_pQuizQuestion = new SText(-1, "", 0xFFFFFFFF, 10.0f, 12.0f, 340.0f, 18.0f,
		0, 0x77777777, SText::TEXT_TYPE_SHADOW, SText::TEXT_ALIGN_CENTER);
	m_pQuizBG->AddChild(m_pQuizQuestion);

	SPanel* buttonSkins[4]{};
	for (int i = 0; i < 4; ++i)
	{
		const float buttonX = 10.0f + 86.0f * i;
		buttonSkins[i] = new SPanel(165, buttonX, 48.0f, 78.0f, 23.0f,
			0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
		buttonSkins[i]->m_bSelectEnable = 0;

		m_pQuizButton[i] = new SButton(-2, buttonX, 49.0f, 78.0f, 21.0f,
			0, 1, (char*)"");
		m_pQuizButton[i]->SetControlID(897 + i);
		m_pQuizButton[i]->SetEventListener(m_pControlContainer);
		m_pQuizBG->AddChild(m_pQuizButton[i]);
	}
	// Children render in reverse insertion order. Add the skins after the text
	// buttons so they are drawn underneath them, matching SMessageBox NewUI.
	for (int i = 0; i < 4; ++i)
		m_pQuizBG->AddChild(buttonSkins[i]);

	m_pQuizBG->SetVisible(0);
}

void TMFieldScene::SubmitQuizAnswer(unsigned int choice)
{
	if (!m_pQuizBG || !g_pObjectManager)
		return;
	const auto result = m_quizEvent.Submit(static_cast<unsigned short>(g_pObjectManager->m_dwCharID),
		choice, GetTickCount(), [](quiz_event::Answer& answer) {
			return QueueClientPacket(reinterpret_cast<char*>(&answer), sizeof(answer));
		});
	m_pQuizBG->SetVisible(m_quizEvent.Visible() ? 1 : 0);
	if (result == quiz_event::SubmitResult::Rejected && m_pChatListnotice)
	{
		const char* text = ui_text::RowOr(g_UIString, ui_text::kQuizSendRejected,
			"Quiz answer could not be sent. Try again.");
		m_pChatListnotice->AddItem(new SListBoxItem(text, 0xFFCCAAFF, 0.0f, 0.0f,
			300.0f, 16.0f, 0, 0x77777777, 1, 0));
	}
}

int TMFieldScene::OnPacketQuizEvent(MSG_STANDARD* packet)
{
	quiz_event::Challenge challenge{};
	if (!packet || !g_pObjectManager || !m_pQuizBG ||
		packet->ID != g_pObjectManager->m_dwCharID ||
		!quiz_event::Parse(packet, packet->Size, challenge) ||
		!m_quizEvent.Apply(challenge, GetTickCount())) return 0;
	if (challenge.Kind == quiz_event::Show)
	{
		char question[128]{};
		sprintf_s(question, ui_text::RowOr(g_UIString, ui_text::kQuizCountdown, "%s  (10 seconds)"), challenge.Question);
		m_pQuizQuestion->SetText(question, 0);
		for (int i = 0; i < 4; ++i)
		{
			char value[16]{};
			sprintf_s(value, "%d", challenge.Answers[i]);
			m_pQuizButton[i]->SetText(value);
		}
	}
	if (challenge.Kind == quiz_event::Retry)
	{
		char question[128]{};
		strcpy_s(question, m_quizEvent.QuestionText());
		m_pQuizQuestion->SetText(question, 0);
	}
	m_pQuizBG->SetVisible(m_quizEvent.Visible() ? 1 : 0);
	return 1;
}

int TMFieldScene::OnPacketInstanceQuestion(MSG_STANDARD* packet)
{
	instance_question::Packet question{};
	if (!packet || !g_pObjectManager || !m_pInstanceQuestionPanel ||
		packet->ID != g_pObjectManager->m_dwCharID ||
		!instance_question::Parse(packet, packet->Size, question)) return 0;
	m_instanceQuestion.Apply(question, GetTickCount());
	m_pInstanceQuestionPanel->SetMessage(instance_question::DisplayText(question,
		g_pMessageStringTable, MAX_STRING), 0);
	const bool visible = m_instanceQuestion.Visible(GetTickCount());
	// The question uses the notice position; close an older notice under it.
	if (visible && m_pMessagePanel)
		m_pMessagePanel->SetVisible(0, 0);
	m_pInstanceQuestionPanel->SetVisible(visible ? 1 : 0, 1);
	return 1;
}

int TMFieldScene::OnPacketSendExpMsg(MSG_Exp_MsgPanel* pStd)
{
	auto pEdit = m_pEditChat;
	auto pChatList = m_pChatListnotice;
	// Msg is a fixed network field; terminate it inside the validated frame.
	pStd->Msg[sizeof(pStd->Msg) - 1] = 0;
	if (pChatList)
		pChatList->AddItem(new SListBoxItem(pStd->Msg, pStd->Color32, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));
	if (pEdit)
		pEdit->SetText((char*)"");
	if (m_pControlContainer)
		m_pControlContainer->SetFocusedControl(nullptr);
	if (pEdit && g_pObjectManager->m_bTvControl != 1)
		pEdit->SetText((char*)"");
	return 1;
}

int TMFieldScene::OnPacketBattle(MSG_TowerWar* pStd)
{
	memcpy(&_HudControl.GuerraTorres.Packet, pStd, sizeof(MSG_TowerWar));

	return 1;
}

int TMFieldScene::OnPacketInforPlay(MSG_SendInfoPlay* pStd)
{
	Exp = pStd->ExpBonus;
	Drop = pStd->DropBonus;

	ValueEffectSrver[1] = pStd->AbsDamage;

	ValueEffectSrver[0] = pStd->PerfuDamage;

	Cash = pStd->Cash;

	return 1;
}

int TMFieldScene::OnPacketRunQuest12Start(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pDevice)
		return 0;
	if (pStd->Parm)
	{
		m_nQuest12MaxMobs = pStd->Parm;

		char szText[128]{};
		sprintf(szText, "0 / %d", m_nQuest12MaxMobs);
		if (m_pRemainText)
		{
			m_pRemainText->SetPos((float)g_pDevice->m_dwScreenWidth - RenderDevice::UiPx(130.0f),
				30.0f * RenderDevice::m_fUIScaleY);
			m_pRemainText->SetText(szText, 0);
			m_pRemainText->SetVisible(1);
		}
	}
	else if (m_pRemainText)
		m_pRemainText->SetVisible(0);

	return 1;
}

int TMFieldScene::OnPacketRunQuest12Count(MSG_STANDARDPARM2* pStd)
{
	if (!pStd || !g_pDevice)
		return 0;
	char szText[128]{};
	sprintf(szText, "%d / %d", pStd->Parm1, pStd->Parm2);

	if (m_pRemainText)
	{
		m_pRemainText->SetPos((float)g_pDevice->m_dwScreenWidth - RenderDevice::UiPx(130.0f),
			30.0f * RenderDevice::m_fUIScaleY);
		m_pRemainText->SetText(szText, 0);
	}
	return 1;
}

int TMFieldScene::MouseClick_QuestNPC(unsigned int dwServerTime, TMHuman* pOver)
{
	// A04-07: TMScene always builds the message box and panel; the actor and
	// the container can be absent during teardown.
	if (!pOver || !m_pMyHuman || !m_pMessageBox || !m_pMessagePanel || !m_pControlContainer)
		return 0;
	if ((pOver->m_stScore.Merchant & 0xF) == 15 && !m_pMyHuman->IsInTown())
	{
		if (pOver->m_cMantua > 0 && m_pMyHuman->m_cMantua > 0 && pOver->m_cMantua != m_pMyHuman->m_cMantua && m_pMyHuman->m_cMantua != 3)
			return 1;

		if (m_pMyHuman->m_pMantua &&
			((int)m_pMyHuman->m_pMantua->m_Look.Skin0 < 2 || (int)m_pMyHuman->m_pMantua->m_Look.Skin0 >= 8	&& (int)m_pMyHuman->m_pMantua->m_Look.Skin0 <= 14))
		{
			if (g_pObjectManager->m_stMobData.Equip[10].sIndex == 1742 && (g_pObjectManager->m_stMobData.Equip[11].sIndex < 1760 ||
				g_pObjectManager->m_stMobData.Equip[11].sIndex > 1763))
			{
				m_pMessagePanel->SetMessage(g_pMessageStringTable[241], 4000);
				m_pMessagePanel->SetVisible(1, 1);
				return 1;
			}
			if (g_pObjectManager->m_stMobData.Equip[10].sIndex != 1742 || g_pObjectManager->m_stMobData.Equip[11].sIndex < 1760	||
				g_pObjectManager->m_stMobData.Equip[11].sIndex > 1763)
			{
				return 1;
			}
		}
	}
	if ((pOver->m_stScore.Merchant & 0xF) == 13)
	{
		if (!m_pMessageBox->IsVisible())
		{
			m_pMessageBox->SetMessage(g_pMessageStringTable[131], 13, 0);
			m_pMessageBox->m_dwArg = pOver->m_dwID;
			m_pMessageBox->m_npcTarget = pOver->m_dwID;
			m_pMessageBox->SetVisible(1);
		}

		return 1;
	}
	if ((pOver->m_stScore.Merchant & 0xF) == 14)
	{
		char cLifeStone = 0;
		char cSapha = 0;
		for (int i = 0; i < 63; ++i)
		{
			if (g_pObjectManager->m_stMobData.Carry[i].sIndex == 1740 && g_pObjectManager->m_stMobData.Carry[i + 1].sIndex == 1741)
				cLifeStone = 1;
			if (g_pObjectManager->m_stMobData.Carry[i].sIndex == 697)
				++cSapha;
			if (cLifeStone == 1 && cSapha >= 20 && m_pMyHuman->m_stScore.Level >= 299)
			{
				if (!m_pMessageBox->IsVisible())
				{
					m_pMessageBox->SetMessage(g_pMessageStringTable[233], 233, 0);
					m_pMessageBox->m_dwArg = pOver->m_dwID;
					m_pMessageBox->m_npcTarget = pOver->m_dwID;
					m_pMessageBox->SetVisible(1);
				}
				return 1;
			}
		}
	}
	if ((pOver->m_stScore.Merchant & 0xF) == 15 || (pOver->m_stScore.Merchant & 0xF) == 10)
	{
		if (!m_pMessageBox->IsVisible())
		{
			if (pOver->m_sHeadIndex == 51 && _locationCheck(pOver->m_vecPosition, 16, 16))
				m_pMessageBox->SetMessage(g_pMessageStringTable[404], pOver->m_stScore.Merchant & 0xF, 0);
			else
				m_pMessageBox->SetMessage(g_pMessageStringTable[152], pOver->m_stScore.Merchant & 0xF, 0);

			m_pMessageBox->m_dwArg = pOver->m_dwID;
			m_pMessageBox->m_npcTarget = pOver->m_dwID;
			m_pMessageBox->SetVisible(1);
		}

		return 1;
	}
	if ((pOver->m_stScore.Merchant & 0xF) == 4 && pOver->m_sHeadIndex == 271)
	{
		if (!m_pMessageBox->IsVisible())
		{
			m_pMessageBox->SetMessage(g_pMessageStringTable[348], 271, 0);
			m_pMessageBox->m_dwArg = pOver->m_dwID;
			m_pMessageBox->m_npcTarget = pOver->m_dwID;
			m_pMessageBox->SetVisible(1);
		}
		return 1;
	}

	if (pOver->m_dwID >= 1000 && (pOver->m_stScore.Merchant & 0xF) == 9 && pOver->m_sHeadIndex == 51)
	{
		if (!m_pInputGoldPanel || m_pInputGoldPanel->IsVisible() || m_pMessageBox->IsVisible() ||
			!IsNpcInInteractionRange(pOver->m_dwID, RuneDonationRange))
			return 1;

		auto pText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_INPUT_GOLD));
		auto pEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(TME_INPUT_GOLD));
		if (!pText || !pEdit)
			return 1;

		pEdit->m_nMaxStringLen = coin_input::kMaxWireAmountDigits;
		pEdit->m_bPasswd = 0;
		pEdit->m_bEncrypt = 0;
		pEdit->m_cTempChar = '\0';
		pEdit->m_strComposeText[0] = '\0';
		pEdit->SetText(nullptr);
		pText->SetText(const_cast<char*>(ui_text::RowOr(g_UIString, ui_text::kRuneDonationCaption,
			"Enter the gold amount to donate.")), 0);
		m_nCoinMsgType = coin_input::kRuneDonationMode;
		m_donationNpcTarget = pOver->m_dwID;
		m_pInputGoldPanel->SetVisible(1);
		m_pControlContainer->SetFocusedControl(pEdit);
	}
	else if (pOver->m_dwID <= 0 || pOver->m_dwID >= 1000 && pOver->m_sHeadIndex == 58 && (pOver->m_stScore.Merchant & 0xF) == 11)
	{
		if (!m_pMessageBox->IsVisible())
		{
			m_pMessageBox->SetMessage(g_pMessageStringTable[152], pOver->m_sHeadIndex, 0);
			m_pMessageBox->m_dwArg = pOver->m_dwID;
			m_pMessageBox->m_npcTarget = pOver->m_dwID;
			m_pMessageBox->SetVisible(1);
		}
		return 1;
	}
	else if (pOver->m_dwID <= 0 || pOver->m_dwID >= 1000 && pOver->m_sHeadIndex == 58 && pOver->m_stScore.Merchant == 76)
	{
		if (!m_pMessageBox->IsVisible())
		{
			m_pMessageBox->SetMessage(g_pMessageStringTable[152], pOver->m_sHeadIndex, 0);
			m_pMessageBox->m_dwArg = pOver->m_dwID;
			m_pMessageBox->m_npcTarget = pOver->m_dwID;
			m_pMessageBox->SetVisible(1);
		}
		return 1;
	}

	MSG_UseNPC stQuest{};
	stQuest.Header.Type = MSG_UseNPC_Opcode;
	stQuest.Header.ID = m_pMyHuman->m_dwID;
	stQuest.TargetID = pOver->m_dwID;
	stQuest.ClickOk = 0;
	SendPacket({reinterpret_cast<MSG_STANDARD*>(&stQuest)->Type, reinterpret_cast<char*>(&stQuest), sizeof(stQuest)});
	m_dwNPCClickTime = dwServerTime;

	return 1;
}
