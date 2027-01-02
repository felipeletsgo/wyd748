#include "FieldScene748.h"
#include "../internal/application/DamageNumberPolicy.h"
#include "../internal/application/WrappedTexture.h"
#include "../internal/game/entities/EntitySafetyPolicy.h"
#include "../internal/platform/windows/FontGdiResources.h"
#include "../internal/platform/windows/NativeInventoryLighting.h"
#include "../internal/platform/windows/WindowDevice11.h"
#include "../internal/render/d3d11/DeviceRecovery11.h"
#include "../internal/render/d3d11/DeviceResources11.h"
#include "../internal/render/d3d11/TextureUpload11.h"
#include "../internal/render/d3d11/ViewportLayout11.h"
#include "../internal/render/mesh/MsaLoad.h"
#include "../internal/render/resources/TextureDecode.h"
#include "../internal/render/world/terrain/LeafFade.h"
#include "../internal/render/world/terrain/TerrainQueryPolicy.h"
#include "../internal/ui/ResourceBarProjection.h"

#include <DirectXTex.h>
#include <fcntl.h>
#include <share.h>
#include <sstream>

using namespace field_scene_test;
using namespace textured_draw11;
using render_test::Require;
using Microsoft::WRL::ComPtr;

namespace {
using Pixels = std::vector<std::uint32_t>;
constexpr std::uint32_t Background = 0xff132731u;
constexpr int SignificantDelta = 8;

struct Window {
    static constexpr DWORD Style = WS_OVERLAPPEDWINDOW;
    static constexpr DWORD ExtendedStyle = WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW;
    HWND handle;

    explicit Window(const wchar_t* title)
        : handle(CreateWindowExW(ExtendedStyle, L"STATIC", title, Style,
            CW_USEDEFAULT, CW_USEDEFAULT, Width, Height, nullptr, nullptr, GetModuleHandleW(nullptr), nullptr))
    { Check(handle != nullptr, "Create field test window"); }
    ~Window() { DestroyWindow(handle); }

    void Resize(LONG width, LONG height) const
    {
        RECT outer{0, 0, width, height};
        Check(AdjustWindowRectEx(&outer, Style, FALSE, ExtendedStyle), "Get test window size");
        Check(SetWindowPos(handle, nullptr, 0, 0, outer.right - outer.left, outer.bottom - outer.top,
            SWP_NOMOVE | SWP_NOACTIVATE | SWP_NOZORDER), "Resize test window");
    }
};

void BeginFrame(WindowDevice11& candidate)
{
    const HRESULT status = candidate.BeginFrame(ClearColor);
    Require(status, "Begin DXGI frame");
    Check(status == S_OK, "Visible DXGI test window skipped the frame");
}

void PresentFrame(WindowDevice11& candidate)
{
    const HRESULT status = candidate.Present();
    Require(status, "Present DXGI swap chain");
    Check(status == S_OK, "DXGI test frame did not present normally");
}

Pixels ReadFrame(WindowDevice11& candidate)
{
    Pixels pixels;
    Require(candidate.ReadFrame(pixels), "Read DXGI back buffer");
    return pixels;
}

void CheckFrameBrightness(WindowDevice11& candidate, Pipeline& pipeline)
{
    constexpr std::uint32_t color = 0xad89224f;
    constexpr float rgba[]{0x89 / 255.0f, 0x22 / 255.0f, 0x4f / 255.0f, 0xad / 255.0f};
    const auto checkImage = [color](const Pixels& pixels, int setting) {
        for (const auto pixel : pixels) {
            Check((pixel >> 24) == (color >> 24), "Frame brightness changed alpha");
            for (const unsigned shift : {0u, 8u, 16u}) {
                const auto channel = static_cast<int>((color >> shift) & 0xff);
                const auto expected = (std::min)(255, (channel * setting + 25) / 50);
                Check(std::abs(static_cast<int>((pixel >> shift) & 0xff) - expected) <= 1,
                    "Frame brightness differs from the requested RGB gain");
            }
        }
    };

    for (const int setting : {0, 25, 50, 75, 100}) {
        Check(candidate.BeginFrame(rgba) == S_OK, "Begin brightness fixture");
        const D3D11_VIEWPORT viewport{5, 7, Width - 10, Height - 14, 0, 1};
        candidate.Context()->RSSetViewports(1, &viewport);
        Require(pipeline.ApplyFrameBrightness(candidate.Context(), candidate.Width(), candidate.Height(), setting),
            "Apply DX11 brightness");
        D3D11_VIEWPORT restored{};
        UINT count = 1;
        candidate.Context()->RSGetViewports(&count, &restored);
        const D3D11_VIEWPORT expected = setting == 50 ? viewport : D3D11_VIEWPORT{0, 0, Width, Height, 0, 1};
        Check(count == 1 && restored.TopLeftX == expected.TopLeftX && restored.TopLeftY == expected.TopLeftY &&
            restored.Width == expected.Width && restored.Height == expected.Height, "Wrong brightness viewport");
        checkImage(ReadFrame(candidate), setting);
        PresentFrame(candidate);
    }
    std::puts("Brightness gain, saturation, alpha and viewport PASS");
}

void ValidateClearFrame(WindowDevice11& candidate, UINT width, UINT height)
{
    BeginFrame(candidate);
    Check(candidate.Width() == width && candidate.Height() == height, "Wrong DXGI back-buffer size");
    Check(candidate.BeginFrame(ClearColor) == DXGI_ERROR_INVALID_CALL, "Nested DXGI frame was accepted");
    const auto pixels = ReadFrame(candidate);
    Check(pixels.size() == static_cast<size_t>(width) * height &&
        std::all_of(pixels.begin(), pixels.end(), [](auto pixel) { return pixel == Background; }),
        "Unexpected DXGI clear pixels");
    PresentFrame(candidate);
}

void ValidateWindowLifecycle(WindowDevice11& candidate, const Window& window, D3D_DRIVER_TYPE driver)
{
    int x = 0, y = 0;
    const auto wide = ViewportLayout11::Fit(1024, 768, 1920, 1080);
    Check(wide.x == 240 && wide.y == 0 && wide.MapPoint(960, 540, 1024, 768, x, y) && x == 512 && y == 384,
        "Centered widescreen input missed the logical viewport");
    Check(!wide.MapPoint(239, 540, 1024, 768, x, y) && x == -1 && y == -1 &&
        !wide.MapPoint(1680, 540, 1024, 768, x, y), "Widescreen side bars accepted game input");
    const auto tall = ViewportLayout11::Fit(1024, 768, 512, 512);
    Check(tall.x == 0 && tall.y == 64 && tall.MapPoint(511, 447, 1024, 768, x, y) && x == 1022 && y == 766,
        "Shrunken viewport mapped its last pixel incorrectly");
    Check(!tall.MapPoint(256, 63, 1024, 768, x, y) && !tall.MapPoint(256, 448, 1024, 768, x, y),
        "Vertical bars accepted game input");

    Check(candidate.Open(nullptr, driver) == HRESULT_FROM_WIN32(ERROR_INVALID_WINDOW_HANDLE), "Invalid HWND accepted");
    Require(candidate.Open(window.handle, driver), "Open native DXGI window device");
    Check(candidate.Open(window.handle, driver) == DXGI_ERROR_INVALID_CALL, "Duplicate DXGI open accepted");
    Check(candidate.Device()->GetFeatureLevel() == D3D_FEATURE_LEVEL_11_0, "Unexpected D3D11 feature level");

    ComPtr<IDXGIDevice> graphicsDevice;
    ComPtr<IDXGIAdapter> adapter;
    DXGI_ADAPTER_DESC description{};
    Require(candidate.Device()->QueryInterface(IID_PPV_ARGS(graphicsDevice.GetAddressOf())), "Query DXGI device");
    Require(graphicsDevice->GetAdapter(adapter.GetAddressOf()), "Get DXGI adapter");
    Require(adapter->GetDesc(&description), "Identify DXGI adapter");
    std::printf("DXGI window, feature level 11_0, %s, adapter: %ls\n",
        driver == D3D_DRIVER_TYPE_WARP ? "WARP" : "hardware", description.Description);
    graphicsDevice.Reset();
    adapter.Reset();

    Check(candidate.BeginFrame(ClearColor) == S_FALSE, "Hidden window opened a DXGI frame");
    Check(candidate.Present() == DXGI_ERROR_INVALID_CALL, "Present accepted without a frame");
    ShowWindow(window.handle, SW_SHOWNOACTIVATE);
    ValidateClearFrame(candidate, Width, Height);

    ShowWindow(window.handle, SW_SHOWMINNOACTIVE);
    Check(IsIconic(window.handle) && candidate.BeginFrame(ClearColor) == S_FALSE, "Minimized window opened a DXGI frame");
    ShowWindow(window.handle, SW_RESTORE);
    ValidateClearFrame(candidate, Width, Height);

    DeviceResources11 resources;
    CachedDeviceResource11<texture_upload11::FontMask> mask;
    CachedDeviceResource11<textured_draw11::Geometry> mesh;
    constexpr std::uint32_t glyph[]{0xffffffffu};
    const Vertex vertices[3]{};
    const std::uint16_t indices[]{0, 1, 2};
    CachedDeviceResource11<ScreenTexture11> guildMark;
    std::array<char, 632> bitmap{};
    BITMAPFILEHEADER file{};
    file.bfType = 0x4d42;
    file.bfSize = 630;
    file.bfOffBits = sizeof(file) + sizeof(BITMAPINFOHEADER);
    BITMAPINFOHEADER info{};
    info.biSize = sizeof(info);
    info.biWidth = 16;
    info.biHeight = 12;
    info.biPlanes = 1;
    info.biBitCount = 24;
    bitmap.fill(0x4e);
    std::memcpy(bitmap.data(), &file, sizeof(file));
    std::memcpy(bitmap.data() + sizeof(file), &info, sizeof(info));
    HRESULT uploadResult = S_OK;
    std::array<char, 632> invalidBitmap{'B'};
    Check(!texture_upload11::GuildMark(candidate.Device(), resources, guildMark, uploadResult, invalidBitmap, 16, 12) &&
        uploadResult == S_OK && !guildMark.Get(), "An invalid guild mark changed the frame or cache");
    const auto upload = [&] {
        auto* mark = texture_upload11::GuildMark(candidate.Device(), resources, guildMark, uploadResult, bitmap, 16, 12);
        Check(mark && mark->width == 16 && mark->height == 12 && uploadResult == S_OK, "Restore guild bitmap");
        ComPtr<ID3D11Device> owner;
        mark->view->GetDevice(owner.GetAddressOf());
        Check(owner.Get() == candidate.Device(), "Guild view belongs to a previous device");
        auto font = std::make_unique<texture_upload11::FontMask>();
        Require(font->Update(candidate.Context(), glyph, 1, 1, 1, 1), "Upload font mask");
        Check(font->ValidFor(candidate.Device()), "Font mask belongs to the active device");
        mask.Store(resources, std::move(font));
        auto geometry = std::make_unique<textured_draw11::Geometry>();
        Require(geometry->Create(candidate.Device(), vertices, 3, indices, 3), "Upload mesh geometry");
        mesh.Store(resources, std::move(geometry));
    };
    upload();
    RecordUploadResult11(DXGI_ERROR_DEVICE_REMOVED, uploadResult);
    Check(!texture_upload11::GuildMark(candidate.Device(), resources, guildMark, uploadResult, bitmap, 16, 12) &&
        uploadResult == DXGI_ERROR_DEVICE_REMOVED && guildMark.Get(), "A failed frame returned a cached guild mark");
    uploadResult = S_OK;
    {
        CachedDeviceResource11<unsigned> retired;
        retired.Store(resources, std::make_unique<unsigned>(1));
        retired.Reset();
        retired.Store(resources, std::make_unique<unsigned>(2));
    }
    BeginFrame(candidate);
    candidate.CancelFrame();
    Check(candidate.Present() == DXGI_ERROR_INVALID_CALL, "An abandoned frame was presented");

    resources.Release();
    Check(!mask.Get() && !mesh.Get() && !guildMark.Get(), "Inactive guild mark, font or mesh retained its device");
    candidate.Close();
    Require(candidate.Open(window.handle, driver), "Reopen native DXGI device on the same window");
    upload();
    ValidateClearFrame(candidate, Width, Height);
    resources.Release();
    Check(!mask.Get() && !mesh.Get() && !guildMark.Get(), "Recreated resources did not release");
    std::puts("DXGI window lifecycle and hidden guild mark/font/mesh recreation passed");
}

struct FieldTexture {
    ComPtr<ID3D11ShaderResourceView> view;
    UINT width = 0, height = 0;

    FieldTexture(const fs::path& path, ID3D11Device* device, UINT levels = 1)
    {
        const bool dds = _wcsicmp(path.extension().c_str(), L".wys") == 0;
        int descriptor = -1, size = 0;
        if (_wsopen_s(&descriptor, path.c_str(), _O_RDONLY | _O_BINARY, _SH_DENYNO, 0) != 0)
            throw std::runtime_error("Open " + path.string());
        constexpr char Footer[] = "TRUEVISION-XFILE.";
        const std::unique_ptr<char[]> bytes(wrapped_texture::Read(descriptor, dds, Footer, size));
        Check(bytes != nullptr, "Unwrap field scene texture");
        const auto length = static_cast<UINT>(size) + (dds ? 0u : static_cast<UINT>(sizeof(Footer)));
        texture_upload11::Options options;
        options.colorKey = dds ? 0u : 0xff000000u;
        options.levels = levels;
        options.filter = levels > 1 ? texture_decode::Filter::Box : texture_decode::Filter::Copy;
        Require(texture_upload11::Load(device, bytes.get(), length, options, view.GetAddressOf(), &width, &height),
            "Upload field texture");
    }
};

void ValidateMinimapTile(const fs::path& root, WindowDevice11& candidate)
{
    const fs::path path = root / L"UI" / L"m0330.wyt";
    int descriptor = -1, size = 0;
    Check(_wsopen_s(&descriptor, path.c_str(), _O_RDONLY | _O_BINARY, _SH_DENYNO, 0) == 0, "Open minimap tile");
    constexpr char Footer[] = "TRUEVISION-XFILE.";
    const std::unique_ptr<char[]> bytes(wrapped_texture::Read(descriptor, false, Footer, size));
    Check(bytes != nullptr, "Unwrap minimap tile");
    const auto length = static_cast<UINT>(size) + static_cast<UINT>(sizeof(Footer));
    DirectX::ScratchImage decoded;
    Require(DirectX::LoadFromTGAMemory(reinterpret_cast<const std::uint8_t*>(bytes.get()), length,
        DirectX::TGA_FLAGS_NONE, nullptr, decoded),
        "Read minimap fixture pixels");
    Check(decoded.GetMetadata().width == 128 && decoded.GetMetadata().height == 128, "Unexpected minimap tile size");
    DirectX::ScratchImage converted;
    Require(DirectX::Convert(*decoded.GetImage(0, 0, 0), DXGI_FORMAT_B8G8R8X8_UNORM,
        DirectX::TEX_FILTER_DEFAULT, DirectX::TEX_THRESHOLD_DEFAULT, converted), "Read minimap fixture RGB");
    const auto& source = *converted.GetImage(0, 0, 0);
    constexpr std::uint32_t untouched = 0xff010203u;
    for (const int extent : {256, 512}) {
        std::vector<std::uint32_t> atlas(static_cast<size_t>(extent) * extent, untouched);
        Check(texture_upload11::CopyMinimapTile(bytes.get(), length, atlas.data(), extent, extent, 2, 1),
            "Compose DX11 minimap tile");
        const int scale = extent == 256 ? 2 : 1;
        const int tile = 128 / scale;
        for (int y = 0; y < extent; ++y) {
            for (int x = 0; x < extent; ++x) {
                std::uint32_t expected = untouched;
                if (x >= 2 * tile && x < 3 * tile && y >= tile && y < 2 * tile) {
                    const auto* row = reinterpret_cast<const std::uint32_t*>(
                        source.pixels + (y - tile) * scale * source.rowPitch);
                    expected = row[(x - 2 * tile) * scale];
                }
                Check(((atlas[y * extent + x] ^ expected) & 0x00ffffffu) == 0, "Minimap tile layout differs");
            }
        }
    }
    // Keep the first tile visible while the second tile is unreadable.
    texture_upload11::MinimapAtlas cache;
    std::array<int, 9> tiles{1, 2, 4, 4, 4, 4, 4, 4, 4};
    int reads = 0;
    bool repaired = false;
    HRESULT uploadResult = S_OK;
    const auto copy = [&](int id, std::uint32_t* pixels, int col, int row) {
        ++reads;
        return (id == 1 || repaired) && texture_upload11::CopyMinimapTile(bytes.get(), length, pixels, 512, 512, col, row);
    };
    const auto verify = [&](ULONGLONG tick, int expectedReads, bool complete) {
        auto* entry = cache.Get(candidate.Device(), 512, 512, tick, uploadResult, tiles, copy);
        Check(entry && reads == expectedReads && uploadResult == S_OK, "Unexpected minimap retry or missing partial atlas");
        ComPtr<ID3D11Resource> resource;
        entry->view->GetResource(resource.GetAddressOf());
        DirectX::ScratchImage snapshot;
        Require(DirectX::CaptureTexture(candidate.Device(), candidate.Context(), resource.Get(), snapshot),
            "Read back repaired minimap");
        const auto& image = *snapshot.GetImage(0, 0, 0);
        for (int y = 0; y < 128; ++y) {
            const auto* expected = reinterpret_cast<const DWORD*>(source.pixels + y * source.rowPitch);
            const auto* actual = reinterpret_cast<const DWORD*>(image.pixels + y * image.rowPitch);
            for (int x = 0; x < 128; ++x) {
                Check(!((actual[x] ^ expected[x]) & 0xffffff), "Minimap lost its previously loaded tile");
                Check(!((actual[128 + x] ^ (complete ? expected[x] : 0)) & 0xffffff), "Incorrect repaired minimap region");
            }
        }
    };
    verify(0, 2, false);
    int invalidReads = 0;
    const auto invalidCopy = [&](int, std::uint32_t*, int, int) {
        ++invalidReads;
        return false;
    };
    Check(!cache.Get(nullptr, 512, 512, 500, uploadResult, tiles, invalidCopy) &&
        !cache.Get(candidate.Device(), 0, 512, 500, uploadResult, tiles, invalidCopy) &&
        !cache.Get(candidate.Device(), 512, 0, 500, uploadResult, tiles, invalidCopy) &&
        invalidReads == 0 && uploadResult == S_OK, "Invalid minimap arguments changed the atlas");
    repaired = true;
    RecordUploadResult11(DXGI_ERROR_DEVICE_RESET, uploadResult);
    Check(!cache.Get(candidate.Device(), 512, 512, 1000, uploadResult, tiles, copy) && reads == 2 &&
        uploadResult == DXGI_ERROR_DEVICE_RESET, "An abandoned frame retried a minimap upload");
    uploadResult = S_OK;
    verify(999, 2, false);
    verify(1000, 3, true);
    verify(3000, 3, true);
    std::puts("Minimap tile composition at 256 and 512 pixels and partial-atlas retry PASS");
}

struct DrawMesh {
    textured_draw11::Geometry geometry;

    DrawMesh(ID3D11Device* device, const field_scene_test::Geometry& mesh)
    {
        Require(geometry.Create(device, mesh.vertices.data(), static_cast<UINT>(mesh.vertices.size()),
            mesh.indices.data(), static_cast<UINT>(mesh.indices.size())), "Upload field geometry");
    }
};

field_scene_test::Geometry FireBillboards(const XMVECTOR& right)
{
    field_scene_test::Geometry mesh;
    const auto add = [&](XMVECTOR position, float scale) {
        const auto corner = [&](float u, float v) -> Vertex {
            XMFLOAT3 out;
            XMStoreFloat3(&out, position + right * ((u - .5f) * scale) + XMVectorSet(0, (1 - v) * scale, 0, 0));
            return {out, {u, v}};
        };
        mesh.Quad({corner(0, 0), corner(0, 1), corner(1, 0), corner(1, 1)});
    };
    add(XMVectorSet(.36f, .15f, .97f, 1), 1.65f); // Partially behind the character.
    add(XMVectorSet(1.1f, .02f, -.25f, 1), 1.35f);
    return mesh;
}

field_scene_test::Geometry ContactShadow()
{
    field_scene_test::Geometry mesh;
    std::array<Vertex, 4> vertices{{
        {{-1.05f, .02f, -.55f}, {0, 0}}, {{-1.05f, .02f, .80f}, {0, 1}},
        {{1.05f, .02f, -.55f}, {1, 0}}, {{1.05f, .02f, .80f}, {1, 1}},
    }};
    for (auto& vertex : vertices) vertex.color = 0x8cffffffu;
    mesh.Quad(vertices);
    return mesh;
}

XMFLOAT4X4 Matrix(FXMMATRIX matrix)
{
    XMFLOAT4X4 result;
    XMStoreFloat4x4(&result, matrix);
    return result;
}

void Save(const fs::path& path, const Pixels& pixels)
{
    BITMAPFILEHEADER file{};
    BITMAPINFOHEADER image{};
    file.bfType = 0x4d42;
    file.bfOffBits = sizeof(file) + sizeof(image);
    file.bfSize = file.bfOffBits + Width * Height * sizeof(pixels[0]);
    image.biSize = sizeof(image);
    image.biWidth = Width;
    image.biHeight = -static_cast<LONG>(Height);
    image.biPlanes = 1;
    image.biBitCount = 32;
    std::ofstream output(path, std::ios::binary);
    output.write(reinterpret_cast<const char*>(&file), sizeof(file));
    output.write(reinterpret_cast<const char*>(&image), sizeof(image));
    output.write(reinterpret_cast<const char*>(pixels.data()), pixels.size() * sizeof(pixels[0]));
    Check(static_cast<bool>(output), "Write visual test frame");
}

struct Layer { const char* name; unsigned minActive; };

int Channel(std::uint32_t pixel, int shift)
{
    return static_cast<int>((pixel >> shift) & 255u);
}

unsigned Changes(const Pixels& before, const Pixels& after)
{
    unsigned result = 0;
    for (size_t i = 0; i < before.size(); ++i) {
        int peak = 0;
        for (const int shift : {0, 8, 16})
            peak = std::max(peak, std::abs(Channel(before[i], shift) - Channel(after[i], shift)));
        if (peak > SignificantDelta) ++result;
    }
    return result;
}

unsigned ColoredGaugePixels(const Pixels& frame, const Sprite& gauge, int dominantChannel)
{
    unsigned count = 0;
    for (auto y = static_cast<UINT>(gauge.y); y < gauge.y + gauge.height; ++y) {
        for (auto x = static_cast<UINT>(gauge.x); x < gauge.x + gauge.width; ++x) {
            const auto pixel = frame[y * Width + x];
            const auto dominant = Channel(pixel, dominantChannel);
            if (dominant > Channel(pixel, 16 - dominantChannel) + 25 &&
                dominant > Channel(pixel, 8) + 16)
                ++count;
        }
    }
    return count;
}

bool CoversLayer(std::ostream& csv, unsigned tick, Layer layer, const Pixels& before, const Pixels& after)
{
    Check(before.size() == after.size(), "Unexpected field frame size");
    const auto changed = Changes(before, after);
    csv << tick << ',' << layer.name << ',' << changed << '\n';
    std::printf("%2u %-35s %6u changed pixels (minimum %u)\n", tick, layer.name, changed, layer.minActive);
    return changed >= layer.minActive;
}

void SaveFrame(const fs::path& folder, unsigned tick, const Pixels& frame)
{
    Save(folder / ("tick-" + std::to_string(tick) + "-dx11.bmp"), frame);
}

void CompareTerrainMaterial(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Terrain& terrain, const Pixels& empty)
{
    const auto device11 = candidate.Device();
    const auto context = candidate.Context();
    const FieldTexture front(root / terrain.base, device11, 4);
    const FieldTexture back(root / terrain.overlay, device11, 4);
    const FieldTexture backBase(root / terrain.overlay, device11);
    D3D11_SHADER_RESOURCE_VIEW_DESC viewDescription{};
    front.view->GetDesc(&viewDescription);
    Check(viewDescription.Texture2D.MipLevels == 4, "DX11 terrain mips not uploaded");
    back.view->GetDesc(&viewDescription);
    Check(viewDescription.Texture2D.MipLevels == 4, "DX11 terrain overlay mips not uploaded");

    TerrainTile tile{{{
        {{-14, 0, -3}, {0, 0}, {0, 0}}, {{-14, 0, 36}, {0, 64}, {0, 24}},
        {{14, 0, -3}, {64, 0}, {24, 0}}, {{14, 0, 36}, {64, 64}, {24, 24}}
    }}, front.view.Get(), back.view.Get()};
    tile.vertices[0].normal = {0.6f, 0.4f, 0.4f};
    tile.vertices[1].normal = {0.2f, 1, -0.5f};
    tile.vertices[2].normal = {-0.7f, 0.6f, -0.1f};
    tile.vertices[3].normal = {0.5f, 0.2f, -0.4f};
    tile.vertices[0].color = 0xffbf958au;
    tile.vertices[2].color = 0xff90d0afu;
    const auto view = XMMatrixLookAtLH(XMVectorSet(0, 6, -8, 1), XMVectorSet(0, 0, 18, 1), XMVectorSet(0, 1, 0, 0));
    const auto projection = XMMatrixPerspectiveFovLH(XM_PIDIV4, static_cast<float>(Width) / Height, .5f, 100.f);
    const auto world = XMMatrixScaling(1.1f, .5f, 1.f);
    const auto worldView = world * view;
    const auto depthTransform = Matrix(worldView), transform = Matrix(worldView * projection);
    constexpr float fogStart = 12, fogEnd = 29;
    const auto draw = [&](bool mipmapped, bool fog, bool lit = false, bool localLight = false) -> Pixels {
        TerrainStyle style;
        style.frontMipmapped = mipmapped;
        if (fog) {
            style.fog = {{115.f / 255.f, 119.f / 255.f, 121.f / 255.f},
                {depthTransform._13, depthTransform._23, depthTransform._33, depthTransform._43}, fogStart, fogEnd};
        }
        if (lit) {
            WydLight lights[2]{};
            lights[0].Direction = {1, -1, -1};
            lights[0].Diffuse = {.6f, .55f, .35f, 1};
            lights[0].Ambient = {.07f, .03f, .01f, 1};
            lights[1].Direction = {0, 0, 1};
            lights[1].Diffuse = {.32f, .23f, .14f, 1};
            style.lighting.diffuseSource = TerrainLighting::DiffuseSource::Vertex;
            style.lighting.normalToView = Matrix(XMMatrixTranspose(XMMatrixInverse(nullptr, worldView)));
            style.lighting.ambientAndEmissive = {.12f + .4f * (48.f / 255.f + .07f),
                .17f + .25f * (80.f / 255.f + .03f), .14f + .25f * (144.f / 255.f + .01f), 0};
            for (DWORD i = 0; i < 2; ++i) {
                auto& light = lights[i];
                const auto direction = XMVectorSet(-light.Direction.x, -light.Direction.y, -light.Direction.z, 0);
                XMStoreFloat4(&style.lighting.directional[i].toward, XMVector3Normalize(XMVector3TransformNormal(direction, view)));
                style.lighting.directional[i].diffuse = {light.Diffuse.r, light.Diffuse.g, light.Diffuse.b, 1};
            }
            if (localLight) {
                style.lighting.objectToView = depthTransform;
                style.lighting.pointCount = 1;
                auto& point = style.lighting.points[0];
                XMStoreFloat4(&point.positionAndRange, XMVector3TransformCoord(XMVectorSet(15, 8, 33, 1), view));
                point.positionAndRange.w = 22;
                point.attenuation = {1, .04f, .002f, 0};
                point.diffuse = {.6f, .35f, .15f, 0};
                point.ambient = {.15f * .4f, .25f * .25f, .4f * .25f, 0};
            }
        }
        BeginFrame(candidate);
        Require(pipeline.DrawTerrain(context, &tile, 1, transform, Width, Height, style), "Draw native terrain material");
        auto result = ReadFrame(candidate);
        PresentFrame(candidate);
        return result;
    };
    const auto unfiltered = draw(false, false);
    const auto filtered = draw(true, false);
    const auto fogged = draw(true, true);
    const auto lit = draw(true, true, true);
    const auto litWithoutFog = draw(true, false, true);
    const auto point = draw(true, false, true, true);
    Check(Changes(unfiltered, filtered) > 1000,
        "Distant terrain must sample generated mips");
    Check(Changes(filtered, fogged) > 1000,
        "Linear fog must change the distant terrain");
    Check(Changes(fogged, lit) > 1000,
        "Directional lighting must shade the terrain");
    Check(Changes(litWithoutFog, point) > 1000,
        "The in-range point light must shade the terrain");
    const auto materialFolder = folder / "terrain-material";
    fs::create_directories(materialFolder);
    std::ofstream metrics(materialFolder / "metrics.csv");
    Check(static_cast<bool>(metrics), "Open terrain material metrics");
    metrics << "tick,layer,changed_pixels\n";
    SaveFrame(materialFolder, 0, unfiltered);
    SaveFrame(materialFolder, 1, filtered);
    SaveFrame(materialFolder, 2, fogged);
    SaveFrame(materialFolder, 3, lit);
    SaveFrame(materialFolder, 4, point);
    const bool unfilteredOk = CoversLayer(metrics, 0, {"base mip", 100000}, empty, unfiltered);
    const bool filteredOk = CoversLayer(metrics, 1, {"front mips", 100000}, empty, filtered);
    const bool foggedOk = CoversLayer(metrics, 2, {"linear fog", 100000}, empty, fogged);
    const bool litOk = CoversLayer(metrics, 3, {"directions and ambient", 100000}, empty, lit);
    const bool pointOk = CoversLayer(metrics, 4, {"local point light", 100000}, empty, point);
    Check(unfilteredOk && filteredOk && foggedOk && litOk && pointOk, "Terrain material has insufficient coverage");

    tile.back = backBase.view.Get();
    BeginFrame(candidate);
    Require(pipeline.DrawTerrain(context, &tile, 1, transform, Width, Height), "Draw a base-level-only overlay");
    Check(ReadFrame(candidate) == filtered, "Overlay sampled a mip above level zero");
    TerrainStyle anisotropic;
    anisotropic.anisotropy = 8;
    Require(pipeline.DrawTerrain(context, &tile, 1, transform, Width, Height, anisotropic), "Draw anisotropic terrain");
    ComPtr<ID3D11SamplerState> sampler;
    context->PSGetSamplers(1, 1, sampler.GetAddressOf());
    D3D11_SAMPLER_DESC samplerDescription{};
    sampler->GetDesc(&samplerDescription);
    Check(samplerDescription.Filter == D3D11_FILTER_ANISOTROPIC && samplerDescription.MaxAnisotropy == 8 &&
        samplerDescription.MaxLOD == 0, "Configure the anisotropic terrain overlay");
    PresentFrame(candidate);
}

void CompareDungeonMaterials(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    using namespace terrain_dungeon_material;
    auto list = Open(root / "Env/EnvTextureList3.bin");
    std::map<int, FieldTexture> textures;
    for (int id : {10, 130, 131, 170, 1112, 1117})
        textures.try_emplace(id, root / TexturePath(list, 528, id), candidate.Device());

    const auto transform = Matrix(XMMatrixIdentity());
    constexpr int sourceTextures[] = {10, 38, 170, 10, 63, 10, 10};
    constexpr size_t culled = 6;
    const auto draw = [&](unsigned time) {
        std::array<TerrainTile, std::size(sourceTextures)> tiles{};
        TerrainStyle style;
        style.cull = Cull::CounterClockwise;
        style.blend = Blend::Premultiplied;
        style.frontMipmapped = false;
        int previousOverlay = NoOverlay;
        XMFLOAT2 previousUV[4]{};
        for (size_t i = 0; i < tiles.size(); ++i) {
            const auto material = Resolve(sourceTextures[i], true, previousOverlay);
            previousOverlay = material.overlay;
            const auto& front = textures.at(material.front);
            const auto* back = material.overlay == NoOverlay ? nullptr : &textures.at(material.overlay);
            auto& tile = tiles[i];
            tile.front = front.view.Get();
            tile.back = back ? back->view.Get() : nullptr;
            tile.overlay = back ? TerrainOverlay::Modulate2x : TerrainOverlay::Disabled;
            if (i == 5) {
                back = &textures.at(1117);
                tile.back = back->view.Get();
                tile.overlay = TerrainOverlay::Modulate;
            }
            const float left = -.96f + .275f * static_cast<float>(i);
            for (int corner = 0; corner < 4; ++corner) {
                const float uv[2]{static_cast<float>(corner / 2), static_cast<float>(corner % 2)};
                auto& vertex = tile.vertices[corner];
                const bool top = (corner % 2 != 0) != (i == culled);
                vertex.position = {left + uv[0] * .235f, top ? .5f : -.5f, .4f};
                vertex.color = 0x61dbacff;
                auto& overlay = previousUV[corner];
                SetCoordinates(material.surface, uv, corner, time, vertex.uv.x, vertex.uv.y, overlay.x, overlay.y);
                vertex.overlayUv = i == 5 ? XMFLOAT2{uv[0], uv[1]} : overlay;
            }

        }
        BeginFrame(candidate);
        Require(pipeline.DrawTerrain(candidate.Context(), tiles.data(), static_cast<UINT>(tiles.size()),
            transform, Width, Height, style), "Draw mixed dungeon material batch");
        auto rendered = ReadFrame(candidate);
        PresentFrame(candidate);
        return rendered;
    };

    const auto first = draw(0);
    const auto scrolled = draw(2500);
    const auto materialFolder = folder / "dungeon-material";
    fs::create_directories(materialFolder);
    std::ofstream metrics(materialFolder / "metrics.csv");
    Check(static_cast<bool>(metrics), "Open dungeon material metrics");
    metrics << "tick,layer,changed_pixels\n";
    SaveFrame(materialFolder, 0, first);
    SaveFrame(materialFolder, 2500, scrolled);
    const bool firstOk = CoversLayer(metrics, 0, {"dungeon materials", 100000}, empty, first);
    const bool scrolledOk = CoversLayer(metrics, 2500, {"dungeon materials", 100000}, empty, scrolled);
    const bool motionOk = CoversLayer(metrics, 2500, {"dungeon UV scroll", 1000}, first, scrolled);
    const size_t culledCenter = (Height / 2) * Width + 723;
    Check(first[culledCenter] == empty[culledCenter], "Cull a reversed dungeon terrain tile");
    Check(firstOk && scrolledOk && motionOk, "Dungeon materials have insufficient coverage");
}

void CompareSkyAndWater(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    auto effects = Open(root / "Effect/EffectTextureList.bin");
    auto models = Open(root / "mesh/MeshTextureList.bin");
    const auto load = [&](bool effect, int index) {
        return FieldTexture(root / TexturePath(effect ? effects : models, effect ? 264 : 528, index),
            candidate.Device());
    };
    const auto sky = load(true, 67);
    const auto sunset = load(true, 69);
    const auto flare = load(true, 210);
    const auto fog = load(true, 406);
    const auto water = load(false, 2);
    const auto ripples = load(false, 3);
    const auto dungeon = load(false, 8);
    const auto stones = load(true, 6);
    const FieldTexture droppedItem(root / "mesh/swordnew1.wys", candidate.Device());
    const auto dropGlow = load(true, 179);
    const auto dropSignedDye = load(true, 314);
    const auto dropDye = load(true, 275);
    const auto transform = Matrix(XMMatrixIdentity());
    enum class MeshScroll { None, Waterfall, Diagonal };
    struct MaterialCase {
        const char* name;
        const FieldTexture& base;
        const FieldTexture* overlay;
        WorldMeshStyle::BaseColor baseColor;
        Blend blend;
        Depth depth;
        WorldMeshStyle::Overlay nativeOverlay;
        bool usesWaterLighting;
        float ambient, emissive;
        bool overlayUsesBaseUv = false;
        bool animatedOverlay = false;
        MeshScroll meshScroll = MeshScroll::None;
    };
    using Overlay = WorldMeshStyle::Overlay;
    using BaseColor = WorldMeshStyle::BaseColor;
    const MaterialCase cases[] = {
        {"sky transition", sky, &sunset, BaseColor::AddSigned,
            Blend::Premultiplied, Depth::Read, Overlay::BlendDiffuseAlpha, false, 0, 0},
        {"open water", water, &ripples, BaseColor::Modulate,
            Blend::SourceColorDestinationAlpha, Depth::Write, Overlay::Modulate2x, true, .5f, .1f},
        {"dungeon water", dungeon, nullptr, BaseColor::Modulate,
            Blend::Alpha, Depth::Read, Overlay::Modulate, true, .5f, 0},
        {"fog water", fog, &fog, BaseColor::Modulate,
            Blend::InverseSourceColorSourceColor, Depth::Write, Overlay::Modulate, true, .9f, .9f},
        {"sun flare", flare, nullptr, BaseColor::Modulate,
            Blend::SourceColorAdditive, Depth::Read, Overlay::Modulate, false, 0, 0},
        {"meteor source-color blend", flare, nullptr, BaseColor::Modulate,
            Blend::SourceColorInverseSourceColor, Depth::Read, Overlay::Modulate, false, 0, 0},
        {"stone impact overlay", dungeon, &stones, BaseColor::Modulate,
            Blend::Alpha, Depth::Write, Overlay::Modulate, false, 0, 0, true},
        {"colored projectile overlay", flare, &stones, BaseColor::Modulate,
            Blend::Alpha, Depth::Read, Overlay::SmoothAdd, false, 0, 0},
        {"spinning projectile overlay", flare, &stones, BaseColor::SmoothAdd,
            Blend::Alpha, Depth::Read, Overlay::AddSigned2x, false, 0, 0},
        {"ground item refinement", droppedItem, &dropGlow, BaseColor::Modulate2x,
            Blend::Opaque, Depth::Write, Overlay::Modulate, false, 0, 0, false, true},
        {"ground item signed dye", droppedItem, &dropSignedDye, BaseColor::DotProduct,
            Blend::Opaque, Depth::Write, Overlay::AddSigned, false, 0, 0, false, true},
        {"ground item multiplied dye", droppedItem, &dropDye, BaseColor::DotProduct,
            Blend::Opaque, Depth::Write, Overlay::Modulate4x, false, 0, 0, false, true},
        {"animated waterfall overlay U", water, &water, BaseColor::Modulate,
            Blend::SourceColorDestinationAlpha, Depth::Write, Overlay::Modulate2x, true, .5f, 0,
            false, false, MeshScroll::Waterfall},
        {"animated roof UV and fade", droppedItem, &stones, BaseColor::Modulate,
            Blend::SourceAlphaDestinationColor, Depth::Write, Overlay::Modulate, false, 0, 0,
            true, false, MeshScroll::Diagonal},
    };
    std::ofstream metrics(folder / "sky-water-metrics.csv");
    Check(static_cast<bool>(metrics), "Open sky and water metrics");
    metrics << "tick,layer,changed_pixels\n";
    bool acceptable = true;
    for (unsigned tick : {20u, 170u}) {
        for (const auto& material : cases) {
            const bool transition = material.baseColor == BaseColor::AddSigned;
            const bool sunFlare = material.blend == Blend::SourceColorAdditive;
            const bool occluded = sunFlare && tick == 170;
            const auto tint = (tick << 24) | (material.animatedOverlay ? 0x0046a36cu : 0x00888888u);
            const auto scroll = tick / 255.0f;
            std::array<Vertex, 4> vertices{};
            for (size_t i = 0; i < vertices.size(); ++i) {
                const auto u = static_cast<float>(i / 2);
                const auto v = static_cast<float>(i % 2);
                auto& vertex = vertices[i];
                vertex.position = {-0.7f + 1.4f * u, -0.55f + 1.1f * v, sunFlare ? 0.8f : 0.5f};
                vertex.uv = {u, v + (material.usesWaterLighting ? scroll : 0.0f)};
                vertex.overlayUv = {u + scroll, v + (material.animatedOverlay ? scroll : 0.0f)};
                vertex.color = tint;
            }
            field_scene_test::Geometry geometry;
            geometry.Quad(vertices);

            WorldMeshStyle style;
            style.textureAlphaOnly = true;
            style.overlay = material.nativeOverlay;
            style.baseColor = material.baseColor;
            style.overlayAlpha = material.overlay != nullptr;
            style.scrollOverlayFromBase = transition || material.overlayUsesBaseUv || material.animatedOverlay;
            if (material.animatedOverlay)
                style.overlayScroll = scroll;
            if (material.meshScroll == MeshScroll::Waterfall) {
                style.uvSources = WorldMeshStyle::OverlayUFromBase;
                style.overlayUvOffset.x = -scroll;
            } else if (material.meshScroll == MeshScroll::Diagonal) {
                style.uvSources = WorldMeshStyle::BaseUFromOverlay | WorldMeshStyle::BaseVFromOverlay |
                    WorldMeshStyle::OverlayFromAnimatedBase;
                style.uvOffset = {scroll, -scroll};
            }
            if (material.usesWaterLighting) {
                constexpr float globalAmbient = 102.0f / 255.0f;
                const float color = globalAmbient * material.ambient + material.emissive;
                style.surface.lighting.diffuseSource = TerrainLighting::DiffuseSource::Material;
                style.surface.lighting.ambientAndEmissive = {color, color, color, 1};
            }

            BeginFrame(candidate);
            if (occluded) {
                ComPtr<ID3D11DepthStencilView> depth;
                candidate.Context()->OMGetRenderTargets(0, nullptr, depth.GetAddressOf());
                Check(depth != nullptr, "Get DX11 foreground depth target");
                candidate.Context()->ClearDepthStencilView(depth.Get(), D3D11_CLEAR_DEPTH, 0.5f, 0);
            }
            PassState pass{material.blend, material.depth, Sampling::LinearWrap};
            pass.overlay = material.overlay ? material.overlay->view.Get() : nullptr;
            Require(pipeline.DrawWorldStream(candidate.Context(), vertices.data(), 4, geometry.indices.data(), 6,
                D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST, material.base.view.Get(), transform,
                Width, Height, pass, style), "Draw DX11 sky/water material");
            auto rendered = ReadFrame(candidate);
            PresentFrame(candidate);
            if (occluded) {
                Check(rendered == empty,
                    "Foreground depth did not hide the sun flare");
                metrics << tick << ",occluded sun flare,0\n";
            } else {
                acceptable &= CoversLayer(metrics, tick, {material.name, 500}, empty, rendered);
            }
        }
    }
    Check(acceptable, "Sky, water, or sun flare have insufficient coverage");
}

void CompareEquipment(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    const auto path = root / "mesh/swordnew1.msa";
    auto input = Open(path);
    std::uint32_t header[3];
    Read(input, header, std::size(header));
    Check(msa_load::LoadedFvf(header[0]) == msa_load::UvAnimatedFvf && header[1] == 32 && header[2] == 1,
        "Expected a single animated UV material for the sword");
    msa_load::Range range;
    Read(input, &range, 1);
    input.seekg(msa_load::TextureFieldBytes, std::ios::cur);
    field_scene_test::Geometry mesh;
    std::uint32_t bytes;
    Read(input, &bytes, 1);
    Check(msa_load::ValidIndexBytes(bytes, fs::file_size(path) - static_cast<std::streamoff>(input.tellg())),
        "Read sword index size");
    mesh.indices.resize(bytes / sizeof(std::uint16_t));
    Read(input, mesh.indices.data(), mesh.indices.size());
    Read(input, &bytes, 1);
    msa_load::VertexPlan plan;
    Check(msa_load::PlanVertices(header[0], header[1], bytes, fs::file_size(path) - static_cast<std::streamoff>(input.tellg()), plan) &&
        msa_load::RangesFit(&range, 1, plan.vertices, static_cast<UINT>(mesh.indices.size())),
        "Read sword vertex layout");
    Check(range.FaceStart == 0 && range.FaceCount * 3 == mesh.indices.size(), "Expected the full sword material");
    mesh.vertices.resize(plan.vertices);
    for (auto& vertex : mesh.vertices) {
        float values[8];
        Read(input, values, std::size(values));
        vertex.position = XMFLOAT3(values);
        vertex.normal = XMFLOAT3(values + 3);
        vertex.uv = XMFLOAT2(values + 6);
    }
    auto effects = Open(root / "Effect/EffectTextureList.bin");
    const FieldTexture base(root / "mesh/swordnew1.wys", candidate.Device());
    const FieldTexture glow(root / TexturePath(effects, 264, 270), candidate.Device());
    DrawMesh geometry(candidate.Device(), mesh);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, XMMatrixRotationX(-XM_PIDIV2) * XMMatrixScaling(0.60f, 0.60f, 0.60f) *
        XMMatrixTranslation(0, -0.43f, 0.5f));
    std::ofstream metrics(folder / "equipment-metrics.csv");
    Check(static_cast<bool>(metrics), "Open equipment coverage output");
    metrics << "tick,layer,changed_pixels\n";
    for (const unsigned tick : {2500u, 7500u}) {
        const float scroll = tick / 10000.0f;
        const bool bright = tick == 7500;
        BeginFrame(candidate);
        WorldMeshStyle style;
        style.overlay = WorldMeshStyle::Overlay::SmoothAdd;
        style.colorScale = 4;
        style.overlayScroll = scroll;
        style.scrollOverlayFromBase = true;
        const PassState pass{bright ? Blend::SquareColors : Blend::Opaque, Depth::Write,
            Sampling::LinearWrap, glow.view.Get()};
        Require(pipeline.DrawWorldMesh(candidate.Context(), geometry.geometry, 0, static_cast<UINT>(mesh.indices.size()),
            base.view.Get(), transform, Width, Height, pass, style), "Draw DX11 sword with scrolled glow");
        Check(CoversLayer(metrics, tick, {"refined sword", 1000}, empty, ReadFrame(candidate)),
            "DX11 refined sword has insufficient coverage");
        PresentFrame(candidate);
    }

    const auto view = XMMatrixLookAtLH(XMVectorSet(0, 0, 50, 1), XMVectorZero(), XMVectorSet(0, 1, 0, 0));
    const auto projection = XMMatrixPerspectiveFovLH(0.1f, static_cast<float>(Width) / Height, 10.0f, 100.0f);
    const FieldTexture halo(root / TexturePath(effects, 264, 56), candidate.Device());
    for (const bool refined : {false, true}) {
        const auto world = XMMatrixRotationRollPitchYaw(-XM_PIDIV2, refined ? 0.48f : 0.0f, 0) *
            XMMatrixScaling(1.5f, 1.5f, 1.5f) * XMMatrixTranslation(refined ? 1.2f : -1.2f, -1.15f, 0);
        const auto clip = Matrix(world * view * projection);
        const auto alpha = native_inventory_lighting::AlphaReference(32);
        const auto* overlay = refined ? &glow : nullptr;
        BeginFrame(candidate);
        WydMaterial material{};
        material.Diffuse = {0.85f, 0.85f, 0.85f, 0.0f};
        material.Emissive = {0.355f, 0.355f, 0.355f, 0.0f};
        constexpr float scroll = 0.625f;

        WorldMeshStyle icon;
        icon.textureAlphaOnly = true;
        icon.minAlpha = static_cast<std::uint8_t>(alpha);
        icon.surface.cull = Cull::CounterClockwise;
        icon.surface.lighting.diffuseSource = TerrainLighting::DiffuseSource::Material;
        icon.surface.lighting.materialDiffuse = {material.Diffuse.r, material.Diffuse.g, material.Diffuse.b, 0};
        icon.surface.lighting.ambientAndEmissive = {material.Emissive.r, material.Emissive.g, material.Emissive.b, 0};
        XMStoreFloat4x4(&icon.surface.lighting.normalToView, XMMatrixTranspose(XMMatrixInverse(nullptr, world * view)));
        WydLight lights[2]{};
        native_inventory_lighting::Prepare(lights);
        lights[0].Direction = {1, -1, -1};
        lights[1].Direction = {0, 0, 1};
        for (UINT i = 0; i < std::size(lights); ++i) {
            auto& light = lights[i];
            auto& native = icon.surface.lighting.directional[i];
            const auto direction = XMVectorSet(-light.Direction.x, -light.Direction.y, -light.Direction.z, 0);
            XMStoreFloat4(&native.toward, XMVector3Normalize(XMVector3TransformNormal(direction, view)));
            native.diffuse = {light.Diffuse.r, light.Diffuse.g, light.Diffuse.b, 0};
        }
        icon.overlay = WorldMeshStyle::Overlay::SmoothAdd;
        icon.colorScale = refined ? 2.0f : 1.0f;
        icon.overlayScroll = scroll;
        icon.scrollOverlayFromBase = refined;
        const PassState pass{Blend::Premultiplied, Depth::Disabled, Sampling::LinearWrap,
            overlay ? overlay->view.Get() : nullptr};
        Require(pipeline.DrawWorldMesh(candidate.Context(), geometry.geometry, 0, static_cast<UINT>(mesh.indices.size()),
            base.view.Get(), clip, Width, Height, pass, icon), "Draw DX11 inventory icon");
        const auto inventory = ReadFrame(candidate);
        Check(CoversLayer(metrics, 0, {refined ? "rotated inventory refinement" : "plain inventory icon", 200}, empty, inventory),
            "Inventory icon has insufficient coverage");
        if (refined) {
            const auto glowQuad = screen_quads::Rectangle(496.0f, 237.0f, 96.0f, 96.0f, 1.0f, 1.0f);
            const ScreenStyle haloStyle{0xffaaa878u, Blend::Additive, Sampling::LinearWrap, icon.minAlpha};
            Require(pipeline.DrawScreenQuads(candidate.Context(), halo.view.Get(), &glowQuad, 1,
                Width, Height, haloStyle), "Draw DX11 inventory halo over icon");
            Check(CoversLayer(metrics, 0, {"inventory halo", 40}, inventory, ReadFrame(candidate)),
                "Inventory halo has insufficient coverage");
        }
        PresentFrame(candidate);
    }
}

void CompareCombatOverlay(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    const auto draw = [&](ID3D11ShaderResourceView* texture11,
        const screen_quads::Quad* quads, UINT count, const ScreenStyle& style) {
        Require(pipeline.DrawScreenQuads(candidate.Context(), texture11, quads, count, Width, Height, style),
            "Draw native DX11 screen quads");
    };
    auto setsFile = Open(root / "UI/UITextureSetList.txt");
    const std::string text{std::istreambuf_iterator<char>(setsFile), {}};
    ui_texture_set::Report report;
    const auto sets = ui_texture_set::Parse(text, 600, report);
    const int setIndex = damage_number::TextureSet(2);
    const auto numberSet = std::find_if(sets.begin(), sets.end(), [=](const auto& set) { return set.setIndex == setIndex; });
    Check(numberSet != sets.end() && numberSet->coords.size() > 10, "Missing blue combat number atlas");
    auto textureList = Open(root / "UI/UITextureList.bin");
    const auto index = numberSet->coords[0].nTextureIndex;
    const FieldTexture numbers(root / TexturePath(textureList, 264, index), candidate.Device());
    const auto glyphQuad = [&](size_t digit, float x) {
        const auto& coord = numberSet->coords[digit];
        Check(coord.nTextureIndex == index, "Unexpected blue glyph atlas change");
        return screen_quads::Damage({static_cast<float>(coord.nStartX), static_cast<float>(coord.nStartY),
            static_cast<float>(coord.nWidth), static_cast<float>(coord.nHeight), x, 216}, 0.5f,
            static_cast<float>(numbers.width), static_cast<float>(numbers.height));
    };
    const std::array<screen_quads::Quad, 4> heal = {glyphQuad(10, 290), glyphQuad(2, 307),
        glyphQuad(0, 324), glyphQuad(0, 341)};

    struct FontBitmap {
        HDC dc = nullptr;
        HBITMAP bitmap = nullptr;
        HFONT font = nullptr;
        unsigned int* bits = nullptr;
        BITMAPINFO info{};
        font_gdi::NativeApi api;
        ~FontBitmap() { font_gdi::Release(api, dc, bitmap, font, bits, info); }
    } font;
    constexpr int BitmapSize = 512;
    constexpr int AtlasRows = BitmapSize / 8;
    constexpr int FontHeight = 16;
    constexpr int TextRows = 2 * (FontHeight + 1);
    Check(font_gdi::Ensure(font.api, BitmapSize, FontHeight, 500, "Tahoma", font.dc,
        font.bitmap, font.font, font.bits, font.info), "Create 7.48 font bitmap");
    const RECT clear{0, 0, BitmapSize, AtlasRows};
    Check(FillRect(font.dc, &clear, static_cast<HBRUSH>(GetStockObject(BLACK_BRUSH))), "Clear font bitmap");
    constexpr char English[] = "Equipment";
    constexpr char Portuguese[] = "Prote\xE7\xE3o";
    SIZE english{}, portuguese{};
    Check(resource_text::Draw(font.dc, 0, 0, English, sizeof(English) - 1) &&
        resource_text::Draw(font.dc, 0, FontHeight + 1, Portuguese, sizeof(Portuguese) - 1) &&
        resource_text::Measure(font.dc, English, sizeof(English) - 1, &english) &&
        resource_text::Measure(font.dc, Portuguese, sizeof(Portuguese) - 1, &portuguese) && GdiFlush(),
        "Rasterize and measure EN/PT font samples");
    texture_upload11::FontMask font11;
    Require(font11.Update(candidate.Context(), font.bits, BitmapSize, BitmapSize, TextRows, AtlasRows), "Upload DX11 text mask");
    auto* originalView = font11.View();
    Check(font11.Update(candidate.Context(), font.bits, BitmapSize, BitmapSize, TextRows, TextRows - 1) == E_INVALIDARG &&
        font11.View() == originalView, "Reject invalid native font atlas without replacing the texture");
    Require(font11.Update(candidate.Context(), font.bits, BitmapSize, BitmapSize, TextRows, AtlasRows), "Refresh DX11 font atlas");
    Check(font11.View() == originalView, "Font update replaced a matching atlas");

    BeginFrame(candidate);
    Check(pipeline.DrawScreenQuads(candidate.Context(), numbers.view.Get(), heal.data(),
        screen_quads::MaxDamageGlyphs + 1, Width, Height, {}) == E_INVALIDARG, "Oversized glyph batch accepted");
    draw(numbers.view.Get(), heal.data(), static_cast<UINT>(heal.size()), {0xd0ffffffu});
    const auto damage = ReadFrame(candidate);

    const auto hp = screen_quads::Rectangle(285, 202, 70, 5);
    const auto mp = screen_quads::Rectangle(285, 206, 42, 5);
    draw(nullptr, &hp, 1, {0xffff0000u, Blend::Opaque});
    draw(nullptr, &mp, 1, {0xff0077ffu, Blend::Alpha});
    const auto bars = ReadFrame(candidate);
    Check(bars[204 * Width + 300] == 0xffff0000u && bars[206 * Width + 300] == 0xff0077ffu,
        "HP/MP strips use the previous combat texture or the wrong tint");

    const screen_quads::Quad captions[] = {
        screen_quads::Font(0, 0, static_cast<float>(english.cx), FontHeight, 286, 254, 1.25f, 1.25f, BitmapSize, AtlasRows),
        screen_quads::Font(0, FontHeight + 1, static_cast<float>(portuguese.cx), FontHeight, 286, 282, 1.25f, 1.25f, BitmapSize, AtlasRows),
    };
    draw(font11.View(), captions, ARRAYSIZE(captions), FontMaskStyle(0xfff5e6c7u, 1.0f));
    const auto labels = ReadFrame(candidate);
    PresentFrame(candidate);

    std::ofstream metrics(folder / "combat-overlay-metrics.csv");
    Check(static_cast<bool>(metrics), "Open combat overlay output");
    metrics << "tick,layer,changed_pixels\n";
    Check(CoversLayer(metrics, 0, {"heal +200", 50}, empty, damage), "Blue combat glyphs differ");
    Check(CoversLayer(metrics, 0, {"HP/MP strips", 300}, damage, bars), "Solid combat strips differ");
    Check(CoversLayer(metrics, 0, {"EN/PT text", 180}, bars, labels), "Localized font masks differ");
    Save(folder / "combat-overlay-dx11.bmp", labels);

    BeginFrame(candidate);
    constexpr int BarX = 285;
    constexpr int BarWidth = 72;
    constexpr int EmptyHpY = 304;
    constexpr int FullMpY = 314;
    constexpr unsigned BarBackground = 0xff333333u;
    const auto drawResource = [&](int y, int current, unsigned color) {
        const float left = static_cast<float>(BarX);
        const float width = static_cast<float>(BarWidth);
        const float top = static_cast<float>(y);
        const auto panel = screen_quads::Rectangle(left, top, width, 7);
        draw(nullptr, &panel, 1, {BarBackground, Blend::Alpha});
        const float inset = resource_ui::HorizontalFillInset;
        const auto fill = screen_quads::Rectangle(left + inset, top + inset,
            resource_ui::InsetHorizontalFillWidth(width, current, 919), 3);
        draw(nullptr, &fill, 1, {color, Blend::Alpha});
    };
    drawResource(EmptyHpY, 0, 0xff9ef048u);
    drawResource(FullMpY, 919, 0xff0077ffu);
    const auto boundedBars = ReadFrame(candidate);
    const auto emptyHp = (EmptyHpY + 2) * Width + BarX;
    Check(boundedBars[emptyHp - 1] == empty[emptyHp - 1] && boundedBars[emptyHp] == BarBackground &&
        boundedBars[emptyHp + 2] == BarBackground, "Empty HP fill leaves the left edge clear");
    const auto fullMp = (FullMpY + 2) * Width + BarX;
    Check(boundedBars[fullMp + 2] == 0xff0077ffu && boundedBars[fullMp + BarWidth - 3] == 0xff0077ffu &&
        boundedBars[fullMp + BarWidth - 2] == BarBackground && boundedBars[fullMp + BarWidth] == empty[fullMp + BarWidth],
        "Full MP fill stops inside the panel");
    PresentFrame(candidate);
}

void CheckReceivedHitFlash(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    auto textures = Open(root / "Effect/EffectTextureList.bin");
    const auto countChanged = [&](const Pixels& frame) {
        std::size_t changed = 0;
        for (std::size_t i = 0; i < frame.size(); ++i)
            changed += (frame[i] & 0x00ffffffu) != (empty[i] & 0x00ffffffu);
        return changed;
    };
    for (const int index : {119, 120}) {
        const FieldTexture texture(root / TexturePath(textures, 264, index), candidate.Device());
        const auto render = [&](float size, std::uint32_t color, int hits) {
            const textured_draw11::Vertex vertices[] = {
                {{-0.5f, -0.5f, 0.5f}, {0.02f, 0.98f}, {}, {}, {}, color},
                {{-0.5f,  0.5f, 0.5f}, {0.02f, 0.02f}, {}, {}, {}, color},
                {{ 0.5f, -0.5f, 0.5f}, {0.98f, 0.98f}, {}, {}, {}, color},
                {{ 0.5f,  0.5f, 0.5f}, {0.98f, 0.02f}, {}, {}, {}, color},
            };
            const auto transform = Matrix(XMMatrixScaling(size * 0.36f, size * 0.36f, 1));
            const PassState pass{Blend::Alpha, Depth::Read, Sampling::LinearWrap};
            BeginFrame(candidate);
            for (int hit = 0; hit < hits; ++hit)
                Require(pipeline.DrawWorldStream(candidate.Context(), vertices, ARRAYSIZE(vertices),
                    nullptr, 0, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP, texture.view.Get(),
                    transform, Width, Height, pass, {}), "Draw received-hit flash");
            auto pixels = ReadFrame(candidate);
            PresentFrame(candidate);
            return pixels;
        };
        constexpr float ActorHeight = 1.5f;
        const auto before = render(1.5f * (ActorHeight + 1.01f) + 0.5f, 0xffffffffu, 2);
        const auto after = render(human_combat::HitFlashSize(ActorHeight), human_combat::kHitFlashColor, 2);
        const auto beforeCount = countChanged(before);
        const auto afterCount = countChanged(after);
        Check(afterCount > 0 && afterCount < beforeCount, "Received-hit flash must remain visible in a smaller area");
        Check(std::none_of(after.begin(), after.end(), [](std::uint32_t pixel) {
            return (pixel & 0x00ffffffu) == 0x00ffffffu;
        }), "Two overlapping hit flashes produced a white pixel");
        std::printf("Received-hit texture %d, changed pixels before=%zu after=%zu\n", index, beforeCount, afterCount);
        Save(folder / ("received-hit-" + std::to_string(index) + "-before.bmp"), before);
        Save(folder / ("received-hit-" + std::to_string(index) + "-after.bmp"), after);
    }
}

void CheckReducedFontStroke(WindowDevice11& candidate, Pipeline& pipeline)
{
    constexpr float Scale = 0.75f;
    constexpr std::uint32_t Ink = 0xffffffffu;
    constexpr std::uint32_t Stroke[] = {
        0, 0, Ink, 0,
        0, 0, Ink, 0,
        0, 0, Ink, 0,
        0, 0, Ink, 0,
    };
    auto* context = candidate.Context();
    texture_upload11::FontMask font;
    Require(font.Update(context, Stroke, 4, 4, 4, 4), "Upload single-pixel font stroke");
    const D3D11_VIEWPORT viewport{0, 0, Width * Scale, Height * Scale, 0, 1};
    const auto quad = screen_quads::Rectangle(64, 64, 4, 4, 1, 1);
    const auto sample = [&](const ScreenStyle& style) {
        BeginFrame(candidate);
        context->RSSetViewports(1, &viewport);
        Require(pipeline.DrawScreenQuads(context, font.View(), &quad, 1, Width, Height, style), "Draw reduced font stroke");
        const auto pixel = ReadFrame(candidate)[49 * Width + 50];
        PresentFrame(candidate);
        return pixel;
    };
    const auto point = (sample(FontMaskStyle(Ink, 1.0f)) >> 16) & 0xffu;
    const auto filtered = (sample(FontMaskStyle(Ink, Scale)) >> 16) & 0xffu;
    std::printf("Reduced font stroke red channel: point=%u linear=%u\n", point, filtered);
    Check(point == 255 && filtered >= 160 && filtered <= 190, "Reduced text lost fractional stroke coverage");

    constexpr std::uint32_t tint = 0x00b8884cu;
    const auto transparent = sample(FontMaskStyle(tint, 1.0f));
    const auto partial = sample(FontMaskStyle(tint | 0x80000000u, 1.0f));
    const auto opaque = sample(FontMaskStyle(tint | 0xff000000u, 1.0f));
    Check((opaque & 0x00ffffffu) == tint && transparent == Background,
        "Font tint must preserve RGB at full opacity and leave the background at zero opacity");
    for (const unsigned shift : {0u, 8u, 16u}) {
        const int source = (tint >> shift) & 0xffu;
        const int background = (Background >> shift) & 0xffu;
        const int blended = (partial >> shift) & 0xffu;
        const int expected = (source * 128 + background * 127 + 127) / 255;
        Check(std::abs(blended - expected) <= 1, "A partly transparent font must blend each channel");
    }
}

void CompareStaticObjectMaterials(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    static_assert(StaticObjectMinAlpha('A', false, true, false, 32) == 0xdd);
    static_assert(StaticObjectMinAlpha('N', true, true, true, 32) == 0xaa);
    static_assert(StaticObjectMinAlpha('N', true, true, true, 16) == 0xff);
    static_assert(StaticObjectMinAlpha('N', false, true, false, 16) == 0x0d);
    const FieldTexture bark(root / "mesh/win011.wys", candidate.Device());
    const FieldTexture branches(root / "mesh/win012.wys", candidate.Device());
    const auto transform = Matrix(XMMatrixIdentity());
    PassState pass{Blend::Opaque, Depth::Write, Sampling::LinearWrap};
    BeginFrame(candidate);
    const auto draw = [&](const FieldTexture& texture, char materialAlpha, float left,
        bool fade = false, bool nvidia = false) {
        std::array<Vertex, 4> vertices{};
        for (size_t i = 0; i < vertices.size(); ++i) {
            const float u = static_cast<float>(i / 2);
            const float v = static_cast<float>(i % 2);
            vertices[i].position = {left + 0.75f * u, 0.5f - v, 0.5f};
            vertices[i].uv = {u, v};
            if (fade) vertices[i].color = 0x80ffffffu;
        }
        field_scene_test::Geometry quad;
        quad.Quad(vertices);
        DrawMesh mesh(candidate.Device(), quad);
        WorldMeshStyle style;
        style.textureAlphaOnly = !fade;
        style.minAlpha = StaticObjectMinAlpha(materialAlpha, false, fade, nvidia, 32);
        Require(pipeline.DrawWorldMesh(candidate.Context(), mesh.geometry, 0, 6, texture.view.Get(),
            transform, Width, Height, pass, style), "Draw native static object material");
    };
    draw(bark, 'N', -0.85f);
    draw(branches, 'A', 0.1f);
    const auto rendered = ReadFrame(candidate);
    PresentFrame(candidate);
    std::ofstream metrics(folder / "static-object-materials.csv");
    Check(static_cast<bool>(metrics), "Open static object material output");
    metrics << "tick,layer,changed_pixels\n";
    Check(CoversLayer(metrics, 0, {"Nippleheim bark and branch cutout", 2000}, empty, rendered),
        "DX11 opaque bark and branch cutout have insufficient coverage");
    const FieldTexture window(root / "mesh/win001.wys", candidate.Device());
    pass.blend = Blend::Alpha;
    BeginFrame(candidate);
    draw(window, 'N', -0.85f, true, true);
    draw(window, 'N', 0.1f, true, 0);
    const auto faded = ReadFrame(candidate);
    PresentFrame(candidate);
    Check(CoversLayer(metrics, 0, {"half opacity NVIDIA and default", 2000}, empty, faded),
        "DX11 adapter-specific fade has insufficient coverage");
}

void CompareLeaf(const fs::path& root, const fs::path& folder,
    WindowDevice11& candidate, Pipeline& pipeline, const Pixels& empty)
{
    // Map object 311 uses bone set 61, mesh lf010101 and the full-diffuse skin shader.
    Part part(root, "mesh/lf010101");
    DrawMesh mesh(candidate.Device(), part);
    FieldTexture texture(root / part.texture, candidate.Device());
    SkinPalette palette{};
    for (auto& bone : palette) XMStoreFloat4x4(&bone, XMMatrixIdentity());
    const auto transform = Matrix(XMMatrixRotationX(-1.1f) * XMMatrixScaling(0.44f, 0.44f, 0.04f) *
        XMMatrixTranslation(0, 0, 0.5f));
    std::ofstream metrics(folder / "leaf.csv");
    Check(static_cast<bool>(metrics), "Open leaf coverage output");
    metrics << "tick,layer,changed_pixels\n";
    const auto capture = [&](const char* name, float distanceSquared, float expectedOpacity) {
        const auto nativeFade = leaf_fade::Evaluate(distanceSquared);
        Check(std::abs(nativeFade.opacity - expectedOpacity) < .001f,
            "Leaf fade differs from the specified distance");
        BeginFrame(candidate);
        WorldMeshStyle style;
        style.skinLighting = WorldMeshStyle::SkinLighting::FullDiffuse;
        style.textureAlphaOnly = !nativeFade.modulateTextureAlpha;
        style.objectToView = Matrix(XMMatrixIdentity());
        style.surface.lighting.ambientAndEmissive = {0.45f, 0.5f, 0.55f, 0};
        style.surface.lighting.materialDiffuse = {0.5f, 0.45f, 0.4f, nativeFade.opacity};
        const PassState pass{Blend::Alpha, Depth::Read, Sampling::LinearWrap, nullptr, &palette};
        Require(pipeline.DrawWorldMesh(candidate.Context(), mesh.geometry, 0, part.header.indices,
            texture.view.Get(), transform, Width, Height, pass, style), "Draw native leaf");
        auto frame = ReadFrame(candidate);
        PresentFrame(candidate);
        if (expectedOpacity > 0.0f) {
            Check(CoversLayer(metrics, 0, {name, 500}, empty, frame), "Leaf coverage too small");
        } else {
            const auto isBackground = [](std::uint32_t pixel) {
                return (pixel & 0x00ffffffu) == (Background & 0x00ffffffu);
            };
            Check(std::all_of(frame.begin(), frame.end(), isBackground), "Leaf is visible at or beyond fade end");
        }
        return frame;
    };
    // Use the reference distances independently of the native fade policy.
    const auto full = capture("map leaf 311 at fade start", 2304.0f, 1.0f);
    const auto half = capture("map leaf 311 at half opacity", 3200.0f, 0.5f);
    capture("map leaf 311 at fade end", 4096.0f, 0.0f);
    capture("map leaf 311 beyond fade end", 4544.0f, -0.25f);
    const auto restored = capture("map leaf 311 after fade", 2304.0f, 1.0f);
    Check(Changes(full, half) > 500, "Leaf alpha modulation had no effect");
    Check(full == restored, "Leaf retained alpha modulation");
}

}

int wmain(int argc, wchar_t** argv)
{
    if (argc != 4 || (std::wstring_view(argv[3]) != L"hardware" && std::wstring_view(argv[3]) != L"warp")) {
        std::fprintf(stderr, "Usage: D3D11FieldSceneTests <7.48 runtime path> <output folder> <hardware|warp>\n");
        return 2;
    }
    try {
        const auto com = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
        Require(com, "Initialize COM for WIC");
        struct ComScope { ~ComScope() { CoUninitialize(); } } comScope;
        const fs::path root = argv[1], folder = argv[2];
        fs::create_directories(folder);
        std::ofstream metrics(folder / "metrics.csv");
        Check(static_cast<bool>(metrics), "Open coverage output");
        metrics << "tick,layer,changed_pixels\n";
        Window window(L"WYD 7.48 native DX11 field scene");
        window.Resize(Width, Height);
        WindowDevice11 candidate;
        ValidateWindowLifecycle(candidate, window,
            std::wstring_view(argv[3]) == L"warp" ? D3D_DRIVER_TYPE_WARP : D3D_DRIVER_TYPE_HARDWARE);
        Pipeline pipeline;
        Require(pipeline.Create(candidate.Device()), "Create DX11 field pipeline");
        CheckFrameBrightness(candidate, pipeline);
        const auto device11 = candidate.Device();
        const auto context = candidate.Context();
        Check(texture_decode::DefaultExtent(0) == 1 && texture_decode::DefaultExtent(257) == 512 &&
            texture_decode::DefaultExtent(4096) == 4096 &&
            texture_decode::DefaultExtent(0x7fffffffu) == 0x80000000u &&
            texture_decode::DefaultExtent(0x80000000u) == 0x80000000u &&
            texture_decode::DefaultExtent(0x80000001u) == 0 &&
            texture_decode::DefaultExtent(0xffffffffu) == 0, "Texture extent rounding or overflow");
        ValidateMinimapTile(root, candidate);
        std::map<fs::path, FieldTexture> textures;
        const auto load = [&](const fs::path& path) -> const FieldTexture& {
            return textures.try_emplace(path, root / path, device11).first->second;
        };

        const auto landscape = LoadTerrain(root);
        std::vector<TerrainTile> terrainTiles;
        for (const auto& terrain : landscape) {
            const auto& front = load(terrain.base);
            const auto& back = load(terrain.overlay);
            for (size_t start = 0; start < terrain.vertices.size(); start += 4) {
                TerrainTile tile{{}, front.view.Get(), back.view.Get()};
                std::copy_n(terrain.vertices.begin() + start, tile.vertices.size(), tile.vertices.begin());
                terrainTiles.push_back(tile);
            }
        }
        const Animation animation(root);
        std::vector<Part> parts;
        std::vector<DrawMesh> skinMeshes;
        for (unsigned number = 1; number <= 6; ++number) {
            auto& part = parts.emplace_back(root, number);
            skinMeshes.emplace_back(device11, part);
            load(part.texture);
        }
        const auto hud = LoadHud(root);
        for (const auto& sprite : hud) {
            const auto& texture = load(sprite.texture);
            Check(sprite.source.right <= static_cast<LONG>(texture.width) &&
                sprite.source.bottom <= static_cast<LONG>(texture.height), "HUD source outside its atlas");
        }
        auto effectsList = Open(root / "Effect/EffectTextureList.bin");
        const auto& shadow = load(TexturePath(effectsList, 264, 4));
        std::array<fs::path, 8> fireFrames;
        for (size_t i = 0; i < fireFrames.size(); ++i) {
            fireFrames[i] = TexturePath(effectsList, 264, 11 + static_cast<int>(i));
            load(fireFrames[i]);
        }

        const auto eye = XMVectorSet(3.25f, 3.3f, -7.f, 1);
        const auto target = XMVectorSet(0, 1.25f, 0, 1);
        const auto up = XMVectorSet(0, 1, 0, 0);
        const auto viewProjection = XMMatrixLookAtLH(eye, target, up) *
            XMMatrixPerspectiveFovLH(XM_PIDIV4, static_cast<float>(Width) / Height, .5f, 120.f);
        const auto world = Matrix(viewProjection);
        const TerrainTile missingOverlay{terrainTiles.front().vertices, terrainTiles.front().front, nullptr};
        Check(pipeline.DrawTerrain(context, terrainTiles.data(), MaxTerrainTiles + 1, world, Width, Height) == E_INVALIDARG &&
            pipeline.DrawTerrain(context, &missingOverlay, 1, world, Width, Height) == E_INVALIDARG,
            "Reject an oversized terrain batch and a missing terrain texture");
        const auto character = Matrix(XMMatrixRotationX(-XM_PIDIV2) * XMMatrixRotationY(XM_PI) *
            XMMatrixScaling(1.55f, 1.55f, 1.55f) * XMMatrixTranslation(0, 1.42f, 0) * viewProjection);
        auto fireShape = FireBillboards(XMVector3Normalize(XMVector3Cross(up, target - eye)));
        const auto shadowShape = ContactShadow();
        for (auto& vertex : fireShape.vertices) vertex.color = 0;
        // Exercise the weather-sized stream after the small indexed shadow.
        std::vector<Vertex> fireBatch(1800, fireShape.vertices.front());
        for (size_t i = 0; i < fireShape.indices.size(); ++i)
            fireBatch[i] = fireShape.vertices[fireShape.indices[i]];
        WorldMeshStyle fireStyle;
        fireStyle.textureAlphaOnly = true;
        fireStyle.replaceVertexColor = true;
        fireStyle.vertexColor = {1, 1, 1, 1};
        const auto drawSprite = [&](const Sprite& sprite, const sprite_quad::Placement& placement) {
            const auto& texture = load(sprite.texture);
            const auto& source = sprite.source;
            const auto quad = sprite_quad::Build({source.left, source.top, source.right, source.bottom}, placement,
                texture.width, texture.height);
            Require(pipeline.DrawSprite(context, texture.view.Get(), quad, candidate.Width(), candidate.Height()),
                "Draw native DX11 sprite");
        };
        const auto read = [&]() { return ReadFrame(candidate); };

        const Pixels empty(Width * Height, Background);
        CompareLeaf(root, folder, candidate, pipeline, empty);
        Pixels openingCharacter, openingEffects;
        unsigned poseChanges = 0, effectChanges = 0;
        bool acceptable = true;
        for (unsigned tick = 0; tick < animation.ticks; ++tick) {
            BeginFrame(candidate);
            Require(pipeline.DrawTerrain(context, terrainTiles.data(), static_cast<UINT>(terrainTiles.size()),
                world, candidate.Width(), candidate.Height()), "Draw live-style terrain batch");
            const auto terrain = read();
            acceptable &= CoversLayer(metrics, tick, {"terrain", 150000}, empty, terrain);

            const auto pose = animation.Pose(tick);
            for (size_t i = 0; i < parts.size(); ++i) {
                const auto& part = parts[i];
                const auto& texture = load(part.texture);
                const auto palette = part.Palette(pose);
                WorldMeshStyle material;
                material.skinLighting = WorldMeshStyle::SkinLighting::Directional;
                XMStoreFloat4x4(&material.objectToView, XMMatrixIdentity());
                material.surface.lighting.ambientAndEmissive = {0.45f, 0.5f, 0.55f, 1.0f};
                material.surface.lighting.materialDiffuse = {0.5f, 0.45f, 0.4f, 0.0f};
                const PassState pass{Blend::Opaque, Depth::Write, Sampling::LinearWrap, nullptr, &palette};
                Require(pipeline.DrawWorldMesh(context, skinMeshes[i].geometry, 0, part.header.indices, texture.view.Get(),
                    character, candidate.Width(), candidate.Height(), pass, material), "Draw lit DX11 animated part");
            }
            const auto animated = read();
            acceptable &= CoversLayer(metrics, tick, {"character", 2000}, terrain, animated);

            Require(pipeline.DrawWorldStream(context, shadowShape.vertices.data(), static_cast<UINT>(shadowShape.vertices.size()),
                shadowShape.indices.data(), static_cast<UINT>(shadowShape.indices.size()), D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST,
                shadow.view.Get(), world, Width, Height, {Blend::Alpha, Depth::Read, Sampling::LinearWrap}, {}),
                "Draw native indexed ground shadow");
            const auto shaded = read();
            acceptable &= CoversLayer(metrics, tick, {"shadow", 200}, animated, shaded);

            const auto& fire = load(fireFrames[tick % fireFrames.size()]);
            const PassState firePass{Blend::Additive, Depth::Read, Sampling::LinearWrap};
            if (tick == 0) {
                Require(pipeline.DrawWorldStream(context, fireBatch.data(), static_cast<UINT>(fireBatch.size()), nullptr,
                    0, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST, fire.view.Get(), world, Width, Height,
                    firePass, fireStyle), "Draw weather-sized effect stream");
            } else {
                for (size_t i = 0; i < fireShape.vertices.size(); i += 4)
                    Require(pipeline.DrawWorldStream(context, fireShape.vertices.data() + i, 4, nullptr, 0,
                        D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP, fire.view.Get(), world, Width, Height,
                        firePass, fireStyle), "Draw native fire billboard");
            }
            const auto effects = read();
            acceptable &= CoversLayer(metrics, tick, {"fire", 200}, shaded, effects);
            if (tick == 0) {
                openingCharacter = animated;
                openingEffects = effects;
            }
            // The clip closes on its opening pose. The different fire frame then
            // proves effect animation without counting character motion.
            if (tick + 1 == animation.ticks) {
                Check(Changes(openingCharacter, animated) == 0, "Clip did not return to the opening pose");
                effectChanges = Changes(openingEffects, effects);
            } else {
                poseChanges = std::max(poseChanges, Changes(openingCharacter, animated));
            }

            for (const auto& sprite : hud) {
                const float sx = sprite.width / (sprite.source.right - sprite.source.left);
                const float sy = sprite.height / (sprite.source.bottom - sprite.source.top);
                drawSprite(sprite, {sprite.x, sprite.y, sx, sy, 0, 0, 0});
            }
            const auto frame = read();
            const auto& hp = hud.at(hud.size() - 3);
            const auto& mp = hud.back();
            Check(ColoredGaugePixels(frame, hp, 16) > 150 && ColoredGaugePixels(frame, mp, 0) > 150,
                "HP or MP gauge fill is missing");
            acceptable &= CoversLayer(metrics, tick, {"HUD", 10000}, effects, frame);
            acceptable &= CoversLayer(metrics, tick, {"complete", 160000}, empty, frame);
            PresentFrame(candidate);
            SaveFrame(folder, tick, frame);
            if (tick == animation.ticks / 2) {
                window.Resize(641, 481);
                ValidateClearFrame(candidate, 641, 481);
                window.Resize(Width, Height);
                std::puts("DXGI resize with field resources resident passed");
            }
        }
        BeginFrame(candidate);
        drawSprite(hud.front(), {275, 220, 1.25f, 0.8f, 70, 35, 0.36f});
        const auto rotated = read();
        std::ofstream spriteMetrics(folder / "sprite-metrics.csv");
        Check(static_cast<bool>(spriteMetrics), "Open sprite coverage output");
        spriteMetrics << "tick,layer,changed_pixels\n";
        Check(CoversLayer(spriteMetrics, 0, {"rotated HUD", 450}, empty, rotated), "Rotated sprite has insufficient coverage");
        PresentFrame(candidate);
        std::printf("Largest pose change: %u pixels | fire frame change: %u pixels\n", poseChanges, effectChanges);
        Check(poseChanges > 1000 && effectChanges > 200,
            "Animation coverage too small");
        Check(acceptable, "DX11 field scene exceeds a visual comparison limit");
        CompareEquipment(root, folder, candidate, pipeline, empty);
        CompareCombatOverlay(root, folder, candidate, pipeline, empty);
        CheckReceivedHitFlash(root, folder, candidate, pipeline, empty);
        CheckReducedFontStroke(candidate, pipeline);
        CompareStaticObjectMaterials(root, folder, candidate, pipeline, empty);
        CompareTerrainMaterial(root, folder, candidate, pipeline, landscape.front(), empty);
        CompareDungeonMaterials(root, folder, candidate, pipeline, empty);
        CompareSkyAndWater(root, folder, candidate, pipeline, empty);
        std::puts("D3D11FieldSceneTests PASS");
        return 0;
    } catch (const std::exception& error) {
        std::fprintf(stderr, "D3D11 field scene: %s\n", error.what());
        return 1;
    }
}
