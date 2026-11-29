#pragma once

namespace leaf_fade {
inline constexpr float StartDistanceSquared = 20.0f * 20.0f;
inline constexpr float EndDistanceSquared = 28.0f * 28.0f;
inline constexpr float CullDistanceSquared = 30.0f * 30.0f;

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
