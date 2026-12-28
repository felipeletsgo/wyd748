#include "TexturedDraw11.h"
#include "../FrameBrightness.h"

#include <d3dcompiler.h>
#include <algorithm>
#include <cstddef>
#include <cstring>
#include <utility>

using Microsoft::WRL::ComPtr;

namespace textured_draw11 {
namespace {
constexpr char Shader[] = R"(
struct DirectionalLight {
    float4 toward;
    float4 diffuse;
};
struct PointLight {
    float4 positionAndRange;
    float4 attenuation;
    float4 diffuse;
    float4 ambient;
};
cbuffer Transform : register(b0)
{
    row_major float4x4 objectToClip;
    float2 clipPixelOffset;
    uint textureCount;
    uint useSkin;
    float minAlpha;
    float3 fogColor;
    float4 fogViewDepth;
    float2 fogRange;
    float fogVanish;
    float fogUnused;
    row_major float4x4 normalToView;
    DirectionalLight directional[2];
    float4 ambientAndEmissive;
    float4 materialDiffuse;
    uint lightingSource;
    row_major float4x4 objectToView;
    uint textureAlphaOnly;
    uint reflection;
    uint skinLighting;
    uint overlayMode;
    float overlayScroll;
    float colorScale;
    float dyeSheen;
    float dyeLightWeight;
    float4 solidColor;
    uint uvSources;
    uint replaceVertexColor;
    float2 uvOffset;
    float4 vertexColor;
    uint baseColor;
    uint overlayAlpha;
    float2 overlayUvOffset;
    uint pointCount;
    PointLight points[6];
};
cbuffer Skin : register(b1)
{
    row_major float4x4 bones[27];
};
Texture2D colorTexture : register(t0);
Texture2D overlayTexture : register(t1);
Texture2D sheenTexture : register(t2);
Texture2D paletteTexture : register(t3);
SamplerState colorSampler : register(s0);
SamplerState overlaySampler : register(s1);
struct VertexOutput {
    float4 position : SV_Position;
    float2 uv : TEXCOORD0;
    float2 overlayUv : TEXCOORD1;
    float4 color : COLOR0;
    float cameraDepth : TEXCOORD2;
};

VertexOutput TransformVertex(float3 position : POSITION, float2 uv : TEXCOORD0,
    float2 overlayUv : TEXCOORD1, float4 weights : BLENDWEIGHT, uint4 indices : BLENDINDICES,
    float4 color : COLOR0, float3 normal : NORMAL)
{
    float4 local = float4(position, 1.0);
    float3 skinnedNormal = 0;
    if (useSkin) {
        float3 skinned = 0;
        [unroll] for (int i = 0; i < 4; ++i) {
            skinned += mul(local, bones[indices[i]]).xyz * weights[i];
            skinnedNormal += mul(float4(normal, 0), bones[indices[i]]).xyz * weights[i];
        }
        local = float4(skinned, 1.0);
    }
    VertexOutput output;
    output.position = mul(local, objectToClip);
    output.position.xy += clipPixelOffset * output.position.w;
    output.uv = float2((uvSources & 2) ? overlayUv.x : uv.x,
                       (uvSources & 4) ? overlayUv.y : uv.y) + uvOffset;
    output.overlayUv = float2((uvSources & 8) ? uv.x : overlayUv.x,
                              (uvSources & 16) ? uv.y : overlayUv.y) + overlayUvOffset;
    if (uvSources & 1)
        output.overlayUv = uv + overlayScroll;
    if (uvSources & 32)
        output.overlayUv = output.uv;
    output.color = replaceVertexColor != 0 ? vertexColor : color.bgra;
    output.cameraDepth = dot(local, fogViewDepth);
    if (skinLighting != 0) {
        // The legacy palette ends in view space. Its normalized normal drives
        // the moving overlay, and the inverse view supplies world lighting.
        float3 viewNormal = dot(skinnedNormal, skinnedNormal) > 0 ? normalize(skinnedNormal) : 0;
        float3 worldNormal = mul(float4(viewNormal, 0), objectToView).xyz;
        float light = dot(worldNormal, worldNormal) > 0
            ? saturate(dot(normalize(worldNormal), float3(-0.57735027, 0.57735027, 0.57735027))) : 0;
        if (skinLighting == 2) light = 1;
        output.color = saturate(ambientAndEmissive + light * materialDiffuse);
        output.overlayUv = viewNormal.xy + overlayScroll;
        if (fogRange.y > fogRange.x)
            output.cameraDepth = saturate((fogRange.y - local.z) / (fogRange.y - fogRange.x));
        return output;
    }
    float3 viewNormal = mul(float4(normal, 0), normalToView).xyz;
    float lengthSquared = dot(viewNormal, viewNormal);
    if (lengthSquared > 0)
        viewNormal *= rsqrt(lengthSquared);
    if (reflection != 0) {
        float3 eyeRay = normalize(mul(local, objectToView).xyz);
        output.overlayUv = reflect(eyeRay, viewNormal).xy;
    }
    if (lightingSource != 0) {
        float3 diffuse = 0;
        [unroll] for (int light = 0; light < 2; ++light)
            diffuse += directional[light].diffuse.rgb * saturate(dot(viewNormal, directional[light].toward.xyz));
        float4 surface = lightingSource == 1 ? output.color : materialDiffuse;
        float3 ambient = ambientAndEmissive.rgb;
        if (pointCount) {
            float3 position = mul(local, objectToView).xyz;
            [loop] for (uint index = 0; index < pointCount; ++index) {
                PointLight light = points[index];
                float3 toward = light.positionAndRange.xyz - position;
                float rangeToLight = length(toward);
                if (rangeToLight <= light.positionAndRange.w) {
                    float falloff = dot(light.attenuation.xyz, float3(1, rangeToLight, rangeToLight * rangeToLight));
                    float weight = rcp(max(falloff, 1e-6));
                    ambient += light.ambient.rgb * weight;
                    if (rangeToLight > 0)
                        diffuse += light.diffuse.rgb * weight * saturate(dot(viewNormal, toward) / rangeToLight);
                }
            }
        }
        output.color = saturate(float4(ambient + diffuse * surface.rgb, surface.a));
    }
    return output;
}

float3 ApplyFog(float3 color, float cameraDepth)
{
    if (fogRange.y > fogRange.x) {
        if (skinLighting != 0) return lerp(fogColor, color, cameraDepth);
        // Clamp after interpolation to preserve the measured fog boundaries.
        float fog = saturate((fogRange.y - abs(cameraDepth)) / (fogRange.y - fogRange.x));
        return lerp(fogColor, color, fog);
    }
    return color;
}

float4 ShadePixel(VertexOutput input) : SV_Target
{
    float4 base = textureCount == 0 ? 1.0 : colorTexture.Sample(colorSampler, input.uv);
    float4 color = float4(saturate(base.rgb * input.color.rgb * colorScale), base.a * input.color.a);
    if (baseColor == 1)
        color.rgb = saturate(base.rgb + input.color.rgb - 0.5);
    else if (baseColor == 2)
        color.rgb = base.rgb + input.color.rgb * (1.0 - base.rgb);
    else if (baseColor == 3)
        color.rgb = base.rgb;
    else if (baseColor == 4)
        color.rgb = saturate(2.0 * base.rgb * input.color.rgb);
    else if (baseColor == 5)
        color.rgb = saturate(dot(2.0 * base.rgb - 1.0, 2.0 * input.color.rgb - 1.0));
    if (textureAlphaOnly != 0)
        color.a = base.a;
    if (textureCount == 2) {
        float4 overlay = overlayTexture.Sample(overlaySampler, input.overlayUv);
        if (reflection != 0) {
            color.rgb += overlay.rgb * (1.0 - color.rgb);
            color.a = overlay.a;
        } else if (overlayMode == 1) {
            color.rgb += overlay.rgb * (1.0 - color.rgb);
        } else if (overlayMode == 2) {
            color.rgb = saturate(color.rgb + overlay.rgb);
        } else if (overlayMode == 3) {
            color.rgb = saturate(overlay.rgb * color.a + color.rgb);
        } else if (overlayMode == 4) {
            const float3 average = float3(1.0 / 3, 1.0 / 3, 1.0 / 3);
            float3 sheen = sheenTexture.Sample(overlaySampler, input.overlayUv).rgb;
            float silver = saturate(2.0 * (dot(saturate(sheen - overlay.rgb), average) - 0.13)) * dyeSheen;
            float3 palette = paletteTexture.Sample(overlaySampler, float2(0.5, 0.5)).rgb;
            palette = saturate(palette + 0.25 * (palette - dot(palette, average)));
            float density = saturate(4.0 * dot(base.rgb, average) * dot(input.color.rgb, dyeLightWeight.xxx));
            color = float4(saturate(density * palette + silver * float3(0.78, 0.80, 0.82)), base.a);
        } else if (overlayMode == 5) {
            float intensity = saturate(dot(2.0 * base.rgb - 1.0, 2.0 * input.color.rgb - 1.0));
            color.rgb = saturate(intensity * overlay.rgb * colorScale);
        } else if (overlayMode == 6) {
            color.rgb = saturate(color.rgb * overlay.rgb * 2.0);
        } else if (overlayMode == 7) {
            color.rgb = lerp(color.rgb, overlay.rgb, input.color.a);
        } else if (overlayMode == 8) {
            color.rgb = saturate((color.rgb + overlay.rgb - 0.5) * 2.0);
        } else if (overlayMode == 9) {
            color.rgb = saturate(color.rgb + overlay.rgb - 0.5);
        } else if (overlayMode == 10) {
            color.rgb = saturate(color.rgb * overlay.rgb * 4.0);
        } else {
            color.rgb *= overlay.rgb;
        }
        if (overlayAlpha != 0)
            color.a = overlay.a;
    }
    if (solidColor.a != 0) color.rgb = solidColor.rgb;
    clip(color.a - minAlpha);
    if (fogVanish > 0 && fogRange.y > fogRange.x) {
        // The fog has the horizon color. A tall object in full fog would stay as a
        // pale shape on the darker sky above, so dissolve it before that point.
        float left = (fogRange.y - abs(input.cameraDepth)) / ((fogRange.y - fogRange.x) * fogVanish);
        clip(left - frac(52.9829189 * frac(dot(input.position.xy, float2(0.06711056, 0.00583715)))));
    }
    color.rgb = ApplyFog(color.rgb, input.cameraDepth);
    return color;
}

float4 ShadeTerrain(VertexOutput input, float overlayScale)
{
    float4 color = colorTexture.Sample(colorSampler, input.uv);
    color.rgb *= input.color.rgb;
    if (overlayScale > 0) {
        float4 overlay = overlayTexture.Sample(overlaySampler, input.overlayUv);
        color.rgb = saturate(color.rgb * overlay.rgb * overlayScale);
        color.a = overlay.a;
    }
    color.rgb = ApplyFog(color.rgb, input.cameraDepth);
    return color;
}

float4 ShadeTerrainBase(VertexOutput input) : SV_Target { return ShadeTerrain(input, 0); }
float4 ShadeTerrainOverlay(VertexOutput input) : SV_Target { return ShadeTerrain(input, 1); }
float4 ShadeTerrainBright(VertexOutput input) : SV_Target { return ShadeTerrain(input, 2); }

float4 ShadeScreen(VertexOutput input) : SV_Target
{
    float4 color = input.color;
    if (textureCount != 0)
        color *= colorTexture.Sample(colorSampler, input.uv);
    clip(color.a - minAlpha);
    return color;
}
)";

struct alignas(16) Constants {
    DirectX::XMFLOAT4X4 transform;
    DirectX::XMFLOAT2 clipPixelOffset;
    UINT textureCount;
    UINT useSkin;
    float minAlpha;
    DirectX::XMFLOAT3 fogColor;
    DirectX::XMFLOAT4 fogViewDepth;
    DirectX::XMFLOAT2 fogRange;
    float fogVanish;
    float fogPadding{};
    DirectX::XMFLOAT4X4 normalToView;
    std::array<TerrainLighting::Directional, 2> directional;
    DirectX::XMFLOAT4 ambientAndEmissive;
    DirectX::XMFLOAT4 materialDiffuse;
    TerrainLighting::DiffuseSource lightingSource;
    UINT lightingPadding[3]{};
    DirectX::XMFLOAT4X4 objectToView;
    UINT textureAlphaOnly;
    UINT reflection;
    WorldMeshStyle::SkinLighting skinLighting;
    WorldMeshStyle::Overlay overlayMode;
    float overlayScroll, colorScale, dyeSheen, dyeLightWeight;
    DirectX::XMFLOAT4 solidColor;
    UINT uvSources;
    UINT replaceVertexColor;
    DirectX::XMFLOAT2 uvOffset;
    DirectX::XMFLOAT4 vertexColor;
    WorldMeshStyle::BaseColor baseColor;
    UINT overlayAlpha;
    DirectX::XMFLOAT2 overlayUvOffset;
    UINT pointCount;
    UINT pointPadding[3]{};
    std::array<TerrainLighting::Point, 6> points;
};
static_assert(offsetof(Constants, normalToView) == 128);
static_assert(offsetof(Constants, objectToView) == 304);
static_assert(offsetof(Constants, vertexColor) == 432);
static_assert(offsetof(Constants, baseColor) == 448);
static_assert(offsetof(Constants, points) == 480);
static_assert(sizeof(Constants) == 864);

constexpr UINT MaxScreenVertices = screen_quads::MaxDamageGlyphs *
    static_cast<UINT>(screen_quads::TriangleCorners.size());

HRESULT Compile(const char* entryPoint, const char* profile, ID3DBlob** shader)
{
    ComPtr<ID3DBlob> diagnostics;
    const HRESULT result = D3DCompile(Shader, sizeof(Shader) - 1, "TexturedDraw11",
        nullptr, nullptr, entryPoint, profile, D3DCOMPILE_ENABLE_STRICTNESS |
        D3DCOMPILE_WARNINGS_ARE_ERRORS, 0, shader, diagnostics.GetAddressOf());
    if (FAILED(result) && diagnostics) {
        const auto* message = static_cast<const char*>(diagnostics->GetBufferPointer());
        OutputDebugStringA(message);
    }
    return result;
}
}

HRESULT Geometry::Create(ID3D11Device* device, const Vertex* vertices, UINT vertexCount,
    const std::uint16_t* indices, UINT indexCount)
{
    if (!device || !vertices || !vertexCount || vertexCount > UINT16_MAX + 1U ||
        !indices || !indexCount || indexCount % 3 || indexCount > UINT_MAX / sizeof(*indices))
        return E_INVALIDARG;
    if (*std::max_element(indices, indices + indexCount) >= vertexCount) return E_INVALIDARG;

    D3D11_BUFFER_DESC description{};
    description.Usage = D3D11_USAGE_IMMUTABLE;
    description.BindFlags = D3D11_BIND_VERTEX_BUFFER;
    description.ByteWidth = static_cast<UINT>(sizeof(Vertex)) * vertexCount;
    D3D11_SUBRESOURCE_DATA data{vertices, 0, 0};
    ComPtr<ID3D11Buffer> pendingVertices;
    HRESULT result = device->CreateBuffer(&description, &data, pendingVertices.GetAddressOf());
    if (FAILED(result)) return result;

    description.BindFlags = D3D11_BIND_INDEX_BUFFER;
    description.ByteWidth = static_cast<UINT>(sizeof(*indices)) * indexCount;
    data.pSysMem = indices;
    ComPtr<ID3D11Buffer> pendingIndices;
    result = device->CreateBuffer(&description, &data, pendingIndices.GetAddressOf());
    if (FAILED(result)) return result;

    vertices_ = std::move(pendingVertices);
    indices_ = std::move(pendingIndices);
    indexCount_ = indexCount;
    return S_OK;
}

HRESULT Pipeline::Create(ID3D11Device* device)
{
    if (!device) return E_INVALIDARG;
    Pipeline pending;
    ComPtr<ID3DBlob> vertexBytes, pixelBytes;
    HRESULT result = Compile("TransformVertex", "vs_5_0", vertexBytes.GetAddressOf());
    if (FAILED(result)) return result;
    result = Compile("ShadePixel", "ps_5_0", pixelBytes.GetAddressOf());
    if (FAILED(result)) return result;
    result = device->CreateVertexShader(vertexBytes->GetBufferPointer(), vertexBytes->GetBufferSize(),
        nullptr, pending.vertexShader_.GetAddressOf());
    if (FAILED(result)) return result;
    result = device->CreatePixelShader(pixelBytes->GetBufferPointer(), pixelBytes->GetBufferSize(),
        nullptr, pending.pixelShader_.GetAddressOf());
    if (FAILED(result)) return result;
    result = Compile("ShadeScreen", "ps_5_0", pixelBytes.ReleaseAndGetAddressOf());
    if (FAILED(result)) return result;
    result = device->CreatePixelShader(pixelBytes->GetBufferPointer(), pixelBytes->GetBufferSize(),
        nullptr, pending.screenPixelShader_.GetAddressOf());
    if (FAILED(result)) return result;

    constexpr const char* terrainEntries[] = {"ShadeTerrainBase", "ShadeTerrainOverlay", "ShadeTerrainBright"};
    for (size_t i = 0; i < ARRAYSIZE(terrainEntries); ++i) {
        result = Compile(terrainEntries[i], "ps_5_0", pixelBytes.ReleaseAndGetAddressOf());
        if (FAILED(result)) return result;
        result = device->CreatePixelShader(pixelBytes->GetBufferPointer(), pixelBytes->GetBufferSize(),
            nullptr, pending.terrainPixelShaders_[i].GetAddressOf());
        if (FAILED(result)) return result;
    }

    const D3D11_INPUT_ELEMENT_DESC attributes[] = {
        {"POSITION", 0, DXGI_FORMAT_R32G32B32_FLOAT, 0, offsetof(Vertex, position), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"TEXCOORD", 0, DXGI_FORMAT_R32G32_FLOAT, 0, offsetof(Vertex, uv), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"TEXCOORD", 1, DXGI_FORMAT_R32G32_FLOAT, 0, offsetof(Vertex, overlayUv), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"BLENDWEIGHT", 0, DXGI_FORMAT_R32G32B32A32_FLOAT, 0, offsetof(Vertex, weights), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"BLENDINDICES", 0, DXGI_FORMAT_R8G8B8A8_UINT, 0, offsetof(Vertex, bones), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"COLOR", 0, DXGI_FORMAT_R8G8B8A8_UNORM, 0, offsetof(Vertex, color), D3D11_INPUT_PER_VERTEX_DATA, 0},
        {"NORMAL", 0, DXGI_FORMAT_R32G32B32_FLOAT, 0, offsetof(Vertex, normal), D3D11_INPUT_PER_VERTEX_DATA, 0}
    };
    result = device->CreateInputLayout(attributes, ARRAYSIZE(attributes), vertexBytes->GetBufferPointer(),
        vertexBytes->GetBufferSize(), pending.layout_.GetAddressOf());
    if (FAILED(result)) return result;

    D3D11_BUFFER_DESC constants{};
    constants.ByteWidth = sizeof(Constants);
    constants.Usage = D3D11_USAGE_DEFAULT;
    constants.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
    result = device->CreateBuffer(&constants, nullptr, pending.constants_.GetAddressOf());
    if (FAILED(result)) return result;

    constants.ByteWidth = sizeof(SkinPalette);
    result = device->CreateBuffer(&constants, nullptr, pending.skin_.GetAddressOf());
    if (FAILED(result)) return result;

    D3D11_BUFFER_DESC screenVertices{};
    screenVertices.ByteWidth = MaxScreenVertices * sizeof(Vertex);
    screenVertices.Usage = D3D11_USAGE_DYNAMIC;
    screenVertices.BindFlags = D3D11_BIND_VERTEX_BUFFER;
    screenVertices.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
    result = device->CreateBuffer(&screenVertices, nullptr, pending.screenVertices_.GetAddressOf());
    if (FAILED(result)) return result;

    for (const auto sampling : {Sampling::PointWrap, Sampling::LinearClamp, Sampling::LinearWrap}) {
        D3D11_SAMPLER_DESC sampler{};
        sampler.Filter = sampling == Sampling::PointWrap ? D3D11_FILTER_MIN_MAG_MIP_POINT
            : D3D11_FILTER_MIN_MAG_LINEAR_MIP_POINT;
        sampler.AddressU = sampler.AddressV = sampler.AddressW = sampling == Sampling::LinearClamp
            ? D3D11_TEXTURE_ADDRESS_CLAMP : D3D11_TEXTURE_ADDRESS_WRAP;
        sampler.ComparisonFunc = D3D11_COMPARISON_NEVER;
        sampler.MaxAnisotropy = 1;
        result = device->CreateSamplerState(&sampler, pending.samplers_[static_cast<size_t>(sampling)].GetAddressOf());
        if (FAILED(result)) return result;
    }

    D3D11_RASTERIZER_DESC rasterizer{};
    rasterizer.FillMode = D3D11_FILL_SOLID;
    rasterizer.DepthClipEnable = TRUE;
    for (const auto cull : {Cull::None, Cull::Clockwise, Cull::CounterClockwise}) {
        rasterizer.CullMode = cull == Cull::None ? D3D11_CULL_NONE : D3D11_CULL_BACK;
        rasterizer.FrontCounterClockwise = cull == Cull::Clockwise;
        result = device->CreateRasterizerState(&rasterizer, pending.rasterizers_[static_cast<size_t>(cull)].GetAddressOf());
        if (FAILED(result)) return result;
    }

    for (const auto mode : {Depth::Write, Depth::Read, Depth::Disabled}) {
        D3D11_DEPTH_STENCIL_DESC depth{};
        depth.DepthEnable = mode != Depth::Disabled;
        depth.DepthWriteMask = mode == Depth::Write ? D3D11_DEPTH_WRITE_MASK_ALL : D3D11_DEPTH_WRITE_MASK_ZERO;
        depth.DepthFunc = D3D11_COMPARISON_LESS_EQUAL;
        result = device->CreateDepthStencilState(&depth, pending.depths_[static_cast<size_t>(mode)].GetAddressOf());
        if (FAILED(result)) return result;
    }

    for (const auto mode : {Blend::Alpha, Blend::Additive, Blend::Premultiplied, Blend::AdditiveOne,
            Blend::DestinationColor, Blend::SquareColors, Blend::SourceColorDestinationAlpha, Blend::SourceColorAdditive,
            Blend::InverseSourceColorSourceColor, Blend::SourceColorInverseSourceColor, Blend::SourceAlphaDestinationColor,
            Blend::BrightnessDim, Blend::BrightnessBoost}) {
        D3D11_BLEND_DESC blend{};
        auto& target = blend.RenderTarget[0];
        target.BlendEnable = TRUE;
        target.SrcBlend = target.SrcBlendAlpha = mode == Blend::Alpha || mode == Blend::Additive ||
            mode == Blend::SourceAlphaDestinationColor
            ? D3D11_BLEND_SRC_ALPHA : D3D11_BLEND_ONE;
        target.DestBlend = target.DestBlendAlpha = mode == Blend::Additive || mode == Blend::AdditiveOne
            ? D3D11_BLEND_ONE : D3D11_BLEND_INV_SRC_ALPHA;
        if (mode == Blend::DestinationColor || mode == Blend::SquareColors || mode == Blend::SourceAlphaDestinationColor) {
            target.DestBlend = D3D11_BLEND_DEST_COLOR;
            target.DestBlendAlpha = D3D11_BLEND_DEST_ALPHA;
        }
        if (mode == Blend::SquareColors) {
            target.SrcBlend = D3D11_BLEND_SRC_COLOR;
            target.SrcBlendAlpha = D3D11_BLEND_SRC_ALPHA;
        }
        if (mode == Blend::SourceColorDestinationAlpha || mode == Blend::SourceColorAdditive) {
            target.SrcBlend = D3D11_BLEND_SRC_COLOR;
            target.SrcBlendAlpha = D3D11_BLEND_SRC_ALPHA;
            target.DestBlend = target.DestBlendAlpha =
                mode == Blend::SourceColorAdditive ? D3D11_BLEND_ONE : D3D11_BLEND_DEST_ALPHA;
        }
        if (mode == Blend::InverseSourceColorSourceColor) {
            target.SrcBlend = D3D11_BLEND_INV_SRC_COLOR;
            target.SrcBlendAlpha = D3D11_BLEND_INV_SRC_ALPHA;
            target.DestBlend = D3D11_BLEND_SRC_COLOR;
            target.DestBlendAlpha = D3D11_BLEND_SRC_ALPHA;
        }
        if (mode == Blend::SourceColorInverseSourceColor) {
            target.SrcBlend = D3D11_BLEND_SRC_COLOR;
            target.SrcBlendAlpha = D3D11_BLEND_SRC_ALPHA;
            target.DestBlend = D3D11_BLEND_INV_SRC_COLOR;
            target.DestBlendAlpha = D3D11_BLEND_INV_SRC_ALPHA;
        }
        target.BlendOp = target.BlendOpAlpha = D3D11_BLEND_OP_ADD;
        target.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
        if (mode == Blend::BrightnessDim || mode == Blend::BrightnessBoost) {
            target.SrcBlend = mode == Blend::BrightnessBoost ? D3D11_BLEND_DEST_COLOR : D3D11_BLEND_ZERO;
            target.DestBlend = mode == Blend::BrightnessBoost ? D3D11_BLEND_ONE : D3D11_BLEND_INV_SRC_ALPHA;
            target.RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_RED | D3D11_COLOR_WRITE_ENABLE_GREEN |
                D3D11_COLOR_WRITE_ENABLE_BLUE;
        }
        result = device->CreateBlendState(&blend, pending.blends_[static_cast<size_t>(mode)].GetAddressOf());
        if (FAILED(result)) return result;
    }

    *this = std::move(pending);
    return S_OK;
}

void Pipeline::Draw(ID3D11DeviceContext* context, const Geometry& geometry,
    ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
    float targetWidth, float targetHeight, bool transparent)
{
    PassState state;
    state.blend = transparent ? Blend::Alpha : Blend::Opaque;
    Draw(context, geometry, texture, transform, targetWidth, targetHeight, state);
}

void Pipeline::Draw(ID3D11DeviceContext* context, const Geometry& geometry,
    ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
    float targetWidth, float targetHeight, const PassState& state)
{
    // Offset the original integer pixel grid to the Direct3D 11 pixel centers.
    BindPass(context, texture, transform, {1.0f / targetWidth, -1.0f / targetHeight}, state, pixelShader_.Get());
    DrawIndexed(context, geometry, 0, geometry.indexCount_);
}

HRESULT Pipeline::DrawWorldMesh(ID3D11DeviceContext* context, const Geometry& geometry,
    UINT firstIndex, UINT indexCount, ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform,
    UINT width, UINT height, const PassState& state, const WorldMeshStyle& style)
{
    if (firstIndex > geometry.indexCount_ || indexCount > geometry.indexCount_ - firstIndex)
        return E_INVALIDARG;
    ID3D11SamplerState* samplers[2]{};
    const HRESULT result = PrepareTerrainSamplers(context, style.surface, samplers);
    if (FAILED(result)) return result;
    BindPass(context, texture, transform, {1.0f / width, -1.0f / height}, state, pixelShader_.Get(),
        style.minAlpha, style.surface, &style);
    context->PSSetSamplers(0, ARRAYSIZE(samplers), samplers);
    DrawIndexed(context, geometry, firstIndex, indexCount);
    return S_OK;
}

void Pipeline::DrawIndexed(ID3D11DeviceContext* context, const Geometry& geometry, UINT firstIndex, UINT indexCount)
{
    const UINT stride = sizeof(Vertex);
    const UINT offset = 0;
    context->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
    context->IASetVertexBuffers(0, 1, geometry.vertices_.GetAddressOf(), &stride, &offset);
    context->IASetIndexBuffer(geometry.indices_.Get(), DXGI_FORMAT_R16_UINT, 0);
    context->DrawIndexed(indexCount, firstIndex, 0);
}

namespace {
// One restart serves approximately 4,000 effect quads. The largest water surface uses 182 KB.
constexpr UINT WorldVertexRingBytes = 1024 * 1024;
constexpr UINT WorldIndexRingBytes = 128 * 1024;
}

HRESULT Pipeline::UploadStream(ID3D11DeviceContext* context, StreamBuffer& stream, UINT binding,
    UINT minimumBytes, const void* data, UINT size, UINT& offset)
{
    if (size > stream.capacity) {
        ComPtr<ID3D11Device> device;
        context->GetDevice(device.GetAddressOf());
        const UINT bytes = (std::max)(size, minimumBytes);
        const D3D11_BUFFER_DESC description{bytes, D3D11_USAGE_DYNAMIC, binding, D3D11_CPU_ACCESS_WRITE, 0, 0};
        ComPtr<ID3D11Buffer> next;
        const HRESULT result = device->CreateBuffer(&description, nullptr, next.GetAddressOf());
        if (FAILED(result)) return result;
        stream.buffer.Swap(next);
        stream.capacity = bytes;
        stream.used = 0;
    }
    // Earlier draws can still read their range, so never write to it before a discard.
    const bool restart = !stream.used || size > stream.capacity - stream.used;
    const UINT start = restart ? 0 : stream.used;
    D3D11_MAPPED_SUBRESOURCE mapped{};
    const HRESULT result = context->Map(stream.buffer.Get(), 0,
        restart ? D3D11_MAP_WRITE_DISCARD : D3D11_MAP_WRITE_NO_OVERWRITE, 0, &mapped);
    if (FAILED(result)) return result;
    std::memcpy(static_cast<std::uint8_t*>(mapped.pData) + start, data, size);
    context->Unmap(stream.buffer.Get(), 0);
    offset = start;
    stream.used = (std::min)(stream.capacity, (start + size + 3) & ~3u); // Buffer offsets need four-byte alignment.
    return S_OK;
}

HRESULT Pipeline::DrawWorldStream(ID3D11DeviceContext* context, const Vertex* vertices, UINT vertexCount,
    const std::uint16_t* indices, UINT indexCount, D3D11_PRIMITIVE_TOPOLOGY topology,
    ID3D11ShaderResourceView* texture, const DirectX::XMFLOAT4X4& transform, UINT width, UINT height,
    const PassState& state, const WorldMeshStyle& style)
{
    if (!context || !vertices || vertexCount < 3 || vertexCount > UINT16_MAX + 1u ||
        indexCount > 6u * UINT16_MAX || (indexCount && !indices) || !width || !height)
        return E_INVALIDARG;
    UINT vertexOffset = 0, indexOffset = 0;
    HRESULT result = UploadStream(context, worldVertices_, D3D11_BIND_VERTEX_BUFFER, WorldVertexRingBytes,
        vertices, vertexCount * static_cast<UINT>(sizeof(Vertex)), vertexOffset);
    if (FAILED(result)) return result;
    if (indexCount) {
        result = UploadStream(context, worldIndices_, D3D11_BIND_INDEX_BUFFER, WorldIndexRingBytes,
            indices, indexCount * static_cast<UINT>(sizeof(std::uint16_t)), indexOffset);
        if (FAILED(result)) return result;
    }
    ID3D11SamplerState* samplers[2]{};
    result = PrepareTerrainSamplers(context, style.surface, samplers);
    if (FAILED(result)) return result;
    BindPass(context, texture, transform, {1.0f / width, -1.0f / height}, state, pixelShader_.Get(),
        style.minAlpha, style.surface, &style);
    context->PSSetSamplers(0, ARRAYSIZE(samplers), samplers);
    const UINT stride = sizeof(Vertex);
    context->IASetPrimitiveTopology(topology);
    context->IASetVertexBuffers(0, 1, worldVertices_.buffer.GetAddressOf(), &stride, &vertexOffset);
    if (indexCount) {
        context->IASetIndexBuffer(worldIndices_.buffer.Get(), DXGI_FORMAT_R16_UINT, indexOffset);
        context->DrawIndexed(indexCount, 0, 0);
    } else {
        context->Draw(vertexCount, 0);
    }
    return S_OK;
}

HRESULT Pipeline::CreateTerrainBuffers(ID3D11DeviceContext* context)
{
    ComPtr<ID3D11Device> device;
    context->GetDevice(device.GetAddressOf());
    D3D11_BUFFER_DESC buffer{};
    buffer.ByteWidth = MaxTerrainTiles * 4 * sizeof(Vertex);
    buffer.Usage = D3D11_USAGE_DYNAMIC;
    buffer.BindFlags = D3D11_BIND_VERTEX_BUFFER;
    buffer.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
    ComPtr<ID3D11Buffer> vertices;
    HRESULT status = device->CreateBuffer(&buffer, nullptr, vertices.GetAddressOf());
    if (FAILED(status)) return status;

    static_assert(MaxTerrainTiles * 4 <= UINT16_MAX + 1U);
    std::array<std::uint16_t, MaxTerrainTiles * 6> indices;
    auto output = indices.begin();
    for (UINT tile = 0; tile < MaxTerrainTiles; ++tile) {
        for (const UINT corner : {0u, 1u, 2u, 2u, 1u, 3u})
            *output++ = static_cast<std::uint16_t>(tile * 4 + corner);
    }
    buffer.ByteWidth = sizeof(indices);
    buffer.Usage = D3D11_USAGE_IMMUTABLE;
    buffer.BindFlags = D3D11_BIND_INDEX_BUFFER;
    buffer.CPUAccessFlags = 0;
    const D3D11_SUBRESOURCE_DATA data{indices.data(), 0, 0};
    status = device->CreateBuffer(&buffer, &data, terrainIndices_.GetAddressOf());
    if (FAILED(status)) return status;
    terrainVertices_ = std::move(vertices);
    return S_OK;
}

HRESULT Pipeline::DrawTerrain(ID3D11DeviceContext* context, const TerrainTile* tiles, UINT count,
    const DirectX::XMFLOAT4X4& transform, UINT width, UINT height, const TerrainStyle& style)
{
    if (!context || !layout_ || !tiles || !count || count > MaxTerrainTiles || !width || !height)
        return E_INVALIDARG;
    if (std::any_of(tiles, tiles + count, [&](const TerrainTile& tile) {
        return !tile.front || static_cast<size_t>(tile.overlay) >= terrainPixelShaders_.size() ||
            (tile.overlay != TerrainOverlay::Disabled) != (tile.back != nullptr);
    }))
        return E_INVALIDARG;
    if (!terrainVertices_) {
        const HRESULT status = CreateTerrainBuffers(context);
        if (FAILED(status)) return status;
    }
    ID3D11SamplerState* samplers[2]{};
    const HRESULT samplerStatus = PrepareTerrainSamplers(context, style, samplers);
    if (FAILED(samplerStatus)) return samplerStatus;

    D3D11_MAPPED_SUBRESOURCE mapped{};
    const HRESULT status = context->Map(terrainVertices_.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped);
    if (FAILED(status)) return status;
    auto* destination = static_cast<unsigned char*>(mapped.pData);
    for (UINT i = 0; i < count; ++i) {
        std::memcpy(destination, tiles[i].vertices.data(), 4 * sizeof(Vertex));
        destination += 4 * sizeof(Vertex);
    }
    context->Unmap(terrainVertices_.Get(), 0);

    const UINT stride = sizeof(Vertex);
    const UINT offset = 0;
    context->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
    context->IASetVertexBuffers(0, 1, terrainVertices_.GetAddressOf(), &stride, &offset);
    context->IASetIndexBuffer(terrainIndices_.Get(), DXGI_FORMAT_R16_UINT, 0);
    auto operation = tiles[0].overlay;
    BindPass(context, tiles[0].front, transform, {1.0f / width, -1.0f / height},
        {style.blend, Depth::Write, Sampling::LinearWrap, tiles[0].back},
        terrainPixelShaders_[static_cast<size_t>(operation)].Get(), 0, style);
    context->PSSetSamplers(0, ARRAYSIZE(samplers), samplers);
    for (UINT first = 0; first < count;) {
        const auto& tile = tiles[first];
        UINT end = first + 1;
        while (end < count && tiles[end].front == tile.front && tiles[end].back == tile.back && tiles[end].overlay == tile.overlay)
            ++end;
        if (first) {
            ID3D11ShaderResourceView* views[] = {tile.front, tile.back};
            context->PSSetShaderResources(0, ARRAYSIZE(views), views);
        }
        if (operation != tile.overlay) {
            operation = tile.overlay;
            context->PSSetShader(terrainPixelShaders_[static_cast<size_t>(operation)].Get(), nullptr, 0);
        }
        context->DrawIndexed((end - first) * 6, first * 6, 0);
        first = end;
    }
    return S_OK;
}

HRESULT Pipeline::PrepareTerrainSamplers(ID3D11DeviceContext* context, const TerrainStyle& style,
    ID3D11SamplerState* (&samplers)[2])
{
    const UINT anisotropy = std::clamp(style.anisotropy, 1u, static_cast<UINT>(D3D11_REQ_MAXANISOTROPY));
    auto& cached = terrainSamplers_[anisotropy - 1][style.frontMipmapped];
    if (!cached[0]) {
        ComPtr<ID3D11Device> device;
        context->GetDevice(device.GetAddressOf());
        SamplerPair pending;
        for (size_t stage = 0; stage < pending.size(); ++stage) {
            const bool mipmapped = stage == 0 && style.frontMipmapped;
            D3D11_SAMPLER_DESC sampler{};
            sampler.Filter = anisotropy > 1 ? D3D11_FILTER_ANISOTROPIC :
                (mipmapped ? D3D11_FILTER_MIN_MAG_MIP_LINEAR : D3D11_FILTER_MIN_MAG_LINEAR_MIP_POINT);
            sampler.AddressU = sampler.AddressV = sampler.AddressW = D3D11_TEXTURE_ADDRESS_WRAP;
            sampler.ComparisonFunc = D3D11_COMPARISON_NEVER;
            sampler.MaxAnisotropy = anisotropy;
            // Keep non-mipmapped terrain overlays at LOD zero.
            sampler.MaxLOD = mipmapped ? D3D11_FLOAT32_MAX : 0;
            const HRESULT status = device->CreateSamplerState(&sampler, pending[stage].GetAddressOf());
            if (FAILED(status)) return status;
        }
        cached = std::move(pending);
    }
    samplers[0] = cached[0].Get();
    samplers[1] = cached[1].Get();
    return S_OK;
}

HRESULT Pipeline::DrawSprite(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
    const sprite_quad::Quad& quad, UINT targetWidth, UINT targetHeight)
{
    if (!texture || !targetWidth || !targetHeight) return E_INVALIDARG;
    std::array<Vertex, 4> vertices;
    for (size_t i = 0; i < vertices.size(); ++i) {
        const auto& corner = quad[i];
        vertices[i] = {{corner.x, corner.y, 0}, {corner.u, corner.v}};
    }
    return SubmitScreen(context, texture, vertices.data(), static_cast<UINT>(vertices.size()),
        D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP, targetWidth, targetHeight, {0, 0}, {});
}

HRESULT Pipeline::DrawScreenQuads(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
    const screen_quads::Quad* quads, UINT count, UINT width, UINT height, const ScreenStyle& style)
{
    if (!quads || !count || count > screen_quads::MaxDamageGlyphs || !width || !height) return E_INVALIDARG;
    std::array<Vertex, MaxScreenVertices> vertices;
    UINT used = 0;
    for (UINT i = 0; i < count; ++i) {
        for (const auto index : screen_quads::TriangleCorners) {
            const auto& corner = quads[i][index];
            vertices[used++] = {{corner.x, corner.y, 0.01f}, {corner.u, corner.v}, {}, {}, {}, style.color};
        }
    }
    // The live XYZRHW draws use integer pixel centers without a half-pixel shift.
    return SubmitScreen(context, texture, vertices.data(), used, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST,
        width, height, {1.0f / static_cast<float>(width), -1.0f / static_cast<float>(height)}, style);
}

HRESULT Pipeline::ApplyFrameBrightness(ID3D11DeviceContext* context, UINT width, UINT height, int setting)
{
    if (setting == frame_brightness::Neutral) return S_OK;
    if (!context || !width || !height) return E_INVALIDARG;

    const float right = static_cast<float>(width);
    const float bottom = static_cast<float>(height);
    const D3D11_VIEWPORT viewport{0, 0, right, bottom, 0, 1};
    context->RSSetViewports(1, &viewport);
    const auto pass = frame_brightness::ForSetting(setting);
    const ScreenStyle style{pass.color, pass.boost ? Blend::BrightnessBoost : Blend::BrightnessDim};
    Vertex vertices[]{{{0, 0, 0}}, {{right, 0, 0}}, {{0, bottom, 0}}, {{right, bottom, 0}}};
    for (auto& vertex : vertices)
        vertex.color = pass.color;
    return SubmitScreen(context, nullptr, vertices, 4, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP,
        width, height, {0, 0}, style);
}

HRESULT Pipeline::SubmitScreen(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
    const Vertex* vertices, UINT count, D3D11_PRIMITIVE_TOPOLOGY topology, UINT width, UINT height,
    const DirectX::XMFLOAT2& clipPixelOffset, const ScreenStyle& style)
{
    if (!context || !screenVertices_) return E_INVALIDARG;
    D3D11_MAPPED_SUBRESOURCE mapped{};
    const HRESULT status = context->Map(screenVertices_.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped);
    if (FAILED(status)) return status;
    std::memcpy(mapped.pData, vertices, count * sizeof(*vertices));
    context->Unmap(screenVertices_.Get(), 0);

    DirectX::XMFLOAT4X4 transform;
    DirectX::XMStoreFloat4x4(&transform, DirectX::XMMatrixOrthographicOffCenterLH(
        0, static_cast<float>(width), static_cast<float>(height), 0, 0, 1));
    BindPass(context, texture, transform, clipPixelOffset, {style.blend, Depth::Disabled, style.sampling},
        screenPixelShader_.Get(), style.minAlpha);
    const UINT stride = sizeof(Vertex);
    const UINT offset = 0;
    context->IASetPrimitiveTopology(topology);
    context->IASetVertexBuffers(0, 1, screenVertices_.GetAddressOf(), &stride, &offset);
    context->Draw(count, 0);
    return S_OK;
}

void Pipeline::BindPass(ID3D11DeviceContext* context, ID3D11ShaderResourceView* texture,
    const DirectX::XMFLOAT4X4& transform, const DirectX::XMFLOAT2& clipPixelOffset,
    const PassState& state, ID3D11PixelShader* pixelShader, std::uint8_t minAlpha,
    const TerrainStyle& terrain, const WorldMeshStyle* mesh)
{
    const UINT textureCount = !texture ? 0u : (state.overlay ? 2u : 1u);
    const auto& fog = terrain.fog;
    const auto& lighting = terrain.lighting;
    const Constants constants{transform, clipPixelOffset, textureCount, state.skin != nullptr, minAlpha / 255.0f,
        fog.color, fog.viewDepth, {fog.start, fog.end}, fog.vanish, {}, lighting.normalToView, lighting.directional,
        lighting.ambientAndEmissive, lighting.materialDiffuse, lighting.diffuseSource, {},
        mesh ? mesh->objectToView : lighting.objectToView, mesh && mesh->textureAlphaOnly, mesh && mesh->reflection,
        mesh ? mesh->skinLighting : WorldMeshStyle::SkinLighting::Disabled,
        mesh ? mesh->overlay : WorldMeshStyle::Overlay::Modulate,
        mesh ? mesh->overlayScroll : 0.0f, mesh ? mesh->colorScale : 1.0f,
        mesh ? mesh->dyeSheen : 0.0f, mesh ? mesh->dyeLightWeight : 0.0f,
        mesh ? mesh->solidColor : DirectX::XMFLOAT4{},
        mesh ? mesh->uvSources | (mesh->scrollOverlayFromBase ? WorldMeshStyle::OverlayFromBase : 0u) : 0u,
        mesh && mesh->replaceVertexColor, mesh ? mesh->uvOffset : DirectX::XMFLOAT2{},
        mesh ? mesh->vertexColor : DirectX::XMFLOAT4{},
        mesh ? mesh->baseColor : WorldMeshStyle::BaseColor::Modulate, mesh && mesh->overlayAlpha,
        mesh ? mesh->overlayUvOffset : DirectX::XMFLOAT2{}, lighting.pointCount, {}, lighting.points};
    context->UpdateSubresource(constants_.Get(), 0, nullptr, &constants, 0, 0);
    if (state.skin) context->UpdateSubresource(skin_.Get(), 0, nullptr, state.skin, 0, 0);
    context->IASetInputLayout(layout_.Get());
    context->VSSetShader(vertexShader_.Get(), nullptr, 0);
    ID3D11Buffer* vertexConstants[] = {constants_.Get(), state.skin ? skin_.Get() : nullptr};
    context->VSSetConstantBuffers(0, ARRAYSIZE(vertexConstants), vertexConstants);
    context->RSSetState(rasterizers_[static_cast<size_t>(terrain.cull)].Get());
    context->PSSetShader(pixelShader, nullptr, 0);
    context->PSSetConstantBuffers(0, 1, constants_.GetAddressOf());
    ID3D11ShaderResourceView* textures[] = {texture, state.overlay, state.dyeSheen, state.dyePalette};
    context->PSSetShaderResources(0, ARRAYSIZE(textures), textures);
    auto* sampler = samplers_[static_cast<size_t>(state.sampling)].Get();
    ID3D11SamplerState* stages[] = {sampler, sampler};
    context->PSSetSamplers(0, ARRAYSIZE(stages), stages);
    context->OMSetDepthStencilState(depths_[static_cast<size_t>(state.depth)].Get(), 0);
    context->OMSetBlendState(blends_[static_cast<size_t>(state.blend)].Get(), nullptr, UINT_MAX);
}
}
