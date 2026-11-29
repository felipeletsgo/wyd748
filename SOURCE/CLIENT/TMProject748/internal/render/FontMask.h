#pragma once

#include <cstddef>
#include <cstdint>
#include <limits>

namespace font_mask {
inline bool ValidMaskDimensions(int width, int bitmapHeight, int rows)
{
    return width > 0 && bitmapHeight > 0 && rows > 0 && rows <= bitmapHeight &&
        static_cast<std::size_t>(width) <=
            (std::numeric_limits<std::size_t>::max)() / sizeof(std::uint32_t) / static_cast<std::size_t>(rows);
}

constexpr std::uint32_t AlphaNibble(std::uint32_t bitmapPixel)
{
    return (bitmapPixel & 0xffu) >> 4;
}
}
