#pragma once

#include "MessageHeader.h"
#include <cstddef>
#include <cstdint>

// Bet request C->S and result S->C. The server owns the balance, prize, and
// jackpot; these types only preserve the UI wire contract.
constexpr auto MSG_DoJackpotBet_Opcode = 0x2BE;
constexpr auto MSG_ResultGamble_Opcode = 0x1BF;

namespace gamble_bet
{
	constexpr int Minimum = 1'000;
	constexpr int Maximum = 1'000'000;
	constexpr int LargeStep = 100'000;

	constexpr bool IsValid(int bet)
	{
		return bet >= Minimum && bet <= Maximum && bet % Minimum == 0;
	}

	constexpr int Adjust(int bet, int step, unsigned int balance)
	{
		const int next = bet + step;
		if (step < 0)
			return next < Minimum ? Minimum : next;
		const int upper = balance < static_cast<unsigned int>(Maximum)
			? static_cast<int>(balance) / Minimum * Minimum : Maximum;
		if (upper <= bet)
			return bet;
		return next < upper ? next : upper;
	}
}

struct MSG_DoJackpotBet
{
	MSG_STANDARD Header;
	std::int32_t GambleType;
	std::int32_t Bet;
};
struct MSG_ResultGamble
{
	MSG_STANDARD Header;
	std::uint8_t Result[5];
	std::uint8_t StopPosition[3];
	std::uint8_t Reserved[8];
	std::int32_t Prize;
	std::uint32_t Jackpot;
};
static_assert(sizeof(MSG_DoJackpotBet) == 20, "WYD 7.48 gamble request must be 20 bytes");
static_assert(sizeof(MSG_ResultGamble) == 36, "WYD 7.48 gamble result must be 36 bytes");
static_assert(offsetof(MSG_DoJackpotBet, GambleType) == 12, "gamble type offset changed");
static_assert(offsetof(MSG_DoJackpotBet, Bet) == 16, "gamble bet offset changed");
static_assert(offsetof(MSG_ResultGamble, Result) == 12, "gamble result offset changed");
static_assert(offsetof(MSG_ResultGamble, StopPosition) == 17, "gamble stops offset changed");
static_assert(offsetof(MSG_ResultGamble, Prize) == 28, "gamble prize offset changed");
static_assert(offsetof(MSG_ResultGamble, Jackpot) == 32, "gamble jackpot offset changed");
