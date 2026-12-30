#pragma once

#include "../wire/CargoSlotLimits.h"

namespace item_shortcuts
{
enum class Action { None, ReservePress, Equipment, Warehouse };

// Win32 mouse messages and modifier bits, kept independent of Win32 headers.
constexpr Action Resolve(unsigned int message, unsigned int keys, bool inside,
    bool emptyCursor, bool storageGrid, bool equipmentGrid, bool warehouseOpen)
{
    if (!inside || !emptyCursor || (!storageGrid && !equipmentGrid))
        return Action::None;
    const bool ctrl = (keys & 8u) != 0;
    const bool shift = (keys & 4u) != 0;
    if (message == 0x204 && (ctrl || shift))
        return Action::ReservePress;
    if (ctrl && !shift && warehouseOpen && storageGrid && message == 0x201)
        return Action::ReservePress;
    if (ctrl && !shift && warehouseOpen && storageGrid && message == 0x202)
        return Action::Warehouse;
    if (message != 0x205)
        return Action::None;
    if (ctrl)
        return Action::Equipment;
    if (shift && warehouseOpen && storageGrid)
        return Action::Warehouse;
    return Action::None;
}

constexpr bool ValidSlot(int type, int slot)
{
    return slot >= 0 && ((type == 0 && slot > 0 && slot < 16) ||
        (type == 1 && slot < 63) || (type == 2 && slot < kPlayerCargoSlotCount));
}

// Equipment slot of a Ctrl right click, or -1 when the hands refuse the weapon.
// The masks are EF_POS values: bit N is slot N, 192 fits either hand.
constexpr int QuickEquipSlot(unsigned int mask, unsigned int leftMask, unsigned int rightMask)
{
    int slot = 0;
    for (unsigned int rest = mask / 2; rest; rest /= 2)
        ++slot;
    if (mask < 64 || mask > 192)
        return slot;
    if (leftMask == 192 && rightMask == 192 && mask != 128 && mask != 192)
        return -1;
    if (leftMask == 64 && ((rightMask == 128 && mask != 128) || mask == 192))
        return 6;
    return rightMask == 128 && mask == 192 ? 6 : slot;
}

// Items without a native route that a right click uses.
constexpr bool UsedByRightClick(int type, int index)
{
    struct Range { int first, last; };
    constexpr Range types[] = {
        {1, 1}, {6, 8}, {10, 10}, {12, 12}, {15, 15}, {18, 28}, {30, 36}, {40, 58}, {60, 89}, {131, 138}, {140, 140},
        {161, 168}, {170, 178}, {184, 185}, {188, 189}, {191, 194}, {197, 198}, {200, 206}, {208, 208}, {210, 210}
    };
    constexpr Range items[] = {
        {241, 241}, {415, 415}, {473, 473}, {489, 489}, {646, 647}, {679, 679}, {1773, 1773}, {1777, 1779},
        {3020, 3026}, {3200, 3299}, {3378, 3378}, {3445, 3448}, {3451, 3454}, {3457, 3459}, {3473, 3473},
        {3475, 3475}, {3478, 3480}, {4014, 4014}, {4030, 4031}, {4044, 4049}, {4146, 4149}, {4900, 4915},
        {5137, 5137}, {5338, 5338}, {5453, 5454}
    };
    for (const auto& range : types)
        if (type >= range.first && type <= range.last)
            return true;
    for (const auto& range : items)
        if (index >= range.first && index <= range.last)
            return true;
    return false;
}

// Container dispatch uses parent-relative coordinates and ignores hidden trees.
template <typename Control>
bool VisibleHit(Control* control, int x, int y)
{
    if (!control)
        return false;
    const auto width = control->m_nWidth;
    const auto height = control->m_nHeight;
    int left = 0;
    int top = 0;
    for (auto* current = control; current;
        current = static_cast<Control*>(current->m_pTop))
    {
        if (!current->m_bVisible || current->m_cDeleted)
            return false;
        left += static_cast<int>(current->m_nPosX);
        top += static_cast<int>(current->m_nPosY);
    }
    return x >= left && y >= top && x < left + width && y < top + height;
}
}
