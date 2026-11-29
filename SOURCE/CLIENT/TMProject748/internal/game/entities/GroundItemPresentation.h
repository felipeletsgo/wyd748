#pragma once

#include "../../render/mesh/RefinementGlowTexture.h"

// Ground-item presentation decisions without Direct3D or scene dependencies.
namespace ground_item_view
{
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

    enum class ColorOp { Modulate, Modulate2x, Modulate4x, Add, AddSigned, SmoothAdd, DotProduct };

    struct RefinementLayer
    {
        int texture = -1;
        ColorOp base = ColorOp::Modulate;
        ColorOp overlay = ColorOp::Modulate;
        bool selectSecondUv = false;
    };

    constexpr RefinementLayer Refinement(int grade, int legend, bool basicBlend, bool compatibilityDye)
    {
        using Op = ColorOp;
        if (grade <= 0 && (legend < 4 || legend > 8))
            return {};
        const auto base2x = basicBlend ? Op::Modulate : Op::Modulate2x;
        const auto glow = basicBlend ? Op::Add : Op::SmoothAdd;
        if (legend == 4)
            return {179 + grade, base2x, Op::Modulate, true};
        if (legend >= 5 && legend <= 12)
            return {refinement_glow::TextureBase(legend) + grade, legend <= 8 ? Op::Modulate : base2x, glow};
        if (legend >= 116 && legend <= 125)
        {
            constexpr int palettes[] = {275, 288, 301, 314, 327, 340, 353, 366, 425, 392};
            const int texture = palettes[legend - 116] + grade - 1;
            if (compatibilityDye)
                return {texture, Op::Modulate, Op::Add};
            const auto overlay = legend == 120 ? Op::Modulate : legend == 119 ? Op::AddSigned : Op::Modulate4x;
            return {texture, Op::DotProduct, overlay};
        }
        return {233 + grade, grade >= 7 ? base2x : Op::Modulate, glow, true};
    }

    // Lock a vertex buffer and pass its vertices to `write`. A failed lock or a
    // null pointer leaves memory unchanged; a successful lock is always released.
    template <class Vertex, class Buffer, class Write>
    bool WithLockedVertices(Buffer* buffer, unsigned int bytes, Write&& write)
    {
        if (!buffer)
            return false;
        Vertex* vertices = nullptr;
        if (buffer->Lock(0, 0, reinterpret_cast<void**>(&vertices), 0) < 0)
            return false;
        if (!vertices)
        {
            buffer->Unlock();
            return false;
        }
        write(vertices, static_cast<int>(bytes / sizeof(Vertex)));
        buffer->Unlock();
        return true;
    }
}
