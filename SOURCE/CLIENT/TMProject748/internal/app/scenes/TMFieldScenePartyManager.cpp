#include "pch.h"
#include "TMFieldScene.h"
#include "FieldHelpControls.h"
#include "TMUtil.h"
#include "../../application/BoundedText.h"
#include "../../ui/FieldCaptionLayout.h"

using namespace field_help;

namespace {
enum Control : unsigned int {
    Directory = PartyBase + 1, Roster, Password, Previous, Next, Refresh, JoinGroup,
    CreateGroup, OpenGroup, LockGroup, HideGroup, TransferLeader, KickMember, LeaveGroup,
    ConfirmPrompt, CancelPrompt, CreateLockedGroup
};
static_assert(CreateLockedGroup == PartyLastControl);
constexpr unsigned int PollInterval = 3000, ResponseTimeout = 7000;
constexpr float DirectoryWidth = 252, RosterX = 262, RosterWidth = PageWidth - RosterX;
constexpr float CountX = 146, AccessX = 188;
constexpr float DirectoryRowHeight = 21, RosterRowHeight = 17;
constexpr unsigned int ListShade = 0xA0141820u, SecondaryText = 0xFFCCD0D5u;
unsigned int requestSequence{};

const char* ModeText(unsigned char mode) {
    if (mode == party_manager::Open) return Text(297, "Open");
    if (mode == party_manager::Locked) return Text(298, "Locked");
    return Text(299, "Unlisted");
}

class PartyListRow final : public SListBoxItem {
public:
    PartyListRow(const char* name, unsigned int color, float width, float height,
        const char* count = "", const char* access = "")
        : SListBoxItem(name, color, 0, 0, *count ? CountX : width, height, 0, 0, 1, TEXT_ALIGN_LEFT),
          m_selection(-2, 0, 0, width, height, 0xC0927335u, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH),
          m_count(-1, count, color, CountX, 0, AccessX - CountX, height, 0, 0, 1, TEXT_ALIGN_NOMARGINE),
          m_access(-1, access, color, AccessX, 0, DirectoryWidth - AccessX, height, 0, 0, 1, TEXT_ALIGN_NOMARGINE) {
        m_bBGColor = 1;
        SetControlID(field_caption_layout::PartyRowCaption);
        m_count.SetControlID(field_caption_layout::PartyRowCaption);
        m_access.SetControlID(field_caption_layout::PartyRowCaption);
    }

    void FrameMove2(stGeomList* drawList, TMVector2 position, int layer, int selected) override {
        if (selected) m_selection.FrameMove2(drawList, position, layer, 0);
        SListBoxItem::FrameMove2(drawList, position, layer, 0);
        if (m_count.GetText()[0]) {
            m_count.FrameMove2(drawList, position, layer, 0);
            m_access.FrameMove2(drawList, position, layer, 0);
        }
    }

private:
    SPanel m_selection;
    SText m_count, m_access;
};
}

void TMFieldScene::InitializeHelpExtensions() {
    auto frame = m_pControlContainer->FindControl(6055);
    auto talk = dynamic_cast<SButton*>(m_pControlContainer->FindControl(879));
    if (!frame || !talk || m_helpExtensionButtons[0]) return;

    SButton* native[] = {m_pHelpButton[0], m_pHelpButton[1], m_pHelpButton[2], m_pHelpButton[3], talk};
    constexpr float positions[] = {12, 68, 139, 197, 273};
    constexpr float widths[] = {55, 70, 57, 75, 74};
    for (int i = 0; i < 5; ++i) {
        if (!native[i]) continue;
        native[i]->SetPos(positions[i] * RenderDevice::m_fUIScaleX, 30 * RenderDevice::m_fUIScaleY);
        native[i]->SetSize(widths[i] * RenderDevice::m_fUIScaleX, 16 * RenderDevice::m_fUIScaleY);
    }
    if (native[0]) native[0]->SetText(Text(87, "Helper"));
    talk->SetText(Text(292, "WYD Talk"));
    m_helpExtensionButtons[0] = Button(m_pHelpPanel, m_pControlContainer, PartyTabButton,
        Text(291, "Party"), 348, 30, 52, 16);
    m_helpExtensionButtons[1] = Button(m_pHelpPanel, m_pControlContainer, DropTabButton,
        Text(293, "Drop list"), 401, 30, 79, 16);
    frame->SetNextNode(m_helpExtensionButtons[0]);
    frame->SetNextNode(m_helpExtensionButtons[1]);
}

bool TMFieldScene::IsHelpExtensionVisible() const {
    return m_pHelpPanel && m_pHelpPanel->IsVisible() && m_helpTab >= PartyTab;
}

void TMFieldScene::SetHelpPanelVisible(bool visible) {
    if (!m_pHelpPanel) return;
    if (!visible) {
        CloseDropSearch();
        ClosePartyManager();
        if (m_pControlContainer->m_pModalControl[7] == m_pHelpPanel)
            m_pControlContainer->m_pModalControl[7] = nullptr;
        m_pHelpPanel->m_bModal = 0;
    }
    m_pHelpPanel->SetVisible(visible);
    if (m_pHelpBtn) m_pHelpBtn->SetSelected(visible);
}

void TMFieldScene::ToggleHelpTab(int tab) {
    if (!m_pHelpPanel || !m_pMyHuman || m_bAirMove) return;
    for (auto modal : m_pControlContainer->m_pModalControl)
        if (modal && modal != m_pHelpPanel && modal->m_bVisible && modal->m_bModal) return;
    if (m_pHelpPanel->IsVisible() && m_helpTab == tab) {
        SetHelpPanelVisible(false);
        return;
    }
    SetHelpPanelVisible(true);
    SelectHelpTab(tab);
}

void TMFieldScene::OpenPartyManager() {
    if (!m_partyManagerPanel) {
        auto panel = new SPanel(-2, PageX, PageY, PageWidth, PageHeight, 0,
            RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
        panel->SetControlID(PartyBase);
        panel->m_bSelectEnable = 0;
        AttachPage(m_pHelpPanel, panel, m_pControlContainer);
        m_partyManagerPanel = panel;
        const auto list = [&](unsigned int id, int count, float x, float y, float width, float rowHeight) {
            auto box = new SListBox(-2, count, count, x, y, width, rowHeight * count, ListShade,
                RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, 1, 0, 0);
            box->SetControlID(id);
            box->SetEventListener(m_pControlContainer);
            panel->AddChild(box);
            return box;
        };
        Label(panel, Text(294, "Available parties"), 0, 0, DirectoryWidth);
        Label(panel, Text(296, "Leader"), 6, 21, CountX - 6, SecondaryText);
        Label(panel, Text(323, "Slots"), CountX, 21, AccessX - CountX, SecondaryText);
        Label(panel, Text(324, "Access"), AccessX, 21, DirectoryWidth - AccessX, SecondaryText);
        m_partyRosterTitle = Label(panel, "", RosterX, 0, RosterWidth);
        m_partyMode = Label(panel, "", RosterX, 21, 112, SecondaryText);
        m_partyDirectoryEmpty = Label(panel, Text(322, "No parties listed."), 0, 133, DirectoryWidth, SecondaryText);
        m_partyDirectoryEmpty->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        m_partyRosterEmpty = Label(panel, Text(321, "No party"), RosterX, 133, RosterWidth, SecondaryText);
        m_partyRosterEmpty->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        m_partyDirectory = list(Directory, party_manager::PageSize, 0, 40, DirectoryWidth, DirectoryRowHeight);
        m_partyRoster = list(Roster, party_manager::Capacity, RosterX, 40, RosterWidth, RosterRowHeight);
        auto divider = new SPanel(-2, 256, 0, 1, 261, 0x805C646Eu, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
        divider->m_bSelectEnable = 0;
        panel->AddChild(divider);
        const auto button = [&](unsigned int id, int row, const char* fallback, float x, float y, float width) {
            return Button(panel, m_pControlContainer, id, Text(row, fallback), x, y, width);
        };
        button(Previous, 275, "Previous", 0, 254, 68);
        m_partyPage = Label(panel, "", 70, 256, 42, SecondaryText);
        m_partyPage->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        button(Next, 276, "Next", 114, 254, 62);
        button(Refresh, 300, "Refresh", 180, 254, 72);
        button(JoinGroup, 301, "Join", 0, 278, 58);
        button(CreateGroup, 302, "Create", 62, 278, 58);
        button(CreateLockedGroup, 333, "Create with password", 124, 278, 128);
        button(OpenGroup, 303, "List open", RosterX, 264, 58);
        button(LockGroup, 304, "Set password", 324, 264, 84);
        button(HideGroup, 305, "Hide", 412, 264, 52);
        button(TransferLeader, 307, "Transfer leadership", RosterX, 288, 132);
        button(KickMember, 308, "Kick", 398, 288, 66);
        button(LeaveGroup, 309, "Leave", 374, 18, 90);
        m_partyMemberHint = Label(panel, Text(325, "Select a member to manage."), RosterX, 290, RosterWidth, SecondaryText);

        m_partyPasswordLabel = Label(panel, "", 0, 267, PageWidth, TextWhite);
        m_partyPassword = new SEditableText(-2, nullptr, 23, 1, TextWhite, RosterX, 264, RosterWidth, 20,
            1, 0xFF333333, 0, 0);
        m_partyPassword->SetControlID(Password);
        m_partyPassword->SetEventListener(m_pControlContainer);
        panel->AddChild(m_partyPassword);
        button(ConfirmPrompt, 50, "Confirm", RosterX, 288, 98);
        button(CancelPrompt, 51, "Cancel", 364, 288, 100);
        m_partyStatus = Label(panel, "", 0, 311, PageWidth, SecondaryText);
    }
    m_partyManagerPanel->SetVisible(1);
    m_partyDirectory->Empty();
    m_partyDirectory->SetSelectedIndex(-1);
    m_partyDirectoryEmpty->SetVisible(0);
    m_partyRoster->Empty();
    m_partyRoster->SetSelectedIndex(-1);
    m_partyRosterTitle->SetText(Text(295, "My party"), 0);
    m_partyRosterEmpty->SetVisible(0);
    m_partyMode->SetText(nullptr, 0);
    m_partyPage->SetText(nullptr, 0);
    m_partyHasState = false;
    m_partyState = {};
    m_partyStatus->SetText(Text(278, "Loading..."), 0);
    SendPartyManager(party_manager::Browse, 0);
}

void TMFieldScene::ClosePartyManager() {
    if (!m_partyManagerPanel) return;
    m_partyManagerPanel->SetVisible(0);
    m_partyPending = 0;
    ResetPartyPrompt();
}

void TMFieldScene::ResetPartyPrompt() {
    m_partyPrompt = PartyPrompt::None;
    m_partyPassword->SetText(nullptr);
    ReleaseEdit(m_pControlContainer, m_partyPassword);
}

bool TMFieldScene::CancelPartyPrompt() {
    if (m_partyPrompt == PartyPrompt::None) return false;
    ResetPartyPrompt();
    m_partyStatus->SetText(nullptr, 0);
    UpdatePartyControls();
    return true;
}

void TMFieldScene::OpenPartyPrompt(PartyPrompt prompt, const char* member) {
    m_partyPrompt = prompt;
    m_partyStatus->SetText(nullptr, 0);
    char title[96]{};
    switch (prompt) {
    case PartyPrompt::Create: strcpy_s(title, Text(326, "Enter a password for the new party.")); break;
    case PartyPrompt::Join: strcpy_s(title, Text(313, "This party requires a password.")); break;
    case PartyPrompt::Lock: strcpy_s(title, Text(327, "Enter a new group password.")); break;
    case PartyPrompt::Transfer: sprintf_s(title, Text(328, "Make %s the leader?"), member); break;
    case PartyPrompt::Kick: sprintf_s(title, Text(329, "Remove %s from the group?"), member); break;
    default: return;
    }
    m_partyPasswordLabel->SetText(title, 0);
    UpdatePartyControls();
    if (m_partyPassword->IsVisible()) m_pControlContainer->SetFocusedControl(m_partyPassword);
}

void TMFieldScene::SendPartyManager(party_manager::Action action, unsigned int offset, unsigned int group,
    unsigned int view, unsigned short target, const char* password) {
    if (m_partyPending || !m_pMyHuman || m_bAirMove) return;
    if (password) {
        for (const unsigned char* c = reinterpret_cast<const unsigned char*>(password); *c; ++c) {
            if (*c < '!' || *c > '~') {
                m_partyStatus->SetText(Text(310, "Use ASCII letters, digits or symbols. No spaces."), 0);
                return;
            }
        }
    }
    party_manager::Request request{};
    request.Header.Size = sizeof(request);
    request.Header.Type = party_manager::RequestOpcode;
    request.Header.ID = m_pMyHuman->m_dwID;
    request.Protocol = party_manager::Version;
    request.Action = action;
    if (++requestSequence == 0) ++requestSequence;
    request.ID = requestSequence;
    request.Offset = offset;
    request.Group = group;
    request.View = view;
    request.Target = target;
    if (password) strncpy_s(request.Password, password, _TRUNCATE);
    m_partySentAt = timeGetTime();
    const bool sent = SendOneMessage(reinterpret_cast<char*>(&request), sizeof(request));
    SecureZeroMemory(request.Password, sizeof(request.Password));
    if (!sent) {
        UpdatePartyControls();
        m_partyStatus->SetText(Text(311, "Server did not answer. Refresh the party list."), 0);
        return;
    }
    if (action != party_manager::Browse) ResetPartyPrompt();
    m_partyPending = request.ID;
    UpdatePartyControls();
}

void TMFieldScene::UpdatePartyManager() {
    if (!IsHelpExtensionVisible() || m_helpTab != PartyTab || m_bAirMove) return;
    const auto elapsed = timeGetTime() - m_partySentAt;
    if (m_partyPending && elapsed > ResponseTimeout) {
        m_partyPending = 0;
        UpdatePartyControls();
        m_partyStatus->SetText(Text(311, "Server did not answer. Refresh the party list."), 0);
    } else if (!m_partyPending && elapsed >= PollInterval) {
        SendPartyManager(party_manager::Browse, m_partyState.Offset);
    }
}

void TMFieldScene::UpdatePartyControls() {
    const int row = m_partyDirectory->GetSelectedIndex();
    const auto& state = m_partyState;
    const bool inParty = state.RosterCount != 0;
    const bool leader = inParty && m_pMyHuman && state.Roster[0].ID == m_pMyHuman->m_dwID;
    const int member = m_partyRoster->GetSelectedIndex();
    const bool memberSelected = member > 0 && member < state.RosterCount;
    const bool selected = row >= 0 && row < state.DirectoryCount;
    const bool canAct = m_partyHasState && !m_partyPending;
    const bool prompt = m_partyPrompt != PartyPrompt::None;
    const bool password = m_partyPrompt == PartyPrompt::Create || m_partyPrompt == PartyPrompt::Join ||
        m_partyPrompt == PartyPrompt::Lock;
    const bool pages = state.Total > party_manager::PageSize && !prompt;
    const auto button = [&](unsigned int id, bool visible, bool enabled) {
        auto control = static_cast<SButton*>(m_pControlContainer->FindControl(id));
        control->SetVisible(visible);
        if (visible) ButtonState(control, enabled);
    };
    m_partyPage->SetVisible(pages);
    button(Previous, pages, canAct && state.Offset > 0);
    button(Next, pages, canAct && state.Offset + state.DirectoryCount < state.Total);
    button(Refresh, !prompt, !m_partyPending);
    button(JoinGroup, m_partyHasState && !inParty && !prompt,
        canAct && selected && state.Directory[row].Size < party_manager::Capacity);
    button(CreateGroup, m_partyHasState && !inParty && !prompt, canAct);
    button(CreateLockedGroup, m_partyHasState && !inParty && !prompt, canAct);
    button(OpenGroup, leader && !prompt, canAct && state.Mode != party_manager::Open);
    button(LockGroup, leader && !prompt, canAct);
    button(HideGroup, leader && !prompt, canAct && state.Mode != party_manager::Unlisted);
    button(TransferLeader, leader && memberSelected && !prompt, canAct);
    button(KickMember, leader && memberSelected && !prompt, canAct);
    button(LeaveGroup, inParty && !prompt, canAct);
    m_partyMemberHint->SetVisible(leader && state.RosterCount > 1 && !memberSelected && !prompt);
    m_partyPasswordLabel->SetVisible(prompt);
    m_partyPassword->SetVisible(password);
    // A directory refresh can block submission while the player keeps typing.
    m_partyPassword->SetEnable(password);
    button(ConfirmPrompt, prompt, canAct);
    button(CancelPrompt, prompt, true);
}

int TMFieldScene::PartyManagerControl(unsigned int id, unsigned int event) {
    if (!IsHelpExtensionVisible() || m_helpTab != PartyTab) return 1;
    if (id == Directory || id == Roster) {
        if (!CancelPartyPrompt()) UpdatePartyControls();
        return 1;
    }
    if (id == CancelPrompt && event == 0) {
        CancelPartyPrompt();
        return 1;
    }
    if (id == Refresh && event == 0 && m_partyPrompt == PartyPrompt::None) {
        SendPartyManager(party_manager::Browse, m_partyState.Offset);
        return 1;
    }
    if (event != 0 || m_partyPending || !m_partyHasState) return 1;

    using namespace party_manager;
    const auto& state = m_partyState;
    const int row = m_partyDirectory->GetSelectedIndex();
    const int member = m_partyRoster->GetSelectedIndex();
    const auto* selected = row >= 0 && row < state.DirectoryCount ? &state.Directory[row] : nullptr;
    const auto* target = member > 0 && member < state.RosterCount ? &state.Roster[member] : nullptr;
    const bool leader = state.Group && m_pMyHuman && state.Roster[0].ID == m_pMyHuman->m_dwID;
    if (m_partyPrompt != PartyPrompt::None) {
        if (id != ConfirmPrompt && id != Password) return 1;
        const char* password = m_partyPassword->GetText();
        switch (m_partyPrompt) {
        case PartyPrompt::Create:
            if (*password) SendPartyManager(Create, state.Offset, 0, 0, 0, password);
            else m_partyStatus->SetText(Text(326, "Enter a password for the new party."), 0);
            break;
        case PartyPrompt::Join:
            if (selected && selected->Mode == Locked && *password)
                SendPartyManager(Join, state.Offset, selected->Group, selected->View, 0, password);
            else m_partyStatus->SetText(Text(313, "This party requires a password."), 0);
            break;
        case PartyPrompt::Lock:
            if (leader && *password) SendPartyManager(Publish, state.Offset, state.Group, state.View, 0, password);
            else m_partyStatus->SetText(Text(327, "Enter a new group password."), 0);
            break;
        case PartyPrompt::Transfer:
        case PartyPrompt::Kick:
            if (id == ConfirmPrompt && leader && target)
                SendPartyManager(m_partyPrompt == PartyPrompt::Transfer ? Transfer : Kick,
                    state.Offset, state.Group, state.View, target->ID);
            break;
        case PartyPrompt::None: break;
        }
        return 1;
    }
    switch (id) {
    case Previous: SendPartyManager(Browse, state.Offset >= PageSize ? state.Offset - PageSize : 0); break;
    case Next: SendPartyManager(Browse, state.Offset + PageSize); break;
    case CreateGroup: SendPartyManager(Create, state.Offset); break;
    case CreateLockedGroup: OpenPartyPrompt(PartyPrompt::Create); break;
    case JoinGroup:
        if (selected && selected->Size < Capacity) {
            if (selected->Mode == Locked) OpenPartyPrompt(PartyPrompt::Join);
            else SendPartyManager(Join, state.Offset, selected->Group, selected->View);
        }
        break;
    case OpenGroup: SendPartyManager(Publish, state.Offset, state.Group, state.View); break;
    case LockGroup: OpenPartyPrompt(PartyPrompt::Lock); break;
    case HideGroup: SendPartyManager(Hide, state.Offset, state.Group, state.View); break;
    case TransferLeader:
    case KickMember:
        if (leader && target) OpenPartyPrompt(id == TransferLeader ? PartyPrompt::Transfer : PartyPrompt::Kick, target->Name);
        break;
    case LeaveGroup: SendPartyManager(Leave, state.Offset, state.Group, state.View); break;
    }
    return 1;
}

int TMFieldScene::OnPartyManagerState(const void* bytes, unsigned int size) {
    using namespace party_manager;
    State state{};
    if (!IsHelpExtensionVisible() || m_helpTab != PartyTab || !Parse(bytes, size, state) ||
        !m_partyPending || state.ID != m_partyPending) return 0;
    m_partyPending = 0;
    if (state.Status == Busy && !state.Total && !state.Group) {
        UpdatePartyControls();
        m_partyStatus->SetText(Text(320, "Wait a moment and try again."), 0);
        return 1;
    }

    const int oldRow = m_partyDirectory->GetSelectedIndex();
    const int oldMember = m_partyRoster->GetSelectedIndex();
    const auto& previous = m_partyState;
    const unsigned int selectedGroup = oldRow >= 0 && oldRow < previous.DirectoryCount ? previous.Directory[oldRow].Group : 0;
    const unsigned int selectedView = selectedGroup ? previous.Directory[oldRow].View : 0;
    const unsigned short selectedMember = previous.Group == state.Group && oldMember >= 0 &&
        oldMember < previous.RosterCount ? previous.Roster[oldMember].ID : 0;
    if (std::memcmp(previous.Directory, state.Directory, sizeof(state.Directory)) != 0) {
        m_partyDirectory->Empty();
        m_partyDirectory->SetSelectedIndex(-1);
        for (unsigned int i = 0; i < state.DirectoryCount; ++i) {
            const auto& row = state.Directory[i];
            char count[16]{};
            sprintf_s(count, "%u/%u", static_cast<unsigned int>(row.Size), Capacity);
            m_partyDirectory->AddItem(new PartyListRow(row.Leader, row.Size < Capacity ? TextWhite : SecondaryText,
                DirectoryWidth, DirectoryRowHeight, count, ModeText(row.Mode)));
            if (row.Group == selectedGroup) m_partyDirectory->SetSelectedIndex(i);
        }
    }
    if (previous.Group != state.Group || std::memcmp(previous.Roster, state.Roster, sizeof(state.Roster)) != 0) {
        m_partyRoster->Empty();
        m_partyRoster->SetSelectedIndex(-1);
        for (unsigned int i = 0; i < state.RosterCount; ++i) {
            const auto& row = state.Roster[i];
            char text[96]{};
            if (i == 0) bounded_text::Format(text, "%s  (%s)", row.Name, Text(296, "Leader"));
            else strcpy_s(text, row.Name);
            m_partyRoster->AddItem(new PartyListRow(text, i == 0 ? Gold : TextWhite, RosterWidth, RosterRowHeight));
            if (row.ID == selectedMember) m_partyRoster->SetSelectedIndex(i);
        }
    }
    const int currentRow = m_partyDirectory->GetSelectedIndex();
    const bool listingChanged = currentRow < 0 || state.Directory[currentRow].View != selectedView;
    const bool ownPartyChanged = previous.Group != state.Group || previous.View != state.View;
    const bool promptExpired =
        (m_partyPrompt == PartyPrompt::Create && state.Group) ||
        (m_partyPrompt == PartyPrompt::Join && (state.Group || listingChanged)) ||
        (m_partyPrompt != PartyPrompt::None && m_partyPrompt != PartyPrompt::Create &&
            m_partyPrompt != PartyPrompt::Join && ownPartyChanged);
    if (promptExpired) ResetPartyPrompt();
    m_partyState = state;
    m_partyHasState = true;
    m_partyDirectoryEmpty->SetVisible(!state.Total);
    m_partyRosterEmpty->SetVisible(!state.Group);
    char page[24]{};
    if (state.Total) sprintf_s(page, "%u/%u", state.Offset / PageSize + 1, (state.Total - 1) / PageSize + 1);
    m_partyPage->SetText(page, 0);
    char title[96]{};
    if (state.Group)
        bounded_text::Format(title, "%s (%u/%u)", Text(295, "My party"), static_cast<unsigned int>(state.RosterCount), Capacity);
    else strcpy_s(title, Text(295, "My party"));
    m_partyRosterTitle->SetText(title, 0);
    const char* modes[] = {"Unlisted party", "Open party", "Locked party"};
    m_partyMode->SetText(state.Group ? Text(330 + state.Mode, modes[state.Mode]) : nullptr, 0);
    const char* feedback[] = {"", "Party changed or is unavailable. Select it again.",
        "You already belong to a party.", "Only the leader can do that.", "This party is full.",
        "Incorrect party password.", "Wait a moment and try again."};
    if (promptExpired)
        m_partyStatus->SetText(Text(315, "Party changed or is unavailable. Select it again."), 0);
    else if (state.Status != OK || m_partyPrompt == PartyPrompt::None)
        m_partyStatus->SetText(state.Status == OK ? nullptr : Text(314 + state.Status, feedback[state.Status]), 0);
    UpdatePartyControls();
    return 1;
}
