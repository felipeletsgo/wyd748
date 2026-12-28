#include "pch.h"
#include "TMFieldScene.h"
#include "FieldHelpControls.h"
#include "TMUtil.h"
#include "../../application/BoundedText.h"

using namespace field_help;

namespace {
enum Control : unsigned int {
    Roster = GuildBase + 1, Previous, Next, Refresh, PromoteMember, DemoteMember, ExpelMember,
    LeaveGuild, EndAlliance, CancelWar, ConfirmPrompt, CancelPrompt, Reserved
};
static_assert(Reserved == GuildLastControl);
constexpr unsigned int PollInterval = 10000, FollowUp = 1000, ResponseTimeout = 7000;
constexpr float RankX = 190, LoginX = 310, RowHeight = 16;
constexpr unsigned int OnlineText = 0xFF9CE89Cu;
unsigned int requestSequence{};

const char* RankText(unsigned char rank) {
    if (rank == guild_board::LeaderRank) return Text(296, "Leader");
    return guild_board::SubLeader(rank) ? Text(349, "Sub-leader") : Text(361, "Member");
}

const char* KingdomText(unsigned char kingdom) {
    return kingdom == 7 ? "Hekalotia" : kingdom == 8 ? "Akelonia" : Text(376, "Neutral");
}

template<std::size_t Size>
void LoginText(char (&text)[Size], const guild_board::Row& row) {
    if (row.Online) strcpy_s(text, "Online");
    else if (row.LoginAge == guild_board::LoginUnknown) strcpy_s(text, Text(369, "No record"));
    else if (row.LoginAge < 3600) bounded_text::Format(text, Text(366, "%u min ago"), row.LoginAge / 60);
    else if (row.LoginAge < 86400) bounded_text::Format(text, Text(367, "%u h ago"), row.LoginAge / 3600);
    else bounded_text::Format(text, Text(368, "%u d ago"), row.LoginAge / 86400);
}
}

void TMFieldScene::OpenGuildBoard() {
    if (!m_guildPanel) {
        auto panel = new SPanel(-2, PageX, PageY, PageWidth, PageHeight, 0,
            RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
        panel->SetControlID(GuildBase);
        panel->m_bSelectEnable = 0;
        AttachPage(m_pHelpPanel, panel, m_pControlContainer);
        m_guildPanel = panel;
        const auto button = [&](unsigned int id, int row, const char* fallback, float x, float y, float width) {
            return Button(panel, m_pControlContainer, id, Text(row, fallback), x, y, width);
        };
        m_guildTitle = Label(panel, "", 0, 0, 220, Gold);
        m_guildCount = Label(panel, "", 226, 0, 238, SecondaryText);
        m_guildInfo = Label(panel, "", 0, 18, 220);
        m_guildAlly = Label(panel, "", 226, 18, 130);
        m_guildWar = Label(panel, "", 226, 38, 130);
        button(EndAlliance, 364, "End alliance", 358, 16, 106);
        button(CancelWar, 365, "Cancel war", 358, 37, 106);
        Label(panel, Text(378, "Character"), 6, 60, RankX - 6, SecondaryText);
        Label(panel, Text(359, "Rank"), RankX, 60, LoginX - RankX, SecondaryText);
        Label(panel, Text(360, "Last login"), LoginX, 60, PageWidth - LoginX, SecondaryText);
        m_guildRoster = List(panel, m_pControlContainer, Roster, guild_board::PageSize, 0, 76, PageWidth, RowHeight);
        m_guildEmpty = Label(panel, Text(353, "You are not in a guild."), 0, 160, PageWidth, SecondaryText);
        m_guildEmpty->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        m_guildQuestion = Label(panel, "", 0, 292, 250);
        button(ConfirmPrompt, 50, "Confirm", 256, 290, 102);
        button(CancelPrompt, 51, "Cancel", 362, 290, 102);
        button(PromoteMember, 362, "Promote", 0, 290, 74);
        button(DemoteMember, 363, "Demote", 78, 290, 74);
        button(ExpelMember, 308, "Kick", 156, 290, 74);
        button(LeaveGuild, 309, "Leave", 390, 290, 74);
        button(Previous, 275, "Previous", 0, 270, 68);
        m_guildPage = Label(panel, "", 70, 272, 42, SecondaryText);
        m_guildPage->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        button(Next, 276, "Next", 114, 270, 62);
        button(Refresh, 300, "Refresh", 390, 270, 74);
        m_guildStatus = Label(panel, "", 0, 312, PageWidth, SecondaryText);
    }
    m_guildPanel->SetVisible(1);
    m_guildRoster->Empty();
    m_guildRoster->SetSelectedIndex(-1);
    for (auto label : {m_guildTitle, m_guildCount, m_guildInfo, m_guildAlly, m_guildWar, m_guildPage})
        label->SetText(nullptr, 0);
    m_guildEmpty->SetVisible(0);
    m_guildState = {};
    m_guildHasState = false;
    m_guildPending = 0;
    m_guildPrompt = GuildPrompt::None;
    m_guildStatus->SetText(Text(278, "Loading..."), 0);
    SendGuildBoard(guild_board::Browse, 0);
}

void TMFieldScene::CloseGuildBoard() {
    if (!m_guildPanel) return;
    m_guildPanel->SetVisible(0);
    m_guildPending = 0;
    m_guildPrompt = GuildPrompt::None;
}

bool TMFieldScene::CancelGuildPrompt() {
    if (m_guildPrompt == GuildPrompt::None) return false;
    m_guildPrompt = GuildPrompt::None;
    UpdateGuildControls();
    return true;
}

void TMFieldScene::SendGuildBoard(guild_board::Action action, unsigned int offset, const char* target) {
    if (m_guildPending || !m_pMyHuman || m_bAirMove) return;
    guild_board::Request request{};
    request.Header.Size = sizeof(request);
    request.Header.Type = guild_board::RequestOpcode;
    request.Header.ID = m_pMyHuman->m_dwID;
    request.Protocol = guild_board::Version;
    request.Action = action;
    if (++requestSequence == 0) ++requestSequence;
    request.ID = requestSequence;
    request.Offset = offset;
    if (target) strncpy_s(request.Target, target, 16);
    m_guildSentAt = timeGetTime();
    // The durable result can follow the first answer. Read the roster again.
    m_guildPollDelay = action == guild_board::Browse ? PollInterval : FollowUp;
    if (SendOneMessage(reinterpret_cast<char*>(&request), sizeof(request))) m_guildPending = request.ID;
    else m_guildStatus->SetText(Text(377, "The server did not answer. Refresh the list."), 0);
    UpdateGuildControls();
}

void TMFieldScene::UpdateGuildBoard() {
    if (!IsHelpExtensionVisible() || m_helpTab != GuildTab || m_bAirMove) return;
    const auto elapsed = timeGetTime() - m_guildSentAt;
    if (m_guildPending && elapsed > ResponseTimeout) {
        m_guildPending = 0;
        UpdateGuildControls();
        m_guildStatus->SetText(Text(377, "The server did not answer. Refresh the list."), 0);
    } else if (!m_guildPending && elapsed >= m_guildPollDelay) {
        SendGuildBoard(guild_board::Browse, m_guildState.Offset);
    }
}

void TMFieldScene::UpdateGuildControls() {
    using namespace guild_board;
    const auto& state = m_guildState;
    const int index = m_guildRoster->GetSelectedIndex();
    const auto* row = index >= 0 && index < state.Count ? &state.Rows[index] : nullptr;
    const bool leader = state.Rank == LeaderRank;
    const bool canAct = m_guildHasState && !m_guildPending;
    const bool prompt = m_guildPrompt != GuildPrompt::None;
    const bool pages = state.Total > PageSize;
    const auto button = [&](unsigned int id, bool visible, bool enabled) {
        auto control = static_cast<SButton*>(m_pControlContainer->FindControl(id));
        control->SetVisible(visible);
        if (visible) ButtonState(control, enabled);
    };
    m_guildPage->SetVisible(pages);
    button(Previous, pages, canAct && !prompt && state.Offset > 0);
    button(Next, pages, canAct && !prompt && state.Offset + state.Count < state.Total);
    button(Refresh, true, !m_guildPending && !prompt);
    button(PromoteMember, leader && !prompt, canAct && row && !row->Rank);
    button(DemoteMember, leader && !prompt, canAct && row && SubLeader(row->Rank));
    button(ExpelMember, state.Rank && !prompt, canAct && row && row->Rank < state.Rank);
    button(LeaveGuild, state.Guild && !prompt, canAct);
    button(::EndAlliance, leader && state.Ally[0], canAct && !prompt);
    button(::CancelWar, leader && state.War[0], canAct && !prompt);
    m_guildQuestion->SetVisible(prompt);
    button(ConfirmPrompt, prompt, canAct);
    button(CancelPrompt, prompt, true);
}

int TMFieldScene::GuildBoardControl(unsigned int id, unsigned int event) {
    if (!IsHelpExtensionVisible() || m_helpTab != GuildTab) return 1;
    if (id == Roster) {
        if (!CancelGuildPrompt()) UpdateGuildControls();
        return 1;
    }
    if (event != 0) return 1;
    if (id == CancelPrompt) {
        CancelGuildPrompt();
        return 1;
    }
    if (id == Refresh && m_guildPrompt == GuildPrompt::None) {
        SendGuildBoard(guild_board::Browse, m_guildState.Offset);
        return 1;
    }
    if (m_guildPending || !m_guildHasState) return 1;

    const auto& state = m_guildState;
    if (m_guildPrompt != GuildPrompt::None) {
        if (id != ConfirmPrompt) return 1;
        const auto prompt = m_guildPrompt;
        m_guildPrompt = GuildPrompt::None;
        switch (prompt) {
        case GuildPrompt::Expel: SendGuildBoard(guild_board::Expel, state.Offset, m_guildPromptName); break;
        case GuildPrompt::Leave: SendGuildBoard(guild_board::Leave, 0); break;
        case GuildPrompt::EndAlliance: SendGuildBoard(guild_board::EndAlliance, state.Offset); break;
        case GuildPrompt::CancelWar: SendGuildBoard(guild_board::CancelWar, state.Offset); break;
        case GuildPrompt::None: break;
        }
        return 1;
    }
    const int index = m_guildRoster->GetSelectedIndex();
    const auto* row = index >= 0 && index < state.Count ? &state.Rows[index] : nullptr;
    const auto ask = [&](GuildPrompt prompt, int text, const char* fallback, const char* name) {
        char question[96]{};
        bounded_text::Format(question, Text(text, fallback), name);
        strcpy_s(m_guildPromptName, name);
        m_guildPrompt = prompt;
        m_guildQuestion->SetText(question, 0);
        m_guildStatus->SetText(nullptr, 0);
        UpdateGuildControls();
    };
    switch (id) {
    case Previous:
        SendGuildBoard(guild_board::Browse, state.Offset >= guild_board::PageSize ? state.Offset - guild_board::PageSize : 0);
        break;
    case Next: SendGuildBoard(guild_board::Browse, state.Offset + guild_board::PageSize); break;
    case PromoteMember: if (row) SendGuildBoard(guild_board::Promote, state.Offset, row->Name); break;
    case DemoteMember: if (row) SendGuildBoard(guild_board::Demote, state.Offset, row->Name); break;
    case ExpelMember: if (row) ask(GuildPrompt::Expel, 370, "Remove %s from the guild?", row->Name); break;
    case LeaveGuild: ask(GuildPrompt::Leave, 371, "Leave the guild %s?", state.Name); break;
    case EndAlliance: ask(GuildPrompt::EndAlliance, 372, "End the alliance with %s?", state.Ally); break;
    case CancelWar: ask(GuildPrompt::CancelWar, 373, "Cancel the war against %s?", state.War); break;
    }
    return 1;
}

int TMFieldScene::OnGuildBoardState(const void* bytes, unsigned int size) {
    using namespace guild_board;
    State state{};
    if (!IsHelpExtensionVisible() || m_helpTab != GuildTab || !Parse(bytes, size, state) ||
        !m_guildPending || state.ID != m_guildPending) return 0;
    m_guildPending = 0;
    if (state.Status == Busy && !state.Guild) {
        m_guildPollDelay = FollowUp;
        m_guildStatus->SetText(Text(320, "Wait a moment and try again."), 0);
        UpdateGuildControls();
        return 1;
    }

    const int oldRow = m_guildRoster->GetSelectedIndex();
    char selected[17]{};
    if (oldRow >= 0 && oldRow < m_guildState.Count) strcpy_s(selected, m_guildState.Rows[oldRow].Name);
    // The same roster keeps its rows, so a refresh does not disturb a click.
    if (!m_guildHasState || std::memcmp(m_guildState.Rows, state.Rows, sizeof(state.Rows)) != 0) {
        m_guildRoster->Empty();
        m_guildRoster->SetSelectedIndex(-1);
        for (unsigned int i = 0; i < state.Count; ++i) {
            const auto& row = state.Rows[i];
            char login[48]{};
            LoginText(login, row);
            m_guildRoster->AddItem(new ListRow(row.Name, row.Online ? OnlineText : SecondaryText, PageWidth, RowHeight,
                RankText(row.Rank), RankX, login, LoginX));
            if (!strcmp(row.Name, selected)) m_guildRoster->SetSelectedIndex(i);
        }
    }
    if (m_guildPrompt != GuildPrompt::None && (state.Guild != m_guildState.Guild || state.Rank != m_guildState.Rank))
        m_guildPrompt = GuildPrompt::None;
    m_guildState = state;
    m_guildHasState = true;

    char text[96]{};
    m_guildTitle->SetText(state.Guild ? state.Name : Text(352, "Guild"), 0);
    m_guildEmpty->SetVisible(!state.Guild);
    if (state.Guild) bounded_text::Format(text, Text(354, "%u members, %u online"), state.Total, static_cast<unsigned int>(state.Online));
    m_guildCount->SetText(text, 0);
    text[0] = 0;
    if (state.Guild) bounded_text::Format(text, Text(355, "Kingdom: %s   Fame: %u"), KingdomText(state.Kingdom), state.Fame);
    m_guildInfo->SetText(text, 0);
    const auto relation = [&](SText* label, int row, const char* fallback, const char* name) {
        text[0] = 0;
        if (state.Guild) bounded_text::Format(text, Text(row, fallback), name[0] ? name : Text(358, "None"));
        label->SetText(text, 0);
    };
    relation(m_guildAlly, 356, "Ally: %s", state.Ally);
    relation(m_guildWar, 357, "War: %s", state.War);
    text[0] = 0;
    if (state.Total) sprintf_s(text, "%u/%u", state.Offset / PageSize + 1, (state.Total - 1) / PageSize + 1);
    m_guildPage->SetText(text, 0);
    char* feedback = nullptr;
    if (state.Status == NotAllowed) feedback = Text(374, "Your guild rank does not allow this.");
    else if (state.Status == Unavailable) feedback = Text(375, "The guild changed. Select the member again.");
    else if (state.Status == Busy) feedback = Text(320, "Wait a moment and try again.");
    m_guildStatus->SetText(feedback, 0);
    UpdateGuildControls();
    return 1;
}
