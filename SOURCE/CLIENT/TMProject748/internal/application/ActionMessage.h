#pragma once
#include <cstddef>

namespace action_message
{
enum class Key : unsigned short
{
    AlreadyGuilded = 364,
    DifferentGuild = 365,
    CityBidHelp = 407,
    InvalidSplit = 409,
    ContinueInteraction = 152,
};

template<std::size_t N, std::size_t Width>
char* Text(char (&table)[N][Width], Key key)
{
    const auto index = static_cast<unsigned short>(key);
    if (index < N && table[index][0]) return table[index];
    switch (key)
    {
    case Key::AlreadyGuilded: { static char text[] = "This player already belongs to a guild."; return text; }
    case Key::DifferentGuild: { static char text[] = "This player is outside your guild."; return text; }
    case Key::CityBidHelp: { static char text[] = "Show city war bid instructions?"; return text; }
    case Key::InvalidSplit: { static char text[] = "Enter a valid split quantity."; return text; }
    case Key::ContinueInteraction: { static char text[] = "Do you want to proceed?"; return text; }
    }
    return nullptr;
}
}
