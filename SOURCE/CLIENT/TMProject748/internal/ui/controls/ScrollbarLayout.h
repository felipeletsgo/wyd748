#pragma once

#include <algorithm>
#include <cmath>

namespace scrollbar_layout {
// Native UI2 uses a 17-unit button with a 7-unit texture offset.
// Constructors use resource units (scale 1); SetSize receives physical pixels.
constexpr float DownArrowY(float height, float scaleY)
{
    return height - (17.0f - 7.0f) * scaleY;
}

struct Track
{
    float start;
    float end;
    float side;
    float width;
    float thumb;

    bool Contains(float along, float across) const
    {
        return along >= start && along < end && across >= side && across < side + width;
    }

    float Travel() const { return (std::max)(0.0f, end - start - thumb); }

    float ThumbPosition(int current, int maximum) const
    {
        return start + (maximum > 0 ? Travel() * (static_cast<float>(current) / maximum) : 0.0f);
    }

    int ItemAt(float along, int maximum) const
    {
        const float travel = Travel();
        if (travel <= 0.0f || maximum <= 0)
            return 0;
        const double ratio = std::clamp((along - start - thumb * 0.5) / travel, 0.0, 1.0);
        return static_cast<int>(std::lround(ratio * maximum));
    }
};
}
