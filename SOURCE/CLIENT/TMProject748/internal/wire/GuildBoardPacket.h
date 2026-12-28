#pragma once
#include "MessageHeader.h"
#include <cstdint>
#include <cstring>

namespace guild_board {
constexpr std::uint16_t RequestOpcode = 0x7F4B, StateOpcode = 0x7F4C, Version = 1;
constexpr unsigned int PageSize = 12;
constexpr std::uint32_t LoginUnknown = 0xFFFFFFFFu;
constexpr std::uint8_t LeaderRank = 9, FirstSubRank = 6;
enum Action : std::uint8_t { Browse, Promote, Demote, Expel, Leave, EndAlliance, CancelWar };
enum Status : std::uint8_t { OK, NoGuild, NotAllowed, Unavailable, Busy };

struct Request {
    MSG_STANDARD Header;
    std::uint16_t Protocol;
    std::uint8_t Action, Reserved;
    std::uint32_t ID, Offset;
    char Target[20];
};

struct Row {
    char Name[17];
    std::uint8_t Rank, Online, Reserved;
    std::uint32_t LoginAge; // Seconds since the last recorded login.
};

struct State {
    MSG_STANDARD Header;
    std::uint16_t Protocol;
    std::uint8_t Status, Rank;
    std::uint32_t ID, Offset, Total, Fame;
    std::uint16_t Guild, Online;
    std::uint8_t Kingdom, Count;
    std::uint16_t Reserved;
    char Name[13], Ally[13], War[13];
    std::uint8_t Reserved2;
    Row Rows[PageSize];
};

static_assert(sizeof(Request) == 44 && offsetof(Request, Target) == 24, "guild board request v1");
static_assert(sizeof(Row) == 24 && offsetof(Row, LoginAge) == 20, "guild board row v1");
static_assert(sizeof(State) == 368 && offsetof(State, Name) == 40 && offsetof(State, Rows) == 80, "guild board state v1");

inline bool ValidRank(std::uint8_t rank) { return !rank || (rank >= FirstSubRank && rank <= LeaderRank); }
inline bool SubLeader(std::uint8_t rank) { return rank >= FirstSubRank && rank < LeaderRank; }

inline bool Parse(const void* bytes, std::size_t size, State& out) {
    if (!bytes || size != sizeof(State)) return false;
    State state{};
    std::memcpy(&state, bytes, sizeof(state));
    if (state.Header.Size != sizeof(State) || state.Header.Type != StateOpcode ||
        state.Header.ID != 0x7530 || state.Protocol != Version || !state.ID ||
        state.Status > Busy || !ValidRank(state.Rank) || state.Reserved || state.Reserved2 ||
        state.Name[12] || state.Ally[12] || state.War[12] || state.Count > PageSize ||
        state.Offset % PageSize || state.Offset > state.Total || state.Count > state.Total - state.Offset ||
        (state.Guild != 0) != (state.Count != 0) || (!state.Guild && (state.Total || state.Rank))) return false;
    for (unsigned int i = 0; i < PageSize; ++i) {
        const auto& row = state.Rows[i];
        if (i >= state.Count) {
            const Row empty{};
            if (std::memcmp(&row, &empty, sizeof(row))) return false;
        } else if (!row.Name[0] || row.Name[16] || !ValidRank(row.Rank) || row.Online > 1 || row.Reserved) return false;
    }
    out = state;
    return true;
}
}
