#pragma once

namespace resource_ui {
inline constexpr float HorizontalFillInset = 2.0f;

// Leave the same border at each end of the solid, horizontal resource bars.
inline float InsetHorizontalFillWidth(float panelWidth, int current, int maximum)
{
    const float width = panelWidth - 2.0f * HorizontalFillInset;
    if (width <= 0.0f || current <= 0 || maximum <= 0)
        return 0.0f;
    if (current >= maximum)
        return width;
    return width * (static_cast<float>(current) / static_cast<float>(maximum));
}

// Progress bars clamp current to their stored maximum. Apply the resolved
// snapshot maximum first, including when a packet retains the previous max.
template <typename Bar>
void Project(Bar* bar, int current, int maximum)
{
    if (!bar) return;
    bar->SetMaxProgress(maximum);
    bar->SetCurrentProgress(current);
}

// Native HP controls draw their panel art even when their progress is zero.
// Hide both the main bar and its translucent overlay at zero HP, then restore
// them together on revival.
template <typename Bar>
void ProjectNativeHpVisual(Bar* bar, int current, int maximum)
{
    if (!bar) return;
    Project(bar, current, maximum);
    bar->SetVisible(current > 0);
}
} // namespace resource_ui
