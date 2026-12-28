#pragma once

#include <d3d11.h>
#include <DirectXMath.h>
#include <wrl/client.h>
#include <array>
#include <cstdint>
#include "../ScreenQuads.h"
#include "../SpriteQuad.h"

namespace textured_draw11 {
struct Vertex {
    DirectX::XMFLOAT3 position;
    DirectX::XMFLOAT2 uv;
    DirectX::XMFLOAT2 overlayUv{};
    DirectX::XMFLOAT4 weights{};
    std::array<std::uint8_t, 4> bones{};
    std::uint32_t color = 0xffffffffu;
    DirectX::XMFLOAT3 normal{};
};

using SkinPalette = std::array<DirectX::XMFLOAT4X4, 27>;
enum class Blend {
    Opaque, Alpha, Additive, Premultiplied, AdditiveOne, DestinationColor, SquareColors,
    SourceColorDestinationAlpha, SourceColorAdditive, InverseSourceColorSourceColor, SourceColorInverseSourceColor,
    SourceAlphaDestinationColor, BrightnessDim, BrightnessBoost, Count
};
enum class Depth { Write, Read, Disabled };
enum class Sampling { PointWrap, LinearClamp, LinearWrap };
enum class Cull { None, Clockwise, CounterClockwise };

struct SkinPassState {
    Blend blend;
    Depth depth;
    std::uint8_t alphaReference;
    bool alphaCutout;

    constexpr void SetDepthWrite(bool enabled)
    {
        if (depth != Depth::Disabled)
            depth = enabled ? Depth::Write : Depth::Read;
    }

    constexpr std::uint8_t MinAlpha(char textureAlpha) const
    {
        return alphaCutout && textureAlpha != 'C' ? alphaReference : 0;
    }
};

struct PassState {
    Blend blend = Blend::Opaque;
    Depth depth = Depth::Write;
    Sampling sampling = Sampling::PointWrap;
    ID3D11ShaderResourceView* overlay = nullptr;
    const SkinPalette* skin = nullptr;
    ID3D11ShaderResourceView* dyeSheen = nullptr;
    ID3D11ShaderResourceView* dyePalette = nullptr;
};

struct ScreenStyle {
    std::uint32_t color = 0xffffffffu;
    Blend blend = Blend::Alpha;
    Sampling sampling = Sampling::LinearClamp;
    std::uint8_t minAlpha = 0;
};

inline constexpr ScreenStyle FontMaskStyle(std::uint32_t color, float viewportScale)
{
    return {color, Blend::Alpha, viewportScale < 1.0f ? Sampling::LinearClamp : Sampling::PointWrap, 8};
}

inline constexpr UINT MaxTerrainTiles = 4096;

enum class TerrainOverlay { Disabled, Modulate, Modulate2x };

struct TerrainTile {
    std::array<Vertex, 4> vertices;
    ID3D11ShaderResourceView* front;
    ID3D11ShaderResourceView* back;
    TerrainOverlay overlay = TerrainOverlay::Modulate;
};

struct TerrainFog {
    DirectX::XMFLOAT3 color{};
    DirectX::XMFLOAT4 viewDepth{};
    float start = 0;
    float end = 0;
    // Part of the range, before the end, in which a surface gives way to the sky.
    float vanish = 0;
};

struct TerrainLighting {
    enum class DiffuseSource : UINT { Disabled, Vertex, Material };

    struct Directional {
        DirectX::XMFLOAT4 toward{};
        DirectX::XMFLOAT4 diffuse{};
    };
    struct Point {
        DirectX::XMFLOAT4 positionAndRange{};
        DirectX::XMFLOAT4 attenuation{};
        DirectX::XMFLOAT4 diffuse{};
        DirectX::XMFLOAT4 ambient{};
    };

    DirectX::XMFLOAT4X4 normalToView{};
    std::array<Directional, 2> directional{};
    DirectX::XMFLOAT4 ambientAndEmissive{};
    DirectX::XMFLOAT4 materialDiffuse{};
    DiffuseSource diffuseSource = DiffuseSource::Disabled;
    DirectX::XMFLOAT4X4 objectToView{};
    std::array<Point, 6> points{};
    UINT pointCount = 0;
};

struct TerrainStyle {
    TerrainFog fog;
    TerrainLighting lighting;
    UINT anisotropy = 1;
    bool frontMipmapped = true;
    Blend blend = Blend::Opaque;
    Cull cull = Cull::None;
};

// Upload only immutable indexed geometry. The caller retains the CPU asset.
class Geometry {
public:
    HRESULT Create(ID3D11Device* device, const Vertex* vertices, UINT vertexCount,
        const std::uint16_t* indices, UINT indexCount);

private:
    friend class Pipeline;
    Microsoft::WRL::ComPtr<ID3D11Buffer> vertices_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> indices_;
    UINT indexCount_ = 0;
};

struct WorldMeshStyle {
    enum class SkinLighting : UINT { Disabled, Directional, FullDiffuse };
    enum class BaseColor : UINT { Modulate, AddSigned, SmoothAdd, Texture, Modulate2x, DotProduct };
    enum class Overlay : UINT { Modulate, SmoothAdd, Add, AddBaseByOverlayAlpha, Dye, DotProduct,
        Modulate2x, BlendDiffuseAlpha, AddSigned2x, AddSigned, Modulate4x };
    enum UvSource : UINT {
        OverlayFromBase = 1, BaseUFromOverlay = 2, BaseVFromOverlay = 4,
        OverlayUFromBase = 8, OverlayVFromBase = 16, OverlayFromAnimatedBase = 32
    };
    TerrainStyle surface;
    bool textureAlphaOnly = false;
    bool reflection = false;
    std::uint8_t minAlpha = 0;
    DirectX::XMFLOAT4X4 objectToView{};
    SkinLighting skinLighting = SkinLighting::Disabled;
    Overlay overlay = Overlay::Modulate;
    float overlayScroll = 0;
    bool scrollOverlayFromBase = false;
    float colorScale = 1;
    float dyeSheen = 0;
    float dyeLightWeight = 0;
    DirectX::XMFLOAT4 solidColor{};
    bool replaceVertexColor = false;
    DirectX::XMFLOAT4 vertexColor{};
    DirectX::XMFLOAT2 uvOffset{};
    BaseColor baseColor = BaseColor::Modulate;
    bool overlayAlpha = false;
    UINT uvSources = 0;
    DirectX::XMFLOAT2 overlayUvOffset{};
};

inline constexpr std::uint8_t StaticObjectMinAlpha(char materialAlpha, bool objectCutout, bool fade,
    int vgaId, unsigned bitCount)
{
    if (objectCutout) return bitCount == 32 ? 0xaa : 0xff;
    // The fixed-function comparison reads the low byte of the adapter's reference.
    if (fade) return vgaId == 1 ? 0 : (bitCount == 32 ? 0xdd : 0x0d);
    return materialAlpha != 'N' ? 0xaa : 0;
}

class Pipeline {
public:
    HRESULT Create(ID3D11Device* device);
    void Draw(ID3D11DeviceContext* context, const Geometry& geometry,
        ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
        float targetWidth, float targetHeight, bool transparent);
    void Draw(ID3D11DeviceContext* context, const Geometry& geometry,
        ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
        float targetWidth, float targetHeight, const PassState& state);
    HRESULT DrawWorldMesh(ID3D11DeviceContext* context, const Geometry& geometry, UINT firstIndex, UINT indexCount,
        ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
        UINT width, UINT height, const PassState& state, const WorldMeshStyle& style);
    HRESULT DrawWorldStream(ID3D11DeviceContext* context, const Vertex* vertices, UINT vertexCount,
        const std::uint16_t* indices, UINT indexCount, D3D11_PRIMITIVE_TOPOLOGY topology,
        ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
        UINT width, UINT height, const PassState& state, const WorldMeshStyle& style);
    // Keep the original strip order. Merge only adjacent tiles with the same textures.
    HRESULT DrawTerrain(ID3D11DeviceContext* context, const TerrainTile* tiles, UINT count,
        const DirectX::XMFLOAT4X4& transform, UINT width, UINT height, const TerrainStyle& style = {});
    HRESULT DrawSprite(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
        const sprite_quad::Quad& quad, UINT targetWidth, UINT targetHeight);
    // A null texture selects vertex color only. Draw quads in submission order.
    HRESULT DrawScreenQuads(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
        const screen_quads::Quad* quads, UINT count, UINT width, UINT height, const ScreenStyle& style);
    HRESULT ApplyFrameBrightness(ID3D11DeviceContext* context, UINT width, UINT height, int setting);

private:
    HRESULT CreateTerrainBuffers(ID3D11DeviceContext* context);
    HRESULT PrepareTerrainSamplers(ID3D11DeviceContext* context, const TerrainStyle& style,
        ID3D11SamplerState* (&samplers)[2]);
    HRESULT SubmitScreen(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
        const Vertex* vertices, UINT count, D3D11_PRIMITIVE_TOPOLOGY topology, UINT width, UINT height,
        const DirectX::XMFLOAT2& clipPixelOffset, const ScreenStyle& style);
    void BindPass(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
        const DirectX::XMFLOAT4X4& transform, const DirectX::XMFLOAT2& clipPixelOffset,
        const PassState& state, ID3D11PixelShader* pixelShader, std::uint8_t minAlpha = 0,
        const TerrainStyle& terrain = {}, const WorldMeshStyle* mesh = nullptr);
    void DrawIndexed(ID3D11DeviceContext* context, const Geometry& geometry, UINT firstIndex, UINT indexCount);

    Microsoft::WRL::ComPtr<ID3D11VertexShader> vertexShader_;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> pixelShader_;
    Microsoft::WRL::ComPtr<ID3D11PixelShader> screenPixelShader_;
    std::array<Microsoft::WRL::ComPtr<ID3D11PixelShader>, 3> terrainPixelShaders_;
    Microsoft::WRL::ComPtr<ID3D11InputLayout> layout_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> constants_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> skin_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> screenVertices_;
    // Draws append to a ring. Only a full ring discards its contents.
    struct StreamBuffer {
        Microsoft::WRL::ComPtr<ID3D11Buffer> buffer;
        UINT capacity = 0;
        UINT used = 0;
    };
    static HRESULT UploadStream(ID3D11DeviceContext* context, StreamBuffer& stream, UINT binding,
        UINT minimumBytes, const void* data, UINT size, UINT& offset);
    StreamBuffer worldVertices_;
    StreamBuffer worldIndices_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> terrainVertices_;
    Microsoft::WRL::ComPtr<ID3D11Buffer> terrainIndices_;
    using SamplerPair = std::array<Microsoft::WRL::ComPtr<ID3D11SamplerState>, 2>;
    std::array<std::array<SamplerPair, 2>, D3D11_REQ_MAXANISOTROPY> terrainSamplers_;
    std::array<Microsoft::WRL::ComPtr<ID3D11SamplerState>, 3> samplers_;
    std::array<Microsoft::WRL::ComPtr<ID3D11RasterizerState>, 3> rasterizers_;
    std::array<Microsoft::WRL::ComPtr<ID3D11DepthStencilState>, 3> depths_;
    std::array<Microsoft::WRL::ComPtr<ID3D11BlendState>, static_cast<size_t>(Blend::Count)> blends_;
};
}
