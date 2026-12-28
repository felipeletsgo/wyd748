#pragma once

#include <cstddef>

// Login backgrounds of WYD.exe 7.48 (0x4A8F70 and 0x4AAFEE). The local minute
// selects one of three demo scenes when the login opens.
namespace login_scene {
constexpr int kSceneCount = 3;
constexpr int kMaximumActors = 50;

enum class Kind { Battle, Duel, Castle };

// Camera for players who turn off the demo in config.txt ([DEMO] 0).
struct StillCamera { float x, y, z, horizon, vertical; };

struct Scene {
    Kind kind;
    const char* terrain;
    const char* objects;
    const char* camera;      // ReadCameraPos adds the .bin extension.
    const char* cameraFile;
    const char* actors;
    int heightX;
    int heightY;
    bool attachRight;
    StillCamera still;
};

inline constexpr Scene Scenes[kSceneCount]{
    {Kind::Battle, "Env\\Character.trn", "Env\\Character.dat", "UI\\DemoCamAction2",
        "UI\\DemoCamAction2.bin", "UI\\demo2.bin", 2048, 2048, false,
        {2152.0f, 1.4f, 2115.0f, 1.5707964f, 0.0f}},
    {Kind::Duel, "Env\\Field0813.trn", "Env\\Field0813.dat", "UI\\DemoCamAction3",
        "UI\\DemoCamAction3.bin", "UI\\demo3.bin", 896, 1536, true,
        {1142.0f, 18.4f, 1705.3f, 1.5707964f, -1.4707963f}},
    {Kind::Castle, "Env\\Field0813.trn", "Env\\Field0813.dat", "UI\\DemoCamAction4",
        "UI\\DemoCamAction4.bin", "UI\\demo4.bin", 896, 1536, false,
        {1072.0f, 3.5f, 1690.0f, -3.1415927f, 0.0f}},
};

constexpr const Scene& ForMinute(unsigned minute)
{
    return Scenes[minute % kSceneCount];
}

// One actor of UI\demo2.bin, demo3.bin or demo4.bin.
struct Actor {
    int face, helm, body, mantle, right, left, refinement, mount; // The main weapon is `left`.
    float x, y, targetX, targetY;
    int angleDegrees, speed, motion; // 7.48 reads the motion only in unused code.
};
static_assert(sizeof(Actor) == 60, "demo actor record layout changed");

constexpr bool IsItem(int index, int itemCount)
{
    return index >= 0 && index < itemCount;
}

// Every item index reads the item table. Reject the actor when one is outside.
constexpr bool IsValid(const Actor& actor, int itemCount)
{
    return actor.face > 0 && IsItem(actor.face, itemCount) && IsItem(actor.helm, itemCount) &&
        IsItem(actor.body, itemCount) && IsItem(actor.mantle, itemCount) &&
        IsItem(actor.left, itemCount) && IsItem(actor.right, itemCount) &&
        IsItem(actor.mount, itemCount) && actor.refinement >= 0 && actor.refinement <= 15;
}

constexpr bool IsMount(int index)
{
    return (index >= 2360 && index < 2390) || (index >= 2960 && index < 3000);
}

enum class Step { None, Charge, Clash, RemoveSoldiers, LevelUp };

// Returns the next scene step that is due. `done` counts the completed steps.
constexpr Step NextStep(Kind kind, int done, unsigned elapsed)
{
    if (kind == Kind::Battle)
    {
        if (done == 0 && elapsed > 5000) return Step::Charge;
        if (done == 1 && elapsed > 7000) return Step::Clash;
        if (done == 2 && elapsed > 14000) return Step::RemoveSoldiers;
    }
    if (kind == Kind::Castle && ((done == 0 && elapsed > 12000) || (done == 1 && elapsed > 20000)))
        return Step::LevelUp;
    return Step::None;
}

// The battle keeps actors 18..25 and 40..49 in front of the camera.
constexpr bool LeavesBattle(int actor)
{
    return (actor >= 0 && actor < 18) || (actor >= 26 && actor < 40);
}
}
