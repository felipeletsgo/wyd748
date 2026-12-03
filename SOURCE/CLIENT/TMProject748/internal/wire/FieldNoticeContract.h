#pragma once

#include "MessageHeader.h"
#include <cstring>

namespace field_notice {
inline constexpr unsigned int HpModeOpcode = 0x292;
inline constexpr unsigned int LongPanelOpcode = 0x7B1;
inline constexpr std::size_t NativeHpModeSize = 16;
inline constexpr std::size_t ExtendedHpModeSize = 18;
inline constexpr std::size_t NativeLineWidth = 96;
inline constexpr std::size_t ExtendedLineWidth = 128;
inline constexpr std::size_t LineCount = 4;
inline constexpr std::size_t LinesOffset = sizeof(MSG_STANDARD) + 2 * sizeof(short);
inline constexpr std::size_t NativePanelSize = LinesOffset + LineCount * NativeLineWidth;
inline constexpr std::size_t ExtendedPanelSize = LinesOffset + LineCount * ExtendedLineWidth;

inline std::size_t PanelLineWidth(std::size_t size)
{
    if (size >= ExtendedPanelSize)
        return ExtendedLineWidth;
    return size == NativePanelSize ? NativeLineWidth : 0;
}

inline std::size_t HpModeOffset(std::size_t size)
{
    if (size >= ExtendedHpModeSize)
        return ExtendedHpModeSize - sizeof(short);
    return size == NativeHpModeSize ? NativeHpModeSize - sizeof(short) : 0;
}

inline bool IsOpcode(unsigned int opcode)
{
    return opcode == HpModeOpcode || opcode == LongPanelOpcode;
}

inline bool Accepts(unsigned int opcode, std::size_t size)
{
    if (opcode == HpModeOpcode)
        return HpModeOffset(size) != 0;
    return opcode == LongPanelOpcode && PanelLineWidth(size) != 0;
}

inline bool ReadHpMode(const void* data, std::size_t size, short& mode)
{
    const auto offset = HpModeOffset(size);
    if (!data || !offset)
        return false;
    std::memcpy(&mode, static_cast<const char*>(data) + offset, sizeof(mode));
    return true;
}

struct LongPanel {
    short mode{};
    char lines[LineCount][ExtendedLineWidth]{};
};

inline bool ReadLongPanel(const void* data, std::size_t size, LongPanel& panel)
{
    const auto width = PanelLineWidth(size);
    if (!data || !width)
        return false;
    const auto* bytes = static_cast<const char*>(data);
    std::memcpy(&panel.mode, bytes + sizeof(MSG_STANDARD), sizeof(panel.mode));
    for (std::size_t i = 0; i < LineCount; ++i)
    {
        std::memcpy(panel.lines[i], bytes + LinesOffset + i * width, width - 1);
        panel.lines[i][width - 1] = '\0';
    }
    return true;
}
}
