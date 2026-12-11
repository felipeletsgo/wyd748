#pragma once

#include "PacketView.h"

namespace packet_dispatch
{
    // Dispatch only frames with complete storage and envelopes.
    inline bool CanDispatch(const PacketView& packet, std::size_t minimumSize)
    {
        return packet.HasAtLeast(minimumSize);
    }
}
