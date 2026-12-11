#include "../internal/application/AttackAttackerState.h"

#include <cstdio>
#include <initializer_list>

namespace
{
struct FakeSwing
{
    char m_cSForce = -7;
    unsigned int startTime = 0xDEADBEEFu;
    void StartAttack(unsigned int now) { startTime = now; }
};

// Independent oracle copied from the original OnPacketAttack branches.
int LegacySwingForce(int meshType, int actorClass, int leftWeaponType)
{
    if (meshType == 3 || meshType == 8 || actorClass == 40)
        return 5;
    else if (leftWeaponType == 101)
        return 2;
    else if (leftWeaponType == 41)
        return 3;
    else if (leftWeaponType == 103)
        return 4;
    return 1;
}

bool LegacyDispatchesVisuals(bool localAttacker, char flagLocal, char motion)
{
    return !localAttacker || flagLocal == 1 && localAttacker ||
        !flagLocal && localAttacker && (unsigned char)motion == 254;
}

static_assert(attack_attacker::SwingForce(3, 0, 0) == 5, "Mesh 3 swing force");
static_assert(attack_attacker::SwingForce(8, 0, 101) == 5, "Mesh 8 precedes weapon");
static_assert(attack_attacker::SwingForce(0, 40, 103) == 5, "Class 40 precedes weapon");
static_assert(attack_attacker::SwingForce(0, 0, 101) == 2, "Weapon 101 swing force");
static_assert(attack_attacker::SwingForce(0, 0, 41) == 3, "Weapon 41 swing force");
static_assert(attack_attacker::SwingForce(0, 0, 103) == 4, "Weapon 103 swing force");
static_assert(attack_attacker::SwingForce(0, 0, 0) == 1, "Default swing force");
static_assert(!attack_attacker::ShouldApplyMana(false, -1), "Negative skill rejects mana");
static_assert(attack_attacker::ShouldApplyMana(false, 103), "Upper mana boundary");
static_assert(!attack_attacker::ShouldApplyMana(false, 104), "Excluded mana boundary");
static_assert(!attack_attacker::ShouldApplyMana(true, 0), "Local echo keeps predicted mana");
static_assert(attack_attacker::ShouldDispatchVisuals(true, 0, 254), "Local server skill visual");
static_assert(!attack_attacker::ShouldDispatchVisuals(true, 0, 253), "Local non-skill echo");
}

int RunAttackAttackerStateTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL attack attacker state: %s\n", message);
        }
    };

    const int meshes[]{-1, 0, 2, 3, 4, 7, 8, 9, 20, 255};
    const int classes[]{-1, 0, 32, 39, 40, 41};
    const int weapons[]{-1, 0, 40, 41, 42, 100, 101, 102, 103, 104};
    for (int mesh : meshes)
        for (int actorClass : classes)
            for (int weapon : weapons)
                check(attack_attacker::SwingForce(mesh, actorClass, weapon) ==
                    LegacySwingForce(mesh, actorClass, weapon), "swing force matches legacy precedence");

    // Both, either and neither swing effects: each present effect gets the same
    // force and start time; an absent one is not dereferenced.
    for (const auto now : {0u, 1234u}) {
        for (int mask = 0; mask < 4; ++mask) {
            FakeSwing first, second;
            attack_attacker::ApplySwing(mask & 1 ? &first : nullptr,
                mask & 2 ? &second : nullptr, 4, now);
            check((first.m_cSForce == 4) == ((mask & 1) != 0), "first swing force applied only when present");
            check((first.startTime == now) == ((mask & 1) != 0), "first swing time applied only when present");
            check((second.m_cSForce == 4) == ((mask & 2) != 0), "second swing force applied only when present");
            check((second.startTime == now) == ((mask & 2) != 0), "second swing time applied only when present");
        }
    }

    const char flags[]{-1, 0, 1, 2};
    for (int local = 0; local < 2; ++local) {
        for (int skill = -2; skill <= 160; ++skill) {
            const bool expected = !local && skill >= 0 && skill < 104;
            unsigned int actorMana = 7u;
            const bool applied = attack_attacker::ApplyMana(local != 0, skill, 0xFFFFu, actorMana);
            check(applied == expected, "mana application result");
            check(actorMana == (expected ? 65535u : 7u), "actor mana is zero-extended or untouched");
        }
    }

    unsigned int actorMana = 322670u;
    attack_attacker::ApplyMana(true, 10, 321, actorMana);
    check(actorMana == 322670u, "wide mana survives compact echo after return teleport");

    for (int local = 0; local < 2; ++local)
        for (char flag : flags)
            for (int motion = -128; motion < 128; ++motion)
                check(attack_attacker::ShouldDispatchVisuals(local != 0, flag,
                    static_cast<unsigned char>(motion)) ==
                    LegacyDispatchesVisuals(local != 0, flag, static_cast<char>(motion)),
                    "visual dispatch matches legacy condition");

    return failures;
}
