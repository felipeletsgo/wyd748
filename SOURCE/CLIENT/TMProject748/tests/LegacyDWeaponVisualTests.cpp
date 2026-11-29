#pragma warning(push)
#pragma warning(disable: 4201)
#include "../internal/core/Basedef.h"
#pragma warning(pop)
#include "../internal/core/LegacyDWeaponVisuals.h"
#include "../internal/core/WYD748Assets.h"

#include <array>
#include <cstdio>
#include <filesystem>
#include <vector>
#include <windows.h>

namespace
{
    struct ItemVisualProbe
    {
        short nIndexMesh{};
        short nIndexTexture{};
        int damage{};
    };

    std::filesystem::path RuntimeItemListPath()
    {
        wchar_t executable[MAX_PATH]{};
        const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
        if (length == 0 || length == MAX_PATH)
            return {};

        auto directory = std::filesystem::path(executable).parent_path();
        for (int depth = 0; depth < 8 && !directory.empty(); ++depth)
        {
            const auto direct = directory / L"SOURCE/CLIENT/client748" / L"ItemList.bin";
            if (std::filesystem::is_regular_file(direct))
                return direct;

            const auto nested = directory / L"SOURCE/CLIENT/client748" / L"ItemList.bin";
            if (std::filesystem::is_regular_file(nested))
                return nested;

            directory = directory.parent_path();
        }
        return {};
    }

    int ItemEffect(const STRUCT_ITEMLIST& item, const short effect)
    {
        for (const auto& entry : item.stEffect)
            if (entry.sEffect == effect)
                return entry.sValue;
        return 0;
    }
}

int RunLegacyDWeaponVisualTests(int& checks)
{
    int failures = 0;
    const auto check = [&](const bool ok, const char* name)
    {
        ++checks;
        if (!ok)
        {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    std::vector<ItemVisualProbe> synthetic(MAX_ITEMLIST);
    for (const auto& alias : legacy_d_weapon_visuals::Aliases)
    {
        synthetic[alias.visualIndex].nIndexMesh = static_cast<short>(100 + alias.visualIndex);
        synthetic[alias.visualIndex].nIndexTexture = static_cast<short>(alias.visualIndex % 100);
        synthetic[alias.itemIndex].damage = static_cast<int>(alias.itemIndex);
    }

    // An explicit mesh wins, while missing aliases inherit only visual fields.
    synthetic[legacy_d_weapon_visuals::Aliases[0].itemIndex].nIndexMesh = 77;
    synthetic[legacy_d_weapon_visuals::Aliases[0].itemIndex].nIndexTexture = 8;
    const auto applied = legacy_d_weapon_visuals::Apply(synthetic.data(), synthetic.size());
    check(applied == legacy_d_weapon_visuals::Aliases.size() - 1,
        "only missing D weapon meshes receive visual aliases");
    check(synthetic[2103].nIndexMesh == 77 && synthetic[2103].nIndexTexture == 8,
        "an explicit D weapon visual is preserved");
    for (std::size_t i = 1; i < legacy_d_weapon_visuals::Aliases.size(); ++i)
    {
        const auto& alias = legacy_d_weapon_visuals::Aliases[i];
        check(synthetic[alias.itemIndex].nIndexMesh == synthetic[alias.visualIndex].nIndexMesh &&
            synthetic[alias.itemIndex].nIndexTexture == synthetic[alias.visualIndex].nIndexTexture,
            "D weapon alias copies mesh and texture");
        check(synthetic[alias.itemIndex].damage == static_cast<int>(alias.itemIndex),
            "D weapon alias preserves gameplay stats");
    }
    check(legacy_d_weapon_visuals::Apply<ItemVisualProbe>(nullptr, synthetic.size()) == 0,
        "null catalog is ignored safely");

    std::vector<STRUCT_ITEMLIST> loaded(MAX_ITEMLIST);
    const auto path = RuntimeItemListPath();
    check(!path.empty(), "runtime ItemList.bin fixture is found");
    if (!path.empty())
    {
        check(WYD748_LoadItemList(path.string().c_str(), loaded.data(), loaded.size()),
            "runtime ItemList.bin loads with D weapon visual aliases");
        for (const auto& alias : legacy_d_weapon_visuals::Aliases)
        {
            check(loaded[alias.itemIndex].nIndexMesh > 0 &&
                loaded[alias.itemIndex].nIndexMesh == loaded[alias.visualIndex].nIndexMesh &&
                loaded[alias.itemIndex].nIndexTexture == loaded[alias.visualIndex].nIndexTexture,
                "runtime D weapon row resolves to the matching standard artwork");
        }
        check(ItemEffect(loaded[2116], 2) == 300 && ItemEffect(loaded[936], 2) == 339,
            "Mjollnir visual fix keeps D grade damage separate from the standard weapon");
    }

    return failures;
}
