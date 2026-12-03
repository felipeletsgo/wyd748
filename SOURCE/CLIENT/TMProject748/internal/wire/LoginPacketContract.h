#pragma once

#include <cstddef>
#include "CharacterLoginConfirmContract.h"

// S->C contracts for login and selection screens. Values are independent of legacy structs.
// The transport boundary can reject incomplete frames before any scene cast.
constexpr auto MSG_CNFAccountLogin_Opcode = 0x10A;
constexpr auto MSG_CNFNewCharacter_Opcode = 0x110;
constexpr auto MSG_CNFDeleteCharacter_Opcode = 0x112;
constexpr auto MSG_CNFCharacterLoginFail_Opcode = 0x119;
constexpr auto MSG_CNFNewCharacterFail_Opcode = 0x11A;
constexpr auto MSG_AlreadyPlaying_Opcode = 0x11C;

constexpr std::size_t kAccountLoginConfirmPacketSize = 2360;
constexpr std::size_t kCharacterSelectionUpdatePacketSize = 1288;
constexpr std::size_t kSelectionFailurePacketSize = 12;
constexpr unsigned int kAccountLoginSceneId = 0x7532;

// A field return carries the departing player ID in the account snapshot.
inline constexpr bool IsCharacterSelectionReturn(unsigned int id, unsigned int activeCharacterId)
{
	return id != 0 && id != kAccountLoginSceneId && id == activeCharacterId;
}

enum class LoginPacketKind
{
	Unknown,
	AccountLogin,
	CharacterCreated,
	CharacterDeleted,
	CharacterLogin,
	CharacterLoginRejected,
	CharacterCreateRejected,
	AlreadyPlaying
};

// Map login opcodes. The receive gate checks the remaining consumer contracts.
inline LoginPacketKind ClassifyLoginPacket(unsigned int opcode)
{
	if (opcode == MSG_CNFAccountLogin_Opcode) return LoginPacketKind::AccountLogin;
	if (opcode == MSG_CNFNewCharacter_Opcode) return LoginPacketKind::CharacterCreated;
	if (opcode == MSG_CNFDeleteCharacter_Opcode) return LoginPacketKind::CharacterDeleted;
	if (opcode == MSG_CNFCharacterLogin_Opcode) return LoginPacketKind::CharacterLogin;
	if (opcode == MSG_CNFCharacterLoginFail_Opcode) return LoginPacketKind::CharacterLoginRejected;
	if (opcode == MSG_CNFNewCharacterFail_Opcode) return LoginPacketKind::CharacterCreateRejected;
	if (opcode == MSG_AlreadyPlaying_Opcode) return LoginPacketKind::AlreadyPlaying;
	return LoginPacketKind::Unknown;
}

inline std::size_t LoginPacketExpectedSize(LoginPacketKind kind)
{
	switch (kind)
	{
	case LoginPacketKind::AccountLogin: return kAccountLoginConfirmPacketSize;
	case LoginPacketKind::CharacterCreated:
	case LoginPacketKind::CharacterDeleted: return kCharacterSelectionUpdatePacketSize;
	case LoginPacketKind::CharacterLogin: return kCharacterLoginConfirmPacketSize;
	case LoginPacketKind::CharacterLoginRejected:
	case LoginPacketKind::CharacterCreateRejected:
	case LoginPacketKind::AlreadyPlaying: return kSelectionFailurePacketSize;
	default: return 0;
	}
}
