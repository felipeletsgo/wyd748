#pragma once

#include <cstdio>
#include <cstdint>

class ReelPrize
{
public:
    void Clear() { amount_ = -1; }
    void Receive(std::int32_t amount, std::uint64_t connection)
    {
        amount_ = amount;
        connection_ = connection;
    }

    bool Finish(std::uint64_t connection, bool visible, bool rolling, bool pt, char (&text)[48])
    {
        if (!visible || connection != connection_) Clear();
        if (rolling || amount_ < 0) return false;
        std::snprintf(text, sizeof(text), pt ? "Pr\xEAmio: %d" : "Prize: %d", static_cast<int>(amount_));
        Clear();
        return true;
    }

private:
    std::int32_t amount_ = -1;
    std::uint64_t connection_{};
};
