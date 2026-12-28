#include "D3D11Offscreen.h"
#include "../internal/platform/windows/RenderStateScope.h"
#include "../internal/render/d3d11/DeviceRecovery11.h"
#include "../internal/render/d3d11/LegacyDrawState11.h"
#include "../internal/render/d3d11/TerrainTexture11.h"
#include "../internal/application/WrappedTexture.h"
#include "../internal/render/d3d11/TexturedDraw11.h"
#include "../internal/render/d3d11/TextureUpload11.h"
#include "../internal/render/mesh/MsaLoad.h"

#include <DirectXTex.h>
#include <algorithm>
#include <cmath>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <stdexcept>
#include <string_view>
#include <vector>
#include <fcntl.h>
#include <share.h>

using namespace DirectX;
using Microsoft::WRL::ComPtr;

namespace {
constexpr UINT Side = 256;
constexpr std::uint32_t Background = 0xFF132731;
constexpr float ClearColor[] = {0x13 / 255.0f, 0x27 / 255.0f, 0x31 / 255.0f, 1.0f};

using render_test::Check;
using render_test::Require;
using Offscreen = render_test::Offscreen<Side, Side>;

ComPtr<ID3D11ShaderResourceView> LoadWrapped(ID3D11Device* device, const std::filesystem::path& path,
    UINT levels = 1, DXGI_FORMAT format = DXGI_FORMAT_UNKNOWN)
{
    const bool dds = _wcsicmp(path.extension().c_str(), L".wys") == 0;
    int descriptor = -1, size = 0;
    Check(_wsopen_s(&descriptor, path.c_str(), _O_RDONLY | _O_BINARY, _SH_DENYNO, 0) == 0,
        "Open 7.48 wrapped texture");
    constexpr char footer[] = "TRUEVISION-XFILE.";
    const std::unique_ptr<char[]> bytes(wrapped_texture::Read(descriptor, dds, footer, size));
    Check(bytes != nullptr, "Unwrap 7.48 texture");
    ComPtr<ID3D11ShaderResourceView> view;
    texture_upload11::Options options{};
    options.levels = levels;
    options.format = format;
    options.filter = levels == 1 ? texture_decode::Filter::Copy : texture_decode::Filter::Box;
    options.colorKey = dds ? 0 : 0xFF000000;
    Require(texture_upload11::Load(device, bytes.get(), static_cast<UINT>(size + (dds ? 0 : sizeof(footer))),
        options, view.GetAddressOf()), "Upload 7.48 texture");
    return view;
}

template<class T>
void Read(std::ifstream& file, T* data, size_t count)
{
    Check(static_cast<bool>(file.read(reinterpret_cast<char*>(data),
        static_cast<std::streamsize>(count * sizeof(T)))), "Read test mesh or baseline");
}

struct Model {
    textured_draw11::Geometry geometry;
    XMFLOAT4X4 transform;
};

Model LoadArmor(ID3D11Device* device, const std::filesystem::path& path)
{
    std::ifstream file(path, std::ios::binary | std::ios::ate);
    Check(file && file.tellg() > 0 && file.tellg() <= 1024 * 1024, "Read test mesh size");
    const auto end = file.tellg();
    file.seekg(0);

    std::uint32_t header[3]{}, indexBytes = 0, vertexBytes = 0;
    msa_load::Range range{};
    char texture[msa_load::TextureFieldBytes]{};
    Read(file, header, 3);
    Check(header[0] == 274 && header[1] == 32 && header[2] == 1
        && msa_load::ValidHeader(header[0], header[1], header[2]), "Expect named armor fixture format");
    Read(file, &range, 1);
    Read(file, texture, sizeof(texture));
    Read(file, &indexBytes, 1);
    Check(msa_load::ValidIndexBytes(indexBytes, static_cast<std::uint64_t>(end - file.tellg())),
        "Validate armor fixture indices");
    std::vector<std::uint16_t> indices(indexBytes / sizeof(std::uint16_t));
    Read(file, indices.data(), indices.size());
    Read(file, &vertexBytes, 1);
    msa_load::VertexPlan plan;
    Check(msa_load::PlanVertices(header[0], header[1], vertexBytes,
        static_cast<std::uint64_t>(end - file.tellg()), plan)
        && msa_load::RangesFit(&range, 1, plan.vertices, static_cast<std::uint32_t>(indices.size())),
        "Validate armor fixture geometry");

    std::vector<textured_draw11::Vertex> vertices(plan.vertices);
    for (auto& vertex : vertices) {
        float fields[8]{};
        Read(file, fields, 8);
        vertex = {{fields[0], fields[1], fields[2]}, {fields[6], fields[7]}};
    }
    auto low = XMLoadFloat3(&vertices[0].position);
    auto high = low;
    for (const auto& vertex : vertices) {
        const auto position = XMLoadFloat3(&vertex.position);
        low = XMVectorMin(low, position);
        high = XMVectorMax(high, position);
    }
    XMFLOAT3 dimensions;
    XMStoreFloat3(&dimensions, high - low);
    const float factor = 0.95f / (std::max)({dimensions.x, dimensions.y, dimensions.z});
    const auto world = XMMatrixTranslationFromVector((low + high) * -0.5f)
        * XMMatrixScaling(factor, factor, factor) * XMMatrixRotationRollPitchYaw(-0.31f, 0.54f, 0.19f);
    const auto view = XMMatrixLookAtLH(XMVectorSet(0.45f, 0.3f, -1.8f, 0),
        XMVectorZero(), XMVectorSet(0, 1, 0, 0));
    const auto projection = XMMatrixPerspectiveFovLH(0.83f, 1, 0.1f, 10);
    Model model;
    XMStoreFloat4x4(&model.transform, world * view * projection);
    Require(model.geometry.Create(device, vertices.data(), plan.vertices,
        indices.data() + range.FirstIndex(), range.FaceCount * 3), "Upload armor geometry");
    return model;
}

void CheckTerrainRetry(Offscreen& screen, textured_draw11::Pipeline& pipeline)
{
    using namespace textured_draw11;
    TerrainTexture11 cache;
    HRESULT frameResult = S_OK;
    unsigned attempts = 0;
    unsigned char green[22]{};
    green[2] = 2;
    green[12] = green[14] = 1;
    green[16] = 32;
    green[17] = 0x28;
    green[19] = green[21] = 255;
    const auto load = [&](ID3D11ShaderResourceView** output) {
        ++attempts;
        if (attempts == 1) return E_FAIL; // Temporarily unreadable.
        const auto bytes = attempts == 2 ? 10u : static_cast<UINT>(sizeof(green));
        return texture_upload11::Load(screen.device.Get(), green, bytes, {}, output);
    };
    constexpr DWORD start = 0xffffff00u;
    Check(!cache.Get(start, frameResult, load), "Unreadable terrain accepted");
    cache.Expire();
    Check(!cache.Get(start + 1, frameResult, load) && attempts == 1, "Terrain failure retried per tile");
    Check(!cache.Get(start + TerrainTexture11::RetryMs, frameResult, load) && attempts == 2, "Invalid terrain uploaded");
    constexpr DWORD restored = start + 2 * TerrainTexture11::RetryMs;
    TerrainTile tile{};
    tile.front = cache.Get(restored, frameResult, load);
    Check(tile.front && cache.Get(restored, frameResult, load) == tile.front && attempts == 3, "Terrain did not recover");
    tile.overlay = TerrainOverlay::Disabled;
    for (size_t i = 0; i < tile.vertices.size(); ++i) {
        tile.vertices[i].position = {i % 2 ? 0.8f : -0.8f, i / 2 ? -0.8f : 0.8f, 0.5f};
        tile.vertices[i].uv = {0.5f, 0.5f};
    }
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, XMMatrixIdentity());
    screen.Begin(ClearColor);
    Require(pipeline.DrawTerrain(screen.context.Get(), &tile, 1, transform, Side, Side, {}), "Draw recovered terrain");
    const auto pixels = screen.Read();
    Check(std::count(pixels.begin(), pixels.end(), 0xff00ff00u) > Side * Side / 5, "Recovered tile stayed invisible");

    for (const HRESULT loss : {DXGI_ERROR_DEVICE_REMOVED, DXGI_ERROR_DEVICE_RESET}) {
        TerrainTexture11 missing;
        frameResult = S_OK;
        Check(!missing.Get(restored, frameResult, [=](auto**) { return loss; }) && frameResult == loss,
            "Terrain upload hid the device failure");
        RecordUploadResult11(loss == DXGI_ERROR_DEVICE_REMOVED ? DXGI_ERROR_DEVICE_RESET : DXGI_ERROR_DEVICE_REMOVED,
            frameResult);
        bool submitted = false;
        DrawIfFrameReady11(frameResult, [&] {
            submitted = true;
            return pipeline.DrawTerrain(screen.context.Get(), &tile, 1, transform, Side, Side, {});
        });
        Check(!submitted && frameResult == loss, "Cached sampler draw replaced the first upload failure");
        frameResult = S_OK;
        Check(missing.Get(restored + 1, frameResult, load) && frameResult == S_OK,
            "Device failure throttled the next usable terrain upload");
    }
}

// One large draw must not make each later small draw discard the complete buffer.
// Unused vertices before the quad shift its indices, so a wrong range draws a wrong color.
void CheckWorldStream(Offscreen& screen, textured_draw11::Pipeline& pipeline)
{
    using namespace textured_draw11;
    constexpr UINT Cells = 16, Quads = Cells * Cells, Rounds = 60;
    constexpr UINT VertexRing = 1024 * 1024 / sizeof(Vertex);
    constexpr std::uint16_t face[] = {0, 1, 2, 2, 1, 3};
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, XMMatrixIdentity());
    WorldMeshStyle style;
    style.replaceVertexColor = false;
    const PassState pass{Blend::Opaque, Depth::Disabled, Sampling::LinearWrap};
    UINT vertexRestarts = 0, indexRestarts = 0;
    const auto colorOf = [](UINT cell, UINT salt) { return 0xff000000u | cell << 16 | (255 - cell) << 8 | salt; };
    const auto draw = [&](UINT cell, std::uint32_t color, UINT unused, bool indexed) {
        const float left = -1 + 2.0f * (cell % Cells) / Cells, top = 1 - 2.0f * (cell / Cells) / Cells;
        const auto corner = [&](UINT i) {
            Vertex vertex{};
            vertex.position = {left + (i % 2) * 2.0f / Cells, top - (i / 2) * 2.0f / Cells, 0.5f};
            vertex.color = color;
            return vertex;
        };
        std::vector<Vertex> vertices;
        std::vector<std::uint16_t> indices;
        if (indexed) {
            vertices.resize(unused);
            for (auto& vertex : vertices) {
                vertex = corner(0);
                vertex.color = 0xffff00ff;
            }
            for (UINT i = 0; i < 4; ++i) vertices.push_back(corner(i));
            for (const auto index : face) indices.push_back(static_cast<std::uint16_t>(unused + index));
            if (cell % 2) indices.push_back(0); // An odd count leaves the next offset unaligned.
        } else {
            for (const auto index : face) vertices.push_back(corner(index));
        }
        Require(pipeline.DrawWorldStream(screen.context.Get(), vertices.data(), static_cast<UINT>(vertices.size()),
            indexed ? indices.data() : nullptr, static_cast<UINT>(indices.size()),
            D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST, nullptr, transform, Side, Side, pass, style), "Draw world stream");
        ComPtr<ID3D11Buffer> buffer;
        UINT stride = 0, offset = 0;
        screen.context->IAGetVertexBuffers(0, 1, buffer.GetAddressOf(), &stride, &offset);
        vertexRestarts += offset == 0;
        if (indexed) {
            DXGI_FORMAT format{};
            screen.context->IAGetIndexBuffer(buffer.ReleaseAndGetAddressOf(), &format, &offset);
            Check(format == DXGI_FORMAT_R16_UINT && offset % 4 == 0, "World stream index binding");
            indexRestarts += offset == 0;
        }
    };
    const auto checkRound = [&](UINT salt, bool indexed) {
        screen.Begin(ClearColor);
        for (UINT cell = 0; cell < Quads; ++cell) draw(cell, colorOf(cell, salt), cell % 7, indexed);
        const auto pixels = screen.Read();
        for (UINT cell = 0; cell < Quads; ++cell) {
            const UINT x = (cell % Cells) * Side / Cells + Side / Cells / 2;
            const UINT y = (cell / Cells) * Side / Cells + Side / Cells / 2;
            Check((pixels[y * Side + x] & 0x00ffffffu) == (colorOf(cell, salt) & 0x00ffffffu),
                "World stream drew a wrong range");
        }
    };

    screen.Begin(ClearColor);
    draw(0, colorOf(0, 1), 5000, true); // More vertices than the largest water surface and area effect.
    vertexRestarts = indexRestarts = 0;
    for (UINT round = 0; round < Rounds; ++round) checkRound(round, true);
    std::printf("World stream: %u small draws, %u vertex and %u index restarts\n", Rounds * Quads, vertexRestarts, indexRestarts);
    Check(vertexRestarts && indexRestarts, "World stream did not wrap");
    Check((vertexRestarts + indexRestarts) * 100 < Rounds * Quads, "Small draws discard the complete stream buffer");
    checkRound(101, false);
    draw(0, colorOf(0, 1), VertexRing, true); // Larger than the ring: the buffer grows.
    checkRound(102, true);
}

void CheckRecoveryBudget()
{
    DeviceRecovery11 recovery;
    Check(recovery.Failure(E_INVALIDARG, S_OK, 0, false) == E_INVALIDARG, "Invalid draw accepted");
    Check(recovery.Failure(DXGI_ERROR_DEVICE_REMOVED, S_OK, 0, false) == S_FALSE, "First device removal escaped");
    Check(!recovery.Ready(1) && recovery.Ready(250), "Recovery did not defer reopen");
    Check(recovery.Failure(E_FAIL, S_OK, 250, true) == S_FALSE, "Failed reopen closed the client");
    Check(recovery.Failure(DXGI_ERROR_DEVICE_RESET, S_OK, 750, false) == S_FALSE, "Second device loss escaped");
    Check(recovery.Failure(E_FAIL, DXGI_ERROR_DEVICE_REMOVED, 1500, false) == E_FAIL, "Recovery exceeded its budget");
    recovery.Presented();
    Check(!recovery.Pending() && recovery.Ready(1501), "Successful present did not replenish recovery");
}

void CheckLegacyDrawState()
{
    using namespace textured_draw11;
    static_assert(D3DCULL_NONE == 1 && D3DCULL_CW == 2 && D3DCULL_CCW == 3);
    static_assert(D3DBLEND_DESTCOLOR == 9 && D3DRS_ALPHABLENDENABLE == 27 &&
        D3DRS_DIFFUSEMATERIALSOURCE == 145);
    static_assert(legacy_draw_state11::CullMode(1) == Cull::None &&
        legacy_draw_state11::CullMode(2) == Cull::Clockwise &&
        legacy_draw_state11::CullMode(3) == Cull::CounterClockwise);

    unsigned int state[256]{};
    state[D3DRS_DESTBLEND] = 6;
    state[D3DRS_SRCBLEND] = 2;
    state[D3DRS_ALPHATESTENABLE] = 1;
    state[D3DRS_ZWRITEENABLE] = 1;
    state[D3DRS_ALPHAREF] = 170;
    const auto draw = [&] {
        const ScopedSkinRenderState drawState(state);
        state[D3DRS_ALPHABLENDENABLE] = 1;
        state[D3DRS_DESTBLEND] = 9;
        state[D3DRS_SRCBLEND] = 5;
        state[D3DRS_ZWRITEENABLE] = 0;
        state[D3DRS_ALPHAREF] = 0;
        Check(legacy_draw_state11::SkinBlend(state) == Blend::SourceAlphaDestinationColor,
            "Raw destination-color state selected the wrong DX11 blend");
        {
            const ScopedRenderState<D3DRS_ALPHATESTENABLE, D3DRS_DESTBLEND> bodyState(state);
            state[D3DRS_ALPHATESTENABLE] = 0;
            state[D3DRS_DESTBLEND] = 2;
            Check(legacy_draw_state11::SkinBlend(state) == Blend::Additive, "Additive body blend was not selected");
        }
        Check(state[D3DRS_ALPHATESTENABLE] == 1 && state[D3DRS_DESTBLEND] == 9,
            "The cape inherited the body-only state");
    };
    draw();
    Check(state[D3DRS_ALPHABLENDENABLE] == 0 && state[D3DRS_DESTBLEND] == 6 && state[D3DRS_SRCBLEND] == 2 &&
        state[D3DRS_ZWRITEENABLE] == 1 && state[D3DRS_ALPHAREF] == 170,
        "The next draw inherited an earlier draw's render state");
    std::puts("Legacy cull and blend translation, nested draw state PASS");
}

void CheckAlphaAndDepth(Offscreen& screen, textured_draw11::Pipeline& pipeline)
{
    // Two uncompressed BGRA texels, top origin and eight alpha bits. The
    // opaque black first pixel becomes a transparent color-key pixel.
    unsigned char keyed[26]{};
    keyed[2] = 2;
    keyed[12] = 2;
    keyed[14] = 1;
    keyed[16] = 32;
    keyed[17] = 0x28;
    keyed[21] = 255;
    keyed[24] = 255;
    keyed[25] = 128;
    ComPtr<ID3D11ShaderResourceView> decal;
    texture_upload11::Options options{};
    options.colorKey = 0xFF000000;
    Require(texture_upload11::Load(screen.device.Get(), keyed, sizeof(keyed), options,
        decal.GetAddressOf()), "Upload color-key fixture");
    ComPtr<ID3D11ShaderResourceView> tinyMipChain;
    options.levels = 4;
    Require(texture_upload11::Load(screen.device.Get(), keyed, sizeof(keyed), options,
        tinyMipChain.GetAddressOf()), "Clamp mip levels for a 2x1 texture");
    D3D11_SHADER_RESOURCE_VIEW_DESC mipView{};
    tinyMipChain->GetDesc(&mipView);
    Check(mipView.Texture2D.MipLevels == 2, "A 2x1 texture has exactly two mip levels");

    auto* previous = decal.Get();
    Check(FAILED(texture_upload11::Load(screen.device.Get(), keyed, 12, {}, &previous))
        && previous == decal.Get(), "Partial texture replaced the existing view");

    keyed[19] = keyed[23] = 255;
    keyed[24] = 0;
    keyed[25] = 255;
    ComPtr<ID3D11ShaderResourceView> green;
    Require(texture_upload11::Load(screen.device.Get(), keyed, sizeof(keyed), {}, green.GetAddressOf()),
        "Upload opaque green texture");
    const textured_draw11::Vertex quad[] = {
        {{-0.75f, 0.75f, 0}, {0, 0}},
        {{0.75f, 0.75f, 0}, {1, 0}},
        {{0.75f, -0.75f, 0}, {1, 1}},
        {{-0.75f, -0.75f, 0}, {0, 1}}
    };
    textured_draw11::Geometry geometry;
    constexpr std::uint16_t indices[] = {0, 1, 2, 0, 2, 3};
    Require(geometry.Create(screen.device.Get(), quad, ARRAYSIZE(quad), indices, ARRAYSIZE(indices)),
        "Upload test quad");
    constexpr std::uint16_t invalid[] = {0, 4, 2};
    Check(FAILED(geometry.Create(screen.device.Get(), quad, ARRAYSIZE(quad), invalid, ARRAYSIZE(invalid))),
        "Out-of-range vertex was accepted");

    XMFLOAT4X4 front, middle, rear;
    XMStoreFloat4x4(&front, XMMatrixTranslation(0, 0, 0.25f));
    XMStoreFloat4x4(&middle, XMMatrixTranslation(0, 0, 0.5f));
    XMStoreFloat4x4(&rear, XMMatrixTranslation(0, 0, 0.75f));
    screen.Begin(ClearColor);
    pipeline.Draw(screen.context.Get(), geometry, green.Get(), middle, Side, Side, false);
    pipeline.Draw(screen.context.Get(), geometry, decal.Get(), rear, Side, Side, false);
    pipeline.Draw(screen.context.Get(), geometry, decal.Get(), front, Side, Side, true);
    const auto pixels = screen.Read();
    Check(pixels[Side * 128 + 80] == 0xFF00FF00, "Color key changed background color");
    Check((pixels[Side * 128 + 176] & 0x00FFFFFF) == 0x00807F00, "Unexpected alpha or depth output");
    Check(pixels[0] == Background, "Test quad changed clear color outside its coverage");
    std::puts("Color key, alpha blend, depth ordering and rejection PASS");

    textured_draw11::WorldMeshStyle style;
    style.surface.cull = legacy_draw_state11::CullMode(3);
    style.textureAlphaOnly = true;
    style.minAlpha = 170;
    screen.Begin(ClearColor);
    const textured_draw11::PassState pass;
    constexpr msa_load::Range secondFace{0, 1, 1, 0, ARRAYSIZE(quad)};
    Check(msa_load::RangesFit(&secondFace, 1, ARRAYSIZE(quad), ARRAYSIZE(indices)),
        "A nonzero first face must be a valid range");
    Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, secondFace.FirstIndex(), 3, green.Get(), middle,
        Side, Side, pass, style), "Draw second world attribute range");
    Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 0, 6, decal.Get(), front,
        Side, Side, pass, style), "Draw clipped foreground world attribute");
    Check(FAILED(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 3, 6, green.Get(), rear,
        Side, Side, pass, style)), "World attribute read beyond the index buffer");
    const auto world = screen.Read();
    Check(world[Side * 176 + 80] == 0xFF00FF00 && world[Side * 80 + 176] == Background,
        "World draw ignored its index range, cull direction, or alpha reference");
    std::puts("World attribute ranges, cull and alpha reference PASS");

    constexpr auto translucentPixel = Side * 80 + 176;
    for (auto* mask : {static_cast<ID3D11ShaderResourceView*>(nullptr), green.Get()}) {
        auto fallback = pass;
        fallback.overlay = mask;
        auto fallbackStyle = style;
        const auto sample = [&](std::uint8_t alphaReference) {
            fallbackStyle.minAlpha = alphaReference;
            screen.Begin(ClearColor);
            Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 0, 6, decal.Get(), front,
                Side, Side, fallback, fallbackStyle), "Draw incomplete skin dye fallback");
            return screen.Read()[translucentPixel];
        };
        Check(sample(0) != Background && sample(style.minAlpha) == Background,
            "The fallback must preserve alpha rejection with and without a dye mask");
    }
    std::puts("Incomplete skin dye fallback alpha reference PASS");

    {
        auto foggedStyle = style;
        foggedStyle.minAlpha = 0;
        foggedStyle.surface.fog = {{0, 0, 1}, {0, 0, 0, 0}, 10, 20};
        const auto sample = [&](float depth, float vanish) {
            foggedStyle.surface.fog.viewDepth = {0, 0, 0, depth};
            foggedStyle.surface.fog.vanish = vanish;
            screen.Begin(ClearColor);
            Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 0, 6, green.Get(), front,
                Side, Side, pass, foggedStyle), "Draw fogged scenery");
            const auto result = screen.Read();
            int covered = 0;
            for (int y = 100; y < 120; ++y)
                for (int x = 70; x < 90; ++x) covered += result[Side * y + x] != Background;
            return covered;
        };
        Check(sample(20.0f, 0) == 400 && sample(25.0f, 0) == 400,
            "Without the outdoor rule, fogged scenery stays opaque");
        Check(sample(15.0f, 0.3f) == 400 && sample(17.0f, 0.3f) == 400,
            "Near scenery must not dissolve");
        const int half = sample(18.5f, 0.3f);
        Check(half > 140 && half < 260, "Scenery must dissolve gradually before the fog end");
        Check(sample(20.0f, 0.3f) == 0 && sample(25.0f, 0.3f) == 0,
            "Scenery past the fog must leave the sky visible");
    }
    std::puts("Outdoor scenery dissolves before the fog end PASS");

    XMFLOAT4X4 treeTransform, nextTransform;
    XMStoreFloat4x4(&treeTransform, XMMatrixTranslation(-0.5f, 0, 0.5f));
    XMStoreFloat4x4(&nextTransform, XMMatrixTranslation(0.5f, 0, 0.5f));
    unsigned int state[256]{};
    state[D3DRS_ALPHAREF] = 37;
    const auto draw = [&](const XMFLOAT4X4& transform, ID3D11ShaderResourceView* texture) {
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);
        Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 0, 6, texture, transform,
            Side, Side, pass, style), "Draw adjacent world objects");
    };
    const auto drawTree = [&](unsigned int alphaRef) {
        const ScopedRenderState<D3DRS_ALPHAREF> drawState(state);
        state[D3DRS_ALPHAREF] = alphaRef;
        draw(treeTransform, green.Get());
    };
    for (const unsigned int treeAlpha : {170u, 255u}) {
        screen.Begin(ClearColor);
        drawTree(treeAlpha);
        draw(nextTransform, decal.Get());
        const auto treeFirst = screen.Read();
        screen.Begin(ClearColor);
        draw(nextTransform, decal.Get());
        drawTree(treeAlpha);
        const auto treeLast = screen.Read();
        constexpr auto nextPixel = Side * 128 + 224;
        Check(treeFirst[nextPixel] != Background && treeFirst[nextPixel] == treeLast[nextPixel],
            "A prior tree draw clipped another object's semitransparent texture");
    }
    std::puts("Tree alpha reference is local to its draw PASS");

    for (const auto anisotropy : {8u, 1u, 8u}) {
        for (const bool mipmapped : {true, false, true}) {
            style.surface.anisotropy = anisotropy;
            style.surface.frontMipmapped = mipmapped;
            Require(pipeline.DrawWorldMesh(screen.context.Get(), geometry, 0, 6, green.Get(), middle,
                Side, Side, pass, style), "Draw with the selected sampler pair");
            ID3D11SamplerState* samplers[2]{};
            screen.context->PSGetSamplers(0, ARRAYSIZE(samplers), samplers);
            for (UINT slot = 0; slot < ARRAYSIZE(samplers); ++slot) {
                ComPtr<ID3D11SamplerState> sampler;
                sampler.Attach(samplers[slot]);
                Check(sampler != nullptr, "World sampler was not bound");
                D3D11_SAMPLER_DESC desc{};
                sampler->GetDesc(&desc);
                const bool useMipmaps = slot == 0 && mipmapped;
                const auto filter = anisotropy > 1 ? D3D11_FILTER_ANISOTROPIC :
                    (useMipmaps ? D3D11_FILTER_MIN_MAG_MIP_LINEAR : D3D11_FILTER_MIN_MAG_LINEAR_MIP_POINT);
                const bool correct = desc.Filter == filter && (anisotropy == 1 || desc.MaxAnisotropy == anisotropy) &&
                    desc.AddressU == D3D11_TEXTURE_ADDRESS_WRAP &&
                    (useMipmaps ? desc.MaxLOD > 0.0f : desc.MaxLOD == 0.0f);
                if (!correct)
                    std::fprintf(stderr, "Sampler slot %u at %ux, mips %u: filter %u, anisotropy %u, address %u, max LOD %g\n",
                        slot, anisotropy, useMipmaps ? 1u : 0u, static_cast<unsigned>(desc.Filter),
                        desc.MaxAnisotropy, static_cast<unsigned>(desc.AddressU), static_cast<double>(desc.MaxLOD));
                Check(correct, "Sampler key change selected the wrong anisotropy or mip settings");
            }
        }
    }
    std::puts("World sampler anisotropy and mip key changes PASS");
}

void CheckTextureCorpus(ID3D11Device* device, const std::filesystem::path& runtime)
{
    UINT files = 0;
    for (const auto& entry : std::filesystem::recursive_directory_iterator(runtime)) {
        if (!entry.is_regular_file()) continue;
        const auto extension = entry.path().extension();
        if (_wcsicmp(extension.c_str(), L".wys") && _wcsicmp(extension.c_str(), L".wyt")) continue;
        try {
            for (const UINT levels : {1U, 4U}) {
                for (const auto format : {DXGI_FORMAT_UNKNOWN, DXGI_FORMAT_B8G8R8A8_UNORM, DXGI_FORMAT_B4G4R4A4_UNORM}) {
                    const auto view = LoadWrapped(device, entry.path(), levels, format);
                    D3D11_SHADER_RESOURCE_VIEW_DESC description{};
                    view->GetDesc(&description);
                    Check(description.ViewDimension == D3D11_SRV_DIMENSION_TEXTURE2D
                        && description.Texture2D.MipLevels == levels, "Unexpected texture view shape");
                }
            }
        } catch (...) {
            std::fprintf(stderr, "Texture corpus fixture: %ls\n", entry.path().c_str());
            throw;
        }
        ++files;
    }
    Check(files >= 3300, "Missing shipped texture fixtures");
    std::printf("%u wrapped textures, %u upload cases PASS\n", files, 6 * files);
}
}

int wmain(int argc, wchar_t* argv[])
{
    if (argc < 3 || argc > 4) {
        std::fputs("Usage: D3D11RenderTests <client748 assets> <warp|hardware> [--corpus]\n", stderr);
        return 2;
    }
    try {
        const std::filesystem::path runtime(argv[1]);
        const std::wstring driver(argv[2]);
        const bool checkCorpus = argc == 4;
        Check(!checkCorpus || std::wstring_view(argv[3]) == L"--corpus", "Expected --corpus");
        Check(driver == L"warp" || driver == L"hardware", "Use warp or hardware");
        Offscreen screen(driver == L"warp" ? D3D_DRIVER_TYPE_WARP : D3D_DRIVER_TYPE_HARDWARE);
        textured_draw11::Pipeline pipeline;
        Require(pipeline.Create(screen.device.Get()), "Create textured pipeline");
        CheckLegacyDrawState();
        CheckAlphaAndDepth(screen, pipeline);
        CheckRecoveryBudget();
        CheckTerrainRetry(screen, pipeline);
        CheckWorldStream(screen, pipeline);
        std::puts("Repeated device loss, bounded reopen and same-device terrain retry PASS");

        const auto mipChain = LoadWrapped(screen.device.Get(), runtime / "mesh/aabarrack.wys", 4);
        const auto generated = LoadWrapped(screen.device.Get(), runtime / "mesh/ch010635.wys", 4);
        const auto interfaceTexture = LoadWrapped(screen.device.Get(), runtime / "UI/hanui.wyt");
        D3D11_SHADER_RESOURCE_VIEW_DESC mipDesc{}, generatedDesc{}, interfaceDesc{};
        mipChain->GetDesc(&mipDesc);
        generated->GetDesc(&generatedDesc);
        interfaceTexture->GetDesc(&interfaceDesc);
        Check(mipDesc.Format == DXGI_FORMAT_BC1_UNORM && mipDesc.Texture2D.MipLevels == 4,
            "Stored BC1 mip chain changed");
        Check(generatedDesc.Format == DXGI_FORMAT_BC1_UNORM && generatedDesc.Texture2D.MipLevels == 4,
            "Generated BC1 mip chain changed");
        Check(interfaceDesc.Format == DXGI_FORMAT_B8G8R8A8_UNORM, "Expected keyed UI surface");

        // Compare both DDS policies on shipped opaque and cutout assets, at every stored mip.
        for (const char alpha : {'N', 'A'}) {
            const auto path = runtime / "mesh" / (alpha == 'N' ? "aabarrack.wys" : "win012.wys");
            DirectX::ScratchImage expanded[2];
            for (const bool compress : {false, true}) {
                const auto view = LoadWrapped(screen.device.Get(), path, 4, texture_upload11::DdsFormat(compress, alpha));
                D3D11_SHADER_RESOURCE_VIEW_DESC desc{};
                view->GetDesc(&desc);
                const auto unpacked = alpha == 'N' ? DXGI_FORMAT_B8G8R8X8_UNORM : DXGI_FORMAT_B8G8R8A8_UNORM;
                Check(desc.Texture2D.MipLevels == 4 && (compress ? DirectX::IsCompressed(desc.Format) : desc.Format == unpacked),
                    "DDS compression setting changed the format or mip count");
                ComPtr<ID3D11Resource> resource;
                view->GetResource(resource.GetAddressOf());
                DirectX::ScratchImage image;
                Require(DirectX::CaptureTexture(screen.device.Get(), screen.context.Get(), resource.Get(), image), "Read DDS mips");
                if (compress) {
                    Require(DirectX::Decompress(image.GetImages(), image.GetImageCount(), image.GetMetadata(),
                        DXGI_FORMAT_B8G8R8A8_UNORM, expanded[1]), "Expand compressed DDS reference");
                } else expanded[0] = std::move(image);
            }
            for (size_t mip = 0; mip < 4; ++mip) {
                const auto& actual = *expanded[0].GetImage(mip, 0, 0);
                const auto& expected = *expanded[1].GetImage(mip, 0, 0);
                for (size_t y = 0; y < actual.height; ++y) {
                    for (size_t x = 0; x < actual.width; ++x) {
                        Check(!memcmp(actual.pixels + y * actual.rowPitch + x * 4,
                            expected.pixels + y * expected.rowPitch + x * 4, alpha == 'N' ? 3 : 4),
                            "Expanded DDS mip differs from stored compressed pixels");
                    }
                }
            }
        }

        for (const std::string name : {"ch010202", "ch010203"}) {
            const auto model = LoadArmor(screen.device.Get(), runtime / "mesh" / (name + ".msa"));
            const auto texture = LoadWrapped(screen.device.Get(), runtime / "mesh" / (name + ".wys"));
            screen.Begin(ClearColor);
            pipeline.Draw(screen.context.Get(), model.geometry, texture.Get(), model.transform, Side, Side, false);
            const auto pixels = screen.Read();
            const auto visible = std::count_if(pixels.begin(), pixels.end(), [](auto pixel) { return pixel != Background; });
            Check(visible > 11000 && visible < 14000, "Armor has incorrect coverage");
            std::printf("%s: %td visible pixels\n", name.c_str(), visible);
        }
        if (checkCorpus) CheckTextureCorpus(screen.device.Get(), runtime);
        std::puts("D3D11RenderTests PASS");
        return 0;
    }
    catch (const std::exception& error) {
        std::fprintf(stderr, "D3D11RenderTests FAIL: %s\n", error.what());
        return 1;
    }
}
