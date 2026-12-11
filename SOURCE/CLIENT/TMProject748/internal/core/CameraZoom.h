#pragma once

#include <algorithm>
#include <cmath>

namespace camera_zoom {
inline constexpr float LegacyDistance = 20.0f;
inline constexpr float FieldDefaultDistance = 22.0f;
inline constexpr float FieldMaximumDistance = 24.0f;
inline constexpr float OutdoorFogStartExtension = 24.0f;
inline constexpr float OutdoorFogEndExtension = 32.0f;
inline constexpr float OutdoorFarClip = 115.0f;
inline constexpr int OutdoorGroundRadius = 38;
inline constexpr int OutdoorPrefetchDistance = 64;

// Ground tiles span two world units. Extend ground-picking bounds only
// beyond the previous camera limit, with at most two additional tile rings.
inline int GroundTilePadding(float distance)
{
    if (!(distance > LegacyDistance))
        return 0;
    if (distance >= FieldMaximumDistance)
        distance = FieldMaximumDistance;
    return static_cast<int>(std::ceil((distance - LegacyDistance) / 2.0f));
}

// A shallow view needs a wider drawing window than the click search.
inline int GroundRenderPadding(float distance)
{
    return 4 * GroundTilePadding(distance);
}

inline int GroundPrefetchDistance(int legacyDistance, float distance, bool outdoors)
{
    const int rings = GroundTilePadding(distance);
    const int zoomDistance = rings == 0 ? legacyDistance : (std::max)(legacyDistance, 24 + 6 * rings);
    return outdoors ? (std::max)(zoomDistance, OutdoorPrefetchDistance) : zoomDistance;
}
}
