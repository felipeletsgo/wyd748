#pragma once
#include "MessageHeader.h"
#include <cstdint>
#include <cstring>

namespace party_manager {
constexpr std::uint16_t RequestOpcode = 0x7F43, StateOpcode = 0x7F44, Version = 1;
constexpr unsigned int PageSize = 10, Capacity = 13;
enum Action : std::uint8_t { Browse, Create, Join, Publish, Hide, Kick, Transfer, Leave };
enum Status : std::uint8_t { OK, Unavailable, AlreadyJoined, NotLeader, Full, WrongPassword, Busy };
enum Mode : std::uint8_t { Unlisted, Open, Locked };

struct Request {
    MSG_STANDARD Header;
    std::uint16_t Protocol;
    std::uint8_t Action, Reserved;
    std::uint32_t ID, Offset, Group, View;
    std::uint16_t Target, Reserved2;
    char Password[24];
};

struct DirectoryRow {
    std::uint32_t Group, View;
    std::uint8_t Size, Mode;
    char Leader[17];
    std::uint8_t Reserved;
};

struct RosterRow {
    std::uint16_t ID;
    char Name[17];
    std::uint8_t Reserved;
};

struct State {
    MSG_STANDARD Header;
    std::uint16_t Protocol;
    std::uint8_t Status, Mode;
    std::uint32_t ID, Offset, Total, Group, View;
    std::uint8_t DirectoryCount, RosterCount;
    std::uint16_t Reserved;
    DirectoryRow Directory[PageSize];
    RosterRow Roster[Capacity];
};

static_assert(sizeof(Request) == 60 && offsetof(Request, Password) == 36, "party manager request v1");
static_assert(sizeof(DirectoryRow) == 28 && offsetof(DirectoryRow, Leader) == 10, "party directory row v1");
static_assert(sizeof(RosterRow) == 20 && offsetof(RosterRow, Name) == 2, "party roster row v1");
static_assert(sizeof(State) == 580 && offsetof(State, Directory) == 40 &&
    offsetof(State, Roster) == 320, "party manager state v1");

inline bool Parse(const void* bytes, std::size_t size, State& out) {
    if (!bytes || size != sizeof(State)) return false;
    State state{};
    std::memcpy(&state, bytes, sizeof(state));
    if (state.Header.Size != sizeof(State) || state.Header.Type != StateOpcode ||
        state.Header.ID != 0x7530 || state.Protocol != Version || !state.ID ||
        state.Status > Busy || state.Mode > Locked || state.Reserved ||
        state.DirectoryCount > PageSize || state.RosterCount > Capacity ||
        state.Offset % PageSize || state.Offset > state.Total ||
        state.DirectoryCount > state.Total - state.Offset ||
        (state.Total && !state.DirectoryCount) ||
        ((state.Group != 0) != (state.RosterCount != 0)) ||
        ((state.View != 0) != (state.Group != 0)) || (!state.Group && state.Mode)) return false;
    for (unsigned int i = 0; i < PageSize; ++i) {
        const auto& row = state.Directory[i];
        if (i >= state.DirectoryCount) {
            const DirectoryRow empty{};
            if (std::memcmp(&row, &empty, sizeof(row))) return false;
        } else if (!row.Group || !row.View || !row.Size || row.Size > Capacity ||
            row.Mode < Open || row.Mode > Locked || row.Leader[16] || row.Reserved ||
            (i && state.Directory[i - 1].Group >= row.Group)) return false;
    }
    for (unsigned int i = 0; i < Capacity; ++i) {
        const auto& row = state.Roster[i];
        if (i >= state.RosterCount) {
            const RosterRow empty{};
            if (std::memcmp(&row, &empty, sizeof(row))) return false;
        } else if (!row.ID || row.Name[16] || row.Reserved) return false;
    }
    out = state;
    return true;
}
}
