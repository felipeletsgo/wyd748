#pragma once
#include <algorithm>
#include <cstdint>

namespace effect_visual {
// The native update uses unsigned DIV for the tick remainder, then signed
// FIDIV for the same period word when converting the phase to radians.
inline float BillboardAxisAngle(unsigned int ticks, unsigned int periodWord)
{
    if (periodWord == 0)
        return 0.0f;
    const auto signedPeriod = static_cast<std::int32_t>(periodWord);
    constexpr float fullTurn = 6.2831853071795864769f;
    return static_cast<float>(ticks % periodWord) / static_cast<float>(signedPeriod) * fullTurn;
}

inline float LitChannel(float base, float light, float baseWeight, float lightWeight)
{
    return base * baseWeight + light * lightWeight;
}

inline bool TryWeaponSparkColor(unsigned char packed, unsigned int& color)
{
    constexpr unsigned int palette[] = {0x3030FF, 0x00B6B6, 0xB600B6, 0xFF1010};
    const int grade = packed >> 4;
    constexpr int firstGrade = 5;
    constexpr int gradeCount = sizeof(palette) / sizeof(palette[0]);
    if (grade < firstGrade || grade >= firstGrade + gradeCount)
        return false;

    const unsigned int base = palette[grade - firstGrade];
    const unsigned int rate = packed & 0xF;
    const unsigned int red = ((base >> 16) & 0xFF) * rate / 17;
    const unsigned int green = ((base >> 8) & 0xFF) * rate / 17;
    const unsigned int blue = (base & 0xFF) * rate / 17;
    color = (red << 16) | (green << 8) | blue;
    return true;
}
inline void SplitArgb(unsigned int color, unsigned int& alpha, unsigned int& red, unsigned int& green, unsigned int& blue)
{
    alpha = color >> 24;
    red = (color >> 16) & 0xFF;
    green = (color >> 8) & 0xFF;
    blue = color & 0xFF;
}

inline unsigned int FadeArgb(unsigned int alpha, unsigned int red, unsigned int green,
    unsigned int blue, float progress)
{
    const float fade = std::clamp(progress, 0.0f, 1.0f);
    const auto channel = [fade](unsigned int value) {
        return static_cast<unsigned int>((std::min)(value, 255u) * fade);
    };
    return (channel(alpha) << 24) | (channel(red) << 16) | (channel(green) << 8) | channel(blue);
}
}
