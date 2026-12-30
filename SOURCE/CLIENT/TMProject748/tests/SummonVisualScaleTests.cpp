#include "../internal/game/entities/MonsterVisualScale.h"
#include "SourceMethod.h"
#include "TestFixturePath.h"
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

// Server companions ("Name^") copy the caster's CON; their size must stay at
// the base scale instead of following CON like ordinary monsters.
namespace
{
std::string ReadAppearanceSource()
{
    return test_fixture::ReadClientSource("internal/game/entities/TMHumanAppearance.cpp");
}
}

int RunSummonVisualScaleTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* message) {
        ++checks;
        if (!condition) {
            ++failures;
            std::printf("FAIL: %s\n", message);
        }
    };
    using monster_visual_scale::IsSummonName;
    check(IsSummonName("Condor^") && IsSummonName("Hatchling^") && IsSummonName("Wolf^x"),
        "server companion names are summons");
    check(!IsSummonName("Condor") && !IsSummonName("^Condor") && !IsSummonName("") && !IsSummonName(nullptr),
        "ordinary or malformed names are not summons");

    const auto body = source_contract::Method(ReadAppearanceSource(), "void TMHuman::SetCharHeight(unsigned int con)");
    const auto summon = body.find("monster_visual_scale::IsSummonName(m_szName)");
    const auto base = body.find("m_fScale = monster_visual_scale::Base;", summon);
    const auto monsterScale = body.find("m_fScale = monster_visual_scale::ForMonster(m_sHeadIndex, static_cast<float>(static_cast<int>(con)));");
    check(source_contract::InOrder(summon, base) && source_contract::InOrder(base, monsterScale),
        "SetCharHeight keeps summons at the base scale before applying CON");
    check(monster_visual_scale::Base < monster_visual_scale::FromCon(5000.0f),
        "the base scale is smaller than a high-CON monster");
    return failures;
}
