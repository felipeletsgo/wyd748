#pragma once

#include <array>
#include <cstddef>

namespace legacy_d_weapon_visuals
{
    struct Alias
    {
        std::size_t itemIndex;
        std::size_t visualIndex;
    };

    // These D-grade records keep their own gameplay data, but the 7.48 table
    // leaves their mesh at zero. Reuse the matching standard weapon artwork.
    inline constexpr std::array<Alias, 6> Aliases{{
        { 2103, 870 },  // Bhopal Sword -> mesh 36
        { 2106, 911 },  // Kaladbolg -> mesh 38
        { 2113, 810 },  // Slayer Hammer -> mesh 31
        { 2116, 936 },  // Mjollnir -> mesh 39
        { 2123, 825 },  // Heaven's Bow -> mesh 32
        { 2133, 840 },  // Talon of Dragon -> mesh 34
    }};

    template <typename ItemRow>
    std::size_t Apply(ItemRow* items, const std::size_t itemCount) noexcept
    {
        if (items == nullptr)
            return 0;

        std::size_t applied = 0;
        for (const Alias& alias : Aliases)
        {
            if (alias.itemIndex >= itemCount || alias.visualIndex >= itemCount)
                continue;

            auto& item = items[alias.itemIndex];
            const auto& visual = items[alias.visualIndex];
            // Keep any later table correction and every gameplay field intact.
            if (item.nIndexMesh != 0 || visual.nIndexMesh <= 0)
                continue;

            item.nIndexMesh = visual.nIndexMesh;
            item.nIndexTexture = visual.nIndexTexture;
            ++applied;
        }
        return applied;
    }
}
