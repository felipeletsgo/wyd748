#include "pch.h"
#include "../internal/application/SkillRequestPolicy.h"
#include "../internal/render/d3d11/FrameRenderer11.h"
#include "CameraZoom.h"
#include "CMesh.h"
#include "CPSock.h"
#include "EventTranslator.h"
#include "NewApp.h"
#include "RenderDevice.h"
#include "SControl.h"
#include "TimerManager.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMFont3.h"
#include "TMFieldScene.h"
#include "TMGround.h"
#include "TMHuman.h"
#include "TMMesh.h"
#include "TMObjectContainer.h"
#include "TMSkinMesh.h"
#include "WYD748Assets.h"

#include <algorithm>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <limits>
#include <stdexcept>

struct FrameRenderer11TestAccess
{
    static void ReportDrawFailure(FrameRenderer11& renderer, HRESULT failure)
    {
        renderer.drawResult_ = failure;
    }
};

namespace
{
constexpr UINT Width = 320;
constexpr UINT Height = 240;
constexpr std::uint32_t Black = 0xff000000u;
constexpr std::uint32_t Orange = 0xffff4400u;

void Expect(bool result, const char* message)
{
    if (!result)
        throw std::runtime_error(message);
}

void RequireOk(HRESULT result, const char* message)
{
    if (result != S_OK) {
        std::fprintf(stderr, "%s returned 0x%08lX\n", message, static_cast<unsigned long>(result));
        throw std::runtime_error(message);
    }
}

struct Window
{
    HWND handle = CreateWindowExW(WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW, L"STATIC", L"WYD renderer test",
        WS_POPUP | WS_VISIBLE, 0, 0, Width, Height, nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    ~Window() { if (handle) DestroyWindow(handle); }
};

void CheckDeviceInputs(RenderDevice& owner)
{
    D3DDevice base;
    Expect(base.m_dwScreenWidth == 0 && base.m_dwScreenHeight == 0 &&
        base.m_dwBitCount == 32 && base.m_bTNT == 0, "Initial device state");

    ScreenTexture texture{};
    texture.width = texture.height = 16;
    const RenderDevice::DamageGlyph glyph{};
    owner.RenderRectCoord(0, 0, 16, 16, &texture, Orange, 1, 1);
    owner.RenderRectTex(0, 0, 16, 16, 0, 0, 16, 16, &texture, Orange, 1, 0, 1);
    owner.RenderRectRot(0, 0, 16, 16, 0, 0, 8, 8, 0, &texture, 1, 1);
    owner.RenderDamageGlyphs(&glyph, 1, &texture, Orange, 1);
    owner.RenderDamageGlyphs(&glyph, 1, nullptr, Orange, 1);
    owner.RenderDamageGlyphs(nullptr, 1, &texture, Orange, 1);
    owner.RenderGeomRectImage(nullptr);
    GeomControl control{};
    owner.RenderGeomRectImage(&control);

    const auto equal = [](const WydVECTOR3& a, const WydVECTOR3& b) {
        return a.x == b.x && a.y == b.y && a.z == b.z;
    };
    WydVECTOR3 origin{7, 8, 9}, direction{1, 2, 3};
    const auto expectInvalid = [&](const char* message) {
        const auto previousOrigin = origin;
        const auto previousDirection = direction;
        Expect(!owner.GetPickRayVector(origin, direction) && equal(origin, previousOrigin) &&
            equal(direction, previousDirection), message);
    };
    {
        SCursor cursor(-1, Width * 0.5f, Height * 0.5f, 16, 16);
        expectInvalid("Ray before camera setup");
        WydMatrixTranslation(&owner.m_matView, -4, -5, -6);
        WydMatrixIdentity(&owner.m_matProj);
        Expect(owner.GetPickRayVector(origin, direction) && equal(origin, {4, 5, 6}) &&
            equal(direction, {0, 0, 1}), "Centered pick ray");

        cursor.m_nPosX = Width * 0.75f;
        cursor.m_nPosY = Height * 0.25f;
        owner.m_matProj.m[0][0] = 2;
        owner.m_matProj.m[1][1] = 4;
        Expect(owner.GetPickRayVector(origin, direction) && equal(direction, {0.25f, 0.125f, 1}),
            "Off-center pick ray with projection scale");
        owner.m_nWidthShift = Width + 1;
        expectInvalid("Nonpositive pick viewport");
        owner.m_nWidthShift = 0;
        owner.m_matProj.m[0][0] = 0;
        expectInvalid("Zero projection scale");
        owner.m_matProj.m[0][0] = 2;
        owner.m_matView = {};
        expectInvalid("Singular view matrix");
        auto ground = std::make_unique<TMGround>();
        Expect(equal(ground->GetPickPos(), {0, -10000, 0}), "Invalid ground ray reports a miss");

        WydMatrixIdentity(&owner.m_matView);
        owner.m_matView.m[0][0] = std::numeric_limits<float>::quiet_NaN();
        expectInvalid("Nonfinite view matrix");
        WydMatrixTranslation(&owner.m_matView, -4, -5, -6);
        Expect(owner.GetPickRayVector(origin, direction) && equal(direction, {0.25f, 0.125f, 1}),
            "Pick ray recovers after an invalid view");
    }
    expectInvalid("Missing cursor");
}

void CheckMeshStartup(RenderDevice& owner, const std::filesystem::path& missingAssets)
{
    struct FixtureScope
    {
        std::filesystem::path runtime;
        const std::filesystem::path& fixture;
        ~FixtureScope()
        {
            std::error_code error;
            std::filesystem::current_path(runtime, error);
            std::filesystem::remove(fixture, error);
        }
    };
    {
        const auto runtime = std::filesystem::current_path();
        Expect(std::filesystem::create_directory(missingAssets), "Create empty mesh fixture");
        const FixtureScope scope{runtime, missingAssets};
        std::filesystem::current_path(missingAssets);
        for (int attempt = 0; attempt < 2; ++attempt)
            Expect(!owner.InitMeshManager() && !owner.m_pMeshManager && !g_pMeshManager &&
                !owner.m_bLoadMeshManager, "Mesh startup failure leaves no published state");
    }
    Expect(owner.InitMeshManager() && owner.m_pMeshManager && g_pMeshManager == owner.m_pMeshManager &&
        owner.m_bLoadMeshManager, "Mesh startup succeeds after restoring assets");
    const auto* manager = g_pMeshManager;
    Expect(owner.InitMeshManager() && owner.m_pMeshManager == manager && g_pMeshManager == manager,
        "Mesh startup reuses the ready manager");
    owner.Finalize();
    Expect(!g_pMeshManager && !owner.m_pMeshManager && !owner.m_bLoadMeshManager, "Mesh shutdown clears ready state");
}

using Pixels = std::vector<std::uint32_t>;

Pixels Capture(FrameRenderer11& renderer)
{
    Pixels pixels;
    UINT width = 0, height = 0;
    RequireOk(renderer.ReadFrame(width, height, pixels), "Read adapter frame");
    Expect(width == Width && height == Height && pixels.size() == Width * Height, "Frame dimensions");
    return pixels;
}

std::uint32_t Pixel(const Pixels& pixels, UINT x, UINT y)
{
    return pixels[y * Width + x];
}

void CheckFontStartup(TimerManager& timer, TextureManager& textures)
{
    textures.m_UITextureSetList[139] = {1, new ControlTextureCoord[1]{{0, 0, 0, 16, 16, 0, 0}}};
    TMFont3 missing(nullptr, 40, 40, Orange, 1.0f, 0, 1, 700, 0, 3);
    Expect(missing.m_nStrLen == 0 && missing.m_fCurrScale == 1.0f && !missing.m_bVisible,
        "Absent numeric text starts empty with a defined scale");

    char digit[] = "0";
    TMFont3 number(digit, 40, 40, Orange, 1.0f, 100000, 1, 100000, 0, 3);
    Expect(number.m_nStrLen == 1 && number.m_stNum[0].nTexIndex == 0, "Read a numeric glyph");
    number.FrameMove(0);
    Expect(!number.m_bVisible, "Hide the number before its scheduled start");
    timer.SetServerTime(number.m_dwCreateTime + 50000);
    number.FrameMove(0);
    Expect(number.m_bVisible && number.m_fVisualProgress == 0.0f && number.m_fCurrScale > 0.0f,
        "Start the normal number animation");
}

void CheckScreen(FrameRenderer11& renderer, HWND window)
{
    constexpr std::uint32_t Hud = 0xff205080u;
    constexpr std::uint32_t Ink = 0xff60b020u;
    RequireOk(renderer.BeginFrame(window, Black), "Begin screen frame");
    renderer.DrawScreen(nullptr, screen_quads::Rectangle(12, 18, 54, 30),
        {Hud, textured_draw11::Blend::Opaque});

    constexpr std::array<std::uint32_t, 4> bitmap{0xffffffffu, Black, 0xffffffffu, Black};
    texture_upload11::FontMask font;
    RequireOk(font.Update(renderer.Context(), bitmap.data(), 2, 2, 2, 2), "Upload font coverage");
    renderer.DrawFontMask(font.View(), screen_quads::Font(0, 0, 2, 2, 82, 20, 12, 12, 2, 2), Ink);
    const auto pixels = Capture(renderer);
    Expect(Pixel(pixels, 20, 24) == Hud && Pixel(pixels, 10, 18) == Black, "HUD quad placement");
    Expect(Pixel(pixels, 86, 25) == Ink && Pixel(pixels, 101, 25) == Black, "Font mask coverage and tint");
    RequireOk(renderer.Present(), "Present screen frame");
    Expect(!renderer.Active() && renderer.Present() == S_FALSE, "Present consumes the frame once");
    std::puts("FrameRenderer11 HUD, font coverage and presentation PASS");
}

void CheckMinimap(FrameRenderer11& renderer, HWND window, TextureManager& textures)
{
    std::array<int, 9> tiles{};
    tiles[1] = 1;
    renderer.SetMinimapTiles(tiles);
    const auto sample = [&](float angle) {
        RequireOk(renderer.BeginFrame(window, Black), "Begin minimap frame");
        const auto* atlas = renderer.UITexture(texture_upload11::MinimapAtlas::Slot, textures);
        Expect(atlas && atlas->view && atlas->width == 256 && atlas->height == 256, "Compose minimap through adapter");
        renderer.DrawSprite(*atlas, {0, 0, 192, 192}, {28, 20, 1, 1, 96, 96, angle});
        auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present minimap frame");
        return pixels;
    };
    const auto north = sample(0);
    const auto east = sample(1.57079632679f);
    const auto before = Pixel(north, 32, 25);
    Expect(before != Black && before == Pixel(east, 33, 207), "Rotated minimap preserves a sampled texel");
    Expect(north != east, "Minimap rotation changes the asymmetric atlas");
    tiles.fill(1);
    renderer.SetMinimapTiles(tiles);
    const auto changed = sample(0);
    Expect(changed != north, "Minimap tile changes invalidate the old atlas");
    std::puts("FrameRenderer11 minimap atlas replacement and rotation PASS");
}

void SetTriangle(TMMesh& mesh, bool standing, bool skinned)
{
    std::vector<float> floats;
    for (const auto& p : {std::array<float, 2>{-.6f, -.5f}, {0, .6f}, {.6f, -.5f}}) {
        floats.insert(floats.end(), {p[0], standing ? 0 : p[1], standing ? p[1] : .5f});
        if (skinned)
            floats.push_back(0);
        floats.insert(floats.end(), {0, 0, -1, .5f, .5f});
    }
    mesh.m_sizeVertex = (skinned ? 9u : 8u) * sizeof(float);
    mesh.m_dwFVF = msa_load::NormalUvFvf;
    mesh.m_dwAttCount = 1;
    mesh.m_AttRange[0] = {0, 0, 2, 0, 3};
    mesh.m_nTextureIndex[0] = 0;
    mesh.SetSkinData(std::move(floats), {0, 1, 2, 2, 1, 0}, skinned ? 1u : 0u, skinned ? 1u : 0u);
}

void CheckSkyDepth(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures)
{
    using textured_draw11::TerrainOverlay;
    WydMATRIX identity{};
    WydMatrixIdentity(&identity);
    owner.m_matView = owner.m_matProj = identity;
    owner.m_viewport = {0, 0, Width, Height, 0, 1};
    owner.m_dwRenderStateList[D3DRS_ZENABLE] = TRUE;
    owner.m_dwRenderStateList[D3DRS_ZWRITEENABLE] = TRUE;
    owner.m_dwRenderStateList[D3DRS_ALPHABLENDENABLE] = FALSE;
    owner.m_dwRenderStateList[D3DRS_ALPHATESTENABLE] = FALSE;
    owner.m_dwRenderStateList[D3DRS_CULLMODE] = D3DCULL_NONE;

    TMMesh sky;
    SetTriangle(sky, false, false);
    sky.m_nTextureIndex[0] = 67;
    strcpy_s(textures.m_stEffectTextureList[67].szFileName, "mesh\\sky01.wys");
    strcpy_s(textures.m_stEnvTextureList[0].szFileName, "mesh\\win011.wys");
    const RDLNVERTEX2 tile[] = {
        {{-.12f, .12f, .85f}, {0, 0, -1}, 0xffffffffu, 0, 0, 0, 0},
        {{-.12f, -.12f, .85f}, {0, 0, -1}, 0xffffffffu, 0, 1, 0, 0},
        {{.12f, .12f, .85f}, {0, 0, -1}, 0xffffffffu, 1, 0, 0, 0},
        {{.12f, -.12f, .85f}, {0, 0, -1}, 0xffffffffu, 1, 1, 0, 0},
    };
    WydMaterial material{};
    material.Emissive = {1, 1, 1, 1};
    const auto drawGround = [&] {
        renderer.BeginGround();
        renderer.AddTile(tile, 0, -1, TerrainOverlay::Disabled, textures);
        renderer.DrawGround(identity, material, owner);
    };
    const auto drawSky = [&] { renderer.DrawSky(sky, identity, -1, 0xff808080u, owner); };
    const auto sample = [&] {
        auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present sky depth frame");
        return pixels;
    };
    RequireOk(renderer.BeginFrame(window, Black), "Begin terrain reference frame");
    drawGround();
    const auto ground = sample();
    RequireOk(renderer.BeginFrame(window, Black), "Begin sky reference frame");
    drawSky();
    const auto background = sample();
    const auto groundCenter = Pixel(ground, Width / 2, Height / 2);
    const auto skyCenter = Pixel(background, Width / 2, Height / 2);
    Expect(groundCenter != Black && skyCenter != Black && skyCenter != groundCenter,
        "Sky and distant terrain overlap and have distinct colors");

    RequireOk(renderer.BeginFrame(window, Black), "Begin sky before terrain frame");
    drawSky();
    drawGround();
    const auto skyFirst = sample();
    Expect(Pixel(skyFirst, Width / 2, Height / 2) == groundCenter,
        "Sky must not occlude distant terrain drawn after it");

    RequireOk(renderer.BeginFrame(window, Black), "Begin sky after terrain frame");
    drawGround();
    drawSky();
    Expect(sample() == skyFirst, "Sky fills only the background in either draw order");
    std::puts("FrameRenderer11 distant terrain and sky depth PASS");
}

void CheckFieldScenery(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures,
    const std::filesystem::path& fixture)
{
    NewApp app;
    auto* objects = new ObjectManager();
    auto* scene = new TMFieldScene();
    objects->m_pRoot->AddChild(scene);
    g_pCurrentScene = scene;
    Expect(owner.InitMeshManager(), "Load the world mesh catalog");
    strcpy_s(textures.m_stModelTextureList[1].szFileName, "mesh\\hs0225.wys");
    strcpy_s(textures.m_stModelTextureList[2].szFileName, "mesh\\hs0231.wys");

    struct Record
    {
        unsigned int type;
        float x, z, y, yaw;
        int textureSet, mask;
    };
    static_assert(sizeof(Record) == 28);
    constexpr Record records[] = {
        {65536, 2117.5f, 2086.5f, 0, 0, 0, -1},
        {1516, 2128.5f, 2088.5f, 0, 0, 0, -1},
        {1518, 2129.5f, 2086.5f, 0, 0, 0, -1},
    };
    struct FixtureCleanup
    {
        const std::filesystem::path& path;
        ~FixtureCleanup() { std::error_code error; std::filesystem::remove(path, error); }
    } cleanup{fixture};
    {
        std::ofstream file(fixture, std::ios::binary);
        Expect(static_cast<bool>(file.write(reinterpret_cast<const char*>(records), sizeof(records))),
            "Write Armia scenery cell fixture");
    }
    auto* region = new TMObjectContainer(nullptr);
    scene->AddChild(region);
    Expect(region->Load(fixture.string().c_str()) == 1 && region->m_nObjectIndex == 3,
        "Load Armia wall fixtures");
    auto* first = region->m_pObjectList[0];
    auto* wall = region->m_pObjectList[1];
    auto* next = region->m_pObjectList[2];
    auto* cell = region->FindNodeWithKey(wall->m_dwKey);
    Expect(cell && cell != first && cell->m_pDown == first && first->m_pNextLink == next &&
        next->m_pNextLink == wall && wall->m_pTop == cell, "Independent scenery siblings keep their draw order");
    Expect(first->m_dwID == 0 && wall->m_dwID == 0 && next->m_dwID == 0 &&
        first->m_dwKey == wall->m_dwKey && next->m_dwKey == wall->m_dwKey, "Preserve scene node IDs and keys");
    Expect(cell->Render() == 1 && first->Render() == 0, "A failed draw leaves the cell traversable");
    Expect(!wall->isVisualKey(), "The legacy camera keys exclude the fixture's cell");
    Expect(wall->Render() == 1, "The field wall draw is independent of the camera keys");

    owner.m_bFog = 0;
    owner.m_dwRenderStateList[D3DRS_LIGHTING] = FALSE;
    owner.m_dwRenderStateList[D3DRS_CULLMODE] = D3DCULL_NONE;
    WydMatrixIdentity(&owner.m_matWorld);
    WydMatrixIdentity(&owner.m_matView);
    WydMatrixIdentity(&owner.m_matProj);
    TMMesh edge;
    SetTriangle(edge, true, false);
    edge.m_fMinX = -.6f; edge.m_fMaxX = .6f;
    edge.m_fMinY = edge.m_fMaxY = 0;
    edge.m_fMinZ = -.5f; edge.m_fMaxZ = .6f;
    edge.m_fScaleH = 2;
    edge.m_fScaleV = .5f;

    WydMaterial material{};
    material.Diffuse.a = 1;
    for (const float yaw : {-.4f, .4f}) {
        Expect(FrameRenderer11::IsStaticObjectInView(edge, 1.55f, 0, .5f, yaw, owner),
            "Keep a rotated, scaled mesh when its origin leaves the view");
        RequireOk(renderer.BeginFrame(window, Black), "Begin rotated scenery frame");
        renderer.DrawStaticObject(edge, 1.55f, 0, .5f, yaw, material, false, false, false, -1, owner, textures);
        const auto pixels = Capture(renderer);
        Expect(std::count_if(pixels.begin(), pixels.end(), [](auto pixel) { return pixel != Black; }) > 100,
            "WARP draws the portion inside the view");
        RequireOk(renderer.Present(), "Present rotated scenery frame");
    }
    Expect(!FrameRenderer11::IsStaticObjectInView(edge, 2.5f, 0, .5f, .4f, owner) &&
        !FrameRenderer11::IsStaticObjectInView(edge, 0, 0, -2, .4f, owner) &&
        !FrameRenderer11::IsStaticObjectInView(edge, 0, 0, 2, .4f, owner),
        "Reject scenery beyond a side, near or far plane");
    std::puts("FrameRenderer11 Armia scenery cell and rotated mesh visibility PASS");

    edge.m_fScaleH = edge.m_fScaleV = 20.0f;
    objects->m_pCamera->m_fSightLength = camera_zoom::FieldDefaultDistance;
    owner.m_bFog = 1;
    owner.m_dwClearColor = Black;
    const auto drawDistantScenery = [&](float fogStart, float fogEnd, float farClip) {
        owner.m_fFogStart = 21.0f + fogStart;
        owner.m_fFogEnd = 51.0f + fogEnd;
        g_ClipFar = farClip;
        RequireOk(owner.SetProjectionMatrix(), "Set outdoor projection");
        Expect(owner.SetRenderStateBlock(1) == 1, "Set outdoor fog");
        owner.m_dwRenderStateList[D3DRS_LIGHTING] = FALSE;
        owner.m_dwRenderStateList[D3DRS_CULLMODE] = D3DCULL_NONE;
        RequireOk(renderer.BeginFrame(window, Black), "Begin distant scenery frame");
        const bool visible = FrameRenderer11::IsStaticObjectInView(edge, 0, 0, 82, 0, owner);
        if (visible)
            renderer.DrawStaticObject(edge, 0, 0, 82, 0, material, false, false, false, -1, owner, textures);
        const auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present distant scenery frame");
        return std::count_if(pixels.begin(), pixels.end(), [](auto pixel) { return (pixel & 0xffffffu) != 0; });
    };
    Expect(drawDistantScenery(10, 16, 90) == 0 &&
        drawDistantScenery(camera_zoom::OutdoorFogStartExtension,
            camera_zoom::OutdoorFogEndExtension, camera_zoom::OutdoorFarClip) > 100,
        "Extend outdoor scenery visibility beyond the previous fog limit");
    std::puts("FrameRenderer11 extended outdoor fog and scenery draw PASS");

    auto* caster = new TMHuman(scene);
    auto* target = new TMHuman(scene);
    scene->m_pHumanContainer->AddChild(caster, 1, 0);
    scene->m_pHumanContainer->AddChild(target, 1001, 0);
    scene->m_pMyHuman = caster;
    caster->m_moveSkillTargetID = target->m_dwID;
    caster->m_moveSkillIndex = 25;
    target->m_stScore.CurHP = 100;
    objects->m_cSelectShortSkill = 0;
    objects->m_cShortSkill[0] = 25;
    scene->m_dwOldAttackTime = 5000;
    scene->ResumeSkillApproach(6000);
    Expect(caster->m_moveSkillTargetID == target->m_dwID,
        "Arrival during the attack interval retains the cast");
    target->m_stScore.CurHP = 0;
    scene->ResumeSkillApproach(6100);
    Expect(!caster->m_moveSkillTargetID, "Cancel the retained cast if the target dies");
    std::puts("Field skill approach retains the pending cast until eligible PASS");

    EventTranslator input;
    CPSock socket;
    struct SocketScope {
        CPSock& socket;
        CPSock* previous{g_pSocketManager};
        ~SocketScope() { socket.Sock = 0; g_pSocketManager = previous; }
    } socketScope{socket};
    socket.Sock = 1;
    socket.Connecting = true;
    g_pSocketManager = &socket;

    constexpr int skill = 16;
    g_pSpell[skill] = {};
    g_pSpell[skill].TargetType = 3;
    g_pSpell[skill].Aggressive = 1;
    g_pSpell[skill].Range = 4;
    g_pSpell[skill].MaxTarget = 2;
    objects->m_stMobData.Class = 0;
    objects->m_stMobData.LearnedSkill[0] = 1u << skill;
    objects->m_cShortSkill[0] = skill;
    caster->m_vecPosition = {2105.5f, 2100.5f};
    caster->m_stScore.CurHP = 100;
    caster->m_stScore.AttackRun = 7;
    caster->m_eMotion = ECHAR_MOTION::ECMOTION_STAND01;
    caster->m_moveSkillIndex = skill;
    caster->m_moveSkillTargetID = target->m_dwID;
    caster->m_dwStartMoveTime = 7000;
    strcpy_s(caster->m_cRouteBuffer, "66666");
    target->m_vecPosition = {2109.5f, 2100.5f};
    target->m_stScore.CurHP = 100;
    for (unsigned int id : {1002u, 1003u}) {
        auto* secondary = new TMHuman(scene);
        secondary->m_vecPosition = {2110.5f, 2100.5f};
        secondary->m_stScore.CurHP = 100;
        scene->m_pHumanContainer->AddChild(secondary, id, 0);
    }
    scene->ResumeSkillApproach(7710);
    Expect(socket.nSendPosition == 0 && caster->m_moveSkillTargetID == target->m_dwID,
        "Visual arrival at speed seven precedes the authoritative movement deadline");
    socket.Sock = 0;
    scene->ResumeSkillApproach(7858);
    Expect(socket.nSendPosition == 0 && caster->m_moveSkillTargetID == target->m_dwID,
        "A blocked area attack send preserves the selected primary target");
    socket.Sock = 1;
    scene->ResumeSkillApproach(7874);
    Expect(socket.nSendPosition == sizeof(MSG_AttackTwo) && scene->m_pendingCastTarget == target->m_dwID,
        "The full secondary list cannot hide the selected primary from the two-target frame");
    Expect(!scene->m_dwSkillLastTime[skill], "An enqueued attack does not start the approach cooldown");
    MSG_Attack result{};
    result.Header.Type = MSG_Attack_Two_Opcode;
    result.Header.Size = sizeof(MSG_AttackTwo);
    result.AttackerID = caster->m_dwID;
    result.SkillIndex = skill;
    result.Motion = -1;
    result.Dam[0].TargetID = target->m_dwID;
    result.Dam[0].Damage = -3;
    scene->OnPacketAttack(&result.Header);
    Expect(scene->m_dwSkillLastTime[skill] && !scene->m_pendingCastTarget,
        "The server result confirms the attempted cast and starts the cooldown even on a miss");
    std::puts("Field skill approach waits for movement and confirms the selected target PASS");

    constexpr int poison = 40;
    Expect(WYD748_LoadSkillData("SkillData.bin", g_pSpell, _countof(g_pSpell)) &&
        g_pSpell[poison].Range == 6 && g_pSpell[poison].TargetType == 1,
        "Load the deployed Poison Mist skill data");
    TMGround ground;
    scene->m_pGround = &ground;
    g_HeightPosX = g_HeightPosY = 2048;
    g_pTimerManager->SetServerTime(10000);
    objects->m_stMobData.Class = 1;
    objects->m_stMobData.LearnedSkill[0] = 1u << (poison - 24);
    objects->m_stMobData.CurrentScore.CurHP = 100;
    objects->m_stMobData.CurrentScore.CurMP = 100;
    objects->m_cShortSkill[0] = poison;
    caster->InitPosition(2100.5f, 0, 2100.5f);
    caster->m_eMotion = ECHAR_MOTION::ECMOTION_STAND01;
    target->InitPosition(2106.5f, 0, 2100.5f);
    target->m_stScore.MaxHP = target->m_stScore.CurHP = 100;
    MSG_Action move{};
    move.Header.Type = MSG_Action_Opcode;
    move.Header.Size = sizeof(move);
    move.Header.ID = target->m_dwID;
    move.PosX = 2106;
    move.PosY = move.TargetY = 2100;
    move.TargetX = 2110;
    move.Speed = 2;
    target->OnPacketEvent(move.Header.Type, reinterpret_cast<char*>(&move));
    Expect(static_cast<int>(target->m_vecPosition.x) == 2106, "Keep the monster's visual interpolation");

    const auto beforeApproach = socket.nSendPosition;
    scene->SkillUse(2106, 2100, {}, 10000, 0, target, skill_request::Invocation::Manual);
    Expect(socket.nSendPosition == beforeApproach && !scene->m_dwSkillLastTime[poison],
        "A stationary cast honors the monster's reported out-of-range position");
    scene->SkillUse(2106, 2100, {}, 10000, 1, target, skill_request::Invocation::Manual);
    Expect(socket.nSendPosition == beforeApproach + sizeof(MSG_Action) && caster->m_moveSkillTargetID == target->m_dwID &&
        caster->m_LastSendTargetPos.x == 2104 && !scene->m_pendingCastTarget,
        "Approach the monster's reported tile before sending Poison Mist");

    SCursor cursor(0, 10, 10, 16, 16);
    owner.m_dwScreenWidth = Width;
    owner.m_dwScreenHeight = Height;
    scene->m_pMouseOverHuman = nullptr;
    caster->m_eMotion = ECHAR_MOTION::ECMOTION_RUN;
    input.OnRMousePressed();
    Expect(caster->m_moveSkillTargetID == target->m_dwID && socket.nSendPosition == beforeApproach + sizeof(MSG_Action),
        "Held right mouse samples must preserve the cast while the camera and target move");

    caster->m_vecPosition = {2104.5f, 2100.5f};
    caster->m_eMotion = ECHAR_MOTION::ECMOTION_STAND01;
    socket.Sock = 0;
    scene->ResumeSkillApproach(caster->m_dwStartMoveTime + 1200);
    Expect(caster->m_moveSkillTargetID == target->m_dwID && !scene->m_pendingCastTarget &&
        socket.nSendPosition == beforeApproach + sizeof(MSG_Action),
        "An attack that cannot enter the send queue keeps the cast pending at arrival");
    socket.Sock = 1;
    scene->ResumeSkillApproach(caster->m_dwStartMoveTime + 1216);
    Expect(socket.nSendPosition == beforeApproach + sizeof(MSG_Action) + sizeof(MSG_AttackOne) &&
        scene->m_pendingCastTarget == target->m_dwID && !scene->m_dwSkillLastTime[poison] && target->m_stScore.CurHP == 100,
        "Queue Poison Mist at reached range and wait for server confirmation");

    MSG_Attack poisonResult{};
    poisonResult.Header.Type = MSG_Attack_One_Opcode;
    poisonResult.Header.Size = kAttackOneSkillWidePacketSize;
    poisonResult.AttackerID = caster->m_dwID;
    poisonResult.SkillIndex = poison;
    poisonResult.Motion = 5;
    poisonResult.Dam[0].TargetID = target->m_dwID;
    poisonResult.Dam[0].Damage = 30;
    constexpr std::uint32_t damageTail[]{kAttackWideSignature, 1, 30};
    std::memcpy(reinterpret_cast<char*>(&poisonResult) + sizeof(MSG_AttackOne), damageTail, sizeof(damageTail));
    scene->OnPacketAttack(&poisonResult.Header);
    Expect(target->m_stScore.CurHP == 70 && scene->m_dwSkillLastTime[poison] && !scene->m_pendingCastTarget,
        "Apply the Poison Mist hit to the selected monster and start cooldown on the server result");
    scene->m_pGround = nullptr;
    std::puts("Field Poison Mist approaches the reported monster tile and applies the confirmed damage PASS");
}

std::uint32_t CheckMeshes(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures)
{
    WydMATRIX identity{};
    WydMatrixIdentity(&identity);
    owner.m_matWorld = owner.m_matView = owner.m_matProj = identity;
    owner.m_viewport = {0, 0, Width, Height, 0, 1};
    owner.m_bFog = 0;
    owner.m_dwRenderStateList[D3DRS_LIGHTING] = FALSE;
    owner.m_dwRenderStateList[D3DRS_CULLMODE] = D3DCULL_NONE;
    owner.m_dwRenderStateList[D3DRS_ALPHAFUNC] = D3DCMP_ALWAYS;
    owner.m_dwRenderStateList[D3DRS_ALPHABLENDENABLE] = FALSE;
    owner.m_dwRenderStateList[D3DRS_ZENABLE] = D3DZB_FALSE;
    renderer.SetInventoryCamera(identity, identity);

    TMMesh rigid, world, skinned;
    SetTriangle(rigid, false, false);
    SetTriangle(world, true, false);
    SetTriangle(skinned, false, true);
    LOOK_INFO look{};
    TMSkinMesh skin(&look, nullptr, 61, 0, nullptr, 0, 0, 0);
    skin.m_materials.Emissive = {0.9f, 0.6f, 0.2f, 1.0f};
    skin.m_materials.Diffuse.a = 1.0f;
    CMesh part(&skin);
    part.m_pMesh = &skinned;
    part.m_numFaces = 2;
    part.m_numPalette = 1;
    part.m_pBoneMatrix = &identity;
    part.m_pBoneOffset[0] = &identity;
    const auto checkDraw = [&](const char* name, auto draw) {
        RequireOk(renderer.BeginFrame(window, Black), name);
        draw();
        const auto pixels = Capture(renderer);
        const auto colored = std::count_if(pixels.begin(), pixels.end(),
            [](auto pixel) { return (pixel & 0xffffffu) != 0; });
        const auto sample = Pixel(pixels, Width / 2, Height / 2) & 0xffffffu;
        std::printf("FrameRenderer11 %s: %zu colored pixels, center %06X\n", name,
            static_cast<std::size_t>(colored), sample);
        Expect(colored > 1000, name);
        RequireOk(renderer.Present(), "Present mesh frame");
        return sample;
    };
    const auto unmodulated = checkDraw("Inventory ankh with white tint", [&] {
        renderer.DrawInventory(rigid, identity, skin.m_materials, 0, 0, 0, 0xffffffffu, owner);
    });
    const auto tinted = checkDraw("Inventory ankh with orange tint", [&] {
        renderer.DrawInventory(rigid, identity, skin.m_materials, 0, 0, 0, Orange, owner);
    });
    const int expectedGreen = static_cast<int>(((unmodulated >> 8) & 0xffu) * 0x44u / 0xffu);
    const int actualGreen = static_cast<int>((tinted >> 8) & 0xffu);
    Expect(unmodulated != tinted && (tinted & 0xff00ffu) == (unmodulated & 0xff0000u) &&
        std::abs(actualGreen - expectedGreen) <= 1, "The inventory draw modulates the loaded texture with the ankh tint");
    Expect(textures.m_stEffectTextureList[204].dwShowTime == 5000, "Inventory uses the ankh effect texture");
    checkDraw("World static object submission", [&] {
        renderer.DrawStaticObject(world, 0, 0, .5f, 0, skin.m_materials, false, false, false, -1, owner, textures);
    });
    checkDraw("Equipment submission", [&] {
        renderer.DrawEquipment(part, rigid, 2, identity, 'N', false, owner, textures);
    });
    checkDraw("Skinned mesh submission", [&] {
        renderer.DrawSkin(part, 0, 'N', false, false, owner, textures);
    });

    auto& state = owner.m_dwRenderStateList;
    state[D3DRS_ZENABLE] = TRUE;
    state[D3DRS_ZWRITEENABLE] = FALSE;
    state[D3DRS_ALPHABLENDENABLE] = TRUE;
    state[D3DRS_SRCBLEND] = D3DBLEND_SRCALPHA;
    state[D3DRS_DESTBLEND] = D3DBLEND_INVSRCALPHA;
    state[D3DRS_ALPHAREF] = 0xAA;
    const auto skinPass = owner.InheritSkinPass();
    using textured_draw11::Blend;
    using textured_draw11::Depth;
    Expect(skinPass.blend == Blend::Alpha && skinPass.depth == Depth::Read &&
        skinPass.MinAlpha('A') == 0 && skinPass.alphaReference == 0xAA, "Inherit the leaf skin pass");

    const auto drawSkin = [&](const textured_draw11::SkinPassState* pass) {
        RequireOk(renderer.BeginFrame(window, Black), "Begin skin pass comparison");
        renderer.DrawSkin(part, 0, 'N', false, true, owner, textures, pass);
        auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present skin pass comparison");
        return pixels;
    };
    skin.m_materials.Ambient.a = 0.0f;
    skin.m_materials.Emissive.a = 0.0f;
    skin.m_materials.Diffuse.a = 0.5f;
    const auto legacy = drawSkin(nullptr);
    Expect(Pixel(legacy, Width / 2, Height / 2) != Black, "The blended skin contributes visible pixels");
    state[D3DRS_ALPHABLENDENABLE] = FALSE;
    state[D3DRS_ZWRITEENABLE] = TRUE;
    state[D3DRS_ALPHAFUNC] = D3DCMP_GREATEREQUAL;
    state[D3DRS_ALPHAREF] = 0xFF;
    std::array<unsigned int, std::size(state)> before{};
    std::copy_n(state, before.size(), before.begin());
    Expect(drawSkin(&skinPass) == legacy, "Explicit ambient pass preserves the pixels of the equivalent legacy state");
    Expect(drawSkin(nullptr) != legacy, "The following skin uses its inherited state");
    Expect(std::equal(before.begin(), before.end(), state), "Explicit skin submission preserves all incoming slots");
    auto ordinary = owner.InheritSkinPass(true);
    Expect(ordinary.blend == Blend::Alpha && ordinary.depth == Depth::Write &&
        ordinary.MinAlpha('A') == 0xFF && ordinary.MinAlpha('C') == 0, "Inherit forced blend and texture cutout");
    ordinary.depth = Depth::Disabled;
    ordinary.SetDepthWrite(true);
    Expect(ordinary.depth == Depth::Disabled, "Ambient depth write override preserves disabled depth");
    std::puts("FrameRenderer11 explicit skin pass and following draw PASS");
    return tinted;
}

void CheckRecovery(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures,
    std::uint32_t expectedTint)
{
    RequireOk(renderer.BeginFrame(window, Black), "Begin recovery fixture frame");
    Microsoft::WRL::ComPtr<ID3D11Device> oldDevice = renderer.Device();
    TMMesh mesh;
    SetTriangle(mesh, false, false);
    Expect(mesh.NativeGeometry(renderer) != nullptr, "Cache geometry before loss");

    FrameRenderer11TestAccess::ReportDrawFailure(renderer, DXGI_ERROR_DEVICE_REMOVED);
    Expect(renderer.Present() == S_FALSE && !renderer.Active() && !renderer.Device(),
        "A failed draw abandons the frame and releases the device");
    const auto deadline = GetTickCount64() + 3000;
    HRESULT reopened;
    do {
        reopened = renderer.BeginFrame(window, Black);
        if (reopened == S_FALSE) Sleep(10);
    } while (reopened == S_FALSE && GetTickCount64() < deadline);
    RequireOk(reopened, "Reopen after device loss");
    Expect(renderer.Device() != oldDevice.Get(), "Recovery opens a different device generation");
    const auto* atlas = renderer.UITexture(texture_upload11::MinimapAtlas::Slot, textures);
    Expect(atlas && atlas->view, "Recovery rebuilds the minimap");
    Microsoft::WRL::ComPtr<ID3D11Device> atlasOwner;
    atlas->view->GetDevice(atlasOwner.GetAddressOf());
    Expect(atlasOwner.Get() == renderer.Device(), "Recovered atlas belongs to the new device");
    WydMATRIX identity{};
    WydMatrixIdentity(&identity);
    renderer.DrawInventory(mesh, identity, {}, 0, 0, 0, Orange, owner);
    Expect((Pixel(Capture(renderer), Width / 2, Height / 2) & 0xffffffu) == expectedTint,
        "Retained mesh recreates renderable geometry on the new device");
    RequireOk(renderer.Present(), "Recovered frame presents");
    CheckScreen(renderer, window);
    std::puts("FrameRenderer11 device-loss routing and resource recreation PASS");
}
}

int wmain(int argc, wchar_t** argv)
{
    std::setvbuf(stdout, nullptr, _IONBF, 0);
    if (argc != 2) {
        std::fprintf(stderr, "Usage: D3D11FrameRendererTests <7.48 runtime path>\n");
        return 2;
    }
    try {
        const auto missingAssets = std::filesystem::absolute(argv[0]).parent_path() /
            ("mesh-init-missing-" + std::to_string(GetCurrentProcessId()));
        const auto initialized = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
        Expect(SUCCEEDED(initialized), "Initialize COM");
        struct ComScope { ~ComScope() { CoUninitialize(); } } comScope;
        Expect(SetCurrentDirectoryW(argv[1]) != FALSE, "Select the fixture root");
        Window window;
        Expect(window.handle != nullptr, "Create the adapter test window");
        TimerManager timer;
        const DWORD initialTime = timer.GetServerTime();
        Expect(timer.m_dwServerTime == 0 && timer.m_time > 0 &&
            initialTime <= timeGetTime() - timer.m_dwBaseTime, "Clock starts at zero and advances before synchronization");
        timer.SetServerTime(1000);
        std::puts("Creating render device and texture tables");
        RenderDevice owner(Width, Height, 32);
        CheckDeviceInputs(owner);
        CheckMeshStartup(owner, missingAssets);
        owner.m_pTextureManager = new TextureManager;
        auto& textures = *owner.m_pTextureManager;
        strcpy_s(textures.m_stUITextureList[0].szFileName, "UI\\m0330.wyt");
        strcpy_s(textures.m_stUITextureList[1].szFileName, "UI\\m0331.wyt");
        strcpy_s(textures.m_stModelTextureList[0].szFileName, "mesh\\win011.wys");
        strcpy_s(textures.m_stEffectTextureList[204].szFileName, "Effect\\ankh01.wys");
        CheckFontStartup(timer, textures);
        auto renderer = std::make_unique<FrameRenderer11>(owner, Width, Height, D3D_DRIVER_TYPE_WARP);
        std::puts("Opening the WARP frame adapter");
        RequireOk(renderer->Open(window.handle), "Open production adapter with WARP");
        CheckScreen(*renderer, window.handle);
        CheckMinimap(*renderer, window.handle, textures);
        CheckSkyDepth(*renderer, window.handle, owner, textures);
        const auto tint = CheckMeshes(*renderer, window.handle, owner, textures);
        CheckRecovery(*renderer, window.handle, owner, textures, tint);
        auto sceneryFixture = missingAssets;
        sceneryFixture.replace_extension(".dat");
        CheckFieldScenery(*renderer, window.handle, owner, textures, sceneryFixture);
        std::puts("D3D11FrameRendererTests PASS");
        return 0;
    } catch (const std::exception& error) {
        std::fprintf(stderr, "D3D11FrameRendererTests FAIL: %s\n", error.what());
        return 1;
    }
}
