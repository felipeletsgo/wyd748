#pragma once

#include "../../../core/MapRegion.h"
#include "../../ScreenQuads.h"
#include "WeatherPresentation.h"

#include <cmath>

// Ambient sounds and particles of the field (WYD.exe 7.48, 0x4776C3).
// This is presentation only. No rule here reads or changes the game state.
namespace field_ambience
{
constexpr int kBirdSounds[] = { 367, 368, 369 };
constexpr int kNightSound = 107;
constexpr int kThunderSound = 111;
constexpr int kSeaSound = 114;
constexpr int kGustSound = 304;
constexpr int kKefraSound = 341;
constexpr int kLoopSounds[] = { kNightSound, kSeaSound, kKefraSound };

constexpr unsigned int kTick = 1000;
constexpr unsigned int kThunderInterval = 25000;
constexpr unsigned int kFireballInterval = 2000;

constexpr int kGustQuads = 5;
constexpr int kSandGustTexture = 193;
constexpr int kSnowGustTexture = 422;
constexpr int kFireballs = 8;

// Terrain classes: 0 is the open field, 3 is Noatum and 4 is always night.
constexpr bool IsOutdoor(int ground) { return ground == 0 || ground == 3 || ground == 4; }

// A sky state of 10 + preset is a blend to that preset.
constexpr bool IsNight(int sky) { return sky == weather_presentation::kSkyNight || sky == 10 + weather_presentation::kSkyNight; }

struct Place
{
    map_region::Cell cell;
    int ground = 0;
    int sky = weather_presentation::kSkyDay;
    bool clear = false;     // The server weather is clear.
    bool roof = false;      // The cell has the indoor attribute.
};

constexpr bool IsSeaCell(map_region::Cell cell) { return (cell.x == 29 || cell.x == 30) && cell.y == 22; }

constexpr bool IsBirdCell(map_region::Cell cell)
{
    return (cell.x == 28 && cell.y == 24) || (cell.x == 19 && cell.y == 12);
}

constexpr bool IsOpenSky(const Place& place) { return place.clear && IsOutdoor(place.ground); }
constexpr bool HasDayParticles(const Place& place) { return IsOpenSky(place) && place.ground == 0; }
constexpr int DayTexture(map_region::Cell cell) { return IsSeaCell(cell) ? 2 : 95; }

constexpr bool HasFireflies(const Place& place)
{
    return IsOpenSky(place) && IsNight(place.sky) && !map_region::IsSnowField(place.cell);
}

constexpr bool HasThunder(const Place& place)
{
    return IsOpenSky(place) && IsNight(place.sky) && place.ground != 0;
}

constexpr bool HasFireballs(const Place& place) { return IsOpenSky(place) && place.ground == 3; }

// The snow region has gusts while its own snow falls (0x47CB10). Noatum has them by day.
constexpr bool HasSnowGusts(const Place& place)
{
    return place.clear && !place.roof && map_region::IsSnowField(place.cell) &&
        place.sky == weather_presentation::kSkyRain;
}

constexpr bool HasGusts(const Place& place)
{
    return HasSnowGusts(place) || (HasFireballs(place) && place.sky == weather_presentation::kSkyDay);
}

constexpr int GustTexture(const Place& place) { return HasSnowGusts(place) ? kSnowGustTexture : kSandGustTexture; }

// Each loop stops when its place, its weather or its hour ends.
constexpr bool LoopWanted(int sound, const Place& place)
{
    switch (sound)
    {
    case kNightSound: return IsOpenSky(place) && IsNight(place.sky);
    case kSeaSound:   return HasDayParticles(place) && IsSeaCell(place.cell);
    case kKefraSound: return !IsOutdoor(place.ground) && map_region::IsKefraHall(place.cell);
    default:          return false;
    }
}

// Roll is rand(). Four results of seven are silent.
constexpr int BirdSound(const Place& place, int roll)
{
    const int pick = roll % 7;
    return HasDayParticles(place) && IsBirdCell(place.cell) && pick < 3 ? kBirdSounds[pick] : 0;
}

class Pace
{
public:
    // Unsigned subtraction keeps the interval correct when the clock wraps.
    bool Due(unsigned int now, unsigned int interval)
    {
        if (now - m_last <= interval)
            return false;
        m_last = now;
        return true;
    }

private:
    unsigned int m_last = 0;
};

// Ten gusts, one each second, and then a pause of 15 to 42 seconds.
class GustPace
{
public:
    bool Due(unsigned int now) { return m_pace.Due(now, m_interval); }

    void Blew(int roll)
    {
        m_count = (m_count + 1) % 10;
        m_interval = m_count ? 1000u : static_cast<unsigned int>(roll % 10 + 5) * 3000u;
    }

private:
    Pace m_pace;
    unsigned int m_interval = 0;
    int m_count = 0;
};

struct Clock
{
    Pace tick;
    Pace thunder;
    Pace fireballs;
    GustPace gusts;
};

struct GustFrame
{
    screen_quads::Quad quad{};
    unsigned int color = 0;
};

constexpr unsigned int GustLife(int index) { return 3000u + 800u * static_cast<unsigned int>(index); }

// One layer grows from a point while it crosses 1600 pixels to the right.
inline GustFrame Gust(int index, float size, unsigned int age, float pixelScale)
{
    float progress = static_cast<float>(age) / static_cast<float>(GustLife(index));
    if (progress < 0.01f) progress = 0.01f;
    if (progress > 1.0f) progress = 1.0f;

    const float half = size * progress * pixelScale;
    const float x = (static_cast<float>(100 * index - 900) + 1600.0f * progress) * pixelScale;
    const float y = static_cast<float>(100 * index) * pixelScale;

    GustFrame frame;
    frame.quad = screen_quads::Rectangle(x - half, y - half, 2.0f * half, 2.0f * half, 0.99f, 0.99f);
    for (auto& corner : frame.quad)
    {
        if (corner.u == 0.0f) corner.u = 0.01f;
        if (corner.v == 0.0f) corner.v = 0.01f;
    }
    const float wave = std::sin(progress * 3.1415927f);
    const auto channel = static_cast<unsigned int>(255.0f * (wave > 0.0f ? wave : 0.0f));
    frame.color = channel * 0x01010101u;
    return frame;
}
}
