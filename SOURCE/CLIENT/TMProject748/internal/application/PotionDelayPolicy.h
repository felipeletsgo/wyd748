#pragma once

#include "SceneCountdown.h"

// The delay between two potions. HP and MP potions share it. The server owns the
// rule (consumables.go); the client only avoids requests that it would refuse.
namespace potion_delay
{
    constexpr int PotionVolatile = 1;
    constexpr unsigned int SingleMs = 500;
    constexpr unsigned int FullMs = 2000; // Restores HP and MP (Great Potion).

    constexpr unsigned int Interval(int hp, int mp)
    {
        return hp > 0 && mp > 0 ? FullMs : SingleMs;
    }

    // The server does not start the delay when the potion restores nothing or the
    // character is dead.
    constexpr bool Restores(int hp, int mp, unsigned int currentHp, unsigned int maximumHp,
        unsigned int currentMp, unsigned int maximumMp)
    {
        return currentHp > 0 && (hp > 0 && currentHp < maximumHp || mp > 0 && currentMp < maximumMp);
    }

    class Timer
    {
    public:
        constexpr bool Ready(unsigned int now) const
        {
            // The client clock can move back. That must not end the delay.
            return m_interval == 0 || scene_countdown::Elapsed(now, m_usedAt) >= m_interval;
        }

        constexpr void Start(unsigned int now, unsigned int interval)
        {
            m_usedAt = now;
            m_interval = interval;
        }

    private:
        unsigned int m_usedAt{};
        unsigned int m_interval{};
    };
}
