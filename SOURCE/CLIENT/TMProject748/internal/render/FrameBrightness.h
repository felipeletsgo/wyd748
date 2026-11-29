#pragma once

#include <algorithm>
#include <cstdint>

namespace frame_brightness
{
    constexpr int Neutral = 50;

    struct Pass
    {
        std::uint32_t color;
        bool boost;
    };

    // Multiply destination RGB by setting / 50. For values above one, add
    // the extra fraction times the destination color, with normal saturation.
    constexpr Pass ForSetting(int setting)
    {
        const int offset = std::clamp(setting, 0, 100) - Neutral;
        const auto fraction = static_cast<std::uint32_t>((255 * (offset < 0 ? -offset : offset) + 25) / 50);
        if (offset > 0)
            return {0xff000000u | (fraction * 0x00010101u), true};
        return {fraction << 24, false};
    }
}
