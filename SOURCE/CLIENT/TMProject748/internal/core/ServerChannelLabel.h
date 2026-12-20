#pragma once

#include "ServerStatus.h"
#include <cstddef>
#include <cstring>

// Keep the existing 14-column FULL marker without reading past the label's
// terminator or relying on bytes left over from a previous channel.
inline bool AppendFullChannelLabel(char* label, std::size_t capacity, const char* marker = "FULL")
{
    constexpr std::size_t markerColumn = 14;
    const auto bytes = std::strlen(marker) + 1;
    if (!label || capacity < markerColumn + bytes)
        return false;

    const auto* end = static_cast<const char*>(std::memchr(label, '\0', capacity));
    if (!end)
        return false;

    const std::size_t length = static_cast<std::size_t>(end - label);
    if (length < markerColumn)
        std::memset(label + length, ' ', markerColumn - length);
    std::memcpy(label + markerColumn, marker, bytes);
    return true;
}

inline void MarkChannel(char* text, std::size_t size, ChannelCapacity::State state, bool portuguese)
{
    if (state == ChannelCapacity::State::Full)
        AppendFullChannelLabel(text, size, portuguese ? "LOT." : "FULL");
    else if (state == ChannelCapacity::State::Unknown)
        AppendFullChannelLabel(text, size, "?");
}
