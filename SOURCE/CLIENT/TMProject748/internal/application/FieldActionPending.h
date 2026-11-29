#pragma once

#include <cstdint>

namespace field_action
{
    // The native result has no request ID. Keep its slot until a terminal
    // reply or a new socket generation, including across a field reload.
    class Pending
    {
    public:
        static constexpr unsigned int TimeoutMs = 10000;

        bool Waiting(std::uint64_t connection) const
        {
            return active_ && connection_ == connection;
        }

        void Begin(std::uint64_t connection, unsigned int now)
        {
            connection_ = connection;
            startedAt_ = now;
            active_ = true;
            warned_ = false;
        }

        bool WarnIfOverdue(std::uint64_t connection, unsigned int now)
        {
            if (!Waiting(connection) || warned_ || now - startedAt_ < TimeoutMs)
                return false;
            warned_ = true;
            return true;
        }

        bool Finish(std::uint64_t connection)
        {
            if (!Waiting(connection))
                return false;
            active_ = false;
            return true;
        }

    private:
        std::uint64_t connection_ = 0;
        unsigned int startedAt_ = 0;
        bool active_ = false;
        bool warned_ = false;
    };
}
