#pragma once

#include <cstdarg>
#include <cstddef>
#include <cstdio>
#include <cstring>
#include <optional>

#include "ItemEffect.h"

// Pure decisions of the item tooltip (SGridTooltip.cpp). No scene dependency.

namespace tooltip_rows
{
// FieldScene2 has exactly the rows of the array. A row past it must not be
// written: the next scene member is m_pSkillHelpText (A27-03).
template<class T, std::size_t N>
T* At(T* (&rows)[N], int row)
{
    return row >= 0 && static_cast<std::size_t>(row) < N ? rows[row] : nullptr;
}
}

namespace nightmare_tooltip
{
constexpr unsigned int kRequestIntervalMs = 60000;

constexpr bool IsTicket(int index)
{
    return (index >= 3324 && index <= 3326) || (index >= 3390 && index <= 3392) ||
        index == 3328 || index == 3329;
}

// The "nig" request refreshes the server clock. Send it when no reply is
// known or the last one is older than the interval (A27-01). The original
// test used `last ||`, which sent on every tooltip refresh after a reply.
constexpr bool ShouldRequestTime(std::optional<unsigned int> lastReplyTime, unsigned int now,
    unsigned int lastRequestTime = 0, bool hasRequest = false)
{
    return (!lastReplyTime || now - *lastReplyTime > kRequestIntervalMs) &&
        (!hasRequest || now - lastRequestTime > kRequestIntervalMs);
}

constexpr std::optional<unsigned int> ClockSeconds(std::optional<unsigned int> replyAt,
    unsigned int replySeconds, unsigned int now)
{
    if (!replyAt)
        return std::nullopt;
    return replySeconds + (now - *replyAt) / 1000;
}
}

namespace timed_mount_tooltip
{
// Mounts carry date, month and year offset. Unequipped stock has no date.
template<class Effect, std::size_t N, std::size_t Capacity>
bool FormatExpiry(const Effect (&effects)[N], const char* label, char (&text)[Capacity])
{
    int day = 0;
    int month = 0;
    int year = -1;
    for (const auto& effect : effects)
    {
        const int value = static_cast<unsigned char>(effect.cValue);
        switch (effect.cEffect)
        {
        case EF_DATE: day = value; break;
        case EF_MONTH: month = value; break;
        case EF_YEAR: year = value; break;
        }
    }
    if (year < 0 || month < 1 || month > 12 || day < 1 || day > 31)
        return false;
    const int written = std::snprintf(text, Capacity, "%s %04d-%02d-%02d", label, year + 2000, month, day);
    return written >= 0 && static_cast<std::size_t>(written) < Capacity;
}
}

namespace dated_item_tooltip
{
// Later effects replace earlier effects of the same kind; absent is 0.
template<class Effect, std::size_t N>
constexpr int EffectByte(const Effect (&effects)[N], int kind)
{
    int value = 0;
    for (const auto& effect : effects)
        if (static_cast<unsigned char>(effect.cEffect) == kind)
            value = static_cast<unsigned char>(effect.cValue);
    return value;
}

// Growth level at which one mount egg hatchling is complete.
constexpr int MountGrowthLimit(int index)
{
    return index >= 2330 && index <= 2335 ? 25 + 10 * (index - 2330) : 100;
}
}

namespace refine_tooltip
{
// Percentage suffix of a refined item name. The success table has one entry
// per refine level; levels without an entry show no percentage (A27-02).
template<std::size_t N>
constexpr int SuccessPercent(int storedSuccess, int sanc, const int (&successRate)[N])
{
    return sanc >= 0 && static_cast<std::size_t>(sanc) + 1 < N
        ? storedSuccess * successRate[sanc + 1]
        : 0;
}
}

namespace tooltip_text
{
// Appends formatted text without using the destination as a printf source
// (C-35). Truncates at the buffer capacity and always terminates.
template<std::size_t N>
void Append(char (&buffer)[N], const char* format, ...)
{
    buffer[N - 1] = '\0';
    const std::size_t used = std::strlen(buffer);
    if (!format || used + 1 >= N)
        return;
    va_list arguments;
    va_start(arguments, format);
    const int written = std::vsnprintf(buffer + used, N - used, format, arguments);
    va_end(arguments);
    if (written < 0)
        buffer[used] = '\0';
}
}
