#include "pch.h"
#include "../internal/application/SkillRequestPolicy.h"
#include "../internal/application/FieldChatSubmitPolicy.h"
#include "../internal/application/InventoryTrash.h"
#include "../internal/application/LoginScenePolicy.h"
#include "../internal/application/UiText.h"
#include "../internal/render/d3d11/FrameRenderer11.h"
#include "../internal/render/effects/core/EffectVisibility.h"
#include "CameraZoom.h"
#include "CMesh.h"
#include "CFrame.h"
#include "CPSock.h"
#include "EventTranslator.h"
#include "NewApp.h"
#include "RenderDevice.h"
#include "SControl.h"
#include "SControlContainer.h"
#include "SGrid.h"
#include "HumanMovementPolicy.h"
#include "TimerManager.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMFont3.h"
#include "TMFieldScene.h"
#include "TMSelectServerScene.h"
#include "TMGround.h"
#include "TMHuman.h"
#include "TMLeaf.h"
#include "TMLight.h"
#include "TMMesh.h"
#include "TMObjectContainer.h"
#include "TMSea.h"
#include "TMSkinMesh.h"
#include "TMEffectSWSwing.h"
#include "TMTree.h"
#include "TMButterFly.h"
#include "TMFish.h"
#include "TreeAttachment.h"
#include "WYD748Assets.h"

#include <algorithm>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <limits>
#include <stdexcept>
#include <string_view>

struct FrameRenderer11TestAccess
{
    static void ReportDrawFailure(FrameRenderer11& renderer, HRESULT failure)
    {
        renderer.drawResult_ = failure;
    }
};

// Text and texture uploads use the renderer that the device owns. The product
// opens it on the GPU; this access gives the device a WARP renderer instead.
std::unique_ptr<FrameRenderer11>& NativeFrameOf(RenderDevice& device);
template <std::unique_ptr<FrameRenderer11> RenderDevice::*Member>
struct NativeFrameAccess
{
    friend std::unique_ptr<FrameRenderer11>& NativeFrameOf(RenderDevice& device) { return device.*Member; }
};
template struct NativeFrameAccess<&RenderDevice::m_nativeFrame>;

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
        base.m_dwBitCount == 32 && !base.m_bNVIDIA, "Initial device state");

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
        owner.m_dwScreenWidth = 0;
        expectInvalid("Nonpositive pick viewport");
        owner.m_dwScreenWidth = Width;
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

    // The login scene uses the native dome depth: the nearer dome hides the ground behind it.
    const auto drawDome = [&] {
        renderer.DrawSky(sky, identity, -1, 0xff808080u, owner, FrameRenderer11::SkyDepth::Dome);
    };
    RequireOk(renderer.BeginFrame(window, Black), "Begin dome before terrain frame");
    drawDome();
    drawGround();
    const auto domeFirst = sample();
    RequireOk(renderer.BeginFrame(window, Black), "Begin dome after terrain frame");
    drawGround();
    drawDome();
    Expect(Pixel(domeFirst, Width / 2, Height / 2) == skyCenter && sample() == domeFirst,
        "The login sky hides the ground beyond the dome in either draw order");
    const auto withHorizon = [&](float cameraHeight) {
        owner.m_matView._42 = -cameraHeight;
        owner.m_matProj._42 = cameraHeight;
        RequireOk(renderer.BeginFrame(window, Black), "Begin horizon frame");
        renderer.DrawSky(sky, identity, -1, 0xff808080u, owner, FrameRenderer11::SkyDepth::Background, 0xff2060a0u);
        const auto center = Pixel(sample(), Width / 2, Height / 2);
        owner.m_matView._42 = owner.m_matProj._42 = 0;
        return center & 0xffffffu;
    };
    Expect(withHorizon(5.0f) == 0x2060a0u, "The sky below the camera has the horizon color");
    Expect(withHorizon(-5.0f) == (skyCenter & 0xffffffu), "The sky above the horizon keeps its texture");
    const auto blended = withHorizon(-1.75f);
    Expect(blended != 0x2060a0u && blended != (skyCenter & 0xffffffu), "The sky blends into the horizon color");
    std::puts("FrameRenderer11 distant terrain and sky depth PASS");
}

void CheckSceneryDraw(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures)
{
    WydMatrixIdentity(&owner.m_matView);
    WydMatrixIdentity(&owner.m_matWorld);
    WydMatrixScaling(&owner.m_matProj, .4f, .4f, .1f);
    owner.m_viewport = {0, 0, Width, Height, 0, 1};
    owner.m_bFog = 0;
    owner.m_dwRenderStateList[D3DRS_CULLMODE] = D3DCULL_NONE;
    owner.m_dwRenderStateList[D3DRS_ALPHAFUNC] = D3DCMP_ALWAYS;
    owner.m_dwRenderStateList[D3DRS_ZENABLE] = D3DZB_FALSE;
    const auto draw = [&](TMObject& object, int variant) {
        object.InitObject();
        object.InitPosition(0, 0, 5);
        object.m_dwKey = 0x4567;
        Expect(!object.IsSceneryVisible(), "Reject scenery outside active sectors");
        object.m_dwKey = -1;
        Expect(object.IsSceneryVisible(), "Admit the loaded variant");
        auto& skin = *object.m_pSkinMesh;
        skin.FrameMove(0);
        skin.m_materials.Emissive = {1, 1, 1, 1};
        skin.m_materials.Diffuse.a = 1;
        Expect(skin.Render(0, 1, 0) == 1, "Build the skin pose");
        RequireOk(renderer.BeginFrame(window, Black), "Begin animated scenery frame");
        int parts = 0;
        const auto submit = [&](auto&& visit, CFrame* frame) -> void {
            if (!frame) return;
            if (auto* part = frame->m_pMesh; part && part->m_pMesh && part->m_numPalette) {
                const int row = part->m_nTextureIndex;
                Expect(row >= 0 && row < MAX_MODEL_TEXTURE, "Scenery model texture row");
                renderer.DrawSkin(*part, row, textures.m_stModelTextureList[row].cAlpha, false, false, owner, textures);
                ++parts;
            }
            visit(visit, frame->m_pFirstChild);
            visit(visit, frame->m_pSibling);
        };
        submit(submit, skin.m_pRoot);
        const auto pixels = Capture(renderer);
        const auto changed = std::count_if(pixels.begin(), pixels.end(), [](auto pixel) { return pixel != Black; });
        RequireOk(renderer.Present(), "Present animated scenery");
        std::printf("Scenery %u variant %d parts %d changed %d\n", object.m_dwObjType, variant, parts, int(changed));
        Expect(parts > 0 && changed > 0, "Animated scenery must draw");
    };
    for (int index = 0; index < 6; ++index) {
        TMButterFly butterfly(343, 0, nullptr);
        butterfly.m_stLookInfo.Skin0 = static_cast<unsigned char>(index);
        draw(butterfly, index);
    }
    for (int index = 0; index < 3; ++index) {
        TMFish fish(344, 0);
        fish.m_stLookInfo.Mesh0 = static_cast<unsigned char>(index);
        draw(fish, index);
    }
    TMTree tree(331);
    draw(tree, 0);

    TMLeaf leaf(312);
    leaf.m_stLookInfo.Skin0 = static_cast<unsigned char>(leaf.m_dwObjType - 55);
    leaf.InitObject();
    leaf.InitPosition(2118.5f, 0, 2134.5f);
    leaf.m_dwKey = 0x4567;
    auto& camera = g_pObjectManager->m_pCamera->m_cameraPos;
    const auto savedCamera = camera;
    camera = {2118.5f, 0, 2129.5f};
    WydMatrixTranslation(&owner.m_matView, -2118.5f, 0, -2129.5f);
    const auto checkLeaf = [&](float expectedOpacity, const char* message) {
        auto& opacity = leaf.m_pSkinMesh->m_materials.Diffuse.a;
        opacity = -1.0f;
        leaf.FrameMove(0);
        leaf.Render();
        Expect(opacity == expectedOpacity, message);
    };
    checkLeaf(1.0f, "Draw the Armia flowerbed inside the view despite its sector key");
    owner.m_matView._41 += 100.0f;
    checkLeaf(-1.0f, "Cull the nearby flowerbed outside the view");
    owner.m_matView._41 -= 100.0f;
    checkLeaf(1.0f, "Restore the flowerbed as soon as it returns to view");
    camera.z -= 65.0f;
    checkLeaf(-1.0f, "Cull the flowerbed beyond the leaf distance limit");
    camera = savedCamera;
    WydMatrixIdentity(&owner.m_matView);
    std::puts("Armia flowerbed visibility PASS");
}

void CheckAnimatedScenery(RenderDevice& owner, TextureManager& textures)
{
    Expect(textures.InitModelTextureList() != 0, "Load animated scenery textures");
    WydMatrixIdentity(&owner.m_matView);
    WydMatrixIdentity(&owner.m_matProj);
    owner.m_bFog = 0;
    int count = 0;
    const auto check = [&](TMObject& object) {
        object.InitObject();
        object.InitPosition(0, 0, .5f);
        if (!object.IsSceneryVisible())
            std::printf("Missing scenery type %u skin %d spring %d\n", object.m_dwObjType,
                object.m_nSkinMeshType, g_nSpringTree);
        Expect(object.m_bVisible == 1, "Loaded scenery skin intersects the camera");
        object.SetPosition(1000, 0, .5f);
        Expect(!object.IsSceneryVisible(), "Reject scenery outside the horizontal clip planes");
        object.SetPosition(0, 0, 1000);
        Expect(!object.IsSceneryVisible(), "Reject distant scenery");
        object.SetPosition(0, 0, .5f);
        Expect(object.IsSceneryVisible(), "Restore scenery after camera reentry");
        ++count;
    };
    const int previous = g_nSpringTree;
    for (int spring : {0, 1}) {
        g_nSpringTree = spring;
        for (int type = 331; type <= 378; ++type) {
            if (type > 342 && type < 351) continue;
            TMTree tree(type);
            check(tree);
        }
    }
    g_nSpringTree = previous;
    TMButterFly butterfly(343, 0, nullptr);
    check(butterfly);
    TMFish fish(344, 0);
    check(fish);
    std::printf("Animated scenery visibility PASS (%d cases)\n", count);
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
    // A four-sector billboard must not gate a nine-sector mesh.
    const Record light{504, 2117.5f, 2086.5f, 0, 0, 0, -1};
    const Record portal{1528, 2117.5f, 2086.5f, 0, 0, 0, -1};
    const float scale[] = {1, 1};
    {
        std::ofstream file(fixture, std::ios::binary);
        file.write(reinterpret_cast<const char*>(&light), sizeof(light));
        file.write(reinterpret_cast<const char*>(scale), sizeof(scale));
        file.write(reinterpret_cast<const char*>(&portal), sizeof(portal));
        Expect(file.good(), "Write mixed effect fixture");
    }
    auto* effects = new TMObjectContainer(nullptr);
    scene->AddChild(effects);
    Expect(effects->Load(fixture.string().c_str()) == 1, "Load mixed effect fixture");
    auto* group = effects->m_pGroundEffectContainer->m_pDown;
    auto* billboard = group ? group->m_pDown : nullptr;
    auto* mesh = billboard ? billboard->m_pNextLink : nullptr;
    Expect(mesh && mesh->m_pTop == group && mesh->m_pPrevLink == billboard &&
        !mesh->m_pNextLink && mesh->m_dwKey == billboard->m_dwKey, "Independent effect siblings");
    const unsigned int saved = TreeNode::s_cameraSectors[8];
    TreeNode::s_cameraSectors[8] = mesh->m_dwKey;
    Expect(!mesh->InCameraSector() && mesh->InCameraSector(TreeNode::kAllSectors), "The ninth camera sector is not a near sector");
    Expect(group->Render() == 1 && billboard->Render() == 0 && mesh->Render() != 0,
        "A hidden billboard keeps the outer sector mesh reachable");
    TreeNode::s_cameraSectors[8] = saved;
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
    Expect(socket.nSendPosition == sizeof(MSG_AttackTwo) && scene->m_pendingCast.target == target->m_dwID,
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
    g_pTimerManager->SetServerTime(scene->m_pendingCast.started + 1);
    scene->OnPacketAttack(&result.Header);
    Expect(scene->m_dwSkillLastTime[skill] && !scene->m_pendingCast.target,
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
        caster->m_LastSendTargetPos.x == 2104 && !scene->m_pendingCast.target,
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
    Expect(caster->m_moveSkillTargetID == target->m_dwID && !scene->m_pendingCast.target &&
        socket.nSendPosition == beforeApproach + sizeof(MSG_Action),
        "An attack that cannot enter the send queue keeps the cast pending at arrival");
    socket.Sock = 1;
    scene->ResumeSkillApproach(caster->m_dwStartMoveTime + 1216);
    Expect(socket.nSendPosition == beforeApproach + sizeof(MSG_Action) + sizeof(MSG_AttackOne) &&
        scene->m_pendingCast.target == target->m_dwID && !scene->m_dwSkillLastTime[poison] && target->m_stScore.CurHP == 100,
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
    g_pTimerManager->SetServerTime(scene->m_pendingCast.started + 1);
    scene->OnPacketAttack(&poisonResult.Header);
    Expect(target->m_stScore.CurHP == 70 && scene->m_dwSkillLastTime[poison] && !scene->m_pendingCast.target,
        "Apply the Poison Mist hit to the selected monster and start cooldown on the server result");
    scene->m_pGround = nullptr;
    std::puts("Field Poison Mist approaches the reported monster tile and applies the confirmed damage PASS");
    CheckAnimatedScenery(owner, textures);
    CheckSceneryDraw(renderer, window, owner, textures);
}

void CheckSkillFeedback(TMFieldScene& scene, std::wstring_view mode)
{
    scene.m_eSceneType = ESCENE_TYPE::ESCENE_FIELD;
    auto* caster = new TMHuman(&scene);
    scene.m_pHumanContainer->AddChild(caster, 1, 0);
    scene.m_pMyHuman = caster;
    auto& mob = g_pObjectManager->m_stMobData;
    auto& score = mob.CurrentScore;
    Expect(WYD748_LoadSkillData("SkillData.bin", g_pSpell, _countof(g_pSpell)) &&
        g_pSpell[73].ManaSpent == 45, "Illusion catalog");
    if (mode == L"--swing-state") {
        LOOK_INFO look{};
        TMSkinMesh skin(&look, nullptr, 61, 0, nullptr, 0, 0, 0);
        auto* prior = caster->m_pSkinMesh;
        auto* first = skin.m_pSwingEffect[0];
        auto* second = skin.m_pSwingEffect[1];
        TMEffectSWSwing left, right;
        caster->m_pSkinMesh = &skin;
        for (int mask = 0; mask < 4; ++mask) {
            skin.m_pSwingEffect[0] = mask & 1 ? &left : nullptr;
            skin.m_pSwingEffect[1] = mask & 2 ? &right : nullptr;
            caster->m_dwID = 18;
            scene.SetSkillColor(caster, 75);
            for (auto* effect : skin.m_pSwingEffect)
                if (effect) Expect(effect->m_bHide && effect->m_dwSWTextureIndex == 216, "Hidden swing");
            scene.SetSkillColor(caster, 0);
            for (auto* effect : skin.m_pSwingEffect)
                if (effect) Expect(!effect->m_bHide && effect->m_dwSWTextureIndex == 217, "Visible swing");
            caster->m_dwID = 2400;
            auto* ground = scene.m_pGround;
            scene.m_pGround = nullptr;
            scene.SetSkillColor(caster, 0);
            scene.m_pGround = ground;
            for (auto* effect : skin.m_pSwingEffect)
                if (effect) Expect(!effect->m_bHide && effect->m_dwSWTextureIndex == 221, "NPC fallback");
        }
        skin.m_pSwingEffect[0] = first;
        skin.m_pSwingEffect[1] = second;
        caster->m_pSkinMesh = prior;
        std::puts("Swing state PASS");
        return;
    }
    if (mode == L"--illusion-feedback") {
        mob.Class = 3;
        caster->m_cHide = 0;
        caster->m_stScore.CurHP = caster->m_stScore.MaxHP = 100;
        auto* effects = scene.m_pEffectContainer;
        scene.m_pEffectContainer = nullptr;
        MSG_Action action{};
        action.Header.Type = MSG_Action2_Opcode;
        action.TargetX = action.TargetY = 20;
        auto* observer = new TMHuman(&scene);
        scene.m_pHumanContainer->AddChild(observer, 2, 0);
        observer->m_cHide = 0;
        for (int mastery : {0, 10, 50, 100}) {
            for (int saving : {15, 50, 90}) {
                score.Mastery[1] = mastery;
                score.SaveMana = saving;
                const unsigned cost = 45 * (100 + mastery / 2) / 100 * (100 - saving) / 100;
                Expect(scene.SkillManaCost(73) == cost, "Adjusted eligibility");
                score.CurMP = cost + 3;
                observer->OnPacketIllusion(&action.Header);
                Expect(score.CurMP == cost + 3, "Remote illusion leaves MP unchanged");
                caster->OnPacketIllusion(&action.Header);
                Expect(score.CurMP == 3, "Local adjusted preview");
                MSG_SetHpMp vitals{};
                vitals.Hp = vitals.MaxHp = 100;
                vitals.Mp = 71;
                vitals.MaxMp = 120;
                caster->OnPacketSetHpMp(&vitals);
                Expect(score.CurMP == 71, "Authoritative MP after illusion");
            }
        }
        scene.m_pEffectContainer = effects;
        std::puts("Illusion MP PASS");
        return;
    }
    if (mode == L"--cast-decision") {
        unsigned checks = 0;
        for (int index = 0; index < 104; ++index) {
            const auto& spell = g_pSpell[index];
            for (unsigned target : {2u, 1001u}) for (bool spectral : {false,true}) {
                const bool attack = spell.Aggressive != 0;
                const int range = skill_cast::Range(spell.Range, attack, target, spectral);
                const int expected = attack ? (std::max)(3, int(spell.Range) + (target == 1001 && spectral ? 1 : 0))
                    : (std::max)(6, int(spell.Range));
                for (int x = -17; x <= 17; ++x) for (int y = -17; y <= 17; ++y) {
                    const bool inside = std::abs(x) <= expected && std::abs(y) <= expected;
                    const int distance = skill_cast::Distance(2100,2100,2100+x,2100+y);
                    Expect((distance <= range) == inside, "Direct cast target range");
                    const auto step = skill_request::ApproachDestination(2100,2100,2100+x,2100+y,range,skill_cast::Distance);
                    Expect(step.has_value() != inside && (!step ||
                        skill_cast::Distance(step->x,step->y,2100+x,2100+y) == expected), "Approach boundary");
                    ++checks;
                }
            }
        }
        Expect(skill_cast::Range(g_pSpell[42].Range,false,2,true) == 6, "Party Summon range");
        MSG_Attack request{};
        skill_cast::Tag(request);
        const unsigned serial = request.CurrentExp;
        Expect(serial && request.Rsv == skill_cast::RequestV1, "Tag a player cast");
        alignas(4) unsigned char frame[28]{};
        auto* header = reinterpret_cast<MSG_STANDARD*>(frame);
        header->Type = skill_cast::DecisionOpcode;
        header->Size = sizeof(frame);
        frame[12] = frame[13] = 1;
        frame[20] = 1;
        frame[22] = 42;
        frame[24] = 2;
        std::memcpy(frame+16,&serial,4);
        const auto now = g_pTimerManager->GetServerTime();
        scene.m_pendingCast = {2,42,serial,now,scene.CastConnection()};
        auto deliver = [&] { scene.OnPacketEvent(header->Type, reinterpret_cast<char*>(frame)); };
        for (int offset : {12,14,16,20,22,24,26}) {
            frame[offset] ^= 1;
            deliver();
            Expect(!scene.m_dwSkillLastTime[42] && scene.m_pendingCast.target == 2, "Ignore stale or malformed decisions");
            frame[offset] ^= 1;
        }
        frame[13] = 0;
        deliver();
        Expect(!scene.m_pendingCast.target && !scene.m_dwSkillLastTime[42] && !scene.m_dwOldAttackTime, "Refusal keeps both timers clear");
        frame[13] = 1;
        for (const auto& pending : {skill_cast::Pending{2,42,serial,now-3100,scene.CastConnection()},
                 skill_cast::Pending{2,42,serial,now,scene.CastConnection()+1}}) {
            scene.m_pendingCast = pending;
            deliver();
            Expect(!scene.m_pendingCast.target && !scene.m_dwSkillLastTime[42], "Expiry and generation change retire decisions");
        }
        scene.m_pendingCast = {2,42,serial,now,scene.CastConnection()};
        deliver();
        Expect(!scene.m_pendingCast.target && scene.m_dwSkillLastTime[42] && scene.m_dwOldAttackTime == scene.m_dwSkillLastTime[42],
            "Accepted decision commits once");
        scene.m_dwSkillLastTime[42] = 0;
        deliver();
        Expect(!scene.m_dwSkillLastTime[42], "Ignore duplicate decision");
        std::printf("Cast decision and %u range checks PASS\n",checks);
        return;
    }
    if (mode == L"--approach-timing") {
        for (int steps = 1; steps <= 12; ++steps) {
            for (int direction = 0; direction < 16; ++direction) {
                char route[48]{};
                for (int n = 0; n < steps; ++n)
                    route[n] = "12346789"[(direction + (direction >= 8 && n >= steps / 2)) % 8];
                TMVector2 points[48]{}, bridge[48]{}, joined[48]{};
                int end = 0, start = 0;
                caster->GenerateRouteTable(25, 25, route, points, &end);
                Expect(ground_route::LastDistinctWaypoint(points, end) == steps, "Unpadded local endpoint");
                char prefix[] = "66";
                caster->GenerateRouteTable(23, 25, prefix, bridge, &start);
                const int composed = route_bridge::Compose(bridge, start, points, 0, end, joined);
                Expect(ground_route::LastDistinctWaypoint(joined, composed) == steps + 2, "Joined endpoint");
                for (int j = 0; j < 46; ++j)
                    Expect(joined[j + 2].x == points[j].x && joined[j + 2].y == points[j].y, "Keep all padded positions");
            }
        }
        std::puts("Approach routes PASS");
        return;
    }
    auto label = [&](unsigned id) {
        char text[] = "999";
        auto* value = new SText(-1, text, 0xffffffffu, 0, 0, 90, 16, 0, 0, 1, 0);
        value->SetControlID(id);
        scene.m_pControlContainer->AddItem(value);
        return value;
    };
    auto* hud = scene.m_pSkillDam = label(1030);
    auto* character = label(1104);
    auto belt = [] { return new SGridControl(0, 1, 10, 0, 0, 320, 32, static_cast<TMEITEMTYPE>(0)); };
    scene.m_pGridSkillBelt2 = belt();
    scene.m_pGridSkillBelt3 = belt();
    MSG_FormBarV1 bar{};
    bar.Header.Size = sizeof(bar);
    memset(bar.Skill, 0xff, sizeof(bar.Skill));
    bar.Skill[0] = 0;
    bar.Skill[10] = 1;
    bar.Skill[19] = 102;
    mob.Class = 3;
    bar.Revision = 1u << 30;
    Expect(!scene.OnPacketSetShortSkill(&bar) && mob.Class == 3, "Reject zero form sequence");
    unsigned revision = 0;
    for (unsigned body = 0; body < 4; ++body)
        for (unsigned mainClass = 0; mainClass < 4; ++mainClass)
            for (unsigned alternate = 0; alternate < 4; ++alternate)
                for (unsigned active : {alternate, mainClass}) {
                    mob.Equip[0].sIndex = static_cast<short>(41 + body);
                    bar.Revision = (active << 30) | ++revision;
                    Expect(scene.OnPacketSetShortSkill(&bar) == 1 && mob.Class == active &&
                        g_pObjectManager->m_cShortSkill[0] == 24 * active &&
                        g_pObjectManager->m_cShortSkill[10] == 24 * active + 1 &&
                        g_pObjectManager->m_cShortSkill[19] == 102 && mob.Equip[0].sIndex == 41 + body,
                        "Class and both pages are independent of appearance");
                }
    score.Int = 500;
    score.Attack = 150;
    score.Level = 100;
    for (int page : {0, 1}) {
        scene.m_pGridSkillBelt3->SetVisible(page);
        scene.SelectShortSkill(0);
        Expect(g_pObjectManager->m_cSelectShortSkill == page * 10, "Select active page");
        bar.Revision = ++revision;
        bar.Skill[page * 10] = 0;
        scene.OnPacketSetShortSkill(&bar);
        Expect(strcmp(hud->GetText(), "0") && !strcmp(hud->GetText(), character->GetText()) &&
            hud->m_GCText.dwColor == character->m_GCText.dwColor, "Damage labels after acknowledgement");
        bar.Skill[page * 10 + 1] = 0;
        bar.Skill[page * 10] = -1;
        scene.OnPacketSetShortSkill(&bar);
        Expect(!strcmp(hud->GetText(), "0") && !strcmp(character->GetText(), "0"), "Clear both labels");
        scene.m_cAutoAttack = 1;
        scene.m_nAutoSkillNum = 10;
        scene.IncSkillSel();
        Expect(g_pObjectManager->m_cSelectShortSkill == page * 10 + 1 &&
            strcmp(hud->GetText(), "0") && !strcmp(hud->GetText(), character->GetText()), "Rotation refreshes damage");
    }
    std::puts("Skill feedback PASS (128 form changes)");
}

void CheckPartyRetirement(TMFieldScene& scene)
{
    scene.m_eSceneType = ESCENE_TYPE::ESCENE_FIELD;
    auto* list = new SListBox(-2, 14, 13, 0, 0, 114, 260, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, 1, 0, 0);
    scene.m_pPartyList = list;
    auto* panel = new SPanel(-2, 0, 0, 90, 90, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
    scene.m_pMiniMapPanel = panel;
    MSG_AddParty add{};
    add.Party.ID = 76;
    add.Party.MaxHp = 400;
    add.Party.Hp = 400;
    strcpy_s(add.Party.Name, "Leader");
    auto* actor = new TMHuman(&scene);
    scene.m_pHumanContainer->AddChild(actor, 76, 0);
    actor->m_nWillDie = 4;
    actor->m_stScore.MaxHP = 400;
    actor->m_stScore.CurHP = 0;
    scene.OnPacketAddParty(&add);
    Expect(actor->m_bParty && !actor->m_pInMiniMap, "Dead before roster has no marker");
    actor->DelayDelete();
    auto row = [&] { return static_cast<SListBoxPartyItem*>(list->m_pItemList[0]); };
    Expect(row()->m_nState == 4 && !actor->m_bParty, "Deferred retirement marks the leader absent");
    auto* living = new TMHuman(&scene);
    scene.m_pHumanContainer->AddChild(living, 76, 0);
    living->m_nWillDie = -1;
    living->m_stScore.CurHP = living->m_stScore.MaxHP = 400;
    scene.ProjectPartyMember(76, living);
    Expect(row()->m_nState == 2 && living->m_pInMiniMap, "New actor restores leadership");
    MSG_RemoveMob remove{};
    remove.RemoveType = 0;
    living->OnPacketRemoveMob(&remove.Header);
    scene.OnPacketAddParty(&add);
    Expect(list->m_nNumItem == 1 && row()->m_nState == 4 && !living->m_pInMiniMap && !living->m_bParty,
        "Late refresh preserves a single absent member");
    std::puts("Party retirement PASS");
}

void CheckTravelUI(TMFieldScene& scene)
{
    scene.m_eSceneType = ESCENE_TYPE::ESCENE_FIELD;
    auto* list = new SListBox(-2, 10, 10, 0, 0, 260, 200, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, 1, 0, 0);
    list->SetControlID(12545);
    scene.m_pPotalList = list;
    auto* panel = new SPanel(-2, 0, 0, 90, 90, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
    scene.m_pPotalPanel = panel;
    for (int page = 0; page < 6; ++page) {
        scene.SetVisiblePotal(1, page);
        Expect(panel->IsVisible() && list->m_nNumItem == 10 && list->GetSelectedIndex() == -1, "Fresh portal page");
        list->SetSelectedIndex(9);
        scene.m_stPotalItem.Header.ID = 1;
        list->m_nMaxCount = 9;
        scene.SetVisiblePotal(1, page);
        Expect(!panel->IsVisible() && !list->m_nNumItem && !scene.m_stPotalItem.Header.ID &&
            list->GetSelectedIndex() == -1, "Discard the old selection on insufficient capacity");
        list->m_nMaxCount = 10;
    }
    scene.SetVisiblePotal(1, 0);
    Expect(panel->IsVisible() && list->m_nNumItem == 10, "Recover portal selection");
    Expect(list->OnMouseEvent(WM_RBUTTONUP, 0, 32, 8) == 1 && list->GetSelectedIndex() == -1,
        "The release of the inventory right-click does not select a travel row");
    Expect(list->OnMouseEvent(WM_LBUTTONUP, 0, 32, 8) == 1 && list->GetSelectedIndex() == 0,
        "A left-click selects the travel row");
    scene.SetVisiblePotal(1, 6);
    Expect(!panel->IsVisible() && !list->m_nNumItem, "Reject an unavailable portal page");
    std::puts("Portal panel recovery passed");
}

void CheckInventoryTrash(TMFieldScene& scene, FrameRenderer11& renderer, HWND window, RenderDevice& owner,
    TextureManager& textures, const std::filesystem::path& evidence)
{
    Expect(ReadUIString() && textures.InitUITextureList() && textures.InitUITextureSetList(), "Load the interface tables");
    scene.m_eSceneType = ESCENE_TYPE::ESCENE_FIELD;
    Expect(owner.RestoreDeviceObjects() == S_OK, "Create the interface font");
    char layout[] = "UI\\FieldScene2.txt";
    Expect(scene.LoadRC(layout) == 1, "Load the native field interface");
    auto* controls = scene.m_pControlContainer;
    scene.m_pInvenPanel = static_cast<SPanel*>(controls->FindControl(TMP_INV_PANEL));
    scene.InitializeInventoryTrash();
    scene.InitializeInventoryTrash();
    auto* trash = controls->FindControl(B_INV_TRASH);
    auto* coin = controls->FindControl(369);
    auto* close = controls->FindControl(368);
    Expect(trash && coin && close && trash->m_pTop == scene.m_pInvenPanel && trash->m_pNextLink == close,
        "The inventory owns one trash button");
    Expect(trash->m_nPosX >= 4 && trash->m_nPosX + trash->m_nWidth <= coin->m_nPosX &&
        trash->m_nPosY + trash->m_nHeight <= scene.m_pInvenPanel->m_nHeight - 4,
        "The trash button is between the left border and the gold");

    for (auto* node = static_cast<SControl*>(controls->m_pControlRoot->m_pDown); node;
        node = static_cast<SControl*>(node->m_pNextLink))
        node->SetVisible(node == scene.m_pInvenPanel);
    scene.m_pInvenPanel->SetPos(40, -190);
    g_pObjectManager->SetCurrentScene(&scene);
    std::array<Pixels, 2> frames;
    for (int shown = 0; shown < 2; ++shown) {
        trash->SetVisible(shown);
        controls->FrameMove(0);
        RequireOk(renderer.BeginFrame(window, Black), "Begin inventory frame");
        g_pObjectManager->RenderControl();
        frames[shown] = Capture(renderer);
        RequireOk(renderer.Present(), "Present inventory frame");
    }
    int inside = 0, outside = 0;
    for (UINT y = 0; y < Height; ++y)
        for (UINT x = 0; x < Width; ++x) {
            const bool button = x >= 40 + inventory_trash::X && x < 40 + inventory_trash::X + inventory_trash::Size &&
                y >= inventory_trash::Y - 190 && y < inventory_trash::Y - 190 + inventory_trash::Size;
            if (Pixel(frames[0], x, y) != Pixel(frames[1], x, y)) ++(button ? inside : outside);
        }
    std::ofstream image(evidence, std::ios::binary);
    image << "P6\n" << Width << ' ' << Height << "\n255\n";
    for (const auto pixel : frames[1])
        image.put(static_cast<char>(pixel >> 16)).put(static_cast<char>(pixel >> 8)).put(static_cast<char>(pixel));
    Expect(inside > 200 && outside == 0, "The trash icon draws only inside its button");

    auto* human = new TMHuman(&scene);
    scene.m_pMyHuman = human;
    scene.m_pMessageBox = new SMessageBox("Message Box", 0, 0, 0);
    scene.m_pMessageBox->SetVisible(0);
    human->m_cDie = 1;
    scene.OnControlEvent(B_INV_TRASH, 0);
    Expect(!scene.m_pMessageBox->IsVisible(), "A dead player gets no deletion window");
    human->m_cDie = 0;
    scene.OnControlEvent(B_INV_TRASH, 0);
    Expect(scene.m_pMessageBox->IsVisible() &&
        scene.m_pMessageBox->m_dwMessage == chat_submit::kClearInventoryPrompt, "The trash button asks before a deletion");
    scene.OnControlEvent(4617, SMessageBox::TMC_MESSAGE_CANCEL);
    Expect(!scene.m_pMessageBox->IsVisible() && !scene.m_pMessageBox->m_dwMessage, "Cancel keeps the inventory");
    std::puts("Inventory trash button PASS");
}

void CheckLoginScenery(TimerManager& timer, ObjectManager& objects, FrameRenderer11& renderer, HWND window, RenderDevice& owner,
    TextureManager& textures, const std::filesystem::path& evidence)
{
    Expect(textures.InitModelTextureList() != 0 && textures.InitEnvTextureList() != 0, "Load the scenery textures");
    auto* scene = new TMSelectServerScene();
    objects.m_pRoot->AddChild(scene);
    g_pCurrentScene = scene;
    auto& camera = *objects.m_pCamera;
    camera.m_bStandAlone = 1;
    camera.m_fSightLength = 11.0f;
    for (const auto& demo : login_scene::Scenes) {
        auto* ground = new TMGround();
        Expect(ground->LoadTileMap(demo.terrain) != 0, "Load the login terrain");
        scene->m_pGround = ground;
        auto* region = new TMObjectContainer(ground);
        scene->m_pGroundObjectContainer->AddChild(region);
        Expect(region->Load(demo.objects) == 1, "Load the login scenery");

        const auto visible = [&](float horizon) {
            // Sectors of an earlier view must not hide a defect.
            std::fill(std::begin(TreeNode::s_cameraSectors), std::end(TreeNode::s_cameraSectors), 0u);
            camera.m_fX1 = camera.m_fX2 = camera.m_fY1 = camera.m_fY2 = 0.0f;
            camera.m_cameraPos = { demo.still.x, demo.still.y, demo.still.z };
            camera.m_fHorizonAngle = horizon;
            camera.m_fVerticalAngle = demo.still.vertical;
            camera.GetCameraPos();
            return std::count_if(region->m_pObjectList, region->m_pObjectList + region->m_nObjectIndex,
                [](TMObject* object) { return object && !object->m_bNullObj && object->isVisualKey(); });
        };
        const auto still = visible(demo.still.horizon);
        std::printf("Login scene %d: %d scenery objects near the still camera\n", static_cast<int>(demo.kind), static_cast<int>(still));
        Expect(still > 0, "The still login camera selects its scenery");
        for (int step = 1; step < 16; ++step) {
            const float turn = 0.39269909f * (static_cast<float>(step) + 0.5f);
            Expect(visible(turn) == visible(turn - 6.2831855f), "A negative camera angle selects the same scenery");
        }

        // The film ([DEMO] 1) also needs scenery at each point of its camera path.
        scene->ReadCameraPos(demo.camera);
        Expect(scene->m_nCameraLoop > 1, "Load the login camera path");
        const unsigned int filmEnd = scene->m_stCameraTick[scene->m_nCameraLoop - 1].dwTick;
        scene->m_dwStartCamTime = 1000;
        int fewest = MAX_OBJECT_LIST;
        for (unsigned int time = 0; time <= filmEnd + 1000; time += 250) {
            std::fill(std::begin(TreeNode::s_cameraSectors), std::end(TreeNode::s_cameraSectors), 0u);
            camera.m_fX1 = camera.m_fX2 = camera.m_fY1 = camera.m_fY2 = 0.0f;
            timer.SetServerTime(1000 + time);
            scene->CameraAction();
            camera.GetCameraPos();
            fewest = (std::min)(fewest, static_cast<int>(std::count_if(region->m_pObjectList,
                region->m_pObjectList + region->m_nObjectIndex,
                [](TMObject* object) { return object && !object->m_bNullObj && object->isVisualKey(); })));
        }
        std::printf("Login film %d: %u ms, at least %d scenery objects\n", static_cast<int>(demo.kind), filmEnd, fewest);
        Expect(fewest > 0, "The login film always selects its scenery");

        visible(demo.still.horizon);
        owner.m_bFog = 0;
        owner.m_viewport = {0, 0, Width, Height, 0, 1};
        g_ClipFar = 90.0f;
        WydMatrixIdentity(&owner.m_matWorld);
        RequireOk(owner.SetProjectionMatrix(), "Set the login projection");
        const auto look = camera.GetCameraLookatPos();
        owner.SetViewVector(camera.m_cameraPos, look);
        RequireOk(renderer.BeginFrame(window, Black), "Begin the login frame");
        owner.SetRenderStateBlock(1);
        owner.m_dwRenderStateList[D3DRS_LIGHTING] = FALSE;
        for (int i = 0; i < region->m_nObjectIndex; ++i)
            if (auto* object = region->m_pObjectList[i])
                object->Render();
        const auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present the login frame");
        auto file = evidence;
        file.replace_filename("login-scene-" + std::to_string(static_cast<int>(demo.kind)) + ".ppm");
        std::ofstream image(file, std::ios::binary);
        image << "P6\n" << Width << ' ' << Height << "\n255\n";
        for (const auto pixel : pixels)
            image.put(static_cast<char>(pixel >> 16)).put(static_cast<char>(pixel >> 8)).put(static_cast<char>(pixel));
        const auto drawn = std::count_if(pixels.begin(), pixels.end(), [](auto pixel) { return pixel != Black; });
        std::printf("Login scene %d: %d scenery pixels\n", static_cast<int>(demo.kind), static_cast<int>(drawn));
        if (demo.kind == login_scene::Kind::Castle)
            Expect(drawn > static_cast<int>(Width * Height / 10), "The castle fills the login background");
    }
    std::puts("Login scenery PASS");
}

// Walk in Armia Field and compare what the camera sees with what the client shows.
// The timing mode prints the cost of the same walk on the graphics card.
void CheckFieldDistance(TimerManager& timer, ObjectManager& objects, TMFieldScene& scene, FrameRenderer11& renderer,
    HWND window, RenderDevice& owner, TextureManager& textures, bool timing)
{
    Expect(textures.InitModelTextureList() != 0 && textures.InitEnvTextureList() != 0 &&
        textures.InitEffectTextureList() != 0, "Load the field textures");
    RenderDevice::m_bDungeon = 0;
    auto* ground = new TMGround();
    Expect(ground->LoadTileMap("Env\\Field2016.trn") != 0, "Load the field terrain");
    scene.m_pGround = ground;
    auto* region = new TMObjectContainer(ground);
    scene.m_pGroundObjectContainer->AddChild(region);
    Expect(region->Load("Env\\Field2016.dat") == 1, "Load the field scenery");
    auto* actor = new TMHuman(&scene);
    scene.m_pMyHuman = actor;
    auto& camera = *objects.m_pCamera;
    camera.SetFocusedObject(actor);
    camera.m_bStandAlone = 0;
    camera.m_fVerticalAngle = -0.77f;
    camera.m_fSightLength = camera.m_fWantLength = camera_zoom::FieldDefaultDistance;
    camera.m_fCamHeight = 0.33f;

    constexpr float skyOffset = 5.0f + camera_zoom::FieldDefaultDistance - 10.0f;
    owner.m_bFog = 1;
    owner.m_fFogStart = 16.0f + camera_zoom::OutdoorFogStartExtension + 5.0f;
    owner.m_fFogEnd = 33.0f + camera_zoom::OutdoorFogEndExtension + skyOffset;
    owner.m_viewport = {0, 0, Width, Height, 0, 1};
    g_ClipFar = camera_zoom::OutdoorFarClip;
    WydMatrixIdentity(&owner.m_matWorld);
    RequireOk(owner.SetProjectionMatrix(), "Set the field projection");
    const auto look = [&](float x, float y, float horizon) {
        actor->m_vecPosition = {x, y};
        actor->m_fHeight = scene.GroundGetMask(actor->m_vecPosition) * 0.1f;
        camera.m_fHorizonAngle = horizon;
        // The second call uses the view matrix of this position.
        for (int i = 0; i < 2; ++i) {
            const auto target = camera.GetCameraLookatPos();
            camera.GetCameraPos();
            owner.SetViewVector(camera.m_cameraPos, target);
        }
    };
    const auto walk = [&](bool draw) {
        using tree_attachment::Walk;
        tree_attachment::WalkTree<TreeNode>(region, [&](TreeNode* node) {
            return (draw ? node->Render() : node->FrameMove(timer.GetServerTime())) ? Walk::Descend : Walk::SkipChildren;
        });
    };

    if (timing) {
        LARGE_INTEGER frequency, start, end;
        QueryPerformanceFrequency(&frequency);
        for (const float horizon : {0.80142671f, 2.37f, 3.94f, 5.51f}) {
            double update = 0, draw = 0;
            constexpr int warmUp = 60, frames = 400;
            for (int frame = 0; frame < warmUp + frames; ++frame) {
                timer.SetServerTime(10000 + frame * 16);
                QueryPerformanceCounter(&start);
                look(2645.0f - frame * 0.04f, 2110.0f, horizon);
                walk(false);
                QueryPerformanceCounter(&end);
                if (frame >= warmUp) update += static_cast<double>(end.QuadPart - start.QuadPart);
                RequireOk(renderer.BeginFrame(window, Black), "Begin the timed frame");
                owner.SetRenderStateBlock(1);
                QueryPerformanceCounter(&start);
                ground->Render();
                walk(true);
                QueryPerformanceCounter(&end);
                if (frame >= warmUp) draw += static_cast<double>(end.QuadPart - start.QuadPart);
                RequireOk(renderer.Present(), "Present the timed frame");
            }
            const double scale = 1000.0 / frequency.QuadPart / frames;
            std::printf("Field walk, heading %.2f: update %.3f ms, draw %.3f ms\n", horizon, update * scale, draw * scale);
        }
        return;
    }

    for (auto& tile : ground->m_TileMapData)
        tile.dwColor = 0xFFFFFFFF;
    const auto drawGround = [&] {
        RequireOk(renderer.BeginFrame(window, Black), "Begin the ground frame");
        owner.SetRenderStateBlock(1);
        owner.m_dwRenderStateList[D3DRS_LIGHTING] = FALSE;
        ground->Render();
        const auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present the ground frame");
        return pixels;
    };
    // The reported point: local tile (52, 33) is at (2664, 2114).
    auto& stain = ground->m_TileMapData[33 * 64 + 52].dwColor;
    for (int step = 0; step <= 8; ++step) {
        look(2648.0f - step, 2110.0f, 0.80142671f);
        stain = 0xFFFFFFFF;
        const auto clean = drawGround();
        stain = 0xFF000000;
        const auto stained = drawGround();
        int changed = 0;
        for (size_t i = 0; i < clean.size(); ++i)
            changed += clean[i] != stained[i];
        std::printf("Ground shadow from X %d: %d pixels\n", 2648 - step, changed);
        Expect(changed > 20, "A ground shadow stays visible while the player walks");
    }

    int visible = 0;
    for (int heading = 0; heading < 8; ++heading) {
        const float horizon = 0.80142671f + heading * 0.78539816f;
        look(2624.0f, 2112.0f, horizon);
        for (int i = 0; i < region->m_nObjectIndex; ++i) {
            const auto* object = region->m_pObjectList[i];
            if (!object || !effect_visibility::InFieldView(
                    {object->m_vecPosition.x, object->m_fHeight, object->m_vecPosition.y}, 0.0f))
                continue;
            ++visible;
            Expect(object->InCameraSector(), "Scenery in the view is in a near sector");
        }
        const TMVector2 ahead{2624.0f + cosf(horizon) * 24.0f, 2112.0f + sinf(horizon) * 24.0f};
        const TMVector2 behind{2624.0f - cosf(horizon) * 50.0f, 2112.0f - sinf(horizon) * 50.0f};
        TMLight light({1.0f, 1.0f, 0.0f, 1.0f}, 1, 4.0f);
        light.InitPosition(ahead.x, actor->m_fHeight, ahead.y);
        Expect(light.IsVisible() == 1, "A light ahead of the player shows in each direction");
        light.InitPosition(behind.x, actor->m_fHeight, behind.y);
        Expect(light.IsVisible() == 0, "A light behind the camera stays out of the list");
        TMSea sea;
        sea.m_nMaskIndex = sea.m_nTextureSetIndex = 32;
        Expect(sea.InitObject() == 1, "Create the water");
        sea.InitPosition(2624.0f + cosf(horizon) * 40.0f, actor->m_fHeight, 2112.0f + sinf(horizon) * 40.0f);
        Expect(sea.IsVisible() == 1, "Distant water shows when its near edge is in the view");
    }
    Expect(visible > 100, "The walk sees scenery");
    std::puts("Field view distance PASS");
}

void CheckTextBrightness()
{
    const int previous = RenderDevice::m_nBright;
    RenderDevice::m_nBright = 100;
    SText text(-2, "first", 0xFFFFFFFF, 0, 0, 100, 16, 0, 0, 0, 0);
    text.SetTextColor(0xFFFF8020);
    Expect(text.m_GCText.pFont->m_dwColor == 0xFFC34400, "A high brightness darkens the text color");
    text.SetText(const_cast<char*>("second"), 0);
    Expect(text.m_GCText.pFont->m_dwColor == 0xFFC34400, "New text keeps the same darkened color");
    RenderDevice::m_nBright = previous;
}

void CheckPartyProjection(TMFieldScene& scene)
{
    CheckTextBrightness();
    scene.m_eSceneType = ESCENE_TYPE::ESCENE_FIELD;
    auto* list = new SListBox(-2, 14, 13, 0, 0, 114, 260, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH, 1, 0, 0);
    scene.m_pPartyList = list;
    auto* panel = new SPanel(-2, 0, 0, 90, 90, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
    scene.m_pMiniMapPanel = panel;
    for (int slot = 0; slot < 13; ++slot) {
        MSG_AddParty add{};
        add.Party.ID = static_cast<unsigned short>(50 + slot);
        add.Party.PartyIndex = static_cast<char>(slot);
        add.Party.MaxHp = 32767;
        add.Party.Hp = 1;
        strcpy_s(add.Party.Name, "Member");
        Expect(scene.OnPacketAddParty(&add) == 1, "Add absent member");
        auto* row = static_cast<SListBoxPartyItem*>(list->m_pItemList[slot]);
        auto* bar = row->m_pHpProgress;
        Expect(bar->m_nProgressWidth >= 1 && row->m_GCText.dwColor == 0xFF777777, "One HP and absent color");
        auto* actor = new TMHuman(&scene);
        scene.m_pHumanContainer->AddChild(actor, add.Party.ID, 0);
        actor->m_nWillDie = -1;
        actor->m_stScore.CurHP = 607;
        actor->m_stScore.MaxHP = 680;
        scene.ProjectPartyMember(actor->m_dwID, actor);
        Expect(actor->m_bParty && actor->m_pInMiniMap && bar->GetCurrentProgress() == 607 &&
            row->m_GCText.dwColor == (slot ? 0xFFFFFFFF : 0xFFAAAAFF), "Restore member and leader colors");
        MSG_SetHpMp hp{};
        hp.Hp = 750;
        actor->OnPacketSetHpMp(&hp);
        Expect(bar->GetCurrentProgress() == 680 && bar->GetMaxProgress() == 680, "Capped heal retains max");
        hp.MaxHp = 2000000000;
        hp.Hp = 1000000000;
        actor->OnPacketSetHpMp(&hp);
        Expect(bar->GetCurrentProgress() == 1000000000 && std::fabs(bar->m_nProgressWidth - bar->m_nWidth / 2) < 0.001f,
            "Large HP uses the new maximum before current");
        actor->m_nWillDie = 1;
        scene.ProjectPartyMember(actor->m_dwID, actor, TMFieldScene::PartyUpdate::Death);
        Expect(actor->m_bParty && !actor->m_pInMiniMap && bar->m_nProgressWidth == 0, "Dead member has no marker");
        actor->m_nWillDie = 0;
        scene.ProjectPartyMember(actor->m_dwID, actor, TMFieldScene::PartyUpdate::Roster);
        Expect(!actor->m_bParty && !actor->m_pInMiniMap && row->m_GCText.dwColor == 0xFF777777,
            "Late roster cannot restore a retiring actor");
        actor->m_nWillDie = -1;
        scene.m_pMiniMapPanel = nullptr;
        scene.ProjectPartyMember(actor->m_dwID, actor);
        Expect(actor->m_bParty && !actor->m_pInMiniMap, "Membership without minimap");
        scene.m_pMiniMapPanel = panel;
        scene.ProjectPartyMember(actor->m_dwID, actor);
        Expect(actor->m_pInMiniMap && list->m_pItemList[slot] == row && list->m_nNumItem == slot + 1,
            "Revival preserves the row");
    }
    auto* leader = g_pObjectManager->GetHumanByID(50);
    auto* first = static_cast<SListBoxPartyItem*>(list->m_pItemList[0]);
    Expect(leader && first->m_dwCharID == 50, "Stable leader");
    scene.ProjectPartyMember(50, leader, TMFieldScene::PartyUpdate::Departure);
    Expect(!leader->m_bParty && !leader->m_pInMiniMap && first->m_nState == 4, "Leader left view");
    first->m_nState = 1;
    scene.ProjectPartyMember(50, leader);
    Expect(first->m_nState == 1 && !leader->m_bParty, "Do not confirm an invitation from vitals");
    first->m_nState = 2;
    scene.m_pMyHuman = leader;
    scene.ProjectPartyMember(50, leader);
    Expect(leader->m_bParty && !leader->m_pInMiniMap, "No teammate marker for self");
    // The arrow picture points up. The minimap shows world (+1,+1) up and (+1,-1) right.
    auto* second = static_cast<SListBoxPartyItem*>(list->m_pItemList[1]);
    auto* member = g_pObjectManager->GetHumanByID(51);
    Expect(member && second->m_dwCharID == 51 && second->m_nState == 0, "Visible member");
    leader->m_vecPosition = TMVector2(2100.0f, 2100.0f);
    const auto draws = [](SListBoxPartyItem* row) {
        stGeomList lists[MAX_DRAW_CONTROL]{};
        row->FrameMove2(lists, TMVector2(0.0f, 0.0f), 0, 0);
        for (auto* node = lists[0].pHeadGeom; node; node = node->m_pNextGeom)
            if (node == &row->m_pDirection->m_GCPanel)
                return true;
        return false;
    };
    struct { float x, y, side, up; } headings[] = {{5, 5, 0, 1}, {5, -5, 1, 0}, {-5, -5, 0, -1}, {-5, 5, -1, 0}};
    for (const auto& heading : headings) {
        member->m_vecPosition = TMVector2(2100.0f + heading.x, 2100.0f + heading.y);
        const bool drawn = draws(second);
        const float angle = second->m_pDirection->m_GCPanel.fAngle;
        Expect(drawn && std::fabs(std::sin(angle) - heading.side) < 0.001f && std::fabs(std::cos(angle) - heading.up) < 0.001f,
            "The party arrow points to the member as the minimap does");
    }
    Expect(!draws(first), "No arrow for self");
    scene.ProjectPartyMember(51, member, TMFieldScene::PartyUpdate::Departure);
    Expect(!draws(second), "No arrow for a member out of view");
    Expect(second->m_pHpProgress->m_nWidth == 104.0f, "Native party HP width");
    std::puts("Party projection PASS (13 slots)");
}

void CheckMaterialSurfaces(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures)
{
    Expect(textures.InitModelTextureList() && textures.InitEffectTextureList(), "Load surface tables");
    auto load = [](int id) {
        auto* mesh = g_pMeshManager->GetCommonMeshData(id, 1, 1000);
        Expect(mesh != nullptr, "Surface fixture");
        return mesh;
    };
    auto* shield = load(2934);
    Expect(shield->TextureRow(0) == 1916 && !shield->UsesEffect(0), "Source art preserves the shield fallback");
    Expect(!g_pMeshManager->GetCommonMeshData(1924, 0, 1000), "Reject unresolved named materials");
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


    LOOK_INFO look{};
    TMSkinMesh skin(&look, nullptr, 61, 0, nullptr, 0, 0, 0);
    skin.m_materials.Emissive = {1, 1, 1, 1};
    skin.m_materials.Diffuse.a = 1;
    for (int id : {1598, 1846, 1967, 1895}) {
        auto* source = load(id);
        const unsigned subset = id == 1967 ? 2 : 0;
        const int row = source->TextureRow(subset);
        const bool effect = source->UsesEffect(subset);
        Expect((id == 1598 && effect && row == 138) || (id == 1846 && !effect && row == 279) ||
            (id == 1967 && effect && row == 407) || (id == 1895 && !effect && row == -1), "Surface binding");
        TMMesh triangle;
        SetTriangle(triangle, false, false);
        triangle.SetSkinData({-.8f,-.8f,.5f,0,0,-1,0,1, 0,.8f,.5f,0,0,-1,.5f,0,
            .8f,-.8f,.5f,0,0,-1,1,1}, {0,1,2,2,1,0}, 0, 0);
        triangle.m_nTextureIndex[0] = row;
        triangle.textureTables[0] = source->textureTables[subset];
        triangle.m_bEffect = 1;
        FrameRenderer11::EffectStyle style{};
        RequireOk(renderer.BeginFrame(window, Black), "Begin surface");
        renderer.DrawEffectMesh(triangle, identity, style, owner, 0xffffffffu);
        const auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present surface");
        const auto count = std::count_if(pixels.begin(), pixels.end(), [](auto p) { return p & 0xffffffu; });
        std::printf("Surface %d row %d pixels %zu\n", id, row, static_cast<size_t>(count));
        Expect(count > 0, "Visible material surface");
        if (row >= 0)
            Expect((effect ? textures.m_stEffectTextureList[row] : textures.m_stModelTextureList[row]).dwShowTime != 0,
                "Use the resolved table even for effect callers");
    }
    std::puts("Material surfaces PASS");
}

void CheckMaterials(FrameRenderer11& renderer, HWND window, RenderDevice& owner, TextureManager& textures)
{
    Expect(textures.InitModelTextureList() && textures.InitEffectTextureList(), "Load both material tables");
    for (const char* path : {"axe02", "\\axe02", "x\\axe02", "/axe02", "x/axe02"})
        Expect(!strcmp(msa_load::TextureBasename(path, strlen(path)), "axe02"), "Material separator");
    char stem[12]{};
    Expect(msa_load::CopyStem(stem, sizeof(stem), "12345678901X", 11) && strlen(stem) == 11,
        "Use the full bounded material field");
    unsigned ranges = 0, markers = 0, faces = 0, failed = 0;
    for (int id = 0; id < MAX_COMMON_MESH; ++id) {
        const char* path = g_pMeshManager->m_stCommonMesh[id].szFileName;
        if (!*path) continue;
        TMMesh mesh;
        if (!mesh.LoadMsa(path)) {
            std::printf("Unavailable %d %s\n", id, path);
            ++failed;
            continue;
        }
        for (unsigned j = 0; j < mesh.m_dwAttCount; ++j) {
            ++ranges;
            const int row = mesh.TextureRow(j);
            if (row < 0) {
                Expect(id == 1893 || id == 1895 || id == 1896 || id == 1922, "Only placeholder subsets lack rows");
                Expect(mesh.TextureRow(j, 1) == -1, "Offsets cannot select row zero for placeholders");
                ++markers;
                faces += mesh.m_AttRange[j].FaceCount;
            }
            if (id == 2935) Expect(row == 2019 && !mesh.UsesEffect(j), "Preserve shield fallback");
            if (id == 1549 && j == 2) Expect(row == 737 && !mesh.UsesEffect(j), "Resolve leading separator");
            if (id == 1598 || id == 1846 || (id == 1967 && j == 2) || (id >= 1555 && id <= 1559))
                std::printf("Binding %d %u %d %d\n", id, j, mesh.UsesEffect(j), row);
        }
    }
    std::printf("Ranges %u placeholders %u faces %u unavailable %u\n", ranges, markers, faces, failed);
    Expect(markers == 5 && faces == 54 && ranges >= 2140, "Check all affected subsets");
    for (int id : {10, 11, 12, 1549, 1555, 1556, 1557, 1558, 1559, 1598, 1846, 1893, 1895, 1896, 1922, 1967, 2935})
        Expect(g_pMeshManager->GetCommonMeshData(id, 0, 1000) != nullptr, "Load affected mesh");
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


    LOOK_INFO look{};
    TMSkinMesh skin(&look, nullptr, 61, 0, nullptr, 0, 0, 0);
    skin.m_materials.Emissive = {1, 1, 1, 1};
    skin.m_materials.Diffuse.a = 1;
    TMMesh triangle;
    SetTriangle(triangle, false, false);
    for (int id : {10, 11, 12, 1598, 1893}) {
        auto* source = g_pMeshManager->GetCommonMeshData(id, 0, 1000);
        triangle.m_nTextureIndex[0] = source->TextureRow(0);
        triangle.textureTables[0] = source->textureTables[0];
        const bool ankh = id == 1893;
        const int row = ankh ? 204 : source->TextureRow(0);
        Expect(ankh || source->UsesEffect(0), "Inventory retains effect rows");
        textures.m_stEffectTextureList[row].dwShowTime = 0;
        RequireOk(renderer.BeginFrame(window, Black), "Begin material frame");
        renderer.DrawInventory(triangle, identity, skin.m_materials, 0, 0, 0, ankh ? 0xffffffffu : 0, owner);
        const auto pixels = Capture(renderer);
        RequireOk(renderer.Present(), "Present material frame");
        const auto count = std::count_if(pixels.begin(), pixels.end(), [](auto p) { return p & 0xffffffu; });
        std::printf("Inventory %d effect %d pixels %zu\n", id, row, static_cast<size_t>(count));
        Expect(textures.m_stEffectTextureList[row].dwShowTime != 0, "Read the selected effect row");
        if (id != 1598) Expect(count > 0, "Visible inventory sample");
    }
    std::puts("MSA materials PASS");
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
    const bool travel = argc == 3 && std::wstring_view(argv[2]) == L"--travel-ui";
    const bool trash = argc == 3 && std::wstring_view(argv[2]) == L"--inventory-trash";
    const bool distanceTiming = argc == 3 && std::wstring_view(argv[2]) == L"--field-timing";
    const bool distance = distanceTiming || (argc == 3 && std::wstring_view(argv[2]) == L"--field-distance");
    const bool login = argc == 3 && std::wstring_view(argv[2]) == L"--login-scene";
    const bool skills = argc == 3 && (std::wstring_view(argv[2]) == L"--swing-state" || std::wstring_view(argv[2]) == L"--cast-decision" || std::wstring_view(argv[2]) == L"--skill-feedback" ||
        std::wstring_view(argv[2]) == L"--illusion-feedback" || std::wstring_view(argv[2]) == L"--approach-timing");
    const bool retirement = argc == 3 && std::wstring_view(argv[2]) == L"--party-retirement";
    const bool party = argc == 3 && std::wstring_view(argv[2]) == L"--party-projection";
    const bool surfaces = argc == 3 && std::wstring_view(argv[2]) == L"--material-surfaces";
    const bool materials = argc == 3 && std::wstring_view(argv[2]) == L"--materials";
    const bool sceneryOnly = argc == 3 && std::wstring_view(argv[2]) == L"--scenery";
    const bool drawOnly = argc == 3 && std::wstring_view(argv[2]) == L"--scenery-draw";
    if (argc != 2 && !sceneryOnly && !drawOnly && !materials && !surfaces && !party && !retirement && !skills && !travel && !trash && !login && !distance) {
        std::fprintf(stderr, "Usage: D3D11FrameRendererTests <7.48 runtime path> [--scenery|--scenery-draw|--materials|--material-surfaces|--party-projection|--party-retirement|--swing-state|--cast-decision|--skill-feedback|--illusion-feedback|--approach-timing|--travel-ui|--inventory-trash|--login-scene|--field-distance|--field-timing]\n");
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
        if (sceneryOnly || drawOnly || materials || surfaces || party || retirement || skills || travel || trash || login || distance) {
            NewApp app;
            auto* objects = new ObjectManager();
            auto* scene = new TMFieldScene();
            objects->m_pRoot->AddChild(scene);
            g_pCurrentScene = scene;
            owner.m_pTextureManager = new TextureManager;
            Expect(owner.InitMeshManager(), "Load scenery meshes");
            auto renderer = std::make_unique<FrameRenderer11>(owner, Width, Height,
                distanceTiming ? D3D_DRIVER_TYPE_HARDWARE : D3D_DRIVER_TYPE_WARP);
            RequireOk(renderer->Open(window.handle), "Open the scenery adapter");
            if (trash) {
                NativeFrameOf(owner) = std::move(renderer);
                CheckInventoryTrash(*scene, *owner.NativeFrame(), window.handle, owner, *owner.m_pTextureManager,
                    std::filesystem::path(missingAssets).replace_filename("inventory-trash.ppm"));
            } else if (login) {
                NativeFrameOf(owner) = std::move(renderer);
                CheckLoginScenery(timer, *objects, *owner.NativeFrame(), window.handle, owner, *owner.m_pTextureManager,
                    std::filesystem::path(missingAssets).replace_filename("login-scene.ppm"));
            } else if (distance) {
                NativeFrameOf(owner) = std::move(renderer);
                CheckFieldDistance(timer, *objects, *scene, *owner.NativeFrame(), window.handle, owner,
                    *owner.m_pTextureManager, distanceTiming);
            } else if (travel) {
                CheckTravelUI(*scene);
            } else if (skills) {
                CheckSkillFeedback(*scene, argv[2]);
            } else if (retirement) {
                CheckPartyRetirement(*scene);
            } else if (party) {
                CheckPartyProjection(*scene);
            } else if (surfaces) {
                CheckMaterialSurfaces(*renderer, window.handle, owner, *owner.m_pTextureManager);
            } else if (materials) {
                CheckMaterials(*renderer, window.handle, owner, *owner.m_pTextureManager);
            } else if (drawOnly) {
                Expect(owner.m_pTextureManager->InitModelTextureList() != 0, "Scenery textures");
                CheckSceneryDraw(*renderer, window.handle, owner, *owner.m_pTextureManager);
            } else {
                CheckAnimatedScenery(owner, *owner.m_pTextureManager);
            }
            return 0;
        }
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
