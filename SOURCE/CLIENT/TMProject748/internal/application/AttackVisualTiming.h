#pragma once

namespace attack_visual
{
    // Presentation only: the server still resolves one authoritative action.
    constexpr unsigned int DoubleHitGapMs = 120;

    class DoubleHitNumbers
    {
    public:
        void Schedule(int hit, unsigned int& created, unsigned int& lifetime,
            int& viewHalf, int& speed, int& startY)
        {
            if (hit == 0) {
                firstCreated_ = created;
                firstLifetime_ = lifetime;
                firstSpeed_ = speed;
                firstStartY_ = startY;
                hasFirst_ = true;
            } else if (hasFirst_) {
                // Both numbers use the same visibility curve. Extending the
                // second lifetime used to delay its appearance by up to 1 s.
                created = firstCreated_ + DoubleHitGapMs;
                lifetime = firstLifetime_;
                // TMFont3 caches speed in its constructor before this call.
                // Matching lifetime alone leaves the follow-up moving faster.
                speed = firstSpeed_;
                startY = firstStartY_;
                viewHalf = 0;
            }
        }

    private:
        unsigned int firstCreated_ = 0;
        unsigned int firstLifetime_ = 0;
        int firstSpeed_ = 0;
        int firstStartY_ = 0;
        bool hasFirst_ = false;
    };

    // Screen position and animation of one damage number.
    struct HitNumber
    {
        int x;
        int y;
        short direction;
        unsigned int lifeTime;
        int half;
        int type;
    };

    // Height, distance and life differ by hit kind; the second half of a double
    // hit moves by step and lives longer by lifeStep.
    struct HitNumberStyle
    {
        float base;
        float rise;
        int step;
        short direction;
        int life;
        int lifeStep;
        int type;
    };

    inline HitNumberStyle TargetedNumberStyle(bool repeated, bool critical, bool mine, bool physical)
    {
        if (repeated) {
            if (critical)
                return physical ? HitNumberStyle{80.0f, 10.0f, -50, 9, 2100, 1100, 5} : HitNumberStyle{80.0f, 10.0f, -50, 9, 1800, 0, 2};
            if (mine)
                return {80.0f, 20.0f, 20, 1, 1200, 0, 4};
            return {80.0f, 20.0f, -50, 1, 1200, 0, physical ? 3 : 7};
        }
        if (critical)
            return physical ? HitNumberStyle{120.0f, 10.0f, -60, 9, 2200, 1100, 5} : HitNumberStyle{80.0f, 20.0f, -50, 9, 2100, 1000, 8};
        if (mine)
            return {40.0f, 10.0f, 20, 1, 1000, 1000, 4};
        return physical ? HitNumberStyle{40.0f, 10.0f, -50, 1, 1400, 1100, 3} : HitNumberStyle{40.0f, 10.0f, -50, 1, 1000, 1000, 7};
    }

    inline HitNumber TargetedNumber(int x, int y, float uiScale, int half, bool repeated, bool critical, bool mine, bool physical)
    {
        const auto style = TargetedNumberStyle(repeated, critical, mine, physical);
        return {repeated ? x + 20 - 10 * half : x,
            (int)(uiScale * style.base) + (int)(((float)y - (float)(style.rise * uiScale)) - ((float)(style.step * half) * uiScale)),
            style.direction, static_cast<unsigned int>(style.life + style.lifeStep * half), half, style.type};
    }

    // Area hits stack the numbers by target slot.
    inline HitNumber GroundNumber(int x, int y, float uiScale, int slot, bool critical, bool mine, bool physical)
    {
        const float top = critical
            ? ((float)y - (float)(10.0f * uiScale)) - ((float)(40 * slot) * uiScale) + (float)(uiScale * 80.0f)
            : (float)y - (float)(20.0f * slot) * uiScale;
        const int type = critical ? (physical ? 5 : 8) : mine ? 4 : physical ? 3 : 7;
        return {x - 10 * slot, (int)(uiScale * 80.0f) + (int)top, 1, 1200, 0, type};
    }

    inline unsigned int AttackFrameStep(unsigned int base, bool frozen,
        int motionCount, bool doubleHit, int weaponType)
    {
        if (frozen)
            base = static_cast<unsigned int>(static_cast<float>(base) * 1.15f);
        // A previous multi-motion skill must not override double-hit timing.
        if (doubleHit)
            base = static_cast<unsigned int>(static_cast<float>(base) /
                (weaponType == 101 ? 2.0f : 1.7f));
        else if (motionCount > 1)
            base = static_cast<unsigned int>(static_cast<float>(base) / 1.2f);
        return base;
    }
}
