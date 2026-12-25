#pragma once

#include "FieldInteractionPolicy.h"
#include "../wire/ServerWarLetterContract.h"

#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <limits>

// Local validation of the field-scene numeric/name input prompt (B_IG_OK).
// The scene keeps control lookup, messages, focus, packets and every mode's
// action. This decides only which existing rejection, if any, applies.
namespace coin_input
{
constexpr int kRuneDonationMode = 7;

// Reports any byte outside '0'..'9' (plain char comparison, as in the scene),
// then rewrites '%' to '!' in place. The scan precedes the rewrite.
inline bool ScanAndSanitize(char* text, int length)
{
    bool nonDigit = false;
    for (int n = 0; n < length; ++n) {
        if (text[n] < '0' || text[n] > '9') {
            nonDigit = true;
            break;
        }
    }
    for (int n = 0; n < length; ++n) {
        if (text[n] == '%')
            text[n] = '!';
    }
    return nonDigit;
}

enum class Rejection
{
    None,
    Empty,                  // refocus only
    InvalidAmount,          // message 34, also hides the optional chat selector
    InvalidName,            // message 409 (mode 12)
    AutoTradeNonPositive,   // message 34 (mode 4)
    AutoTradeAboveLimit,    // message 143 with the gold limit (mode 4)
    ServerWarChannel        // message 34 (server-war declare/refuse modes)
};

// Modes whose text is not a currency amount checked against the carried coin.
constexpr bool SkipsAmountCheck(int mode)
{
    return mode == 12 || mode == 11 || mode == 8 || mode == 3 || mode == 6;
}

// Largest amount that the 32-bit unsigned Parm/TradeMoney wire fields carry.
constexpr long long kMaxWireAmount = (std::numeric_limits<std::uint32_t>::max)();
constexpr std::size_t kMaxWireAmountDigits = std::numeric_limits<std::uint32_t>::digits10 + 1;

// Currency modes whose action narrows the amount to a 32-bit wire field with no
// later bound: Cargo deposit (0), trade gold (1), Cargo withdraw (2) and store
// gold (7). Modes 4, 9, 10 and 12 have their own later bounds.
constexpr bool NarrowsToWireAmount(int mode)
{
    return mode == 0 || mode == 1 || mode == 2 || mode == kRuneDonationMode;
}

constexpr long long kGoldCap = field_interaction::kGoldLimit;

constexpr long long AmountLimit(int mode, long long carried, long long cargo)
{
    if (mode == kRuneDonationMode)
        return carried;
    const long long source = mode == 2 ? cargo : carried;
    const long long destination = mode == 1 ? 0 : (mode == 2 ? carried : cargo);
    if (source < 0 || destination < 0 || destination >= kGoldCap)
        return 0;
    const long long room = kGoldCap - destination;
    return source < room ? source : room;
}

inline Rejection Validate(int mode, std::size_t length, bool nonDigit, long long value,
    long long carried, long long cargo)
{
    if (length == 0)
        return Rejection::Empty;
    if (!SkipsAmountCheck(mode) && (nonDigit || value < 0))
        return Rejection::InvalidAmount;
    if (NarrowsToWireAmount(mode) &&
        (value > kMaxWireAmount || value > AmountLimit(mode, carried, cargo) ||
            (mode != 1 && value == 0) ||
            (mode == kRuneDonationMode && value < 50000000 && value % 1000000 != 0)))
        return Rejection::InvalidAmount;
    if (nonDigit && mode == 12)
        return Rejection::InvalidName;
    if (mode == 4 && !field_interaction::IsValidAutoTradePrice(value))
        return value <= 0 ? Rejection::AutoTradeNonPositive : Rejection::AutoTradeAboveLimit;
    if ((mode == kDeclareServerWarPromptMode || mode == kRefuseServerWarPromptMode) &&
        !IsEncodableServerWarTargetChannel(value))
        return Rejection::ServerWarChannel;
    return Rejection::None;
}

// Adds gold to a displayed balance and stops at the limit.
constexpr void AddGold(unsigned int& balance, unsigned int amount)
{
    const long long total = static_cast<long long>(balance) + amount;
    balance = static_cast<unsigned int>(total < kGoldCap ? total : kGoldCap);
}

// Applies a confirmed Cargo transfer to the two displayed balances. A stale
// balance stops at zero or at the limit; unsigned gold must never wrap.
constexpr void MoveGold(unsigned int& from, unsigned int& to, unsigned int amount)
{
    from = amount < from ? from - amount : 0;
    AddGold(to, amount);
}

// Writes gold in the place of the single %d of a message. printf %d shows a
// negative number above 2,147,483,647.
template <std::size_t Size>
bool FormatGold(char (&text)[Size], const char* pattern, unsigned int gold)
{
    const char* const mark = pattern ? std::strstr(pattern, "%d") : nullptr;
    const int written = mark ? std::snprintf(text, Size, "%.*s%u%s",
        static_cast<int>(mark - pattern), pattern, gold, mark + 2) : -1;
    if (written >= 0 && static_cast<std::size_t>(written) < Size)
        return true;
    text[0] = '\0';
    return false;
}

enum class AllSource { None, Carried, Cargo };

// Source for the "all" shortcut, which only fills the prompt.
constexpr AllSource AllAmountSource(int mode)
{
    if (!mode || mode == 1 || mode == kRuneDonationMode)
        return AllSource::Carried;
    if (mode == 2)
        return AllSource::Cargo;
    return AllSource::None;
}
}
