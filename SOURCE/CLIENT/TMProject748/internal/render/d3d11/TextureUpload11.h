#pragma once

#include <d3d11.h>
#include <wrl/client.h>
#include <cstdint>
#include "../resources/TextureDecode.h"

#include "DeviceResources11.h"
#include <array>
#include <bitset>
#include <functional>
#include <vector>

struct ScreenTexture11 {
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> view;
    UINT width = 0;
    UINT height = 0;
};

namespace texture_upload11 {
// The 32-bit client expands DDS textures when [DXT] disables compression.
constexpr DXGI_FORMAT DdsFormat(bool compression, char alpha)
{
    if (compression) return DXGI_FORMAT_UNKNOWN;
    return alpha == 'A' || alpha == 'a' || alpha == 'C' ? DXGI_FORMAT_B8G8R8A8_UNORM : DXGI_FORMAT_B8G8R8X8_UNORM;
}

struct Options {
    UINT width = 0;
    UINT height = 0;
    UINT levels = 1;
    DXGI_FORMAT format = DXGI_FORMAT_UNKNOWN;
    texture_decode::Filter filter = texture_decode::Filter::Copy;
    UINT colorKey = 0;
};

// Defaults use legacy power-of-two dimensions. Zero levels requests a full chain.
HRESULT Load(ID3D11Device* device, const void* bytes, UINT size, const Options& options,
    ID3D11ShaderResourceView** output, UINT* widthOut = nullptr, UINT* heightOut = nullptr);

ScreenTexture11* GuildMark(ID3D11Device* device, DeviceResources11& resources,
    CachedDeviceResource11<ScreenTexture11>& cache, HRESULT& frameResult,
    const std::array<char, 632>& bitmap, UINT width, UINT height);

bool CopyMinimapTile(const void* bytes, UINT size, std::uint32_t* atlas, int width, int height, int column, int row);

class MinimapAtlas {
public:
    static constexpr int Slot = 4;
    using CopyTile = std::function<bool(int, std::uint32_t*, int, int)>;
    ScreenTexture11* Get(ID3D11Device* device, UINT width, UINT height, ULONGLONG now,
        HRESULT& frameResult, const std::array<int, 9>& tiles, const CopyTile& copy);

private:
    ScreenTexture11 atlas_;
    std::bitset<9> ready_;
    std::vector<std::uint32_t> pixels_;
    ULONGLONG retryAt_ = 0;
    bool dirty_ = false;
};

class FontMask {
public:
    FontMask() = default;
    FontMask(const FontMask&) = delete;
    FontMask& operator=(const FontMask&) = delete;

    // Bitmap rows are top-down. Reuse the atlas until its dimensions change.
    HRESULT Update(ID3D11DeviceContext* context, const std::uint32_t* bitmap,
        int width, int bitmapHeight, int rows, int atlasHeight);
    ID3D11ShaderResourceView* View() const { return view_.Get(); }
    bool ValidFor(const ID3D11Device* device) const { return view_ && owner_ == device; }

private:
    Microsoft::WRL::ComPtr<ID3D11Texture2D> texture_;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> view_;
    ID3D11Device* owner_ = nullptr;
    int width_ = 0;
    int height_ = 0;
};
}
