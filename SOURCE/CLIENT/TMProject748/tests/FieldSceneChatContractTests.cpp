#include "SourceMethod.h"
#include "../internal/wire/ShoutMessagePacket.h"

#include <algorithm>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <initializer_list>
#include <iterator>
#include <string>
#include <windows.h>

namespace {
std::string ReadFieldUnit(const char* filename)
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

int RunFieldSceneChatContractTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL field chat: %s\n", message);
        }
    };
    const auto chat = ReadFieldUnit("TMFieldSceneChat.cpp");
    const auto core = ReadFieldUnit("TMFieldScene.cpp");
    check(!chat.empty() && !core.empty(), "independent chat and core sources are available");
    const char* signatures[] = {
        "void TMFieldScene::SetWhisper(char cOn)",
        "void TMFieldScene::SetPartyChat(char cOn)",
        "void TMFieldScene::SetGuildChat(char cOn)",
        "int TMFieldScene::OnPacketMessageChat(MSG_MessageChat* pStd)",
        "int TMFieldScene::OnPacketMessageChat_Index(MSG_MessageChat* pStd)",
        "int TMFieldScene::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)",
        "void TMFieldScene::SysMsgChat(char* str)",
        "bool TMFieldScene::InsertInChatList(SListBox* pChatList, STRUCT_MOB *pMobData, SEditableText* pEditChat, unsigned int dwColor, int colorId, unsigned int startId)",
    };
    for (const auto signature : signatures) {
        check(!source_contract::Method(chat, signature).empty(), "chat definition has exactly one owner");
        check(source_contract::Method(core, signature).empty(), "chat definition is absent from core");
    }
    const auto systemNotice = source_contract::Method(chat, "void TMFieldScene::SysMsgChat(char* str)");
    check(systemNotice.find("if (m_pChatListnotice)\n\t\tm_pChatListnotice->AddItem(new SListBoxItem(") != std::string::npos,
        "a system notice allocates its row only when the notice list exists");
    check(systemNotice.find("if (m_pEditChat)\n\t\tm_pEditChat->SetText(nullptr);") != std::string::npos &&
        systemNotice.find("if (!g_nKeyType && m_pControlContainer)\n\t\tm_pControlContainer->SetFocusedControl(nullptr);") != std::string::npos,
        "system notice input and focus cleanup each tolerate absent controls");
    const auto guildPrompt = source_contract::Method(ReadFieldUnit("TMFieldSceneSocial.cpp"),
        "void TMFieldScene::VisibleInputGuildName(const TMHuman& target)");
    check(source_contract::Before(guildPrompt, "if (!m_pControlContainer || !m_pInputGoldPanel)\n\t\treturn;",
        "FindControl(TMT_INPUT_GOLD)") && source_contract::Before(guildPrompt,
        "FindControl(TME_INPUT_GOLD)", "if (!pText || !pEdit)\n\t\treturn;"),
        "the guild prompt requires the panel and both native input controls");
    check(source_contract::Before(guildPrompt, "if (!pText || !pEdit)\n\t\treturn;", "m_dwGuildPromptTargetID = target.m_dwID;") &&
        source_contract::Before(guildPrompt, "strncpy_s(m_szGuildPromptTarget, target.m_szName, _TRUNCATE);", "m_nCoinMsgType = 8;") &&
        source_contract::Before(guildPrompt, "m_nCoinMsgType = 8;", "m_pInputGoldPanel->SetVisible(1);"),
        "the guild prompt captures its target only after validating the required controls");
    for (int channel = 0; channel < 3; ++channel) {
        const auto body = source_contract::Method(chat, signatures[channel]);
        check(body.find("_C->m_bSelected = cOn != 0;") != std::string::npos &&
            body.find("cOn == 0") == std::string::npos,
            "the native 7.48 channel selection keeps its polarity");
    }
    const auto party = source_contract::Method(chat, "int TMFieldScene::OnPacketMessageChat(MSG_MessageChat* pStd)");
    check(source_contract::InOrder(party.find("if (!pStd || !m_pChatList || !m_pPartyList || m_pPartyList->m_nNumItem <= 0)"),
        party.find("GetHumanByID")), "party controls are guarded before use");
    const auto indexed = source_contract::Method(chat, "int TMFieldScene::OnPacketMessageChat_Index(MSG_MessageChat* pStd)");
    check(source_contract::InOrder(indexed.find("if (!pStd || !m_pChatList || !m_pPartyList)"),
        indexed.find("pStd->String")), "indexed chat guards partial scene initialization");
    // 0x106 is shown by TMScene::OnPacketEvent before the field dispatch; the
    // field scene's empty handler was removed with the other stubs.
    check(source_contract::Method(chat, "int TMFieldScene::OnPacketMessageChat_Param(MSG_STANDARD* pStd)").empty(),
        "the empty parameterized-chat handler is gone");
    const auto scene = ReadFieldUnit("TMScene.cpp");
    check(scene.find("pStd->Type == MSG_MessageParameterized_Opcode") != std::string::npos,
        "TMScene keeps showing parameterized messages");
    const auto whisper = source_contract::Method(chat, "int TMFieldScene::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)");
    const auto shoutBody = source_contract::Method(scene,
        "ExtractedFlow TMScene::OnShoutMessage(MSG_STANDARD*& pStd, int& extractedResult)");
    check(MSG_MessageShout_Opcode == 0xD1D && sizeof(MSG_MessageShout) == 108 &&
        kNativeShoutARGB == 0xFF00CD00, "native shout uses its own green chat envelope");
    check(shoutBody.find("sizeof(MSG_MessageShout)") != std::string::npos &&
        shoutBody.find("new SListBoxItem(pShoutMessage->String,") != std::string::npos &&
        shoutBody.find("dwColor = kNativeShoutARGB") != std::string::npos &&
        shoutBody.find("m_pMessagePanel") == std::string::npos,
        "native shout displays the literal named body only in chat, never the top panel");
    const auto noticeBody = source_contract::Method(scene,
        "int TMScene::OnMessagePanelPacket(MSG_STANDARD*& pStd)");
    check(noticeBody.find("m_pMessagePanel->SetVisible(1, 1)") != std::string::npos,
        "server message panels retain the top notice route");
    check(source_contract::InOrder(whisper.find("if (!m_pPartyList)\n\t\t\treturn 1;"),
        whisper.find("m_pPartyList->m_nNumItem")), "party whisper keeps its consumed early return");
    const auto dispatch = source_contract::Method(core,
        "int TMFieldScene::OnPacketEvent(unsigned int dwCode, char* buf)");
    for (const auto handler : {"OnPacketMessageChat(", "OnPacketMessageChat_Index(",
        "OnPacketMessageWhisper("})
        check(dispatch.find(handler) != std::string::npos, "chat routing remains in the single dispatcher");
    const auto controls = source_contract::WithHelpers(core,
        "int TMFieldScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)", "TMFieldScene");
    const auto leaveStart = controls.find("if (idwControlID == 1864)");
    const auto closeStart = controls.find("if (idwControlID == 1865)");
    const auto leave = source_contract::InOrder(leaveStart, closeStart)
        ? controls.substr(leaveStart, closeStart - leaveStart) : std::string{};
    check(!leave.empty() && leave.find("MSG_RemoveParty message{}") != std::string::npos &&
        leave.find("message.Header.Type = MSG_RemoveParty_Opcode") != std::string::npos &&
        leave.find("message.Header.ID = m_pMyHuman->m_dwID") != std::string::npos &&
        leave.find("message.Parm = 0") != std::string::npos && leave.find("SendPacket(") != std::string::npos,
        "party Leave sends the native authoritative self-removal request");
    const auto character = source_contract::Method(core, "int TMFieldScene::OnCharEvent(char iCharCode, int lParam)");
    const auto escape = character.find("if (iCharCode == 27)");
    const auto focused = character.find("TMScene::OnCharEvent(iCharCode, lParam)");
    check(escape != std::string::npos && focused != std::string::npos && escape < focused &&
        character.substr(escape, focused - escape).find("OnESC()") != std::string::npos,
        "Escape closes menus before focused chat can consume it");
    const auto input = ReadFieldUnit("TMFieldSceneInput.cpp");
    const auto closeMenus = source_contract::Method(input, "void TMFieldScene::OnESC()");
    check(source_contract::InOrder(character.find("OnModalCharEvent(iCharCode, lParam)"), escape) &&
        source_contract::InOrder(character.find("if (!(lParam & (1L << 30)))", escape), character.find("OnESC()", escape)) &&
        source_contract::InOrder(closeMenus.find("SetInVisibleInputCoin();"), closeMenus.find("IsHelpExtensionVisible()")) &&
        source_contract::InOrder(closeMenus.find("SetInVisibleInputCoin();"), closeMenus.find("SetVisibleAutoTrade(0, 0);")) &&
        closeMenus.find("m_pInputGoldPanel->SetVisible(0)") == std::string::npos &&
        closeMenus.find("m_pMessageBox->SetVisible(0)") == std::string::npos,
        "Escape dispatches to the active dialog and consumes a held key without closing the background");
    for (const auto transition : {"m_pPGTOver = nullptr", "m_pPGTPanel->SetVisible(0)",
        "FindControl(292)", "menu->SetVisible(0)", "m_pSystemPanel->SetVisible(0)"})
        check(closeMenus.find(transition) != std::string::npos, "Escape clears transient menus and their target");
    const auto previousDomain = controls.find("if (extractedFlow == ExtractedFlow::Return)");
    const auto chatDomain = controls.find("field_chat::Handle(idwControlID,");
    const auto consumption = controls.find("if (chatOutcome != field_chat::Outcome::Unhandled)", chatDomain);
    const auto nextDomain = controls.find("if (idwControlID == TMB_MINIMAP)", consumption);
    check(previousDomain != std::string::npos && chatDomain != std::string::npos &&
        consumption != std::string::npos && nextDomain != std::string::npos &&
        previousDomain < chatDomain && chatDomain < consumption && consumption < nextDomain &&
        controls.substr(consumption, nextDomain - consumption).find("return 0;") != std::string::npos,
        "chat keeps dispatcher precedence and consumes both handled and rejected events");
    // Chat submission keeps the original decision order inside the chat edit.
    std::size_t cursor = controls.find("if (isChatEdit && !idwEvent)");
    bool ordered = cursor != std::string::npos;
    for (const auto step : {
        "m_chatFloodHistory.Record(dwServerTime)",
        "if (chatFlood)",
        "chat_submit::Remember(m_szLastChatList, pEditChat->GetText())",
        "chat_submit::ClassifyLocal(pEditChat->GetText(), g_pMessageStringTable[191])",
        "chat_submit::ClassifyPrefix(Chat)",
        "if (!pPartyList || pPartyList->m_nNumItem <= 0)",
        "InsertInChatList(pChatList, pMobData, pEditChat, idwFontColor, route.colorId, route.startIndex)",
        "chat_submit::IsRelocate(str1, g_pMessageStringTable[234])",
        "if (!chat_submit::FitsWhisperName(str1))",
        "sprintf(stMsgWhisper.MobName, \"%s\", str1);",
        "chat_submit::Remember(m_szWhisperList, str1)",
        "chat_submit::ClassifyCommand(str1, commandNames)",
        "bounded_text::Format(istrText, \"[%s] : %s> %s\", playerName, str1, body)",
        "if (isChatEdit && (idwEvent == 2 || idwEvent == 3))"}) {
        const auto next = ordered ? controls.find(step, cursor) : std::string::npos;
        ordered = next != std::string::npos;
        cursor = next;
    }
    check(ordered, "chat submission decisions keep their original order");
    check(source_contract::Before(controls, "formatWhisperRow(\"\");", "55 - strlen(istrText)") &&
        source_contract::Before(controls, "strlen(stMsgWhisper.String) > bodyLimit",
            "chat_rows::CutAt(bodyLimit,") &&
        source_contract::Before(controls, "formatWhisperRow(firstBody);",
            "chat_rows::Add(pChatList, istrText, tail,") &&
        source_contract::Lacks(controls, "strlen(istrText) + strlen(playerName)"),
        "the outgoing whisper budgets the full prefix once before splitting the body");
    check(controls.find("m_dwLastChatTime[3] = m_dwLastChatTime[2]") == std::string::npos &&
        controls.find("memcpy(m_szWhisperList[l]") == std::string::npos,
        "chat submission history is updated only through the policy");
    const auto inventory = ReadFieldUnit("TMFieldSceneInventory.cpp");
    const auto ui = ReadFieldUnit("TMFieldSceneUI.cpp");
    const auto mix = ReadFieldUnit("TMFieldSceneMix.cpp");
    for (const auto& fixture : {
        std::pair<std::string, const char*>{inventory, "SGridControl* TMFieldScene::GetCarryGridForSlot(int slot) const"},
        {ui, "unsigned int TMFieldScene::GetLascDescParamId()"},
        {mix, "int TMFieldScene::TryStageNativeMixItem(SGridControl* sourceGrid,\n\tSGridControlItem* sourceItem, SGridControl* preferredTarget)"}})
        check(!source_contract::Method(fixture.first, fixture.second).empty(),
            "actual pointer/const, compound return and multiline signatures extract a complete definition");
    check(!source_contract::Method(core, "TMFieldScene::TMFieldScene()\n\t: TMScene()").empty() &&
        !source_contract::Method(core, "TMFieldScene::~TMFieldScene()").empty(),
        "actual construction and teardown extract without adjacent-method boundaries");
    return failures;
}
