#include "../internal/render/world/terrain/TMGroundAttachTable.h"
#include "TestFixturePath.h"

#include <cstdio>

int RunGroundAttachTableTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL ground attach table: %s\n", message);
        }
    };

    // Known cells of the imported newer-base source. They are not 7.48 evidence.
    constexpr ground_attach::Rule known[]{
        {1, 1, 2, 2, 2, 2}, {16, 15, 0, 0, 0, 1}, {16, 16, 0, 1, 1, 0},
        {17, 16, 1, 1, 0, 0}, {18, 16, 1, 1, 0, 1}, {30, 28, 0, 0, 0, 0},
    };
    for (const auto& cell : known) {
        const auto* rule = ground_attach::Find(cell.x, cell.y);
        check(rule && rule->left == cell.left && rule->right == cell.right && rule->up == cell.up &&
            rule->down == cell.down, "a known cell keeps its four flags");
    }
    for (const auto& cell : {ground_attach::Rule{-1, -1}, ground_attach::Rule{0, 0}, ground_attach::Rule{320, 320}})
        check(!ground_attach::Find(cell.x, cell.y), "a cell outside the table has no rule");

    // Each table row is a distinct cell, so lookup order cannot change results.
    for (int i = 0; i < static_cast<int>(sizeof(ground_attach::kRules) / sizeof(ground_attach::kRules[0])); ++i)
        for (int j = i + 1; j < static_cast<int>(sizeof(ground_attach::kRules) / sizeof(ground_attach::kRules[0])); ++j)
            check(ground_attach::kRules[i].x != ground_attach::kRules[j].x ||
                ground_attach::kRules[i].y != ground_attach::kRules[j].y,
                "table cells are unique");

    // The shipped 7.48 fields below use the neighbor fallback. The expected
    // flags record the asset neighbors independently of the fallback code.
    constexpr ground_attach::Rule krFields[]{
        {1, 4, 0, 0, 0, 0}, {1, 24, 0, 1, 0, 0}, {2, 2, 0, 0, 0, 0},
        {2, 4, 1, 0, 0, 0}, {2, 24, 1, 0, 0, 0}, {2, 31, 1, 1, 0, 0},
        {4, 24, 0, 1, 0, 0}, {5, 24, 1, 0, 0, 0}, {7, 11, 0, 1, 0, 0},
        {7, 24, 0, 0, 0, 0}, {8, 11, 1, 0, 0, 0}, {9, 11, 1, 1, 0, 0},
        {12, 28, 0, 1, 0, 0}, {16, 2, 0, 0, 0, 0}, {23, 30, 0, 1, 0, 1},
        {23, 31, 0, 1, 1, 0}, {24, 30, 1, 1, 0, 1}, {24, 31, 1, 1, 1, 0},
        {25, 30, 1, 0, 0, 1}, {25, 31, 1, 0, 1, 0}, {27, 12, 1, 0, 1, 0},
        {27, 31, 0, 1, 0, 0}, {28, 31, 1, 1, 0, 0}, {29, 30, 0, 0, 0, 1},
        {29, 31, 1, 0, 1, 0}, {30, 26, 0, 0, 0, 0},
    };
    const auto sample = test_fixture::FindFromExecutable("SOURCE/CLIENT/client748/Env/Field0424.trn");
    check(!sample.empty(), "shipped 7.48 terrain fixtures are present");
    if (sample.empty())
        return failures;

    const auto directory = sample.parent_path();
    const auto hasFieldFile = [&](int x, int y, const char* extension) {
        char name[24]{};
        std::snprintf(name, sizeof(name), "Field%02d%02d.%s", x, y, extension);
        return std::filesystem::is_regular_file(directory / name);
    };
    const auto hasField = [&](int x, int y) {
        return hasFieldFile(x, y, "trn") && hasFieldFile(x, y, "dat");
    };
    for (const auto& cell : krFields) {
        const auto x = cell.x;
        const auto y = cell.y;
        char message[96]{};
        std::snprintf(message, sizeof(message), "field (%d,%d) uses the shipped neighbor flags", x, y);
        const auto derived = ground_attach::FromNeighbours(x, y, hasField(x - 1, y), hasField(x + 1, y),
            hasField(x, y - 1), hasField(x, y + 1));
        check(hasFieldFile(x, y, "trn") && !ground_attach::Find(x, y) && derived.x == x && derived.y == y &&
            derived.left == cell.left && derived.right == cell.right &&
            derived.up == cell.up && derived.down == cell.down, message);
    }
    return failures;
}
