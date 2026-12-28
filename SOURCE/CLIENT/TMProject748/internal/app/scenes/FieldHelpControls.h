#pragma once
#include "SControl.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../ui/FieldCaptionLayout.h"

namespace field_help {
constexpr int PartyTab = 5, GuildTab = 6, DropTab = 7;
constexpr unsigned int PartyTabButton = 0x7F430001u, DropTabButton = 0x7F430002u,
    GuildTabButton = 0x7F430003u;
constexpr unsigned int PartyBase = 0x7F431000u, DropBase = 0x7F410000u;
constexpr unsigned int PartyLastControl = PartyBase + 17;
constexpr unsigned int GuildBase = 0x7F432000u, GuildLastControl = GuildBase + 13;
constexpr unsigned int DropFirstRowControl = DropBase + 8;
constexpr unsigned int DropLastControl = DropFirstRowControl + 9;
constexpr float PageX = 14.0f, PageY = 52.0f, PageWidth = 464.0f, PageHeight = 328.0f;
constexpr unsigned int Gold = 0xFFFFFFAAu, TextWhite = 0xFFFFFFFFu;
constexpr unsigned int ListShade = 0xA0141820u, SecondaryText = 0xFFCCD0D5u;

class PageButton final : public SButton {
public:
    using SButton::SButton;

    void SetState(bool enabled, bool selected) {
        SetEnable(enabled);
        SetSelected(selected);
        m_dwColor = m_GCPanel.dwColor = selected ? 0x90605A35u : 0x503A3935u;
        static_cast<SText*>(m_pDown)->SetTextColor(!enabled ? 0xFF777777u : selected ? Gold : TextWhite);
        Update();
    }
};

inline char* Text(int row, const char* fallback) {
    return const_cast<char*>(ui_text::RowOr(g_UIString, row, fallback));
}

inline SText* Label(SPanel* parent, const char* text, float x, float y, float width,
    unsigned int color = TextWhite) {
    auto label = new SText(-1, text, color, x, y, width, 16, 0, 0, 0, SText::TEXT_ALIGN_NOMARGINE);
    label->m_bSelectEnable = 0;
    parent->AddChild(label);
    return label;
}

inline SButton* Button(SPanel* parent, SControlContainer* container, unsigned int id,
    const char* text, float x, float y, float width, float height = 20) {
    auto button = new PageButton(-2, x, y, width, height, 0x503A3935u, 1, nullptr);
    button->SetControlID(id);
    button->SetEventListener(container);
    parent->AddChild(button);
    auto label = Label(button, text, 0, (height - 16) * 0.5f, width);
    label->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
    return button;
}

inline void ButtonState(SButton* button, bool enabled, bool selected = false) {
    static_cast<PageButton*>(button)->SetState(enabled, selected);
}

inline void AttachPage(SPanel* helper, SPanel* page, SControlContainer* container) {
    helper->AddChild(page);
    if (auto frame = container->FindControl(6055); frame && frame->m_pTop == helper)
        frame->SetNextNode(page);
}

// A list row with a name and two optional columns.
class ListRow final : public SListBoxItem {
public:
    ListRow(const char* name, unsigned int color, float width, float height,
        const char* second = "", float secondX = 0, const char* third = "", float thirdX = 0)
        : SListBoxItem(name, color, 0, 0, *second ? secondX : width, height, 0, 0, 1, TEXT_ALIGN_LEFT),
          m_selection(-2, 0, 0, width, height, 0xC0927335u, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH),
          m_second(-1, second, color, secondX, 0, thirdX - secondX, height, 0, 0, 1, TEXT_ALIGN_NOMARGINE),
          m_third(-1, third, color, thirdX, 0, width - thirdX, height, 0, 0, 1, TEXT_ALIGN_NOMARGINE) {
        m_bBGColor = 1;
        SetControlID(field_caption_layout::PartyRowCaption);
        m_second.SetControlID(field_caption_layout::PartyRowCaption);
        m_third.SetControlID(field_caption_layout::PartyRowCaption);
    }

    void FrameMove2(stGeomList* drawList, TMVector2 position, int layer, int selected) override {
        if (selected) m_selection.FrameMove2(drawList, position, layer, 0);
        SListBoxItem::FrameMove2(drawList, position, layer, 0);
        if (m_second.GetText()[0]) {
            m_second.FrameMove2(drawList, position, layer, 0);
            m_third.FrameMove2(drawList, position, layer, 0);
        }
    }

private:
    SPanel m_selection;
    SText m_second, m_third;
};

inline SListBox* List(SPanel* parent, SControlContainer* container, unsigned int id, int count,
    float x, float y, float width, float rowHeight) {
    auto box = new SListBox(-2, count, count, x, y, width, rowHeight * count, ListShade,
        RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, 1, 0, 0);
    box->SetControlID(id);
    box->SetEventListener(container);
    parent->AddChild(box);
    return box;
}

inline void ReleaseEdit(SControlContainer* container, SEditableText* edit) {
    if (edit && container->m_pFocusControl == edit) {
        edit->SetFocused(0);
        container->m_pFocusControl = nullptr;
    }
}
}
