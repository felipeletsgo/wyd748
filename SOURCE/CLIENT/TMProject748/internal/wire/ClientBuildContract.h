#pragma once

// Coordinated admission contract for 7.48.2. See DOCS/login-dispatch.md.
// The release prefix is independent of the 7.48 protocol. Revision zero
// identifies the full client and pairs with config.txt [VERSION] 48200.
// Bump Revision with the server minimum for each mandatory client update.
namespace client_build {
constexpr unsigned int Protocol = 748;
constexpr unsigned int Prefix = 0x07480000;
constexpr unsigned int Revision = 13;
static_assert(Prefix != 0 && (Prefix & 0xFFFF) == 0, "client build prefix must occupy the upper word");
constexpr unsigned int Identity = Prefix | Revision;
static_assert(Revision <= 0xFFFF, "client build revision must not wrap");

template <typename LoginPacket>
inline void IdentifyLogin(LoginPacket& packet)
{
    packet.ClientVersion = Protocol;
    packet.ClientBuild = Identity;
}
}
