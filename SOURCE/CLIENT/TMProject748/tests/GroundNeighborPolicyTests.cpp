#include "../internal/app/scenes/GroundNeighborPolicy.h"
#include <cstdio>

namespace {
// Models the scene's two terrain slots: at most one neighbor is attached, on
// the horizontal axis (1) or the vertical axis (2). Returns the loads issued
// while the player stays at (distX, distY) tiles from the two borders.
int LoadsAt(float distX, float distY, int frames, int& attachedAxis)
{
    int loads = 0;
    for (int frame = 0; frame < frames; ++frame) {
        ground_neighbor::Need needX{ distX, attachedAxis == 1 };
        ground_neighbor::Need needY{ distY, attachedAxis == 2 };
        if (ground_neighbor::ShouldAttach(needX, needY)) {
            attachedAxis = 1;
            ++loads;
            needX.attached = true;
            needY.attached = false;
        }
        if (ground_neighbor::ShouldAttach(needY, needX)) {
            attachedAxis = 2;
            ++loads;
        }
    }
    return loads;
}
}

int RunGroundNeighborPolicyTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) { ++failures; std::printf("FAIL ground neighbor policy: %s\n", name); }
    };

    {
        using namespace ground_neighbor;
        check(FieldDistance(10, 30, -1, 0) == 10 && FieldDistance(10, 30, 1, 0) == 118 &&
            FieldDistance(10, 30, 0, 1) == 98 && FieldDistance(10, 30, -1, -1) == 30,
            "the distance to a near field uses its farther axis");
        bool bounded = true;
        for (int x = 0; x < 128; ++x)
            for (int y = 0; y < 128; ++y) {
                int needed = 0;
                for (int sx = -1; sx <= 1; ++sx)
                    for (int sy = -1; sy <= 1; ++sy)
                        needed += (sx || sy) && InBackground(FieldDistance(x + .5f, y + .5f, sx, sy), false);
                bounded = bounded && needed == kBackgroundFields;
            }
        check(bounded, "each position needs the three nearest fields, one per side and one diagonal");
        check(!InBackground(68, false) && InBackground(68, true) && !InBackground(73, true),
            "a shown field stays until the player is clearly past the center");
        const float full[]{ 64.5f, 64.5f, 63.5f }, passed[]{ 66, 66, 62 }, free[]{ 64.5f, -1, 63.5f };
        check(BackgroundSlot(full, 63.5f) == -1 && BackgroundSlot(passed, 62) == 0 && BackgroundSlot(free, 63.5f) == 1,
            "a step across the center keeps the shown fields until the new one is clearly nearer");
        check(ShowsDiagonal(true, true, true) && !ShowsDiagonal(false, true, true) &&
            !ShowsDiagonal(true, false, true) && !ShowsDiagonal(true, true, false),
            "a diagonal field needs both adjacent fields and an open route");
    }

    int axis = 0;
    check(LoadsAt(5.0f, 6.0f, 60, axis) == 1 && axis == 1,
        "standing in a corner loads the nearer neighbor once, not every frame");
    check(LoadsAt(7.0f, 5.0f, 60, axis) == 0 && axis == 1,
        "a small move toward the other border keeps the loaded neighbor");
    check(LoadsAt(9.0f, 4.0f, 60, axis) == 1 && axis == 2,
        "being clearly closer to the other border switches once");
    check(LoadsAt(6.0f, 4.0f, 60, axis) == 0 && axis == 2,
        "the switch back also needs the margin");

    axis = 0;
    check(LoadsAt(5.0f, -1.0f, 60, axis) == 1 && axis == 1, "a single border attaches its neighbor");
    axis = 2;
    check(LoadsAt(5.0f, -1.0f, 60, axis) == 1 && axis == 1,
        "a neighbor not serving a near border is replaced");
    axis = 0;
    check(LoadsAt(5.0f, 5.0f, 60, axis) == 1 && axis == 1, "a tie loads one neighbor");

    check(!ground_neighbor::ShouldAttach({ 0.0f, false }, { 4.0f, true }),
        "exact corner margin does not evict the attached neighbor");
    check(ground_neighbor::ShouldAttach({ 0.0f, false }, { 4.25f, true }),
        "crossing the corner margin permits replacement");
    for (int initial = 0; initial <= 2; ++initial) {
        for (int x = -1; x <= 36; ++x) {
            for (int y = -1; y <= 36; ++y) {
                axis = initial;
                const int loads = LoadsAt(static_cast<float>(x), static_cast<float>(y), 1, axis);
                check(loads <= 1, "one frame cannot attach both neighbor axes");
                const int stationaryLoads = LoadsAt(static_cast<float>(x), static_cast<float>(y), 120, axis);
                check(stationaryLoads == 0, "a stationary corner never reloads its neighbor");
            }
        }
    }
    return failures;
}
