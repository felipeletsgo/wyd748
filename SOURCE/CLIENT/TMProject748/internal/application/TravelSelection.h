#pragma once
#include <array>
#include <charconv>
#include <cstdio>
#include <memory>
#include <string_view>

namespace travel_selection
{
struct PortalRow
{
    char field[64]{};
    char destination[256]{};
    char coordinates[12]{};
    unsigned int color{};
};

using PortalPage = std::array<PortalRow, 10>;

inline std::string_view TrimPortalPadding(std::string_view value)
{
    const auto first = value.find_first_not_of(" \t");
    if (first == std::string_view::npos) return {};
    return value.substr(first, value.find_last_not_of(" \t") - first + 1);
}

inline bool ReadPortalPage(const char* path, int page, PortalPage& result)
{
    // Match each one-based choice in volatiles.json, items 3432 through 3437.
    constexpr std::string_view routes[6][10] = {
        {"2370 2106", "2508 2101", "2526 2109", "2529 1881", "2126 1600", "2005 1617", "2241 1474", "1858 1721", "2250 1316", "1989 1755"},
        {"290 3799", "724 3781", "481 4062", "876 4058", "855 3922", "808 3876", "959 3813", "926 3750", "1096 3730", "1132 3800"},
        {"1242 4035", "1264 4017", "1333 3994", "1358 4041", "1462 4033", "1326 3788", "1493 3777", "1437 3741", "1389 3740", "1422 3810"},
        {"1376 1722", "1426 1686", "1381 1861", "1326 1896", "1510 1723", "1543 1726", "1580 1758", "1182 1714", "1634 1727", "1237 1764"},
        {"2367 4024", "2236 4044", "2236 3993", "2209 3989", "2453 4067", "2485 4043", "2537 3897", "2489 3919", "2269 3910", "2202 3866"},
        {"3664 3024", "3582 3007", "3514 3008", "3819 2977", "3517 2889", "3745 2977", "3639 2877", "3650 2727", "3660 2773", "3746 2879"}
    };
    if (!path || page < 0 || page >= 6) return false;
    FILE* raw{};
    if (fopen_s(&raw, path, "rb") != 0) return false;
    std::unique_ptr<FILE, decltype(&fclose)> file(raw, fclose);
    PortalPage rows{};
    for (int line = 0; line < (page + 1) * 10; ++line)
    {
        char buffer[256]{};
        size_t length = 0;
        int ch;
        while ((ch = fgetc(raw)) != EOF && ch != '\n')
        {
            if (!ch || length >= sizeof(buffer) - 1) return false;
            buffer[length++] = static_cast<char>(ch);
        }
        if (ferror(raw) || !length) return false;
        if (line < page * 10) continue;
        std::string_view value(buffer, length);
        if (value.back() == '\r') value.remove_suffix(1);
        for (unsigned char c : value)
            if ((c < 32 && c != '\t') || c == 127) return false;
        if (value.size() < 8 || (value[6] != ' ' && value[6] != '\t')) return false;
        auto& row = rows[line % 10];
        const auto color = std::from_chars(buffer, buffer + 6, row.color, 16);
        if (color.ec != std::errc{} || color.ptr != buffer + 6) return false;
        value.remove_prefix(7);
        while (!value.empty() && (value.back() == ' ' || value.back() == '\t')) value.remove_suffix(1);
        const auto route = routes[page][line % 10];
        if (value.size() <= route.size() || value.substr(value.size() - route.size()) != route) return false;
        const auto label = value.substr(0, value.size() - route.size());
        if (label.back() != ' ' && label.back() != '\t') return false;
        const auto namedFields = TrimPortalPadding(label);
        const auto endOfField = namedFields.find(']');
        if (namedFields.empty() || namedFields.front() != '[' || endOfField == std::string_view::npos || endOfField < 2 ||
            namedFields.size() <= endOfField + 1 || (namedFields[endOfField + 1] != ' ' && namedFields[endOfField + 1] != '\t'))
            return false;
        const auto field = namedFields.substr(0, endOfField + 1);
        const auto destination = TrimPortalPadding(namedFields.substr(endOfField + 1));
        if (TrimPortalPadding(field.substr(1, field.size() - 2)).empty() || destination.empty() ||
            field.size() >= sizeof(row.field) || destination.size() >= sizeof(row.destination)) return false;
        field.copy(row.field, field.size());
        destination.copy(row.destination, destination.size());
        route.copy(row.coordinates, route.size());
    }
    result = rows;
    return true;
}

template<class List, class Button>
void Reset(List* list, Button* confirm)
{
    if (list) list->SetSelectedIndex(-1);
    if (confirm) confirm->SetEnable(0);
}

template<class List>
int Current(List* list, bool flying)
{
    if (!list) return -1;
    const int index = list->GetSelectedIndex();
    if (index < 0 || index >= (flying ? 5 : 10)) return -1;
    auto row = list->GetItem(index);
    const char* text = row ? row->GetText() : nullptr;
    if (!flying && (list->m_nNumItem != 10 || !row || row->m_dwID != static_cast<unsigned>(index))) return -1;
    if (!text) return -1;
    while (*text && static_cast<unsigned char>(*text) <= ' ') ++text;
    return *text ? index : -1;
}
}
