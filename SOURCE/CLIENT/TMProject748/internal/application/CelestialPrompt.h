#pragma once
#include <cstdio>
#include <cstring>
#include "UiText.h"
#include "../wire/QuotePackets.h"

namespace celestial_prompt
{
struct Text { char title[64]{}, action[64]{}, cost[64]{}; };

// row(index, english) gives the locale text or the English fallback.
template <typename Row>
bool Format(const celestial_quote::Packet& quote, unsigned short source, Row row, Text& text)
{
    const unsigned short ingredient = quote.Ingredient;
    const unsigned int fame = quote.Fame;
    const unsigned char empty[16]{};
    if (quote.Version != 1 || quote.Slot >= 63 || quote.Class > 3 || quote.Item != source ||
        quote.Reserved || quote.Reserved2 || !std::memcmp(quote.Token, empty, sizeof(empty))) return false;
    const char* classes[] = {"TK", "FM", "BM", "HT"};
    const char* name = classes[quote.Class];
    const unsigned chance = quote.Chance;
    switch (quote.Operation)
    {
    case 1:
        if (source != 5338 || fame || ingredient || quote.Count || chance != 100) return false;
        std::snprintf(text.title, 64, row(ui_text::kCelestialPrompt, "Celestial %s for 1 Ideal?"), name);
        std::snprintf(text.action, 64, row(ui_text::kCelestialReset, "Reset XP, level and shortcuts"));
        std::snprintf(text.cost, 64, row(ui_text::kCelestialSkills, "Reset skills (keep Soul), swap cape"));
        break;
    case 2:
        if (source != 5338 || !fame || ingredient != 1760 + quote.Class || quote.Count != 1 || chance != 100) return false;
        std::snprintf(text.title, 64, row(ui_text::kSubCelestialPrompt, "Create SubCelestial %s?"), name);
        std::snprintf(text.action, 64, "1 Ideal + 1 Sefirot %s", name);
        std::snprintf(text.cost, 64, row(ui_text::kFameCost, "+ %u Fame"), fame);
        break;
    case 3:
    case 4:
        if (source != 3020 || !fame || !chance || chance >= 100) return false;
        if (quote.Operation == 3)
        {
            if (ingredient || quote.Count) return false;
            std::snprintf(text.title, 64, row(ui_text::kUnlockPrompt, "Unlock level 90? %u%%"), chance);
            std::snprintf(text.action, 64, row(ui_text::kFuryAndFame, "1 Fury + %u Fame"), fame);
        }
        else
        {
            if (ingredient != 5334 || quote.Count != 4) return false;
            std::snprintf(text.title, 64, row(ui_text::kArcanaPrompt, "Make Arcana Cythera? %u%%"), chance);
            std::snprintf(text.action, 64, row(ui_text::kArcanaCost, "1 Fury + %u Fame + 4 Secrets"), fame);
        }
        std::snprintf(text.cost, 64, row(ui_text::kSpentOnFailure, "Spent even on failure"));
        break;
    default: return false;
    }
    return true;
}
}
