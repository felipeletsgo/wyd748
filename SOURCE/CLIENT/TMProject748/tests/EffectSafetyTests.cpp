#include "../internal/render/effects/core/EffectGuards.h"
#include "../internal/render/effects/core/EffectTiming.h"
#include "../internal/render/effects/core/EffectVisibility.h"
#include "SourceMethod.h"

#include <windows.h>

#include <algorithm>
#include <climits>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <initializer_list>
#include <iterator>
#include <regex>
#include <sstream>
#include <string>
#include <utility>
#include <vector>

namespace
{
void TestFieldEffectRange(int& checks, int& failures)
{
    auto check = [&](bool pass, const char* label) {
        ++checks;
        if (!pass) {
            ++failures;
            std::fprintf(stderr, "FAIL field effect range: %s\n", label);
        }
    };
    WydMATRIX view{};
    view._11 = view._22 = view._33 = view._44 = 1.0f;
    WydMATRIX projection{};
    projection._11 = 1.5f;
    projection._22 = 2.0f;
    const auto depth = effect_visibility::FieldDepth(70.0f, 22.0f);
    check(effect_visibility::FieldDepth(23.0f, 20.0f) == 45.0f &&
        effect_visibility::FieldDepth(70.0f, 20.0f) == 75.0f && depth == 77.0f,
        "the depth follows fog and zoom, with the prior 45-unit reach as a minimum");
    check(effect_visibility::IntersectsView({0, 0, 63}, 1.0f, view, projection, depth) &&
        effect_visibility::IntersectsView({24, 0, 39}, 1.0f, view, projection, depth),
        "a distant projectile and a light at the edge remain visible");
    check(!effect_visibility::IntersectsView({28, 20, 20}, 1.0f, view, projection, depth) &&
        !effect_visibility::IntersectsView({0, 0, -10}, 1.0f, view, projection, depth),
        "effects entirely offscreen or behind the camera are excluded");
    check(effect_visibility::IntersectsView({28, 0, 38}, 3.0f, view, projection, depth) &&
        !effect_visibility::IntersectsView({28, 0, 38}, 1.0f, view, projection, depth) &&
        effect_visibility::IntersectsView({0, 0, 79}, 2.0f, view, projection, depth) &&
        !effect_visibility::IntersectsView({0, 0, 80}, 2.0f, view, projection, depth),
        "the effect extent is respected at side and far clipping planes");
    view._11 = view._33 = 0.0f;
    view._13 = 1.0f;
    view._31 = -1.0f;
    view._41 = 2099.0f;
    view._43 = -2102.0f;
    const WydVECTOR3 armiaLight{2120.66f, 2.2f, 2099.26f};
    const bool from2102 = effect_visibility::IntersectsView(armiaLight, 1.0f, view, projection, depth);
    view._43 = -2104.0f;
    check(from2102 && effect_visibility::IntersectsView(armiaLight, 1.0f, view, projection, depth),
        "Armia's purple light is kept at both positions with a rotated view");
}

std::filesystem::path ClientRoot()
{
    const auto marker = std::filesystem::path("internal") / "render" / "effects";
    std::error_code error;
    auto current = std::filesystem::current_path(error);
    for (int depth = 0; depth < 10 && !current.empty(); ++depth) {
        if (std::filesystem::exists(current / marker, error))
            return current;
        const auto nested = current / "SOURCE/CLIENT" / "TMProject748";
        if (std::filesystem::exists(nested / marker, error))
            return nested;
        const auto parent = current.parent_path();
        if (parent == current)
            break;
        current = parent;
    }
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length == MAX_PATH)
        return {};
    current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 10 && !current.empty(); ++depth) {
        const auto nested = current / "SOURCE/CLIENT" / "TMProject748";
        if (std::filesystem::exists(nested / marker, error))
            return nested;
        const auto parent = current.parent_path();
        if (parent == current)
            break;
        current = parent;
    }
    return {};
}

std::string ReadFile(const std::filesystem::path& path)
{
    std::ifstream input(path, std::ios::binary);
    if (!input)
        return {};
    std::string text{std::istreambuf_iterator<char>(input), {}};
    text.erase(std::remove(text.begin(), text.end(), '\r'), text.end());
    return text;
}

std::string ReadSource(const char* relative)
{
    const auto root = ClientRoot();
    return root.empty() ? std::string{} : ReadFile(root / relative);
}

std::string Squeeze(const std::string& body)
{
    auto code = source_contract::MaskCpp(body);
    code.erase(std::remove_if(code.begin(), code.end(), [](unsigned char c) {
        return c == ' ' || c == '\t' || c == '\n';
    }), code.end());
    return code;
}

// Files owned by the device-reset lane; their contracts are checked there.
bool OwnedElsewhere(const std::filesystem::path& file)
{
    const auto name = file.filename().string();
    return name.rfind("TMEffectSkinMesh.", 0) == 0 || name.rfind("TMEffectDust.", 0) == 0 ||
        name.rfind("TMDust.", 0) == 0;
}

void TestSwingEmitters(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety swing emitters: %s\n", name); }
    };
    using swing_emitter::Family;
    const Family families[] = {swing_emitter::Berserk, swing_emitter::HandFour, swing_emitter::Assert,
        swing_emitter::MagicWeapon, swing_emitter::ArmorClass};

    // Frame periods of about 30, 60, 144 and 500 FPS. All buffs are active
    // together, and the window crosses the 2^31 tick boundary.
    for (unsigned int period : {33u, 16u, 7u, 2u}) {
        swing_emitter::Clock clock;
        int counts[swing_emitter::FamilyCount]{};
        const unsigned int start = 0x7FFFFE00u;
        for (unsigned int t = 0; t < 1000; t += period)
            for (const auto family : families)
                if (clock.TryEmit(family, start + t))
                    ++counts[family];
        for (const auto family : families) {
            const unsigned int interval = swing_emitter::kIntervalMs[family];
            const int lowest = static_cast<int>(1000 / (interval + period));
            const int highest = static_cast<int>(1000 / interval) + 1;
            check(counts[family] >= lowest && counts[family] <= highest,
                "each family emits at its own interval, independent of the frame rate and of other buffs");
        }
        check(counts[swing_emitter::Berserk] <= 10,
            "Berserk emits at most ten billboards per swing per second (was one per frame)");
        check(counts[swing_emitter::MagicWeapon] > 0 && counts[swing_emitter::ArmorClass] > 0,
            "Assert no longer suppresses Magic Weapon and Armor Class");
    }

    swing_emitter::Clock clock;
    check(clock.TryEmit(swing_emitter::Assert, 1000) && clock.TryEmit(swing_emitter::MagicWeapon, 1000),
        "one family emitting does not consume another family's interval");
    check(!clock.TryEmit(swing_emitter::Assert, 1050) && clock.TryEmit(swing_emitter::Assert, 1051),
        "an emission needs strictly more than the interval and advances its own clock");
    check(!clock.TryEmit(static_cast<Family>(swing_emitter::FamilyCount), 5000) &&
        !clock.TryEmit(static_cast<Family>(-1), 5000), "an unknown family never emits");

    swing_emitter::Clock high;
    check(high.TryEmit(swing_emitter::Berserk, 0x80000100u),
        "the first emission happens when the server tick has its high bit set");
}

void TestTiming(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety timing: %s\n", name); }
    };
    using namespace effect_timing;

    // A22-06: Town Portal starts with m_dwLastTime = 0.
    check(IntervalElapsed(0x80000100u, 0, 100), "Town Portal emits after 24.8 days of uptime");
    check(!IntervalElapsed(1100, 1000, 100) && IntervalElapsed(1101, 1000, 100), "interval boundary is exclusive");
    check(!IntervalElapsed(0x10u, 0xFFFFFFF0u, 100) && IntervalElapsed(0x100u, 0xFFFFFF00u, 100),
        "the interval gate is correct across the 2^32 wrap");

    // A22-06: Freeze Blade segments may start up to 500 ms in the future.
    check(!HasStarted(0x7FFFFF00u, 0x7FFFFF00u + 100), "a future start is not reached at high ticks");
    check(HasStarted(0x7FFFFF00u + 100, 0x7FFFFF00u + 100), "the start tick counts as started");
    check(HasStarted(0x80000100u, 0x7FFFFF00u) && HasStarted(0x100u, 0xFFFFFF00u),
        "a start before the 2^31 or 2^32 boundary counts as started");

    // A21-11: TMFireEffect deletion across the wrap and after a clock step back.
    check(LifetimeExceeded(0x900u, 0xFFFFFF00u, 2500), "an effect created before the wrap expires after it");
    check(!LifetimeExceeded(0xFFFFFF00u - 5, 0xFFFFFF00u, 2500), "a clock that stepped back does not expire it");
    check(!LifetimeExceeded(1000 + 2500, 1000, 2500) && LifetimeExceeded(1000 + 2501, 1000, 2500),
        "the lifetime boundary matches the previous strict comparison");
    check(!LifetimeExceeded(0xFFFFFFFFu, 0, 0), "a zero lifetime never expires");

    check(ClampedAge(915, 1000) == 0 && ClampedAge(0, 0) == 0 && ClampedAge(10, 0) == 10,
        "timed effects clamp a backward clock correction and retain tick zero");
    check(ClampedAge(0x10u, 0xFFFFFFF0u) == 32,
        "timed effect phase and expiry share the same elapsed time across wrap");

    // A21-11: billboard scale velocity after long uptime.
    check(ElapsedFloat(0x7FFF0005u, 0x7FFF0000u) == 5.0f && ElapsedFloat(0x100u, 0xFFFFFF00u) == 512.0f,
        "elapsed time keeps millisecond precision at high ticks and across the wrap");

    // A21-11: TMEffectMesh cycle.
    check(CycleProgress(1234, 0, 0) == 0.0f, "a zero cycle gives progress 0 instead of a division by zero");
    check(CycleProgress(1500, 0, 1000) == 0.5f && CycleProgress(0x100u, 0xFFFFFF00u, 1000) == 0.512f,
        "cycle progress uses the tick difference");

    // A21-11: TMEffectMeshRotate countdown phase. The start is staggered up to
    // 900 ms into the future; the phase must not jump when time passes it.
    for (unsigned int period : {1000u, 2000u}) {
        const unsigned int start = 0xFFFFFF00u;
        bool equalBefore = true;
        bool continuous = true;
        for (unsigned int step = 0; step < 4000; ++step) {
            const unsigned int now = start - 900 + step;
            const unsigned int phase = CountdownPhase(start, now, period);
            if (static_cast<int>(start - now) >= 0 && phase != (start - now) % period)
                equalBefore = false;
            const unsigned int next = CountdownPhase(start, now + 1, period);
            if ((phase + period - next) % period != 1)
                continuous = false;
        }
        check(equalBefore, "the phase equals the previous expression until the start tick");
        check(continuous, "the phase advances by one millisecond per millisecond, without a jump");
    }
    check(CountdownPhase(5, 7, 0) == 0, "a zero period gives phase 0");

    // A21-11: TMEffectBillBoard3::SetShort window.
    check(ShortWindowProgress(1450, 1400, 1000, 500) == 0.5f, "a valid short window keeps its progress");
    check(ShortWindowProgress(1500, 1500, 1000, 500) == 1.0f && ShortWindowProgress(1700, 1600, 1000, 500) == 1.0f,
        "a short time at or after the expiry gives a complete window instead of a zero or wrapped divisor");
}

void TestBounds(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety bounds: %s\n", name); }
    };
    // A21-08: TMEffectSpark.
    check(effect_spark::ClampCount(-3) == 0 && effect_spark::ClampCount(0) == 0 &&
        effect_spark::ClampCount(3) == 3 && effect_spark::ClampCount(5) == 5 &&
        effect_spark::ClampCount(8) == 5 && effect_spark::ClampCount(INT_MAX) == 5,
        "the spark count is clamped to the five child slots");
    check(effect_spark::ParentLifetime(1000) == 900, "current callers keep the 100 ms margin");
    check(effect_spark::ParentLifetime(100) == 100 && effect_spark::ParentLifetime(50) == 50 &&
        effect_spark::ParentLifetime(1) == 1 && effect_spark::ParentLifetime(0) == 0,
        "short lifetimes neither wrap nor become infinite");
    bool ordered = true;
    for (unsigned int child = 1; child <= 1500; ++child) {
        const unsigned int parent = effect_spark::ParentLifetime(child);
        if (parent == 0 || parent > child)
            ordered = false;
        for (unsigned int delay : {0u, 1u, 7u}) {
            const unsigned int parentCreate = 0xFFFFFF00u;
            const unsigned int childCreate = parentCreate + delay;
            for (unsigned int t = 0; t <= child + delay + 3; t += 1) {
                const unsigned int now = parentCreate + t;
                if (effect_timing::LifetimeExceeded(now, childCreate, child) &&
                    !effect_timing::LifetimeExceeded(now, parentCreate, parent))
                    ordered = false;
            }
        }
    }
    check(ordered, "the parent never outlives a child it moves through a raw pointer");

    // A22-04: Thunder Bolt (three rows) and Haste (five colors).
    check(effect_bounds::RowOr(5, 3, 0) == 0 && effect_bounds::RowOr(3, 3, 0) == 0 &&
        effect_bounds::RowOr(-1, 3, 0) == 0, "an out-of-table variant selects the fallback row");
    check(effect_bounds::RowOr(0, 3, 0) == 0 && effect_bounds::RowOr(2, 3, 0) == 2 &&
        effect_bounds::RowOr(4, 5, 0) == 4, "valid variants keep their own row");
}

void TestShadeMask(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety shade mask: %s\n", name); }
    };
    static char mask[shade_mask::kSize][shade_mask::kSize];
    std::memset(mask, 5, sizeof(mask));
    int height = -1;
    for (const auto& outside : std::initializer_list<std::pair<int, int>>{{-1, 10}, {128, 10}, {10, -1}, {10, 128}, {-129, 0}})
        check(!shade_mask::Sample(mask, outside.first, outside.second, height),
            "an owner sample outside this block is not read");
    check(height == -1, "a rejected sample leaves the height unchanged");
    check(!shade_mask::Sample(nullptr, 1, 1, height), "a missing mask is rejected");

    mask[60][60] = 10;
    check(shade_mask::Sample(mask, 60, 60, height) && height == 10, "a low cell keeps its own height");
    mask[10][10] = 20;
    check(shade_mask::Sample(mask, 10, 10, height) && height == 5, "a high cell takes the +y neighbor first");
    mask[20][20] = 20;
    mask[21][20] = 15;
    mask[19][20] = 3;
    check(shade_mask::Sample(mask, 20, 20, height) && height == 3, "then the -y neighbor");
    mask[30][30] = 20;
    mask[31][30] = 15;
    mask[29][30] = 15;
    mask[30][31] = 15;
    mask[30][29] = 15;
    check(shade_mask::Sample(mask, 30, 30, height) && height == 20, "a cell without a low neighbor keeps its height");
    mask[127][40] = 20;
    mask[126][40] = 4;
    check(shade_mask::Sample(mask, 40, 127, height) && height == 4,
        "at the last row the +y neighbor is skipped, not read past the map");
    mask[0][0] = 20;
    mask[1][0] = 15;
    mask[0][1] = 7;
    check(shade_mask::Sample(mask, 0, 0, height) && height == 7,
        "at the first row and column the -y and -x neighbors are skipped");
}

// Every scalar and pointer member of these classes has a default
// initializer, so a variant that skips an assignment cannot read garbage.
void TestMemberDefaults(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety member defaults: %s\n", name); }
    };
    const std::regex scalar(
        R"(^\s*(unsigned\s+int|unsigned\s+char|int|float|char|DWORD|bool|short|[A-Za-z_]\w*\s*\*+)\s*m_\w+\s*(\[[^\]]*\])?\s*(=[^;]*|\{[^;]*\})?\s*;\s*$)");
    for (const char* header : {
             "internal/render/effects/skills/TMSkillMagicArrow.h",
             "internal/render/effects/skills/TMSkillFire.h",
             "internal/render/effects/skills/TMSkillSpChange.h",
             "internal/render/effects/skills/TMSkillMeteorStorm.h",
             "internal/render/effects/skills/TMFireEffect.h",
             "internal/render/effects/core/TMEffectSWSwing.h",
             "internal/render/effects/core/TMEffectSpark.h"}) {
        const auto text = source_contract::MaskCpp(ReadSource(header));
        std::istringstream lines(text);
        std::string line;
        int members = 0;
        int missing = 0;
        while (std::getline(lines, line)) {
            std::smatch match;
            if (!std::regex_match(line, match, scalar))
                continue;
            ++members;
            if (!match[3].matched)
                ++missing;
        }
        if (members < 5 || missing != 0)
            std::fprintf(stderr, "  %s: %d scalar/pointer members, %d without initializer\n", header, members, missing);
        check(members >= 5 && missing == 0, "scalar and pointer members have default initializers");
    }
}

void TestSourceContracts(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety contract: %s\n", name); }
    };
    const auto root = ClientRoot();
    check(!root.empty(), "the client source tree is found");
    if (root.empty())
        return;

    // C-41 / A21-04 / A22-03: every vertex-buffer lock goes through the guard,
    // and destructors (C-34) create no effects or sounds.
    const std::regex destructor(R"((\w+)::~(\w+)\(\))");
    int sources = 0;
    int destructors = 0;
    for (const auto& entry : std::filesystem::recursive_directory_iterator(root / "internal" / "render" / "effects")) {
        if (!entry.is_regular_file() || OwnedElsewhere(entry.path()))
            continue;
        const auto extension = entry.path().extension().string();
        if (extension != ".cpp" && extension != ".h")
            continue;
        const auto source = ReadFile(entry.path());
        const auto code = source_contract::MaskCpp(source);
        if (entry.path().filename() != "EffectGuards.h") {
            if (code.find("->Lock(") != std::string::npos || code.find(".Lock(") != std::string::npos)
                std::fprintf(stderr, "  raw lock in %s\n", entry.path().filename().string().c_str());
            check(code.find("->Lock(") == std::string::npos && code.find(".Lock(") == std::string::npos,
                "effects use native geometry updates");
        }
        if (extension != ".cpp")
            continue;
        ++sources;
        for (std::sregex_iterator it(code.begin(), code.end(), destructor), end; it != end; ++it) {
            if ((*it)[1] != (*it)[2])
                continue;
            ++destructors;
            const auto body = source_contract::MaskCpp(source_contract::Method(source, it->str()));
            const bool clean = !body.empty() && body.find("new ") == std::string::npos &&
                body.find("AddChild(") == std::string::npos && body.find("Play(") == std::string::npos;
            if (!clean)
                std::fprintf(stderr, "  destructor %s allocates or plays\n", it->str().c_str());
            check(clean, "effect destructors create no effects or sounds");
        }
    }
    // 39 lane sources today (42 under core/ and skills/ minus the three
    // device-lane files); each defines a destructor.
    if (sources < 35 || destructors < 35)
        std::fprintf(stderr, "  census: %d sources, %d destructors\n", sources, destructors);
    check(sources >= 35 && destructors >= 35, "the effect census found the lane sources");

    for (const auto& [file, owner] : std::initializer_list<std::pair<const char*, const char*>>{
             {"internal/render/effects/skills/TMSkillMagicArrow.cpp", "TMSkillMagicArrow"},
             {"internal/render/effects/skills/TMSkillMeteorStorm.cpp", "TMSkillMeteorStorm"},
             {"internal/render/effects/skills/TMSkillIceSpear.cpp", "TMSkillIceSpear"},
             {"internal/render/effects/skills/TMSkillBash.cpp", "TMSkillBash"}}) {
        const auto source = ReadSource(file);
        const auto frame = Squeeze(source_contract::Method(source,
            std::string("int ") + owner + "::FrameMove(unsigned int dwServerTime)"));
        const auto impact = Squeeze(source_contract::Method(source, std::string("void ") + owner + "::SpawnImpact()"));
        check(!impact.empty() && impact.find("AddChild(") != std::string::npos,
            "the impact moved to a SpawnImpact member");
        check(frame.find("if(!m_cDeleted)SpawnImpact();g_pObjectManager->DeleteObject(this);") != std::string::npos,
            "the impact is created once, at natural expiry, before the effect deletes itself");
    }

    // A21-05 / A22-03: per-instance color of shared meshes is written in
    // Render, just before the instance draws, never in FrameMove.
    struct SharedMeshWriter { const char* file; const char* owner; const char* colorArgument; bool scaleInRender; };
    for (const auto& writer : std::initializer_list<SharedMeshWriter>{
             {"internal/render/effects/core/TMEffectCharge.cpp", "TMEffectCharge", ",m_dwMeshColor,", true},
             {"internal/render/effects/core/TMEffectStart.cpp", "TMEffectStart", ",m_dwMeshColor,", true},
             {"internal/render/effects/skills/TMSkillTownPortal.cpp", "TMSkillTownPortal", ",m_dwMeshColor,", true},
             {"internal/render/effects/skills/TMSkillMagicShield.cpp", "TMSkillMagicShield", ",m_dwMeshColor,", true},
             {"internal/render/effects/skills/TMSkillDoubleSwing.cpp", "TMSkillDoubleSwing", ",dwCol,91)", true},
             {"internal/render/effects/skills/TMSkillFreezeBlade.cpp", "TMSkillFreezeBlade", "{m_dwMeshColor}", false}}) {
        const auto source = ReadSource(writer.file);
        const auto frame = Squeeze(source_contract::Method(source,
            std::string("int ") + writer.owner + "::FrameMove(unsigned int dwServerTime)"));
        const auto render = Squeeze(source_contract::Method(source, std::string("int ") + writer.owner + "::Render()"));
        check(!frame.empty() && frame.find("Diffuse<") == std::string::npos &&
            frame.find("m_pVB") == std::string::npos, "FrameMove does not write shared vertex colors");
        const auto draw = (std::min)(render.find("->DrawAdditiveEffectMesh("), render.find("->DrawEffectMesh("));
        check(draw != std::string::npos && render.find(writer.colorArgument, draw) != std::string::npos,
            "Render passes the instance color on its DX11 draw");
        if (writer.scaleInRender)
            check(frame.find("pMesh->m_fScale") == std::string::npos &&
                frame.find("pMesh->m_nTextureIndex") == std::string::npos,
                "FrameMove leaves the shared mesh scale and texture to Render");
    }

    const auto rotate = Squeeze(source_contract::Method(ReadSource("internal/render/effects/core/TMEffectMeshRotate.cpp"),
        "int TMEffectMeshRotate::Render()"));
    check(source_contract::InOrder(rotate.find("if(!pMesh||!renderer)return0;"), rotate.find("->DrawAdditiveEffectMesh(")) &&
        rotate.find("->DrawEffectMesh(*pMesh,world,{Blend::Alpha,winding,false,true,180000,&material}") != std::string::npos &&
        rotate.find("SetRenderState(") == std::string::npos,
        "A21-10 rotating effects submit local draw state after checking mesh and renderer");

    const auto effectMesh = Squeeze(source_contract::Method(ReadSource("internal/render/effects/core/TMEffectMesh.cpp"),
        "int TMEffectMesh::Render()"));
    const auto renderer = Squeeze(source_contract::Method(ReadSource("internal/render/d3d11/FrameRenderer11.cpp"),
        "void FrameRenderer11::DrawEffectMesh(TMMesh& mesh, const WydMATRIX& world, const EffectStyle& effect,\n"
        "    const RenderDevice& reference, std::optional<std::uint32_t> tint, std::optional<int> firstTexture)"));
    check(source_contract::InOrder(effectMesh.find("if(pMesh)"), effectMesh.find("renderer->DrawEffectMesh(")) &&
        source_contract::InOrder(renderer.find("if(!geometry)return;"), renderer.find("pipeline_.DrawWorldMesh(")) &&
        effectMesh.find("SetRenderState(") == std::string::npos,
        "CS-094 missing geometry exits before effect submission without changing shared state");

    // A21-02: the swing emitters no longer share one clock.
    const auto swingSource = ReadSource("internal/render/effects/core/TMEffectSWSwing.cpp");
    const auto swing = Squeeze(swingSource);
    const auto updateSwing = Squeeze(source_contract::Method(swingSource, "int TMEffectSWSwing::FrameMove(unsigned int dwServerTime)"));
    const auto drawSwing = Squeeze(source_contract::Method(swingSource, "int TMEffectSWSwing::Render()"));
    const auto firstRibbon = drawSwing.find("if(!m_bHide&&m_bDraw)");
    check(source_contract::InOrder(updateSwing.find("m_bDraw=0;"), updateSwing.find("if(m_bHide)")) &&
        source_contract::InOrder(updateSwing.find("m_dwStartTime=0;"), updateSwing.find("if(m_bHide)")) &&
        source_contract::InOrder(firstRibbon, drawSwing.find("renderer->Draw")),
        "CS-088 DX11 suppresses hidden ribbons and update clears attack state first");
    const auto mesh = ReadSource("internal/render/mesh/CMesh.cpp");
    const auto skin = source_contract::Method(ReadSource("internal/render/mesh/TMSkinMesh.cpp"), "TMSkinMesh::~TMSkinMesh()");
    check(source_contract::Before(mesh, "m_pSwingEffect[i]->RemoveEnchant();",
        "g_pObjectManager->DeleteObject(m_pParentSkin->m_pSwingEffect[i]);") &&
        source_contract::Before(skin, "m_pSwingEffect[i]->RemoveEnchant();",
        "g_pObjectManager->DeleteObject(m_pSwingEffect[i]);"),
        "CS-087 live replacement retires the permanent glow before the trail");
    check(swing.find("m_dwOldTime") == std::string::npos, "no shared emitter timestamp remains");
    const auto billboards = ReadSource("internal/render/effects/core/TMEffectBillBoard.cpp");
    const auto billboardVisibility = Squeeze(source_contract::Method(billboards, "int TMEffectBillBoard::IsVisible()"));
    const auto billboardDraw = Squeeze(source_contract::Method(billboards, "int TMEffectBillBoard::Render()"));
    check(billboardVisibility.find("InFieldView({world._41,world._42,world._43},radius)") != std::string::npos &&
        source_contract::InOrder(billboardDraw.find("m_dwKey!=TreeNode::m_VisualKey4"), billboardDraw.find("->DrawEffectQuad(")) &&
        source_contract::InOrder(billboardDraw.find("if(IsVisible()==1)"), billboardDraw.find("->DrawEffectQuad(")),
        "billboard draw uses the current view and retains the sector gate");
    const auto updateSkin = Squeeze(source_contract::Method(
        ReadSource("internal/render/effects/core/TMEffectSkinMesh.cpp"),
        "int TMEffectSkinMesh::FrameMove(unsigned int dwServerTime)"));
    const auto skinVisibility = Squeeze(source_contract::Method(
        ReadSource("internal/render/effects/core/TMEffectSkinMesh.cpp"),
        "int TMEffectSkinMesh::IsVisible()"));
    check(skinVisibility.find("m_pOwner&&m_pOwner->m_dwObjType==3&&!m_pOwner->IsVisible()") != std::string::npos &&
        skinVisibility.find("GetCommonMesh") == std::string::npos,
        "owner-bound skin effects do not depend on the missing common mesh 331");
    const auto actorTable = updateSkin.find("g_MobAniTable[m_nSkinMeshType]");
    const auto wingMotion = updateSkin.find("case10:");
    check(source_contract::InOrder(updateSkin.find("m_nSkinMeshType>=0&&m_nSkinMeshType<MAX_ANI_TYPE"), actorTable) &&
        updateSkin.find("g_MobAniTable[", actorTable + 1) == std::string::npos &&
        source_contract::InOrder(wingMotion, updateSkin.find("m_pSkinMesh->SetAnimation(0);", wingMotion)) &&
        updateSkin.find("setActorAnimation(", wingMotion) == std::string::npos,
        "CS-043 wings use their own cut and actor effects stay within the actor table");
    for (const char* gate : {"m_emitters.TryEmit(swing_emitter::Berserk,dwServerTime)",
             "m_emitters.TryEmit(swing_emitter::HandFour,dwServerTime)",
             "m_emitters.TryEmit(swing_emitter::Assert,dwServerTime)",
             "m_emitters.TryEmit(swing_emitter::MagicWeapon,dwServerTime)",
             "m_emitters.TryEmit(swing_emitter::ArmorClass,dwServerTime)"})
        check(swing.find(gate) != std::string::npos, "each weapon emitter family uses its own clock");
}
}

int RunEffectSafetyTests(int& checks)
{
    int failures = 0;
    TestFieldEffectRange(checks, failures);
    TestSwingEmitters(checks, failures);
    TestTiming(checks, failures);
    TestBounds(checks, failures);
    TestShadeMask(checks, failures);
    TestMemberDefaults(checks, failures);
    TestSourceContracts(checks, failures);
    return failures;
}
