#pragma once
#include <cerrno>
#include <cctype>
#include <cstddef>
#include <cstdlib>

namespace quest_subject {

inline constexpr int kClassLevelBoundary = 350;
inline constexpr char kDedicatedNotice = 100;
inline constexpr char kSeveralSubjects = 1;

struct Resource {
    const char* path;
    char type;
};

inline constexpr Resource kResources[] = {
    {"UI\\QuestSubjects.txt", 97},
    {"UI\\QuestSubjects2.txt", 98},
    {"UI\\QuestSubjects3.txt", 99},
    {"UI\\QuestSubjects4.txt", 101},
    {"UI\\QuestMessage.txt", kDedicatedNotice},
};

inline const char* ResourcePath(char type) {
    for (const auto& resource : kResources)
        if (resource.type == type)
            return resource.path;
    return nullptr;
}

inline int LastReached(const char* levels, std::size_t capacity, unsigned int previous,
    unsigned int current, bool upperTier) {
    if (!levels || !capacity || current <= previous
        || upperTier != (current >= kClassLevelBoundary))
        return 0;
    for (std::size_t index = current < capacity ? current : capacity - 1; index > previous; --index) {
        if (!upperTier || index >= kClassLevelBoundary) {
            if (levels[index])
                return static_cast<int>(index + 1);
        }
    }
    return 0;
}

// Native FUN_0049ec64 reads the ten-byte level/color prefix and writes level-1.
// A dedicated notice overrides subjects. Keep a generic notice when the
// subjects provide several titles for one level without an eligibility rule.
inline bool Apply(char* levels, std::size_t capacity, const char* row, char type) {
    if (!levels || !capacity || !row) return false;
    char prefix[11]{};
    for (std::size_t i = 0; i < 10 && row[i]; ++i) prefix[i] = row[i];
    char* end = nullptr;
    errno = 0;
    const long level = std::strtol(prefix, &end, 10);
    if (errno == ERANGE || end == prefix || level <= 0 ||
        static_cast<unsigned long>(level) > capacity ||
        !std::isspace(static_cast<unsigned char>(*end))) return false;
    while (std::isspace(static_cast<unsigned char>(*end))) ++end;
    if (!std::isxdigit(static_cast<unsigned char>(*end))) return false;
    char* colorEnd = nullptr;
    errno = 0;
    std::strtoul(end, &colorEnd, 16);
    if (errno == ERANGE || colorEnd == end) return false;
    while (std::isspace(static_cast<unsigned char>(*colorEnd))) ++colorEnd;
    if (*colorEnd) return false;
    char& entry = levels[level - 1];
    if (type == kDedicatedNotice || !entry)
        entry = type;
    else if (entry != kDedicatedNotice)
        entry = kSeveralSubjects;
    return true;
}
}
