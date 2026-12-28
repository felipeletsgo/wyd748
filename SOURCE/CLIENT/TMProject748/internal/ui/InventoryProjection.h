#pragma once

// Places 3D item meshes over their 2D cells.
// The UI camera has a fixed vertical field, so the visible width follows the aspect ratio.
namespace inventory_projection
{
// Native 7.48 FUN_004BBCB5 constants for 4:3 and 5:4 viewports.
constexpr float ViewHeight = 4.96f;
constexpr float NativeViewWidth = 6.68f;
constexpr float NarrowViewWidth = 6.26f;

// Visible width at the item plane. The native client had no viewport wider than 4:3.
inline float ViewWidth(float width, float height)
{
    const float aspect = width / height;
    if (aspect < 1.26f)
        return NarrowViewWidth;
    const float wide = NativeViewWidth * 0.75f * aspect;
    return wide > NativeViewWidth ? wide : NativeViewWidth;
}

// The mesh size follows the viewport height in both axes. The layout has one scale.
inline float MeshScale(float uiScale, float heightRatio)
{
    return uiScale / heightRatio;
}
}
