#include "SourceMethod.h"

#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

// Native FUN_0042e8a1 (inventory) and FUN_004f59b4 (ground) tint ankh meshes
// 737..739 with {0xFFFF4400, 0xFF3366FF, 0xFF00FF00}[mesh - 737]. A decompiled
// stack offset once replaced the table lookup in the inventory renderer.
namespace
{
std::string ReadSource(const char* relative)
{
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length == MAX_PATH) return {};
    auto directory = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 8 && !directory.empty(); ++depth) {
        std::ifstream input(directory / relative, std::ios::binary);
        if (input) return {std::istreambuf_iterator<char>(input), {}};
        directory = directory.parent_path();
    }
    return {};
}
}

int RunAnkhInventoryTintTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* message) {
        ++checks;
        if (!condition) {
            ++failures;
            std::printf("FAIL: %s\n", message);
        }
    };
    const auto render = ReadSource("SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp");
    const auto ground = ReadSource("SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp");
    check(!render.empty() && !ground.empty(), "ankh renderers located");
    const auto pipeline = ReadSource("SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp");
    const auto table = render.find("dwColor[3] = { 0xFFFF4400, 0xFF3366FF, 0xFF00FF00 }");
    const auto draw = render.find("pMesh->RenderForUI(", table);
    check(table != std::string::npos && draw != std::string::npos &&
        render.find("dwColor[ipControl->n3DObjIndex - 737]", draw) != std::string::npos,
        "inventory ankhs pass the three native colors to icon rendering");
    const auto inventory = pipeline.find("void FrameRenderer11::DrawInventory(");
    const auto color = pipeline.find("const auto tint = Rgb(ankhTint);", inventory);
    const auto meshDraw = pipeline.find("pipeline_.DrawWorldMesh(", inventory);
    check(source_contract::InOrder(color, meshDraw) &&
        source_contract::InOrder(pipeline.find("style.replaceVertexColor = true;", color), meshDraw) &&
        source_contract::InOrder(pipeline.find("style.vertexColor = {tint.x, tint.y, tint.z, 1.0f};", color), meshDraw),
        "the inventory mesh draw uses the icon tint in its local material");
    check(ground.find("DrawEffectMesh(*pMesh, world, style, *g_pDevice, dwColor[nMeshIndex - 737],") != std::string::npos,
        "ground ankhs pass the same native tint to effect rendering");
    return failures;
}
