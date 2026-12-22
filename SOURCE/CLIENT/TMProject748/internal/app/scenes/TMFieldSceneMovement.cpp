#include "pch.h"
#include "../../application/PortalRoutes.h"
#include "../../core/ClientLanguage.h"
#include "../../application/TravelSelection.h"
#include "../../application/BoundedText.h"
#include "../../application/SceneSafetyPolicy.h"
#include "TMFieldScene.h"
#include "../../game/entities/DeathMotionPolicy.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMGround.h"
#include "TMUtil.h"
#include "TMCamera.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectMesh.h"
#include "TMSkillTownPortal.h"
#include "../../application/FieldInteractionPolicy.h"
#include "FieldActionPolicy.h"
#include "../../game/entities/AirMoveMotion.h"
#include "ClientDiagnostics.h"
#include "CPSock.h"
#include "TMObjectContainer.h"
#include "TMSkinMesh.h"
#include "TMEffectParticle.h"

namespace
{
	constexpr STRUCT_AIRMOVELIST AirMoveDestinations[5] =
	{
	  { 2112, 2051 },
	  { 2372, 2099 },
	  { 2220, 1714 },
	  { 2365, 2279 },
	  { 1826, 1771 }
	};
}

void TMFieldScene::InitializeGroundClickMarker()
{
	if (!m_pEffectContainer)
		return;

	m_pTarget1 = new TMEffectMesh(316, 0xFF111188, 0.0f, 0);
	m_pTarget1->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
	m_pTarget1->m_bShow = 0;
	m_pEffectContainer->AddChild(m_pTarget1);

	m_pTarget2 = new TMEffectMesh(317, 0xFFFF0000, 0.0f, 0);
	m_pTarget2->m_bShow = 0;
	m_pEffectContainer->AddChild(m_pTarget2);

	m_pTargetBill = new TMEffectBillBoard2(232, 0, 1.0f, 1.0f, 1.0f, 0.0005f, 0);
	m_pTargetBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
	m_pTargetBill->SetColor(0xFF9999AA);
	m_pTargetBill->m_bShow = 0;
	m_pEffectContainer->AddChild(m_pTargetBill);
}

void TMFieldScene::PlaceGroundClickMarker(float x, float z)
{
	if (!m_pTarget1 || !m_pTarget2 || !m_pTargetBill)
		return;

	const float height = static_cast<float>(GroundGetMask(TMVector2{x, z})) * 0.1f;
	m_pTarget1->m_vecPosition = {x, height + 0.3f, z};
	m_pTarget2->m_vecPosition = m_pTarget1->m_vecPosition;
	m_pTargetBill->m_vecPosition = {x, height + 0.1f, z};
}

void TMFieldScene::UpdateGroundClickMarker(unsigned int now)
{
	if (!m_pTarget1 || !m_pTarget2 || !m_pTargetBill)
		return;

	const bool show = m_pMyHuman && m_pMyHuman->HasGroundMoveTarget() && !m_pMyHuman->m_cDie &&
		(m_pMyHuman->m_eMotion == ECHAR_MOTION::ECMOTION_WALK ||
		 m_pMyHuman->m_eMotion == ECHAR_MOTION::ECMOTION_RUN) &&
		!m_bAutoRun && !m_pMyHuman->m_pMoveTargetHuman && !m_pMyHuman->m_moveSkillTargetID && !m_pTargetItem;
	m_pTarget1->m_bShow = show;
	m_pTarget2->m_bShow = show;
	m_pTargetBill->m_bShow = show;
	if (show)
	{
		const float angle = static_cast<float>(now % 1000) * 3.1415927f / 500.0f;
		m_pTarget1->m_fAngle = angle;
		m_pTarget2->m_fAngle = angle;
		const float scale = sinf(angle * 2.0f) * 0.1f + 1.0f;
		m_pTargetBill->m_vecScale = {scale, scale, scale};
	}
}

void TMFieldScene::UpdateAutoRun()
{
	if (!m_pMyHuman || !m_pGround || !g_pObjectManager || !g_pObjectManager->m_pCamera)
		return;
	if (!field_interaction::CanAutoRun(m_bAutoRun != 0,
		g_pObjectManager->m_stMobData.CurrentScore.CurHP > 0 && !m_pMyHuman->m_cDie,
		// A05-04: a completed flight leaves state -1, which is not a transition.
		field_action::AirMoveBlocksAutoRun(m_bAirMove != 0, m_airMovePhase), m_pMyHuman->m_cCantMove != 0,
		m_stAutoTrade.TargetID == m_pMyHuman->m_dwID ||
			(m_pMessageBox && m_pMessageBox->IsVisible()), m_pMyHuman->m_fProgressRate))
		return;

	m_pMyHuman->SetSpeed();
	const auto direction = g_pObjectManager->m_pCamera->GetCameraLookatDir();
	const auto target = field_interaction::AutoRunDestination(m_pMyHuman->m_vecPosition.x,
		m_pMyHuman->m_vecPosition.y, direction.x, direction.z,
		m_pMyHuman->m_fMaxSpeed, m_bReverse != 0);
	// Check bounds before BASE_GetAttr, which assumes valid map coordinates.
	if (!field_interaction::AutoRunCellAllowed(target.x, target.y, 0) ||
		!field_interaction::AutoRunCellAllowed(target.x, target.y, BASE_GetAttr(target.x, target.y)))
		return;
	m_vecMyNext = {target.x, target.y};
	// Reuse normal route validation, transition gates and packet throttling.
	// The same movement intent remains subject to server validation.
	m_pMyHuman->ClearSkillApproach();
	m_pMyHuman->GetRoute(m_vecMyNext, 0, 0);
	m_pTargetHuman = nullptr;
	m_pMyHuman->m_pMoveTargetHuman = nullptr;
	m_pTargetItem = nullptr;
	m_bMoveing = 1;
}

int TMFieldScene::UpdateTeleportPrompt()
{
	if (!m_pMyHuman)
		return 0;

	// This is the native 7.48 FUN_004776C3 portal slice: sample the cell,
	// normalize it to the four-unit portal table grid, then gate the prompt on
	// the stand motion and the 0x10 terrain attribute.
	const auto bAttr = BASE_GetAttr((int)m_pMyHuman->m_vecPosition.x,
		(int)m_pMyHuman->m_vecPosition.y);
	int nPosIndex = -1;
	const int x = (int)m_pMyHuman->m_vecPosition.x & 0xFFFC;
	const int y = (int)m_pMyHuman->m_vecPosition.y & 0xFFFC;

	for (int ll = 0; ll < _countof(g_TeleportTable); ++ll)
	{
		if (g_TeleportTable[ll].nX == x && g_TeleportTable[ll].nY == y)
		{
			nPosIndex = ll;
			break;
		}
	}
	const bool hasPortalIndex = nPosIndex >= 0 &&
		nPosIndex < static_cast<int>(_countof(g_TeleportTable));
	const bool hasLastPortal = m_nLastPotal >= 0 &&
		m_nLastPotal < static_cast<int>(_countof(g_TeleportTable));
	const auto messageAt = [](int index) -> char*
	{
		if (index < 0 || index >= static_cast<int>(_countof(g_pMessageStringTable)))
			return nullptr;
		return g_pMessageStringTable[index];
	};

	if (m_bTeleportMsg && m_nLastPotal != nPosIndex && m_pMessageBox && m_pMessageBox->m_dwMessage == 16)
    {
        if (m_pMessageBox->IsVisible()) CancelFieldConfirmation();
        m_bTeleportMsg = 0;
    }
    const bool isStanding = m_pMyHuman->m_eMotion == ECHAR_MOTION::ECMOTION_STAND01 ||
		m_pMyHuman->m_eMotion == ECHAR_MOTION::ECMOTION_STAND02;
	if (isStanding)
	{
		const int bLastAttr = m_bLastMyAttr;
		m_bLastMyAttr = bAttr;

		if ((bAttr & 0x10) && !m_bTeleportMsg)
		{
			if (!m_pMessageBox)
			{
				WYD748_DiagnosticsLog("teleport blocked x=%d y=%d attr=0x%02X index=%d messagebox=null\r\n",
					x, y, bAttr, nPosIndex);
			}
			else
			{
				bool deferPrompt = false;
				if (hasPortalIndex && hasLastPortal)
				{
					int GridX = g_TeleportTable[nPosIndex].nX / 64;
					int GridY = g_TeleportTable[nPosIndex].nY / 64;
					int LstGridX = g_TeleportTable[m_nLastPotal].nX / 64;
					int LstGridY = g_TeleportTable[m_nLastPotal].nY / 64;
					if ((GridX != LstGridX || GridY != LstGridY) && bLastAttr == bAttr)
					{
						m_nLastPotal = nPosIndex;
						deferPrompt = true;
					}
				}

				if (!deferPrompt && (int)m_pMyHuman->m_vecPosition.x > 1963 &&
					(int)m_pMyHuman->m_vecPosition.x < 1970 &&
					(int)m_pMyHuman->m_vecPosition.y > 1770 &&
					(int)m_pMyHuman->m_vecPosition.y < 1777)
				{
					char* pMessage = messageAt(160);
					if (m_pMessagePanel && pMessage)
					{
						m_pMessagePanel->SetMessage(pMessage, 3000);
						m_pMessagePanel->SetVisible(1, 1);
						m_bTeleportMsg = 1;
					}
				}
				else if (!deferPrompt)
				{
					if ((int)m_pMyHuman->m_vecPosition.x >= 2370 &&
						(int)m_pMyHuman->m_vecPosition.x <= 2411 &&
						(int)m_pMyHuman->m_vecPosition.y >= 1728 &&
						(int)m_pMyHuman->m_vecPosition.y <= 1759)
					{
						char* pMessage = messageAt(258);
						if (m_pMessagePanel && pMessage)
						{
							m_pMessagePanel->SetMessage(pMessage, 3000);
							m_pMessagePanel->SetVisible(1, 1);
							m_bTeleportMsg = 1;
						}
						return 1;
					}

					if (!m_pMessageBox->IsVisible())
					{
						if (m_bAirMove == 1)
							return 1;

						if (kefra_portal::IsPassagePromptCell(x, y) && !m_kefraPortal.IsOpen())
							return 1;

						m_nLastPotal = nPosIndex;

						// Hell Gate corridors have private, server-selected routes.
                        const bool corridor = x == 1756 && (y == 3616 || y == 3644 || y == 3672);
                        if (!hasPortalIndex && !corridor) return 1;
                        char szGoto[96]{}, szPrice[64]{};
                        char* pPrompt = messageAt(43);
                        if (hasPortalIndex)
                        {
                            const auto& route = g_TeleportTable[nPosIndex];
                            const bool pt = client_language::Session() == client_language::Language::Portuguese;
                            sprintf_s(szGoto, pt ? "Ir para %s?" : "Go to %s?", pt ? route.pt : route.en);
                            const char* cost = route.ticket ?
                                (pt ? "%d de ouro + 1 entrada" : "%d gold + 1 entry") :
                                (pt ? "%d de ouro" : "%d gold");
                            sprintf_s(szPrice, cost, route.nPrice);
                            pPrompt = szGoto;
                        }
                        if (pPrompt)
                        {
                            m_pMessageBox->SetMessage(pPrompt, 16, hasPortalIndex ? szPrice : nullptr);
                            m_pMyHuman->ClearSkillApproach();
							m_pMessageBox->SetVisible(1);
							m_bTeleportMsg = 1;
							WYD748_DiagnosticsLog("teleport prompt x=%d y=%d attr=0x%02X motion=%d index=%d visible=%d\r\n",
								x, y, bAttr, static_cast<int>(m_pMyHuman->m_eMotion),
								nPosIndex, m_pMessageBox->IsVisible());
						}
					}
				}
			}
		}
	}

	if (!(bAttr & 0x10))
	{
		// Leaving the portal tile rearms the native prompt for the next entry.
		m_bTeleportMsg = 0;
		if (m_pMessageBox && m_pMessageBox->IsVisible() == 1 &&
			m_pMessageBox->m_dwMessage == 16)
			m_pMessageBox->SetVisible(0);
	}

	return 0;
}

bool TMFieldScene::OfferRespawnPrompt(bool playerAction)
{
	if (!m_pMyHuman || !m_pMessageBox || !g_pObjectManager ||
		!death_motion::MayOfferRespawnPrompt(m_bRespawnPromptOffered, playerAction,
			m_dwLastTown != 0 || m_dwLastResurrect != 0))
		return false;
	POINT position{static_cast<LONG>(m_pMyHuman->m_vecPosition.x),
		static_cast<LONG>(m_pMyHuman->m_vecPosition.y)};
	if (!death_motion::CanOfferRespawnPrompt(g_pObjectManager->m_stMobData.CurrentScore.CurHP,
		m_pMyHuman->m_cDie == 1, m_pMyHuman->m_sFamCount != 0,
		m_pMyHuman->IsInTown() != 0, PtInRect(&CastleTownBounds, position) == 1,
		m_pMessageBox->IsVisible() != 0))
		return false;
	m_bRespawnPromptOffered = true;
	m_pMessageBox->SetMessage(g_pMessageStringTable[27], 11u, 0);
	m_pMessageBox->SetVisible(1);
	return true;
}

// Native FUN_004625DA: right click while dead opens message 227 with event 99
// when Resurrection is on the short-skill bar. Event 99 starts the 5 s request.
bool TMFieldScene::OfferResurrectionPrompt(unsigned int wParam)
{
	if (!m_pMyHuman || !m_pMessageBox || !g_pObjectManager)
		return false;
	if (!death_motion::CanOfferResurrectionPrompt(g_pObjectManager->m_stMobData.CurrentScore.CurHP,
		m_pMyHuman->m_cDie == 1, m_cResurrect != 0, (wParam & MK_CONTROL) != 0,
		m_pMessageBox->IsVisible() != 0, g_pObjectManager->m_cShortSkill,
		static_cast<int>(sizeof(g_pObjectManager->m_cShortSkill))))
		return false;
	m_pMessageBox->SetMessage(g_pMessageStringTable[227], death_motion::ResurrectionSkill, 0);
	m_pMessageBox->SetVisible(1);
	return true;
}

void TMFieldScene::SetRunMode()
{
	// A05-10: Kefra pushes and keys can arrive before the local actor exists.
	if (!m_pMyHuman)
		return;
	if (m_pMyHuman->m_cMount == 1 &&
		(m_pMyHuman->m_nMountSkinMeshType == 31 || m_pMyHuman->m_nMountSkinMeshType == 40 || m_pMyHuman->m_nMountSkinMeshType == 20 &&
		 m_pMyHuman->m_stMountLook.Mesh0 != 7 || m_pMyHuman->m_nMountSkinMeshType == 39))
	{
		g_bRunning = g_bRunning == 0;
		UpdateScoreUI();
	}
}

void TMFieldScene::MobStop(WydVECTOR3 vec)
{
	if (!m_pMyHuman || !g_pCurrentScene)
		return;
	int nTX = static_cast<int>(vec.x);
	int nTY = static_cast<int>(vec.z);
	int nX = static_cast<int>(m_pMyHuman->m_vecPosition.x);
	int nY = static_cast<int>(m_pMyHuman->m_vecPosition.y);

	if (nTX >= nX + 1)
		++nX;

	else if (nTX <= nX - 1)
		--nX;

	if (nTY >= nY + 1)
		++nY;

	else if (nTY <= nY - 1)
		--nY;

	int nSX = m_pMyHuman->m_LastSendTargetPos.x;
	int nSY = m_pMyHuman->m_LastSendTargetPos.y;

	char* pHeightMapData = (char*)g_pCurrentScene->m_HeightMapData;

	char cRouteBuffer[48]{};

	int nRet = BASE_GetRoute(nSX, nSY, &nX, &nY, cRouteBuffer, 12, pHeightMapData, 8);
	if (!nRet)
	{
		nX = nSX;
		nY = nSY;
	}

	int nStart = GroundGetMask(TMVector2{ (float)nSX, (float)nSY });
	int nEnd = GroundGetMask(TMVector2{ (float)nX, (float)nY });

	int nHeight{};

	if ((nEnd - nStart) <= 0)
		nHeight = nStart - nEnd;
	else
		nHeight = nEnd - nStart;

	if (nHeight > 30)
	{
		nRet = BASE_GetRoute(nSX, nSY, &nX, &nY, cRouteBuffer, 6, pHeightMapData, 8);

		if (!nRet)
		{
			nX = nSX;
			nY = nSY;
		}
	}
	if (nRet && g_bLastStop != MSG_Action_Stop_Opcode && !m_pMyHuman->m_cLastMoveStop)
	{
		m_vecMyNext.x = nX;
		m_vecMyNext.y = nY;
		m_pMyHuman->m_vecTargetPos.x = nX;
		m_pMyHuman->m_vecTargetPos.y = nY;

		m_pMyHuman->m_LastSendTargetPos = m_vecMyNext;

		MSG_Action stAction{};

		stAction.Header.ID = m_pMyHuman->m_dwID;
		stAction.PosX = nSX;
		stAction.PosY = nSY;
		stAction.Effect = 0;
		stAction.Header.Type = MSG_Action_Stop_Opcode;
		stAction.Speed = g_nMyHumanSpeed;
		stAction.TargetX = m_pMyHuman->m_LastSendTargetPos.x;
		stAction.TargetY = m_pMyHuman->m_LastSendTargetPos.y;

		for (int j = 0; j < 23; ++j)
			stAction.Route[j] = 0;

		m_stMoveStop.LastX = stAction.PosX;
		m_stMoveStop.LastY = stAction.PosY;
		m_stMoveStop.NextX = stAction.TargetX;
		m_stMoveStop.NextY = stAction.TargetY;

		SendPacket({reinterpret_cast<MSG_STANDARD*>(&stAction)->Type, reinterpret_cast<char*>(&stAction), sizeof(stAction)});

		m_pMyHuman->OnPacketEvent(MSG_Action_Stop_Opcode, (char*)&stAction);

		g_bLastStop = stAction.Header.Type;
	}

	m_pMyHuman->m_cLastMoveStop = 0;
	m_pMyHuman->m_dwOldMovePacketTime = g_pTimerManager->GetServerTime();
}

int TMFieldScene::OnPacketReqSummon(MSG_ReqSummon* pStd)
{
	if (!pStd || !m_pHelpSummon)
		return 0;
	pStd->Name[15] = 0;

	m_pHelpSummon->SetVisible(1);

	bounded_text::Copy(m_szSummoner, pStd->Name, sizeof(pStd->Name));
	return 1;
}

int TMFieldScene::OnPacketCancelSummon(MSG_STANDARD* pStd)
{
	if (m_pHelpSummon)
		m_pHelpSummon->SetVisible(0);
	return 1;
}

namespace
{
bool QueueAirMove(unsigned int characterId, int route, int mode)
{
	if (!g_pSocketManager || !IsValidAirMoveRouteIndex(route))
		return false;

	MSG_STANDARDPARM2 request{};
	request.Header.Type = MSG_AirMove_Start_Opcode;
	request.Header.ID = characterId;
	request.Parm1 = route;
	request.Parm2 = mode;
	if (!g_pSocketManager->AddMessage(reinterpret_cast<char*>(&request), sizeof(request)))
		return false;
	g_usLastPacketType = request.Header.Type;
	return true;
}
}

void TMFieldScene::AirMove_Main(unsigned int dwServerTime)
{
	using air_move_motion::Phase;
	if (m_airMovePhase != Phase::Idle && m_pMyHuman)
	{
		const float frameScale = air_move_motion::FrameScale(dwServerTime, m_dwAirMove_FrameTickTime);
		m_dwAirMove_FrameTickTime = dwServerTime;
		if (m_pMyHuman->m_cDie == 1 || m_pMyHuman->m_stScore.CurHP <= 0)
		{
			if (m_bAirMove)
				AirMove_End(AirMoveEndReason::Death);
			else
				m_airMovePhase = Phase::Idle;
			return;
		}
		if (m_bAirMove)
			m_pMyHuman->m_cHide = 0;

		switch (m_airMovePhase)
		{
		case Phase::Idle:
		case Phase::Arrived:
			break;
		case Phase::TakingOff:
		{
			// A03-04 family: wrap-safe phase timers.
			if (field_time::After(dwServerTime, m_dwAirMove_TickTime, 2800))
			{
				m_airMovePhase = Phase::Cruising;
				m_dwAirMove_TickTime = dwServerTime;
				return;
			}

			float fVal = sinf((WydToRadian(180) * ((float)(dwServerTime - m_dwAirMove_TickTime) / 15000.0f)) / 6.0f);
			if (fVal >= 0.3f)
				fVal = 0.3f;
			if (fVal < 0.0f)
				fVal = 0.0f;

			if (m_pMyHuman->m_pMount)
				m_pMyHuman->m_pMount->m_dwFPS = 15;
			m_pMyHuman->m_fHeight = m_pMyHuman->m_fHeight + air_move_motion::ScaleStep(fVal, frameScale);
		}
		break;
		case Phase::Cruising:
		{
			if (frameScale == 0.0f)
				return;

			int nRnd = rand() % 300;
			if (!field_time::Before(dwServerTime, m_dwAirMove_TickTime, static_cast<unsigned int>(nRnd) + 1000))
			{
				m_dwAirMove_TickTime = dwServerTime;
				m_bAirMove_Wing = m_bAirMove_Wing == 0;
			}

			float fVal = sinf((WydToRadian(180) * ((float)(dwServerTime - m_dwAirMove_TickTime) / 10000.0f)) / 6.0f) + ((float)nRnd / 8000.0f);
			if (m_bAirMove_Wing || m_pMyHuman->m_fHeight >= 14.0)
			{
				if (m_pMyHuman->m_fHeight > 8.0)
				m_pMyHuman->m_fHeight = m_pMyHuman->m_fHeight - air_move_motion::ScaleStep(fVal, frameScale);
			}
			else
				m_pMyHuman->m_fHeight = m_pMyHuman->m_fHeight + air_move_motion::ScaleStep(fVal, frameScale);

			const auto delta = AirMoveWaypointDelta(m_pMyHuman->m_vecPosition,
				g_pAirMoveRoute[m_nAirMove_Index][m_nAirMove_RouteIndex],
				air_move_motion::ScaleStep(m_fAirMove_Speed, frameScale));
			const float AddX = delta.x;
			const float AddY = delta.y;
			if (AddX != 0.0f || AddY != 0.0f)
			{
				m_pMyHuman->m_vecAirMove.x = m_pMyHuman->m_vecAirMove.x + AddX;
				m_pMyHuman->m_vecAirMove.y = m_pMyHuman->m_vecAirMove.y + AddY;

				float dPosX = (float)g_pAirMoveRoute[m_nAirMove_Index][m_nAirMove_RouteIndex].nX - m_pMyHuman->m_vecPosition.x;
				float dPosY = (float)g_pAirMoveRoute[m_nAirMove_Index][m_nAirMove_RouteIndex].nY - m_pMyHuman->m_vecPosition.y;

				if (fabsf(dPosX) + fabsf(dPosY) < 70.0f
					&& !HasNextAirMoveWaypoint(g_pAirMoveRoute[m_nAirMove_Index], m_nAirMove_RouteIndex))
				{
					if (m_fAirMove_Speed >= 0.2f)
						m_fAirMove_Speed -= air_move_motion::ScaleStep(
							sinf((m_fAirMove_Speed * 0.0023f) * WydToRadian(180)), frameScale);
				}
				else if (m_fAirMove_Speed <= 0.69999999f)
					m_fAirMove_Speed += air_move_motion::ScaleStep(
						sinf((m_fAirMove_Speed * 0.0049999999f) * WydToRadian(180)), frameScale);

				if (m_pMyHuman->m_pMount)
					m_pMyHuman->m_pMount->m_dwFPS = 15 - (int)(m_fAirMove_Speed * 2.0f);

				m_pMyHuman->m_fWantAngle = atan2f(dPosX, dPosY) + WydToRadian(90);
			}
			else if (HasNextAirMoveWaypoint(g_pAirMoveRoute[m_nAirMove_Index], m_nAirMove_RouteIndex))
			{
				++m_nAirMove_RouteIndex;
				m_vecAirMove_Dest.x = (float)g_pAirMoveRoute[m_nAirMove_Index][m_nAirMove_RouteIndex].nX;
				m_vecAirMove_Dest.y = (float)g_pAirMoveRoute[m_nAirMove_Index][m_nAirMove_RouteIndex].nY;
				m_dwAirMove_TickTime = dwServerTime;
			}
			else
			{
				m_airMovePhase = Phase::Landing;
				m_dwAirMove_TickTime = dwServerTime;
			}
		}
		break;
		case Phase::Landing:
		{
			const float terrainHeight = m_pMyHuman->m_fWantHeight;
			if (field_time::After(dwServerTime, m_dwAirMove_TickTime, 2800))
			{
				m_pMyHuman->m_fHeight = terrainHeight;
				m_airMovePhase = Phase::Finishing;
				m_dwAirMove_TickTime = dwServerTime;
				return;
			}

			float fVal = sinf((WydToRadian(180) * ((float)(dwServerTime - m_dwAirMove_TickTime) / 15000.0f)) / 6.0f);
			if (m_pMyHuman->m_pMount)
				m_pMyHuman->m_pMount->m_dwFPS = 15;
			m_pMyHuman->m_fHeight = air_move_motion::LandingHeight(
				m_pMyHuman->m_fHeight, terrainHeight, fVal, frameScale);
		}
		break;
		case Phase::Finishing:
		{
			AirMove_End();
		}
		break;
		}
	}
}

bool TMFieldScene::AirMove_Start(int nIndex)
{
	if (!m_pMyHuman || !m_pEffectContainer || m_bAirMove ||
		m_pMyHuman->m_cDie == 1 || m_pMyHuman->m_stScore.CurHP <= 0)
		return false;
	if (!QueueAirMove(m_pMyHuman->m_dwID, nIndex, kAirMoveStartMode))
		return false;

	m_vecAirMove_Origin = m_pMyHuman->m_vecPosition;
	if (IsHelpExtensionVisible())
		SetHelpPanelVisible(false);
	m_airMovePhase = air_move_motion::Phase::TakingOff;
	m_bAirMove = 1;
	m_eOldMotion = m_pMyHuman->m_eMotion;
	m_nOldMountSkinMeshType = m_pMyHuman->m_nMountSkinMeshType;
	m_stOldAirMoveMountLook = m_pMyHuman->m_stMountLook;
	// A15-11: UpdateMount forces m_cMount = 1 for the flight mesh; keep the
	// rider state so a dismounted rider does not end the flight mounted.
	m_cOldAirMoveMount = m_pMyHuman->m_cMount;

	m_pMyHuman->UpdateMount();
	UpdateMountHealthUI();
	m_pMyHuman->m_bIgnoreHeight = 1;
	m_dwAirMove_TickTime = g_pTimerManager->GetServerTime();
	m_dwAirMove_FrameTickTime = m_dwAirMove_TickTime;
	m_pMyHuman->m_vecAirMove.x = 0.0f;
	m_pMyHuman->m_vecAirMove.y = 0.0f;

	auto pParticle = new TMEffectParticle(TMVector3(m_pMyHuman->m_vecPosition.x, m_pMyHuman->m_fHeight + 1.0f, m_pMyHuman->m_vecPosition.y),
		1, 10, 3.0f, 0, 1, 56, 1.0f, 1, TMVector3(0.0f, 0.0f, 0.0f), 1000);

	m_pEffectContainer->AddChild(pParticle);

	m_vecAirMove_Dest.x = (float)g_pAirMoveRoute[nIndex][0].nX;
	m_vecAirMove_Dest.y = (float)g_pAirMoveRoute[nIndex][0].nY;

	m_nAirMove_Index = nIndex;
	m_nAirMove_RouteIndex = 0;
	m_fAirMove_Speed = 0.2f;
	return true;
}

void TMFieldScene::AirMove_End(AirMoveEndReason reason)
{
	if (m_pMyHuman && m_bAirMove)
	{
		const bool externalTeleport = reason == AirMoveEndReason::ExternalTeleport;
		const bool interruptedByDeath = !externalTeleport &&
			(reason == AirMoveEndReason::Death || m_pMyHuman->m_cDie == 1 ||
				m_pMyHuman->m_stScore.CurHP <= 0);
		// Keep completion pending until the queue accepts it. The server
		// publishes the authoritative position after it handles the request.
		if (!interruptedByDeath && !externalTeleport &&
			!QueueAirMove(m_pMyHuman->m_dwID, m_nAirMove_Index, kAirMoveEndMode))
			return;

		if (interruptedByDeath)
			CancelAirMoveAtOrigin(m_pMyHuman->m_vecPosition,
				m_pMyHuman->m_vecAirMove, m_vecAirMove_Origin);
		else if (externalTeleport)
			DiscardAirMoveDelta(m_pMyHuman->m_vecAirMove);
		else
			ConsumeAirMoveDelta(m_pMyHuman->m_vecPosition, m_pMyHuman->m_vecAirMove);
		m_airMovePhase = interruptedByDeath || externalTeleport
			? air_move_motion::Phase::Idle : air_move_motion::Phase::Arrived;
		m_bAirMove = 0;

		if (m_nOldMountSkinMeshType <= 0)
		{
			SAFE_DELETE(m_pMyHuman->m_pMount);
			m_pMyHuman->m_cMount = 0;
			m_pMyHuman->m_nMountSkinMeshType = 0;
		}
		else
		{
			RestoreAirMoveMountVisual(m_pMyHuman->m_nMountSkinMeshType,
				m_pMyHuman->m_stMountLook, m_nOldMountSkinMeshType,
				m_stOldAirMoveMountLook);
			m_nOldMountSkinMeshType = -1;
			// m_bAirMove is already 0, so UpdateMount rebuilds the saved rider
			// state; with m_cMount 0 it deletes the flight mesh only (A15-11).
			m_pMyHuman->m_cMount = m_cOldAirMoveMount;
			m_pMyHuman->UpdateMount();
		}

		UpdateMountHealthUI();
		m_pMyHuman->m_bIgnoreHeight = 0;
		m_dwAirMove_TickTime = 0;
		m_dwAirMove_FrameTickTime = 0;
		if (interruptedByDeath)
		{
			const auto& origin = m_pMyHuman->m_vecPosition;
			m_pMyHuman->InitPosition(origin.x,
				static_cast<float>(GroundGetMask(origin)) * 0.1f, origin.y);
			return;
		}
		if (externalTeleport)
			return;
		UpdateMyHuman();
		if (m_pMyHuman->m_cDie != 1 && m_pMyHuman->m_stScore.CurHP > 0)
			m_pMyHuman->SetAnimation(m_eOldMotion, 1);

		if (m_pEffectContainer)
		{
			auto pParticle = new TMEffectParticle(TMVector3(m_pMyHuman->m_vecPosition.x, m_pMyHuman->m_fHeight + 1.0f, m_pMyHuman->m_vecPosition.y),
				1, 10, 3.0f, 0, 1, 56, 1.0f, 1, TMVector3(0.0f, 0.0f, 0.0f), 1000);
			m_pEffectContainer->AddChild(pParticle);
		}
	}
}

int TMFieldScene::AirMove_ShowUI(bool bShow)
{
    travel_selection::Reset(m_pPotalList, m_pControlContainer ?
        static_cast<SButton*>(m_pControlContainer->FindControl(12546)) : nullptr);
    if (bShow && m_stPotalItem.Header.ID)
        CancelPortalSelection();
	auto pPotalPanel = m_pPotalPanel;
	if (!pPotalPanel)
		return 0;

	if (bShow == 1)
	{
		// The compact 7.48 bootstrap does not run InitBoard.  A partially
		// populated resource must not open an empty modal or dereference text.
		if (!m_pPotalList || !m_pPotalText || !m_pQuestList[0] || !m_pQuestList[1])
		{
			pPotalPanel->SetVisible(0);
			m_bAirmove_ShowUI = false;
			return 0;
		}
		LoadMsgText3(m_pQuestList[0], (char*)"UI\\QuestSubjects.txt", 400, 0);
		LoadMsgText3(m_pQuestList[1], (char*)"UI\\QuestSubjects2.txt", 400, 0);
		if (m_pQuestList[2])
			LoadMsgText3(m_pQuestList[2], (char*)"UI\\QuestSubjects3.txt", 400, 0);
		if (m_pQuestList[3])
			LoadMsgText3(m_pQuestList[3], (char*)"UI\\QuestSubjects4.txt", 400, 0);
		if (!m_pQuestList[0]->m_pItemList[0] ||
			!m_pQuestList[0]->m_pItemList[1] ||
			!m_pQuestList[0]->m_pItemList[6])
		{
			pPotalPanel->SetVisible(0);
			m_bAirmove_ShowUI = false;
			return 0;
		}
		const char* place0 = m_pQuestList[0]->m_pItemList[0]->GetText();
		const char* place1 = m_pQuestList[0]->m_pItemList[1]->GetText();
		const char* place2 = m_pQuestList[0]->m_pItemList[6]->GetText();
		if (!place0 || !*place0 || !place1 || !*place1 || !place2 || !*place2)
		{
			pPotalPanel->SetVisible(0);
			m_bAirmove_ShowUI = false;
			return 0;
		}

		if (m_pMyHuman)
			m_pMyHuman->ClearSkillApproach();
		pPotalPanel->SetVisible(1);
		if (m_pSkillPanel && m_pSkillPanel->m_bVisible == 1)
			SetVisibleSkill();
		if (m_pCPanel && m_pCPanel->m_bVisible == 1)
			SetVisibleCharInfo();
		if (m_pCargoPanel && m_pCargoPanel->m_bVisible == 1)
			SetVisibleCargo(0);
		if (m_pAutoTrade && m_pAutoTrade->m_bVisible == 1)
			SetVisibleAutoTrade(0, 0);
		if (m_pInvenPanel && m_pInvenPanel->m_bVisible == 1)
			SetVisibleInventory();
		if (m_pShopPanel && m_pShopPanel->m_bVisible == 1)
			SetVisibleShop(0);

		m_pPotalText->SetText(g_pMessageStringTable[378], 0);
		m_pPotalText->SetTextColor(0xFFFFFFFF);
		if (m_pPotalText1)
			m_pPotalText1->SetText(g_pMessageStringTable[380], 0);
		if (m_pPotalText2)
			m_pPotalText2->SetText(g_pMessageStringTable[379], 0);
		if (m_pPotalText3)
			m_pPotalText3->SetText(g_pMessageStringTable[381], 0);

		char strAirMoveList[10][256]{};

		char strAirMovePlaceName[10][64]{};
		sprintf_s(strAirMovePlaceName[0], "%.18s", place0 + 1);
		sprintf_s(strAirMovePlaceName[1], "%.18s", place1 + 1);
		sprintf_s(strAirMovePlaceName[2], "%.18s", place2 + 1);
		sprintf_s(strAirMovePlaceName[3], "%.18s", g_pMessageStringTable[212]);
		sprintf_s(strAirMovePlaceName[4], "%.18s", g_pMessageStringTable[218]);

		for (int i = 0; i < 5; ++i)
		{
			while (1)
			{
				if (strlen(strAirMovePlaceName[i]) >= 18)
					break;

				strcat(strAirMovePlaceName[i], " ");
			}
		}

		for (int i = 0; i < 5; ++i)
			sprintf(strAirMoveList[i], "FFFFFF    %04d %04d  %s               %d", AirMoveDestinations[i].nX, AirMoveDestinations[i].nY, strAirMovePlaceName[i], 0);

		m_pPotalList->Empty();
		for (int j = 0; j < 5; ++j)
		{
			char szTemp[256]{};
			sprintf(szTemp, "%s", strAirMoveList[j]);

			char szCol[7]{};
			strncpy(szCol, szTemp, 6u);

			unsigned int dwCol = 0;
			sscanf(szCol, "%x", &dwCol);

			auto szRet = strstr(szTemp, "\n");
			if (szRet)
				szRet[0] = 0;

			char szText[256]{};
			sprintf(szText, "%s", &szTemp[6]);

			auto pItem = new SListBoxItem(
				szText,
				dwCol | 0xFF000000,
				0.0f,
				0.0f,
				m_pPotalList->m_nWidth,
				16.0f,
				0,
				0x77777777,
				1,
				0);

			m_pPotalList->AddItem(pItem);
		}

		if (m_pPotalList->m_pScrollBar)
			m_pPotalList->m_pScrollBar->SetCurrentPos(0);
	}
	else
		pPotalPanel->SetVisible(0);

	m_bAirmove_ShowUI = bShow;

	return 1;
}
