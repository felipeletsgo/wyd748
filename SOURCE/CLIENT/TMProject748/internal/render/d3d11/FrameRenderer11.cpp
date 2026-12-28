#include "pch.h"
#include "FrameRenderer11.h"

#include "LegacyDrawState11.h"
#include "TextureUpload11.h"
#include "RenderDevice.h"
#include "Structures.h"
#include "TextureManager.h"
#include "TMMesh.h"
#include "CMesh.h"
#include "TMSkinMesh.h"
#include "TMCamera.h"
#include "TerrainQueryPolicy.h"
#include "TMHuman.h"
#include "TMGlobal.h"
#include "ClientSettings.h"
#include "NativeInventoryLighting.h"
#include "../mesh/ApprenticeMantleTint.h"
#include "../mesh/RefinedMaterial.h"
#include "../mesh/DyePixelShader.h"
#include "../mesh/NativeMountGlow.h"
#include "../mesh/RefinementGlowTexture.h"
#include "TMLog.h"
#include <cstring>
#include <cmath>
#include <utility>

namespace {
constexpr int MinimapSlot = texture_upload11::MinimapAtlas::Slot;
using textured_draw11::Blend;
using textured_draw11::WorldMeshStyle;

DirectX::XMFLOAT3 Rgb(std::uint32_t color)
{
    return {((color >> 16) & 0xffu) / 255.0f, ((color >> 8) & 0xffu) / 255.0f, (color & 0xffu) / 255.0f};
}

DirectX::XMMATRIX Matrix(const WydMATRIX& source)
{
    DirectX::XMFLOAT4X4 matrix;
    static_assert(sizeof(matrix) == sizeof(source));
    std::memcpy(&matrix, &source, sizeof(matrix));
    return DirectX::XMLoadFloat4x4(&matrix);
}

DirectX::XMMATRIX StaticObjectWorldView(const TMMesh& mesh, float x, float y, float z, float yaw,
    const RenderDevice& reference)
{
    using namespace DirectX;
    return Matrix(reference.m_matWorld) * XMMatrixRotationRollPitchYaw(-XM_PIDIV2, yaw, 0) *
        XMMatrixScaling(mesh.m_fScaleH, mesh.m_fScaleV, mesh.m_fScaleH) *
        XMMatrixTranslation(x, y, z) * Matrix(reference.m_matView);
}

textured_draw11::TerrainLighting SurfaceLighting(DirectX::FXMMATRIX worldView, DirectX::CXMMATRIX view,
    const WydMaterial& material, const WydLight (&lights)[2], DWORD ambientColor, bool useVertexColor,
    const std::array<WydLight, 6>& points = {})
{
    using namespace DirectX;
    using DiffuseSource = textured_draw11::TerrainLighting::DiffuseSource;
    textured_draw11::TerrainLighting lighting;
    lighting.diffuseSource = useVertexColor ? DiffuseSource::Vertex : DiffuseSource::Material;
    XMStoreFloat4x4(&lighting.normalToView, XMMatrixTranspose(XMMatrixInverse(nullptr, worldView)));
    auto ambient = Rgb(ambientColor);
    for (size_t i = 0; i < lighting.directional.size(); ++i) {
        const auto& light = lights[i];
        const auto incoming = XMVectorSet(-light.Direction.x, -light.Direction.y, -light.Direction.z, 0);
        XMStoreFloat4(&lighting.directional[i].toward, XMVector3Normalize(XMVector3TransformNormal(incoming, view)));
        lighting.directional[i].diffuse = {light.Diffuse.r, light.Diffuse.g, light.Diffuse.b, light.Diffuse.a};
        ambient.x += light.Ambient.r;
        ambient.y += light.Ambient.g;
        ambient.z += light.Ambient.b;
    }
    lighting.ambientAndEmissive = {ambient.x * material.Ambient.r + material.Emissive.r,
        ambient.y * material.Ambient.g + material.Emissive.g, ambient.z * material.Ambient.b + material.Emissive.b, 0};
    lighting.materialDiffuse = {material.Diffuse.r, material.Diffuse.g, material.Diffuse.b, material.Diffuse.a};
    XMStoreFloat4x4(&lighting.objectToView, worldView);
    for (const auto& light : points) {
        if (light.Range <= 0)
            continue;
        auto& point = lighting.points[lighting.pointCount++];
        const auto position = XMVectorSet(light.Position.x, light.Position.y, light.Position.z, 1);
        XMStoreFloat4(&point.positionAndRange, XMVector3TransformCoord(position, view));
        point.positionAndRange.w = light.Range;
        point.attenuation = {light.Attenuation0, light.Attenuation1, light.Attenuation2, 0};
        point.diffuse = {light.Diffuse.r, light.Diffuse.g, light.Diffuse.b, 0};
        point.ambient = {light.Ambient.r * material.Ambient.r, light.Ambient.g * material.Ambient.g,
            light.Ambient.b * material.Ambient.b, 0};
    }
    return lighting;
}

textured_draw11::TerrainLighting SurfaceLighting(DirectX::FXMMATRIX worldView, const WydMaterial& material,
    const RenderDevice& reference, bool hasVertexColor = true)
{
    const auto& state = reference.m_dwRenderStateList;
    if (state[D3DRS_LIGHTING] != TRUE) return {};
    return SurfaceLighting(worldView, Matrix(reference.m_matView), material, reference.m_light,
        state[D3DRS_AMBIENT], hasVertexColor && state[D3DRS_DIFFUSEMATERIALSOURCE] == D3DMCS_COLOR1,
        reference.pointLights);
}

textured_draw11::TerrainFog SurfaceFog(const DirectX::XMFLOAT4X4& worldView, const RenderDevice& reference)
{
    const auto& fog = reference.SceneFog();
    return {Rgb(fog.color), {worldView._13, worldView._23, worldView._33, worldView._43}, fog.start, fog.end};
}

textured_draw11::Depth WorldDepth(const RenderDevice& reference, bool allowWrite)
{
    using textured_draw11::Depth;
    const auto& state = reference.m_dwRenderStateList;
    if (state[D3DRS_ZENABLE] == D3DZB_FALSE) return Depth::Disabled;
    return allowWrite && state[D3DRS_ZWRITEENABLE] == TRUE ? Depth::Write : Depth::Read;
}

WorldMeshStyle EffectMaterial(const FrameRenderer11::EffectStyle& effect, DirectX::FXMMATRIX worldView,
    const RenderDevice& reference)
{
    WorldMeshStyle style;
    style.textureAlphaOnly = effect.textureAlphaOnly;
    style.surface.cull = effect.cull;
    if (effect.fog && reference.m_bFog) {
        DirectX::XMStoreFloat4x4(&style.objectToView, worldView);
        style.surface.fog = SurfaceFog(style.objectToView, reference);
    }
    style.surface.anisotropy = effect.anisotropy.value_or(reference.m_worldAnisotropy);
    return style;
}

struct MeshOverlay {
    int texture = -1;
    int sheen = -1;
    int palette = -1;
    WorldMeshStyle::Overlay op = WorldMeshStyle::Overlay::SmoothAdd;
    float gain = 1;
};

constexpr int DyePalettes[] = {275, 288, 301, 314, 327, 340, 353, 366, 425, 392};
constexpr int LegendaryOverlayBases[] = {153, 166, 246, 260};

// Native 7.48 has two glow combinations. Owner selection: use the plain one on
// every adapter. It keeps the glow color; the doubled base turns it white.
MeshOverlay SelectSkinOverlay(const CMesh& mesh)
{
    using Overlay = WorldMeshStyle::Overlay;
    const int level = mesh.m_sMultiType;
    const int kind = mesh.m_sLegendType;
    if (!(level > 0 && mesh.m_pParentSkin->m_cEnableMultiTex == 1) && !(kind >= 4 && kind <= 8))
        return {};
    const int grade = (std::min)(level, 12);
    if (kind >= 116 && kind <= 125)
    {
        const int palette = DyePalettes[kind - 116];
        const int mask = kind == 124 ? 314 : palette;
        return {mask, mask + grade - 1, palette, Overlay::Dye};
    }
    if (kind == 4)
        return {179 + grade, -1, -1, Overlay::Modulate};
    if (kind >= 5 && kind <= 8)
        return {LegendaryOverlayBases[kind - 5] + grade, -1, -1, Overlay::Add};
    if (kind >= 9 && kind <= 12)
        return {refinement_glow::TextureBase(kind) + grade, -1, -1, Overlay::Add};
    const int texture = !mesh.m_bMount && level >= 13 ? 456 : native_mount_glow::TextureIndex(level);
    return {texture, -1, -1, Overlay::Add};
}

MeshOverlay SelectInventoryOverlay(int grade, short legend)
{
    using Overlay = WorldMeshStyle::Overlay;
    if (grade <= 0 && (legend < 4 || legend > 8))
        return {};
    if (legend == 4)
        return {179 + grade, -1, -1, Overlay::Modulate};
    if (legend >= 5 && legend <= 8)
        return {LegendaryOverlayBases[legend - 5] + grade, -1, -1, Overlay::Add};
    if (legend >= 116 && legend <= 125) {
        const int palette = DyePalettes[legend - 116];
        const int mask = legend == 124 ? 314 : palette;
        return {mask, mask + grade - 1, palette, Overlay::Dye};
    }

    const bool refined = legend >= 9 && legend <= 12;
    const int texture = refined ? refinement_glow::TextureBase(legend) + grade :
        native_mount_glow::TextureIndex(grade);
    return {texture, -1, -1, Overlay::Add};
}
}

HRESULT FrameRenderer11::Open(HWND window)
{
    const HRESULT result = device_.Open(window, driver_);
    if (FAILED(result))
        return result;
    owner_.ApplyAdapterQuirks(device_.AdapterQuirks());
    tiles_.reserve(textured_draw11::MaxTerrainTiles);
    return pipeline_.Create(device_.Device());
}

HRESULT FrameRenderer11::BeginFrame(HWND window, std::uint32_t clearColor)
{
    active_ = false;
    const HRESULT abandoned = std::exchange(drawResult_, S_OK);
    if (FAILED(abandoned)) {
        const HRESULT result = HandleDeviceLoss(abandoned);
        if (FAILED(result)) return result;
    }
    drawnTiles_ = 0;
    drawnObjects_ = 0;
    drawnSkinParts_ = 0;
    frameTime_ = timeGetTime();
    device_.CancelFrame();
    if (!device_.Device()) {
        if (!recovery_.Ready(frameTime_)) return S_FALSE;
        const HRESULT result = Open(window);
        if (FAILED(result)) return HandleDeviceLoss(result, true);
    }

    const UINT levels = TextureManager::EnvTextureMipCount();
    if (mipLevels_ != levels) {
        tiles_.clear();
        textures_ = {};
        mipLevels_ = levels;
    }
    const auto rgb = Rgb(clearColor);
    const float background[]{rgb.x, rgb.y, rgb.z, 1.0f};
    const HRESULT result = device_.BeginFrame(background);
    active_ = result == S_OK;
    if (active_)
        layout_ = ViewportLayout11::Fit(width_, height_, device_.Width(), device_.Height());
    return HandleDeviceLoss(result);
}

void FrameRenderer11::DrawScreen(ID3D11ShaderResourceView* texture, const screen_quads::Quad& quad,
    const textured_draw11::ScreenStyle& style)
{
    DrawScreen(texture, &quad, 1, style);
}

void FrameRenderer11::DrawScreen(ID3D11ShaderResourceView* texture, const screen_quads::Quad* quads,
    UINT count, const textured_draw11::ScreenStyle& style)
{
    if (!active_ || FAILED(drawResult_))
        return;
    drawResult_ = pipeline_.DrawScreenQuads(device_.Context(), texture, quads, count,
        width_, height_, style);
}

void FrameRenderer11::DrawFontMask(ID3D11ShaderResourceView* texture, const screen_quads::Quad& quad,
    std::uint32_t color)
{
    DrawScreen(texture, quad, textured_draw11::FontMaskStyle(color, layout_.scale));
}

void FrameRenderer11::DrawScreenEffect(int index, const screen_quads::Quad& quad,
    const textured_draw11::ScreenStyle& style, TextureManager& textures)
{
    if (!active_ || FAILED(drawResult_)) return;
    if (auto* texture = MeshTexture(index, true, 5000, textures))
        DrawScreen(texture, quad, style);
}

void FrameRenderer11::DrawSprite(const ScreenTexture11& texture, const sprite_quad::Source& source,
    const sprite_quad::Placement& placement)
{
    if (!active_ || FAILED(drawResult_))
        return;
    drawResult_ = pipeline_.DrawSprite(device_.Context(), texture.view.Get(),
        sprite_quad::Build(source, placement, texture.width, texture.height), width_, height_);
}

ScreenTexture11* FrameRenderer11::UITexture(int index, const TextureManager& textures)
{
    if (!device_.Device() || FAILED(drawResult_) || index < 0 || index >= MAX_UI_TEXTURE)
        return nullptr;
    auto& entry = uiTextures_[index];
    if (index == MinimapSlot && minimapTiles_) {
        const int width = TextureManager::DYNAMIC_TEXTURE_WIDTH;
        const int height = TextureManager::DYNAMIC_TEXTURE_HEIGHT;
        return minimap_.Get(Device(), width, height, GetTickCount64(), drawResult_, *minimapTiles_,
            [&](int id, std::uint32_t* pixels, int column, int row) {
                bool dds = false;
                int size = 0;
                const auto bytes = textures.ReadUITexture(id, dds, size);
                return bytes && texture_upload11::CopyMinimapTile(bytes.get(), size, pixels, width, height, column, row);
            });
    }
    if (!entry.view) {
        bool isDds = false;
        int size = 0;
        const auto bytes = textures.ReadUITexture(index, isDds, size);
        if (!bytes)
            return nullptr;
        texture_upload11::Options options;
        options.colorKey = isDds ? 0 : 0xff000000u;
        if (isDds) options.format = texture_upload11::DdsFormat(D3DDevice::m_bDxt, textures.m_stUITextureList[index].cAlpha);
        const HRESULT result = texture_upload11::Load(device_.Device(), bytes.get(), size, options,
            entry.view.GetAddressOf(), &entry.width, &entry.height);
        if (FAILED(RecordUploadResult11(result, drawResult_)))
            return nullptr;
    }
    return &entry;
}

ScreenTexture11* FrameRenderer11::GuildMark(CachedDeviceResource11<ScreenTexture11>& cache,
    const std::array<char, 632>& bitmap, UINT width, UINT height)
{
    return texture_upload11::GuildMark(Device(), cachedResources_, cache, drawResult_, bitmap, width, height);
}

void FrameRenderer11::ReleaseUITexture(int index)
{
    uiTextures_[index] = {};
}

void FrameRenderer11::SetMinimapTiles(const std::array<int, 9>& tiles)
{
    if (minimapTiles_ != tiles) {
        minimapTiles_ = tiles;
        minimap_ = {};
        uiTextures_[MinimapSlot] = {};
    }
}



ID3D11ShaderResourceView* FrameRenderer11::EnvTexture(int index, TextureManager& textures)
{
    if (index < 0 || index >= MAX_ENV_TEXTURE)
        return nullptr;
    auto* view = textures_[index].Get(frameTime_, drawResult_, [&](ID3D11ShaderResourceView** output) -> HRESULT {
        bool isDds = false;
        int size = 0;
        const auto data = textures.ReadEnvTexture(index, isDds, size);
        if (!data) return E_FAIL;

        texture_upload11::Options options;
        options.colorKey = isDds ? 0 : 0xff000000u;
        if (isDds) options.format = texture_upload11::DdsFormat(D3DDevice::m_bDxt, textures.m_stEnvTextureList[index].cAlpha);
        options.levels = mipLevels_;
        options.filter = mipLevels_ > 1 ? texture_decode::Filter::Box : texture_decode::Filter::Copy;
        return texture_upload11::Load(device_.Device(), data.get(), size, options, output);
    });
    if (view) {
        auto& entry = textures.m_stEnvTextureList[index];
        entry.dwLastUsedTime = frameTime_;
        entry.dwShowTime = 5000;
    }
    return view;
}

void FrameRenderer11::ReleaseEnvTexture(int index)
{
    textures_[index].Expire();
}

void FrameRenderer11::AddTile(const RDLNVERTEX2 (&vertices)[4], int front, int back,
    textured_draw11::TerrainOverlay overlay, TextureManager& textures)
{
    if (!active_ || FAILED(drawResult_))
        return;
    textured_draw11::TerrainTile tile{};
    tile.overlay = overlay;
    const bool hasOverlay = overlay != textured_draw11::TerrainOverlay::Disabled;
    tile.front = EnvTexture(front, textures);
    tile.back = hasOverlay ? EnvTexture(back, textures) : nullptr;
    if (!tile.front || (hasOverlay && !tile.back))
        return;

    for (size_t i = 0; i < tile.vertices.size(); ++i) {
        const auto& vertex = vertices[i];
        const auto overlayUV = hasOverlay ? DirectX::XMFLOAT2{vertex.tu2, vertex.tv2} : DirectX::XMFLOAT2{};
        tile.vertices[i] = {{vertex.position.x, vertex.position.y, vertex.position.z},
            {vertex.tu1, vertex.tv1}, overlayUV, {}, {}, vertex.diffuse,
            {vertex.normal.x, vertex.normal.y, vertex.normal.z}};
    }
    tiles_.push_back(tile);
}

void FrameRenderer11::DrawGround(const WydMATRIX& worldView, const WydMaterial& material, const RenderDevice& reference)
{
    if (!active_ || FAILED(drawResult_))
        return;
    worldMaterial_ = material;
    if (tiles_.empty())
        return;
    DirectX::XMFLOAT4X4 matrix;
    DirectX::XMStoreFloat4x4(&matrix, Matrix(worldView) * Matrix(reference.m_matProj));
    textured_draw11::TerrainStyle style;
    style.lighting = SurfaceLighting(Matrix(worldView), material, reference);
    style.anisotropy = reference.m_worldAnisotropy;
    const auto& state = reference.m_dwRenderStateList;
    if (state[D3DRS_ALPHABLENDENABLE] == TRUE) {
        if (state[D3DRS_SRCBLEND] == D3DBLEND_ONE)
            style.blend = textured_draw11::Blend::Premultiplied;
        else if (state[D3DRS_SRCBLEND] == D3DBLEND_SRCALPHA)
            style.blend = textured_draw11::Blend::Alpha;
    }
    style.cull = legacy_draw_state11::CullMode(state[D3DRS_CULLMODE]);
    if (state[D3DRS_FOGENABLE] == TRUE) {
        DirectX::XMFLOAT4X4 view;
        DirectX::XMStoreFloat4x4(&view, Matrix(worldView));
        style.fog = SurfaceFog(view, reference);
    }
    const UINT count = static_cast<UINT>(tiles_.size());
    drawResult_ = pipeline_.DrawTerrain(device_.Context(), tiles_.data(), count, matrix,
        width_, height_, style);
    if (SUCCEEDED(drawResult_)) drawnTiles_ += count;
}

ID3D11ShaderResourceView* FrameRenderer11::MeshTexture(int index, bool effect, DWORD showTime, TextureManager& textures)
{
    if (FAILED(drawResult_) || index < 0 || index >= (effect ? MAX_EFFECT_TEXTURE : MAX_MODEL_TEXTURE))
        return nullptr;
    auto& view = effect ? effectTextures_[index] : modelTextures_[index];
    auto& row = effect ? textures.m_stEffectTextureList[index] : textures.m_stModelTextureList[index];
    if (!view) {
        bool isDds = false;
        int size = 0;
        const auto bytes = textures.ReadMeshTexture(index, effect, isDds, size);
        if (!bytes) return nullptr;
        texture_upload11::Options options;
        options.levels = effect ? TextureManager::EffectTextureMipCount() : TextureManager::ModelTextureMipCount(index);
        options.filter = options.levels > 1 ? texture_decode::Filter::Box : texture_decode::Filter::Copy;
        if (isDds) {
            options.format = texture_upload11::DdsFormat(D3DDevice::m_bDxt, row.cAlpha);
        } else {
            if (row.cAlpha == 'A' || row.cAlpha == 'a')
                options.colorKey = 0xff000000u;
            else
                options.format = DXGI_FORMAT_B8G8R8X8_UNORM;
        }
        const HRESULT result = texture_upload11::Load(Device(), bytes.get(), size, options, view.GetAddressOf());
        if (FAILED(RecordUploadResult11(result, drawResult_))) return nullptr;
    }
    row.dwLastUsedTime = timeGetTime();
    row.dwShowTime = showTime;
    return view.Get();
}

void FrameRenderer11::ReleaseMeshTexture(int index, bool effect)
{
    (effect ? effectTextures_[index] : modelTextures_[index]).Reset();
}

void FrameRenderer11::DrawEffectQuad(const RDLVERTEX (&vertices)[4], int texture, const WydMATRIX& world,
    const EffectStyle& effect, const RenderDevice& reference)
{
    const RDLVERTEX strip[] = {vertices[1], vertices[2], vertices[0], vertices[3]};
    DrawEffectStream(strip, 4, nullptr, 0, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP,
        texture, world, effect, reference);
}

void FrameRenderer11::DrawEffectStream(const RDLVERTEX* vertices, UINT vertexCount, const std::uint16_t* indices,
    UINT indexCount, D3D11_PRIMITIVE_TOPOLOGY topology, int textureIndex, const WydMATRIX& world,
    const EffectStyle& effect, const RenderDevice& reference)
{
    if (!active_ || FAILED(drawResult_) || !reference.m_pTextureManager ||
        !vertices || vertexCount < 3 || vertexCount > UINT16_MAX + 1u) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    auto* texture = MeshTexture(textureIndex, true, effect.retention, *reference.m_pTextureManager);
    if (!texture) return;

    using namespace DirectX;
    using namespace textured_draw11;
    const auto worldView = Matrix(world) * Matrix(reference.m_matView);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * Matrix(reference.m_matProj));
    const auto style = EffectMaterial(effect, worldView, reference);
    const auto depth = effect.depth ? *effect.depth : WorldDepth(reference, false);
    const PassState pass{effect.blend, depth, Sampling::LinearWrap};
    effectVertices_.resize(vertexCount);
    for (UINT i = 0; i < vertexCount; ++i) {
        const auto& src = vertices[i];
        effectVertices_[i] = {{src.position.x, src.position.y, src.position.z}, {src.tu, src.tv},
            {}, {}, {}, src.diffuse};
    }
    drawResult_ = pipeline_.DrawWorldStream(Context(), effectVertices_.data(), vertexCount, indices, indexCount,
        topology, texture, transform, viewport.Width, viewport.Height, pass, style);
}

void FrameRenderer11::DrawEffectMesh(TMMesh& mesh, const WydMATRIX& world, const EffectStyle& effect,
    const RenderDevice& reference, std::optional<std::uint32_t> tint, std::optional<int> firstTexture)
{
    if (!active_ || FAILED(drawResult_) || !reference.m_pTextureManager) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    const auto* geometry = mesh.NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    const auto worldView = Matrix(world) * Matrix(reference.m_matView);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * Matrix(reference.m_matProj));
    auto style = EffectMaterial(effect, worldView, reference);
    style.minAlpha = effect.minAlpha;
    style.baseColor = effect.baseColor;
    style.overlay = effect.overlay;
    style.overlayAlpha = effect.overlayAlpha;
    style.scrollOverlayFromBase = effect.overlayUsesBaseUv;
    if (!effect.overlayUsesBaseUv && effect.animatedOverlayOffset && mesh.m_dwFVF == msa_load::UvAnimatedFvf) {
        style.scrollOverlayFromBase = true;
        style.overlayScroll = *effect.animatedOverlayOffset;
    }
    if (effect.material) {
        worldMaterial_ = *effect.material;
        XMStoreFloat4x4(&style.objectToView, worldView);
        style.surface.lighting = SurfaceLighting(worldView, Matrix(reference.m_matView), worldMaterial_,
            reference.m_light, reference.m_dwRenderStateList[D3DRS_AMBIENT],
            mesh.m_dwFVF == msa_load::ColorFvf &&
            reference.m_dwRenderStateList[D3DRS_DIFFUSEMATERIALSOURCE] == D3DMCS_COLOR1,
            reference.pointLights);
    }
    if (tint && mesh.m_dwFVF == msa_load::ColorFvf) {
        const auto rgb = Rgb(*tint);
        style.replaceVertexColor = true;
        style.vertexColor = {rgb.x, rgb.y, rgb.z, (*tint >> 24) / 255.0f};
    }
    const auto& uv = mesh.EffectUvOffset();
    style.uvOffset = {uv.x, uv.y};
    auto depth = effect.depthWrite ? Depth::Write : Depth::Read;
    if (effect.depth)
        depth = *effect.depth;
    else if (reference.m_dwRenderStateList[D3DRS_ZENABLE] == D3DZB_FALSE)
        depth = Depth::Disabled;
    PassState pass{effect.blend, depth, Sampling::LinearWrap};
    const bool callerEffect = effect.useEffectTextures || mesh.m_bEffect == 1;
    pass.overlay = MeshTexture(effect.overlayTexture, !effect.overlayIsModel,
        effect.overlayIsModel ? 10000 : 5000, *reference.m_pTextureManager);
    const auto animation = mesh.m_dwFVF == msa_load::UvAnimatedFvf ? effect.uvAnimation : MeshUvAnimation::None;
    const bool anchorV = animation == MeshUvAnimation::Vertical || animation == MeshUvAnimation::Diagonal;
    const bool firstDraw = anchorV && mesh.m_bFirst == 1;
    if (anchorV)
        mesh.m_bFirst = 0;
    const auto period = animation == MeshUvAnimation::SlowU ? 8000u : 4000u;
    const float progress = animation == MeshUvAnimation::None ? 0.0f :
        static_cast<float>(g_pTimerManager->GetServerTime() % period) / static_cast<float>(period);
    for (UINT i = 0; i < mesh.m_dwAttCount && SUCCEEDED(drawResult_); ++i) {
        const auto& range = mesh.m_AttRange[i];
        if (!range.FaceCount) continue;
        const bool overrideFirst = i == 0 && firstTexture.has_value();
        const bool effectTextures = overrideFirst ? callerEffect : mesh.UsesEffect(i, callerEffect);
        const int index = overrideFirst ? *firstTexture : mesh.TextureRow(i, effect.textureOffset);
        auto* texture = MeshTexture(index, effectTextures, effect.retention, *reference.m_pTextureManager);
        if (animation != MeshUvAnimation::None) {
            style.uvOffset = {uv.x, uv.y};
            style.uvSources = effect.overlayUsesBaseUv ? WorldMeshStyle::OverlayFromAnimatedBase : 0u;
            if (anchorV && i == 0)
                style.uvSources |= WorldMeshStyle::OverlayVFromBase;
            if (animation == MeshUvAnimation::WaterfallOverlay) {
                style.uvSources |= WorldMeshStyle::OverlayUFromBase;
                style.overlayUvOffset.x = -progress;
            } else if (animation == MeshUvAnimation::FastU || animation == MeshUvAnimation::SlowU) {
                style.uvSources |= WorldMeshStyle::BaseUFromOverlay;
                style.uvOffset.x -= progress * (animation == MeshUvAnimation::FastU ? 3.0f : 2.0f);
            } else if (!firstDraw || i != 0) {
                if (i != 0)
                    style.uvSources |= WorldMeshStyle::BaseVFromOverlay;
                style.uvOffset.y -= progress;
                if (animation == MeshUvAnimation::Diagonal) {
                    style.uvSources |= WorldMeshStyle::BaseUFromOverlay;
                    style.uvOffset.x += progress;
                }
            }
        }
        if (texture || !effectTextures)
            DrawIfFrameReady11(drawResult_, [&] {
                return pipeline_.DrawWorldMesh(Context(), *geometry, range.FirstIndex(), 3 * range.FaceCount,
                    texture, transform, viewport.Width, viewport.Height, pass, style);
            });
    }
}

FrameRenderer11::EffectStyle FrameRenderer11::UnlitWorldEffect(textured_draw11::Blend blend, bool fog)
{
    using namespace textured_draw11;
    EffectStyle style;
    style.blend = blend;
    style.textureAlphaOnly = true;
    style.fog = fog;
    style.retention = 180000;
    style.depth = Depth::Read;
    style.anisotropy = EffectiveAnisotropy(g_ClientSettings.anisotropy, D3D11_REQ_MAXANISOTROPY, true);
    return style;
}

void FrameRenderer11::DrawAdditiveEffectMesh(TMMesh& mesh, const WydMATRIX& world, const RenderDevice& reference,
    std::optional<std::uint32_t> tint, std::optional<int> firstTexture, bool fog)
{
    DrawEffectMesh(mesh, world, UnlitWorldEffect(textured_draw11::Blend::Additive, fog), reference, tint, firstTexture);
}

void FrameRenderer11::DrawLitEffectMesh(TMMesh& mesh, const WydMATRIX& world, bool translucent,
    const RenderDevice& reference, std::optional<int> firstTexture)
{
    using namespace textured_draw11;
    const auto& state = reference.m_dwRenderStateList;
    EffectStyle style;
    style.blend = translucent ? Blend::Premultiplied : Blend::Opaque;
    const auto cull = translucent ? D3DCULL_CCW : state[D3DRS_CULLMODE];
    style.cull = legacy_draw_state11::CullMode(cull);
    style.textureAlphaOnly = true;
    style.fog = state[D3DRS_FOGENABLE] == TRUE;
    style.retention = 180000;
    style.material = &worldMaterial_;
    style.depthWrite = true;
    if (translucent || (state[D3DRS_ALPHATESTENABLE] == TRUE && state[D3DRS_ALPHAFUNC] == D3DCMP_GREATEREQUAL))
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);
    DrawEffectMesh(mesh, world, style, reference, std::nullopt, firstTexture);
}

FrameRenderer11::EffectStyle FrameRenderer11::InheritEffectStyle(const RenderDevice& reference, bool forceBlend) const
{
    using namespace textured_draw11;
    const auto& state = reference.m_dwRenderStateList;
    EffectStyle style;
    style.blend = legacy_draw_state11::SkinBlend(state, forceBlend);
    style.cull = legacy_draw_state11::CullMode(state[D3DRS_CULLMODE]);
    style.textureAlphaOnly = true;
    style.fog = state[D3DRS_FOGENABLE] == TRUE;
    style.retention = 180000;
    if (state[D3DRS_LIGHTING] == TRUE)
        style.material = &worldMaterial_;
    style.depthWrite = state[D3DRS_ZWRITEENABLE] == TRUE;
    if (state[D3DRS_ALPHATESTENABLE] == TRUE && state[D3DRS_ALPHAFUNC] == D3DCMP_GREATEREQUAL)
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);
    style.overlayAlpha = true;
    return style;
}

void FrameRenderer11::DrawWater(const std::vector<RDLVERTEX2>& vertices, const std::vector<std::uint16_t>& indices,
    const WydMATRIX& world, WaterSurface surface, bool translucent, const RenderDevice& reference)
{
    if (!active_ || FAILED(drawResult_) || indices.empty() || !reference.m_pTextureManager) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    const bool fog = surface == WaterSurface::Fog;
    const bool dungeon = surface == WaterSurface::Dungeon;
    const DWORD retention = fog ? 5000 : 10000;
    auto& textures = *reference.m_pTextureManager;
    auto* texture = MeshTexture(fog ? 406 : dungeon ? 8 : 2, fog, retention, textures);
    if (!texture) return;

    using namespace DirectX;
    using namespace textured_draw11;
    const auto worldView = Matrix(world) * Matrix(reference.m_matView);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * Matrix(reference.m_matProj));
    const float ambient = fog ? 0.9f : 0.5f;
    const float emissive = fog ? 0.9f : dungeon ? 0.0f : 0.1f;
    WydMaterial material{};
    material.Ambient = {ambient, ambient, ambient, 0};
    material.Emissive = {emissive, emissive, emissive, 0};
    worldMaterial_ = material;
    WorldMeshStyle style;
    style.surface.lighting = SurfaceLighting(worldView, material, reference, false);
    style.surface.cull = fog ? Cull::CounterClockwise : Cull::None;
    style.textureAlphaOnly = true;
    style.overlay = fog ? WorldMeshStyle::Overlay::Modulate : WorldMeshStyle::Overlay::Modulate2x;
    style.overlayAlpha = true;
    const auto& state = reference.m_dwRenderStateList;
    if (!dungeon && state[D3DRS_ALPHATESTENABLE] == TRUE && state[D3DRS_ALPHAFUNC] == D3DCMP_GREATEREQUAL)
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);

    PassState pass{Blend::Opaque, WorldDepth(reference, !dungeon), Sampling::LinearWrap};
    if (fog)
        pass.blend = Blend::InverseSourceColorSourceColor;
    else if (translucent)
        pass.blend = dungeon ? Blend::Alpha : Blend::SourceColorAdditive;
    if (!dungeon)
        pass.overlay = MeshTexture(fog ? 406 : 3, fog, retention, textures);
    DrawIfFrameReady11(drawResult_, [&] {
        effectVertices_.resize(vertices.size());
        for (size_t i = 0; i < vertices.size(); ++i) {
            const auto& src = vertices[i];
            effectVertices_[i] = {{src.position.x, src.position.y, src.position.z}, {src.tu1, src.tv1},
                {src.tu2, src.tv2}};
        }
        return pipeline_.DrawWorldStream(Context(), effectVertices_.data(), static_cast<UINT>(vertices.size()),
            indices.data(), static_cast<UINT>(indices.size()), D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST,
            texture, transform, viewport.Width, viewport.Height, pass, style);
    });
}

void FrameRenderer11::DrawSky(TMMesh& mesh, const WydMATRIX& world, int transitionTexture, std::uint32_t tint,
    const RenderDevice& reference, SkyDepth depth, std::optional<std::uint32_t> horizon)
{
    if (!active_ || FAILED(drawResult_) || !reference.m_pTextureManager) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    const auto* geometry = mesh.NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, Matrix(world) * Matrix(reference.m_matView) * Matrix(reference.m_matProj));
    // Keep the dome at the far plane while preserving its projected shape.
    if (depth == SkyDepth::Background) {
        transform._13 = transform._14;
        transform._23 = transform._24;
        transform._33 = transform._34;
        transform._43 = transform._44;
    }
    WorldMeshStyle style;
    style.surface.cull = Cull::CounterClockwise;
    style.textureAlphaOnly = true;
    style.baseColor = WorldMeshStyle::BaseColor::AddSigned;
    style.overlay = WorldMeshStyle::Overlay::BlendDiffuseAlpha;
    style.overlayAlpha = true;
    style.scrollOverlayFromBase = true;
    style.replaceVertexColor = true;
    const auto rgb = Rgb(tint);
    style.vertexColor = {rgb.x, rgb.y, rgb.z, (tint >> 24) / 255.0f};
    if (horizon) {
        // Join the dome to the fogged ground: from the camera height down the sky has
        // the horizon color, and it returns to its texture 3.5 units above. The fog
        // measures a height here. The offset keeps the value positive.
        constexpr float offset = 1000.0f, blendHeight = 3.5f;
        const float cameraHeight = XMVectorGetY(XMMatrixInverse(nullptr, Matrix(reference.m_matView)).r[3]);
        auto& fog = style.surface.fog;
        fog.color = Rgb(*horizon);
        fog.viewDepth = {-world._12, -world._22, -world._32, offset + cameraHeight - world._42};
        fog.start = offset - blendHeight;
        fog.end = offset;
    }
    const auto& state = reference.m_dwRenderStateList;
    if (state[D3DRS_ALPHATESTENABLE] == TRUE && state[D3DRS_ALPHAFUNC] == D3DCMP_GREATEREQUAL)
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);
    const auto blend = state[D3DRS_ALPHABLENDENABLE] != TRUE ? Blend::Opaque :
        state[D3DRS_SRCBLEND] == D3DBLEND_SRCALPHA ? Blend::Alpha : Blend::Premultiplied;
    PassState pass{blend, depth == SkyDepth::Dome ? Depth::Write : Depth::Read, Sampling::LinearWrap};
    auto& textures = *reference.m_pTextureManager;
    if (transitionTexture >= 0)
        pass.overlay = MeshTexture(transitionTexture, true, 5000, textures);
    for (UINT i = 0; i < mesh.m_dwAttCount && SUCCEEDED(drawResult_); ++i) {
        const auto& range = mesh.m_AttRange[i];
        if (!range.FaceCount) continue;
        auto* texture = MeshTexture(mesh.m_nTextureIndex[i], true, mesh.m_dwShowTime, textures);
        if (texture)
            drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, range.FirstIndex(), 3 * range.FaceCount,
                texture, transform, viewport.Width, viewport.Height, pass, style);
    }
}

void FrameRenderer11::DrawSunFlare(const RDTLVERTEX (&vertices)[4], int textureIndex, const RenderDevice& reference)
{
    if (!active_ || FAILED(drawResult_) || !reference.m_pTextureManager) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height || viewport.MinZ >= viewport.MaxZ) return;
    auto* texture = MeshTexture(textureIndex, true, 5000, *reference.m_pTextureManager);
    if (!texture) return;

    using namespace DirectX;
    using namespace textured_draw11;
    const auto width = static_cast<float>(viewport.Width);
    const auto height = static_cast<float>(viewport.Height);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, XMMatrixOrthographicOffCenterLH(0, width, height, 0, viewport.MinZ, viewport.MaxZ));
    Vertex strip[4];
    constexpr size_t order[] = {0, 1, 3, 2};
    for (size_t i = 0; i < std::size(strip); ++i) {
        const auto& src = vertices[order[i]];
        strip[i] = {{src.position.x - viewport.X, src.position.y - viewport.Y, src.position.z},
            {src.tu, src.tv}, {}, {}, {}, src.diffuse};
    }
    WorldMeshStyle style;
    style.textureAlphaOnly = true;
    const PassState pass{Blend::SourceColorAdditive, Depth::Read, Sampling::LinearWrap};
    drawResult_ = pipeline_.DrawWorldStream(Context(), strip, static_cast<UINT>(std::size(strip)), nullptr, 0,
        D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP, texture, transform, viewport.Width, viewport.Height, pass, style);
}

namespace {
bool BoxInView(DirectX::FXMVECTOR lower, DirectX::FXMVECTOR upper,
    DirectX::FXMMATRIX worldView, const RenderDevice& reference)
{
    using namespace DirectX;
    const auto center = XMVectorSetW((lower + upper) * 0.5f, 1);
    const auto extent = (upper - lower) * 0.5f;
    const auto clip = XMMatrixTranspose(worldView * Matrix(reference.m_matProj));
    // Reject a box only when its farthest point is outside a clip plane.
    const auto outside = [&](FXMVECTOR plane)
    {
        const auto maxDistance = XMVector4Dot(center, plane) + XMVector3Dot(extent, XMVectorAbs(plane));
        return XMVectorGetX(maxDistance) < 0.0f;
    };
    const auto w = clip.r[3];
    if (outside(w + clip.r[0]) || outside(w - clip.r[0]) ||
        outside(w + clip.r[1]) || outside(w - clip.r[1]) ||
        outside(clip.r[2]) || outside(w - clip.r[2]))
        return false;

    const auto& fog = reference.SceneFog();
    const auto cameraDepth = XMMatrixTranspose(worldView).r[2];
    return !reference.m_bFog || fog.end <= fog.start ||
        !outside(XMVectorSet(0, 0, 0, fog.end) - cameraDepth);
}

}

bool FrameRenderer11::IsSceneryInView(const TMSkinMesh& skin, const RenderDevice& reference)
{
    using namespace DirectX;
    if (!skin.m_pRoot || !(skin.m_partExtent > 0.0f))
        return false;

    // Enclose the rotated part box, including nonuniform instance scale.
    const auto& scale = skin.m_vScale;
    const float radius = skin.m_partExtent * std::sqrt(scale.x * scale.x + scale.y * scale.y + scale.z * scale.z);
    const auto extent = XMVectorSet(radius, radius, radius, 0);
    const auto& pos = skin.m_vPosition;
    const auto worldView = XMMatrixTranslation(pos.x, pos.y, pos.z) * Matrix(reference.m_matView);
    return BoxInView(XMVectorNegate(extent), extent, worldView, reference);
}

bool FrameRenderer11::IsStaticObjectInView(const TMMesh& mesh, float x, float y, float z, float yaw,
    const RenderDevice& reference)
{
    using namespace DirectX;
    const auto lower = XMVectorSet(mesh.m_fMinX, mesh.m_fMinY, mesh.m_fMinZ, 0);
    const auto upper = XMVectorSet(mesh.m_fMaxX, mesh.m_fMaxY, mesh.m_fMaxZ, 0);
    if (!XMVector3LessOrEqual(lower, upper))
        return true;

    return BoxInView(lower, upper, StaticObjectWorldView(mesh, x, y, z, yaw, reference), reference);
}

void FrameRenderer11::DrawStaticObject(TMMesh& mesh, float x, float y, float z, float yaw,
    const WydMaterial& material, bool fade, bool cutout, bool reverseCull, int reflection,
    const RenderDevice& reference, TextureManager& textures)
{
    if (!active_ || FAILED(drawResult_)) return;
    worldMaterial_ = material;
    const auto* geometry = mesh.NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    const auto worldView = StaticObjectWorldView(mesh, x, y, z, yaw, reference);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * Matrix(reference.m_matProj));
    WorldMeshStyle style;
    XMStoreFloat4x4(&style.objectToView, worldView);
    style.surface.lighting = SurfaceLighting(worldView, material, reference, mesh.m_dwFVF == msa_load::ColorFvf);
    if (reference.m_bFog)
        style.surface.fog = SurfaceFog(style.objectToView, reference);
    // Under water, the ground behind the scenery stays, so the scenery stays too.
    auto* scene = g_pCurrentScene;
    const auto* camera = g_pObjectManager ? g_pObjectManager->m_pCamera : nullptr;
    if (scene && scene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD &&
        terrain_region::HasOpenSky(RenderDevice::m_bDungeon) && !(camera && camera->m_bInWater))
        style.surface.fog.vanish = 0.3f;
    style.surface.anisotropy = reference.m_worldAnisotropy;
    const DWORD cull = reverseCull ? D3DCULL_CCW : reference.m_dwRenderStateList[D3DRS_CULLMODE];
    style.surface.cull = legacy_draw_state11::CullMode(cull);
    style.textureAlphaOnly = !fade;
    PassState pass;
    pass.blend = fade || cutout ? Blend::Alpha : Blend::Opaque;
    pass.overlay = MeshTexture(reflection, true, 5000, textures);
    style.reflection = pass.overlay != nullptr;
    for (UINT i = 0; i < mesh.m_dwAttCount && SUCCEEDED(drawResult_); ++i) {
        const auto& range = mesh.m_AttRange[i];
        if (!range.FaceCount) continue;
        const int textureIndex = mesh.m_nTextureIndex[i];
        const char alpha = mesh.TextureAlpha(textures, i);
        style.minAlpha = StaticObjectMinAlpha(alpha, cutout, fade, reference.m_iVGAID, reference.m_dwBitCount);
        auto* texture = MeshTexture(textureIndex, mesh.UsesEffect(i), (std::max)(mesh.m_dwShowTime, 10000u), textures);
        if (SUCCEEDED(drawResult_))
            drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, range.FirstIndex(), 3 * range.FaceCount,
                texture, transform, width_, height_, pass, style);
    }
    if (SUCCEEDED(drawResult_)) ++drawnObjects_;
}

void FrameRenderer11::DrawEquipment(const CMesh& attachment, TMMesh& mesh, int part, const WydMATRIX& world,
    char alpha, bool bright, const RenderDevice& reference, TextureManager& textures)
{
    if (!active_ || FAILED(drawResult_)) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    const auto* geometry = mesh.NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    using Overlay = WorldMeshStyle::Overlay;
    const bool alloy = (part >= 2889 && part <= 2901) || (part >= 2906 && part <= 2909);
    const bool arcane = part >= 2912 && part <= 2923;
    const bool special = alloy || arcane;
    const bool hasSecondUv = mesh.m_dwFVF == msa_load::UvAnimatedFvf;
    if (special && (!hasSecondUv || mesh.TextureRow(0) < 0)) return;

    const auto& skin = *attachment.m_pParentSkin;
    auto material = skin.m_materials;
    if (!bright) {
        worldMaterial_ = material;
        if (apprentice_mantle_tint_748::IsCitizenApprenticeMantle(skin.m_nBoneAniIndex, skin.m_Look.Skin0))
            apprentice_mantle_tint_748::ApplyGreen(worldMaterial_);
    }
    if (bright)
        material.Diffuse = material.Specular = material.Ambient = material.Emissive = {0.5f, 0.5f, 0.5f, 0.5f};
    const auto worldView = Matrix(world) * Matrix(reference.m_matView);
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * Matrix(reference.m_matProj));
    WorldMeshStyle style;
    XMStoreFloat4x4(&style.objectToView, worldView);
    style.surface.lighting = SurfaceLighting(worldView, material, reference, mesh.m_dwFVF == msa_load::ColorFvf);
    if (reference.m_bFog)
        style.surface.fog = SurfaceFog(style.objectToView, reference);
    style.surface.cull = special ? Cull::None : Cull::Clockwise;
    style.surface.anisotropy = reference.m_worldAnisotropy;

    const bool compatibility = reference.m_bIntel || reference.m_bG400;
    const int grade = (std::min)(attachment.m_sMultiType, static_cast<short>(12));
    const auto& state = reference.m_dwRenderStateList;
    auto overlay = SelectSkinOverlay(attachment);
    style.textureAlphaOnly = true;
    if (special)
    {
        alpha = mesh.TextureAlpha(textures);
        if (alloy)
        {
            const int base = part >= 2906 ? 260 : refinement_glow::TextureBase(attachment.m_sLegendType);
            overlay = {base + grade, -1, -1, alpha == 'C' ? Overlay::Modulate : Overlay::SmoothAdd};
            if (alpha != 'C') overlay.gain = grade > 9 ? 4.0f : grade > 6 ? 2.0f : 1.0f;
        }
        else
        {
            overlay = {440 + grade, -1, -1, alpha == 'C' && !compatibility ?
                Overlay::AddBaseByOverlayAlpha : Overlay::Modulate, 2.0f};
        }
    }
    else if (overlay.op == Overlay::Dye)
    {
        overlay.texture = overlay.palette + grade - 1;
        overlay.op = compatibility || reference.m_bTNT ? Overlay::Add : Overlay::DotProduct;
        overlay.gain = overlay.op == Overlay::DotProduct && attachment.m_sLegendType != 120 ? 4.0f : 1.0f;
    }
    else if (state[D3DRS_ALPHAFUNC] != D3DCMP_ALWAYS)
        style.minAlpha = static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]);

    style.overlay = overlay.op;
    style.colorScale = overlay.gain;
    const DWORD scrollPeriod = special ? 10000 : 4000;
    if (special || (attachment.m_sMultiType > 0 && hasSecondUv))
        style.overlayScroll = static_cast<float>(g_pTimerManager->GetServerTime() % scrollPeriod) / scrollPeriod;
    style.scrollOverlayFromBase = !hasSecondUv || special || attachment.m_sMultiType > 0;
    PassState pass;
    pass.blend = legacy_draw_state11::SkinBlend(state);
    if (bright && skin.m_cDefaultAlpha == 1 && pass.blend != Blend::Opaque)
        pass.blend = Blend::SquareColors;
    pass.depth = state[D3DRS_ZENABLE] == D3DZB_FALSE ? Depth::Disabled :
        state[D3DRS_ZWRITEENABLE] == TRUE ? Depth::Write : Depth::Read;
    pass.overlay = MeshTexture(overlay.texture, true, 10000, textures);
    const UINT ranges = special ? 1 : mesh.m_dwAttCount;
    const DWORD showTime = special ? 10000u : (std::max)(mesh.m_dwShowTime, 10000u);
    for (UINT i = 0; i < ranges && SUCCEEDED(drawResult_); ++i)
    {
        const auto& range = mesh.m_AttRange[i];
        if (!range.FaceCount) continue;
        auto* texture = MeshTexture(mesh.m_nTextureIndex[i], mesh.UsesEffect(i), showTime, textures);
        if (SUCCEEDED(drawResult_))
            drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, range.FirstIndex(),
                3 * range.FaceCount, texture, transform, viewport.Width, viewport.Height, pass, style);
    }
    if (SUCCEEDED(drawResult_)) ++drawnSkinParts_;
}

void FrameRenderer11::SetInventoryCamera(const WydMATRIX& view, const WydMATRIX& projection)
{
    DirectX::XMStoreFloat4x4(&inventoryView_, Matrix(view));
    DirectX::XMStoreFloat4x4(&inventoryProjection_, Matrix(projection));
}

void FrameRenderer11::DrawInventory(TMMesh& mesh, const WydMATRIX& world, const WydMaterial& material,
    int grade, int textureOffset, short legend, std::uint32_t ankhTint, const RenderDevice& reference)
{
    if (!active_ || FAILED(drawResult_) || !reference.m_pTextureManager) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    const auto* geometry = mesh.NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    using Overlay = WorldMeshStyle::Overlay;
    auto& textures = *reference.m_pTextureManager;
    const bool ankh = ankhTint != 0;
    const bool hasSecondUv = mesh.m_dwFVF == msa_load::UvAnimatedFvf;
    const auto view = XMLoadFloat4x4(&inventoryView_);
    const auto worldView = Matrix(world) * view;
    XMFLOAT4X4 transform;
    XMStoreFloat4x4(&transform, worldView * XMLoadFloat4x4(&inventoryProjection_));

    WorldMeshStyle style;
    style.surface.cull = Cull::CounterClockwise;
    style.textureAlphaOnly = true;
    if (ankh) {
        const auto tint = Rgb(ankhTint);
        style.replaceVertexColor = true;
        style.vertexColor = {tint.x, tint.y, tint.z, 1.0f};
        style.minAlpha = reference.m_iVGAID == 1 ? 0 : reference.m_dwBitCount == 32 ? 0xdd : 0x0d;
    } else {
        WydLight lights[]{reference.m_light[0], reference.m_light[1]};
        native_inventory_lighting::Prepare(lights);
        lights[0].Direction = {1, -1, -1};
        lights[1].Direction = {0, 0, 1};
        style.surface.lighting = SurfaceLighting(worldView, view, material, lights, native_inventory_lighting::Ambient,
            mesh.m_dwFVF == msa_load::ColorFvf);
        style.minAlpha = static_cast<std::uint8_t>(native_inventory_lighting::AlphaReference(reference.m_dwBitCount));
        const int anisotropy = EffectiveAnisotropy(g_ClientSettings.anisotropy, D3D11_REQ_MAXANISOTROPY, true);
        style.surface.anisotropy = static_cast<UINT>((std::max)(anisotropy, 1));
    }
    PassState pass{ankh ? Blend::Additive : Blend::Premultiplied, Depth::Disabled, Sampling::LinearWrap};
    const char alpha = mesh.TextureAlpha(textures);
    const bool oldHardware = reference.m_bIntel || reference.m_bG400 || reference.m_bTNT;
    auto overlay = SelectInventoryOverlay(grade, legend);
    if (overlay.op == Overlay::Dye) {
        if (hasSecondUv) {
            pass.overlay = MeshTexture(overlay.texture, true, 5000, textures);
            pass.dyeSheen = MeshTexture(overlay.sheen, true, 5000, textures);
            pass.dyePalette = MeshTexture(overlay.palette, true, 5000, textures);
        }
        if (pass.overlay && pass.dyeSheen && pass.dyePalette) {
            style.dyeSheen = dye_pixel_shader::SheenStrength(grade);
            style.dyeLightWeight = dye_pixel_shader::LightWeight(legend);
        } else {
            overlay.texture = overlay.palette + grade - 1;
            overlay.op = oldHardware ? Overlay::Add : Overlay::DotProduct;
            overlay.gain = oldHardware ? 1.0f : 4.0f;
            style.overlayAlpha = true;
            pass.overlay = MeshTexture(overlay.texture, true, 5000, textures);
            pass.dyeSheen = pass.dyePalette = nullptr;
        }
    } else if (overlay.texture >= 0) {
        pass.overlay = MeshTexture(overlay.texture, true, 5000, textures);
        style.overlayAlpha = (legend >= 4 && legend <= 8) || overlay.op == Overlay::AddBaseByOverlayAlpha;
    }
    style.overlay = overlay.op;
    style.colorScale = pass.overlay ? overlay.gain : 1.0f;
    if (pass.overlay && hasSecondUv) {
        style.scrollOverlayFromBase = true;
        style.overlayScroll = static_cast<float>(g_pTimerManager->GetServerTime() % 4000) / 4000.0f;
    }

    const DWORD retention = (std::max)(mesh.m_dwShowTime, ankh ? 5000u : 10000u);
    for (UINT i = 0; i < mesh.m_dwAttCount && SUCCEEDED(drawResult_); ++i) {
        const auto& range = mesh.m_AttRange[i];
        if (!range.FaceCount) continue;
        const bool overrideFirst = ankh && i == 0;
        const int index = overrideFirst ? 204 + textureOffset : mesh.TextureRow(i, textureOffset);
        auto* texture = MeshTexture(index, overrideFirst || mesh.UsesEffect(i, ankh), retention, textures);
        if (SUCCEEDED(drawResult_))
            drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, range.FirstIndex(), 3 * range.FaceCount,
                texture, transform, viewport.Width, viewport.Height, pass, style);
    }
}

void FrameRenderer11::DrawSkin(const CMesh& mesh, int textureIndex, char alpha, bool bright, bool modulateTextureAlpha,
    const RenderDevice& reference, TextureManager& textures, const textured_draw11::SkinPassState* skinPass)
{
    if (!active_ || FAILED(drawResult_) || !mesh.m_numFaces) return;
    const auto* geometry = mesh.m_pMesh->NativeGeometry(*this);
    if (!geometry) return;

    using namespace DirectX;
    using namespace textured_draw11;
    auto& skin = *mesh.m_pParentSkin;
    const auto view = Matrix(reference.m_matView);
    SkinPalette palette{};
    for (UINT i = 0; i < mesh.m_numPalette; ++i)
        XMStoreFloat4x4(&palette[i], Matrix(mesh.m_pBoneMatrix[i]) * Matrix(*mesh.m_pBoneOffset[i]) * view);

    XMFLOAT4X4 projection;
    XMStoreFloat4x4(&projection, Matrix(reference.m_matProj));
    WorldMeshStyle style;
    XMStoreFloat4x4(&style.objectToView, XMMatrixInverse(nullptr, view));
    style.skinLighting = skin.m_nBoneAniIndex == 61 ? WorldMeshStyle::SkinLighting::FullDiffuse
        : WorldMeshStyle::SkinLighting::Directional;
    style.overlayScroll = (g_pTimerManager->GetServerTime() % 10000) / 10000.0f;
    const auto drawState = skinPass ? *skinPass : reference.InheritSkinPass();
    style.textureAlphaOnly = !modulateTextureAlpha;
    style.minAlpha = drawState.MinAlpha(alpha);
    if (reference.m_bFog)
    {
        // As in 7.48, characters and the ground below them have the same fog range.
        const auto& fog = reference.SceneFog();
        style.surface.fog.color = Rgb(fog.color);
        style.surface.fog.start = fog.start;
        style.surface.fog.end = fog.end * (skin.m_nBoneAniIndex == 61 ? 1.4f : 1.0f);
    }
    style.surface.anisotropy = reference.m_worldAnisotropy;

    WydMaterial material = skin.m_materials;
    if (apprentice_mantle_tint_748::IsCitizenApprenticeMantle(skin.m_nBoneAniIndex, skin.m_Look.Skin0))
        apprentice_mantle_tint_748::ApplyGreen(material);
    if (!bright)
        worldMaterial_ = material;
    const bool dyed = mesh.m_sLegendType >= 116 && mesh.m_sLegendType <= 125 && mesh.m_sMultiType > 0;
    if (dyed)
    {
        material.Emissive.r = (std::max)(material.Emissive.r, 0.55f);
        material.Emissive.g = (std::max)(material.Emissive.g, 0.55f);
        material.Emissive.b = (std::max)(material.Emissive.b, 0.55f);
        material.Emissive.a = 0.89f;
        material.Diffuse.r = (std::min)(material.Diffuse.r, 0.1f);
        material.Diffuse.g = (std::min)(material.Diffuse.g, 0.1f);
        material.Diffuse.b = (std::min)(material.Diffuse.b, 0.1f);
        material.Diffuse.a = 0.89f;
    }
    else if (skin.m_cEnableMultiTex == 1)
        refined_material::Attenuate(material, mesh.m_sMultiType, mesh.m_sLegendType);
    style.surface.lighting.ambientAndEmissive = {
        0.25f * material.Ambient.r + material.Emissive.r,
        0.25f * material.Ambient.g + material.Emissive.g,
        0.25f * material.Ambient.b + material.Emissive.b,
        material.Ambient.a + material.Emissive.a};
    style.surface.lighting.materialDiffuse = {
        material.Diffuse.r, material.Diffuse.g, material.Diffuse.b, material.Diffuse.a};
    const auto overlay = SelectSkinOverlay(mesh);
    style.overlay = overlay.op;
    style.colorScale = overlay.gain;

    auto* texture = MeshTexture(textureIndex, false, 10000, textures);
    PassState pass;
    pass.skin = &palette;
    pass.blend = drawState.blend;
    pass.depth = drawState.depth;
    pass.overlay = MeshTexture(overlay.texture, true, 10000, textures);
    if (overlay.op == WorldMeshStyle::Overlay::Dye)
    {
        pass.dyeSheen = MeshTexture(overlay.sheen, true, 10000, textures);
        pass.dyePalette = MeshTexture(overlay.palette, true, 10000, textures);
        if (pass.overlay && pass.dyeSheen && pass.dyePalette)
        {
            style.dyeSheen = dye_pixel_shader::SheenStrength(mesh.m_sMultiType);
            style.dyeLightWeight = dye_pixel_shader::LightWeight(mesh.m_sLegendType);
            style.minAlpha = 0;
        }
        else
        {
            style.overlay = WorldMeshStyle::Overlay::Modulate;
            pass.dyeSheen = pass.dyePalette = nullptr;
        }
    }
    if (pass.overlay && (alpha != 'C' || overlay.op == WorldMeshStyle::Overlay::Add))
        style.textureAlphaOnly = true;
    if (FAILED(drawResult_)) return;
    const auto& viewport = reference.m_viewport;
    if (!viewport.Width || !viewport.Height) return;
    drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, 0, mesh.m_numFaces * 3,
        texture, projection, viewport.Width, viewport.Height, pass, style);
    if (FAILED(drawResult_)) return;
    ++drawnSkinParts_;

    auto* scene = g_pCurrentScene;
    if (!scene || !g_pObjectManager || g_pObjectManager->m_bTvControl) return;
    if (scene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD && !scene->m_pMouseOverHuman)
        memset(scene->m_TargetAffect, 0, sizeof(scene->m_TargetAffect));
    const auto* target = scene->m_pMouseOverHuman;
    if (!target || target != skin.m_pOwner || target->m_cShadow == 1) return;

    const auto& pos = *mesh.m_pBoneOffset[0];
    const auto& camera = g_pObjectManager->m_pCamera->m_cameraPos;
    const auto anchor = XMVectorSet(pos._41, pos._42, pos._43, 0);
    const auto eye = XMVectorSet(camera.x, camera.y, camera.z, 0);
    const auto offset = XMMatrixTranslationFromVector(0.1f * XMVector3Normalize(anchor - eye));
    const float baseScale = skin.m_nBoneAniIndex == 41 && !skin.m_Look.Mesh0 ? 0.94f : 1.0f;
    const float size = baseScale + 0.00002f * XMVectorGetX(XMVector3Length(anchor));
    const auto scale = XMMatrixScaling(size, size, size);
    for (UINT i = 0; i < mesh.m_numPalette; ++i)
        XMStoreFloat4x4(&palette[i], Matrix(mesh.m_pBoneMatrix[i]) * scale * Matrix(*mesh.m_pBoneOffset[i]) * offset * view);
    for (auto* color : {&skin.m_materials.Diffuse, &skin.m_materials.Specular, &skin.m_materials.Emissive})
        color->r = color->g = color->b = 0.5f;
    if (scene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)
        memcpy(scene->m_TargetAffect, target->m_usAffect, sizeof(scene->m_TargetAffect));

    style.surface.cull = Cull::CounterClockwise;
    style.surface.fog = {};
    const auto color = Rgb(target->m_dwEdgeColor);
    style.solidColor = {color.x, color.y, color.z, 1};
    style.textureAlphaOnly = true;
    style.minAlpha = drawState.alphaReference;
    pass.overlay = pass.dyePalette = pass.dyeSheen = nullptr;
    pass.blend = Blend::Alpha;
    auto* outline = MeshTexture(mesh.m_nTextureIndex, false, 10000, textures);
    if (SUCCEEDED(drawResult_))
        drawResult_ = pipeline_.DrawWorldMesh(Context(), *geometry, 0, mesh.m_numFaces * 3,
            outline, projection, viewport.Width, viewport.Height, pass, style);
}

void FrameRenderer11::SetViewport(const WydViewport& viewport)
{
    if (!active_) return;
    const D3D11_VIEWPORT region{layout_.x + viewport.X * layout_.scale, layout_.y + viewport.Y * layout_.scale,
        viewport.Width * layout_.scale, viewport.Height * layout_.scale, viewport.MinZ, viewport.MaxZ};
    Context()->RSSetViewports(1, &region);
}

bool FrameRenderer11::BeginPreview(const WydViewport& viewport)
{
    if (!active_ || FAILED(drawResult_) || !viewport.Width || !viewport.Height) return false;
    SetViewport({0, 0, width_, height_, 0, 1});
    DrawScreen(nullptr, screen_quads::Rectangle(static_cast<float>(viewport.X), static_cast<float>(viewport.Y),
        static_cast<float>(viewport.Width), static_cast<float>(viewport.Height)), {0xff000000u, Blend::Opaque});
    device_.ClearDepth();
    SetViewport(viewport);
    return SUCCEEDED(drawResult_);
}

HRESULT FrameRenderer11::ReadFrame(UINT& width, UINT& height, std::vector<std::uint32_t>& pixels)
{
    if (!active_) return S_FALSE;
    if (FAILED(drawResult_)) return drawResult_;
    const HRESULT result = device_.ReadFrame(pixels);
    if (FAILED(result)) return HandleDeviceLoss(result);
    width = device_.Width();
    height = device_.Height();
    return S_OK;
}

void FrameRenderer11::ApplyFrameBrightness(int setting)
{
    if (active_ && SUCCEEDED(drawResult_))
        drawResult_ = pipeline_.ApplyFrameBrightness(Context(), device_.Width(), device_.Height(), setting);
}

HRESULT FrameRenderer11::Present()
{
    if (!active_)
        return S_FALSE;
    active_ = false;
    const HRESULT drawing = std::exchange(drawResult_, S_OK);
    const HRESULT result = FAILED(drawing) ? drawing : device_.Present();
    if (result != S_OK) return HandleDeviceLoss(result);
    if (recovery_.Pending())
        LOG_WRITELOG("Native DX11 recovery presented main window: %u x %u\n", device_.Width(), device_.Height());
    recovery_.Presented();
    if (!reportedFrame_) {
        LOG_WRITELOG("Native DX11 presented main window: %u x %u\n", device_.Width(), device_.Height());
        reportedFrame_ = true;
    }
    if (!reportedTerrain_ && drawnTiles_) {
        LOG_WRITELOG("Native DX11 presented terrain in main window: %u tiles\n", drawnTiles_);
        reportedTerrain_ = true;
    }
    if (!reportedObjects_ && drawnObjects_) {
        LOG_WRITELOG("Native DX11 presented static objects in main window: %u meshes\n", drawnObjects_);
        reportedObjects_ = true;
    }
    if (!reportedSkin_ && drawnSkinParts_) {
        LOG_WRITELOG("Native DX11 presented skinned parts in main window: %u parts\n", drawnSkinParts_);
        reportedSkin_ = true;
    }
    return result;
}

void FrameRenderer11::ReleaseDeviceResources()
{
    cachedResources_.Release();
    tiles_.clear();
    textures_ = {};
    uiTextures_ = {};
    minimap_ = {};
    modelTextures_ = {};
    effectTextures_ = {};
    pipeline_ = {};
    device_.Close();
}

HRESULT FrameRenderer11::HandleDeviceLoss(HRESULT result, bool reopening)
{
    if (SUCCEEDED(result)) return result;
    const HRESULT reason = Device() ? Device()->GetDeviceRemovedReason() : S_OK;
    const HRESULT next = recovery_.Failure(result, reason, timeGetTime(), reopening);
    if (next == S_FALSE || reopening) {
        LOG_WRITELOG("Native DX11 device lost: HRESULT 0x%08lX, reason 0x%08lX\n",
            static_cast<unsigned long>(result), static_cast<unsigned long>(reason));
        CancelFrame();
        ReleaseDeviceResources();
    }
    return next;
}
