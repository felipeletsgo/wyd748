#include "../internal/application/AttackVisualTiming.h"
#include "../internal/application/SkillTargetRules.h"
#include "SourceMethod.h"
#include "../internal/core/CameraInput.h"
#include "../internal/game/entities/BerielAuraPolicy.h"
#include "../internal/ui/controls/ScrollbarLayout.h"
#include "TestFixturePath.h"

#include <algorithm>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

namespace {
std::string ReadClientSource(const char* relative)
{
    return test_fixture::ReadClientSource(relative);
}
}

// Field input, scrollbar geometry, camera zoom and the BerialGuard aura.
int RunFieldViewContractTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL field view: %s\n", message);
        }
    };

    // Explicit project choice: 1-0 selects skills instead of native F1-F10.
    // Native FUN_00454763 still establishes visible-list page scrolling.
    const auto fieldInput = ReadClientSource("internal/app/scenes/TMFieldSceneInput.cpp");
    const auto keydown = source_contract::Method(fieldInput,
        "int TMFieldScene::OnKeyDownEvent(unsigned int iKeyCode)");
    check(!keydown.empty() && keydown.find("VK_F10") == std::string::npos &&
        keydown.find("VK_F1 &&") == std::string::npos &&
        keydown.find("SelectShortSkill(slot)") == std::string::npos,
        "F1-F10 no longer select or assign skills");
    const auto fieldScene = ReadClientSource("internal/app/scenes/TMFieldScene.cpp");
    const auto characters = source_contract::Method(fieldScene,
        "int TMFieldScene::OnCharEvent(char iCharCode, int lParam)");
    check(source_contract::InOrder(characters.find("TMScene::OnCharEvent(iCharCode, lParam)"),
        characters.find("OnKeySkill(iCharCode, lParam)")) &&
        source_contract::InOrder(characters.find("OnKeySkill(iCharCode, lParam)"),
        characters.find("OnKeyShortSkill(iCharCode, lParam)")),
        "focused text input precedes assignment and number-key selection");
    const auto assignment = source_contract::Method(fieldInput,
        "int TMFieldScene::OnKeySkill(char iCharCode, int lParam)");
    check(assignment.find("if (!m_pSkillPanel || !g_pCursor)") != std::string::npos &&
        assignment.find("if (!m_pSkillPanel->IsVisible())") != std::string::npos &&
        assignment.find("case '!':") != std::string::npos &&
        assignment.find("case ')':") != std::string::npos,
        "Shift+1-0 retains hovered assignment in the visible skill panel");
    const auto beltSelection = source_contract::Method(fieldInput,
        "int TMFieldScene::SelectShortSkill(int slot)");
    const auto selectedDamage = source_contract::Method(fieldInput,
        "void TMFieldScene::RefreshSelectedSkillDamage()");
    check(beltSelection.find("slot < 0 || slot >= 10 || !g_pObjectManager") != std::string::npos &&
        beltSelection.find("!m_pGridSkillBelt2 || !m_pGridSkillBelt3") != std::string::npos &&
        beltSelection.find("RefreshSelectedSkillDamage();") != std::string::npos &&
        source_contract::Before(selectedDamage, "field_action::ValidShortSkillSlot(selectedSlot)",
            "m_cShortSkill[selectedSlot]") &&
        source_contract::Before(selectedDamage, "cSkillIndex >= 0 && cSkillIndex < 248 && m_pMyHuman",
            "BASE_GetSkillDamage(cSkillIndex"),
        "selection safely handles invalid slots and incomplete scene construction");
    check(beltSelection.find("m_cSelectShortSkill = slot;") != std::string::npos &&
        beltSelection.find("if (m_pGridSkillBelt3->IsVisible())") != std::string::npos &&
        beltSelection.find("m_cSelectShortSkill += 10;") != std::string::npos,
        "the visible second bank offsets selection by ten");
    const auto numberKeys = source_contract::Method(fieldInput,
        "int TMFieldScene::OnKeyShortSkill(char iCharCode, int lParam)");
    check(numberKeys.find("MapVirtualKeyW(VK_NUMPAD0 + iCharCode - '0', MAPVK_VK_TO_VSC)") != std::string::npos &&
        numberKeys.find("m_bNumPad") == std::string::npos &&
        numberKeys.find("return SelectShortSkill(slot);") != std::string::npos,
        "only a keypad character is suppressed before shared skill selection");
    check(numberKeys.find("slot = iCharCode - '1';") != std::string::npos &&
        numberKeys.find("if (iCharCode == '0')") != std::string::npos &&
        numberKeys.find("slot = 9;") != std::string::npos,
        "1-9 select the first nine slots and 0 selects the tenth");
    for (const auto key : {"VK_PRIOR", "VK_NEXT"}) {
        const auto scrolling = source_contract::Method(keydown,
            std::string("if (iKeyCode == ") + key + ")");
        check(scrolling.find("m_pMsgPanel && m_pMsgPanel->IsVisible() == 1") != std::string::npos &&
            scrolling.find("pChatList = m_pMsgList;") != std::string::npos &&
            scrolling.find("pChatList = m_pChatList;") != std::string::npos,
            "page keys choose messages only when their panel is visible");
        check(scrolling.find("pChatList && pChatList->IsVisible() == 1 && pChatList->m_pScrollBar") != std::string::npos &&
            scrolling.find(key == std::string("VK_PRIOR") ? "->Up();" : "->Down();") != std::string::npos &&
            scrolling.find("IsVisible() == 0") == std::string::npos,
            "page keys scroll the visible list in the requested direction");
    }

    for (const float scale : {0.75f, 1.0f, 1.2f, 1.5f, 2.0f}) {
        const float resourceHeight = 320.0f;
        const float created = scrollbar_layout::DownArrowY(resourceHeight, 1.0f) * scale;
        const float resized = scrollbar_layout::DownArrowY(resourceHeight * scale, scale);
        check(created - resized < 0.001f && resized - created < 0.001f,
            "UI2 scrollbar creation and pixel resize apply UI scale exactly once");
        check(resized == 310.0f * scale,
            "the down arrow preserves the native ten-unit bottom inset at every scale");
        check(scrollbar_layout::DownArrowY(400.0f * scale, scale) > resized,
            "growing the chat moves the down arrow with the content bottom");

        const scrollbar_layout::Track track{17.0f * scale, resized, -5.0f * scale, 10.0f * scale, 17.0f * scale};
        check(std::abs(track.ThumbPosition(94, 94) + track.thumb - track.end) < 0.001f &&
            track.ThumbPosition(0, 94) == track.start,
            "the thumb travels between arrow edges at each scale");
        check(track.ItemAt(track.start, 94) == 0 && track.ItemAt(track.end - scale, 94) == 94 &&
            track.ItemAt(track.start, 0) == 0,
            "drag hits both ends and a list without overflow remains at zero");
        check(track.Contains(track.start + scale, -scale) &&
            !track.Contains(track.start + scale, 6.0f * scale) && !track.Contains(track.end, 0.0f),
            "the track hitbox includes the left inset and excludes the down arrow and field");
    }

    // [CAMERAROTATE] 1 inverts the wheel delta but not viewchange; with
    // [CAMERAVIEW] 0 the distance must follow the selected direction or the
    // camera locks at its maximum distance.
    const auto input = ReadClientSource("internal/core/EventTranslator.cpp");
    for (const auto* signature : {"void EventTranslator::OnKeyDown(unsigned int iKeyCode)",
            "void EventTranslator::OnKeyUp(unsigned int iKeyCode)"})
    {
        const auto handler = source_contract::Method(input, signature);
        check(source_contract::Before(handler, "if (iKeyCode >= std::size(m_bKey))\n        return;",
            "m_bKey[iKeyCode]"), "keyboard events reject indices outside the virtual key table");
    }
    const auto fieldMouse = source_contract::Method(fieldInput,
        "int TMFieldScene::OnMouseEventCompat(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(fieldMouse, "g_pEventTranslator->SuppressHeldLeftMouse();", "DropItem(") &&
        source_contract::Before(fieldMouse, "TMScene::OnMouseEvent(", "IsHeldLeftMouseSuppressed()") &&
        source_contract::Before(fieldMouse, "IsHeldLeftMouseSuppressed()", "MouseClick_NPC("),
        "the drop press consumes its world release while still releasing UI capture");
    const auto heldLeft = source_contract::Method(input, "void EventTranslator::OnLMousePressed()");
    check(source_contract::Before(heldLeft, "if (m_suppressHeldLeftMouse)\n        return;",
        "g_pCurrentScene->OnMouseEvent("), "the held drop press cannot repeat after confirmation");
    const auto nativeMouse = source_contract::Method(input,
        "void EventTranslator::OnMouseEvent(unsigned int nFlags, unsigned int wParam, int ix, int iy)");
    const auto resetInput = source_contract::Method(input, "void EventTranslator::ResetInputState()");
    check(source_contract::Before(nativeMouse, "nFlags == WM_LBUTTONDOWN || nFlags == WM_LBUTTONDBLCLK",
            "g_pObjectManager->OnMouseEvent(") &&
        source_contract::Before(nativeMouse, "g_pObjectManager->OnMouseEvent(",
            "if (nFlags == WM_LBUTTONUP)\n        m_suppressHeldLeftMouse = false;") &&
        resetInput.find("m_suppressHeldLeftMouse = false;") != std::string::npos,
        "a new native press, completed release, or input reset clears drop suppression");
    const auto camera = source_contract::Method(input, "int EventTranslator::CameraEventData()");
    const auto partyClick = source_contract::Method(fieldScene,
        "int TMFieldScene::OnPartyListSelect(int cktrans, unsigned int dwServerTime, unsigned int idwEvent)");
    check(partyClick.find("field_time::After(dwServerTime, m_dwOldAttackTime, 1000)") != std::string::npos &&
        source_contract::Lacks(partyClick, "m_dwOldAttackTime + 1000"),
        "party skill branches use the same exclusive elapsed-time gate");
    check(source_contract::Before(partyClick, "x1 <= 0 || y1 <= 0 || x2 <= 0 || y2 <= 0",
            "BASE_GetHitPosition(x1, y1") &&
        source_contract::Before(partyClick, "distance > range || tx != x2 || ty != y2",
            "!(BASE_GetAttr(x1, y1) & 0x40) && (BASE_GetAttr(x2, y2) & 0x40)") &&
        source_contract::Lacks(partyClick, "g_pAttribute["),
        "party skills reject the failed trace sentinel and use the shared zone lookup");
    const auto manualCast = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneSkills.cpp"),
        "void TMFieldScene::CommitManualSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce, bool awaitResult)");
    const auto castPreview = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneSkills.cpp"),
        "void TMFieldScene::PreviewSkillCast(const MSG_Attack& attack, unsigned int now, int spectralForce)");
    check(source_contract::Before(partyClick, "stAttack.Header.ID = m_pMyHuman->m_dwID;",
            "CommitManualSkillCast(stAttack, dwServerTime, cktrans, true);") &&
        source_contract::Before(manualCast, "return;", "PreviewSkillCast(attack, now, spectralForce);") &&
        source_contract::Before(castPreview, "preview.FlagLocal = 1;",
            "OnPacketEvent(attack.Header.Type, reinterpret_cast<char*>(&preview));") &&
        source_contract::Lacks(castPreview, "preview.Header.ID ="),
        "party skill preview retains the caster header and the local flag");
    const auto tradeConfirm = source_contract::Method(fieldScene,
        "int TMFieldScene::OnTradeMyCheck()");
    check(source_contract::Before(tradeConfirm, "!field_time::Before(now, m_dwLastCheckTime, 2000)",
        "WYD748_LogTradeSend(") && source_contract::Lacks(tradeConfirm, "m_dwLastCheckTime + 2000"),
        "trade confirmation uses the exact two-second elapsed-time gate");
    check(!camera.empty(), "camera input method is available");
    const auto cameraPosition = source_contract::Method(ReadClientSource("internal/render/camera/TMCamera.cpp"),
        "TMVector3 TMCamera::UpdateCameraPosition(float sightLength)");
    check(camera.find("effect_timing::ClampedAge(g_pTimerManager->GetServerTime(), pCamera->m_dwSetTime)") != std::string::npos &&
        source_contract::Before(cameraPosition, "effect_timing::ClampedAge(g_pTimerManager->GetServerTime(), m_dwSetTime)",
            "dwElapsedTime > 1000") &&
        camera.find("(std::min)(quakeAge, 3000u)") != std::string::npos &&
        camera.find("(std::min)(quakeAge, 1000u)") != std::string::npos,
        "B06#09 camera sampling and retirement agree across clock corrections and wrap");
    check(source_contract::Before(camera, "sinf(fProgress * WydToRadian(180) * 12.0f)",
            "pCamera->m_fVerticalAngle = pCamera->m_fBackVerticalAngle + offset;") &&
        source_contract::Before(camera, "sinf(fProgress * WydToRadian(180) * 12.0f)",
            "pCamera->m_fHorizonAngle = pCamera->m_fBackHorizonAngle + offset;"),
        "B06#09 vertical and horizontal shake use the same native waveform");
    check(camera.find("CameraZoomDistance(pCamera->m_fSightLength,") != std::string::npos &&
        camera.find("g_pApp->m_nCameraView, wheel, viewchange)") != std::string::npos &&
        CameraZoomDistance(10.0f, 1.2f, 10.0f, 0, 120, -120) == 9.5f &&
        CameraZoomDistance(5.0f, 1.2f, 10.0f, 1, 120, -120) == 5.5f,
        "zoom distance follows the selected wheel direction");
    check(camera.find("m_stScore.Con") == std::string::npos,
        "the zoom near limit does not grow with player CON");
    check(CameraZoomDistance(20.0f, 1.2f, 20.0f, 1, -120, 0) == 19.5f,
        "a fixed near limit lets a high-CON player zoom in from the maximum");

    check(beriel_aura::InRange(0.0f, 0.0f) && beriel_aura::InRange(8.0f, 0.0f) &&
        beriel_aura::InRange(5.0f, 6.0f), "the aura reaches players near the guard");
    check(!beriel_aura::InRange(8.1f, 0.0f) && !beriel_aura::InRange(6.0f, 6.0f) &&
        !beriel_aura::InRange(-20.0f, 3.0f), "the aura stops outside the radius");
    check(!beriel_aura::Expired(0, 100000), "no aura means nothing to restore");
    check(!beriel_aura::Expired(1000, 1500) && beriel_aura::Expired(1000, 1501),
        "the aura is released after the hold time");
    check(!beriel_aura::Expired(0xFFFFFF00u, 0x00000010u), "the hold survives a timer wrap");

    const auto effects = ReadClientSource("internal/game/entities/TMHumanEffects.cpp");
    const auto keeper = source_contract::Method(effects, "void TMHuman::RenderEffect_LegendBerielKeeper(unsigned int dwServerTime)");
    check(keeper.find("m_berielAura") == std::string::npos && keeper.find("m_bDungeon") == std::string::npos,
        "particle emission leaves the field aura state alone");
    // Weather sequences through the override (audit A02): the server weather
    // received last is the one that returns, whatever the aura did meanwhile.
    {
        beriel_aura::WeatherOverride weather;
        weather.SetServer(1);                       // weather A
        weather.Refresh(1000);                      // enter the aura
        check(weather.Effective() == 0, "the aura hides weather A");
        for (int pass = 0; pass < 3; ++pass)
            check(weather.Active() && weather.DungeonClass(3) == 1, "every render pass uses the same dark lighting");
        weather.SetServer(2);                       // server sends B during the aura
        check(weather.Effective() == 0, "weather B stays hidden while the aura lasts");
        check(!weather.Release(1500), "the aura holds within kHoldMs");
        check(weather.Release(1501) && weather.Effective() == 2, "A -> aura -> B -> expiry yields B");
        check(weather.DungeonClass(3) == 3, "leaving the aura restores the current terrain lighting");
        check(!weather.Release(9999), "the release happens once");
    }
    {
        beriel_aura::WeatherOverride weather;
        weather.SetServer(3);
        weather.Refresh(100);
        weather.SetServer(1);
        weather.SetServer(2);                       // several packets during the aura
        weather.Refresh(400);                       // a second guard refreshes the aura
        check(!weather.Release(800), "an overlapping guard extends the aura");
        check(weather.Release(901) && weather.Effective() == 2, "the last of several packets is restored");
    }
    {
        beriel_aura::WeatherOverride weather;
        weather.SetServer(1);
        weather.Refresh(0);                         // refresh at time 0 still activates
        check(weather.Active() && weather.Effective() == 0, "a refresh at time zero is active");
        check(weather.Release(1000) && weather.Effective() == 1, "expiry without a packet restores A");
        weather.Refresh(0xFFFFFF00u);
        check(!weather.Release(0x00000010u), "the hold survives a timer wrap");
    }
    const auto scene = ReadClientSource("internal/app/scenes/TMFieldScene.cpp");
    const auto frame = source_contract::Method(scene, "int TMFieldScene::FrameMove(unsigned int dwServerTime)");
    const auto world = ReadClientSource("internal/app/scenes/TMFieldSceneWorld.cpp");
    const auto aura = source_contract::Method(world, "void TMFieldScene::UpdateBerialAura(unsigned int now)");
    const auto lighting = ReadClientSource("internal/platform/windows/RenderDeviceState.cpp");
    check(aura.find("beriel_aura::InRange(") != std::string::npos &&
        aura.find("m_berielAura.Release(now)") != std::string::npos &&
        aura.find("m_berielAura.DungeonClass(m_pGround->m_bDungeon)") != std::string::npos &&
        lighting.find("->m_berielAura.Active()") != std::string::npos &&
        source_contract::InOrder(frame.find("TMScene::FrameMove(dwServerTime);"), frame.find("UpdateBerialAura(dwServerTime);")) &&
        source_contract::InOrder(frame.find("UpdateBerialAura(dwServerTime);"), frame.find("UpdateWeatherEffects();")),
        "range and terrain changes resolve before the lighting and weather render passes");
    const auto setWeather = source_contract::Method(world, "void TMFieldScene::SetWeather(int nWeather)");
    const auto session = ReadClientSource("internal/app/scenes/TMFieldSceneSessionPackets.cpp");
    check(setWeather.find("m_berielAura.SetServer(nWeather);") != std::string::npos &&
        session.find("m_berielAura.SetServer(pStd->Weather);") != std::string::npos,
        "every server weather update reaches the override");
    const auto weatherEffects = source_contract::Method(world, "void TMFieldScene::UpdateWeatherEffects()");
    check(setWeather.find("!IsWeatherValue(nWeather)") != std::string::npos &&
        setWeather.find("UpdateWeatherEffects();") != std::string::npos &&
        weatherEffects.find("weather_presentation::Resolve(m_berielAura.server,") != std::string::npos &&
        weatherEffects.find("m_pGround ? m_pGround->m_bDungeon : 0") != std::string::npos &&
        weatherEffects.find("m_berielAura.Active()") != std::string::npos &&
        weatherEffects.find("weather_presentation::Apply(weather, m_pRain, m_pSnow, m_pSnow2)") != std::string::npos,
        "the live field consumes the tested weather policy without changing authoritative state");
    // BUG-131: the live field consumes the ambience policy.
    const auto ambience = source_contract::Method(world, "void TMFieldScene::UpdateAmbience(unsigned int now)");
    const auto destroy = source_contract::Method(scene, "TMFieldScene::~TMFieldScene()");
    check(source_contract::InOrder(frame.find("UpdateWeatherEffects();"), frame.find("UpdateAmbience(dwServerTime);")) &&
        ambience.find("g_nWeather == kWeatherClear") != std::string::npos &&
        ambience.find("field_ambience::LoopWanted(sound, place)") != std::string::npos &&
        source_contract::Before(ambience, "field_ambience::LoopWanted(sound, place)", "if (!m_ambience.tick.Due(now, field_ambience::kTick))") &&
        ambience.find("!g_bHideEffect && !IdleHidesAmbient()") != std::string::npos,
        "the field updates its ambience after the weather and pauses particles in the light profile");
    check(destroy.find("for (const int sound : field_ambience::kLoopSounds)") != std::string::npos,
        "leaving the field stops every ambient loop");
    const auto createMob = source_contract::Method(world, "int TMFieldScene::OnPacketCreateMobCompat(MSG_STANDARD* pStd)");
    check(source_contract::Before(createMob, "pHuman->InitObject();", "create_mob_view::EmergesFromGround(pCreateMob->CreateType, pHuman->m_nSkinMeshType)") &&
        source_contract::Before(createMob, "create_mob_view::EmergesFromGround(", "GetSoundAndPlay(303, 0, 0);"),
        "a spider or a worm that appears plays its native sound");
    const auto entry = createMob.find("pStd->Type == MSG_CreateMob_Opcode && create_mob_view::EntersWorld(pCreateMob->CreateType)");
    check(entry != std::string::npos && createMob.find("m_pHumanContainer->AddChild(pHuman);") < entry &&
        createMob.rfind("if (!pHuman->IsHiddenFromObserver() && localHeight != -10000.0f", entry) != std::string::npos &&
        createMob.find("new TMEffectStart(position, create_mob_view::EntryLight(pHuman->m_nSkinMeshType), nullptr)", entry) != std::string::npos &&
        createMob.find("new TMEffectLevelUp(position, 0)", entry) != std::string::npos &&
        createMob.find("pHuman->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP, 0);", entry) != std::string::npos,
        "BUG-133 a visible player that enters the world has the native light and pose");
    check(ambience.find("m_pMyHuman->IsInHouse() != 0") != std::string::npos &&
        ambience.find("new TMWindGust(index, static_cast<float>(rand() % 5 * 50 + 300), field_ambience::GustTexture(place))") != std::string::npos,
        "BUG-133 the gust texture belongs to the region and no snow gust blows indoors");
    const auto partyToggle = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneSocial.cpp"),
        "void TMFieldScene::SetVisibleParty()");
    check(source_contract::Before(partyToggle, "m_pPartyPanel->SetVisible(visible);", "GetSoundAndPlay(51, 0, 0);"),
        "BUG-133 the party window plays the window sound when it opens and closes");
    const auto ui = ReadClientSource("internal/app/scenes/TMFieldSceneUI.cpp");
    const auto initialize = source_contract::Method(ui, "int TMFieldScene::InitializeCompatFieldScene()");
    const auto ground = ReadClientSource("internal/app/scenes/TMSceneGround.cpp");
    check(source_contract::InOrder(initialize.find("m_pSnow2 = new TMSnow(2.0f);"), initialize.find("UpdateWeatherEffects();")) &&
        initialize.find("UpdateWeatherEffects();") != std::string::npos &&
        source_contract::InOrder(frame.find("TMScene::FrameMove(dwServerTime);"), frame.find("UpdateWeatherEffects();")) &&
        ground.find("pFieldScene->UpdateWeatherEffects();") != std::string::npos &&
        ground.find("SetWeather(g_nWeather)") == std::string::npos &&
        ground.find("g_nWeather = 0;") == std::string::npos,
        "bootstrap, live movement and terrain changes use the same selector without losing server weather");
    for (const auto relative : {"internal/render/effects/core/TMRain.cpp", "internal/render/world/sky/TMSnow.cpp"}) {
        const auto particles = ReadClientSource(relative);
        check(particles.find("m_bShow = m_bVisible = 0;") != std::string::npos &&
            particles.find("weather_presentation::SetActive(*this, active);") != std::string::npos &&
            particles.find("weather_presentation::Elapsed(dwServerTime, m_dwOldServerTime)") != std::string::npos,
            "live particles start disabled and consume the tested clock");
    }
    const auto rainSource = ReadClientSource("internal/render/effects/core/TMRain.cpp");
    const auto rainVisible = source_contract::Method(rainSource, "bool TMRain::ShouldPresentRain() const");
    const auto rainRender = source_contract::Method(rainSource, "int TMRain::Render()");
    const auto rainUpdate = source_contract::Method(rainSource, "int TMRain::FrameMove(unsigned int dwServerTime)");
    check(rainVisible.find("m_bShow && m_bVisible && !IdleHidesAmbient() && g_bHideBackground != 1 && g_bHideEffect != 1")
            != std::string::npos &&
        source_contract::Before(rainRender, "if (!ShouldPresentRain())", "StopAmbientSound();") &&
        rainUpdate.find("const bool showSplashes = ShouldPresentRain();") != std::string::npos &&
        source_contract::Before(rainUpdate, "if (!(rand() % 5) && showSplashes &&", "new TMEffectBillBoard2"),
        "B15#15 rain audio and splash emission share the presentation gate");
    const auto snowSource = ReadClientSource("internal/render/world/sky/TMSnow.cpp");
    const auto snowRender = source_contract::Method(snowSource, "int TMSnow::Render()");
    const auto snowStop = source_contract::Method(snowSource, "void TMSnow::StopAmbientSound()");
    check(snowRender.find("if (!m_bShow || !m_bVisible || IdleHidesAmbient()") != std::string::npos &&
        snowRender.find("if (weather_presentation::OwnsSnowSound(m_fScale))\n        GetSoundAndPlayIfNot(113") != std::string::npos &&
        snowStop.find("weather_presentation::OwnsSnowSound(m_fScale) && g_pSoundManager") != std::string::npos,
        "the heavy snow layer cannot play or stop the base layer's sound");
    const auto appearance = ReadClientSource("internal/game/entities/TMHumanAppearance.cpp");
    const auto localEquip = source_contract::Method(appearance, "void TMHuman::SetPacketMOBItem(STRUCT_MOB* pMobData)");
    const auto observerEquip = source_contract::Method(appearance, "void TMHuman::SetPacketEquipItem(unsigned short* sEquip)");
    check(localEquip.find("SetCitizenMantle(m_wMantuaSkin)") != std::string::npos &&
        observerEquip.find("SetCitizenMantle(m_wMantuaSkin)") != std::string::npos,
        "both equipment paths apply the native citizenship cape mapping");
    const auto selection = ReadClientSource("internal/app/scenes/TMSelectCharScene.cpp");
    const auto citizenAssignment = selection.find("m_citizen = static_cast<unsigned char>(pSelChar->Equip[i][0].stEffect[2].cValue)");
    check(citizenAssignment != std::string::npos && source_contract::InOrder(citizenAssignment, selection.find("m_pHuman[i]->SetCitizenMantle")),
        "selection reads face citizenship before mapping the cape");
    const auto refresh = source_contract::Method(world, "int TMFieldScene::OnPacketCreateMobCompat(MSG_STANDARD* pStd)");
    const auto existingBegin = refresh.find("if (pExisting)");
    const auto existingEnd = refresh.find("return 1;", existingBegin);
    const auto existing = existingBegin == std::string::npos ? std::string{} :
        refresh.substr(existingBegin, existingEnd - existingBegin);
    // A06-02: the citizenship byte comes from create_mob_view::Citizen (byte 350
    // in 0x363, byte 326 in 0x364). A14-08: the refresh also rebuilds the cape.
    check(refresh.find("create_mob_view::Citizen(") != std::string::npos &&
        existing.find("m_citizen = citizen") != std::string::npos &&
        existing.find("SetPacketEquipItem(pCreateMob->Equip)") != std::string::npos &&
        existing.find("RefreshMantua()") != std::string::npos &&
        existing.find("InitObject") == std::string::npos && existing.find("InitPosition") == std::string::npos,
        "live citizenship refresh keeps the existing entity and movement");
    const auto physicalSource = ReadClientSource("internal/app/scenes/TMFieldSceneCombat.cpp");
    const auto physicalTick = source_contract::Method(physicalSource,
        "void TMFieldScene::UpdatePhysicalAttack(unsigned int dwServerTime)");
    const auto physicalClick = source_contract::Method(physicalSource,
        "TMFieldScene::MobAttackResult TMFieldScene::MobAttack(unsigned int wParam, WydVECTOR3 vec, unsigned int dwServerTime, TMHuman* target)");
    check(frame.find("UpdatePhysicalAttack(dwServerTime);") != std::string::npos &&
        source_contract::InOrder(frame.find("UpdateTeleportPrompt()"), frame.find("UpdatePhysicalAttack(dwServerTime);")) &&
        physicalTick.find("field_interaction::PhysicalAttackTick(") != std::string::npos &&
        physicalTick.find("cc_mode::OwnsCombat(g_GameAuto)") != std::string::npos &&
        physicalTick.find("MobAttack(0, position, dwServerTime, target)") != std::string::npos,
        "the field retries the retained enemy through click validation after transition gates");
    check(source_contract::InOrder(physicalClick.find("m_pTargetHuman = pOver;"),
        physicalClick.find("field_time::NotAfter(dwServerTime, m_dwOldAttackTime, 1000)")) &&
        physicalClick.find("target || pOver->m_bMouseOver == 1") != std::string::npos &&
        physicalClick.find("if (m_cAutoAttack == 1)") == std::string::npos,
        "physical clicks retain targets during cooldown without hover or CC dependency");
    check(source_contract::Before(physicalClick,
        "if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), nSize))\n\t\t\t\t\treturn MobAttackResult::Retry;",
        "OnPacketEvent(stAttack.Header.Type") &&
        physicalTick.find("== MobAttackResult::Unhandled") != std::string::npos &&
        ReadClientSource("internal/app/scenes/TMFieldSceneInput.cpp").find(
            "MobAttack(wParam, pick, serverTime) != MobAttackResult::Unhandled || CheckMerchant(") != std::string::npos,
        "local rejection retains a physical target without echoing the attack or falling through to movement");
    const auto humanCombat = ReadClientSource("internal/game/entities/TMHumanCombat.cpp");
    const auto movingAttack = source_contract::Method(humanCombat, "void TMHuman::MoveAttack(TMHuman* pTarget)");
    const auto automaticAttack = source_contract::Method(humanCombat, "int TMHuman::MAutoAttack(TMHuman* pTarget, int mode)");
    const auto pierce = source_contract::Method(humanCombat, "TMHuman* TMHuman::FindPierceTarget(TMFieldScene& scene, TMHuman& target, bool ordinaryMonsters,\n    unsigned short* neutralTarget)");
    const auto request = source_contract::Method(humanCombat, "int TMHuman::SelectPhysicalRequest(TMFieldScene& scene, TMHuman& target, MSG_Attack& attack,\n    int singleTargetSize, bool ordinaryMonsters, unsigned short* neutralTarget)");
    const auto physicalSend = source_contract::Method(humanCombat, "bool TMHuman::SendPhysicalAttack(TMFieldScene& scene, TMHuman& target, int motionIndex, int singleTargetSize)");
    check(source_contract::Before(pierce, "if (!CanOfferIronSpearSecondaryPlayer(*node))", "return node;") &&
        source_contract::Before(request, "FindPierceTarget(scene, target, ordinaryMonsters, neutralTarget)",
            "attack.Dam[1].TargetID = second->m_dwID;") &&
        physicalClick.find("SelectPhysicalRequest(*this, *pOver, stAttack,") != std::string::npos &&
        source_contract::Before(physicalSend, "SelectPhysicalRequest(scene, *pTarget, attack, singleTargetSize, false, &neutralTarget)",
            "if (!SendOneMessage(") &&
        movingAttack.find("SendPhysicalAttack(") != std::string::npos &&
        automaticAttack.find("SendPhysicalAttack(") != std::string::npos,
        "click, movement and automatic attacks filter secondary players before writing the target slot");
    check(source_contract::Before(physicalSend, "if (!SendOneMessage(", "TMFieldScene::m_usProgress = nextProgress;") &&
        source_contract::Before(physicalSend, "TMFieldScene::m_usProgress = nextProgress;", "scene.OnPacketEvent("),
        "a rejected physical request never advances progress or plays the local prediction");
    check(physicalClick.find("pOver->m_usGuild && g_pObjectManager->m_usWarGuild != pOver->m_usGuild && !g_bCastleWar)\n\t\t\t\treturn MobAttackResult::Unhandled;") != std::string::npos &&
        source_contract::Before(physicalClick, "if (!pOver->m_usGuild)", "if (SameMantua)"),
        "click attack retains the reachable guild and guildless summon decisions");
    const auto experience = source_contract::Method(physicalSource,
        "void TMFieldScene::SetMyHumanExp(long long unExp, int nFakeExp)");
    check(source_contract::Before(experience, "g_pObjectManager->m_nFakeExp = nFakeExp;", "UpdateScoreUI();") &&
        source_contract::Before(experience, "if (nExp > 0 && BASE_Get3DTo2DPos(", "\"Exp +%u\"") &&
        source_contract::Before(experience, "if (nFExp > 0 && BASE_Get3DTo2DPos(", "\"Cp -%d\""),
        "CP-only updates refresh the score and display CP without a zero-EXP announcement");
    const auto togglePK = source_contract::Method(physicalSource, "void TMFieldScene::SetPK()");
    check(source_contract::Before(togglePK,
        "if (!QueueClientPacket(reinterpret_cast<char*>(&stParam), sizeof(stParam)))\n\t\treturn;",
        "TMFieldScene::m_bPK = stParam.Parm;") &&
        source_contract::Before(togglePK, "TMFieldScene::m_bPK = stParam.Parm;", "m_PkButton->SetSelected("),
        "PK toggle publishes its input state and controls only after queue acceptance");
    const auto physicalPackets = ReadClientSource("internal/app/scenes/TMFieldSceneCombatPackets.cpp");
    const auto targetedHits = source_contract::Method(physicalPackets,
        "std::optional<int> TMFieldScene::ApplyTargetedAttackHits(MSG_Attack* pAttack, int targetCount, TMHuman* pAttacker, const TMVector2& vecAttackerPos, int& nClass, unsigned int dwDelay)");
    check(source_contract::Before(targetedHits, "const bool withinNumberRange", "attack_target::Damage(") &&
        targetedHits.find("if (bInScreen && pAttacker)") != std::string::npos &&
        targetedHits.find("withinNumberRange && HitNumberPosition(") != std::string::npos &&
        targetedHits.find("nDistance > 20") == std::string::npos,
        "distant targets and unresolved attackers cannot terminate the targeted HP update loop");
    const auto packetAttack = source_contract::Method(physicalPackets,
        "int TMFieldScene::OnPacketAttack(MSG_STANDARD* pStd)");
    check(source_contract::Before(packetAttack, "pAttack->Dam[i].TargetID == m_pMyHuman->m_dwID",
            "if (bFind || pAttack->SkillIndex > 63)") &&
        source_contract::Before(packetAttack, "if (bFind || pAttack->SkillIndex > 63)",
            "stReqMobById.MobID = static_cast<short>(pAttack->AttackerID)"),
        "missing-attacker recovery retains the local target and above-63 skill selectors");
    const auto magicCritical = attack_visual::TargetedNumber(100, 200, 1.0f, 0, false, true, false, false);
    const auto magicCriticalSecond = attack_visual::TargetedNumber(100, 200, 1.0f, 1, false, true, false, false);
    check(magicCritical.lifeTime == 2100 && magicCriticalSecond.lifeTime == 3100 && magicCritical.type == 8 &&
        targetedHits.find("repeated, (pAttack->DoubleCritical & 2) != 0, pTargetHuman == m_pMyHuman,") != std::string::npos &&
        source_contract::Lacks(targetedHits, "pAttack->AttackerID & 2"),
        "targeted magic critical numbers use the attack flags for their lifetime");
    check(physicalPackets.find("m_pMyHuman->m_bCritical =") == std::string::npos &&
        source_contract::Before(physicalPackets, "pAttacker->m_bCritical = (pAttack->DoubleCritical & 2) != 0;",
            "if (const auto result = DispatchAttackSkillVisuals(") &&
        ReadClientSource("internal/game/entities/TMHumanEffects.cpp").find(
            "m_stSancInfo.Legend7, m_nAttackDestID, m_stEffectEvent.critical") != std::string::npos,
        "combat animation uses its caster flag and delayed arrows retain the originating attack's critical flag");
    const auto kefraStart = physicalPackets.find("else if (pAttack->SkillIndex == 110) // Skill Kefra");
    const auto kefraEnd = physicalPackets.find("else if (pAttack->SkillIndex == 111)", kefraStart);
    const auto kefra = kefraStart == std::string::npos ? std::string{} : physicalPackets.substr(kefraStart, kefraEnd - kefraStart);
    check(source_contract::Before(kefra, "if (!QueueClientPacket(reinterpret_cast<char*>(&Msg), sizeof(Msg)))",
        "m_pTargetHuman = nullptr;") && source_contract::Before(kefra, "if (!QueueClientPacket(",
        "m_pMyHuman->OnPacketEvent(MSG_Action_Opcode"),
        "Kefra displacement stages its route and publishes only when queued");
    check(source_contract::Before(kefra,
        "field_time::After(Now, m_pMyHuman->m_dwOldMovePacketTime, dwKhepraDelay)", "if (rand() % 10 < nRan)"),
        "Kefra displacement waits for the required elapsed time before rolling");
    const auto bossImpact = source_contract::From(physicalPackets, "// Poison Mist, Divine Shock, Fire Attack, Holy Touch");
    check(source_contract::Before(bossImpact, "pTargetHuman->m_stEffectEvent.pTarget = pTargetHuman;",
            "pTargetHuman->m_stEffectEvent.vecTo = TMVector3((float)(Len.x / 2.0)") &&
        source_contract::Before(bossImpact, "pTargetHuman->m_stEffectEvent.vecTo = TMVector3((float)(Len.x / 2.0)",
            "pTargetHuman->m_stEffectEvent.deadline"),
        "a Kefra target owns the destination of its own pending effect");
    const auto sparks = source_contract::From(physicalPackets, "TMVector3 lastTargetPosition{};");
    check(source_contract::Before(sparks, "lastTargetPosition = TMVector3(pMultiTarget->m_vecPosition.x,",
            "else if (lastTargetPosition.x != 0.0f") &&
        source_contract::Before(sparks, "else if (lastTargetPosition.x != 0.0f", "pEffectSpark->m_fRange = 0.4f;"),
        "Kefra fallback sparks use a target resolved earlier in the same packet");
    const auto judgement = source_contract::From(physicalPackets, "else if (pAttack->SkillIndex == 114)");
    check(source_contract::Before(judgement, "const TMVector3 judgementStart(vecTarget.x, 1.0f, vecTarget.z);",
            "new TMSkillJudgement(judgementStart,") &&
        source_contract::Before(judgement, "const TMVector3 vecTarget(pMultiTarget->m_vecPosition.x,",
            "new TMSkillFreezeBlade(") && source_contract::Lacks(judgement, "vecTarget = vecStart;"),
        "skill 114 centers both ground effects on each resolved target");
    const auto casts = ReadClientSource("internal/app/scenes/TMFieldSceneSkills.cpp");
    const auto assignShortcut = source_contract::Method(casts,
        "void TMFieldScene::SetShortSkill(int nIndex, SGridControlItem* pGridItem)");
    check(source_contract::Before(assignShortcut,
        "if (!m_pMyHuman || !g_pObjectManager || !g_pCursor)", "belt->PickupItem(cell, 0)"),
        "shortcut assignment checks its owners before replacing the belt item");
    const auto swing = source_contract::Method(casts,
        "void TMFieldScene::SetSkillColor(TMHuman* pAttacker, int skillIndex)");
    check(physicalPackets.find("SetSkillColor(pAttacker, pAttack->SkillIndex);") != std::string::npos &&
        source_contract::Before(swing, "unsigned int dwIndex = 221;", "dwTextureIndex[skillIndex] + 216;") &&
        source_contract::Before(swing, "skillIndex >= 0 && skillIndex < MAX_SPELL_LIST",
            "dwTextureIndex[skillIndex] + 216;"),
        "swing textures use the full validated skill ID and retain the fallback for physical attacks");
    const auto illusionMove = source_contract::From(casts, "int TMFieldScene::SendIllusionMove(");
    check(source_contract::Before(illusionMove,
        "field_time::After(now, m_pMyHuman->m_dwOldMovePacketTime, 1000)", "BASE_GetRoute("),
        "Illusion Move checks the elapsed interval before plotting a route");
    for (const bool automatic : {false, true})
    {
        const auto body = source_contract::Method(casts,
            std::string(automatic ? "int TMFieldScene::AutoSkillUse" : "int TMFieldScene::SkillUse") +
            "(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime, int bMoving, TMHuman* pTarget" +
            (automatic ? ")" : ", skill_request::Invocation invocation)"));
        check(source_contract::Before(body, "if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), Size))",
            "IncSkillSel();") && source_contract::Before(body, "if (!QueueClientPacket(",
            automatic ? "PreviewSkillCast(" : "CommitManualSkillCast("),
            "targeted skills queue before rotation and cast effects");
        check(automatic ? body.find("GetItemFromGround(") == std::string::npos :
            source_contract::Before(body, "invocation != skill_request::Invocation::Automatic",
                "manual && !pTarget ? GetItemFromGround(dwServerTime) : 0"),
            "failed casts leave ground actions on the manual input path");
        check(source_contract::Before(body, "skill_request::CanCastAtMotion(m_pMyHuman->m_eMotion)",
            "return SendAreaSkillRequest(cast);") &&
            source_contract::Before(body, "DirectSkillAttack(skill, ", "skill_attack::SelectEnvelope(stAttack,"),
            "both cast entries gate area requests and use the same explicit secondary selector");
    }
    const auto secondary = source_contract::Method(casts,
        "void TMFieldScene::AddPartySkillTargets(int targetIndex, const TMHuman& target, MSG_Attack& stAttack)");
    check(source_contract::Before(secondary, "skill_request::CanOfferSecondaryPlayer(pNode->IsInPKZone(), pNode->m_bParty == 1,",
        "stAttack.Dam[targetIndex].TargetID = pNode->m_dwID;"),
        "the secondary player admission check controls the packet target slot");
    const auto areaCast = source_contract::Method(casts, "int TMFieldScene::SendAreaSkillRequest(const SkillCast& cast)");
    check(source_contract::Before(areaCast, "ReportInsufficientMana(cast.now);", "AddAreaSkillTargets(cast, stAttack)") &&
        source_contract::Before(areaCast, "if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), nSize))",
            "PreviewSkillCast(stAttack, cast.now, cast.spectral);") &&
        source_contract::Before(areaCast, "if (!QueueClientPacket(", "IncSkillSel();"),
        "clicked and automatic area casts share the mana check, the targets and the queue gate");
    const auto areaTargets = source_contract::Method(casts,
        "std::optional<int> TMFieldScene::AddAreaSkillTargets(const SkillCast& cast, MSG_Attack& attack)");
    check(source_contract::Before(areaTargets, "center = {static_cast<int>(cast.over->m_vecPosition.x)", "BASE_GetDistance(center.x, center.y, x, y)") &&
        source_contract::Before(areaTargets, "BASE_GetDistance(center.x, center.y, x, y)", "attack.TargetX = center.x;"),
        "area targeting uses one aim for the geometry and the packet");
    {
        using skill_target::Actor;
        const skill_target::Caster peace{false, true, false, 7, 8, 9, 2}, pk{true, true, false, 7, 8, 9, 2};
        const Actor monster{false, false, false, true, false, 0, 0}, stranger{true, false, false, true, false, 0, 0};
        const auto with = [](Actor actor, auto change) { change(actor); return actor; };
        const auto ally = with(stranger, [](Actor& a) { a.guild = 8; });
        const auto enemy = with(stranger, [](Actor& a) { a.guild = 9; });
        const auto member = with(stranger, [](Actor& a) { a.party = true; });
        const auto safe = with(stranger, [](Actor& a) { a.inPkZone = false; });
        const auto summon = with(monster, [](Actor& a) { a.summon = true; });
        const auto guard = with(monster, [](Actor& a) { a.cape = 2; });
        check(peace.MayHitInArea(monster) && peace.MayHitInArea(enemy) && !peace.MayHitInArea(stranger) &&
            pk.MayHitInArea(stranger) && !pk.MayHitInArea(safe) && !pk.MayHitInArea(member) && !pk.MayHitInArea(ally) &&
            !peace.MayHitInArea(guard) && pk.MayHitInArea(guard) && !peace.MayHitInArea(summon) && pk.MayHitInArea(summon) &&
            !pk.MayHitInArea(with(monster, [](Actor& a) { a.inTown = true; })),
            "area attacks skip the party, the guild, the town and closed player targets");
        check(peace.MaySelect(monster, true) && peace.MaySelect(enemy, true) && pk.MaySelect(stranger, true) &&
            !pk.MaySelect(ally, true) && !pk.MaySelect(safe, true) && !peace.MaySelect(summon, true) &&
            peace.MaySelect(member, false) && !peace.MaySelect(monster, false) && !peace.MayAttackPlayer(stranger) &&
            !skill_target::Caster{false, false, false, 7, 8, 9, 2}.MaySelect(stranger, false),
            "a support skill needs a player and an attack needs an open target");
        check(peace.IgnoresOnClick(member) && peace.IgnoresOnClick(ally) && peace.IgnoresOnClick(stranger) &&
            !pk.IgnoresOnClick(stranger) && !peace.IgnoresOnClick(monster),
            "a right click on a protected actor stays a ground click");
        // The common case: no war, no alliance, no cape.
        const skill_target::Caster plain{false, true, false, 7, 0, 0, 0}, guildless{false, true, false, 0, 0, 0, 0};
        const skill_target::Caster noWar{false, true, false, 7, 0, 0xFFFF, 0};
        const auto mate = with(stranger, [](Actor& a) { a.guild = 7; });
        check(!noWar.MayAttackPlayer(stranger) && !noWar.MayHitInArea(enemy) && !plain.MayAttackPlayer(stranger) && !guildless.MayAttackPlayer(stranger) &&
            !plain.MayHitInArea(stranger) && !guildless.MayHitInArea(stranger) && guildless.MayHitInArea(monster) &&
            !guildless.MayHitInArea(summon) && !guildless.MayHitInArea(enemy),
            "without a war an area attack never names a player that has no guild");
        check(plain.IgnoresOnClick(mate) && !plain.IgnoresOnClick(enemy) && !guildless.IgnoresOnClick(stranger),
            "a right click on a guild member stays a ground click without an alliance");
    }
    const auto gridCast = ReadClientSource("internal/ui/SGridInput.cpp");
    check(source_contract::Before(gridCast, "if (!QueueClientPacket(reinterpret_cast<char*>(&stAttack), nSize))",
        "stage=prediction_begin") &&
        source_contract::Before(gridCast, "stage=prediction_begin", "m_dwSkillLastTime[cSkillIndex] = dwServerTime;"),
        "the skill grid gates prediction and cooldown on queue acceptance");
    const auto killed = source_contract::Method(physicalPackets,
        "int TMFieldScene::OnPacketCNFMobKill(MSG_CNFMobKill* pStd)");
    check(killed.find("if (m_pTargetHuman == pKilled)") != std::string::npos &&
        killed.find("m_pMyHuman->m_pMoveTargetHuman == pKilled") != std::string::npos,
        "any killer clears the selected victim, not an unrelated surviving target");
    const auto hpMp = source_contract::Method(ReadClientSource("internal/game/entities/TMHumanPackets.cpp"),
        "int TMHuman::OnPacketSetHpMp(MSG_SetHpMp* pStd)");
    check(hpMp.find("hp == 0") != std::string::npos && hpMp.find("mp == 0") == std::string::npos,
        "a mob HP/MP update releases the retained target only at zero HP, not at zero MP");
    check(physicalPackets.find("SkillIndex == 94) // Ethereal Explosion") != std::string::npos &&
        physicalPackets.find("SkillIndex == 86) // Ethereal Explosion") == std::string::npos,
        "Ethereal Explosion arrows belong to skill 94, not Golden Shield 86");
    const auto npcClick = source_contract::Method(fieldInput,
        "int TMFieldScene::MouseClick_NPC(int nX, int nY, WydVECTOR3 vec, unsigned int dwServerTime)");
    check(source_contract::Before(npcClick, "if (pOver->m_dwID < 1000)\n\t\t\treturn 1;",
            "MouseClick_QuestNPC(dwServerTime, pOver);") &&
        source_contract::Before(npcClick, "if (merchantType == 4 || merchantType >= 8)",
            "if (merchantType == 6 || merchantType == 7)"),
        "quest routing requires an NPC and keeps type 8 on the quest path");
    check(source_contract::Before(npcClick, "if (!IsNpcInInteractionRange(pOver->m_dwID))",
            "ui_text::kMoveCloserToInteract") &&
        source_contract::Before(npcClick, "ui_text::kMoveCloserToInteract", "SetVisibleCargo(1);") &&
        source_contract::Before(npcClick, "SetVisibleCargo(1);", "m_dwCargoID = pOver->m_dwID;"),
        "the warehouse rejects a distant click with the localized notice before opening");
    const auto mix = ReadClientSource("internal/app/scenes/TMFieldSceneMix.cpp");
    const auto mixClick = source_contract::Method(mix, "int TMFieldScene::MouseClick_MixNPC(TMHuman* pOver)");
    const auto merchantCheck = source_contract::Method(
        ReadClientSource("internal/app/scenes/TMFieldSceneMerchant.cpp"), "int TMFieldScene::CheckMerchant(TMHuman* pOver)");
    check(source_contract::Lacks(mixClick, "chunkX == 28 && chunkY == 24") &&
        source_contract::Lacks(merchantCheck, "m_vecOffsetIndex.x == 28") &&
        mixClick.find("return toggleMix(5) ? 1 : 0; // Lindy") != std::string::npos &&
        mixClick.find("return toggleMix(5) ? 1 : 0; // Odin") != std::string::npos &&
        mixClick.find("return toggleMix(1) ? 1 : 0; // Compositor, six-slot mode") != std::string::npos,
        "Shany does not open the unsupported mix while supported artisans keep their panels");
    const auto mixControl = source_contract::Method(mix,
        "int TMFieldScene::NativeMixIndexForControl(unsigned int controlID)");
    check(source_contract::Lacks(mixControl, "case B_ITEMMIX_RUN:") &&
        mixControl.find("case TMB_ITEMMIX_RUN: return 1;") != std::string::npos,
        "the native mix button keeps its slot without the later-client alias");
    const auto playerMenu = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneEvents.cpp"),
        "void TMFieldScene::PGTVisible(unsigned int dwServerTime)");
    check(source_contract::Lacks(playerMenu, "PtInRect") &&
        source_contract::Lacks(playerMenu, "sprintf") &&
        source_contract::Before(playerMenu, "m_pPGTText->SetText((char*)\"\", 0)", "m_pPGTPanel->SetVisible(1)"),
        "opening the player menu uses its blank caption without unused formatting or hit testing");
    const auto fieldUI = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneUI.cpp"),
        "int TMFieldScene::InitializeCompatFieldScene()");
    check(source_contract::Before(fieldUI, "FindControl(TMB_PGT_GICHIEF3)", "ui_text::kGuildSubLeader") &&
        source_contract::Before(fieldUI, "{m_pBtnPGTGIChief1, m_pBtnPGTGIChief2, m_pBtnPGTGIChief3}",
            "button->SetText(const_cast<char*>(subLeaderCaption))"),
        "the localized rank caption applies to all three native sub-leader buttons");
    const auto npcQuest = source_contract::Method(ReadClientSource("internal/app/scenes/TMFieldSceneEvents.cpp"),
        "int TMFieldScene::MouseClick_QuestNPC(unsigned int dwServerTime, TMHuman* pOver)");
    check(source_contract::Before(npcQuest, "pOver->m_dwID < 1000 || !m_pMyHuman || !g_pObjectManager",
            "g_pObjectManager->m_stMobData") &&
        source_contract::Lacks(npcQuest, "pOver->m_dwID <= 0"),
        "the quest handler checks NPC identity and object manager before choosing a prompt");
    const auto inventory = ReadClientSource("internal/app/scenes/TMFieldSceneInventory.cpp");
    const auto bindInventory = source_contract::Method(inventory, "void TMFieldScene::InitializeCompatInventory()");
    check(source_contract::Before(bindInventory, "m_pGridNecklace = findGrid(TMG_NECKLACE_GRID);",
            "disableUnsupportedEquipGrid(1048976u);") &&
        source_contract::Before(bindInventory, "grid->SetVisible(0);", "disableUnsupportedEquipGrid(1048977u);"),
        "compatibility binds the necklace and disables both later-client equipment controls");
    const auto drop = source_contract::Method(inventory, "void TMFieldScene::DropItem(unsigned int dwServerTime)");
    check(source_contract::Before(drop,
            "m_lastDropTime && field_time::NotAfter(dwServerTime, *m_lastDropTime, 1000)", "SendOneMessage(") &&
        source_contract::Before(drop, "SendOneMessage(", "m_lastDropTime = dwServerTime;"),
        "the first drop has no cooldown and subsequent attempts use the scene timestamp");
    for (const auto& [signature, requiredType] : {std::pair{"char TMFieldScene::UsePotion(SGridControlItem* pItem)", "1"},
        std::pair{"char TMFieldScene::FeedMount()", "15"}}) {
        const auto intent = source_contract::Method(inventory, signature);
        const auto reject = std::string("if (BASE_GetItemAbility(pItem->m_pItem, EF_VOLATILE) != ") + requiredType +
            ")\n\t\treturn 0;";
        check(source_contract::Before(intent, reject, "SendUseItem(") &&
            source_contract::Before(intent, reject, "UpdateScoreUI("),
            "an ineligible automatic item reports no action before packet send or score refresh");
    }
    for (const auto signature : {"char TMFieldScene::UseHPotion()", "char TMFieldScene::UseMPotion()",
        "char TMFieldScene::UsePotion(SGridControlItem* pItem)",
        "void TMFieldScene::SendUseItem(int carrySlot, int equipSlot, unsigned int now)",
        "void TMFieldScene::UsePPotion()", "char TMFieldScene::FeedMount()",
        "void TMFieldScene::UseTicket(int nCellX, int nCellY)",
        "bool TMFieldScene::UseItem(SGridControlItem* pItem, int nType, int nItemSIndex, int nCellX, int nCellY)",
        "bool TMFieldScene::SendCapsuleItem()"}) {
        const auto intent = source_contract::Method(inventory, signature);
        check(!intent.empty() && intent.find("BASE_SetItemAmount(") == std::string::npos &&
            intent.find("PickupItem(") == std::string::npos &&
            intent.find("memset(&g_pObjectManager->m_stMobData.Carry") == std::string::npos,
            "an item-use intent cannot consume inventory before the server response");
    }
    return failures;
}
