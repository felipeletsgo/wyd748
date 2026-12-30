#include "pch.h"
#include "SGrid.h"
#include "GridInsertion.h"
#include "../application/NativeVolatileRoutes.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMUtil.h"
#include "ItemEffect.h"
#include "SellConfirmationText.h"
#include "SGridSupport.h"
#include "GridItemPresentation.h"
#include "ServerSaleQuote.h"
#include "../application/FieldCoinInputPolicy.h"
#include "TMHuman.h"
#include "../app/scenes/InventoryCellSlots.h"


long long WYD748_MerchantSalePrice(TMFieldScene* scene, const STRUCT_ITEM& item, unsigned int merchantID)
{
    if (!scene || !g_pObjectManager || !WYD748_IsValidItemIndex(item.sIndex)) return 0;
    const auto& character = g_pObjectManager->m_stMobData;
    int tax = 0;
    if (merchantID != 0)
    {
        merchant_price_policy::Entry bound{};
        if (scene->m_merchantPricePolicies.Find(merchantID, bound))
        {
            if (bound.Policy == merchant_price_policy::PolicyHellGateDionys) return -1;
            tax = bound.TaxRate;
        }
        else
        {
            const bool hellStore = scene->m_pHellgateStore && scene->m_pHellgateStore->IsVisible();
            if (hellStore) return -1;
            tax = g_pObjectManager->m_nTax;
        }
    }
    const int unit = server_sale_quote::Calculate(item.sIndex, g_pItemList[item.sIndex].nPrice,
        character.Class, character.LearnedSkill[0], character.CurrentScore.Mastery[2],
        tax);
    return server_sale_quote::StackTotal(item, unit);
}

bool WYD748_BuildQuotedSale(TMFieldScene* scene, const STRUCT_ITEM& item,
    unsigned int merchantID, int place, int slot, MSG_QuotedSale& packet)
{
    if (!scene || !scene->m_pMyHuman || merchantID > 0xFFFF ||
        place != 1 || slot < 0 || slot >= MAX_VISIBLE_CARRY ||
        !WYD748_IsValidItemIndex(item.sIndex) || !item.sIndex) return false;
    if (merchantID != 0 && !scene->m_merchantPricePolicies.Has(merchantID))
        return false;
    packet = {};
    packet.Header.ID = static_cast<unsigned short>(scene->m_pMyHuman->m_dwID);
    packet.Header.Type = MSG_QuotedSale_Opcode;
    packet.Version = 1;
    packet.TargetID = static_cast<unsigned short>(merchantID);
    packet.MyType = 1;
    packet.MyPos = static_cast<unsigned short>(slot);
    const long long total = WYD748_MerchantSalePrice(scene, item, merchantID);
    if (total < 0) return false;
    packet.ExpectedPrice = static_cast<unsigned int>(total);
    static_assert(sizeof(STRUCT_ITEM) == sizeof packet.ExpectedItem, "Item fingerprint size");
    memcpy(packet.ExpectedItem, &item, sizeof packet.ExpectedItem);
    return true;
}

// Local shortcut replacement: the caller retains the new visual if AddItem
// rejects it. Remove the old visual only after insertion succeeds; the caller
// destroys it after detaching the cursor, which may still point to it.
bool WYD748_ReplaceGridVisual(SGridControl* grid, SGridControlItem* replacement,
	int x, int y, SGridControlItem*& previous)
{
	previous = nullptr;
	if (grid->AddItem(replacement, x, y) != 1)
		return false;
	// Search like PickupItem, without GetItem's hover effect or selecting
	// the replacement just appended at the end of the list.
	for (int i = 0; i < grid->m_nNumItem - 1; ++i)
	{
		if (grid->m_pItemList[i] && grid->m_pItemList[i]->PtInItem(x, y) == 1)
		{
			previous = grid->PickupItem(x, y);
			break;
		}
	}
	if (previous)
	{
		// Pickup clears shared occupancy. AddItem already accepted the new
		// geometry, so restore only the replacement's footprint.
		grid_occupancy::FillClipped(grid->m_pbFilled, grid->m_nColumnGridCount,
			grid->m_nRowGridCount, x, y, replacement->m_nCellWidth,
			replacement->m_nCellHeight, 1);
	}
	return true;
}

bool WYD748_IsValidItemIndex(const short itemIndex)
{
	// ItemList.bin 7.48 contains exactly MAX_ITEMLIST rows.  Rejecting newer
	// TMProject indices prevents shop/inventory code from reading past it.
	return itemIndex >= 0 && itemIndex < MAX_ITEMLIST;
}

bool WYD748_CaptureSale(TMFieldScene* scene, char (&price)[128], const STRUCT_ITEM& item,
    unsigned int merchantID, int place, int slot)
{
    MSG_QuotedSale quote{};
    if (!WYD748_BuildQuotedSale(scene, item, merchantID, place, slot, quote)) return false;
    if (!coin_input::FormatGold(price, g_pMessageStringTable[58], quote.ExpectedPrice)) return false;
    scene->m_saleConfirmation = quote;
    return true;
}

bool WYD748_FormatSellConfirmation(char (&message)[128], const SGridControlItem* item)
{
	if (!item || !item->m_pItem || !WYD748_IsValidItemIndex(item->m_pItem->sIndex))
		return false;

	return wyd748::ui::FormatSellConfirmation(message, sizeof(message),
		g_pMessageStringTable[342], sizeof(g_pMessageStringTable[342]),
		g_pItemList[item->m_pItem->sIndex].Name,
		sizeof(g_pItemList[0].Name));
}

int WYD748_ResolveWireSlot(TMFieldScene* scene, const SGridControl* grid,
	short wireType, int cellX, int cellY)
{
	// Central 7.48 interaction projection: Carry and Cargo are nine-column
	// linear aggregates on the native wire. CheckType reports wire type 1 for
	// every default-item grid, so only the Carry and Cargo controls themselves
	// resolve a slot; skill, trade, shop and mix grids return -1 and callers
	// must not send the request (A26-01).
	if (wireType == 1)
		return scene ? scene->GetCarrySlotForCell(grid, cellX, cellY) : -1;
	if (wireType == 2)
		return scene ? scene->GetCargoSlotForCell(grid, cellX, cellY) : -1;
	return cellX + (grid ? grid->m_nColumnGridCount : 5) * cellY;
}

bool WYD748_ResolveItemEndpoint(TMFieldScene* scene, SGridControlItem* item,
	short& wireType, short& wirePos)
{
	wireType = 0;
	wirePos = -1;
	if (!item || !item->m_pGridControl)
		return false;
	auto grid = item->m_pGridControl;
	wireType = grid->CheckType(grid->m_eItemType, grid->m_eGridType);
	wirePos = grid->CheckPos(grid->m_eItemType);
	if (wirePos == -1)
		wirePos = static_cast<short>(WYD748_ResolveWireSlot(scene, grid, wireType,
			item->m_nCellIndexX, item->m_nCellIndexY));
	return wirePos >= 0;
}

bool WYD748_IsCenteredSingleCellGrid(const TMEGRIDTYPE gridType)
{
	// FUN_0040fc3e treats trade/mix result controls as one visual receptacle,
	// even though their packet position is still a single logical cell.
	return grid_item_presentation::IsNativeMixReceptacle(static_cast<int>(gridType))
		|| gridType == TMEGRIDTYPE::GRID_TRADENONE
		|| gridType == TMEGRIDTYPE::GRID_TRADEOP
		|| gridType == TMEGRIDTYPE::GRID_TRADEMY
		|| gridType == TMEGRIDTYPE::GRID_TRADEMY2
		|| gridType == TMEGRIDTYPE::GRID_ITEMMIX
		|| gridType == TMEGRIDTYPE::GRID_ITEMMIX4
		|| gridType == TMEGRIDTYPE::GRID_ITEMMIXRESULT;
}

static float WYD748_GetGridMeshScale(const SGridControlItem* item, const SGridControl* grid)
{
	if (!item || !g_pMeshManager || item->m_GCObj.n3DObjIndex < 0)
		return 1.0f;

	TMMesh* mesh = g_pMeshManager->GetCommonMeshData(item->m_GCObj.n3DObjIndex, 0, 180000);
	if (!mesh)
		return 1.0f;

	if (grid && (grid->m_eItemType == TMEITEMTYPE::ITEMTYPE_LEFT ||
		grid->m_eItemType == TMEITEMTYPE::ITEMTYPE_RIGHT))
		return grid_item_presentation::WeaponMeshScale(mesh->m_fMaxZ,
			static_cast<float>(grid->m_nHeight), RenderDevice::m_fUIScaleY);

	// Native FUN_0040e817 compares only MaxZ against 0.3 mesh units for each
	// occupied cell row.  It shrinks meshes that exceed that vertical budget
	// and never enlarges a mesh beyond its authored 1.0 scale.
	return grid_item_presentation::MeshScale(mesh->m_fMaxZ, item->m_nCellHeight);
}

void WYD748_ApplyGridMeshScale(SGridControlItem* item)
{
	if (!item)
		return;

	// Recompute on each insertion so moving back to Carry restores its fit.
	item->m_GCObj.fScale = WYD748_GetGridMeshScale(item, item->m_pGridControl);
}

float WYD748_GetCursorMeshScale(const SGridControlItem* item)
{
	if (!item->m_pItem || item->m_GCObj.eRenderType != RENDERCTRLTYPE::RENDER_3DOBJ ||
		!g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
		return 1.0f;

	// Use the item's equipment position regardless of its source grid.
	const auto* scene = static_cast<TMFieldScene*>(g_pCurrentScene);
	const int position = BASE_GetItemAbility(item->m_pItem, EF_POS);
	const SGridControl* handGrid = nullptr;
	if (position & static_cast<int>(TMEITEMTYPE::ITEMTYPE_LEFT))
		handGrid = scene->m_pGridLeft;
	else if (position & static_cast<int>(TMEITEMTYPE::ITEMTYPE_RIGHT))
		handGrid = scene->m_pGridRight;

	return handGrid ? WYD748_GetGridMeshScale(item, handGrid) : 1.0f;
}

SGridControlItem* SGridControl::m_pLastMouseOverItem;
SGridControlItem* SGridControl::m_pLastAttachedItem;
SGridControlItem* SGridControl::m_pSellItem;
char* SGridControl::m_szParamString[49] = {
	g_pMessageStringTable[73],
	g_pMessageStringTable[74],
	g_pMessageStringTable[75],
	g_pMessageStringTable[76],
	g_pMessageStringTable[77],
	g_pMessageStringTable[78],
	g_pMessageStringTable[79],
	g_pMessageStringTable[80],
	g_pMessageStringTable[81],
	g_pMessageStringTable[82],
	g_pMessageStringTable[83],
	g_pMessageStringTable[84],
	g_pMessageStringTable[85],
	g_pMessageStringTable[86],
	g_pMessageStringTable[87],
	g_pMessageStringTable[88],
	g_pMessageStringTable[89],
	g_pMessageStringTable[174],
	g_pMessageStringTable[90],
	g_pMessageStringTable[91],
	g_pMessageStringTable[92],
	g_pMessageStringTable[93],
	g_pMessageStringTable[94],
	g_pMessageStringTable[95],
	g_pMessageStringTable[96],
	g_pMessageStringTable[97],
	g_pMessageStringTable[98],
	g_pMessageStringTable[99],
	g_pMessageStringTable[140],
	g_pMessageStringTable[100],
	g_pMessageStringTable[101],
	g_pMessageStringTable[102],
	g_pMessageStringTable[103],
	g_pMessageStringTable[104],
	g_pMessageStringTable[105],
	g_pMessageStringTable[128],
	g_pMessageStringTable[129],
	g_pMessageStringTable[130],
	g_pMessageStringTable[80],
	g_pMessageStringTable[79],
	g_pMessageStringTable[104],
	g_pMessageStringTable[79],
	g_pMessageStringTable[162],
	g_pMessageStringTable[163],
	g_pMessageStringTable[164],
	g_pMessageStringTable[165],
	g_pMessageStringTable[166],
	g_pMessageStringTable[169],
	g_pMessageStringTable[171]
};

SGridControl::SGridControl(unsigned int inTextureSetIndex, int inRowGridCount, int inColumnGridCount, float inX, float inY, float inWidth, float inHeight, TMEITEMTYPE type)
	: SPanel(inTextureSetIndex, inX, inY, inWidth, inHeight, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH)
{
	// WYD 7.48 serializes grids as control type 16 in FieldScene2.bin.  SPanel's
	// constructor labels the object as a panel, so restore the concrete type here;
	// otherwise diagnostics and event routing mistake every native grid for a
	// passive panel even though TMScene::ReadRCBin constructed SGridControl.
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_GRID;
	m_eItemType = type;
	m_nRowGridCount = inRowGridCount;
	m_nColumnGridCount = inColumnGridCount;
	m_nNumItem = 0;
	m_eGridType = TMEGRIDTYPE::GRID_DEFAULT;
	m_dwMerchantID = 0;
	m_GCEnable = GeomControl(RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, -2, 0.0f, 0.0f, inWidth, inHeight, 0, 0xFFFF0000);
	m_dwEnableColor = 0;

	m_vecPickupedPos = IVector2(0, 0);
	m_vecPickupedSize = IVector2(0, 0);

	m_pbFilled = new int[m_nColumnGridCount * m_nRowGridCount]{};
	memset(m_pItemList, 0, sizeof(m_pItemList));
	m_nTradeMoney = 0;
}

SGridControl::~SGridControl()
{
	if (m_pLastMouseOverItem && m_pLastMouseOverItem->m_pGridControl == this)
		m_pLastMouseOverItem = nullptr;
	Empty();

	// A grid can outlive its field scene during disconnect or scene changes;
	// release render nodes only while the owning 7.48 container still exists.
	auto pControlContainer =
		g_pCurrentScene != nullptr ? g_pCurrentScene->m_pControlContainer : nullptr;
	if (pControlContainer && m_GCEnable.nLayer >= 0)
		RemoveRenderControlItem(pControlContainer->m_pDrawControl, &m_GCEnable, m_GCEnable.nLayer);

	SAFE_DELETE_ARRAY(m_pbFilled);
}

void SGridControl::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	m_GCPanel.nPosX = ivParentPos.x + m_nPosX;
	m_GCPanel.nPosY = ivParentPos.y + m_nPosY;
	if (m_GCPanel.nTextureSetIndex >= 0)
		SPanel::FrameMove2(pDrawList, ivParentPos, inParentLayer, nFlag);

	if (m_eGridType == TMEGRIDTYPE::GRID_SKILLB)
	{
		for (int i = 0; i < m_nNumItem; ++i)
		{
			auto pGridCurrent = m_pItemList[i];
			if (!pGridCurrent)
				continue;

			TMVector2 vecPos = TMVector2((ivParentPos.x + m_nPosX) + (((float)pGridCurrent->m_nCellIndexX * m_nWidth) / (float)m_nColumnGridCount),
				(ivParentPos.y + m_nPosY) + (((float)pGridCurrent->m_nCellIndexY * m_nHeight) / (float)m_nRowGridCount));

			pGridCurrent->FrameMove2(pDrawList, vecPos, inParentLayer, 0);

			if (pGridCurrent->m_fTimer <= 0.0f || pGridCurrent->m_fTimer >= 1.0f)
				continue;

			pGridCurrent->m_GCEnable.nPosX = vecPos.x;
			pGridCurrent->m_GCEnable.nPosY = vecPos.y;
			pGridCurrent->m_GCEnable.nWidth = (float)((float)(24 * pGridCurrent->m_nCellWidth)
				* RenderDevice::m_fUIScaleX)
				* (float)(1.0f - pGridCurrent->m_fTimer);

			if (pGridCurrent->m_GCEnable.nWidth > 0.0099999998f && pGridCurrent->m_GCEnable.nWidth < 2.0f)
				pGridCurrent->m_GCEnable.nWidth = 2.0f;

			pGridCurrent->m_GCEnable.nHeight = (float)(24 * pGridCurrent->m_nCellHeight)
				* RenderDevice::m_fUIScaleY;

			pGridCurrent->m_GCEnable.nLayer = inParentLayer;
			pGridCurrent->m_GCEnable.dwColor = 0xAA000000;
			AddRenderControlItem(pDrawList, &pGridCurrent->m_GCEnable, inParentLayer);
		}
		return;
	}
	// These native single-cell panels center their item instead of applying the
	// regular multi-cell grid transform.  The imported source joined mutually
	// exclusive grid kinds with &&, making this 7.48 rendering path unreachable.
	const bool isCenteredSingleCellGrid = WYD748_IsCenteredSingleCellGrid(m_eGridType);
	const bool isEquipmentGrid =
		m_eItemType != TMEITEMTYPE::ITEMTYPE_NONE;
	if (isEquipmentGrid)
	{
		// Equipment controls are irregular panels, not 24-pixel Carry cells.  The
		// native 7.48 path first centers the item's box origin inside that receptacle
		// and then lets the common item frame convert the origin to the renderer
		// centre. Keeping those two stages preserves both axes for every footprint.
		if (m_nNumItem > 0 && m_pItemList[0])
		{
			auto pItem = m_pItemList[0];
			TMVector2 vecItemOrigin = TMVector2(
				(ivParentPos.x + m_nPosX) + ((m_nWidth - pItem->m_nWidth) * 0.5f),
				(ivParentPos.y + m_nPosY) + ((m_nHeight - pItem->m_nHeight) * 0.5f));

			pItem->FrameMove2(pDrawList, vecItemOrigin, inParentLayer, 0);
		}

		if (m_dwEnableColor != 0)
		{
			// The equip target is the whole native body slot.  A one-cell rectangle
			// here produced the small red/blue square seen over armour slots.
			m_GCEnable.nPosX = ivParentPos.x + m_nPosX;
			m_GCEnable.nPosY = ivParentPos.y + m_nPosY;
			m_GCEnable.nWidth = m_nWidth;
			m_GCEnable.nHeight = m_nHeight;
			m_GCEnable.nLayer = inParentLayer;
			m_GCEnable.dwColor = m_dwEnableColor;
			AddRenderControlItem(pDrawList, &m_GCEnable, inParentLayer);
		}
		return;
	}
	if (isCenteredSingleCellGrid)
	{
		if (!m_pItemList[0])
			return;

		// Keep the slot texture visible under occupied Auto Trade listings.
		if (m_dwControlID >= TMG_ATRADE_MY1 && m_dwControlID <= TMG_ATRADE_MY12 && m_nTradeMoney > 0)
		{
			m_GCEnable.nPosX = m_GCPanel.nPosX;
			m_GCEnable.nPosY = m_GCPanel.nPosY;
			m_GCEnable.nWidth = m_nWidth;
			m_GCEnable.nHeight = m_nHeight;
			m_GCEnable.dwColor = 0x66000000;
			AddRenderControlItem(pDrawList, &m_GCEnable, inParentLayer);
		}
		// Trade/mix receptacles follow the same native centre contract as equipment;
		// item-local offsets remain available for the few stock mix arrangements.
		TMVector2 vecCenter = TMVector2((ivParentPos.x + m_nPosX) + (m_nWidth * 0.5f),
			(ivParentPos.y + m_nPosY) + (m_nHeight * 0.5f));
		m_pItemList[0]->FrameMoveAtCenter748(pDrawList, vecCenter, inParentLayer);
		return;
	}

	for (int j = 0; j < m_nNumItem; ++j)
	{
		auto pGridCurrent = m_pItemList[j];
		if (!pGridCurrent)
			continue;

		const float cellWidth = m_nWidth / static_cast<float>(m_nColumnGridCount);
		const float cellHeight = m_nHeight / static_cast<float>(m_nRowGridCount);
		// FUN_0040fc3e proves that regular grids derive one origin per occupied
		// cell. FUN_0040dd00 then converts that box origin to the renderer centre by
		// adding half of the item's width and height in the common child frame.
		TMVector2 vecItemOrigin = TMVector2((ivParentPos.x + m_nPosX)
			+ (pGridCurrent->m_nCellIndexX * cellWidth),
			(ivParentPos.y + m_nPosY)
			+ (pGridCurrent->m_nCellIndexY * cellHeight));

		pGridCurrent->FrameMove2(pDrawList, vecItemOrigin, inParentLayer, 0);
		if (pGridCurrent->m_GCObj.dwColor != 0xFFFF0000)
			continue;

		pGridCurrent->m_GCEnable.nPosX = vecItemOrigin.x;
		pGridCurrent->m_GCEnable.nPosY = vecItemOrigin.y;
		pGridCurrent->m_GCEnable.nWidth = cellWidth * pGridCurrent->m_nCellWidth;
		pGridCurrent->m_GCEnable.nHeight = cellHeight * pGridCurrent->m_nCellHeight;

		pGridCurrent->m_GCEnable.nLayer = inParentLayer;
		pGridCurrent->m_GCEnable.dwColor = 0x33FF0000;
		AddRenderControlItem(pDrawList, &pGridCurrent->m_GCEnable, inParentLayer);
	}

	if (m_dwEnableColor != 0 &&
		m_vecPickupedPos.x >= 0 && m_vecPickupedPos.x < m_nColumnGridCount &&
		m_vecPickupedPos.y >= 0 && m_vecPickupedPos.y < m_nRowGridCount)
	{
		// MouseOver already applies the native 7.48 placement rules and records
		// blue for a legal target or red for a blocked one. ItemList.bin provides
		// the canonical 1x1 footprint, so the preview covers exactly one cell.
		const float cellWidth = m_nWidth / static_cast<float>(m_nColumnGridCount);
		const float cellHeight = m_nHeight / static_cast<float>(m_nRowGridCount);
		const int visibleWidth = min(m_vecPickupedSize.x, m_nColumnGridCount - m_vecPickupedPos.x);
		const int visibleHeight = min(m_vecPickupedSize.y, m_nRowGridCount - m_vecPickupedPos.y);
		if (visibleWidth > 0 && visibleHeight > 0)
		{
			m_GCEnable.nPosX = ivParentPos.x + m_nPosX + cellWidth * m_vecPickupedPos.x;
			m_GCEnable.nPosY = ivParentPos.y + m_nPosY + cellHeight * m_vecPickupedPos.y;
			m_GCEnable.nWidth = cellWidth * visibleWidth;
			m_GCEnable.nHeight = cellHeight * visibleHeight;
			m_GCEnable.nLayer = inParentLayer;
			m_GCEnable.dwColor = m_dwEnableColor;
			AddRenderControlItem(pDrawList, &m_GCEnable, inParentLayer);
		}
	}
}

int SGridControl::CanItAdd(int* bFilledBuffer, int inCellIndexX, int inCellIndexY, int inCellWidth, int inCellHeight)
{
	if (m_dwControlID == TMG_CARGO_GRID &&
		inventory_cell_slots::CargoSlot(true, inCellIndexX, inCellIndexY) < 0)
		return 0;
	// Local hardening of FUN_0040E604: preserve occupancy == 1 for valid
	// rectangles and reject invalid bounds before reading memory.
	return grid_occupancy::CanPlace(bFilledBuffer, m_nColumnGridCount,
		m_nRowGridCount, inCellIndexX, inCellIndexY, inCellWidth, inCellHeight) ? 1 : 0;
}

int SGridControl::AddItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY)
{
	if (m_dwControlID == TMG_CARGO_GRID &&
		inventory_cell_slots::CargoSlot(true, inCellIndexX, inCellIndexY) < 0)
		return 0;
	return InsertItem(ipNewItem, inCellIndexX, inCellIndexY, false);
}

int SGridControl::AddSkillItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY)
{
	return InsertItem(ipNewItem, inCellIndexX, inCellIndexY, true);
}

int SGridControl::InsertItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY, bool skillSize)
{
	return grid_insertion::Execute(m_pItemList, m_nNumItem, ipNewItem, [&]()
	{
		// Validate before mutation; preserve legacy clipping and overlap behavior.
		if (!grid_occupancy::FillClipped(m_pbFilled, m_nColumnGridCount, m_nRowGridCount,
			inCellIndexX, inCellIndexY, ipNewItem->m_nCellWidth, ipNewItem->m_nCellHeight, 1))
			return 0;

		ipNewItem->SetGridControl(this);
		ipNewItem->m_nCellIndexX = inCellIndexX;
		ipNewItem->m_nCellIndexY = inCellIndexY;
		if (skillSize)
		{
			ipNewItem->m_nWidth = 23.0f * RenderDevice::m_fUIScaleX;
			ipNewItem->m_nHeight = 24.0f * RenderDevice::m_fUIScaleY;
			ipNewItem->m_GCObj.m_fWidth = ipNewItem->m_nWidth;
			ipNewItem->m_GCObj.m_fHeight = ipNewItem->m_nHeight;
		}
		m_pItemList[m_nNumItem++] = ipNewItem;

		WYD748_ApplyGridMeshScale(ipNewItem);

		return 1;
	});
}

IVector2 SGridControl::AddItemInEmpty(SGridControlItem* ipNewItem)
{
	IVector2 vec{ -1, -1 };
	// Do not read a null item's dimensions or search a full list.
	if (!grid_insertion::CanAppend(m_pItemList, m_nNumItem, ipNewItem))
		return vec;
	// Invalid dimensions must not overflow the search bounds. Do not add an
	// occupancy check: AddItem preserves its legacy insertion policy.
	if (!grid_occupancy::ContainsRectangle(m_nColumnGridCount,
		m_nRowGridCount, 0, 0, ipNewItem->m_nCellWidth, ipNewItem->m_nCellHeight))
		return vec;
	for (int nY = 0; nY <= m_nRowGridCount - ipNewItem->m_nCellHeight; ++nY)
	{
		for (int nX = 0; nX <= m_nColumnGridCount - ipNewItem->m_nCellWidth; ++nX)
		{
			if (AddItem(ipNewItem, nX, nY) == 1)
			{
				vec.x = nX;
				vec.y = nY;				
				return vec;
			}
		}
	}

	return vec;
}

IVector2 SGridControl::CanAddItemInEmpty(int nWidth, int nHeight)
{
	IVector2 vec{ -1, -1 };
	// Validate before subtracting dimensions in the search bounds.
	if (!m_pbFilled || !grid_occupancy::ContainsRectangle(m_nColumnGridCount,
		m_nRowGridCount, 0, 0, nWidth, nHeight))
		return vec;

	for (int nX = 0; nX <= m_nColumnGridCount - nWidth; ++nX)
	{
		for (int nY = 0; nY <= m_nRowGridCount - nHeight; ++nY)
		{
			if (CanItAdd(m_pbFilled, nX, nY, nWidth, nHeight) == 1)
			{
				vec.x = nX;
				vec.y = nY;				
				return vec;
			}
		}
	}

	return vec;
}

short SGridControl::GetEquipmentDropSlot(SGridControlItem& item)
{
	short slot = CheckPos(m_eItemType);
	if (slot < 0)
		return -1;

	auto& mob = g_pObjectManager->m_stMobData;
	if (m_eItemType == TMEITEMTYPE::ITEMTYPE_RIGHT)
	{
		const int mask = BASE_GetItemAbility(item.m_pItem, EF_POS);
		const int mainHand = static_cast<int>(TMEITEMTYPE::ITEMTYPE_LEFT);
		const int eitherHand = mainHand | static_cast<int>(TMEITEMTYPE::ITEMTYPE_RIGHT);
		if (mask == mainHand || mask == eitherHand)
		{
			if (item.m_pGridControl->m_eItemType == TMEITEMTYPE::ITEMTYPE_LEFT)
				return -1;

			// Native control 339 routes weapons from Carry to an empty main hand.
			const short mainSlot = CheckPos(TMEITEMTYPE::ITEMTYPE_LEFT);
			const auto* scene = static_cast<TMFieldScene*>(g_pCurrentScene);
			if (mob.Equip[mainSlot].sIndex <= 0 && item.m_pGridControl == scene->m_pGridInv)
				slot = mainSlot;
		}
	}

	return BASE_CanEquip(item.m_pItem, &mob.CurrentScore, slot, mob.Equip[0].sIndex,
		mob.Equip, g_pObjectManager->SelectedCharFaceIndex(), mob.HasSoulSkill()) ? slot : -1;
}

int SGridControl::CanChangeItem(SGridControlItem* item)
{
	if (!item || !item->m_pItem || !item->m_pGridControl || IsSkill(item->m_pItem->sIndex) == 1)
		return 0;

	return CheckType(m_eItemType, m_eGridType) != 0 || GetEquipmentDropSlot(*item) >= 0;
}

void SGridControl::ForgetItem(const SGridControlItem* item)
{
	if (m_pLastMouseOverItem == item)
	{
		m_pLastMouseOverItem = nullptr;
		m_sLastMouseOverIndex = -1;
	}
	if (m_pLastAttachedItem == item)
		m_pLastAttachedItem = nullptr;
	if (m_pSellItem == item)
		m_pSellItem = nullptr;
}

// Marks the items under the cell and returns the last one.
template <typename Hit>
SGridControlItem* SGridControl::FindOver(Hit hit)
{
	if (HoldsOneItem())
	{
		if (m_pItemList[0])
			m_pItemList[0]->m_bOver = 1;
		return m_pItemList[0];
	}

	SGridControlItem* found = nullptr;
	for (int i = 0; i < m_nNumItem; ++i)
	{
		auto* item = m_pItemList[i];
		if (!item)
			continue;
		item->m_bOver = hit(*item) ? 1 : 0;
		if (item->m_bOver)
			found = item;
	}
	return found;
}

// Takes one item out of the list. The caller owns the result.
SGridControlItem* SGridControl::RemoveItem(int index)
{
	auto* item = m_pItemList[index];
	// Removal uses the same clipping as insertion. Even an inconsistent visual
	// must leave the list without reading outside the occupancy buffer.
	grid_occupancy::FillClipped(m_pbFilled, m_nColumnGridCount, m_nRowGridCount,
		item->m_nCellIndexX, item->m_nCellIndexY, item->m_nCellWidth, item->m_nCellHeight, 0);
	for (int next = index + 1; next < m_nNumItem; ++next)
		m_pItemList[next - 1] = m_pItemList[next];
	m_pItemList[--m_nNumItem] = nullptr;
	return item;
}

SGridControlItem* SGridControl::PickupItem(int inCellIndexX, int inCellIndexY)
{
	for (int i = 0; i < m_nNumItem; ++i)
		if (m_pItemList[i] && m_pItemList[i]->PtInItem(inCellIndexX, inCellIndexY) == 1)
			return RemoveItem(i);
	return nullptr;
}

SGridControlItem* SGridControl::PickupAtItem(int inCellIndexX, int inCellIndexY)
{
	for (int i = 0; i < m_nNumItem; ++i)
		if (m_pItemList[i] && m_pItemList[i]->PtAtItem(inCellIndexX, inCellIndexY) == 1)
			return RemoveItem(i);
	return nullptr;
}

// Equipment and single-cell grids show the first item for every cell.
bool SGridControl::HoldsOneItem() const
{
	return m_eItemType != TMEITEMTYPE::ITEMTYPE_NONE || WYD748_IsCenteredSingleCellGrid(m_eGridType);
}

SGridControlItem* SGridControl::SelectItem(int inCellIndexX, int inCellIndexY)
{
	if (HoldsOneItem())
		return m_pItemList[0];

	SGridControlItem* found = nullptr;
	for (int i = 0; i < m_nNumItem; ++i)
		if (m_pItemList[i] && m_pItemList[i]->PtInItem(inCellIndexX, inCellIndexY) == 1)
			found = m_pItemList[i];
	return found;
}

SGridControlItem* SGridControl::GetItem(int inCellIndexX, int inCellIndexY)
{
	return FindOver([=](SGridControlItem& item) { return item.PtInItem(inCellIndexX, inCellIndexY) == 1; });
}

SGridControlItem* SGridControl::GetAtItem(int inCellIndexX, int inCellIndexY)
{
	return FindOver([=](SGridControlItem& item) { return item.PtAtItem(inCellIndexX, inCellIndexY) == 1; });
}

void SGridControl::Empty()
{
	memset(m_pbFilled, 0, m_nColumnGridCount * sizeof(int) * m_nRowGridCount);
	for (int i = 0; i < m_nNumItem; ++i)
	{
		SGridControlItem* item = m_pItemList[i];
		if (item == nullptr)
			continue;

		// The native 7.48 UI keeps these as process-wide interaction pointers.
		// Clear every alias before deleting an item so shop close/reopen cannot
		// dispatch hover, sell or attachment events through freed memory.
		if (m_pLastMouseOverItem == item)
			m_pLastMouseOverItem = nullptr;
		if (m_pLastAttachedItem == item)
			m_pLastAttachedItem = nullptr;
		if (m_pSellItem == item)
			m_pSellItem = nullptr;
		if (g_pCursor != nullptr && g_pCursor->m_pAttachedItem == item)
			g_pCursor->m_pAttachedItem = nullptr;

		SAFE_DELETE(m_pItemList[i]);
	}

	// Keep the complete fixed-size table deterministic after a shop or inventory
	// closes; stale entries beyond m_nNumItem must never be rediscovered later.
	memset(m_pItemList, 0, sizeof(m_pItemList));
	m_sLastMouseOverIndex = -1;
	m_nNumItem = 0;
}

short SGridControl::CheckType(TMEITEMTYPE eType, TMEGRIDTYPE eGridType)
{
	if (eType != TMEITEMTYPE::ITEMTYPE_NONE)
		return 0;

	if (eGridType == TMEGRIDTYPE::GRID_CARGO)
		return 2;

	return 1;
}

int SGridControl::SetItemOnGrid(STRUCT_ITEM* item, int CellIndexX, int CellIndexY)
{
	if (item == nullptr)
		return false;

	auto visual = WYD748_CopyGridItem(*item, 0.0f, 0.0f);
	if (!AddItem(visual.get(), CellIndexX, CellIndexY))
		return false;
	visual.release();
	return true;
}

short SGridControl::CheckPos(TMEITEMTYPE eType)
{
	switch (eType)
	{
	case TMEITEMTYPE::ITEMTYPE_HELM:
		return 1;
	case TMEITEMTYPE::ITEMTYPE_COAT:
		return 2;
	case TMEITEMTYPE::ITEMTYPE_PANTS:
		return 3;
	case TMEITEMTYPE::ITEMTYPE_GLOVES:
		return 4;
	case TMEITEMTYPE::ITEMTYPE_BOOTS:
		return 5;
	case TMEITEMTYPE::ITEMTYPE_RIGHT:
		return 7;
	case TMEITEMTYPE::ITEMTYPE_LEFT:
		return 6;
	case TMEITEMTYPE::ITEMTYPE_RING:
		return 8;
	case TMEITEMTYPE::ITEMTYPE_NECKLACE:
		return 9;
	case TMEITEMTYPE::ITEMTYPE_ORB:
		return 10;
	case TMEITEMTYPE::ITEMTYPE_CABUNCLE:
		return 11;
	case TMEITEMTYPE::ITEMTYPE_GUILD:
		return 12;
	case TMEITEMTYPE::ITEMTYPE_EVENT:
		return 13;
	case TMEITEMTYPE::ITEMTYPE_MOUNT:
		return 14;
	case TMEITEMTYPE::ITEMTYPE_MANTUA:
		return 15;
	case TMEITEMTYPE::ITEMTYPE_NEWSLOT1:
		return 16;
	case TMEITEMTYPE::ITEMTYPE_NEWSLOT2:
		return 17;
	}

	return -1;
}
