#pragma once

#include "MessageHeader.h"
#include <cstddef>
#include <cstdint>

// Base-scene S->C notice. Accept only ID zero and terminate the 96-byte body
// before interpreting text prefixes.
constexpr auto MSG_MessagePanel_Opcode = 0x101;
struct MSG_MessagePanel
{
	MSG_STANDARD Header;
	char String[96];
};

static_assert(sizeof(MSG_MessagePanel) == 108, "WYD 7.48 MSG_MessagePanel must be 108 bytes");
static_assert(offsetof(MSG_MessagePanel, String) == 12, "WYD 7.48 panel text offset changed");

namespace field_action_notice
{
	enum class Rejection : unsigned char { None, Composition, Gamble };
	inline Rejection ReadRejection(const MSG_MessagePanel& packet)
	{
		const auto& text = packet.String;
		// Match the versioned suffix only after the legacy text terminator.
		if (text[87] != 0 || text[88] != 'W' || text[89] != 'Y' || text[90] != 'D' ||
			text[91] != 'R' || text[92] != 1 || text[94] != 0 || text[95] != 0)
			return Rejection::None;
		const auto action = static_cast<Rejection>(text[93]);
		return action == Rejection::Composition || action == Rejection::Gamble ? action : Rejection::None;
	}
}

namespace channel_transfer_notice
{
	constexpr std::uint32_t RequestPrefix = 0x53000000;
	constexpr std::uint32_t SequenceMask = 0x00FFFFFF;

	inline std::uint32_t ReadRefusedRequest(const MSG_MessagePanel& packet)
	{
		const auto& text = packet.String;
		if (packet.Header.Size != sizeof(packet) || packet.Header.Type != MSG_MessagePanel_Opcode ||
			packet.Header.ID != 0 || text[87] != 0 || text[88] != 'W' || text[89] != 'Y' ||
			text[90] != 'C' || text[91] != '1')
			return 0;
		const auto id = std::uint32_t(static_cast<unsigned char>(text[92])) |
			(std::uint32_t(static_cast<unsigned char>(text[93])) << 8) |
			(std::uint32_t(static_cast<unsigned char>(text[94])) << 16) |
			(std::uint32_t(static_cast<unsigned char>(text[95])) << 24);
		return (id & ~SequenceMask) == RequestPrefix && (id & SequenceMask) != 0 ? id : 0;
	}
}
