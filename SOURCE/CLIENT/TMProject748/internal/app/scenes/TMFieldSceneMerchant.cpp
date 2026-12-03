#include "pch.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../application/FieldCoinInputPolicy.h"
#include "../../application/SkillRequestPolicy.h"
#include "../../game/entities/DeathMotionPolicy.h"
#include "TMFieldScene.h"
#include "FieldActionPolicy.h"
#include "TMGround.h"
#include "TMSkinMesh.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "TMItem.h"
#include "ClientDiagnostics.h"
#include "../../core/NativeSalePrice.h"
#include "FieldSceneInventorySupport.h"
#include "../../core/ClientLanguage.h"
#include "CPSock.h"
#include "../../ui/ItemBonusText.h"

int TMFieldScene::CheckMerchant(TMHuman* pOver)
{
	// The 7.48 compact bootstrap can run with optional commerce controls absent;
	// merchant hit-testing must remain valid without dereferencing such a panel.
	if (m_pAutoTrade && m_pAutoTrade->m_bVisible)
		return 1;

	if (!pOver || pOver->m_bMouseOver != 1)
		return 0;

	if ((int)m_pMyHuman->m_vecPosition.x >> 7 > 1 && (int)m_pMyHuman->m_vecPosition.x >> 7 < 11 && (int)m_pMyHuman->m_vecPosition.y >> 7 < 5)
		return 1;

	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) &&
		pOver->m_sHeadIndex == 51 &&
		((int)m_pMyHuman->m_vecPosition.x >> 7 == 13 || (int)m_pMyHuman->m_vecPosition.x >> 7 == 14) && (int)m_pMyHuman->m_vecPosition.y >> 7 == 28)
	{
		return 1;
	}

	if (pOver->m_TradeDesc[0])
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && (pOver->m_stScore.Merchant & 0xF) == 1)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && (pOver->m_stScore.Merchant & 0xF) == 2)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && (pOver->m_stScore.Merchant & 0xF) == 3)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 67 && m_pGround->m_vecOffsetIndex.x == 13 && m_pGround->m_vecOffsetIndex.y == 13)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 67 && m_pGround->m_vecOffsetIndex.x == 28 && m_pGround->m_vecOffsetIndex.y == 24)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 54 && m_pGround->m_vecOffsetIndex.x == 19 && m_pGround->m_vecOffsetIndex.y == 13)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 55)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 56)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 68)
		return 1;
	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && pOver->m_sHeadIndex == 57)
		return 1;

	if (((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && (pOver->m_stScore.Merchant & 0xF) == 4) ||
		(pOver->m_stScore.Merchant & 0xF) >= 8 && (pOver->m_stScore.Merchant & 0xF) <= 15)
	{
		if ((pOver->m_stScore.Merchant & 0xF) == 15)
		{
			if (!m_pMyHuman->IsInTown())
			{
				if (pOver->m_cMantua > 0 && m_pMyHuman->m_cMantua > 0 && pOver->m_cMantua != m_pMyHuman->m_cMantua &&
					m_pMyHuman->m_cMantua != 4 && m_pMyHuman->m_cMantua != 3)
				{
					return 1;
				}

				if (m_pMyHuman->m_pMantua &&
					((int)m_pMyHuman->m_pMantua->m_Look.Skin0 < 2 ||
					((int)m_pMyHuman->m_pMantua->m_Look.Skin0 >= 8 && (int)m_pMyHuman->m_pMantua->m_Look.Skin0 <= 14)))
				{
					if (g_pObjectManager->m_stMobData.Equip[10].sIndex == 1742
						&& (g_pObjectManager->m_stMobData.Equip[11].sIndex < 1760 || g_pObjectManager->m_stMobData.Equip[11].sIndex > 1763))
					{
						return 1;
					}
				}
			}
		}

		if ((pOver->m_stScore.Merchant & 0xF) == 13)
			return 1;
		if ((pOver->m_stScore.Merchant & 0xF) == 14)
			return 1;

		return 1;
	}

	if ((pOver->m_dwID < 0 || pOver->m_dwID >= 1000) && (pOver->m_stScore.Merchant & 0xF) >= 6 && (pOver->m_stScore.Merchant & 0xF) <= 8)
		return 1;

	return 0;
}

void TMFieldScene::SetVisibleShop(int bShow, bool showPanels)
{
	// Keep the browser purchase reserved until the server settles it.
	if (bShow && m_premiumNellPending)
		return;
	if (!m_premiumNellPending)
		m_premiumNell.Close();
	SGridControl::m_sLastMouseOverIndex = -1;
	const bool panelsVisible = bShow && showPanels && m_pShopPanel;
	const bool wasVisible = m_pShopPanel && m_pShopPanel->IsVisible();
	if (panelsVisible)
	{
		CloseInventoryPeers(m_pShopPanel);
		PositionCompatShopPanels();
		if (m_pCPanel)
			m_pCPanel->SetVisible(0);
	}
	else if (wasVisible)
	{
		if (m_nCoinMsgType == 11 || m_nCoinMsgType == 12)
			SetInVisibleInputCoin();
		if (m_pMessageBox && m_pMessageBox->IsVisible() && m_pMessageBox->m_dwMessage == 890)
			CancelFieldConfirmation();
	}
	if (panelsVisible || wasVisible)
	{
		SetInventoryGridType(panelsVisible ? TMEGRIDTYPE::GRID_SELL : TMEGRIDTYPE::GRID_DEFAULT);
		m_pShopPanel->SetVisible(panelsVisible);
		if (m_pInvenPanel)
			m_pInvenPanel->SetVisible(panelsVisible);
	}
	if (!bShow)
	{
		if (g_pObjectManager)
			g_pObjectManager->m_RMBShopOpen = 0;
		m_bEventCouponOpen = 0;
		if (!m_premiumNellPending)
			m_premiumShop.Close();
	}
	GetSoundAndPlay(51, 0, 0);
	return;
}

void TMFieldScene::SetVisibleHellGateStore(int bShow)
{
	// Optional resources may omit the store; the shipped FieldScene2 binds 6185.
	if (!m_pHellgateStore || (!bShow && !m_pHellgateStore->IsVisible()))
		return;
	if (bShow == 1 && m_pSkillPanel && m_pSkillPanel->m_bVisible == 1)
		SetVisibleSkill();
	if (bShow == 1 && m_pCPanel && m_pCPanel->m_bVisible == 1)
		SetVisibleCharInfo();
	if (bShow == 1)
	{
		CloseInventoryPeers(m_pHellgateStore);
		if (m_pInvenPanel)
			m_pInvenPanel->SetVisible(1);
		if (m_pHellStoreDesc)
			LoadMsgText2(m_pHellStoreDesc, (char*)"UI\\hellStoredesc.txt", 0, 20);

		m_pHellgateStore->SetVisible(1);
		g_pDevice->m_nWidthShift = 0;
		SetInventoryGridType(TMEGRIDTYPE::GRID_SELL);
		SetEquipGridState(0);
	}
	else
	{
		if (m_nCoinMsgType == 11 || m_nCoinMsgType == 12)
			SetInVisibleInputCoin();
		g_pDevice->m_nWidthShift = 0;
		m_pHellgateStore->SetVisible(0);
		if (m_pInvenPanel)
			m_pInvenPanel->SetVisible(0);
		m_dwHellStoreID = 0;
		m_nHellStoreValue = 0;
		SetGridState();
		if (m_pMessageBox && m_pMessageBox->IsVisible())
		{
			const auto message = m_pMessageBox->m_dwMessage;
			if (message == 890 || (message >= TMB_HELLSTORE_SELECT_1 && message <= TMB_HELLSTORE_SELECT_4))
				CancelFieldConfirmation();
		}
		for (int i = 0; i < 4; ++i)
		{
			auto pBtnHellStore = (SButton*)m_pControlContainer->FindControl(i + 6193);
			if (pBtnHellStore)
				pBtnHellStore->SetSelected(0);
		}
	}
}

int TMFieldScene::OnPacketShopList(MSG_STANDARD* pStd)
{
	auto pShopList = reinterpret_cast<MSG_ShopList*>(pStd);

	// ShopType 4 prepares the native fallback without showing it while the
	// following 0x7F20 opens the embedded shop.
	if (pShopList->ShopType == 1 || pShopList->ShopType == static_cast<int>(premium_shop::ShopType))
	{
		// A resource failure can leave the merchant grid unbound when the
		// packet arrives. Do not change coupon or shop state in that case.
		if (m_premiumNellPending || !IsNpcInInteractionRange(m_sShopTarget)) return 0;
		if (!m_pGridShop)
		{
			WYD748_DiagnosticsLog("merchant grid missing for ShopList\r\n");
			return 0;
		}

		if (m_bEventCouponClick == 1)
		{
			m_bEventCouponClick = 0;
			m_bEventCouponOpen = 1;
		}

		m_pGridShop->Empty();

		for (int i = 0; i < 27; ++i)
		{
			auto pItemList = new STRUCT_ITEM;
			memcpy(pItemList, &pShopList->List[i], sizeof(STRUCT_ITEM));

			// A04-05: a row outside the loaded catalog has no grid visual or
			// font; skip it as the premium loop below does.
			if (!field_action::IsCatalogItem(pShopList->List[i].sIndex, MAX_ITEMLIST))
			{
				if (pShopList->List[i].sIndex > 0)
					WYD748_DiagnosticsLog("shop list row %d item %d outside catalog\r\n",
						i, static_cast<int>(pShopList->List[i].sIndex));
				delete pItemList;
				continue;
			}

			auto pItem = new SGridControlItem(0, pItemList, 0.0f, 0.0f);
			if (!pItem)
			{
				delete pItemList;
				continue;
			}
			// Native WYD 7.48 FUN_004875c0 lays merchant entries out in three
			// bands (rows 0, 3 and 6) across nine columns.  Keep TMProject's
			// newer 5x8 layout only for its own UI resource.
			const bool added = m_pGridShop->AddItem(pItem, i % 9, (i / 9) * 3) == 1;
			if (!added)
			{
				SAFE_DELETE(pItem);
				continue;
			}

			int nAmount = BASE_GetItemAmount(pItemList);
			if (pItem->m_pItem->sIndex >= 2330 && pItem->m_pItem->sIndex < 2390)
				nAmount = 0;
			if (nAmount > 0)
			{
				sprintf_s(pItem->m_GCText.strString, "%2d", nAmount);

				if (pItem->m_GCText.pFont)
					pItem->m_GCText.pFont->SetText(pItem->m_GCText.strString, pItem->m_GCText.dwColor, 0);
			}
		}

		m_premiumNellItems = {};
		for (int i = 0; i < premium_shop::Slots; ++i)
		{
			const auto& item = pShopList->List[i];
			if (item.sIndex <= 0 || item.sIndex >= MAX_ITEMLIST) continue;
			auto& entry = m_premiumNellItems[i];
			entry.ID = item.sIndex;
			const auto& name = g_pItemList[item.sIndex].Name;
			const int length = static_cast<int>(strnlen_s(name, sizeof(name)));
			const int count = MultiByteToWideChar(1252, 0, name, length, nullptr, 0);
			entry.Name.resize(count);
			if (count) MultiByteToWideChar(1252, 0, name, length, entry.Name.data(), count);
			if (entry.Name.empty())
			{
				char fallback[64]{};
				sprintf_s(fallback, ui_text::RowOr(g_UIString, ui_text::kCatalogItemFallback, "Item %d"), item.sIndex);
				const int bytes = static_cast<int>(strlen(fallback));
				const int characters = MultiByteToWideChar(1252, 0, fallback, bytes, nullptr, 0);
				entry.Name.resize(characters);
				if (characters) MultiByteToWideChar(1252, 0, fallback, bytes, entry.Name.data(), characters);
			}
			auto displayedItem = item;
			const int amount = BASE_GetItemAmount(&displayedItem);
			entry.Quantity = amount > 0 ? amount : 1;
			entry.Refinement = BASE_GetItemSanc(&displayedItem);
			for (const auto& help : g_pItemHelp[item.sIndex].Help)
			{
				const int bytes = static_cast<int>(strnlen_s(help, sizeof(help)));
				if (!bytes) continue;
				const int count = MultiByteToWideChar(1252, 0, help, bytes, nullptr, 0);
				std::wstring text(count, L'\0');
				if (count) MultiByteToWideChar(1252, 0, help, bytes, text.data(), count);
				entry.Details.push_back(text);
			}
			const auto addDetail = [&](const char* text) {
				const int bytes = static_cast<int>(strlen(text));
				const int characters = MultiByteToWideChar(1252, 0, text, bytes, nullptr, 0);
				std::wstring detail(characters, L'\0');
				if (characters) MultiByteToWideChar(1252, 0, text, bytes, detail.data(), characters);
				entry.Details.push_back(detail);
			};
			item_bonus_text::ForEach(&displayedItem, [&](unsigned int, int, int, const char* text) {
				addDetail(text);
			});
			item_bonus_text::ForEachCombat(&displayedItem, [&](const char* text, unsigned int) {
				addDetail(text);
			});
			for (int effect = 0; effect < 3; ++effect)
				entry.Effects[effect] = {item.stEffect[effect].cEffect, item.stEffect[effect].cValue};
		}
		g_pObjectManager->m_nTax = pShopList->Tax;
		SetVisibleShop(1, pShopList->ShopType != static_cast<int>(premium_shop::ShopType));
		m_premiumShop.OnShopList(static_cast<unsigned int>(pShopList->ShopType),
			static_cast<unsigned short>(m_pGridShop->m_dwMerchantID));
	}
	else if (pShopList->ShopType == 3)
	{
		if (!IsNpcInInteractionRange(m_sShopTarget))
			return 0;
		// The native 7.48 window is composed of independently bound controls.
		// Reject a damaged/incomplete resource tree instead of dereferencing the
		// first missing child and terminating the process inside packet dispatch.
		if (!m_pGridSkillMaster || !m_pSkillMPanel ||
			!m_pSkillMSec1 || !m_pSkillMSec2 || !m_pSkillMSec3)
		{
			WYD748_DiagnosticsLog(
				"skill-master controls missing grid=%p panel=%p sections=%p/%p/%p\r\n",
				m_pGridSkillMaster, m_pSkillMPanel,
				m_pSkillMSec1, m_pSkillMSec2, m_pSkillMSec3);
			return 0;
		}
		if (pShopList->List[0].sIndex < 5000)
		{
			WYD748_DiagnosticsLog(
				"skill-master malformed first item=%d\r\n",
				pShopList->List[0].sIndex);
			return 0;
		}

		m_pGridSkillMaster->Empty();

		switch ((pShopList->List[0].sIndex - 5000) / 24)
		{
		case 0:
			m_pSkillMSec1->SetText(g_pMessageStringTable[107], 0);
			m_pSkillMSec2->SetText(g_pMessageStringTable[108], 0);
			m_pSkillMSec3->SetText(g_pMessageStringTable[109], 0);
			break;
		case 1:
			m_pSkillMSec1->SetText(g_pMessageStringTable[110], 0);
			m_pSkillMSec2->SetText(g_pMessageStringTable[111], 0);
			m_pSkillMSec3->SetText(g_pMessageStringTable[112], 0);
			break;
		case 2:
			m_pSkillMSec1->SetText(g_pMessageStringTable[113], 0);
			m_pSkillMSec2->SetText(g_pMessageStringTable[114], 0);
			m_pSkillMSec3->SetText(g_pMessageStringTable[115], 0);
			break;
		case 3:
			m_pSkillMSec1->SetText(g_pMessageStringTable[133], 0);
			m_pSkillMSec2->SetText(g_pMessageStringTable[134], 0);
			m_pSkillMSec3->SetText(g_pMessageStringTable[135], 0);
			break;
		}

		for (int j = 0; j + 2 < 27; ++j)
		{
			if (pShopList->List[j].sIndex == 5027)
			{
				// The stock three-way reorder reads j+1 and j+2.  Bounding the scan
				// preserves it while preventing a malformed list tail from escaping
				// the fixed 27-entry 7.48 packet.
				std::swap(pShopList->List[j], pShopList->List[j + 1]);
				std::swap(pShopList->List[j + 1], pShopList->List[j + 2]);
				break;
			}
		}

		for (int k = 0; k < 27; ++k)
		{
			auto dst = new STRUCT_ITEM;
			memcpy(dst, &pShopList->List[k], sizeof(STRUCT_ITEM));

			if (pShopList->List[k].sIndex <= 0)
			{
				delete dst;
				continue;
			}

			auto pItem = new SGridControlItem(0, dst, 0.0f, 0.0f);
			if (!pItem)
			{
				delete dst;
				continue;
			}
			if (!m_pGridSkillMaster->AddItem(pItem, k % 9 % 4, k / 9 + (k - k / 9) / 4))
				SAFE_DELETE(pItem);
		}

		if (!m_pSkillMPanel->IsVisible())
			SetVisibleSkillMaster();
	}

	return 1;
}

int TMFieldScene::OnPacketBuy(MSG_STANDARD* pStd)
{
	// Native 0x379 can copy a displayed item while the same merchant is bound.
	// The server also delivers the committed item independently of the panel.
	if (!pStd || !m_pGridShop || !m_pMyHuman || !g_pObjectManager)
		return 1;

	auto pBuy = reinterpret_cast<MSG_Buy*>(pStd);
	if (!IsBuyShopPosition(pBuy->TargetCarryPos) ||
		!IsBuyCarryPosition(pBuy->MyCarryPos))
		return 1;

	// The merchant identity binds the confirmation to the list currently shown;
	// accepting a stale packet would copy an item from an unrelated shop panel.
	if (m_pGridShop->m_dwMerchantID != pBuy->TargetID)
		return 1;

	auto pShopItem = m_pGridShop->GetItem(pBuy->TargetCarryPos % 9,
		pBuy->TargetCarryPos / 9);
	if (!pShopItem || !pShopItem->m_pItem || pShopItem->m_pItem->sIndex <= 0)
		return 1;

	MSG_SendItem delivery{};
	delivery.DestType = 1; // Carry
	delivery.DestPos = pBuy->MyCarryPos;
	delivery.Item = *pShopItem->m_pItem;
	m_pMyHuman->OnPacketSendItem(&delivery.Header);
	g_pObjectManager->m_stMobData.Coin = pBuy->Coin;

	GetSoundAndPlay(31, 0, 0);
	UpdateScoreUI(0);
	return 1;
}

int TMFieldScene::OnPacketSell(MSG_STANDARD* pStd)
{
	auto pSell = reinterpret_cast<MSG_Sell*>(pStd);
	if (!pSell || !g_pObjectManager ||
		pSell->MyType < 0 || pSell->MyType > 1 || pSell->MyPos < 0 ||
		(pSell->MyType == 0 && pSell->MyPos >= MAX_EQUIPITEM) ||
		(pSell->MyType == 1 && pSell->MyPos >= MAX_CARRY) ||
		(pSell->MyType == 0 && pSell->MyPos == 0) ||
		WYD748_IsUnsupportedCompatEquipSlot(
		pSell->MyType == 0 ? pSell->MyPos : -1))
		return 1;

	const bool knownMerchant =
		(m_pGridHellStore && m_pGridHellStore->m_dwMerchantID == pSell->TargetID) ||
		(m_pGridShop && m_pGridShop->m_dwMerchantID == pSell->TargetID) ||
		(!pSell->TargetID &&
		g_pObjectManager->m_stMobData.Class == 3 &&
		(g_pObjectManager->m_stMobData.LearnedSkill[0] & 0x1000));
	if (!knownMerchant)
		return 1;

	SGridControlItem* pDestItem{};
	if (pSell->MyType == 0)
	{
		SGridControl* pGridDest[MAX_EQUIPITEM]{};

		pGridDest[0] = nullptr; // face slot: no grid (A04-03)
		pGridDest[1] = m_pGridHelm;
		pGridDest[2] = m_pGridCoat;
		pGridDest[3] = m_pGridPants;
		pGridDest[4] = m_pGridGloves;
		pGridDest[5] = m_pGridBoots;
		pGridDest[6] = m_pGridLeft;
		pGridDest[7] = m_pGridRight;
		pGridDest[8] = m_pGridRing;
		pGridDest[9] = m_pGridNecklace;
		pGridDest[10] = m_pGridOrb;
		pGridDest[11] = m_pGridCabuncle;
		pGridDest[12] = m_pGridGuild;
		pGridDest[13] = m_pGridEvent;
		pGridDest[14] = m_pGridDRing;
		pGridDest[15] = m_pGridMantua;
		pGridDest[16] = m_pGridNewSlot1;
		pGridDest[17] = m_pGridNewSlot2;
		if (pGridDest[pSell->MyPos])
			pDestItem = pGridDest[pSell->MyPos]->PickupItem(0, 0);
	}
	else
	{
		// Resolve Carry through the active topology, not newer 15-slot pages.
		int cellX = 0;
		int cellY = 0;
		GetCarryCellForSlot(pSell->MyPos, cellX, cellY);
		SGridControl* carryGrid = GetCarryGridForSlot(pSell->MyPos);
		pDestItem = carryGrid ? carryGrid->PickupAtItem(cellX, cellY) : nullptr;
	}
	if (!pDestItem)
		return 1;

	const bool hasItem = pDestItem->m_pItem != nullptr;
	const int itemIndex = hasItem ? pDestItem->m_pItem->sIndex : 0;
	// Pickup transferred ownership out of the grid. Clear only aliases to
	// this visual, including when a partially constructed item has no payload.
	if (SGridControl::m_pLastMouseOverItem == pDestItem)
	{
		SGridControl::m_pLastMouseOverItem = nullptr;
		SGridControl::m_sLastMouseOverIndex = -1;
	}
	if (SGridControl::m_pLastAttachedItem == pDestItem)
		SGridControl::m_pLastAttachedItem = nullptr;
	if (SGridControl::m_pSellItem == pDestItem)
		SGridControl::m_pSellItem = nullptr;
	if (g_pCursor && g_pCursor->m_pAttachedItem == pDestItem)
		g_pCursor->DetachItem();
	SAFE_DELETE(pDestItem);
	if (!hasItem)
		return 1;

	// Use the native response bands without intermediate float32 rounding.
	// WYD-Go does not use this reply:
	// its sale path sends authoritative SendItem and UpdateEtc snapshots.
	const int catalogPrice = itemIndex > 0 && itemIndex < MAX_ITEMLIST
		? g_pItemList[itemIndex].nPrice : 0;
	const int nPrice = native_sale_price::Calculate(catalogPrice);

	STRUCT_ITEM* soldSlot = pSell->MyType == 0
		? &g_pObjectManager->m_stMobData.Equip[pSell->MyPos]
		: &g_pObjectManager->m_stMobData.Carry[pSell->MyPos];
	memset(soldSlot, 0, sizeof(STRUCT_ITEM));
	g_pObjectManager->m_stMobData.Coin += nPrice;
	UpdateScoreUI(0);
	GetSoundAndPlay(31, 0, 0);
	if (m_pMyHuman)
		UpdateMyHuman();
	return 1;
}

int TMFieldScene::OnPacketCloseShop(MSG_STANDARD* pStd)
{
	SetVisibleShop(0);
	return 1;
}

int TMFieldScene::OnPacketItemPrice(MSG_STANDARDPARM2* pStd)
{
	g_pItemList[412].nPrice = pStd->Parm1;
	g_pItemList[413].nPrice = pStd->Parm2;
	return 1;
}

int TMFieldScene::OnPacketNewBuyCash(MSG_STANDARD* pStd)
{
	struct
	{
		MSG_STANDARD	Header;
		char			Cmd[16];
		char			Msg[100];
	}Packet;
	memset(&Packet, 0x0, sizeof(Packet));

	Packet.Header.Size = sizeof(Packet);
	Packet.Header.Type = 0x334;
	Packet.Header.ID = g_pObjectManager->m_dwCharID;

	strcpy(Packet.Cmd, "xLojaDonateX");
	strcpy(Packet.Msg, strfmt("%d %d %d",
		ControlLojaDonateInfor.Type,
		ControlLojaDonateInfor.Page,
		ControlLojaDonateInfor.Slot
	));

	SendOneMessage((char*)&Packet, sizeof(Packet));
	return 1;
}

void TMFieldScene::MouseClick_PremiumNPC(TMHuman* pOver)
{
	// Native 7.48 classifies face 57 as a merchant; the premium shop extension
	// opens it with the native shop request (DOCS/protocol/premium-shop.md).
	if (!pOver || !m_pMyHuman || !m_pGridShop || !m_pShopPanel || m_pShopPanel->IsVisible() || m_premiumNell.IsOpen() || m_premiumNellPending)
		return;
	m_nIsMP = 0;
	MSG_REQShopList stReqShopList{};
	stReqShopList.Header.Type = MSG_REQShopList_Opcode;
	stReqShopList.Header.ID = m_pMyHuman->m_dwID;
	stReqShopList.TargetID = pOver->m_dwID;
	m_pGridShop->m_dwMerchantID = pOver->m_dwID;
	SendPacket({stReqShopList.Header.Type, reinterpret_cast<char*>(&stReqShopList), sizeof(stReqShopList)});
	m_dwNPCClickTime = g_pTimerManager->GetServerTime();
	m_sShopTarget = pOver->m_dwID;
}

int TMFieldScene::OnPacketPremiumShopState(MSG_STANDARD* packet)
{
	premium_shop::State state{};
	std::uint8_t categories[premium_shop::Slots]{};
	if (!packet || !g_pObjectManager || packet->ID != g_pObjectManager->m_dwCharID ||
		!premium_shop::Parse(packet, packet->Size, state, categories))
		return 0;
	if (state.Kind == premium_shop::KindOpen && !IsNpcInInteractionRange(m_sShopTarget))
		return 0;
	m_premiumShop.Apply(state, categories);
	if (state.Kind == premium_shop::KindOpen && m_premiumShop.Open && !m_premiumNellPending)
	{
		m_premiumNellResult = -1;
		const bool portuguese = client_language::Read(L"lang.txt") == client_language::Language::Portuguese;
		if (!g_pDevice || !m_premiumNell.Open(g_pDevice->m_hWnd, portuguese, g_pObjectManager->m_szAccountDisplay))
		{
			SetVisibleShop(1);
			WYD748_DiagnosticsLog("Premium Nell browser unavailable; using native shop\r\n");
		}
	}
	RefreshPremiumNell();
	return 1;
}

void TMFieldScene::RefreshPremiumNell()
{
	for (int i = 0; i < premium_shop::Slots; ++i)
	{
		m_premiumNellItems[i].Price = m_premiumShop.PriceAt(i);
		m_premiumNellItems[i].Category = m_premiumShop.Categories[i];
	}
	m_premiumNell.Update(m_premiumNellItems, m_premiumShop.Balance, m_premiumNellPending, m_premiumNellResult);
}

int TMFieldScene::OnPacketPremiumBuyResult(MSG_STANDARD* packet)
{
	premium_shop::Result result{};
	if (!packet || !g_pObjectManager || packet->ID != g_pObjectManager->m_dwCharID ||
		!premium_shop::ParseResult(packet, packet->Size, result) || !m_premiumNellPending.Complete(result.RequestID))
		return 0;
	m_premiumNellResult = result.Code;
	m_premiumShop.Balance = result.Balance;
	if (!m_premiumNell.IsOpen())
	{
		SetVisibleShop(0); // A failed browser cannot invite a retry of an unresolved purchase.
		if (m_pMessagePanel)
		{
			const char* message = result.Code == 0 ?
				ui_text::RowOr(g_UIString, ui_text::kNellComplete, "Nell: purchase completed. The item is in your inventory.") :
				ui_text::RowOr(g_UIString, ui_text::kNellRejected, "Nell: purchase was not completed. Open the shop again.");
			m_pMessagePanel->SetMessage(message, 5000);
			m_pMessagePanel->SetVisible(1, 1);
		}
	}
	else RefreshPremiumNell();
	return 1;
}

void TMFieldScene::TickPremiumNell()
{
	if (!m_premiumNell.IsOpen()) return;
	if (!m_pMyHuman || !g_pObjectManager || m_pMyHuman->m_cDie || !m_premiumShop.Open)
	{
		m_premiumNell.Close();
		if (!m_premiumNellPending) SetVisibleShop(0);
		return;
	}
	const auto action = m_premiumNell.Poll();
	if (action.Kind == premium_nell::ActionKind::Ready)
	{
		RefreshPremiumNell();
	}
	else if (action.Kind == premium_nell::ActionKind::Failed)
	{
		m_premiumNell.Close();
		if (!m_premiumNellPending) SetVisibleShop(1);
		WYD748_DiagnosticsLog("Premium Nell browser failed; pending=%d\r\n", static_cast<bool>(m_premiumNellPending));
		if (m_pMessagePanel)
		{
			const char* message = m_premiumNellPending ?
				ui_text::RowOr(g_UIString, ui_text::kNellWaiting, "Nell: waiting for the server to confirm your purchase.") :
				ui_text::RowOr(g_UIString, ui_text::kNellUnavailable, "Nell: web unavailable. The standard shop will be used.");
			m_pMessagePanel->SetMessage(message, 5000);
			m_pMessagePanel->SetVisible(1, 1);
		}
	}
	else if (action.Kind == premium_nell::ActionKind::Close)
	{
		if (!m_premiumNellPending) SetVisibleShop(0);
	}
	else if (action.Kind == premium_nell::ActionKind::Buy && !m_premiumNellPending)
	{
		if (!IsNpcInInteractionRange(m_sShopTarget))
		{
			CloseActorInteractions(m_sShopTarget);
			return;
		}
		premium_shop::WebBuy request{};
		if (!m_premiumShop.MakeBuy(static_cast<unsigned short>(m_pMyHuman->m_dwID), action.Slot, 0, request.Purchase))
		{
			m_premiumNellResult = 4;
			RefreshPremiumNell();
			return;
		}
		request.Purchase.Header.Size = sizeof(request);
		request.Purchase.ContractVersion = premium_shop::WebVersion;
		request.RequestID = premium_shop::NextRequestID();
		m_premiumNellResult = -1;
		// AddMessage reports queue acceptance even if the immediate flush fails.
		// SendOneMessage conflates those outcomes and cannot safely invite a retry.
		if (!m_premiumNellPending.Submit(request.RequestID, [&] {
			return g_pSocketManager && g_pSocketManager->AddMessage(reinterpret_cast<char*>(&request), sizeof(request));
		})) m_premiumNellResult = 9;
		RefreshPremiumNell();
	}
}
void TMFieldScene::CloseInteractionsOnDeath()
{
	m_pendingPortalItem.Cancel();
	m_pendingChallengeNPC = 0;
	if (m_pPotalPanel && m_pPotalPanel->IsVisible())
		CancelPortalSelection();
	CloseActorInteractions(m_sShopTarget);
	CloseInventoryPeers(m_pMyHuman && m_stAutoTrade.TargetID == m_pMyHuman->m_dwID ? m_pAutoTrade : nullptr);
	if (m_pMessageBox && (m_pMessageBox->m_npcTarget ||
		(m_pMessageBox->m_dwMessage != 11 && m_pMessageBox->m_dwMessage != death_motion::ResurrectionSkill)))
		CancelFieldConfirmation();
}

bool TMFieldScene::IsNpcInInteractionRange(unsigned int npcID, int range) const
{
	if (!npcID || !m_pMyHuman || m_pMyHuman->m_cDie || !g_pObjectManager)
		return false;
	const auto npc = g_pObjectManager->GetHumanByID(npcID);
	if (!npc || npc->m_cDie || npc->m_dwDelayDel)
		return false;

	// Match the current server limit for NPC interaction. The server still
	// validates its own coordinates and visibility when it processes a request.
	const auto& player = m_pMyHuman->m_vecPosition;
	const auto& target = npc->m_vecPosition;
	return std::abs(static_cast<int>(player.x) - static_cast<int>(target.x)) <= range &&
		std::abs(static_cast<int>(player.y) - static_cast<int>(target.y)) <= range;
}

void TMFieldScene::TickNpcInteractions()
{
	const auto now = timeGetTime();
	if (now - m_lastNpcInteractionCheck < 200)
		return;
	m_lastNpcInteractionCheck = now;
	const unsigned int owners[]{m_sShopTarget, m_dwHellStoreID, m_mixNpcTarget, m_pendingChallengeNPC,
		m_pCargoPanel && m_pCargoPanel->IsVisible() ? m_dwCargoID : 0,
		m_pMessageBox && m_pMessageBox->IsVisible() ? m_pMessageBox->m_npcTarget : 0};
	for (const auto owner : owners)
	{
		if (owner && !IsNpcInInteractionRange(owner))
			CloseActorInteractions(owner);
	}
	if (m_donationNpcTarget && !IsNpcInInteractionRange(m_donationNpcTarget, RuneDonationRange))
		CloseActorInteractions(m_donationNpcTarget);
}

void TMFieldScene::CloseActorInteractions(unsigned int actorID)
{
	if (!actorID)
		return;
	if (m_pendingChallengeNPC == actorID)
		m_pendingChallengeNPC = 0;
	if (m_pMessageBox && m_pMessageBox->IsVisible() && m_pMessageBox->m_npcTarget == actorID)
		CancelFieldConfirmation();
	if (m_donationNpcTarget == actorID && m_nCoinMsgType == coin_input::kRuneDonationMode)
		SetInVisibleInputCoin();
	if (m_mixNpcTarget == actorID)
		SetVisibleNativeMix(m_mixNpcPanel, 0);
	if (m_dwCargoID == actorID)
	{
		m_dwCargoID = 0;
		const auto* mob = g_pObjectManager ? &g_pObjectManager->m_stMobData : nullptr;
		const bool hasBackpack = mob && m_pMyHuman && !m_pMyHuman->m_cDie && mob->Class == 3 &&
			(mob->LearnedSkill[0] & (1u << (skill_request::BackpackSkill - 72))) != 0;
		if (!hasBackpack)
			SetVisibleCargo(0);
	}
	if (m_sShopTarget == actorID)
		m_sShopTarget = 0;
	if (m_pGridSkillMaster && m_pGridSkillMaster->m_dwMerchantID == actorID && m_pSkillMPanel && m_pSkillMPanel->IsVisible())
		SetVisibleSkillMaster();
	if (m_pGridShop && m_pGridShop->m_dwMerchantID == actorID &&
		((m_pShopPanel && m_pShopPanel->IsVisible()) || m_premiumNell.IsOpen() || m_premiumShop.Open))
	{
		if (m_premiumNellPending)
			m_premiumNell.Close();
		SetVisibleShop(0);
	}
	if (actorID == m_dwHellStoreID)
		SetVisibleHellGateStore(0);
	if (actorID == m_stAutoTrade.TargetID &&
		m_pAutoTrade && m_pAutoTrade->IsVisible())
		SetVisibleAutoTrade(0, 0);
}
