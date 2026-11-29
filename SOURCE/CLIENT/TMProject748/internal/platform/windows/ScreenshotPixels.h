#pragma once

#include <cstdint>

namespace screenshot_pixels {
// Convert a row of DXGI readback pixels for the WIC JPEG encoder.
inline bool RowToBgr24(const std::uint8_t* source, std::uint32_t width, std::uint8_t* destination)
{
    if (!source || !destination) return false;
    for (std::uint32_t x = 0; x < width; ++x, source += 4, destination += 3) {
        destination[0] = source[0];
        destination[1] = source[1];
        destination[2] = source[2];
    }
    return true;
}
}
