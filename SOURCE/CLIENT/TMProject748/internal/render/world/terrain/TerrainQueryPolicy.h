#pragma once

#include "TerrainTileMapReader.h"
#include <cstdint>

// Pure decisions of TMGround queries and rendering. No device dependency.

namespace terrain_region
{
// Environment class from the native 7.48 ground setter FUN_0053277e.
constexpr int DungeonClass(int x, int y)
{
    if (y >= 26)
        return x >= 9 && x <= 15 ? 2 : 1;
    if (x >= 8 && x <= 12 && y >= 11 && y <= 14)
        return 3;
    if (x >= 2 && x <= 10 && y <= 4)
        return 4;
    if (x >= 26 && x <= 30 && y >= 8 && y <= 12)
        return 5;
    return 0;
}

// Classes 3 and 4 have their own tiles, but they use the open sky and its fog color.
constexpr bool HasOpenSky(int dungeonClass)
{
    return dungeonClass == 0 || dungeonClass == 3 || dungeonClass == 4;
}
}

namespace terrain_dungeon_material
{
constexpr int NoOverlay = -1;
enum class Surface { Plain, Lava, ScrollingOverlay, MatchingOverlay };

struct Tile {
    int front, overlay;
    Surface surface;

    bool BindsOverlay() const
    {
        return surface == Surface::ScrollingOverlay || surface == Surface::MatchingOverlay;
    }
};

constexpr bool SpecialsEnabled(int x, int y)
{
    return x < 26 || x > 30 || y < 8 || y > 12;
}

constexpr Tile Resolve(int front, bool specials, int previousOverlay)
{
    if (!specials) return {front, previousOverlay, Surface::Plain};
    // Lava scrolls the front texture. It leaves the previous overlay and UVs active.
    if (front == 170 || front == 171) return {front, previousOverlay, Surface::Lava};
    if (front == 38 || front == 39) return {front + 92, TerrainBackTextureBase + 88, Surface::ScrollingOverlay};
    if (front >= 62 && front <= 65) return {front % 2 + 130, front + TerrainBackTextureBase + 30, Surface::MatchingOverlay};
    return {front, NoOverlay, Surface::Plain};
}

constexpr void SetCoordinates(Surface surface, const float (&front)[2], int corner, std::uint32_t time,
    float& u, float& v, float& overlayU, float& overlayV)
{
    u = front[0];
    v = front[1];
    const float phase = static_cast<float>(time % 10000) / 10000.0f;
    if (surface == Surface::Lava)
        u += phase;
    else if (surface == Surface::ScrollingOverlay) {
        overlayU = static_cast<float>(corner / 2);
        overlayV = static_cast<float>(corner % 2) + phase;
    } else if (surface == Surface::MatchingOverlay) {
        overlayU = u;
        overlayV = v;
    }
}
}

namespace terrain_tile_samples
{
constexpr int kTilesPerSide = 64;
constexpr int kTileCount = kTilesPerSide * kTilesPerSide;
constexpr int kWidth = 2 * kTilesPerSide;

constexpr bool Contains(float x, float y)
{
    return x >= 0 && x < kWidth && y >= 0 && y < kWidth;
}

template<class Ground>
Ground* Owner(Ground* active, float x, float y)
{
    const auto owns = [=](Ground* field) {
        return field && Contains(x - field->m_vecOffset.x, y - field->m_vecOffset.y);
    };
    if (!active || owns(active)) return active;
    if (owns(active->m_pLeftGround)) return active->m_pLeftGround;
    if (owns(active->m_pRightGround)) return active->m_pRightGround;
    if (owns(active->m_pUpGround)) return active->m_pUpGround;
    if (owns(active->m_pDownGround)) return active->m_pDownGround;
    return nullptr;
}

inline bool LocalTile(float x, float y, int& column, int& row)
{
    if (!Contains(x, y))
        return false;
    column = static_cast<int>(x) / 2;
    row = static_cast<int>(y) / 2;
    return true;
}

inline void StampLeaf(char (&mask)[kWidth][kWidth], float x, float y)
{
    for (int dy = 0; dy < 2; ++dy)
        for (int dx = 0; dx < 2; ++dx)
            if (Contains(x + dx, y + dy))
                mask[static_cast<int>(y + dy)][static_cast<int>(x + dx)] = 1;
}


// Far tiles use two-tile quads anchored on odd tile coordinates.
// A zero step skips the other half of the far tiles.
constexpr int StepForAxis(int cameraTile, int coordinate)
{
    const int distance = cameraTile < coordinate ? coordinate - cameraTile : cameraTile - coordinate;
    const int cameraParity = cameraTile % 2 != 0 ? 1 : 0;
    if (distance <= 16 + cameraParity)
        return 1;
    return distance % 2 == cameraParity ? 0 : 2;
}

// Tile-map indices of the four corners of tile (x, y) for a quad that spans
// `tickX` by `tickY` tiles: i00 = (x, y), i10 = (x + tickX, y),
// i01 = (x, y + tickY), i11 = (x + tickX, y + tickY). A corner past the last
// row or column repeats that row or column, so the block edge is flat in
// each axis independently, including the (63, 63) corner (C-05, A25-03,
// A25-06). Returns false outside [0, 63] x [0, 63].
struct Quad
{
    int i00;
    int i10;
    int i01;
    int i11;
};

constexpr int Neighbor(int coordinate, int tick)
{
    const int next = coordinate + (tick > 0 ? tick : 0);
    return next < kTilesPerSide ? next : kTilesPerSide - 1;
}

constexpr bool Resolve(int x, int y, int tickX, int tickY, Quad& quad)
{
    if (x < 0 || y < 0 || x >= kTilesPerSide || y >= kTilesPerSide)
        return false;
    const int x1 = Neighbor(x, tickX);
    const int y1 = Neighbor(y, tickY);
    quad.i00 = x + y * kTilesPerSide;
    quad.i10 = x1 + y * kTilesPerSide;
    quad.i01 = x + y1 * kTilesPerSide;
    quad.i11 = x1 + y1 * kTilesPerSide;
    return true;
}
}

namespace terrain_quake
{
constexpr unsigned int kDurationMs = 2000;

// A quake moves the effect center; the ground block origin stays fixed.
template<class Ground, class Position>
void Start(Ground& ground, unsigned int now, const Position& center)
{
    ground.m_dwEffStart = now;
    ground.m_vecEffset = center;
}

// Vertical amplitude of the ground shake. The legacy expression subtracted
// 2000 in unsigned arithmetic, so the amplitude was about 1.7e7 instead of a
// damped -4 * height (A25-01). The elapsed time is a signed tick difference;
// a start slightly ahead of the frame time counts as elapsed 0. Returns false
// when no shake is active.
constexpr bool Amplitude(unsigned int now, unsigned int start, float effectHeight, float& amplitude)
{
    amplitude = 0.0f;
    if (start == 0)
        return false;
    int elapsed = static_cast<int>(now - start);
    if (elapsed >= static_cast<int>(kDurationMs))
        return false;
    if (elapsed < 0)
        elapsed = 0;
    amplitude = 4.0f * effectHeight * static_cast<float>(elapsed - static_cast<int>(kDurationMs)) /
        static_cast<float>(kDurationMs);
    return true;
}
}

namespace terrain_walk_type
{
// Footstep class of a front texture index (TMGround::GetTileType after the
// attribute test). The four water and road ranges return 0; the legacy test
// joined them with AND and never matched (A25-04).
constexpr int ForTexture(int textureIndex)
{
    if ((textureIndex >= 14 && textureIndex <= 17) ||
        (textureIndex >= 38 && textureIndex <= 77) ||
        (textureIndex >= 86 && textureIndex <= 101) ||
        (textureIndex >= 130 && textureIndex <= 149))
        return 0;
    if (textureIndex >= 186 && textureIndex <= 193)
        return 11;
    if (textureIndex >= 202 && textureIndex <= 205)
        return 8;
    if (textureIndex < 230 || textureIndex > 231)
        return 3;
    return 9;
}
}
