#pragma once

// EXTENSAO_COORDENADA: the button of the inventory window that asks to delete
// every item. UI/InventoryTrash.wyt has the bin of the 7.70 inventory in two
// 32-pixel tiles: normal and highlighted.
namespace inventory_trash
{
    constexpr int TextureSlot = 510; // Empty in the shipped 7.48 table.
    constexpr int TextureSet = 560;  // After the C.C. sets.
    constexpr int Tile = 32;
    constexpr const char* TextureFile = "UI\\InventoryTrash.wyt";

    // Logical 800x600 pixels, between the left border and the gold field
    // (80..170). The owner selected this position.
    constexpr float X = 33.0f, Y = 395.0f, Size = 22.0f;
}
