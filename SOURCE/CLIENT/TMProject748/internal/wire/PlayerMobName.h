#pragma once

#include <cstddef>

namespace player_mob_name
{
inline void Decode(const char (&wireName)[16], char (&name)[16])
{
    std::size_t length = 0;
    while (length < 12 && wireName[length])
    {
        name[length] = wireName[length];
        ++length;
    }
    // Byte 12 is CP. An older server leaves the extension untagged.
    const auto tagged = static_cast<unsigned char>(wireName[13]);
    const auto letter = static_cast<char>(tagged & 0x7F);
    if (length == 12 && (tagged & 0x80) &&
        ((letter >= 'A' && letter <= 'Z') || (letter >= 'a' && letter <= 'z')))
        name[length++] = letter;
    name[length] = '\0';
}
}
