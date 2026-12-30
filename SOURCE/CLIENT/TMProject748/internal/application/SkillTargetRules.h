#pragma once

// Which actors a skill request may name. The server resolves and authorizes
// every hit; these rules only keep refused actors out of the request.
namespace skill_target
{
struct Actor
{
    bool player, party, summon, inPkZone, inTown;
    unsigned short guild;
    int cape;
};

struct Caster
{
    bool pkMode, inPkZone, inTown;
    unsigned short guild, allyGuild, warGuild;
    int cape;

    constexpr bool OwnGuild(const Actor& target) const
    {
        return target.guild && (guild == target.guild || allyGuild == target.guild);
    }

    constexpr bool SameCape(const Actor& target) const
    {
        return cape > 0 && cape == target.cape;
    }

    // With PK off, only the announced enemy guild is open to an attack. The
    // scenes store 0xFFFF without a war; 0 is the guild of a player that has none.
    constexpr bool MayAttackPlayer(const Actor& target) const
    {
        return pkMode || target.guild && warGuild == target.guild;
    }

    // Targets that an attack skill collects around the caster or the aim.
    constexpr bool MayHitInArea(const Actor& target) const
    {
        if (OwnGuild(target) || target.party || target.inTown ||
            (target.player || target.summon) && !target.inPkZone)
            return false;
        if (!target.inPkZone)
            return true;
        return (pkMode || !SameCape(target)) &&
            (!target.player && !target.summon || MayAttackPlayer(target));
    }

    // One selected target, before the range check.
    constexpr bool MaySelect(const Actor& target, bool aggressive) const
    {
        if (target.summon && !MayAttackPlayer(target))
            return false;
        if (!aggressive)
            return (target.player || target.party || target.summon) && (inPkZone || !target.inPkZone);
        if (inTown || target.inTown || OwnGuild(target))
            return false;
        if ((target.player || target.party) && !(inPkZone && target.inPkZone) || target.summon && !target.inPkZone)
            return false;
        return !target.player || !target.guild || MayAttackPlayer(target);
    }

    // Actors that a right click treats as part of the scenery.
    constexpr bool IgnoresOnClick(const Actor& target) const
    {
        if (target.party || OwnGuild(target))
            return true;
        return !pkMode && (target.player && target.inPkZone && cape > 0 && !target.cape ||
            target.summon && target.guild && warGuild != target.guild);
    }
};
}
