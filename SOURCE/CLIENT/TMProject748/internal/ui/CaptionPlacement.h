#pragma once

#include <algorithm>

// Caption rectangles measured against the 7.48 window artwork.
// The resources place titles for the original text with left alignment.
// Coordinates are relative to the parent panel in the 800x600 layout.
namespace caption_placement {

enum class Align : unsigned int { Left = 0, Center = 1 };

struct Row {
    unsigned int control;
    float x, y, width, height;
    Align align;
};

inline constexpr Row ServerSelection[]{
    {5635, 0, 9, 143, 14, Align::Center},     // Server column.
    {5636, 143, 9, 156, 14, Align::Center},   // Channel column.
    {65876, 0, 4, 215, 16, Align::Center},     // Login title.
};

inline constexpr Row CharacterSelection[]{
    {5656, 0, 8, 249, 16, Align::Center},     // Window title.
    {5680, 13, 29, 227, 16, Align::Center},   // Character data.
    {5681, 13, 164, 124, 16, Align::Center},  // Attributes.
    {5682, 13, 255, 124, 16, Align::Center},  // Skills.
    {5683, 151, 164, 89, 16, Align::Center},  // Kingdom.
    {5684, 152, 246, 86, 16, Align::Center},  // No kingdom.
    {5661, 0, 4, 250, 16, Align::Center},     // Creation title.
    {5662, 10, 29, 50, 16, Align::Left},      // Class.
    {5663, 8, 53, 234, 16, Align::Center},    // Basic attributes.
    {5664, 8, 137, 234, 16, Align::Center},   // Class description.
    {5665, 10, 330, 94, 16, Align::Left},     // Name, beside its input box.
    {630, 2, 28, 164, 16, Align::Center},     // Deletion password.
    {1572, 0, 16, 256, 16, Align::Center},    // New name.
};

inline constexpr Row Field[]{
    {5753, 43, 5, 123, 16, Align::Center},    // Character title.
    {5781, 28, 25, 80, 16, Align::Center},    // Character tabs.
    {5782, 5, 112, 79, 16, Align::Center},
    {5784, 163, 112, 61, 16, Align::Center},
    {5783, 9, 290, 60, 16, Align::Center},
    {5785, 120, 288, 100, 16, Align::Center},
    {5787, 43, 5, 123, 16, Align::Center},    // Skill title and tabs.
    {5788, 13, 39, 90, 16, Align::Center},
    {5789, 13, 129, 90, 16, Align::Center},
    {5790, 13, 219, 90, 16, Align::Center},
    {5791, 13, 309, 90, 16, Align::Center},
    {6048, 43, 5, 123, 16, Align::Center},    // Equipment.
    {6049, 0, 8, 226, 16, Align::Center},     // Skill apprentice.
    {6078, 0, 5, 226, 16, Align::Center},     // Shop.
    {6053, 0, 5, 226, 16, Align::Center},     // Cargo.
    {6104, 0, 4, 226, 16, Align::Center},     // Composition windows.
    {6127, 0, 4, 226, 16, Align::Center},
    {6183, 0, 4, 226, 16, Align::Center},
    {6433, 0, 4, 226, 16, Align::Center},
    {6503, 0, 4, 226, 16, Align::Center},
    {6513, 0, 4, 226, 16, Align::Center},
    {6054, 0, 4, 260, 16, Align::Center},     // Personal shop.
    {6109, 0, 4, 226, 16, Align::Center},     // Trade.
    {6422, 0, 4, 226, 16, Align::Center},     // Jackpot.
    {630, 0, 28, 223, 16, Align::Center},     // Gold amount.
    {637, 0, 4, 197, 16, Align::Center},      // System menu.
    {6077, 0, 4, 197, 16, Align::Center},     // Player menu.
    {8965, 243, 15, 33, 17, Align::Center},   // Lottery buttons.
    {8979, 385, 154, 33, 17, Align::Center},
    {6108, 0, 4, 480, 16, Align::Center},     // Quiz.
    {5701, 10, 22, 43, 15, Align::Center},    // Chat channels, right of the lamp.
    {5702, 62, 22, 43, 15, Align::Center},
    {5703, 114, 22, 43, 15, Align::Center},
    {5704, 166, 22, 43, 15, Align::Center},
};

// A label starts at the native inset when its text fits there. A longer text
// uses the free space on its left instead of losing characters.
inline float LabelInset(float availableWidth, float textWidth, float preferredInset)
{
    return (std::max)(0.0f, (std::min)(preferredInset, availableWidth - textWidth));
}

} // namespace caption_placement
