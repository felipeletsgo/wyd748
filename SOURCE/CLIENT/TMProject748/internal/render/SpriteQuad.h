#pragma once

#include <array>
#include <cmath>
#include <cstdint>

namespace sprite_quad {
struct Source {
    std::int32_t left, top, right, bottom;
};

struct Placement {
    float x, y, scaleX, scaleY, centerX, centerY, angle;
};

struct Corner {
    float x, y, u, v;
};

using Quad = std::array<Corner, 4>;

inline Quad Build(const Source& source, const Placement& placement, unsigned textureWidth, unsigned textureHeight)
{
    const float cosine = std::cos(placement.angle);
    const float sine = std::sin(placement.angle);
    const auto corner = [&](std::int32_t u, std::int32_t v) -> Corner {
        const float x = (u - source.left) * placement.scaleX - placement.centerX;
        const float y = (v - source.top) * placement.scaleY - placement.centerY;
        return {placement.x + placement.centerX + x * cosine + y * sine,
            placement.y + placement.centerY - x * sine + y * cosine,
            static_cast<float>(u) / textureWidth, static_cast<float>(v) / textureHeight};
    };
    return {corner(source.left, source.top), corner(source.right, source.top),
        corner(source.left, source.bottom), corner(source.right, source.bottom)};
}
}
