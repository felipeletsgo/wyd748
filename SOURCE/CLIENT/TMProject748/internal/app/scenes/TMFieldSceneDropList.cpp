#include "pch.h"
#include "TMFieldScene.h"
#include "FieldHelpControls.h"
#include "TMUtil.h"
#include "../../application/BoundedText.h"
#include "../../application/DropSearchText.h"

using namespace field_help;

namespace {
constexpr unsigned int SearchEdit = DropBase + 3;
constexpr unsigned int SearchButton = DropBase + 4;
constexpr unsigned int Previous = DropBase + 5, Next = DropBase + 6, Back = DropBase + 7;

SText* Caption(SButton* button) {
    return static_cast<SText*>(button->m_pDown);
}

void ItemCaption(unsigned int id, char (&name)[64]) {
    const char* item = g_pItemList[id].Name;
    if (!item[0]) {
        sprintf_s(name, "#%u", id);
        return;
    }
    strncpy_s(name, item, _TRUNCATE);
    for (char& c : name)
        if (c == '_') c = ' ';
}
}

bool TMFieldScene::IsDropSearchVisible() const {
    return m_pHelpPanel && m_pHelpPanel->IsVisible() && m_pDropListPanel && m_pDropListPanel->IsVisible();
}

void TMFieldScene::ToggleDropSearch() {
    ToggleHelpTab(DropTab);
}

void TMFieldScene::OpenDropSearch() {
    if (!m_pDropListPanel) {
        auto panel = new SPanel(-2, PageX, PageY, PageWidth, PageHeight, 0,
            RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
        panel->SetControlID(DropBase);
        panel->m_bSelectEnable = 0;
        AttachPage(m_pHelpPanel, panel, m_pControlContainer);
        m_pDropListPanel = panel;

        Button(panel, m_pControlContainer, DropBase+1, Text(268, "Monsters"), 0, 0, 78);
        Button(panel, m_pControlContainer, DropBase+2, Text(269, "Items"), 82, 0, 60);
        m_dropSearchEdit = new SEditableText(-2, nullptr, 63, 0, TextWhite, 148, 0, 218, 20,
            1, 0xFF333333, 0, 0);
        m_dropSearchEdit->SetControlID(SearchEdit);
        m_dropSearchEdit->SetEventListener(m_pControlContainer);
        panel->AddChild(m_dropSearchEdit);
        Button(panel, m_pControlContainer, SearchButton, Text(270, "Search"), 372, 0, 92);
        Button(panel, m_pControlContainer, Back, Text(334, "Back"), 148, 0, 86);
        m_dropSearchHint = Label(panel, Text(285, "Search monsters by name."), 0, 26, PageWidth, 0xFFCCCCCC);
        m_dropSearchBonus = Label(panel, Text(288, "Drop bonus: loading"), 0, 46, PageWidth, Gold);
        const float x[] = {0, 284, 374};
        const float width[] = {280, 86, 90};
        m_dropSearchHeadings[0] = Label(panel, "", x[0], 68, width[0], Gold);
        m_dropSearchHeadings[1] = Label(panel, Text(273, "Base chance"), x[1], 68, width[1], Gold);
        m_dropSearchHeadings[2] = Label(panel, Text(274, "With bonus"), x[2], 68, width[2], Gold);
        for (unsigned int row = 0; row < drop_list::PageSize; ++row) {
            const float y = 88 + 16.0f * row;
            m_dropCatalogRows[row] = Button(panel, m_pControlContainer, DropFirstRowControl+row,
                "", 0, y, PageWidth, 16);
            Caption(m_dropCatalogRows[row])->m_dwAlignType = SText::TEXT_ALIGN_LEFT;
            for (int col = 0; col < 3; ++col)
                m_dropSearchRows[row][col] = Label(panel, "", x[col], y, width[col]);
            auto stripe = new SPanel(-2, 0, y, PageWidth, 16,
                row % 2 ? 0x503A3935u : 0x50202020u, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
            stripe->m_bSelectEnable = 0;
            panel->AddChild(stripe);
        }
        Button(panel, m_pControlContainer, Previous, Text(275, "Previous"), 0, 254, 100);
        Button(panel, m_pControlContainer, Next, Text(276, "Next"), 108, 254, 100);
        m_dropSearchStatus = Label(panel, "", 220, 256, 244, Gold);
        m_dropSearchMessage = Label(panel, "", 0, 157, PageWidth, Gold);
        // AddChild prepends. Draw feedback after the row backgrounds.
        m_dropSearchRows[0][0]->SetNextNode(m_dropSearchMessage);
        m_dropSearchMessage->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
        m_dropSearchNotes[0] = Label(panel, Text(282, "Chance per eligible kill. Item rolls are independent."), 0, 278, PageWidth, 0xFFCCCCCC);
        m_dropSearchNotes[1] = Label(panel, Text(283, "Bonus affects normal rates. Fixed rewards keep their rates."), 0, 294, PageWidth, 0xFFCCCCCC);
        m_dropSearchNotes[2] = Label(panel, Text(284, "* Events and bosses can add rules. EXP-only: no drops."), 0, 310, PageWidth, 0xFFCCCCCC);
    }
    m_pDropListPanel->SetVisible(1);
    SearchDropCatalog();
}

void TMFieldScene::SetDropSearchFeedback(int row,const char* fallback) {
    if(m_dropSearchStatus) m_dropSearchStatus->SetText(const_cast<char*>(""),0);
    if(m_dropSearchMessage) {
        m_dropSearchMessage->SetText(Text(row,fallback),0);
        m_dropSearchMessage->SetVisible(1);
    }
}

void TMFieldScene::CloseDropSearch() {
    if(!m_pDropListPanel || !m_pControlContainer) return;
    m_pDropListPanel->SetVisible(0);
    m_dropPending.Reset();
    m_dropDeferred = false;
    ReleaseEdit(m_pControlContainer, m_dropSearchEdit);
}

void TMFieldScene::SearchDropCatalog() {
    m_dropSelection = 0;
    const char* query = m_dropSearchEdit->GetText();
    strncpy_s(m_dropQuery, query ? query : "", _TRUNCATE);
    SearchDrops(0);
}

void TMFieldScene::SearchDrops(unsigned int offset) {
    if(!IsDropSearchVisible() || !m_dropSearchEdit || !m_pMyHuman) return;
    const bool detail = m_dropSelection != 0;
    const bool items = m_dropMode == drop_list::Items;
    m_dropSearchEdit->SetVisible(!detail);
    m_pControlContainer->FindControl(Back)->SetVisible(detail);
    auto* search = static_cast<SButton*>(m_pControlContainer->FindControl(SearchButton));
    Caption(search)->SetText(detail ? Text(300, "Refresh") : Text(270, "Search"), 0);
    for (unsigned int mode = 0; mode < 2; ++mode)
        ButtonState(static_cast<SButton*>(m_pControlContainer->FindControl(DropBase+1+mode)), true, m_dropMode == mode);
    m_dropSearchHint->SetText(detail ? m_dropSelectionName : (items
        ? Text(336, "Find by name or ID. Select an item to view its sources.")
        : Text(335, "Find by name. Select a monster to view its drops.")), 0);
    const bool itemHeading = items != detail;
    m_dropSearchHeadings[0]->SetText(itemHeading ? Text(271, "Item") : Text(272, "Monster"), 0);
    m_dropSearchHeadings[1]->SetVisible(detail);
    m_dropSearchHeadings[2]->SetVisible(detail);
    for (auto* note : m_dropSearchNotes)
        note->SetVisible(detail);
    SetDropSearchFeedback(278,"Loading...");
    if(m_dropSearchBonus) m_dropSearchBonus->SetText(Text(288,"Drop bonus: loading"),0);
    m_dropTotal=0;
    for (unsigned int i = 0; i < drop_list::PageSize; ++i) {
        m_dropCatalogSelections[i] = 0;
        m_dropCatalogRows[i]->SetVisible(0);
        for (auto* cell : m_dropSearchRows[i])
            cell->SetText(const_cast<char*>(""), 0);
    }
    ButtonState(static_cast<SButton*>(m_pControlContainer->FindControl(Previous)), false);
    ButtonState(static_cast<SButton*>(m_pControlContainer->FindControl(Next)), false);
    const auto now=timeGetTime();
    if(m_dropRequestTime && now-m_dropRequestTime<300) {
        m_dropPending.Reset();m_dropDeferred=true;m_dropDeferredOffset=offset;return;
    }
    m_dropDeferred=false;
    drop_list::Query query{};
    query.Header.Size=sizeof(query);query.Header.Type=drop_list::QueryOpcode;query.Header.ID=m_pMyHuman->m_dwID;
    query.Version = drop_list::CatalogVersion;
    query.Mode = detail ? (items ? drop_list::ItemSources : drop_list::MonsterDrops) : m_dropMode;
    query.ID = m_dropPending.Start(query.Mode, query.Version);
    query.Offset = offset;
    if (detail)
        query.SetSelection(m_dropSelection);
    else
        strncpy_s(query.Text, m_dropQuery, _TRUNCATE);
    if (query.Mode == drop_list::Items && query.Text[0]) {
        const auto key=drop_search::Key(query.Text);
        for(unsigned int id=1;id<6500;++id) {
            if(drop_search::Key(g_pItemList[id].Name).find(key)!=std::string::npos || std::to_string(id)==key)
                query.Items[id/8]|=1u<<(id%8);
        }
    }
    m_dropRequestTime=now;m_dropOffset=offset;
    if (!SendOneMessage(reinterpret_cast<char*>(&query), sizeof(query))) {
        m_dropPending.Reset();
        SetDropSearchFeedback(281, "Server did not answer. Search again.");
    }
}

int TMFieldScene::DropSearchControl(unsigned int id) {
    if(!IsDropSearchVisible()) return 1;
    if (id >= DropFirstRowControl && id <= DropLastControl) {
        const auto row = id - DropFirstRowControl;
        if (!m_dropSelection && m_dropCatalogSelections[row]) {
            m_dropSelection = m_dropCatalogSelections[row];
            strncpy_s(m_dropSelectionName, Caption(m_dropCatalogRows[row])->GetText(), _TRUNCATE);
            m_dropCatalogOffset = m_dropOffset;
            ReleaseEdit(m_pControlContainer, m_dropSearchEdit);
            SearchDrops(0);
        }
        return 1;
    }
    switch (id) {
    case DropBase+1:
    case DropBase+2:
        m_dropMode = id == DropBase+1 ? drop_list::Monsters : drop_list::Items;
        SearchDropCatalog();
        break;
    case SearchEdit:
    case SearchButton:
        if (m_dropSelection) SearchDrops(m_dropOffset);
        else SearchDropCatalog();
        break;
    case Previous:
        if (m_dropOffset >= drop_list::PageSize) SearchDrops(m_dropOffset - drop_list::PageSize);
        break;
    case Next:
        if (m_dropOffset + drop_list::PageSize < m_dropTotal) SearchDrops(m_dropOffset + drop_list::PageSize);
        break;
    case Back:
        if (m_dropSelection) {
            m_dropSelection = 0;
            m_dropSearchEdit->SetText(m_dropQuery);
            SearchDrops(m_dropCatalogOffset);
        }
        break;
    }
    return 1;
}

void TMFieldScene::UpdateDropSearch() {
    if(m_dropDeferred && (!m_dropRequestTime || timeGetTime()-m_dropRequestTime>=300))
        SearchDrops(m_dropDeferredOffset);
    if(m_dropPending.IsPending() && m_dropRequestTime && timeGetTime()-m_dropRequestTime>7000) {
        m_dropPending.Reset();m_dropRequestTime=0;
        if(m_dropSearchStatus && m_pDropListPanel && m_pDropListPanel->IsVisible()) {
            SetDropSearchFeedback(281,"Server did not answer. Search again.");
            if(m_dropSearchBonus) m_dropSearchBonus->SetText(Text(289,"Drop bonus unavailable."),0);
        }
    }
}

int TMFieldScene::OnDropSearchResult(const void* bytes,unsigned int size) {
    drop_list::Result result{};
    if(!drop_list::Parse(bytes,size,result) || !IsDropSearchVisible() ||
        !m_dropPending.Consume(result)) return 0;
    m_dropOffset = result.Offset;
    m_dropTotal = result.Total;
    if(result.Status) {
        SetDropSearchFeedback(280,"Search again in a moment.");
        if(m_dropSearchBonus) m_dropSearchBonus->SetText(Text(289,"Drop bonus unavailable."),0);
        return 1;
    }
    if(m_dropSearchBonus) {
        char bonus[96]{};
        bounded_text::Format(bonus, "%s %+d%%", Text(287, "Drop bonus:"), result.Bonus);
        m_dropSearchBonus->SetText(bonus,0);
    }
    const bool detail = m_dropSelection != 0;
    for (unsigned int i = 0; i < result.Count; ++i) {
        const auto& row = result.Rows[i];
        char name[64]{};
        if (result.Mode == drop_list::Items || result.Mode == drop_list::MonsterDrops)
            ItemCaption(row.Item, name);
        else
            strncpy_s(name, row.Monster, _TRUNCATE);
        if (!detail) {
            m_dropCatalogSelections[i] = result.Mode == drop_list::Monsters ? row.MonsterSelection() : row.Item;
            if (result.Mode == drop_list::Items && g_pItemList[row.Item].Name[0]) {
                char namedID[64]{};
                sprintf_s(namedID, "%.53s (#%u)", name, static_cast<unsigned int>(row.Item));
                strncpy_s(name, namedID, _TRUNCATE);
            }
            Caption(m_dropCatalogRows[i])->SetText(name, 0);
            ButtonState(m_dropCatalogRows[i], true);
            m_dropCatalogRows[i]->SetVisible(1);
            continue;
        }
        if (row.Flags & 8u) {
            char area[64]{};
            _snprintf_s(area, _TRUNCATE, "%s %s", name, Text(338, "(area reward)"));
            strncpy_s(name, area, _TRUNCATE);
        } else if (row.Flags & 6u) {
            strncat_s(name, " *", _TRUNCATE);
        }
        m_dropSearchRows[i][0]->SetText(name, 0);
        char chance[32]{};sprintf_s(chance,"%.5g%%",100.0*row.Base/drop_list::ChanceScale);
        m_dropSearchRows[i][1]->SetText(chance,0);
        sprintf_s(chance,"%.5g%%",100.0*row.Current/drop_list::ChanceScale);
        m_dropSearchRows[i][2]->SetText(chance,0);
    }
    char status[128]{};
    if (!result.Count) {
        if (detail) SetDropSearchFeedback(337, "No drops for this selection. Go back and choose again.");
        else SetDropSearchFeedback(279, "No results. Check the search term and selected tab.");
    }
    else {
        if(m_dropSearchMessage) m_dropSearchMessage->SetVisible(0);
        sprintf_s(status,"%u-%u / %u",result.Offset+1,result.Offset+result.Count,result.Total);
        m_dropSearchStatus->SetText(status,0);
    }
    ButtonState(static_cast<SButton*>(m_pControlContainer->FindControl(Previous)),result.Count>0 && result.Offset>0);
    ButtonState(static_cast<SButton*>(m_pControlContainer->FindControl(Next)),result.Count>0 && result.Offset+result.Count<result.Total);
    return 1;
}
