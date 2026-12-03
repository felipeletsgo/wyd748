#pragma once

#include "../../../platform/windows/RenderMath.h"

#include <algorithm>
#include <cmath>

namespace effect_visibility {
inline float FieldDepth(float fogEnd, float sightLength)
{
    // Keep the previous billboard reach in short-fog areas. Follow the
    // renderer's zoom-adjusted fog depth in areas with a longer view.
    return (std::max)(45.0f, fogEnd + sightLength - 15.0f);
}

inline bool IntersectsView(const WydVECTOR3& position, float radius, const WydMATRIX& view,
    const WydMATRIX& projection, float farDepth)
{
    if (projection._11 <= 0.0f || projection._22 <= 0.0f)
        return true;
    const auto [x, y, z] = position;
    const float depth = x * view._13 + y * view._23 + z * view._33 + view._43;
    if (depth + radius < 0.0f || depth - radius > farDepth)
        return false;

    const float right = x * view._11 + y * view._21 + z * view._31 + view._41;
    const float up = x * view._12 + y * view._22 + z * view._32 + view._42;
    // A conservative box around the effect in view space also keeps quads
    // and particles whose centers are just outside a side plane.
    const float extent = depth + radius;
    return (std::abs(right) - radius) * projection._11 <= extent &&
        (std::abs(up) - radius) * projection._22 <= extent;
}

bool InFieldView(const WydVECTOR3& position, float radius);
}
