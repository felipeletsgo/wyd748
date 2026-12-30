#pragma once

// Animation set and swing shadows of the weapons in both hands.
namespace weapon_stance
{
// EF_WTYPE and EF_POS of each hand. The left hand is the main hand.
struct Hands
{
    int leftType, rightType;
    unsigned int leftPos, rightPos;
};

// A negative set keeps the current animation set.
struct Stance
{
    int set = -1;
    bool rightShadow = false;
    bool leftShadow = false;
};

constexpr int kKeep = -1;
constexpr unsigned int kMainHand = 64;
constexpr unsigned int kShield = 128;
constexpr unsigned int kPaired = 192;

constexpr Stance Left(int set) { return {set, false, true}; }
constexpr Stance Both(int set) { return {set, true, true}; }
constexpr Stance None(int set) { return {set, false, false}; }
constexpr Stance MainHandOnly(const Hands& hands, int set) { return hands.leftPos == kMainHand ? Left(set) : None(kKeep); }

// Sets of a one-handed weapon that has a free off hand, a shield, or a second
// weapon with the position mask 196.
constexpr Stance OneHanded(const Hands& hands, int alone, int withShield)
{
    if (hands.rightPos == kShield)
        return Left(withShield);
    if (!hands.rightType)
        return Left(alone);
    return hands.rightPos == 196 ? Both(4) : None(kKeep);
}

constexpr Stance Unarmed(const Hands& hands) { return hands.leftType == 41 ? Both(0) : None(0); }

constexpr Stance Mounted(const Hands& hands)
{
    if (!hands.leftType && hands.rightPos == kShield)
        return None(3);
    if (hands.leftPos == kPaired && hands.rightPos == kPaired)
        return Both(2);
    switch (hands.leftType)
    {
    case 1: case 2: case 11: case 12: case 31: case 61: case 62:
        return !hands.rightType || hands.rightPos == kShield ? Left(1) : None(1);
    case 3: case 13: case 21: case 22: case 23: case 32: case 33: case 63:
        return MainHandOnly(hands, 4);
    case 101: return Left(5);
    case 102: case 103: return MainHandOnly(hands, 1);
    }
    return Unarmed(hands);
}

constexpr Stance MaleOnFoot(const Hands& hands)
{
    if (!hands.leftType && hands.rightPos == kShield)
        return None(2);
    if (hands.leftPos == kPaired && hands.rightPos == kPaired)
        return Both(4);
    switch (hands.leftType)
    {
    case 1: case 11: case 31: case 61: return OneHanded(hands, 1, 1);
    case 2: case 12: case 62: return OneHanded(hands, 5, 3);
    case 3: case 63: return Left(6);
    case 13: return MainHandOnly(hands, 7);
    case 21: case 22: case 23: return MainHandOnly(hands, 8);
    case 32: case 33: return Left(5);
    case 101: return Left(3);
    case 102: case 103: return MainHandOnly(hands, 10);
    case 104: return MainHandOnly(hands, 9);
    }
    return Unarmed(hands);
}

constexpr Stance FemaleOnFoot(const Hands& hands)
{
    if (!hands.leftType && hands.rightPos == kShield)
        return None(2);
    if (hands.leftPos == kPaired && hands.rightPos == kPaired)
        return Both(4);
    switch (hands.leftType)
    {
    case 1: case 2: case 11: case 12: case 31: case 61: case 62: return OneHanded(hands, 1, hands.rightType ? 3 : 1);
    case 3: case 63: return Left(10);
    case 13: return Left(7);
    case 21: case 22: case 23: return Left(5);
    case 32: case 33: return MainHandOnly(hands, 9);
    case 101: return MainHandOnly(hands, 6);
    case 102: case 103: return MainHandOnly(hands, 3);
    }
    return Unarmed(hands);
}

// Skeletons 2, 3 and 4 belong to monsters and mercenaries.
constexpr Stance Skeleton2(const Hands& hands, bool mounted)
{
    const Stance plain{0, false, hands.leftPos != 0};
    switch (hands.leftType)
    {
    case 101: return None(1);
    case 1: case 11: return Left(5);
    case 12: return Left(mounted ? 5 : 2);
    }
    if (!mounted && hands.rightPos == kShield)
        return Left(5);
    switch (hands.leftType)
    {
    case 13: return Left(mounted ? 5 : 3);
    case 21: return mounted ? plain : Left(3);
    case 31: case 32: case 33: return Left(mounted ? 5 : 4);
    }
    return plain;
}

constexpr Stance Skeleton4(const Hands& hands)
{
    switch (hands.leftType)
    {
    case 1: case 11: case 61: return Left(1);
    case 13: case 21: case 22: case 23: return Left(2);
    case 102: case 103: return None(3);
    }
    return {0, false, hands.leftPos != 0};
}

// Forms with their own animation table. False selects the skeleton rule.
constexpr bool OfForm(int formClass, const Hands& hands, Stance& stance)
{
    switch (formClass)
    {
    case 36:
        switch (hands.leftType)
        {
        case 1: case 31: case 61: stance = Left(11); break;
        case 11: stance = Left(15); break;
        case 13: stance = Left(12); break;
        case 21: case 22: case 23: stance = Left(13); break;
        case 3: case 63: stance = Left(14); break;
        default: stance = Left(kKeep); break;
        }
        return true;
    case 37: stance = Left(11); return true;
    case 60:
        if (hands.leftType == 41 && !hands.rightPos)
            stance = {0, true, false};
        else if (hands.leftType == 11 && hands.rightPos == kShield)
            stance = {1, true, false};
        else
            stance = Both(hands.leftType == 11 && hands.rightPos == kPaired ? 4 : 0);
        return true;
    case 61: stance = Left(1); return true;
    case 62:
        switch (hands.leftType)
        {
        case 1: case 2: case 11: case 12: case 31: case 61: case 62: stance = Both(1); break;
        default: stance = None(0); break;
        }
        return true;
    }
    return false;
}

constexpr Stance OfSkeleton(int skeleton, int skinMeshType, int faceMesh, bool mounted, const Hands& hands)
{
    if (skeleton == 0)
        return mounted ? Mounted(hands) : MaleOnFoot(hands);
    switch (skinMeshType)
    {
    case 1: return mounted ? Mounted(hands) : FemaleOnFoot(hands);
    case 2: return Skeleton2(hands, mounted);
    case 3: return None(mounted || faceMesh == 0 ? 0 : faceMesh == 1 ? 1 : kKeep);
    case 4: return Skeleton4(hands);
    }
    return None(kKeep);
}
}
