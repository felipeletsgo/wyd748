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

namespace channel_timing
{
struct Pending
{
    unsigned int startedAt;
    int destination;
    unsigned int requestID;
    unsigned long long source;
    bool accepted{};

    bool Active(unsigned int now) const { return now - startedAt <= (accepted ? 5000u : 15000u); }

    bool Accept(unsigned int now, unsigned long long generation, int channel)
    {
        if (accepted || !Active(now) || generation != source || channel != destination)
            return false;
        accepted = true;
        startedAt = now;
        return true;
    }

    // CloseSocket advances the generation before dispatching the callback.
    bool ClosedSource(unsigned int now, unsigned long long generation) const
    {
        return accepted && Active(now) && generation == source + 1;
    }
};

constexpr bool AdmissionExpired(unsigned long long now, unsigned long long start)
{
    return now - start >= 30000;
}
}
