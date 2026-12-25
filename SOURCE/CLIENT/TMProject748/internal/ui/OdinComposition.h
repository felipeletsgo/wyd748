#pragma once

namespace odin_composition {
// The server validates Blessed Refinement after it receives the combine
// intent. Keep this client precheck permissive for its supported recipe.
template<class Item>
inline bool AcceptsBlessedRefinementRecipe(const Item (&items)[8], int targetLevel)
{
    if (items[0].sIndex != 4043 || items[1].sIndex != 4043 ||
        items[2].sIndex <= 0 || items[7].sIndex != 0 || targetLevel < 11 || targetLevel > 14)
        return false;
    for (int slot = 3; slot <= 6; ++slot)
        if (items[slot].sIndex != 0 && items[slot].sIndex != 3338)
            return false;
    return true;
}

// Existing server recipes share the two Locked Seals and Magic's Seal.
// Only the level-40 unlock uses these four ordered runes; cape composition
// retains its four Laktorerium Powders. The eighth wire slot stays empty.
template<class Item>
inline bool AcceptsSealRecipe(const Item (&items)[8])
{
    if (items[0].sIndex != 4127 || items[1].sIndex != 4127 ||
        items[2].sIndex != 5135 || items[7].sIndex != 0)
        return false;
    constexpr int runes[] = {5113, 5129, 5112, 5110};
    bool cape = true;
    bool unlock = true;
    for (int slot = 3; slot < 7; ++slot) {
        cape = cape && items[slot].sIndex == 413;
        unlock = unlock && items[slot].sIndex == runes[slot - 3];
    }
    return cape || unlock;
}

enum class MixQuantityMode { Odin, Ehre };

inline bool IsRuneIndex(int itemIndex)
{
    return itemIndex >= 5110 && itemIndex <= 5133;
}

// The server spends one unit from each staged stack. Refuse only an ambiguous
// quantity, or a powder package below ten units.
template<class Item>
inline bool AcceptsItemQuantity(const Item& item, bool requireAtLeastTen)
{
    int amountPairs = 0;
    int amount = 0;
    for (const auto& effect : item.stEffect) {
        if (effect.cEffect == 61) {
            ++amountPairs;
            amount = static_cast<int>(effect.cValue);
        }
    }
    if (amountPairs > 1)
        return false;
    if (requireAtLeastTen)
        return amountPairs == 1 && amount >= 10;
    return amountPairs == 0 || amount >= 1;
}

template<class Item>
inline bool IsStack(const Item& item)
{
    for (const auto& effect : item.stEffect)
        if (effect.cEffect == 61 && effect.cValue > 1)
            return true;
    return false;
}

// Validate mix slot quantities before queuing the packet.
template<class Item>
inline bool AcceptsMixQuantities(const Item (&items)[8], MixQuantityMode mode)
{
    const bool isBlessedOdin = mode == MixQuantityMode::Odin &&
        items[0].sIndex == 4043 && items[1].sIndex == 4043;
    const bool isEhreRunePowder = mode == MixQuantityMode::Ehre &&
        IsRuneIndex(items[0].sIndex) && IsRuneIndex(items[1].sIndex) &&
        items[2].sIndex == 413;
    for (int slot = 0; slot < 8; ++slot) {
        if (items[slot].sIndex <= 0)
            continue;
        if (isBlessedOdin && slot == 2)
            continue;
        // The purified item is a target. A stack of targets is refused.
        if (mode == MixQuantityMode::Ehre && slot == 2 &&
            (items[slot].sIndex == 3338 || items[slot].sIndex == 633) && IsStack(items[slot]))
            return false;
        if (!AcceptsItemQuantity(items[slot], isEhreRunePowder && slot == 2))
            return false;
    }
    return true;
}
}
