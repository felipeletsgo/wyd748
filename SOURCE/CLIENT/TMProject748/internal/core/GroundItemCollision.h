#pragma once

namespace ground_item_collision {
// Open fixtures restore the terrain sample, not absolute sea level. The
// immutable window must be captured before any fixture masks are applied.
inline int ApplyMask(const int (&mask)[6][6], int worldX, int worldY,
    char* heights, const char* baseHeights, int originX, int originY,
    int width, int height, int maskHeight)
{
    if (!heights || width < 3 || height < 3)
        return 0;

    const long long left = static_cast<long long>(worldX) - originX - 2;
    const long long top = static_cast<long long>(worldY) - originY - 2;
    for (int y = 0; y < 6; ++y)
    {
        const long long localY = top + y;
        if (localY < 1 || localY >= height - 1)
            continue;

        for (int x = 0; x < 6; ++x)
        {
            const long long localX = left + x;
            if (localX >= 1 && localX < width - 1 && mask[y][x])
            {
                const auto offset = localX + width * localY;
                heights[offset] = maskHeight == 0 && baseHeights
                    ? baseHeights[offset] : static_cast<char>(maskHeight);
            }
        }
    }
    return 1;
}
}
