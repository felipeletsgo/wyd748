#pragma once

#include "../platform/windows/SingleLineTextLayout.h"
#include <algorithm>

namespace field_caption_layout {

constexpr unsigned int PartyRowCaption = 0x7F431080u;
constexpr unsigned int PortalRowCaption = 0x7F431081u;

struct Band {
    float left, right;
    bool centered;
};

// Native SText (0040268c) draws beyond decorative tabs and serialized text
// rectangles. Reserve actual text/value space, not the artwork's notch width.
inline bool IsBoundedCaption(unsigned int parent, unsigned int control)
{
    if (parent == 0x7F410000u || parent == 0x7F431000u || parent == 0x7F432000u)
        return true;
    if (parent == 513 && control >= 5768 && control <= 5785)
        return true;
    if (parent == 646 && (control == 665 || control == 666 || control == 6079 || control == 6080))
        return true;
    return (parent == 1905 && (control == 5786 || (control >= 5788 && control <= 5791))) ||
        (parent == 1889 && control >= 6050 && control <= 6052);
}

inline bool IsValueLabel(unsigned int parent, unsigned int control)
{
    return parent == 513 && control >= 5768 && control <= 5780;
}

// A one-pixel rectangle overlap with the next row is not a text collision.
// Native captions use sixteen-pixel rows, sometimes offset by one pixel.
inline bool SharesRow(const font_layout::Rectangle& text, const font_layout::Rectangle& other)
{
    const float distance = std::abs((text.y + text.height * 0.5f) -
        (other.y + other.height * 0.5f));
    return other.width > 0 && other.height > 0 &&
        distance < (std::min)(text.height, other.height) * 0.5f;
}

inline Band DrawingBounds(unsigned int parent, unsigned int control,
    const font_layout::Rectangle& text, float controlWidth,
    float leftPadding, float rightPadding, float uiScale)
{
    // This two-pixel inset is the minimum for long EN/PT mastery names before
    // the value text at x=154. SText keeps the native inset for shorter names.
    if (IsValueLabel(parent, control))
        leftPadding = 2.0f * uiScale;
    return {text.x + leftPadding, text.x + controlWidth - rightPadding, false};
}

} // namespace field_caption_layout
