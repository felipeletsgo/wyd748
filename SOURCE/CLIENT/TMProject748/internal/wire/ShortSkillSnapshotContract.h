#pragma once

#include <cstddef>

// Preserve the legacy layout for the 7.48 decoder.
constexpr auto MSG_FormBarV1_Opcode = 0x7F4A;
constexpr std::size_t kFormBarV1Size = 36;
constexpr auto MSG_SetShortSkill_Opcode = 0x378;
constexpr std::size_t kShortSkillSnapshotPacketSize = 32;
constexpr std::size_t kShortSkillSnapshotSkillsOffset = 12;
constexpr std::size_t kShortSkillSnapshotSkillCount = 20;
