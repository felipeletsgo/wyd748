#include "pch.h"
#include "TMFieldScene.h"
#include "../../ui/NativeScoreHud.h"
#include "InventoryCellSlots.h"
#include "FieldActionPolicy.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../core/ClientLanguage.h"
#include "ClientDiagnostics.h"
#include "SGrid.h"
#include "StackSalePolicy.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMItem.h"
#include "TMObjectContainer.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "TMSkinMesh.h"
#include "WYD748Assets.h"
#include "../../application/FieldInteractionPolicy.h"
#include "../../application/InventoryTrash.h"
#include "../../application/UiText.h"
#include "../../application/FieldCoinInputPolicy.h"
#include "../../game/entities/AppearanceRefinementRefresh.h"

void TMFieldScene::InitializeCompatInventory()
{
	// Ghidra FUN_00435b13 proves that FieldScene2.bin already owns the native
	// SGridControl objects.  Bind those objects directly: creating overlay grids
	// duplicates hit-test surfaces, hides 3D items and corrupts close/drag events.
	if (!m_pControlContainer)
		return;

	auto findGrid = [this](unsigned int controlID)
	{
		return static_cast<SGridControl*>(m_pControlContainer->FindControl(controlID));
	};
	m_pGridInv = findGrid(TMG_INV_GRID);
	m_pGridHelm = findGrid(TMG_HELMET_GRID);
	m_pGridRight = findGrid(TMG_RIGHT_GRID);
	m_pGridLeft = findGrid(TMG_LEFT_GRID);
	m_pGridCoat = findGrid(TMG_COAT_GRID);
	m_pGridPants = findGrid(TMG_PANTS_GRID);
	m_pGridGloves = findGrid(TMG_GLOVES_GRID);
	m_pGridBoots = findGrid(TMG_BOOTS_GRID);
	m_pGridGuild = findGrid(TMG_GUILD_GRID);
	m_pGridEvent = findGrid(TMG_EVENT_GRID);
	m_pGridRing = findGrid(TMG_RING_GRID);
	m_pGridNecklace = findGrid(TMG_NECKLACE_GRID);
	m_pGridOrb = findGrid(TMG_ORB_GRID);
	m_pGridCabuncle = findGrid(TMG_CABUNCLE_GRID);
	m_pGridDRing = findGrid(TMG_DRING_GRID);
	m_pGridMantua = findGrid(TMG_MANTUA_GRID);
	// Native FUN_00435b13 binds necklace control 354 and populates Equip[9].
	// Only later-version NewSlot entries are absent from the 7.48 contract.
	auto disableUnsupportedEquipGrid = [&findGrid](unsigned int controlID)
	{
		if (auto grid = findGrid(controlID))
		{
			grid->Empty();
			grid->m_bSelectEnable = 0;
			grid->SetVisible(0);
		}
	};
	disableUnsupportedEquipGrid(1048976u);
	disableUnsupportedEquipGrid(1048977u);
	m_pGridShop = findGrid(TMG_SHOP_GRID);
	m_pCargoGrid = findGrid(TMG_CARGO_GRID);
	m_pGridSkillMaster = findGrid(TMG_SKILLM_GRID);
	int autoTradeGridCount = 0;
	for (int slot = 0; slot < 12; ++slot)
	{
		// Ghidra FUN_00435b13 binds all native auto-trade controls 653..664;
		// keeping the twelve pointers contiguous is also the packet slot contract.
		m_pGridAutoTrade[slot] = findGrid(TMG_ATRADE_MY1 + slot);
		if (m_pGridAutoTrade[slot])
		{
			m_pGridAutoTrade[slot]->m_bSelectEnable = 1;
			m_pGridAutoTrade[slot]->m_eGridType = TMEGRIDTYPE::GRID_TRADEOP;
			++autoTradeGridCount;
		}
		else
			WYD748_DiagnosticsLog("compat auto-trade grid missing id=%u\r\n", TMG_ATRADE_MY1 + slot);
	}
	WYD748_DiagnosticsLog("compat auto-trade grids bound=%d/12\r\n", autoTradeGridCount);

	if (!m_pGridInv || !m_pGridShop || !m_pCargoGrid || !m_pGridSkillMaster)
	{
		WYD748_DiagnosticsLog("compat native grid binding failed inv=%p shop=%p cargo=%p skill=%p\r\n",
			m_pGridInv, m_pGridShop, m_pCargoGrid, m_pGridSkillMaster);
		return;
	}

	// These flags reproduce native FUN_00435b13: the resource determines grid
	// geometry while code supplies interaction semantics for each gameplay area.
	m_pGridInv->m_bSelectEnable = 1;
	m_pGridShop->m_bSelectEnable = 1;
	m_pGridShop->m_eGridType = TMEGRIDTYPE::GRID_SHOP;
	m_pCargoGrid->m_bSelectEnable = 1;
	m_pCargoGrid->m_eGridType = TMEGRIDTYPE::GRID_CARGO;
	m_pGridSkillMaster->m_bSelectEnable = 1;
	m_pGridSkillMaster->m_eGridType = TMEGRIDTYPE::GRID_SKILLM;
	if (m_pGridMantua)
		m_pGridMantua->m_eGridType = TMEGRIDTYPE::GRID_TRADENONE;

	// SGridControlItem owns its STRUCT_ITEM copy and derives its dimensions from
	// the normalized table.  This preserves the 3D renderer while enforcing the
	// source-owned 7.48 contract in which every inventory icon is 1x1.
	auto populateGridItem = [](SGridControl* grid, const STRUCT_ITEM& source, int x, int y)
	{
		if (!grid || source.sIndex <= 40)
			return;
		auto itemCopy = new STRUCT_ITEM;
		memcpy(itemCopy, &source, sizeof(STRUCT_ITEM));
		auto gridItem = new SGridControlItem(grid, itemCopy, 0.0f, 0.0f);
		if (!gridItem)
		{
			delete itemCopy;
			return;
		}
		// The grid assumes ownership only after insertion succeeds; the destructor
		// also releases the STRUCT_ITEM copy when the list rejects the visual.
		if (!grid->AddItem(gridItem, x, y))
		{
			delete gridItem;
		}
	};

	m_pGridInv->Empty();
	for (int slot = 0; slot < MAX_VISIBLE_CARRY; ++slot)
		populateGridItem(m_pGridInv, g_pObjectManager->m_stMobData.Carry[slot], slot % 9, slot / 9);

	for (int slot = 1; slot < MAX_EQUIPITEM; ++slot)
	{
		SGridControl* grid = EquipGrid(slot);
		if (!grid)
			continue;
		grid->Empty();
		grid->m_bSelectEnable = 1;
		populateGridItem(grid, g_pObjectManager->m_stMobData.Equip[slot], 0, 0);
	}

	m_pCargoGrid->Empty();
	for (int slot = 0; slot < inventory_cell_slots::kUsableCargoSlots; ++slot)
		populateGridItem(m_pCargoGrid, g_pObjectManager->m_stItemCargo[slot], slot % 9, slot / 9);

	// Merchant content is populated only after an NPC response; clearing the
	// already-serialized grid prevents stale items from a previous scene.
	m_pGridShop->Empty();
	WYD748_DiagnosticsLog("compat native grids bound invItems=%d cargoItems=%d\r\n",
		m_pGridInv->m_nNumItem, m_pCargoGrid->m_nNumItem);
}

// The face (slot 0) and the later-client slots 16 and 17 have no grid.
SGridControl* TMFieldScene::EquipGrid(int slot) const
{
	SGridControl* const grids[] = {
		nullptr, m_pGridHelm, m_pGridCoat, m_pGridPants, m_pGridGloves, m_pGridBoots, m_pGridLeft, m_pGridRight,
		m_pGridRing, m_pGridNecklace, m_pGridOrb, m_pGridCabuncle, m_pGridGuild, m_pGridEvent, m_pGridDRing, m_pGridMantua
	};
	return slot >= 0 && slot < static_cast<int>(std::size(grids)) ? grids[slot] : nullptr;
}

// Grid and cell of one item position: 0 equipment, 1 carry, 2 cargo.
SGridControl* TMFieldScene::GridFor(int place, int slot, int& cellX, int& cellY) const
{
	cellX = cellY = 0;
	switch (place)
	{
	case kSwapPlaceEquip: return EquipGrid(slot);
	case kSwapPlaceCarry: GetCarryCellForSlot(slot, cellX, cellY); return GetCarryGridForSlot(slot);
	case kSwapPlaceCargo: GetCargoCellForSlot(slot, cellX, cellY); return GetCargoGridForSlot(slot);
	default: return nullptr;
	}
}

// Detaches the visual of one item position. The caller owns the result.
SGridControlItem* TMFieldScene::PickupFrom(int place, int slot)
{
	int cellX = 0;
	int cellY = 0;
	SGridControl* grid = GridFor(place, slot, cellX, cellY);
	if (!grid)
		return nullptr;
	return place == kSwapPlaceEquip ? grid->PickupItem(0, 0) : grid->PickupAtItem(cellX, cellY);
}

SGridControl* TMFieldScene::GetCarryGridForSlot(int slot) const
{
	// WYD 7.48 owns one 9x7 Carry control. Returning a page selected by a newer
	// resource would address a different UI ABI and corrupt drag targets.
	// Slot 63 exists in the wire array, but has no cell in the 9x7 control.
	if (slot < 0 || slot >= MAX_VISIBLE_CARRY)
		return nullptr;
	return m_pGridInv;
}

SGridControl* TMFieldScene::GetCargoGridForSlot(int slot) const
{
	// WYD 7.48 owns one nine-column Cargo control; no page selector participates
	// in packet slot translation for this executable.
	if (slot < 0 || slot >= inventory_cell_slots::kUsableCargoSlots)
		return nullptr;
	return m_pCargoGrid;
}

void TMFieldScene::GetCarryCellForSlot(int slot, int& cellX, int& cellY) const
{
	// Ghidra FUN_0052a737 proves the only supported Carry transform is row-major
	// x=slot%9, y=slot/9 for the 7.48 FieldScene2 resource.
	cellX = slot % 9;
	cellY = slot / 9;
}

void TMFieldScene::GetCargoCellForSlot(int slot, int& cellX, int& cellY) const
{
	// Ghidra FUN_0052a737 uses one nine-column cargo surface in 7.48.
	cellX = slot % 9;
	cellY = slot / 9;
}

int TMFieldScene::GetCarrySlotForCell(const SGridControl* grid, int cellX, int cellY) const
{
	// Ghidra FUN_0052a737 addresses native Carry as x + 9*y. Only the single
	// 7.48 Carry control maps to Carry slots; other grids yield -1 (A26-01).
	return inventory_cell_slots::CarrySlot(grid && grid == m_pGridInv, cellX, cellY);
}

int TMFieldScene::GetCargoSlotForCell(const SGridControl* grid, int cellX, int cellY) const
{
	// The 7.48 Cargo surface uses the same nine-column linearization. Only the
	// Cargo control maps to Cargo slots; other grids yield -1.
	return inventory_cell_slots::CargoSlot(grid && grid == m_pCargoGrid, cellX, cellY);
}

int TMFieldScene::GetCarrySplitSlot(const SGridControlItem* item)
{
	if (!item || !item->m_pItem || !m_pGridInv || item->m_pGridControl != m_pGridInv ||
		m_pGridInv->m_eGridType != TMEGRIDTYPE::GRID_DEFAULT || m_pGridInv->m_eItemType != TMEITEMTYPE::ITEMTYPE_NONE)
		return -1;

	const int index = item->m_pItem->sIndex;
	// Mounts use the amount effect byte for HP. The server refuses to split
	// every item outside its stack list, such as a sapphire pack.
	if (index <= 0 || index >= MAX_ITEMLIST || (index >= 2330 && index < 2390) ||
		!server_sale_quote::UnitStack(index))
		return -1;

	const int slot = GetCarrySlotForCell(m_pGridInv, item->m_nCellIndexX, item->m_nCellIndexY);
	return slot >= 0 && !IsNativeMixCarryReserved(slot) ? slot : -1;
}

void TMFieldScene::DropItem(unsigned int dwServerTime)
{
	if (!g_pCursor || !m_pMyHuman)
		return;
	auto pAttachItem = g_pCursor->m_pAttachedItem;
	if (!pAttachItem || !pAttachItem->m_pGridControl)
		return;

	if (m_lastDropTime && field_time::NotAfter(dwServerTime, *m_lastDropTime, 1000))
		return;

	int nAX = pAttachItem->m_nCellIndexX;
	int nAY = pAttachItem->m_nCellIndexY;

	MSG_DropItem stDrop{};
	stDrop.Header.ID = m_pMyHuman->m_dwID;
	stDrop.Header.Type = MSG_DropItem_Opcode;
	stDrop.Rotate = 0;
	stDrop.SourType = pAttachItem->m_pGridControl->CheckType(pAttachItem->m_pGridControl->m_eItemType,
		pAttachItem->m_pGridControl->m_eGridType);

	if (stDrop.SourType)
	{
		// A04-09: Carry/Cargo slots come only from the owning grid; a shop,
		// trade, skill or mix icon with the default item type yields -1.
		if (stDrop.SourType == 1)
		{
			// Drop from native Carry uses its single 9-column row-major slot.
			stDrop.SourPos = GetCarrySlotForCell(pAttachItem->m_pGridControl, nAX, nAY);
		}
		else if (stDrop.SourType == 2)
		{
			// Native Cargo also uses nine columns (Ghidra FUN_0052a737).
			stDrop.SourPos = GetCargoSlotForCell(pAttachItem->m_pGridControl, nAX, nAY);
		}
		else
			stDrop.SourPos = pAttachItem->m_pGridControl->CheckPos(pAttachItem->m_pGridControl->m_eItemType);
		if (stDrop.SourPos < 0)
			return;

		stDrop.GridX = (int)m_pMyHuman->m_vecPosition.x;
		stDrop.GridY = (int)m_pMyHuman->m_vecPosition.y;
		SendOneMessage((char*)&stDrop, sizeof(stDrop));
		m_lastDropTime = dwServerTime;
	}
}

int TMFieldScene::PickupDestination(TMItem* item)
{
	if (!m_pGridInv || !item || !g_pObjectManager)
		return -1;
	const auto& mob = g_pObjectManager->m_stMobData;
	const int shape = field_action::ItemGridShape(BASE_GetItemAbility(&item->m_stItem, EF_GRID));
	const auto cell = m_pGridInv->CanAddItemInEmpty(g_pItemGridXY[shape][0], g_pItemGridXY[shape][1]);
	const int slot = cell.x < 0 || cell.y < 0 ? -1 : cell.x + 9 * cell.y;
	return field_action::PickupHint(slot, BASE_GetItemAbility(&item->m_stItem, EF_VOLATILE) == 2,
		mob.Equip[13].sIndex, item->m_stItem.sIndex, mob.Carry, MAX_CARRY - 1);
}

int TMFieldScene::GetItem(TMItem* pItem)
{
	if (!m_pGridInv || !pItem || !m_pMyHuman)
		return 0;
	if (PickupDestination(pItem) >= 0)
	{
		m_pMyHuman->MoveGet(pItem);
		return 1;
	}

	if (auto pListBox = m_pChatList)
		pListBox->AddItem(new SListBoxItem(g_pMessageStringTable[1], 0xFFFFAAAA, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0));

	GetSoundAndPlay(33, 0, 0);
	m_dwGetItemTime = g_pTimerManager->GetServerTime();
	return 0;
}

void TMFieldScene::PrepareCarrySnapshot()
{
	m_pendingBargain.Cancel();
	m_pendingItemConfirmation.Cancel();
	if (m_pMessageBox && m_pMessageBox->IsVisible())
	{
		const auto message = m_pMessageBox->m_dwMessage;
		const bool carrySale = message == 890 && m_pGridInv &&
			field_interaction::FindOwnedItem(m_pGridInv->m_pItemList, m_pGridInv->m_nNumItem, SGridControl::m_pSellItem);
		if (carrySale || message == 38 || message == 84 || message == 883 || message == 1737)
			CancelFieldConfirmation();
	}
	// These editors refer to a Carry item. Gold and Cargo editors own separate state.
	if (m_nCoinMsgType == 6 || m_nCoinMsgType == 12)
		SetInVisibleInputCoin();
}

void TMFieldScene::CloseInventoryPeers(const SPanel* nextPanel)
{
	SGridControl::m_sLastMouseOverIndex = -1;
	if (m_pInputGoldPanel && m_pInputGoldPanel->IsVisible())
		SetInVisibleInputCoin();
	if (g_pCursor)
		g_pCursor->DetachItem();

	const auto shouldClose = [nextPanel](SPanel* panel)
	{
		return panel && panel != nextPanel && panel->IsVisible();
	};

	if (nextPanel != m_pSkillMPanel || !nextPanel)
		CloseSkillMaster();
	if (nextPanel && shouldClose(m_pPotalPanel))
		CancelPortalSelection();

	// AutoTrade uses Carry visibility to distinguish a buyer from a seller.
	// Close it before another panel changes Carry or its paired Cargo panel.
	if (shouldClose(m_pAutoTrade))
		SetVisibleAutoTrade(0, 0);
	if (shouldClose(m_pTradePanel))
		SetVisibleTrade(0);
	if (shouldClose(m_pShopPanel))
		SetVisibleShop(0);
	if (shouldClose(m_pHellgateStore))
		SetVisibleHellGateStore(0);
	const bool keepAutoTradeCargo = nextPanel && nextPanel == m_pAutoTrade && m_pAutoTrade->IsVisible();
	if (!keepAutoTradeCargo && shouldClose(m_pCargoPanel))
		SetVisibleCargo(0);
	if (shouldClose(m_pGambleStore))
		SetVisibleGamble(0, 0);
	for (int mixIndex = 1; mixIndex <= 6; ++mixIndex)
	{
		if (shouldClose(GetNativeMixPanel(mixIndex)))
			SetVisibleNativeMix(mixIndex, 0);
	}
}

void TMFieldScene::InitializeInventoryTrash()
{
	if (!m_pInvenPanel || !m_pControlContainer || m_pControlContainer->FindControl(B_INV_TRASH))
		return;
	auto close = m_pControlContainer->FindControl(368); // native inventory close button
	if (!close || close->m_pTop != m_pInvenPanel)
		return;
	auto button = new SButton(inventory_trash::TextureSet, inventory_trash::X, inventory_trash::Y,
		inventory_trash::Size, inventory_trash::Size, 0xFFFFFFFF, 1,
		ui_text::RowOr(g_UIString, ui_text::kInventoryTrashHint, "Delete every item"));
	button->SetControlID(B_INV_TRASH);
	button->SetEventListener(m_pControlContainer);
	// AddChild puts the button first, below the background of the window.
	close->SetPrevNode(button);
}

void TMFieldScene::SetVisibleInventory()
{
	if (!m_pInvenPanel && m_pControlContainer)
		m_pInvenPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_INV_PANEL));
	if (!m_pInvenPanel)
	{
		WYD748_DiagnosticsLog("compat inventory missing panel id=%u\r\n", TMP_INV_PANEL);
		return;
	}

	const bool gambleVisible = m_pGambleStore && m_pGambleStore->IsVisible();
	const bool visible = gambleVisible || !m_pInvenPanel->IsVisible();
	if (!visible && m_pMessageBox && m_pMessageBox->IsVisible())
	{
		switch (m_pMessageBox->m_dwMessage)
		{
		case 84:   // Bargain sale
		case 890:  // Sell item
		case 1737: // Entrance ticket
			CancelFieldConfirmation();
			break;
		}
	}
	CloseInventoryPeers();
	SetGridState();
	if (gambleVisible && m_pCPanel)
		m_pCPanel->SetVisible(0);
	if (m_pControlContainer)
	{
		if (auto skillButton = static_cast<SButton*>(m_pControlContainer->FindControl(TMB_SKILL)))
			skillButton->SetSelected(m_pSkillPanel && m_pSkillPanel->IsVisible());
	}
	m_pInvenPanel->SetVisible(visible);
	WYD748_DiagnosticsLog("compat inventory visible=%d\r\n", visible);
	if (g_pSoundManager)
	{
		if (auto pSoundData = g_pSoundManager->GetSoundData(51))
			pSoundData->Play(0, 0);
	}
	return;
}

void TMFieldScene::SetVisibleCargo(int bShow)
{
	if (!m_pCargoPanel || (!bShow && !m_pCargoPanel->IsVisible()))
		return;
	if (bShow)
	{
		CloseInventoryPeers(m_pCargoPanel);
		SetGridState();
	}
	else
	{
		m_dwCargoID = 0;
		if (m_nCoinMsgType == 0 || m_nCoinMsgType == 2)
			SetInVisibleInputCoin();
	}
	// Cargo in FieldScene2.bin is a single 7.48 page.  Do not touch the second
	// page or gamble controls that exist only in the imported 7.59 resource.
	if (bShow && m_pInvenPanel && g_pDevice)
	{
		// FUN_004484f3 (UI mode 2) moves only Inventory to its native spot
		// right of the viewport centre; Cargo keeps its current position.
		m_pInvenPanel->SetPos(
			m_pInvenPanel->m_nWidth * 0.5f + g_pDevice->m_dwScreenWidth * 0.5f + RenderDevice::UiPx(10.0f),
			g_pDevice->m_dwScreenHeight * 0.5f - m_pInvenPanel->m_nHeight * 0.5f);
	}
	m_pCargoPanel->SetVisible(bShow);
	if (m_pInvenPanel)
		m_pInvenPanel->SetVisible(bShow);
	GetSoundAndPlay(51, 0, 0);
	return;
}

SGridControlItem* TMFieldScene::GetAutoTradePriceItem() const
{
	auto pCargoGrid = GetCargoGridForSlot(m_nLastAutoTradePos);
	if (!pCargoGrid)
		return nullptr;
	int cargoX = 0;
	int cargoY = 0;
	GetCargoCellForSlot(m_nLastAutoTradePos, cargoX, cargoY);
	auto pCargoItem = pCargoGrid->GetAtItem(cargoX, cargoY);
	// A Cargo update can replace the visual at the same slot. Only the
	// visual marked by this prompt owns the pending price.
	return pCargoItem && pCargoItem->m_GCObj.dwColor == AutoTradePriceSelectionColor ? pCargoItem : nullptr;
}

void TMFieldScene::SetInVisibleInputCoin()
{
	if (m_nCoinMsgType == -1 && (!m_pInputGoldPanel || !m_pInputGoldPanel->IsVisible()))
		return;

	if (m_nCoinMsgType == 12)
	{
		auto pSplitItem = m_pGridInv ? field_interaction::FindOwnedItem(
			m_pGridInv->m_pItemList, m_pGridInv->m_nNumItem, SGridControl::m_pSellItem) : nullptr;
		SGridControl::m_pSellItem = nullptr;
		if (pSplitItem && pSplitItem->m_GCObj.dwColor == 0xFFFF00FF)
		{
			const int slot = GetCarrySlotForCell(m_pGridInv, pSplitItem->m_nCellIndexX, pSplitItem->m_nCellIndexY);
			pSplitItem->m_GCObj.dwColor = IsNativeMixCarryReserved(slot) ? 0xFFFF0000 : 0xFFFFFFFF;
		}
	}
	else if (m_nCoinMsgType == 6)
{
        m_stCapsuleItem.SourPos = -1;
        m_sealToken = 0;
    }
	else if (m_nCoinMsgType == coin_input::kRuneDonationMode)
		m_donationNpcTarget = 0;
	else if (m_nCoinMsgType == 8)
	{
		m_dwGuildPromptTargetID = 0;
		m_szGuildPromptTarget[0] = '\0';
	}
	m_nCoinMsgType = -1;
	// Native FUN_00447594 closes edit 627; the imported scene uses 65889.
	// Resolve through the active resource ABI and tolerate an absent optional UI.
	const unsigned int editControlID = TME_INPUT_GOLD;
	auto pEdit = m_pControlContainer
		? static_cast<SEditableText*>(m_pControlContainer->FindControl(editControlID))
		: nullptr;
	if (m_pInputGoldPanel)
		m_pInputGoldPanel->SetVisible(0);
	if (m_pInputBG2)
		m_pInputBG2->SetVisible(0);
	if (pEdit)
	{
		m_pControlContainer->ClearFocusedControl(pEdit);
		pEdit->m_strComposeText[0] = '\0';
		pEdit->SetText(nullptr);
	}

	if (auto pCargoItem = GetAutoTradePriceItem())
		pCargoItem->m_GCObj.dwColor = 0xFFFFFFFF;
	m_nLastAutoTradePos = -1;
	if (g_nKeyType == 1 && m_pControlContainer && !m_pControlContainer->m_pFocusControl &&
		m_pEditChat && m_pEditChat->IsVisible())
		m_pControlContainer->SetFocusedControl(m_pEditChat);
}

void TMFieldScene::SetInventoryGridType(TMEGRIDTYPE gridType)
{
	if (m_pGridInv)
		m_pGridInv->m_eGridType = gridType;
}

void TMFieldScene::SetGridState()
{
	SetInventoryGridType(TMEGRIDTYPE::GRID_DEFAULT);

	SetEquipGridState(1);
}

void TMFieldScene::SetEquipGridState(int bDefault)
{
	const auto gridType = bDefault == 1 ? TMEGRIDTYPE::GRID_DEFAULT : TMEGRIDTYPE::GRID_TRADENONE;
	for (int slot = 1; slot < MAX_EQUIPITEM; ++slot)
		if (auto* grid = EquipGrid(slot))
			grid->m_eGridType = gridType;

	// Mantua is never accepted as a trade source in the original behavior.
	if (m_pGridMantua)
		m_pGridMantua->m_eGridType = TMEGRIDTYPE::GRID_TRADENONE;
}

void TMFieldScene::UpdateMyHuman()
{
	STRUCT_MOB* pMobData = &g_pObjectManager->m_stMobData;

	appearance_refinement::Rebuild(*m_pMyHuman, *pMobData);

	float fCon = (float)m_pMyHuman->m_stScore.Con;
	m_pMyHuman->SetCharHeight(fCon);
	m_pMyHuman->SetRace(pMobData->Equip[0].sIndex);

	int nWeaponTypeL = BASE_GetItemAbility(&pMobData->Equip[6], 21);
	if (nWeaponTypeL == 41)
	{
		m_pMyHuman->m_stLookInfo.RightMesh = m_pMyHuman->m_stLookInfo.LeftMesh;
		m_pMyHuman->m_stLookInfo.RightSkin = m_pMyHuman->m_stLookInfo.LeftSkin;
		m_pMyHuman->m_stSancInfo.Sanc6 = m_pMyHuman->m_stSancInfo.Sanc7;
		m_pMyHuman->m_stSancInfo.Legend6 = m_pMyHuman->m_stSancInfo.Legend7;
	}

	m_pMyHuman->InitObject();
	m_pMyHuman->CheckWeapon(pMobData->Equip[6].sIndex, pMobData->Equip[7].sIndex);
	m_pMyHuman->InitAngle(0.0f, m_pMyHuman->m_fAngle, 0.0f);

	m_pMyHuman->CheckAffect();
}

int TMFieldScene::GetItemFromGround(unsigned int dwServerTime, bool prioritizePickup)
{
	const int selectedSlot = g_pObjectManager->m_cSelectShortSkill;
	if (field_action::ValidShortSkillSlot(selectedSlot) && g_pObjectManager->m_cShortSkill[selectedSlot] == 31)
		return 0;

	auto pOverItem = m_pMouseOverItem;
	if (!pOverItem || !pOverItem->m_bMouseOver)
		return 0;
	const int groundCells = BASE_GetItemAbility(&pOverItem->m_stItem, EF_GROUND);
	if (prioritizePickup && !field_action::CanPrioritizeGroundPickup(pOverItem->m_stItem.sIndex, groundCells))
		return 0;
	// A03-04 family: wrap-safe "now <= last pickup + 1000".
	if (field_time::NotAfter(dwServerTime, m_dwGetItemTime, 1000))
		return prioritizePickup;
	if (pOverItem->m_stItem.sIndex >= 1733 && pOverItem->m_stItem.sIndex <= 1736)
		return 1;
	if (pOverItem->m_stItem.sIndex >= 3145 && pOverItem->m_stItem.sIndex <= 3149)
		return 1;

	if (groundCells <= 0)
	{
		GetItem(pOverItem);
		return 1;
	}

	if (groundCells == 10 && pOverItem->m_stItem.sIndex >= 4100 && pOverItem->m_stItem.sIndex < 4200)
	{
		if (m_pGambleStore && m_pGambleStore->m_bVisible == 1)
			return 1;

		if (pOverItem->m_stItem.sIndex == 4102)
		{
			SetVisibleGamble(1, 2);
			return 1;
		}
		if (pOverItem->m_stItem.sIndex == 4103)
		{
			SetVisibleGamble(1, 1);
			return 1;
		}
	}

	MSG_UpdateItem stUpdateItem{};
	stUpdateItem.Header.ID = m_pMyHuman->m_dwID;
	stUpdateItem.ItemID = pOverItem->m_dwID;
	stUpdateItem.Header.Type = MSG_UpdateItem_Opcode;
	stUpdateItem.State = 1;
	SendPacket({reinterpret_cast<MSG_STANDARD*>(&stUpdateItem)->Type, reinterpret_cast<char*>(&stUpdateItem), sizeof(stUpdateItem)});

	m_dwGetItemTime = g_pTimerManager->GetServerTime();

	return 1;
}

void TMFieldScene::StartPotionDelay(STRUCT_ITEM* item, unsigned int now)
{
	const int hp = BASE_GetItemAbility(item, EF_HP);
	const int mp = BASE_GetItemAbility(item, EF_MP);
	const auto& score = g_pObjectManager->m_stMobData.CurrentScore;
	if (potion_delay::Restores(hp, mp, score.CurHP, score.MaxHP, score.CurMP, score.MaxMP))
		m_potionDelay.Start(now, potion_delay::Interval(hp, mp));
}

// Returns the last matching item of the sole 9x7 Carry, row by row toward zero
// (FUN_0044effc, FUN_0044f46b, FUN_004502a7).
template <typename Matches>
static SGridControlItem* FindLastCarryItem(SGridControl* grid, Matches matches)
{
	for (int row = 6; row >= 0; --row)
		for (int column = 8; column >= 0; --column)
		{
			auto* item = grid->GetItem(column, row);
			if (item && item->m_pItem && item->m_pGridControl && matches(item->m_pItem->sIndex))
				return item;
		}
	return nullptr;
}

bool TMFieldScene::CanUseItemAt(unsigned int now) const
{
	return !m_dwUseItemTime || now - m_dwUseItemTime >= 200;
}

// Carry index of an item, or -1. Slot 63 exists only as structure padding; the
// 7.48 Carry exposes 0..62.
int TMFieldScene::CarryUseSlot(const SGridControlItem* item) const
{
	int slot = m_pGridInv->CheckPos(item->m_pGridControl->m_eItemType);
	if (slot == -1)
		slot = item->m_nCellIndexX + 9 * item->m_nCellIndexY;
	return slot >= 0 && slot < MAX_CARRY - 1 ? slot : -1;
}

// Sends the intention. Inventory and stack counts change only through server
// snapshots.
void TMFieldScene::SendUseItem(int carrySlot, int equipSlot, unsigned int now)
{
	MSG_UseItem stUseItem{};
	stUseItem.Header.ID = g_pObjectManager->m_dwCharID;
	stUseItem.Header.Type = MSG_UseItem_Opcode;
	stUseItem.DestPos = equipSlot;
	stUseItem.SourType = 1;
	stUseItem.SourPos = carrySlot;
	stUseItem.GridX = (int)m_pMyHuman->m_vecPosition.x;
	stUseItem.GridY = (int)m_pMyHuman->m_vecPosition.y;
	SendPacket({stUseItem.Header.Type, reinterpret_cast<char*>(&stUseItem), sizeof(stUseItem)});
	m_dwUseItemTime = now;
}

char TMFieldScene::UsePotion(SGridControlItem* pItem)
{
	if (!pItem)
		return 0;
	if (BASE_GetItemAbility(pItem->m_pItem, EF_VOLATILE) != 1)
		return 0;
	if (m_pMyHuman->m_cCancel == 1)
		return 0;

	const unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	const int slot = CarryUseSlot(pItem);
	if (!CanUseItemAt(dwServerTime) || !m_potionDelay.Ready(dwServerTime) || slot < 0)
		return 0;

	SendUseItem(slot, 0, dwServerTime);
	StartPotionDelay(pItem->m_pItem, dwServerTime);
	GetSoundAndPlay(41, 0, 0);
	UpdateScoreUI();
	return 1;
}

char TMFieldScene::UseHPotion()
{
	if (!m_pGridInv || !m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return 0;
	return UsePotion(FindLastCarryItem(m_pGridInv, [](int index) {
		return index == 4097 || index == 3431 || index == 3322 || index == 3477 ||
			index >= 400 && index <= 404 || index >= 428 && index <= 431 || index >= 680 && index <= 685;
	}));
}

char TMFieldScene::UseMPotion()
{
	if (!m_pGridInv || !m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return 0;
	return UsePotion(FindLastCarryItem(m_pGridInv, [](int index) {
		return index == 3323 || index == 3472 ||
			index >= 405 && index <= 409 || index >= 432 && index <= 435 || index >= 686 && index <= 691;
	}));
}

void TMFieldScene::UsePPotion()
{
	if (!m_pGridInv || !m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return;

	SGridControlItem* pItem = nullptr;
	// FUN_0044F88F scans X first, then Y, and deliberately skips item 3378.
	for (int nX = 8; nX >= 0 && !pItem; --nX)
	{
		for (int nY = 6; nY >= 0; --nY)
		{
			auto* pCandidate = m_pGridInv->GetItem(nX, nY);
			if (pCandidate && pCandidate->m_pItem
				&& native_score_hud::IsCourageTonic(pCandidate->m_pItem->sIndex)
				&& pCandidate->m_pItem->sIndex != 3378)
			{
				pItem = pCandidate;
				break;
			}
		}
	}

	if (!pItem || !pItem->m_pGridControl)
		return;

	const unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	const int slot = CarryUseSlot(pItem);
	if (!CanUseItemAt(dwServerTime) || slot < 0)
		return;

	SendUseItem(slot, 0, dwServerTime);
	GetSoundAndPlay(41, 0, 0);
	UpdateScoreUI();
}

int TMFieldScene::IsFeedPotion(short sMountIndex, short sItemIndex)
{
	if ((sMountIndex == 2330 || sMountIndex == 2360) && sItemIndex == 2420)
		return 1;
	if ((sMountIndex == 2331 || sMountIndex == 2361) && (sItemIndex == 2421 || sItemIndex == 3368))
		return 1;
	if ((sMountIndex == 2332 || sMountIndex == 2362) && (sItemIndex == 2422 || sItemIndex == 3369))
		return 1;
	if ((sMountIndex == 2333 || sMountIndex == 2363) && (sItemIndex == 2423 || sItemIndex == 3370))
		return 1;
	if ((sMountIndex == 2334 || sMountIndex == 2364) && (sItemIndex == 2424 || sItemIndex == 3371))
		return 1;
	if ((sMountIndex == 2335 || sMountIndex == 2365) && (sItemIndex == 2425 || sItemIndex == 3372))
		return 1;
	if ((sMountIndex >= 2336 && sMountIndex <= 2345 || sMountIndex >= 2366 && sMountIndex <= 2375 || sMountIndex >= 2960 && sMountIndex < 3000) &&
		(sItemIndex == 2426 || sItemIndex == 3373))
	{
		return 1;
	}
	if ((sMountIndex == 2346 || sMountIndex == 2376) && (sItemIndex == 2436 || sItemIndex == 3383))
		return 1;
	if ((sMountIndex == 2347 || sMountIndex == 2377) && (sItemIndex == 2437 || sItemIndex == 3384))
		return 1;
	if ((sMountIndex == 2349 || sMountIndex == 2379) && (sItemIndex == 2427 || sItemIndex == 3374))
		return 1;
	if ((sMountIndex == 2350 || sMountIndex == 2380) && (sItemIndex == 2428 || sItemIndex == 3375))
		return 1;
	if ((sMountIndex >= 2351 && sMountIndex <= 2353 || sMountIndex >= 2381 && sMountIndex <= 2383) && (sItemIndex == 2429 || sItemIndex == 3376))
		return 1;
	if ((sMountIndex >= 2354 && sMountIndex <= 2356 || sMountIndex >= 2384 && sMountIndex <= 2386) && (sItemIndex == 2430 || sItemIndex == 3377))
		return 1;
	if ((sMountIndex == 2357 || sMountIndex == 2387) && (sItemIndex == 2426 || sItemIndex == 3373))
		return 1;
	if ((sMountIndex == 2358 || sMountIndex == 2388) && (sItemIndex == 2429 || sItemIndex == 3376))
		return 1;
	if ((sMountIndex == 2378 || sMountIndex == 2348) && (sItemIndex == 3465 || sItemIndex == 2438))
		return 1;
	if ((sMountIndex == 2389 || sMountIndex == 2359) && (sItemIndex == 3466 || sItemIndex == 2439))
		return 1;
	return 0;
}

char TMFieldScene::FeedMount()
{
	if (!m_pGridInv || !m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return 0;

	const short mount = g_pObjectManager->m_stMobData.Equip[14].sIndex;
	auto* pItem = FindLastCarryItem(m_pGridInv, [&](short index) { return IsFeedPotion(mount, index) != 0; });
	if (!pItem)
		return 0;
	if (BASE_GetItemAbility(pItem->m_pItem, EF_VOLATILE) != 15)
		return 0;

	const unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	const int slot = CarryUseSlot(pItem);
	if (!CanUseItemAt(dwServerTime) || slot < 0)
		return 0;

	SendUseItem(slot, 14, dwServerTime);
	UpdateScoreUI();
	return 1;
}

void TMFieldScene::UseTicket(int nCellX, int nCellY)
{
	// FUN_0045061f resolves EF_VOLATILE 14 directly against FieldScene2 Carry;
	// control 65554 and page arithmetic belong to a later client resource.
	if (!m_pGridInv || !m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return;
	auto pItem = m_pGridInv->GetItem(nCellX, nCellY);
	if (!pItem || !pItem->m_pItem || !pItem->m_pGridControl)
		return;
	if (BASE_GetItemAbility(pItem->m_pItem, EF_VOLATILE) != 14)
		return;

	const unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	const int slot = CarryUseSlot(pItem);
	if (!CanUseItemAt(dwServerTime) || slot < 0)
		return;

	SendUseItem(slot, 0, dwServerTime);
	GetSoundAndPlay(47, 0, 0);
	UpdateScoreUI();
}

void TMFieldScene::VisibleInputCharName(SGridControlItem* pItem, int nCellX, int nCellY)
{
	if (!pItem || !pItem->m_pItem || !pItem->m_pGridControl || !m_pGridInv ||
		!m_pInputGoldPanel || !m_pControlContainer || !g_pObjectManager || !g_pTimerManager)
		return;

	unsigned int dwServerTime = g_pTimerManager->GetServerTime();

	if (CanUseItemAt(dwServerTime))
	{
		// Capsule naming stores the same 0..62 Carry index for the later send.
		const int SourPos = CarryUseSlot(pItem);
		if (SourPos < 0)
			return;

		memset(&m_stCapsuleItem, 0, sizeof(m_stCapsuleItem));
		m_stCapsuleItem.Header.ID = g_pObjectManager->m_dwCharID;
		m_stCapsuleItem.Header.Type = 972;
		m_stCapsuleItem.SourType = 1;
		m_stCapsuleItem.SourPos = SourPos;
		m_stCapsuleItem.ItemID = 0;
		m_stCapsuleItem.GridX = nCellX;
		m_stCapsuleItem.GridY = nCellY;
        if (++m_sealSequence == 0) ++m_sealSequence;
        m_sealToken = 0;
        m_selectedSeal = *pItem->m_pItem;
        static_assert(sizeof(STRUCT_ITEM) == sizeof(seal_selection::Request::Item));
        seal_selection::Request selection{};
        selection.Header.Type = seal_selection::Opcode;
        selection.Header.ID = g_pObjectManager->m_dwCharID;
        selection.Version = 1;
        selection.Slot = static_cast<unsigned char>(SourPos);
        selection.Sequence = m_sealSequence;
        memcpy(selection.Item, &m_selectedSeal, sizeof(selection.Item));
        SendOneMessage(reinterpret_cast<char*>(&selection), sizeof(selection));

		auto pText = static_cast<SText*>(m_pControlContainer->FindControl(630));
		auto pEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(627));

		if (pText && pEdit)
		{
			m_nCoinMsgType = 6;
			pText->SetText(const_cast<char*>(ui_text::RowOr(g_UIString, ui_text::kCapsuleName, "Name: 4-12 letters (A-Z)")), 0);
			m_pControlContainer->SetFocusedControl(pEdit);
			m_pInputGoldPanel->SetVisible(1);

			auto pInputBG2 = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_INPUT_BG2));

			if (pInputBG2)
				pInputBG2->SetVisible(1);

			pEdit->m_nMaxStringLen = 12;
		}
	}
}

bool TMFieldScene::UseItem(SGridControlItem* pItem, int nType, int nItemSIndex, int nCellX, int nCellY)
{
	if (!pItem || !pItem->m_pItem || !pItem->m_pGridControl || !m_pGridInv ||
		!m_pMyHuman || !g_pObjectManager || !g_pTimerManager)
		return false;

	unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	if (nType == potion_delay::PotionVolatile && !m_potionDelay.Ready(dwServerTime))
		return false;

	if (CanUseItemAt(dwServerTime))
	{
		if (nItemSIndex == 5338 || nItemSIndex == 3020)
			return RequestStone(GetCarrySlotForCell(pItem->m_pGridControl, pItem->m_nCellIndexX, pItem->m_nCellIndexY), *pItem->m_pItem);
		// FUN_00465f85 sends one row-major Carry index.
		const int slot = CarryUseSlot(pItem);
		if (slot < 0)
			return false;

		SendUseItem(slot, nType == 15 ? 14 : 0, dwServerTime);
		if (nType == potion_delay::PotionVolatile)
			StartPotionDelay(pItem->m_pItem, dwServerTime);

		int nSoundIndex = 41;

		if (nType >= 11 && nType <= 13)
			nSoundIndex = 54;

		if (nType != 19 && g_pSoundManager)
		{
			auto pSoundData = g_pSoundManager->GetSoundData(nSoundIndex);

			if (pSoundData)
				pSoundData->Play(0, 0);
		}

		UpdateScoreUI();
		return true;
	}
	return false;
}

bool TMFieldScene::SendCapsuleItem()
{
	if (!m_pControlContainer || !m_pGridInv || !m_pMyHuman || !m_pInputGoldPanel || !g_pTimerManager)
		return false;
	unsigned int dwServerTime = g_pTimerManager->GetServerTime();
	if (m_dwUseItemTime && dwServerTime - m_dwUseItemTime < 200)
		return false;
	auto pEditID = static_cast<SEditableText*>(m_pControlContainer->FindControl(627));
	if (!pEditID || m_stCapsuleItem.SourPos < 0 || m_stCapsuleItem.SourPos >= MAX_CARRY - 1)
		return false;
	auto pItem = m_pGridInv->GetItem(m_stCapsuleItem.GridX, m_stCapsuleItem.GridY);
	if (!pItem || !pItem->m_pItem || pItem->m_pItem->sIndex != 3443 ||
		pItem->m_pItem->stEffect[0].cEffect != 59 ||
		memcmp(pItem->m_pItem, &m_selectedSeal, 8) ||
		pItem->m_nCellIndexX + 9 * pItem->m_nCellIndexY != m_stCapsuleItem.SourPos)
	{
		SetInVisibleInputCoin();
		return false;
	}
	if (!m_sealToken)
	{
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kSealPending,
				"Wait for a response, or close and select the seal again."), 4000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return false;
	}

	const char* name = pEditID->GetText();
	if (!character_name::ValidCapsuleName(name))
	{
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kCapsuleName, "Name: 4-12 letters (A-Z)"), 2000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return false;
	}

	// Keep the selected inventory coordinates and editor until the scene changes.
	auto extraction = m_stCapsuleItem;
	extraction.GridX = static_cast<int>(m_pMyHuman->m_vecPosition.x);
	extraction.GridY = static_cast<int>(m_pMyHuman->m_vecPosition.y);
	sprintf_s(extraction.NewMobname, "%s", name);
	char request[60]{};
	extraction.Header.Type = 0x7F49;
	memcpy(request, &extraction, 52);
	memcpy(request + 52, &m_sealToken, 8);
	if (!QueueClientPacket(request, sizeof(request)))
		return false;
	m_sealToken = 0;
	m_dwUseItemTime = dwServerTime;

	// The server publishes the capsule result after validation and persistence.

	return true;
}
