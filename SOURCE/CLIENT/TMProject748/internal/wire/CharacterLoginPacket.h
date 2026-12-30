#pragma once

#include "MessageHeader.h"

// Existing C->S request. Only the server decides admission for the slot.
// Force and SecretCode remain present and zero in the current scene flow.
constexpr auto MSG_CharacterLogin_Opcode = 0x213;
struct MSG_CharacterLogin
{
    MSG_STANDARD Header;
    int Slot;
    // Force holds the four bytes between Slot and the session proof.
    int Force;
    char SecretCode[16];
};

static_assert(sizeof(MSG_CharacterLogin) == 36, "Character login size changed");
static_assert(offsetof(MSG_CharacterLogin, Header) == 0, "Header offset changed");
static_assert(offsetof(MSG_CharacterLogin, Slot) == 12, "Slot offset changed");
static_assert(offsetof(MSG_CharacterLogin, Force) == 16, "Force offset changed");
static_assert(offsetof(MSG_CharacterLogin, SecretCode) == 20, "SecretCode offset changed");

// The request has only the opcode and the slot. The other bytes are zero.
inline MSG_CharacterLogin MakeCharacterLogin(int slot)
{
    MSG_CharacterLogin request{};
    request.Header.Type = MSG_CharacterLogin_Opcode;
    request.Slot = slot;
    return request;
}
