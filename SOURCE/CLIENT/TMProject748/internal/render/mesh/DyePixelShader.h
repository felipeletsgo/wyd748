#pragma once

namespace dye_pixel_shader
{
// Reflection adds at most 90% of the silver highlight in the mask's brightest
// areas; diffuse dyed armor remains underneath. Strength: +1 3.2%, +5 20%,
// +9 43.2%, +15 90%; preserve +13..+15.
inline float SheenStrength(int refinement)
{
    if (refinement < 0) refinement = 0;
    if (refinement > 15) refinement = 15;
    const float level = refinement / 15.0f;
    return 0.90f * level * (0.5f + 0.5f * level);
}

constexpr float LightWeight(short legend)
{
    return legend == 120 ? 1.0f / 12.0f : 1.0f / 6.0f;
}
}
