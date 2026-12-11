#include "TextureUpload11.h"
#include "DeviceRecovery11.h"
#include "../FontMask.h"
#include "../../application/TextureRegionCopy.h"

#include <DirectXTex.h>
#include <wrl/client.h>
#include <algorithm>
#include <cstring>

namespace texture_upload11 {
HRESULT Load(ID3D11Device* device, const void* bytes, UINT size, const Options& options,
    ID3D11ShaderResourceView** output, UINT* widthOut, UINT* heightOut)
{
    if (!device || !output || options.width > 4096 || options.height > 4096) return E_INVALIDARG;
    DirectX::ScratchImage source;
    HRESULT result = texture_decode::Decode(bytes, size, source);
    if (FAILED(result)) return result;

    const auto& metadata = source.GetMetadata();
    const UINT width = options.width ? options.width : texture_decode::DefaultExtent(static_cast<UINT>(metadata.width));
    const UINT height = options.height ? options.height : texture_decode::DefaultExtent(static_cast<UINT>(metadata.height));
    DXGI_FORMAT format = options.format;
    if (format == DXGI_FORMAT_UNKNOWN)
        format = options.colorKey ? DXGI_FORMAT_B8G8R8A8_UNORM : texture_decode::DefaultFormat(metadata.format);
    // A compressed resource must begin on a full block. The legacy device
    // allowed smaller base dimensions on some hardware.
    if (DirectX::IsCompressed(format) && (width % 4 || height % 4)) format = DXGI_FORMAT_B8G8R8A8_UNORM;

    constexpr UINT required = D3D11_FORMAT_SUPPORT_TEXTURE2D | D3D11_FORMAT_SUPPORT_SHADER_SAMPLE;
    UINT supported = 0;
    if (FAILED(device->CheckFormatSupport(format, &supported)) || (supported & required) != required)
        format = DXGI_FORMAT_B8G8R8A8_UNORM;

    DirectX::ScratchImage texture;
    // A zero request still means the full chain.
    UINT maxLevels = 1;
    for (UINT extent = (std::max)(width, height); extent > 1; extent >>= 1)
        ++maxLevels;
    result = texture.Initialize2D(format, width, height, 1, (std::min)(options.levels, maxLevels));
    if (FAILED(result)) return result;
    const auto write = [](void* outputImage, UINT level, const DirectX::Image& image) -> HRESULT {
        const auto& target = *static_cast<DirectX::ScratchImage*>(outputImage)->GetImage(level, 0, 0);
        if (target.rowPitch != image.rowPitch || target.slicePitch != image.slicePitch) return E_UNEXPECTED;
        std::memcpy(target.pixels, image.pixels, image.slicePitch);
        return S_OK;
    };
    result = texture_decode::WriteLevels(source, {width, height, static_cast<UINT>(texture.GetImageCount()), format},
        options.filter, options.colorKey, write, &texture);
    if (FAILED(result)) return result;

    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> view;
    result = DirectX::CreateShaderResourceView(device, texture.GetImages(),
        texture.GetImageCount(), texture.GetMetadata(), view.GetAddressOf());
    if (SUCCEEDED(result)) {
        *output = view.Detach();
        if (widthOut) *widthOut = width;
        if (heightOut) *heightOut = height;
    }
    return result;
}

ScreenTexture11* GuildMark(ID3D11Device* device, DeviceResources11& resources,
    CachedDeviceResource11<ScreenTexture11>& cache, HRESULT& frameResult,
    const std::array<char, 632>& bitmap, UINT width, UINT height)
{
    if (!device || FAILED(frameResult) || bitmap[0] == 0) return nullptr;
    if (auto* texture = cache.Get()) return texture;
    auto texture = std::make_unique<ScreenTexture11>();
    Options options;
    options.width = width;
    options.height = height;
    options.format = DXGI_FORMAT_B8G8R8X8_UNORM;
    const HRESULT result = Load(device, bitmap.data(), static_cast<UINT>(bitmap.size()), options,
        texture->view.GetAddressOf(), &texture->width, &texture->height);
    if (FAILED(RecordUploadResult11(result, frameResult))) return nullptr;
    cache.Store(resources, std::move(texture));
    return cache.Get();
}

bool CopyMinimapTile(const void* bytes, UINT size, std::uint32_t* atlas, int width, int height, int column, int row)
{
    DirectX::ScratchImage source;
    if (FAILED(texture_decode::Decode(bytes, size, source)))
        return false;

    const auto& metadata = source.GetMetadata();
    const UINT sourceWidth = texture_decode::DefaultExtent(static_cast<UINT>(metadata.width));
    const UINT sourceHeight = texture_decode::DefaultExtent(static_cast<UINT>(metadata.height));
    const int scale = width == 256 ? 2 : 1;
    const int tileSize = 128 / scale;
    const auto region = texture_region_copy::Build(width, height, sourceWidth, sourceHeight,
        column * tileSize, row * tileSize, 0, 0, tileSize, tileSize, scale);
    if (!region.valid) return false;

    struct Destination {
        texture_region_copy::Plan region;
        std::uint32_t* pixels;
        int pitch;
    } destination{region, atlas, width * 4};
    const auto write = [](void* output, UINT, const DirectX::Image& image) -> HRESULT {
        const auto& target = *static_cast<Destination*>(output);
        texture_region_copy::Copy(target.region, 4, image.pixels, static_cast<int>(image.rowPitch),
            reinterpret_cast<unsigned char*>(target.pixels), target.pitch);
        return S_OK;
    };
    return SUCCEEDED(texture_decode::WriteLevels(source, {sourceWidth, sourceHeight, 1, DXGI_FORMAT_B8G8R8X8_UNORM},
        texture_decode::Filter::Copy, 0, write, &destination));
}

ScreenTexture11* MinimapAtlas::Get(ID3D11Device* device, UINT width, UINT height, ULONGLONG now,
    HRESULT& frameResult, const std::array<int, 9>& tiles, const CopyTile& copy)
{
    if (!device || !width || !height || FAILED(frameResult)) return nullptr;
    if (atlas_.width != width || atlas_.height != height) {
        *this = {};
        atlas_.width = width;
        atlas_.height = height;
    }
    if ((!ready_.all() || dirty_) && now >= retryAt_) {
        retryAt_ = now + 1000;
        if (pixels_.empty())
            pixels_.assign(static_cast<size_t>(width) * height, 0xff000000u);
        for (size_t i = 0; i < tiles.size(); ++i) {
            if (ready_[i]) continue;
            if (tiles[i] == Slot) {
                ready_.set(i);
            } else if (copy(tiles[i], pixels_.data(), static_cast<int>(i % 3), static_cast<int>(i / 3))) {
                ready_.set(i);
                dirty_ = true;
            }
        }
        if (dirty_) {
            D3D11_TEXTURE2D_DESC desc{};
            desc.Width = width;
            desc.Height = height;
            desc.MipLevels = desc.ArraySize = desc.SampleDesc.Count = 1;
            desc.Format = DXGI_FORMAT_B8G8R8X8_UNORM;
            desc.Usage = D3D11_USAGE_IMMUTABLE;
            desc.BindFlags = D3D11_BIND_SHADER_RESOURCE;
            D3D11_SUBRESOURCE_DATA data{pixels_.data(), width * 4, 0};
            Microsoft::WRL::ComPtr<ID3D11Texture2D> texture;
            Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> view;
            HRESULT result = device->CreateTexture2D(&desc, &data, texture.GetAddressOf());
            if (SUCCEEDED(result))
                result = device->CreateShaderResourceView(texture.Get(), nullptr, view.GetAddressOf());
            if (SUCCEEDED(RecordUploadResult11(result, frameResult))) {
                atlas_.view = std::move(view);
                dirty_ = false;
            }
        }
        if (ready_.all() && !dirty_)
            std::vector<std::uint32_t>().swap(pixels_);
    }
    return SUCCEEDED(frameResult) && atlas_.view ? &atlas_ : nullptr;
}

HRESULT FontMask::Update(ID3D11DeviceContext* context, const std::uint32_t* bitmap,
    int width, int bitmapHeight, int rows, int atlasHeight)
{
    constexpr int SizeLimit = D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION;
    // Keep RGB independent of coverage so linear filtering only changes alpha.
    constexpr std::uint32_t WhiteRgb = 0x00ffffffu;
    if (!context || !bitmap || !font_mask::ValidMaskDimensions(width, bitmapHeight, rows) ||
        atlasHeight < rows || width > SizeLimit || atlasHeight > SizeLimit) return E_INVALIDARG;

    Microsoft::WRL::ComPtr<ID3D11Texture2D> created;
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> createdView;
    Microsoft::WRL::ComPtr<ID3D11Device> device;
    context->GetDevice(device.GetAddressOf());
    if (width != width_ || atlasHeight != height_ || !ValidFor(device.Get())) {
        D3D11_TEXTURE2D_DESC description{};
        description.Width = width;
        description.Height = atlasHeight;
        description.MipLevels = description.ArraySize = 1;
        description.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
        description.SampleDesc.Count = 1;
        description.Usage = D3D11_USAGE_DYNAMIC;
        description.BindFlags = D3D11_BIND_SHADER_RESOURCE;
        description.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
        HRESULT result = device->CreateTexture2D(&description, nullptr, created.GetAddressOf());
        if (FAILED(result)) return result;
        result = device->CreateShaderResourceView(created.Get(), nullptr, createdView.GetAddressOf());
        if (FAILED(result)) return result;
    }

    auto* texture = created ? created.Get() : texture_.Get();
    D3D11_MAPPED_SUBRESOURCE mapped{};
    const HRESULT result = context->Map(texture, 0, D3D11_MAP_WRITE_DISCARD, 0, &mapped);
    if (FAILED(result)) return result;
    for (int y = 0; y < atlasHeight; ++y) {
        auto* row = reinterpret_cast<std::uint32_t*>(static_cast<char*>(mapped.pData) +
            static_cast<size_t>(y) * mapped.RowPitch);
        if (y < rows) {
            const auto* source = bitmap + static_cast<size_t>(y) * width;
            for (int x = 0; x < width; ++x) {
                const auto alpha = font_mask::AlphaNibble(source[x]);
                row[x] = WhiteRgb | ((alpha * 17u) << 24);
            }
        } else {
            std::fill_n(row, width, WhiteRgb);
        }
    }
    context->Unmap(texture, 0);
    if (created) {
        texture_.Swap(created);
        view_.Swap(createdView);
        owner_ = device.Get();
        width_ = width;
        height_ = atlasHeight;
    }
    return S_OK;
}

}
