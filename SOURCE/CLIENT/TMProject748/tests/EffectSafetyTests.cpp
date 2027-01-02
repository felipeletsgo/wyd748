#include "../internal/core/MapRegion.h"
#include "../internal/render/effects/core/EffectGuards.h"
#include "../internal/render/effects/core/EffectTiming.h"
#include "../internal/render/effects/core/EffectVisibility.h"
#include "../internal/render/mesh/TMSkinMeshCostumes.h"
#include "SourceMethod.h"
#include "TestFixturePath.h"

#include <windows.h>

#include <algorithm>
#include <climits>
#include <cmath>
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
    const float corner = effect_visibility::CornerDistance(depth, projection);
    const float side = depth / projection._11, top = depth / projection._22;
    check(std::abs(corner - std::sqrt(depth * depth + side * side + top * top)) < 0.01f,
        "the reach includes the far corners of the view");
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
    return test_fixture::FindFromExecutable("SOURCE/CLIENT/TMProject748/TMProject748.vcxproj").parent_path();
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

    // A22-06: the first emission uses an unsigned interval from tick zero.
    check(IntervalElapsed(0x80000100u, 0, 100), "an initial interval can elapse after 24.8 days of uptime");
    check(!IntervalElapsed(1100, 1000, 100) && IntervalElapsed(1101, 1000, 100), "interval boundary is exclusive");
    check(!IntervalElapsed(0x10u, 0xFFFFFFF0u, 100) && IntervalElapsed(0x100u, 0xFFFFFF00u, 100),
        "the interval gate is correct across the 2^32 wrap");

    check(!EmissionDue(0x800000FFu, 0x80000100u, std::nullopt, 100) &&
        EmissionDue(0x80000100u, 0x80000100u, std::nullopt, 100) &&
        !EmissionDue(100, 90, std::nullopt, 100) && EmissionDue(101, 90, std::nullopt, 100),
        "B16#06 first emissions preserve startup cadence and wait for the effect start");
    check(!EmissionDue(1019, 1000, 1104u, 100) && !EmissionDue(1204, 1000, 1104u, 100) &&
        EmissionDue(1205, 1000, 1104u, 100),
        "B16#06 a clock correction neither duplicates nor resets an emission");
    check(!EmissionDue(0x10u, 0xFFFFFF00u, 0xFFFFFFF0u, 100) &&
        EmissionDue(0x55u, 0xFFFFFF00u, 0xFFFFFFF0u, 100) &&
        !EmissionDue(0xFFFFFFFFu, 0xFFFFFF00u, 0u, 100) &&
        EmissionDue(101, 0xFFFFFF00u, 0u, 100),
        "B16#06 the repeat interval handles rollover and keeps tick zero as an emission");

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

    // B16#04: controller and shade constructors can sample adjacent ticks.
    check(ClampedAge(1000, 1001) == 0 && ClampedAge(1030, 1001) == 29,
        "a later shade creation tick does not cause unsigned lifetime underflow");

    AgeClock lazyClock;
    check(lazyClock.Advance(0) == 0 && lazyClock.Advance(0xFFFFFFFBu) == 0 && lazyClock.Advance(5) == 5,
        "B15#06 a billboard starts at tick zero and recovers its original age after a clock correction");
    AgeClock timedClock;
    timedClock.Start(0xFFFFFF00u);
    check(timedClock.Advance(0xFFFFFF05u) == 5 && timedClock.Advance(0x100u) == 512 &&
        timedClock.Advance(0xABu) == 427 && timedClock.Advance(0x200u) == 768,
        "B15#06 the clock keeps precise age through rollover and a backward correction");
    AgeClock externalClock;
    check(!externalClock.AgeAt(1200) && externalClock.Advance(1000) == 0 &&
        externalClock.AgeAt(915) == 0 && externalClock.AgeAt(1030) == 30 &&
        externalClock.Advance(1010) == 10,
        "B15#06 external animation can sample the clock before or between frames without moving it");
    AgeClock persistentClock;
    persistentClock.Start(10);
    check(persistentClock.Advance(0x4000000Au) == 0x40000000u &&
        persistentClock.Advance(0x8000000Au) == 0x80000000u &&
        persistentClock.Advance(0xC000000Au) == 0xC0000000u &&
        persistentClock.Advance(10) == 0x100000000ull,
        "B15#06 a persistent effect keeps aging beyond the signed range and one full tick cycle");

    check(CycleProgress(1234, 0) == 0.0f, "a zero cycle gives progress 0 instead of a division by zero");
    check(CycleProgress(1500, 1000) == 0.5f && CycleProgress(512, 1000) == 0.512f,
        "cycle progress keeps the established phase for a given age");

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
    check(ShortWindowProgress(50, 0, 0xFFFFFFC0u, 164) == 0.5f &&
        ShortWindowProgress(0xFFFFFFFFu, 0, 0xFFFFFFC0u, 164) == 0.0f,
        "B10#03 a beam shortened at tick zero retracts after wrap and clamps a clock step-back");
}

void TestBounds(int& checks, int& failures)
{
    auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) { ++failures; std::fprintf(stderr, "FAIL EffectSafety bounds: %s\n", name); }
    };
    {
        using namespace map_region;
        struct Position { float x, y; };
        check(IsSnowField(CellOf(Position{ 27 * 128.0f, 21 * 128.0f })) && IsSnowField(CellOf(Position{ 31 * 128.0f - 1.0f, 25 * 128.0f - 1.0f })) &&
            !IsSnowField({ 26, 22 }) && !IsSnowField({ 31, 22 }) && !IsSnowField({ 28, 20 }) && !IsSnowField({ 28, 25 }),
            "the snow field covers cells 27..30 by 21..24");
        check(IsKefraCastle({ 17, 30 }) && IsKefraCastle({ 19, 31 }) && !IsKefraCastle({ 16, 30 }) && !IsKefraCastle({ 20, 30 }) &&
            !IsKefraCastle({ 18, 29 }) && IsKefraHall({ 18, 30 }) && !IsKefraHall({ 18, 31 }) &&
            IsWarField({ 8, 15 }) && IsWarField({ 9, 16 }) && !IsWarField({ 8, 14 }) && !IsWarField({ 10, 16 }),
            "the Kefra castle and the war field keep their cells");
    }
    {
        const auto names = [](int skeleton, const char* prefix, int part, skin_part::Look look, const char* mesh, const char* texture) {
            auto chosen = skin_part::Choose(skeleton, prefix, part, look);
            skin_part::ReplaceTexture(chosen.texture);
            return !std::strcmp(chosen.mesh, mesh) && !std::strcmp(chosen.texture, texture);
        };
        check(names(0, "mesh\\ch01", 2, { 4, 1, 0 }, "mesh\\ch010305.msh", "mesh\\ch010306.wyt") &&
            names(0, "mesh\\ch01", 2, { 4, 1, 1 }, "mesh\\ch010325.msh", "mesh\\ch010326.wyt") &&
            names(53, "mesh\\zz01", 3, { 4, 1, 0 }, "mesh\\zz010401.msh", "mesh\\zz010401.wyt"),
            "a part name has the part, the mesh and the texture numbers");
        check(names(9, "mesh\\mi01", 3, { 2, 1, 0 }, "mesh\\mi010403.msh", "mesh\\mi010104.wyt") &&
            names(9, "mesh\\bd01", 0, { 2, 1, 0 }, "mesh\\bd010103.msh", "mesh\\bd010104.wyt") &&
            names(9, "mesh\\bd01", 1, { 2, 1, 0 }, "mesh\\bd010203.msh", "mesh\\bd010104.wyt"),
            "one-texture skeletons use the texture of the first part");
        check(names(85, "mesh\\mt01", 0, { 0, 169, 0 }, "mesh\\mt010131.msh", "mesh\\mt0101170.wyt") &&
            names(85, "mesh\\mt01", 0, { 0, 23, 0 }, "mesh\\mt010124.msh", "mesh\\mt010124.wyt") &&
            names(85, "mesh\\mt01", 0, { 0, 200, 0 }, "mesh\\mt010101.msh", "mesh\\mt0101201.wyt"),
            "mantles without a mesh of their own share the reviewed meshes");
        check(names(1, "mesh\\ch02", 3, { 12, 0, 0 }, "mesh\\ch020413.msh", "mesh\\ch010430.wyt") &&
            names(0, "mesh\\ch01", 1, { 17, 1, 0 }, "mesh\\ch010218.msh", "mesh\\ch010214.wyt") &&
            names(1, "mesh\\ch02", 2, { 14, 0, 0 }, "mesh\\ch020315.msh", "mesh\\ch020314.wyt"),
            "missing body textures use the reviewed replacements");
        int step = 6;
        skin_part::Names spider;
        skin_part::BaseCostume(3, step, spider);
        skin_part::Names shared = skin_part::Choose(0, "mesh\\ch01", 1, { 4, 1, 0 });
        skin_part::BaseCostume(4, step, shared);
        check(step == 1 && !std::strcmp(spider.mesh, "mesh\\ch020690.msh") && !std::strcmp(spider.texture, "mesh\\SpiderCos.wyt") &&
            !std::strcmp(shared.mesh, "mesh\\ch010237.msh") && !std::strcmp(shared.texture, "mesh\\ch010137.wyt") &&
            skin_part::FixedTexture("mesh\\LK010301.wyt") == 1843 && skin_part::FixedTexture("mesh\\ch010101.wyt") == 0,
            "base costumes count the parts and share the reviewed texture");
    }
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

    struct SkillTimer {
        const char* file;
        const char* owner;
        const char* clock;
        const char* interval = nullptr;
    };
    for (const auto& skill : std::initializer_list<SkillTimer>{
             {"Bash", "Bash", "ClampedAge", "m_lastEmission,250"},
             {"Cure", "Cure", "LifetimeExceeded"},
             {"DoubleSwing", "DoubleSwing", "ClampedAge", "m_lastEmission,100"},
             {"Explosion2", "Explosion2", "ClampedAge", "m_lastEmission,m_dwTerm"},
             {"Fire", "Fire", "ClampedAge", "m_lastEmission,dwTime"},
             {"Flash", "Flash", "LifetimeExceeded"},
             {"Haste", "Haste", "LifetimeExceeded"},
             {"Heal", "Heal", "LifetimeExceeded"},
             {"HeavenDust", "HeavensDust", "LifetimeExceeded"},
             {"IceSpear", "IceSpear", "ClampedAge"},
             {"Judgement", "Judgement", "LifetimeExceeded"},
             {"MagicArrow", "MagicArrow", "ClampedAge", "m_lastTrailTime,30"},
             {"Poison", "Poison", "LifetimeExceeded"},
             {"SlowSlash", "SlowSlash", "ClampedAge", "m_lastEmission,500"},
             {"SpeedUp", "SpeedUp", "LifetimeExceeded"},
             {"ThunderBolt", "ThunderBolt", "LifetimeExceeded"},
             {"TownPortal", "TownPortal", "ClampedAge", "m_lastEmission,100"}}) {
        const auto file = std::string("internal/render/effects/skills/TMSkill") + skill.file + ".cpp";
        const auto method = std::string("int TMSkill") + skill.owner + "::FrameMove(unsigned int dwServerTime)";
        const auto update = Squeeze(source_contract::Method(ReadSource(file.c_str()), method));
        const auto clock = std::string("effect_timing::") + skill.clock + "(dwServerTime,m_dwStartTime";
        check(update.find(clock) != std::string::npos &&
            (!skill.interval || update.find(std::string("effect_timing::EmissionDue(dwServerTime,m_dwStartTime,") +
                skill.interval + ")") != std::string::npos), skill.owner);
    }

    const auto doubleSwingSource = ReadSource("internal/render/effects/skills/TMSkillDoubleSwing.cpp");
    const auto swingRender = source_contract::Method(doubleSwingSource, "int TMSkillDoubleSwing::Render()");
    check(!swingRender.empty() && swingRender.find("m_pLightMap->Render") == std::string::npos &&
        doubleSwingSource.find("m_pEffectContainer->AddChild(m_pLightMap)") != std::string::npos &&
        doubleSwingSource.find("DeleteObject(m_pLightMap)") != std::string::npos,
        "B16#02 the scene owns the Double Swing ground light draw and retires it with the effect");
    check(swingRender.find("WydToRadian(90), scaleH, scaleV)") != std::string::npos &&
        swingRender.find("pMesh->m_fScaleH =") == std::string::npos &&
        swingRender.find("pMesh->m_fScaleV =") == std::string::npos,
        "B16#09 Double Swing passes its scale without modifying the cached mesh");
    const auto shieldSource = ReadSource("internal/render/effects/skills/TMSkillMagicShield.cpp");
    const auto shieldFrame = Squeeze(source_contract::Method(shieldSource,
        "int TMSkillMagicShield::FrameMove(unsigned int dwServerTime)"));
    const auto shieldCull = Squeeze(source_contract::Method(shieldSource, "int TMSkillMagicShield::IsVisible()"));
    check(source_contract::Before(shieldFrame, "if(m_fProgress>1.0f)", "UpdateVisibility()") &&
        source_contract::Before(shieldFrame, "m_vecPosition.y=m_vecPosition.y+fDif;", "UpdateVisibility()") &&
        shieldFrame.find("IsVisible()") == std::string::npos &&
        shieldCull.find("for(constintmeshIndex:{501,502})") != std::string::npos,
        "B16#10 shield expiry and final position precede the single visibility test");
    const auto magicArrowFrame = source_contract::Method(ReadSource("internal/render/effects/skills/TMSkillMagicArrow.cpp"),
        "int TMSkillMagicArrow::FrameMove(unsigned int dwServerTime)");
    const std::string meshUpdate = "m_pEffectMesh->FrameMove(dwServerTime)";
    check(source_contract::Before(magicArrowFrame, "m_vecPosition.x = m_vecPosition.x + fSin;", meshUpdate) &&
        source_contract::Before(magicArrowFrame, meshUpdate, "effect_timing::EmissionDue") &&
        magicArrowFrame.find(meshUpdate) == magicArrowFrame.rfind(meshUpdate),
        "B16#13 Magic Arrow updates the mesh once with its final pose before trail emission");
    const auto freezeFrame = source_contract::Method(ReadSource("internal/render/effects/skills/TMSkillFreezeBlade.cpp"),
        "int TMSkillFreezeBlade::FrameMove(unsigned int dwServerTime)");
    const auto textureLookup = source_contract::Method(freezeFrame, "else if (m_nModelTexture < 0)");
    check(textureLookup.find("m_nModelTexture = g_pTextureManager->GetModelTextureIndex(textureName);") != std::string::npos,
        "B16#14 Freeze Blade resolves the stone texture until it has a valid index");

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

    const auto humanEffects = ReadSource("internal/game/entities/TMHumanEffects.cpp");
    const auto hunter = Squeeze(source_contract::Method(humanEffects, "void TMHuman::FrameMoveEffect_AvatarHunter()"));
    check(hunter.find("height=m_fHeight-3.0f-static_cast<float>(i)*1.5f;") != std::string::npos &&
        hunter.find("newTMEffectMeshRotate({m_vecPosition.x,height,m_vecPosition.y},2,this,1,0)") != std::string::npos &&
        hunter.find("pSoul->m_vecPosition.x=m_vecSkinPos.x;") != std::string::npos &&
        hunter.find("pSoul->m_vecPosition.z=m_vecSkinPos.z;") != std::string::npos &&
        hunter.find("pSoul->m_vecPosition.y=") == std::string::npos && hunter.find("pSoul->m_vecPosition=") == std::string::npos,
        "B09#21 the two hunter effects retain their initial heights while mounted");
    const auto heal = Squeeze(source_contract::Method(humanEffects,
        "else if (m_stEffectEvent.sEffectIndex == 27 || m_stEffectEvent.sEffectIndex == 29)"));
    check(heal.find("newTMSkillHeal(vecDest,0,nullptr)") != std::string::npos &&
        heal.find("m_pEffectContainer->AddChild(pHeal)") != std::string::npos,
        "B09#21 heal events 27 and 29 still create the same effect");

    const auto effectMeshSource = ReadSource("internal/render/effects/core/TMEffectMesh.cpp");
    const auto effectMesh = Squeeze(source_contract::Method(effectMeshSource,
        "int TMEffectMesh::Render()"));
    const auto effectMeshFrame = Squeeze(source_contract::Method(effectMeshSource,
        "int TMEffectMesh::FrameMove(unsigned int dwServerTime)"));
    const auto effectMeshSector = Squeeze(source_contract::Method(effectMeshSource,
        "bool TMEffectMesh::IsInVisibleSector() const"));
    check(effectMeshSector.find("InCameraSector(kAllSectors)") != std::string::npos &&
        effectMeshSector.find("m_nMeshIndex==506&&g_pCurrentScene&&g_pCurrentScene->m_eSceneType==ESCENE_TYPE::ESCENE_SELCHAR") != std::string::npos &&
        effectMeshFrame.find("if(!IsInVisibleSector())return0;") != std::string::npos &&
        effectMesh.find("if(!IsInVisibleSector())return0;") != std::string::npos,
        "B15#07 mesh effects use the same sector keys for update and render");
    check(source_contract::Before(effectMeshFrame, "m_ageClock.Advance(dwServerTime)", "if(m_dwLifeTime&&age>m_dwLifeTime)") &&
        source_contract::Before(effectMeshFrame, "g_pObjectManager->DeleteObject(this);return0;", "if(!IsInVisibleSector())"),
        "B15#07 finite mesh effects expire before sector filtering");
    check(effectMesh.find("m_fAngle,m_fAngle2,m_fAngle3,scaleH,scaleV)") != std::string::npos &&
        effectMesh.find("pMesh->m_fScale") == std::string::npos,
        "B15#07 mesh effects pass instance scale without changing the cached mesh");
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
    const auto frameSource = ReadSource("internal/core/CFrame.cpp");
    const auto frameInit = Squeeze(source_contract::Method(frameSource, "CFrame::CFrame(DWORD id)"));
    const auto frameRender = Squeeze(source_contract::Method(frameSource,
        "int CFrame::Render(bool modulateTextureAlpha, const textured_draw11::SkinPassState* skinPass)"));
    check(frameInit.find("m_dwParentID=0;") != std::string::npos &&
        source_contract::Before(frameRender, "boneAniIndex=m_pParentSkin?m_pParentSkin->m_nBoneAniIndex:-1;",
            "hasHandBones=boneAniIndex>=0&&boneAniIndex<19;") &&
        frameRender.find("hasHandBones&&m_dwID==g_dwHandIndex[boneAniIndex][0]") != std::string::npos &&
        frameRender.find("hasHandBones&&m_dwID==g_dwHandIndex[boneAniIndex][1]") != std::string::npos,
        "B06#08 frame ancestry terminates and hand lookups require a valid parent rig");
    check(source_contract::Before(frameRender, "if(m_pParentSkin->m_pRoot&&m_pParentSkin->m_pSwingEffect[0])",
            "m_pSwingEffect[0]->m_matEffectMat=matrix;") &&
        source_contract::Before(frameRender, "if(m_pParentSkin->m_pRoot&&m_pParentSkin->m_pSwingEffect[1])",
            "m_pSwingEffect[1]->m_matEffectMat=mat;"),
        "B06#08 both trails require a root and use the attachment transform once");
    const auto firstRibbon = drawSwing.find("if(!m_bHide&&m_bDraw)");
    check(source_contract::InOrder(updateSwing.find("m_bDraw=0;"), updateSwing.find("if(m_bHide)")) &&
        source_contract::InOrder(updateSwing.find("m_attackStart.reset();"), updateSwing.find("if(m_bHide)")) &&
        source_contract::InOrder(firstRibbon, drawSwing.find("renderer->Draw")),
        "CS-088 DX11 suppresses hidden ribbons and update clears attack state first");
    check(source_contract::Before(drawSwing, "WydMatrixMultiply(&matEffect,&matEffect,&matScale);",
            "renderer->DrawEffectMesh(*pMesh,matEffect,") &&
        drawSwing.find("static_cast<float>((now*5u)%6280u)/fTime[2]") != std::string::npos &&
        drawSwing.find("i==2?std::optional<int>{201}:std::nullopt") != std::string::npos,
        "B15#01 force meshes use the native spin and override only the third texture");
    const auto swingHeader = Squeeze(ReadSource("internal/render/effects/core/TMEffectSWSwing.h"));
    check(swingHeader.find("std::optional<unsignedint>m_attackStart;") != std::string::npos &&
        swingHeader.find("StartAttack(unsignedintnow){m_attackStart=now;}") != std::string::npos &&
        updateSwing.find("effect_timing::ClampedAge(dwServerTime,*m_attackStart)") != std::string::npos &&
        source_contract::Before(updateSwing, "if(attackAge>1500)", "m_attackStart.reset();") &&
        updateSwing.find("static_cast<float>(attackAge)") != std::string::npos &&
        drawSwing.find("effect_timing::ClampedAge(now,*m_attackStart)") != std::string::npos,
        "B15#06 ribbon age controls expiry and both draw phases, including an attack at tick zero");
    const auto flatBillboard = Squeeze(source_contract::Method(
        ReadSource("internal/render/effects/core/TMEffectBillBoard2.cpp"),
        "int TMEffectBillBoard2::FrameMove(unsigned int dwServerTime)"));
    check(source_contract::Before(flatBillboard,
        "m_fRadius=0.5f*(fabsf(vecScale.x)+fabsf(vecScale.z));", "if(UpdateVisibility())"),
        "B15#15 billboard visibility uses the current frame radius");
    const auto mesh = ReadSource("internal/render/mesh/CMesh.cpp");
    const auto skinSource = ReadSource("internal/render/mesh/TMSkinMesh.cpp");
    const auto skin = source_contract::Method(skinSource, "TMSkinMesh::~TMSkinMesh()");
    const auto retireSwing = source_contract::Method(skinSource, "void TMSkinMesh::RetireSwingEffect(int hand)");
    check(source_contract::Before(mesh, "m_pParentSkin->RetireSwingEffect(i);", "m_pParentSkin->m_pSwingEffect[i] = eff;") &&
        skin.find("RetireSwingEffect(hand);") != std::string::npos &&
        source_contract::Before(retireSwing, "swing->m_pParentSkin = nullptr;", "swing->RemoveEnchant();") &&
        source_contract::Before(retireSwing, "swing->RemoveEnchant();", "g_pObjectManager->DeleteObject(swing);"),
        "CS-087 and B13#02 replacement and teardown detach the trail and retire its glow");
    const auto judgement = source_contract::Method(ReadSource("internal/render/effects/skills/TMSkillJudgement.cpp"),
        "TMSkillJudgement::TMSkillJudgement(TMVector3 vecPosition, int nType, float fSetScale)");
    check(source_contract::Before(judgement,
        "pMeshEffect->m_dwLifeTime = m_nType == 1 ? m_dwLifeTime : dwTime1;",
        "pMeshEffect->m_dwCycleTime = 3000;"),
        "B16#01 the selection mesh uses the controller lifetime and retains its animation cycle");
    const auto fire = Squeeze(source_contract::Method(ReadSource("internal/render/effects/skills/TMSkillFire.cpp"),
        "int TMSkillFire::FrameMove(unsigned int dwServerTime)"));
    check(source_contract::Before(fire, "effect_timing::ClampedAge(dwServerTime,m_dwStartTime)", "if(age>m_dwLifeTime)") &&
        source_contract::Before(fire, "g_pObjectManager->DeleteObject(this);return1;", "if(UpdateVisibility())") &&
        source_contract::Before(fire, "if(age>m_dwLifeTime/2){m_pOwner=nullptr;m_pLightMap=nullptr;}", "if(UpdateVisibility())"),
        "B16#04 fire retires and detaches its follow aliases before visibility gates");
    check(fire.find("newTMEffectBillBoard(33,1000u,0.69999999f,0.69999999f,0.69999999f,0.001f,9,111)") != std::string::npos,
        "BUG-133 the Fire flame has the native life and frame time");
    const auto thunder = Squeeze(ReadSource("internal/render/effects/skills/TMSkillThunderBolt.cpp"));
    check(source_contract::Before(thunder, "newTMEffectBillBoard(45,m_dwLifeTime,1.2f,8.0f,1.2f,0.0f,6,80)",
        "newTMEffectBillBoard(45,m_dwLifeTime,0.55f,8.0f,0.55f,0.0f,6,80)"),
        "BUG-133 Thunderbolt has one wide and one thin bolt of the native height");
    check(thunder.find("pThunder->SetColor(dwCol[nRow][crystal?0:1]);") != std::string::npos &&
        thunder.find("if(crystal)pThunder2->SetColor(dwCol[nRow][1]);") != std::string::npos,
        "BUG-134 only the crystal colours the thin Thunderbolt bolt");
    const auto holyTouch = Squeeze(ReadSource("internal/render/effects/skills/TMSkillHolyTouch.cpp"));
    check(holyTouch.find("newTMEffectBillBoard2(55,2000u,0.0099999998f,0.0099999998f,0.0099999998f,0.003f,0)") != std::string::npos,
        "BUG-133 the Holy Touch ring grows flat on the ground");
    const auto meteorFrame = Squeeze(source_contract::Method(ReadSource("internal/render/effects/skills/TMSkillMeteorStorm.cpp"),
        "int TMSkillMeteorStorm::FrameMove(unsigned int dwServerTime)"));
    check(source_contract::Before(meteorFrame,
        "if(m_nLevel==9||m_nLevel==10){if(!m_cDeleted)SpawnImpact();g_pObjectManager->DeleteObject(this);return1;}",
        "m_emissionClock.Steps(dwServerTime)"),
        "B16#03 instant meteors retire after impact without entering the projectile trail");
    const auto shade = Squeeze(source_contract::Method(ReadSource("internal/render/effects/core/TMShade.cpp"),
        "int TMShade::FrameMove(unsigned int dwServerTime)"));
    check(source_contract::Before(shade, "effect_timing::ClampedAge(dwServerTime,*m_dwCreateTime)", "if(age>m_dwLifeTime)") &&
        source_contract::Before(shade, "g_pObjectManager->DeleteObject(this);return1;", "constfloatfProgress=") &&
        shade.find("constfloatfProgress=static_cast<float>(age)/static_cast<float>(m_dwLifeTime);") != std::string::npos,
        "B16#04 shade expiry and fade use the same clamped age and stop work after retirement");
    check(source_contract::Before(shade, "if(g_pTimerManager)dwServerTime=g_pTimerManager->GetServerTime();",
        "if(!m_dwCreateTime)m_dwCreateTime=dwServerTime;") &&
        source_contract::Before(shade, "m_dwCreateTime=dwServerTime;", "effect_timing::ClampedAge("),
        "B15#17 timed shades start on their first frame when the constructor has no clock");
    const auto beamSource = ReadSource("internal/render/effects/core/TMEffectBillBoard3.cpp");
    const auto beam = Squeeze(source_contract::Method(beamSource, "int TMEffectBillBoard3::FrameMove(unsigned int dwServerTime)"));
    const auto beamShort = source_contract::Method(beamSource, "void TMEffectBillBoard3::SetShort(unsigned int dwTime)");
    check(source_contract::Before(beam, "effect_timing::ClampedAge(dwServerTime,m_dwCreateTime)", "if(m_dwLifeTime&&age>m_dwLifeTime)") &&
        source_contract::Before(beam, "g_pObjectManager->DeleteObject(this);return1;", "m_vecPosition=m_vertex1[0].position;"),
        "B10#03 a beam expires by elapsed time and stops updating its geometry after retirement");
    check(ReadSource("internal/render/effects/core/TMEffectBillBoard3.h").find("std::optional<unsigned int> m_shortTime;") != std::string::npos &&
        beamShort.find("m_shortTime = dwTime;") != std::string::npos &&
        beam.find("if(m_shortTime)") != std::string::npos &&
        beam.find("ShortWindowProgress(dwServerTime,*m_shortTime,") != std::string::npos,
        "B10#03 the beam retains a shortening tick of zero");
    const auto skinHeader = Squeeze(ReadSource("internal/render/mesh/TMSkinMesh.h"));
    const auto skinConstructor = source_contract::Method(skinSource,
        "TMSkinMesh::TMSkinMesh(LOOK_INFO* pLook, SANC_INFO* pSanc, int nBoneAniIndex, int bExpand, SANC_INFO* pColor, short nMeshType, short nCos, int mount)");
    const auto skinRestore = source_contract::Method(skinSource, "HRESULT TMSkinMesh::RestoreDeviceObjects()");
    const auto skinRender = Squeeze(source_contract::Method(skinSource,
        "int TMSkinMesh::Render(float fLen, float fScale, float fLen2, bool modulateTextureAlpha,\n"
        "\tconst textured_draw11::SkinPassState* skinPass)"));
    check(skinHeader.find("effect_timing::AgeClockm_emissivePulseClock;") != std::string::npos &&
        source_contract::Before(skinRender, "m_emissivePulseClock.Advance(g_pTimerManager->GetServerTime())",
            "sinf(WydToRadian(180)*phase)") &&
        source_contract::Before(skinRender, "materials.Emissive.b=emissive;", "m_pRoot->Render(modulateTextureAlpha,skinPass)"),
        "B13#03 the emissive pulse uses elapsed draw time and reaches the skin material");
    check(source_contract::Lacks(skinRender, "m_nBoneAniIndex==48") &&
        source_contract::Before(skinRender, "WydMatrixScaling(&matScale,m_vScale.x,m_vScale.y,m_vScale.z)",
            "m_pRoot->UpdateFrames(&mCur)"),
        "B13#04 the root publishes the caller scale without a discarded skeleton 48 transform");
    check(skinHeader.find("m_pframeToAnimate[MAX_FRAME_TO_ANIMATE]{};") != std::string::npos,
        "B13#01 all animation frame aliases start null");
    check(skinConstructor.find("WydMatrixIdentity(&m_OutMatrix);") != std::string::npos &&
        source_contract::Before(skinRestore, "WydMatrixIdentity(&m_OutMatrix);", "return E_INVALIDARG;"),
        "B13#01 attachment transforms start at identity even after a failed restore");
    check(swing.find("m_dwOldTime") == std::string::npos, "no shared emitter timestamp remains");
    const auto billboards = ReadSource("internal/render/effects/core/TMEffectBillBoard.cpp");
    const auto billboardFrame = source_contract::Method(billboards, "int TMEffectBillBoard::FrameMove(unsigned int dwServerTime)");
    const auto billboardUpdate = Squeeze(billboardFrame);
    const char* scaleUpdate = "vecScale.x=(fElapsed*m_fScaleVelX)+m_vecScale.x;";
    check(source_contract::Before(billboardUpdate, "m_ageClock.Advance(dwServerTime)", "if(m_dwLifeTime&&age>=m_dwLifeTime)") &&
        billboardUpdate.find("m_nCycleIndex=timespent%dwMod/m_nCycleTime;") != std::string::npos &&
        billboardUpdate.find("m_fProgress=(float)timespent/(float)m_dwLifeTime;") != std::string::npos &&
        billboardUpdate.find("constautofElapsed=static_cast<float>(timespent);") != std::string::npos &&
        source_contract::InOrder(billboardUpdate.find(scaleUpdate), billboardUpdate.rfind(scaleUpdate)),
        "B15#06 an ordinary billboard shares age across its expiry, cycle, fade and both scale paths");
    check(source_contract::Before(billboardUpdate, "case3:{floatfSin=", "case4:{floatfSin=") &&
        billboardUpdate.find("m_vecPosition.x=(fSin*m_fParticleH)+m_vecStartPos.x;m_vecPosition.z=(m_fProgress*m_fParticleH)+m_vecStartPos.z;") != std::string::npos &&
        billboardUpdate.find("m_vecPosition.x=(m_fProgress*m_fParticleH)+m_vecStartPos.x;m_vecPosition.z=(fSin*m_fParticleH)+m_vecStartPos.z;") != std::string::npos,
        "BUG-131 billboard types 4 and 5 drift on one axis and wave on the other");
    const auto billboardVisible = source_contract::Method(billboards, "int TMEffectBillBoard::IsVisible()");
    check(billboardVisible.find("m_matEffect._41, m_matEffect._42, m_matEffect._43") != std::string::npos &&
        billboardVisible.find("m_vecPosition.DistanceFrom") == std::string::npos,
        "the moon and the stars are tested where they are drawn, not at their camera offset");
    const auto billboardSpin = source_contract::Method(billboardFrame, "if (m_nParticleType == 14)");
    check(billboardSpin.find("WydMatrixRotationAxis(") != std::string::npos &&
        billboardUpdate.find("WydMatrixRotationAxis(") == billboardUpdate.rfind("WydMatrixRotationAxis("),
        "B15#17 type 14 owns the spin and the type 15 orbit uses the base yaw");
    const auto dustFrame = source_contract::Method(ReadSource("internal/render/effects/core/TMEffectDust.cpp"),
        "int TMEffectDust::FrameMove(unsigned int dwServerTime)");
    const auto dustSplash = source_contract::Method(dustFrame, "if (nEffectIndex == 151)");
    const char* dustHeight = "const float fHeight = heightMask == 127 ? 0.0f : static_cast<float>(heightMask) + 0.25f;";
    check(source_contract::Before(dustSplash, "const int heightMask = g_pCurrentScene->GroundGetMask(vec);", dustHeight) &&
        source_contract::Before(dustSplash, dustHeight, "pEffect->m_vecPosition.y = (fHeight * 0.1f) + 0.25f;"),
        "B15#04 the dust splash tests mask 127 before adjusting the height");
    for (const auto& timer : {
             std::pair{"TMEffectCharge", "ClampedAge(dwServerTime,m_dwStartTime)"},
             std::pair{"TMEffectDust", "ClampedAge(dwServerTime,m_dwStartTime)"},
             std::pair{"TMEffectFireWork", "ClampedAge(dwServerTime,m_dwStartTime)"},
             std::pair{"TMEffectLevelUp", "LifetimeExceeded(dwServerTime,m_dwStartTime,m_dwLifeTime)"},
             std::pair{"TMEffectParticle", "LifetimeExceeded(dwServerTime,m_dwStartTime,m_dwLifeTime)"},
             std::pair{"TMEffectSpark", "LifetimeExceeded(dwServerTime,m_dwCreateTime,m_dwLifeTime)"},
             std::pair{"TMEffectSpark2", "LifetimeExceeded(dwServerTime,m_dwCreateTime,m_dwLifeTime)"},
             std::pair{"TMEffectMesh", "m_ageClock.Advance(dwServerTime)"},
             std::pair{"TMEffectStart", "m_ageClock.Advance(dwServerTime)"}}) {
        const std::string name = timer.first;
        const std::string file = name == "TMEffectFireWork" ? "TMEffectFirework" : name;
        const auto path = "internal/render/effects/core/" + file + ".cpp";
        const auto signature = "int " + name + "::FrameMove(unsigned int dwServerTime)";
        const auto frame = Squeeze(source_contract::Method(ReadSource(path.c_str()), signature));
        check(frame.find(timer.second) != std::string::npos, timer.first);
    }
    const auto billboardVisibility = Squeeze(source_contract::Method(billboards, "int TMEffectBillBoard::IsVisible()"));
    const auto billboardDraw = Squeeze(source_contract::Method(billboards, "int TMEffectBillBoard::Render()"));
    check(billboardVisibility.find("InFieldView({world._41,world._42,world._43},radius)") != std::string::npos &&
        source_contract::InOrder(billboardDraw.find("if(!InCameraSector()){return0;}"), billboardDraw.find("->DrawEffectQuad(")) &&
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
