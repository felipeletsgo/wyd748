#pragma once
#include "MessageHeader.h"
#include <cstddef>
#include <cstdint>
#include <cstring>

// Guild invitation v1 (0xE7C), EXTENSAO_COORDENADA. The server sends Prompt.
// The invited player answers with Reply, which repeats the identity fields.
namespace guild_invitation
{
    constexpr unsigned short Opcode = 0xE7C;
    constexpr std::uint8_t Version = 1;
    constexpr unsigned int LifetimeMs = 30000; // The server uses the same limit.
    enum Action : std::uint8_t { Ask, Accept, Refuse, Busy };

    struct Reply
    {
        MSG_STANDARD Header;
        std::uint8_t Protocol, Action;
        std::uint16_t Recruiter;
        std::uint64_t ID;
    };
    struct Prompt
    {
        Reply Identity;
        char Guild[16], Name[16];
    };
    static_assert(sizeof(Reply) == 24 && offsetof(Reply, Recruiter) == 14 && offsetof(Reply, ID) == 16,
        "guild invitation reply v1");
    static_assert(sizeof(Prompt) == 56 && offsetof(Prompt, Guild) == 24 && offsetof(Prompt, Name) == 40,
        "guild invitation prompt v1");

    inline bool Parse(const void* bytes, std::size_t size, Prompt& out)
    {
        if (!bytes || size != sizeof(Prompt)) return false;
        Prompt prompt{};
        std::memcpy(&prompt, bytes, sizeof(prompt));
        const auto& identity = prompt.Identity;
        if (identity.Header.Size != sizeof(Prompt) || identity.Header.Type != Opcode ||
            identity.Protocol != Version || identity.Action != Ask || !identity.Recruiter || !identity.ID ||
            !prompt.Guild[0] || prompt.Guild[15] || !prompt.Name[0] || prompt.Name[15]) return false;
        out = prompt;
        return true;
    }

    // The same recruiter can repeat an invitation to the same guild. Another
    // invitation must not change the window that the player is answering.
    inline bool Repeats(const Prompt& open, const Prompt& next)
    {
        return open.Identity.ID && open.Identity.Recruiter == next.Identity.Recruiter &&
            !std::memcmp(open.Guild, next.Guild, sizeof(open.Guild));
    }

    inline Reply Answer(const Prompt& prompt, Action action, std::uint16_t playerID)
    {
        Reply reply = prompt.Identity;
        reply.Header = {};
        reply.Header.Type = Opcode;
        reply.Header.ID = playerID;
        reply.Action = action;
        return reply;
    }
}
