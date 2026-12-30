#pragma once

// Basic attacks of ranged weapons travel as a skill with a projectile variant.
namespace ranged_weapon
{
struct Shot
{
    int skill = -1;
    int variant = -1;
};

// EF_WTYPE of the left hand and its catalog mesh. A negative skill keeps the
// melee request; a negative variant keeps the current parameter.
constexpr Shot Select(int weaponType, int mesh)
{
    const auto pick = [mesh](int skill, const int* meshes, int count) constexpr
    {
        Shot shot{skill, -1};
        for (int i = 0; i < count; ++i)
            if (meshes[i] == mesh)
                shot.variant = i;
        return shot;
    };
    constexpr int bows[] = {871, 872};
    constexpr int throwing[] = {873, 874, 875, 876, 877, 892, 907, 908, 909, 37, 767, 2814};
    constexpr int crossbows[] = {878, 879};
    switch (weaponType)
    {
    case 101: return {151, 0};
    case 102: return pick(152, bows, 2);
    case 103: return pick(153, throwing, 12);
    case 104: return pick(104, crossbows, 2);
    }
    return {};
}

template<class Attack>
void Apply(int weaponType, int mesh, Attack& attack)
{
    const Shot shot = Select(weaponType, mesh);
    if (shot.skill >= 0)
        attack.SkillIndex = static_cast<short>(shot.skill);
    if (shot.variant >= 0)
        attack.SkillParm = static_cast<char>(shot.variant);
}
}
