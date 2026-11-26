#pragma once
#include "SControl.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "../../application/SceneSafetyPolicy.h"

namespace field_help {
constexpr int PartyTab = 5, DropTab = 6;
constexpr unsigned int PartyTabButton = 0x7F430001u, DropTabButton = 0x7F430002u;
constexpr unsigned int PartyBase = 0x7F431000u, DropBase = 0x7F410000u;
constexpr unsigned int PartyLastControl = PartyBase + 17;
constexpr unsigned int DropFirstRowControl = DropBase + 8;
constexpr unsigned int DropLastControl = DropFirstRowControl + 9;
constexpr float PageX = 14.0f, PageY = 52.0f, PageWidth = 464.0f, PageHeight = 328.0f;
constexpr unsigned int Gold = 0xFFFFFFAAu, TextWhite = 0xFFFFFFFFu;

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

inline void ReleaseEdit(SControlContainer* container, SEditableText* edit) {
    if (edit && container->m_pFocusControl == edit) {
        edit->SetFocused(0);
        container->m_pFocusControl = nullptr;
    }
}
}
