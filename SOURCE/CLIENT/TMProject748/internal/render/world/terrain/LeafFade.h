#pragma once

namespace leaf_fade {
// The native limits are 20, 28 and 30. They end near the actor at the field camera distance.
inline constexpr float StartDistanceSquared = 48.0f * 48.0f;
inline constexpr float EndDistanceSquared = 64.0f * 64.0f;
inline constexpr float CullDistanceSquared = 68.0f * 68.0f;

struct Fade {
    float opacity;
    bool modulateTextureAlpha;
};

constexpr Fade Evaluate(float distanceSquared)
{
    if (distanceSquared <= StartDistanceSquared)
        return {1.0f, false};
    return {1.0f - (distanceSquared - StartDistanceSquared) / (EndDistanceSquared - StartDistanceSquared), true};
}
}
