#pragma once

#include "../core/Basedef.h"

// Version 1 keeps the 156-byte native offer at the start of each frame.
namespace trade_session
{
constexpr unsigned short DecisionOpcode = 0xE71;
constexpr unsigned short StateOpcode = 0xE72;
constexpr int Slots = 15;
#pragma pack(push, 1)
struct Decision
{
    MSG_Trade Offer;
    unsigned char Version;
    unsigned char Action;
    unsigned short Reserved;
    unsigned long long Session;
    unsigned int Revision;
};
struct State
{
    Decision Body;
    // Each row is the body of the native capsule information frame.
    unsigned char Seals[Slots][40];
};
#pragma pack(pop)
static_assert(sizeof(MSG_Trade) == 156 && sizeof(MSG_CAPSULEINFO) == 12 + 40);
static_assert(sizeof(Decision) == 172 && offsetof(Decision, Session) == 160 && offsetof(Decision, Revision) == 168);
static_assert(sizeof(State) == 772);
}
