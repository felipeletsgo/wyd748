#pragma once

namespace monster_visual_scale
{
    constexpr float Base = 0.89999998f;
    constexpr float MaxCon = 5000.0f;
    constexpr float Maximum = (MaxCon / 2000.0f + 1.0f) * Base;
    constexpr short KefraGuardFace = 363;
    constexpr float KefraGuardScale = Base * 0.4f;

    inline float Limit(float scale)
    {
        if (scale <= 0.0f)
            return Base;
        // Also fail closed for NaN and positive infinity.
        return scale <= Maximum ? scale : Maximum;
    }

    // Server companions are named "Name^" (the native summon label rule):
    // BM and contract summons and the mount hatchling. A BM summon copies its
    // caster's CON, so its size must not follow CON; it keeps the base size.
    inline bool IsSummonName(const char* name)
    {
        if (name == nullptr)
            return false;
        for (const char* p = name; *p; ++p)
            if (*p == '^')
                return p != name;
        return false;
    }

    inline float FromCon(float con)
    {
        // A negative CON makes the monster smaller: -1050 gives 0.4275.
        return Limit((con / 2000.0f + 1.0f) * Base);
    }

    // Players and the selection scene of WYD.exe 7.48 (0x5277A7). A player face
    // stops at 500 CON, so the largest player is 12.5% above the base size.
    constexpr float PlayerMaxCon = 500.0f;
    constexpr short FirstNonPlayerFace = 500;

    inline float ForPlayer(short face, float con)
    {
        if (con > PlayerMaxCon && face < FirstNonPlayerFace)
            con = PlayerMaxCon;
        return Limit((con / 4000.0f + 1.0f) * Base);
    }

    inline float ForMonster(short face, float con)
    {
        return face == KefraGuardFace ? KefraGuardScale : FromCon(con);
    }
}
