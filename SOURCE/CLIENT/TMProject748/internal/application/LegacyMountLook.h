#pragma once

// Model and grades of the mounts from the 7.48 catalog.
namespace legacy_mount
{
constexpr bool Contains(int item)
{
    return (item >= 2360 && item < 2390) || (item >= 2960 && item < 3000) || (item >= 3980 && item < 3999);
}

// Two mounts share the look of item 2387, which has its own armored model.
constexpr int VisualItem(int item) { return item == 2382 || item == 2383 ? 2387 : item; }

// Catalog row that holds the model.
constexpr int Model(int item)
{
    if (item >= 3980 && item <= 3988)
        return 342 + (item - 3980) % 3;
    switch (item)
    {
    case 2378: return 333;
    case 2387: case 2388: return 336;
    case 2389: return 346;
    case 2960: return 344;
    case 2961: return 345;
    case 3989: return 345;
    case 3990: return 334;
    case 3991: return 335;
    case 3992: return 318;
    case 3993: case 3994: return 200;
    case 3995: return 352;
    case 3996: return 389;
    case 3997: return 293;
    }
    return item - 2045;
}

// Completes the look after both main meshes and skins hold the model.
template<class Look, class Grades>
void Dress(int sourceItem, int grade, int& skinMeshType, Look& look, Grades& grades)
{
    const int item = VisualItem(sourceItem);
    const int model = Model(item);
    const auto third = static_cast<unsigned char>(grade);
    const auto dress = [&](int mesh, unsigned char body, unsigned char detail)
    {
        look.Mesh2 = static_cast<short>(mesh);
        grades.Sanc0 = grades.Sanc1 = body;
        grades.Sanc2 = detail;
    };

    switch (item)
    {
    case 3993:
    case 3997:
        return dress(0, 12, 0);
    case 3994:
        look.Skin0 = look.Skin1 = 8;
        return dress(0, 12, 0);
    case 3995:
        skinMeshType = 59;
        return dress(look.Mesh2, 0, 0);
    case 3996:
        return dress(0, 0, 0);
    case 2387:
        if (sourceItem != 2387)
            return dress(8, third, third);
        look.Mesh0 = look.Mesh1 = 10;
        return dress(11, 0, third);
    case 2388:
        return dress(9, third, third);
    }

    if (model >= 321 && model <= 330)
        return dress((model - 321) % 5 + 1, 0, third);
    if (model >= 334 && model <= 338)
        return dress(look.Mesh0, third, third);
    if (model >= 339 && model <= 341)
        return dress(look.Mesh0 + model - 339, third, third);
    switch (model)
    {
    case 342: return dress(look.Mesh0, 0, 0);
    case 343: return dress(11, 0, 0);
    case 344: return dress(10, 0, 0);
    case 345: return dress(11, 0, 7);
    }
    dress(0, third, 0);
}
}
