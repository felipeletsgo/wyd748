#include "SourceMethod.h"

#include <algorithm>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

namespace {
std::string ReadSceneUnit(const char* filename)
{
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length == MAX_PATH)
        return {};
    auto current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 8 && !current.empty(); ++depth) {
        const auto candidate = current / "SOURCE/CLIENT/TMProject748/internal/app/scenes" / filename;
        std::ifstream input(candidate, std::ios::binary);
        if (input) {
            std::string source{std::istreambuf_iterator<char>(input), {}};
            source.erase(std::remove(source.begin(), source.end(), '\r'), source.end());
            return source;
        }
        current = current.parent_path();
    }
    return {};
}
}

// FUN_0045ee28 opens the Hell Gate store for a head-51 NPC inside the Hell Gate
// (x/128 13-14, y/128 28) before any merchant-type branch, and that NPC becomes
// the TargetID of the 0x2BD purchase (FUN_004640e5).
int RunHellStoreClickContractTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL hell store click: %s\n", message);
        }
    };

    const auto input = ReadSceneUnit("TMFieldSceneInput.cpp");
    const auto click = source_contract::Method(input,
        "int TMFieldScene::MouseClick_NPC(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime)");
    check(!click.empty(), "MouseClick_NPC is defined");
    const auto store = click.find("pOver->m_sHeadIndex == 51 &&");
    const auto shop = click.find("(pOver->m_stScore.Merchant & 0xF) == 1");
    const bool storeBeforeShop = source_contract::InOrder(store, shop);
    check(storeBeforeShop, "the store check precedes the merchant branches");
    const auto branch = storeBeforeShop ? click.substr(store, shop - store) : std::string{};
    check(branch.find(">> 7 == 13") != std::string::npos && branch.find(">> 7 == 14") != std::string::npos &&
        branch.find(">> 7 == 28") != std::string::npos, "the native region gates the store");
    check(source_contract::Before(branch, "const bool opening = m_pHellgateStore->IsVisible() == 0;",
        "m_dwHellStoreID = opening ? pOver->m_dwID : 0;"),
        "opening binds the clicked NPC and closing clears the purchase target");
    check(source_contract::Before(branch, "m_dwHellStoreID = opening ? pOver->m_dwID : 0;",
        "SetVisibleHellGateStore(opening ? 1 : 0);"), "target and panel change together");
    const auto ui = ReadSceneUnit("TMFieldSceneUI.cpp");
    check(ui.find("m_pHellgateStore = static_cast<SPanel*>(m_pControlContainer->FindControl(6185u))") != std::string::npos &&
        ui.find("m_pHellStoreDesc = static_cast<SListBox*>(m_pControlContainer->FindControl(6201u))") != std::string::npos &&
        ui.find("m_pGridHellStore = static_cast<SGridControl*>(m_pControlContainer->FindControl(6208u))") != std::string::npos,
        "A02-06 the live store owns its existing panel, description and grid bindings");
    check(source_contract::Before(ui, "FindControl(6208u)", "m_pGridHellStore->m_bSelectEnable = 1;") &&
        source_contract::Before(ui, "FindControl(6208u)", "m_pGridHellStore->m_eGridType = TMEGRIDTYPE::GRID_SHOP;"),
        "the Hell Gate sale area accepts items through the merchant grid handler");

    const auto scene = ReadSceneUnit("TMFieldScene.cpp");
    check(scene.find("stHellBuy.Header.Type = 701;") != std::string::npos &&
        scene.find("stHellBuy.TargetID = m_pMessageBox->m_dwArg;") != std::string::npos,
        "the confirmation sends 0x2BD to the stored target");
    check(scene.find("m_pMessageBox->m_dwArg = m_dwHellStoreID;") != std::string::npos,
        "the confirmation box carries the store target");
    const auto purchaseStart = scene.find("case TMB_HELLSTORE_SELECT_1:\n\tcase TMB_HELLSTORE_SELECT_2:");
    const auto purchaseEnd = scene.find("case 816:", purchaseStart);
    const auto purchase = purchaseStart != std::string::npos && purchaseEnd != std::string::npos
        ? scene.substr(purchaseStart, purchaseEnd - purchaseStart) : std::string{};
    const auto send = purchase.find("SendPacket(");
    check(source_contract::InOrder(purchase.find("m_pMessageBox->m_dwArg != m_dwHellStoreID"), send) &&
        source_contract::InOrder(purchase.find("slot < MAX_VISIBLE_CARRY"), purchase.find("carry[slot].sIndex != 0")) &&
        source_contract::InOrder(purchase.find("carry[slot].sIndex != 0"), purchase.find("stHellBuy.MyCarryPos = static_cast<short>(slot);")) &&
        source_contract::InOrder(purchase.find("stHellBuy.MyCarryPos = static_cast<short>(slot);"), send) &&
        purchase.find("CanAddItemInEmpty") == std::string::npos,
        "every Hell Gate category sends an empty logical Carry slot to the current merchant");
    return failures;
}
