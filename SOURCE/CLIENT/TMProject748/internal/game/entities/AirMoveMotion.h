#pragma once

#include <algorithm>
#include <cstddef>
#include <cmath>
#include "AirMoveRoutes.h"

namespace air_move_motion
{
enum class Phase
{
    Arrived,
    Idle,
    TakingOff,
    Cruising,
    Landing,
    Finishing
};

constexpr float kReferenceFrameMilliseconds = 1000.0f / 30.0f;
constexpr unsigned int kMaximumFrameDeltaMilliseconds = 100;

// Scale frame steps to the legacy 30-FPS update and bound a stalled frame to
// three reference steps. Unsigned subtraction handles server-tick wrap.
inline float FrameScale(unsigned int now, unsigned int previous)
{
    const unsigned int elapsed = now - previous;
    const unsigned int bounded = elapsed < kMaximumFrameDeltaMilliseconds
        ? elapsed : kMaximumFrameDeltaMilliseconds;
    return static_cast<float>(bounded) / kReferenceFrameMilliseconds;
}

inline float ScaleStep(float step, float frameScale)
{
    return step * frameScale;
}

inline float LandingHeight(float height, float terrainHeight, float step, float frameScale)
{
    return (std::max)(terrainHeight, height - ScaleStep(step, frameScale));
}
}

// AirMove stores only the displacement pending for the current frame.  Once
// committed to the client's position it must not be applied again. The server
// remains authoritative for the destination.
template <typename Position>
inline void ConsumeAirMoveDelta(Position& position, Position& delta)
{
    position.x += delta.x;
    position.y += delta.y;
    delta.x = 0.0f;
    delta.y = 0.0f;
}

// Ground interpolation remains anchored to the server-owned departure point
// during flight. Preserve the visual position reached in earlier frames before
// consuming this frame's displacement, or every frame restarts at departure.
template <typename Position>
inline void UpdateHumanFramePosition(Position& position, const Position& ground,
    Position& flightDelta, bool flying)
{
    if (flying)
        ConsumeAirMoveDelta(position, flightDelta);
    else
        position = ground;
}

// Cap each step at the remaining distance so long frames cannot overshoot.
template <typename Position, typename Waypoint>
inline Position AirMoveWaypointDelta(const Position& position,
    const Waypoint& waypoint, float speed)
{
    const float remainingX = waypoint.nX - position.x;
    const float remainingY = waypoint.nY - position.y;
    const float step = remainingX != 0.0f && remainingY != 0.0f ? speed * 0.5f : speed;
    return {std::clamp(remainingX, -step, step), std::clamp(remainingY, -step, step)};
}

// Death cancels the server-owned route. Discard uncommitted visual movement
// and return to the position captured before flight, never to its destination.
template <typename Position>
inline void CancelAirMoveAtOrigin(Position& position, Position& delta,
    const Position& origin)
{
    position = origin;
    delta.x = 0.0f;
    delta.y = 0.0f;
}

// An authoritative teleport has already replaced the position. Only discard
// the flight's uncommitted displacement; do not move back to its old origin.
template <typename Position>
inline void DiscardAirMoveDelta(Position& delta)
{
    delta.x = 0.0f;
    delta.y = 0.0f;
}

// UpdateMount replaces the rider's mount with the temporary flight mesh and
// clears its look. Restore both fields before rebuilding the original mount.
template <typename Look>
inline void RestoreAirMoveMountVisual(int& mountSkinMeshType, Look& mountLook,
    int savedMountSkinMeshType, const Look& savedMountLook)
{
    mountSkinMeshType = savedMountSkinMeshType;
    mountLook = savedMountLook;
}

// A zero waypoint terminates a route. Never inspect the element after the
// final slot, even when all slots of a route are populated.
template <typename Waypoint, std::size_t Count>
inline bool HasNextAirMoveWaypoint(const Waypoint (&route)[Count], int current)
{
    return current >= 0 && static_cast<std::size_t>(current) < Count - 1 &&
        (route[current + 1].nX != 0 || route[current + 1].nY != 0);
}
