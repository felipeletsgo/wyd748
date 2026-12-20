#pragma once

namespace field_presentation
{
constexpr unsigned SwingTexture(int zone, int head)
{
    switch (zone)
    {
    case 2: return 222;
    case 4: return 223;
    case 5:
    case 7:
        if (head == 287) return 226;
        if (head == 283) return 227;
        return head == 175 ? 228 : 224;
    case 9: return head == 175 ? 228 : 225;
    default: return 221;
    }
}

template<class Effect>
void ApplySwing(Effect* (&hands)[2], unsigned texture, bool hidden)
{
    for (auto* hand : hands)
    {
        if (!hand) continue;
        hand->m_dwSWTextureIndex = texture;
        hand->m_bHide = hidden;
    }
}

constexpr int Footstep(int terrain, int tileX, int tileY)
{
    if (terrain == 9) return 82;
    if (terrain == 8 && tileX >= 27 && tileX <= 30 && tileY >= 21 && tileY <= 24) return 83;
    return terrain;
}
}
