#pragma once

namespace scene_countdown
{
// A small backward server-clock correction counts as zero elapsed time.
constexpr unsigned int kAheadTolerance = 6000;

constexpr unsigned int Elapsed(unsigned int now, unsigned int stamp)
{
    const unsigned int elapsed = now - stamp;
    return elapsed > 0u - kAheadTolerance ? 0u : elapsed;
}

constexpr bool IsPast(unsigned int now, unsigned int stamp, unsigned int delay)
{
    return Elapsed(now, stamp) > delay;
}

constexpr unsigned int Remaining(unsigned int now, unsigned int stamp, unsigned int delay, unsigned int unit)
{
    const unsigned int elapsed = Elapsed(now, stamp);
    return elapsed >= delay || unit == 0 ? 0u : (delay - elapsed) / unit;
}

// Zero denotes an unset stamp for this input gate.
constexpr bool IsGateClosed(unsigned int now, unsigned int stamp, unsigned int window)
{
    return stamp != 0 && Elapsed(now, stamp) < window;
}
}
