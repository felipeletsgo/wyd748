#pragma once

namespace effect_bounds
{
// Returns index when it selects one of count table rows, otherwise fallback.
constexpr int RowOr(int index, int count, int fallback)
{
    return index >= 0 && index < count ? index : fallback;
}
}

namespace effect_spark
{
constexpr int kMaxSparks = 5;

// Size of the random bend of a joint. The bend is smaller near the end.
constexpr float BendGrade(int remaining)
{
    const float grade = static_cast<float>(remaining) * 0.15f;
    return grade > 0.3f ? 0.5f : grade;
}

// Clamps the requested spark count to the fixed child arrays.
constexpr int ClampCount(int requested)
{
    return requested < 0 ? 0 : (requested > kMaxSparks ? kMaxSparks : requested);
}

// The parent must expire no later than its children: it moves them every
// frame through raw pointers. Zero keeps both infinite.
constexpr unsigned int ParentLifetime(unsigned int childLifetime)
{
    return childLifetime > 100 ? childLifetime - 100 : childLifetime;
}
}

namespace shade_mask
{
constexpr int kSize = 128;

constexpr bool Contains(int x, int y)
{
    return x >= 0 && x < kSize && y >= 0 && y < kSize;
}

// Reads the terrain mask height under a shade owner. A high cell (>= 11)
// takes the first lower neighbor (< 10) in +y, -y, +x, -x order. Returns
// false for a sample outside this block; neighbors outside it are skipped.
inline bool Sample(const char (*mask)[kSize], int x, int y, int& height)
{
    if (!mask || !Contains(x, y))
        return false;

    int value = mask[y][x];
    if (value >= 11)
    {
        constexpr int dx[4] = { 0, 0, 1, -1 };
        constexpr int dy[4] = { 1, -1, 0, 0 };
        for (int i = 0; i < 4; ++i)
        {
            const int nx = x + dx[i];
            const int ny = y + dy[i];
            if (Contains(nx, ny) && mask[ny][nx] < 10)
            {
                value = mask[ny][nx];
                break;
            }
        }
    }
    height = value;
    return true;
}
}
