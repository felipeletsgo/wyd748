#include "../internal/game/entities/GroundItemPresentation.h"
#include "../internal/game/entities/HumanMovementPolicy.h"
#include "../internal/game/entities/HumanPacketPolicy.h"
#include "../internal/game/entities/HumanVisualPolicy.h"
#include "../internal/game/entities/EntitySafetyPolicy.h"
#include "../internal/render/effects/core/EffectTiming.h"
#include "SourceMethod.h"
#include "TestFixturePath.h"
#include <algorithm>
#include <cctype>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <functional>
#include <iterator>
#include <set>
#include <string>
#include <windows.h>

namespace
{
std::string ReadRepositoryFile(const char* relative)
{
    return test_fixture::ReadText(relative);
}

std::string ReadClientSource(const char* relative)
{
    return ReadRepositoryFile((std::string("SOURCE/CLIENT/TMProject748/") + relative).c_str());
}

bool Contains(const std::string& text, const char* fragment)
{
    return !text.empty() && text.find(fragment) != std::string::npos;
}

// ---- ground items ---------------------------------------------------------

void GroundItemTests(const std::function<void(bool, const char*)>& check)
{
    using namespace ground_item_view;
    const auto plain = Refinement(0, 0);
    const auto crystal = Refinement(0, 4);
    const auto emerald = Refinement(7, 10);
    const auto signedDye = Refinement(2, 119);
    check(plain.texture == -1 && crystal.texture == 179 && crystal.selectSecondUv &&
        crystal.base == ColorOp::Modulate2x && crystal.overlay == ColorOp::Modulate,
        "Ground items retain the unrefined and grade-zero legend passes");
    check(emerald.texture == 173 && emerald.base == ColorOp::Modulate2x && emerald.overlay == ColorOp::SmoothAdd,
        "Ground refinement uses the DX11 blend and the matching legend texture");
    check(signedDye.texture == 315 && signedDye.base == ColorOp::DotProduct && signedDye.overlay == ColorOp::AddSigned,
        "Ground dyes retain their palette and signed overlay");

    // A16-01: the hover range keeps the former 18-cell boundary semantics.
    check(!IsOutsideTargetHoverRange(100, 100, 82.0f, 100.0f), "A16-01 hover range includes x = target - 18");
    check(IsOutsideTargetHoverRange(100, 100, 81.9f, 100.0f), "A16-01 hover range excludes x < target - 18");
    check(!IsOutsideTargetHoverRange(100, 100, 118.0f, 118.0f), "A16-01 hover range includes target + 18");
    check(IsOutsideTargetHoverRange(100, 100, 100.0f, 118.5f), "A16-01 hover range excludes y > target + 18");

    const auto item = ReadClientSource("internal/game/entities/TMItem.cpp");
    const auto frameMove = source_contract::MaskCpp(
        source_contract::Method(item, "int TMItem::FrameMove(unsigned int dwServerTime)"));
    check(!frameMove.empty() && frameMove.find("DeleteObject(") == std::string::npos,
        "A16-01 TMItem::FrameMove never deletes a server-visible item");
    check(Contains(frameMove, "ground_item_view::IsOutsideTargetHoverRange("),
        "A16-01 a distant movement target only clears the hover state");

    // A16-06: EF_HWORDCOIN * 256 + EF_LWORDCOIN, as WYD-Go computes it.
    check(CoinAmount(117, 48) == 30000, "A16-06 coin bundle 117/48 shows 30000");
    check(CoinAmount(0, 48) == 48 && CoinAmount(1, 0) == 256 && CoinAmount(255, 255) == 65535,
        "A16-06 coin amount keeps the high word");
    using ground_item_view::ItemGlow;
    using ground_item_view::RestingPose;
    using ground_item_view::TypeGlow;
    check(!ItemGlow(4143) && !ItemGlow(5136) && ItemGlow(3914)->color == 0 && ItemGlow(1744)->color == 0 &&
        ItemGlow(747)->nameColor == 0xFFFFAA00 && ItemGlow(4142)->color == 0xFF444488 && ItemGlow(4050)->color == 0xFF666644 &&
        ItemGlow(438)->color == 0xFF000066 && ItemGlow(439)->color == 0xFF660000 && ItemGlow(439)->scale == 1.4f,
        "dropped items keep their light, name color and size");
    check(TypeGlow(1, 1, false)->color == 0xFF000066 && TypeGlow(1, 1739, true)->color == 0xFFAA8888 &&
        TypeGlow(5, 1, false)->nameColor == 0xFFFFFFAA && !TypeGlow(6, 1, false) && !TypeGlow(0, 1, false),
        "the item type selects the light before the item number");
    check(RestingPose(1, 0, 0, 1, 1).quarterTurns == 1 && RestingPose(1, 4, 0, 1, 1).quarterTurns == 0 &&
        RestingPose(3198, 0, 0, 1, 1).quarterTurns == -1 && RestingPose(3443, 0, 0, 1, 1).height == -0.13f &&
        RestingPose(1701, 0, 0, 1, 405).quarterTurns == 0 && RestingPose(1744, 0, 0, 45, 1).height == 0.0f,
        "dropped items keep their turn and height");
    const auto initObject = source_contract::MaskCpp(source_contract::Method(item, "int TMItem::InitObject()"));
    check(Contains(initObject, "ground_item_view::CoinAmount(") &&
        initObject.find("unsigned char coin") == std::string::npos,
        "A16-06 the gold label no longer uses a byte accumulator");

    // A16-07: unattached special effect, replaced guild panel, member init.
    check(Contains(initObject, "if (m_pEffectSpecial && !m_pEffectSpecial->m_pTop)"),
        "A16-07 InitObject releases a special effect that no branch attached");
    const auto initItem = source_contract::MaskCpp(source_contract::Method(item, "void TMItem::InitItem(STRUCT_ITEM stItem)"));
    const auto panelRelease = initItem.find("SAFE_DELETE(m_stGuildMark.pGuildMark);");
    const auto panelCreate = initItem.find("new SPanel(");
    check(panelRelease != std::string::npos && panelCreate != std::string::npos && panelRelease < panelCreate,
        "A16-07 InitItem releases the previous guild panel before creating one");
    check(source_contract::Before(initItem, "if (!IsGroundItemDefinitionIndex(stItem.sIndex))", "m_stItem = stItem"),
        "B10#07 InitItem rejects a bad catalog index before replacing the item");
    check(source_contract::Before(initObject, "if (!IsGroundItemDefinitionIndex(m_stItem.sIndex))", "BASE_GetItemAbility(") &&
        source_contract::Before(initObject, "if (!IsGroundItemDefinitionIndex(m_stItem.sIndex))", "g_pItemList[m_stItem.sIndex]"),
        "B10#07 InitObject checks the catalog index before reading abilities or labels");
    check(source_contract::Before(initObject, "char label[sizeof(name) + 1]{}", "memcpy(label, name, sizeof(name))") &&
        source_contract::Before(initObject, "memcpy(label, name, sizeof(name))", "SetText(label, 0)") &&
        Contains(initObject, "std::snprintf(szValue, sizeof(szValue), g_pMessageStringTable[65], coin)"),
        "B10#07 item and coin labels use bounded, terminated buffers");
    const auto ctorStart = item.find("TMItem::TMItem()");
    const auto ctorEnd = item.find("TMItem::~TMItem()");
    check(ctorStart != std::string::npos && ctorEnd != std::string::npos &&
        item.substr(ctorStart, ctorEnd - ctorStart).find("m_Materials = {};") != std::string::npos,
        "A16-07 the constructor value-initializes the material");

    const auto render = source_contract::Method(item, "int TMItem::Render()");
    check(source_contract::Before(render, "!IsGroundItemDefinitionIndex(m_stItem.sIndex)", "g_pItemList[m_stItem.sIndex]"),
        "B10#07 Render checks the catalog index before reading the mesh definition");
    check(Contains(render, "DrawEffectMesh(*pMesh, world, style, *g_pDevice, dwColor[nMeshIndex - 737],"),
        "A16-08 ground ankhs supply the native color as a draw parameter");

    // A16-05 (ground item): show the mark only for the owning guild slot.
    const auto label = source_contract::MaskCpp(source_contract::Method(item, "void TMItem::LabelPosition()"));
    check(Contains(label, "RefreshGuildMarkLabel(") && label.find("nMarkIndex == -1") == std::string::npos,
        "A16-05 ground guild items compare the slot owner before showing a mark");
}

// ---- movement -------------------------------------------------------------

struct Cell
{
    float x;
    float y;
};

bool SameCell(const Cell& a, const Cell& b)
{
    return a.x == b.x && a.y == b.y;
}

// Mirrors GenerateRouteTable's layout: [0] start, then one cell per step,
// then the last cell repeated. Returns step count + 2.
int BuildTable(int x, int y, int dx, int dy, int steps, Cell (&table)[route_bridge::kRouteCells])
{
    Cell current{ static_cast<float>(x) + 0.5f, static_cast<float>(y) + 0.5f };
    table[0] = current;
    for (int i = 1; i < route_bridge::kRouteCells; ++i) {
        if (i <= steps)
            current = Cell{ current.x + static_cast<float>(dx), current.y + static_cast<float>(dy) };
        table[i] = current;
    }
    return steps + 2;
}

void MovementTests(const std::function<void(bool, const char*)>& check)
{
    using transition_gate::HasElapsed;
    // A15-09: wrap-safe transition gates.
    check(HasElapsed(0x10u, 0xFFF00000u, 6000), "A15-09 a stamp before the server-tick wrap opens the gate");
    check(HasElapsed(10u, 0u, 6000) && HasElapsed(0xFFFFFFF0u, 0u, 6000), "A15-09 an unset stamp never blocks");
    check(!HasElapsed(1000u + 5999u, 1000u, 6000), "A15-09 a fresh stamp blocks for 6000 ms");
    check(HasElapsed(1000u + 6000u, 1000u, 6000), "A15-09 the gate opens after 6000 ms");
    check(!HasElapsed(1000u, 1085u, 6000), "A15-09 a stamp slightly ahead after drift correction still blocks");
    check(!HasElapsed(5000u, 5000u, 6000), "A15-09 a stamp equal to now blocks");

    const auto movement = ReadClientSource("internal/game/entities/TMHumanMovement.cpp");
    const auto getRoute = source_contract::MaskCpp(
        source_contract::Method(movement, "bool TMHuman::GetRoute(IVector2 vecTarget, int nCount, int bStop, bool groundMove)"));
    check(!getRoute.empty() && getRoute.find("+ 6000") == std::string::npos &&
        Contains(getRoute, "transition_gate::HasElapsed(dwTime, pFScene->m_dwLastTeleport, 6000)"),
        "A15-09 GetRoute uses elapsed transition gates");

    // A15-06: keep the bridge route instead of an empty buffer.
    Cell route[route_bridge::kRouteCells]{};
    const int routeMax = BuildTable(20, 10, 1, 0, 8, route);   // (20,10) -> (28,10)
    Cell bridge[route_bridge::kRouteCells]{};
    const int join = 3;                                        // route cell (23,10)
    const int bridgeMax = BuildTable(23, 15, 0, -1, 5, bridge); // actor (23,15) -> (23,10)
    check(SameCell(bridge[bridgeMax - 2], route[join]), "A15-06 fixture bridge ends on the join cell");
    Cell out[route_bridge::kRouteCells + 1]{};
    const Cell guard{ -7.0f, -7.0f };
    out[route_bridge::kRouteCells] = guard;
    const int joinedMax = route_bridge::Compose(bridge, bridgeMax, route, join, routeMax, out);
    check(SameCell(out[0], bridge[0]), "A15-06 the joined route starts at the actor's cell, not at the join cell");
    bool bridgeKept = true;
    for (int i = 0; i <= 5; ++i)
        bridgeKept = bridgeKept && SameCell(out[i], bridge[i]);
    check(bridgeKept, "A15-06 every bridge step is kept");
    bool tailKept = true;
    for (int i = 5; i < route_bridge::kRouteCells; ++i)
        tailKept = tailKept && SameCell(out[i], route[(std::min)(i - 5 + join, route_bridge::kRouteCells - 1)]);
    check(tailKept, "A15-06 the server route tail follows the bridge");
    check(joinedMax == routeMax - join + 5, "A15-06 the max route index covers bridge and tail");
    check(SameCell(out[route_bridge::kRouteCells], guard), "A15-06 composition stays inside 48 cells");
    check(route_bridge::Compose(bridge, 1, route, join, routeMax, out) == 0 &&
        route_bridge::Compose(bridge, bridgeMax, route, route_bridge::kRouteCells, routeMax, out) == 0,
        "A15-06 invalid bridge or join indices are rejected");
    Cell longBridge[route_bridge::kRouteCells]{};
    const int longMax = BuildTable(0, 0, 1, 1, 46, longBridge);
    const int last = route_bridge::Compose(longBridge, longMax, route, 40, 47, out);
    check(last == route_bridge::kRouteCells - 1,
        "A15-06 the joined max index is clamped to the table");
    check(ground_route::NextWaypoint(0) == 1 &&
        SameCell(route[ground_route::NextWaypoint(routeMax - 2)], route[routeMax - 2]),
        "a short route advances to its next step and holds its padded endpoint");
    if (last == route_bridge::kRouteCells - 1) {
        const int arrival = ground_route::NextWaypoint(last);
        check(ground_route::NextWaypoint(last - 1) == last && arrival == last &&
            SameCell(out[arrival], out[last]) && !SameCell(out[arrival], out[0]),
            "a full route holds its endpoint instead of using the guard or route origin");
    }
    const auto frameMove = source_contract::Method(ReadClientSource("internal/game/entities/TMHuman.cpp"),
        "int TMHuman::FrameMove(unsigned int dwServerTime)");
    const auto onPacketMove = source_contract::Method(ReadClientSource("internal/game/entities/TMHumanPackets.cpp"),
        "int TMHuman::OnPacketMove(MSG_Action* pAction)");
    check(Contains(frameMove, "ground_route::NextWaypoint(nRouteIndex)") &&
        Contains(frameMove, "MoveTo(m_vecRouteBuffer[nextRouteIndex]);") &&
        Contains(frameMove, "m_vecRouteBuffer[nextRouteIndex] * fProgressRate") &&
        Contains(frameMove, "m_vecTargetPos.y)) : m_vecRouteBuffer[nextRouteIndex];") &&
        Contains(frameMove, "TryActorHeight(end, m_nClass == 50, fNext)") &&
        Contains(frameMove, "GroundGetMask(end)") &&
        Contains(frameMove, "vecNext = m_vecRouteBuffer[nextRouteIndex];") &&
        Contains(getRoute, "ground_route::NextWaypoint(m_nLastRouteIndex)") &&
        Contains(onPacketMove, "ground_route::NextWaypoint(m_nLastRouteIndex)"),
        "frame, terrain height, facing, arrival and replanning share the bounded successor");
    const auto change = source_contract::MaskCpp(source_contract::Method(movement,
        "int TMHuman::ChangeRouteBuffer(int nSX, int nSY, TMVector2* pRouteTable, int* pMaxRouteIndex)"));
    check(Contains(change, "GenerateRouteTable(nSX, nSY, szBridge, vecBridge, &nBridgeMaxIndex);") &&
        Contains(change, "route_bridge::Compose(") && Contains(change, "*pMaxRouteIndex = nMaxRouteIndex;"),
        "A15-06 ChangeRouteBuffer generates the kept bridge and updates the max index");
}

// ---- visuals --------------------------------------------------------------

struct FakeEffect
{
    int m_bShow = 0;
};

struct FakeAniRow
{
    unsigned int dwAniTable[afterimage_clip::kMotionColumns];
};

struct FakeGuildSlot
{
    int nGuild;
};

// Collects `m_pName` identifiers of statements `...->m_bShow = 0` in `body`.
void VisualTests(const std::function<void(bool, const char*)>& check)
{
    using namespace effect_visibility;
    // A15-05: the local player keeps its effects in Shadow; observers hide them.
    check(!HidesActorEffects(0, 1, true), "A15-05 local Shadow does not take the hidden early return");
    check(HidesActorEffects(0, 1, false), "A15-05 an observed Shadow actor still hides its effects");
    check(HidesActorEffects(1, 0, true) && !HidesActorEffects(0, 0, false), "A15-05 the hide affect still hides");
    check(HidesBuffEffects(1, 0) && HidesBuffEffects(0, 1) && !HidesBuffEffects(0, 0), "A15-04 buff toggle states");

    // A15-04: a hidden effect is shown again after the hide condition ends.
    FakeEffect effect;
    effect.m_bShow = 0;
    Show(&effect);
    Show(static_cast<FakeEffect*>(nullptr));
    check(effect.m_bShow == 1, "A15-04 Show restores m_bShow and ignores null members");

    const auto effects = ReadClientSource("internal/game/entities/TMHumanEffects.cpp");
    const auto stateEffects = source_contract::MaskCpp(
        source_contract::Method(effects, "void ForEachStateEffect(TMHuman& human, Action action)"));
    const auto buffEffects = source_contract::MaskCpp(
        source_contract::Method(effects, "void ForEachBuffEffect(TMHuman& human, Action action)"));
    const auto swings = source_contract::MaskCpp(
        source_contract::Method(effects, "void ClearSwings(TMHuman& human, bool hideWeapon)"));
    const auto hidden = source_contract::MaskCpp(
        source_contract::Method(effects, "void TMHuman::UpdateHiddenEffects()"));
    const auto frame = source_contract::MaskCpp(
        source_contract::Method(effects, "void TMHuman::FrameMoveEffect(unsigned int dwServerTime)"));
    const auto avatarBM = source_contract::MaskCpp(
        source_contract::Method(effects, "void TMHuman::FrameMoveEffect_AvatarBMaster()"));
    check(Contains(avatarBM, "afterimage_clip::FrameInterval(") &&
        !Contains(avatarBM, "m_dwFPS - 4 * i"), "B09#06 BM afterimages use a positive frame interval");
    bool positiveIntervals = true;
    for (unsigned int source = 0; source <= 256; ++source)
        for (unsigned int layer = 0; layer < 6; ++layer)
        {
            const auto expected = (std::max)(1, static_cast<int>(source) - 4 * static_cast<int>(layer));
            positiveIntervals &= afterimage_clip::FrameInterval(source, 4 * layer) == static_cast<unsigned int>(expected);
        }
    check(positiveIntervals, "B09#06 all six BM layers retain positive frame intervals and valid cadence");
    check(Contains(frame, "effect_timing::DeadlinePassed(dwServerTime, m_stEffectEvent.deadline)") &&
        Contains(frame, "human_timer::Elapsed(dwServerTime, m_dwAvatarEffTime, 1250)"),
        "B09#07 delayed casts and avatar visuals use wrap-aware intervals");
    using effect_timing::DeadlinePassed;
    std::optional<unsigned int> deadline = 0xFFFFFF38u + 200u;
    check(!DeadlinePassed(1u, std::nullopt) && !DeadlinePassed(0xFFFFFFFFu, deadline) &&
        !DeadlinePassed(0u, deadline) && DeadlinePassed(1u, deadline),
        "B09#07 a real tick zero deadline waits through the exact boundary");
    *deadline += 120u;
    check(!DeadlinePassed(119u, deadline) && !DeadlinePassed(120u, deadline) && DeadlinePassed(121u, deadline) &&
        DeadlinePassed(1u, 0xFFFFFFFFu), "B09#07 follow-up delays and pre-wrap deadlines remain ordered");
    check(!human_timer::Elapsed(0xFFFFFFFFu, 0xFFFFFFF0u, 1250) &&
        !human_timer::Elapsed(1234u, 0xFFFFFFF0u, 1250) && human_timer::Elapsed(1235u, 0xFFFFFFF0u, 1250),
        "B09#07 avatar completion waits the full 1250 milliseconds across a wrap");
    check(source_contract::Before(buffEffects, "if (human.m_pSoul[i])", "action(human.m_pSoul[i]->m_pBillBoard);") &&
        source_contract::Before(swings, "if (!human.m_pSkinMesh)", "human.m_pSkinMesh->m_pSwingEffect") &&
        source_contract::Before(swings, "if (!swing)", "swing->m_nHandEffect = 0;") &&
        effects.find("if (effect)\n        effect->m_bShow = 0;") != std::string::npos,
        "B09#08 actor hide tolerates missing soul billboards and body skins");
    const auto skinFrame = source_contract::Method(ReadClientSource("internal/render/effects/core/TMEffectSkinMesh.cpp"),
        "int TMEffectSkinMesh::FrameMove(unsigned int dwServerTime)");
    check(source_contract::Before(skinFrame, "if (!m_pSkinMesh)", "m_pSkinMesh->m_dwFPS = interval") &&
        source_contract::Before(skinFrame, "if (!m_pSkinMesh)", "m_pSkinMesh->SetAnimation(g_MobAniTable") &&
        Contains(skinFrame, "SpawnFollowUp();") && Contains(skinFrame, "setActorAnimation(2, 5);"),
        "B09#08 a meshless skin effect skips animation and keeps its follow-up path");
    const auto buffBlockStart = frame.find("if (buffsHidden)");
    const auto buffBlockEnd = frame.find("if (effect_timing::DeadlinePassed(", buffBlockStart);
    // One list drives both directions, so a hidden member is always restored.
    bool listed = !stateEffects.empty() && !buffEffects.empty();
    for (const char* name : { "m_pRescue", "m_pCancelation", "m_pShadow", "m_pHuntersVision", "m_pOverExp",
        "m_pBraveOverExp", "m_pbomb", "m_pLifeDrain", "m_pEyeFire[i]", "m_pEyeFire2[i]", "m_pRotateBone[i]", "m_pImmunity[i]" })
        listed &= Contains(stateEffects, (std::string("action(human.") + name + ");").c_str());
    for (const char* name : { "m_pMagicShield", "m_pEleStream", "m_pEleStream2", "m_pAurora", "m_pSkillAmp",
        "m_pCriticalArmor", "m_pLightenStorm[i]", "m_pSoul[i]" })
        listed &= Contains(buffEffects, (std::string("action(human.") + name + ");").c_str());
    check(listed, "A15-04 the shared lists name every persistent effect of an actor");
    check(Contains(hidden, "ForEachStateEffect(*this, kHide);") && Contains(hidden, "ForEachBuffEffect(*this, kHide);") &&
        Contains(hidden, "ClearSwings(*this, true);"), "A15-04 a hidden actor hides both lists");
    check(source_contract::InOrder(buffBlockStart, frame.find("ForEachBuffEffect(*this, kHide);")) &&
        source_contract::InOrder(frame.find("ForEachBuffEffect(*this, kHide);"), frame.find("ForEachBuffEffect(*this, kShow);")) &&
        source_contract::InOrder(frame.find("ForEachBuffEffect(*this, kShow);"), buffBlockEnd),
        "A15-04 buff effects return only while the Effects toggles show them");
    using familiar_visual::Find;
    check(!Find(0) && !Find(754) && !Find(3909) && !Find(3910) && !Find(3917) && !Find(4061) &&
        Find(753)->skinMesh == 20 && Find(753)->motion == 7 && !Find(753)->bright && Find(769)->scale == 1.2f &&
        Find(1726)->mesh == 2 && Find(3900)->skin == 0 && Find(3904)->skin == 1 && Find(3908)->skin == 2 &&
        Find(3913)->skin == 0 && Find(3914)->skin == 3 && Find(3916)->skin == 4 && Find(4060)->skin == 1 &&
        Find(4060)->level == 6, "each familiar item keeps its native model, skin and motion");
    const auto actorGate = frame.find("effect_visibility::HidesActorEffects(m_cHide, m_cShadow, g_pCurrentScene->m_pMyHuman == this)");
    const auto restoreCall = frame.find("ForEachStateEffect(*this, kShow);");
    const auto shadowPlane = frame.find("if (m_cShadow == 1 && g_pCurrentScene->m_pMyHuman == this)");
    check(source_contract::InOrder(actorGate, restoreCall) && source_contract::InOrder(restoreCall, buffBlockStart) &&
        source_contract::InOrder(buffBlockStart, shadowPlane),
        "A15-04/A15-05 gate, restore, buff hide and local Shadow plane are ordered");

    // A15-07 / A16-13: after-image clips follow SetAnimation.
    static FakeAniRow table[afterimage_clip::kAnimationTypes]{};
    static short humanArray[afterimage_clip::kHumanSkins][afterimage_clip::kAnimationTypes][afterimage_clip::kMotionColumns]{};
    for (int skin = 0; skin < afterimage_clip::kAnimationTypes; ++skin)
        for (int column = 0; column < afterimage_clip::kMotionColumns; ++column)
            table[skin].dwAniTable[column] = static_cast<unsigned int>((skin * 7 + column) % afterimage_clip::kMotionColumns);
    for (int skin = 0; skin < afterimage_clip::kHumanSkins; ++skin)
        for (int weapon = 0; weapon < afterimage_clip::kAnimationTypes; ++weapon)
            for (int motion = 0; motion < afterimage_clip::kMotionColumns; ++motion)
                humanArray[skin][weapon][motion] = static_cast<short>(1000 + skin * 100 + motion);
    bool matchesSetAnimation = true;
    for (int skin = 0; skin < afterimage_clip::kAnimationTypes; ++skin) {
        const int column = 2;
        const auto value = static_cast<int>(table[skin].dwAniTable[column]);
        // Unmounted skins 0..5 use their weapon bank.
        const int expected = skin < 6 ? 1000 + skin * 100 + value : value;
        matchesSetAnimation = matchesSetAnimation &&
            afterimage_clip::Body(table, humanArray, skin, 4, column) == expected;
    }
    check(matchesSetAnimation, "A15-07 every skin 0..59 selects the SetAnimation clip");
    humanArray[3][1][table[3].dwAniTable[2]] = 19;
    check(afterimage_clip::Body(table, humanArray, 3, 1, 2) == 19 &&
        afterimage_clip::Body(table, humanArray, 3, 1, 30) == static_cast<int>(table[3].dwAniTable[30]),
        "wolf and bear keep the unmounted weapon bank and mounted absolute cut");
    check(afterimage_clip::Body(table, humanArray, 8, 4, 2) == static_cast<int>(table[8].dwAniTable[2]),
        "A15-07 skin 8 (Astaroth) no longer indexes past the 6-row human array");
    check(afterimage_clip::Body(table, humanArray, 60, 4, 2) == 0 && afterimage_clip::Body(table, humanArray, 0, 4, 56) == 0 &&
        afterimage_clip::Body(table, humanArray, 0, 60, 2) == 0 && afterimage_clip::Body(table, humanArray, -1, 0, 0) == 0,
        "A15-07 skin, column and weapon outside the tables yield clip 0");
    table[1].dwAniTable[5] = 56;
    check(afterimage_clip::Body(table, humanArray, 1, 0, 5) == 0, "A15-07 a table value outside the human array yields clip 0");
    check(afterimage_clip::Mount(table, 20, 3) == static_cast<int>(table[20].dwAniTable[3]) &&
        afterimage_clip::Mount(table, 60, 3) == 0, "A16-13 mount after-images use the mount table value");
    const auto event = source_contract::Method(effects,
        "void TMHuman::PlayEffectEvent(unsigned int dwServerTime, TMFieldScene* pScene)");
    const auto skill88 = event.find("sEffectIndex == 88 && m_pSkinMesh");
    const auto skill89 = event.find("sEffectIndex == 89 && m_pSkinMesh", skill88);
    const auto snick = skill88 != std::string::npos && skill89 != std::string::npos
        ? event.substr(skill88, skill89 - skill88) : std::string{};
    check(Contains(snick, "m_cMount > 0 ? m_pMount : nullptr") && Contains(snick, "if (mount)") &&
        Contains(snick, "m_nSkinMeshType = m_nMountSkinMeshType;") &&
        Contains(snick, "mount ? mount->m_nAniIndex : afterimage_clip::Body(") &&
        Contains(snick, "mount ? mount->m_dwFPS : m_pSkinMesh->m_dwFPS") &&
        Contains(snick, "m_pSkinMesh->SetAnimation(clip);") && Contains(snick, "m_pSkinMesh->m_dwFPS = frameInterval;"),
        "effect 88 uses the mount's selected animation and frame interval only with the mount mesh");
    const auto packets = ReadClientSource("internal/game/entities/TMHumanPackets.cpp");
    check(!effects.empty() && !packets.empty() &&
        source_contract::MaskCpp(effects).find("m_sAnimationArray[") == std::string::npos &&
        source_contract::MaskCpp(packets).find("m_sAnimationArray[") == std::string::npos,
        "A15-07 no after-image site indexes m_sAnimationArray directly");

    // A15-10: unmapped selectors leave the mount unchanged.
    const auto mounts = ReadClientSource("internal/game/entities/TMHumanMounts.cpp");
    const auto costume = source_contract::Method(mounts, "void TMHuman::SetMountCostume(unsigned int index)");
    bool agrees = true;
    unsigned int matched = 0;
    for (unsigned int index = 0; index < 256; ++index)
    {
        const bool expected = (index >= 11 && index <= 53) || (index >= 56 && index <= 62) ||
            (index >= 70 && index <= 73) || (index >= 91 && index <= 118);
        const auto* visual = mount_costume::FindVisual(index);
        agrees = agrees && (visual != nullptr) == expected;
        if (visual)
            ++matched;
    }
    check(agrees && matched == std::size(mount_costume::kVisuals),
        "A15-10 the legacy byte selector has the original mapping with unique keys");
    const auto costumeCode = source_contract::MaskCpp(costume);
    check(source_contract::Before(costumeCode, "if (!visual || (m_stScore.Merchant & 2))", "m_bImportedMountVisual = true"),
        "A15-10 unsupported selectors and merchant bodies keep their current visual");
    const auto* carnival = mount_costume::FindVisual(41);
    const std::array<unsigned char, 3> glow{13, 13, 13};
    check(carnival && carnival->meshType == 31 && carnival->scale == 1.0f &&
        carnival->meshes == std::array<short, 3>{} && carnival->skins == std::array<short, 3>{} &&
        carnival->sanc == glow && carnival->previousSanc == glow,
        "B09#22 legacy Carnival Mount uses the imported item's base horse fallback");
    const auto* selector21 = mount_costume::FindVisual(21);
    check(selector21 && selector21->sanc == std::array<unsigned char, 3>{} && selector21->previousSanc == glow,
        "B09#22 legacy selector 21 retains independent current and previous refinement");
    const auto* selector44 = mount_costume::FindVisual(44);
    check(selector44 && selector44->fourthMesh == 1 && carnival && !carnival->fourthMesh &&
        source_contract::Before(costumeCode, "if (visual->fourthMesh)", "m_stMountLook.Mesh3 = *visual->fourthMesh"),
        "B09#22 legacy selector 44 retains its fourth mesh and other selectors leave the slot alone");

    // A15-13: the field-scene member is read after the scene-type test.
    const auto updateMount = source_contract::MaskCpp(source_contract::Method(mounts, "void TMHuman::UpdateMount()"));
    const auto flightMount = source_contract::MaskCpp(source_contract::Method(mounts, "bool TMHuman::UsesAirMoveMountVisual() const"));
    check(updateMount.find("if (UsesAirMoveMountVisual())") != std::string::npos &&
        source_contract::InOrder(flightMount.find("ESCENE_TYPE::ESCENE_FIELD"), flightMount.find("->m_bAirMove")),
        "A15-13 UpdateMount tests owner and scene type before reading m_bAirMove");
    check(updateMount.find("ApplyMountScale();") != std::string::npos &&
        source_contract::MaskCpp(source_contract::Method(
            ReadClientSource("internal/game/entities/TMHuman.cpp"), "void TMHuman::UpdateScore()")).find("ApplyMountScale();") != std::string::npos,
        "a CON change updates the size of a mounted player");
    check(source_contract::Before(updateMount, "if (m_pSkinMesh)", "m_pSkinMesh->SetVecMantua(") &&
        source_contract::Before(updateMount, "m_pSkinMesh->SetVecMantua(", "m_pMount->RestoreDeviceObjects()"),
        "B09#09 mount setup guards the rider cape placement and restores the mount afterward");

    // A16-05: guild-mark slot range and ownership.
    FakeGuildSlot slots[guild_mark_label::kSlots]{};
    slots[0].nGuild = 10 + (1 << 16);
    slots[63].nGuild = 10 + (1 << 16);
    slots[5].nGuild = 12 + (2 << 16);
    check(guild_mark_label::Shows(slots, 0, 10, 1) && guild_mark_label::Shows(slots, 63, 10, 1),
        "A16-05 indices 0 and 63 show the owning guild's mark");
    check(!guild_mark_label::Shows(slots, -1, 10, 1) && !guild_mark_label::Shows(slots, 64, 10, 1) &&
        !guild_mark_label::Shows(slots, 65, 10, 1), "A16-05 indices -1, 64 and 65 are hidden");
    check(guild_mark_label::Shows(slots, 5, 12, 2) && !guild_mark_label::Shows(slots, 5, 12, 1), "A16-05 the channel is part of the key");
    slots[5].nGuild = 99 + (2 << 16);
    check(!guild_mark_label::Shows(slots, 5, 12, 2), "A16-05 a reused slot hides another guild's mark");
    const auto ui = ReadClientSource("internal/game/entities/TMHumanUI.cpp");
    const auto label = source_contract::Method(ui, "void TMHuman::LabelPosition(bool commonMesh)");
    const auto bars = source_contract::Method(ui, "void TMHuman::PlaceBars(bool commonMesh, float centerX, float y)");
    const auto labelVisibility = source_contract::Method(ui,
        "void TMHuman::FinishLabelVisibility(TMFieldScene& scene, bool targetMob)");
    const auto social = ReadClientSource("internal/app/scenes/TMFieldSceneSocial.cpp");
    const auto refreshMark = source_contract::Method(social,
        "void TMFieldScene::RefreshGuildMarkLabel(stGuildMarkInfo& mark, bool visible)");
    const auto bindMark = source_contract::Method(social, "int TMFieldScene::Guildmark_Create(stGuildMarkInfo* pMark)");
    check(source_contract::Before(label, "ShowLabel(scene, commonMesh, x, y);", "FinishLabelVisibility(scene, target);") &&
        Contains(labelVisibility, "RefreshGuildMarkLabel(") &&
        Contains(refreshMark, "Guildmark_Create(&mark)") && Contains(bindMark, "guild_mark_label::Shows("),
        "A16-05 both label paths refresh through the bounded owner test");
    const auto humanFrame = source_contract::MaskCpp(source_contract::Method(
        ReadClientSource("internal/game/entities/TMHuman.cpp"), "int TMHuman::FrameMove(unsigned int dwServerTime)"));
    check(source_contract::Before(humanFrame, "if (IsHiddenFromObserver())", "else if (m_dwStartChatMsgTime &&"),
        "B09#16 hidden actors cannot reopen overhead chat during the frame update");
    check(Contains(bars, "m_pProgressBar->SetRealPos(barX, hpY)") &&
        Contains(bars, "m_pProgressBar1->SetRealPos(barX, hpY - mpHeight)"),
        "B09#16 common mesh HP and MP have separate anchors");
    const auto chat = source_contract::MaskCpp(source_contract::Method(ui,
        "void TMHuman::SetChatMessage(const char* szString)"));
    check(source_contract::Before(chat, "!szString || !m_pChatMsg || !g_pTimerManager", "m_dwStartChatMsgTime =") &&
        source_contract::Before(chat, "m_pNameLabel ? m_pNameLabel->GetText() : nullptr", "name = m_szName;") &&
        source_contract::Before(chat, "_snprintf_s(temp, _TRUNCATE,", "m_pChatMsg->SetText(temp, 0)"),
        "B09#17 overhead chat bounds its text and does not need the name label");
    const auto physicalCombat = ReadClientSource("internal/game/entities/TMHumanCombat.cpp");
    const auto moveAttack = source_contract::Method(physicalCombat, "void TMHuman::MoveAttack(TMHuman* pTarget)");
    const auto autoAttack = source_contract::Method(physicalCombat, "int TMHuman::MAutoAttack(TMHuman* pTarget, int mode)");
    check(source_contract::Before(moveAttack, "FindPhysicalApproach(", "if (!approach)") &&
        source_contract::Before(autoAttack, "FindPhysicalApproach(", "if (!approach)") &&
        source_contract::Before(moveAttack, "if (!pFocused)", "pFocused->m_cMantua") &&
        source_contract::Before(autoAttack, "if (!pFocused)", "pFocused->m_cMantua"),
        "B09#18 both physical attack paths require an owner and reject an invalid approach");
    const auto score = source_contract::MaskCpp(source_contract::Method(packets,
        "int TMHuman::OnPacketUpdateScore(MSG_STANDARD* pStd)"));
    const auto guildName = source_contract::MaskCpp(source_contract::Method(ui,
        "void TMHuman::UpdateGuildName()"));
    const auto guardsGuildMark = [](const std::string& method) {
        return source_contract::Before(method, "if (m_stGuildMark.pGuildMark)",
            "m_stGuildMark.pGuildMark->SetVisible(0)") &&
            source_contract::Before(method, "(!m_pAutoTradeDesc || !m_pAutoTradeDesc->IsVisible())",
                "->Guildmark_Create(&m_stGuildMark)");
    };
    check(guardsGuildMark(score) && guardsGuildMark(guildName) &&
        source_contract::Before(guildName, "ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>"),
        "B09#12 guild refreshes retain guild state with absent mark or shop controls");
    // A16-12: localized challenge-mode captions.
    char mode[64]{};
    challenge_label::Format("Todos:Todos", 3, mode);
    check(std::strcmp(mode, "Todos:Todos") == 0, "A16-12 the PT caption is used for All : All");
    challenge_label::Format("1_:_1", 0, mode);
    check(std::strcmp(mode, "1 : 1") == 0, "A16-12 underscores render as spaces");
    challenge_label::Format("", 3, mode);
    check(std::strcmp(mode, "All : All") == 0, "A16-12 an empty caption falls back to English");
    challenge_label::Format(nullptr, 6, mode);
    check(std::strcmp(mode, "10 : 10") == 0, "A16-12 a missing caption falls back by mode");
    char shortBuffer[4]{};
    challenge_label::Format("All:All", 3, shortBuffer);
    check(std::strcmp(shortBuffer, "All") == 0, "A16-12 the caption is truncated to the buffer");
    bool localized = true;
    for (const char* language : { "EN", "PT" }) {
        const auto strings = ReadRepositoryFile((std::string("SOURCE/CLIENT/client748/") + language + "/UI/UIString.txt").c_str());
        for (int row = challenge_label::kFirstUIString; row < challenge_label::kFirstUIString + 4; ++row) {
            const auto key = "\n" + std::to_string(row) + "\t";
            const auto at = strings.find(key);
            localized = localized && at != std::string::npos && strings.size() > at + key.size() &&
                strings[at + key.size()] != '\n';
        }
    }
    check(localized, "A16-12 EN and PT UIString provide rows 64..67");
    const auto ranking = source_contract::MaskCpp(
        source_contract::Method(packets, "int TMHuman::OnPacketReqRanking(MSG_STANDARDPARM2* pStd)"));
    check(Contains(ranking, "challenge_label::Format(g_UIString[challenge_label::kFirstUIString + challengeMode]") &&
        ranking.find("\"All : All\"") == std::string::npos, "A16-12 OnPacketReqRanking uses the localized captions");
    check(source_contract::Before(ranking, "GetSceneType() != ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>"),
        "A16-09 OnPacketReqRanking tests the scene type before the cast");

    // A15-12: remote visuals use the actor's own state.
    const auto play = source_contract::MaskCpp(
        source_contract::Method(effects, "void TMHuman::PlayEffectEvent(unsigned int dwServerTime, TMFieldScene* pScene)"));
    check(Contains(play, "if (m_sLeftIndex == 1010)") && play.find("m_stMobData.Equip[6]") == std::string::npos &&
        play.find("m_stEffectEvent.sEffectLevel = 99") == std::string::npos,
        "A15-12 arrow level 99 comes from the archer's own left hand");
    const auto targetGhost = source_contract::Method(effects, "void AddTargetGhost(const TMHuman& target, unsigned int life, int motion)");
    check(Contains(play, "AddTargetGhost(*m_stEffectEvent.pTarget, 3000, 1);") &&
        Contains(play, "AddTargetGhost(*m_stEffectEvent.pTarget, 1500, 9);") &&
        Contains(targetGhost, "target.m_cMount > 0 && target.m_pMount;"),
        "A15-12 effects 20 and 31 animate the target after-image by the target's mount");
    check(Contains(frame, "new TMSkillSlowSlash(vec, vec, 1, this)") &&
        frame.find("TMSkillSlowSlash(vec, vec, 1, m_stEffectEvent.pTarget)") == std::string::npos,
        "A15-12 Waste follows its owner");
}

// ---- packets --------------------------------------------------------------

void PacketTests(const std::function<void(bool, const char*)>& check)
{
    using illusion_mana::Apply;
    // A16-02: remote casters never change the local MP; the local cost saturates.
    bool remoteUnchanged = true;
    for (const unsigned int mp : { 0u, 44u, 45u, 1000u })
        remoteUnchanged = remoteUnchanged && Apply(mp, 45, false) == mp;
    check(remoteUnchanged, "A16-02 an observed Illusion leaves the local MP unchanged");
    check(Apply(0u, 45, true) == 0u && Apply(44u, 45, true) == 0u && Apply(45u, 45, true) == 0u &&
        Apply(1000u, 45, true) == 955u, "A16-02 the local caster's MP saturates at zero");
    check(Apply(30u, 0, true) == 30u && Apply(30u, -5, true) == 30u, "A16-02 a non-positive cost changes nothing");
    const auto packets = ReadClientSource("internal/game/entities/TMHumanPackets.cpp");
    const auto illusion = source_contract::MaskCpp(
        source_contract::Method(packets, "int TMHuman::OnPacketIllusion(MSG_STANDARD* pStd)"));
    check(Contains(illusion, "illusion_mana::Apply(") && illusion.find("CurMP -=") == std::string::npos,
        "A16-02 OnPacketIllusion uses the owner-checked mana rule");
    const auto action = source_contract::MaskCpp(source_contract::Method(packets,
        "int TMHuman::OnPacketEvent(unsigned int dwCode, char* buf)"));
    const auto rejectedAction = action.find("return 1;", action.find("pAction->TargetX >= worldSide"));
    check(source_contract::InOrder(rejectedAction, action.find("IsRouteCorrectionAction(")),
        "B09#13 an action destination outside the world is consumed before dispatch");
    check(source_contract::Before(illusion, "GetSceneType() != ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>") &&
        source_contract::Before(illusion, "if (showIllusion)", "illusion_mana::Apply(") &&
        source_contract::Before(illusion, "if (showIllusion && pScene->m_pEffectContainer)", "new TMEffectSkinMesh") &&
        Contains(illusion, "pScene->Warp();"), "B09#13 scene and effect availability gate Illusion presentation only");
    const auto affect = source_contract::MaskCpp(source_contract::Method(packets,
        "int TMHuman::OnPacketUpdateAffect(MSG_STANDARD* pStd)"));
    check(Contains(affect, "human_timer::Elapsed(dwServerTime, *pFScene->m_dwEventTime, 3600000)") &&
        !Contains(affect, "pFScene->m_dwEventTime + 3600000"),
        "B09#13 the event date refresh uses elapsed time and can retain tick zero");
    const auto visualEffect = source_contract::MaskCpp(source_contract::Method(packets,
        "int TMHuman::OnPacketVisualEffect(MSG_STANDARD* pStd)"));
    check(source_contract::Before(visualEffect, "GetSceneType() != ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>") &&
        source_contract::Before(visualEffect, "if (!pScene->m_pEffectContainer)", "new TMEffectMesh"),
        "B09#13 standalone field visuals require a field scene and effect container");
    const auto whisper = source_contract::MaskCpp(source_contract::Method(packets,
        "int TMHuman::OnPacketMessageWhisper(MSG_MessageWhisper* pMsg)"));
    check(!Contains(whisper, "strlen(pMsg->MobName) +") &&
        source_contract::Before(whisper, "chat_rows::CutAt(", "chat_rows::Add(pChatList, head, tail,"),
        "B09#14 formatted whispers split once and publish a nonempty tail");

    // A16-10: selection-cache writes are bounded.
    check(!selection_slot::IsValid(-1) && selection_slot::IsValid(0) && selection_slot::IsValid(3) &&
        !selection_slot::IsValid(4), "A16-10 only slots 0..3 index the selection cache");
    const auto code = source_contract::MaskCpp(packets);
    bool guarded = !code.empty();
    std::size_t writes = 0;
    const std::string slotIndex = "[g_pObjectManager->m_cCharacterSlot]";
    for (std::size_t at = 0; (at = code.find(slotIndex, at)) != std::string::npos; at += slotIndex.size()) {
        ++writes;
        const auto lineStart = code.rfind('\n', at);
        const auto previousStart = code.rfind('\n', lineStart - 1);
        const auto previous = code.substr(previousStart + 1, lineStart - previousStart - 1);
        guarded = guarded && previous.find("selection_slot::IsValid(g_pObjectManager->m_cCharacterSlot)") != std::string::npos;
    }
    check(guarded && writes == 2, "A16-10 every selection-cache write by the selected slot is guarded");

    // A16-04: whole-cache restore and guarded mount angle.
    const auto score = source_contract::MaskCpp(
        source_contract::Method(packets, "int TMHuman::OnPacketUpdateScore(MSG_STANDARD* pStd)"));
    check(Contains(score, "m_stSancInfo = m_stOldSancInfo;") && Contains(score, "m_stMountSanc = m_stOldMountSanc;") &&
        score.find("m_stSancInfo.Sanc0 = m_stOldSancInfo.Sanc0") == std::string::npos &&
        score.find("m_stMountSanc.Sanc0 = m_stOldMountSanc.Sanc0") == std::string::npos,
        "A16-04 shadow end restores all 16 bytes of the sanc and mount caches");
    const auto angle = score.find("m_vOldAngle = m_pMount->m_vAngle;");
    check(angle != std::string::npos && score.rfind("if (bHadMount)", angle) != std::string::npos &&
        Contains(score, "if (bHadMount && m_pMount)"), "A16-04 the mount angle is read and restored only with a mount");

    // A16-09: field members are read after the scene type test.
    const auto remove = source_contract::MaskCpp(
        source_contract::Method(packets, "int TMHuman::OnPacketRemoveMob(MSG_STANDARD* pStd)"));
    check(source_contract::Before(remove, "ESCENE_TYPE::ESCENE_FIELD", "m_pPGTOver"),
        "A16-09 OnPacketRemoveMob tests the field scene before its members");
    check(source_contract::Before(remove, "ESCENE_TYPE::ESCENE_FIELD", "static_cast<TMFieldScene*>") &&
        source_contract::Before(remove, "ProjectPartyMember(m_dwID, this", "if (removeType == silentRemoval)") &&
        remove.find("pPartyList->Empty()") == std::string::npos,
        "B09#13 actor removal preserves the roster before the local actor exists");
    const auto render = ReadClientSource("internal/game/entities/TMHumanRender.cpp");
    const auto ui = ReadClientSource("internal/game/entities/TMHumanUI.cpp");
    const auto hover = source_contract::MaskCpp(source_contract::Method(ui, "int TMHuman::IsMouseOver()"));
    check(source_contract::Before(hover, "const bool wasMouseOver", "m_bMouseOver = 1;") &&
        Contains(hover, "!wasMouseOver && bMouseOver && g_pCurrentScene->m_pMouseOverHuman == this") &&
        Contains(hover, "pSoundData && !pSoundData->IsSoundPlaying()") &&
        Contains(hover, "pOldOverHuman->m_dwID >= 1000"),
        "B09#15 hover picks the entry sound once and includes the first summon ID");
    check(!render.empty() && !ui.empty() &&
        source_contract::MaskCpp(render).find("&& !g_pCurrentScene->m_pMyHuman->m_JewelGlasses") == std::string::npos &&
        source_contract::MaskCpp(ui).find("&& !g_pCurrentScene->m_pMyHuman->m_JewelGlasses") == std::string::npos &&
        source_contract::MaskCpp(ui).find("\n        !pFScene->m_pMyHuman->m_JewelGlasses") == std::string::npos,
        "A16-09 Shadow visibility tests a missing local human before its glasses");
    check(Contains(render, "(pFocused && m_usGuild == pFocused->m_usGuild)") &&
        Contains(render, "== 15 && pFocused && pFocused->m_cMantua"),
        "A16-09 SetColorMaterial tests the camera focus before reading it");
    check(Contains(ui, "if (pFScene->m_pMiniMapPanel)") && Contains(ui, "m_stGuildMark.nGuild = m_usGuild & 0xFFF;"),
        "A16-09/A16-13 minimap owner test and the guild mask");
}
}

int RunHumanStateSafetyTests(int& checks)
{
    int failures = 0;
    const std::function<void(bool, const char*)> check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };
    GroundItemTests(check);
    MovementTests(check);
    VisualTests(check);
    PacketTests(check);
    return failures;
}
