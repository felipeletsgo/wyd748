#pragma once
#include "ClientLanguage.h"
#include <cstring>
#include <vector>

namespace required_locale
{
enum class Table { Messages, UI };

inline bool Valid(const char* value, std::size_t width)
{
    bool visible = false;
    for (std::size_t i = 0; i < width; ++i)
    {
        const auto ch = static_cast<unsigned char>(value[i]);
        if (!ch) return visible;
        if (ch < 32 || ch == 127 || ch == 129 || ch == 141 || ch == 143 || ch == 144 || ch == 157)
            return false;
        visible |= ch != ' ' && ch != 160;
    }
    return false;
}

template<std::size_t Rows, std::size_t Width, class Reader>
bool Load(Table table, const char* resource, char (&destination)[Rows][Width], Reader read,
    client_language::Language language)
{
    const std::size_t last = table == Table::UI ? 349 : 495;
    if (!resource || last >= Rows) return false;
    const auto relative = client_language::Normalize(resource);
    auto attempt = [&](const char* folder)
    {
        const std::string file = folder + relative;
        std::vector<char> staged(Rows * Width);
        if (!read(file.c_str(), staged.data(), Rows, Width)) return false;
        for (std::size_t i = 1; i < Rows; ++i)
        {
            const char* text = staged.data() + i * Width;
            const bool reserved = table == Table::UI ? i == 231 :
                ((i >= 392 && i <= 434 && i != 407 && i != 409) || i == 437);
            if (table == Table::UI && reserved && *text) return false;
            if ((i <= last && !reserved) || *text)
                if (!Valid(text, Width)) return false;
        }
        std::memcpy(destination, staged.data(), sizeof(destination));
        return true;
    };
    if (language == client_language::Language::Portuguese && attempt("PT/")) return true;
    return attempt("EN/");
}
}
