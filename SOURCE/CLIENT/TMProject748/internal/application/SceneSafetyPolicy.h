#pragma once

#include <windows.h>
#include <cstddef>
#include <cstdint>
#include <cstring>
#include "SceneCountdown.h"
#include "UiText.h"
#include "../app/scenes/GroundNeighborPolicy.h"
#include "../ui/ControlType.h"
#include "../wire/CreateMobContract.h"

// Small scene decisions without controls, devices or transport. The scenes
// keep every side effect; these helpers only validate and bound their input.

namespace guard_buff
{
// Use local uptime so server clock corrections cannot hide a live guard.
constexpr int SecondsRemaining(std::uint32_t duration, std::uint64_t receivedAt, std::uint64_t now)
{
    const auto elapsed = (now - receivedAt) / 1000;
    return elapsed < duration ? static_cast<int>(duration - elapsed) : 0;
}
}

// Sub-guild name prompt: the target is captured when the prompt opens and is
// resolved again on OK. The interaction pointer can be cleared or moved to
// another player while the prompt is open.
namespace guild_prompt
{
constexpr bool CanPromote(unsigned int guild, int rank, unsigned int otherGuild, int otherRank)
{
    return guild != 0 && guild == otherGuild && rank == 9 && otherRank == 0;
}

// Returns the stored name while a player with the same ID and name is known;
// otherwise null. `findName(id)` returns the known player's name or null.
template <typename FindName>
const char* ResolveTarget(unsigned int targetId, const char* storedName, FindName findName)
{
    if (!targetId || !storedName || !storedName[0])
        return nullptr;
    const char* current = findName(targetId);
    return current && std::strcmp(current, storedName) == 0 ? storedName : nullptr;
}

template <std::size_t Capacity>
bool CopyPromotionTarget(char (&body)[Capacity], const char* target, const char* confirmation)
{
    constexpr std::size_t maxNameBytes = 15;
    const std::size_t length = strnlen_s(target, maxNameBytes + 1);
    if (length == 0 || length > maxNameBytes || length >= Capacity ||
        strnlen_s(confirmation, length + 1) != length || _strnicmp(target, confirmation, length) != 0)
        return false;
    std::memcpy(body, target, length + 1);
    return true;
}
}

// Camera path files: a 4-byte record count, then 28-byte records.
namespace camera_path
{
constexpr std::size_t kRecordBytes = 28;

// Records to read: the declared count limited to [0, capacity].
inline int RequestedRecords(int declared, int capacity)
{
    if (declared < 0)
        return 0;
    return declared > capacity ? capacity : declared;
}

// Records to use: only the complete records that were actually read.
inline int UsableRecords(int requested, std::size_t recordsRead)
{
    if (requested <= 0)
        return 0;
    return recordsRead < static_cast<std::size_t>(requested) ? static_cast<int>(recordsRead) : requested;
}
}

// 0x3A2 environment effect: one effect per grid point of a server rectangle.
// Only the 256 x 256 height window around the player has terrain data, so the
// grid is clipped to that window before effects are allocated.
namespace env_effect_area
{
constexpr int kHeightWindow = 256;

struct Span
{
    int first;
    int end; // positions first, first + step, ... below end
};

// Keeps the grid phase (begin + k * step) and limits it to [windowBegin, windowEnd).
inline Span Clip(int begin, int end, int step, int windowBegin, int windowEnd)
{
    long long first = begin;
    if (step > 0 && first < windowBegin)
        first += (static_cast<long long>(windowBegin) - first + step - 1) / step * step;
    const long long last = end < windowEnd ? end : windowEnd;
    if (first > last)
        first = last;
    return Span{static_cast<int>(first), static_cast<int>(last)};
}

}

// Message-text files: each line has a fixed prefix (6-byte color, or a
// 10-byte "level color" field), one space, then the text.
namespace message_text
{
// Removes the line end and returns the text after the prefix (starting at the
// separating space), or null when the line has no such text. The length is
// measured first, so bytes left in the buffer by a longer earlier line are
// never used.
inline char* LineBody(char* line, std::size_t prefixLength)
{
    if (!line)
        return nullptr;
    if (char* lineEnd = std::strchr(line, '\n'))
        *lineEnd = '\0';
    if (std::strlen(line) <= prefixLength || line[prefixLength] != ' ')
        return nullptr;
    return line + prefixLength;
}
}

namespace create_mob_view
{
// Citizenship (cape emblem) byte of a create-mob frame. 0x364 keeps it at
// byte 326. The coordinated 0x363 trade frame keeps the shop title at bytes
// 326..349 and the citizenship at byte 350.
inline unsigned char Citizen(const unsigned char* frame, std::size_t size, unsigned int type)
{
    const std::size_t offset = type == MSG_CreateMobTrade_Opcode
        ? kCreateMobTradeServerOffset : kCreateMobServerOffset;
    return frame && offset < size ? frame[offset] : 0;
}

// WYD.exe 7.48 (0x48418F): an actor that appears (type 3) with the spider or
// the worm skeleton plays sound 303. The high bit is a separate flag.
constexpr bool EmergesFromGround(unsigned int createType, int skinMeshType)
{
    return (createType & 0x7FFF) == 3 && (skinMeshType == 35 || skinMeshType == 36);
}

// A player that enters the world (type 2) appears with a light and a pose.
constexpr bool EntersWorld(unsigned int createType) { return (createType & 0x7FFF) == 2; }

// The light of a human skeleton (0 and 1) differs from the other skeletons.
constexpr int EntryLight(int skinMeshType) { return skinMeshType == 0 || skinMeshType == 1 ? 0 : 1; }
}

namespace mastery_index
{
// Mastery[] slot (1..3) for one of the character's own 24 class skills, or -1
// for a skill of another class or a skill outside the class range.
inline int ForSkill(int skillId, int characterClass)
{
    if (characterClass < 0 || characterClass > 3 || skillId < 0 || skillId >= 96)
        return -1;
    const int classSkill = skillId - 24 * characterClass;
    if (classSkill < 0 || classSkill >= 24)
        return -1;
    return classSkill / 8 + 1;
}
}

namespace diagnostic_switch
{
// Opt-in values of a diagnostic environment variable.
inline bool IsOnValue(const char* value)
{
    return value && (!_stricmp(value, "1") || !_stricmp(value, "true") ||
        !_stricmp(value, "yes") || !_stricmp(value, "on"));
}

inline bool IsEnabled(const char* name)
{
    char value[8]{};
    const DWORD length = GetEnvironmentVariableA(name, value, static_cast<DWORD>(sizeof(value)));
    return length > 0 && length < sizeof(value) && IsOnValue(value);
}
}

namespace character_name
{
// WYD-Go accepts only ASCII letters in character names (validCharacterName);
// the length limits stay with the caller.
inline bool HasOnlyAsciiLetters(const char* name)
{
    if (!name || !name[0])
        return false;
    for (const char* p = name; *p; ++p)
        if ((*p < 'A' || *p > 'Z') && (*p < 'a' || *p > 'z'))
            return false;
    return true;
}

inline bool ValidCapsuleName(const char* name)
{
    if (!HasOnlyAsciiLetters(name)) return false;
    const auto length = std::strlen(name);
    return length >= 4 && length <= 12;
}
}

namespace required_controls
{
// Controls dereferenced by the shipped character selection flow. Optional
// controls from later resource versions stay outside this set.
struct Binding
{
    unsigned int id;
    CONTROL_TYPE type;
};

constexpr auto kPanel = CONTROL_TYPE::CTRL_TYPE_PANEL;
constexpr auto kButton = CONTROL_TYPE::CTRL_TYPE_BUTTON;
constexpr auto kText = CONTROL_TYPE::CTRL_TYPE_TEXT;
constexpr Binding kCharacterSelection[] = {
    {1282, kPanel}, {1542, kPanel}, {5654, kPanel},
    {5667, kPanel}, {5668, kPanel}, {5669, kPanel}, {5670, kPanel},
    {1545, kButton}, {4612, kButton}, {4613, kButton}, {4615, kButton}, {4616, kButton},
    {4626, CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT}, {5671, CONTROL_TYPE::CTRL_TYPE_LISTBOX},
    {1286, kText}, {1288, kText}, {1289, kText}, {1296, kText},
    {1312, kText}, {1313, kText}, {1314, kText}, {1315, kText}, {1316, kText},
    {1317, kText}, {1318, kText}, {1319, kText},
    {1321, kText}, {1322, kText}, {1323, kText}, {1324, kText},
    {1562, kText}, {1563, kText}, {1564, kText}, {1565, kText},
    {5648, kText}, {5649, kText}, {5650, kText}, {5651, kText}, {5666, kText}
};

template <typename FindType>
unsigned int FirstInvalidCharacterSelection(FindType findType)
{
    for (const auto& binding : kCharacterSelection)
        if (findType(binding.id) != binding.type)
            return binding.id;
    return 0;
}
}

namespace ground_side
{
// Neighbor demand for one border. A border whose neighbor field is disabled
// in the attach table cannot be attached, so it must not compete with the
// other axis (otherwise it starves an enabled neighbor near a corner).
inline ground_neighbor::Need Demand(float distance, bool attached, bool enabled, bool oppositeAttached = false)
{
    // Keep the resident side until the opposite edge wins by the corner margin.
    const float opposite = 128.0f - distance;
    if (oppositeAttached && distance + ground_neighbor::kCornerMargin >= opposite)
        return {opposite, true};
    ground_neighbor::Need need;
    if (enabled)
    {
        need.distance = distance;
        need.attached = attached;
    }
    return need;
}
}

namespace channel_notice
{
// Exact 0x101 notices that toggle a chat channel. The panel shows the text;
// only the channel state changes. The text is never rewritten in place.
enum class Channel { None, Whisper, Citizen, Guild, Kingdom };

struct Toggle
{
    Channel channel;
    bool on;
};

inline Toggle Classify(const char* text)
{
    struct Row { const char* text; Channel channel; bool on; };
    static const Row rows[] = {
        {"Whisper : Off", Channel::Whisper, false}, {"Whisper : On", Channel::Whisper, true},
        {"Citizen Chatting : Off", Channel::Citizen, false}, {"Citizen Chatting : On", Channel::Citizen, true},
        {"Guild Chatting : Off", Channel::Guild, false}, {"Guild Chatting : On", Channel::Guild, true},
        {"Kingdom Chatting : On", Channel::Kingdom, true}, {"Kingdom Chatting : Off", Channel::Kingdom, false},
    };
    if (text)
        for (const Row& row : rows)
            if (!std::strcmp(text, row.text))
                return Toggle{row.channel, row.on};
    return Toggle{Channel::None, false};
}
}

namespace nightmare_clock
{
struct Time { unsigned short hour; unsigned short minute; unsigned short second; };

// WYD-Go nightmareTimeMessage emits exactly "!!HHMMSS". Other punctuation
// belongs to ordinary notice text and cannot reset the ticket clock.
inline bool Parse(const char* text, Time& time)
{
    if (!text || std::strlen(text) != 8 || text[0] != '!' || text[1] != '!')
        return false;
    for (int i = 2; i < 8; ++i)
        if (text[i] < '0' || text[i] > '9')
            return false;
    Time value{static_cast<unsigned short>((text[2] - '0') * 10 + text[3] - '0'),
        static_cast<unsigned short>((text[4] - '0') * 10 + text[5] - '0'),
        static_cast<unsigned short>((text[6] - '0') * 10 + text[7] - '0')};
    if (value.hour > 23 || value.minute > 59 || value.second > 59)
        return false;
    time = value;
    return true;
}
}
