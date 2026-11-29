#pragma once

#include <cerrno>
#include <array>
#include <climits>
#include <cctype>
#include <cstddef>
#include <cstdlib>
#include <cstring>

// The status feed is advisory. Accept actual line endings as well as the
// literal "\n" separators. Reject a malformed or oversized response.
inline std::size_t ParseServerStatus(const char* text, int* values, std::size_t capacity)
{
    if (!text || !values)
        return 0;

    std::size_t count = 0;
    const char* cursor = text;
    while (true) {
        while (*cursor && std::isspace(static_cast<unsigned char>(*cursor)))
            ++cursor;
        if (cursor[0] == '\\' && cursor[1] == 'n') {
            cursor += 2;
            continue;
        }
        if (!*cursor)
            return count;
        if (count == capacity)
            return 0;

        errno = 0;
        char* end = nullptr;
        const long value = std::strtol(cursor, &end, 10);
        if (end == cursor || errno == ERANGE || value < INT_MIN || value > INT_MAX)
            return 0;
        cursor = end;
        if (*cursor && !std::isspace(static_cast<unsigned char>(*cursor)) &&
            !(cursor[0] == '\\' && cursor[1] == 'n'))
            return 0;
        values[count++] = static_cast<int>(value);
    }
}

struct ServerStatus
{
    static constexpr std::size_t PopulationCount = 10;
    std::array<int, PopulationCount + 2> values;
    bool complete = false;

    explicit ServerStatus(const char* text, std::size_t requiredValues = 2)
    {
        values.fill(-1);
        complete = ParseServerStatus(text, values.data(), values.size()) >= requiredValues;
        if (!complete)
            values.fill(-1);
    }

    int Population(int slot) const
    {
        return slot > 0 && static_cast<std::size_t>(slot) < PopulationCount ? values[slot] : -1;
    }
    int Week() const { return values[PopulationCount]; }
    int Day() const { return values[PopulationCount + 1]; }
};

// Slot zero is reserved. Slots ten and eleven in the feed hold calendar data.
// A compact feed must still provide a count for every represented endpoint.
template <std::size_t Count, std::size_t CellSize>
inline std::size_t RequiredServerStatusValues(const char (&channels)[Count][CellSize])
{
    const auto limit = Count < ServerStatus::PopulationCount ? Count : ServerStatus::PopulationCount;
    for (std::size_t slot = limit; slot > 2; --slot)
        if (channels[slot - 1][0] && std::memchr(channels[slot - 1], 0, CellSize))
            return slot;
    return 2;
}
