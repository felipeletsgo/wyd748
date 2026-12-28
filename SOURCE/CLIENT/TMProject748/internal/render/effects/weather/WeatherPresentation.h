#pragma once

#include "../../../wire/WeatherPacket.h"

namespace weather_presentation {

// Sky presets of TMSky: 67 + preset is the dome texture.
constexpr int kSkyDay = 0;
constexpr int kSkyRain = 1;
constexpr int kSkySunset = 2;
constexpr int kSkyNight = 3;
constexpr int kSkyUnchanged = -1;

// WYD.exe 7.48 (0x47B66D) divides the server clock into twelve parts of ten
// minutes: eight of day, two of sunset and two of night. Terrain class 4 is
// always night. Indoor terrain keeps its state.
inline int SkyHour(unsigned int serverTime, int dungeon)
{
    if (dungeon == 4)
        return kSkyNight;
    if (dungeon != 0 && dungeon != 3)
        return kSkyUnchanged;
    const unsigned int part = serverTime / 600000u % 12u;
    return part < 8 ? kSkyDay : part < 10 ? kSkySunset : kSkyNight;
}

// Local presentation only: never overwrite the server weather or its damage rules.
inline int Resolve(int server, int fieldX, int fieldY, int dungeon, bool aura, int skyHour = kSkyDay)
{
    if (!IsWeatherValue(server) || aura || (dungeon != 0 && dungeon != 3 && dungeon != 4))
        return kWeatherClear;
    if ((fieldX == 29 || fieldX == 30) && fieldY == 22)
        return kWeatherClear;
    if ((server == kWeatherSnow || server == kWeatherHeavySnow) && (dungeon == 3 || dungeon == 4))
        return kWeatherRain;
    // The native snow region has snow during clear weather, but only by day.
    if (server == kWeatherClear && (skyHour == kSkySunset || skyHour == kSkyNight))
        return kWeatherClear;
    if (fieldX >= 27 && fieldX <= 30 && fieldY >= 21 && fieldY <= 24)
        return server == kWeatherRain ? kWeatherHeavySnow : kWeatherSnow;
    return server;
}

template<class Rain, class Snow>
inline void Apply(int weather, Rain* rain, Snow* snow, Snow* heavy)
{
    if (rain) rain->SetActive(weather == kWeatherRain);
    if (snow) snow->SetActive(weather == kWeatherSnow || weather == kWeatherHeavySnow);
    if (heavy) heavy->SetActive(weather == kWeatherHeavySnow);
}

// Keep a separate activation bit: generic visibility must not enable weather.
template<class Effect>
inline void SetActive(Effect& effect, bool active)
{
    if (effect.m_bShow != static_cast<int>(active))
        effect.m_dwOldServerTime = 0;
    effect.m_bShow = effect.m_bVisible = active;
}

inline unsigned int Elapsed(unsigned int now, unsigned int previous)
{
    if (!previous)
        return 0;
    const unsigned int elapsed = now - previous;
    return elapsed > 100 ? 100 : elapsed;
}

inline bool OwnsSnowSound(float scale) { return scale <= 0.07f; }

inline int SkyTransition(int weather, int state, int skyHour)
{
    int preset = weather != kWeatherClear ? kSkyRain : skyHour;
    // Indoor terrain only ends the rain sky.
    if (preset == kSkyUnchanged && state % 10 == kSkyRain)
        preset = kSkyDay;
    // Do not restart an in-flight blend.
    return preset == kSkyUnchanged || state % 10 == preset ? -1 : 10 + preset;
}

} // namespace weather_presentation
