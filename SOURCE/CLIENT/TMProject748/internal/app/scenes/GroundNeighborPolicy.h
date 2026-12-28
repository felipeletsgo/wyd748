#pragma once

// The scene uses only two terrain fields: the current one and one neighbor.
// Near a field corner the player is close to a horizontal and a vertical
// border at once; attaching one neighbor replaces the other, so asking for
// both every frame reloaded the two fields alternately on every frame. The
// policy keeps the attached neighbor until the player is clearly closer to
// the other border.
namespace ground_neighbor {

// Tiles the player must be closer to the other border before the neighbor
// that serves the current border is replaced.
constexpr float kCornerMargin = 4.0f;

// Cross one axis per frame. A diagonal needs a new origin before the second switch.
enum class Crossing { None, Left, Right, Up, Down };

constexpr Crossing Crossed(float x, float y, float reach)
{
    if (x < 0 && x > -reach) return Crossing::Left;
    if (x >= 128 && x < 128 + reach) return Crossing::Right;
    if (y < 0 && y > -reach) return Crossing::Up;
    if (y >= 128 && y < 128 + reach) return Crossing::Down;
    return Crossing::None;
}


// Distance (tiles) to the border that asks for a neighbor, or a negative value
// when the player is not near that border.
struct Need
{
    float distance = -1.0f;
    bool attached = false; // the neighbor on that side is already loaded

    bool Near() const { return distance >= 0.0f; }
    bool Wants() const { return Near() && !attached; }
};

// Decides whether the neighbor for `want` may be attached now. `other` is the
// border on the other axis: when its neighbor is attached and the player is
// not clearly closer to `want`, the attached neighbor stays.
inline bool ShouldAttach(const Need& want, const Need& other)
{
    if (!want.Wants())
        return false;
    if (!other.Near())
        return true;
    if (other.attached)
        return want.distance + kCornerMargin < other.distance;
    // Both missing: attach only the nearer border this frame (ties go to the
    // horizontal axis, which the caller evaluates first).
    return want.distance <= other.distance;
}

// The field view is longer than the distance to the nearest border, but only one
// neighbor is attached. The scene shows the other near fields as a background:
// they are drawn, but terrain queries, collision and the minimap ignore them.
constexpr int kBackgroundFields = 3;
constexpr float kBackgroundReach = 64.0f; // half a field: one side per axis
constexpr float kBackgroundKeep = 72.0f;  // prevents reloads at the field center

// Distance (tiles) from (x, y) in the current field to the field at (sideX, sideY).
constexpr float FieldDistance(float x, float y, int sideX, int sideY)
{
    const float alongX = sideX < 0 ? x : sideX > 0 ? 128.0f - x : 0.0f;
    const float alongY = sideY < 0 ? y : sideY > 0 ? 128.0f - y : 0.0f;
    return alongX > alongY ? alongX : alongY;
}

constexpr bool InBackground(float distance, bool shown)
{
    return shown ? distance <= kBackgroundKeep : distance < kBackgroundReach;
}

// Selects the slot for a field at `wanted` tiles. A negative distance marks an empty
// slot. A shown field gives way only when the new one is clearly nearer. Without the
// margin, one step across the field center would exchange the fields of both sides.
inline int BackgroundSlot(const float (&shown)[kBackgroundFields], float wanted)
{
    int farthest = 0;
    for (int i = 0; i < kBackgroundFields; ++i)
    {
        if (shown[i] < 0.0f)
            return i;
        if (shown[i] > shown[farthest])
            farthest = i;
    }
    return wanted + kCornerMargin <= shown[farthest] ? farthest : -1;
}

// A diagonal field needs both adjacent fields. Without one of them, its cut side
// is visible in the air above the end of the map.
constexpr bool ShowsDiagonal(bool besideShown, bool aboveShown, bool openRoute)
{
    return besideShown && aboveShown && openRoute;
}

} // namespace ground_neighbor
