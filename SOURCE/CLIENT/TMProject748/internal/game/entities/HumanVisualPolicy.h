#pragma once

#include <array>
#include <cstddef>
#include <optional>

class TMHuman;

// Presentation decisions of TMHuman without scene or Direct3D dependencies.
namespace effect_visibility
{
    // Hidden actors and observed Shadow actors hide their effects. The local
    // player keeps them, so its own Shadow indicator plane can be shown.
    inline bool HidesActorEffects(int hide, int shadow, bool localActor)
    {
        return hide != 0 || (shadow == 1 && !localActor);
    }

    // The chat Effects toggles hide persistent buff visuals.
    inline bool HidesBuffEffects(int hideSkillBuff, int hideSkillBuff2)
    {
        return hideSkillBuff == 1 || hideSkillBuff2 == 1;
    }

    bool HidesAttachment(const TMHuman& owner, bool hideWithBuffs);

    // Hide switches only clear m_bShow; constructors are its only other writer.
    template <class Effect>
    void Show(Effect* effect)
    {
        if (effect)
            effect->m_bShow = 1;
    }
}

// Model of a familiar in equipment slot 13. Other items show no pet.
namespace familiar_visual
{
struct Model
{
    int skinMesh, level;
    short mesh, skin;
    float scale;
    bool bright;
    int motion;
};

constexpr std::optional<Model> Find(int item)
{
    const auto angel = [](int skin) { return Model{32, 6, 3, static_cast<short>(skin), 1.0f, true, 5}; };
    if (item >= 3900 && item <= 3908)
        return angel((item - 3900) % 3);
    switch (item)
    {
    case 753: return Model{20, 3, 2, 0, 0.09f, false, 7};
    case 769: return Model{32, 4, 1, 0, 1.2f, true, 5};
    case 1726: return Model{32, 5, 2, 0, 1.0f, false, 5};
    case 3911: case 3912: case 3913: return angel(0);
    case 3914: return angel(3);
    case 3915: case 3916: return angel(4);
    case 4060: return angel(1);
    }
    return std::nullopt;
}
}

namespace ground_buff_visual
{
    // Lift horizontal buff planes just enough to clear the terrain surface.
    inline constexpr float Lift = 0.05f;
}

namespace afterimage_clip
{
    constexpr int kHumanSkins = 6;      // MeshManager MAX_ANI_CLASS
    constexpr int kAnimationTypes = 60; // g_MobAniTable rows, MAX_ANI_TYPE
    constexpr int kMotionColumns = 56;  // dwAniTable width, MAX_ANI_MOTION
    constexpr int kWolfBearSkin = 3;
    constexpr int kMountedColumn = 28;

    constexpr unsigned int FrameInterval(unsigned int source, unsigned int reduction)
    {
        return source > reduction ? source - reduction : 1u;
    }

    inline bool IsTableCell(int skin, int column)
    {
        return skin >= 0 && skin < kAnimationTypes && column >= 0 && column < kMotionColumns;
    }

    // Body clip of an after-image, selected as SetAnimation selects it.
    template <class Table, class HumanArray>
    int Body(const Table& table, const HumanArray& humanArray, int skin, int weapon, int column)
    {
        if (!IsTableCell(skin, column))
            return 0;
        const unsigned int animation = table[skin].dwAniTable[column];
        if (skin >= kHumanSkins || (skin == kWolfBearSkin && column >= kMountedColumn))
            return static_cast<int>(animation);
        if (weapon < 0 || weapon >= kAnimationTypes || animation >= static_cast<unsigned int>(kMotionColumns))
            return 0;
        return static_cast<int>(humanArray[skin][weapon][animation]);
    }

    // Mount meshes use their own table value, as SetAnimation's mount path does.
    template <class Table>
    int Mount(const Table& table, int mountSkin, int column)
    {
        return IsTableCell(mountSkin, column) ? static_cast<int>(table[mountSkin].dwAniTable[column]) : 0;
    }
}

namespace mount_costume
{
    struct Visual
    {
        unsigned int selector;
        short meshType;
        float scale;
        std::array<short, 3> meshes;
        std::array<short, 3> skins;
        std::array<unsigned char, 3> sanc;
        std::array<unsigned char, 3> previousSanc;
        std::optional<short> fourthMesh = std::nullopt;
    };

    // The legacy wire selector and the full item ID are distinct keys.
    inline constexpr Visual kVisuals[] =
    {
        {11, 29, 1.25f, {5, 5, 0}, {}, {}, {}},
        {12, 31, 1.00f, {8, 8, 0}, {1, 1, 0}, {}, {}},
        {13, 31, 1.00f, {8, 8, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {14, 48, 0.80f, {}, {}, {}, {}},
        {15, 49, 0.69f, {}, {}, {}, {}},
        {16, 49, 0.69f, {}, {1, 0, 0}, {}, {}},
        {17, 31, 0.89f, {14, 14, 0}, {}, {13, 13, 13}, {13, 13, 13}},
        {18, 31, 0.89f, {14, 14, 0}, {1, 1, 0}, {13, 13, 13}, {13, 13, 13}},
        {19, 50, 1.00f, {}, {}, {13, 13, 13}, {13, 13, 13}},
        {20, 49, 0.69f, {1, 1, 0}, {1, 1, 0}, {}, {}},
        {21, 51, 1.00f, {}, {}, {}, {13, 13, 13}},
        {22, 59, 1.00f, {}, {}, {12, 12, 12}, {12, 12, 12}},
        {23, 31, 1.00f, {11, 11, 0}, {}, {12, 12, 11}, {}},
        {24, 39, 1.00f, {1, 1, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {25, 39, 1.00f, {2, 2, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {26, 31, 1.00f, {12, 12, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {27, 31, 1.00f, {13, 13, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {28, 29, 1.25f, {6, 6, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {29, 40, 1.00f, {46, 46, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {30, 40, 1.00f, {46, 46, 0}, {1, 1, 0}, {12, 12, 12}, {12, 12, 12}},
        {31, 48, 0.80f, {1, 1, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {32, 31, 1.00f, {8, 8, 0}, {8, 8, 0}, {12, 12, 12}, {12, 12, 12}},
        {33, 49, 0.80f, {3, 3, 0}, {}, {}, {}},
        {34, 20, 0.50f, {48, 48, 0}, {}, {0, 13, 12}, {}},
        {35, 40, 1.00f, {46, 46, 46}, {3, 3, 0}, {0, 6, 6}, {}},
        {36, 51, 1.00f, {}, {1, 0, 1}, {}, {}},
        {37, 49, 0.70f, {4, 4, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {38, 39, 1.00f, {3, 3, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {39, 50, 1.00f, {1, 1, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {40, 31, 1.00f, {18, 18, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        // Carnival Mount uses the same base horse fallback as item 4220.
        {41, 31, 1.00f, {}, {}, {13, 13, 13}, {13, 13, 13}},
        {42, 49, 0.70f, {}, {5, 0, 0}, {}, {}},
        {43, 31, 1.00f, {20, 20, 0}, {}, {12, 12, 12}, {}},
        {44, 59, 1.00f, {1, 1, 1}, {}, {12, 12, 12}, {}, short{1}},
        {45, 49, 0.70f, {}, {6, 0, 0}, {}, {}},
        {46, 31, 0.90f, {21, 21, 0}, {}, {12, 10, 10}, {}},
        {47, 40, 0.90f, {48, 48, 48}, {}, {12, 12, 12}, {}},
        {48, 31, 1.00f, {17, 17, 0}, {}, {12, 12, 12}, {}},
        {49, 49, 0.80f, {7, 7, 0}, {}, {255, 255, 255}, {}},
        {50, 49, 0.80f, {8, 8, 0}, {}, {12, 12, 12}, {}},
        {51, 29, 1.35f, {10, 10, 0}, {}, {12, 12, 12}, {}},
        {52, 49, 0.60f, {9, 9, 0}, {}, {12, 12, 12}, {}},
        {53, 50, 1.00f, {2, 2, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {56, 49, 0.60f, {11, 11, 0}, {}, {12, 12, 12}, {}},
        {57, 49, 0.60f, {12, 12, 0}, {}, {12, 12, 12}, {}},
        {58, 49, 0.70f, {0, 16, 0}, {14, 0, 0}, {}, {}},
        {59, 49, 0.70f, {0, 16, 0}, {13, 0, 0}, {}, {}},
        {60, 49, 0.70f, {0, 16, 0}, {15, 0, 0}, {}, {}},
        {61, 49, 0.70f, {0, 16, 0}, {16, 0, 0}, {}, {}},
        {62, 49, 0.70f, {17, 17, 0}, {}, {12, 12, 12}, {}},
        {70, 20, 1.30f, {42, 42, 0}, {}, {12, 12, 12}, {}},
        {71, 38, 1.10f, {42, 42, 0}, {}, {12, 12, 12}, {}},
        {72, 38, 1.10f, {43, 43, 0}, {}, {12, 12, 12}, {}},
        {73, 20, 1.10f, {43, 43, 0}, {}, {12, 12, 12}, {}},
        {91, 40, 1.00f, {40, 40, 0}, {}, {3, 3, 12}, {}},
        {92, 40, 1.00f, {41, 41, 0}, {}, {3, 3, 12}, {}},
        {93, 40, 1.00f, {42, 42, 0}, {}, {3, 3, 12}, {}},
        {94, 31, 1.00f, {46, 46, 0}, {}, {}, {}},
        {95, 31, 1.00f, {46, 46, 0}, {1, 1, 0}, {}, {}},
        {96, 31, 1.00f, {40, 40, 0}, {}, {}, {}},
        {97, 31, 1.00f, {40, 40, 0}, {1, 1, 0}, {}, {}},
        {98, 29, 1.50f, {40, 40, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {99, 29, 1.50f, {41, 41, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {100, 30, 1.10f, {40, 40, 0}, {}, {12, 12, 12}, {}},
        {101, 30, 1.10f, {41, 41, 0}, {}, {12, 12, 12}, {}},
        {102, 38, 1.10f, {44, 44, 0}, {}, {12, 12, 12}, {}},
        {103, 38, 1.10f, {41, 41, 0}, {}, {12, 12, 12}, {}},
        {104, 39, 1.00f, {1, 1, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {105, 39, 1.00f, {2, 2, 0}, {}, {12, 12, 12}, {12, 12, 12}},
        {106, 31, 1.00f, {41, 41, 0}, {1, 1, 0}, {}, {}},
        {107, 31, 1.00f, {42, 42, 0}, {1, 1, 0}, {}, {}},
        {108, 20, 1.30f, {40, 40, 0}, {}, {12, 12, 12}, {}},
        {109, 20, 1.30f, {41, 41, 0}, {}, {12, 12, 12}, {}},
        {110, 39, 1.20f, {40, 40, 0}, {}, {12, 12, 12}, {}},
        {111, 39, 1.20f, {41, 41, 0}, {}, {12, 12, 12}, {}},
        {112, 29, 1.20f, {42, 42, 0}, {}, {13, 13, 0}, {}},
        {113, 20, 0.80f, {47, 47, 0}, {}, {13, 13, 0}, {}},
        {114, 40, 1.00f, {43, 43, 0}, {}, {13, 13, 12}, {}},
        {115, 40, 1.00f, {44, 44, 0}, {}, {13, 13, 12}, {}},
        {116, 40, 1.00f, {45, 45, 0}, {}, {13, 13, 12}, {}},
        {117, 31, 1.00f, {48, 48, 0}, {}, {}, {}},
        {118, 31, 1.00f, {49, 49, 0}, {}, {}, {}},
    };

    constexpr const Visual* FindVisual(unsigned int selector)
    {
        for (const auto& visual : kVisuals)
        {
            if (visual.selector == selector)
                return &visual;
        }
        return nullptr;
    }
}

namespace guild_mark_label
{
    constexpr int kSlots = 64; // TextureManager::m_stGuildMark, MAX_GUILD_MARK

    // A slot key is guild + (channel << 16), written by Guildmark_Create.
    template <class Slots>
    bool Shows(const Slots& slots, int markIndex, int guild, int channel)
    {
        if (markIndex < 0 || markIndex >= kSlots)
            return false;
        const int key = slots[markIndex].nGuild;
        return guild == (key & 0xFFFF) && (key >> 16) == channel;
    }
}

namespace challenge_label
{
    // UIString rows 64..67 hold the native challenge-mode captions in each
    // language folder ("1_:_1" .. "All:All"); '_' renders as a space.
    constexpr int kFirstUIString = 64;
    constexpr unsigned int kModes = 4;

    inline const char* Fallback(unsigned int mode)
    {
        static const char* const labels[kModes] = { "1 : 1", "5 : 5", "10 : 10", "All : All" };
        return labels[mode % kModes];
    }

    template <std::size_t N>
    void Format(const char* resource, unsigned int mode, char (&output)[N])
    {
        static_assert(N > 0, "output buffer");
        const char* source = resource && resource[0] ? resource : Fallback(mode);
        std::size_t i = 0;
        for (; i + 1 < N && source[i]; ++i)
            output[i] = source[i] == '_' ? ' ' : source[i];
        output[i] = '\0';
    }
}
