#include "../internal/ui/GridInsertion.h"
#include "../internal/ui/GridItemPresentation.h"
#include "../internal/ui/HuntressMerchantQuote.h"
#include "../internal/ui/ServerSaleQuote.h"
#include "../internal/wire/MerchantPricePolicyPacket.h"
#include "../internal/wire/QuotedSalePacket.h"
#include "../internal/wire/CapsuleInfoContract.h"
#include "../internal/core/NativeSalePrice.h"
#include <array>
#include <climits>
#include <cstddef>
#include <cstdio>
#include <cstring>
#include <limits>
#include "SourceMethod.h"
#include "TestFixturePath.h"
#include <filesystem>
#include <fstream>
#include <iterator>
#include <windows.h>
#ifdef small
#undef small
#endif

namespace {
std::string ReadGridSource(const char* filename = "SGrid.cpp")
{
    return test_fixture::ReadClientSource(std::string("internal/ui/") + filename);
}
}

// The same SGrid boundary has an observable consumer: rejection must not
// alter the list, occupancy, binding, or lifetime. DirectX rendering is not simulated.
int RunGridInsertionTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL: %s\n", name); }
    };
    const auto source = ReadGridSource();
    const auto itemSource = ReadGridSource("SGridItem.cpp");
    const auto copyVisual = source_contract::Method(itemSource,
        "std::unique_ptr<SGridControlItem> WYD748_CopyGridItem(const STRUCT_ITEM& item, float x, float y)");
    check(source_contract::Before(copyVisual, "std::make_unique<STRUCT_ITEM>(item)",
            "std::make_unique<SGridControlItem>(nullptr, copy.get(), x, y)") &&
        source_contract::Before(copyVisual, "std::make_unique<SGridControlItem>", "copy.release()"),
        "a copied item stays owned during visual construction");
    const auto commerce = ReadGridSource("SGridCommerce.cpp");
    const auto trade = source_contract::Method(commerce,
        "int SGridControl::TradeItemOnTradeInv(int nCellX, int nCellY, TMFieldScene* pFScene)");
    const auto belt = source_contract::Method(commerce,
        "std::optional<int> SGridControl::SellItemOnSkillBelt(int nCellX, int nCellY, TMFieldScene* pScene)");
    check(source_contract::Before(trade, "AddItem(newItem.get(), 0, 0)", "newItem.release()") &&
        source_contract::Before(trade, "newItem.release()", "m_stTrade.Item[i]") &&
        source_contract::Before(belt, "WYD748_ReplaceGridVisual(this, replacement.get()", "replacement.release()") &&
        source_contract::Before(belt, "replacement.release()", "g_pCursor->DetachItem();"),
        "trade and the skill belt transfer ownership before publishing UI state");
    MSG_QuotedSale quote{};
    quote.Version = 1; quote.TargetID = 1100; quote.MyType = 1; quote.MyPos = 5;
    quote.ExpectedPrice = 250; quote.ExpectedItem[0] = 0x90; quote.ExpectedItem[1] = 1;
    quote.ExpectedItem[2] = 61; quote.ExpectedItem[3] = 3;
    const unsigned char expectedQuote[] = {1, 0, 0x4C, 4, 1, 0, 5, 0, 250, 0, 0, 0, 0x90, 1, 61, 3, 0, 0, 0, 0};
    check(!memcmp(reinterpret_cast<const unsigned char*>(&quote) + 12, expectedQuote, sizeof expectedQuote),
        "quoted sale v1 payload matches the Go decoder byte for byte");
    check(ReadGridSource("SGridCommerce.cpp").find("WYD748_BuildQuotedSale(") != std::string::npos &&
        ReadGridSource("../app/scenes/TMFieldScene.cpp").find("WYD748_BuildQuotedSale(") != std::string::npos,
        "Ctrl-sale and confirmation use the versioned expected-item and price contract");
    struct SaleCase { int item, price, cls; unsigned int learned; int trade, tax; int expected; };
    const SaleCase sales[] = {
        {419, 20004, 0, 0, 0, 0, 5001},
        {419, 40004, 0, 0, 0, 0, 10001},
        {412, 1000000, 0, 0, 0, 0, 250000},
        {419, 1000000, 0, 0, 0, 0, 250000},
        {412, 1000000, 3, 1u << 9, 255, 10, 283500},
        {419, 1000000, 3, 1u << 9, 255, 10, 283500},
        {693, 10000, 3, 1u << 9, 255, 10, 2250},
        {419, 4000, 3, 1u << 9, 255, 5, 950},
        {419, 4004, 3, 1u << 9, 0, 0, 1061},
        {419, 16777223, 0, 0, 0, 10, 3774875},
        {419, INT_MAX, 3, 1u << 9, 255, 100, 0},
        {400, 2000, 0, 0, 0, 0, 0},        // potion
        {3173, 250000, 3, 1u << 9, 255, 0, 0}, // scroll
        {2390, 10000, 0, 0, 0, 0, 2500},
        {2420, 3000, 0, 0, 0, 0, 150},     // five units for one price
        {3368, 12500, 0, 0, 0, 7, 146},    // twenty units
        {3445, 500000, 3, 1u << 9, 255, 0, 15750},
    };
    for (const auto& sale : sales)
        check(server_sale_quote::Calculate(sale.item, sale.price, sale.cls, sale.learned,
            sale.trade, sale.tax) == sale.expected,
            "sale display matches Go quarter price, passive, tax and special-item policy");
    struct StackCase { short sIndex; int unit; unsigned char amount; long long total; };
    for (const auto& stack : {StackCase{419, 120000, 10, 1200000}, StackCase{2390, 2500, 120, 300000},
        StackCase{2420, 150, 5, 750}, StackCase{400, 0, 120, 0}, StackCase{4131, 0, 10, 0},
        StackCase{4011, 250000000, 16, 4000000000}, StackCase{4011, 250000000, 17, -1}})
    {
        struct { short sIndex; struct { unsigned char cEffect, cValue; } stEffect[3]; }
            item{stack.sIndex, {{61, stack.amount}, {0, 0}, {0, 0}}};
        check(server_sale_quote::StackTotal(item, stack.unit) == stack.total,
            "a stack sells for its unit price multiplied by its amount");
    }
    check(ReadGridSource("SGridTooltip.cpp").find("WYD748_MerchantSalePrice(") != std::string::npos &&
        source.find("server_sale_quote::Calculate(") != std::string::npos,
        "merchant tooltip uses server policy instead of the historical native quote");
    check(source_contract::Before(source, "bound.Policy == merchant_price_policy::PolicyHellGateDionys",
        "server_sale_quote::Calculate(") && source.find("if (total < 0) return false;") != std::string::npos,
        "craft-only merchant policies cannot display or send a sale quote");
    check(itemSource.find("m_GCObj.n3DObjIndex = grid_item_presentation::IconMesh(") != std::string::npos,
        "production grid constructor applies the cape mesh mapping before item scaling");
    {
        merchant_price_policy::Packet honor{};
        honor.Header.Size = sizeof(honor);
        honor.Header.Type = merchant_price_policy::Opcode;
        honor.Header.ID = merchant_price_policy::FieldSceneID;
        honor.ContractVersion = merchant_price_policy::Version;
        honor.MerchantID = 1500;
        honor.Policy = merchant_price_policy::PolicyHonor;
        merchant_price_policy::ClientRegistry registry;
        check(registry.Apply(&honor, sizeof(honor)) && registry.IsHonor(1500) && !registry.IsHonor(1501) &&
            !registry.IsDionys(1500), "the honor policy binds only its merchant");
        honor.Policy = 3;
        check(!registry.Apply(&honor, sizeof(honor)) && registry.IsHonor(1500),
            "an unknown merchant policy keeps the bound policy");
    }
    unsigned int prices[27]{};
    for (int slot = 0; slot < 27; ++slot) {
        prices[slot] = 100000003u + slot;
        check(merchant_quote::Total(1, slot, prices) == &prices[slot],
            "shop tooltip uses the final quoted amount");
    }
    check(!merchant_quote::Total(0, 0, prices) && !merchant_quote::Total(1, -1, prices) &&
        !merchant_quote::Total(1, 27, prices), "retired or missing quotes have no displayed total");
    for (int type = -1; type <= 30; ++type) {
        const bool expected = type == 12 || type == 14 || type == 16 ||
            type == 18 || type == 20 || type == 22;
        check(grid_item_presentation::IsNativeMixReceptacle(type) == expected,
            "native mix slots center without changing adjacent Carry or ordinary grids");
    }
    const auto centered = source_contract::Method(source,
        "bool WYD748_IsCenteredSingleCellGrid(const TMEGRIDTYPE gridType)");
    check(centered.find("grid_item_presentation::IsNativeMixReceptacle(static_cast<int>(gridType))") != std::string::npos,
        "production rendering recognizes all six native mix receptacle types");
    const auto frame = source_contract::Method(source,
        "void SGridControl::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    check(frame.find("WYD748_IsCenteredSingleCellGrid(m_eGridType)") != std::string::npos &&
        frame.find("m_pItemList[0]->FrameMoveAtCenter748(pDrawList, vecCenter, inParentLayer)") != std::string::npos,
        "mix slots use the shared centered sprite, mesh and label path");
    const auto findOver = source.substr((std::min)(source.find("SGridControl::FindOver("), source.size()));
    check(source.find("WYD748_IsCenteredSingleCellGrid(m_eGridType)") != std::string::npos &&
        source_contract::Before(findOver, "HoldsOneItem()", "if (!item)") &&
        source_contract::Before(findOver, "if (!item)", "hit(*item)"),
        "B17#06 the shared lookup skips vacant entries before the hit test");
    for (const char* method : {"SelectItem", "GetItem", "GetAtItem"}) {
        const auto lookup = source_contract::Method(source, std::string("SGridControlItem* SGridControl::") +
            method + "(int inCellIndexX, int inCellIndexY)");
        const bool direct = lookup.find("HoldsOneItem()") != std::string::npos &&
            lookup.find("m_pItemList[i] && m_pItemList[i]->PtInItem(") != std::string::npos;
        check(direct || lookup.find("FindOver(") != std::string::npos,
            "B17#06 grid lookup follows centered drawing and skips vacant entries");
    }
    check(frame.find("m_GCEnable.nWidth = cellWidth * pGridCurrent->m_nCellWidth;") != std::string::npos &&
        frame.find("m_GCEnable.nHeight = cellHeight * pGridCurrent->m_nCellHeight;") != std::string::npos &&
        frame.find("m_GCEnable.nPosY = vecPos.y;") != std::string::npos,
        "B17#04 blocked and cooldown overlays use the item cell geometry");
    check(DecodeCapsuleQuest(0) == 0 && DecodeCapsuleQuest(0x2222) == 0 &&
        DecodeCapsuleQuest(0x1) == 1 && DecodeCapsuleQuest(0x10) == 2 && DecodeCapsuleQuest(0x11) == 2 &&
        DecodeCapsuleQuest(0x100) == 3 && DecodeCapsuleQuest(0x111) == 3 &&
        DecodeCapsuleQuest(0x1000) == 4 && DecodeCapsuleQuest(0x1111) == 4,
        "B17#03 capsule tooltip decodes the highest set quest flag");
    const auto sell = source_contract::Method(ReadGridSource("SGridCommerce.cpp"),
        "std::optional<int> SGridControl::SellItemOnShop(TMFieldScene* pScene)");
    check(sell.find("m_dwMerchantID, sSellType, sSellPos, stSell") != std::string::npos &&
        source_contract::Before(sell, "if (!queued)", "g_pCursor->DetachItem();"),
        "B17#08 quick-sale keeps the attached item when the request cannot queue");
    constexpr struct {
        int item, catalogMesh, catalogTexture, iconMesh, iconTexture;
    } capes[] = {
        {290, 27, 4, 27, 4},
        {543, 27, 0, 27, 0}, {544, 27, 1, 27, 1},
        {545, 27, 2, 27, 2}, {546, 27, 3, 27, 3},
        {548, 27, 6, 27, 5}, {549, 27, 7, 27, 6}, {550, 27, 6, 27, 5},
        {572, 27, 15, 27, 13}, {573, 2880, 36, 2880, 36}, {574, 27, 17, 27, 15},
        {734, 27, 0, 27, 0}, {735, 27, 1, 27, 1}, {736, 27, 2, 27, 2},
        {737, 27, 3, 27, 3}, {738, 27, 4, 27, 4}, {1720, 27, 4, 27, 4},
        {1766, 27, 8, 27, 7}, {1767, 2880, 34, 2880, 34}, {1768, 27, 11, 27, 9},
        {1769, 27, 12, 27, 10}, {1770, 2880, 35, 2880, 35}, {1771, 27, 14, 27, 12},
        {3191, 27, 24, 27, 25}, {3192, 27, 25, 27, 26}, {3193, 27, 26, 27, 27},
        {3194, 27, 27, 27, 25}, {3195, 27, 28, 27, 26}, {3196, 27, 29, 27, 27},
        {3197, 2880, 31, 2880, 31}, {3198, 2880, 32, 2880, 32}, {3199, 2880, 33, 2880, 33},
        {4006, 27, 19, 27, 17}, {4008, 27, 21, 27, 19}, {4009, 27, 22, 27, 20},
        {4015, 2840, 23, 2830, 0},
    };
    bool overridesCapeMesh[6500]{};
    bool overridesCapeTexture[6500]{};
    for (const auto& cape : capes) {
        check(grid_item_presentation::IconMesh(cape.item, cape.catalogMesh) == cape.iconMesh &&
            grid_item_presentation::IconTexture(cape.item, cape.catalogTexture) == cape.iconTexture,
            "cape icon resolves its expected mesh and texture");
        overridesCapeMesh[cape.item] = cape.catalogMesh != cape.iconMesh;
        overridesCapeTexture[cape.item] = cape.catalogTexture != cape.iconTexture;
    }
    check(grid_item_presentation::IconMesh(4148, 2875) ==
            grid_item_presentation::IconMesh(3022, 2874) &&
        grid_item_presentation::IconTexture(4148, 0) ==
            grid_item_presentation::IconTexture(3022, 8),
        "Mysterious Stone uses both the mesh and texture of Lactolerium 100 percent");
    check(grid_item_presentation::IconMesh(5338, 2875) == 2875 &&
        grid_item_presentation::IconTexture(5338, 0) == 0,
        "Ideal Stone retains its distinct catalog icon");
    for (int index = 0; index < 6500; ++index) {
        if (!overridesCapeMesh[index] && index != 4148)
            check(grid_item_presentation::IconMesh(index, 2880) == 2880,
                "all other item icons retain their catalog mesh");
        if (!overridesCapeTexture[index] && index != 4148)
            check(grid_item_presentation::IconTexture(index, 17) == 17,
                "all other item icons retain their catalog texture");
    }
    for (const auto& [signature, call] : {
        std::pair{"int SGridControl::AddItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY)", "InsertItem(ipNewItem, inCellIndexX, inCellIndexY, false)"},
        std::pair{"int SGridControl::AddSkillItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY)", "InsertItem(ipNewItem, inCellIndexX, inCellIndexY, true)"}})
        check(source_contract::Method(source, signature).find(call) != std::string::npos, "both insertions share one path");
    const auto insertion = source_contract::Method(source,
        "int SGridControl::InsertItem(SGridControlItem* ipNewItem, int inCellIndexX, int inCellIndexY, bool skillSize)");
    check(insertion.find("WYD748_ApplyGridMeshScale(ipNewItem);") != std::string::npos &&
        insertion.find("GRID_EQUIP") == std::string::npos && insertion.find("isEquipmentGrid") == std::string::npos,
        "production insertion fits all item grids, including equipment");
    const char* emptyCaptions[] = {nullptr, "", " \t\r\n"};
    for (int rows : {1, 2, 3}) {
        const float target = rows * 0.3f;
        check(grid_item_presentation::MeshScale(target * 2.0f, rows) == 0.5f,
            "tall equipment and inventory meshes use the same native fit");
        check(grid_item_presentation::MeshScale(target, rows) == 1.0f &&
            grid_item_presentation::MeshScale(target * 0.5f, rows) == 1.0f,
            "small meshes are never enlarged");
    }
    for (float invalid : {0.0f, -1.0f, std::numeric_limits<float>::infinity(),
        std::numeric_limits<float>::quiet_NaN()})
        check(grid_item_presentation::MeshScale(invalid, 1) == 1.0f,
            "invalid mesh bounds retain safe scale");
    check(grid_item_presentation::MeshScale(1.0f, 0) == 1.0f,
        "invalid footprint retains safe scale");
    check(grid_item_presentation::WeaponMeshScale(1.2f, 72.0f, 1.0f) >
        grid_item_presentation::MeshScale(1.2f, 1), "equipped weapons fill the hand receptacle");
    check(grid_item_presentation::WeaponMeshScale(1.2f, 144.0f, 2.0f) ==
        grid_item_presentation::WeaponMeshScale(1.2f, 72.0f, 1.0f),
        "weapon fit is invariant under UI scaling");
    check(grid_item_presentation::WeaponMeshScale(0.1f, 72.0f, 1.0f) == 1.0f &&
        grid_item_presentation::WeaponMeshScale(1.2f, 72.0f, 0.0f) == 1.0f,
        "weapon fit retains authored scale and rejects invalid UI scale");
    // Mesh 33 (Divine Fury) occupies one active Carry cell. Both hand
    // receptacles in FieldScene2.bin are 95 logical pixels tall.
    const float divineFuryMaxZ = 1.672282f;
    const float divineFuryHandScale = grid_item_presentation::WeaponMeshScale(divineFuryMaxZ, 95.0f, 1.0f);
    check(divineFuryHandScale > 0.70f && divineFuryHandScale < 0.72f &&
        divineFuryHandScale > 3.9f * grid_item_presentation::MeshScale(divineFuryMaxZ, 1),
        "Divine Fury hand preview is larger than its one-cell fit and bounded by authored scale");
    const auto meshScale = source_contract::Method(source,
        "static float WYD748_GetGridMeshScale(const SGridControlItem* item, const SGridControl* grid)");
    check(meshScale.find("ITEMTYPE_LEFT") != std::string::npos &&
        meshScale.find("ITEMTYPE_RIGHT") != std::string::npos &&
        meshScale.find("grid_item_presentation::WeaponMeshScale") != std::string::npos &&
        meshScale.find("grid_item_presentation::MeshScale") != std::string::npos,
        "production hand grids use receptacle fit and other grids retain cell fit");
    const auto cursorScale = source_contract::Method(source,
        "float WYD748_GetCursorMeshScale(const SGridControlItem* item)");
    check(cursorScale.find("BASE_GetItemAbility(item->m_pItem, EF_POS)") != std::string::npos &&
        cursorScale.find("scene->m_pGridLeft") != std::string::npos &&
        cursorScale.find("scene->m_pGridRight") != std::string::npos &&
        cursorScale.find("handGrid ? WYD748_GetGridMeshScale(item, handGrid) : 1.0f") != std::string::npos &&
        cursorScale.find("m_pGridControl") == std::string::npos,
        "cursor resolves hand fit from the item's equipment position and uses authored scale otherwise");
    const auto cursorSource = ReadGridSource("controls/SCursor.cpp");
    const auto attach = source_contract::Method(cursorSource, "int SCursor::AttachItem(SGridControlItem* pItem)");
    const auto draw = source_contract::Method(cursorSource,
        "void SCursor::FrameMove2(stGeomList* pDrawList, TMVector2 ivParenPos, int inParentLayer, int nFlag)");
    const auto copy = draw.find("m_GeomItem = *m_pAttachedItem->GetGeomControl();");
    const auto meshBranch = draw.find("m_GeomItem.eRenderType == RENDERCTRLTYPE::RENDER_3DOBJ");
    const auto applyScale = draw.find("m_GeomItem.fScale = m_fAttachedMeshScale;");
    check(attach.find("m_fAttachedMeshScale = WYD748_GetCursorMeshScale(pItem);") != std::string::npos &&
        source_contract::InOrder(copy, meshBranch) && source_contract::InOrder(meshBranch, applyScale),
        "cursor applies the pickup scale to its mesh copy while the source geometry keeps its slot fit");
    for (const char* caption : emptyCaptions)
        check(std::strcmp(grid_item_presentation::SplitCaption(caption),
            "Enter the quantity to split.") == 0, "missing split resource has an English caption");
    const char custom[] = "Choose an amount.";
    check(grid_item_presentation::SplitCaption(custom) == custom, "nonempty resource remains authoritative");
    struct Label { char strString[8]; int nPosX, nPosY, nLayer; };
    for (const char* text : {"", " 1", "99", "255", "+12"}) {
        Label label{};
        std::memcpy(label.strString, text, std::strlen(text) + 1);
        int queued = 0;
        grid_item_presentation::QueueLabel(label, 123.5f, 48.9f, 7,
            [&](Label* node, int layer) {
                ++queued;
                check(node == &label && layer == 7 && node->nPosX == 123 &&
                    node->nPosY == 48 && node->nLayer == 7, "text node is centred and queued in the parent layer");
            });
        check(queued == (text[0] ? 1 : 0), "nonempty amounts and refinements queue exactly one text node");
    }

    // The displayed price keeps the native bands. The server decides the payment.
    const int quoteCases[][2] = {
        {0, 0}, {3, 0}, {4, 1}, {19999, 4999}, {20000, 5000},
        {20003, 5000}, {20004, 3334}, {39999, 6666}, {40000, 6666},
        {40003, 6666}, {40004, 5000}, {40007, 5000}, {40008, 5001},
        {16777223, 2097152}, {INT_MAX, 268435455}
    };
    for (const auto& fixture : quoteCases) {
        check(native_sale_price::Calculate(fixture[0]) == fixture[1],
            "legacy response preserves native price bands and full signed catalog precision");
    }
    // Signed storage is not a reason to introduce a new negative-price policy.
    // These checks cover arithmetic only, not approval of negative sale credits.
    check(native_sale_price::Calculate(-3) == 0 &&
        native_sale_price::Calculate(-4) == -1 &&
        native_sale_price::Calculate(INT_MIN) == INT_MIN / 4,
        "shared price arithmetic preserves signed truncation without overflow or clamping");
    struct Item { int owner = -1; };
    Item* list[128]{};
    std::array<Item, 129> items{};
    int count = 0, calls = 0, occupied = 0;
    auto append = [&](Item* item) {
        return grid_insertion::Execute(list, count, item, [&] {
            ++calls;
            item->owner = count;
            list[count++] = item;
            ++occupied;
            return 1;
        });
    };
    check(append(nullptr) == 0 && calls == 0, "null item does not invoke the callback");
    for (int i = 0; i < 128; ++i)
        check(append(&items[i]) == 1 && list[i] == &items[i] && items[i].owner == i,
            "each valid slot receives ownership once");
    check(append(&items[128]) == 0 && count == 128 && calls == 128 &&
        occupied == 128 && items[128].owner == -1,
        "full list preserves occupancy, count, and caller ownership");
    for (int i = 0; i < 128; ++i)
        check(list[i] == &items[i], "rejection preserves every slot");
    for (int bad : {INT_MIN, -1, 129, INT_MAX}) {
        count = bad;
        check(append(&items[128]) == 0 && count == bad && calls == 128,
            "invalid count does not mutate state");
    }
    Item* small[2]{};
    check(grid_insertion::CanAppend(small, 1, &items[0]) &&
        !grid_insertion::CanAppend(small, 2, &items[0]),
        "capacity comes from the array type, not a fixed 128");
    int retries = 0;
    check(grid_insertion::Execute(small, 0, &items[0], [&] {
        ++retries; return 0;
    }) == 0 && retries == 1, "consumer failure propagates without retry");
    // Exercise the actual SGrid query across all positions and footprints
    // in a 9x7 grid against an independent cell enumeration.
    std::array<int, 63> cells{};
    cells[0] = 1;
    cells[31] = 1;
    cells[62] = 1;
    cells[10] = 2; // Legacy behavior blocks exactly 1, not every nonzero value.
    const auto original = cells;
    for (int y = -1; y <= 7; ++y)
        for (int x = -1; x <= 9; ++x)
            for (int height = 0; height <= 8; ++height)
                for (int width = 0; width <= 10; ++width) {
                    bool expected = x >= 0 && y >= 0 && width > 0 && height > 0 &&
                        x + width <= 9 && y + height <= 7;
                    if (expected)
                        for (int slot = 0; slot < 63; ++slot)
                            if (slot % 9 >= x && slot % 9 < x + width &&
                                slot / 9 >= y && slot / 9 < y + height && cells[slot] == 1)
                                expected = false;
                    check(grid_occupancy::CanPlace(cells.data(), 9, 7, x, y, width, height) == expected,
                        "query preserves occupancy and bounds for all small rectangles");
                }
    for (int bad : {INT_MIN, -1, 0, INT_MAX}) {
        check(!grid_occupancy::CanPlace(cells.data(), 9, 7, 0, 0, bad, 1), "invalid width rejected");
        check(!grid_occupancy::CanPlace(cells.data(), 9, 7, 0, 0, 1, bad), "invalid height rejected");
    }
    for (int bad : {INT_MIN, -1, INT_MAX}) {
        check(!grid_occupancy::CanPlace(cells.data(), 9, 7, bad, 0, 1, 1), "invalid x rejected");
        check(!grid_occupancy::CanPlace(cells.data(), 9, 7, 0, bad, 1, 1), "invalid y rejected");
    }
    check(!grid_occupancy::CanPlace(nullptr, 9, 7, 0, 0, 1, 1), "null occupancy rejected");
    check(!grid_occupancy::CanPlace(cells.data(), INT_MAX, 2, 0, 0, 1, 1), "invalid dimension product rejected");
    check(!grid_occupancy::CanPlace(cells.data(), 9, -1, 0, 0, 1, 1), "negative grid dimension rejected");
    check(!grid_occupancy::CanPlace(cells.data(), 0, 7, 0, 0, 1, 1), "empty grid rejected");
    check(cells == original, "query does not modify occupancy");
    // Sentinel-guarded buffer: cover equipment clipping, writes to occupied
    // cells, and symmetric removal without relying on the renderer.
    for (int y = 0; y < 7; ++y)
        for (int x = 0; x < 9; ++x)
            for (int height = 1; height <= 9; ++height)
                for (int width = 1; width <= 11; ++width) {
                    std::array<int, 65> buffer;
                    buffer.fill(77);
                    auto expected = buffer;
                    for (int slot = 0; slot < 63; ++slot)
                        if (slot % 9 >= x && slot % 9 < x + width &&
                            slot / 9 >= y && slot / 9 < y + height)
                            expected[slot + 1] = 1;
                    check(grid_occupancy::FillClipped(buffer.data() + 1, 9, 7, x, y, width, height, 1) &&
                        buffer == expected, "clipped write preserves sentinels and outside cells");
                    for (auto& cell : expected)
                        if (cell == 1) cell = 0;
                    check(grid_occupancy::FillClipped(buffer.data() + 1, 9, 7, x, y, width, height, 0) &&
                        buffer == expected, "removal clears exactly the inserted region");
                }
    const int invalidRects[][4] = {
        {-1, 0, 1, 1}, {0, -1, 1, 1}, {9, 0, 1, 1}, {0, 7, 1, 1},
        {INT_MIN, 0, 1, 1}, {INT_MAX, 0, 1, 1}, {0, INT_MIN, 1, 1},
        {0, INT_MAX, 1, 1}, {0, 0, 0, 1}, {0, 0, 1, 0},
        {0, 0, -1, 1}, {0, 0, 1, INT_MIN}, {1, 0, INT_MAX, 1}, {0, 1, 1, INT_MAX}
    };
    for (const auto& rect : invalidRects) {
        Item item;
        int localCount = 0;
        const auto before = cells;
        const int result = grid_insertion::Execute(small, localCount, &item, [&] {
            if (!grid_occupancy::FillClipped(cells.data(), 9, 7,
                rect[0], rect[1], rect[2], rect[3], 1)) return 0;
            item.owner = 0;
            ++localCount;
            return 1;
        });
        check(result == 0 && item.owner == -1 && localCount == 0 && cells == before,
            "invalid rectangle preserves memory, count, and ownership");
    }
    check(!grid_occupancy::FillClipped(nullptr, 9, 7, 0, 0, 1, 1, 1), "null write rejected");
    check(!grid_occupancy::FillClipped(cells.data(), INT_MAX, 2, 0, 0, 1, 1, 1), "invalid write dimension product");
    check(grid_occupancy::FillClipped(cells.data(), 9, 7, 0, 0, INT_MAX, INT_MAX, 1),
        "huge representable footprint is clipped without item-sized iteration");
    return failures;
}
