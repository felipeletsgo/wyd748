#include "../internal/ui/UIBinary.h"
#include "../internal/core/ServerListAsset.h"
#include "../internal/core/ServerStatus.h"
#include "../internal/platform/windows/ChannelStatusRequest.h"
#include "../internal/core/Structures.h"
#include "../internal/game/entities/AppearanceRefinementRefresh.h"
#include "../internal/game/entities/HumanAnglePolicy.h"
#include "../internal/game/entities/MonsterVisualScale.h"
#include "../internal/game/entities/BaseCostumeLook.h"
#include "../internal/core/WYD748Assets.h"
#include "../internal/render/world/objects/ObjectFileRecordLayout.h"
#include "../internal/ui/SellConfirmationText.h"
#include "../internal/wire/AttackFrameContract.h"
#include "../internal/wire/ReceivedPacketDispatch.h"
#include "../internal/wire/LegacySalePacket.h"
#include "../internal/wire/SendItemContract.h"
#include "../internal/game/entities/AirMoveMotion.h"
#include "../internal/game/entities/SkinMotionPolicy.h"
#include "../internal/application/FieldInteractionPolicy.h"
#include "SourceMethod.h"

#include <cstdio>
#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstddef>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <initializer_list>
#include <iterator>
#include <limits>
#include <string>
#include <vector>
#include <windows.h>

namespace {
// Native human +0x1f2..+0x201 is eight refinement bytes followed by eight
// grade bytes. This guards SANC_INFO, not the enclosing TMHuman class ABI.
static_assert(sizeof(SANC_INFO) == 16, "native refinement snapshot is 16 bytes");
static_assert(offsetof(SANC_INFO, Sanc0) == 0);
static_assert(offsetof(SANC_INFO, Sanc1) == 1);
static_assert(offsetof(SANC_INFO, Sanc2) == 2);
static_assert(offsetof(SANC_INFO, Sanc3) == 3);
static_assert(offsetof(SANC_INFO, Sanc4) == 4);
static_assert(offsetof(SANC_INFO, Sanc5) == 5);
static_assert(offsetof(SANC_INFO, Sanc6) == 6);
static_assert(offsetof(SANC_INFO, Sanc7) == 7);
static_assert(offsetof(SANC_INFO, Legend0) == 8);
static_assert(offsetof(SANC_INFO, Legend1) == 9);
static_assert(offsetof(SANC_INFO, Legend2) == 10);
static_assert(offsetof(SANC_INFO, Legend3) == 11);
static_assert(offsetof(SANC_INFO, Legend4) == 12);
static_assert(offsetof(SANC_INFO, Legend5) == 13);
static_assert(offsetof(SANC_INFO, Legend6) == 14);
static_assert(offsetof(SANC_INFO, Legend7) == 15);

// Native human +0x1d2..+0x1f1 is eight mesh/skin word pairs. This guards
// the isolated look representation, not the enclosing TMHuman class ABI.
static_assert(sizeof(HUMAN_LOOKINFO) == 32);
static_assert(offsetof(HUMAN_LOOKINFO, FaceMesh) == 0);
static_assert(offsetof(HUMAN_LOOKINFO, FaceSkin) == 2);
static_assert(offsetof(HUMAN_LOOKINFO, HelmMesh) == 4);
static_assert(offsetof(HUMAN_LOOKINFO, HelmSkin) == 6);
static_assert(offsetof(HUMAN_LOOKINFO, CoatMesh) == 8);
static_assert(offsetof(HUMAN_LOOKINFO, CoatSkin) == 10);
static_assert(offsetof(HUMAN_LOOKINFO, PantsMesh) == 12);
static_assert(offsetof(HUMAN_LOOKINFO, PantsSkin) == 14);
static_assert(offsetof(HUMAN_LOOKINFO, GlovesMesh) == 16);
static_assert(offsetof(HUMAN_LOOKINFO, GlovesSkin) == 18);
static_assert(offsetof(HUMAN_LOOKINFO, BootsMesh) == 20);
static_assert(offsetof(HUMAN_LOOKINFO, BootsSkin) == 22);
static_assert(offsetof(HUMAN_LOOKINFO, RightMesh) == 24);
static_assert(offsetof(HUMAN_LOOKINFO, RightSkin) == 26);
static_assert(offsetof(HUMAN_LOOKINFO, LeftMesh) == 28);
static_assert(offsetof(HUMAN_LOOKINFO, LeftSkin) == 30);

struct AppearanceRefreshMob {
    struct Item { short sIndex; } Equip[1]{};
    SANC_INFO refinement{};
};

struct AppearanceRefreshHuman {
    SANC_INFO m_stSancInfo{};
    SANC_INFO m_stOldSancInfo{};
    int rebuilds{};

    void SetPacketMOBItem(AppearanceRefreshMob* mob)
    {
        ++rebuilds;
        m_stSancInfo = mob->refinement;
        m_stOldSancInfo = m_stSancInfo;
    }
};

std::filesystem::path FindSource(const char* relativePath)
{
    wchar_t executable[MAX_PATH]{};
    const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (length == 0 || length == MAX_PATH)
        return {};

    auto current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 8 && !current.empty(); ++depth) {
        const auto candidate = current / relativePath;
        if (std::filesystem::is_regular_file(candidate))
            return candidate;
        current = current.parent_path();
    }
    return {};
}

std::string NormalizeLineEndings(std::string source)
{
    source.erase(std::remove(source.begin(), source.end(), '\r'), source.end());
    return source;
}

std::string LoadSource(const char* relativePath)
{
    const auto path = FindSource(relativePath);
    if (path.empty())
        return {};

    std::ifstream input(path, std::ios::binary);
    // Git checkouts on Windows may use CRLF even when the committed source is
    // LF. Keep these source-contract checks independent of checkout policy.
    return NormalizeLineEndings({std::istreambuf_iterator<char>(input),
        std::istreambuf_iterator<char>()});
}

// Concatenates the translation units of a split owner in a fixed order. Each
// checked range stays inside one function, so the order never implies flow.
std::string LoadUnits(const char* directory, std::initializer_list<const char*> units)
{
    std::string source;
    for (const auto unit : units)
        source += LoadSource((std::string(directory) + unit + ".cpp").c_str());
    return source;
}

// Basedef.cpp owns the global tables and loaders; BASE_* queries live in domain units.
std::string LoadBasedefSources()
{
    return LoadUnits("SOURCE/CLIENT/TMProject748/internal/core/", {"Basedef", "BasedefItems",
        "BasedefAppearance", "BasedefCombat", "BasedefWorld", "BasedefText", "BasedefSystem"});
}
}

// The full scene depends on DirectX and Win32 UI state. These checks read
// production source text (code-shape evidence, not gameplay) across many
// subsystems. They started with the native 7.48 FD_CLOSE lifecycle: the base
// scene must receive the null payload before the derived scene returns.
int RunSceneDisconnectContractTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) {
            ++failures;
            std::fprintf(stderr, "FAIL scene disconnect: %s\n", name);
        }
    };
    const std::string extractorFixture =
        "// void X::F(int n) { }\nvoid X::F(int n);\n"
        "void X::F(int n) { if (n) { const char* s = \"}\\\"{\"; } /* } */ "
        "const char* r = R\"tag({ })tag\"; char c = '}'; }\n"
        "void X::F(float n) { }\n";
    const auto extracted = source_contract::Method(extractorFixture, "void X::F(int n)");
    check(!extracted.empty() && extracted.back() == '}' &&
        extracted.find("char c = '}'") != std::string::npos &&
        extracted.find("void X::F(float") == std::string::npos,
        "method extractor handles nested braces, comments and escaped/raw literals");
    check(source_contract::Method(extractorFixture, "void X::F(float n)") ==
        "void X::F(float n) { }", "method extractor distinguishes overload signatures");
    check(source_contract::Method(extractorFixture, "void X::Missing()").empty() &&
        source_contract::Method(extractorFixture, "").empty(),
        "method extractor rejects missing and empty signatures");
    check(source_contract::Method(extractorFixture + "void X::F(int n) {}\n",
        "void X::F(int n)").empty(), "method extractor rejects duplicate definitions");
    check(source_contract::Method("void X::F(int n) { if (n) { }", "void X::F(int n)").empty(),
        "method extractor rejects incomplete bodies");
    for (const auto& malformed : {"void X::F(int n) { /* incomplete",
                                  "void X::F(int n) { \"incomplete",
                                  "void X::F(int n) { R\"tag(incomplete"})
        check(source_contract::Method(malformed, "void X::F(int n)").empty(),
            "method extractor rejects unterminated comments and literals");
    check(NormalizeLineEndings("case 12:\r\n\t\t\t{\r\n") == "case 12:\n\t\t\t{\n",
        "source contract normalizes CRLF checkout line endings");
    // Ordering and negative helpers (A32-01, A30-03, A31-02): a deleted anchor or
    // an empty extraction must fail instead of comparing with npos.
    const std::string resetDeleted = "SendPacket(&msg, sizeof(msg));";
    check(resetDeleted.find("SendPacket(") < resetDeleted.find("m_pSellItem = nullptr;") &&
        !source_contract::Before(resetDeleted, "SendPacket(", "m_pSellItem = nullptr;"),
        "a raw ordering check passes a deleted anchor; the ordering helper rejects it");
    check(source_contract::InOrder(1, 2) && !source_contract::InOrder(2, 1) &&
        !source_contract::InOrder(1, std::string::npos) && !source_contract::InOrder(std::string::npos, 2) &&
        !source_contract::InOrder(std::string::npos, std::string::npos),
        "ordering helper requires both positions and their order");
    check(source_contract::Before("a(); b();", "a();", "b();") &&
        !source_contract::Before("b(); a();", "a();", "b();") &&
        !source_contract::Before("", "a();", "b();"),
        "text ordering helper requires a non-empty text with both anchors in order");
    check(source_contract::Lacks("a();", "b();") && !source_contract::Lacks("b();", "b();") &&
        !source_contract::Lacks("", "b();"),
        "negative helper fails on an empty extraction");
    check(source_contract::From("a(); b();", "b();") == "b();" &&
        source_contract::From("a();", "b();").empty(),
        "anchor slice returns empty for a missing anchor instead of throwing");
    const auto appRun = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp"), "DWORD NewApp::Run()");
    const auto failedMeshInit = source_contract::Method(appRun, "if (!m_pRenderDevice->InitMeshManager())");
    const auto startup = source_contract::Method(appRun, "if (m_pRenderDevice->m_pMeshManager == nullptr)");
    const char* selectServer = "SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTSERVER_STATE);";
    check(source_contract::Before(failedMeshInit, "SendMessageW(m_hWnd, WM_CLOSE, 0, 0);", "continue;") &&
        source_contract::Lacks(failedMeshInit, selectServer) &&
        source_contract::Before(startup, "continue;", selectServer),
        "B01#01 mesh initialization failure closes the window and skips server selection");
    check(skin_motion::Remap(31, ECHAR_MOTION::ECMOTION_ATTACK01) == ECHAR_MOTION::ECMOTION_ATTACK04,
        "skin 31 remaps its first attack by value");
    check(skin_motion::Remap(31, ECHAR_MOTION::ECMOTION_ATTACK02) == ECHAR_MOTION::ECMOTION_ATTACK05,
        "skin 31 remaps its second attack by value");
    check(skin_motion::Remap(31, ECHAR_MOTION::ECMOTION_ATTACK03) == ECHAR_MOTION::ECMOTION_ATTACK06,
        "skin 31 remaps its third attack by value");
    for (int value = -1; value <= 27; ++value) {
        const auto motion = static_cast<ECHAR_MOTION>(value);
        for (int skin : {0, 30, 32, 64})
            check(skin_motion::Remap(skin, motion) == motion,
                "other skins preserve every existing motion");
        if (value < 4 || value > 6)
            check(skin_motion::Remap(31, motion) == motion,
                "skin 31 preserves non-remapped attacks, travel, death, and emotes");
    }
    for (int total : {-1, 0, 1, 2, 10, 255, 256, INT_MAX}) {
        for (long long amount : {(std::numeric_limits<long long>::min)(), -1LL, 0LL,
            1LL, 2LL, 9LL, 10LL, 254LL, 255LL, 256LL,
            (std::numeric_limits<long long>::max)()}) {
            check(field_interaction::IsValidStackSplitQuantity(amount, total) ==
                (total >= 2 && total <= 255 && amount >= 1 && amount <= total - 1LL),
                "split quantity leaves two positive byte-sized stacks");
        }
    }
    int first = 1, last = 2, foreign = 3;
    int* ownedItems[] = {&first, nullptr, &last};
    for (int count : {-1, 0, 1, 2, 3, 4, INT_MAX}) {
        for (int* selected : {static_cast<int*>(nullptr), &first, &last, &foreign}) {
            int* expected = count >= 1 && count <= 3 && selected == &first ? &first :
                count == 3 && selected == &last ? &last : nullptr;
            check(field_interaction::FindOwnedItem(ownedItems, count, selected) == expected,
                "split selection requires membership in the active grid prefix");
        }
    }
    for (long long price : {(std::numeric_limits<long long>::min)(), -1LL, 0LL,
        1LL, 2147483648LL, 3999999999LL, 4000000000LL, 4000000001LL, 4294967295LL,
        (std::numeric_limits<long long>::max)()}) {
        check(field_interaction::IsValidAutoTradePrice(price) ==
            (price >= 1 && price <= 4000000000LL),
            "auto-trade price requires positive gold and accepts the server limit");
    }
    struct ListingItem { short sIndex; };
    for (unsigned int occupied = 0; occupied < (1u << 12); ++occupied) {
        ListingItem items[12]{};
        for (unsigned int slot = 0; slot < 12; ++slot)
            items[slot].sIndex = (occupied & (1u << slot)) ? 4011 : 0;
        check(field_interaction::HasAutoTradeOffers(items) == (occupied != 0),
            "shop publication accepts every nonempty twelve-slot occupancy pattern");
    }
    ListingItem invalidOffers[12]{};
    for (auto& item : invalidOffers) item.sIndex = -1;
    check(!field_interaction::HasAutoTradeOffers(invalidOffers),
        "negative item sentinels do not make a shop publishable");
    struct SoldItem { short sIndex; unsigned char effects[6]; };
    for (int sold : {-1, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, INT_MAX}) {
        SoldItem items[12]{};
        unsigned char positions[12]{};
        int prices[12]{};
        for (int slot = 0; slot < 12; ++slot) {
            items[slot] = {static_cast<short>(4000 + slot), {1, 2, 3, 4, 5, 6}};
            positions[slot] = static_cast<unsigned char>(20 + slot);
            prices[slot] = 1000 + slot;
        }
        const bool valid = sold >= 0 && sold < 12;
        for (int repeat = 0; repeat < 2; ++repeat) {
            check(field_interaction::ClearAutoTradeOffer(items, positions, prices, sold) == valid,
                "sold-slot delta rejects invalid slots and accepts repeated valid notifications");
            for (int slot = 0; slot < 12; ++slot) {
                const SoldItem expected = slot == sold ? SoldItem{} :
                    SoldItem{static_cast<short>(4000 + slot), {1, 2, 3, 4, 5, 6}};
                check(memcmp(&items[slot], &expected, sizeof(expected)) == 0 &&
                    positions[slot] == (slot == sold ? 255 : 20 + slot) &&
                    prices[slot] == (slot == sold ? 0 : 1000 + slot),
                    "sold-slot delta clears item effects, carry mapping and price without changing other offers");
            }
        }
    }
    for (unsigned int control = 0; control <= 665; ++control) {
        const int expected = control >= 653 && control < 665u
            ? static_cast<int>(control - 653) : -1;
        check(field_interaction::AutoTradeSlotIndex(control) == expected,
            "auto-trade control maps only to one of the twelve native listing slots");
    }
    check(field_interaction::AutoTradeSlotIndex(UINT_MAX) == -1,
        "auto-trade control rejects unsigned overflow boundary");
    for (int sold = 0; sold < 12; ++sold) {
        for (int selected = 0; selected < 12; ++selected) {
            check(field_interaction::ShouldCancelAutoTradePurchase(646, 653u + selected, sold) == (sold == selected),
                "sold listing invalidates only its own purchase confirmation");
        }
    }
    check(field_interaction::ShouldCancelAutoTradePurchase(646, 0, -1) &&
        field_interaction::ShouldCancelAutoTradePurchase(646, UINT_MAX, -1),
        "snapshot replacement and close invalidate even malformed purchase selections");
    check(!field_interaction::ShouldCancelAutoTradePurchase(601, 653, -1) &&
        !field_interaction::ShouldCancelAutoTradePurchase(646, 652, 0) &&
        !field_interaction::ShouldCancelAutoTradePurchase(646, UINT_MAX, 0) &&
        !field_interaction::ShouldCancelAutoTradePurchase(646, 664, 12) &&
        !field_interaction::ShouldCancelAutoTradePurchase(646, 653, -2),
        "purchase invalidation preserves other dialogs and rejects invalid sold slots");
    // Exercise the actual receive gate, not a source-text proxy. This protects
    // the native 0x37A/20 envelope before the inherited lengthless callback.
    MSG_Sell sale{};
    sale.Header.Type = MSG_Sell_Opcode;
    sale.Header.Size = sizeof(sale);
    sale.TargetID = 17;
    sale.MyType = 1;
    sale.MyPos = 4;
    const unsigned char nativeSaleFrame[20] = {
        0x14, 0x00, 0x00, 0x00, 0x7A, 0x03, 0x00, 0x00,
        0x00, 0x00, 0x00, 0x00, 0x11, 0x00, 0x01, 0x00,
        0x04, 0x00, 0x00, 0x00
    };
    check(std::memcmp(&sale, nativeSaleFrame, sizeof(nativeSaleFrame)) == 0,
        "legacy sale representation matches the fixed little-endian 20-byte fixture");
    char saleBytes[sizeof(sale) + 4]{};
    std::memcpy(saleBytes + 1, nativeSaleFrame, sizeof(nativeSaleFrame));
    const auto saleBefore = std::string(saleBytes, sizeof(saleBytes));
    int saleDeliveries = 0;
    const auto receiveSale = [&](const PacketView& frame) {
        ++saleDeliveries;
        check(frame.data == saleBytes + 1 && frame.size == sizeof(sale),
            "legacy sale borrows the original unaligned frame exactly once");
    };
    for (std::size_t size = 0; size < sizeof(sale); ++size) {
        check(!received_packet::Dispatch({MSG_Sell_Opcode, saleBytes + 1, size}, receiveSale),
            "legacy sale rejects every truncated representation before callback");
    }
    check(saleDeliveries == 0, "truncated legacy sale never reaches its handler");
    check(!received_packet::Dispatch({MSG_Sell_Opcode, nullptr, sizeof(sale)}, receiveSale),
        "legacy sale rejects null storage");
    check(received_packet::Dispatch({MSG_Sell_Opcode, saleBytes + 1, sizeof(sale)}, receiveSale) &&
        saleDeliveries == 1, "complete legacy sale is delivered once");
    check(std::string(saleBytes, sizeof(saleBytes)) == saleBefore,
        "legacy sale gate never modifies borrowed bytes");
    check(!received_packet::CanDispatch({0xFFFF, saleBytes + 1, sizeof(sale)}),
        "legacy sale embedded opcode cannot bypass the guard through metadata");
    sale.Header.Type = 0xFFFF;
    std::memcpy(saleBytes + 1, &sale, sizeof(sale));
    check(!received_packet::CanDispatch({MSG_Sell_Opcode, saleBytes + 1, sizeof(sale)}),
        "legacy sale metadata cannot disguise a different embedded opcode");
    sale.Header.Type = MSG_Sell_Opcode;
    for (unsigned short declared = 0; declared <= sizeof(sale) + 1; ++declared) {
        sale.Header.Size = declared;
        std::memcpy(saleBytes + 1, &sale, sizeof(sale));
        check(received_packet::CanDispatch({MSG_Sell_Opcode, saleBytes + 1, sizeof(sale)}) ==
            (declared == sizeof(sale)), "legacy sale requires consistent declared and actual lengths");
    }
    std::vector<char> oversizedSale(65536, 0);
    for (unsigned int declared : {21u, 24u, 65535u}) {
        sale.Header.Size = static_cast<unsigned short>(declared);
        std::memcpy(oversizedSale.data() + 1, &sale, sizeof(sale));
        const auto oversizedBefore = oversizedSale;
        check(!received_packet::Dispatch(
            {MSG_Sell_Opcode, oversizedSale.data() + 1, declared},
            [&](const PacketView&) { ++saleDeliveries; }),
            "legacy sale rejects consistent oversized frames before callback");
        check(oversizedSale == oversizedBefore,
            "rejected oversized sale preserves the original borrowed storage");
    }
    check(saleDeliveries == 1,
        "oversized sale frames never reach the inherited receiver");
    check(received_packet::ExpectedSize(MSG_Sell_Opcode) == 20,
        "legacy sale receive policy uses the native exact 20-byte envelope");
    struct AirMovePosition { float x; float y; };
    AirMovePosition flightPosition{ 2200.5f, 2100.5f };
    AirMovePosition flightDelta{ 3.0f, -2.0f };
    const AirMovePosition flightOrigin{ 2100.5f, 2100.5f };
    CancelAirMoveAtOrigin(flightPosition, flightDelta, flightOrigin);
    check(flightPosition.x == flightOrigin.x && flightPosition.y == flightOrigin.y &&
        flightDelta.x == 0.0f && flightDelta.y == 0.0f,
        "death discards flight displacement and restores the captured origin");
    flightPosition = { 2400.5f, 2300.5f };
    flightDelta = { 4.0f, 5.0f };
    DiscardAirMoveDelta(flightDelta);
    check(flightPosition.x == 2400.5f && flightPosition.y == 2300.5f &&
        flightDelta.x == 0.0f && flightDelta.y == 0.0f,
        "authoritative teleport keeps its position and discards flight displacement");

    const std::string source = LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp");
    check(!source.empty(), "select-server source is available");

    const std::string header = LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.h");
    check(header.find("SPanel* m_pLoginPanel = nullptr;") != std::string::npos &&
        header.find("int m_nAdmitGroup = -1;") != std::string::npos &&
        source_contract::Lacks(header, "m_pCheckHumanList"),
        "partial select-server setup begins with empty controls and no demo actors");
    const auto loadRc = source.find("if (!LoadRC(\"UI\\\\SelServerScene2.txt\"))");
    const auto loadNames = source.find("if (!WYD748_LoadServerNameList(");
    const auto destroySelection = source_contract::Method(source, "TMSelectServerScene::~TMSelectServerScene()");
    check(source_contract::InOrder(loadRc, loadNames) &&
        source_contract::Lacks(destroySelection, "DeleteObject(") &&
        source_contract::Before(destroySelection, "IsSoundPlaying()", "Stop()"),
        "selection cleanup remains safe after resource failure and stops the active sound");
    const auto requiredControls = source.find("const int requiredControls[] = {");
    const auto initializeUI = source.find("InitializeUI();", requiredControls);
    const auto requireControl = source.find("if (!m_pControlContainer->FindControl(controlID))", requiredControls);
    check(requiredControls != std::string::npos && requireControl != std::string::npos &&
        initializeUI != std::string::npos && loadNames < requiredControls &&
        requiredControls < requireControl && requireControl < initializeUI &&
        source.find("P_SERVER_SEL, L_SELECT_SERVERG, L_SELECT_SERVER, P_LOGIN_BOX", requiredControls) != std::string::npos &&
        source.find("B_LOGIN_OK, B_QUIT, B_CREATE_ID", requiredControls) != std::string::npos &&
        source.find("E_LOGIN_ID, E_LOGIN_PASSWORD", requiredControls) != std::string::npos,
        "incomplete Scene2 controls are rejected before UI construction and login");
    const auto loadTerrain = source.find("if (!ground->LoadTileMap(szMapPath))");
    const auto copyTerrainMask = source.find("memcpy(m_HeightMapData[nY], m_pGround->m_pMaskData[nY], 128);", loadTerrain);
    const auto rejectedSelectionTerrain = source_contract::InOrder(loadTerrain, copyTerrainMask)
        ? source.substr(loadTerrain, copyTerrainMask - loadTerrain) : std::string{};
    check(source_contract::Before(rejectedSelectionTerrain, "m_bCriticalError = 1;", "return 0;") &&
        source_contract::Lacks(rejectedSelectionTerrain, "LogMsgCriticalError("),
        "missing selection terrain stops before mask publication or field telemetry");

    const auto ground = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp");
    const auto record = ground.find("ReadTerrainTileMapRecord(fp, m_MapName,");
    const auto setPosition = ground.find("SetPos(bPosX, bPosY);", record);
    check(record != std::string::npos && setPosition != std::string::npos &&
        ground.substr(record, setPosition - record).find("if (!validRecord)") != std::string::npos &&
        ground.substr(record, setPosition - record).find("return 0;") != std::string::npos,
        "invalid terrain is rejected before ground position and masks are derived");
    // Attach lives in TMGroundAttach.cpp; extract it by its own boundaries.
    const auto attachBody = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundAttach.cpp"),
        "int TMGround::Attach(TMGround* pGround)");
    const auto rejectNonNeighbor = attachBody.find("if (!((deltaX == 1 || deltaX == -1) && deltaY == 0) &&");
    const auto clearLinks = attachBody.find("m_pLeftGround = 0;");
    check(rejectNonNeighbor != std::string::npos && clearLinks != std::string::npos &&
        rejectNonNeighbor < clearLinks &&
        attachBody.substr(rejectNonNeighbor, clearLinks - rejectNonNeighbor).find("return 0;") != std::string::npos &&
        attachBody.find("!((deltaY == 1 || deltaY == -1) && deltaX == 0)") != std::string::npos,
        "terrain attach rejects diagonal and distant cells without dropping existing links");
    const auto object = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp");
    const auto maskBody = source_contract::Method(object, "int TMObject::RegisterMask(TMGround* pGround, float fX, float fY)");
    check(maskBody.find("m_nMaskIndex < 0 || m_nMaskIndex >= MAX_OBJECT_MASK") != std::string::npos &&
        maskBody.find("maskX >= 0 && maskX < 128 && maskY >= 0 && maskY < 128") != std::string::npos &&
        maskBody.find("m_pMaskData[maskY][maskX]") != std::string::npos &&
        maskBody.find("m_pMaskData[y][128 * nBaseY") == std::string::npos,
        "object masks reject invalid indices and stay within the 128-by-128 terrain");
    const auto selectCharacter = LoadUnits("SOURCE/CLIENT/TMProject748/internal/app/scenes/",
        {"TMSelectCharScene", "TMSelectCharSceneInput", "TMSelectCharScenePackets"});
    const auto reloadCharacters = selectCharacter.find("void TMSelectCharScene::ReloadCharList(");
    const auto selectionReload = source_contract::From(selectCharacter, "void TMSelectCharScene::ReloadCharList(");
    const auto previewDiagnostics = source_contract::From(selectionReload, "select char slot=");
    check(source_contract::Before(previewDiagnostics, "pSelChar->Equip[i][7].sIndex",
            "pSelChar->Equip[i][costume_slot::CostumeSlot].sIndex") &&
        source_contract::Lacks(previewDiagnostics, "pSelChar->Equip[i][13].sIndex"),
        "character preview diagnostics report the costume independently of the familiar");
    const auto previewFaceOverride = selectCharacter.find(
        "pSelChar->Equip[i][0].sIndex = g_nBattleMaster;", reloadCharacters);
    const auto previewIndexGuard = selectCharacter.find(
        "itemListIndices[slot] = itemId >= 0 ? itemId % MAX_ITEMLIST : 0;", reloadCharacters);
    const auto previewFaceLookup = selectCharacter.find(
        "g_pItemList[itemListIndices[0]]", reloadCharacters);
    const auto previewCapeLookup = selectCharacter.find(
        "m_wMantuaSkin = g_pItemList[itemListIndices[15]]", reloadCharacters);
    check(reloadCharacters != std::string::npos && previewFaceOverride != std::string::npos &&
        previewIndexGuard != std::string::npos &&
        previewFaceLookup != std::string::npos && previewCapeLookup != std::string::npos &&
        previewFaceOverride < previewIndexGuard && previewIndexGuard < previewFaceLookup &&
        previewFaceLookup < previewCapeLookup &&
        selectCharacter.find("g_pItemList[pSelChar->Equip[i]", reloadCharacters) == std::string::npos,
        "character preview bounds face, equipment, and cape ItemList lookups");
    const auto sampleLoad = selectCharacter.find(
        "if (!WYD748_LoadCharacterSamples(\"UI\\\\selchar.txt\", samples, 4))");
    const auto sampleItemLookup = selectCharacter.find("g_pItemList[nFace].nIndexMesh");
    check(sampleLoad != std::string::npos && sampleItemLookup != std::string::npos &&
        sampleLoad < sampleItemLookup &&
        selectCharacter.substr(sampleLoad, sampleItemLookup - sampleLoad).find("return 0;") != std::string::npos,
        "character samples are validated before the first ItemList lookup");
    const auto characterTerrain = selectCharacter.find("if (!ground->LoadTileMap(szMapPath))");
    const auto characterMiniMap = selectCharacter.find("m_pGround->SetMiniMapData();", characterTerrain);
    check(characterTerrain != std::string::npos && characterMiniMap != std::string::npos &&
        selectCharacter.substr(characterTerrain, characterMiniMap - characterTerrain).find("return 0;") != std::string::npos,
        "character selection stops before using an invalid terrain");
    const auto fieldSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp");
    const auto frameSource = source_contract::WithHelpers(fieldSource,
        "int TMFieldScene::FrameMove(unsigned int dwServerTime)", "TMFieldScene");
    const auto delaySource = source_contract::Method(fieldSource,
        "int TMFieldScene::TimeDelay(unsigned int dwServerTime)");
    const auto controlSource = source_contract::WithHelpers(fieldSource,
        "int TMFieldScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)", "TMFieldScene");
    const auto dialogSource = source_contract::Method(fieldSource,
        "int TMFieldScene::OnMsgBoxEvent(unsigned int idwControlID, unsigned int idwEvent, unsigned int dwServerTime)");
    const auto fieldTickStart = frameSource.find("int TMFieldScene::FrameMove(unsigned int dwServerTime)");
    // FieldScene2 (7.48) is the only field lifecycle.
    const auto compactTickStart = frameSource.find("// The 7.48 FieldScene2 HUD tick.", fieldTickStart);
    const auto compactRecall = frameSource.find("recallDeadPlayer(dwServerTime);", compactTickStart);
    check(fieldTickStart != std::string::npos && compactTickStart != std::string::npos &&
        compactRecall != std::string::npos &&
        frameSource.find("recallDeadPlayer(dwServerTime);", compactRecall + 1) == std::string::npos &&
        frameSource.find("MSG_STANDARD request{};", fieldTickStart) < compactTickStart &&
        frameSource.find("m_dwLastDeadTime = 0;", fieldTickStart) < compactTickStart,
        "the field lifecycle sends one initialized recall request after prolonged death");
    const auto restoredHpGuard = frameSource.find(
        "m_pMessageBox && g_pObjectManager &&", fieldTickStart);
    const auto restoredHpCheck = frameSource.find(
        "CurrentScore.CurHP > 0", restoredHpGuard);
    const auto closeRespawnPrompt = frameSource.find(
        "m_pMessageBox->SetVisible(0);", restoredHpCheck);
    check(restoredHpGuard != std::string::npos && restoredHpCheck != std::string::npos &&
        closeRespawnPrompt != std::string::npos &&
        restoredHpGuard < restoredHpCheck && restoredHpCheck < closeRespawnPrompt &&
        source_contract::InOrder(closeRespawnPrompt, compactTickStart) &&
        frameSource.substr(restoredHpGuard, closeRespawnPrompt - restoredHpGuard).find(
            "m_pMessageBox->m_dwMessage == 11") != std::string::npos,
        "the field lifecycle closes only the respawn prompt after authoritative HP recovery");
    const auto timeDelayStart = delaySource.find("int TMFieldScene::TimeDelay(unsigned int dwServerTime)");
    const auto recallCountdownStart = delaySource.find("if (m_dwLastTown && m_pMyHuman)", timeDelayStart);
    const auto recallCountdownEnd = delaySource.find("if (m_dwLastResurrect && m_pMyHuman)", recallCountdownStart);
    const auto recallCountdown = recallCountdownStart != std::string::npos &&
        recallCountdownEnd != std::string::npos
        ? delaySource.substr(recallCountdownStart, recallCountdownEnd - recallCountdownStart)
        : std::string{};
    check(!recallCountdown.empty() &&
        recallCountdown.find("ShouldAdvanceRespawnRecallCountdown(") != std::string::npos &&
        recallCountdown.find("RespawnRecallSecondsRemaining(") != std::string::npos &&
        recallCountdown.find("m_dwLastSelServer") == std::string::npos,
        "respawn recall countdown uses its own timer and stops after sending the request");
    check(!recallCountdown.empty() &&
        recallCountdown.find("m_pMyHuman->m_cDie = 0;") == std::string::npos &&
        recallCountdown.find("m_pMyHuman->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP") == std::string::npos &&
        recallCountdown.find("SendOneMessage((char*)&stRecall, sizeof(stRecall));") != std::string::npos,
        "recall request retains death until the server confirms revival");
    const auto recallRequest = recallCountdown.find("SendOneMessage((char*)&stRecall, sizeof(stRecall));");
    const auto recallEffectGuard = recallCountdown.find(
        "if (!m_pMyHuman->m_cHide && m_pEffectContainer)", recallRequest);
    const auto recallEffect = recallCountdown.find("new TMEffectLevelUp(", recallEffectGuard);
    const auto portalEffectGuard = recallCountdown.find("if (m_pEffectContainer)", recallEffect);
    const auto portalEffect = recallCountdown.find("new TMSkillTownPortal(", portalEffectGuard);
    check(recallRequest != std::string::npos && recallEffectGuard != std::string::npos &&
        recallEffect != std::string::npos && portalEffectGuard != std::string::npos &&
        portalEffect != std::string::npos && recallRequest < recallEffectGuard &&
        recallEffectGuard < recallEffect && recallEffect < portalEffectGuard &&
        portalEffectGuard < portalEffect,
        "recall sends its request while optional effects require a scene owner");
    const auto teleportCountdownStart = delaySource.find("if (m_dwLastTeleport)", recallCountdownEnd);
    const auto relocationCountdownStart = delaySource.find("if (m_dwLastRelo)", teleportCountdownStart);
    const auto relocationCountdownEnd = delaySource.find("if (m_dwLastWhisper)", relocationCountdownStart);
    const auto hasGuardedPortal = [&](std::size_t start, std::size_t end) {
        if (start == std::string::npos || end == std::string::npos || start >= end)
            return false;
        const auto body = delaySource.substr(start, end - start);
        const auto ownerGuard = body.find("if (m_pEffectContainer && m_pMyHuman)");
        const auto portalEffect = body.find("new TMSkillTownPortal(");
        return ownerGuard != std::string::npos && portalEffect != std::string::npos &&
            ownerGuard < portalEffect;
    };
    check(hasGuardedPortal(teleportCountdownStart, relocationCountdownStart) &&
        hasGuardedPortal(relocationCountdownStart, relocationCountdownEnd),
        "teleport and relocation countdowns skip portal effects without a scene owner");
    const auto deathBody = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp"),
        "int TMFieldScene::OnPacketCNFMobKill(MSG_CNFMobKill* pStd)");
    check(deathBody.find("pAttacker ? pAttacker->m_szName : \"Unknown\"") != std::string::npos &&
        deathBody.find("sysTime.wSecond, killerName") != std::string::npos,
        "death notification tolerates a killer absent from the local scene");
    check(deathBody.find("if (!pGridInv)\n\t\t\t\tcontinue;") != std::string::npos &&
        deathBody.find("pItem && pItem->m_pItem && pItem->m_pItem->sIndex == 3463") != std::string::npos &&
        deathBody.find("if (bFind && m_pHelpList[3])") != std::string::npos,
        "death notification tolerates missing inventory and help controls");
    const auto deathHumanSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp");
    const auto humanFrame = source_contract::WithHelpers(deathHumanSource,
        "int TMHuman::FrameMove(unsigned int dwServerTime)", "TMHuman");
    const auto flightPositionUpdate = humanFrame.find(
        "UpdateHumanFramePosition(m_vecPosition, vecCurrent, m_vecAirMove,");
    check(flightPositionUpdate != std::string::npos &&
        humanFrame.find("m_bIgnoreHeight != 0);", flightPositionUpdate) != std::string::npos &&
        source_contract::InOrder(flightPositionUpdate, humanFrame.find("FrameMoveEffect(dwServerTime);")) &&
        humanFrame.find("m_vecPosition = vecCurrent;") == std::string::npos &&
        humanFrame.find("ConsumeAirMoveDelta(") == std::string::npos,
        "human frames preserve flight progress before effects and consume the delta once");
    const auto flightFrame = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp"),
        "void TMFieldScene::AirMove_Main(unsigned int dwServerTime)");
    check(flightFrame.find("AirMoveWaypointDelta(m_pMyHuman->m_vecPosition,") !=
        std::string::npos,
        "the flight scene uses the waypoint step exercised by route regressions");
    const auto animationSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp");
    const auto animationBody = source_contract::Method(animationSource,
        "void TMHuman::SetAnimation(ECHAR_MOTION eMotion, int nLoop)");
    check(!animationBody.empty() &&
        animationBody.find("eMotion = skin_motion::Remap(m_nSkinMeshType, eMotion);") != std::string::npos &&
        animationBody.find("*(int*)eMotion") == std::string::npos,
        "skin animation remapping changes the motion value without dereferencing an enum");
    const auto deathClipEffectStart = humanFrame.find("if (m_nClass == 64 && m_sHeadIndex == 397)");
    const auto corpseTransition = humanFrame.find("SetAnimation(ECHAR_MOTION::ECMOTION_DEAD, 1);");
    check(!humanFrame.empty() && deathClipEffectStart != std::string::npos &&
        corpseTransition != std::string::npos &&
        humanFrame.find("m_eMotion = ECHAR_MOTION::ECMOTION_DEAD;", corpseTransition) < deathClipEffectStart &&
        humanFrame.find("m_nLoop = 1;", corpseTransition) < deathClipEffectStart,
        "death completion commits the corpse state even when its mesh clip is unavailable");
    const auto deathClipEffectEnd = humanFrame.find(
        "if (g_pCurrentScene->m_pMyHuman == this)", deathClipEffectStart);
    const auto deathClipEffectBody = deathClipEffectStart != std::string::npos &&
        deathClipEffectEnd != std::string::npos
        ? humanFrame.substr(deathClipEffectStart,
            deathClipEffectEnd - deathClipEffectStart) : std::string{};
    const auto deathClipHide = deathClipEffectBody.find("m_cHide = 1;");
    const auto deathClipEffectGuard = deathClipEffectBody.find(
        "if (g_pCurrentScene->m_pEffectContainer)");
    const auto deathClipEffect = deathClipEffectBody.find("new TMEffectParticle(");
    check(!deathClipEffectBody.empty() && deathClipHide != std::string::npos &&
        deathClipEffectGuard != std::string::npos && deathClipEffect != std::string::npos &&
        deathClipHide < deathClipEffectGuard && deathClipEffectGuard < deathClipEffect,
        "death animation completion never allocates an effect without its owner");
    const auto packetSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp");
    const auto vitalsBody = source_contract::Method(packetSource,
        "int TMHuman::OnPacketSetHpMp(MSG_SetHpMp* pStd)");
    const auto hpClamp = vitalsBody.find("m_stScore.CurHP = m_stScore.MaxHP;");
    const auto bigHpSync = vitalsBody.find(
        "attack_target::SyncActivePool(m_stScore.CurHP, m_stScore.MaxHP, m_BigHp, m_MaxBigHp);");
    const auto bigMpSync = vitalsBody.find(
        "attack_target::SyncActivePool(m_stScore.CurMP, m_stScore.MaxMP, m_BigMp, m_MaxBigMp);");
    const auto entityHpDraw = vitalsBody.find("resource_ui::Project(m_pProgressBar,");
    check(hpClamp != std::string::npos && bigHpSync != std::string::npos &&
        bigMpSync != std::string::npos && entityHpDraw != std::string::npos &&
        hpClamp < bigHpSync && bigHpSync < bigMpSync && bigMpSync < entityHpDraw,
        "authoritative vitals replace stale big pools before the next draw or attack");
    const auto localScoreCopy = vitalsBody.find("if (isLocalHuman)\n    {\n        auto& localScore =");
    const auto localHpCopy = vitalsBody.find("localScore.CurHP = m_stScore.CurHP;", localScoreCopy);
    const auto localMpCopy = vitalsBody.find("localScore.CurMP = m_stScore.CurMP;", localHpCopy);
    const auto localMaxHpCopy = vitalsBody.find("localScore.MaxHP = m_stScore.MaxHP;", localMpCopy);
    const auto localMaxMpCopy = vitalsBody.find("localScore.MaxMP = m_stScore.MaxMP;", localMaxHpCopy);
    const auto lethalTransition = vitalsBody.find(
        "if (death_motion::ShouldEnterDeath(m_stScore.CurHP, m_cDie == 1))\n        Die();");
    const auto airMoveVisualGuard = vitalsBody.find("if (isLocalHuman && !pFScene->m_bAirMove)");
    const auto localHpProjection = vitalsBody.find(
        "resource_ui::ProjectNativeHpVisual(pFScene->m_pHPBar", airMoveVisualGuard);
    check(!vitalsBody.empty() && hpClamp != std::string::npos &&
        localScoreCopy != std::string::npos && localHpCopy != std::string::npos &&
        localMpCopy != std::string::npos && localMaxHpCopy != std::string::npos &&
        localMaxMpCopy != std::string::npos && airMoveVisualGuard != std::string::npos &&
        hpClamp < localScoreCopy && localScoreCopy < localHpCopy &&
        localHpCopy < localMpCopy && localMpCopy < localMaxHpCopy &&
        localMaxHpCopy < localMaxMpCopy && localMaxMpCopy < airMoveVisualGuard &&
        vitalsBody.find("memcpy(&g_pObjectManager->m_stMobData.CurrentScore") == std::string::npos,
        "air travel keeps all local vitals current without replacing unrelated score fields");
    check(lethalTransition != std::string::npos && localHpProjection != std::string::npos &&
        localMaxMpCopy < lethalTransition && source_contract::InOrder(lethalTransition, airMoveVisualGuard) &&
        airMoveVisualGuard < localHpProjection,
        "lethal vitals cancel flight before the local HP visual gate and redraw");
    const auto airMoveSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp");
    const auto airMoveStartBody = source_contract::Method(airMoveSource,
        "bool TMFieldScene::AirMove_Start(int nIndex)");
    const auto startOwnerGuard = airMoveStartBody.find("!m_pEffectContainer");
    const auto startPacket = airMoveStartBody.find("!QueueAirMove(m_pMyHuman->m_dwID, nIndex, kAirMoveStartMode)");
    check(source_contract::InOrder(startOwnerGuard, startPacket) &&
        source_contract::InOrder(startPacket, airMoveStartBody.find("m_bAirMove = 1;")) &&
        source_contract::InOrder(startPacket, airMoveStartBody.find("UpdateMount()")),
        "air travel requires an effect owner and local queue acceptance before it starts");
    const auto flightQueue = source_contract::Method(airMoveSource,
        "bool QueueAirMove(unsigned int characterId, int route, int mode)");
    check(flightQueue.find("!g_pSocketManager->AddMessage(") != std::string::npos &&
        flightQueue.find("SendOneMessage") == std::string::npos,
        "flight retry depends on enqueue acceptance independently of immediate flush");
    const auto airMoveEndBody = source_contract::Method(airMoveSource,
        "void TMFieldScene::AirMove_End(AirMoveEndReason reason)");
    check(!airMoveEndBody.empty() &&
        airMoveEndBody.find("if (m_pMyHuman->m_cDie != 1 && m_pMyHuman->m_stScore.CurHP > 0)\n"
            "\t\t\tm_pMyHuman->SetAnimation(m_eOldMotion, 1);") != std::string::npos,
        "air travel completion cannot restore the pre-death motion");
    const auto deadFlightReturn = airMoveEndBody.find("if (interruptedByDeath)",
        airMoveEndBody.find("m_dwAirMove_TickTime = 0;"));
    const auto teleportReturn = airMoveEndBody.find("if (externalTeleport)\n\t\t\treturn;",
        deadFlightReturn);
    const auto flightEndPacket = airMoveEndBody.find("if (!interruptedByDeath && !externalTeleport &&\n"
        "\t\t\t!QueueAirMove(m_pMyHuman->m_dwID, m_nAirMove_Index, kAirMoveEndMode))\n\t\t\treturn;");
    const auto finishState = airMoveEndBody.find("m_airMovePhase = interruptedByDeath || externalTeleport\n"
        "\t\t\t? air_move_motion::Phase::Idle : air_move_motion::Phase::Arrived;");
    const auto endOwnerGuard = airMoveEndBody.find("if (m_pEffectContainer)", teleportReturn);
    const auto endEffect = airMoveEndBody.find("new TMEffectParticle", endOwnerGuard);
    check(source_contract::InOrder(flightEndPacket, finishState) &&
        source_contract::InOrder(finishState, endOwnerGuard) &&
        source_contract::InOrder(endOwnerGuard, endEffect),
        "flight completion stays pending after queue rejection and needs no effect owner");
    check(!airMoveEndBody.empty() &&
        airMoveEndBody.find("reason == AirMoveEndReason::Death") != std::string::npos &&
        airMoveEndBody.find("CancelAirMoveAtOrigin(") != std::string::npos &&
        airMoveEndBody.find("DiscardAirMoveDelta(") != std::string::npos &&
        flightEndPacket != std::string::npos && source_contract::InOrder(deadFlightReturn, teleportReturn),
        "death and authoritative teleport cancel flight without emitting a completion packet");
    const auto packetMoveBody = source_contract::Method(packetSource, "int TMHuman::OnPacketMove(MSG_Action* pAction)");
    const auto rejectBridge = packetMoveBody.find("if (bridge && !ChangeRouteBuffer(startX, startY, waypoints, &routeCount))\n"
        "        return 1;");
    const auto installRoute = packetMoveBody.find("memcpy(m_vecRouteBuffer, waypoints, sizeof(waypoints));");
    check(source_contract::InOrder(rejectBridge, installRoute) &&
        source_contract::InOrder(installRoute, packetMoveBody.find("m_cOnlyMove = onlyMove;")) &&
        source_contract::InOrder(installRoute, packetMoveBody.find("MoveTo(m_vecRouteBuffer[1]);")),
        "movement publishes route and stop state only after the fallback bridge succeeds");
    const auto combatSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp");
    const auto dieBody = source_contract::Method(combatSource, "void TMHuman::Die()");
    check(dieBody.find("if (g_pCurrentScene->m_pMyHuman == this && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)\n"
        "    {\n        auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);\n"
        "        pFScene->m_dwLastDeadTime = g_pTimerManager->GetServerTime();\n"
        "        pFScene->CloseInteractionsOnDeath();") != std::string::npos,
        "only local field death closes interactions before respawn");
    const auto removeMob = source_contract::Method(packetSource, "int TMHuman::OnPacketRemoveMob(MSG_STANDARD* pStd)");
    check(source_contract::InOrder(removeMob.find("if (pScene->m_pMyHuman == this)"),
        removeMob.find("pFScene->CloseActorInteractions(m_dwID);")),
        "actor removal dispatches cleanup using the removed actor ID");
    check(!dieBody.empty() &&
        dieBody.find("routePoint = m_vecPosition;") != std::string::npos &&
        dieBody.find("m_nMaxRouteIndex = 0;") != std::string::npos &&
        dieBody.find("m_bMoveing = 0;") != std::string::npos,
        "death freezes unfinished movement at the current position");
    check(!dieBody.empty() &&
        dieBody.find("AirMove_End(TMFieldScene::AirMoveEndReason::Death);") != std::string::npos &&
        source_contract::InOrder(dieBody.find("AirMove_End(TMFieldScene::AirMoveEndReason::Death);"),
            dieBody.find("routePoint = m_vecPosition;")),
        "death cancels visual flight before freezing the route even with positive HP");
    check(packetSource.find("AirMove_End(TMFieldScene::AirMoveEndReason::ExternalTeleport);") !=
        std::string::npos,
        "authoritative action cancels visual flight without sending a second destination");
    check(!dieBody.empty() &&
        dieBody.find("m_SendeMotion = ECHAR_MOTION::ECMOTION_NONE;") != std::string::npos,
        "death clears pending emotes before ignoring late responses");
    const auto deathEffectGuard = dieBody.find(
        "if (auto* effectContainer = g_pCurrentScene->m_pEffectContainer)");
    const auto deathEffect = dieBody.find("new TMEffectParticle(", deathEffectGuard);
    const auto deathEffectEnd = dieBody.find("effectContainer->AddChild(pBill);\n        }", deathEffect);
    const auto deathSound = dieBody.find("GetSoundAndPlay(309, 0, 0);", deathEffectEnd);
    check(deathEffectGuard != std::string::npos && deathEffect != std::string::npos &&
        deathEffectEnd != std::string::npos && deathSound != std::string::npos &&
        deathEffectGuard < deathEffect && deathEffect < deathEffectEnd &&
        deathEffectEnd < deathSound,
        "death skips orphaned cosmetic effects without suppressing sound or state");
    check(!dieBody.empty() &&
        dieBody.find("SetAnimation(ECHAR_MOTION::ECMOTION_DIE, 0);") != std::string::npos &&
        source_contract::InOrder(dieBody.find("SetAnimation(ECHAR_MOTION::ECMOTION_DIE, 0);"),
            dieBody.find("m_eMotion = ECHAR_MOTION::ECMOTION_DIE;")) &&
        source_contract::InOrder(dieBody.find("m_eMotion = ECHAR_MOTION::ECMOTION_DIE;"),
            dieBody.find("m_nLoop = 0;", dieBody.find("SetAnimation(ECHAR_MOTION::ECMOTION_DIE, 0);"))) &&
        dieBody.find("m_nLoop = 0;") != std::string::npos &&
        dieBody.find("m_dwStartAnimationTime = g_pTimerManager->GetServerTime();") != std::string::npos,
        "death commits its logical state and one-shot completion when the mesh rejects its animation");
    const auto motionBody = source_contract::Method(packetSource,
        "int TMHuman::OnPacketFireWork(MSG_Motion* pStd)");
    check(!motionBody.empty() &&
        motionBody.find("(m_cDie == 1 || m_stScore.CurHP <= 0) && pStd->Parm != 2") != std::string::npos,
        "late motion packets cannot replace death before an explicit revival");
    check(!motionBody.empty() &&
        motionBody.find("if (pStd->Parm == 3 && g_pCurrentScene->m_pEffectContainer)") != std::string::npos &&
        motionBody.find("m_pEffectContainer->AddChild(new TMEffectFireWork(") != std::string::npos &&
        motionBody.find("m_pEffectContainer->AddChild(pFireWork)") == std::string::npos,
        "motion effects are allocated only when their scene owner exists");
    const auto shopListHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp"),
        "int TMFieldScene::OnPacketShopList(MSG_STANDARD* pStd)");
    const auto merchantGridGuard = shopListHandler.find("if (!m_pGridShop)");
    const auto merchantGridUse = shopListHandler.find("m_pGridShop->Empty();");
    check(source_contract::InOrder(merchantGridGuard, merchantGridUse) &&
        shopListHandler.substr(merchantGridGuard, merchantGridUse - merchantGridGuard)
            .find("return 0;") != std::string::npos,
        "merchant ShopList rejects an unbound grid before replacing the list");
    const auto merchantSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp");
    check(shopListHandler.find("SetVisibleShop(1, pShopList->ShopType != static_cast<int>(premium_shop::ShopType));") != std::string::npos,
        "premium lists prepare hidden fallback panels while ordinary shops remain visible");
    const auto shopVisibility = source_contract::Method(merchantSource,
        "void TMFieldScene::SetVisibleShop(int bShow, bool showPanels)");
    check(shopVisibility.find("const bool panelsVisible = bShow && showPanels && m_pShopPanel;") != std::string::npos &&
        shopVisibility.find("if (panelsVisible || wasVisible)") != std::string::npos &&
        shopVisibility.find("m_pShopPanel->SetVisible(panelsVisible);") != std::string::npos &&
        shopVisibility.find("m_pInvenPanel->SetVisible(panelsVisible);") != std::string::npos &&
        shopVisibility.find("panelsVisible ? TMEGRIDTYPE::GRID_SELL : TMEGRIDTYPE::GRID_DEFAULT") != std::string::npos,
        "hidden premium fallback neither flashes native panels nor enables inventory selling");
    const auto premiumOpen = source_contract::Method(merchantSource,
        "int TMFieldScene::OnPacketPremiumShopState(MSG_STANDARD* packet)");
    const auto browserUnavailable = premiumOpen.find("if (!g_pDevice || !m_premiumNell.Open(");
    check(browserUnavailable != std::string::npos &&
        premiumOpen.find("SetVisibleShop(1);", browserUnavailable) != std::string::npos,
        "immediate browser initialization failure restores the populated native fallback");
    const auto premiumTick = source_contract::Method(merchantSource,
        "void TMFieldScene::TickPremiumNell()");
    const auto browserFailed = premiumTick.find("action.Kind == premium_nell::ActionKind::Failed");
    const auto clearPremium = source_contract::Method(merchantSource, "void TMFieldScene::ClearPremiumCatalog()");
    check(browserFailed != std::string::npos &&
        premiumTick.find("if (!m_premiumNellPending) SetVisibleShop(1);", browserFailed) != std::string::npos &&
        shopVisibility.find("if (bShow && m_premiumNellPending)") != std::string::npos &&
        source_contract::Before(shopVisibility, "if (!bShow && !m_premiumNellPending)", "ClearPremiumCatalog();") &&
        source_contract::Before(clearPremium, "if (!m_premiumShop.Open || m_premiumNellPending)", "m_premiumShop.Close();"),
        "asynchronous browser failure restores fallback without releasing a pending purchase");
    const auto skillBranch = shopListHandler.find("else if (pShopList->ShopType == 3)");
    const auto skillFirstItemGuard = shopListHandler.find(
        "if (pShopList->List[0].sIndex < 5000)", skillBranch);
    const auto skillGridUse = shopListHandler.find("m_pGridSkillMaster->Empty();", skillBranch);
    check(skillBranch != std::string::npos && skillFirstItemGuard != std::string::npos &&
        skillGridUse != std::string::npos && skillBranch < skillFirstItemGuard &&
        skillFirstItemGuard < skillGridUse &&
        shopListHandler.substr(skillFirstItemGuard, skillGridUse - skillFirstItemGuard)
            .find("return 0;") != std::string::npos,
        "skill ShopList rejects a malformed first item before replacing the visible grid");
    const auto carryGridBody = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp"),
        "SGridControl* TMFieldScene::GetCarryGridForSlot(int slot) const");
    check(carryGridBody.find("slot < 0 || slot >= MAX_VISIBLE_CARRY") != std::string::npos,
        "reserved Carry slot remains in the wire array but cannot address a nonexistent grid row");
    const auto humanSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp");
    const auto movementSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp");
    const auto angleBody = source_contract::Method(movementSource,
        "void TMHuman::SetAngle(float fYaw, float fPitch, float fRoll)");
    const auto angleGuard = angleBody.find("if (m_dwDelayDel != 0)");
    const auto logicalPitch = angleBody.find("m_fAngle = fPitch;");
    check(angleGuard != std::string::npos && logicalPitch != std::string::npos && angleGuard < logicalPitch,
        "human angle setter retains delayed-deletion guard before storing logical pitch");
    const auto unmountedPolicy = angleBody.find("human_angle::MeshPitch(m_nWeaponTypeL, fPitch, false)");
    const auto mountedPolicy = angleBody.find("human_angle::MeshPitch(m_nWeaponTypeL, fPitch, true)");
    check(angleBody.find("if (m_cMount == 0)") != std::string::npos &&
        unmountedPolicy != std::string::npos && mountedPolicy != std::string::npos &&
        angleBody.find("if (m_pSkinMesh)") < unmountedPolicy &&
        angleBody.find("if (m_pMount)") < mountedPolicy,
        "human angle setter uses the tested left-weapon policy in both guarded mesh branches");
    check(angleBody.find("m_pSkinMesh->SetAngle(0.0f, 0.0f, 0.0f);") != std::string::npos,
        "mounted human retains zero local rider angles independently of mount mesh presence");
    const auto initAngleBody = source_contract::Method(movementSource,
        "void TMHuman::InitAngle(float fYaw, float fPitch, float fRoll)");
    check(source_contract::InOrder(initAngleBody.find("if (m_nClass == 44)"), initAngleBody.find("TMObject::InitAngle(fYaw, fPitch, fRoll);")) &&
        initAngleBody.find("m_fWantAngle = m_fAngle;") != std::string::npos &&
        initAngleBody.find("m_fMoveToAngle = m_fAngle;") != std::string::npos,
        "angle initialization retains class-44 adjustment and logical movement targets");
    std::uint32_t fullTurnBits = 0;
    std::memcpy(&fullTurnBits, &human_angle::kFullTurn, sizeof(fullTurnBits));
    check(fullTurnBits == 0x40c90fdbu, "mesh pitch uses the native binary32 full-turn constant");
    for (const int meshType : {-1, 0, 1, 2, 44}) {
        for (const int weaponType : {-1, 0, 1, 11, 41, 100, 101, 102}) {
            for (const bool hasOwner : {false, true}) {
                check(human_angle::MirrorBodyZ(static_cast<short>(meshType), weaponType, hasOwner) ==
                    (hasOwner && meshType == 1 && weaponType != 101),
                    "female body reflection excludes bows without changing other meshes or weapons");
            }
        }
    }
    const auto skinRender = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp"),
        "int TMSkinMesh::Render(float fLen, float fScale, float fLen2, bool modulateTextureAlpha,\n"
        "\tconst textured_draw11::SkinPassState* skinPass)");
    const auto mirrorPolicy = skinRender.find("human_angle::MirrorBodyZ(m_nMeshType,");
    const auto mirrorMatrix = skinRender.find("matFlip._33 = -1.0f;");
    // Effect skins store a non-human owner (A21-06); only a human owner's
    // weapon type may be read.
    const auto humanOwner = skinRender.find("TMHuman* pHumanOwner = HumanOwner();");
    check(mirrorPolicy != std::string::npos && mirrorMatrix != std::string::npos &&
        mirrorPolicy < mirrorMatrix && humanOwner != std::string::npos && humanOwner < mirrorPolicy &&
        skinRender.find("pHumanOwner ? pHumanOwner->m_nWeaponTypeL : 0, pHumanOwner != nullptr)") != std::string::npos,
        "production body rendering gates Z reflection on the owner's current weapon ability");
    const auto updateFrames = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp"), "void CFrame::UpdateFrames(WydMATRIX* matCur)");
    const auto mountOwner = updateFrames.find("if (auto* owner = m_pParentSkin->HumanOwner())");
    const auto mountUpdate = updateFrames.find("owner->UpdateMountFlame(");
    check(mountOwner != std::string::npos && mountUpdate != std::string::npos &&
        mountOwner < mountUpdate && updateFrames.find("m_pOwner->m_pMount") == std::string::npos,
        "after-images write base positions without entering the human-only mount path");
    for (const int weaponType : {-1, 0, 100, 101, 102, (std::numeric_limits<int>::max)()}) {
        for (const float pitch : {-7.0f, -3.1415927410125732f, 0.0f, 3.1415927410125732f, 7.0f}) {
            for (const bool mounted : {false, true}) {
                const float expected = weaponType == 101 ? pitch
                    : mounted ? -pitch + 6.2831854820251465f : -pitch;
                check(human_angle::MeshPitch(weaponType, pitch, mounted) == expected,
                    "native pitch policy preserves only weapon 101 and reverses ordinary mesh angles");
            }
        }
    }
    for (const std::uint32_t pitchBits : {0u, 0x80000000u, 0x40490fdbu, 0xc0490fdbu,
        0x7f800000u, 0xff800000u, 0x7fc12345u}) {
        float pitch = 0;
        std::memcpy(&pitch, &pitchBits, sizeof(pitch));
        for (const bool mounted : {false, true}) {
            const auto preserved = human_angle::MeshPitch(101, pitch, mounted);
            std::uint32_t actualBits = 0;
            std::memcpy(&actualBits, &preserved, sizeof(actualBits));
            check(actualBits == pitchBits,
                "weapon-101 pitch passes through without normalization or full-turn addition");
        }
    }
    const auto sendItemHandler = source_contract::Method(packetSource,
        "int TMHuman::OnPacketSendItem(MSG_STANDARD* pStd)");
    check(source_contract::Before(sendItemHandler, "memcpy(&pMobData->Carry[pSendItem->DestPos]",
        "pFScene->GetCarryCellForSlot(") &&
        source_contract::Lacks(sendItemHandler, "memcpy(g_pObjectManager->m_stMobData.Carry, pMobData->Carry,"),
        "B09#11 the inventory packet commits one Carry slot before updating its grid");
    const auto localOnly = sendItemHandler.find("if (g_pCurrentScene->m_pMyHuman != this)");
    const auto itemRelease = source_contract::Method(sendItemHandler,
        "const auto releaseReplacedItem = [&pFScene](SGridControlItem* item)");
    check(source_contract::Before(itemRelease, "if (SGridControl::m_pLastMouseOverItem == item)",
        "pFScene->m_pDescPanel->SetVisible(0);") &&
        source_contract::Before(itemRelease, "pFScene->m_pDescPanel->SetVisible(0);", "delete item;"),
        "an authoritative slot replacement retires the tooltip for the removed visual before deletion");
    const auto itemIndexGuard = sendItemHandler.find(
        "if (pSendItem->Item.sIndex < 0 || pSendItem->Item.sIndex >= MAX_ITEMLIST)");
    const auto hpOnlyStart = sendItemHandler.find("if (pFScene && m_cMount == 1 && pSendItem->DestType == 0 && pSendItem->DestPos == 14 &&");
    const auto ordinaryItemUpdate = sendItemHandler.find("if (pFScene && g_pCurrentScene->m_pMyHuman == this)", hpOnlyStart);
    const auto hpOnly = source_contract::InOrder(hpOnlyStart, ordinaryItemUpdate)
        ? sendItemHandler.substr(hpOnlyStart, ordinaryItemUpdate - hpOnlyStart) : std::string{};
    check(source_contract::InOrder(localOnly, hpOnlyStart) &&
        hpOnly.find("mount_health::IsLiveHPUpdate(") != std::string::npos &&
        hpOnly.find("pMobData->Equip[14] = pSendItem->Item;") != std::string::npos &&
        hpOnly.find("m_stSelCharData.Equip[characterSlot][14] = pSendItem->Item;") != std::string::npos &&
        hpOnly.find("*item = pSendItem->Item;") != std::string::npos &&
        hpOnly.find("updateOverheadMountHP();") != std::string::npos &&
        source_contract::Before(hpOnly, "pMobData->Equip[14] = pSendItem->Item;",
            "pFScene->UpdateMountHealthUI();") &&
        hpOnly.find("return 1;") != std::string::npos &&
        source_contract::Lacks(hpOnly, "InitObject(") && source_contract::Lacks(hpOnly, "new "),
        "owner mount HP snapshots update C.C., tooltip, selection and bars without recreating models or grids");
    const auto firstModelWrite = sendItemHandler.find("memcpy(&pMobData->Equip[");
    check(sendItemHandler.find("pMobData->Class =") == std::string::npos &&
        sendItemHandler.find("SkillClassFromFace") == std::string::npos,
        "appearance updates cannot replace the authoritative skill class");
    const auto updateEtc = source_contract::Method(packetSource,
        "int TMHuman::OnPacketUpdateEtc(MSG_STANDARD* pStd)");
    check(updateEtc.find("SendPacket(") == std::string::npos &&
        updateEtc.find("m_cShortSkill[") == std::string::npos &&
        updateEtc.find("1 << nBit") == std::string::npos,
        "learned-skill snapshots never overwrite form shortcuts or shift by invalid slot values");
    const auto updateCoin = source_contract::Method(packetSource,
        "int TMHuman::OnPacketUpdateCoin(MSG_STANDARDPARM* pStd)");
    const auto coinWrite = updateCoin.find("m_stMobData.Coin = pStd->Parm");
    check(source_contract::InOrder(updateCoin.find("if (!pStd || !g_pObjectManager || !scene || scene->m_pMyHuman != this)"), coinWrite) &&
        source_contract::InOrder(coinWrite, updateCoin.find("scene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD")) &&
        source_contract::Before(updateCoin, "scene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>(scene)->UpdateScoreUI()"),
        "B09#24 native Coin updates only the owner and refreshes the UI only in a field scene");
    const auto applyAppearance = sendItemHandler.find("SetPacketMOBItem(pMobData);");
    for (const int type : {-32768, -1, 0, 1, 2, 3, 32767})
        for (const int position : {-32768, -1, 0, 16, 17, 18, 63, 64, 127, 128, 32767})
        {
            const bool expected = position >= 0 &&
                ((type == 0 && position < 18) || (type == 1 && position < 64) ||
                 (type == 2 && position < 128));
            check(IsSendItemDestination(type, position, 18, 64, 128) == expected,
                "SendItem accepts only real storage types and preserves their complete array capacities");
        }
    for (const int type : {0, 1, 2})
        check(!IsSendItemDestination(type, 0, 0, 0, 0),
            "SendItem rejects positions when the destination has no storage");
    const auto destinationGuard = sendItemHandler.find(
        "if (!IsSendItemDestination(pSendItem->DestType, pSendItem->DestPos,");
    check(source_contract::InOrder(destinationGuard, hpOnlyStart) &&
        source_contract::InOrder(destinationGuard, firstModelWrite) &&
        source_contract::InOrder(destinationGuard, applyAppearance) &&
        sendItemHandler.substr(destinationGuard, hpOnlyStart - destinationGuard).find("return 1;") != std::string::npos,
        "SendItem rejects an unsupported destination before UI, model, or mesh updates");
    check(source_contract::InOrder(localOnly, hpOnlyStart) &&
        source_contract::InOrder(localOnly, firstModelWrite) &&
        source_contract::InOrder(localOnly, applyAppearance) &&
        sendItemHandler.substr(localOnly, hpOnlyStart - localOnly).find("return 1;") != std::string::npos,
        "SendItem for another human cannot apply the local inventory or appearance");
    check(source_contract::InOrder(itemIndexGuard, hpOnlyStart) &&
        source_contract::InOrder(itemIndexGuard, firstModelWrite) &&
        sendItemHandler.substr(itemIndexGuard, hpOnlyStart - itemIndexGuard).find("return 1;") != std::string::npos,
        "SendItem rejects an item outside the 7.48 catalog before changing local state");
    const auto cargoUpdateStart = sendItemHandler.find("else if (pSendItem->DestType == 2)");
    const auto cargoUpdate = cargoUpdateStart != std::string::npos &&
        applyAppearance != std::string::npos && cargoUpdateStart < applyAppearance
        ? sendItemHandler.substr(cargoUpdateStart, applyAppearance - cargoUpdateStart) : std::string{};
    const auto cargoModelWrite = cargoUpdate.find("memcpy(&g_pObjectManager->m_stItemCargo[");
    const auto cargoGridLookup = cargoUpdate.find("pFScene->GetCargoGridForSlot(");
    const auto cargoOptionalGrid = cargoUpdate.find("if (pGrid)");
    const auto cargoPickup = cargoUpdate.find("pGrid->PickupAtItem(");
    const auto cargoAllocation = cargoUpdate.find("new STRUCT_ITEM()");
    const auto cargoRelease = cargoUpdate.find("releaseReplacedItem(pOldGridItem);");
    check(!cargoUpdate.empty() && cargoModelWrite != std::string::npos &&
        cargoGridLookup != std::string::npos && cargoModelWrite < cargoGridLookup,
        "SendItem commits Cargo state before consulting the optional visual grid");
    check(cargoOptionalGrid != std::string::npos && cargoPickup != std::string::npos &&
        cargoAllocation != std::string::npos && cargoGridLookup < cargoOptionalGrid &&
        cargoOptionalGrid < cargoPickup && cargoPickup < cargoAllocation &&
        cargoUpdate.find("if (!pGrid)") == std::string::npos &&
        cargoUpdate.find("return ") == std::string::npos &&
        cargoRelease != std::string::npos && cargoPickup < cargoRelease &&
        cargoRelease < cargoAllocation,
        "missing Cargo grid skips only item projection and still reaches common SendItem finalization");
    const auto appearanceGuard = sendItemHandler.rfind("if (pSendItem->DestType == 0)", applyAppearance);
    const auto equipmentVisuals = source_contract::InOrder(cargoUpdateStart, appearanceGuard)
        ? source_contract::Method(sendItemHandler.substr(appearanceGuard), "if (pSendItem->DestType == 0)")
        : std::string{};
    check(equipmentVisuals.find("SetPacketMOBItem(pMobData);") != std::string::npos &&
        equipmentVisuals.find("InitObject();") != std::string::npos &&
        equipmentVisuals.find("CheckWeapon(") != std::string::npos &&
        equipmentVisuals.find("InitAngle(") != std::string::npos &&
        sendItemHandler.find("InitObject();") == sendItemHandler.rfind("InitObject();"),
        "Carry and Cargo updates, including potion stacks, do not rebuild the equipped model");
    const auto itemFinalization = appearanceGuard != std::string::npos && !equipmentVisuals.empty()
        ? sendItemHandler.substr(appearanceGuard + equipmentVisuals.size()) : std::string{};
    check(itemFinalization.find("updateOverheadMountHP();") != std::string::npos &&
        itemFinalization.find("pFScene->UpdateScoreUI();") != std::string::npos &&
        itemFinalization.find("SGridControl::m_sLastMouseOverIndex = -1;") != std::string::npos,
        "SendItem keeps the mount bars, score UI, and hover invalidation for each destination");
    const auto abilitySource = LoadBasedefSources();
    const auto itemAbilityStart = abilitySource.find("int BASE_GetItemAbility(STRUCT_ITEM* item, char Type)");
    const auto staticAbilityStart = abilitySource.find("int BASE_GetStaticItemAbility(STRUCT_ITEM* item, char Type)");
    const auto validCatalogIndex = [](const std::string& source, std::size_t start) {
        if (start == std::string::npos)
            return false;
        const auto body = source.substr(start, 512);
        const auto guard = body.find("if (idx <= 0 || idx >= MAX_ITEMLIST)");
        const auto lookup = body.find("g_pItemList[idx]");
        return guard != std::string::npos && lookup != std::string::npos && guard < lookup;
    };
    check(validCatalogIndex(abilitySource, itemAbilityStart) &&
        validCatalogIndex(abilitySource, staticAbilityStart),
        "item ability readers reject the first index beyond the 7.48 ItemList before lookup");
    const auto itemAbilityBody = itemAbilityStart != std::string::npos
        ? abilitySource.substr(itemAbilityStart, 1024) : std::string{};
    const auto volatileGuard = itemAbilityBody.find("if (Type == EF_VOLATILE)");
    const auto volatileReturn = itemAbilityBody.find(
        "return native_item_volatile::GetAbility(idx, g_pItemList[idx].stEffect, item->stEffect);");
    const auto legacyAbilityStart = itemAbilityBody.find("int nUnique = g_pItemList[idx].nUnique;");
    check(volatileGuard != std::string::npos && volatileReturn != std::string::npos &&
        legacyAbilityStart != std::string::npos && volatileGuard < volatileReturn &&
        volatileReturn < legacyAbilityStart &&
        itemAbilityBody.substr(volatileGuard, volatileReturn - volatileGuard) ==
            "if (Type == EF_VOLATILE)\n        ",
        "only type 38 uses the shared native lookup before legacy ability branches");
    const auto bonusNoSancStart = abilitySource.find("int BASE_GetBonusItemAbilityNosanc(");
    const auto bonusStart = abilitySource.find("int BASE_GetBonusItemAbility(", bonusNoSancStart);
    const auto bonusEnd = abilitySource.find("int BASE_GetItemAbilityNosanc(", bonusStart);
    const auto bonusGuard = "if (item->sIndex <= 0 || item->sIndex >= MAX_ITEMLIST)";
    check(bonusNoSancStart != std::string::npos && bonusStart != std::string::npos &&
        bonusEnd != std::string::npos &&
        abilitySource.substr(bonusNoSancStart, bonusStart - bonusNoSancStart).find(bonusGuard) != std::string::npos &&
        abilitySource.substr(bonusStart, bonusEnd - bonusStart).find(bonusGuard) != std::string::npos &&
        abilitySource.substr(bonusStart, bonusEnd - bonusStart).find("g_pItemList[item->sIndex]") != std::string::npos,
        "bonus ability readers reject index 6500 before the catalog lookup");
    const auto passiveStart = abilitySource.find("int IsPassiveSkill(int nSkillIndex)");
    const auto passiveBody = passiveStart != std::string::npos
        ? abilitySource.substr(passiveStart, 400) : std::string{};
    const auto passiveGuard = passiveBody.find("nSkillIndex < 0 || nSkillIndex >= MAX_SPELL_LIST");
    const auto passiveLookup = passiveBody.find("g_pSpell[nSkillIndex]");
    check(passiveGuard != std::string::npos && passiveLookup != std::string::npos &&
        passiveGuard < passiveLookup &&
        passiveBody.substr(passiveGuard, passiveLookup - passiveGuard).find("return 0;") != std::string::npos,
        "passive-skill lookup rejects normalized indexes outside the 7.48 spell table");
    const auto shortcutSource = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp"),
        "void TMFieldScene::SetShortSkill(int nIndex, SGridControlItem* pGridItem)");
    const auto shortcutStart = shortcutSource.find("void TMFieldScene::SetShortSkill(");
    const auto shortcutGuard = shortcutSource.find("pGridItem->m_pItem->sIndex >= MAX_ITEMLIST", shortcutStart);
    const auto shortcutPassive = shortcutSource.find("IsPassiveSkill(pGridItem->m_pItem->sIndex)", shortcutStart);
    const auto shortcutCatalog = shortcutSource.find("g_pItemList[pGridItem->m_pItem->sIndex]", shortcutStart);
    check(shortcutStart != std::string::npos && shortcutGuard != std::string::npos &&
        shortcutPassive != std::string::npos && shortcutCatalog != std::string::npos &&
        shortcutGuard < shortcutPassive && shortcutPassive < shortcutCatalog,
        "shortcuts reject invalid 7.48 item IDs before passive-skill and catalog lookups");
    const auto weaponDamageBody = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp"),
        "int TMFieldScene::GetWeaponDamage()");
    check(!weaponDamageBody.empty() &&
        source_contract::InOrder(weaponDamageBody.find("if (index <= 0 || index >= MAX_ITEMLIST) continue;"),
            weaponDamageBody.find("g_pItemList[index]")) &&
        weaponDamageBody.find("slot == 14") != std::string::npos &&
        weaponDamageBody.find("{EF_DAMAGE, EF_DAMAGE2}") != std::string::npos &&
        weaponDamageBody.find("skill_damage_preview::EquipmentDamage(") != std::string::npos,
        "skill preview bounds every equipment lookup and uses the server equipment policy");
    const auto updateEquipHandler = source_contract::Method(packetSource,
        "int TMHuman::OnPacketUpdateEquip(MSG_STANDARD* pStd)");
    const auto transformationEffects = source_contract::Method(updateEquipHandler,
        "if (m_stLookInfo.FaceMesh != g_pItemList[item.sIndex].nIndexMesh || BASE_GetItemAbility(&item, EF_CLASS) != m_nClass)");
    check(!transformationEffects.empty(),
        "UpdateEquip encloses every transformation effect in the native face/class change guard");
    auto ordinaryEquipRefresh = updateEquipHandler;
    const auto transformationAt = ordinaryEquipRefresh.find(transformationEffects);
    if (!transformationEffects.empty() && transformationAt != std::string::npos)
        ordinaryEquipRefresh.erase(transformationAt, transformationEffects.size());
    for (const char* effect : {"new TMEffectParticle(", "GetSoundData(158)",
        "new TMShade(4, 7, 1.0f)", "SetAnimation(", "new TMEffectLevelUp("})
        check(transformationEffects.find(effect) != std::string::npos &&
            ordinaryEquipRefresh.find(effect) == std::string::npos,
            "ordinary UpdateEquip cannot emit transformation effects or replace the current cast animation");
    check(transformationEffects.find("if (!m_cHide)") != std::string::npos,
        "genuine transformations retain the native hidden-character effect guard");
    for (const char* update : {"SetPacketEquipItem(pEquip->sEquip);", "SetColorItem(pEquip->Equip2);",
        "InitObject();", "CheckWeapon(", "pScene->UpdateScoreUI();"})
        check(transformationEffects.find(update) == std::string::npos &&
            ordinaryEquipRefresh.find(update) != std::string::npos,
            "ordinary UpdateEquip still applies equipment, color, weapon and HUD state");
    check(!transformationEffects.empty() &&
        source_contract::InOrder(transformationAt + transformationEffects.size(),
            updateEquipHandler.find("SetPacketEquipItem(pEquip->sEquip);")),
        "transformation guard ends before authoritative appearance is applied for owner and observers");
    const auto mountHudGuard = updateEquipHandler.find(
        "if (g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)");
    const auto mountHudCast = updateEquipHandler.find(
        "pScene = static_cast<TMFieldScene*>(g_pCurrentScene);");
    const auto mountHudWrite = updateEquipHandler.find("pScene->UpdateScoreUI();");
    check(!updateEquipHandler.empty() && mountHudGuard != std::string::npos &&
        mountHudCast != std::string::npos && mountHudWrite != std::string::npos &&
        mountHudGuard < mountHudCast && mountHudCast < mountHudWrite &&
        source_contract::InOrder(updateEquipHandler.find("SetPacketEquipItem(pEquip->sEquip);"), mountHudWrite) &&
        source_contract::Lacks(updateEquipHandler, "m_pMHPBar"),
        "UpdateEquip accesses mount HUD only after verifying the field scene type");
    const auto quitTradeBody = source_contract::Method(packetSource,
        "int TMHuman::OnPacketQuitTrade(MSG_STANDARD* pStd)");
    const auto quitTradeLocalGuard = quitTradeBody.find("if (g_pCurrentScene->m_pMyHuman == this)");
    const auto quitTradeOpponentClear = quitTradeBody.find("m_stTrade.OpponentID = 0;");
    const auto quitTradeCheckClear = quitTradeBody.find("m_stTrade.MyCheck = 0;");
    const auto quitTradeHoverClear = quitTradeBody.find("SGridControl::m_sLastMouseOverIndex = -1;");
    const auto quitTradeContainer = quitTradeBody.find("m_pControlContainer");
    const auto quitTradeFieldGuard = quitTradeBody.find("GetSceneType() == ESCENE_TYPE::ESCENE_FIELD");
    const auto quitTradeLookup = quitTradeBody.find("->FindControl(576)");
    check(quitTradeLocalGuard != std::string::npos &&
        quitTradeOpponentClear != std::string::npos && quitTradeCheckClear != std::string::npos &&
        quitTradeHoverClear != std::string::npos &&
        quitTradeLocalGuard < quitTradeOpponentClear && quitTradeLocalGuard < quitTradeCheckClear &&
        quitTradeLocalGuard < quitTradeHoverClear,
        "trade closure clears state only for the local human");
    check(quitTradeContainer != std::string::npos &&
        quitTradeOpponentClear < quitTradeContainer && quitTradeCheckClear < quitTradeContainer &&
        quitTradeHoverClear < quitTradeContainer,
        "trade closure clears opponent, check, and hover state even without a UI container");
    check(quitTradeFieldGuard != std::string::npos && quitTradeLookup != std::string::npos &&
        quitTradeHoverClear < quitTradeFieldGuard && quitTradeFieldGuard < quitTradeLookup &&
        quitTradeContainer < quitTradeLookup,
        "trade closure checks field-scene UI availability only after model cleanup");
    check(quitTradeBody.find("if (!g_pCurrentScene || !g_pObjectManager)") != std::string::npos &&
        source_contract::Before(quitTradeBody, "pScene->ResetTradeSession();", "if (pTradePanel && pTradePanel->IsVisible() == 1)") &&
        quitTradeBody.find("pScene->SetVisibleTrade(0);") != std::string::npos,
        "trade closure clears the session even when the optional panel is absent");
    const auto carryBody = source_contract::Method(packetSource,
        "int TMHuman::OnPacketCarry(MSG_Carry* pStd)");
    const auto carryCopy = carryBody.find(
        "memcpy(g_pObjectManager->m_stMobData.Carry, pStd->Carry, sizeof(pStd->Carry));");
    const auto carryCoin = carryBody.find("m_stMobData.Coin = pStd->Coin;");
    const auto carryOpponentClear = carryBody.find("m_stTrade.OpponentID = 0;");
    const auto carryCheckClear = carryBody.find("m_stTrade.MyCheck = 0;");
    const auto carryGridGuard = carryBody.find("if (!pScene->m_pGridInv)");
    const auto carryClose = carryBody.find("pScene->SetVisibleTrade(0);");
    const auto carryTradeGuard = carryBody.find("if (pScene->m_pTradePanel && pScene->m_pTradePanel->IsVisible())");
    const auto carryShow = carryBody.find("pScene->m_pInvenPanel->SetVisible(1);");
    check(carryBody.find("if (!pStd || !g_pObjectManager || pScene->m_pMyHuman != this)") < carryCopy &&
        carryBody.find("GetSceneType() != ESCENE_TYPE::ESCENE_FIELD") < carryCopy &&
        carryCopy != std::string::npos,
        "Carry snapshot validates scene, payload, model, and local receiver before copying state");
    check(carryCopy != std::string::npos && carryCoin != std::string::npos &&
        carryGridGuard != std::string::npos && carryCopy < carryGridGuard && carryCoin < carryGridGuard,
        "Carry snapshot preserves all 64 items and Coin without an inventory grid");
    check(carryOpponentClear != std::string::npos && carryCheckClear != std::string::npos &&
        carryClose != std::string::npos && carryOpponentClear < carryClose && carryCheckClear < carryClose &&
        source_contract::InOrder(carryClose, carryGridGuard),
        "Carry snapshot clears native trade flags before optional UI closure and the missing-grid return");
    check(source_contract::InOrder(carryBody.find("if (pScene->m_pControlContainer)"), carryTradeGuard) &&
        source_contract::InOrder(carryTradeGuard, carryClose) && source_contract::InOrder(carryClose, carryShow) &&
        source_contract::InOrder(carryShow, carryBody.find("pScene->UpdateScoreUI();")) &&
        carryBody.find("SetVisibleInventory") == std::string::npos &&
        carryBody.find("SendPacket") == std::string::npos,
        "Carry snapshot closes visible Trade without closing other inventory peers or sending a quit");
    check(carryGridGuard != std::string::npos &&
        source_contract::InOrder(carryGridGuard, carryBody.find("pScene->m_pGridInv->Empty();")) &&
        source_contract::InOrder(carryBody.find("pScene->m_pGridInv->Empty();"), carryBody.find("new STRUCT_ITEM")) &&
        carryBody.find("nCarryIndex < 63") != std::string::npos &&
        carryBody.find("nCarryIndex % 9, nCarryIndex / 9") != std::string::npos &&
        carryBody.find("SAFE_DELETE(pGridItem);") != std::string::npos &&
        source_contract::InOrder(carryBody.find("pScene->PrepareCarrySnapshot();"), carryBody.find("pScene->m_pGridInv->Empty();")) &&
        source_contract::InOrder(carryBody.find("pScene->m_pGridInv->AddItem(pGridItem,"), carryBody.find("pScene->RefreshNativeMixCarry();")),
        "Carry snapshot retains alias cleanup, native 63-cell projection, and rejected-visual ownership");
    const auto inventorySource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp");
    const auto inventoryCompat = source_contract::Method(inventorySource,
        "void TMFieldScene::SetVisibleInventory()");
    const auto closePeers = source_contract::Method(inventorySource,
        "void TMFieldScene::CloseInventoryPeers(const SPanel* nextPanel)");
    const auto inventoryTarget = inventoryCompat.find("const bool visible = gambleVisible || !m_pInvenPanel->IsVisible();");
    const auto inventoryClosing = inventoryCompat.find("CloseInventoryPeers();");
    check(source_contract::InOrder(inventoryTarget, inventoryClosing) &&
        source_contract::InOrder(closePeers.find("SetVisibleAutoTrade(0, 0);"), closePeers.find("SetVisibleCargo(0);")) &&
        source_contract::InOrder(closePeers.find("SetVisibleAutoTrade(0, 0);"), closePeers.find("SetVisibleGamble(0, 0);")),
        "Inventory preserves its toggle target and closes AutoTrade before other Carry owners");
    check(inventoryCompat.find("if (gambleVisible && m_pCPanel)") != std::string::npos &&
        source_contract::InOrder(inventoryClosing, inventoryCompat.find("m_pCPanel->SetVisible(0);")),
        "opening Inventory from Gamble hides the character panel");
    check(closePeers.find("panel && panel != nextPanel && panel->IsVisible()") != std::string::npos &&
        closePeers.find("mixIndex <= 6") != std::string::npos &&
        source_contract::InOrder(closePeers.find("shouldClose(GetNativeMixPanel(mixIndex))"),
            closePeers.find("SetVisibleNativeMix(mixIndex, 0);")),
        "the cascade closes each visible artisan through its packet and grid cleanup");
    check(closePeers.find("SetInVisibleInputCoin();") != std::string::npos &&
        closePeers.find("g_pCursor->DetachItem();") != std::string::npos &&
        closePeers.find("SetVisibleTrade(0);") != std::string::npos &&
        closePeers.find("SetVisibleShop(0);") != std::string::npos &&
        closePeers.find("SetVisibleHellGateStore(0);") != std::string::npos &&
        source_contract::InOrder(inventoryClosing, inventoryCompat.find("SetGridState();")),
        "the cascade uses panel cleanup before restoring the plain inventory grid");
    check(inventoryCompat.find("FindControl(TMB_SKILL)") != std::string::npos &&
        inventoryCompat.find("skillButton->SetSelected(m_pSkillPanel && m_pSkillPanel->IsVisible());") != std::string::npos &&
        source_contract::InOrder(inventoryClosing, inventoryCompat.find("m_pInvenPanel->SetVisible(visible);")) &&
        inventoryCompat.find("m_ItemMixClass") == std::string::npos &&
        inventoryCompat.find("m_MissionClass") == std::string::npos,
        "native inventory finalizes its target and skill button without imported mix or mission topology");
    const auto listingSoldHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "int TMFieldScene::OnPacketItemSold(MSG_STANDARDPARM2* pStd)");
    const auto listingSoldPickup = listingSoldHandler.find("->PickupAtItem(0, 0);");
    const auto listingSoldModelClear = listingSoldHandler.find("field_interaction::ClearAutoTradeOffer(");
    check(listingSoldModelClear != std::string::npos &&
        listingSoldHandler.find("pStd->Parm1 == m_stAutoTrade.TargetID") < listingSoldModelClear &&
        listingSoldHandler.find("pStd->Parm2 < autoTradeSlotCount") < listingSoldModelClear &&
        source_contract::InOrder(listingSoldModelClear, listingSoldHandler.find("if (!pGrid)")) &&
        source_contract::InOrder(listingSoldHandler.find("pPrice->SetText(emptyPrice, 0);"), listingSoldPickup) &&
        source_contract::InOrder(listingSoldHandler.find("pPrice->SetVisible(0);"), listingSoldPickup) &&
        source_contract::InOrder(listingSoldHandler.find("pGrid->m_nTradeMoney = 0;"), listingSoldPickup),
        "sold listing clears model independently of optional grids and hides its stale price");
    check(source_contract::InOrder(listingSoldHandler.find("WYD748_CancelAutoTradePurchase(m_pMessageBox, pStd->Parm2);"), listingSoldPickup),
        "sold listing cancels its confirmation even when its visual is already absent");
    const auto listingSoldRelease = listingSoldHandler.find("WYD748_ReleaseAutoTradeItem(pItem);");
    const auto listingSoldCleanup = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "void WYD748_ReleaseAutoTradeItem(SGridControlItem*& pItem)");
    check(listingSoldPickup != std::string::npos && listingSoldRelease != std::string::npos &&
        listingSoldHandler.find("pPanel->IsVisible() == 1") < listingSoldPickup &&
        listingSoldHandler.find("pStd->Parm1 == m_stAutoTrade.TargetID") < listingSoldPickup &&
        listingSoldHandler.find("pStd->Parm2 < autoTradeSlotCount") < listingSoldPickup &&
        listingSoldHandler.find("if (!pItem)\n\t\t\treturn 1;", listingSoldPickup) < listingSoldRelease,
        "sold listing verifies the active shop and treats an already absent visual as a no-op");
    check(listingSoldCleanup.find("SGridControl::m_pLastMouseOverItem == pItem") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_pLastMouseOverItem = nullptr;") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_sLastMouseOverIndex = -1;") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_pLastAttachedItem == pItem") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_pLastAttachedItem = nullptr;") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_pSellItem == pItem") != std::string::npos &&
        listingSoldCleanup.find("SGridControl::m_pSellItem = nullptr;") != std::string::npos,
        "sold listing clears matching hover, drag and sale-dialog aliases before destroying the visual");
    check(listingSoldCleanup.find("g_pCursor && g_pCursor->m_pAttachedItem == pItem") != std::string::npos &&
        listingSoldCleanup.find("g_pCursor->DetachItem();") != std::string::npos &&
        listingSoldHandler.find("g_pCursor->m_pAttachedItem = nullptr;") == std::string::npos,
        "sold listing resets the matching cursor through DetachItem without disrupting unrelated items");
    check(source_contract::InOrder(listingSoldCleanup.find("if (!pItem)\n\t\t\treturn;"),
        listingSoldCleanup.find("SGridControl::m_pLastMouseOverItem == pItem")),
        "empty auto-trade cleanup leaves unrelated interaction state unchanged");
    const auto listingSnapshot = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "int TMFieldScene::OnPacketAutoTrade(MSG_STANDARD* pStd)");
    const auto listingSnapshotRelease = listingSnapshot.find("WYD748_ReleaseAutoTradeItem(pItem);");
    check(source_contract::InOrder(listingSnapshot.find("WYD748_CancelAutoTradePurchase(m_pMessageBox);"),
        listingSnapshot.find("memcpy(&m_stAutoTrade, pAutoTrade, sizeof(m_stAutoTrade));")),
        "new shop snapshot cancels confirmation before replacing selected offer data");
    check(listingSnapshotRelease != std::string::npos &&
        listingSnapshot.find("pGrid->PickupAtItem(0, 0);") < listingSnapshotRelease &&
        source_contract::InOrder(listingSnapshotRelease, listingSnapshot.find("auto pstItem = new STRUCT_ITEM();")) &&
        listingSnapshot.find("delete pItem;") == std::string::npos &&
        listingSnapshot.find("g_pCursor->m_pAttachedItem = nullptr;") == std::string::npos,
        "auto-trade snapshot releases previous interaction aliases before allocating replacement visuals");
    const auto listingClose = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "void TMFieldScene::SetVisibleAutoTrade(int bShow, int bCargo)");
    const auto equipmentState = source_contract::Method(inventorySource,
        "void TMFieldScene::SetEquipGridState(int bDefault)");
    check(source_contract::Before(listingClose, "m_pGridInv->m_eGridType = TMEGRIDTYPE::GRID_TRADEINV2;",
            "SetEquipGridState(0);") &&
        source_contract::Before(listingClose, "m_pGridInv->m_eGridType = TMEGRIDTYPE::GRID_DEFAULT;",
            "SetEquipGridState(1);") &&
        equipmentState.find("m_pGridMantua->m_eGridType = TMEGRIDTYPE::GRID_TRADENONE;") != std::string::npos,
        "auto trade shares the equipment lock and restores normal slots while Mantua stays locked");
    const auto nativeListingCloseRelease = listingClose.find("WYD748_ReleaseAutoTradeItem(pItem);");
    check(source_contract::InOrder(listingClose.find("if (!bShow)\n\t\tWYD748_CancelAutoTradePurchase(m_pMessageBox);"),
        listingClose.find("if (!m_pControlContainer || !m_pAutoTrade)")),
        "closing the shop cancels purchase before optional-control early returns");
    check(nativeListingCloseRelease != std::string::npos &&
        listingClose.find("WYD748_ReleaseAutoTradeItem(pItem);", nativeListingCloseRelease + 1) == std::string::npos &&
        listingClose.find("for (int slot = 0; slot < 12; ++slot)") < nativeListingCloseRelease &&
        listingClose.find("SAFE_DELETE(pItem);") == std::string::npos &&
        listingClose.find("g_pCursor->m_pAttachedItem = nullptr;") == std::string::npos,
        "the auto-trade close path releases matching interaction aliases through the shared cleanup");
    const auto prepareStart = controlSource.find("auto pATradeTitle = (SText*)m_pControlContainer->FindControl(TMT_ATRADE_TITLE);");
    const auto prepareEnd = controlSource.find("SetVisibleAutoTrade(1, 1);", prepareStart);
    const auto prepareBody = prepareStart != std::string::npos && prepareEnd != std::string::npos
        ? controlSource.substr(prepareStart, prepareEnd - prepareStart) : std::string{};
    const auto prepareRelease = prepareBody.find("WYD748_ReleaseAutoTradeItem(pAutoTradeItem);");
    check(prepareRelease != std::string::npos &&
        prepareBody.find("const int autoTradeSlotCount = 12;") < prepareRelease &&
        prepareBody.find("pAutoTradeGrid->PickupAtItem(0, 0);") < prepareRelease &&
        prepareBody.find("pCargoItem->m_GCObj.dwColor = -1;") < prepareRelease &&
        prepareBody.find("delete pAutoTradeItem;") == std::string::npos &&
        prepareBody.find("g_pCursor->m_pAttachedItem = nullptr;") == std::string::npos,
        "seller preparation releases all listing aliases after restoring cargo highlighting");
    const auto priceStart = controlSource.find("constexpr int kNativeAutoTradeSlots = 12;");
    // coin_input::Validate maps an invalid mode-4 price to these rejections.
    const auto priceGuard = controlSource.find(
        "case coin_input::Rejection::AutoTradeNonPositive:\n\t\t\tcase coin_input::Rejection::AutoTradeAboveLimit:");
    const auto priceGuardEnd = controlSource.find("switch (m_nCoinMsgType)", priceGuard);
    const auto priceGuardBody = priceGuard != std::string::npos && priceGuardEnd != std::string::npos
        ? controlSource.substr(priceGuard, priceGuardEnd - priceGuard) : std::string{};
    check(!priceGuardBody.empty() && source_contract::InOrder(priceGuardEnd, priceStart) &&
        priceGuardBody.find("if (nInputValue <= 0)") != std::string::npos &&
        priceGuardBody.find("g_pMessageStringTable[34]") != std::string::npos &&
        priceGuardBody.find("g_pMessageStringTable[143]") != std::string::npos &&
        priceGuardBody.find("SetFocusedControl(pInputText);") != std::string::npos &&
        priceGuardBody.find("return 1;") != std::string::npos,
        "invalid shop price keeps the prompt focused and returns before reserving cargo or an offer slot");
    const auto coinScan = controlSource.find("coin_input::ScanAndSanitize(inputText, inputTextLen)");
    const auto coinParse = controlSource.find("_atoi64(pInputText->GetText())", coinScan);
    const auto coinValidate = controlSource.find("coin_input::Validate(m_nCoinMsgType", coinParse);
    const auto coinAction = controlSource.find("switch (m_nCoinMsgType)", coinValidate);
    check(coinScan != std::string::npos && coinParse != std::string::npos &&
        coinValidate != std::string::npos && coinAction != std::string::npos &&
        coinAction == priceGuardEnd,
        "coin input scans, parses and validates before any mode action");
    const auto cargoSelection = controlSource.find("pCargoItem = GetAutoTradePriceItem();");
    const auto cargoPayloadGuard = controlSource.find("if (!pCargoItem || !pCargoItem->m_pItem)", cargoSelection);
    const auto cancelPrice = controlSource.find("SetInVisibleInputCoin();", cargoPayloadGuard);
    check(source_contract::InOrder(cargoSelection, cargoPayloadGuard) &&
        source_contract::InOrder(cargoPayloadGuard, cancelPrice) &&
        source_contract::InOrder(cancelPrice, coinScan) &&
        source_contract::InOrder(priceStart, controlSource.find("const STRUCT_ITEM selectedItem = *pCargoItem->m_pItem;", priceStart)),
        "seller offer preparation cancels a stale cargo selection before validating the price or copying the item");
    const auto publishBody = source_contract::Method(controlSource, "ExtractedFlow TMFieldScene::OnAutoTradeRun(int& extractedResult)");
    check(source_contract::Before(controlSource, "if (idwControlID == 667)", "OnAutoTradeRun(extractedResult)") &&
        source_contract::Before(publishBody, "if (!field_interaction::HasAutoTradeOffers(m_stAutoTrade.Item))",
            "SendOneMessage(reinterpret_cast<char*>(&m_stAutoTrade), sizeof(m_stAutoTrade));") &&
        publishBody.find("i < 10") == std::string::npos,
        "shop publication checks the complete wire item array before sending");
    const auto buyHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "void TMFieldScene::SendReqBuy(unsigned int dwControlID)");
    check(buyHandler.find("field_interaction::AutoTradeSlotIndex(dwControlID)") != std::string::npos &&
        source_contract::InOrder(buyHandler.find("if (slot < 0"), buyHandler.find("m_pGridAutoTrade[slot]")) &&
        buyHandler.find("!m_pMyHuman || !m_pAutoTrade || !m_pAutoTrade->IsVisible()") != std::string::npos &&
        source_contract::InOrder(buyHandler.find("grid->GetAtItem(0, 0)"), buyHandler.find("MSG_ReqBuy stReqBuy{};")) &&
        buyHandler.find("stReqBuy.Price = m_stAutoTrade.TradeMoney[slot];") != std::string::npos &&
        buyHandler.find("dwControlID - 653") == std::string::npos,
        "purchase sender rejects invalid control, absent scene and missing listing before reading arrays");
    const auto cancelBody = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp"),
        "void WYD748_CancelAutoTradePurchase(SMessageBox* dialog, int invalidatedSlot)");
    check(cancelBody.find("if (!dialog || !field_interaction::ShouldCancelAutoTradePurchase(") != std::string::npos &&
        cancelBody.find("dialog->m_dwMessage = static_cast<unsigned int>(-1);") != std::string::npos &&
        cancelBody.find("dialog->m_dwArg = 0;") != std::string::npos &&
        cancelBody.find("if (dialog->IsVisible())\n\t\t\tdialog->SetVisible(0);") != std::string::npos,
        "purchase invalidation clears stale callback data without stealing focus from unrelated hidden dialogs");
    const auto dropHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp"),
        "int TMFieldScene::OnPacketCNFDropItem(MSG_CNFDropItem* pMsg)");
    const auto dropRelease = dropHandler.find("SAFE_DELETE(pGridItem);");
    const auto dropHumanGuard = dropHandler.find("if (!m_pMyHuman)\n\t\treturn 1;");
    const auto dropFamiliar = dropHandler.find("m_pMyHuman->SetFamiliarItem(");
    check(!dropHandler.empty() && dropRelease != std::string::npos &&
        dropHumanGuard != std::string::npos && dropFamiliar != std::string::npos &&
        dropHandler.find("memset(&g_pObjectManager->m_stMobData.Equip[pMsg->SourPos]") < dropRelease &&
        dropHandler.find("memset(&g_pObjectManager->m_stMobData.Carry[pMsg->SourPos]") < dropRelease &&
        dropHandler.find("memset(&g_pObjectManager->m_stItemCargo[pMsg->SourPos]") < dropRelease &&
        dropRelease < dropHumanGuard && dropHumanGuard < dropFamiliar &&
        dropHandler.find("if (g_pCursor)\n\t\tg_pCursor->DetachItem();") < dropRelease,
        "confirmed drop commits model and releases visual before requiring a local human");
    const auto dropCleanup = dropRelease != std::string::npos
        ? dropHandler.substr(0, dropRelease) : std::string{};
    check(dropCleanup.find("SGridControl::m_pLastMouseOverItem == pGridItem") != std::string::npos &&
        dropCleanup.find("SGridControl::m_pLastMouseOverItem = nullptr;") != std::string::npos &&
        dropCleanup.find("SGridControl::m_sLastMouseOverIndex = -1;") != std::string::npos &&
        dropCleanup.find("SGridControl::m_pLastAttachedItem == pGridItem") != std::string::npos &&
        dropCleanup.find("SGridControl::m_pLastAttachedItem = nullptr;") != std::string::npos &&
        dropCleanup.find("SGridControl::m_pSellItem == pGridItem") != std::string::npos &&
        dropCleanup.find("SGridControl::m_pSellItem = nullptr;") != std::string::npos,
        "confirmed drop clears hover, drag and sell aliases before destroying the grid item");
    const auto saleHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp"),
        "int TMFieldScene::OnPacketSell(MSG_STANDARD* pStd)");
    const auto salePrice = saleHandler.find("native_sale_price::Calculate(catalogPrice)");
    const auto saleCredit = saleHandler.find("coin_input::AddGold(g_pObjectManager->m_stMobData.Coin, static_cast<unsigned int>(nPrice));");
    check(salePrice != std::string::npos && saleCredit != std::string::npos &&
        saleHandler.find("itemIndex > 0 && itemIndex < MAX_ITEMLIST") < salePrice &&
        salePrice < saleCredit && saleHandler.find("(float)") == std::string::npos &&
        saleHandler.find("native_sale_quote::Calculate") == std::string::npos,
        "legacy sale uses bounded native integer arithmetic without quote-only overrides or float32 rounding");
    const auto salePickup = saleHandler.find("pGridDest[pSell->MyPos]->PickupItem(0, 0)");
    check(!saleHandler.empty() && salePickup != std::string::npos &&
        saleHandler.find("!g_pObjectManager") < salePickup &&
        saleHandler.find("pSell->MyType < 0 || pSell->MyType > 1") < salePickup &&
        saleHandler.find("pSell->MyPos < 0") < salePickup &&
        saleHandler.find("pSell->MyPos >= MAX_EQUIPITEM") < salePickup &&
        saleHandler.find("pSell->MyPos >= MAX_CARRY") < salePickup &&
        saleHandler.find("m_pGridHellStore &&") < salePickup &&
        saleHandler.find("m_pGridShop &&") < salePickup &&
        saleHandler.find("if (pGridDest[pSell->MyPos])") < salePickup,
        "legacy sale bounds slots and tolerates absent merchant and equipment grids");
    const auto saleRelease = saleHandler.find("SAFE_DELETE(pDestItem);");
    const auto saleCleanup = saleRelease != std::string::npos
        ? saleHandler.substr(0, saleRelease) : std::string{};
    check(!saleCleanup.empty() &&
        saleCleanup.find("SGridControl::m_pLastMouseOverItem == pDestItem") != std::string::npos &&
        saleCleanup.find("SGridControl::m_pLastMouseOverItem = nullptr;") != std::string::npos &&
        saleCleanup.find("SGridControl::m_sLastMouseOverIndex = -1;") != std::string::npos &&
        saleCleanup.find("SGridControl::m_pLastAttachedItem == pDestItem") != std::string::npos &&
        saleCleanup.find("SGridControl::m_pLastAttachedItem = nullptr;") != std::string::npos &&
        saleCleanup.find("SGridControl::m_pSellItem == pDestItem") != std::string::npos &&
        saleCleanup.find("SGridControl::m_pSellItem = nullptr;") != std::string::npos &&
        saleCleanup.find("g_pCursor && g_pCursor->m_pAttachedItem == pDestItem") != std::string::npos &&
        saleCleanup.find("g_pCursor->DetachItem();") != std::string::npos,
        "legacy sale clears matching interaction aliases before deleting the detached visual");
    check(!saleHandler.empty() && saleRelease != std::string::npos &&
        saleHandler.find("const bool hasItem = pDestItem->m_pItem != nullptr;") < saleRelease &&
        saleHandler.find("if (!hasItem)", saleRelease) != std::string::npos &&
        saleHandler.find("if (m_pMyHuman)\n\t\tUpdateMyHuman();") != std::string::npos,
        "legacy sale releases an incomplete visual without crediting gold or requiring a renderer");
    const auto appearanceRefresh = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp"),
        "void TMFieldScene::UpdateMyHuman()");
    check(!appearanceRefresh.empty(), "native appearance refresh source boundary is available");
    const SANC_INFO refinementFixture{
        0, 1, 2, 3, 4, 5, 0x80, 0xff,
        8, 9, 10, 11, 12, 13, 0xfe, 0x81
    };
    const unsigned char refinementBytes[]{
        0, 1, 2, 3, 4, 5, 0x80, 0xff,
        8, 9, 10, 11, 12, 13, 0xfe, 0x81
    };
    check(std::memcmp(&refinementFixture, refinementBytes, sizeof(refinementFixture)) == 0,
        "refinement snapshot retains native byte order and unsigned high-bit values");
    const auto sancRefresh = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp"),
        "void TMFieldScene::SetSanc()");
    check(sancRefresh.find("m_nMySanc = BASE_GetItemSanc(&g_pObjectManager->m_stMobData.Equip[4]);")
        != std::string::npos,
        "scene refinement refresh uses equipment slot four as native 0x00480c25 does");
    const HUMAN_LOOKINFO originalCostumeLook{
        -32768, 32767, -1, 123, 321, 456, 789, 1234,
        2345, 3456, 4567, 5678, -222, 777, -333, 888
    };
    struct BaseCostumeFixture { int index; short face; short body; };
    // Expected values are the immediate words written by native 004fb34a.
    const BaseCostumeFixture baseCostumes[]{
        {4153, 29, 30}, {4154, 12, 36}, {4155, 36, 36}, {4156, 16, 16}
    };
    for (const auto& fixture : baseCostumes) {
        for (const unsigned int seed : {0u, 1u, 0x7fu, 0x80u, 0xffu}) {
            auto look = originalCostumeLook;
            auto refinement = refinementFixture;
            refinement.Sanc6 = static_cast<unsigned char>(seed);
            refinement.Sanc7 = static_cast<unsigned char>(seed ^ 0xffu);
            refinement.Legend6 = static_cast<unsigned char>(seed ^ 0x55u);
            refinement.Legend7 = static_cast<unsigned char>(seed ^ 0xaau);
            const HUMAN_LOOKINFO expectedLook{
                fixture.face, 0, fixture.body, 123, fixture.body, 0,
                fixture.body, 0, fixture.body, 0, fixture.body, 0,
                -222, 777, -333, 888
            };
            const SANC_INFO expectedRefinement{
                0, 0, 0, 0, 0, 0, refinement.Sanc6, refinement.Sanc7,
                0, 0, 0, 0, 0, 0, refinement.Legend6, refinement.Legend7
            };
            check(base_costume748::ApplyLook(fixture.index, look, refinement) &&
                std::memcmp(&look, &expectedLook, sizeof(look)) == 0,
                "base costume applies native look words and preserves helmet skin and weapons");
            check(std::memcmp(&refinement, &expectedRefinement, sizeof(refinement)) == 0,
                "base costume clears only the first six refinement and grade bytes");
            base_costume748::ApplyLook(fixture.index, look, refinement);
            check(std::memcmp(&look, &expectedLook, sizeof(look)) == 0 &&
                std::memcmp(&refinement, &expectedRefinement, sizeof(refinement)) == 0,
                "repeated base costume initialization retains the same native post-selection state");
        }
    }
    for (const int index : {-32768, -1, 0, 57, 4150, 4151, 4152, 4157, 4200, 4300,
                            6301, 32767, 4153 | 0x4000, 4153 + 0x1000}) {
        auto look = originalCostumeLook;
        auto refinement = refinementFixture;
        check(!base_costume748::ApplyLook(index, look, refinement),
            "base costume post-processing rejects unrelated IDs without masked aliases");
        check(std::memcmp(&look, &originalCostumeLook, sizeof(look)) == 0 &&
            std::memcmp(&refinement, &refinementFixture, sizeof(refinement)) == 0,
            "unrelated costumes preserve every look and refinement byte");
    }
    const auto humanInitBody = source_contract::Method(humanSource, "int TMHuman::InitObject()");
    const auto humanInitEnd = humanInitBody.find("SAFE_DELETE(m_pSkinMesh);");
    const auto humanInitPrefix = humanInitEnd != std::string::npos
        ? humanInitBody.substr(0, humanInitEnd) : std::string{};
    const auto costumeCatalog = humanInitPrefix.find("int nCos = costume748::Select(m_sCostume, m_nSkinMeshType);");
    const auto costumeType = humanInitPrefix.find("nCos = SetHumanCostume();", costumeCatalog);
    const auto costumeLook = humanInitPrefix.find(
        "base_costume748::ApplyLook(m_sCostume, m_stLookInfo, m_stSancInfo);", costumeType);
    check(!humanInitPrefix.empty() && costumeCatalog != std::string::npos &&
        costumeType != std::string::npos && costumeLook != std::string::npos &&
        costumeCatalog < costumeType && costumeType < costumeLook &&
        source_contract::Lacks(humanInitPrefix, "m_stLookInfo.CoatSkin = g_pItemList[m_sCostume].nIndexTexture;"),
        "human initialization applies base costume look after catalog/type selection before skin replacement");

    const SANC_INFO packetRefinement{9, 8, 7, 6, 5, 4, 3, 2, 1, 2, 3, 4, 5, 6, 7, 8};
    for (const auto firstByte : {0u, 1u, 0x80u, 0xffu}) {
        for (const short head : {short{0}, short{31}, short{32}, short{33}}) {
            auto active = refinementFixture;
            active.Sanc0 = static_cast<unsigned char>(firstByte);
            AppearanceRefreshMob mob{{{head}}, packetRefinement};
            AppearanceRefreshHuman human{active, packetRefinement, 0};
            appearance_refinement::Rebuild(human, mob);
            const auto& expected = firstByte != 0 && head != 32 ? active : packetRefinement;
            check(std::memcmp(&human.m_stSancInfo, &expected, sizeof(expected)) == 0,
                "appearance refresh preserves active refinement only under the native gate");
            check(human.rebuilds == 1 &&
                std::memcmp(&human.m_stOldSancInfo, &packetRefinement, sizeof(packetRefinement)) == 0,
                "appearance refresh rebuilds once and retains fresh packet-state shadow cache");
        }
    }
    AppearanceRefreshMob repeatMob{{{31}}, packetRefinement};
    AppearanceRefreshHuman repeatHuman{packetRefinement, refinementFixture, 0};
    repeatHuman.m_stSancInfo.Sanc0 = 0; // Initialization may clear active costume/shadow refinement.
    appearance_refinement::Rebuild(repeatHuman, repeatMob);
    check(std::memcmp(&repeatHuman.m_stSancInfo, &packetRefinement, sizeof(packetRefinement)) == 0,
        "cleared active refinement does not restore a stale costume or shadow cache");
    const auto repeatedActive = repeatHuman.m_stSancInfo;
    repeatMob.refinement = refinementFixture;
    appearance_refinement::Rebuild(repeatHuman, repeatMob);
    check(repeatHuman.rebuilds == 2 &&
        std::memcmp(&repeatHuman.m_stSancInfo, &repeatedActive, sizeof(repeatedActive)) == 0 &&
        std::memcmp(&repeatHuman.m_stOldSancInfo, &refinementFixture, sizeof(refinementFixture)) == 0,
        "repeated refresh preserves current active state while advancing the shadow cache");
    check(appearanceRefresh.find("m_stOldSancInfo") == std::string::npos,
        "appearance wrapper does not use the shadow cache as its active snapshot");
    // The shared production helper protects snapshot/rebuild/restore semantics;
    // remaining source checks protect order, not complete callee/rendering parity.
    const char* appearanceSteps[] = {
        "appearance_refinement::Rebuild(*m_pMyHuman, *pMobData);",
        "m_pMyHuman->SetCharHeight(fCon);",
        "m_pMyHuman->SetRace(pMobData->Equip[0].sIndex);",
        "BASE_GetItemAbility(&pMobData->Equip[6], 21);",
        "if (nWeaponTypeL == 41)",
        "m_pMyHuman->m_stLookInfo.RightMesh = m_pMyHuman->m_stLookInfo.LeftMesh;",
        "m_pMyHuman->m_stLookInfo.RightSkin = m_pMyHuman->m_stLookInfo.LeftSkin;",
        "m_pMyHuman->m_stSancInfo.Sanc6 = m_pMyHuman->m_stSancInfo.Sanc7;",
        "m_pMyHuman->m_stSancInfo.Legend6 = m_pMyHuman->m_stSancInfo.Legend7;",
        "m_pMyHuman->InitObject();",
        "m_pMyHuman->CheckWeapon(pMobData->Equip[6].sIndex, pMobData->Equip[7].sIndex);",
        "m_pMyHuman->InitAngle(0.0f, m_pMyHuman->m_fAngle, 0.0f);",
        "m_pMyHuman->CheckAffect();",
        "SetSanc();"
    };
    std::size_t appearanceOffset = 0;
    for (const auto* step : appearanceSteps) {
        const auto position = appearanceRefresh.find(step, appearanceOffset);
        check(position != std::string::npos, "appearance refresh retains the native wrapper step order");
        if (position != std::string::npos)
            appearanceOffset = position + std::strlen(step);
    }
    const auto swapHandler = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp"),
        "int TMFieldScene::OnPacketSwapItem(MSG_STANDARD* pStd)");
    const auto resolveModel = swapHandler.find("STRUCT_ITEM* sourceModel = modelItem(");
    const auto firstPickup = swapHandler.find("pSrcGrid->PickupItem(0, 0);");
    const auto modelCommit = swapHandler.find("ApplyConfirmedItemSwap(*sourceModel, *destinationModel);");
    const auto restoreVisual = swapHandler.find("restoreMissingVisual(pSrcGrid", modelCommit);
    const auto restoreDestination = swapHandler.find("restoreMissingVisual(pDestGrid", restoreVisual);
    const auto updateHuman = swapHandler.find("UpdateMyHuman();");
    check(!swapHandler.empty() && resolveModel != std::string::npos &&
        firstPickup != std::string::npos && modelCommit != std::string::npos &&
        restoreVisual != std::string::npos && restoreDestination != std::string::npos &&
        updateHuman != std::string::npos && resolveModel < firstPickup &&
        firstPickup < modelCommit && modelCommit < restoreVisual &&
        restoreVisual < restoreDestination && restoreDestination < updateHuman &&
        swapHandler.find("if (!grid->GetAtItem(cellX, cellY))") != std::string::npos &&
        swapHandler.find("grid->SetItemOnGrid(model, cellX, cellY);") != std::string::npos &&
        swapHandler.find("memset(&g_pObjectManager->m_stMobData.Equip[pSwapItem->") == std::string::npos &&
        swapHandler.find("memcpy(&g_pObjectManager->m_stMobData.Carry[pSwapItem->") == std::string::npos &&
        swapHandler.find("if (pSrcGrid)\n\t\t\tpSrcItem = pSrcGrid->PickupItem(0, 0);") != std::string::npos &&
        swapHandler.find("if (pDestGrid)\n\t\t\tpDestItem = pDestGrid->PickupItem(0, 0);") != std::string::npos,
        "confirmed swap commits model items independently of optional equipment grids");
    check(swapHandler.find("pSwapItem->SourType == kSwapPlaceEquip && pSwapItem->SourPos == 14") != std::string::npos,
        "Carry/Cargo slot 14 cannot be mistaken for the equipment mount slot");
    const auto releaseStart = swapHandler.find("auto releaseRejectedVisual =");
    const auto releaseEnd = swapHandler.find("if (!pSwapItem->SourType)", releaseStart);
    const auto releaseBody = releaseStart != std::string::npos && releaseEnd != std::string::npos
        ? swapHandler.substr(releaseStart, releaseEnd - releaseStart) : std::string{};
    check(!releaseBody.empty() &&
        releaseBody.find("m_pLastMouseOverItem == item") != std::string::npos &&
        releaseBody.find("m_pLastAttachedItem == item") != std::string::npos &&
        releaseBody.find("m_pSellItem == item") != std::string::npos &&
        releaseBody.find("m_pAttachedItem == item") != std::string::npos &&
        releaseBody.find("SAFE_DELETE(item);") != std::string::npos &&
        swapHandler.find("SAFE_DELETE(pSrcItem)") == std::string::npos &&
        swapHandler.find("SAFE_DELETE(pDestItem)") == std::string::npos,
        "rejected swap visuals clear hover, sell and cursor aliases before deletion");
    check(source_contract::Before(swapHandler, "if (pSrcItem && !pSrcItem->m_pItem)",
            "pSrcItem->m_pItem->sIndex") &&
        source_contract::Before(swapHandler, "if (pDestItem && !pDestItem->m_pItem)",
            "pDestItem->m_pItem->sIndex") &&
        source_contract::Before(swapHandler, "releaseRejectedVisual(pSrcItem);", "ApplyConfirmedItemSwap(") &&
        source_contract::Before(swapHandler, "releaseRejectedVisual(pDestItem);", "ApplyConfirmedItemSwap("),
        "a detached icon without a payload is released before the confirmed swap and repaired from the cache");
    const auto inventoryConfirmations = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp");
    for (const auto* method : {"int TMFieldScene::OnPacketUpdateCargoCoin(MSG_STANDARDPARM* pStd)",
             "int TMFieldScene::OnPacketDeposit(MSG_STANDARD* pStd)",
             "int TMFieldScene::OnPacketWithdraw(MSG_STANDARD* pStd)"})
    {
        const auto confirmation = source_contract::Method(inventoryConfirmations, method);
        check(source_contract::Before(confirmation, "if (!pStd || !g_pObjectManager)",
                "g_pObjectManager->m_nCargoCoin"),
            "cargo money requires the packet and local owner before mutation");
    }
    const auto quitConfirmation = source_contract::Method(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp"),
        "int TMFieldScene::OnPacketDelayQuit(MSG_SysQuit* pStd)");
    check(source_contract::Before(quitConfirmation, "if (g_pApp &&", "PostMessage(g_pApp->m_hWnd") &&
        source_contract::Before(quitConfirmation, "PostMessage(g_pApp->m_hWnd", "return 1;"),
        "the quit acknowledgment belongs to the field and closes only when the application exists");
    const auto splitStart = controlSource.find("case 12:\n\t\t\t{");
    const auto splitEnd = controlSource.find("m_pControlContainer->SetFocusedControl(0);", splitStart);
    const auto splitHandler = splitStart != std::string::npos && splitEnd != std::string::npos
        ? controlSource.substr(splitStart, splitEnd - splitStart) : std::string{};
    const auto splitOwned = splitHandler.find("field_interaction::FindOwnedItem(");
    const auto splitAmount = splitHandler.find("BASE_GetItemAmount(pSplitItem->m_pItem)");
    const auto splitGuard = splitHandler.find("if (!pSplitItem || !pSplitItem->m_pItem ||");
    check(!splitHandler.empty() && splitOwned != std::string::npos && splitGuard != std::string::npos &&
        splitAmount != std::string::npos && splitOwned < splitGuard && splitGuard < splitAmount &&
        splitHandler.find("pSplitItem->m_pGridControl != m_pGridInv") < splitAmount &&
        splitHandler.find("SGridControl::m_pSellItem->") == std::string::npos,
        "split dialog does not dereference an item invalidated by swap cleanup");
    const auto splitQuantityGuard = splitHandler.find("!field_interaction::IsValidStackSplitQuantity(");
    const auto splitSend = splitHandler.find("SendPacket(");
    const auto splitSlotGuard = splitHandler.find("GetCarrySplitSlot(pSplitItem)");
    check(source_contract::InOrder(splitGuard, splitSlotGuard) && source_contract::InOrder(splitSlotGuard, splitQuantityGuard) &&
        source_contract::InOrder(splitQuantityGuard, splitSend) &&
        splitHandler.find("stPacket.Parm1 = slot;") < splitSend &&
        splitHandler.find("SetInVisibleInputCoin();", splitSend) != std::string::npos &&
        splitHandler.find("PickupItem(") == std::string::npos,
        "split rechecks slot ownership and quantity before sending without changing inventory");
    const auto splitEligibility = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp"),
        "int TMFieldScene::GetCarrySplitSlot(const SGridControlItem* item)");
    check(splitEligibility.find("!server_sale_quote::UnitStack(index)") != std::string::npos,
        "the split prompt opens only for items in the server stack list");
    const auto closeSplit = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp"),
        "void TMFieldScene::SetInVisibleInputCoin()");
    check(!closeSplit.empty() && closeSplit.find("if (m_nCoinMsgType == 12)") != std::string::npos &&
        source_contract::InOrder(closeSplit.find("field_interaction::FindOwnedItem("), closeSplit.find("pSplitItem->m_GCObj.dwColor")) &&
        closeSplit.find("SGridControl::m_pSellItem = nullptr;") != std::string::npos &&
        closeSplit.find("IsNativeMixCarryReserved(slot) ? 0xFFFF0000 : 0xFFFFFFFF") != std::string::npos &&
        closeSplit.find("m_nCoinMsgType = -1;") != std::string::npos,
        "closing a split clears its mode and alias and restores only a live item highlight");
    const auto fieldUi = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp");
    const auto mountHud = source_contract::Method(fieldUi, "void TMFieldScene::UpdateMountHealthUI()");
    const auto compatScore = source_contract::Method(fieldUi, "void TMFieldScene::UpdateCompatScoreUI()");
    const auto compatInit = source_contract::Method(fieldUi,
        "int TMFieldScene::InitializeCompatFieldScene()");
    check(compatInit.find("FindControl(TMT_CURRENT_MHP)") != std::string::npos &&
        compatInit.find("FindControl(TMT_MAX_MHP)") != std::string::npos &&
        compatInit.find("FindControl(TMP_MHP_PROGRESS)") != std::string::npos &&
        compatInit.find("FindControl(TMP_MHP_PROGRESS_TR)") != std::string::npos &&
        compatScore.find("UpdateMountHealthUI();") != std::string::npos &&
        mountHud.find("{m_pMHPBar, m_pMHPBarT}") != std::string::npos &&
        mountHud.find("resource_ui::Project(bar, current, maximum);") != std::string::npos &&
        mountHud.find("updateText(m_pCurrentMHPText, current);") != std::string::npos &&
        mountHud.find("updateText(m_pMaxMHPText, maximum);") != std::string::npos,
        "compact HUD projects both mount bars and labels on initial and refreshed scores");
    const auto fieldTerrain = compatInit.find("if (!ground->LoadTileMap(szMapPath))");
    const auto fieldMiniMap = compatInit.find("m_pGround->SetMiniMapData();", fieldTerrain);
    check(fieldTerrain != std::string::npos && fieldMiniMap != std::string::npos &&
        compatInit.substr(fieldTerrain, fieldMiniMap - fieldTerrain).find("return 0;") != std::string::npos,
        "field initialization stops before using an invalid terrain");
    const auto deleteConfirm = dialogSource.find("case 740:");
    const auto sellConfirm = dialogSource.find("case 890:", deleteConfirm);
    const auto deleteHandler = deleteConfirm != std::string::npos && sellConfirm != std::string::npos
        ? dialogSource.substr(deleteConfirm, sellConfirm - deleteConfirm) : std::string{};
    check(!deleteHandler.empty() &&
        deleteHandler.find("!pSellItem ||") != std::string::npos &&
        deleteHandler.find("MSG_DeleteItem_Opcode") != std::string::npos &&
        deleteHandler.find("PickupAtItem(") == std::string::npos &&
        source_contract::InOrder(deleteHandler.find("SendPacket("), deleteHandler.find("m_pSellItem = nullptr;")),
        "delete confirmation retains the grid-owned item until the server sends its authoritative slot");
	const auto sellEnd = dialogSource.find("case 88:", sellConfirm);
	const auto sellHandler = sellConfirm != std::string::npos && sellEnd != std::string::npos
		? dialogSource.substr(sellConfirm, sellEnd - sellConfirm) : std::string{};
	check(!sellHandler.empty() &&
		sellHandler.find("GetCarrySlotForCell(pSellItem->m_pGridControl") != std::string::npos &&
		sellHandler.find("sDestType == 1") != std::string::npos &&
		sellHandler.find("? m_pGridHellStore : m_pGridShop") != std::string::npos &&
		sellHandler.find("saleGrid->m_dwMerchantID") != std::string::npos,
		"shop sell confirmation sends the native Carry slot and visible merchant");

    // SGridControl is split by responsibility; each checked range stays inside one method.
    const auto gridSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp") +
        LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp") +
        LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp") +
        LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp") +
        LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp");
    // OnMouseEvent hands the shift-click split prompt to its own helper; an early
    // "return 0;" there is written as the equivalent ExtractedFlow return.
    const auto splitPrompt = source_contract::Method(gridSource,
        "ExtractedFlow SGridControl::OnShiftLeftButtonDown(int& bPtInRect, int& nCellX, int& nCellY, TMFieldScene*& pFScene, int& extractedResult)");
    const std::string splitReturnZero = "\n\t\t{ extractedResult = 0; return ExtractedFlow::Return; }";
    const auto mouseGrid = source_contract::Method(gridSource,
        "int SGridControl::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(mouseGrid, "if (bPtInRect && pFScene && this == pFScene->m_pGridInv",
        "OnShiftLeftButtonDown(") && source_contract::Before(mouseGrid, "OnShiftLeftButtonDown(", "OnLeftButtonDown("),
        "shift-click split prompt is routed by the clicked Carry grid before purchase handling");
    const auto splitControlsGuard = splitPrompt.find("if (!pText || !pEdit || !pInputGold)" + splitReturnZero);
    const auto openSplitEligibility = splitPrompt.find("GetCarrySplitSlot(pItem) < 0 || BASE_GetItemAmount(");
    check(!splitPrompt.empty() && splitControlsGuard != std::string::npos &&
        source_contract::InOrder(splitPrompt.find("if (!pFScene || !pFScene->m_pControlContainer)"), splitPrompt.find("SelectItem(")) &&
        source_contract::InOrder(openSplitEligibility, splitPrompt.find("pItem->m_GCObj.dwColor =")) &&
        source_contract::InOrder(openSplitEligibility, splitPrompt.find("SetFocusedControl(pEdit)")) &&
        source_contract::InOrder(splitControlsGuard, splitPrompt.find("pItem->m_GCObj.dwColor =")) &&
        source_contract::InOrder(splitControlsGuard, splitPrompt.find("m_nCoinMsgType = 12;")) &&
        source_contract::InOrder(splitControlsGuard, splitPrompt.find("SGridControl::m_pSellItem = pItem;")) &&
        source_contract::InOrder(splitControlsGuard, splitPrompt.find("pText->SetText(")),
        "split prompt rejects missing controls before reserving or dereferencing dialog state");
    const auto splitSelection = splitPrompt.find("SelectItem(");
    const auto splitHitGuard = splitPrompt.find("if (!bPtInRect || this != pFScene->m_pGridInv || m_eGridType != TMEGRIDTYPE::GRID_DEFAULT)" + splitReturnZero);
    const auto splitBusyGuard = splitPrompt.find("if (pInputGold->IsVisible())" + splitReturnZero);
    check(splitSelection != std::string::npos && splitHitGuard != std::string::npos &&
        splitHitGuard < splitSelection,
        "broadcast shift-click cannot select a split source outside the Carry grid");
    check(splitSelection != std::string::npos && splitBusyGuard != std::string::npos &&
        splitControlsGuard < splitBusyGuard && splitBusyGuard < splitSelection,
        "split entry preserves selection and pending intent while the shared prompt is open");
    // TradeItem delegates the auto-trade price prompt to its own helper.
    const auto pricePrompt = source_contract::Method(gridSource,
        "int SGridControl::TradeItemOnTradeInv2(int& nCellX, int& nCellY, TMFieldScene*& pFScene)");
    const auto priceControlsGuard = pricePrompt.find("if (!pText || !pEdit)\n\t\t\t\treturn 1;");
    const auto priceSlotGuard = pricePrompt.find("if (cargoSlot < 0)\n\t\t\t\treturn 1;");
    check(gridSource.find("if (m_eGridType == TMEGRIDTYPE::GRID_TRADEINV2)\n\t{\n\t\treturn TradeItemOnTradeInv2(nCellX, nCellY, pFScene);")
        != std::string::npos, "trade item routes the auto-trade price prompt to its helper");
    check(!pricePrompt.empty() && priceControlsGuard != std::string::npos && priceSlotGuard != std::string::npos &&
        priceControlsGuard < priceSlotGuard &&
        source_contract::InOrder(priceSlotGuard, pricePrompt.find("pItem->m_GCObj.dwColor = TMFieldScene::AutoTradePriceSelectionColor;")) &&
        source_contract::InOrder(priceSlotGuard, pricePrompt.find("m_nCoinMsgType = 4;")) &&
        source_contract::InOrder(priceSlotGuard, pricePrompt.find("m_nLastAutoTradePos = cargoSlot;")) &&
        source_contract::InOrder(priceSlotGuard, pricePrompt.find("pText->SetText(")),
        "auto-trade price prompt validates controls and Cargo slot before committing selection");
    const auto cubeStart = gridSource.find("else if (this != pScene->m_pGridInv && m_eGridType == TMEGRIDTYPE::GRID_CUBEBOX)");
    const auto cubeEnd = gridSource.find("\n\telse\n\t{", cubeStart);
    const auto cubeHandler = cubeStart != std::string::npos && cubeEnd != std::string::npos
        ? gridSource.substr(cubeStart, cubeEnd - cubeStart) : std::string{};
    const auto cubePickup = cubeHandler.find("auto pItem = PickupItem(nCellX, nCellY);");
    const auto cubeRelease = cubeHandler.find("SAFE_DELETE(pItem);");
    check(!cubeHandler.empty() && cubePickup != std::string::npos &&
        cubeRelease != std::string::npos && cubePickup < cubeRelease &&
        cubeHandler.find("m_pLastMouseOverItem = nullptr;", cubePickup) < cubeRelease &&
        cubeHandler.find("m_pLastAttachedItem = nullptr;", cubePickup) < cubeRelease &&
        cubeHandler.find("m_pSellItem = nullptr;", cubePickup) < cubeRelease &&
        cubeHandler.find("g_pCursor->m_pAttachedItem = nullptr;", cubePickup) < cubeRelease,
        "cube-box removal clears all interaction aliases before releasing its visual");
    const auto deleteDrop = gridSource.find("else if (this != pScene->m_pGridInv && m_eGridType == TMEGRIDTYPE::GRID_DELETE)");
    const auto nextDrop = gridSource.find("else if (m_eGridType == TMEGRIDTYPE::GRID_SKILLB)", deleteDrop);
    const auto deleteDropHandler = deleteDrop != std::string::npos && nextDrop != std::string::npos
        ? gridSource.substr(deleteDrop, nextDrop - deleteDrop) : std::string{};
    const auto validItem = deleteDropHandler.find("WYD748_IsValidItemIndex");
    const auto catalogName = deleteDropHandler.find("g_pItemList[SGridControl::m_pSellItem->m_pItem->sIndex].Name");
    check(!deleteDropHandler.empty() && validItem != std::string::npos &&
        catalogName != std::string::npos && validItem < catalogName &&
        deleteDropHandler.find("!SGridControl::m_pSellItem ||") != std::string::npos &&
        deleteDropHandler.find("sprintf_s(szMessage, sizeof(szMessage), \"%.*s\"") != std::string::npos &&
        deleteDropHandler.find("sizeof(g_pItemList[0].Name)") != std::string::npos,
        "delete prompt validates the item and treats its fixed-width catalog name as data");
    char malformedName[64];
    std::fill_n(malformedName, sizeof(malformedName), 'X');
    malformedName[0] = '%';
    malformedName[1] = 's';
    char boundedMessage[128]{};
    const int copied = sprintf_s(boundedMessage, sizeof(boundedMessage), "%.*s",
        static_cast<int>(sizeof(malformedName)), malformedName);
    check(copied == sizeof(malformedName) && boundedMessage[0] == '%' &&
        boundedMessage[1] == 's' && boundedMessage[sizeof(malformedName)] == '\0',
        "CRT %.*s pattern used by the delete prompt bounds unterminated names and keeps percent signs");

    char sellMessage[128]{};
    check(wyd748::ui::FormatSellConfirmation(sellMessage, sizeof(sellMessage),
        "'%s'", sizeof("'%s'"), malformedName, sizeof(malformedName)) &&
        sellMessage[0] == '\'' && sellMessage[1] == '%' && sellMessage[2] == 's' &&
        sellMessage[65] == '\'' && sellMessage[66] == '\0',
        "sell prompt preserves the 7.48 quotes and bounds a percent-bearing item name");
    check(!wyd748::ui::FormatSellConfirmation(sellMessage, 66,
        "'%s'", sizeof("'%s'"), malformedName, sizeof(malformedName)) &&
        !wyd748::ui::FormatSellConfirmation(sellMessage, sizeof(sellMessage),
            "%s%s", sizeof("%s%s"), malformedName, sizeof(malformedName)),
        "sell prompt rejects output overflow and ambiguous templates");
    check(gridSource.find("sprintf(szMessage, g_pMessageStringTable[342]") == std::string::npos &&
        gridSource.find("WYD748_FormatSellConfirmation(message, pItem)") != std::string::npos &&
        gridSource.find("WYD748_FormatSellConfirmation(szMessage, SGridControl::m_pSellItem)") != std::string::npos,
        "both sell interactions and the drag path use the bounded formatter");

    // Exercise the actual record-boundary reader without constructing DirectX UI.
    const auto sceneLoader = LoadUnits("SOURCE/CLIENT/TMProject748/internal/app/scenes/",
        {"TMScene", "TMSceneResources", "TMSceneGround"});
    const auto shout = source_contract::Method(LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp"),
        "ExtractedFlow TMScene::OnShoutMessage(MSG_STANDARD*& pStd, int& extractedResult)");
    check(shout.find("if (pChatList)") != std::string::npos &&
        source_contract::InOrder(shout.find("if (pChatList)"), shout.find("new SListBoxItem(")) &&
        shout.find("return ExtractedFlow::Next;") == std::string::npos,
        "B01#06 chat messages allocate only with a list and return from every branch");
    const auto warp = sceneLoader.find("void TMScene::Warp2(int nZoneX, int nZoneY)");
    const auto warpTerrain = sceneLoader.find("if (!fromCache && !pGround->LoadTileMap(szMapPath))", warp);
    const auto warpCommit = sceneLoader.find("m_pGround = pGround;", warpTerrain);
    check(warp != std::string::npos && warpTerrain != std::string::npos &&
        warpCommit != std::string::npos &&
        sceneLoader.substr(warpTerrain, warpCommit - warpTerrain).find("delete pGround;") != std::string::npos,
        "failed warp terrain load releases the uncommitted ground");
    const auto warpCandidate = warpTerrain != std::string::npos && warpCommit != std::string::npos
        ? sceneLoader.substr(warpTerrain, warpCommit - warpTerrain) : std::string{};
    check(warpCandidate.find("pGround->m_vecOffsetIndex.x != nZoneX || pGround->m_vecOffsetIndex.y != nZoneY") != std::string::npos &&
        warpCandidate.find("TerrainFile Position Mismatch") != std::string::npos &&
        warpCandidate.find("delete pGround;") != std::string::npos &&
        warpCandidate.find("m_bCriticalError = 1;") != std::string::npos,
        "warp rejects a terrain with a different embedded position before replacing the active ground");
    const auto background = source_contract::Method(sceneLoader, "bool TMScene::LoadBackgroundField(int index, int x, int y)");
    check(background.find("~RestoreActiveField() { scene.m_pGround = active; RenderDevice::m_bDungeon = dungeon; }") != std::string::npos &&
        source_contract::Before(background, "SAFE_DELETE(objects);", "SAFE_DELETE(ground);") &&
        background.find("m_bCriticalError") == std::string::npos && background.find("m_HeightMapData") == std::string::npos,
        "a background field keeps the active field, its collision data and the scene state");
    const auto takeField = source_contract::Method(sceneLoader, "bool TMScene::TakeCachedField(int x, int y, TMGround*& ground, TMObjectContainer*& objects)");
    check(source_contract::Before(takeField, "entry = {};", "ground->Unlink();") &&
        source_contract::Before(takeField, "objects->Unlink();", "field_cache::Find("),
        "an attached field is taken from the background instead of being loaded twice");
    const auto attachStart = sceneLoader.find("int TMScene::GroundNewAttach(EDirection eDir)");
    const auto attachEnd = sceneLoader.find("WydVECTOR3 TMScene::GroundGetPickPos()", attachStart);
    check(attachStart != std::string::npos && attachEnd != std::string::npos,
        "neighbor terrain loader is delimited");
    if (attachStart != std::string::npos && attachEnd != std::string::npos) {
        const auto attach = sceneLoader.substr(attachStart, attachEnd - attachStart);
        const auto guard = attach.find("if (m_bCriticalError == 1 || !m_pGround)");
        const auto neighborLoad = attach.find("if (!fromCache && !pGround->LoadTileMap(fileNameTrn))");
        const auto commitTerrain = attach.find("ReleaseFieldSlot(gId);", neighborLoad);
        const auto rejectedTerrain = neighborLoad != std::string::npos && commitTerrain != std::string::npos
            ? attach.substr(neighborLoad, commitTerrain - neighborLoad) : std::string{};
        check(guard != std::string::npos && neighborLoad != std::string::npos && guard < neighborLoad &&
            rejectedTerrain.find("LogMsgCriticalError(10, 0, 0, 0, 0);") != std::string::npos &&
            rejectedTerrain.find("m_bCriticalError = 1;") != std::string::npos &&
            rejectedTerrain.find("delete pGround;") != std::string::npos &&
            rejectedTerrain.find("return 0;") != std::string::npos,
            "failed neighbor terrain load is reported once before replacing the active ground");
        check(rejectedTerrain.find("pGround->m_vecOffsetIndex.x != x || pGround->m_vecOffsetIndex.y != y") != std::string::npos &&
            rejectedTerrain.find("TerrainFile Position Mismatch") != std::string::npos &&
            rejectedTerrain.find("m_bCriticalError = 1;") != std::string::npos,
            "neighbor load rejects a terrain with a different embedded position before attaching it");
        // The replaced neighbor is released (cached or deleted) by ReleaseFieldSlot.
        const auto releaseGround = attach.find("ReleaseFieldSlot(gId);");
        const auto slotReleaseStart = sceneLoader.find("void TMScene::ReleaseFieldSlot(int slot)");
        const auto slotReleaseEnd = sceneLoader.find("bool TMScene::TakeCachedField(", slotReleaseStart);
        const auto release = slotReleaseStart != std::string::npos && slotReleaseEnd != std::string::npos
            ? sceneLoader.substr(slotReleaseStart, slotReleaseEnd - slotReleaseStart) : std::string{};
        const auto deleteObjects = release.find("SAFE_DELETE(objects);");
        const auto deleteGround = release.find("SAFE_DELETE(ground);");
        const auto evictObjects = release.find("SAFE_DELETE(entry.objects);");
        const auto evictGround = release.find("SAFE_DELETE(entry.ground);");
        check(releaseGround != std::string::npos && deleteObjects != std::string::npos &&
            source_contract::InOrder(deleteObjects, deleteGround) && evictObjects != std::string::npos && source_contract::InOrder(evictObjects, evictGround),
            "previous neighbor objects are released before their ground");
        const auto detachOld = release.find("if (other->m_pLeftGround == ground)");
        check(detachOld != std::string::npos && source_contract::InOrder(detachOld, deleteObjects) &&
            source_contract::InOrder(release.find("other->m_pRightGround = nullptr;", detachOld), deleteObjects) &&
            source_contract::InOrder(release.find("other->m_pUpGround = nullptr;", detachOld), deleteObjects) &&
            source_contract::InOrder(release.find("other->m_pDownGround = nullptr;", detachOld), deleteObjects) &&
            release.find("objects->Unlink();") != std::string::npos &&
            release.find("ground->m_pLeftGround = nullptr;") != std::string::npos,
            "old neighbor links are cleared before its ground is released or cached");
        const auto failedLoad = attach.find("if (!fromCache && !m_pObjectContainerList[gId]->Load(fileNameDat))");
        const auto reportFailure = attach.find("LOG_WRITELOG(\"DataFile Not Found", failedLoad);
        const auto rollback = failedLoad != std::string::npos && reportFailure != std::string::npos
            ? attach.substr(failedLoad, reportFailure - failedLoad) : std::string{};
        check(rollback.find("SAFE_DELETE(m_pObjectContainerList[gId]);") != std::string::npos &&
            rollback.find("m_pGround->m_pLeftGround = nullptr;") != std::string::npos &&
            rollback.find("m_pGround->m_pRightGround = nullptr;") != std::string::npos &&
            rollback.find("m_pGround->m_pUpGround = nullptr;") != std::string::npos &&
            rollback.find("m_pGround->m_pDownGround = nullptr;") != std::string::npos &&
            rollback.find("m_pGround->m_TileMapData[index] = previousBorder[i];") != std::string::npos &&
            rollback.find("m_pGround->m_TileNormalVector[index] = previousNormals[i];") != std::string::npos &&
            rollback.find("SAFE_DELETE(m_pGroundList[gId]);") != std::string::npos,
            "failed neighbor object load restores the active border and removes the candidate");
        const auto attachGround = attach.find("->Attach(m_pGroundList[gId])", releaseGround);
        const auto reportAttachFailure = attach.find("TerrainFile Attach Failed", attachGround);
        check(attachGround != std::string::npos && failedLoad != std::string::npos &&
            attachGround < failedLoad && reportAttachFailure != std::string::npos &&
            attach.find("SAFE_DELETE(m_pGroundList[gId]);", attachGround) < reportAttachFailure,
            "neighbor terrain is attached before light objects use scene terrain color");
        const auto clearMask = attach.find("memset(m_HeightMapData, 0, sizeof(m_HeightMapData));");
        const auto applyAttributes = attach.find("BASE_ApplyAttribute((char*)m_HeightMapData, 256);");
        check(clearMask != std::string::npos && applyAttributes != std::string::npos &&
            clearMask < applyAttributes,
            "neighbor transition clears the complete mask before applying attributes");
    }
    const auto maskStart = sceneLoader.find("int TMScene::GroundGetMask(TMVector2 vecPosition)");
    const auto maskEnd = sceneLoader.find("float TMScene::GroundGetHeight(TMVector2 position)", maskStart);
    check(maskStart != std::string::npos && maskEnd != std::string::npos,
        "terrain mask accessors are delimited");
    if (maskStart != std::string::npos && maskEnd != std::string::npos) {
        const auto maskAccessors = sceneLoader.substr(maskStart, maskEnd - maskStart);
        const auto firstX = maskAccessors.find("if (nXIndex >= 256)");
        const auto firstY = maskAccessors.find("if (nYIndex >= 256)");
        check(firstX != std::string::npos && firstY != std::string::npos &&
            maskAccessors.find("if (nXIndex >= 256)", firstX + 1) != std::string::npos &&
            maskAccessors.find("if (nYIndex >= 256)", firstY + 1) != std::string::npos,
            "both terrain mask accessors clamp the first out-of-range cell");
    }
    const auto warpMask = sceneLoader.find("memset(m_HeightMapData, 0, sizeof(m_HeightMapData));", warp);
    const auto warpMaskCopy = sceneLoader.find("memcpy(m_HeightMapData[nY], m_pGround->m_pMaskData[nY], 128);", warp);
    check(warpMask != std::string::npos && warpMaskCopy != std::string::npos &&
        warpMask < warpMaskCopy,
        "warp clears the complete mask before copying the destination terrain");
    check(sceneLoader.find("ReadRCControlType(fpBinary, rawControlType)") != std::string::npos &&
        sceneLoader.find("readResult != RCControlTypeReadResult::Record") != std::string::npos,
        "scene loader rejects partial control-type records");
    const auto preflight = sceneLoader.find("if (!ValidateRCStream(fpBinary");
    const auto dispatchRC = sceneLoader.find("ReadRCControlType(fpBinary, rawControlType)");
    check(preflight != std::string::npos && dispatchRC != std::string::npos && preflight < dispatchRC &&
        sceneLoader.find("_fsopen(szBinFileName, \"rb\", _SH_DENYWR)") < preflight &&
        sceneLoader.find("sizeof(SEditableText::m_strText)", preflight) < dispatchRC &&
        sceneLoader.find("validationError, sizeof(GeomControl)", preflight) < dispatchRC &&
        sceneLoader.find("fileOwner(fpBinary, &std::fclose)") < preflight &&
        sceneLoader.find("return 0;", preflight) < dispatchRC,
        "RC preflight rejects malformed resources before any control is created");
    const auto transactionRC = sceneLoader.find("RCControlTransaction<TreeNode> transaction(", preflight);
    const auto commitRC = sceneLoader.find("transaction.Commit();", dispatchRC);
    check(source_contract::InOrder(transactionRC, dispatchRC) && commitRC != std::string::npos &&
        sceneLoader.find("catch (const std::bad_alloc&)", commitRC) != std::string::npos &&
        sceneLoader.find("return 0;", commitRC) != std::string::npos,
        "RC construction rolls back unsuccessful loads and converts heap exhaustion to failure");
    for (const char* method : {"Panel", "Grid", "3DObj", "Button", "Text",
        "EditableText", "ProgressBar", "CheckBox", "ListBox"}) {
        const auto begin = sceneLoader.find(std::string("ExtractedFlow TMScene::ReadRC") + method + "(");
        const auto end = sceneLoader.find("return ExtractedFlow::Next;", begin);
        const auto owner = sceneLoader.find("controlOwner(new ", begin);
        const auto attach = sceneLoader.find("if (!AttachRCControl(", begin);
        const auto release = sceneLoader.find("controlOwner.release();", begin);
        check(begin != std::string::npos && source_contract::InOrder(owner, attach) && source_contract::InOrder(attach, release) && source_contract::InOrder(release, end) &&
            source_contract::InOrder(sceneLoader.find("return ExtractedFlow::Return;", attach), release),
            "every RC widget remains locally owned until its parent accepts it");
        // Absence is the contract here: the delimited reader body must not close the file.
        check(source_contract::InOrder(begin, end) &&
            sceneLoader.substr(begin, end - begin).find("fclose(fpBinary);") == std::string::npos,
            "RC record readers leave file closure to the single load owner");
    }
    const auto rcAttachment = sceneLoader.find("bool AttachRCControl(");
    check(sceneLoader.find("container->FindControl(parentID)", rcAttachment) != std::string::npos &&
        source_contract::InOrder(sceneLoader.find("if (!parent)", rcAttachment), sceneLoader.find("parent->AddChild(control);", rcAttachment)),
        "RC attachment rejects a missing parent instead of leaking an unattached widget");
    const auto rcGridSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp");
    check(rcGridSource.find("m_pbFilled = new int[m_nColumnGridCount * m_nRowGridCount]{};") != std::string::npos &&
        rcGridSource.find("SAFE_DELETE_ARRAY(m_pbFilled);") != std::string::npos &&
        source_contract::Lacks(rcGridSource, "m_GCGrid"),
        "grid construction zero-initializes and owns one occupancy allocation");
    const auto gridFrame = source_contract::MaskCpp(source_contract::Method(rcGridSource,
        "void SGridControl::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)"));
    const auto centeredBranch = gridFrame.find("if (isCenteredSingleCellGrid)");
    const auto centeredDraw = gridFrame.find("FrameMoveAtCenter748(", centeredBranch);
    const auto emptySlot = gridFrame.find("if (!m_pItemList[0])", centeredBranch);
    const auto shopSlot = gridFrame.find("m_dwControlID >= TMG_ATRADE_MY1 && m_dwControlID <= TMG_ATRADE_MY12 && m_nTradeMoney > 0", centeredBranch);
    const auto tint = gridFrame.find("m_GCEnable.dwColor = 0x66000000;", shopSlot);
    const auto tintDraw = gridFrame.find("AddRenderControlItem(pDrawList, &m_GCEnable, inParentLayer)", tint);
    check(source_contract::InOrder(emptySlot, shopSlot) && source_contract::InOrder(shopSlot, tint) &&
        source_contract::InOrder(tint, tintDraw) && source_contract::InOrder(tintDraw, centeredDraw),
        "only occupied Auto Trade slots draw a translucent shade before their item");
    // Guild marks: bytes are downloaded off-thread, textures are created on the
    // render thread, the untrusted BMP header is bounded, the address is the
    // WYD-Go site and other characters receive their mark on CreateMob.
    const auto socialSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp");
    const auto markAddress = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/GuildMarkDownload.h");
    const auto markFieldSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp");
    const auto worldSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp");
    check(markAddress.find("\"https://wyd.forjago.com/patch/guildmark/\"") != std::string::npos &&
        socialSource.find("meusite.com") == std::string::npos &&
        socialSource.find("void TMFieldScene::PumpGuildMarkDownloads()") != std::string::npos &&
        source_contract::InOrder(socialSource.find("LoadGuildTexture", socialSource.find("void TMFieldScene::PumpGuildMarkDownloads()")),
            socialSource.find("int TMFieldScene::Guildmark_Create(")) &&
        socialSource.find("request->size = static_cast<DWORD>(guild_mark_download::ReadBitmap(") != std::string::npos &&
        source_contract::InOrder(socialSource.find("if (action == guild_mark_download::Refresh::Replace)"),
            socialSource.find("LoadGuildTexture", socialSource.find("void TMFieldScene::PumpGuildMarkDownloads()"))) &&
        markAddress.find("return IsValidBitmap(data, size) ? size : 0;") != std::string::npos &&
        markAddress.find("Read32(bytes + 10) == 54") != std::string::npos &&
        markFieldSource.find("PumpGuildMarkDownloads();") != std::string::npos &&
        worldSource.find("Guildmark_Create(&pHuman->m_stGuildMark);") != std::string::npos,
        "guild marks download safely from the WYD-Go site and appear for visible characters");
    const auto visibleActorRefresh = source_contract::Method(worldSource, "int TMFieldScene::OnPacketCreateMobCompat(MSG_STANDARD* pStd)");
    const auto existingActor = visibleActorRefresh.find("if (pExisting)");
    const auto applyGuild = visibleActorRefresh.find("pExisting->m_usGuild = pCreateMob->Guild;", existingActor);
    const auto applyRank = visibleActorRefresh.find("pExisting->m_sGuildLevel = guildRank;", existingActor);
    const auto storeOwnerRank = visibleActorRefresh.find("g_pObjectManager->m_stMobData.GuildLevel = pCreateMob->GuildLevel;", existingActor);
    const auto refreshMark = visibleActorRefresh.find("pExisting->UpdateGuildName();", existingActor);
    check(source_contract::InOrder(existingActor, applyGuild) && source_contract::InOrder(applyGuild, applyRank) &&
        source_contract::InOrder(applyRank, storeOwnerRank) && source_contract::InOrder(storeOwnerRank, refreshMark) &&
        source_contract::InOrder(refreshMark, visibleActorRefresh.find("return 1;", existingActor)),
        "CreateMob updates the live actor's guild mark and keeps the owner's rank for subsequent score updates");
    // Guild rank selects the mark border: leader (9) gold, sub-leaders
    // (Sub1..Sub3 = ranks 6..8, inside the native 3..8 band) silver.
    const auto markLink = socialSource.find("void TMFieldScene::Guildmark_Link(");
    const auto markPrimitives = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp");
    const auto silverLayout = markPrimitives.find("else if (ipControl->nMarkLayout == 2)");
    check(markLink != std::string::npos &&
        socialSource.find("if (nGuildIndex == 509 || nGuildIndex == 9)\n\t\t\tpPanel->m_GCPanel.nMarkLayout = 1;", markLink) != std::string::npos &&
        socialSource.find("(nGuildIndex < 3 || nGuildIndex > 8))\n\t\t\tpPanel->m_GCPanel.nMarkLayout = 3;", markLink) != std::string::npos &&
        silverLayout != std::string::npos && markPrimitives.find("0xFFC0C0C0", silverLayout) != std::string::npos &&
        markPrimitives.find("0xFFFFD700") < silverLayout,
        "guild leader marks get a gold border and sub-leader marks a silver border");
    // Players follow the native CON scale up to 500 CON. Mob Con uses the
    // canonical unsigned score.
    const auto appearanceSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp");
    const auto heightBody = source_contract::Method(appearanceSource, "void TMHuman::SetCharHeight(float fCon)");
    const auto playerGuard = heightBody.find("if (m_dwID < 1000 || g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)");
    const auto fixedPlayerScale = heightBody.find("m_fScale = monster_visual_scale::ForPlayer(m_sHeadIndex, fCon);", playerGuard);
    const auto playerReturn = heightBody.find("return;", fixedPlayerScale);
    const auto mobScale = heightBody.find("m_fScale = monster_visual_scale::ForMonster(m_sHeadIndex, fCon);");
    check(playerGuard != std::string::npos && fixedPlayerScale != std::string::npos &&
        playerReturn != std::string::npos && source_contract::InOrder(playerReturn, mobScale),
        "player height uses the player rule before mob Con scaling");
    check(monster_visual_scale::ForPlayer(1, 0.0f) == monster_visual_scale::Base &&
        std::abs(monster_visual_scale::ForPlayer(1, 200.0f) - 0.945f) < 0.0001f &&
        std::abs(monster_visual_scale::ForPlayer(1, 500.0f) - 1.0125f) < 0.0001f &&
        monster_visual_scale::ForPlayer(1, 65535.0f) == monster_visual_scale::ForPlayer(1, 500.0f) &&
        monster_visual_scale::ForPlayer(500, 65535.0f) == monster_visual_scale::Maximum,
        "a player grows with CON up to 500, and other faces keep the visual ceiling");
    check(mobScale != std::string::npos,
        "monster height uses the face ID and bounded Con policy");
    check(std::abs(monster_visual_scale::ForMonster(363, 1000.0f) - 0.36f) < 0.001f &&
        monster_visual_scale::ForMonster(363, 5000.0f) == monster_visual_scale::ForMonster(363, 1000.0f) &&
        monster_visual_scale::ForMonster(362, 1000.0f) == monster_visual_scale::FromCon(1000.0f) &&
        monster_visual_scale::ForMonster(364, 1000.0f) == monster_visual_scale::FromCon(1000.0f),
        "the Kefra guard stays miniature while Kefra and Lich Kefra keep their Con scale");
    for (unsigned con = 0; con <= 65535; ++con)
    {
        const float uncapped = (static_cast<float>(con) / 2000.0f + 1.0f) * monster_visual_scale::Base;
        const float expected = (std::min)(uncapped, monster_visual_scale::Maximum);
        check(monster_visual_scale::FromCon(static_cast<float>(con)) == expected,
            "all canonical Con values in the word range obey the visual ceiling");
    }
    check(monster_visual_scale::FromCon(100.0f) == 1.05f * monster_visual_scale::Base &&
        monster_visual_scale::FromCon(5000.0f) == monster_visual_scale::Maximum &&
        monster_visual_scale::FromCon(5001.0f) == monster_visual_scale::Maximum &&
        monster_visual_scale::FromCon(65536.0f) == monster_visual_scale::Maximum &&
        monster_visual_scale::FromCon(static_cast<float>((std::numeric_limits<std::uint32_t>::max)())) == monster_visual_scale::Maximum &&
        monster_visual_scale::FromCon((std::numeric_limits<float>::infinity)()) == monster_visual_scale::Maximum &&
        monster_visual_scale::FromCon((std::numeric_limits<float>::quiet_NaN)()) == monster_visual_scale::Maximum &&
        monster_visual_scale::Limit(0.0f) == monster_visual_scale::Base &&
        monster_visual_scale::Limit(-1.0f) == monster_visual_scale::Base,
        "monster sizes stop at 5000 Con even for wide or invalid inputs");
    const auto raceBody = source_contract::Method(appearanceSource, "void TMHuman::SetRace(short sIndex)");
    check(raceBody.find("if (m_dwID >= 1000)") != std::string::npos &&
        raceBody.find("m_fScale = monster_visual_scale::Limit(m_fScale);") != std::string::npos,
        "race refresh cannot enlarge a monster beyond the Con ceiling");
    float repeatedRaceScale = monster_visual_scale::FromCon(5000.0f);
    for (unsigned refresh = 0; refresh < 100; ++refresh)
        repeatedRaceScale = monster_visual_scale::Limit((255.0f * 0.003f + 1.0f) * repeatedRaceScale);
    check(repeatedRaceScale == monster_visual_scale::Maximum,
        "repeated race multipliers cannot bypass the monster size ceiling");
    const auto cameraSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp");
    const auto cameraBody = source_contract::Method(cameraSource,
        "TMVector3 TMCamera::UpdateCameraPosition(float sightLength)");
    check(!cameraBody.empty() && cameraBody.find("m_stScore.Con") == std::string::npos &&
        cameraBody.find("m_fMinClose = 2.5f;") != std::string::npos &&
        cameraBody.find("m_fCamHeight = 1.0f;") != std::string::npos &&
        cameraBody.find("m_fMinClose = 1.3f;") != std::string::npos &&
        cameraBody.find("m_fCamHeight = 0.40000001f;") != std::string::npos &&
        cameraBody.find("m_fCamHeight = -0.2f;") != std::string::npos,
        "player Con does not move the camera while mount and seated camera offsets remain");
    const auto visualKey = source_contract::Method(cameraSource, "int PackVisualKey(int x, int y)");
    bool packsEveryVisualKey = true;
    for (int slot = 1; slot <= 9; ++slot) {
        const auto assignment = "TreeNode::m_VisualKey" + std::to_string(slot) + " = PackVisualKey(";
        packsEveryVisualKey &= cameraBody.find(assignment) != std::string::npos;
    }
    check(packsEveryVisualKey && visualKey.find("static_cast<std::uint32_t>(y) << 16") != std::string::npos,
        "B12#08 all camera key assignments shift an unsigned coordinate");
    // The DX11 inventory pass owns its lighting, texture selection and alpha.
    const auto primitivesSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp");
    const auto graphics = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp");
    const auto inventoryDraw = source_contract::Method(graphics, "void FrameRenderer11::DrawInventory(TMMesh& mesh, const WydMATRIX& world, const WydMaterial& material,\n"
        "    int grade, int textureOffset, short legend, std::uint32_t ankhTint, const RenderDevice& reference)");
    const auto iconCase = primitivesSource.find("case RENDERCTRLTYPE::RENDER_3DOBJ:");
    const auto iconMesh = primitivesSource.find("pMesh->RenderForUI(", iconCase);
    const auto uiMeshSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp");
    check(source_contract::InOrder(iconCase, iconMesh) &&
        uiMeshSource.find("renderer->DrawInventory(*this, mat, materials") != std::string::npos &&
        inventoryDraw.find("mesh.TextureAlpha(textures)") != std::string::npos &&
        inventoryDraw.find("style.textureAlphaOnly = true;") != std::string::npos,
        "3D item icons use the native inventory pass and preserve base texture alpha");
    const auto inventoryItems = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp");
    check(inventoryItems.find("m_GCObj.nTextureSetIndex = grid_item_presentation::IconTexture(\n") != std::string::npos &&
        inventoryItems.find("pItem->sIndex, itemDef.nIndexTexture)") != std::string::npos,
        "mesh-backed grid icons use the tested presentation-only cape texture mapping");
    check(inventoryItems.find("m_GCObj.dwBGColor = native_inventory_glow::Background(") != std::string::npos &&
        inventoryItems.find("pItem->sIndex, nType, pItem->stEffect[0].cEffect)") != std::string::npos &&
        primitivesSource.find("native_inventory_glow::PulsedColor(") != std::string::npos &&
        primitivesSource.find("v[1].tu = 0.1f;") == std::string::npos &&
        primitivesSource.find("nTexIndex = 273;") != std::string::npos,
        "native item halo selection reaches the pulsing full-width effect quad");
    check(inventoryDraw.find("native_inventory_lighting::Prepare(lights)") != std::string::npos &&
        inventoryDraw.find("native_inventory_lighting::AlphaReference(reference.m_dwBitCount)") != std::string::npos &&
        inventoryDraw.find("native_inventory_lighting::Ambient") != std::string::npos &&
        inventoryDraw.find("Depth::Disabled") != std::string::npos,
        "inventory lights and transparency use separate native draw parameters");
    check(graphics.find("refinement_glow::TextureBase(legend) + grade") != std::string::npos &&
        graphics.find("refinement_glow::TextureBase(kind) + grade") != std::string::npos,
        "+10 Diamond through Garnet glow uses the native 7.48 textures");
    const auto equipmentDraw = source_contract::Method(graphics, "void FrameRenderer11::DrawEquipment(const CMesh& attachment, TMMesh& mesh, int part, const WydMATRIX& world,\n"
        "    char alpha, bool bright, const RenderDevice& reference, TextureManager& textures)");
    check(source_contract::Before(equipmentDraw, "refinement_glow::TextureBase(attachment.m_sLegendType)",
        "overlay = {base + grade"), "imported alloy weapons also select the refined gem texture");
    // FUN_004110f5 fills Aylin's four result grids from the staged pair once
    // a refinement gem occupies slot 3.
    const auto mixSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp");
    const auto odinRecipe = mixSource.find("else if (first == 4127)");
    const auto odinNext = mixSource.find("else if (first >= 5110", odinRecipe);
    const auto odinGuard = mixSource.find("valid = odin_composition::AcceptsSealRecipe(packet->Item);", odinRecipe);
    check(odinRecipe != std::string::npos && odinGuard != std::string::npos && source_contract::InOrder(odinGuard, odinNext),
        "Odin dispatch uses the tested cape and level-40 recipe guard");
    const auto preview = mixSource.find("void TMFieldScene::RefreshNativeMixPreview()");
    const auto clearMix = source_contract::Method(mixSource, "void TMFieldScene::ClearNativeMix(int mixIndex, bool keepPanelState)");
    const auto refreshMix = source_contract::Method(mixSource, "void TMFieldScene::RefreshNativeMixPreview()");
    const auto removeMix = source_contract::Method(mixSource, "int TMFieldScene::TryRemoveNativeMixItem(SGridControl* mixGrid)");
    for (const auto* method : {&clearMix, &refreshMix, &removeMix})
        check(method->find("grid_item_release::ReleaseAndDetach<SGridControl>(") != std::string::npos,
            "B04b-04 each mix clone cleanup clears shared UI aliases and detaches its cursor");
    check(source_contract::Before(removeMix, "if (!packet)", "mixGrid->PickupItem(0, 0)"),
        "B04b-04 missing mix packets leave the staged item in its grid");
    check(preview != std::string::npos &&
        mixSource.find("native_aylin::Build(packet->Item[0], packet->Item[1],", preview) != std::string::npos &&
        mixSource.find("packet->Item[3].sIndex, BASE_GetItemSanc(&packet->Item[0]), results)", preview) != std::string::npos &&
        mixSource.find("new STRUCT_ITEM(results[slot])", preview) != std::string::npos &&
        source_contract::InOrder(mixSource.find("grid->PickupItem(0, 0)", preview), mixSource.find("native_aylin::Build(", preview)),
        "Aylin installs the tested four-result builder after clearing stale clones");
    const auto rcButtonSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp");
    check(rcButtonSource.find("std::unique_ptr<TMFont2> fontOwner;") != std::string::npos &&
        rcButtonSource.find("std::unique_ptr<SText> altTextOwner;") != std::string::npos &&
        source_contract::InOrder(rcButtonSource.find("altTextOwner.reset(new SText("), rcButtonSource.find("fontOwner.release();")),
        "button construction retains font ownership until alternate text is initialized");
    const auto rcScrollSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp");
    check(rcScrollSource.find("const auto attachPanel = [this]") != std::string::npos &&
        rcScrollSource.find("AddChild(panel);") != std::string::npos &&
        rcScrollSource.find("m_pBar = new SPanel(") == std::string::npos &&
        rcScrollSource.find("m_pUpPanel = new SPanel(") == std::string::npos &&
        rcScrollSource.find("m_pDownPanel = new SPanel(") == std::string::npos &&
        rcScrollSource.find("m_pBackground1 = new SPanel(") == std::string::npos,
        "scrollbar construction attaches each allocation before allocating the next panel");
    // FUN_0040586f, UI mode 2: up 423, down 424, thumb 425, track 426, added
    // in that order; the 7.69 sets 174..176/510 are absent or wrong in 7.48.
    const auto nativeUp = rcScrollSource.find("m_pUpPanel = attachPanel(new SPanel(423, x, 0.0f, 10.0f, buttonSize, 0xAAAA00FF");
    const auto nativeDown = rcScrollSource.find("m_pDownPanel = attachPanel(new SPanel(424, x, scrollbar_layout::DownArrowY(inHeight, 1.0f), 10.0f");
    const auto nativeThumb = rcScrollSource.find("m_pBar = attachPanel(new SPanel(425, x + 1.0f, 0.0f, 10.0f - 2.0f, buttonSize, 0xFFFFFFFF");
    const auto nativeTrack = rcScrollSource.find("m_pBackground1 = attachPanel(new SPanel(426, x, 0.0f, 10.0f, inHeight, 0xFFFFFFFF");
    check(rcScrollSource.find("if (m_dwStyle == TMSCROLL_STYLE_V)") != std::string::npos &&
        source_contract::Lacks(rcScrollSource, "g_UIVer") &&
        nativeUp != std::string::npos && source_contract::InOrder(nativeUp, nativeDown) && source_contract::InOrder(nativeDown, nativeThumb) && source_contract::InOrder(nativeThumb, nativeTrack),
        "UI2 vertical scrollbars use the native 7.48 texture sets and child order");
    // Growing the chat with '+' must keep the UI2 geometry: the down arrow
    // follows the bottom and track 426 stretches to the new height.
    const auto resizeBody = source_contract::Method(rcScrollSource, "void SScrollBar::SetSize(float nWidth, float nHeight)");
    check(source_contract::Before(resizeBody, "if (m_dwStyle == TMSCROLL_STYLE_V)",
        "scrollbar_layout::DownArrowY(m_nHeight, RenderDevice::m_fUIScaleY)") &&
        source_contract::Before(resizeBody, "m_pBackground1->SetSize(m_pBackground1->m_nWidth, m_nHeight);", "else") &&
        source_contract::Before(resizeBody, "m_pBackground1->SetSize(m_nWidth, m_nHeight);", "Update();"),
        "UI2 scrollbar resize stretches the track and moves the down arrow");
    const auto rcContainerSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp");
    check(rcContainerSource.find("std::unique_ptr<SCursor> cursor(") != std::string::npos &&
        source_contract::InOrder(rcContainerSource.find("std::unique_ptr<SControl> root("), rcContainerSource.find("m_pCursor = cursor.release();")),
        "control container construction owns the cursor when root allocation fails");
    for (const char* path : {"SOURCE/CLIENT/TMProject748/internal/ui/controls/SPanel.cpp",
        "SOURCE/CLIENT/TMProject748/internal/ui/controls/SProgressBar.cpp"}) {
        const auto widget = LoadSource(path);
        check(widget.find("g_pCurrentScene != nullptr ? g_pCurrentScene->m_pControlContainer : nullptr") != std::string::npos,
            "unwinding an RC widget without a current scene is safe");
    }
    const auto rcFontSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp");
    const auto raster = source_contract::Method(rcFontSource, "int TMFont2::Rasterize()");
    const auto upload = raster.find("if (FAILED(m_mask.Get()->Update(renderer->Context(), bitmapBits, bitmapWidth,");
    check(source_contract::InOrder(raster.find("m_mask.Store("), upload) &&
        source_contract::InOrder(upload, raster.find("return failTexture();", upload)) &&
        raster.find("m_mask.Reset();") != std::string::npos &&
        rcFontSource.find("!HasRaster() || m_fRasterScale != m_fSize || m_bRasterMultiLine != m_bMultiLine) && !Rasterize()") != std::string::npos,
        "font rendering retries a missing raster and resets the mask on a failed native upload");
    for (const char* widget : {"pButton", "pText"}) {
        const auto ready = sceneLoader.find(std::string("if (!") + widget + "->IsCaptionReady())");
        check(ready != std::string::npos && source_contract::InOrder(ready,
            sceneLoader.find(std::string("AttachRCControl(m_pControlContainer, ") + widget)),
            "RC caption failure returns while the new widget is still locally owned");
    }
    const auto rcTextHeader = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/controls/SText.h");
    const auto rcButtonHeader = LoadSource("SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.h");
    check(rcTextHeader.find("m_GCText.strString[0] == '\\0' || m_Font.HasRaster()") != std::string::npos &&
        rcButtonHeader.find("m_GCPanel.pFont->HasRaster()") != std::string::npos &&
        rcButtonHeader.find("m_pAltText->IsCaptionReady()") != std::string::npos,
        "caption readiness preserves empty text and checks button alternate text");
    check(sceneLoader.find("ResolveRCBinaryPath(szFileName, szBinFileName, sizeof(szBinFileName))") != std::string::npos &&
        sceneLoader.find("nLength - 7") == std::string::npos,
        "scene resource names use bounded extension resolution");
    auto testTypeRead = [&](const void* bytes, std::size_t size,
        RCControlTypeReadResult expected, const char* name) {
        std::FILE* stream = nullptr;
        if (tmpfile_s(&stream) != 0 || !stream) {
            check(false, name);
            return;
        }
        const bool written = size == 0 || std::fwrite(bytes, 1, size, stream) == size;
        std::rewind(stream);
        int type = 0;
        check(written && ReadRCControlType(stream, type) == expected, name);
        std::fclose(stream);
    };
    const int panelType = 1;
    testTypeRead(nullptr, 0, RCControlTypeReadResult::End,
        "empty RC stream ends cleanly");
    testTypeRead(&panelType, sizeof(panelType), RCControlTypeReadResult::Record,
        "complete RC control type is accepted");
    testTypeRead(&panelType, 2, RCControlTypeReadResult::Invalid,
        "truncated RC control type is rejected");
    std::FILE* trailing = nullptr;
    if (tmpfile_s(&trailing) == 0 && trailing) {
        const bool written = std::fwrite(&panelType, 1, sizeof(panelType), trailing) == sizeof(panelType) &&
            std::fwrite(&panelType, 1, 2, trailing) == 2;
        std::rewind(trailing);
        int type = 0;
        check(written && ReadRCControlType(trailing, type) == RCControlTypeReadResult::Record &&
            ReadRCControlType(trailing, type) == RCControlTypeReadResult::Invalid,
            "trailing partial RC tag is not mistaken for clean EOF");
        std::fclose(trailing);
    } else {
        check(false, "trailing partial RC tag is not mistaken for clean EOF");
    }

    const auto functionStart = source.find(
        "int TMSelectServerScene::OnPacketEvent(unsigned int dwCode, char* buf)");
    const auto functionEnd = source.find(
        "int TMSelectServerScene::FrameMove", functionStart);
    check(functionStart != std::string::npos && functionEnd != std::string::npos,
        "select-server packet handler is delimited");

    if (functionStart != std::string::npos && functionEnd != std::string::npos) {
        const std::string handler = source.substr(functionStart, functionEnd - functionStart);
        const auto baseDispatch = handler.find(
            "const int sceneResult = TMScene::OnPacketEvent(dwCode, buf);");
        const auto nullGuard = handler.find("if (!buf)");
        const auto nullReturn = handler.find("return sceneResult;", nullGuard);
        const auto packetCast = handler.find(
            "reinterpret_cast<MSG_STANDARD*>(buf)");

        check(baseDispatch != std::string::npos,
            "base scene receives every packet event");
        check(nullGuard != std::string::npos && nullReturn != std::string::npos,
            "null payload returns the base-scene result");
        check(packetCast != std::string::npos,
            "payload cast remains present for non-null packets");
        check(source_contract::InOrder(baseDispatch, nullGuard) && source_contract::InOrder(nullGuard, nullReturn) && source_contract::InOrder(nullReturn, packetCast),
            "disconnect is dispatched before any payload access");
    }

    // Rebuilding the channel list must invalidate the previous group's row;
    // otherwise Connect can reuse the same index for a different endpoint.
    const auto groupEvent = source.find("case L_SELECT_SERVERG:");
    const auto connectEvent = source.find("case B_SERVER_SEL_OK:", groupEvent);
    check(groupEvent != std::string::npos && connectEvent != std::string::npos &&
        source.substr(groupEvent, connectEvent - groupEvent).find("= OnServerGroupList(") != std::string::npos,
        "group selection precedes connect handler");
    // The group-selection body lives in OnServerGroupList.
    const std::string handler = source_contract::Method(source,
        "ExtractedFlow TMSelectServerScene::OnServerGroupList(unsigned int idwEvent, int nMaxGroupN, int& extractedResult)");
    check(!handler.empty(), "server group handler method is found");
    if (!handler.empty()) {
        const auto clearRows = handler.find("m_pNServerList->Empty();");
        const auto clearSelection = handler.find("m_pNServerList->SetSelectedIndex(-1);");
        const auto addRows = handler.find("for (int slot = 1;");
        check(clearRows != std::string::npos && clearSelection != std::string::npos &&
            addRows != std::string::npos && clearRows < clearSelection &&
            clearSelection < addRows,
            "group switch clears stale channel selection before adding rows");
        check(handler.find("CopyServerEndpointAt(endpoint, g_pServerList, group, channel)") != std::string::npos &&
            handler.find("capacity, castle, 0, {group, channel}") != std::string::npos &&
            handler.find("featured ? dailyChannel : slot") != std::string::npos,
            "ordinary and featured rows retain the endpoint selected at construction");
    }

    const auto eventStart = source.find("int TMSelectServerScene::OnControlEvent(");
    const auto uiStart = source.find("void TMSelectServerScene::InitializeUI()");
    check(source_contract::InOrder(eventStart, uiStart),
        "select-server control events precede the UI builder");
    if (eventStart != std::string::npos && uiStart != std::string::npos) {
        const std::string eventHandler = source.substr(eventStart, uiStart - eventStart);
        const std::string uiBuilder = source.substr(uiStart);
        check(uiBuilder.find("m_nAdmitGroup = AggregateServerGroupFromOrder(") != std::string::npos &&
            uiBuilder.find("--m_nAdmitGroup") == std::string::npos &&
            uiBuilder.find("m_nAdmitGroup--") == std::string::npos,
            "server UI keeps the zero-based aggregate group without a second decrement");
        check(handler.find("g_pServerList[i][0][0] = 0;") == std::string::npos,
            "opening an aggregate group preserves the shared status endpoints");
        check(eventHandler.find("VisibleServerGroupSlots(") == std::string::npos &&
            eventHandler.find("m_nVisibleGroupSlots[idwEvent]") != std::string::npos &&
            uiBuilder.find("m_nVisibleGroupSlots[row] = i;") != std::string::npos,
            "group events use the visible group snapshot");
        check(uiBuilder.find("52.0f + static_cast<float>(row * 26)") != std::string::npos &&
            uiBuilder.find("52.0f + static_cast<float>(i * 26)") == std::string::npos,
            "group row skins follow compacted list rows, not sparse asset slots");
        const auto fadeStart = source.find("void TMSelectServerScene::SetAlphaServer(");
        const auto fadeEnd = source.find("void TMSelectServerScene::SetAlphaLogin(", fadeStart);
        check(fadeStart != std::string::npos && fadeEnd != std::string::npos,
            "server fade is bounded by the following login fade");
        if (fadeStart != std::string::npos && fadeEnd != std::string::npos) {
            const std::string fade = source.substr(fadeStart, fadeEnd - fadeStart);
            const auto complete = fade.find("else if (dwServerTime - dwStartTime >= dwTerm)");
            const auto partial = fade.find("float fAlpha =", complete);
            check(complete != std::string::npos && partial != std::string::npos &&
                fade.substr(complete, partial - complete).find("for (SPanel* panel : m_pGroupPanel)") != std::string::npos,
                "completed server fade updates every configured group skin");
            check(complete != std::string::npos && partial != std::string::npos &&
                fade.substr(complete, partial - complete).find("m_pNServerSelect->m_GCPanel.dwColor = dwOn;") != std::string::npos,
                "completed server fade updates the selection root without an intermediate frame");
        }
        const auto loginFade = source_contract::Method(source,
            "void TMSelectServerScene::SetAlphaLogin(unsigned int dwStartTime, unsigned int dwServerTime, unsigned int dwTerm, int bFade)");
        check(source_contract::Before(loginFade, "elapsed >= dwTerm", "panelColor = bFade == 1 ? 0u : 0xFFFFFFFFu") &&
            source_contract::Before(loginFade, "buttonColor = bFade == 1 ? 0u : captionBackground", "m_pLoginBtns[i]->m_GCPanel.dwColor = buttonColor"),
            "completed login fade displays the artwork and keeps its caption backgrounds translucent");
        const auto selectionLayout = source_contract::Method(source, "int TMSelectServerScene::InitializeScene()");
        check(source_contract::Before(selectionLayout, "m_pLogoPanels[0]->SetRealSize(", "m_pLogoPanels[0]->SetRealPos(centerX - m_pLogoPanels[0]->m_nWidth,") &&
            selectionLayout.find("m_pLogoPanels[1]->SetRealPos(centerX,") != std::string::npos,
            "1600-wide selection places the two scaled halves on either side of the center");
        check(eventHandler.find("row->m_destination.group, row->m_destination.channel") != std::string::npos &&
            eventHandler.find("m_pNServerList->SelectServerChannel(destination)") != std::string::npos,
            "login confirmation and refresh use the endpoint stored on the displayed row");
    }

    const std::string field = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp");
    const auto fieldInitialize = source_contract::WithHelpers(field,
        "int TMFieldScene::InitializeScene()", "TMFieldScene");
    const auto fieldControls = source_contract::WithHelpers(field,
        "int TMFieldScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)", "TMFieldScene");
    check(AttackTargetCapacity(MSG_Attack_One_Opcode) == 1 &&
        AttackTargetCapacity(MSG_Attack_Two_Opcode) == 2 &&
        AttackTargetCapacity(MSG_Attack_Multi_Opcode) == 13 &&
        AttackTargetCapacity(0) == 0,
        "attack target capacity follows the native opcode prefixes");
    // OnPacketAttack with the helpers it delegates to, in their original order.
    const auto attack = source_contract::WithHelpers(
        LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp"),
        "int TMFieldScene::OnPacketAttack(MSG_STANDARD* pStd)", "TMFieldScene");
    check(!attack.empty(),
        "attack handler is available for missing-attacker checks");
    if (!attack.empty()) {
        check(attack.find("const int targetCount = static_cast<int>(AttackTargetCapacity(pAttack->Header.Type));") != std::string::npos &&
            attack.find("for (int i = 0; i < 13;") == std::string::npos &&
            attack.find("for (int i = 0; i < targetCount;") != std::string::npos,
            "attack damage loops cannot exceed the target entries in a short frame");
        const auto missingAttacker = attack.find("vecAttackerPos = TMVector2((float)pAttack->PosX + 0.5f, (float)pAttack->PosY + 0.5f);");
        const auto targetFilter = attack.find("pAttack->Dam[i].TargetID == m_pMyHuman->m_dwID", missingAttacker);
        const auto request = attack.find("MSG_REQMobByID stReqMobById{};", targetFilter);
        const auto fallbackStart = attack.find("vecStart = TMVector3(vecAttackerPos.x, fY + 1.0f, vecAttackerPos.y);", request);
        check(missingAttacker != std::string::npos && targetFilter != std::string::npos &&
            request != std::string::npos && fallbackStart != std::string::npos &&
            attack.find("pAttack->Dam[i].TargetID = m_pMyHuman->m_dwID") == std::string::npos,
            "missing-attacker lookup reads target IDs without mutating the attack frame");
        check(missingAttacker != std::string::npos && fallbackStart != std::string::npos &&
            missingAttacker < fallbackStart &&
            attack.find("TMVector2 vecAttackerPos{", missingAttacker) == std::string::npos,
            "missing-attacker fallback uses packet position without shadowing it");
        // Target HP projection goes through the policy before the local snapshot copy.
        const auto heal = attack.find("attack_target::HealPool(");
        const auto bigHeal = attack.find("attack_target::HealBigPool(", heal);
        const auto healSnapshot = attack.find("memcpy(&g_pObjectManager->m_stMobData.CurrentScore", bigHeal);
        const auto damage = attack.find("int nValue = attack_target::Damage(", healSnapshot);
        const auto damageSnapshot = attack.find("memcpy(&g_pObjectManager->m_stMobData.CurrentScore", damage);
        const auto subtract = attack.find("attack_target::SubtractPool(", damageSnapshot);
        const auto bigSubtract = attack.find("attack_target::SubtractBigPool(", subtract);
        check(heal != std::string::npos && bigHeal != std::string::npos &&
            healSnapshot != std::string::npos && damage != std::string::npos &&
            damageSnapshot != std::string::npos && subtract != std::string::npos &&
            bigSubtract != std::string::npos &&
            attack.find("pTargetHuman->m_BigHp -=") == std::string::npos,
            "target HP projection is applied through the policy before snapshot copies");
        // Scores are 32-bit end to end; the local pending HP must not narrow them.
        const std::string fieldHeader = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h");
        // Accept the declaration with or without a default member initializer.
        check((fieldHeader.find("unsigned int m_nReqHP;") != std::string::npos ||
            fieldHeader.find("unsigned int m_nReqHP{};") != std::string::npos) &&
            attack.find("static_cast<unsigned short>(m_pMyHuman->m_stScore") == std::string::npos &&
            attack.find("Dam > 100000") == std::string::npos,
            "local pending HP keeps the 32-bit authoritative score");
    }
    const std::string selectChar = LoadUnits("SOURCE/CLIENT/TMProject748/internal/app/scenes/",
        {"TMSelectCharScene", "TMSelectCharSceneInput", "TMSelectCharScenePackets"});
    const auto charLoad = selectChar.find("if (!LoadRC(\"UI\\\\SelCharScene2.txt\"))");
    const auto charSceneSetup = selectChar.find("g_pDevice->m_dwClearColor", charLoad);
    check(charLoad != std::string::npos && charSceneSetup != std::string::npos &&
        selectChar.substr(charLoad, charSceneSetup - charLoad).find("return 0;") != std::string::npos,
        "character selection stops before scene setup when its RC fails");
    const auto fieldLoad = fieldInitialize.find("if (!LoadRC(\"UI\\\\FieldScene2.txt\"))");
    const auto fieldFallback = fieldInitialize.find("InitializeCompatFieldScene();", fieldLoad);
    check(fieldLoad != std::string::npos && fieldFallback != std::string::npos &&
        fieldInitialize.substr(fieldLoad, fieldFallback - fieldLoad).find("return 0;") != std::string::npos,
        "field RC failure cannot enter the valid 7.48 compatibility fallback");
    // The native server list row (12289) stays guarded; System button 633
    // rebuilds it (OpenNativeServerPanel) and 0x3001 checks current capacity.
    const auto moveEvent = fieldControls.find("if (idwControlID == 12289)");
    const auto nullGuard = fieldControls.find("if (!row)", moveEvent);
    const auto endpoint = fieldControls.find("CopyServerEndpointAt(endpoint, g_pServerList, group, channel)", moveEvent);
    const auto unavailable = fieldControls.find("if (availability == ChannelCapacity::State::Unknown)", moveEvent);
    const auto itemRead = fieldControls.find("else if (availability == ChannelCapacity::State::Available)", moveEvent);
    check(source_contract::InOrder(nullGuard, endpoint) &&
        source_contract::InOrder(endpoint, unavailable) &&
        source_contract::InOrder(unavailable, itemRead) &&
        source_contract::InOrder(itemRead, fieldControls.find("m_nServerMove = channel;", itemRead)),
        "field transfer validates the stored endpoint and schedules only a known available channel");

    // Channel population is advisory. A failed or full-buffer HTTP read must
    // not leak stale/unterminated text into the selection parser.
    const std::string basedef = LoadBasedefSources();
    const auto httpStart = basedef.find("int BASE_GetHttpRequest(");
    const auto httpEnd = basedef.find("int BASE_GetWeekNumber()", httpStart);
    check(httpStart != std::string::npos && httpEnd != std::string::npos,
        "channel status HTTP reader is available");
    if (httpStart != std::string::npos && httpEnd != std::string::npos) {
        const std::string reader = basedef.substr(httpStart, httpEnd - httpStart);
        check(reader.find("channel_status::StatusCache().Read(httpname, Request, MaxBuffer, requiredValues)") != std::string::npos &&
            reader.find("channel_status::StatusCache().Poll(") != std::string::npos &&
            reader.find("perf_trace::RecordIO(") != std::string::npos,
            "channel status reads cached text and records worker completions on the UI thread");
    }

    const auto cache = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/ChannelStatusCache.h");
    check(cache.find("const bool success = fetched && ServerStatus(text, entry.requiredValues).versioned") != std::string::npos &&
        cache.find("entry.text = success ? text") != std::string::npos,
        "worker publishes only a completed, validated body");

    int counts[4]{-1, -1, -1, -1};
    check(ParseServerStatus("12\n34\r\n56\n78\n", counts, 4) == 4 &&
        counts[0] == 12 && counts[1] == 34 && counts[2] == 56 && counts[3] == 78,
        "status parser accepts multiline and CRLF feeds");
    std::fill(std::begin(counts), std::end(counts), -1);
    check(ParseServerStatus("12\\n34\\n56\\n78\\n", counts, 4) == 4 &&
        counts[0] == 12 && counts[1] == 34 && counts[2] == 56 && counts[3] == 78,
        "status parser preserves legacy literal separators");
    std::fill(std::begin(counts), std::end(counts), -1);
    check(ParseServerStatus("12\n34x56\n", counts, 4) == 0 &&
        counts[1] == -1, "malformed status invalidates the response");
    std::fill(std::begin(counts), std::end(counts), -1);
    check(ParseServerStatus("12\n999999999999999999999\n", counts, 4) == 0,
        "overflowing population invalidates the response");
    const char sparseEndpoints[11][4]{"web", "one", "", "tri"};
    const auto minimum = RequiredServerStatusValues(sparseEndpoints);
    const ServerStatus incomplete("0\n3\n0\n", minimum);
    const ServerStatus malformed("0\n3\n0\n700\n5\n6\n7\n8\n9\n10\nbroken");
    check(minimum == 4 && ServerStatus("0\n3\n0\n700\n", minimum).complete &&
        !incomplete.complete && incomplete.Population(2) < 0 &&
        !malformed.complete && malformed.Population(3) < 0,
        "invalid feeds never turn omitted or parsed populations into usable values");
    const std::string feed = "0\n3\n0\n700\n5\n6\n7\n8\n9\n10\n";
    const auto readFixture = [](const std::string& body, char* output, int capacity, bool failAtEnd = false) {
        std::size_t offset = 0;
        return channel_status::ReadBody(output, capacity,
            [&](char* destination, DWORD room, DWORD& received) {
                const auto length = (std::min)({body.size() - offset, static_cast<std::size_t>(room), std::size_t{6}});
                if (!length && failAtEnd)
                    return false;
                std::memcpy(destination, body.data() + offset, length);
                offset += length;
                received = static_cast<DWORD>(length);
                return true;
            });
    };
    char output[64]{};
    const int exactFit = static_cast<int>(feed.size() + 1);
    check(readFixture(feed, output, exactFit) && std::string(output) == feed &&
        ServerStatus(output).complete && ServerStatus(output).Population(2) == 0 &&
        ServerStatus(output).Population(3) == 700 && ServerStatus(output).Population(10) < 0,
        "short reads continue through EOF and keep full, zero and unknown populations distinct");
    check(!readFixture(feed, output, exactFit - 1) && !output[0] &&
        !readFixture(feed, output, sizeof output, true) && !output[0] &&
        !readFixture(feed + std::string("\0x", 2), output, sizeof output) && !output[0],
        "overflow, failed completion and embedded NUL discard the entire response");

    const auto loader = source_contract::Method(basedef, "int BASE_InitializeServerList()");
    check(!loader.empty(), "serverlist loader is available");
    if (!loader.empty()) {
        check(loader.find("WYD748_OpenServerListAsset(\"./serverlist.local.bin\", \"./serverlist.bin\")") != std::string::npos,
            "local serverlist takes precedence over the versioned table");
        const auto read = loader.find("WYD748_ReadServerList(fpBin, g_pServerList)");
        const auto reject = loader.find("if (!loaded)", read);
        const auto decode = loader.find("g_pServerList[k][j][i] -=", reject);
        check(read != std::string::npos && reject != std::string::npos &&
            decode != std::string::npos && read < reject && reject < decode,
            "serverlist must be complete before endpoint decoding");
    }

    char servers[2][2][64];
    std::memset(servers, 0x5a, sizeof servers);
    check(!WYD748_ReadServerList(nullptr, servers),
        "missing serverlist is rejected");
    char zeros[sizeof servers]{};
    check(std::memcmp(servers, zeros, sizeof servers) == 0,
        "missing serverlist clears stale endpoints");

    const auto fixtureDirectory = std::filesystem::temp_directory_path() /
        ("wyd-serverlist-" + std::to_string(GetCurrentProcessId()) + "-" +
            std::to_string(GetTickCount64()));
    // Use the error_code overloads: a fixture failure must fail a check, not
    // throw out of the suite and stop the remaining suites.
    std::error_code fixtureError;
    const bool createdFixtureDirectory = std::filesystem::create_directory(fixtureDirectory, fixtureError);
    check(createdFixtureDirectory, "local serverlist fixture directory is created");
    if (createdFixtureDirectory) {
        const auto localPath = fixtureDirectory / "serverlist.local.bin";
        const auto standardPath = fixtureDirectory / "serverlist.bin";
        {
            std::ofstream standard(standardPath, std::ios::binary);
            standard << std::string(sizeof servers, 'S');
        }
        {
            std::ofstream local(localPath, std::ios::binary);
            local << 'L';
        }
        std::FILE* selected = WYD748_OpenServerListAsset(localPath.string().c_str(),
            standardPath.string().c_str());
        check(selected && !WYD748_ReadServerList(selected, servers),
            "truncated local table fails closed instead of using the standard table");
        if (selected) std::fclose(selected);
        {
            std::ofstream local(localPath, std::ios::binary | std::ios::trunc);
            local << std::string(sizeof servers, 'L');
        }
        selected = WYD748_OpenServerListAsset(localPath.string().c_str(),
            standardPath.string().c_str());
        check(selected && WYD748_ReadServerList(selected, servers) && servers[0][0][0] == 'L',
            "complete local table overrides the standard table");
        if (selected) std::fclose(selected);
        HANDLE lockedLocal = CreateFileW(localPath.c_str(), GENERIC_READ, 0, nullptr,
            OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
        check(lockedLocal != INVALID_HANDLE_VALUE, "local serverlist fixture can be locked");
        if (lockedLocal != INVALID_HANDLE_VALUE) {
            selected = WYD748_OpenServerListAsset(localPath.string().c_str(),
                standardPath.string().c_str());
            check(selected == nullptr,
                "unreadable local table does not fall back to the standard endpoint");
            if (selected) std::fclose(selected);
            CloseHandle(lockedLocal);
        }
        std::filesystem::remove(localPath, fixtureError);
        selected = WYD748_OpenServerListAsset(localPath.string().c_str(),
            standardPath.string().c_str());
        check(selected && WYD748_ReadServerList(selected, servers) && servers[0][0][0] == 'S',
            "standard table is used when no local override exists");
        if (selected) std::fclose(selected);
        std::filesystem::remove(standardPath, fixtureError);
        std::filesystem::remove(fixtureDirectory, fixtureError);
        check(!fixtureError, "local serverlist fixture directory is removed");
    }

    char payload[sizeof servers];
    std::memset(payload, 0x35, sizeof payload);
    std::FILE* complete = nullptr;
    tmpfile_s(&complete);
    check(complete != nullptr, "complete serverlist fixture opens");
    if (complete) {
        const bool written = std::fwrite(payload, 1, sizeof payload, complete) == sizeof payload;
        std::rewind(complete);
        check(written && WYD748_ReadServerList(complete, servers) &&
            std::memcmp(servers, payload, sizeof servers) == 0,
            "complete serverlist remains unchanged before decoding");
        std::fclose(complete);
    }

    std::FILE* truncated = nullptr;
    tmpfile_s(&truncated);
    check(truncated != nullptr, "truncated serverlist fixture opens");
    if (truncated) {
        const bool written = std::fwrite(payload, 1, sizeof payload - 1, truncated) == sizeof payload - 1;
        std::rewind(truncated);
        check(written && !WYD748_ReadServerList(truncated, servers),
            "truncated serverlist is rejected");
        check(std::memcmp(servers, zeros, sizeof servers) == 0,
            "truncated serverlist clears partial endpoints");
        std::fclose(truncated);
    }

    std::FILE* oversized = nullptr;
    tmpfile_s(&oversized);
    check(oversized != nullptr, "oversized serverlist fixture opens");
    if (oversized) {
        const bool written = std::fwrite(payload, 1, sizeof payload, oversized) == sizeof payload &&
            std::fputc('X', oversized) != EOF;
        std::rewind(oversized);
        check(written && !WYD748_ReadServerList(oversized, servers),
            "oversized serverlist is rejected");
        check(std::memcmp(servers, zeros, sizeof servers) == 0,
            "oversized serverlist clears partial endpoints");
        std::fclose(oversized);
    }

    unsigned char shortRecord[28]{};
    unsigned char scaledRecord[36]{};
    const std::uint32_t scaledType = 520;
    std::memcpy(scaledRecord, &scaledType, sizeof scaledType);
    check(ValidateObjectFileRecords(shortRecord, sizeof shortRecord, 1, 10, 6) &&
        !ValidateObjectFileRecords(shortRecord, sizeof shortRecord - 1, 1, 10, 6) &&
        !ValidateObjectFileRecords(shortRecord, sizeof shortRecord, 0, 10, 6),
        "base object record requires all 28 bytes and an available slot");
    check(ValidateObjectFileRecords(scaledRecord, sizeof scaledRecord, 1, 10, 6) &&
        !ValidateObjectFileRecords(scaledRecord, sizeof scaledRecord - 1, 1, 10, 6),
        "scaled object record requires all 36 bytes");
    check(ObjectFileRecordSize(506) == 36 && ObjectFileRecordSize(507) == 28 &&
        ObjectFileRecordSize(518) == 36 && ObjectFileRecordSize(519) == 28 &&
        ObjectFileRecordSize(599) == 36 && ObjectFileRecordSize(600) == 28,
        "object record boundaries match the scene branches");
    check(ObjectFileSpatialKey(64, 96) == 0x00030002u &&
        ObjectFileSpatialKey(31, 31) == 0u &&
        ObjectFileSpatialKey(32, 32) == 0x00010001u,
        "field object spatial keys retain their legacy grid lanes");

    const auto ordinaryPositionValid = [&](float x, float y, float height,
        float offsetX = 0.0f, float offsetY = 0.0f) {
        std::memcpy(shortRecord + 4, &x, sizeof x);
        std::memcpy(shortRecord + 8, &y, sizeof y);
        std::memcpy(shortRecord + 12, &height, sizeof height);
        return ValidateObjectFileRecords(shortRecord, sizeof shortRecord, 1, 10, 6,
            offsetX, offsetY);
    };
    check(ordinaryPositionValid(-0.6f, 127.3f, -12.5f, 128.0f, 256.0f) &&
        ordinaryPositionValid(-2147483648.0f, 0.0f, 0.0f),
        "ordinary field records retain defined fractional and integer coordinates");
    check(!ordinaryPositionValid(std::numeric_limits<float>::quiet_NaN(), 0.0f, 0.0f) &&
        !ordinaryPositionValid(0.0f, std::numeric_limits<float>::infinity(), 0.0f) &&
        !ordinaryPositionValid(0.0f, 0.0f, std::numeric_limits<float>::quiet_NaN()) &&
        !ordinaryPositionValid(2147483648.0f, 0.0f, 0.0f) &&
        !ordinaryPositionValid(2147483520.0f, 0.0f, 0.0f, 128.0f),
        "malformed field records cannot reach undefined integer conversions");

    std::vector<unsigned char> seaRecords(11 * 28);
    const std::uint32_t seaType = 2;
    for (std::size_t i = 0; i < 11; ++i)
        std::memcpy(seaRecords.data() + i * 28, &seaType, sizeof seaType);
    check(ValidateObjectFileRecords(seaRecords.data(), 10 * 28, 20, 10, 6) &&
        !ValidateObjectFileRecords(seaRecords.data(), seaRecords.size(), 20, 10, 6),
        "a field may fill but not overflow its ten sea slots");

    std::vector<unsigned char> lightRecords(7 * 36);
    const std::uint32_t lightType = 511;
    for (std::size_t i = 0; i < 7; ++i)
        std::memcpy(lightRecords.data() + i * 36, &lightType, sizeof lightType);
    check(ValidateObjectFileRecords(lightRecords.data(), 6 * 36, 20, 10, 6) &&
        !ValidateObjectFileRecords(lightRecords.data(), lightRecords.size(), 20, 10, 6),
        "a field may fill but not overflow its six light slots");

    unsigned char leafRecord[28]{};
    const std::uint32_t leafType = 312;
    std::memcpy(leafRecord, &leafType, sizeof leafType);
    const auto leafPositionValid = [&](float x, float y) {
        std::memcpy(leafRecord + 4, &x, sizeof x);
        std::memcpy(leafRecord + 8, &y, sizeof y);
        return ValidateObjectFileRecords(leafRecord, sizeof leafRecord, 1, 10, 6);
    };
    check(leafPositionValid(126.5f, -0.6f) && leafPositionValid(10.0f, 127.3f),
        "native fractional leaf coordinates retain their truncated mask indices");
    check(!leafPositionValid(-1.0f, 0.0f) && !leafPositionValid(0.0f, -1.0f) &&
        !leafPositionValid(std::numeric_limits<float>::quiet_NaN(), 0.0f) &&
        !leafPositionValid(0.0f, std::numeric_limits<float>::infinity()) &&
        !leafPositionValid(2147483648.0f, 0.0f),
        "leaf records cannot produce negative or undefined mask indices");

    const auto objectLoader = LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp");
    check(objectLoader.find("ValidateObjectFileRecords(buff.get(), sz, MAX_OBJECT_LIST,") != std::string::npos &&
        objectLoader.find("std::extent_v<decltype(TMGround::m_pSeaList)>, MAX_LIGHT_CONTAINER") != std::string::npos,
        "field loader checks the real sea and light array capacities before constructing objects");

    const auto sample = FindSource("SOURCE/CLIENT/client748/Env/Field1616.dat");
    check(!sample.empty(), "field object assets are available");
    if (!sample.empty()) {
        std::size_t fieldCount = 0;
        bool allValid = true;
        for (const auto& entry : std::filesystem::directory_iterator(sample.parent_path())) {
            const auto name = entry.path().filename().string();
            if (!entry.is_regular_file() || entry.path().extension() != ".dat" ||
                name.rfind("Field", 0) != 0)
                continue;
            std::ifstream input(entry.path(), std::ios::binary);
            const std::vector<unsigned char> data{
                std::istreambuf_iterator<char>(input), std::istreambuf_iterator<char>()};
            const bool valid = !input.bad() &&
                ValidateObjectFileRecords(data.data(), data.size(), 4096, 10, 6);
            if (!valid)
                std::fprintf(stderr, "invalid field object asset: %s (%zu bytes)\n",
                    name.c_str(), data.size());
            allValid = allValid && valid;
            ++fieldCount;
        }
        check(fieldCount == 119 && allValid,
            "all 119 KR Field object files keep the shared record layout");
    }

    const auto sampleAsset = FindSource("SOURCE/CLIENT/client748/UI/selchar.txt");
    check(!sampleAsset.empty(), "7.48 character preview samples are available");
    if (!sampleAsset.empty()) {
        WYD748CharacterSample samples[4]{};
        const auto samplePath = sampleAsset.string();
        check(WYD748_LoadCharacterSamples(samplePath.c_str(), samples, 4),
            "all four native character previews load");
        check(samples[0].face == 1 && samples[0].helm == 1211 &&
            samples[0].left == 2891 && samples[3].face == 31 &&
            samples[3].body == 1646 && samples[3].refinement == 9,
            "native preview item indexes and refinement are preserved");
        check(!WYD748_LoadCharacterSamples(samplePath.c_str(), samples, 3) &&
            !WYD748_LoadCharacterSamples(nullptr, samples, 4),
            "missing path and undersized preview array are rejected");

        wchar_t executable[MAX_PATH]{};
        const DWORD executableLength = GetModuleFileNameW(nullptr, executable, MAX_PATH);
        check(executableLength > 0 && executableLength < MAX_PATH,
            "test executable path is available for preview fixtures");
        const auto fixturePath = std::filesystem::path(executable).parent_path() /
            ("selchar-invalid-test-" + std::to_string(GetCurrentProcessId()) + ".txt");
        const auto writeFixture = [&](const char* content) {
            std::ofstream output(fixturePath, std::ios::trunc);
            output << content;
            output.close();
            return output.good();
        };
        const auto invalidPath = fixturePath.string();
        const auto checkRejected = [&](const char* content, const char* name) {
            check(writeFixture(content), "invalid preview fixture can be written");
            samples[0].face = 777;
            check(!WYD748_LoadCharacterSamples(invalidPath.c_str(), samples, 4) &&
                samples[0].face == 777, name);
        };
        checkRejected("1,1211,1211,0,0,2891,9\n",
            "truncated preview table leaves the destination untouched");
        checkRejected("1,1211,1211,0,0,2891,9\n11,1346,no-item,0,0,2848,9\n21,1496,1496,0,0,2669,9\n31,1643,1646,0,0,2550,9\n",
            "malformed preview item is rejected before lookup");
        checkRejected("1,6500,1211,0,0,2891,9\n11,1346,1346,0,0,2848,9\n21,1496,1496,0,0,2669,9\n31,1643,1646,0,0,2550,9\n",
            "out-of-range preview item is rejected before lookup");
        checkRejected("1,1211,1211,0,0,2891,9\n11,1346,1346,0,0,2848,9\n21,1496,1496,0,0,2669,9\n31,1643,1646,0,0,2550,9 trailing\n",
            "trailing preview fields are rejected");
        std::error_code error;
        std::filesystem::remove(fixturePath, error);
        check(!error, "temporary preview fixture is removed");
    }

    const auto effectAsset = FindSource("SOURCE/CLIENT/client748/UI/EffectString.txt");
    check(!effectAsset.empty(), "7.48 effect name asset is available");
    if (!effectAsset.empty()) {
        char names[50][24]{};
        const auto effectPath = effectAsset.string();
        check(WYD748_LoadEffectStrings(effectPath.c_str(), &names[0][0], 50, 24, 1),
            "native effect names load into the indexed fixed-width table");
        check(std::strcmp(names[0], "") == 0 &&
            std::strcmp(names[1], "Slow") == 0 &&
            std::strcmp(names[39], "Exp") == 0 &&
            std::strcmp(names[40], "") == 0,
            "native effect indexes and absent later rows remain unchanged");

        wchar_t executable[MAX_PATH]{};
        const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
        check(length > 0 && length < MAX_PATH,
            "test executable path is available for effect fixtures");
        if (length > 0 && length < MAX_PATH) {
            const auto fixturePath = std::filesystem::path(executable).parent_path() /
                ("effect-string-invalid-test-" + std::to_string(GetCurrentProcessId()) + ".txt");
            const auto fixtureName = fixturePath.string();
            const auto rejected = [&](const char* content, const char* label) {
                std::ofstream output(fixturePath, std::ios::trunc);
                output << content;
                output.close();
                names[1][0] = 'X';
                check(output.good() &&
                    !WYD748_LoadEffectStrings(fixtureName.c_str(), &names[0][0], 50, 24, 1) &&
                    names[1][0] == 'X', label);
            };
            rejected("123456789012345678901234\n",
                "overlong effect name is rejected without publishing partial data");
            std::string tooMany;
            for (int index = 0; index < 50; ++index)
                tooMany += "Name\n";
            rejected(tooMany.c_str(),
                "effect table overflow is rejected without publishing partial data");
            std::error_code error;
            std::filesystem::remove(fixturePath, error);
            check(!error, "temporary effect fixture is removed");
        }
        check(!WYD748_LoadEffectStrings(nullptr, &names[0][0], 50, 24, 1) &&
            !WYD748_LoadEffectStrings(effectPath.c_str(), &names[0][0], 1, 24, 1),
            "missing path and out-of-range effect start index are rejected");
    }

    const auto uiStringAsset = FindSource("SOURCE/CLIENT/client748/UI/UIString.txt");
    check(!uiStringAsset.empty(), "7.48 English UI string asset is available");
    if (!uiStringAsset.empty()) {
        char labels[500][64]{};
        const auto assetPath = uiStringAsset.string();
        check(WYD748_LoadUIStrings(assetPath.c_str(), &labels[0][0], 500, 64),
            "native indexed UI strings load into the bounded table");
        check(std::strcmp(labels[1], "Connect") == 0 &&
            std::strcmp(labels[226], "C.C Mode(MC)") == 0 &&
            std::strcmp(labels[227], "C.C Mode(SC)") == 0 &&
            std::strcmp(labels[228], "Lv") == 0 && std::strcmp(labels[229], "Off") == 0 &&
            labels[231][0] == '\0',
            "UI string indexes and embedded spaces survive parsing");

        wchar_t executable[MAX_PATH]{};
        const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
        check(length > 0 && length < MAX_PATH,
            "UI string fixture directory is available");
        if (length > 0 && length < MAX_PATH) {
            const auto fixturePath = std::filesystem::path(executable).parent_path() /
                ("ui-string-invalid-test-" + std::to_string(GetCurrentProcessId()) + ".txt");
            const auto fixtureName = fixturePath.string();
            const auto rejected = [&](const std::string& content, const char* label) {
                std::ofstream output(fixturePath, std::ios::trunc);
                output << content;
                output.close();
                labels[1][0] = 'X';
                check(output.good() &&
                    !WYD748_LoadUIStrings(fixtureName.c_str(), &labels[0][0], 500, 64) &&
                    labels[1][0] == 'X', label);
            };
            rejected("1\tConnect\n500\tOutOfRange\n",
                "out-of-range UI index is rejected without partial publication");
            rejected("1\tConnect\n1\tDuplicate\n",
                "duplicate UI index is rejected without partial publication");
            rejected("1\tConnect\n2\t" + std::string(64, 'A') + "\n",
                "overlong UI label is rejected without partial publication");
            rejected("1\tConnect\n2\t\n",
                "missing UI label is rejected without partial publication");
            rejected(" \t\n\r\n",
                "empty UI table is rejected without partial publication");
            std::error_code error;
            std::filesystem::remove(fixturePath, error);
            check(!error, "temporary UI string fixture is removed");
            labels[1][0] = 'X';
            check(!WYD748_LoadUIStrings(fixtureName.c_str(), &labels[0][0], 500, 64) &&
                labels[1][0] == 'X', "missing UI table preserves existing labels");
        }
        check(!WYD748_LoadUIStrings(nullptr, &labels[0][0], 500, 64) &&
            !WYD748_LoadUIStrings(assetPath.c_str(), nullptr, 500, 64) &&
            !WYD748_LoadUIStrings(assetPath.c_str(), &labels[0][0], 1, 64) &&
            !WYD748_LoadUIStrings(assetPath.c_str(), &labels[0][0], 500, 1),
            "invalid UI string destinations and dimensions are rejected");
    }

    const auto itemNameAsset = FindSource("SOURCE/CLIENT/client748/Itemname.bin");
    check(!itemNameAsset.empty(), "7.48 item-name asset is available");
    if (!itemNameAsset.empty()) {
        constexpr std::size_t itemCount = 6500;
        constexpr std::size_t itemStride = 156;
        std::vector<char> items(itemCount * itemStride, 0);
        items[itemStride + 64] = 'K';
        const auto assetPath = itemNameAsset.string();
        check(WYD748_LoadItemNames(assetPath.c_str(), items.data(),
            itemCount, itemStride, 64),
            "native item-name records load into the 7.48 item table");
        check(std::strcmp(items.data() + itemStride, "Transknight") == 0 &&
            std::strcmp(items.data() + 6 * itemStride, "TransKnight") == 0 &&
            std::strcmp(items.data() + 5338 * itemStride, "Ideal_Stone") == 0 &&
            items[itemStride + 64] == 'K' && items[5339 * itemStride] == '\0',
            "item-name indexes, decoding, and non-name fields are preserved");

        wchar_t executable[MAX_PATH]{};
        const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
        check(length > 0 && length < MAX_PATH,
            "item-name fixture directory is available");
        if (length > 0 && length < MAX_PATH) {
            const auto fixturePath = std::filesystem::path(executable).parent_path() /
                ("item-name-invalid-test-" + std::to_string(GetCurrentProcessId()) + ".bin");
            const auto fixtureName = fixturePath.string();
            const auto encodeNameRecord = [](std::int32_t index, const char* name) {
                std::string bytes(68, '\0');
                std::memcpy(bytes.data(), &index, sizeof(index));
                for (std::size_t position = 0; position < 62 && name[position] != '\0'; ++position)
                    bytes[sizeof(index) + position] = static_cast<char>(
                        static_cast<unsigned char>(name[position] + position));
                return bytes;
            };
            const auto rejected = [&](const std::string& content, const char* label) {
                std::ofstream output(fixturePath, std::ios::binary | std::ios::trunc);
                output.write(content.data(), content.size());
                output.close();
                items[itemStride] = 'X';
                check(output.good() && !WYD748_LoadItemNames(fixtureName.c_str(),
                    items.data(), itemCount, itemStride, 64) &&
                    items[itemStride] == 'X' && items[itemStride + 64] == 'K', label);
            };
            rejected(encodeNameRecord(1, "Valid") + encodeNameRecord(-2, "Invalid"),
                "negative item index is rejected without partial publication");
            rejected(encodeNameRecord(1, "Valid") + encodeNameRecord(6500, "Invalid"),
                "out-of-range item index is rejected without partial publication");
            rejected(encodeNameRecord(1, "Valid") + encodeNameRecord(1, "Duplicate"),
                "duplicate item index is rejected without partial publication");
            rejected(encodeNameRecord(1, "Valid") + "tail",
                "truncated item-name record is rejected without partial publication");
            std::error_code error;
            std::filesystem::remove(fixturePath, error);
            check(!error, "temporary item-name fixture is removed");
        }
        check(!WYD748_LoadItemNames(nullptr, items.data(), itemCount, itemStride, 64) &&
            !WYD748_LoadItemNames(assetPath.c_str(), nullptr, itemCount, itemStride, 64) &&
            !WYD748_LoadItemNames(assetPath.c_str(), items.data(), itemCount, 63, 64) &&
            !WYD748_LoadItemNames(assetPath.c_str(), items.data(), itemCount, itemStride, 63) &&
            !WYD748_LoadItemNames(assetPath.c_str(), items.data(), itemCount, itemStride, 65),
            "invalid item-name destinations and dimensions are rejected");
    }

    const auto startupSource = LoadUnits("SOURCE/CLIENT/TMProject748/internal/app/scenes/",
        {"NewApp", "NewAppWindow", "NewAppServices"});
    const auto basedefSource = LoadBasedefSources();
    const auto socketSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/CPSock.cpp");
    const auto serialized = source_contract::Method(socketSource,
        "void CPSock::DispatchNetworkEvent(WPARAM socket, LPARAM notification,\n"
        "\tconst std::function<bool(const PacketView&)>& onPacket,\n"
        "\tconst std::function<void()>& onDisconnected)");
    const auto receiveLoop = serialized.find("ReadPacketView(&error, &detail)");
    const auto readError = serialized.find("if (error != 0)", receiveLoop);
    const auto closeOnError = serialized.find("CloseSocket();", readError);
    const auto notifyOnError = serialized.find("onDisconnected();", closeOnError);
    const auto dispatchCheck = serialized.find("!onPacket(packet)", notifyOnError);
    check(!serialized.empty() && receiveLoop != std::string::npos && readError != std::string::npos &&
        closeOnError != std::string::npos && notifyOnError != std::string::npos && dispatchCheck != std::string::npos &&
        receiveLoop < readError && readError < closeOnError && closeOnError < notifyOnError && notifyOnError < dispatchCheck &&
        startupSource.find("[this] { m_pObjectManager->OnPacketEvent(0, nullptr); }") != std::string::npos,
        "protocol errors close the socket and notify the scene before dispatch");
    check(startupSource.find("ReadItemName();") != std::string::npos &&
        startupSource.find("if (!ReadUIString())") != std::string::npos &&
        startupSource.find("ReadItemicon(") == std::string::npos &&
        basedefSource.find("g_itemicon") == std::string::npos,
        "7.48 startup keeps required item labels without the unused item-icon table");
    const auto captionGuard = startupSource.find("if (!ReadUIString())");
    const auto captionError = startupSource.find("Client UI string initialization failed", captionGuard);
    const auto captionExit = startupSource.find("return 0;", captionError);
    const auto priceLoad = startupSource.find("BASE_ReadItemPrice();", captionGuard);
    check(captionGuard != std::string::npos && captionError != std::string::npos &&
        captionExit != std::string::npos && priceLoad != std::string::npos &&
        captionGuard < captionError && captionError < captionExit && captionExit < priceLoad &&
        basedefSource.find("bool ReadUIString()") != std::string::npos &&
        basedefSource.find("return required_locale::Load(required_locale::Table::UI, UIString_Path, g_UIString,") != std::string::npos &&
        basedefSource.find("WYD748_LoadUIStrings, client_language::Session());") != std::string::npos,
        "startup stops before scene construction when the UI string table fails");
    check(sceneLoader.find("CopyRCIndexedCaption(g_UIString, stringIndex") != std::string::npos &&
        sceneLoader.find("static_cast<int>(_countof(g_UIString))") != std::string::npos &&
        sceneLoader.find("legacyInlineCaptions, MAX_STRING") == std::string::npos &&
        sceneLoader.find("stringIndex >= MAX_STRING") == std::string::npos,
        "RC preflight and caption copying use the actual UI table bounds");

    const auto readAsset = [](const char* path) {
        const auto found = FindSource(path);
        if (found.empty())
            return std::vector<unsigned char>{};
        std::ifstream input(found, std::ios::binary);
        return std::vector<unsigned char>(std::istreambuf_iterator<char>(input),
            std::istreambuf_iterator<char>());
    };
    const auto clientAttribute = readAsset("SOURCE/CLIENT/client748/Env/AttributeMap.dat");
    const auto serverAttribute = readAsset("SOURCE/SERVER/data/world/maps/AttributeMap.dat");
    check(clientAttribute.size() == 1048580 && serverAttribute.size() == 1048576 &&
        std::equal(serverAttribute.begin(), serverAttribute.end(), clientAttribute.begin()),
        "the server consumes the complete 7.48 client attribute payload");
    const auto clientHeight = readAsset("SOURCE/CLIENT/client748/Env/HeightMap.dat");
    const auto serverHeight = readAsset("SOURCE/SERVER/data/world/maps/HeightMap.dat");
    check(clientHeight.size() == 16777216 && clientHeight == serverHeight,
        "the client and server load an identical world height map");
    check(startupSource.find("!BASE_InitializeHeightMap()") != std::string::npos &&
        basedefSource.find("sharedHeightMap[worldY * SharedHeightMapWidth + worldX]") != std::string::npos &&
        basedefSource.find("BASE_ApplyAttribute(char* pHeight, int size)") != std::string::npos,
        "client startup requires the shared height map before route masks are projected");
    const auto applyAttribute = source_contract::Method(basedefSource, "void BASE_ApplyAttribute(char* pHeight, int size)");
    check(source_contract::Before(applyAttribute, "if (!pHeight || size <= 0 || size > g_HeightWidth)", "pHeight +") &&
        source_contract::Before(applyAttribute, "worldX >= SharedHeightMapWidth || worldY >= SharedHeightMapWidth",
            "g_pAttribute[worldY >> 2][worldX >> 2]") &&
        source_contract::Before(applyAttribute, "row[localX] = height_window::BlockedHeight", "else if (sharedHeightMapLoaded)"),
        "B05#03 height projection checks the destination and blocks world edges before reading attributes");

    const auto ccModeScene = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp");
    const auto renderer = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp");
    const auto restore = source_contract::Method(renderer, "HRESULT RenderDevice::RestoreDeviceObjects()");
    const auto invalidate = source_contract::Method(renderer, "HRESULT RenderDevice::InvalidateDeviceObjects()");
    check(restore.find("font_gdi::Ensure(") != std::string::npos &&
        restore.find("return E_FAIL;") != std::string::npos &&
        invalidate.find("font_gdi::Release(") != std::string::npos,
        "GDI font restoration propagates failure and invalidation retires its resources");
    const auto initialize = source_contract::Method(renderer, "int RenderDevice::Initialize(HWND hWnd)");
    check(source_contract::Before(initialize, "m_nativeFrame->Open(hWnd)", "RestoreDeviceObjects()") &&
        source_contract::Before(initialize, "RestoreDeviceObjects()", "InitTextureManager()"),
        "initialization checks DX11 presentation and GDI before initializing textures");
    check(source_contract::Before(initialize, "m_nativeFrame->Open(hWnd)", "m_nativeFrame.reset()") &&
        source_contract::Before(initialize, "m_nativeFrame.reset()", "RestoreDeviceObjects()"),
        "initialization discards the incomplete renderer when DX11 open fails");
    const auto textures = LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp");
    const auto retireTextures = source_contract::Method(textures, "void TextureManager::ReleaseNotUsingTexture()");
    check(source_contract::Before(retireTextures, "g_pDevice ? g_pDevice->NativeFrame() : nullptr", "if (!renderer)") &&
        source_contract::Before(retireTextures, "if (!renderer)", "for (int nIndex") &&
        retireTextures.find("NativeFrame()") == retireTextures.rfind("NativeFrame()"),
        "B12#13 texture retirement requires one live renderer before scanning the cache");
    const auto nativeOpen = source_contract::Method(graphics, "HRESULT FrameRenderer11::Open(HWND window)");
    const auto recover = source_contract::Method(graphics, "HRESULT FrameRenderer11::HandleDeviceLoss(HRESULT result, bool reopening)");
    check(source_contract::Before(nativeOpen, "if (FAILED(result))", "pipeline_.Create(device_.Device())") &&
        source_contract::Before(recover, "recovery_.Failure(", "ReleaseDeviceResources()"),
        "renderer checks device creation and releases its resources on loss");
    const auto drawSkin = source_contract::Method(graphics,
        "void FrameRenderer11::DrawSkin(const CMesh& mesh, int textureIndex, char alpha, bool bright, bool modulateTextureAlpha,\n"
        "    const RenderDevice& reference, TextureManager& textures, const textured_draw11::SkinPassState* skinPass)");
    const auto completeDye = source_contract::Method(drawSkin, "if (pass.overlay && pass.dyeSheen && pass.dyePalette)");
    check(completeDye.find("style.minAlpha = 0;") != std::string::npos &&
        source_contract::Before(drawSkin, "pass.dyeSheen = pass.dyePalette = nullptr;",
            "pipeline_.DrawWorldMesh("),
        "B12#07 only a complete skin dye pass overrides the alpha reference");
    const auto treeRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMTree.cpp"), "int TMTree::Render()");
    const auto leafRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLeaf.cpp"), "int TMLeaf::Render()");
    check(source_contract::Before(treeRender, "ScopedRenderState<D3DRS_ALPHAREF>", "SetRenderState(D3DRS_ALPHAREF") &&
        source_contract::Before(leafRender, "skinPass.alphaCutout = false;", "fade.modulateTextureAlpha, &skinPass") &&
        source_contract::Lacks(leafRender, "SetRenderState("),
        "B14#05 leaf fading uses a local pass and tree rendering restores its alpha reference");
    const auto fishRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMFish.cpp"), "int TMFish::Render()");
    const auto shipRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMShip.cpp"), "int TMShip::Render()");
    const auto butterflyRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMButterFly.cpp"), "int TMButterFly::Render()");
    check(source_contract::Before(fishRender, "skinPass.alphaReference = 0xAAu;", "false, &skinPass") &&
        source_contract::Before(shipRender, "skinPass.blend = textured_draw11::Blend::Opaque;", "false, &skinPass") &&
        source_contract::Before(butterflyRender, "skinPass.SetDepthWrite(m_nBD == 2)", "false, &skinPass") &&
        source_contract::Lacks(fishRender, "SetRenderState(") && source_contract::Lacks(shipRender, "SetRenderState(") &&
        source_contract::Lacks(butterflyRender, "SetRenderState("),
        "B10#12 fish, ship and butterfly use local draw state");
    check(source_contract::Before(drawSkin, "skinPass ? *skinPass : reference.InheritSkinPass()", "drawState.MinAlpha(alpha)") &&
        source_contract::Before(drawSkin, "pass.blend = drawState.blend;", "pipeline_.DrawWorldMesh(") &&
        source_contract::Before(drawSkin, "pass.depth = drawState.depth;", "pipeline_.DrawWorldMesh("),
        "B10#12 an explicit skin pass supplies DX11 state and other callers inherit the current state");
    const auto humanRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp"), "int TMHuman::Render()");
    const auto capeBlend = source_contract::Method(humanRender, "if (m_cCoinArmor == 1 || remoteShadow)");
    check(source_contract::Before(humanRender, "m_pSkinMesh->m_cDefaultAlpha = remoteShadow ? 0 : 1;",
        "if (goldArmor)") &&
        source_contract::Before(humanRender, "if (m_cCoinArmor == 1 || remoteShadow)", "if (m_cMantua > 0") &&
        capeBlend.find("SetRenderState(D3DRS_ALPHABLENDENABLE, 0)") != std::string::npos &&
        capeBlend.find("D3DBLEND_INVSRCALPHA") != std::string::npos,
        "shadow and gold armor initialize body alpha and restore normal cape blending");
    const auto frameRenderer = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp");
    for (const char* selector : {"MeshOverlay SelectSkinOverlay(const CMesh& mesh)",
        "MeshOverlay SelectInventoryOverlay(int grade, short legend)"})
    {
        const auto body = source_contract::Method(frameRenderer, selector);
        check(body.find("Overlay::Add}") != std::string::npos && body.find("SmoothAdd") == std::string::npos &&
            body.find("m_bIntel") == std::string::npos,
            "refined armor and icons add the glow to a single base on every adapter");
    }
    const auto sky = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp");
    const auto skyRender = source_contract::Method(sky, "int TMSky::Render()");
    const auto skyFrame = source_contract::Method(sky, "int TMSky::FrameMove(unsigned int dwServerTime)");
    const auto lastCell = skyFrame.find("cellX == 31 && cellY == 31");
    const auto lastCellClear = skyFrame.find("m_dwClearColor = 0;", lastCell);
    check(source_contract::InOrder(lastCell, lastCellClear) &&
        source_contract::InOrder(lastCellClear, skyFrame.find("cellX >= 28", lastCell)),
        "every indoor cell sets its own clear color");
    const auto deviceState = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp");
    check(skyFrame.find("ESCENE_SELECT_SERVER") == std::string::npos &&
        skyFrame.find("FogList[9]") == std::string::npos &&
        deviceState.find("nativeRange ? m_fFogStart : m_fFogStart + sightLength - 8.0f") != std::string::npos &&
        deviceState.find("nativeRange ? m_fFogEnd : m_fFogEnd + sightLength - 15.0f") != std::string::npos,
        "the login scene uses the native open-field fog range");
    check(source_contract::InOrder(skyRender.find("ESCENE_SELECT_SERVER"), skyRender.find("SkyDepth::Dome : SkyDepth::Background")),
        "the login sky hides the ground beyond the dome");
    const auto fogColor = source_contract::Method(sky, "const unsigned int (&TMSky::FogColor(int state))[3]");
    check(fogColor.find("ESCENE_TYPE::ESCENE_FIELD") != std::string::npos &&
        fogColor.find("(field ? g_LightingProfile.horizon : g_LightingProfile.sky)[state]") != std::string::npos &&
        source_contract::Method(sky, "void TMSky::SetWeatherState(int nState)").find("FogColor(SkyStateIndex(") != std::string::npos &&
        skyFrame.find("FogColor(from)") != std::string::npos && skyFrame.find("FogColor(to)") != std::string::npos,
        "the field fog follows the sky at the horizon, also during a sky change");
    check(skyFrame.find("g_ClipFar = 90.0f") == std::string::npos, "the snow field draws to the end of its fog");
    const auto skinFog = frameRenderer.find("style.surface.fog.start = fog.start;");
    check(skinFog != std::string::npos &&
        frameRenderer.find("style.surface.fog.end = fog.end * (skin.m_nBoneAniIndex == 61 ? 1.4f : 1.0f);", skinFog) != std::string::npos &&
        frameRenderer.find("reference.m_fFogEnd") == std::string::npos,
        "characters and the ground have the same fog range");
    const auto farGround = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp");
    check(source_contract::InOrder(farGround.find("? g_pDevice->SceneFog().end"),
        farGround.find("insideFog = insideFog || vTemp.z < farthestDepth;")) &&
        farGround.find("if (onScreen && insideFog)\n                {") != std::string::npos,
        "ground past the outdoor fog leaves the sky visible");
    const auto login = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp");
    check(login.find("m_pSnow->SetActive(g_nSelServerWeather == 2);") != std::string::npos,
        "the login scene activates its snow");
    const std::string celestialGate = "ShowsStarsAndMoon(m_nState, pMesh->m_nTextureIndex[0], m_nTextureIndex)";
    check(source_contract::Before(skyRender, celestialGate, "RenderAtCamera(star, vecCam);") &&
        source_contract::Before(skyFrame, celestialGate, "star.FrameMove(dwServerTime);"),
        "B14#01 sky update and draw share the stars and moon gate");
    const auto skyStars = source_contract::Method(sky, "TMSky::TMSky()");
    check(skyStars.find("m_vecPosition.y = (0.5f - distance / 50.0f) * 20.0f;") != std::string::npos &&
        skyStars.find("m_fBaseAlpha = 0.7f;") != std::string::npos &&
        skyStars.find("i < StarCount") != std::string::npos,
        "stars stay above the camera, and the project draws them brighter than 7.48");
    const auto groundRender = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp"), "int TMGround::Render()");
    check(source_contract::Before(groundRender, "viewportHeight = static_cast<float>(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)",
        "(1.0f - vPosTransformed.y) * viewportHeight / 2.0f") &&
        groundRender.find("vPosInY < viewportHeight + verticalMargin") != std::string::npos,
        "B14#02 terrain culling uses the same height for projection and clipping");
    const auto floatSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMFloat.cpp");
    const auto waterUpdate = source_contract::Method(floatSource, "int TMFloat::FrameMove(unsigned int dwServerTime)");
    check(source_contract::Before(waterUpdate, "water && dwServerTime - m_dwWaterTime > 500u", "water->m_vecPosition =") &&
        source_contract::Before(waterUpdate, "water->m_vecPosition =", "m_dwWaterTime = dwServerTime;"),
        "B14#06 a live water effect consumes its update interval");
    const auto objectLoad = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp"),
        "int TMObjectContainer::Load(const char* szFileName)");
    const auto leafLoad = source_contract::Method(objectLoad, "else if (dwObjType >= 311 && dwObjType <= 322)");
    check(source_contract::Before(objectLoad, "if (!g_pCurrentScene)", "_open(szFileName") &&
        source_contract::Before(leafLoad, "if (!m_pGround)", "m_pGround->m_pVAttrData") &&
        source_contract::Before(objectLoad, "GroundColorByte(GCol.a)", "g_pCurrentScene->GroundSetColor"),
        "B14#07 object load checks its owners and saturates terrain channels before blending");
    const auto treeUpdate = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMTree.cpp"), "int TMTree::FrameMove(unsigned int dwServerTime)");
    check(treeUpdate.find("Emissive.g = (g_pDevice->m_colorBackLight.g * 0.4f) + (color.g * 0.4f)") != std::string::npos &&
        treeUpdate.find("Emissive.b = (g_pDevice->m_colorBackLight.b * 0.4f) + (color.b * 0.4f)") != std::string::npos,
        "B14#09 tree emissive channels match the light and terrain channels");
    const auto terrainLoader = source_contract::Method(LoadSource(
        "SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp"),
        "int TMGround::LoadTileMap(const char* szFileName)");
    const auto initialTerrainCheck = source_contract::Method(terrainLoader, "if (m_bFirst == 1)");
    const auto rejectedTerrain = source_contract::Method(initialTerrainCheck, "if (!valid)");
    check(source_contract::Before(terrainLoader, "if (m_bFirst == 1)", "fopen_s(&fp, szFileName") &&
        source_contract::Before(initialTerrainCheck, "fread(&m_nCheckSum", "cdata_integrity::Checksum") &&
        source_contract::Before(initialTerrainCheck, "return 0;", "m_bFirst = 0;") &&
        source_contract::Before(rejectedTerrain, "if (auto* scene = g_pCurrentScene)", "scene->m_bCriticalError = 1;"),
        "B14#11 terrain rejects an invalid first checksum before publishing a loaded map");
    const auto dungeonSky = source_contract::Method(skyFrame, "if (RenderDevice::m_bDungeon == 1)");
    check(source_contract::Before(dungeonSky, "focus ? focus->m_vecPosition", "const int cellY") &&
        dungeonSky.find("cellX >= 28 && cellX <= 30 && cellY >= 27 && cellY <= 28") != std::string::npos,
        "B14#15 the class 1 sky uses the focused actor and checks both axes in cells");
    const auto leafSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLeaf.cpp");
    const auto leafInit = source_contract::Method(leafSource, "int TMLeaf::InitObject()");
    const auto leafRestore = source_contract::Method(leafSource, "void TMLeaf::RestoreDeviceObjects()");
    check(leafInit.find("RestoreDeviceObjects();") != std::string::npos &&
        source_contract::Before(leafRestore, "m_pSkinMesh->RestoreDeviceObjects();", "m_pSkinMesh->m_dwFPS = 80;"),
        "B14#13 both leaf skin creation paths set the original animation rate");
    const auto capture = source_contract::Method(renderer, "void RenderDevice::SaveNativeFrame()");
    const auto baseDevice = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp");
    const auto jpeg = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/ScreenshotJpeg.cpp");
    check(source_contract::Before(capture, "m_nativeFrame->ReadFrame(", "screenshot_pixels::RowToBgr24(") &&
        source_contract::Before(capture, "screenshot_pixels::RowToBgr24(", "SaveScreenshot(width, height, rows)") &&
        capture.find("if (FAILED(result))") != std::string::npos &&
        baseDevice.find("SaveNextBgr24Jpeg(L\"ScreenShot\"") != std::string::npos &&
        jpeg.find("Capture%04d.jpg") != std::string::npos && jpeg.find("GUID_ContainerFormatJpeg") != std::string::npos,
        "native screenshots check readback and preserve JPEG numbering and failure logging");
    check(source_contract::Before(jpeg, "CreateDirectoryW(directory", "GetTempFileNameW(directory") &&
        source_contract::Before(jpeg, "EncodeBgr24Jpeg(factory.value, temporary", "MoveFileW(temporary, path)"),
        "CS-005 the capture directory exists before staging and only completed JPEGs are published");
    {
        // The window caption is the player-facing product name. Several game
        // windows may run at once; the server limits authenticated clients per IP.
        const auto paths = LoadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/TMPaths.h");
        const auto app = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp");
        check(paths.find("GameWindow_Title = L\"WYD 7.48\";") != std::string::npos,
            "the game window is titled WYD 7.48");
        check(!app.empty() && app.find("FindWindowA(") == std::string::npos,
            "the client has no single-instance gate");

        const auto sea = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp");
        const auto seaFrame = source_contract::Method(sea, "int TMSea::FrameMove(unsigned int dwServerTime)");
        const auto seaCreate = source_contract::Method(sea, "int TMSea::InitObject()");
        check(source_contract::Before(seaFrame, "if (m_nGridNumX == 0", "UpdateGridVertices(vertices_.data(),") &&
            source_contract::Before(seaCreate, "SeaGridIsValid(", "vertices_.resize(") &&
            source_contract::Before(seaCreate, "indices_.resize(", "FillGridIndices(indices_.data())"),
            "sea updates only initialized CPU buffers with validated grid extents");
    }
    {
        const auto begin = source_contract::Method(renderer, "int RenderDevice::Lock(int bClear)");
        const auto end = source_contract::Method(renderer, "int RenderDevice::Unlock(int bEnd)");
        const auto deviceFrameSource = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp");
        const auto frame = source_contract::Method(deviceFrameSource, "HRESULT NewApp::RenderScene()");
        check(source_contract::Before(begin, "m_dwActualClearColor = m_dwClearColor;", "BeginFrame(m_hWnd, m_dwActualClearColor)") &&
            begin.find("CheckNativeFrame(") != std::string::npos,
            "production begin checks the native frame and forwards the clear color");
        check(source_contract::Before(end, "m_nativeFrame->CancelFrame()", "m_nativeFrame->Present()") &&
            source_contract::Before(end, "m_nativeFrame->ApplyFrameBrightness(", "m_nativeFrame->Present()") &&
            end.find("CheckNativeFrame(m_nativeFrame->Present()) == S_OK") != std::string::npos,
            "the frame cancels cleanly or presents once with brightness and checked status");
        check(frame.find("device_frame::Scene<RenderDevice> frame(*m_pRenderDevice);") != std::string::npos &&
            source_contract::Before(frame, "if (!m_pRenderDevice || !m_pObjectManager", "if (!frame.Begin(1))") &&
            source_contract::Before(frame, "if (!frame.Begin(1))", "m_pObjectManager->RenderObject();") &&
            source_contract::Before(frame, "!m_pRenderDevice->SetViewVector(", "m_pObjectManager->RenderObject();"),
            "a frame stops before world rendering if required dependencies or setup fail");
        check(source_contract::Before(frame, "m_pObjectManager->RenderObject();", "m_pObjectManager->RenderControl();") &&
            source_contract::Before(frame, "m_pObjectManager->RenderControl();", "if (!frame.End(1))") &&
            frame.find("render_control_list::FrameCleanup clearControls") != std::string::npos,
            "world and UI share one checked presentation with frame-scoped control cleanup");
    }
    {
        // A buff that SkillUse consumed without casting must not stall the
        // C.C. loop: only a recorded cast ends the frame.
        const auto buffScan = ccModeScene.find("if (cc_mode::IsAutomaticBuff(idxSkill))");
        const auto skillUse = ccModeScene.find("SkillUse(nSX, nSY, GroundGetPickPos(), dwServerTime, 0, targetsSelf ? m_pMyHuman : nullptr,", buffScan);
        const auto castCheck = ccModeScene.find("if (m_dwSkillLastTime[idxSkill] != lastCast)", skillUse);
        check(skillUse != std::string::npos && castCheck != std::string::npos &&
            ccModeScene.find("skill_request::Invocation::Automatic);", skillUse) < castCheck &&
            ccModeScene.find("cc_mode::BuffDelayMs(") == std::string::npos &&
            ccModeScene.find("!IsSkillCoolingDown(static_cast<unsigned char>(idxSkill), dwServerTime)") != std::string::npos &&
            ccModeScene.find("restoreManualTarget();", skillUse) < castCheck &&
            ccModeScene.find("if (used == 1)") == std::string::npos,
            "C.C. retries buffs at skill cooldown and preserves auxiliary manual targets");
        const auto hpFeed = ccModeScene.find("cc_mode::BelowThreshold(nMountHP");
        const auto hpPotion = ccModeScene.find("UseHPotion()", hpFeed);
        const auto mpPotion = ccModeScene.find("UseMPotion()", hpPotion);
        const auto hunger = ccModeScene.find("cc_mode::Hungry(nMountFeed)", mpPotion);
        const auto buffs = ccModeScene.find("cc_mode::IsAutomaticBuff(idxSkill)", hunger);
        const auto support = ccModeScene.find("if (g_GameAuto == 3)", buffs);
        const auto physicalAttack = ccModeScene.find("if (g_GameAuto == 1)", support);
        check(hpFeed != std::string::npos && source_contract::InOrder(hpFeed, hpPotion) && source_contract::InOrder(hpPotion, mpPotion) &&
            source_contract::InOrder(mpPotion, hunger) && source_contract::InOrder(hunger, buffs) && source_contract::InOrder(buffs, support) && support < physicalAttack &&
            physicalAttack != std::string::npos,
            "reference order is mount HP, potions, hunger, buffs, support stop, attacks");
        check(ccModeScene.find("g_GameAuto_mountValue > 0 && cc_mode::Hungry(nMountFeed) && FeedMount()") != std::string::npos,
            "DA-03 the feed switch disables the hunger branch as well as the HP threshold");
        const auto gameAuto = source_contract::Method(ccModeScene, "void TMFieldScene::GameAuto()");
        const auto physical = source_contract::From(gameAuto, "if (g_GameAuto == 1)");
        const auto acquisition = source_contract::From(physical, "auto pTarget = (TMHuman*)m_pHumanContainer->m_pDown;");
        check(source_contract::Before(acquisition, "while (pTarget)", "MAutoAttack(pTarget, 0)") &&
            source_contract::Before(acquisition, "pTarget == m_pMyHuman || pTarget->m_sDelayDel || pTarget->m_dwDelayDel",
                "MAutoAttack(pTarget, 0)") &&
            source_contract::Before(acquisition, "m_AutoPostionUse == cc_mode::Fixed", "MAutoAttack(pNode, 1)"),
            "B04a#01 fixed melee considers the final live actor and returns before pursuit");
        const auto magic = source_contract::From(gameAuto, "if (g_GameAuto == 2)");
        check(source_contract::Before(magic, "field_action::ValidShortSkillSlot(selectedSlot)",
                "g_pObjectManager->m_cShortSkill[selectedSlot]") &&
            source_contract::Before(magic, "field_action::ResolveShortSkill(",
                "if (resolvedSkill < 0)") &&
            source_contract::Before(magic, "if (resolvedSkill < 0)", "SkillManaCost(attackSkill)") &&
            source_contract::Before(magic, "IsSkillCoolingDown(attackSkill, dwServerTime)",
                "AutoSkillUse(nX, nY") && source_contract::Lacks(magic, "cSkillIndex += 95"),
            "magic C.C. uses the validated belt decoder before the class, mana and target checks");
    }
    check(ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kCombatOff, \"Off\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kCombatPhysical, \"Physical\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kCombatMagic, \"Magic\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kCombatSupport, \"Support\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kMoveFree, \"Free\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kMoveCycle, \"Cycle\")") != std::string::npos &&
        ccModeScene.find("ui_text::RowOr(g_UIString, ui_text::kMoveFixed, \"Fixed\")") != std::string::npos,
        "7.48 compact combat controls use locale resources with English fallbacks");

    {
        const auto inventory = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp");
        const auto removeItem = source_contract::Method(inventory, "int TMFieldScene::OnPacketRemoveItem(MSG_STANDARDPARM* pStd)");
        check(!removeItem.empty() && removeItem.find("DeleteObject(g_pObjectManager->GetItemByID(pStd->Parm))") != std::string::npos &&
            removeItem.find("DeleteObject(pStd->Parm)") == std::string::npos,
            "ground-item removal cannot select an actor with a colliding numeric ID");
        const auto human = LoadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp");
        const auto retire = source_contract::Method(human, "void TMHuman::DelayDelete()");
        check(!retire.empty() && source_contract::InOrder(retire.find("actor_lifetime::MayDelayDelete(this, m_pParentScene, ESCENE_TYPE::ESCENE_FIELD)"),
            retire.find("m_dwDelayDel =")) && retire.find("m_pMyHuman = nullptr") == std::string::npos,
            "production retirement protects the local field actor before mutating lifetime state");
        const auto buffGate = human.find("if (m_nClass <= 8 || (m_dwID > 0 && m_dwID < 1000))");
        check(buffGate != std::string::npos && source_contract::InOrder(buffGate, human.find("new TMSkillMagicShield(this, 0)")) &&
            source_contract::InOrder(buffGate, human.find("new TMSkillMagicShield(this, 4)")),
            "transformed players keep Magic Shield, Rescue, element and Cancelation visuals; monsters stay excluded");
        const auto tree = LoadSource("SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp");
        const auto detach = source_contract::Method(tree, "void TreeNode::DeleteOwner(TMObject* pOwner)");
        check(detach.find("tree_attachment::ClearOwner(this, pOwner)") != std::string::npos,
            "production owner detachment uses the tested iterative descendant traversal");
        const auto manager = LoadSource("SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp");
        const auto lookup = source_contract::Method(manager, "TreeNode* ObjectManager::GetNodeByID(unsigned int dwID)");
        check(lookup.find("FindLiveNode(g_pCurrentScene, dwID)") != std::string::npos,
            "B06#06 generic deletion lookup searches scene contents as tree nodes");
        const auto byId = source_contract::Method(manager, "void ObjectManager::DeleteObject(unsigned int dwID)");
        check(byId.find("DeleteObject(pNode)") != std::string::npos,
            "ID-based deletion shares final owner detachment with pointer-based deletion");
        const auto window = LoadSource("SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp");
        const auto network = source_contract::Method(window, "ExtractedFlow NewApp::OnNetworkMessage(DWORD& wParam, int& lParam)");
        check(network.find("DispatchNetworkEvent(") != std::string::npos && network.find("ReadPacketView(") == std::string::npos,
            "window packet dispatch uses the tested serialized socket boundary");
    }
    {
        const auto mesh = LoadSource("SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp");
        const auto load = source_contract::Method(mesh, "int CMesh::LoadMesh(char* file)");
        check(!load.empty() && source_contract::InOrder(load.find("skin_mesh_load::Plan("), load.find("malloc(")) &&
            source_contract::InOrder(load.find("skin_mesh_load::Indices(indices.data(), header)"), load.find("entry.pMesh = pending.release()")) &&
            source_contract::Before(load, "mesh->SetSkinData(", "entry.pMesh = pending.release()"),
            "production skin loader validates extents and publishes only after checking and storing geometry");
        check(load.find("malloc(160)") == std::string::npos && load.find("strnlen_s(file, pathCapacity)") != std::string::npos &&
            load.find("skin_mesh_load::Positions(") != std::string::npos && load.find("skin_mesh_load::Indices(") != std::string::npos,
            "production skin loader binds checked path, position, index and palette helpers");
        const auto prepare = source_contract::Method(mesh, "bool CMesh::PrepareDraw(int& textureIndex, char& alpha) const");
        const auto native = source_contract::Method(mesh,
            "int CMesh::Render(const WydMATRIX& world, bool bright, bool modulateTextureAlpha,\n"
            "    const textured_draw11::SkinPassState* skinPass)");
        const auto rejection = "if (!PrepareDraw(textureIndex, cAlpha)) return 0;";
        check(prepare.find("if (!m_pBoneOffset[i]) return false") != std::string::npos &&
            source_contract::InOrder(native.find(rejection), native.find("DrawEquipment(")) &&
            source_contract::InOrder(native.find(rejection), native.find("DrawSkin(")) &&
            native.find("GetCommonMesh(") == std::string::npos && native.find("m_pd3dDevice") == std::string::npos,
            "DX11 rejects an unlinked bone palette and equipment uses checked native resources");
    }
    return failures;
}
