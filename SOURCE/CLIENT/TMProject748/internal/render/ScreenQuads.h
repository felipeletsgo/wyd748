#pragma once

#include <array>

namespace screen_quads {
struct Corner {
    float x, y, u, v;
};

// Preserve the winding and diagonal of the game's four-vertex fans.
using Quad = std::array<Corner, 4>;
inline constexpr std::array<unsigned, 6> TriangleCorners = {0, 1, 2, 0, 2, 3};
// Leave space for the experience symbol, sign, and all ten uint32 digits.
inline constexpr unsigned MaxDamageGlyphs = 12;

struct DamageGlyph {
    float sourceX, sourceY, width, height;
    float centerX, centerY;
};

inline Quad Rectangle(float x, float y, float width, float height, float u = 0, float v = 0)
{
    return {{{x, y, 0, 0}, {x + width, y, u, 0},
        {x + width, y + height, u, v}, {x, y + height, 0, v}}};
}

inline Quad Font(float sx, float sy, float width, float height, float x, float y,
    float scaleX, float scaleY, float textureWidth, float textureHeight)
{
    const float right = width * scaleX + x;
    const float bottom = height * scaleY + y;
    const float u0 = sx / textureWidth;
    const float u1 = ((sx + width) + 0.5f) / textureWidth;
    const float v1 = ((sy + height) + 0.5f) / textureHeight;
    return {{{x, y, u0, sy / textureHeight}, {right, y, u1, (sy + 0.5f) / textureHeight},
        {right, bottom, u1, v1}, {x, bottom, u0, v1}}};
}

inline Quad Damage(const DamageGlyph& glyph, float halfScale, float textureWidth, float textureHeight)
{
    const float halfWidth = glyph.width * halfScale;
    const float halfHeight = glyph.height * halfScale;
    const float left = glyph.centerX - halfWidth;
    const float right = halfWidth + glyph.centerX;
    const float top = glyph.centerY - halfHeight;
    const float bottom = halfHeight + glyph.centerY;
    const float u0 = glyph.sourceX / textureWidth;
    const float u1 = (glyph.sourceX + glyph.width) / textureWidth;
    const float v0 = glyph.sourceY / textureHeight;
    const float v1 = (glyph.sourceY + glyph.height) / textureHeight;
    return {{{left, top, u0, v0}, {right, top, u1, v0},
        {right, bottom, u1, v1}, {left, bottom, u0, v1}}};
}
}
