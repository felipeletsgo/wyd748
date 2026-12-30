#pragma once

#include "MessageHeader.h"
#include <cstddef>

// Coordinated WYD-Go requests, quotes and one-time confirmations. The server
// owns every value; the client repeats the identity and the token of a quote.
#pragma pack(push, 1)
namespace shop_control
{
constexpr unsigned short Opcode = 0xE79;
struct Packet
{
    MSG_STANDARD Header;
    unsigned char Version;
    unsigned char Action;
    unsigned short Shop;
    unsigned long long Serial;
};
static_assert(sizeof(Packet) == 24 && offsetof(Packet, Shop) == 14 && offsetof(Packet, Serial) == 16);
}

namespace recruit_fee
{
constexpr unsigned short Opcode = 0xE7B;
struct Packet
{
    MSG_STANDARD Header;
    unsigned char Version;
    unsigned char Reserved;
    unsigned short Target;
    unsigned int Request;
    unsigned int Fee;
};
static_assert(sizeof(Packet) == 24 && offsetof(Packet, Target) == 14 && offsetof(Packet, Fee) == 20);
}

namespace merchant_list
{
constexpr unsigned short Opcode = 0x7F45;
struct Packet
{
    MSG_STANDARD Header;
    unsigned short Npc;
    unsigned short Version;
    unsigned int Generation;
};
static_assert(sizeof(Packet) == 20 && offsetof(Packet, Generation) == 16);
}

namespace seal_selection
{
constexpr unsigned short Opcode = 0x7F48;
struct Request
{
    MSG_STANDARD Header;
    unsigned char Version;
    unsigned char Slot;
    unsigned short Reserved;
    unsigned int Sequence;
    unsigned char Item[8];
};
struct Reply
{
    Request Selection;
    unsigned char Token[8];
};
static_assert(sizeof(Request) == 28 && offsetof(Request, Sequence) == 16 && offsetof(Request, Item) == 20);
static_assert(sizeof(Reply) == 36);
}

namespace celestial_quote
{
constexpr unsigned short Opcode = 0x7F51;
constexpr unsigned short DecisionOpcode = 0x7F52;
struct Packet
{
    MSG_STANDARD Header;
    unsigned char Version;
    unsigned char Operation;
    unsigned char Slot;
    unsigned char Class;
    unsigned short Item;
    unsigned char Chance;
    unsigned char Reserved;
    unsigned int Fame;
    unsigned short Ingredient;
    unsigned char Count;
    unsigned char Reserved2;
    unsigned int Request;
    unsigned char Token[16];
};
// Action 0 asks for a quote, 1 accepts it and 2 refuses it.
struct Decision
{
    MSG_STANDARD Header;
    unsigned char Version;
    unsigned char Action;
    unsigned char Slot;
    unsigned char Reserved;
    unsigned int Request;
    unsigned char Token[16];
};
static_assert(sizeof(Packet) == 48 && offsetof(Packet, Item) == 16 && offsetof(Packet, Fame) == 20 &&
    offsetof(Packet, Ingredient) == 24 && offsetof(Packet, Request) == 28 && offsetof(Packet, Token) == 32);
static_assert(sizeof(Decision) == 36 && offsetof(Decision, Request) == 16 && offsetof(Decision, Token) == 20);
}

namespace kibita_quote
{
constexpr unsigned short Opcode = 0xE76;
constexpr unsigned short ConfirmOpcode = 0xE77;
enum Action : unsigned char { Citizenship = 1, PermanentSoul = 3, Reset = 4, Sefirot = 5 };
struct Packet
{
    MSG_STANDARD Header;
    unsigned short Version;
    unsigned char Action;
    unsigned char Flags;
    unsigned short Npc;
    unsigned short Item;
    unsigned int Gold;
    unsigned int Count;
    unsigned int Benefit;
    unsigned char Token[16];
};
struct Confirm
{
    MSG_STANDARD Header;
    unsigned short Version;
    unsigned char Action;
    unsigned char Reserved;
    unsigned short Npc;
    unsigned short Reserved2;
    unsigned char Token[16];
};
static_assert(sizeof(Packet) == 48 && offsetof(Packet, Action) == 14 && offsetof(Packet, Npc) == 16 &&
    offsetof(Packet, Gold) == 20 && offsetof(Packet, Benefit) == 28 && offsetof(Packet, Token) == 32);
static_assert(sizeof(Confirm) == 36 && offsetof(Confirm, Npc) == 16 && offsetof(Confirm, Token) == 20);
}
#pragma pack(pop)
