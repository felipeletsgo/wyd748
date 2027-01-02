#include "../internal/application/LegacyMountLook.h"
#include "../internal/application/WeaponStance.h"
#include "../internal/application/RangedWeaponSkill.h"
#include "../internal/game/entities/EntitySafetyPolicy.h"
#include "../internal/game/entities/HumanMovementPolicy.h"
#include "../internal/application/ActorLifetime.h"
#include "../internal/application/ClientSendCadence.h"
#include "../internal/application/SkillRequestPolicy.h"
#include "SourceMethod.h"
#include "TestFixturePath.h"

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <limits>
#include <new>
#include <regex>
#include <string>
#include <vector>
#include <windows.h>

// Lane ENTA: TMHuman core, appearance, combat, TMObject, TMCamera and the
// entity helpers. Behavior tests exercise EntitySafetyPolicy.h; source
// contracts pin that production code calls those decisions.
namespace
{
// Searches upward from the test executable, as the other contract tests do,
// so the result does not depend on the working directory.
std::string ReadSource(const char* relativePath)
{
    return test_fixture::ReadClientSource(relativePath);
}

// True when the declaration "<anything> name<init>;" carries an initializer.
bool MemberHasInitializer(const std::string& header, const std::string& name)
{
    const std::regex declaration("[\\w:\\*\\s]+\\b" + name + "(\\[\\d+\\])?\\s*(=[^;]+|\\{\\})\\s*;");
    return std::regex_search(header, declaration);
}

int CountOf(const std::string& text, const std::string& needle)
{
    int count = 0;
    for (auto at = text.find(needle); at != std::string::npos; at = text.find(needle, at + needle.size()))
        ++count;
    return count;
}
}

int RunEntitySafetyTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    // A03-03: retirement clears borrowed targets before their storage is reused.
    {
        struct Node { Node* m_pDown = nullptr; Node* m_pNextLink = nullptr; };
        struct Actor : Node {
            struct Event {
                Actor* pTarget = nullptr;
                unsigned int dwTime = 1500;
                float destination = 12.5f;
            } m_stEffectEvent;
        };
        Node humans;
        Actor attacker, observer, unrelated;
        alignas(Actor) unsigned char storage[sizeof(Actor)];
        Actor* target = new (storage) Actor;
        humans.m_pDown = &attacker;
        attacker.m_pNextLink = &observer;
        observer.m_pNextLink = &unrelated;
        attacker.m_stEffectEvent.pTarget = target;
        observer.m_stEffectEvent.pTarget = target;
        unrelated.m_stEffectEvent.pTarget = &attacker;
        actor_lifetime::ClearPendingEffectTargets(target, &humans);
        target->~Actor();
        Actor* replacement = new (storage) Actor;
        check(attacker.m_stEffectEvent.pTarget == nullptr &&
            observer.m_stEffectEvent.pTarget == nullptr &&
            unrelated.m_stEffectEvent.pTarget == &attacker,
            "A03-03 retirement clears all matching targets and preserves unrelated targets");
        check(attacker.m_stEffectEvent.dwTime == 1500 &&
            attacker.m_stEffectEvent.destination == 12.5f &&
            replacement == reinterpret_cast<Actor*>(storage),
            "A03-03 address reuse cannot retarget an event; ground position and due time survive");
        actor_lifetime::ClearPendingEffectTargets(replacement, static_cast<Node*>(nullptr));
        actor_lifetime::ClearPendingEffectTargets(static_cast<Actor*>(nullptr), &humans);
        replacement->~Actor();

        const auto manager = ReadSource("internal/core/ObjectManager.cpp");
        const auto retire = source_contract::Method(manager,
            "void ObjectManager::DisconnectEffectFromMob(TMHuman* pMob)");
        const auto remove = source_contract::Method(manager,
            "void ObjectManager::DeleteObject(TreeNode* pNode)");
        check(retire.find("actor_lifetime::ClearPendingEffectTargets(pMob,") != std::string::npos &&
            source_contract::InOrder(remove.find("actor_lifetime::ClearPendingEffectTargets("),
                remove.find("pNode->m_cDeleted = 1")),
            "A03-03 delayed and immediate retirement both clear pending targets before deletion");
    }

    // ---- A13-06: wrap-safe timers -------------------------------------------
    {
        using human_timer::Elapsed;
        // Ordinary interval: exclusive bound, as the legacy "now > start + n".
        check(!Elapsed(11000u, 1000u, 10000u) && Elapsed(11001u, 1000u, 10000u),
            "timer keeps the exclusive legacy bound without a wrap");
        // A13-06 trigger: the deadline sum stays below 2^32, then the tick wraps.
        const unsigned int start = 0xFFFFFFFFu - 4999u;
        const unsigned int legacyDeadline = start + 1000u;
        const unsigned int afterWrap = 100u;
        check(!(afterWrap > legacyDeadline), "legacy deadline stays false after the wrap (trigger reproduced)");
        check(Elapsed(afterWrap, start, 1000u), "elapsed time crosses the 32-bit wrap");
        // Pre-wrap window where the legacy sum overflowed and fired early.
        const unsigned int nearWrap = 0xFFFFFFFFu - 99u;
        check(!Elapsed(nearWrap + 50u, nearWrap, 10000u) && !Elapsed(9898u, nearWrap, 10000u) &&
            Elapsed(9901u, nearWrap, 10000u), "start near the wrap waits the full interval");
        // Backward resynchronization and "never set" stamps.
        check(!Elapsed(4950u, 5000u, 0u) && !Elapsed(5000u - human_timer::kBackwardTolerance, 5000u, 0u),
            "a stamp slightly ahead of now has not elapsed");
        check(Elapsed(3000000000u, 0u, 1000u) && Elapsed(0x80000001u, 0u, 2000u),
            "a zero stamp elapses at every tick, also above 2^31");
        // Sweep: for every true elapsed delta inside the valid range the
        // answer is delta > interval, for starts on both sides of the wrap.
        bool sweep = true;
        for (const unsigned int base : {0u, 1u, 0x7FFFFFFFu, 0x80000000u, 0xFFFFF000u, 0xFFFFFFFFu})
            for (const unsigned int interval : {0u, 100u, 999u, 10000u, 600000u})
                for (const unsigned int delta : {0u, 1u, 99u, 100u, 101u, 999u, 1000u, 9999u, 10000u, 10001u,
                         599999u, 600000u, 600001u, 0x7FFFFFFFu, 0xFFFFFFFFu - human_timer::kBackwardTolerance})
                    sweep = sweep && Elapsed(base + delta, base, interval) == (delta > interval);
        check(sweep, "elapsed comparison matches the true delta across the wrap");
    }

    // ---- A13-07: unit time never zero ---------------------------------------
    {
        using human_motion::UnitTime;
        check(UnitTime(0.0f) == 1000u && UnitTime(-3.0f) == 1000u &&
            UnitTime(std::numeric_limits<float>::quiet_NaN()) == 1000u, "no speed uses the legacy 1000 ms cell");
        check(UnitTime(1.0f) == 1000u && UnitTime(2.0f) == 500u && UnitTime(6.0f) == 166u && UnitTime(7.0f) == 142u,
            "native speeds 1..7 keep the legacy cell time");
        check(UnitTime(1001.0f) == 1u && UnitTime(1.0e9f) == 1u &&
            UnitTime(std::numeric_limits<float>::infinity()) == 1u, "out-of-range speeds no longer yield zero");
        bool positive = true;
        for (int speed = 1; speed <= 5000; ++speed)
            positive = positive && UnitTime(static_cast<float>(speed)) >= 1u;
        check(positive, "unit time is positive for every speed");
        using human_motion::TravelInterval;
        check(TravelInterval(0.0f, 600.0f) == 600u && TravelInterval(-1.0f, 850.0f) == 850u &&
            TravelInterval(7.0f, 600.0f) == 85u, "travel effects preserve their distance formula and safe missing-speed default");
        check(TravelInterval(0.00000001f, 1000.0f) == (std::numeric_limits<unsigned int>::max)() &&
            TravelInterval(7.0f, 0.0f) == 1u, "travel intervals bound both unsigned conversions");
        using human_animation::MovementQuarterMs;
        check(MovementQuarterMs(20.0f, 7.0f, 0.90f, 3.0f) == 1u &&
            MovementQuarterMs(20.0f, 8.0f, 0.90f, 3.0f) == 1u &&
            MovementQuarterMs(27.0f, 3.0f, 0.01f) == 1u, "zero and negative motion intervals stay positive");
        check(MovementQuarterMs(36.0f, 3.0f, 1.5f, 3.0f) == 19u &&
            MovementQuarterMs(32.0f, 7.0f, 0.90f, 3.0f) == 4u &&
            MovementQuarterMs(27.0f, 7.0f, 0.90f) == 9u, "walking, flying and running preserve integer-before-scale cadence");
        check(MovementQuarterMs(27.0f, -1.0f) == 13u &&
            MovementQuarterMs(27.0f, std::numeric_limits<float>::quiet_NaN()) == 13u &&
            MovementQuarterMs(27.0f, 7.0f, std::numeric_limits<float>::quiet_NaN()) == 1u,
            "invalid preview speed and visual scale have bounded fallbacks");
    }

    // ---- A13-02: animation table bounds -------------------------------------
    {
        using namespace human_animation;
        check(!IsMotion(-1) && !IsMotion(-32768) && IsMotion(0) && IsMotion(27) && !IsMotion(28) && !IsMotion(255),
            "motion domain is ECMOTION_STAND01..ECMOTION_PUNEND");
        bool columns = true;
        for (int motion = -32768; motion <= 32767; ++motion)
            if (IsMotion(motion))
                columns = columns && motion + kMotionCount < kTableColumns;
        check(columns, "accepted motions keep the mounted column inside the 56-column tables");
        check(IsSkinType(0) && IsSkinType(59) && !IsSkinType(60) && !IsSkinType(69) && !IsSkinType(-1),
            "skin domain is the 60 MAX_ANI_TYPE rows (class 41 skin 69 rejected)");

        bool extendedBounds = true;
        bool extendedLegacy = true;
        for (int head = -200; head <= 200; ++head)
        {
            for (int skin = -2; skin <= 70; ++skin)
            {
                const int row = ExtendedClass(head, skin);
                extendedBounds = extendedBounds && (row == -1 ||
                    (row >= 0 && row < kExtendedClasses && skin >= 0 && skin < kExtendedSkins));
                // Legacy row selection, kept for skins 0 and 1 only.
                const bool legacyHead = head < 40 && (head % 10 == 1 || head % 10 > 5);
                if (skin == 0 || skin == 1)
                {
                    int legacyRow = head % 10 == 1 ? head / 10 : head % 10 - 6;
                    if (legacyRow > 3)
                        legacyRow = 0;
                    extendedLegacy = extendedLegacy && (legacyHead ? row == legacyRow : row == -1);
                }
            }
        }
        check(extendedBounds, "extended table row and column stay inside g_MobAniTableEx[4][2]");
        check(extendedLegacy, "skins 0 and 1 keep the legacy class-row selection");
        check(ExtendedClass(11, 0) == 1 && ExtendedClass(16, 1) == 0 && ExtendedClass(39, 0) == 3 &&
            ExtendedClass(21, 2) == -1 && ExtendedClass(21, 5) == -1 && ExtendedClass(40, 0) == -1 &&
            ExtendedClass(5, 0) == -1, "heads 1/6..9 select a class row only for skins 0 and 1");

        static short clips[6][60][56]{};
        for (int s = 0; s < 6; ++s)
            for (int w = 0; w < 60; ++w)
                for (int c = 0; c < 56; ++c)
                    clips[s][w][c] = static_cast<short>(s * 1000 + w * 10 + c % 10);
        check(HumanClip(clips, 2, 0, 55) == 2005 && HumanClip(clips, 5, 59, 0) == 5590,
            "valid human clip lookups return the array value");
        check(HumanClip(clips, 0, 0, 56) == -1 && HumanClip(clips, 0, 0, 0xFFFFFFFFu) == -1 &&
            HumanClip(clips, 6, 0, 0) == -1 && HumanClip(clips, -1, 0, 0) == -1 &&
            HumanClip(clips, 0, 60, 0) == -1 && HumanClip(clips, 0, -1, 0) == -1,
            "AniSound4 clip values outside m_sAnimationArray are rejected");
    }

    // ---- A13-03: cape predicate ---------------------------------------------
    {
        bool predicate = true;
        for (int mantua : {-1, 0, 1, 2, 127})
            for (int skin = -1; skin <= 100; ++skin)
            {
                const bool expected = mantua > 0 && (skin == 0 || skin == 1 || skin == 2 || skin == 3 || skin == 8);
                predicate = predicate && human_cape::MayCarryCape(mantua, skin) == expected;
            }
        check(predicate, "a cape needs a cape item and skin 0/1/2/3/8");
        // The legacy restore predicate let skins 1/2/3/8 through without a cape.
        const auto legacyRestore = [](int mantua, int skin) {
            return (mantua > 0 && !skin) || skin == 1 || skin == 8 || skin == 3 || skin == 2;
        };
        check(legacyRestore(0, 1) && !human_cape::MayCarryCape(0, 1) &&
            legacyRestore(0, 8) && !human_cape::MayCarryCape(0, 8),
            "an actor without a cape no longer gets an empty cape on device restore");
        check(human_cape::CostumeKeepsCape(0) && !human_cape::CostumeKeepsCape(100) &&
            !human_cape::CostumeKeepsCape(5) && !human_cape::CostumeKeepsCape(130),
            "only the ordinary cape has an approved skeleton 85 binding");
    }

    // ---- A14-01 / A14-02 / A14-04: equipment indices ------------------------
    {
        using namespace human_equipment;
        check(IsCatalogIndex(0) && IsCatalogIndex(6499) && !IsCatalogIndex(6500) && !IsCatalogIndex(-1) &&
            !IsCatalogIndex(32767) && !IsCatalogIndex(-32768), "catalog domain is 0..MAX_ITEMLIST-1");
        check(CatalogIndex(-1) == 0 && CatalogIndex(6500) == 0 && CatalogIndex(32767) == 0 &&
            CatalogIndex(3500) == 3500 && CatalogIndex(6499) == 6499, "malformed equipment shows an empty slot");

        bool circlets = true;
        for (int item = 0; item <= 0xFFF; ++item)
        {
            const bool mobPath = item >= 3500 && (item <= 3502 || item == 3507);
            const bool packedKeepsHelm = item < 3500 || (item > 3502 && item != 3507);
            circlets = circlets && IsCirclet(item) == mobPath && IsCirclet(item) == !packedKeepsHelm;
        }
        check(circlets, "both equipment projections share the circlet set");
        check(IsCirclet(3500) && IsCirclet(3501) && IsCirclet(3502) && IsCirclet(3507) &&
            !IsCirclet(3503) && !IsCirclet(3506) && !IsCirclet(3508), "Silver/Gold/Mystic/Arcana circlets");
    }

    // ---- A14-03 / A14-09: combat input and skill range ----------------------
    {
        using namespace human_combat;
        const short held = static_cast<short>(0xFF80);
        const short heldToggled = static_cast<short>(0xFF81);
        const short released = 0;
        const short releasedToggled = 1;
        // The legacy tests could not distinguish the states.
        check(((held >> 8) <= 0) && ((released >> 8) <= 0) && !((held >> 8) > 0),
            "signed SHORT shift is constant (trigger reproduced)");
        check(IsKeyDown(held) && IsKeyDown(heldToggled) && IsKeyDown(static_cast<short>(0x8000)) &&
            !IsKeyDown(released) && !IsKeyDown(releasedToggled) && !IsKeyDown(0x7FFF),
            "Shift held is the GetKeyState sign bit");

        check(!UsesSpellMotion(-1) && UsesSpellMotion(0) && UsesSpellMotion(103) && !UsesSpellMotion(104) &&
            !UsesSpellMotion(127) && !UsesSpellMotion(151) && !UsesSpellMotion(199) && UsesSpellMotion(200) &&
            UsesSpellMotion(247) && !UsesSpellMotion(248), "spell motion range of both Attack overloads");
        bool narrowed = true;
        for (int skill = 200; skill < 248; ++skill)
            narrowed = narrowed && static_cast<char>(skill) < 0 && UsesSpellMotion(static_cast<short>(skill));
        check(narrowed, "skills 200..247 are accepted once the index is not narrowed to char");
    }

    // ---- C-23: arrow color index ---------------------------------------------
    {
        bool colors = true;
        for (int level = 1; level <= 1000; ++level)
        {
            const int index = entity_arrow::EffectColorIndex(level);
            colors = colors && index >= 0 && index < 3;
            if (level % 3 != 0)
                colors = colors && index == (level % 3) - 1;
        }
        check(colors, "arrow colors stay in the 3-entry table and keep the defined legacy entries");
        check(entity_arrow::EffectColorIndex(1) == 0 && entity_arrow::EffectColorIndex(2) == 1 &&
            entity_arrow::EffectColorIndex(3) == 2 && entity_arrow::EffectColorIndex(6) == 2,
            "levels that are multiples of three use the third color, not entry -1");
    }

    // ---- Source contracts: production code uses the tested decisions --------
    const auto human = ReadSource("internal/game/entities/TMHuman.cpp");
    const auto humanHeader = ReadSource("internal/game/entities/TMHuman.h");
    const auto animation = ReadSource("internal/game/entities/TMHumanAnimation.cpp");
    const auto appearance = ReadSource("internal/game/entities/TMHumanAppearance.cpp");
    const auto combat = ReadSource("internal/game/entities/TMHumanCombat.cpp");
    check(!human.empty() && !humanHeader.empty() && !animation.empty() && !appearance.empty() && !combat.empty(),
        "TMHuman sources located");

    {
        const auto distance = [](int x, int y, int tx, int ty) {
            return (std::max)(std::abs(tx - x), std::abs(ty - y));
        };
        using skill_request::ApproachDestination;
        const auto straight = ApproachDestination(10, 10, 17, 10, 3, distance);
        const auto diagonal = ApproachDestination(17, 10, 10, 14, 2, distance);
        check(straight && straight->x == 14 && straight->y == 10 &&
            diagonal && diagonal->x == 12 && diagonal->y == 14,
            "A04 approach ends at the first tile within range on either axis or a diagonal");
        check(!ApproachDestination(10, 10, 13, 10, 3, distance) &&
            !ApproachDestination(10, 10, 17, 10, -1, distance) &&
            !ApproachDestination(10, 10, 600, 10, 1, distance),
            "A04 rejects an unnecessary approach, an invalid range or an unreachable planning bound");

        const auto skills = ReadSource("internal/app/scenes/TMFieldSceneSkills.cpp");
        const auto direct = source_contract::Method(skills,
            "int TMFieldScene::SkillUse(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, "
            "int bMoving, TMHuman* pTarget, skill_request::Invocation invocation)");
        const auto area = source_contract::Method(skills,
            "std::optional<int> TMFieldScene::AddAreaSkillTargets(const SkillCast& cast, MSG_Attack& attack)");
        const auto approach = source_contract::Method(skills,
            "int TMFieldScene::MoveIntoSkillRange(TMHuman& target, int skill, int range, unsigned int now)");
        check(source_contract::Before(direct, "if (cast.moving && clearPath)", "MoveIntoSkillRange(") &&
            source_contract::Before(area, "cast.moving && clearPath && cast.over", "MoveIntoSkillRange(") &&
            source_contract::Before(approach, "SetSpeed()", "GetRoute(") &&
            source_contract::Before(approach, "if (!m_pMyHuman->GetRoute(", "m_moveSkillTargetID = target.m_dwID;"),
            "A04 both clear paths use the existing route and keep intent only if the route can advance");
        const auto resume = source_contract::Method(skills, "void TMFieldScene::ResumeSkillApproach(unsigned int now)");
        const auto arrival = source_contract::Method(human,
            "std::optional<int> TMHuman::UpdateMoveTargetsOnArrival(unsigned int dwServerTime, int nRouteIndex, TMScene* pScene)");
        check(source_contract::Before(resume, "m_pendingMoveTarget.Due(", "GetHumanByID(") &&
            source_contract::Before(resume, "human.ClearSkillApproach()", "SkillUse(") &&
            source_contract::Before(resume, "skill != field_action::ResolveShortSkill(", "SkillUse(") &&
            source_contract::Before(resume, "target->m_stScore.CurHP <= 0", "SkillUse(") &&
            source_contract::Before(arrival, "m_eMotion == ECHAR_MOTION::ECMOTION_STAND01", "ResumeSkillApproach("),
            "A04 resumes the same live target and skill only after movement, and leaves a rearmed segment intact");
        const auto waitForCast = source_contract::From(resume,
            "if (field_time::NotAfter(now, m_dwOldAttackTime, 1000) || IsSkillCoolingDown(skill, now))");
        check(source_contract::Before(waitForCast, "return;", "human.ClearSkillApproach()") &&
            source_contract::Before(waitForCast, "human.ClearSkillApproach()", "SkillUse("),
            "Approach retains the selected cast during the attack interval and skill cooldown");
        check(source_contract::Before(area, "int count = reserved ? 1 : 0;", "attack.Dam[0].TargetID = node->m_dwID;") &&
            area.find("(!full() || reserved && !attack.Dam[0].TargetID)") != std::string::npos,
            "Targeted area skills reserve the primary wire target through a full secondary list");
        const auto input = ReadSource("internal/app/scenes/TMFieldSceneInput.cpp");
        const auto movement = ReadSource("internal/game/entities/TMHumanMovement.cpp");
        const auto speed = source_contract::Method(ReadSource("internal/core/BasedefCombat.cpp"),
            "int BASE_GetSpeed(STRUCT_SCORE* score)");
        check(source_contract::Before(speed, "if (Run > 7)", "Run = 7") &&
            movement.find("stAction.Speed = g_nMyHumanSpeed;") != std::string::npos,
            "A04 keeps speed 7 available on the normal action route");
        const auto cancel = source_contract::Method(movement, "void TMHuman::ClearSkillApproach()");
        check(source_contract::Before(input, "m_pMyHuman->ClearSkillApproach();", "SetGroundMoveTarget(") &&
            source_contract::Before(cancel, "m_pendingMoveTarget.Clear();", "m_moveSkillTargetID = 0;") &&
            human.find("!m_moveSkillTargetID && m_pendingMoveTarget.Due(") != std::string::npos,
            "A04 manual movement cancels its predecessor and the generic retry cannot emit a stale skill route");

        const auto illusion = source_contract::Method(ReadSource("internal/game/entities/TMHumanPackets.cpp"),
            "int TMHuman::OnPacketIllusion(MSG_STANDARD* pStd)");
        const auto die = source_contract::Method(ReadSource("internal/game/entities/TMHumanCombat.cpp"),
            "void TMHuman::Die()");
        check(source_contract::Before(illusion, "g_pCurrentScene->m_pMyHuman == this", "ClearSkillApproach();") &&
            source_contract::Before(illusion, "ClearSkillApproach();", "InitPosition(vecPosition.x,") &&
            source_contract::Before(die, "localHuman->m_moveSkillTargetID == m_dwID", "localHuman->ClearSkillApproach();"),
            "G14 cancels the local approach on teleport or death of its selected target");

        const auto portals = ReadSource("internal/app/scenes/TMFieldSceneMovement.cpp");
        const auto tilePrompt = source_contract::Method(portals, "int TMFieldScene::UpdateTeleportPrompt()");
        const auto airMove = source_contract::Method(portals, "int TMFieldScene::AirMove_ShowUI(bool bShow)");
        const auto portalList = source_contract::Method(ReadSource("internal/app/scenes/TMFieldSceneWorld.cpp"),
            "void TMFieldScene::SetVisiblePotal(int bShow, int nPos)");
        check(source_contract::Before(tilePrompt, "m_pMyHuman->ClearSkillApproach();", "m_pMessageBox->SetVisible(1);") &&
            source_contract::Before(airMove, "m_pMyHuman->ClearSkillApproach();", "pPotalPanel->SetVisible(1);") &&
            source_contract::Before(portalList, "if (bShow && m_pMyHuman)", "m_pMyHuman->ClearSkillApproach();"),
            "G14 portal UI discards the previous approach on open");
        check(portalList.find("if (m_pSkillPanel)\n\t\t\tm_pSkillPanel->m_bVisible = 0;") != std::string::npos,
            "opening a portal list tolerates an absent skill panel");
    }

    {
        struct ActorState
        {
            bool m_cDeleted = false, m_sDelayDel = false, m_dwDelayDel = false, m_cDie = false;
            struct { int CurHP = 1; } m_stScore;
        };
        ActorState npc{};
        npc.m_stScore.CurHP = 0;
        check(human_combat::IsActiveActor(npc) && !human_combat::IsLivingActor(npc),
            "G15 requires positive health for a hit while keeping active NPC occupancy");
        const auto pierce = source_contract::Method(combat, "TMHuman* TMHuman::FindPierceTarget(TMFieldScene& scene, TMHuman& target, bool ordinaryMonsters,\n    unsigned short* neutralTarget)");
        check(source_contract::Before(pierce, "for (; node; node =", "!human_combat::IsLivingActor(*node)"),
            "G15 the shared Iron Spear search visits living actors through the last node");
        struct { short SkillIndex = -1; char SkillParm = 0; } shot;
        ranged_weapon::Apply(103, 2814, shot);
        check(shot.SkillIndex == 153 && shot.SkillParm == 11, "thrown weapons select their projectile variant");
        shot.SkillParm = 2;
        ranged_weapon::Apply(102, 1, shot);
        check(shot.SkillIndex == 152 && shot.SkillParm == 2, "an unknown mesh keeps the current variant");
        ranged_weapon::Apply(104, 879, shot);
        check(shot.SkillIndex == 104 && shot.SkillParm == 1, "the second crossbow selects variant 1");
        check(ranged_weapon::Select(1, 871).skill < 0 && ranged_weapon::Select(101, 0).skill == 151 &&
            ranged_weapon::Select(101, 0).variant == 0, "melee weapons keep the plain attack");
        const auto playerFilter = source_contract::Method(combat,
            "bool TMHuman::CanOfferIronSpearSecondaryPlayer(TMHuman& target)");
        check(playerFilter.find("IsInPKZone() && !IsInTown()") != std::string::npos &&
            playerFilter.find("skill_request::CanOfferSecondaryPlayer(target.IsInPKZone() && !target.IsInTown(),") != std::string::npos &&
            playerFilter.find("target.m_bParty == 1, TMFieldScene::m_bPK != 0, g_pObjectManager->m_usWarGuild, target.m_usGuild") != std::string::npos,
            "Iron Spear requires both PK cells and the shared party and war-guild filter");
        const auto route = source_contract::Method(ReadSource("internal/game/entities/TMHumanMovement.cpp"),
            "bool TMHuman::GetRoute(IVector2 vecTarget, int nCount, int bStop, bool groundMove)");
        check(source_contract::Before(route, "pNode == this || !human_combat::IsActiveActor(*pNode)", "pNode->m_vecRouteBuffer[47]"),
            "G15 skips the local actor and retired actors before checking route occupancy");
    }

    {
        // C-03: no index past the seven-entry eye-fire arrays.
        const auto initObject = source_contract::Method(human, "int TMHuman::InitObject()");
        check(source_contract::Lacks(initObject, "for (int i = 8; i < 10; ++i)") &&
            initObject.find("SetGlow(m_pEyeFire2[slot], 101,") != std::string::npos &&
            initObject.find("m_vecTempPos[slot + 7]") != std::string::npos,
            "Emerald Dragon eye fires are written to m_pEyeFire2[1..2]");
        bool literalBounds = true;
        const std::regex literalIndex("m_pEyeFire2?\\[(\\d+)\\]");
        for (const auto* source : {&human, &animation, &appearance, &combat})
            for (std::sregex_iterator it(source->begin(), source->end(), literalIndex), end; it != end; ++it)
                literalBounds = literalBounds && std::stoi((*it)[1].str()) < 7;
        check(literalBounds, "every literal eye-fire index is below seven");
        const auto emerald = source_contract::Method(ReadSource("internal/game/entities/TMHumanEffects.cpp"),
            "void TMHuman::RenderEffect_EmeraldDragon(unsigned int dwServerTime)");
        check(emerald.find("Follow(m_pEyeFire2[i], m_vecTempPos[i + 7]);") != std::string::npos &&
            emerald.find("for (int i = 1; i <= 2; ++i)") != std::string::npos,
            "the renderer reads the same m_pEyeFire2 slots that InitObject creates");
    }
    {
        // A13-03 / A14-08: one cape rule for creation, restore and refresh.
        const auto create = source_contract::Method(human, "void TMHuman::CreateMantua(int nCos)");
        const auto restore = source_contract::Method(human, "void TMHuman::RestoreDeviceObjects()");
        const auto refresh = source_contract::Method(human, "void TMHuman::RefreshMantua()");
        const auto initObject = source_contract::Method(human, "int TMHuman::InitObject()");
        check(create.find("human_cape::MayCarryCape(m_cMantua, m_nSkinMeshType)") != std::string::npos &&
            create.find("human_cape::CostumeKeepsCape(nCos)") != std::string::npos,
            "cape creation checks the cape item, skin and costume");
        check(restore.find("human_cape::MayCarryCape(m_cMantua, m_nSkinMeshType)") != std::string::npos &&
            restore.find("CreateMantua(m_nCapeCostume)") != std::string::npos &&
            source_contract::Lacks(restore, "new TMSkinMesh(&stLook"),
            "device restore reuses the InitObject cape rule");
        check(source_contract::Before(initObject, "m_nCapeCostume = nCos;", "CreateMantua(nCos);") &&
            source_contract::Lacks(initObject, "new TMSkinMesh(&stLook"),
            "InitObject records the costume used by restore and refresh");
        check(source_contract::Before(refresh, "SAFE_DELETE(m_pMantua);", "CreateMantua(m_nCapeCostume);"),
            "cape refresh rebuilds only the cape mesh");

        const auto body = source_contract::Method(human, "void TMHuman::RestoreBodySkin(int nCos)");
        check(initObject.find("RestoreBodySkin(nCos);") != std::string::npos &&
            restore.find("RestoreBodySkin(m_nCapeCostume);") != std::string::npos &&
            body.find("costume748::RenderSkeleton(m_nSkinMeshType, m_sCostume, nCos)") != std::string::npos &&
            body.find("m_nClass == 63") != std::string::npos &&
            body.find("nCos, specialSkin);") != std::string::npos,
            "initialization and device restore build the same costume skeleton and special skin");
    }
    {
        const auto duration = source_contract::Method(human, "unsigned int AnimationCutTicks(const TMSkinMesh& skin)");
        const auto frame = source_contract::Method(human,
            "void TMHuman::FrameMoveSkinMesh(unsigned int& dwServerTime, int& nWalkSndIndex)");
        check(source_contract::Before(duration, "skin_animation::ValidSkeleton(skin.m_nBoneAniIndex, MAX_BONE_ANIMATION_LIST)",
            "MeshManager::m_BoneAnimationList[skin.m_nBoneAniIndex]") &&
            source_contract::Before(duration, "skin_animation::ValidCut(skin.m_nAniIndex, animation.numAniTypeCount, cutCapacity)",
                "animation.numAniCut[skin.m_nAniIndex]"),
            "actor animation timing validates the rendered skeleton and cut before each lookup");
        check(CountOf(frame, "AnimationCutTicks(*m_pSkinMesh)") == 2 &&
            source_contract::Before(frame, "if (m_eMotion == ECHAR_MOTION::ECMOTION_DIE)", "AnimationCutTicks(*m_pMount)") &&
            source_contract::Lacks(frame, "m_BoneAnimationList["),
            "actor animation timing follows the rendered body or the mount during death");
    }
    {
        const auto score = source_contract::Method(human, "void TMHuman::UpdateScore()");
        const auto frame = source_contract::Method(human, "int TMHuman::FrameMove(unsigned int dwServerTime)");
        const auto render = ReadSource("internal/game/entities/TMHumanRender.cpp");
        const auto material = source_contract::Method(render, "void TMHuman::SetColorMaterial()");
        check(score.find("resource_ui::Project(m_pProgressBar, hp, maxHp);") != std::string::npos &&
            score.find("resource_ui::Project(m_pTitleProgressBar, hp, maxHp);") != std::string::npos &&
            score.find("m_MaxBigHp ? m_BigHp : m_stScore.CurHP") != std::string::npos,
            "overhead and target HP bars use the same resolved pool");
        const auto packets = ReadSource("internal/game/entities/TMHumanPackets.cpp");
        const auto hpMp = source_contract::Method(packets, "int TMHuman::OnPacketSetHpMp(MSG_SetHpMp* pStd)");
        const auto hpDam = source_contract::Method(packets, "int TMHuman::OnPacketSetHpDam(MSG_STANDARD* pStd)");
        check(hpMp.find("resource_ui::Project(m_pTitleProgressBar, m_stScore.CurHP, m_stScore.MaxHP);") != std::string::npos &&
            source_contract::Before(hpDam, "if (m_pTitleProgressBar)", "m_pTitleProgressBar->SetCurrentProgress(pSetHpDam->Hp);"),
            "vitals and damage updates refresh the target HP bar");
        check(source_contract::Before(hpDam, "if (pSetHpDam->Dam < 0)", "sprintf(szVal, \"%d\", -pSetHpDam->Dam);") &&
            source_contract::Before(hpDam, "sprintf(szVal, \"%d\", -pSetHpDam->Dam);", "new TMFont3(szVal,"),
            "BUG-134 a periodic loss writes its value before the number is created");
        const auto avatarDust = source_contract::Method(frame, "if (m_cAvatar == 1 && !m_cDie)");
        const auto dustBillboard = source_contract::Method(avatarDust, "if (pChild)");
        check(frame.find("if (m_pChatMsg && !m_pChatMsg->m_bVisible)") != std::string::npos &&
            frame.find("if (m_pNameLabel && !m_pNameLabel->m_bVisible)") != std::string::npos &&
            dustBillboard.find("pChild->SetColor(0x30101010)") != std::string::npos,
            "optional chat labels and dust billboards are checked before use");
        check(source_contract::Before(material, "if (!pScene || !m_pSkinMesh)", "pScene->GetSceneType()") &&
            material.find("if (pSky && pSky->m_nState") != std::string::npos &&
            material.find("!m_pProgressBar || m_pProgressBar->m_GCProgress") != std::string::npos &&
            render.find("m_pTitleProgressBar && m_pTitleProgressBar->IsVisible()") != std::string::npos,
            "actor material and highlight handle missing scene, sky and resource bars");
        const auto shade = source_contract::Method(human, "void TMHuman::UpdateShadeVisibility(unsigned int& dwServerTime, int& nWalkSndIndex)");
        check(frame.find("human_motion::UnitTime(m_fMaxSpeed)") != std::string::npos &&
            shade.find("human_motion::TravelInterval(m_fMaxSpeed, 1000.0f * m_fScale)") != std::string::npos &&
            material.find("human_motion::TravelInterval(m_fMaxSpeed, 600.0f)") != std::string::npos,
            "dust, trail and haste intervals use positive travel timing");
        check(CountOf(animation, "human_animation::MovementQuarterMs(") == 6 &&
            source_contract::Lacks(animation, "m_fMaxSpeed * 3.0f"),
            "scaled move animation intervals are checked before unsigned conversion");
    }
    {
        // A13-04 / A14-06: members read before their first writer.
        bool initialized = true;
        for (const char* member : {"m_BigMp", "m_MaxBigMp", "m_bShield2", "m_cCantMove", "m_cCantAttk",
                 "_dwAttackDelay", "m_citizen", "m_dwLastLighten", "m_fTargetHeight", "m_stOldSancInfo",
                 "m_stOldColorInfo", "m_stOldMountSanc", "m_stGuildMark", "m_nCapeCostume"})
        {
            const bool has = MemberHasInitializer(humanHeader, member);
            if (!has)
                std::fprintf(stderr, "  missing initializer: %s\n", member);
            initialized = initialized && has;
        }
        check(initialized, "TMHuman members read before assignment have default initializers");
        // m_dwDelayDel is assigned in the constructor; the scan must not accept it.
        check(!MemberHasInitializer(humanHeader, "m_dwDelayDel"), "the member scan rejects a member without an initializer");
    }
    {
        // A13-06: no absolute deadline comparisons remain in the timer paths.
        const std::regex absoluteDeadline("(>|<|<=|>=)\\s*\\(?\\s*(pScene->)?m_dw\\w+\\s*\\+|m_dw\\w+\\s*\\+\\s*\\d+\\s*(<|>)");
        bool none = true;
        for (const auto* source : {&human, &animation, &combat})
            none = none && !std::regex_search(*source, absoluteDeadline);
        check(none, "TMHuman timers compare elapsed time instead of absolute deadlines");
        check(CountOf(human, "human_timer::Elapsed(") >= 8 && CountOf(animation, "human_timer::Elapsed(") == 2 &&
            CountOf(combat, "human_timer::Elapsed(") >= 6, "timer sites use the wrap-safe helper");
        const auto attackFrame = source_contract::Method(animation, "void TMHuman::PlayAttackFrame()");
        check(CountOf(attackFrame, "human_timer::Elapsed(now, m_dwAttackEffectTime, 100)") == 2 &&
            CountOf(attackFrame, "m_dwAttackEffectTime = now;") == 2,
            "both melee hands read and stamp the same effect timer");
        // BUG-130: frames 8 to 10 own the left impact (0x5182B7) and frame 15 the right one.
        const char* window = "if ((m_nClass == 2 || (int)m_eMotion < 7) && m_pSkinMesh->m_dwOffset >= 8 && m_pSkinMesh->m_dwOffset < 11)";
        check(source_contract::Before(attackFrame, window, "PlayPunchedSound(nWeaponTypeL, 0);") &&
            source_contract::Lacks(attackFrame, "if (m_nClass == 2 || (int)m_eMotion < 7)"),
            "the left hand hits only in its native impact frames");
    }
    {
        // A13-07 / A13-08 / A13-09: frame loop.
        const auto frame = source_contract::WithHelpers(human, "int TMHuman::FrameMove(unsigned int dwServerTime)", "TMHuman");
        check(frame.find("human_motion::UnitTime(m_fMaxSpeed)") != std::string::npos &&
            source_contract::Lacks(frame, "Crashed Character Unit Time"),
            "frame movement never divides by a zero cell time or prints the debug notice");
        check(source_contract::Lacks(frame, "pPartyList") && source_contract::Lacks(frame, "SListBoxPartyItem"),
            "the dead party scan with its null local-actor read is gone");
        check(source_contract::Lacks(human, "skill da foema"), "Portuguese engineering comment translated");
    }
    {
        // A13-02: SetAnimation rejects table indices before any lookup.
        const auto setAnimation = source_contract::Method(animation, "void TMHuman::SetAnimation(ECHAR_MOTION eMotion, int nLoop)");
        check(source_contract::Before(setAnimation,
                "human_animation::IsMotion(static_cast<int>(eMotion)) || !human_animation::IsSkinType(m_nSkinMeshType)",
                "g_MobAniTable[") &&
            source_contract::Lacks(setAnimation, "MeshManager::m_sAnimationArray[m_nSkinMeshType]") &&
            source_contract::Lacks(setAnimation, "m_sHeadIndex % 10") &&
            CountOf(setAnimation, "human_animation::HumanClip(") == 4,
            "SetAnimation bounds motion, skin, extended row and clip lookups");
        check(setAnimation.find("m_pMount->m_dwFPS = human_animation::MovementQuarterMs(32.0f, m_fMaxSpeed, MountVisualScale(), 3.0f);") !=
            std::string::npos,
            "mounted walk scales the mount's own base cadence");
        const auto frame = source_contract::Method(animation, "void TMHuman::AnimationFrame(int nWalkSndIndex)");
        check(frame.find("human_animation::IsSkinType(m_nSkinMeshType)") != std::string::npos,
            "frame sounds index g_MobAniTable only with a table skin");
    }
    {
        // A14-01 / A14-02 / A14-04: appearance.
        const auto checkWeapon = source_contract::Method(appearance, "void TMHuman::CheckWeapon(short sIndexL, short sIndexR)");
        check(checkWeapon.find("m_sLeftIndex = human_equipment::CatalogIndex(sIndexL);") != std::string::npos &&
            checkWeapon.find("m_sRightIndex = human_equipment::CatalogIndex(sIndexR);") != std::string::npos &&
            source_contract::Lacks(checkWeapon, "m_sLeftIndex = sIndexL;"),
            "weapon indices are validated before PlayAttackSound can read them");
        const auto mobItem = source_contract::Method(appearance, "void TMHuman::SetPacketMOBItem(STRUCT_MOB* pMobData)");
        check(source_contract::Lacks(mobItem, "g_pItemList[pMobData->Equip[") &&
            mobItem.find("human_equipment::CatalogIndex(pMobData->Equip[i].sIndex)") != std::string::npos &&
            mobItem.find("human_equipment::CatalogIndex(pMobData->Equip[15].sIndex)") != std::string::npos,
            "local equipment reads the catalog only through validated indices");
        check(source_contract::Before(mobItem, "SetMountHealthBar(tempIndex, nMountHP);",
                "pFScene->UpdateMountHealthUI();") && source_contract::Lacks(mobItem, "Equip[14].sIndex ="),
            "mount appearance projects the overhead bar and refreshes the owner HUD without changing the item ID");
        const auto equipItem = source_contract::Method(appearance, "void TMHuman::SetPacketEquipItem(unsigned short* sEquip)");
        check(appearance.find("const bool hidden = slot == 1 && human_equipment::IsCirclet(items[slot]);") != std::string::npos &&
            appearance.find("hidden ? 0 : g_pItemList[items[slot]].nIndexMesh;") != std::string::npos &&
            mobItem.find("WearGear(m_stLookInfo, sItem);") != std::string::npos &&
            equipItem.find("WearGear(m_stLookInfo, sItem);") != std::string::npos,
            "a circlet clears the previous helmet for owners and observers");
    }
    {
        // Weapon posture by class, skeleton, mount and both hands.
        using namespace weapon_stance;
        const auto is = [](const Stance& stance, int set, bool right, bool left) {
            return stance.set == set && stance.rightShadow == right && stance.leftShadow == left; };
        check(is(OfSkeleton(0, 0, 0, false, {0, 0, 0, 0}), 0, false, false) &&
            is(OfSkeleton(0, 0, 0, false, {1, 0, 64, 0}), 1, false, true) &&
            is(OfSkeleton(0, 0, 0, false, {2, 0, 64, 128}), 3, false, true) &&
            is(OfSkeleton(0, 0, 0, false, {0, 0, 0, 128}), 2, false, false) &&
            is(OfSkeleton(0, 0, 0, false, {41, 41, 192, 192}), 4, true, true) &&
            is(OfSkeleton(0, 0, 0, false, {101, 0, 64, 0}), 3, false, true) &&
            is(OfSkeleton(1, 1, 0, false, {101, 0, 64, 0}), 6, false, true) &&
            is(OfSkeleton(1, 1, 0, true, {101, 0, 64, 0}), 5, false, true) &&
            is(OfSkeleton(1, 1, 0, false, {13, 0, 64, 0}), 7, false, true),
            "weapon posture keeps the native set and swing shadows for each skeleton");
        Stance form;
        check(OfForm(36, {11, 0, 64, 0}, form) && is(form, 15, false, true) &&
            OfForm(60, {41, 0, 64, 0}, form) && is(form, 0, true, false) &&
            OfForm(62, {101, 0, 64, 0}, form) && is(form, 0, false, false) && !OfForm(1, {1, 0, 64, 0}, form),
            "transformed classes keep their own animation table");
        check(legacy_mount::Model(2360) == 315 && legacy_mount::Model(2389) == 346 &&
            legacy_mount::Model(2960) == 344 && legacy_mount::Model(3984) == 343 && legacy_mount::Model(3995) == 352 &&
            legacy_mount::VisualItem(2383) == 2387 && !legacy_mount::Contains(3999) && !legacy_mount::Contains(2390),
            "catalog mounts keep their model rows");
        struct { short Mesh0 = 3, Skin0 = 0, Mesh1 = 3, Skin1 = 0, Mesh2 = 7; } look;
        struct { unsigned char Sanc0 = 9, Sanc1 = 9, Sanc2 = 9; } grades;
        int skinMesh = 20;
        legacy_mount::Dress(2387, 5, skinMesh, look, grades);
        check(look.Mesh0 == 10 && look.Mesh2 == 11 && grades.Sanc0 == 0 && grades.Sanc2 == 5,
            "Svadilfari keeps its armored model");
        legacy_mount::Dress(2382, 5, skinMesh, look, grades);
        check(look.Mesh2 == 8 && grades.Sanc0 == 5 && skinMesh == 20, "the shared mount look keeps its own detail mesh");
    }
    {
        // A14-03 / A14-09: combat.
        const std::regex shiftedKeyState("GetKeyState\\([^)]*\\)\\s*>>|sVal\\s*>>");
        check(!std::regex_search(combat, shiftedKeyState) &&
            CountOf(combat, "human_combat::IsKeyDown(GetKeyState(VK_SHIFT))") == 3,
            "the three Shift tests read the key-down bit");
        const auto positionAttack = source_contract::Method(combat,
            "void TMHuman::Attack(ECHAR_MOTION eMotion, TMVector2 vecTarget, short sSkillIndex)");
        const auto targetAttack = source_contract::Method(combat,
            "void TMHuman::Attack(ECHAR_MOTION eMotion, TMHuman* pTarget, short cSkillIndex)");
        check(positionAttack.find("human_combat::UsesSpellMotion(sSkillIndex)") != std::string::npos &&
            targetAttack.find("human_combat::UsesSpellMotion(cSkillIndex)") != std::string::npos,
            "both Attack overloads share the spell-motion range");
        const auto sound = source_contract::Method(combat, "void TMHuman::PlayAttackSound(ECHAR_MOTION eMotion, int nLR)");
        check(sound.find("g_pItemList[m_sRightIndex].nReqLvl > 90 && nLR == 1") != std::string::npos,
            "the right-hand weapon selects the right swing sound");
        const auto autoAttack = source_contract::Method(combat, "int TMHuman::MAutoAttack(TMHuman* pTarget, int mode)");
        check(autoAttack.find("human_timer::Elapsed(g_pTimerManager->GetServerTime(), _dwAttackDelay, 2000)") != std::string::npos,
            "the post-portal C.C. pause compares server times");
        const auto punched = source_contract::Method(combat,
            "void TMHuman::Punched(int nDamage, TMVector2 vecFrom, short sSkillIndex)");
        const auto hpBars = source_contract::Method(ReadSource("internal/app/scenes/TMFieldSceneUI.cpp"),
            "void TMFieldScene::ProjectHpBars(const STRUCT_SCORE& score)");
        const auto hp = hpBars.find("resource_ui::ProjectNativeHpVisual(m_pHPBar, score.CurHP, score.MaxHP)");
        check(source_contract::Before(punched, "if (!pFScene->m_bAirMove)", "pFScene->ProjectHpBars(m_stScore);") &&
            source_contract::InOrder(hp, hpBars.find("FindControl(TMP_HP_PROGRESS_TR)")),
            "a hit projects current and maximum HP into both owner bars outside air travel");
        check(punched.find("resource_ui::Project(m_pProgressBar, hp, maxHp)") != std::string::npos &&
            punched.find("resource_ui::Project(m_pTitleProgressBar, hp, maxHp)") != std::string::npos &&
            punched.find("resource_ui::Project(m_pProgressBar1,") != std::string::npos &&
            source_contract::Lacks(punched, "m_pProgressBar->") && source_contract::Lacks(punched, "m_pProgressBar1->"),
            "a hit projects resolved observer vitals through optional controls");
    }
    {
        // C-19: camera members exist before InitCamera reads them.
        const auto camera = ReadSource("internal/render/camera/TMCamera.h");
        bool initialized = !camera.empty();
        int scalars = 0;
        const std::regex scalarMember("\\s*(int|float|unsigned int|TMObject\\*)\\s+(\\w+)\\s*([^;(]*);\\s*");
        std::size_t lineStart = 0;
        while (lineStart < camera.size())
        {
            auto lineEnd = camera.find('\n', lineStart);
            if (lineEnd == std::string::npos)
                lineEnd = camera.size();
            const auto line = camera.substr(lineStart, lineEnd - lineStart);
            std::smatch match;
            if (std::regex_match(line, match, scalarMember))
            {
                ++scalars;
                const auto init = match[3].str();
                const bool has = init.find('=') != std::string::npos || init.find('{') != std::string::npos;
                if (!has)
                    std::fprintf(stderr, "  camera member without initializer: %s\n", match[2].str().c_str());
                initialized = initialized && has;
            }
            lineStart = lineEnd + 1;
        }
        check(initialized && scalars >= 23, "every TMCamera scalar has a default initializer");
        check(camera.find("int m_nQuaterView = -1;") != std::string::npos &&
            camera.find("float m_fMaxCamLen = 20.0f;") != std::string::npos,
            "the constructor's SetViewMode(1) runs with the 20-unit maximum length");
    }
    {
        // C-09: TMObject focus and temporary positions.
        const auto object = ReadSource("internal/game/entities/TMObject.cpp");
        const auto inTown = source_contract::Method(object, "int TMObject::IsInTown()");
        const auto camPos = source_contract::Method(object, "int TMObject::isCamPos()");
        const auto reset = source_contract::Method(object, "void TMObject::ResetObject()");
        const auto staticRender = source_contract::Method(object, "int TMObject::Render()");
        check(source_contract::Before(staticRender, "m_bAlphaObj == 1 || (cell.x == 31 && cell.y == 31)", "nAlpha = isCamPos()") &&
            staticRender.find("map_region::IsKefraCastle(cell)") != std::string::npos &&
            staticRender.find("((cell.x == 13 || cell.x == 14) && cell.y == 28)") != std::string::npos &&
            staticRender.find("nAlpha == 2 && !m_bAlphaObj") != std::string::npos,
            "B10#08 field flags and sectors independently allow the camera fade and its cull mode");
        check(CountOf(staticRender, "(result.r * 0.4f)") == 3,
            "B10#08 dungeon emissive channels all use native blended red intensity");
        check(source_contract::Lacks(inTown, "GetFocusedObject()->m_vecPosition") &&
            source_contract::Before(inTown, "if (pFocused == nullptr)", "pFocused->m_vecPosition"),
            "IsInTown tolerates a camera without focus");
        check(source_contract::Before(camPos, "pCamera->m_pFocusedObject == nullptr", "pCamera->m_pFocusedObject->m_vecPosition"),
            "isCamPos tolerates a camera without focus");
        check(reset.find("for (auto& vecTempPos : m_vecTempPos)") != std::string::npos &&
            source_contract::Lacks(reset, "i < 10;"), "ResetObject clears all eleven temporary positions");
    }
    {
        const auto humanEffects = ReadSource("internal/game/entities/TMHumanEffects.cpp");
        const auto avatarTrans = source_contract::Method(humanEffects,
            "void TMHuman::FrameMoveEffect_AvatarTrans()");
        const auto skillOne = avatarTrans.find("if (m_c8thSkill == 1)");
        const auto firstArrow = avatarTrans.find("new TMArrow", skillOne);
        check(skillOne != std::string::npos &&
            source_contract::InOrder(avatarTrans.find("if (!g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)", skillOne), firstArrow) &&
            avatarTrans.find("if (pAvaTrans1)", firstArrow) == std::string::npos,
            "B09#20 avatar transformation checks its effect container before allocation");

        const auto itemObject = source_contract::Method(ReadSource("internal/game/entities/TMItem.cpp"),
            "int TMItem::InitObject()");
        const auto specialAllocation = itemObject.find("new TMEffectBillBoard2");
        const auto billAllocation = itemObject.find("new TMEffectBillBoard(56");
        check(itemObject.find("const bool canAttachEffects = pFScene && pFScene->m_pEffectContainer") != std::string::npos &&
            source_contract::Before(itemObject, "ReleaseItemEffect(m_pEffectSpecial);", "const bool canAttachEffects") &&
            source_contract::InOrder(itemObject.find("if (canAttachEffects)"), specialAllocation) &&
            source_contract::InOrder(itemObject.find("ReleaseItemEffect(m_pEffectBill[i]);"), billAllocation) &&
            itemObject.find("if (m_pEffectBill[i] && canAttachEffects)") != std::string::npos,
            "B10#11 item billboard effects require a live scene container and release old nodes before reinitializing");

        // C-23: entity helpers.
        const auto arrow = ReadSource("internal/game/entities/TMArrow.cpp");
        // The constructor has an initializer list, so take the text up to the destructor.
        const auto constructorStart = arrow.find(
            "TMArrow::TMArrow(TMVector3 vecStart, TMVector3 vecTarget, int nLevel, int nType, char cAvatar, int nColor, int nDestID, bool critical)");
        const auto constructorEnd = arrow.find("TMArrow::~TMArrow()");
        const auto constructor = source_contract::InOrder(constructorStart, constructorEnd)
            ? arrow.substr(constructorStart, constructorEnd - constructorStart) : std::string{};
        check(source_contract::Lacks(arrow, "(nLevel % 3) - 1") &&
            arrow.find("dwColor[entity_arrow::EffectColorIndex(nLevel)]") != std::string::npos,
            "bow trail color never reads entry -1");
        check(source_contract::Before(constructor, "m_nMeshIndex = -1;", "switch (m_nType)") &&
            source_contract::Before(constructor, "m_dwLifeTime = 0;", "switch (m_nType)"),
            "arrow mesh and lifetime have defaults for unlisted types and levels");
        const auto destroyArrow = source_contract::Method(arrow, "TMArrow::~TMArrow()");
        check(destroyArrow.find("SAFE_DELETE(m_pEffectMesh);") != std::string::npos,
            "an arrow destroyed by teardown frees its owned effect mesh");
        const auto destroyBeam = source_contract::Method(arrow, "~Beam() override");
        const auto updateArrow = source_contract::Method(arrow, "int TMArrow::FrameMove(unsigned int dwServerTime)");
        check(source_contract::Before(destroyBeam, "if (m_arrow)", "m_arrow->m_pBeam = nullptr;") &&
            source_contract::Before(destroyArrow, "if (m_pBeam)", "m_pBeam->DetachArrow();") &&
            updateArrow.find("m_pBeam && !m_pBeam->m_cDeleted") != std::string::npos,
            "CS-054 destruction of either node clears the borrow and a retired beam cannot be updated");
        check(source_contract::Before(updateArrow, "g_pObjectManager->DeleteObject(this);", "if (!hasVisual)") &&
            source_contract::Before(updateArrow, "if (hasVisual)", "ReleaseEffect(dwServerTime);"),
            "CS-055 a projectile without a mesh still retires without emitting impact visuals");
        check(source_contract::Before(updateArrow, "m_vecCurrentPos = m_vecTargetPos;", "ReleaseEffect(dwServerTime);"),
            "CS-056 impact effects use the endpoint even when the first update expires the projectile");
        const auto releaseEffect = source_contract::Method(arrow, "void TMArrow::ReleaseEffect(unsigned int dwServerTime)");
        check(source_contract::Before(updateArrow, "effect_timing::ClampedAge(dwServerTime, m_dwStartTime)",
                "static_cast<float>(age)") &&
            updateArrow.find("age < m_dwLifeTime + 2000u") != std::string::npos &&
            source_contract::Before(releaseEffect, "effect_timing::ClampedAge(dwServerTime, m_dwStartTime) < m_dwLifeTime + 2000u",
                "effect_timing::ClampedAge(dwServerTime, m_pBeam->m_dwCreateTime) + 100u") &&
            releaseEffect.find("SetShort(dwServerTime)") != std::string::npos,
            "B10#03 arrow travel and beam deadlines use elapsed time from the frame tick");
        check(releaseEffect.find("m_vecTargetPos.x - m_vecStartPos.x") != std::string::npos &&
            releaseEffect.find("m_vecTargetPos.z - m_vecStartPos.z") != std::string::npos &&
            releaseEffect.find("m_vecTargetPos.x - m_vecCurrentPos.x") == std::string::npos,
            "B10#02 impact effects derive their direction from the original arrow segment");
        check(source_contract::Lacks(arrow, "m_pMyHuman->m_bCritical") &&
            arrow.find("m_critical(critical)") != std::string::npos &&
            arrow.find("if (m_critical)") != std::string::npos,
            "arrow impact tolerates a scene without a local actor");
        const auto butterfly = source_contract::Method(ReadSource("internal/game/entities/TMButterFly.cpp"),
            "TMButterFly::TMButterFly(int nType, int nBD, TMObject* pOwner)");
        check(butterfly.find("m_fParticleV = ") != std::string::npos && CountOf(butterfly, "m_fParticleH = ") == 1,
            "butterfly initializes the vertical amplitude it reads every frame");
        const auto shipFrame = source_contract::Method(ReadSource("internal/game/entities/TMShip.cpp"),
            "int TMShip::FrameMove(unsigned int dwServerTime)");
        check(source_contract::Before(shipFrame, "if (m_pSkinMesh && IsVisible() == 1)", "m_pSkinMesh->m_materials") &&
            source_contract::Before(shipFrame, "if (g_pTimerManager)", "g_pTimerManager->GetServerTime()") &&
            source_contract::Before(shipFrame, "m_pSkinMesh->m_materials", "m_pSkinMesh->FrameMove(dwServerTime)"),
            "B10#05 ships animate only a visible, available skin and tolerate a missing clock");
        const auto gateSource = ReadSource("internal/game/entities/TMGate.cpp");
        const auto gate = source_contract::Method(gateSource, "void TMGate::InitGate(STRUCT_ITEM stItem)");
        check(gate.find("human_equipment::IsCatalogIndex(stItem.sIndex)") != std::string::npos &&
            source_contract::Lacks(gate, "m_stItem.sIndex <= 6500"), "gate validates the new item index");
        const auto gateDestructor = source_contract::Method(gateSource, "TMGate::~TMGate()");
        const auto retireGateGlow = source_contract::Method(gateSource, "void TMGate::RetireGateGlow()");
        check(source_contract::Before(gate, "RetireGateGlow();", "switch (m_nRightIndex)") &&
            gateDestructor.find("RetireGateGlow();") != std::string::npos &&
            source_contract::Before(retireGateGlow, "m_pGateGlow->m_pOwner = nullptr;", "DeleteObject(m_pGateGlow);"),
            "B10#06 valid gate reinitialization and destruction retire the old glow and detach its owner");
        check(source_contract::Before(gate, "if (!effectContainer)", "m_pGateGlow = new TMEffectBillBoard2") &&
            gate.find("effectContainer->AddChild(m_pGateGlow);") != std::string::npos &&
            source_contract::Lacks(gateSource, "m_pEffectSpecial"),
            "B10#06 the gate creates its own glow only when the effect container exists");
        const auto gateHover = source_contract::Method(gateSource, "int TMGate::IsMouseOver()");
        check(CountOf(gateHover, "m_nRightIndex == 1749") == 1 &&
            source_contract::Before(gateHover, "m_nRightIndex == 1749", "const float HeightPlus = 2.0f;") &&
            gateHover.find("m_nRightIndex == 2784 ? 1.3f : 0.0f") != std::string::npos,
            "B10#09 mesh 1749 skips hover geometry and mesh 2784 keeps its offset");
        bool focus = true;
        for (const char* path : {"internal/game/entities/TMBike.cpp", "internal/game/entities/TMDrop.cpp"})
            focus = focus && source_contract::Lacks(ReadSource(path), "m_pCamera->m_pFocusedObject->m_vecPosition");
        check(focus, "bike and rain sounds tolerate a camera without focus");
    }
    {
        for (const auto* entity : {"TMFish", "TMButterFly"})
        {
            const auto name = std::string(entity);
            const auto path = "internal/game/entities/" + name + ".cpp";
            const auto source = ReadSource(path.c_str());
            const auto init = source_contract::Method(source, "int " + name + "::InitObject()");
            const auto restore = source_contract::Method(source, "void " + name + "::RestoreDeviceObjects()");
            check(source_contract::Before(init, "if (!m_pSkinMesh)", "RestoreDeviceObjects();") &&
                source_contract::Lacks(init, "new TMSkinMesh") &&
                source_contract::Before(restore, "new TMSkinMesh", "m_pSkinMesh->m_vScale = ") &&
                source_contract::Before(restore, "m_pSkinMesh->m_dwFPS = ", "m_pSkinMesh->RestoreDeviceObjects();"),
                "B10#10 fish and butterflies use the same mesh setup at creation and restoration");
        }
    }

    {
        const auto object = ReadSource("internal/game/entities/TMObject.cpp");
        const auto castleCombat = ReadSource("internal/app/scenes/TMFieldSceneCombat.cpp");
        const auto skills = ReadSource("internal/app/scenes/TMFieldSceneSkills.cpp");
        const auto castleState = source_contract::Method(ReadSource("internal/app/scenes/TMFieldSceneEvents.cpp"),
            "int TMFieldScene::OnPacketCastleState(MSG_STANDARDPARM* pStd)");
        check(!castleCombat.empty() && !skills.empty() && source_contract::Lacks(castleCombat, "IsInCastleZone(") &&
            source_contract::Lacks(skills, "IsInCastleZone(") && source_contract::Lacks(object, "IsInCastleZone(") &&
            object.find("int TMObject::IsInCastleZone2()") != std::string::npos &&
            castleState.find("g_bCastleWar2 = pStd->Parm;") != std::string::npos,
            "B10#01 the stub is retired while the map check and castle phase receiver remain active");
    }

    {
        check(!ground_route::MayReplan(true, 0.4f, true, false, false) &&
            ground_route::MayReplan(true, 0.9f, true, false, false) &&
            !ground_route::MayReplan(true, 0.95f, false, false, false) &&
            ground_route::MayReplan(true, 0.95f, false, true, false) &&
            !ground_route::MayReplan(true, 0.95f, false, true, true) &&
            !ground_route::MayReplan(true, 0.95f, true, true, true) &&
            ground_route::MayReplan(false, 1.0f, false, true, false),
            "ground movement retains early clicks and continues only when the next segment is needed");
        const auto movement = ReadSource("internal/game/entities/TMHumanMovement.cpp");
        const auto updateGround = source_contract::Method(movement, "void TMHuman::UpdateGroundMove(unsigned int now)");
        const auto setSpeed = source_contract::Method(movement, "void TMHuman::SetSpeed()");
        const auto fieldCast = updateGround.find("static_cast<const TMFieldScene*>(currentScene)");
        check(source_contract::InOrder(updateGround.find("if (!currentScene || currentScene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD"), fieldCast) &&
            source_contract::InOrder(updateGround.find("currentScene->m_pMyHuman != this"), fieldCast) &&
            source_contract::InOrder(updateGround.find("ClearGroundMoveTarget();"), fieldCast),
            "B09#23 ground move clears pending input before reading a missing, foreign, or non-field scene");
        check(source_contract::Before(setSpeed, "m_fMaxSpeed =", "if (g_pCurrentScene && g_pCurrentScene->m_pMyHuman == this)") &&
            source_contract::Before(setSpeed, "if (g_pCurrentScene && g_pCurrentScene->m_pMyHuman == this)", "g_nMyHumanSpeed ="),
            "B09#23 the actor computes speed without a scene and updates the global speed only for the owner");
        const auto route = source_contract::Method(movement, "bool TMHuman::GetRoute(IVector2 vecTarget, int nCount, int bStop, bool groundMove)");
        for (int steps : {2, 3})
        {
            for (float speed : {4.0f, 5.0f, 6.0f, 7.0f})
            {
                constexpr unsigned int sentAt = 10000;
                const unsigned int stepTime = human_motion::UnitTime(speed);
                const unsigned int beforeEnd = sentAt + stepTime * steps - stepTime / 10;
                check(ground_route::MayReplan(true, 0.9f, true, true, false) &&
                    human_timer::Elapsed(beforeEnd, sentAt, client_send_cadence::GroundActionInterval) &&
                    client_send_cadence::Allows(beforeEnd, sentAt, true, true, false, false,
                        client_send_cadence::GroundActionInterval) &&
                    !client_send_cadence::Allows(beforeEnd, sentAt, true, true, false, false),
                    "ground retarget fits before a two- or three-step route ends at supported running speeds");
            }
        }
        check(source_contract::Before(route, "m_pendingMoveTarget.Set(", "BASE_GetRoute(") &&
            source_contract::Before(route, "if (!SendOneMessage(", "g_pCurrentScene->OnPacketEvent(MSG_Action_Opcode") &&
            updateGround.find("client_send_cadence::GroundActionInterval") != std::string::npos &&
            source_contract::Before(route, "groundMove ? client_send_cadence::GroundActionInterval",
                "SendOneMessage(reinterpret_cast<char*>(&stAction), sizeof(stAction), actionInterval)") &&
            source_contract::Before(route, "SendOneMessage(reinterpret_cast<char*>(&stAction), sizeof(stAction), actionInterval)",
                "if (groundMove) m_cOnlyMove = 0;"),
            "movement defers local prediction and stop application until send acceptance");
        const auto init = source_contract::Method(movement, "void TMHuman::InitPosition(float fX, float fY, float fZ)");
        const auto fieldInit = source_contract::Method(movement, "void TMHuman::InitFieldPosition(TMScene& scene, TMVector2 position)");
        check(source_contract::Before(fieldInit, "m_pendingMoveTarget.Clear();", "scene.TryActorHeight(") &&
            source_contract::Before(fieldInit, "ClearGroundMoveTarget();", "scene.TryActorHeight(") &&
            source_contract::Before(fieldInit, "if (m_waitingForGround)", "SetPosition("),
            "remote field resets clear the old route and require terrain before mesh placement");
        check(init.find("m_pendingMoveTarget.Clear();") != std::string::npos &&
            init.find("ClearGroundMoveTarget();") != std::string::npos,
            "teleport and authoritative position reset cancel old movement intent");
        const auto scene = source_contract::Method(ReadSource("internal/app/scenes/TMScene.cpp"), "TMScene::~TMScene()");
        const auto manager = source_contract::Method(ReadSource("internal/core/ObjectManager.cpp"), "ObjectManager::~ObjectManager()");
        check(source_contract::Lacks(scene, "CleanUp(") &&
            source_contract::Before(manager, "g_pCurrentScene = nullptr;", "SAFE_DELETE(m_pRoot);"),
            "scene destruction cannot reenter cleanup and shutdown clears the borrowed scene first");
        const auto container = ReadSource("internal/ui/SControlContainer.cpp");
        const auto destroy = source_contract::Method(container, "SControlContainer::~SControlContainer()");
        const auto discard = source_contract::Method(container, "void SControlContainer::DiscardFrameReferences()");
        const auto objectManager = ReadSource("internal/core/ObjectManager.cpp");
        const auto humanLookup = source_contract::Method(objectManager, "TMHuman* ObjectManager::GetHumanByID(unsigned int dwID)");
        const auto itemLookup = source_contract::Method(objectManager, "TMItem* ObjectManager::GetItemByID(unsigned int dwID)");
        check(source_contract::Before(humanLookup, "!g_pCurrentScene", "g_pCurrentScene->m_pHumanContainer") &&
            source_contract::Before(itemLookup, "!g_pCurrentScene", "g_pCurrentScene->m_pItemContainer"),
            "B06#04 typed lookups reject a missing scene before reading their roots");
        const auto lookup = source_contract::Method(objectManager, "TreeNode* FindLiveNode(TreeNode* root, unsigned int id)");
        check(lookup.find("tree_attachment::WalkTree(root,") != std::string::npos,
            "B06#04 a typed lookup cannot follow the root's sibling link");
        const auto transition = source_contract::Method(objectManager,
            "void ObjectManager::SetCurrentScene(TMScene* pScene)");
        check(discard.find("render_control_list::Discard(list)") != std::string::npos &&
            source_contract::Before(destroy, "DiscardFrameReferences();", "SAFE_DELETE(m_pControlRoot)") &&
            source_contract::Lacks(destroy, "SetFocused(") &&
            source_contract::Before(transition, "DiscardFrameReferences();", "g_pCurrentScene = pScene;"),
            "scene retirement detaches geometry and terminal disposal cannot read dead focus or draw nodes");
        const auto render = source_contract::Method(ReadSource("internal/app/scenes/NewApp.cpp"), "HRESULT NewApp::RenderScene()");
        check(render.find("clearControls([frameScene]") != std::string::npos,
            "frame cleanup retains its original scene until deferred retirement");
        const auto item = source_contract::Method(ReadSource("internal/game/entities/TMItem.cpp"), "TMItem::~TMItem()");
        const auto cursor = source_contract::Method(ReadSource("internal/ui/controls/SCursor.cpp"), "SCursor::~SCursor()");
        check(item.find("if (g_pCurrentScene &&") != std::string::npos &&
            cursor.find("g_pCurrentScene ? g_pCurrentScene->m_pControlContainer : nullptr") != std::string::npos,
            "item and pickup cursor teardown accept a cleared current scene");
    }
    return failures;
}
