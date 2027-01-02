#pragma once

#include <cstdio>
#include <cstdint>

// Winning cells alternate two texture sets each 500 ms (WYD.exe 7.48, 0x40ACD2).
constexpr int ReelBoxTexture(std::uint32_t now) { return now / 500u % 2u ? 351 : 350; }

// The accumulated jackpot rises to a new value in steps (0x40B57F). A lower
// value appears at once.
class ReelCounter
{
public:
    std::uint32_t Shown() const { return shown_; }

    void Set(std::uint32_t target)
    {
        target_ = target;
        if (shown_ > target_)
            shown_ = target_;
    }

    bool Step()
    {
        if (shown_ == target_)
            return false;
        const std::uint32_t rest = target_ - shown_;
        const std::uint64_t part = rest / 500u;
        const std::uint64_t step = part * part + 1u;
        shown_ = step < rest ? shown_ + static_cast<std::uint32_t>(step) : target_;
        return true;
    }

private:
    std::uint32_t target_ = 0;
    std::uint32_t shown_ = 0;
};

class ReelPrize
{
public:
    void Clear() { amount_ = -1; }
    void Receive(std::int32_t amount, std::uint64_t connection)
    {
        amount_ = amount;
        connection_ = connection;
    }

    bool Won() const { return amount_ > 0; }

    bool Finish(std::uint64_t connection, bool visible, bool rolling, const char* format, char (&text)[48])
    {
        if (!visible || connection != connection_) Clear();
        if (rolling || amount_ < 0) return false;
        std::snprintf(text, sizeof(text), format, static_cast<int>(amount_));
        Clear();
        return true;
    }

private:
    std::int32_t amount_ = -1;
    std::uint64_t connection_{};
};
