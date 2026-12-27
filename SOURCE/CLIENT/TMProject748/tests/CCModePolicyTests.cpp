#include "../internal/application/CCModePolicy.h"
#include "../internal/application/PotionDelayPolicy.h"
#include "../internal/application/SkillCastPolicy.h"
#include "../internal/application/SkillCooldownPolicy.h"
#include "../internal/application/DamageNumberPolicy.h"
#include "../internal/application/FieldInteractionPolicy.h"
#include <climits>
#include <cstdio>
#include <initializer_list>

int RunCCModePolicyTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) { ++failures; std::printf("FAIL CC: %s\n", name); }
    };
    {
        potion_delay::Timer potion;
        check(potion.Ready(0) && potion.Ready(12345), "the first potion has no delay");
        potion.Start(1000, potion_delay::Interval(500, 0));
        check(!potion.Ready(1000) && !potion.Ready(1499) && potion.Ready(1500), "HP potion waits 500 ms");
        potion.Start(1500, potion_delay::Interval(0, 500));
        check(!potion.Ready(1999) && potion.Ready(2000), "MP potion shares the 500 ms delay");
        potion.Start(2000, potion_delay::Interval(1000, 1000));
        check(!potion.Ready(3999) && potion.Ready(4000), "Great Potion waits two seconds");
        potion.Start(0xFFFFFFF0u, potion_delay::SingleMs);
        check(!potion.Ready(100) && potion.Ready(500), "potion delay survives tick wraparound");
        potion.Start(10000, potion_delay::SingleMs);
        check(!potion.Ready(9915) && !potion.Ready(10499) && potion.Ready(10500), "a clock step back keeps the potion delay");
        const skill_cast::Pending cast{2, 42, 1, 10000, 7};
        check(cast.Active(9915, 7) && cast.Active(12999, 7) && !cast.Active(13000, 7), "a clock step back keeps the skill request");
        check(!potion_delay::Restores(500, 0, 100, 100, 1, 100), "a full HP bar starts no delay");
        check(!potion_delay::Restores(500, 500, 0, 100, 50, 100), "a dead character starts no delay");
        check(potion_delay::Restores(500, 0, 99, 100, 100, 100) &&
            potion_delay::Restores(0, 500, 100, 100, 99, 100), "a used potion starts the delay");
    }
    check(!cc_mode::OwnsCombat(0) && cc_mode::OwnsCombat(1) && cc_mode::OwnsCombat(2) &&
        !cc_mode::OwnsCombat(3), "auxiliary automation does not own continuous attacks");
    for (int value = 0; value <= 90; value += 10) {
        check(cc_mode::NormalizeThreshold(value) == value, "valid percentage is stable");
        check(cc_mode::NextThreshold(value) == (value + 10) % 100, "step includes disabled state");
    }
    check(cc_mode::NormalizeThreshold(-1) == 0, "negative threshold disabled");
    check(cc_mode::NormalizeThreshold(INT_MAX) == 90, "large threshold bounded");
    check(cc_mode::NormalizeThreshold(59) == 50, "threshold snaps to tens");
    check(!cc_mode::BelowThreshold(1, 100, 0), "disabled percentage suppresses HP feeding");
    check(!cc_mode::BelowThreshold(0, 100, 90), "dead mount has no HP feeding");
    check(cc_mode::BelowThreshold(49, 100, 50), "low HP triggers feeding");
    check(!cc_mode::BelowThreshold(50, 100, 50), "HP boundary is strict");
    check(cc_mode::Hungry(1) && cc_mode::Hungry(5), "reference hunger range is independent of percentage");
    check(!cc_mode::Hungry(0) && !cc_mode::Hungry(6), "absent and sated hunger do not trigger feeding");
    check(!cc_mode::BelowThreshold(1, 0, 50), "unknown max does not trigger HP feeding");
    check(!cc_mode::BelowThreshold(INT_MAX, INT_MAX, 90), "threshold arithmetic does not overflow");
    check(cc_mode::RemainingAffectUnits(10, 16000, 0) == 8, "remaining time counts 8-second units");
    check(cc_mode::RemainingAffectUnits(2, 80000, 0) == 0, "an elapsed buff has no time left");
    check(cc_mode::RemainingAffectUnits(5, 7999u, 0xFFFFFFFFu) == 4, "arrival time survives tick wraparound");
    check(cc_mode::RemainingAffectUnits(5, 9915, 10000) == 5,
        "a backward clock correction preserves a fresh affect");
    check(!cc_mode::BuffNeedsRefresh(4), "a buff with more than 24 seconds left is kept");
    check(cc_mode::BuffNeedsRefresh(3), "a buff is refreshed before it expires");
    check(cc_mode::BuffNeedsRefresh(0), "a missing buff is cast");
    // Reference set plus Growth (13), whose Possessed affect the C.C. now keeps.
    const int referenceBuffs[] = {3, 5, 53, 54, 9, 11, 13, 37, 41, 43, 44, 45, 46,
        64, 66, 68, 70, 71, 87, 75, 76, 77, 81, 86, 89, 92};
    for (int skill = -1; skill < 256; ++skill) {
        bool expected = false;
        for (int reference : referenceBuffs) expected |= skill == reference;
        check(cc_mode::IsAutomaticBuff(skill) == expected, "automatic buff set matches pinned reference");
    }
    for (int skill : {64, 66, 68, 70, 71})
        check(cc_mode::BuffAffectSkill(skill) == 71, "all transformations share one active affect");
    check(cc_mode::BuffAffectSkill(44) == 44, "ordinary buff keeps its own affect identity");
    check(field_interaction::PhysicalAttackTick(true, true, false, cc_mode::OwnsCombat(3), false,
        2000, 1000) == field_interaction::PhysicalAttackAction::Retry,
        "potions-only mode retains and retries a manual attack");
    check(cc_mode::BuffNeedsRefresh(0) && !skill_cooldown::Active(13000, 10000, 3),
        "a rejected rebuff retries at normal cooldown after the old affect expires");
    check(cc_mode::BuffNeedsRefresh(2) && skill_cooldown::Active(12999, 10000, 3),
        "early rebuff cannot bypass the skill cooldown");
    check(cc_mode::BuffDelayDue(1, 0, 576000), "unused buff does not wait for server uptime");
    check(!cc_mode::BuffDelayDue(29999, 10000, 20000), "mastery delay blocks an early repeat");
    check(cc_mode::BuffDelayDue(30000, 10000, 20000), "mastery delay opens at its exact boundary");
    check(cc_mode::BuffDelayDue(499, UINT_MAX - 500, 1000), "mastery delay survives timer wraparound");
    check(!cc_mode::BuffDelayDue(9915, 10000, 80000),
        "a backward clock correction keeps the previous buff cast on cooldown");
    check(cc_mode::HasMana(10, 10) && !cc_mode::HasMana(11, 10) && cc_mode::HasMana(0, 0),
        "mana gate matches the cast path comparison");
    check(cc_mode::Fixed == 2 && cc_mode::Cyclic == 1 && cc_mode::Free == 0,
        "movement selections retain their stored values");
    check(skill_cooldown::DelaySeconds(4, true, 9, true) == 4,
        "748 cooldown keeps catalog seconds despite sanc and jewel");
    check(skill_cooldown::DelaySeconds(4, false, 9, true) == 2,
        "source HUD reductions remain outside compatibility mode");
    check(skill_cooldown::DelaySeconds(0, true, 0, false) == 1, "minimum cast interval");
    check(skill_cooldown::DelaySeconds(-1, false, 9, true) == 1, "invalid catalog delay bounded");
    check(!skill_cooldown::Active(50, 0, 4), "unused skill has no cooldown");
    check(skill_cooldown::Active(10000, 10000, 4), "repeat in cast frame blocked");
    check(skill_cooldown::Active(12000, 10000, 4), "equipment cannot release skill early");
    check(skill_cooldown::Active(13999, 10000, 4), "last cooldown millisecond blocked");
    check(!skill_cooldown::Active(14000, 10000, 4), "skill ready at catalog boundary");
    check(!skill_cooldown::Active(16000, 10000, 4), "expired skill ready");
    check(skill_cooldown::Active(499, UINT_MAX - 500, 2), "cooldown survives timer wrap");
    check(!skill_cooldown::Active(1499, UINT_MAX - 500, 2), "wrapped cooldown expires");
    check(skill_cooldown::Progress(50, 0, 4) == 1.0f, "unused icon resets");
    check(skill_cooldown::Progress(10000, 10000, 4) > 0.0f &&
        skill_cooldown::Progress(10000, 10000, 4) < 0.001f, "first cast frame shows overlay");
    check(skill_cooldown::Progress(12000, 10000, 4) == 0.5f, "half cooldown projects half overlay");
    check(skill_cooldown::Progress(14000, 10000, 4) == 1.0f, "ready icon clears overlay");
    check(!skill_cooldown::Active(10001, 10000, -1) && skill_cooldown::Progress(10001, 10000, -1) == 1.0f,
        "a negative cooldown duration leaves the skill ready");
    check(skill_cooldown::Active(9915, 10000, 4) &&
        skill_cooldown::Progress(9915, 10000, 4) == skill_cooldown::Progress(10000, 10000, 4),
        "a backward clock correction preserves the cast gate and its initial overlay");
    for (unsigned int now = 10000; now <= 15000; ++now)
        check((skill_cooldown::Progress(now, 10000, 4) < 1.0f) ==
            skill_cooldown::Active(now, 10000, 4), "bar and cast gate agree throughout cooldown");
    const int expectedSets[] = {-1, 137, 138, 139, 140, 141, 141, 138, 138};
    for (int type = 0; type <= 8; ++type)
        check(damage_number::TextureSet(type) == expectedSets[type], "damage type uses native number atlas");
    check(damage_number::TextureSet(-1) == -1 && damage_number::TextureSet(9) == -1,
        "unknown damage type has no atlas");
    return failures;
}
