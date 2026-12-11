#pragma once

#include <cstddef>
#include <cstring>

// Bounded copy of a source surface region into a dynamic destination surface.
// Each surface uses its own row pitch and dimensions.
namespace texture_region_copy
{
    struct Plan
    {
        bool valid = false;
        int width = 0;
        int height = 0;
        int destX = 0;
        int destY = 0;
        int srcX = 0;
        int srcY = 0;
        int scale = 1;
    };

    // Destination coordinates and size are already in destination pixels.
    // Source row = scale * (row + srcY); source column = scale * column + srcX,
    // matching the legacy half-resolution sampling.
    inline Plan Build(int destWidth, int destHeight, int srcWidth, int srcHeight,
        int destX, int destY, int srcX, int srcY, int width, int height, int scale)
    {
        Plan plan;
        if (scale != 1 && scale != 2) return plan;
        if (destWidth <= 0 || destHeight <= 0 || srcWidth <= 0 || srcHeight <= 0) return plan;
        if (destX < 0 || destY < 0 || destX >= destWidth || destY >= destHeight) return plan;
        if (srcX < 0 || srcY < 0 || srcX >= srcWidth) return plan;
        if (static_cast<long long>(srcY) * scale >= srcHeight) return plan;
        if (width <= 0 || height <= 0) return plan;

        long long maxWidth = static_cast<long long>(destWidth) - destX;
        long long maxHeight = static_cast<long long>(destHeight) - destY;
        const long long srcColumns = (static_cast<long long>(srcWidth) - 1 - srcX) / scale + 1;
        const long long srcRows = (static_cast<long long>(srcHeight) - 1) / scale - srcY + 1;
        if (srcColumns < maxWidth) maxWidth = srcColumns;
        if (srcRows < maxHeight) maxHeight = srcRows;
        if (maxWidth <= 0 || maxHeight <= 0) return plan;

        plan.width = width < maxWidth ? width : static_cast<int>(maxWidth);
        plan.height = height < maxHeight ? height : static_cast<int>(maxHeight);
        plan.destX = destX;
        plan.destY = destY;
        plan.srcX = srcX;
        plan.srcY = srcY;
        plan.scale = scale;
        plan.valid = true;
        return plan;
    }

    inline void Copy(const Plan& plan, int bytesPerPixel,
        const unsigned char* src, int srcPitch, unsigned char* dest, int destPitch)
    {
        if (!plan.valid || !src || !dest || bytesPerPixel <= 0) return;
        for (int row = 0; row < plan.height; ++row)
        {
            const unsigned char* srcRow = src + static_cast<std::size_t>(srcPitch) *
                static_cast<std::size_t>(plan.scale * (row + plan.srcY));
            unsigned char* destRow = dest + static_cast<std::size_t>(destPitch) *
                static_cast<std::size_t>(row + plan.destY) +
                static_cast<std::size_t>(plan.destX) * bytesPerPixel;
            if (plan.scale == 1)
            {
                std::memcpy(destRow, srcRow + static_cast<std::size_t>(plan.srcX) * bytesPerPixel,
                    static_cast<std::size_t>(plan.width) * bytesPerPixel);
                continue;
            }
            for (int column = 0; column < plan.width; ++column)
            {
                std::memcpy(destRow + static_cast<std::size_t>(column) * bytesPerPixel,
                    srcRow + static_cast<std::size_t>(plan.scale * column + plan.srcX) * bytesPerPixel,
                    static_cast<std::size_t>(bytesPerPixel));
            }
        }
    }
}
