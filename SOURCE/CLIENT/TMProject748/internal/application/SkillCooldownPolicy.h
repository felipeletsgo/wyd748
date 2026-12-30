#pragma once

#include "SceneCountdown.h"

namespace skill_cooldown
{
    // The server validates the catalog seconds. Equipment does not reduce them.
    inline int DelaySeconds(int catalog)
    {
        return catalog < 1 ? 1 : catalog;
    }

    inline bool Active(unsigned int now, unsigned int last, int seconds)
    {
        return last != 0 && seconds > 0 && scene_countdown::Elapsed(now, last) <
            static_cast<unsigned long long>(seconds) * 1000;
    }

    inline float Progress(unsigned int now, unsigned int last, int seconds)
    {
        if (!Active(now, last, seconds)) return 1.0f;
        const unsigned int elapsed = scene_countdown::Elapsed(now, last);
        // SGrid reserves zero for no overlay; show the first frame of a cast too.
        return static_cast<float>(elapsed ? elapsed : 1) / (seconds * 1000.0f);
    }
}
