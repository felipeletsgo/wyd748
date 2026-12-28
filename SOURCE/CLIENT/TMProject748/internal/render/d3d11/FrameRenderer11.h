#pragma once

// The legacy color macros also name fields in the DXGI SDK.
#pragma push_macro("Green")
#pragma push_macro("Blue")
#undef Green
#undef Blue
#include "../../platform/windows/WindowDevice11.h"
#pragma pop_macro("Blue")
#pragma pop_macro("Green")

#include "DeviceResources11.h"
#include "DeviceRecovery11.h"
#include "TerrainTexture11.h"
#include "TextureUpload11.h"
#include "TexturedDraw11.h"
#include "ViewportLayout11.h"
#include "../resources/TextureManager.h"
#include <optional>

class RenderDevice;
class TMMesh;
class TMSkinMesh;
class CMesh;
struct WydMATRIX;
struct RDLNVERTEX2;
struct RDLVERTEX;
struct RDLVERTEX2;
struct RDTLVERTEX;

// Own the native frame and its GPU resources on the client render thread.
class FrameRenderer11 {
public:
    enum class MeshUvAnimation { None, WaterfallOverlay, Vertical, FastU, SlowU, Diagonal };
    struct EffectStyle {
        textured_draw11::Blend blend = textured_draw11::Blend::Alpha;
        textured_draw11::Cull cull = textured_draw11::Cull::None;
        bool textureAlphaOnly = false;
        bool fog = false;
        DWORD retention = 5000;
        const WydMaterial* material = nullptr;
        bool depthWrite = false;
        std::uint8_t minAlpha = 0;
        int overlayTexture = -1;
        textured_draw11::WorldMeshStyle::Overlay overlay = textured_draw11::WorldMeshStyle::Overlay::Modulate;
        textured_draw11::WorldMeshStyle::BaseColor baseColor = textured_draw11::WorldMeshStyle::BaseColor::Modulate;
        bool overlayUsesBaseUv = false;
        bool overlayAlpha = false;
        std::optional<float> animatedOverlayOffset{};
        int textureOffset = 0;
        MeshUvAnimation uvAnimation = MeshUvAnimation::None;
        bool overlayIsModel = false;
        bool useEffectTextures = false;
        std::optional<textured_draw11::Depth> depth{};
        std::optional<UINT> anisotropy{};
    };
    enum class WaterSurface { Open, Dungeon, Fog };
    FrameRenderer11(RenderDevice& owner, UINT width, UINT height, D3D_DRIVER_TYPE driver = D3D_DRIVER_TYPE_HARDWARE)
        : owner_(owner), width_(width), height_(height), driver_(driver) {}
    HRESULT Open(HWND window);
    HRESULT BeginFrame(HWND window, std::uint32_t clearColor);
    HRESULT Present();
    void ApplyFrameBrightness(int setting);
    HRESULT ReadFrame(UINT& width, UINT& height, std::vector<std::uint32_t>& pixels);
    ID3D11Device* Device() const { return device_.Device(); }
    ID3D11DeviceContext* Context() const { return device_.Context(); }
    DeviceResources11& CachedResources() { return cachedResources_; }
    void DrawScreen(ID3D11ShaderResourceView* texture, const screen_quads::Quad& quad,
        const textured_draw11::ScreenStyle& style);
    void DrawScreen(ID3D11ShaderResourceView* texture, const screen_quads::Quad* quads, UINT count,
        const textured_draw11::ScreenStyle& style);
    void DrawFontMask(ID3D11ShaderResourceView* texture, const screen_quads::Quad& quad, std::uint32_t color);
    void DrawScreenEffect(int texture, const screen_quads::Quad& quad,
        const textured_draw11::ScreenStyle& style, TextureManager& textures);
    void DrawSprite(const ScreenTexture11& texture, const sprite_quad::Source& source,
        const sprite_quad::Placement& placement);
    ScreenTexture11* UITexture(int index, const TextureManager& textures);
    ScreenTexture11* GuildMark(CachedDeviceResource11<ScreenTexture11>& cache,
        const std::array<char, 632>& bitmap, UINT width, UINT height);
    void ReleaseUITexture(int index);
    void ReleaseEnvTexture(int index);
    void SetMinimapTiles(const std::array<int, 9>& tiles);
    void BeginGround() { tiles_.clear(); }
    void AddTile(const RDLNVERTEX2 (&vertices)[4], int front, int back,
        textured_draw11::TerrainOverlay overlay, TextureManager& textures);
    void DrawGround(const WydMATRIX& worldView, const WydMaterial& material, const RenderDevice& reference);
    static bool IsSceneryInView(const TMSkinMesh& skin, const RenderDevice& reference);
    static bool IsStaticObjectInView(const TMMesh& mesh, float x, float y, float z, float yaw,
        const RenderDevice& reference);
    void DrawStaticObject(TMMesh& mesh, float x, float y, float z, float yaw, const WydMaterial& material,
        bool fade, bool cutout, bool reverseCull, int reflection, const RenderDevice& reference,
        TextureManager& textures);
    void ReleaseMeshTexture(int index, bool effect);
    void DrawSkin(const CMesh& mesh, int textureIndex, char alpha, bool bright, bool modulateTextureAlpha,
        const RenderDevice& reference, TextureManager& textures,
        const textured_draw11::SkinPassState* skinPass = nullptr);
    void DrawEquipment(const CMesh& attachment, TMMesh& mesh, int part, const WydMATRIX& world,
        char alpha, bool bright, const RenderDevice& reference, TextureManager& textures);
    void SetInventoryCamera(const WydMATRIX& view, const WydMATRIX& projection);
    void DrawInventory(TMMesh& mesh, const WydMATRIX& world, const WydMaterial& material, int grade,
        int textureOffset, short legend, std::uint32_t ankhTint, const RenderDevice& reference);
    void DrawEffectQuad(const RDLVERTEX (&vertices)[4], int texture, const WydMATRIX& world,
        const EffectStyle& effect, const RenderDevice& reference);
    void DrawEffectStream(const RDLVERTEX* vertices, UINT vertexCount, const std::uint16_t* indices,
        UINT indexCount, D3D11_PRIMITIVE_TOPOLOGY topology, int texture, const WydMATRIX& world,
        const EffectStyle& effect, const RenderDevice& reference);
    void DrawEffectMesh(TMMesh& mesh, const WydMATRIX& world, const EffectStyle& effect,
        const RenderDevice& reference, std::optional<std::uint32_t> tint = {}, std::optional<int> firstTexture = {});
    static EffectStyle UnlitWorldEffect(textured_draw11::Blend blend, bool fog);
    void DrawAdditiveEffectMesh(TMMesh& mesh, const WydMATRIX& world, const RenderDevice& reference,
        std::optional<std::uint32_t> tint, std::optional<int> firstTexture, bool fog = false);
    void DrawLitEffectMesh(TMMesh& mesh, const WydMATRIX& world, bool translucent,
        const RenderDevice& reference, std::optional<int> firstTexture = {});
    EffectStyle InheritEffectStyle(const RenderDevice& reference, bool forceBlend = false) const;
    void SetWorldMaterial(const WydMaterial& material) { worldMaterial_ = material; }
    const WydMaterial& WorldMaterial() const { return worldMaterial_; }
    void DrawWater(const std::vector<RDLVERTEX2>& vertices, const std::vector<std::uint16_t>& indices,
        const WydMATRIX& world, WaterSurface surface, bool translucent, const RenderDevice& reference);
    // Background keeps the sky behind all scenery. Dome keeps the native depth, so the
    // sky hides the ground beyond its radius.
    enum class SkyDepth { Background, Dome };
    void DrawSky(TMMesh& mesh, const WydMATRIX& world, int transitionTexture, std::uint32_t tint,
        const RenderDevice& reference, SkyDepth depth = SkyDepth::Background,
        std::optional<std::uint32_t> horizon = {});
    void DrawSunFlare(const RDTLVERTEX (&vertices)[4], int texture, const RenderDevice& reference);
    void SetViewport(const WydViewport& viewport);
    bool BeginPreview(const WydViewport& viewport);
    bool Active() const { return active_; }
    void CancelFrame() { active_ = false; device_.CancelFrame(); }

private:
    friend struct FrameRenderer11TestAccess;
    void ReleaseDeviceResources();
    HRESULT HandleDeviceLoss(HRESULT result, bool reopening = false);
    ID3D11ShaderResourceView* EnvTexture(int index, TextureManager& textures);
    ID3D11ShaderResourceView* MeshTexture(int index, bool effect, DWORD showTime, TextureManager& textures);

    RenderDevice& owner_;
    WindowDevice11 device_;
    textured_draw11::Pipeline pipeline_;
    DeviceResources11 cachedResources_;
    const UINT width_;
    const UINT height_;
    const D3D_DRIVER_TYPE driver_;
    ViewportLayout11 layout_{};
    DirectX::XMFLOAT4X4 inventoryView_{};
    DirectX::XMFLOAT4X4 inventoryProjection_{};
    // Some world meshes inherit the material set by the preceding draw.
    WydMaterial worldMaterial_{};
    std::vector<textured_draw11::TerrainTile> tiles_;
    std::vector<textured_draw11::Vertex> effectVertices_;
    std::array<TerrainTexture11, MAX_ENV_TEXTURE> textures_;
    std::array<ScreenTexture11, MAX_UI_TEXTURE> uiTextures_;
    std::array<Microsoft::WRL::ComPtr<ID3D11ShaderResourceView>, MAX_MODEL_TEXTURE> modelTextures_;
    std::array<Microsoft::WRL::ComPtr<ID3D11ShaderResourceView>, MAX_EFFECT_TEXTURE> effectTextures_;
    std::optional<std::array<int, 9>> minimapTiles_;
    texture_upload11::MinimapAtlas minimap_;
    UINT mipLevels_ = 0;
    DWORD frameTime_ = 0;
    UINT drawnTiles_ = 0;
    UINT drawnObjects_ = 0;
    UINT drawnSkinParts_ = 0;
    HRESULT drawResult_ = S_OK;
    bool active_ = false;
    DeviceRecovery11 recovery_;
    bool reportedFrame_ = false;
    bool reportedTerrain_ = false;
    bool reportedObjects_ = false;
    bool reportedSkin_ = false;
};
