#pragma once

#include "MessageHeader.h"
#include <cstddef>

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
