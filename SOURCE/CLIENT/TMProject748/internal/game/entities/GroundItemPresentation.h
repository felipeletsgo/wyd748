#pragma once

#include <optional>
#include "../../render/mesh/RefinementGlowTexture.h"

// Ground-item presentation decisions without Direct3D or scene dependencies.
namespace ground_item_view
{
// Light under a dropped item. A color of zero means no light or an unchanged name.
struct Glow
{
    unsigned int color;
    unsigned int nameColor = 0;
    float scale = 0.8f;
};

constexpr std::optional<Glow> TypeGlow(int itemType, int item, bool hasAttack)
{
    switch (itemType)
    {
    case 1: return Glow{ !hasAttack ? 0xFF000066 : item == 1739 ? 0xFFAA8888 : 0xFF660000 };
    case 2: case 3: return Glow{ 0xFF666600 };
    case 4: return Glow{ 0xFF774400, 0xFFFFFFAA };
    case 5: return Glow{ 0xFF440077, 0xFFFFFFAA };
    case 10: return Glow{ 0xFF006600 };
    }
    return std::nullopt;
}

constexpr std::optional<Glow> ItemGlow(int item)
{
    struct Row { int first, last; Glow glow; };
    constexpr unsigned int pale = 0xFFFFFFAA;
    constexpr Row rows[]{
        { 436, 438, { 0xFF000066, 0, 1.4f } }, { 439, 441, { 0xFF660000, 0, 1.4f } }, { 661, 661, { 0xFF660000 } },
        { 662, 662, { 0xFF000066 } }, { 663, 663, { 0xFF006600 } }, { 667, 667, { 0xFF000066, 0, 1.4f } },
        { 747, 747, { 0xFF884400, 0xFFFFAA00 } }, { 777, 784, { 0xFF660000, pale } }, { 785, 785, { 0xFF555533 } },
        { 788, 794, { 0xFF555533 } }, { 1744, 1751, { 0 } }, { 3170, 3199, { 0xFF660000, pale } },
        { 3310, 3550, { 0xFF664466, pale } }, { 3914, 3915, { 0 } }, { 4010, 4011, { 0xFF666666, pale } },
        { 4012, 4050, { 0xFF666644, pale } }, { 4101, 4142, { 0xFF444488, pale } }, { 4144, 4149, { 0xFF444488, pale } },
        { 4300, 4419, { 0xFF444488, pale } }, { 5110, 5133, { 0xFF774400, 0, 1.0f } }, { 5135, 5135, { 0xFF664466, pale } },
        { 5316, 5316, { 0xFF444488, pale } },
    };
    for (const auto& row : rows)
        if (item >= row.first && item <= row.last)
            return row.glow;
    return std::nullopt;
}

constexpr unsigned int BonusGlow(int item, unsigned int nameColor)
{
    if (item == 419) return 0xFF774400;
    if (item == 420) return 0xFF440077;
    if (item == 753) return 0xFF660000;
    return nameColor == 0xFFFFFFAA ? 0xFF555533 : nameColor == 0xFFFFAA00 ? 0xFF884400 : 0xFF003300;
}

// Pose of a dropped mesh: quarter turns around its axis and a height offset.
struct Pose
{
    int quarterTurns;
    float height;
};

constexpr Pose RestingPose(int item, int itemType, int weaponKind, int mesh, int objectType)
{
    struct Row { int first, last; Pose pose; };
    constexpr Row rows[]{
        { 419, 420, { 0, 0.0f } }, { 747, 747, { 0, 0.0f } }, { 1701, 1712, { -1, 0.0f } }, { 1727, 1727, { 0, 0.0f } },
        { 1733, 1736, { 0, 0.0f } }, { 1744, 1751, { 0, 0.3f } }, { 1752, 1752, { 0, 0.1f } }, { 1760, 1763, { 0, 0.1f } },
        { 2300, 2329, { 0, 0.3f } }, { 2330, 2449, { 0, 0.0f } }, { 2960, 2999, { 0, 0.0f } }, { 3197, 3199, { -1, 0.0f } },
        { 3443, 3444, { 0, -0.13f } }, { 3140, 3550, { 0, 0.0f } }, { 3980, 3999, { 0, 0.0f } }, { 4013, 4013, { -1, 0.0f } },
        { 4106, 4109, { 0, 0.0f } }, { 5110, 5133, { -1, 0.0f } }, { 5134, 5134, { 0, -0.1f } }, { 5135, 5135, { 0, -0.13f } },
        { 5137, 5137, { -1, 0.0f } }, { 5338, 5338, { 0, -0.15f } },
    };
    const bool upright = itemType == 4 || itemType == 5 || weaponKind == 1 || weaponKind == 2 || mesh == 45;
    Pose pose{ upright ? 0 : 1, 0.0f };
    if (mesh != 45)
        for (const auto& row : rows)
            if (item >= row.first && item <= row.last)
            {
                pose = row.pose;
                break;
            }
    if (objectType == 405 || objectType == 1607)
        pose.quarterTurns = 0;
    return pose;
}

    // WYD-Go owns ground-item visibility. It removes an item with 0x16F when
    // the player's position leaves its view and recreates it only after that
    // removal. A distant movement target therefore only clears the hover state.
    constexpr int kTargetHoverRange = 18;

    inline bool IsOutsideTargetHoverRange(int targetX, int targetY, float itemX, float itemY)
    {
        return static_cast<float>(targetX - kTargetHoverRange) > itemX ||
            itemX > static_cast<float>(targetX + kTargetHoverRange) ||
            static_cast<float>(targetY - kTargetHoverRange) > itemY ||
            itemY > static_cast<float>(targetY + kTargetHoverRange);
    }

    // Coin bundles store the amount as EF_HWORDCOIN * 256 + EF_LWORDCOIN.
    inline int CoinAmount(int highWord, int lowWord)
    {
        return highWord * 256 + lowWord;
    }

    enum class ColorOp { Modulate, Modulate2x, Modulate4x, AddSigned, SmoothAdd, DotProduct };

    struct RefinementLayer
    {
        int texture = -1;
        ColorOp base = ColorOp::Modulate;
        ColorOp overlay = ColorOp::Modulate;
        bool selectSecondUv = false;
    };

    constexpr RefinementLayer Refinement(int grade, int legend)
    {
        using Op = ColorOp;
        if (grade <= 0 && (legend < 4 || legend > 8))
            return {};
        if (legend == 4)
            return {179 + grade, Op::Modulate2x, Op::Modulate, true};
        if (legend >= 5 && legend <= 12)
            return {refinement_glow::TextureBase(legend) + grade,
                legend <= 8 ? Op::Modulate : Op::Modulate2x, Op::SmoothAdd};
        if (legend >= 116 && legend <= 125)
        {
            constexpr int palettes[] = {275, 288, 301, 314, 327, 340, 353, 366, 425, 392};
            const int texture = palettes[legend - 116] + grade - 1;
            const auto overlay = legend == 120 ? Op::Modulate : legend == 119 ? Op::AddSigned : Op::Modulate4x;
            return {texture, Op::DotProduct, overlay};
        }
        return {233 + grade, grade >= 7 ? Op::Modulate2x : Op::Modulate, Op::SmoothAdd, true};
    }
}
