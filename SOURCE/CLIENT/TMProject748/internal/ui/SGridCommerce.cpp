#include "pch.h"
#include "../application/BoundedText.h"
#include "../application/UiText.h"
#include "../core/ClientLanguage.h"
#include "UnsupportedItemFeatures.h"
// SGridControl split by responsibility; see SGrid.cpp for the grid model.
#include "SGrid.h"
#include "../application/FieldCoinInputPolicy.h"
#include "GridInsertion.h"
#include "../application/NativeVolatileRoutes.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "ClientDiagnostics.h"
#include "SellConfirmationText.h"
#include "SGridSupport.h"
#include "../application/ScopedReentry.h"
#include "../wire/InventoryTransactionContract.h"

namespace { thread_local bool commerceMouseDispatch = false; }


void SGridControl::BuyItem(int nCellX, int nCellY)
{
	auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	if (!pScene || !pScene->m_pMyHuman)
		return;
	if (m_eGridType == TMEGRIDTYPE::GRID_SHOP)
	{
		auto pItem = GetItem(nCellX, nCellY);
		if (pItem && pItem->m_pItem && WYD748_IsValidItemIndex(pItem->m_pItem->sIndex))
		{

			// WYD748: the shop packet addresses the native 27-slot, 9-column
			// shop directly; the 7.59 5-column/page remap selected wrong goods.
			int SourPos = pItem->m_nCellIndexX + 9 * pItem->m_nCellIndexY;
			int nGridIndex = BASE_GetItemAbility(pItem->m_pItem, 33);
			if (nGridIndex > 7 || nGridIndex < 0)
				nGridIndex = 0;

			IVector2 vecGrid;
			auto pMyGrid = pScene->m_pGridInv;
			if (!pMyGrid)
				return;

			vecGrid = pMyGrid->CanAddItemInEmpty(g_pItemGridXY[nGridIndex][0], g_pItemGridXY[nGridIndex][1]);

			MSG_Buy stBuy{};
			stBuy.Header.ID = g_pCurrentScene->m_pMyHuman->m_dwID;
			stBuy.Header.Type = MSG_Buy_Opcode;
			stBuy.TargetID = pScene->m_sShopTarget;

			stBuy.TargetCarryPos = SourPos;
			// A 7.48 purchase targets the first fitting cell in the sole 9-column
			// Carry control; there is no modern page number in MSG_Buy.
			stBuy.MyCarryPos = vecGrid.x + 9 * vecGrid.y;

			if (vecGrid.x > -1 && vecGrid.y > -1)
			{
				// The premium shop is priced in donate and bought with 0x7F21.
				if (pScene->m_premiumShop.Open)
				{
					premium_shop::Buy premiumBuy{};
					if (pScene->m_premiumShop.MakeBuy(static_cast<unsigned short>(stBuy.Header.ID),
						CompactBuyShopSlot(SourPos), stBuy.MyCarryPos, premiumBuy))
						SendOneMessage(reinterpret_cast<char*>(&premiumBuy), sizeof(premiumBuy));
					return;
				}
				const int slot = CompactBuyShopSlot(SourPos);
                if (!pScene->m_shopQuote || slot < 0 || slot >= 27 ||
                    m_dwMerchantID != pScene->m_sShopTarget) return;
                struct Purchase { MSG_Buy buy; unsigned int generation; STRUCT_ITEM item; unsigned int price; };
                static_assert(sizeof(Purchase) == 40);
                stBuy.Header.Type = 0x7F47;
                Purchase request{stBuy, pScene->m_shopQuote, *pItem->m_pItem, pScene->m_shopPrices[slot]};
                SendOneMessage(reinterpret_cast<char*>(&request), sizeof(request));
			}
			else
			{
				if (auto* pListBox = pScene->m_pChatList)
					pListBox->AddItem(new SListBoxItem(g_pMessageStringTable[1],
					0xFFFFAAAA,
					0.0f,
					0.0f,
					280.0f,
					16.0f,
					0,
					0x77777777,
					1u,
					0));

				auto pSoundManager = g_pSoundManager;
				if (pSoundManager && pSoundManager->GetSoundData(33))
				{
					pSoundManager->GetSoundData(33)->Play();
				}
			}
		}
	}
	else if (m_eGridType == TMEGRIDTYPE::GRID_SKILLM)
	{
		auto pItem = GetItem(nCellX, nCellY);
		if (pItem && pItem->m_pItem && WYD748_IsValidItemIndex(pItem->m_pItem->sIndex) &&
			m_dwMerchantID && pScene->m_pMessageBox)
		{
			const auto terms = pScene->LessonTerms(pItem->m_pItem->sIndex);
            if (!terms || pScene->m_pMessageBox->IsVisible()) return;
            const auto points = terms & 0xffffu;
            const auto gold = ((terms >> 16) & 0x3fffu) * 1000000ull;
            if (gold > 2000000000ull) return;
            char szMsg[128]{}, price[80]{};
            sprintf_s(szMsg, g_pMessageStringTable[47], g_pItemList[pItem->m_pItem->sIndex].Name);
            bounded_text::Format(price, ui_text::RowOr(g_UIString, ui_text::kLessonCost, "%u skill points, %u gold"),
                points, static_cast<unsigned int>(gold));
            g_pCurrentScene->m_pMessageBox->SetMessage(szMsg, 4, price);
			g_pCurrentScene->m_pMessageBox->m_npcTarget = m_dwMerchantID;
			g_pCurrentScene->m_pMessageBox->m_dwArg = pItem->m_pItem->sIndex;
			g_pCurrentScene->m_pMessageBox->SetVisible(1);
		}
	}
}

int SGridControl::TradeItem(int nCellX, int nCellY)
{
	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	if (!pFScene || !pFScene->m_pControlContainer || !g_pObjectManager)
		return 0;
	// ItemMix2..6 use raw grid values that the imported source later renamed as
	// cargo/quickslot modes. Resolve the visible 7.48 panel before enum dispatch.
	auto nativeMixItem = GetItem(nCellX, nCellY);
	int nativeMixResult = pFScene->TryStageNativeMixItem(this, nativeMixItem, nullptr);
	if (nativeMixResult >= 0)
		return nativeMixResult;
	nativeMixResult = pFScene->TryRemoveNativeMixItem(this);
	if (nativeMixResult >= 0)
		return nativeMixResult;

	if (m_eGridType == TMEGRIDTYPE::GRID_TRADEINV)
	{
		return TradeItemOnTradeInv(nCellX, nCellY, pFScene);
	}
	if (m_eGridType == TMEGRIDTYPE::GRID_TRADEINV2)
	{
		return TradeItemOnTradeInv2(nCellX, nCellY, pFScene);
	}
	if (m_eGridType == TMEGRIDTYPE::GRID_TRADEMY)
	{
		return TradeItemOnTradeMy(pFScene);
	}
	if (m_eGridType == TMEGRIDTYPE::GRID_TRADEMY2)
	{
		return TradeItemOnTradeMy2(nCellX, nCellY, pFScene);
	}
	if (m_eGridType == TMEGRIDTYPE::GRID_SHOP || m_eGridType == TMEGRIDTYPE::GRID_SKILLM ||
		m_eGridType == TMEGRIDTYPE::GRID_ITEMMIXRESULT)
	{
		return 2;
	}

	auto pItem = SelectItem(nCellX, nCellY);
	if (pItem && IsPassiveSkill(pItem->m_pItem->sIndex) == 1)
		return 1;

	if (pItem && pItem->m_GCObj.dwColor != 0xFFFF0000)
		g_pCursor->AttachItem(pItem);

	return 1;
}

int SGridControl::TradeItemOnTradeInv(int nCellX, int nCellY, TMFieldScene* pFScene)
{
	if (pFScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD ||
		!pFScene->m_pMyHuman || !pFScene->m_pTradePanel ||
		!pFScene->m_pTradePanel->IsVisible() ||
		!g_pObjectManager->m_stTrade.OpponentID ||
		!g_pApp || !g_pApp->m_pTimerManager)
		return 0;

	auto pItem = GetItem(nCellX, nCellY);
	if (pItem && pItem->m_pItem && pItem->m_GCObj.dwColor == 0xFFFFFFFF)
	{
		int SourPos = pFScene->GetCarrySlotForCell(this,
			pItem->m_nCellIndexX, pItem->m_nCellIndexY);
		if (SourPos < 0 || SourPos >= MAX_VISIBLE_CARRY)
			return 2;

		// The grid item is only a presentation copy.  First prove that the cell
		// still resolves to the same authoritative Carry entry.  A rebuilt/stale
		// inventory surface may retain the visual item while its cell metadata no
		// longer points at the slot that contains it.
		int authoritativeSlot = SourPos;
		if (memcmp(pItem->m_pItem,
			&g_pObjectManager->m_stMobData.Carry[authoritativeSlot],
			sizeof(STRUCT_ITEM)) != 0)
		{
			authoritativeSlot = -1;
			int matchingSlots = 0;
			for (int slot = 0; slot < MAX_VISIBLE_CARRY; ++slot)
			{
				if (memcmp(pItem->m_pItem, &g_pObjectManager->m_stMobData.Carry[slot],
					sizeof(STRUCT_ITEM)) == 0)
				{
					++matchingSlots;
					authoritativeSlot = slot;
				}
			}
			if (matchingSlots != 1)
			{
				WYD748_DiagnosticsLog("TRADE_CLICK %s item=%d cell=%d,%d expected=%d matches=%d\r\n",
					matchingSlots == 0 ? "stale" : "ambiguous",
					pItem->m_pItem->sIndex, pItem->m_nCellIndexX, pItem->m_nCellIndexY, SourPos, matchingSlots);
				return 2;
			}
		}

		const STRUCT_ITEM& sourceItem = g_pObjectManager->m_stMobData.Carry[authoritativeSlot];
		if (sourceItem.sIndex <= 0)
			return 2;

		SGridControl* pGridMyItem[15];
		for (size_t i = 0; i < 15; ++i)
			pGridMyItem[i] = (SGridControl*)pFScene->m_pControlContainer->FindControl(i + TMG_TRADE_MY1);

		bool bEmptyFind = false;
		for (size_t i = 0; i < 15; ++i)
		{
			if (pGridMyItem[i] && !pGridMyItem[i]->GetItem(0, 0))
			{
				auto newItem = WYD748_CopyGridItem(sourceItem, 0.0f, 0.0f);
				// Without an accepted visual, do not publish an offer or mark Carry used.
				if (!pGridMyItem[i]->AddItem(newItem.get(), 0, 0))
					return 0;
				newItem.release();

				memcpy(&g_pObjectManager->m_stTrade.Item[i], &sourceItem, sizeof(STRUCT_ITEM));

				g_pObjectManager->m_stTrade.CarryPos[i] = authoritativeSlot;
				pItem->m_GCObj.dwColor = 0xFFFF0000;
				WYD748_DiagnosticsLog("TRADE_CLICK cell=%d,%d visual=%d carry=%d trade=%d\r\n",
					nCellX, nCellY, pItem->m_pItem->sIndex, authoritativeSlot, i);
				bEmptyFind = true;
				break;
			}
		}
		if (!bEmptyFind)
			return 0;

		auto pMyCheck = (SButton*)pFScene->m_pControlContainer->FindControl(617);
		auto pOPCheck = (SButton*)pFScene->m_pControlContainer->FindControl(601);
		if (pMyCheck)
			pMyCheck->m_bSelected = 0;
		if (pOPCheck)
			pOPCheck->m_bSelected = 0;

		pFScene->m_dwLastCheckTime = g_pApp->m_pTimerManager->GetServerTime();
		g_pObjectManager->m_stTrade.MyCheck = pMyCheck ? pMyCheck->m_bSelected : 0;
		g_pObjectManager->m_stTrade.Header.ID = pFScene->m_pMyHuman->m_dwID;
		g_pObjectManager->m_stTrade.Header.Type = MSG_Trade_Opcode;
		WYD748_DiagnosticsLog(
			"TRADE_SEND origin=item opponent=%u carry0=%d item0=%d size=%u\r\n",
			g_pObjectManager->m_stTrade.OpponentID,
			static_cast<int>(g_pObjectManager->m_stTrade.CarryPos[0]),
			g_pObjectManager->m_stTrade.Item[0].sIndex,
			static_cast<unsigned int>(sizeof(g_pObjectManager->m_stTrade)));
		pFScene->SendTradeDecision(3, g_pObjectManager->m_stTrade);
		return 1;
	}
	return 2;

}

int SGridControl::TradeItemOnTradeInv2(int nCellX, int nCellY, TMFieldScene* pFScene)
{
	if (pFScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && pFScene->m_pCargoGrid &&
		pFScene->m_pControlContainer)
	{
		auto pInputGold = (SPanel*)pFScene->m_pControlContainer->FindControl(65885);
		// Select from the grid that actually received the click.  The old code
		// always queried m_pCargoGrid, so an overlapping/translated native
		// surface could hit visually yet resolve no item for AutoTrade.
		auto pItem = GetItem(nCellX, nCellY);
		auto pRunAutoTrade = (SButton*)pFScene->m_pControlContainer->FindControl(667);

		if (!pInputGold || !pRunAutoTrade || !pRunAutoTrade->IsVisible())
			return 1;

		if (!pItem || !pItem->m_pItem)
			return 1;

		if (BASE_GetItemAbility(pItem->m_pItem, 111))
		{
			pFScene->m_pMessagePanel->SetMessage(g_pMessageStringTable[309], 2000);
			pFScene->m_pMessagePanel->SetVisible(1, 1);
			return 1;
		}
		// Native 7.48 FUN_004110f5 rejects 508, 509, 522, 526..537, 747
		// and 3200..3299. Item 4905 belonged to the imported newer client rule.
		if (pItem->m_pItem->sIndex == 508 || pItem->m_pItem->sIndex == 509 || pItem->m_pItem->sIndex == 522 ||
			pItem->m_pItem->sIndex >= 526 && pItem->m_pItem->sIndex <= 537 || pItem->m_pItem->sIndex == 747 ||
			pItem->m_pItem->sIndex >= 3200 && pItem->m_pItem->sIndex <= 3299)
		{
			pFScene->m_pMessagePanel->SetMessage(g_pMessageStringTable[309], 2000);
			pFScene->m_pMessagePanel->SetVisible(1, 1);
			return 1;
		}

		if (!pInputGold->IsVisible() && pItem->m_GCObj.dwColor == -1)
		{
			auto pText = (SText*)pFScene->m_pControlContainer->FindControl(65888);
			auto pEdit = (SEditableText*)pFScene->m_pControlContainer->FindControl(65889);
			if (!pText || !pEdit)
				return 1;
			// Resolve the packet slot from the clicked native grid so the visual
			// cell and the Cargo wire position cannot diverge.
			const int cargoSlot = pFScene->GetCargoSlotForCell(
				this, pItem->m_nCellIndexX, pItem->m_nCellIndexY);
			if (cargoSlot < 0)
				return 1;

			// Commit selection only after all prompt dependencies are valid.
			pItem->m_GCObj.dwColor = TMFieldScene::AutoTradePriceSelectionColor;
			pFScene->m_nCoinMsgType = 4;
			pFScene->m_nLastAutoTradePos = cargoSlot;

			pText->SetText(g_pMessageStringTable[142], 0);

			pFScene->m_pControlContainer->SetFocusedControl(pEdit);

			memset(pEdit->m_strComposeText, 0, sizeof(pEdit->m_strComposeText));
			pEdit->m_nMaxStringLen = 10;
			pEdit->SetText((char*)"");
			pInputGold->SetVisible(1);
			// FieldScene2.bin has no 7.59 chat selector. The native 7.48 path
			// opens only input panel 626, edit 627 and caption 630 here.
			if (pFScene->m_pChatSelectPanel)
				pFScene->m_pChatSelectPanel->SetVisible(0);
		}
	}
	return 1;

}

int SGridControl::TradeItemOnTradeMy(TMFieldScene* pFScene)
{
	if (pFScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD ||
		!pFScene->m_pMyHuman || !pFScene->m_pTradePanel ||
		!pFScene->m_pTradePanel->IsVisible() ||
		!g_pObjectManager->m_stTrade.OpponentID ||
		!g_pApp || !g_pApp->m_pTimerManager)
		return 0;

	SGridControl* pGridMyItem[15]{};
	for (int i = 0; i < 15; ++i)
		pGridMyItem[i] = static_cast<SGridControl*>(
			pFScene->m_pControlContainer->FindControl(i + TMG_TRADE_MY1));

	for (int i = 0; i < 15; ++i)
	{
		if (pGridMyItem[i] != this)
			continue;

		const auto& offer = g_pObjectManager->m_stTrade;
		const int carrySlot = offer.CarryPos[i];
		auto visual = GetItem(0, 0);
		if (pFScene->m_tradePhase != 2 || pFScene->m_tradePeer != offer.OpponentID ||
			carrySlot < 0 || carrySlot >= MAX_VISIBLE_CARRY || offer.Item[i].sIndex <= 0 ||
			!visual || !visual->m_pItem || memcmp(visual->m_pItem, &offer.Item[i], sizeof(STRUCT_ITEM)))
			return 1;
		{
			int cellX = 0;
			int cellY = 0;
			pFScene->GetCarryCellForSlot(carrySlot, cellX, cellY);
			auto pCarryGrid = pFScene->GetCarryGridForSlot(carrySlot);
			auto pCarryItem = pCarryGrid ? pCarryGrid->GetItem(cellX, cellY) : nullptr;
			if (pCarryItem)
				pCarryItem->m_GCObj.dwColor = 0xFFFFFFFF;
		}

		auto pTradeItem = pGridMyItem[i]->PickupItem(0, 0);
		if (g_pCursor && g_pCursor->m_pAttachedItem == pTradeItem)
			g_pCursor->m_pAttachedItem = nullptr;
		SAFE_DELETE(pTradeItem);

		memset(&g_pObjectManager->m_stTrade.Item[i], 0,
			sizeof(g_pObjectManager->m_stTrade.Item[i]));
		g_pObjectManager->m_stTrade.CarryPos[i] = -1;

		auto pMyCheck = static_cast<SButton*>(
			pFScene->m_pControlContainer->FindControl(TMB_TRADE_MYCHECK));
		auto pOPCheck = static_cast<SButton*>(
			pFScene->m_pControlContainer->FindControl(TMB_TRADE_OPCHECK));
		if (pMyCheck)
			pMyCheck->m_bSelected = 0;
		if (pOPCheck)
			pOPCheck->m_bSelected = 0;

		pFScene->m_dwLastCheckTime = g_pApp->m_pTimerManager->GetServerTime();
		g_pObjectManager->m_stTrade.MyCheck = 0;
		g_pObjectManager->m_stTrade.Header.ID = pFScene->m_pMyHuman->m_dwID;
		g_pObjectManager->m_stTrade.Header.Type = MSG_Trade_Opcode;
		WYD748_DiagnosticsLog(
			"TRADE_SEND origin=remove opponent=%u slot=%d carry=%d size=%u\r\n",
			g_pObjectManager->m_stTrade.OpponentID, i, carrySlot,
			static_cast<unsigned int>(sizeof(g_pObjectManager->m_stTrade)));
		pFScene->SendTradeDecision(3, g_pObjectManager->m_stTrade);
		return 1;
	}
	return 0;

}

int SGridControl::TradeItemOnTradeMy2(int nCellX, int nCellY, TMFieldScene* pFScene)
{
	auto pItem = GetItem(nCellX, nCellY);
	if (!pItem || !pItem->m_pItem || !WYD748_IsValidItemIndex(pItem->m_pItem->sIndex))
		return 1;

	auto pGrid = pFScene->m_pGridInv;
	if (!pGrid)
		return 1;

	int nGridIndex = BASE_GetItemAbility(pItem->m_pItem, 33);
	if (nGridIndex < 0 || nGridIndex > 7)
		nGridIndex = 0;

	IVector2 vecGrid = pGrid->CanAddItemInEmpty(g_pItemGridXY[nGridIndex][0], g_pItemGridXY[nGridIndex][1]);

	// Trade return validation must inspect the one native Carry grid. Iterating
	// four 7.59 pages could approve a return into storage that 7.48 cannot show.
	if ((vecGrid.x > -1 && vecGrid.y > -1) || BASE_GetItemAbility(pItem->m_pItem, 38) == 2)
	{
		if (pFScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && pFScene->m_pMessageBox)
		{
			// The native 7.48 flow confirms control 646 before sending MSG_ReqBuy.
			// The server remains authoritative and revalidates every purchase field.
			pFScene->m_pMessageBox->SetMessage(g_pMessageStringTable[144], 646, 0);
			pFScene->m_pMessageBox->SetVisible(1);
			pFScene->m_pMessageBox->m_dwArg = m_dwControlID;
		}
		return 1;
	}

	if (auto* pListBox = pFScene->m_pChatList)
		pListBox->AddItem(new SListBoxItem(g_pMessageStringTable[1], 0xFFFFAAAA, 0.0f, 0.0f, 300.0f, 16.0f, 0,
			0x77777777, 1, 0));

	auto pSoundManager = g_pSoundManager;
	if (pSoundManager)
	{
		auto pSoundData = pSoundManager->GetSoundData(33);
		if (pSoundData)
			pSoundData->Play(0, 0);
	}
	return 1;

}


int SGridControl::SellItem(int nCellX, int nCellY, unsigned int dwFlags, unsigned int wParam)
{
	auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	if (!pScene)
		return 1;
	// A drop onto a native mix slot is staged first: the native mix grids use
	// raw grid types 12..22, which overlap other enumerators.
	if (g_pCursor && g_pCursor->m_pAttachedItem)
	{
		auto sourceItem = g_pCursor->m_pAttachedItem;
		int nativeMixResult = pScene->TryStageNativeMixItem(
			sourceItem->m_pGridControl, sourceItem, this);
		if (nativeMixResult >= 0)
			return nativeMixResult;
	}

	if (m_eGridType == TMEGRIDTYPE::GRID_SHOP)
	{
		if (const auto result = SellItemOnShop(pScene))
			return *result;
	}
	else if (m_eGridType == TMEGRIDTYPE::GRID_SKILLB)
	{
		if (const auto result = SellItemOnSkillBelt(nCellX, nCellY, pScene))
			return *result;
	}
	else
	{
		if (const auto result = SellItemOnOtherGrid(nCellX, nCellY, dwFlags, wParam, pScene))
			return *result;
	}
	return 2;
}

std::optional<int> SGridControl::SellItemOnShop(TMFieldScene* pScene)
{
	SGridControl::m_pSellItem = g_pCursor ? g_pCursor->m_pAttachedItem : nullptr;
	if (!SGridControl::m_pSellItem || !SGridControl::m_pSellItem->m_pItem ||
		!WYD748_IsValidItemIndex(SGridControl::m_pSellItem->m_pItem->sIndex))
	{
		SGridControl::m_pSellItem = nullptr;
		return 1;
	}
	short sSellType = 0;
	short sSellPos = -1;
	if (!WYD748_ResolveItemEndpoint(pScene, SGridControl::m_pSellItem, sSellType, sSellPos))
	{
		// A skill icon or another presentation item has no wire slot (A26-01).
		SGridControl::m_pSellItem = nullptr;
		return 1;
	}

	if (g_pEventTranslator && g_pEventTranslator->m_bCtrl)
	{
		MSG_QuotedSale stSell{};
		if (!m_dwMerchantID || !WYD748_BuildQuotedSale(pScene, *SGridControl::m_pSellItem->m_pItem,
			m_dwMerchantID, sSellType, sSellPos, stSell))
		{
			SGridControl::m_pSellItem = nullptr;
			return 1;
		}
		const bool queued = SendPacket({stSell.Header.Type, reinterpret_cast<char*>(&stSell), sizeof(stSell)});
		SGridControl::m_pSellItem = nullptr;
		if (!queued)
			return 1;
		g_pCursor->DetachItem();
	}
	else
	{
		char szMessage[128]{};
		char price[128]{};
		if (!m_dwMerchantID || !pScene->m_merchantPricePolicies.Has(m_dwMerchantID) ||
			!pScene->m_pMessageBox || !WYD748_FormatSellConfirmation(szMessage, SGridControl::m_pSellItem) ||
            !WYD748_CaptureSale(pScene, price, *SGridControl::m_pSellItem->m_pItem, m_dwMerchantID, sSellType, sSellPos))
		{
			SGridControl::m_pSellItem = nullptr;
			return 1;
		}
		pScene->m_pMessageBox->SetMessage(price, 890, g_pMessageStringTable[343]);
		pScene->m_pMessageBox->SetDetail(szMessage);
		pScene->m_pMessageBox->m_npcTarget = m_dwMerchantID;
		pScene->m_pMessageBox->SetVisible(1);
		g_pCursor->DetachItem();
	}

	m_dwEnableColor = 0;
	return std::nullopt;
}

std::optional<int> SGridControl::SellItemOnSkillBelt(int nCellX, int nCellY, TMFieldScene* pScene)
{
	if (!g_pCursor || !g_pCursor->m_pAttachedItem ||
		!g_pCursor->m_pAttachedItem->m_pItem || nCellX < 0 || nCellX >= 10 || nCellY != 0)
		return 1;
	if (!IsSkill(g_pCursor->m_pAttachedItem->m_pItem->sIndex))
		return 1;

	// The scene binds page two to native control 586. The later ID 65645
	// incorrectly stored its shortcuts in slots 0..9.
	const int nSeg = this == pScene->m_pGridSkillBelt3 ? 10 : 0;

	SGridControlItem* pItem = nullptr;
	auto replacement = WYD748_CopyGridItem(*g_pCursor->m_pAttachedItem->m_pItem, 0.0f, 0.0f);
	if (!WYD748_ReplaceGridVisual(this, replacement.get(), nCellX, nCellY, pItem))
		return 1;
	auto pNewControlItem = replacement.release();

	if (g_pObjectManager->m_cSelectShortSkill - nSeg == nCellX)
		pNewControlItem->m_GCObj.nTextureSetIndex = 200;

	g_pCursor->DetachItem();

	SAFE_DELETE(pItem);

	g_pObjectManager->m_cShortSkill[nSeg + nCellX] =
		static_cast<char>(g_pItemList[pNewControlItem->m_pItem->sIndex].nIndexTexture);

	MSG_FormBarV1 stSetShortSkill{};
	stSetShortSkill.Revision = pScene->m_formRevision;
	stSetShortSkill.Header.ID = g_pCurrentScene->m_pMyHuman->m_dwID;
	stSetShortSkill.Header.Type = MSG_FormBarV1_Opcode;

	memcpy(stSetShortSkill.Skill, g_pObjectManager->m_cShortSkill, sizeof(stSetShortSkill.Skill));

	for (int j = 0; j < 20; ++j)
	{
		if (stSetShortSkill.Skill[j] >= 0 && stSetShortSkill.Skill[j] < 96)
		{
			stSetShortSkill.Skill[j] -= 24 * g_pObjectManager->m_stMobData.Class;
		}
		else if (stSetShortSkill.Skill[j] >= 105 && stSetShortSkill.Skill[j] < 153)
		{
			stSetShortSkill.Skill[j] -= 12 * g_pObjectManager->m_stMobData.Class;
		}
	}

	SendPacket({reinterpret_cast<MSG_STANDARD*>(&stSetShortSkill)->Type, reinterpret_cast<char*>(&stSetShortSkill), sizeof(stSetShortSkill)});

	auto pSoundManager = g_pSoundManager;
	if (pSoundManager)
	{
		auto pSoundData = pSoundManager->GetSoundData(31);
		if (pSoundData)
			pSoundData->Play();
	}

	pScene->UpdateSkillBelt();
	return std::nullopt;
}

std::optional<int> SGridControl::SellItemOnOtherGrid(int nCellX, int nCellY, unsigned int dwFlags, unsigned int wParam, TMFieldScene* pScene)
{
	const auto* attached = g_pCursor ? g_pCursor->m_pAttachedItem : nullptr;
	if (!attached || !attached->m_pItem || !attached->m_pGridControl ||
		!WYD748_IsValidItemIndex(attached->m_pItem->sIndex))
		return 1;
	auto pItem = GetItem(nCellX, nCellY);
	int nVolatile = BASE_GetItemAbility(attached->m_pItem, EF_VOLATILE);
	if (unsupported_item_features::Reject(attached->m_pItem->sIndex, nVolatile))
		return 1;
	int nDestVolatile = -1;
	short sDestType = CheckType(m_eItemType, m_eGridType);
	short sDestPos = CheckPos(m_eItemType);
	if (pItem)
	{
		if (!pItem->m_pItem || !WYD748_IsValidItemIndex(pItem->m_pItem->sIndex))
			return 1;
		nDestVolatile = BASE_GetItemAbility(pItem->m_pItem, EF_VOLATILE);
		if (unsupported_item_features::Reject(pItem->m_pItem->sIndex, nDestVolatile))
			return 1;
	}

	if ((((nVolatile >= 4 && nVolatile <= 6 || nVolatile == 9 || nVolatile == 15 || nVolatile == 16 || nVolatile >= 180 && nVolatile <= 183 ||
	nVolatile >= 90 && nVolatile < 95 || nVolatile == 179 ||
	nVolatile == 186 || nVolatile == 196) &&
	!sDestType || nVolatile == 190 && !sDestType && m_dwEnableColor == 0x330000FF) &&
	!nDestVolatile ||
	(nVolatile == 4 || nVolatile == 5) && sDestType == 1 && m_dwEnableColor == 0x3300FF00 ||
	g_pCursor->m_pAttachedItem->m_pItem->sIndex == 3465) && pItem)
	{
	unsigned int dwServerTime = g_pTimerManager->GetServerTime();

	if (pScene->m_dwUseItemTime && dwServerTime - pScene->m_dwUseItemTime < 200)
		return 1;

	short sSrcType = CheckType(g_pCursor->m_pAttachedItem->m_pGridControl->m_eItemType,
		g_pCursor->m_pAttachedItem->m_pGridControl->m_eGridType);
	short sSrcPos = CheckPos(g_pCursor->m_pAttachedItem->m_pGridControl->m_eItemType);

	if (sSrcPos == -1)
		sSrcPos = WYD748_ResolveWireSlot(pScene,
			g_pCursor->m_pAttachedItem->m_pGridControl, sSrcType,
			g_pCursor->m_pAttachedItem->m_nCellIndexX,
			g_pCursor->m_pAttachedItem->m_nCellIndexY);

	if (sDestPos == -1)
		sDestPos = WYD748_ResolveWireSlot(pScene, pItem->m_pGridControl,
			sDestType, pItem->m_nCellIndexX, pItem->m_nCellIndexY);
	if (sSrcPos < 0 || sDestPos < 0)
		return 1;

	if (sSrcType == 2)
		return 0;

	MSG_UseItem stUseItem{};
	// Native 7.48 validates the resolved Carry slot directly; modern bag-key
	// gates would reject valid rows 4-7 in its contiguous 9x7 inventory.

	stUseItem.Header.ID = g_pObjectManager->m_dwCharID;
	stUseItem.Header.Type = 883;
	stUseItem.SourType = sSrcType;
	stUseItem.SourPos = sSrcPos;
	stUseItem.DestType = sDestType;
	stUseItem.DestPos = sDestPos;
	stUseItem.ItemID = 0;
	stUseItem.GridX = 0;
	stUseItem.GridY = 0;
	SendPacket({reinterpret_cast<MSG_STANDARD*>(&stUseItem)->Type, reinterpret_cast<char*>(&stUseItem), sizeof(stUseItem)});

	pScene->m_dwUseItemTime = dwServerTime;
	// Keep both items until the authoritative source/target snapshots arrive.
	g_pCursor->DetachItem();
	}
	else if (nVolatile == 190 && !sDestType && m_dwEnableColor != 0x330000FF && pItem)
	{
	g_pCurrentScene->m_pMessagePanel->SetMessage(g_pMessageStringTable[303], 3000);
	g_pCurrentScene->m_pMessagePanel->SetVisible(1, 1);
	}
	else if (CanChangeItem(g_pCursor->m_pAttachedItem))
	{
	// The 7.48 grid has no locked pages; every valid CanChangeItem target must
	// reach the scene swap handler so the blue preview and mouse-up agree.
	ScopedReentry dispatch(commerceMouseDispatch);
	if (dispatch)
	{
		SGridControl::m_pLastAttachedItem = g_pCursor->m_pAttachedItem;
		auto pos = g_pCursor->GetPos();
		g_pCurrentScene->OnMouseEvent(dwFlags, wParam, (int)pos.x, (int)pos.y);
	}
	}
	return std::nullopt;
}


void SGridControl::SwapItem(int nCellX, int nCellY, int nCellVWidth, int nCellVHeight, STRUCT_ITEM* pItem)
{
	auto* const attached = m_pLastAttachedItem;
	if (!pItem || !g_pCurrentScene || !g_pObjectManager || nCellVWidth <= 0 || nCellVHeight <= 0 ||
		!attached || !attached->m_pItem || !attached->m_pGridControl)
		return;

	// The outer mouse-up can revisit a drop already handled by the scene.
	m_pLastAttachedItem = nullptr;

	auto pGeom = attached->GetGeomControl();
	if (!pGeom)
		return;
	memcpy(pItem, attached->m_pItem, sizeof(STRUCT_ITEM));

	auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);

	// This unconditional scope mirrors the native 7.48 swap lifecycle. The old
	// condition represented 7.59 bag pages and could silently discard mouse-up.
	{
		if (m_eItemType == TMEITEMTYPE::ITEMTYPE_NONE)
		{
			short sDestType = CheckType(attached->m_pGridControl->m_eItemType,
				attached->m_pGridControl->m_eGridType);

			short sDestPos = CheckPos(attached->m_pGridControl->m_eItemType);
			// WYD748: derive both endpoints from the active grid topology.  This
			// replaces every 5x3 page calculation in this swap packet at once.
			const short sSourceType = CheckType(m_eItemType, m_eGridType);
			const short sSourcePos = WYD748_ResolveWireSlot(pFScene, this, sSourceType,
				nCellX, nCellY);
			if (sDestPos == -1)
				sDestPos = WYD748_ResolveWireSlot(pFScene,
					attached->m_pGridControl, sDestType,
					attached->m_nCellIndexX,
					attached->m_nCellIndexY);

			MSG_SwapItem stSwapItem{};
			stSwapItem.Header.ID = g_pObjectManager->m_dwCharID;
			stSwapItem.Header.Type = MSG_SwapItem_Opcode;
			stSwapItem.SourType = static_cast<char>(sSourceType);
			stSwapItem.SourPos = static_cast<char>(sSourcePos);
			stSwapItem.DestType = static_cast<char>(sDestType);
			stSwapItem.DestPos = static_cast<char>(sDestPos);
			stSwapItem.TargetID = TMFieldScene::m_dwCargoID;

			if (sSourcePos >= 0 && sDestPos >= 0 &&
				(stSwapItem.DestPos != stSwapItem.SourPos ||
				stSwapItem.SourType != stSwapItem.DestType))
			{
				SendPacket({reinterpret_cast<MSG_STANDARD*>(&stSwapItem)->Type, reinterpret_cast<char*>(&stSwapItem), sizeof(stSwapItem)});
			}
		}
		else if (const short equipmentSlot = GetEquipmentDropSlot(*attached); equipmentSlot >= 0)
		{
			const auto& item = *attached;
			const short inventoryType = CheckType(item.m_pGridControl->m_eItemType,
				item.m_pGridControl->m_eGridType);
			if (!inventoryType)
				return;

			const short inventorySlot = WYD748_ResolveWireSlot(pFScene, item.m_pGridControl,
				inventoryType, item.m_nCellIndexX, item.m_nCellIndexY);
			if (inventorySlot < 0)
				return;

			MSG_SwapItem swap{};
			swap.Header.ID = g_pObjectManager->m_dwCharID;
			swap.Header.Type = MSG_SwapItem_Opcode;
			swap.SourType = 0;
			swap.SourPos = static_cast<char>(equipmentSlot);
			swap.DestType = static_cast<char>(inventoryType);
			swap.DestPos = static_cast<char>(inventorySlot);
			swap.TargetID = TMFieldScene::m_dwCargoID;
			SendPacket({swap.Header.Type, reinterpret_cast<char*>(&swap), sizeof(swap)});
		}
	}
}

bool SGridControl::AutoSellShowPrice(char (&price)[128])
{
	if (m_eGridType != TMEGRIDTYPE::GRID_TRADEMY2 && m_eGridType != TMEGRIDTYPE::GRID_TRADEOP)
		return false;

	price[0] = '\0';
	if (m_nTradeMoney)
		coin_input::FormatGold(price, g_pMessageStringTable[57], static_cast<unsigned int>(m_nTradeMoney));
	return true;
}
