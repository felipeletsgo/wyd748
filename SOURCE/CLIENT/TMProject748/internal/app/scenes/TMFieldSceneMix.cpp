#include "pch.h"
#include "TMFieldScene.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "TMItem.h"
#include "WYD748Assets.h"
#include "TMGround.h"
#include "TMHuman.h"
#include "ClientDiagnostics.h"
#include "ItemEffect.h"
#include "../../wire/CombineCompleteContract.h"
#include "../../ui/NativeAylinPreview.h"
#include "../../ui/OdinComposition.h"

#include <utility>

SPanel* TMFieldScene::GetNativeMixPanel(int mixIndex) const
{
	switch (mixIndex)
	{
	case 1: return m_pItemMixPanel;
	case 2: return m_pItemMixPanel2;
	case 3: return m_pItemMixPanel3;
	case 4: return m_pItemMixPanel4;
	case 5: return m_pItemMixPanel5;
	case 6: return m_pItemMixPanel6;
	default: return nullptr;
	}
}

SGridControl* TMFieldScene::GetNativeMixGrid(int mixIndex, int slot) const
{
	if (slot < 0 || slot >= GetNativeMixSlotCount(mixIndex))
		return nullptr;

	switch (mixIndex)
	{
	case 1: return m_pGridItemMix[slot];
	case 2: return m_pGridItemMix2[slot];
	case 3: return m_pGridItemMix3[slot];
	case 4: return m_pGridItemMix4[slot];
	case 5: return m_pGridItemMix5[slot];
	case 6: return m_pGridItemMix6[slot];
	default: return nullptr;
	}
}

MSG_CombineItem* TMFieldScene::GetNativeMixPacket(int mixIndex)
{
	if (!g_pObjectManager)
		return nullptr;

	switch (mixIndex)
	{
	case 1: return &g_pObjectManager->m_stCombineItem;
	case 2: return &g_pObjectManager->m_stCombineItem2;
	case 3: return &g_pObjectManager->m_stCombineItem3;
	case 4: return &g_pObjectManager->m_stCombineItem4;
	case 5: return &g_pObjectManager->m_stCombineItem5;
	case 6: return &g_pObjectManager->m_stCombineItem6;
	default: return nullptr;
	}
}

int TMFieldScene::GetNativeMixSlotCount(int mixIndex) const
{
	switch (mixIndex)
	{
	case 1:
	case 2:
		return 8;
	case 3:
		return 6;
	case 4:
	case 6:
		return 3;
	case 5:
		return 7;
	default:
		return 0;
	}
}

void TMFieldScene::ResetNativeMixPacket(int mixIndex)
{
	auto packet = GetNativeMixPacket(mixIndex);
	if (!packet)
		return;

	// Every 7.48 artisan packet starts with no staged inventory position. Keep
	// this reset side-effect free so it is safe before any mix UI is opened.
	memset(packet, 0, sizeof(*packet));
	packet->Header.ID = m_pMyHuman ? m_pMyHuman->m_dwID : g_pObjectManager->m_dwCharID;
	switch (mixIndex)
	{
	case 1: packet->Header.Type = MSG_CombineItem_Opcode; break;
	case 2: packet->Header.Type = MSG_CombineItemAylin_Opcode; break;
	case 3: packet->Header.Type = MSG_CombineItemAgatha_Opcode; break;
	case 4: packet->Header.Type = MSG_CombineItemTiny_Opcode; break;
	case 5: packet->Header.Type = MSG_CombineItemLindy_Opcode; break;
	case 6: packet->Header.Type = MSG_CombineItemEhre_Opcode; break;
	}
	for (int slot = 0; slot < 8; ++slot)
		packet->CarryPos[slot] = -1;
}

void TMFieldScene::ClearNativeMix(int mixIndex, bool keepPanelState)
{
	if (m_pMessageBox && NativeMixIndexForControl(m_pMessageBox->m_dwMessage) == mixIndex)
	{
		m_pMessageBox->SetVisible(0);
		m_pMessageBox->m_dwMessage = 0;
	}
	if (!keepPanelState && m_compositionRequestPanel == mixIndex)
		m_compositionRequestPanel = 0;
	auto packet = GetNativeMixPacket(mixIndex);
	if (!packet)
		return;

	const int slotCount = GetNativeMixSlotCount(mixIndex);
	for (int slot = 0; slot < slotCount; ++slot)
	{
		// A red Carry item is only restored from the packet that owns its clone;
		// this prevents one mix panel from unlocking an item staged elsewhere.
		const int carrySlot = packet->CarryPos[slot];
		if (carrySlot >= 0)
		{
			int carryX = 0;
			int carryY = 0;
			GetCarryCellForSlot(carrySlot, carryX, carryY);
			auto carryGrid = GetCarryGridForSlot(carrySlot);
			auto carryItem = carryGrid ? carryGrid->GetAtItem(carryX, carryY) : nullptr;
			if (carryItem)
				carryItem->m_GCObj.dwColor = 0xFFFFFFFF;
		}

		auto mixGrid = GetNativeMixGrid(mixIndex, slot);
		auto stagedItem = mixGrid ? mixGrid->PickupItem(0, 0) : nullptr;
		if (g_pCursor && g_pCursor->m_pAttachedItem == stagedItem)
			g_pCursor->m_pAttachedItem = nullptr;
		SAFE_DELETE(stagedItem);
	}

	ResetNativeMixPacket(mixIndex);
	if (mixIndex == 2)
		RefreshNativeMixPreview();

	if (!keepPanelState)
	{
		SetInventoryGridType(TMEGRIDTYPE::GRID_DEFAULT);
		SetEquipGridState(1);
	}
}

bool TMFieldScene::IsNativeMixCarryReserved(int carrySlot)
{
	if (carrySlot < 0)
		return false;

	for (int mixIndex = 1; mixIndex <= 6; ++mixIndex)
	{
		const auto panel = GetNativeMixPanel(mixIndex);
		const auto packet = GetNativeMixPacket(mixIndex);
		if (!panel || !panel->IsVisible() || !packet)
			continue;

		for (int slot = 0; slot < GetNativeMixSlotCount(mixIndex); ++slot)
		{
			if (packet->CarryPos[slot] == carrySlot && packet->Item[slot].sIndex > 0)
				return true;
		}
	}
	return false;
}

void TMFieldScene::RefreshNativeMixCarry()
{
	for (int mixIndex = 1; mixIndex <= 6; ++mixIndex)
	{
		const auto panel = GetNativeMixPanel(mixIndex);
		const auto packet = GetNativeMixPacket(mixIndex);
		if (!panel || !panel->IsVisible() || !packet)
			continue;

		for (int slot = 0; slot < GetNativeMixSlotCount(mixIndex); ++slot)
		{
			const int carrySlot = packet->CarryPos[slot];
			if (carrySlot < 0)
				continue;

			int x = 0, y = 0;
			GetCarryCellForSlot(carrySlot, x, y);
			const auto grid = GetCarryGridForSlot(carrySlot);
			const auto item = grid ? grid->GetAtItem(x, y) : nullptr;
			if (!item || !item->m_pItem || std::memcmp(item->m_pItem, &packet->Item[slot], sizeof(STRUCT_ITEM)) != 0)
			{
				// Clear the invalid recipe while preserving its panel and any request already sent.
				ClearNativeMix(mixIndex, true);
				break;
			}
			item->m_GCObj.dwColor = 0xFFFF0000;
		}
	}
}

void TMFieldScene::RefreshNativeMixPreview()
{
	for (auto grid : m_pGridMixResult)
	{
		if (!grid)
			continue;
		auto preview = grid->PickupItem(0, 0);
		if (g_pCursor && g_pCursor->m_pAttachedItem == preview)
			g_pCursor->m_pAttachedItem = nullptr;
		SAFE_DELETE(preview);
	}

	auto panel = GetNativeMixPanel(2);
	auto packet = GetNativeMixPacket(2);
	if (!panel || !panel->IsVisible() || !packet)
		return;
	static_assert(native_aylin::RefinementEffect == EF_SANC);
	std::array<STRUCT_ITEM, 4> results{};
	if (!native_aylin::Build(packet->Item[0], packet->Item[1],
		packet->Item[3].sIndex, BASE_GetItemSanc(&packet->Item[0]), results))
		return;

	for (int slot = 0; slot < 4; ++slot)
	{
		if (!m_pGridMixResult[slot])
			continue;
		auto itemCopy = new STRUCT_ITEM(results[slot]);
		auto preview = new SGridControlItem(nullptr, itemCopy, 0.0f, 0.0f);
		if (m_pGridMixResult[slot]->AddItem(preview, 0, 0) != 1)
			SAFE_DELETE(preview);
	}
}

void TMFieldScene::DoNativeMix(int mixIndex)
{
	auto panel = GetNativeMixPanel(mixIndex);
	auto packet = GetNativeMixPacket(mixIndex);
	if (!panel || !panel->IsVisible() || !packet || !g_pSocketManager)
		return;
	if (m_mixNpcPanel == mixIndex && !IsNpcInInteractionRange(m_mixNpcTarget))
	{
		SetVisibleNativeMix(mixIndex, 0);
		return;
	}
	const auto connection = g_pSocketManager->ConnectionGeneration();
	if (g_pObjectManager->m_compositionReply.Waiting(connection))
		return;

	auto rejectRecipe = [this]()
	{
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(g_pMessageStringTable[274], 2000);
			m_pMessagePanel->SetVisible(1, 1);
		}
	};
	auto hasItem = [packet](int slot)
	{
		return packet->Item[slot].sIndex > 0;
	};

	bool valid = true;
	switch (mixIndex)
	{
	case 1:
		if (g_nCombineMode == 1)
		{
			for (int slot = 0; slot < 6; ++slot)
				valid = valid && hasItem(slot);
		}
		packet->Header.Type = MSG_CombineItem_Opcode;
		break;
	case 2:
		packet->Header.Type = MSG_CombineItemAylin_Opcode;
		break;
	case 3:
		valid = hasItem(0) && hasItem(1);
		for (int slot = 2; slot < 6; ++slot)
			valid = valid && packet->Item[slot].sIndex == 3140;
		packet->Header.Type = MSG_CombineItemAgatha_Opcode;
		break;
	case 4:
		valid = hasItem(0) && hasItem(1);
		packet->Header.Type = MSG_CombineItemTiny_Opcode;
		break;
	case 5:
		if (g_nCombineMode == 0)
		{
			valid = hasItem(0) && hasItem(1);
			packet->Header.Type = MSG_CombineItemLindy_Opcode;
		}
		else if (g_nCombineMode == 2)
		{
			const int first = packet->Item[0].sIndex;
			if (first == 413)
			{
				for (int slot = 0; slot < 7; ++slot)
					valid = valid && packet->Item[slot].sIndex == 413;
			}
			else if (first == 4127)
			{
				valid = odin_composition::AcceptsSealRecipe(packet->Item);
			}
			else if (first >= 5110 && first <= 5133)
			{
				for (int slot = 0; slot < 7; ++slot)
					valid = valid && packet->Item[slot].sIndex >= 5110 && packet->Item[slot].sIndex <= 5133;
			}
			else if (first == 421)
			{
				for (int slot = 0; slot < 7; ++slot)
					valid = valid && packet->Item[slot].sIndex == 421 + slot;
			}
			else if (first == 4043)
			{
				const int targetIndex = packet->Item[2].sIndex;
				const int targetLevel = targetIndex > 0 && targetIndex < MAX_ITEMLIST
					? BASE_GetItemSanc(&packet->Item[2]) : -1;
				valid = odin_composition::AcceptsBlessedRefinementRecipe(packet->Item, targetLevel);
			}
			else
				valid = false;
			packet->Header.Type = MSG_CombineItemOdin_Opcode;
		}
		else
			valid = false;
		break;
	case 6:
		valid = hasItem(0) && hasItem(1) && hasItem(2);
		packet->Header.Type = MSG_CombineItemEhre_Opcode;
		break;
	default:
		valid = false;
		break;
	}

	if (!valid)
	{
		rejectRecipe();
		return;
	}

	bool hasCarryItem = false;
	for (int slot = 0; slot < GetNativeMixSlotCount(mixIndex); ++slot)
		hasCarryItem = hasCarryItem || packet->CarryPos[slot] >= 0;
	if (hasCarryItem && QueueClientPacket(reinterpret_cast<char*>(packet), sizeof(*packet)))
	{
		g_pObjectManager->m_compositionReply.Begin(connection, timeGetTime());
		m_compositionRequestPanel = mixIndex;
	}
}

void TMFieldScene::SetVisibleNativeMix(int mixIndex, int bShow)
{
	auto panel = GetNativeMixPanel(mixIndex);
	if (!panel || (!bShow && !panel->IsVisible()))
		return;

	SGridControl::m_sLastMouseOverIndex = -1;
	if (m_pInputGoldPanel && m_pInputGoldPanel->IsVisible())
		SetInVisibleInputCoin();

	if (bShow)
	{
		CloseInventoryPeers(panel);

		if (m_pSkillPanel) m_pSkillPanel->SetVisible(0);
		if (m_pSkillMPanel) m_pSkillMPanel->SetVisible(0);
		if (m_pCPanel) m_pCPanel->SetVisible(0);
		if (m_pInvenPanel) m_pInvenPanel->SetVisible(1);
		PositionCompatNativeMixPanels();

		ClearNativeMix(mixIndex);
		panel->SetVisible(1);
		if (g_pDevice) g_pDevice->m_nWidthShift = 0;
		// Native 7.48 uses odd Carry types 13..23 for ItemMix1..6. The modern
		// enum names at these values are unrelated and must not drive dispatch.
		SetInventoryGridType(static_cast<TMEGRIDTYPE>(mixIndex * 2 + 11));
		SetEquipGridState(0);
	}
	else
	{
		panel->SetVisible(0);
		if (m_mixNpcPanel == mixIndex)
		{
			m_mixNpcTarget = 0;
			m_mixNpcPanel = 0;
		}
		ClearNativeMix(mixIndex);
		if (m_pInvenPanel && m_pInvenPanel->IsVisible())
			m_pInvenPanel->SetVisible(0);
		if (g_pDevice) g_pDevice->m_nWidthShift = 0;
	}

	GetSoundAndPlay(51, 0, 0);
}

int TMFieldScene::TryStageNativeMixItem(SGridControl* sourceGrid,
	SGridControlItem* sourceItem, SGridControl* preferredTarget)
{
	if (!sourceGrid || !sourceItem || !sourceItem->m_pItem)
		return -1;

	int activeMix = 0;
	for (int mixIndex = 1; mixIndex <= 6; ++mixIndex)
	{
		auto panel = GetNativeMixPanel(mixIndex);
		if (panel && panel->IsVisible())
		{
			activeMix = mixIndex;
			break;
		}
	}
	if (!activeMix || sourceGrid->m_eGridType != static_cast<TMEGRIDTYPE>(activeMix * 2 + 11))
		return -1;

	const int carrySlot = GetCarrySlotForCell(sourceGrid,
		sourceItem->m_nCellIndexX, sourceItem->m_nCellIndexY);
	if (carrySlot < 0)
		return -1;
	if (sourceItem->m_GCObj.dwColor != 0xFFFFFFFF)
		return 1;
	if (m_compositionRequestPanel == activeMix)
		return 1;

	int targetSlot = -1;
	for (int slot = 0; slot < GetNativeMixSlotCount(activeMix); ++slot)
	{
		auto targetGrid = GetNativeMixGrid(activeMix, slot);
		if (preferredTarget && targetGrid == preferredTarget)
		{
			targetSlot = slot;
			break;
		}
		if (!preferredTarget && targetSlot < 0 && targetGrid && !targetGrid->GetItem(0, 0))
			targetSlot = slot;
	}
	if (targetSlot < 0)
		return preferredTarget ? -1 : 1;

	auto targetGrid = GetNativeMixGrid(activeMix, targetSlot);
	if (!targetGrid || targetGrid->GetItem(0, 0))
		return 1;
	auto packet = GetNativeMixPacket(activeMix);
	if (!packet)
		return 1;

	auto itemCopy = new STRUCT_ITEM;
	if (!itemCopy)
		return 1;
	memcpy(itemCopy, sourceItem->m_pItem, sizeof(*itemCopy));
	auto stagedItem = new SGridControlItem(nullptr, itemCopy, 0.0f, 0.0f);
	if (!stagedItem)
	{
		delete itemCopy;
		return 1;
	}
	// Publish the staged item only after the grid takes ownership; on failure,
	// the original item remains on the cursor without a partial local packet mutation.
	if (targetGrid->AddItem(stagedItem, 0, 0) != 1)
	{
		SAFE_DELETE(stagedItem);
		return 1;
	}
	memcpy(&packet->Item[targetSlot], sourceItem->m_pItem, sizeof(packet->Item[targetSlot]));
	packet->CarryPos[targetSlot] = static_cast<char>(carrySlot);
	sourceItem->m_GCObj.dwColor = 0xFFFF0000;
	if (g_pCursor) g_pCursor->DetachItem();
	if (activeMix == 2)
		RefreshNativeMixPreview();
	return 1;
}

int TMFieldScene::TryRemoveNativeMixItem(SGridControl* mixGrid)
{
	if (!mixGrid)
		return -1;

	for (int mixIndex = 1; mixIndex <= 6; ++mixIndex)
	{
		auto panel = GetNativeMixPanel(mixIndex);
		if (!panel || !panel->IsVisible())
			continue;

		for (int slot = 0; slot < GetNativeMixSlotCount(mixIndex); ++slot)
		{
			if (GetNativeMixGrid(mixIndex, slot) != mixGrid)
				continue;
			if (m_compositionRequestPanel == mixIndex)
				return 1;

			auto packet = GetNativeMixPacket(mixIndex);
			auto stagedItem = mixGrid->PickupItem(0, 0);
			if (!stagedItem || !packet)
				return 1;

			const int carrySlot = packet->CarryPos[slot];
			if (carrySlot >= 0)
			{
				int carryX = 0;
				int carryY = 0;
				GetCarryCellForSlot(carrySlot, carryX, carryY);
				auto carry = GetCarryGridForSlot(carrySlot);
				auto sourceItem = carry ? carry->GetAtItem(carryX, carryY) : nullptr;
				if (sourceItem)
					sourceItem->m_GCObj.dwColor = 0xFFFFFFFF;
			}
			memset(&packet->Item[slot], 0, sizeof(packet->Item[slot]));
			packet->CarryPos[slot] = -1;
			if (g_pCursor && g_pCursor->m_pAttachedItem == stagedItem)
				g_pCursor->m_pAttachedItem = nullptr;
			SAFE_DELETE(stagedItem);
			if (mixIndex == 2)
				RefreshNativeMixPreview();
			return 1;
		}
	}

	return -1;
}

int TMFieldScene::NativeMixIndexForControl(unsigned int controlID)
{
	switch (controlID)
	{
	case B_ITEMMIX_RUN:
	case TMB_ITEMMIX_RUN: return 1;
	case TMB_ITEMMIX2_RUN: return 2;
	case TMB_ITEMMIX3_RUN: return 3;
	case TMB_ITEMMIX4_RUN: return 4;
	case TMB_ITEMMIX5_RUN: return 5;
	case TMB_ITEMMIX6_RUN: return 6;
	default: return 0;
	}
}

void TMFieldScene::SetVisibleMixItem(int bShow)
{
	SetVisibleNativeMix(1, bShow);
}

void TMFieldScene::SetVisibleMixItem2(int bShow)
{
	SetVisibleNativeMix(2, bShow);
}

void TMFieldScene::SetVisibleMixItem3(int bShow)
{
	SetVisibleNativeMix(3, bShow);
}

void TMFieldScene::SetVisibleMixItemTiini(int bShow)
{
	SetVisibleNativeMix(4, bShow);
}

void TMFieldScene::SetVisibleMixItem5(int bShow)
{
	SetVisibleNativeMix(5, bShow);
}

void TMFieldScene::SetVisibleMixItem6(int bShow)
{
	SetVisibleNativeMix(6, bShow);
}

int TMFieldScene::OnPacketCombineComplete(MSG_STANDARD* pStd)
{
	if (!pStd || pStd->Size != kCombineCompletePacketSize ||
		reinterpret_cast<const MSG_STANDARDPARM*>(pStd)->Parm > 2)
		return 0;
	if (!g_pObjectManager || !g_pSocketManager ||
		!g_pObjectManager->m_compositionReply.Finish(g_pSocketManager->ConnectionGeneration()))
		return 1;

	const int mixIndex = std::exchange(m_compositionRequestPanel, 0);
	const auto panel = GetNativeMixPanel(mixIndex);
	if (panel && panel->IsVisible())
		SetVisibleNativeMix(mixIndex, 0);
	return 1;
}

int TMFieldScene::MouseClick_MixNPC(TMHuman* pOver)
{
	if (!pOver || !m_pGround || pOver->m_dwID < 1000)
		return 0;

	const int chunkX = static_cast<int>(m_pGround->m_vecOffsetIndex.x);
	const int chunkY = static_cast<int>(m_pGround->m_vecOffsetIndex.y);
	// One line per NPC click: the artisan route depends on head, Merchant,
	// ground chunk and the six FieldScene2 panels all matching at once.
	WYD748_DiagnosticsLog("mix npc click id=%u head=%d merchant=0x%02X chunk=%d,%d panels=%p/%p/%p/%p/%p/%p\r\n",
		pOver->m_dwID, pOver->m_sHeadIndex, static_cast<unsigned int>(pOver->m_stScore.Merchant & 0xFF),
		chunkX, chunkY, m_pItemMixPanel, m_pItemMixPanel2, m_pItemMixPanel3,
		m_pItemMixPanel4, m_pItemMixPanel5, m_pItemMixPanel6);
	auto toggleMix = [this, pOver](int mixIndex)
	{
		auto panel = GetNativeMixPanel(mixIndex);
		if (!panel)
			return false;
		const bool opening = !panel->IsVisible();
		SetVisibleNativeMix(mixIndex, opening);
		if (opening)
		{
			m_mixNpcTarget = pOver->m_dwID;
			m_mixNpcPanel = mixIndex;
		}
		return true;
	};

	// FUN_0045ee28 (native NPC click router) checks these routes in this exact
	// order, reading the chunk from m_pGround->m_vecOffsetIndex. Head alone is not
	// sufficient because 7.48 deliberately reuses Lindy/Odin and Tiny/Ehre skins.
	if (pOver->m_sHeadIndex == 67 && chunkX == 13 && chunkY == 13)
	{
		g_nCombineMode = 0;
		return toggleMix(5) ? 1 : 0; // Lindy
	}
	if (pOver->m_sHeadIndex == 67 && chunkX == 28 && chunkY == 24 && pOver->m_dwID != 1033)
	{
		g_nCombineMode = 1;
		return toggleMix(5) ? 1 : 0; // dormant stock 0x2C4 mode
	}
	if (pOver->m_sHeadIndex == 54 && chunkX == 19 && chunkY == 13)
	{
		g_nCombineMode = 0;
		return toggleMix(1) ? 1 : 0; // Compositor, normal
	}
	if (pOver->m_sHeadIndex == 54 && chunkX == 25 && chunkY == 13)
	{
		g_nCombineMode = 1;
		return toggleMix(1) ? 1 : 0; // Compositor, six-slot mode
	}
	if (pOver->m_sHeadIndex == 55)
		return toggleMix(2) ? 1 : 0; // Aylin
	if (pOver->m_sHeadIndex == 56)
		return toggleMix(3) ? 1 : 0; // Agatha
	if (pOver->m_sHeadIndex == 68 && chunkX == 19 && chunkY == 15)
		return toggleMix(6) ? 1 : 0; // Ehre
	if (pOver->m_sHeadIndex == 68)
		return toggleMix(4) ? 1 : 0; // Tiny
	if (pOver->m_sHeadIndex == 67 && (pOver->m_stScore.Merchant & 0xF) == 8 &&
		chunkX == 25 && chunkY == 13)
	{
		g_nCombineMode = 2;
		return toggleMix(5) ? 1 : 0; // Odin
	}

	return 0;
}
