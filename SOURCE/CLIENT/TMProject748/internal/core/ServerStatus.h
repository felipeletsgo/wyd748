#pragma once

#include <cerrno>
#include <array>
#include <climits>
#include <cctype>
#include <cstddef>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <string>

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

inline std::string ChannelFeedURL(std::string url)
{
    constexpr char legacy[] = "/SrvCont.htm";
    constexpr auto length = sizeof(legacy) - 1;
    if (url.size() >= length && url.compare(url.size()-length, length, legacy) == 0)
        url.replace(url.size()-length, length, "/api/v1/channel-status");
    return url;
}

struct ChannelCapacity
{
    int count = -1;
    int limit = 0;
    int stamp = 0;

    enum class State { Unknown, Available, Full };
    State Availability(long long now = std::time(nullptr)) const
    {
        const auto age = now - 1700000000LL - stamp;
        if (count < 0 || limit < 1 || limit > 10000 || count > limit || stamp <= 0 || age < 0 || age >= 15)
            return State::Unknown;
        return count == limit ? State::Full : State::Available;
    }
};

struct ServerStatus
{
    static constexpr std::size_t PopulationCount = 10;
    std::array<int, PopulationCount + 2> values;
    std::array<ChannelCapacity, PopulationCount> channels{};
    bool complete = false;
    bool versioned = false;

    explicit ServerStatus(const char* text, std::size_t requiredValues = 2)
    {
        values.fill(-1);
        std::array<int, 28> data{};
        const auto n = ParseServerStatus(text, data.data(), data.size());
        if (data[0] == -101) {
            if (n != data.size()) return;
            for (std::size_t slot = 1; slot < PopulationCount; ++slot) {
                const auto j = 1 + (slot-1)*3;
                channels[slot] = {data[j], data[j+1], data[j+2]};
            }
            versioned = complete = true;
            return;
        }
        complete = n >= requiredValues && n <= values.size();
        if (complete)
            std::memcpy(values.data(), data.data(), n * sizeof(int));
        if (!complete)
            values.fill(-1);
    }

    ChannelCapacity Capacity(int slot) const
    {
        return slot > 0 && slot < static_cast<int>(PopulationCount) ? channels[slot] : ChannelCapacity{};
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
