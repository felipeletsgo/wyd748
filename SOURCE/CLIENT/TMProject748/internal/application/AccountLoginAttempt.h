#pragma once
#include <cstdint>

// One outstanding authentication request per selected connection. The scene
// closes the socket on cancellation; a response without a pending request
// cannot change the selected channel or enter character selection.
class AccountLoginAttempt
{
public:
    static constexpr std::uint64_t ResponseTimeoutMs = 15000;

    bool Begin(std::uint64_t now)
    {
        if (pending_)
            return false;
        pending_ = true;
        started_ = now;
        return true;
    }

    bool Resolve()
    {
        const bool wasPending = pending_;
        pending_ = false;
        return wasPending;
    }

    bool Pending() const { return pending_; }
    bool Expire(std::uint64_t now)
    {
        return pending_ && now - started_ >= ResponseTimeoutMs && Resolve();
    }

private:
    bool pending_ = false;
    std::uint64_t started_ = 0;
};
