#pragma once
#include <cstdio>
#include <cstring>

namespace celestial_prompt
{
struct Text { char title[64]{}, action[64]{}, cost[64]{}; };

inline bool Format(const unsigned char* b, unsigned short source, bool pt, Text& text)
{
    unsigned short item{}, ingredient{};
    unsigned int fame{};
    std::memcpy(&item, b + 16, 2);
    std::memcpy(&fame, b + 20, 4);
    std::memcpy(&ingredient, b + 24, 2);
    const unsigned char empty[16]{};
    if (b[12] != 1 || b[14] >= 63 || b[15] > 3 || item != source || b[19] || b[27] ||
        !std::memcmp(b + 32, empty, 16)) return false;
    const char* classes[] = {"TK", "FM", "BM", "HT"};
    const char* name = classes[b[15]];
    const unsigned chance = b[18];
    switch (b[13])
    {
    case 1:
        if (source != 5338 || fame || ingredient || b[26] || chance != 100) return false;
        std::snprintf(text.title, 64, pt ? "Celestial %s por 1 Ideal?" : "Celestial %s for 1 Ideal?", name);
        std::snprintf(text.action, 64, pt ? "Zera XP, n\xEDvel e atalhos" : "Reset XP, level and shortcuts");
        std::snprintf(text.cost, 64, pt ? "Refaz skills (fica Soul) e capa" : "Reset skills (keep Soul), swap cape");
        break;
    case 2:
        if (source != 5338 || !fame || ingredient != 1760 + b[15] || b[26] != 1 || chance != 100) return false;
        std::snprintf(text.title, 64, pt ? "Criar SubCelestial %s?" : "Create SubCelestial %s?", name);
        std::snprintf(text.action, 64, "1 Ideal + 1 Sefirot %s", name);
        std::snprintf(text.cost, 64, pt ? "+ %u de Fama" : "+ %u Fame", fame);
        break;
    case 3:
    case 4:
        if (source != 3020 || !fame || !chance || chance >= 100) return false;
        if (b[13] == 3)
        {
            if (ingredient || b[26]) return false;
            std::snprintf(text.title, 64, pt ? "Liberar n\xEDvel 90? %u%%" : "Unlock level 90? %u%%", chance);
            std::snprintf(text.action, 64, pt ? "1 F\xFAria + %u de Fama" : "1 Fury + %u Fame", fame);
        }
        else
        {
            if (ingredient != 5334 || b[26] != 4) return false;
            std::snprintf(text.title, 64, pt ? "Criar Cythera Arcana? %u%%" : "Make Arcana Cythera? %u%%", chance);
            std::snprintf(text.action, 64, pt ? "1 F\xFAria + %u Fama + 4 Secretas" : "1 Fury + %u Fame + 4 Secrets", fame);
        }
        std::snprintf(text.cost, 64, pt ? "Gasta mesmo se falhar" : "Spent even on failure");
        break;
    default: return false;
    }
    return true;
}
}
