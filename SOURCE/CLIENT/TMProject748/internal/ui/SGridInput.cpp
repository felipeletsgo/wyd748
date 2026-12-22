#include "pch.h"
#include "UnsupportedItemFeatures.h"
// SGridControl split by responsibility; see SGrid.cpp for the grid model.
#include "SGrid.h"
#include "GridInsertion.h"
#include "GridItemPresentation.h"
#include "GridInputPolicy.h"
#include "../application/NativeVolatileRoutes.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "ClientDiagnostics.h"
#include "SGridSupport.h"
#include "../application/ItemShortcutPolicy.h"
#include "../app/scenes/InventoryCellSlots.h"
#include "../app/scenes/FieldActionPolicy.h"
#include "../application/SkillRequestPolicy.h"
#include "../application/FieldCoinInputPolicy.h"


int SGridControl::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	// The 7.48 compatibility initializer materializes real selectable
	// inventory/equipment/shop grids and binds the native description panel.
	// Let those grids use the common hover, drag and click pipeline; suppressing
	// this callback made every item and NPC shop appear visually empty/inert.
	if (!m_bSelectEnable)
		return 0;
	if (g_pObjectManager->m_stMobData.CurrentScore.CurHP <= 0)
		return 0;
	if (!m_bEnable)
		return 0;

	// FrameMove2 draws cells with a float cell size; the hit test must use the
	// same geometry or Carry (215 x 167, 9 x 7) clicks select the next cell (A26-02).
	int nCellVWidth = grid_cell_geometry::LegacyCellSize(m_nWidth, m_nColumnGridCount);
	int nCellVHeight = grid_cell_geometry::LegacyCellSize(m_nHeight, m_nRowGridCount);
	int nCellX = grid_cell_geometry::CellAt((float)nX - m_nPosX, m_nWidth, m_nColumnGridCount);
	int nCellY = grid_cell_geometry::CellAt((float)nY - m_nPosY, m_nHeight, m_nRowGridCount);
	int bPtInRect = PointInRect(nX, nY, m_nPosX, m_nPosY, m_nWidth, m_nHeight);
	bool bClick = false;

	if (bPtInRect && m_dwControlID == TMG_CARGO_GRID &&
		inventory_cell_slots::CargoSlot(true, nCellX, nCellY) < 0)
	{
		for (int i = 0; i < m_nNumItem; ++i)
			if (m_pItemList[i])
				m_pItemList[i]->m_bOver = 0;
		m_dwEnableColor = 0;
		if (auto* description = g_pCurrentScene->m_pDescPanel)
			description->SetVisible(0);
		return 1;
	}

	if (!bPtInRect)
	{
		for (int i = 0; i < m_nNumItem; ++i)
			if (m_pItemList[i])
				m_pItemList[i]->m_bOver = 0;
	}

	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	const bool storageGrid = pFScene && (this == pFScene->m_pGridInv || this == pFScene->m_pCargoGrid);
	const bool equipmentGrid = m_eGridType == TMEGRIDTYPE::GRID_DEFAULT &&
		CheckType(m_eItemType, m_eGridType) == 0 &&
		item_shortcuts::ValidSlot(0, CheckPos(m_eItemType));
	const bool warehouseOpen = pFScene && pFScene->m_pCargoPanel &&
		pFScene->m_pCargoPanel->IsVisible() && TMFieldScene::m_dwCargoID != 0;
	const auto shortcut = item_shortcuts::Resolve(dwFlags, wParam, bPtInRect != 0,
		g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND && !g_pCursor->m_pAttachedItem,
		storageGrid, equipmentGrid, warehouseOpen);
	if (shortcut == item_shortcuts::Action::ReservePress)
		return 1; // Do not use a consumable or attach a drag source on press.
	if (shortcut == item_shortcuts::Action::Warehouse)
	{
		automove(nCellX, nCellY);
		return 1;
	}
	if (dwFlags == 513)
	{
		int extractedResult{};
		if (bPtInRect && pFScene && this == pFScene->m_pGridInv &&
			m_eGridType == TMEGRIDTYPE::GRID_DEFAULT && g_pEventTranslator && g_pEventTranslator->m_bShift &&
			g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND && !g_pCursor->m_pAttachedItem)
		{
			const auto split = OnShiftLeftButtonDown(bPtInRect, nCellX, nCellY, pFScene, extractedResult);
			return split == ExtractedFlow::Return ? extractedResult : 1;
		}
		const ExtractedFlow extractedFlow = OnLeftButtonDown(bClick, bPtInRect, nCellX, nCellY, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}

	else if (dwFlags == 514)
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = OnLeftButtonUp(bPtInRect, nCellVHeight, nCellVWidth, nCellX, nCellY, pFScene, wParam, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}
	if (!bClick && dwFlags == 512)
	{
		int nRet = MouseOver(nCellX, nCellY, bPtInRect);
		if (nRet == 1 && bPtInRect)
			UpdateDescPanelHeight();
		if (nRet != 2)
			return nRet;
	}
	else if (dwFlags == 516)
	{
		RButton(nCellX, nCellY, bPtInRect);
	}
	else if (!bClick && dwFlags == 517 && bPtInRect && g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND &&
		(m_eGridType == TMEGRIDTYPE::GRID_CARGO || m_eGridType == TMEGRIDTYPE::GRID_DEFAULT))
	{
		// Right-button release uses the same native grid regardless of visual row;
		// there are no 7.59 bag pages to unlock in the 7.48 control topology.
		if (!pFScene || !pFScene->m_pMyHuman)
			return 0;

		auto pItem = SelectItem(nCellX, nCellY);

		if (shortcut != item_shortcuts::Action::Equipment)
			return 0;
		// Cargo must pass through Carry; the authoritative 7.48 server rejects
		// direct warehouse/equipment swaps.
		if (m_eGridType == TMEGRIDTYPE::GRID_CARGO || this == pFScene->m_pCargoGrid)
			return 1;

		if (pItem)
		{
			if (pItem->m_GCObj.dwColor != 0xFFFF0000)
			{
				unsigned int NewItemPos = BASE_GetItemAbility(pItem->m_pItem, 17);
				int NewItemPosConv;
				for (NewItemPosConv = 0; ; ++NewItemPosConv)
				{
					NewItemPos /= 2;
					if (!NewItemPos)
						break;
				}

				NewItemPos = BASE_GetItemAbility(pItem->m_pItem, 17);
				if (NewItemPos <= 1)
					return 1;

				int sDestType = CheckType(pItem->m_pGridControl->m_eItemType, pItem->m_pGridControl->m_eGridType);
				int sDestPos = CheckPos(pItem->m_pGridControl->m_eItemType);
				int nAX = pItem->m_nCellIndexX;
				int nAY = pItem->m_nCellIndexY;
				auto pMobData = &g_pObjectManager->m_stMobData;
				const int sourceSlot = sDestPos == -1
					? WYD748_ResolveWireSlot(pFScene, this, static_cast<short>(sDestType), nAX, nAY)
					: sDestPos;
				if (pItem->m_pGridControl != this || !item_shortcuts::ValidSlot(sDestType, sourceSlot))
					return 1;

				if (sDestPos == -1)
				{
					if (!BASE_CanEquip(pItem->m_pItem, &pMobData->CurrentScore, sDestPos, pMobData->Equip[0].sIndex, pMobData->Equip,
						g_pObjectManager->SelectedCharFaceIndex(), pMobData->HasSoulSkill()))
						return 1;

					if (NewItemPos >= 64 && NewItemPos <= 192)
					{
						STRUCT_ITEM itemL{};
						STRUCT_ITEM itemR{};

						itemL.sIndex = g_pCurrentScene->m_pMyHuman->m_sLeftIndex;
						itemR.sIndex = g_pCurrentScene->m_pMyHuman->m_sRightIndex;
						unsigned int nWeaponLPos = BASE_GetItemAbility(&itemL, 17);
						unsigned int nWeaponRPos = BASE_GetItemAbility(&itemR, 17);


						if (nWeaponLPos == 64 && nWeaponRPos == 128 && NewItemPos != 128)
							NewItemPosConv = 6;
						if (nWeaponLPos == 64 && NewItemPos == 192)
							NewItemPosConv = 6;
						if (nWeaponLPos == 192 && nWeaponRPos == 192 && NewItemPos != 128 && NewItemPos != 192)
							return 1;
						if (nWeaponRPos == 128 && NewItemPosConv == 7)
							NewItemPosConv = 6;

						if (!BASE_CanEquip(pItem->m_pItem, &pMobData->CurrentScore,	6, pMobData->Equip[0].sIndex, pMobData->Equip,
							g_pObjectManager->SelectedCharFaceIndex(), pMobData->HasSoulSkill()) &&
							NewItemPos != 128)
						{
							return 1;
						}
					}

					MSG_SwapItem stSwapItem{};
					if (!item_shortcuts::ValidSlot(0, NewItemPosConv))
						return 1;
					stSwapItem.Header.ID = g_pObjectManager->m_dwCharID;
					stSwapItem.Header.Type = MSG_SwapItem_Opcode;
					stSwapItem.SourType = 0;
					stSwapItem.SourPos = NewItemPosConv;
					stSwapItem.DestType = sDestType;
					stSwapItem.TargetID = TMFieldScene::m_dwCargoID;

					// Native 7.48 serializes Carry cells as x + 9*y.
					stSwapItem.DestPos = sDestType ? nAX + 9 * nAY : sDestPos;

					if (stSwapItem.DestPos != stSwapItem.SourPos || stSwapItem.SourType != stSwapItem.DestType)
					{
						SendOneMessage((char*)&stSwapItem, 20);
						pFScene->m_pMouseOverHuman = 0;
					}
					return 1;
				}

				IVector2 vecGrid{};

				auto pMyGrid = pFScene->m_pGridInv;
				if (!pMyGrid)
					return 1;

				int nGridIndex = BASE_GetItemAbility(pItem->m_pItem, 33);
				if (nGridIndex > 7 || nGridIndex < 0)
					nGridIndex = 0;

				vecGrid = pMyGrid->CanAddItemInEmpty(g_pItemGridXY[nGridIndex][0], g_pItemGridXY[nGridIndex][1]);
				if (vecGrid.x == -1 || !item_shortcuts::ValidSlot(1,
					pFScene->GetCarrySlotForCell(pMyGrid, vecGrid.x, vecGrid.y)))
					return 1;

				MSG_SwapItem Msg{};
				Msg.Header.ID = g_pObjectManager->m_dwCharID;
				Msg.Header.Type = MSG_SwapItem_Opcode;
				Msg.SourType = 1;
				// The 7.48 server contract consumes the one-grid Carry slot directly.
				Msg.SourPos = vecGrid.x + 9 * vecGrid.y;
				Msg.DestType = sDestType;
				Msg.DestPos = sDestPos;
				Msg.TargetID = TMFieldScene::m_dwCargoID;

				if ((unsigned char)sDestPos != (unsigned char)Msg.SourPos || Msg.SourType != Msg.DestType)
				{
					SendOneMessage((char*)&Msg, 20);
					pFScene->m_pMouseOverHuman = nullptr;
				}
				return 1;
			}
		}
	}

	return shortcut == item_shortcuts::Action::Equipment ? 1 : 0;
}

// Extracted from SGridControl::OnMouseEvent; behavior is unchanged.
ExtractedFlow SGridControl::OnLeftButtonDown(bool& bClick, int& bPtInRect, int& nCellX, int& nCellY, int& extractedResult)
{
	if (const auto* attached = g_pCursor->m_pAttachedItem)
	{
		if (attached->m_nCellIndexX < 0 || attached->m_nCellIndexX > 16 ||
			attached->m_nCellIndexY < 0 || attached->m_nCellIndexY > 16)
		{
			{ extractedResult = 0; return ExtractedFlow::Return; }
		}
	}
	// Keep the outer click state used by the common event tail.  The previous
	// redeclaration changed only a temporary and made the press look unhandled.
	bClick = true;
	if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND && bPtInRect)
	{
		const bool buyGrid = m_eGridType == TMEGRIDTYPE::GRID_SHOP ||
			m_eGridType == TMEGRIDTYPE::GRID_SKILLM || m_eGridType == TMEGRIDTYPE::GRID_TRADEMY2;
		const auto now = buyGrid ? g_pTimerManager->GetServerTime() : 0u;
		if (buyGrid && m_lastBuyTime && field_time::Before(now, *m_lastBuyTime, 500))
			{ extractedResult = 0; return ExtractedFlow::Return; }

		// The 7.48 AutoTrade customer grid buys with the ordinary left click.
		// Route that intent through TradeItem so it emits MSG_ReqBuy instead of
		// falling into the NPC-shop BuyItem path or the trade-grid blacklist.
		if (m_eGridType == TMEGRIDTYPE::GRID_TRADEMY2)
		{
			const int nHandled = TradeItem(nCellX, nCellY);
			if (nHandled)
				m_lastBuyTime = now;
			{ extractedResult = nHandled; return ExtractedFlow::Return; }
		}



		if (m_eGridType == TMEGRIDTYPE::GRID_TRADENONE || m_eGridType == TMEGRIDTYPE::GRID_TRADEMY ||
			m_eGridType == TMEGRIDTYPE::GRID_TRADEOP || m_eGridType == TMEGRIDTYPE::GRID_TRADEINV ||
			m_eGridType == TMEGRIDTYPE::GRID_TRADEINV2
			|| m_eGridType == TMEGRIDTYPE::GRID_TRADEINV3)
		{
			{ extractedResult = 0; return ExtractedFlow::Return; }
		}
		if (buyGrid)
		{
			BuyItem(nCellX, nCellY);
			m_lastBuyTime = now;
		}
	}
	return ExtractedFlow::Next;
}

// Extracted from SGridControl::OnMouseEvent; behavior is unchanged.
ExtractedFlow SGridControl::OnLeftButtonUp(int& bPtInRect, int& nCellVHeight, int& nCellVWidth, int& nCellX, int& nCellY, TMFieldScene*& pFScene, unsigned int& wParam, int& extractedResult)
{
	if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND)
	{
		if (bPtInRect)
		{
			if (m_eGridType == TMEGRIDTYPE::GRID_SKILLB)
			{
				g_pCurrentScene->m_pControlContainer->SetFocusedControl(nullptr);
				if (nCellX >= 9)
					pFScene->OnKeyShortSkill(48, 0);
				else
					pFScene->OnKeyShortSkill(nCellX + 49, 0);
				{ extractedResult = 1; return ExtractedFlow::Return; }
			}

			if (m_eGridType == TMEGRIDTYPE::GRID_TRADENONE || m_eGridType == TMEGRIDTYPE::GRID_TRADEOP)
				{ extractedResult = 1; return ExtractedFlow::Return; }

			int nRet = TradeItem(nCellX, nCellY);
			if (nRet != 2)
				{ extractedResult = nRet; return ExtractedFlow::Return; }
			g_pCursor->m_pAttachedItem = nullptr;
		}
	}
	else if (bPtInRect)
	{
		if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_PICKUP && !SGridControl::m_pLastAttachedItem)
		{
			if (g_pCursor->m_pAttachedItem)
			{
				int nRet = SellItem(nCellX, nCellY, 514, wParam);
				if (nRet != 2)
					{ extractedResult = nRet; return ExtractedFlow::Return; }
			}
		}
	}
	if (bPtInRect && g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_PICKUP &&
		SGridControl::m_pLastAttachedItem && g_pCursor->m_pAttachedItem)
	{
		// WYD 7.48 exposes one contiguous Carry grid; page-unlock items belong to
		// the later client and must never prevent a native inventory drop target.
		STRUCT_ITEM dst{};
		SwapItem(nCellX, nCellY, nCellVWidth, nCellVHeight, &dst);
	}
	return ExtractedFlow::Next;
}

ExtractedFlow SGridControl::OnShiftLeftButtonDown(int& bPtInRect, int& nCellX, int& nCellY, TMFieldScene*& pFScene, int& extractedResult)
{
	if (!pFScene || !pFScene->m_pControlContainer)
		{ extractedResult = 0; return ExtractedFlow::Return; }
	// Mouse events are broadcast to visible controls. Only the clicked
	// Carry grid may select a split source; rounded cell coordinates alone
	// do not prove that the pointer is inside this grid.
	if (!bPtInRect || this != pFScene->m_pGridInv || m_eGridType != TMEGRIDTYPE::GRID_DEFAULT)
		{ extractedResult = 0; return ExtractedFlow::Return; }
	auto pText = (SText*)pFScene->m_pControlContainer->FindControl(65888);
	auto pEdit = (SEditableText*)pFScene->m_pControlContainer->FindControl(65889);
	auto pInputGold = (SPanel*)pFScene->m_pControlContainer->FindControl(65885);
	if (!pText || !pEdit || !pInputGold)
		{ extractedResult = 0; return ExtractedFlow::Return; }
	// This shared prompt may already own a price, quantity, or gold intent.
	if (pInputGold->IsVisible())
		{ extractedResult = 0; return ExtractedFlow::Return; }
	auto pItem = SelectItem(nCellX, nCellY);
	if (pFScene->GetCarrySplitSlot(pItem) < 0 || BASE_GetItemAmount(pItem->m_pItem) <= 1)
		{ extractedResult = 0; return ExtractedFlow::Return; }

	pItem->m_GCObj.dwColor = 0xFFFF00FF;

	pFScene->m_nCoinMsgType = 12;
	pFScene->m_nLastAutoTradePos = -1;
	pText->SetText(const_cast<char*>(grid_item_presentation::SplitCaption(g_UIString[241])), 0);

	pFScene->m_pControlContainer->SetFocusedControl(pEdit);

	memset(pEdit->m_strComposeText, 0, sizeof(pEdit->m_strComposeText));
	pEdit->SetText((char*)"");
	pEdit->m_nMaxStringLen = coin_input::kMaxWireAmountDigits;
	pInputGold->SetVisible(1);

	SGridControl::m_pSellItem = pItem;
	return ExtractedFlow::Next;
}


int SGridControl::OnKeyDownEvent(unsigned int iKeyCode)
{
	if (!m_bEnable)
		return 0;

	if (iKeyCode == '.' && m_eGridType == TMEGRIDTYPE::GRID_SKILLB)
	{
		auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
		if (!pScene || !pScene->m_pMyHuman || !pScene->m_pControlContainer ||
			pScene->m_pControlContainer->m_pFocusControl)
			return 0;

		int nDelIndex = -1;
		for (int i = 0; i < 10; ++i)
		{
			auto pItem = GetItem(i, 0);
			if (pItem && (pItem->m_GCObj.nTextureSetIndex == 200 || pItem->m_GCObj.nTextureSetIndex == 2))
			{
				nDelIndex = i;
				auto pReturnItem = PickupItem(i, 0);
				if (g_pCursor->m_pAttachedItem && g_pCursor->m_pAttachedItem == pReturnItem)
					g_pCursor->m_pAttachedItem = 0;

				if (pReturnItem)
					delete pReturnItem;

				break;
			}
		}

		// The page comes from this grid, as in SellItemOnSkillBelt. A selection on
		// the other page must not clear this page's tenth slot (A26-03).
		const int nShortcut = skill_belt_delete::ShortcutIndex(nDelIndex,
			this == pScene->m_pGridSkillBelt3);
		if (nShortcut < 0)
			return 0;
		g_pObjectManager->m_cShortSkill[nShortcut] = -1;

		MSG_FormBarV1 stSetShortSkill{};
		stSetShortSkill.Revision = pScene->m_formRevision;
		stSetShortSkill.Header.ID = pScene->m_pMyHuman->m_dwID;
		stSetShortSkill.Header.Type = MSG_FormBarV1_Opcode;
		memcpy(stSetShortSkill.Skill, g_pObjectManager->m_cShortSkill, sizeof(stSetShortSkill.Skill));

		for (int ia = 0; ia < 20; ++ia)
		{
			if (stSetShortSkill.Skill[ia] >= 0 && stSetShortSkill.Skill[ia] < 96)
			{
				stSetShortSkill.Skill[ia] -= 24 * g_pObjectManager->m_stMobData.Class;
			}
			else if (stSetShortSkill.Skill[ia] >= 105 && stSetShortSkill.Skill[ia] < 153)
			{
				stSetShortSkill.Skill[ia] -= 12 * g_pObjectManager->m_stMobData.Class;
			}
		}

		SendPacket({reinterpret_cast<MSG_STANDARD*>(&stSetShortSkill)->Type, reinterpret_cast<char*>(&stSetShortSkill), sizeof(stSetShortSkill)});
		pScene->UpdateSkillBelt();
	}

	return 0;
}

void SGridControl::RButton(int nCellX, int nCellY, int bPtInRect)
{
	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);

	if (!pFScene || !pFScene->m_pMyHuman)
		return;

	auto pMyHuman = pFScene->m_pMyHuman;

	if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND && bPtInRect == 1 &&
		m_dwControlID >= G_SKILL_SEC1_1 && m_dwControlID <= G_SKILL_SEC3_8 &&
		pMyHuman->m_eMotion != ECHAR_MOTION::ECMOTION_WALK &&
		pMyHuman->m_eMotion != ECHAR_MOTION::ECMOTION_RUN)
	{
		auto pItem = GetAtItem(0, 0);
		if (!pItem || !pItem->m_pItem)
			return;

		unsigned int dwServerTime = g_pTimerManager->GetServerTime();

		int cSkillIndex = pItem->m_pItem->sIndex - 0x1388;
		if (cSkillIndex >= 0 && cSkillIndex < 248 &&
			IsValidClassSkill(cSkillIndex) &&
			(!g_pSpell[cSkillIndex].TargetType || g_pSpell[cSkillIndex].TargetType == 2) &&
			g_pSpell[cSkillIndex].Aggressive != 1 &&
			(g_pSpell[cSkillIndex].AffectType > 0 || g_pSpell[cSkillIndex].TickType > 0) &&
			g_pSpell[cSkillIndex].Passive != 1)
		{
			const auto lastSkill = pFScene->m_dwSkillLastTime[cSkillIndex];
			const auto lastAttack = pFScene->m_dwOldAttackTime;
			if (pFScene->IsSkillCoolingDown(cSkillIndex, dwServerTime) ||
				(lastSkill && field_time::Before(dwServerTime, lastSkill, 1000)) ||
				(lastAttack && field_time::Before(dwServerTime, lastAttack, 1000)))
				return;

			int nSpecial = pMyHuman->m_stScore.Level;
			if (cSkillIndex < 96)
				nSpecial = g_pObjectManager->m_stMobData.CurrentScore.Mastery[
					(cSkillIndex - 24 * g_pObjectManager->m_stMobData.Class) / 8 + 1];

			if (BASE_GetManaSpent(cSkillIndex, g_pObjectManager->m_stMobData.CurrentScore.SaveMana, nSpecial) <=
				static_cast<long long>(g_pObjectManager->m_stMobData.CurrentScore.CurMP))
			{
				MSG_Attack stAttack{};

				stAttack.Header.Type = MSG_Attack_Multi_Opcode;
				stAttack.Header.ID = pMyHuman->m_dwID;
				stAttack.AttackerID = pMyHuman->m_dwID;
				stAttack.PosX = (int)pMyHuman->m_vecPosition.x;
				stAttack.PosY = (int)pMyHuman->m_vecPosition.y;
				stAttack.TargetX = (int)pMyHuman->m_vecPosition.x;
				stAttack.TargetY = (int)pMyHuman->m_vecPosition.y;
				stAttack.CurrentMp = -1;
				stAttack.SkillIndex = cSkillIndex;
				stAttack.SkillParm = 0;
				stAttack.Motion = -1;
				stAttack.FlagLocal = 0;
				stAttack.Dam[0].Damage = -1;
				stAttack.Dam[0].TargetID = pMyHuman->m_dwID;

				int nSize = sizeof(MSG_Attack);
				WYD748_DiagnosticsLog("SKILL source=grid stage=send skill=%d control=%u\r\n",
					cSkillIndex, m_dwControlID);

				if (g_pSpell[cSkillIndex].MaxTarget != 1)
				{
					if (g_pSpell[cSkillIndex].MaxTarget == 2)
					{
						stAttack.Header.Type = MSG_Attack_Two_Opcode;
						nSize = sizeof(MSG_AttackTwo);
					}
				}
				else
				{
					stAttack.Header.Type = MSG_Attack_One_Opcode;
					nSize = sizeof(MSG_AttackOne);
				}
				if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), nSize))
					return;

				MSG_Attack stAttackLocal{};
				memcpy(&stAttackLocal, &stAttack, nSize);

				stAttackLocal.FlagLocal = 1;
				WYD748_DiagnosticsLog("SKILL source=grid stage=prediction_begin skill=%d opcode=0x%04X\r\n",
					cSkillIndex, stAttack.Header.Type);
				pFScene->OnPacketEvent(stAttack.Header.Type, (char*)&stAttackLocal);
				WYD748_DiagnosticsLog("SKILL source=grid stage=prediction_end skill=%d\r\n", cSkillIndex);
				pFScene->m_dwOldAttackTime = dwServerTime;
				pFScene->m_pTargetHuman = 0;
				pFScene->m_dwSkillLastTime[cSkillIndex] = dwServerTime;
			}
			else
			{
				auto pChatList = pFScene->m_pChatList;
				pChatList->AddItem(new SListBoxItem(g_pMessageStringTable[30], 0xFFFFAAAA, 0.0f, 0.0f, 280.0f,
					16.0f, 0, 0x77777777, 1, 0));

				auto pSoundManager = g_pSoundManager;
				if (pSoundManager)
				{
					auto pSoundData = pSoundManager->GetSoundData(33);
					if (pSoundData)
						pSoundData->Play(0, 0);
				}
			}
		}
		return;
	}
	if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_PICKUP && g_pCursor->m_pAttachedItem)
	{
		g_pCursor->DetachItem();
		g_pEventTranslator->m_bRBtn = 1;
		return;
	}

	if (g_pCursor->GetStyle() == ECursorStyle::TMC_CURSOR_HAND && m_eItemType == TMEITEMTYPE::ITEMTYPE_NONE &&
		(m_eGridType == TMEGRIDTYPE::GRID_DEFAULT || m_eGridType == TMEGRIDTYPE::GRID_SELL))
	{
		unsigned int dwServerTime = g_pTimerManager->GetServerTime();

		// Preserve the native anti-double-click throttle without importing the
		// later client's bag-page locks into valid 7.48 Carry rows.
		if (pFScene->m_dwUseItemTime && dwServerTime - pFScene->m_dwUseItemTime < 200)
			return;

		if (!bPtInRect)
			return;

		if (g_pEventTranslator->m_bRBtn)
			return;

		auto pItem = GetItem(nCellX, nCellY);
		if (!pItem)
			return;
		// WYD748: all right-click item actions must identify the same native
		// 9x7 Carry slot; using the later client's 5x3 page formula corrupted
		// UseItem/DeleteItem requests and made inventory controls appear inert.
		const short nativeCarryPos = static_cast<short>(pFScene->GetCarrySlotForCell(
			pItem->m_pGridControl, pItem->m_nCellIndexX, pItem->m_nCellIndexY));
		// Skill icons and other presentation grids share this grid type but have
		// no Carry slot; never run a Carry item action for them (A26-01).
		if (nativeCarryPos < 0)
			return;

		int nType = BASE_GetItemAbility(pItem->m_pItem, 38);
		int nItemSIndex = pItem->m_pItem->sIndex;
		if (unsupported_item_features::Reject(nItemSIndex, nType)) return;

		const auto& owner = g_pObjectManager->m_stMobData;
		const int selected = g_pObjectManager->m_cSelectShortSkill;
		if (m_eGridType == TMEGRIDTYPE::GRID_DEFAULT &&
			field_action::ValidShortSkillSlot(selected) &&
			owner.Class == 3 && (owner.LearnedSkill[0] & (1u << (skill_request::BargainSkill - 72))) &&
			g_pObjectManager->m_cShortSkill[selected] == skill_request::BargainSkill &&
			!(pFScene->m_pHellgateStore && pFScene->m_pHellgateStore->IsVisible()) &&
			!(pFScene->m_pShopPanel && pFScene->m_pShopPanel->IsVisible()) &&
			!(pFScene->m_pTradePanel && pFScene->m_pTradePanel->IsVisible()))
		{
			char message[128]{};
			char price[128]{};
			if (pFScene->m_pMessageBox && !pFScene->m_pMessageBox->IsVisible() &&
				WYD748_FormatSellConfirmation(message, pItem) &&
                WYD748_CaptureSale(pFScene, price, *pItem->m_pItem, 0, 1, nativeCarryPos))
			{
				pFScene->m_pendingBargain.Capture(nativeCarryPos, pItem->m_pItem);
				pFScene->m_pMessageBox->SetMessage(price, 84, g_pMessageStringTable[343]);
				pFScene->m_pMessageBox->SetDetail(message);
				pFScene->m_pMessageBox->m_dwArg = nativeCarryPos;
				pFScene->m_pMessageBox->SetVisible(1);
				g_pEventTranslator->m_bRBtn = 1;
			}
			return;
		}
		if (nItemSIndex == 5338 || nItemSIndex == 3020)
		{
			pFScene->RequestStone(nativeCarryPos, *pItem->m_pItem);
			return;
		}
		if (nItemSIndex == 3207)
		{
			if (!pFScene->m_pCargoPanel->IsVisible())
				pFScene->SetVisibleCargo(1);
		}
		if (nType == 14)
		{
			pFScene->m_pendingItemConfirmation.Capture(nativeCarryPos, pItem->m_pItem);
			pFScene->m_pMessageBox->SetMessage(g_pMessageStringTable[175], 38, 0);
			pFScene->m_pMessageBox->m_dwArg = nCellY | (nCellX << 16);
			pFScene->m_pMessageBox->SetVisible(1);
			return;
		}
		if (nType == 11 || nType == 13)
		{
			const ExtractedFlow extractedFlow = RButtonUseItemType11Or13(nCellX, nCellY, nType, nativeCarryPos, pFScene, pItem, pMyHuman);
			if (extractedFlow == ExtractedFlow::Return)
				return;
		}
		if (nItemSIndex == 3336 && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		{
			pFScene->m_pMessagePanel->SetMessage(g_pMessageStringTable[286], 3000);
			pFScene->m_pMessagePanel->SetVisible(1, 1);
			return;
		}
		if (nItemSIndex == 3442)
		{
			if (!pFScene->m_pFireWorkPanel)
				return;
			if (!pFScene->m_dwUseItemTime || dwServerTime - pFScene->m_dwUseItemTime >= 200)
			{
				pFScene->m_pFireWorkPanel->SetVisible(1);
				for (int i = 0; i < 100; ++i)
					if (pFScene->m_pFireWorkButton[i])
						pFScene->m_pFireWorkButton[i]->Update();

				pFScene->m_nFireWorkCellX = nCellX;
				pFScene->m_nFireWorkCellY = nCellY;
				pFScene->m_dwUseItemTime = dwServerTime;
				g_pEventTranslator->m_bRBtn = 1;
			}
			return;
		}
		if (nType == 195)
		{
			pFScene->SetVisiblePotal(1, pItem->m_pItem->sIndex - 3432);
			if (!pFScene->m_pPotalPanel || !pFScene->m_pPotalPanel->IsVisible())
				return;

			short SourPos = CheckPos(pItem->m_pGridControl->m_eItemType);


			if (SourPos == -1)
				SourPos = nativeCarryPos;

			auto vec = pMyHuman->m_vecPosition;

			memset(&pFScene->m_stPotalItem, 0, sizeof(pFScene->m_stPotalItem));
			pFScene->m_stPotalItem.Header.ID = g_pObjectManager->m_dwCharID;
			pFScene->m_stPotalItem.Header.Type = MSG_UseItem_Opcode;
			pFScene->m_stPotalItem.SourType = 1;
			pFScene->m_stPotalItem.SourPos = SourPos;
			pFScene->m_stPotalItem.ItemID = 0;
			pFScene->m_stPotalItem.GridX = static_cast<unsigned short>(vec.x);
			pFScene->m_stPotalItem.GridY = static_cast<unsigned short>(vec.y);
			pFScene->m_pendingPortalItem.Capture(SourPos, pItem->m_pItem);
			return;
		}
		if (nType == 187 && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		{
			pFScene->m_pendingItemConfirmation.Capture(nativeCarryPos, pItem->m_pItem);

			pFScene->m_pMessageBox->SetMessage(g_pMessageStringTable[300], 883, 0);
			pFScene->m_pMessageBox->m_dwArg = nCellY | (nCellX << 16);
			pFScene->m_pMessageBox->SetVisible(1);
			return;
		}
		if (nItemSIndex == 1737 && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		{
			if (pFScene->m_pMessageBox->IsVisible()) return;
			pFScene->m_nEntranceTicketSlot = nativeCarryPos;
			pFScene->m_stEntranceTicket = *pItem->m_pItem;
			pFScene->m_pMessageBox->SetMessage(const_cast<char*>(
				grid_item_presentation::EntranceTicketCaption(g_UIString[242])), 1737, nullptr);
			pFScene->m_pMessageBox->SetVisible(1);
			return; // Send and optimistic consumption happen only after confirmation.
		}
		if (Check_ItemRightClick(nType, nItemSIndex) && (g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD ||
			pMyHuman->m_cCancel != 1 || nType != 1))
		{
			if (nType >= 70 && nType < 90)
			{
				if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
				{
					if (pFScene->m_pGridDRing && pFScene->m_pGridDRing->m_pItemList[0])
					{
						pFScene->m_pMessagePanel->SetMessage(g_pMessageStringTable[285], 3000);
						pFScene->m_pMessagePanel->SetVisible(1, 1);
						return;
					}
				}
			}
			else if (nType == 206 && pItem->m_pItem->stEffect[0].cEffect == 59)
			{
				if (g_pCurrentScene)
					pFScene->VisibleInputCharName(pItem, nCellX, nCellY);
				return;
			}
			else if (nType == 206)
			{
				pFScene->m_pendingItemConfirmation.Capture(nativeCarryPos, pItem->m_pItem);
				pFScene->m_pMessageBox->SetMessage(g_pMessageStringTable[350], 883, 0);
				pFScene->m_pMessageBox->m_dwArg = nCellY | (nCellX << 16);
				pFScene->m_pMessageBox->SetVisible(1);
				return;
			}
			else if (nType == 211)
			{
				pFScene->m_pendingItemConfirmation.Capture(nativeCarryPos, pItem->m_pItem);
				pFScene->m_pMessageBox->SetMessage(g_pMessageStringTable[356], 883, 0);
				pFScene->m_pMessageBox->m_dwArg = nCellY | (nCellX << 16);
				pFScene->m_pMessageBox->SetVisible(1);
				return;
			}

			if (pMyHuman)
			{
				const int promptMode = ServerWarPromptModeForItem(nItemSIndex);
				if (promptMode == kDeclareServerWarPromptMode)
				{
					// Native FUN_0042097d opens FUN_0044c947 here.  The packet is
					// emitted only after the player confirms the target channel.
					pFScene->SetVisibleServerWar();
					return;
				}
				else if (promptMode == kRefuseServerWarPromptMode)
				{
					pFScene->SetVisibleRefuseServerWar();
					return;
				}
				else if (nItemSIndex < 4132 || nItemSIndex > 4139)
				{
					if (pFScene->UseItem(pItem, nType, nItemSIndex, nCellX, nCellY))
						g_pEventTranslator->m_bRBtn = 1;
				}
			}
		}
	}
}

// Extracted from SGridControl::RButton; behavior is unchanged.
ExtractedFlow SGridControl::RButtonUseItemType11Or13(int& nCellX, int& nCellY, int& nType, const short& nativeCarryPos, TMFieldScene*& pFScene, SGridControlItem*& pItem, TMHuman*& pMyHuman)
{
	short SourPos = CheckPos(pItem->m_pGridControl->m_eItemType);
	if (SourPos == -1)
		SourPos = nativeCarryPos;

	if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
	{
		if (pMyHuman &&
			pMyHuman->m_fProgressRate < 0.89999998f && pMyHuman->m_fProgressRate > 0.0f)
		{
			return ExtractedFlow::Return;
		}

		pFScene->m_dwGetItemTime = g_pTimerManager->GetServerTime();
		pFScene->m_dwLastTeleport = pFScene->m_dwGetItemTime;
		pFScene->m_cLastTeleport = 1;
		memset(&pFScene->m_stUseItem, 0, sizeof(pFScene->m_stUseItem));
		pFScene->m_stUseItem.Header.ID = g_pObjectManager->m_dwCharID;
		pFScene->m_stUseItem.Header.Type = MSG_UseItem_Opcode;
		pFScene->m_stUseItem.SourType = 1;
		pFScene->m_stUseItem.SourPos = SourPos;
		pFScene->m_stUseItem.ItemID = 0;
		pFScene->m_stUseItem.GridX = (int)pMyHuman->m_vecPosition.x;
		pFScene->m_stUseItem.GridY = (int)pMyHuman->m_vecPosition.y;

		pFScene->m_pendingPortalItem.Capture(SourPos, pItem->m_pItem);

		MSG_DelayStart stDelayStart{};
		stDelayStart.Header.ID = pMyHuman->m_dwID;
		stDelayStart.Header.Type = MSG_DelayStart_Opcode;
		stDelayStart.Parm = 1;
		SendPacket({reinterpret_cast<MSG_STANDARD*>(&stDelayStart)->Type, reinterpret_cast<char*>(&stDelayStart), sizeof(stDelayStart)});
	}

	g_pEventTranslator->m_bRBtn = 1;

	int nSoundIndex = 41;
	if (nType >= 11 && nType <= 13)
		nSoundIndex = 54;

	auto pSoundManager = g_pSoundManager;
	if (pSoundManager)
	{
		auto pSoundData = pSoundManager->GetSoundData(nSoundIndex);
		if (pSoundData)
			pSoundData->Play(0, 0);
	}

	if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		pFScene->UpdateScoreUI();
	return ExtractedFlow::Next;
}


char SGridControl::automove(int nCellX, int nCellY)
{
	auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	if (!pScene || !pScene->m_pCargoPanel || !pScene->m_pCargoPanel->IsVisible() ||
		!TMFieldScene::m_dwCargoID || g_pCursor->m_pAttachedItem ||
		(this != pScene->m_pGridInv && this != pScene->m_pCargoGrid) ||
		nCellX < 0 || nCellX >= m_nColumnGridCount || nCellY < 0 || nCellY >= m_nRowGridCount)
		return 0;
	auto pItem = SelectItem(nCellX, nCellY);

	if (pItem && pItem->m_pItem && pItem->m_pGridControl == this && pItem->m_GCObj.dwColor != 0xFFFF0000)
	{
		short sDestType = CheckType(pItem->m_pGridControl->m_eItemType, pItem->m_pGridControl->m_eGridType);
		short sDestPos = CheckPos(pItem->m_pGridControl->m_eItemType);

		int Type;
		if (sDestType == 1)
			Type = 2;
		else
		{
			if (sDestType != 2)
				return 0;
			Type = 1;
		}

		if (sDestPos == -1)
		{
			// WYD748: AutoMove begins at the item's actual native Carry/Cargo
			// position instead of reconstructing a later-client page offset.
			sDestPos = WYD748_ResolveWireSlot(pScene, pItem->m_pGridControl,
				sDestType, pItem->m_nCellIndexX, pItem->m_nCellIndexY);
		}
		if (sDestPos < 0)
			return 0;

		IVector2 vecGrid;
		if (Type == 1)
		{
			auto pMyGrid = pScene->m_pGridInv;
			if (!pMyGrid)
				return 0;

			int nGridIndex = BASE_GetItemAbility(pItem->m_pItem, 33);
			if (nGridIndex > 7 || nGridIndex < 0)
				nGridIndex = 0;

			vecGrid = pMyGrid->CanAddItemInEmpty(g_pItemGridXY[nGridIndex][0], g_pItemGridXY[nGridIndex][1]);
		}
		else if (Type != 2)
			return 0;
		else
		{
			auto pMyGrid = pScene->m_pCargoGrid;
			if (!pMyGrid)
				return 0;

			int nGridIndex = BASE_GetItemAbility(pItem->m_pItem, 33);
			if (nGridIndex > 7 || nGridIndex < 0)
				nGridIndex = 0;

			vecGrid = pMyGrid->CanAddItemInEmpty(g_pItemGridXY[nGridIndex][0], g_pItemGridXY[nGridIndex][1]);
		}

		if (vecGrid.x < 0 || vecGrid.y < 0 || !item_shortcuts::ValidSlot(sDestType, sDestPos) ||
			!item_shortcuts::ValidSlot(Type, vecGrid.x + 9 * vecGrid.y))
			return 0;

		MSG_SwapItem stSwapItem{};
		stSwapItem.Header.ID = g_pObjectManager->m_dwCharID;
		stSwapItem.Header.Type = MSG_SwapItem_Opcode;
		stSwapItem.SourType = Type;
		// Carry and Cargo both use the native 9-column linear slot contract here;
		// later page offsets cannot be represented by the 7.48 controls.
		stSwapItem.SourPos = vecGrid.x + 9 * vecGrid.y;
		stSwapItem.DestType = static_cast<char>(sDestType);
		stSwapItem.DestPos = static_cast<char>(sDestPos);
		stSwapItem.TargetID = TMFieldScene::m_dwCargoID;
		if ((unsigned char)sDestPos != (unsigned char)stSwapItem.SourPos
			|| stSwapItem.SourType != stSwapItem.DestType)
		{
			// No optimistic move or cursor detach; the server acknowledgement
			// owns mutation, rejection and persistence rollback.
			SendOneMessage((char*)&stSwapItem, 20);
			pScene->m_pMouseOverHuman = 0;
		}
	}

	return 1;
}

int SGridControl::Check_ItemRightClick(int nType, int nItemSIndex)
{
	if (g_pCurrentScene && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
	{
		const auto route = native_volatile::Resolve(nType, nItemSIndex);
		if (route != native_volatile::Route::Unknown)
			return native_volatile::AllowsRightClick(route) ? 1 : 0;
	}
	switch (nType)
	{
	case 1:
		return 1;
	case 12:
		return 1;
	case 6:
		return 1;
	case 7:
		return 1;
	case 8:
		return 1;
	case 10:
		return 1;
	case 15:
		return 1;
	case 18:
		return 1;
	case 140:
		return 1;
	case 170:
		return 1;
	case 171:
		return 1;
	case 172:
		return 1;
	case 200:
		return 1;
	case 201:
		return 1;
	case 202:
		return 1;
	case 173:
		return 1;
	case 174:
		return 1;
	case 175:
		return 1;
	case 176:
		return 1;
	case 177:
		return 1;
	case 178:
		return 1;
	case 203:
		return 1;
	case 204:
		return 1;
	case 205:
		return 1;
	case 188:
		return 1;
	case 189:
		return 1;
	case 191:
		return 1;
	case 192:
		return 1;
	case 193:
		return 1;
	case 194:
		return 1;
	case 197:
		return 1;
	case 198:
		return 1;
	case 206:
		return 1;
	case 210:
		return 1;
	case 208:
		return 1;
	}

	if (nType >= 19 && nType <= 28)
		return 1;
	if (nType == 30)
		return 1;
	if (nType >= 31 && nType <= 36)
		return 1;
	if (nType >= 40 && nType <= 58)
		return 1;
	if (nType >= 60 && nType <= 69)
		return 1;
	if (nType >= 70 && nType < 90)
		return 1;
	if (nType >= 131 && nType < 139)
		return 1;
	if (nType >= 161 && nType < 169)
		return 1;
	if (nType >= 184 && nType < 186)
		return 1;

	switch (nItemSIndex)
	{
	case 4146:
		return 1;
	case 4147:
		return 1;
	case 5338:
		return 1;
	case 3451:
	case 3452:
		return 1;
	case 3453:
	case 3454:
		return 1;
	case 5137:
		return 1;
	case 5453:
		return 1;
	case 5454:
		return 1;
	case 646:
		return 1;
	case 647:
		return 1;
	case 3378:
		return 1;
	case 4030:
		return 1;
	case 4031:
		return 1;
	case 4014:
		return 1;
	case 3020:
		return 1;
	case 1773:
		return 1;
	case 4148:
		return 1;
	case 4044:
		return 1;
	case 4045:
		return 1;
	case 4046:
		return 1;
	case 4047:
		return 1;
	case 415:
		return 1;
	case 679:
		return 1;
	case 3478:
		return 1;
	case 241:
		return 1;
	case 3473:
		return 1;
	case 3475:
		return 1;
	case 473:
		return 1;
	case 4149:
		return 1;
	case 489:
		return 1;
	case 3479:
		return 1;
	case 3480:
		return 1;
	case 3210:
		return 1;
	}

	if (nItemSIndex >= 3021 && nItemSIndex <= 3026)
		return 1;
	if (nItemSIndex >= 3445 && nItemSIndex <= 3448)
		return 1;
	if (nItemSIndex >= 3200 && nItemSIndex < 3300)
		return 1;
	if (nItemSIndex >= 3457 && nItemSIndex <= 3459)
		return 1;
	if (nItemSIndex == 4048)
		return 1;
	if (nItemSIndex == 4049)
		return 1;
	if (nItemSIndex >= 1777 && nItemSIndex <= 1779)
		return 1;
	if (nItemSIndex >= 4900 && nItemSIndex <= 4910)
		return 1;
	if (nItemSIndex >= 4911 && nItemSIndex <= 4915)
		return 1;

	return 0;
}
