#include "../internal/application/SceneSafetyPolicy.h"
#include "../internal/application/ChatListRows.h"
#include "../internal/application/FieldActionPending.h"
#include "../internal/ui/UIBinary.h"
#include "../internal/wire/GamblePacket.h"
#include "../internal/wire/MessagePanelPacket.h"
#include "SourceMethod.h"

#include <climits>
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
    wchar_t executable[MAX_PATH]{};
    if (!GetModuleFileNameW(nullptr, executable, MAX_PATH))
        return {};
    auto current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 9 && !current.empty(); ++depth) {
        const auto file = current / relative;
        if (std::filesystem::exists(file))
            return file;
        current = current.parent_path();
    }
    return {};
}

std::string Source(const char* relative)
{
    std::ifstream file(RepositoryFile(relative), std::ios::binary);
    return {std::istreambuf_iterator<char>(file), std::istreambuf_iterator<char>()};
}
}

int RunSceneFrameTransitionTests(int& checks)
{
    const auto source = Source("SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp");
    const auto frame = source_contract::Method(source, "void ObjectManager::FrameMove(unsigned int dwServerTime)");
    const auto callback = frame.find("pCurrentNode->FrameMove(dwServerTime)");
    const auto replaced = frame.find("if (g_pCurrentScene != pRootNode)", callback);
    const auto stop = frame.find("break;", replaced);
    const auto child = frame.find("pCurrentNode->m_pDown", callback);
    const bool stopsRetiredTraversal = source_contract::InOrder(callback, replaced) &&
        source_contract::InOrder(replaced, stop) && source_contract::InOrder(stop, child);
    const bool skipsReplacementEffects = source_contract::Before(frame,
        "if (g_pCurrentScene == pRootNode && g_pDevice->m_bShowEffects)",
        "EffectFrameMove(pRootNode->m_pEffectContainer, dwServerTime);");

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
    const auto humanAppearanceSource = Source(
        "SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp");
    check(!humanAppearanceSource.empty() &&
        humanAppearanceSource.find("if (hasImportedMount && m_cMount == 1)") != std::string::npos &&
        humanAppearanceSource.find("mount_health::DisplayCurrent(tempIndex, nMountHP)") != std::string::npos,
        "imported premium mounts project a full HUD bar during appearance materialization");
    const auto packedEquipment = source_contract::Method(humanAppearanceSource,
        "void TMHuman::SetPacketEquipItem(unsigned short* sEquip)");
    check(packedEquipment.find("mount_health::IsPremiumNoLife(mountItem)") != std::string::npos &&
        packedEquipment.find("m_pMountHPBar->SetMaxProgress(mount_health::DisplayMaximum(mountItem))") != std::string::npos &&
        packedEquipment.find("m_pMountHPBar->SetCurrentProgress(mount_health::DisplayCurrent(mountItem, 0))") != std::string::npos,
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
    check(span.first >= 1920 && span.end == 2176 && (span.first + 1000) % 4 == 0 &&
        env_effect_area::Count(span, 4) <= 64 &&
        env_effect_area::Count(env_effect_area::Clip(2200, 3000, 4, 1920, 2176), 4) == 0,
        "A06-08 allocation counts stay bounded by the visible height window");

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
    check(snapshot != std::string::npos && equipment < transition && carry < transition,
        "A09-10 login clears invalid catalog indices before entering the field");
    const auto confirm = source_contract::Method(packets, "void TMSelectCharScene::HandleCharacterLogin(char* buf)");
    const auto input = source_contract::Method(selectionInput,
        "int TMSelectCharScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)");
    const auto mouse = source_contract::Method(selectionInput,
        "int TMSelectCharScene::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(input, "if (m_pendingLogin)", "RequestCharacterLogin(loginSender, nSlot)") &&
        source_contract::Before(input, "RequestCharacterLogin(loginSender, nSlot)", "m_pendingLogin = PendingLogin") &&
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
    const auto deleted = packets.find("void TMSelectCharScene::HandleCharacterDeleted");
    check(packets.find("m_cCharacterSlot = -1", deleted) < packets.find("OnControlEvent(4616", deleted),
        "A07-05 deletion clears selection before the controls and models reload");
    const auto deleteReply = source_contract::Method(packets, "void TMSelectCharScene::HandleCharacterDeleted(char* buf)");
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
    const auto reelSource = Source("SOURCE/CLIENT/TMProject748/internal/ui/controls/SReelPanel.cpp");
    const auto setRoll = source_contract::Method(reelSource,
        "void SReelPanel::SetRoll(bool bRoll, int StopPos1, int StopPos2, int StopPos3, unsigned int StopTime)");
    const auto tickReel = source_contract::Method(reelSource,
        "void SReelPanel::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    check(!setRoll.empty() && !tickReel.empty() &&
        source_contract::Lacks(setRoll, "Jackpot") && source_contract::Lacks(tickReel, "Jackpot"),
        "starting or animating a wager preserves the last confirmed jackpot digits");
    const auto resultGamble = source_contract::Method(
        Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp"),
        "int TMFieldScene::OnPacketRESULTGAMBLE(MSG_ResultGamble* pStd)");
    check(source_contract::Before(resultGamble, "if (stop >= 22)", "m_pReelPanel->SetJackpot(pStd->Jackpot)") &&
        source_contract::Before(resultGamble, "m_pReelPanel2->SetJackpot(pStd->Jackpot)", "pendingType != m_cGambleType"),
        "only a valid server result updates both jackpot displays, including after panel close");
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
        gamble_bet::Adjust(1'000, -gamble_bet::LargeStep, 1000) == 1'000,
        "gamble arrows and submit use the one-million limit and whole-thousand affordable stakes");

    const auto skillsSource = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp");
    const auto cannonSkill = source_contract::Method(skillsSource,
        "int TMFieldScene::SkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, "
        "int bMoving, TMHuman* pTarget, skill_request::Invocation invocation)");
    const auto cannonCase = cannonSkill.find("case 97:");
    const auto cannonBlockEnd = cannonCase != std::string::npos
        ? cannonSkill.find("if (m_pMyHuman->m_eMotion", cannonCase) : std::string::npos;
    const auto cannonBlock = cannonCase != std::string::npos && cannonBlockEnd != std::string::npos
        ? cannonSkill.substr(cannonCase, cannonBlockEnd - cannonCase) : std::string{};
    check(!cannonBlock.empty() && cannonBlock.find("if (!bFind)") != std::string::npos &&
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

    const auto portal = scene.find("ExtractedFlow TMFieldScene::OnPortalButton");
    const auto nextMethod = scene.find("int TMFieldScene::OnCharEvent", portal);
    const auto portalBody = scene.substr(portal, nextMethod - portal);
    check(portal != std::string::npos && nextMethod != std::string::npos &&
        portalBody.find("PickupItem") == std::string::npos &&
        portalBody.find("BASE_SetItemAmount") == std::string::npos,
        "A02-08 opening a portal countdown cannot consume an inventory item");
    const auto delayedUse = scene.find("m_pendingPortalItem.Take(slot,");
    check(delayedUse != std::string::npos &&
        scene.find("SendOneMessage((char*)&m_stUseItem", delayedUse) <
        scene.find("BASE_SetItemAmount", delayedUse),
        "A02-08 delayed consumption follows snapshot validation and queue acceptance");

    // Audit reproducer source gates (opt-in enforcement via WYD_ASSERT_PENDING_FIXES=1;
    // verified against Native 7.48 WYD.exe decompilation before applying production fixes).
    const auto sgrid = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp");
    const auto sgridInput = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp");
    const auto sgridTooltip = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp");
    const auto sgridCommerce = Source("SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp");
    const auto baseScene = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp");
    const auto eventsScene = Source("SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp");
    const auto nellWindow = Source("SOURCE/CLIENT/TMProject748/internal/platform/windows/PremiumNellWindow.cpp");
    const auto renderDevice = Source("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp");
    check(!sgrid.empty() && !sgridInput.empty() && !sgridTooltip.empty() && !sgridCommerce.empty() &&
        !baseScene.empty() && !eventsScene.empty() && !nellWindow.empty() && !renderDevice.empty(),
        "audit reproducer source targets exist in TMProject748");
    char* pendingFixesEnv = nullptr;
    std::size_t pendingFixesLen = 0;
    const bool assertPendingFixes = _dupenv_s(&pendingFixesEnv, &pendingFixesLen, "WYD_ASSERT_PENDING_FIXES") == 0 &&
        pendingFixesEnv != nullptr && std::strcmp(pendingFixesEnv, "1") == 0;
    std::free(pendingFixesEnv);
    if (assertPendingFixes) {
        const std::string unguardedSlot = "Equip[g_pObjectManager->m_cCharacterSlot][0]";
        check(source_contract::Lacks(sgrid, unguardedSlot) &&
            source_contract::Lacks(sgridInput, unguardedSlot) &&
            source_contract::Lacks(sgridTooltip, unguardedSlot),
            "AUDIT-CPP-01 SGrid never indexes m_stSelCharData.Equip[m_cCharacterSlot] without selection_slot::IsValid");
        const auto smsBody = source_contract::Method(baseScene, "void TMScene::ShowSmsMessage(MSG_MessagePanel*& pMsgPanel)");
        check(!smsBody.empty() && smsBody.find("break;") != std::string::npos,
            "AUDIT-CPP-02 TMScene::ShowSmsMessage breaks after writing one m_stMemo slot (native FUN_0049889a:352)");
        const auto dtorBody = source_contract::Method(scene, "TMFieldScene::~TMFieldScene()");
        check(dtorBody.find("i < 100") != std::string::npos || dtorBody.find("std::size(g_pObjectManager->m_stMemo)") != std::string::npos,
            "AUDIT-CPP-03 ~TMFieldScene bounds m_stMemo copy to 100 entries");
        check(source_contract::Lacks(scene, "text[strlen(str2) + 1]"),
            "AUDIT-CPP-04 subcreate (m_nCoinMsgType==8) does not overwrite stMessageWhisper.String with whisper-history slicing");
        const auto expMsgBody = source_contract::Method(eventsScene, "int TMFieldScene::OnPacketSendExpMsg(MSG_Exp_MsgPanel* pStd)");
        check(source_contract::Lacks(expMsgBody, "pEdit->SetText"),
            "AUDIT-CPP-05 OnPacketSendExpMsg (0x5000) does not wipe active chat input or focus");
        check(source_contract::Lacks(sgridInput, "m_bEncrypt = 1") &&
            source_contract::From(sgridCommerce, "m_nCoinMsgType = 4").find("m_nMaxStringLen = 10") != std::string::npos,
            "AUDIT-CPP-06 TME_INPUT_GOLD resets m_nMaxStringLen for AutoTrade pricing and avoids sticky m_bEncrypt");
        const auto webMsgBody = source_contract::From(nellWindow, "add_WebMessageReceived");
        check(webMsgBody.find("L\"data:text/html") != std::string::npos,
            "AUDIT-CPP-07 PremiumNellWindow WebMessage origin check permits local data: navigation");
        check(source_contract::Lacks(renderDevice, "//InitPixelShader();"),
            "AUDIT-CPP-08 RenderDevice restores pixel shaders after Direct3D9 device reset");
    }
    return failures;
}
