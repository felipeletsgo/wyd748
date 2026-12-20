#pragma once

namespace merchant_quote
{
// The server applies Trade and city tax before it publishes this generation.
constexpr const unsigned int* Total(unsigned int generation, int slot, const unsigned int (&prices)[27])
{
    return generation && slot >= 0 && slot < 27 ? &prices[slot] : nullptr;
}
}
