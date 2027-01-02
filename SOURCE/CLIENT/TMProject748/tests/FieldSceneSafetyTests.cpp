#include "../internal/application/SceneSafetyPolicy.h"
#include "../internal/application/LoginScenePolicy.h"
#include "../internal/application/ChatListRows.h"
#include "../internal/application/FieldActionPending.h"
#include "../internal/ui/UIBinary.h"
#include "../internal/wire/GamblePacket.h"
#include "../internal/wire/MessagePanelPacket.h"
#include "SourceMethod.h"
#include "TestFixturePath.h"

#include <algorithm>
#include <climits>
#include <cstddef>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <vector>

namespace
{
std::filesystem::path RepositoryFile(const char* relative)
{
    return test_fixture::FindFromExecutable(relative);
}

// A Windows checkout can have CRLF. Checks across lines need LF.
std::string Source(const char* relative)
{
    std::ifstream file(RepositoryFile(relative), std::ios::binary);
    std::string text{std::istreambuf_iterator<char>(file), {}};
    text.erase(std::remove(text.begin(), text.end(), '\r'), text.end());
    return text;
}
}

int RunSceneFrameTransitionTests(int& checks)
{
    const auto source = Source("SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp");
    const auto frame = source_contract::Method(source, "void ObjectManager::FrameMove(unsigned int dwServerTime)");
    const auto callback = frame.find("pCurrentNode->FrameMove(dwServerTime)");
    const auto replaced = frame.find("if (g_pCurrentScene != pRootNode)", callback);
    const auto stop = frame.find("return Walk::Stop;", replaced);
    const auto child = frame.find("Walk::Descend", callback);
    const bool stopsRetiredTraversal = source_contract::InOrder(callback, replaced) &&
        source_contract::InOrder(replaced, stop) && source_contract::InOrder(stop, child);
    const bool skipsReplacementEffects = source_contract::Before(frame,
        "if (g_pCurrentScene == pRootNode && g_pDevice->m_bShowEffects)",
        "CountActiveEffects(pRootNode->m_pEffectContainer);");

    checks += 2;
    if (!stopsRetiredTraversal)
        std::fprintf(stderr, "FAIL M01: a replaced scene stops traversal before any child lookup\n");
    if (!skipsReplacementEffects)
        std::fprintf(stderr, "FAIL M01: the effect pass only runs on the scene updated by this frame\n");
    return static_cast<int>(!stopsRetiredTraversal) + static_cast<int>(!skipsReplacementEffects);
}

int RunFieldSceneSafetyTests(int& checks)
{
    int failures = RunSceneFrameTransitionTests(checks);
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };
    const auto humanUiSource = Source(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp");
    check(!humanUiSource.empty() &&
        humanUiSource.find("if (MountIndex >= 3980 && MountIndex <= 3999)") == std::string::npos &&
        humanUiSource.find("m_pMountHPBar->SetVisible(1);") != std::string::npos,
        "premium no-life mounts keep the mount HUD bar visible for the full projection");
    const auto mountHud = source_contract::Method(Source(
        "SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp"),
        "void TMFieldScene::UpdateMountHealthUI()");
    const auto nameLabel = source_contract::Method(humanUiSource, "void TMHuman::LabelPosition(bool commonMesh)");
    const auto drawnLabel = source_contract::Method(humanUiSource,
        "void TMHuman::ShowLabel(TMFieldScene& scene, bool commonMesh, int vPosInX, int vPosInY)");
    check(source_contract::Before(mountHud, "m_pMyHuman->m_cMount == 1 && !m_bAirMove",
        "bar->SetVisible(visible);") &&
        source_contract::Lacks(nameLabel, "m_pMHPBar") &&
        source_contract::Lacks(drawnLabel, "m_pMHPBar"),
        "B09#02 mount HUD visibility uses the owner state independently of nearby actor labels");
    const auto materialize = source_contract::Method(Source(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp"),
        "void TMHuman::SetPacketMOBItem(STRUCT_MOB* pMobData)");
    check(source_contract::Before(materialize, "GetSceneType() == ESCENE_TYPE::ESCENE_FIELD",
        "g_pCurrentScene->m_pMyHuman == this)") &&
        source_contract::Before(materialize, "g_pCurrentScene->m_pMyHuman == this)",
            "pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);") &&
        source_contract::Lacks(materialize, "(TMFieldScene*)g_pCurrentScene"),
        "B08#02 equipment materialization accesses field mount HUD only for its owner");
    const auto humanAppearanceSource = Source(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp");
    check(!humanAppearanceSource.empty() &&
        humanAppearanceSource.find("if (m_cMount == 1)\n            SetMountHealthBar(tempIndex, nMountHP);") != std::string::npos &&
        humanAppearanceSource.find("m_pMountHPBar->SetMaxProgress(mount_health::DisplayMaximum(item))") != std::string::npos &&
        humanAppearanceSource.find("m_pMountHPBar->SetCurrentProgress(mount_health::DisplayCurrent(item, hp))") != std::string::npos,
        "imported premium mounts project a full HUD bar during appearance materialization");
    const auto packedEquipment = source_contract::Method(humanAppearanceSource,
        "void TMHuman::SetPacketEquipItem(unsigned short* sEquip)");
    check(packedEquipment.find("mount_health::IsPremiumNoLife(mountItem)") != std::string::npos &&
        packedEquipment.find("SetMountHealthBar(mountItem, 0);") != std::string::npos,
        "packed equipment keeps the premium mount bar full for owners and observers");
    // The uptime can exceed the server clock's 32-bit range.
    constexpr std::uint64_t guardReceivedAt = 0x100000000ull + 250;
    check(guard_buff::SecondsRemaining(3600, guardReceivedAt, guardReceivedAt) == 3600 &&
        guard_buff::SecondsRemaining(3600, guardReceivedAt, guardReceivedAt + 999) == 3600 &&
        guard_buff::SecondsRemaining(3600, guardReceivedAt, guardReceivedAt + 1000) == 3599,
        "guard HUD shows a full hour and counts down in whole seconds");
    check(guard_buff::SecondsRemaining(3600, guardReceivedAt, guardReceivedAt + 3599999) == 1 &&
        guard_buff::SecondsRemaining(3600, guardReceivedAt, guardReceivedAt + 3600000) == 0 &&
        guard_buff::SecondsRemaining(0, guardReceivedAt, guardReceivedAt) == 0,
        "guard HUD hides expired and cleared timers");
    // A02-11: short scene gates and countdowns retain their exact boundaries.
    check(!scene_countdown::IsPast(5000, 0, 5000) && scene_countdown::IsPast(5001, 0, 5000),
        "A02-11 the five-second deadline remains exclusive");
    check(scene_countdown::Remaining(1000, 1000, 5000, 1000) == 5 &&
        scene_countdown::Remaining(7000, 1000, 5000, 1000) == 0 &&
        scene_countdown::Remaining(1001, 1000, 5000, 0) == 0,
        "A02-11 completed countdowns and a zero period cannot underflow");
    const unsigned int beforeWrap = 0xFFFFFF00u;
    check(scene_countdown::Remaining(beforeWrap + 4000u, beforeWrap, 5000, 1000) == 1 &&
        scene_countdown::IsPast(beforeWrap + 6001u, beforeWrap, 6000),
        "A02-11 the same countdown completes across tick wrap");
    check(scene_countdown::Elapsed(1000, 1100) == 0 &&
        !scene_countdown::IsGateClosed(10, 0, 6000) &&
        scene_countdown::IsGateClosed(1000, 1100, 6000),
        "A02-11 an unset gate stays open and a small clock correction waits");

    // A02-04: resolve both identity fields on confirmation, without a raw alias.
    const auto known = [](unsigned int id) -> const char* { return id == 7 ? "Player" : nullptr; };
    check(guild_prompt::ResolveTarget(7, "Player", known) != nullptr &&
        guild_prompt::ResolveTarget(8, "Player", known) == nullptr &&
        guild_prompt::ResolveTarget(7, "Renamed", known) == nullptr &&
        guild_prompt::ResolveTarget(0, "Player", known) == nullptr,
        "A02-04 confirmation rejects a missing, renamed or unset guild target");
    char promotionBody[96]{};
    char shortBody[4]{};
    check(guild_prompt::CopyPromotionTarget(promotionBody, "LongCharacter", "longcharacter") &&
        std::strcmp(promotionBody, "LongCharacter") == 0 &&
        !guild_prompt::CopyPromotionTarget(promotionBody, "Player", "Player extra") &&
        !guild_prompt::CopyPromotionTarget(promotionBody, "Player", "Other") &&
        !guild_prompt::CopyPromotionTarget(promotionBody, "Player", "") &&
        !guild_prompt::CopyPromotionTarget(promotionBody, nullptr, "Player") &&
        !guild_prompt::CopyPromotionTarget(shortBody, "Player", "Player"),
        "guild promotion sends the resolved character name and rejects mismatches and short buffers");

    // A02-03/A03-07/A16-03: a list receives exactly one item per nonempty row.
    struct Row { std::string text; };
    struct List {
        std::vector<Row> rows;
        void AddItem(Row row) { rows.push_back(row); }
    } list;
    int created = 0;
    const auto make = [&](const char* row) { ++created; return Row{row}; };
    char head[8]{};
    const char* tail = chat_rows::Split("abcdefghijkl", chat_rows::CutAt(7, false), head);
    check(std::strcmp(head, "abcdef") == 0 && std::strcmp(tail, "ghijkl") == 0 &&
        chat_rows::Add(&list, head, tail, make) == 2 && created == 2 && list.rows.size() == 2,
        "chat wrapping keeps both rows without duplicating an item or abandoning a row");
    check(chat_rows::Add(static_cast<List*>(nullptr), "a", "b", make) == 0 && created == 2 &&
        chat_rows::Add(&list, "short", "", make) == 1 && created == 3,
        "chat wrapping creates no second item for an empty tail or a null list");

    // A06-07: counts use only complete camera records and never exceed storage.
    check(camera_path::RequestedRecords(-1, 10) == 0 &&
        camera_path::RequestedRecords(INT_MAX, 10) == 10 &&
        camera_path::UsableRecords(10, 3) == 3 && camera_path::UsableRecords(0, 10) == 0,
        "A06-07 empty, oversized and short camera paths cannot expose missing records");

    // A06-08: an oversized rectangle is clipped while preserving grid phase.
    const auto span = env_effect_area::Clip(-1000, INT_MAX, 4, 1920, 2176);
    const auto offscreen = env_effect_area::Clip(2200, 3000, 4, 1920, 2176);
    const auto offset = env_effect_area::Clip(-999, INT_MAX, 4, 1920, 2176);
    check(span.first == 1920 && span.end == 2176 && offscreen.first == offscreen.end &&
        offset.first == 1921 && offset.end == 2176,
        "A06-08 effect spans preserve phase, skip offscreen areas, and stay in the height window");

    // A07-07: a short line must not expose bytes from a previous long line.
    char line[64] = "FFFFFF example\n";
    check(message_text::LineBody(line, 6) && std::strcmp(line + 6, " example") == 0,
        "A07-07 text starts at a validated color separator");
    strcpy_s(line, "A");
    check(message_text::LineBody(line, 6) == nullptr,
        "A07-07 a reused short line does not return stale text past its terminator");

    bool masteryBounded = true;
    for (int cls = -1; cls <= 4; ++cls)
        for (int skill = -1; skill <= 248; ++skill)
        {
            const int index = mastery_index::ForSkill(skill, cls);
            const bool ownClass = cls >= 0 && cls <= 3 && skill >= 24 * cls && skill < 24 * cls + 24;
            masteryBounded = masteryBounded && (ownClass ? index >= 1 && index <= 3 : index == -1);
        }
    check(masteryBounded, "A02-12 only the actor's class skills index Mastery 1..3");

    const char notice[] = "Kingdom Chatting : Off";
    const auto toggle = channel_notice::Classify(notice);
    check(toggle.channel == channel_notice::Channel::Kingdom && !toggle.on &&
        std::strcmp(notice, "Kingdom Chatting : Off") == 0 &&
        channel_notice::Classify("Kingdom Chatting : Off extra").channel == channel_notice::Channel::None,
        "A06-01 channel toggles classify exact text without rewriting a panel buffer");
    nightmare_clock::Time nightmare{};
    check(nightmare_clock::Parse("!!235959", nightmare) && nightmare.hour == 23 &&
        nightmare.minute == 59 && nightmare.second == 59 &&
        nightmare_clock::Parse("!!000000", nightmare) && nightmare.hour == 0,
        "A06-10 exact server clock replies preserve midnight and the last second of the day");
    check(!nightmare_clock::Parse("!test", nightmare) &&
        !nightmare_clock::Parse("x!test", nightmare) &&
        !nightmare_clock::Parse("!!246000", nightmare) &&
        !nightmare_clock::Parse("!!120000 extra", nightmare) &&
        !nightmare_clock::Parse("!!12a000", nightmare),
        "A06-10 ordinary exclamation notices cannot be consumed as clock replies");

    unsigned char create[351]{};
    create[kCreateMobServerOffset] = 9;
    create[kCreateMobTradeServerOffset] = 3;
    check(create_mob_view::Citizen(create, sizeof(create), MSG_CreateMobTrade_Opcode) == 3 &&
        create_mob_view::Citizen(create, sizeof(create), MSG_CreateMob_Opcode) == 9 &&
        create_mob_view::Citizen(create, kCreateMobTradeServerOffset, MSG_CreateMobTrade_Opcode) == 0,
        "A06-02 trade spawn reads citizenship after the shop title and rejects a short frame");

    // Alternating halfway across a field must not evict the opposite neighbor.
    int resident = 0, requests = 0;
    const auto prefetch = [&](float coordinate) {
        const int side = coordinate < 64 ? -1 : 1;
        const auto need = ground_side::Demand(side < 0 ? coordinate : 128 - coordinate,
            resident == side, true, resident == -side);
        if (ground_neighbor::ShouldAttach(need, {})) {
            resident = side;
            ++requests;
        }
    };
    for (int frame = 0; frame < 120; ++frame)
        prefetch(frame % 2 ? 64.5f : 63.5f);
    prefetch(66.0f);
    check(requests == 1 && resident == -1, "Midpoint jitter keeps the first field through the margin");
    prefetch(66.5f);
    check(requests == 2 && resident == 1, "Direct traversal replaces the opposite field once");
    const auto disabled = ground_side::Demand(0.0f, false, false);
    const auto enabled = ground_side::Demand(1.0f, false, true);
    check(!disabled.Near() && ground_neighbor::ShouldAttach(enabled, disabled),
        "A06-04 a disabled border cannot starve an enabled neighboring field");
    check(character_name::HasOnlyAsciiLetters("Player") &&
        !character_name::HasOnlyAsciiLetters("Player1") && !character_name::HasOnlyAsciiLetters(""),
        "A07-09 character naming uses the current server's ASCII letter contract");

    // CS-015: use the shipped RC. Remove or change the type of each binding.
    const auto resource = RepositoryFile("SOURCE/CLIENT/client748/UI/SelCharScene2.bin");
    FILE* stream = nullptr;
    _wfopen_s(&stream, resource.c_str(), L"rb");
    std::vector<required_controls::Binding> controls;
    bool complete = stream != nullptr;
    while (stream) {
        int type = 0;
        const auto tag = ReadRCControlType(stream, type);
        if (tag == RCControlTypeReadResult::End)
            break;
        const auto bytes = RCRecordSize(type, false);
        unsigned int id = 0;
        if (tag != RCControlTypeReadResult::Record || bytes < sizeof(id) ||
            fread(&id, sizeof(id), 1, stream) != 1 ||
            fseek(stream, static_cast<long>(bytes - sizeof(id)), SEEK_CUR) != 0) {
            complete = false;
            break;
        }
        controls.push_back({id, static_cast<CONTROL_TYPE>(type)});
    }
    if (stream)
        fclose(stream);
    const auto findType = [&](unsigned int id) {
        for (const auto& binding : controls)
            if (binding.id == id)
                return binding.type;
        return CONTROL_TYPE::CTRL_TYPE_NONE;
    };
    check(complete && required_controls::FirstInvalidCharacterSelection(findType) == 0,
        "CS-015 the shipped selection controls have the required types");
    for (const auto& binding : required_controls::kCharacterSelection) {
        check(required_controls::FirstInvalidCharacterSelection([&](unsigned int id) {
            return id == binding.id ? CONTROL_TYPE::CTRL_TYPE_NONE : findType(id);
        }) == binding.id, "CS-015 each missing control rejects the scene before use");
        check(required_controls::FirstInvalidCharacterSelection([&](unsigned int id) {
            return id == binding.id ? CONTROL_TYPE::CTRL_TYPE_GRID : findType(id);
        }) == binding.id, "CS-015 each wrong control type rejects the scene before use");
    }

    const auto packets = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScenePackets.cpp");
    const auto selectionInput = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp");
    const auto selection = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp");
    const auto initializeSelection = source_contract::Method(selection, "int TMSelectCharScene::InitializeScene()");
    check(source_contract::Before(initializeSelection, "FindControl(TME_CHAR_NAME)",
        "nameEdit->SetPos(RenderDevice::UiPx(104.0f), RenderDevice::UiPx(331.0f))") &&
        source_contract::Before(initializeSelection, "nameEdit->m_nMaxStringLen = 13",
            "nameEdit->SetSize(RenderDevice::UiPx(116.0f), RenderDevice::UiPx(15.0f))"),
        "BUG-016 the 13-character edit and hit area match the box in NewCharacter2.wyt");
    const auto createAction = selectionInput.find("if (idwControlID == 1545)");
    const auto createGuard = selectionInput.find("!m_pCreateWin->IsVisible() || !m_pBtnCreate->m_bEnable", createAction);
    const auto rejectedSend = selectionInput.find("if (!g_pSocketManager->SendPacket({stNewCharacter.Header.Type", createAction);
    check(selectionInput.find("return OnControlEvent(1545u, 0)") != std::string::npos &&
        source_contract::InOrder(createAction, createGuard) && source_contract::InOrder(createGuard, rejectedSend) &&
        source_contract::InOrder(rejectedSend, selectionInput.find("m_pendingCreateStarted = GetTickCount64()", createAction)),
        "CS-014 Enter shares the visible enabled button guard and only an accepted send starts a request");
    const auto reconnectCreate = source_contract::Method(selection,
        "void TMSelectCharScene::ReconnectAfterUncertainSelection()");
    check(source_contract::Before(selection, ">= kSelectionRequestTimeoutMs", "ReconnectAfterUncertainSelection();") &&
        source_contract::Before(reconnectCreate, "g_pSocketManager->CloseSocket()", "TM_SELECTSERVER_STATE") &&
        source_contract::Before(selectionInput, "ClearCharacterCreationIntent();", "m_pCreateWin->SetVisible(0);") &&
        source_contract::Before(packets, "if (!ResolveCharacterCreation())", "ReloadCharList(RELOAD_CHARLIST_TYPE::CREATE_CHARACTER)") &&
        source_contract::Before(packets, "case MSG_CNFNewCharacterFail_Opcode:", "if (ResolveCharacterCreation())"),
        "CS-014 cancellation detaches intent, timeout retires the socket and replies require a pending request");
    const auto snapshot = packets.find("&login->MOB, sizeof(login->MOB)");
    const auto equipment = packets.find("ClearOutOfCatalog(g_pObjectManager->m_stMobData.Equip", snapshot);
    const auto carry = packets.find("ClearOutOfCatalog(g_pObjectManager->m_stMobData.Carry", snapshot);
    const auto transition = packets.find("TM_FIELD_STATE", snapshot);
    check(source_contract::InOrder(snapshot, equipment) && source_contract::InOrder(snapshot, carry) &&
        source_contract::InOrder(equipment, transition) && source_contract::InOrder(carry, transition),
        "A09-10 login clears invalid catalog indices before entering the field");
    const auto confirm = source_contract::Method(packets, "void TMSelectCharScene::HandleCharacterLogin(char* buf)");
    const auto input = source_contract::Method(selectionInput,
        "int TMSelectCharScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)");
    const auto mouse = source_contract::Method(selectionInput,
        "int TMSelectCharScene::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(input, "if (m_pendingLogin)", "MakeCharacterLogin(nSlot)") &&
        source_contract::Before(input, "MakeCharacterLogin(nSlot)", "m_pendingLogin = PendingLogin") &&
        source_contract::Before(mouse, "if (m_pendingLogin)", "OnMouseEventWhileSelecting(pOver)") &&
        source_contract::Before(selection, "now - m_pendingLogin->Started >= kSelectionRequestTimeoutMs", "ReconnectAfterUncertainSelection();"),
        "HS-002 an accepted request holds the selected character until confirmation or reconnect");
    check(source_contract::Before(confirm, "selection_slot::IsValid(slot)", "m_stSelCharData.MobName[slot]") &&
        source_contract::Before(confirm, "m_pendingLogin->Slot != slot", "m_cCharacterSlot = static_cast<char>(slot)") &&
        source_contract::Before(confirm, "m_stSelCharData.Guild[slot] = login->MOB.Guild", "TM_FIELD_STATE"),
        "HS-002 the confirmed slot and its guild are installed before field materialization");
    const auto rejected = source_contract::Method(packets, "case MSG_CNFCharacterLoginFail_Opcode:");
    check(source_contract::Before(rejected, "if (m_pendingLogin)", "m_pendingLogin.reset();") &&
        source_contract::Before(rejected, "m_pendingLogin.reset();", "ShowCharacterOperationMessage(21);"),
        "G01 a character entry rejection settles only a pending selection");
    const auto deleteReply = source_contract::Method(packets, "void TMSelectCharScene::HandleCharacterDeleted(char* buf)");
    check(source_contract::Before(deleteReply, "m_cCharacterSlot = -1;", "OnControlEvent(4616, 0);") &&
        source_contract::Before(deleteReply, "OnControlEvent(4616, 0);", "ReloadCharList(RELOAD_CHARLIST_TYPE::DELETE_CHARACTER);"),
        "A07-05 deletion clears selection before the controls and models reload");
    check(!deleteReply.empty() && deleteReply.find("m_pendingLogin") == std::string::npos,
        "DA-01 a deletion reply leaves entry pending until its own result arrives");
    const auto scene = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp");
    const auto fieldControl = source_contract::Method(scene,
        "int TMFieldScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)");
    const auto goldEdit = source_contract::From(fieldControl, "if (idwControlID == E_INPUT_GOLD)");
    check(source_contract::Before(goldEdit, "if (idwEvent != 0", "OnControlEvent(B_IG_OK, 0)"),
        "G08 only the Enter event from the gold editor can confirm");

    const auto fieldChat = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneChat.cpp");
    const auto humanPackets = Source("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp");
    const auto affects = source_contract::Method(humanPackets, "int TMHuman::OnPacketUpdateAffect(MSG_STANDARD* pStd)");
    const auto score = source_contract::Method(humanPackets, "int TMHuman::OnPacketUpdateScore(MSG_STANDARD* pStd)");
    const auto hud = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp");
    const auto automation = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp");
    check(source_contract::Before(affects, "memcpy(m_stAffect, pUpdateAffect->Affect", "m_ownerAffectReceivedAt = dwServerTime") &&
        score.find("memcpy(m_usAffect, pUpdateScore->Affect") != std::string::npos &&
        score.find("m_ownerAffectReceivedAt") == std::string::npos &&
        hud.find("dwServerTime - m_ownerAffectReceivedAt") != std::string::npos &&
        automation.find("dwServerTime, m_ownerAffectReceivedAt") != std::string::npos,
        "DA-02 owner HUD and rebuff timing follow full affects across score-only updates");
    for (const auto& whisper : {
        source_contract::Method(fieldChat, "int TMFieldScene::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)"),
        source_contract::Method(humanPackets, "int TMHuman::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)")}) {
        check(whisper.find("pMsg->String[0] == '=' && pMsg->Color == kWhisperPartyColor") != std::string::npos &&
            whisper.find("pMsg->String[0] == '@' && pMsg->Color == kWhisperChannelColor") != std::string::npos &&
            whisper.find("pMsg->String[0] == '-' && pMsg->Color == kWhisperChannelColor") != std::string::npos,
            "G05 both receive paths use channel color before consuming a private prefix");
    }
    const auto shopReceipt = source_contract::Method(
        Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp"),
        "int TMFieldScene::OnPacketBuy(MSG_STANDARD* pStd)");
    check(source_contract::Before(shopReceipt, "m_dwMerchantID != pBuy->TargetID", "m_pGridShop->GetItem(") &&
        source_contract::Before(shopReceipt, "delivery.DestPos = pBuy->MyCarryPos", "OnPacketSendItem(&delivery.Header)") &&
        source_contract::Lacks(shopReceipt, "AddItem("),
        "CS-062 a matching native receipt uses the same Carry replacement as an authoritative slot packet");
    bool emerges = true;
    for (int type = 0; type < 6; ++type)
        for (int skin = 0; skin < 60; ++skin)
            for (unsigned int flag : {0u, 0x8000u})
                emerges = emerges && create_mob_view::EmergesFromGround(type | flag, skin) ==
                    (type == 3 && (skin == 35 || skin == 36));
    check(emerges, "only an appearing spider or worm uses the native sound 303");
    bool enters = true;
    for (unsigned int type = 0; type < 6; ++type)
        enters = enters && create_mob_view::EntersWorld(type) == (type == 2) &&
            create_mob_view::EntersWorld(type | 0x8000u) == (type == 2);
    for (int skin = 0; skin < 60; ++skin)
        enters = enters && create_mob_view::EntryLight(skin) == (skin < 2 ? 0 : 1);
    check(enters, "BUG-133 only a player that enters the world has the entry light of its skeleton");
    const auto reelSource = Source("SOURCE/CLIENT/TMProject748/internal/ui/controls/SReelPanel.cpp");
    const auto setRoll = source_contract::Method(reelSource,
        "void SReelPanel::SetRoll(bool bRoll, int StopPos1, int StopPos2, int StopPos3, unsigned int StopTime)");
    const auto tickReel = source_contract::Method(reelSource,
        "void SReelPanel::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    check(!setRoll.empty() && !tickReel.empty() &&
        source_contract::Lacks(setRoll, "Jackpot") && source_contract::Lacks(tickReel, "Jackpot"),
        "starting or animating a wager preserves the last confirmed jackpot digits");
    check(source_contract::Before(tickReel, "if (!m_bRoling && m_dwStopTime == 0)", "nTextureSetIndex = ReelBoxTexture(serverTime);") &&
        source_contract::Before(tickReel, "if (m_counter.Step())", "DrawCounter();") &&
        source_contract::Method(reelSource, "void SReelPanel::SetJackpot(unsigned int jackpot)").find("m_counter.Set(jackpot);") != std::string::npos,
        "BUG-133 the winning cells blink and the jackpot counter rolls to the confirmed value");
    const auto resultGamble = source_contract::Method(
        Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp"),
        "int TMFieldScene::OnPacketRESULTGAMBLE(MSG_ResultGamble* pStd)");
    check(source_contract::Before(resultGamble, "if (stop >= 22)", "m_pReelPanel->SetJackpot(pStd->Jackpot)") &&
        source_contract::Before(resultGamble, "m_pReelPanel2->SetJackpot(pStd->Jackpot)", "pendingType != m_cGambleType"),
        "only a valid server result updates both jackpot displays, including after panel close");
    // BUG-132: the native Jackpot sounds (0x40B133, 0x40B05D and 0x4898E3).
    check(source_contract::Before(tickReel, "if (m_RollPos[reel] != finalPosition)", "GetSoundAndPlay(339, 0, 0);") &&
        source_contract::Before(tickReel, "GetSoundAndPlay(339, 0, 0);", "m_RollPos[reel] = finalPosition;"),
        "each reel plays its stop sound once");
    check(source_contract::Before(resultGamble, "!reel->IsVisible()", "if (pStd->Result[1] == 14)") &&
        source_contract::Before(resultGamble, "if (pStd->Result[1] == 14)", "GetSoundAndPlay(340, 0, 0);"),
        "the jackpot line plays its sound for the player's own wager");
    const auto fieldTimeouts = source_contract::Method(
        Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp"),
        "void TMFieldScene::UpdateFieldActionTimeouts()");
    check(source_contract::Before(fieldTimeouts, "const bool won = reel && reel->m_prize.Won();", "reel->m_prize.Finish(") &&
        source_contract::Before(fieldTimeouts, "if (won)", "GetSoundAndPlay(337, 0, 0);"),
        "only a paid wager plays the prize sound");
    field_action::Pending wager;
    field_action::Pending composition;
    wager.Begin(1, UINT_MAX - 50);
    composition.Begin(1, 0);
    check(!wager.WarnIfOverdue(1, 9948) && wager.WarnIfOverdue(1, 9949) &&
        !wager.WarnIfOverdue(1, 9950) && wager.Waiting(1),
        "CS-131 a wraparound timeout warns once and keeps the wager reply reserved");
    check(!wager.Finish(2) && wager.Finish(1) && !wager.Waiting(1) &&
        composition.WarnIfOverdue(1, 10000) && composition.Waiting(1),
        "CS-124/131 response release applies to the original connection and action only");
    composition.Begin(2, 0);
    check(!composition.Finish(1) && composition.Finish(2),
        "CS-124/131 disconnect allows a fresh action on a new socket generation");
    MSG_MessagePanel rejection{};
    std::memcpy(rejection.String, "Try again.", 10);
    using field_action_notice::Rejection;
    check(field_action_notice::ReadRejection(rejection) == Rejection::None,
        "CS-124/131 legacy notice cannot settle a pending action");
    const char suffix[]{'W', 'Y', 'D', 'R', 1, 2, 0, 0};
    std::memcpy(rejection.String + 88, suffix, sizeof(suffix));
    check(field_action_notice::ReadRejection(rejection) == Rejection::Gamble,
        "CS-131 accept exact wager rejection trailer");
    rejection.String[93] = 1;
    check(field_action_notice::ReadRejection(rejection) == Rejection::Composition,
        "CS-124 accept exact composition rejection trailer");
    rejection.String[93] = 0;
    check(field_action_notice::ReadRejection(rejection) == Rejection::None,
        "CS-124/131 reject unknown action");
    rejection.String[93] = 1;
    rejection.String[92] = 2;
    check(field_action_notice::ReadRejection(rejection) == Rejection::None,
        "CS-124/131 reject unknown version");
    rejection.String[92] = 1;
    rejection.String[87] = 'a';
    check(field_action_notice::ReadRejection(rejection) == Rejection::None,
        "CS-124/131 require legacy text termination before trailer");
    MSG_MessagePanel transferRefusal{};
    transferRefusal.Header.Size = sizeof(transferRefusal);
    transferRefusal.Header.Type = MSG_MessagePanel_Opcode;
    const unsigned char transferSuffix[]{'W', 'Y', 'C', '1', 0xA7, 0x3E, 1, 0x53};
    std::memcpy(transferRefusal.String + 88, transferSuffix, sizeof(transferSuffix));
    check(channel_transfer_notice::ReadRefusedRequest(transferRefusal) == 0x53013EA7 &&
        field_action_notice::ReadRejection(transferRefusal) == Rejection::None,
        "G26 a valid channel receipt echoes the exact ID without settling another action");
    transferRefusal.Header.ID = 17;
    check(channel_transfer_notice::ReadRefusedRequest(transferRefusal) == 0,
        "G26 an actor-addressed notice cannot settle channel transfer");
    transferRefusal.Header.ID = 0;
    transferRefusal.String[91] = '2';
    check(channel_transfer_notice::ReadRefusedRequest(transferRefusal) == 0,
        "G26 an unknown receipt version cannot settle channel transfer");
    transferRefusal.String[91] = '1';
    transferRefusal.String[87] = 'x';
    check(channel_transfer_notice::ReadRefusedRequest(transferRefusal) == 0,
        "G26 require termination before the receipt");
    const auto placeSymbol = source_contract::Method(reelSource,
        "void PlaceReelSymbol(SPanel* panel, float x, int y, float width, int height, bool visible)");
    check(!placeSymbol.empty() && placeSymbol.find("SetPos(RenderDevice::UiPx(x), top * RenderDevice::m_fUIScaleY)") != std::string::npos &&
        placeSymbol.find("SetSize(RenderDevice::UiPx(width), (bottom - top) * RenderDevice::m_fUIScaleY)") != std::string::npos &&
        tickReel.find("PlaceReelSymbol(") != std::string::npos,
        "rolling reel cells use the same screen scale as their native frame");
    check(gamble_bet::IsValid(1'000'000) && !gamble_bet::IsValid(1'001'000) &&
        !gamble_bet::IsValid(999'999) &&
        gamble_bet::Adjust(901'000, gamble_bet::LargeStep, 1'001'000) == 1'000'000 &&
        gamble_bet::Adjust(901'000, gamble_bet::LargeStep, 950'999) == 950'000 &&
        gamble_bet::Adjust(901'000, gamble_bet::LargeStep, 4'000'000'000u) == 1'000'000 &&
        gamble_bet::Adjust(1'000, -gamble_bet::LargeStep, 1000) == 1'000,
        "gamble arrows and submit use the one-million limit and whole-thousand affordable stakes");

    const auto skillsSource = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp");
    const auto cannonSkill = source_contract::Method(skillsSource,
        "int TMFieldScene::SkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, "
        "int bMoving, TMHuman* pTarget, skill_request::Invocation invocation)");
    const auto cannonCase = cannonSkill.find("case 97:");
    const auto cannonBlockEnd = cannonCase != std::string::npos
        ? cannonSkill.find("if (m_stAutoTrade.TargetID", cannonCase) : std::string::npos;
    const auto cannonBlock = cannonCase != std::string::npos && cannonBlockEnd != std::string::npos
        ? cannonSkill.substr(cannonCase, cannonBlockEnd - cannonCase) : std::string{};
    check(!cannonBlock.empty() && cannonBlock.find("if (cast.cannon < 0)") != std::string::npos &&
        cannonBlock.find("return 1;") != std::string::npos &&
        cannonBlock.find("GetItemFromGround") == std::string::npos,
        "Guardian Cannon without a player-tile cannon cannot fall through to item pickup");

    const auto appearanceSource = Source("SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp");
    const auto checkWeapon = source_contract::Method(appearanceSource,
        "void TMHuman::CheckWeapon(short sIndexL, short sIndexR)");
    const auto missingWeaponMesh = checkWeapon.find("if (!pMesh1 || !pMesh2)");
    const auto postureSelection = missingWeaponMesh != std::string::npos
        ? checkWeapon.find("SetWeaponType(", missingWeaponMesh) : std::string::npos;
    const auto missingMeshBody = missingWeaponMesh != std::string::npos && postureSelection != std::string::npos
        ? checkWeapon.substr(missingWeaponMesh, postureSelection - missingWeaponMesh) : std::string{};
    check(!missingMeshBody.empty() && missingMeshBody.find("m_fSowrdLength[0]") != std::string::npos &&
        missingMeshBody.find("m_fSowrdLength[1]") != std::string::npos &&
        missingMeshBody.find("return;") == std::string::npos,
        "weapon posture remains catalog-driven when the empty-hand mesh is unavailable");

    const auto portalBody = source_contract::Method(scene,
        "int TMFieldScene::OnPortalButton()");
    check(source_contract::Lacks(portalBody, "PickupItem") &&
        source_contract::Lacks(portalBody, "BASE_SetItemAmount"),
        "A02-08 opening a portal countdown cannot consume an inventory item");
    const auto world = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp");
    const auto portalList = source_contract::Method(world, "void TMFieldScene::SetVisiblePotal(int bShow, int nPos)");
    check(source_contract::Before(portalList, "travel_selection::Reset", "!LoadPortalPage(m_pPotalList, nPos)") &&
        source_contract::Before(portalList, "pPotalPanel->SetVisible(0)", "pPotalPanel->SetVisible(bShow)") &&
        source_contract::Before(portalList, "nPos >= 0 && nPos <= 5 ? 310 + nPos : 310", "g_pMessageStringTable[titleRow]"),
        "portal selection loads one ten-row page and keeps the caption fallback");
    const auto delayedUse = source_contract::Method(scene, "int TMFieldScene::TimeDelay(unsigned int dwServerTime)");
    const auto portalUse = source_contract::From(delayedUse, "const int slot = m_stUseItem.SourPos;");
    const auto snapshotCheck = portalUse.find("m_pendingPortalItem.Take(slot,");
    const auto queueUse = portalUse.find("SendOneMessage((char*)&m_stUseItem, sizeof(m_stUseItem))");
    check(source_contract::InOrder(snapshotCheck, queueUse) &&
        source_contract::InOrder(queueUse, portalUse.find("m_dwUseItemTime = dwServerTime;")) &&
        source_contract::Lacks(portalUse, "BASE_SetItemAmount("),
        "A02-08 delayed portal use validates the snapshot and queues the request without a local decrement");

    const auto sgrid = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp");
    const auto sgridInput = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp");
    const auto sgridTooltip = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp");
    const auto equipQueries = Source("SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp");
    const auto equipAllowed = source_contract::Method(equipQueries,
        "int BASE_CanEquip(STRUCT_ITEM* item, STRUCT_SCORE* score, int Pos, int Class, STRUCT_ITEM* pBaseEquip, int OriginalFace, bool hasSoulLimitSkill)");
    const auto equipReq = source_contract::Method(equipQueries,
        "int BASE_CanEquip_RecvRes(STRUCT_REQ* req, STRUCT_ITEM* item, STRUCT_SCORE* score, int Class, int OriginalFace, bool hasSoulLimitSkill)");
    const auto tooltipReq = source_contract::From(sgridTooltip, "BASE_CanEquip_RecvRes(");
    const char* transCheck = "MeetsItemTransformation(BASE_GetItemAbility(item, EF_TRANS), trans, hasSoulLimitSkill)";
    check(source_contract::Before(equipAllowed, transCheck, "BASE_GetItemAbility(item, EF_CLASS)") &&
        source_contract::Before(source_contract::From(equipReq, "req->Class = 1;"), transCheck, "req->Class = 0;") &&
        source_contract::Before(tooltipReq, "pMobData->HasSoulSkill());", "req.Class ?"),
        "B05#04 the tooltip and equip action share the transformation and Soul Limit checks");
    const auto sgridCommerce = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp");
    const auto baseScene = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp");
    const auto nellWindow = Source("SOURCE/CLIENT/TMProject748/internal/platform/windows/PremiumNellWindow.cpp");
    const auto split = source_contract::Method(sgridInput,
        "std::optional<int> SGridControl::OnShiftLeftButtonDown(int bPtInRect, int nCellX, int nCellY, TMFieldScene* pFScene)");
    check(split.find("coin_input::kMaxWireAmountDigits") != std::string::npos &&
        source_contract::Lacks(split, "m_bEncrypt") &&
        source_contract::From(sgridCommerce, "m_nCoinMsgType = 4").find("m_nMaxStringLen = 10") != std::string::npos,
        "B17#05 Carry split and Auto Trade set the shared numeric prompt size");
    check(source_contract::Method(sgridCommerce, "bool SGridControl::AutoSellShowPrice(char (&price)[128])").find(
            "coin_input::FormatGold(price, g_pMessageStringTable[57]") != std::string::npos,
        "A154 a player shop shows its price in the format of the NPC shops");
    const auto partyButton = source_contract::Method(Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp"),
        "int TMFieldScene::OnPgtPartyButton()");
    check(source_contract::Before(partyButton, "SetMessage(g_pMessageStringTable[156], 2000);", "m_pMessagePanel->SetVisible(1, 1);"),
        "A144 the notice of a repeated party invitation is visible");
    const auto gridRightClick = source_contract::Method(sgridInput,
        "void SGridControl::RButton(int nCellX, int nCellY, int bPtInRect)");
    check(gridRightClick.find("field_time::Before(dwServerTime, lastSkill, 1000)") != std::string::npos &&
        gridRightClick.find("field_time::Before(dwServerTime, lastAttack, 1000)") != std::string::npos &&
        source_contract::Lacks(gridRightClick, "stAttackLocal.Header.ID ="),
        "B17#07 right click uses elapsed time and retains the queued caster ID");
    const std::string unguardedSlot = "Equip[g_pObjectManager->m_cCharacterSlot][0]";
    check(source_contract::Lacks(sgrid, unguardedSlot) &&
        source_contract::Lacks(sgridInput, unguardedSlot) &&
        source_contract::Lacks(sgridTooltip, unguardedSlot),
        "AUDIT-CPP-01 grid paths avoid the unchecked selected equipment slot");
    const auto baseIngress = source_contract::Method(baseScene, "int TMScene::OnPacketEvent(unsigned int dwCode, char* pSBuffer)");
    check(source_contract::Lacks(baseScene, "ShowSmsMessage(") &&
        source_contract::Before(baseIngress, "return OnMessagePanelPacket(pStd);", "OnShoutMessage(pStd)"),
        "retired SMS leaves timed notices and shout dispatch in order");
    const auto serverSelection = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp");
    const auto selectionInit = source_contract::Method(serverSelection, "int TMSelectServerScene::InitializeScene()");
    check(source_contract::Lacks(serverSelection, "Game_grade") &&
        source_contract::Before(selectionInit, "m_pLogoPanels[0]->SetVisible(1);", "m_pLogoPanels[1]->SetVisible(1);") &&
        source_contract::Before(selectionInit, "isPresent(demo.cameraFile)", "ReadCameraPos(demo.camera);") &&
        source_contract::Before(selectionInit, "ReadCameraPos(demo.camera);", "ground->LoadTileMap(szMapPath)") &&
        source_contract::Before(selectionInit, "CreateDemoActors();",
            "m_dwStartCamTime = g_pTimerManager->GetServerTime();"),
        "server selection shows its logos and checks the demo files before the terrain loads");

    using login_scene::Kind;
    using login_scene::Step;
    check(login_scene::ForMinute(0).kind == Kind::Battle && login_scene::ForMinute(1).kind == Kind::Duel &&
        login_scene::ForMinute(2).kind == Kind::Castle && login_scene::ForMinute(59).kind == Kind::Castle,
        "the local minute rotates the three login scenes");
    login_scene::Actor actor{1, 1206, 1209, 549, 1710, 870, 0, 2370};
    check(login_scene::IsValid(actor, 6500), "a complete demo actor is accepted");
    actor.body = 6500;
    check(!login_scene::IsValid(actor, 6500), "a demo actor cannot read past the item table");
    actor.body = -1;
    check(!login_scene::IsValid(actor, 6500), "a demo actor cannot read before the item table");
    for (const auto& demo : login_scene::Scenes)
    {
        const auto folder = "SOURCE/CLIENT/client748/";
        const auto actors = Source((std::string(folder) + demo.actors).c_str());
        const auto camera = Source((std::string(folder) + demo.cameraFile).c_str());
        check(!Source((std::string(folder) + demo.terrain).c_str()).empty() &&
            !Source((std::string(folder) + demo.objects).c_str()).empty() && camera.size() > 4 &&
            !actors.empty() && actors.size() % sizeof(login_scene::Actor) == 0 &&
            actors.size() / sizeof(login_scene::Actor) <= login_scene::kMaximumActors,
            "every login scene ships its terrain, camera path and actors");
        for (std::size_t actorOffset = 0; actorOffset + sizeof(login_scene::Actor) <= actors.size(); actorOffset += sizeof(login_scene::Actor))
        {
            login_scene::Actor record{};
            std::memcpy(&record, actors.data() + actorOffset, sizeof(record));
            check(record.speed >= 0 && record.speed <= 5, "the actor record keeps the speed before the motion");
        }
    }
    check(source_contract::Method(serverSelection, "void TMSelectServerScene::CreateDemoActors()").find(
        "CheckWeapon(static_cast<short>(record.left), static_cast<short>(record.right))") != std::string::npos,
        "the main weapon selects the stance of a login rider");
    auto sceneryPass = Source("SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp");
    sceneryPass.erase(0, sceneryPass.find("void FrameRenderer11::DrawStaticObject("));
    sceneryPass.resize((std::min)(sceneryPass.size(), sceneryPass.find("\n}")));
    check(source_contract::InOrder(sceneryPass.find("!(camera && camera->m_bInWater)"), sceneryPass.find("fog.vanish = 0.3f")),
        "scenery does not dissolve under water");
    // The native scene (0x4ABD68..0x4ABDDF) copies record offset 16 to the right hand
    // and offset 20 to the left hand, which holds a two-handed weapon.
    check(offsetof(login_scene::Actor, right) == 16 && offsetof(login_scene::Actor, left) == 20 &&
        source_contract::Before(Source("SOURCE/CLIENT/TMProject748/internal/core/Structures.h"), "short RightMesh;", "short LeftMesh;"),
        "login riders hold the weapon in the hand of 7.48");
    const auto hall = Source("SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp");
    check(source_contract::Before(hall, "if (selectionScene)\n\t\t{\n\t\t\tm_pGroundEffectContainer->AddChild(effect);",
            "addToCell(m_pGroundEffectContainer, effectCells, effect, key);") &&
        source_contract::Before(hall, "range = 5.0f;\n\t\t\t\tconst auto index = TMLight::m_selectionLightCount++;", "range = 7.0f;"),
        "the selection hall keeps every torch and the native light ranges");
    const auto selectCreate = source_contract::Method(selection, "void TMSelectCharScene::VisibleSelectCreate(int bSelect)");
    check(source_contract::Before(selectCreate, "m_pBtnDelete->SetVisible(0);", "m_pBtnDelete->SetVisible(1);") &&
        Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp").find(
            "!m_pHuman[slot]->m_bSelected)\n\t\t\treturn 1;\n\t\tm_pMessageBox->SetMessage(g_pMessageStringTable[18], 4615, 0);") != std::string::npos,
        "Delete stays visible and needs a selected character");
    check(login_scene::NextStep(Kind::Battle, 0, 5000) == Step::None &&
        login_scene::NextStep(Kind::Battle, 0, 5001) == Step::Charge &&
        login_scene::NextStep(Kind::Battle, 1, 7001) == Step::Clash &&
        login_scene::NextStep(Kind::Battle, 2, 14001) == Step::RemoveSoldiers &&
        login_scene::NextStep(Kind::Battle, 3, 90000) == Step::None &&
        login_scene::NextStep(Kind::Duel, 0, 90000) == Step::None &&
        login_scene::NextStep(Kind::Castle, 1, 12001) == Step::None &&
        login_scene::NextStep(Kind::Castle, 1, 20001) == Step::LevelUp,
        "each login scene follows the native schedule once");
    const auto objectManager = Source("SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp");
    const auto sceneSwitch = source_contract::Method(objectManager, "void ObjectManager::SetCurrentState(TM_GAME_STATE ieNewState)");
    check(source_contract::Lacks(sceneSwitch, "TM_DEMO_STATE") &&
        source_contract::Before(sceneSwitch, "new TMFieldScene()", "pScene->InitializeScene()") &&
        source_contract::Before(sceneSwitch, "new TMSelectCharScene()", "pScene->InitializeScene()") &&
        source_contract::Before(sceneSwitch, "new TMSelectServerScene()", "pScene->InitializeScene()"),
        "scene switching keeps the three supported factories and their initialization");
    const auto dtorBody = source_contract::Method(scene, "TMFieldScene::~TMFieldScene()");
    check(source_contract::Before(dtorBody, "i < static_cast<int>(std::size(g_pObjectManager->m_stMemo))",
        "auto& memo = g_pObjectManager->m_stMemo[i]"),
        "AUDIT-CPP-03 field teardown bounds the memo copy to the destination extent");
    const auto promotion = source_contract::From(scene, "MSG_MessageWhisper stMessageWhisper{};");
    check(source_contract::Before(promotion, "guild_prompt::CopyPromotionTarget(stMessageWhisper.String, targetName, inputText)",
        "SendOneMessage((char*)&stMessageWhisper, sizeof(stMessageWhisper))") &&
        source_contract::Lacks(scene, "text[strlen(str2) + 1]"),
        "AUDIT-CPP-04 subcreate sends the validated promotion target");
    const auto webMessage = source_contract::From(nellWindow, "add_WebMessageReceived");
    check(source_contract::Before(webMessage, "wcscmp(source, L\"about:blank\")", "if (!trusted ||") &&
        source_contract::Before(webMessage, "if (!trusted ||", "const Action action = ParseAction(message);") &&
        source_contract::Before(webMessage, "const Action action = ParseAction(message);", "NavigateToString(html.c_str())"),
        "AUDIT-CPP-07 the local WebView document origin is checked before action parsing");
    return failures;
}
