#include "../internal/application/FieldCoinInputPolicy.h"

#include <cstdio>
#include <cstring>
#include <initializer_list>

namespace
{
// Use the server balance equations independently of the prompt's maximum.
coin_input::Rejection Expected(int mode, std::size_t length, bool bFind,
    long long nInputValue, unsigned int coin, unsigned int cargo)
{
    if (length == 0)
        return coin_input::Rejection::Empty;
    if (mode != 12 && mode != 11 && mode != 8 && mode != 3 && mode != 6) {
        if (bFind || nInputValue < 0)
            return coin_input::Rejection::InvalidAmount;
        if (mode == 0 && (!nInputValue || nInputValue > coin || cargo + nInputValue > 4000000000LL))
            return coin_input::Rejection::InvalidAmount;
        if (mode == 2 && (!nInputValue || nInputValue > cargo || coin + nInputValue > 4000000000LL))
            return coin_input::Rejection::InvalidAmount;
        if (mode == 1 && (nInputValue > coin || nInputValue > 4000000000LL))
            return coin_input::Rejection::InvalidAmount;
        if (mode == 7 && (!nInputValue || nInputValue > coin ||
            (nInputValue < 50000000 && nInputValue % 1000000 != 0)))
            return coin_input::Rejection::InvalidAmount;
    }
    if (bFind == true && mode == 12)
        return coin_input::Rejection::InvalidName;
    if (mode == 4 && !field_interaction::IsValidAutoTradePrice(nInputValue))
        return nInputValue <= 0 ? coin_input::Rejection::AutoTradeNonPositive
                                : coin_input::Rejection::AutoTradeAboveLimit;
    if ((mode == kDeclareServerWarPromptMode || mode == kRefuseServerWarPromptMode) &&
        !IsEncodableServerWarTargetChannel(nInputValue))
        return coin_input::Rejection::ServerWarChannel;
    return coin_input::Rejection::None;
}

static_assert(coin_input::AllAmountSource(0) == coin_input::AllSource::Carried, "Mode 0 uses carried coin");
static_assert(coin_input::AllAmountSource(1) == coin_input::AllSource::Carried, "Mode 1 uses carried coin");
static_assert(coin_input::AllAmountSource(7) == coin_input::AllSource::Carried, "Mode 7 uses carried coin");
static_assert(coin_input::AllAmountSource(2) == coin_input::AllSource::Cargo, "Mode 2 uses cargo coin");
static_assert(coin_input::AllAmountSource(4) == coin_input::AllSource::None, "Mode 4 has no all amount");
static_assert(coin_input::kMaxWireAmountDigits == 10, "The unsigned wire amount has ten decimal digits");
}

int RunFieldCoinInputPolicyTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL field coin input: %s\n", message);
        }
    };

    // Scan precedes the '%' rewrite; only the rewrite mutates the buffer.
    struct Case { const char* input; bool nonDigit; const char* output; };
    for (const Case& item : {
        Case{"", false, ""}, Case{"0", false, "0"}, Case{"0123456789", false, "0123456789"},
        Case{"12a", true, "12a"}, Case{"-5", true, "-5"}, Case{" 5", true, " 5"},
        Case{"5%", true, "5!"}, Case{"%%", true, "!!"}, Case{"\x80" "1", true, "\x80" "1"},
        Case{"/", true, "/"}, Case{":", true, ":"}, Case{"1%2%3", true, "1!2!3"}}) {
        char buffer[32]{};
        std::memcpy(buffer, item.input, std::strlen(item.input) + 1);
        const bool nonDigit = coin_input::ScanAndSanitize(buffer, static_cast<int>(std::strlen(buffer)));
        check(nonDigit == item.nonDigit, "non-digit scan");
        check(!std::strcmp(buffer, item.output), "percent rewrite");
    }
    // A shorter length leaves the remainder untouched.
    char partial[] = "1%2%";
    coin_input::ScanAndSanitize(partial, 2);
    check(!std::strcmp(partial, "1!2%"), "rewrite is bounded by the supplied length");

    const long long values[]{-2147483649LL, -1, 0, 1, 99, 100, 101, 2000000000LL, 2147483647LL, 2147483648LL,
        3999999999LL, 4000000000LL, 4000000001LL, 4294967295LL, 4294967297LL};
    const unsigned int coins[]{0, 100, 2147483647, 2147483648u, 4000000000u, 4294967295u};
    for (int mode = -1; mode <= 14; ++mode)
        for (std::size_t length : {std::size_t{0}, std::size_t{1}, std::size_t{12}})
            for (int nonDigit = 0; nonDigit < 2; ++nonDigit)
                for (long long value : values)
                    for (unsigned int coin : coins) {
                        for (unsigned int cargo : coins) {
                            const auto expected = Expected(mode, length, nonDigit != 0, value, coin, cargo);
                            const auto actual = coin_input::Validate(mode, length, nonDigit != 0, value, coin, cargo);
                            check(actual == expected, "rejection matches the operation and both balances");
                        }
                    }

    for (int mode = -1; mode <= 14; ++mode) {
        const auto source = coin_input::AllAmountSource(mode);
        const auto expected = (!mode || mode == 1 || mode == 7) ? coin_input::AllSource::Carried
            : mode == 2 ? coin_input::AllSource::Cargo : coin_input::AllSource::None;
        check(source == expected, "all-amount source");
    }
    // A displayed balance never wraps, and gold above INT_MAX stays positive.
    for (unsigned int from : coins)
        for (unsigned int to : coins)
            for (unsigned int amount : {0u, 1u, 200u, 2147483648u, 4000000000u, 4294967295u}) {
                unsigned int source = from, destination = to;
                coin_input::MoveGold(source, destination, amount);
                const long long rest = static_cast<long long>(from) - amount;
                const long long total = static_cast<long long>(to) + amount;
                check(source == (rest > 0 ? rest : 0) && destination == (total < 4000000000LL ? total : 4000000000LL),
                    "a Cargo transfer stops at zero and at the limit");
            }
    char text[64];
    check(coin_input::FormatGold(text, "Selling Price : %d", 4000000000u) && !std::strcmp(text, "Selling Price : 4000000000") &&
        coin_input::FormatGold(text, "at most %d Gold.", 2147483648u) && !std::strcmp(text, "at most 2147483648 Gold."),
        "gold messages show the unsigned amount");
    char small[8];
    check(!coin_input::FormatGold(text, "no mark", 1) && !text[0] && !coin_input::FormatGold(text, nullptr, 1) &&
        !coin_input::FormatGold(small, "%d Gold", 4000000000u) && !small[0],
        "an invalid gold message stays empty");
    return failures;
}
