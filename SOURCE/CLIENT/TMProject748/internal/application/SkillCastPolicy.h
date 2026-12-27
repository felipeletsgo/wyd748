#pragma once
#include <cstring>

#include "SceneCountdown.h"

namespace skill_cast {
constexpr unsigned short DecisionOpcode = 0x7F50;
constexpr unsigned short RequestV1 = 0xC501;
constexpr unsigned DecisionSize = 28;

constexpr int Distance(int x, int y, int tx, int ty)
{
    const int dx = x < tx ? tx - x : x - tx;
    const int dy = y < ty ? ty - y : y - ty;
    return dx > dy ? dx : dy;
}

constexpr int Range(int catalog, bool aggressive, unsigned target, bool spectral)
{
    if (!aggressive) return catalog < 6 ? 6 : catalog;
    const int reach = catalog + (target >= 1000 && spectral ? 1 : 0);
    return reach < 3 ? 3 : reach;
}

// Only client requests use these two otherwise ignored fields. The server
// returns the sequence in a separate owner-only decision.
template<class Attack>
inline void Tag(Attack& request)
{
    static unsigned serial = 0;
    if (++serial == 0) ++serial;
    request.Rsv = RequestV1;
    request.CurrentExp = serial;
}

struct Pending {
    unsigned target{};
    int skill{-1};
    unsigned serial{};
    unsigned started{};
    unsigned long long generation{};
    bool visual{};

    bool Active(unsigned now, unsigned long long connection) const
    {
        return target && generation == connection && scene_countdown::Elapsed(now, started) < 3000u;
    }

    // Return the skill only for a fresh, accepted decision. A matching
    // refusal consumes the request without changing either timer.
    int Resolve(const unsigned char* frame, unsigned size, unsigned actor, unsigned now,
                unsigned long long connection)
    {
        if (!Active(now, connection)) { *this = {}; return -1; }
        if (!serial || !frame || size != DecisionSize || frame[12] != 1 ||
            frame[13] > 1 || frame[14] || frame[15] || frame[26] || frame[27]) return -1;
        unsigned sequence{};
        unsigned short sender{}, index{}, recipient{};
        std::memcpy(&sequence, frame + 16, 4);
        std::memcpy(&sender, frame + 20, 2);
        std::memcpy(&index, frame + 22, 2);
        std::memcpy(&recipient, frame + 24, 2);
        if (sequence != serial || sender != actor || index != skill || recipient != target) return -1;
        const int result = frame[13] ? skill : -1;
        *this = {};
        return result;
    }
};
}
