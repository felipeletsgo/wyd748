#include "pch.h"
#include "../../application/NativeCostumeSlot.h"
#include "TMFieldScene.h"
#include "TMGate.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMItem.h"
#include "TMObjectContainer.h"
#include "TMUtil.h"
#include "WYD748Assets.h"
#include "FieldSceneInventorySupport.h"
#include "../../application/FieldCoinInputPolicy.h"
#include "../../application/FieldInteractionPolicy.h"

	bool WYD748_IsUnsupportedCompatEquipSlot(int slot)
	{
		// Keep the fixed Equip wire array intact; these positions simply have no
		// 7.48 visual/equip target in the active emulator UI.
		return slot == 16 || slot == 17;
	}

int TMFieldScene::OnPacketUpdateCargoCoin(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pObjectManager)
		return 0;
	g_pObjectManager->m_nCargoCoin = pStd->Parm;
	UpdateScoreUI();
	return 1;
}

int TMFieldScene::OnPacketCNFDropItem(MSG_CNFDropItem* pMsg)
{
	if (!pMsg || !g_pObjectManager)
		return 0;
	if (pMsg->SourType == 0 &&
		(pMsg->SourPos < 0 || pMsg->SourPos >= MAX_EQUIPITEM ||
			WYD748_IsUnsupportedCompatEquipSlot(pMsg->SourPos)))
		return 0;
	if (pMsg->SourType == 1 && !IsDropCarrySlot(pMsg->SourPos))
		return 0;
	if (pMsg->SourType == 2 && !IsDropCargoSlot(pMsg->SourPos))
		return 0;
	if (pMsg->SourType < 0 || pMsg->SourType > 2)
		return 0;
	if (pMsg->SourType == 1 && m_nCoinMsgType == 6 && pMsg->SourPos == m_stCapsuleItem.SourPos)
		SetInVisibleInputCoin();

	SGridControlItem* pGridItem = PickupFrom(pMsg->SourType, pMsg->SourPos);
	if (pMsg->SourType == 0)
	{
		memset(&g_pObjectManager->m_stMobData.Equip[pMsg->SourPos], 0, sizeof(STRUCT_ITEM));
	}
	else if (pMsg->SourType == 1)
	{
		m_pendingBargain.InvalidateSlot(pMsg->SourPos);
		memset(&g_pObjectManager->m_stMobData.Carry[pMsg->SourPos], 0, sizeof(STRUCT_ITEM));
	}
	else
	{
		memset(&g_pObjectManager->m_stItemCargo[pMsg->SourPos], 0, sizeof(STRUCT_ITEM));
	}

	if (g_pCursor)
		g_pCursor->DetachItem();
	// Grid removal transfers ownership here, but its shared interaction aliases
	// do not own the item and must not survive the confirmed destruction.
	if (pGridItem)
		SGridControl::ForgetItem(pGridItem);
	SAFE_DELETE(pGridItem);

	// Keep the authoritative slot update and ownership cleanup even if the
	// local renderer is not available during scene initialization or teardown.
	if (!m_pMyHuman)
		return 1;

	GetSoundAndPlay(45, 0, 0);
	UpdateScoreUI();
	// Carry/cargo changes do not invalidate the equipped mesh or its effects.
	if (pMsg->SourType == 0)
	{
		m_pMyHuman->SetFamiliarItem(g_pObjectManager->m_stMobData.Equip[costume_slot::FamiliarSlot].sIndex);
		UpdateMyHuman();
	}
	return 1;
}

int TMFieldScene::OnPacketCNFGetItem(MSG_CNFGetItem* pMsg)
{
	if (!pMsg || !g_pObjectManager)
		return 0;
	// The active peer acknowledges pickup with an empty item. SendItem owns the
	// slot update, including merges into an occupied slot.
	if (pMsg->Item.sIndex == 0)
	{
		if (!IsPickupCarrySlot(pMsg->DestPos))
			return 0;
		GetSoundAndPlay(45, 0, 0);
		UpdateScoreUI();
		return 1;
	}
	auto pStructItem = new STRUCT_ITEM;
	if (!pStructItem)
		return 0;

	memcpy(pStructItem, &pMsg->Item, sizeof(pMsg->Item));
	if (BASE_GetItemAbility((STRUCT_ITEM*)pStructItem, 38) == 2)
	{
		int coin = (unsigned char)BASE_GetItemAbility(pStructItem, 36) << 8;
		int tempb = BASE_GetItemAbility(pStructItem, 37);

		coin_input::AddGold(g_pObjectManager->m_stMobData.Coin, static_cast<unsigned int>(coin + tempb));

		char szMoney[64]{};
		sprintf_s(szMoney, "%10u", g_pObjectManager->m_stMobData.Coin);
		if (m_pMoney1)
		{
			m_pMoney1->m_cComma = 2;
			m_pMoney1->SetText(szMoney, 0);
		}
		if (m_pMoney2)
		{
			m_pMoney2->m_cComma = 2;
			m_pMoney2->SetText(szMoney, 0);
		}

		if (m_pMoney3)
		{
			m_pMoney3->m_cComma = 2;
			m_pMoney3->SetText(szMoney, 0);
		}
		delete pStructItem;
	}
	else
	{
		if (!IsPickupCarrySlot(pMsg->DestPos))
		{
			delete pStructItem;
			return 0;
		}
		// Insert pickup results through the native 9x7 Carry transform in 7.48;
		// using the 7.59 5-column transform made valid items invisible.
		int cellX = 0;
		int cellY = 0;
		GetCarryCellForSlot(pMsg->DestPos, cellX, cellY);
		auto pGrid = GetCarryGridForSlot(pMsg->DestPos);
		m_pendingBargain.InvalidateSlot(pMsg->DestPos);
		memcpy(&g_pObjectManager->m_stMobData.Carry[pMsg->DestPos], pStructItem, sizeof(STRUCT_ITEM));
		if (pGrid)
		{
			auto pControlItem = new SGridControlItem(pGrid, pStructItem, 0.0f, 0.0f);
			if (pControlItem)
			{
				if (!pGrid->AddItem(pControlItem, cellX, cellY))
					SAFE_DELETE(pControlItem);
			}
			else
				SAFE_DELETE(pStructItem);
		}
		else
			SAFE_DELETE(pStructItem);
	}

	GetSoundAndPlay(45, 0, 0);
	UpdateScoreUI();
	return 1;
}

int TMFieldScene::OnPacketUpdateItem(MSG_UpdateItem* pMsg)
{
	if (!pMsg || !g_pObjectManager)
		return 0;
	auto pItem = dynamic_cast<TMGate*>(g_pObjectManager->GetItemByID(pMsg->ItemID));
	if (pItem && BASE_GetItemAbility(&pItem->m_stItem, 34) > 0)
	{
		STRUCT_ITEM stItem{};
		stItem.sIndex = pItem->m_stItem.sIndex;

		int nMaskIndex = BASE_GetItemAbility(&stItem, 34);
		pItem->m_sAuth = 1;
		BASE_UpdateItem2(nMaskIndex, (int)pItem->m_vecPosition.x, (int)pItem->m_vecPosition.y, (char*)m_HeightMapData,
			(int)(pItem->m_fAngle / WydToRadian(90)), pMsg->Height, (const char*)m_GateMapData);

		pItem->m_nMaskHeight = static_cast<unsigned char>(pMsg->Height);
		pItem->SetState((EGATE_STATE)(pMsg->State + static_cast<int>(EGATE_STATE::EGATE_LOCKED)));
	}

	UpdateScoreUI();
	return 1;
}

int TMFieldScene::OnPacketRemoveItem(MSG_STANDARDPARM* pStd)
{
	if (!pStd || !g_pObjectManager)
		return 0;
	m_pMouseOverItem = nullptr;
	// Item and actor IDs occupy separate lookup domains on the wire.
	// Never remove an actor that happens to share this item's numeric ID.
	g_pObjectManager->DeleteObject(g_pObjectManager->GetItemByID(pStd->Parm));
	return 1;
}

int TMFieldScene::OnPacketSwapItem(MSG_STANDARD* pStd)
{
	MSG_SwapItem* pSwapItem = reinterpret_cast<MSG_SwapItem*>(pStd);
	if (!pSwapItem ||
		!g_pObjectManager || !m_pMyHuman || !g_pCursor ||
		!IsSwapPlacePosition(static_cast<unsigned char>(pSwapItem->SourType),
			static_cast<unsigned char>(pSwapItem->SourPos)) ||
		!IsSwapPlacePosition(static_cast<unsigned char>(pSwapItem->DestType),
			static_cast<unsigned char>(pSwapItem->DestPos)))
		return 1;
	if (m_nCoinMsgType == 6 &&
        ((pSwapItem->SourType == kSwapPlaceCarry && pSwapItem->SourPos == m_stCapsuleItem.SourPos) ||
         (pSwapItem->DestType == kSwapPlaceCarry && pSwapItem->DestPos == m_stCapsuleItem.SourPos)))
        SetInVisibleInputCoin();
    // Equip slot 0 is the character face; it has no grid and is never a swap
	// endpoint. Ignore a confirmation that names it (A04-03).
	if ((pSwapItem->SourType == kSwapPlaceEquip && pSwapItem->SourPos == 0) ||
		(pSwapItem->DestType == kSwapPlaceEquip && pSwapItem->DestPos == 0))
		return 1;

	// The server confirms positions, not item payloads. Resolve the cached
	// slots independently of the optional visual controls.
	auto modelItem = [](unsigned char type, unsigned char position) -> STRUCT_ITEM*
	{
		switch (type)
		{
		case kSwapPlaceEquip: return &g_pObjectManager->m_stMobData.Equip[position];
		case kSwapPlaceCarry: return &g_pObjectManager->m_stMobData.Carry[position];
		case kSwapPlaceCargo: return &g_pObjectManager->m_stItemCargo[position];
		default: return nullptr;
		}
	};
	STRUCT_ITEM* sourceModel = modelItem(static_cast<unsigned char>(pSwapItem->SourType),
		static_cast<unsigned char>(pSwapItem->SourPos));
	STRUCT_ITEM* destinationModel = modelItem(static_cast<unsigned char>(pSwapItem->DestType),
		static_cast<unsigned char>(pSwapItem->DestPos));
	if (!sourceModel || !destinationModel)
		return 1;
	if (sourceModel != destinationModel)
	{
		if (pSwapItem->SourType == kSwapPlaceCarry)
			m_pendingBargain.InvalidateSlot(pSwapItem->SourPos);
		if (pSwapItem->DestType == kSwapPlaceCarry)
			m_pendingBargain.InvalidateSlot(pSwapItem->DestPos);
	}

	// The packet confirms logical state even when a visual does not fit the
	// current grid. On failure, ownership remains local until release.
	auto releaseRejectedVisual = [](SGridControlItem*& item)
	{
		SGridControl::ForgetItem(item);
		if (g_pCursor && g_pCursor->m_pAttachedItem == item)
			g_pCursor->m_pAttachedItem = nullptr;
		SAFE_DELETE(item);
	};

	int srcX = 0, srcY = 0, destX = 0, destY = 0;
	SGridControl* pSrcGrid = GridFor(pSwapItem->SourType, pSwapItem->SourPos, srcX, srcY);
	SGridControl* pDestGrid = GridFor(pSwapItem->DestType, pSwapItem->DestPos, destX, destY);
	SGridControlItem* pSrcItem = PickupFrom(pSwapItem->SourType, pSwapItem->SourPos);
	SGridControlItem* pDestItem = PickupFrom(pSwapItem->DestType, pSwapItem->DestPos);

	// Drop detached icons without an item. Restore their visuals from the
	// confirmed model after the swap commits.
	if (pSrcItem && !pSrcItem->m_pItem)
		releaseRejectedVisual(pSrcItem);
	if (pDestItem && !pDestItem->m_pItem)
		releaseRejectedVisual(pDestItem);

	const auto place = [&](SGridControl* grid, SGridControlItem*& item, int cellX, int cellY)
	{
		if (item && (item->m_pItem->sIndex <= 40 || !grid || grid->AddItem(item, cellX, cellY) != 1))
			releaseRejectedVisual(item);
	};
	place(pSrcGrid, pDestItem, srcX, srcY);
	place(pDestGrid, pSrcItem, destX, destY);
	ApplyConfirmedItemSwap(*sourceModel, *destinationModel);
	// A confirmed swap can outlive a missing source/destination control or an
	// already absent grid item. Recreate only a missing visible icon from the
	// committed cache; SetItemOnGrid copies the item and owns failed inserts.
	const auto restoreMissingVisual = [](SGridControl* grid, int cellX, int cellY, STRUCT_ITEM* model)
	{
		if (!grid || !model || model->sIndex <= 40)
			return;
		if (!grid->GetAtItem(cellX, cellY))
			grid->SetItemOnGrid(model, cellX, cellY);
	};
	restoreMissingVisual(pSrcGrid, srcX, srcY, sourceModel);
	restoreMissingVisual(pDestGrid, destX, destY, destinationModel);

	auto pMobData = &g_pObjectManager->m_stMobData;
	// Native FUN_00486808 republishes Equip[13] as the familiar after a swap and
	// disposes a changed pet; costumes live in slot 12 (costume-slot extension).
	m_pMyHuman->SetFamiliarItem(pMobData->Equip[costume_slot::FamiliarSlot].sIndex);
	m_pMyHuman->m_sCostume = pMobData->Equip[costume_slot::CostumeSlot].sIndex;
	if (!pMobData->Guild)
		g_pObjectManager->m_usWarGuild = -1;
	// Mount removal is slot 14 in the 7.48 ABI; slot 15 is the cape.
	if (pSwapItem->SourType == kSwapPlaceEquip && pSwapItem->SourPos == 14 &&
		(pSwapItem->DestType != kSwapPlaceEquip || pSwapItem->DestPos != 14))
		m_pMyHuman->m_sMountIndex = 0;

	auto pSoundManager = g_pSoundManager;
	if (pSoundManager)
	{
		auto pSoundData = pSoundManager->GetSoundData(31);
		if (pSoundData)
			pSoundData->Play();
	}

	g_pCursor->DetachItem();
	SGridControl::m_pLastAttachedItem = 0;
	UpdateScoreUI();
	// Carry/cargo changes do not invalidate the equipped mesh or its effects.
	if (pSwapItem->SourType == kSwapPlaceEquip || pSwapItem->DestType == kSwapPlaceEquip)
		UpdateMyHuman();
	return 1;
}

int TMFieldScene::OnPacketDeposit(MSG_STANDARD* pStd)
{
	if (!pStd || !g_pObjectManager)
		return 0;
	auto pDeposit = reinterpret_cast<MSG_STANDARDPARM*>(pStd);

	coin_input::MoveGold(g_pObjectManager->m_stMobData.Coin, g_pObjectManager->m_nCargoCoin,
		static_cast<unsigned int>(pDeposit->Parm));
	UpdateScoreUI();
	return 1;
}

int TMFieldScene::OnPacketWithdraw(MSG_STANDARD* pStd)
{
	if (!pStd || !g_pObjectManager)
		return 0;
	auto pWithdraw = reinterpret_cast<MSG_STANDARDPARM*>(pStd);

	coin_input::MoveGold(g_pObjectManager->m_nCargoCoin, g_pObjectManager->m_stMobData.Coin,
		static_cast<unsigned int>(pWithdraw->Parm));
	UpdateScoreUI();
	return 1;
}

int TMFieldScene::OnPacketCapsuleInfo(MSG_CAPSULEINFO* pStd)
{
	if (!pStd)
		return 0;
	const auto pending = m_capsuleTooltipQueries.find(pStd->CIndex);
	if (pending == m_capsuleTooltipQueries.end() || !pending->second.queued)
		return 1;
	m_capsuleTooltipQueries.erase(pending);
	if (pStd->CIndex == m_capsuleHoverId && SGridControl::m_pLastMouseOverItem &&
		SGridControl::m_sLastMouseOverIndex == 3443)
	{
		m_capsuleTooltipInfo = *pStd;
		m_capsuleTooltipDirty = true;
	}
	return 1;
}
