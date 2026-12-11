#include "TextureDecode.h"
#include "../../platform/windows/ComApartment.h"

#include <DirectXTex.h>
#include <wincodec.h>
#include <wrl/client.h>
#include <algorithm>
#include <cstring>

using namespace DirectX;
using Microsoft::WRL::ComPtr;

namespace texture_decode {
namespace {
bool ValidSize(const TexMetadata& metadata)
{
    return metadata.dimension == TEX_DIMENSION_TEXTURE2D && metadata.arraySize == 1 &&
        metadata.width > 0 && metadata.width <= 4096 && metadata.height > 0 && metadata.height <= 4096;
}

HRESULT DecodeWic(const uint8_t* bytes, UINT size, ScratchImage& source)
{
    com_apartment::Reference apartment(COINIT_APARTMENTTHREADED);
    if (!apartment.Owns() && apartment.Status() != RPC_E_CHANGED_MODE) return apartment.Status();

    // Release WIC interfaces before balancing this thread's COM reference.
    ComPtr<IWICImagingFactory> factory;
    ComPtr<IWICStream> stream;
    ComPtr<IWICBitmapDecoder> decoder;
    ComPtr<IWICBitmapFrameDecode> frame;
    ComPtr<IWICFormatConverter> converter;
    HRESULT result = CoCreateInstance(CLSID_WICImagingFactory, nullptr, CLSCTX_INPROC_SERVER,
        IID_PPV_ARGS(factory.GetAddressOf()));
    if (SUCCEEDED(result)) result = factory->CreateStream(stream.GetAddressOf());
    if (SUCCEEDED(result)) result = stream->InitializeFromMemory(const_cast<BYTE*>(bytes), size);
    if (SUCCEEDED(result)) result = factory->CreateDecoderFromStream(stream.Get(), nullptr,
        WICDecodeMetadataCacheOnDemand, decoder.GetAddressOf());
    if (SUCCEEDED(result)) result = decoder->GetFrame(0, frame.GetAddressOf());
    UINT width = 0, height = 0;
    if (SUCCEEDED(result)) result = frame->GetSize(&width, &height);
    if (FAILED(result)) return result;
    if (!width || !height || width > 4096 || height > 4096) return HRESULT_FROM_WIN32(ERROR_INVALID_DATA);

    result = factory->CreateFormatConverter(converter.GetAddressOf());
    if (SUCCEEDED(result)) result = converter->Initialize(frame.Get(), GUID_WICPixelFormat32bppBGRA,
        WICBitmapDitherTypeNone, nullptr, 0, WICBitmapPaletteTypeCustom);
    if (SUCCEEDED(result)) result = source.Initialize2D(DXGI_FORMAT_B8G8R8A8_UNORM, width, height, 1, 1);
    if (FAILED(result)) return result;
    const Image& image = *source.GetImage(0, 0, 0);
    return converter->CopyPixels(nullptr, static_cast<UINT>(image.rowPitch),
        static_cast<UINT>(image.slicePitch), image.pixels);
}
}

HRESULT Decode(const void* input, UINT size, ScratchImage& source)
{
    if (!input || !size || size > 64U * 1024 * 1024) return E_INVALIDARG;
    const auto* bytes = static_cast<const uint8_t*>(input);
    TexMetadata metadata{};
    HRESULT result;
    if (size >= 4 && std::memcmp(bytes, "DDS ", 4) == 0) {
        result = GetMetadataFromDDSMemory(bytes, size, DDS_FLAGS_NONE, metadata);
        if (FAILED(result) || !ValidSize(metadata) ||
            (metadata.format != DXGI_FORMAT_BC1_UNORM && metadata.format != DXGI_FORMAT_BC2_UNORM))
            return HRESULT_FROM_WIN32(ERROR_INVALID_DATA);
        return LoadFromDDSMemory(bytes, size, DDS_FLAGS_NONE, nullptr, source);
    }
    constexpr uint8_t png[] = {137, 80, 78, 71, 13, 10, 26, 10};
    const bool wic = (size >= 2 && bytes[0] == 'B' && bytes[1] == 'M') ||
        (size >= 3 && bytes[0] == 255 && bytes[1] == 216 && bytes[2] == 255) ||
        (size >= sizeof(png) && std::memcmp(bytes, png, sizeof(png)) == 0);
    if (wic) return DecodeWic(bytes, size, source);
    result = GetMetadataFromTGAMemory(bytes, size, TGA_FLAGS_NONE, metadata);
    if (FAILED(result) || !ValidSize(metadata)) return HRESULT_FROM_WIN32(ERROR_INVALID_DATA);
    return LoadFromTGAMemory(bytes, size, TGA_FLAGS_NONE, nullptr, source);
}

namespace {
HRESULT ToBgra(const Image& input, ScratchImage& converted)
{
    constexpr auto bgra = DXGI_FORMAT_B8G8R8A8_UNORM;
    if (IsCompressed(input.format)) return Decompress(input, bgra, converted);
    if (input.format == bgra) return converted.InitializeFromImage(input);
    return Convert(input, bgra, TEX_FILTER_FORCE_NON_WIC, 0.5f, converted);
}

void ApplyColorKey(const Image& image, std::uint32_t key)
{
    if (key == 0) return;
    for (size_t y = 0; y < image.height; ++y) {
        auto* row = reinterpret_cast<uint32_t*>(image.pixels + y * image.rowPitch);
        for (size_t x = 0; x < image.width; ++x)
            if (row[x] == key) row[x] = 0;
    }
}

HRESULT CopyCanvas(const Image& input, size_t width, size_t height, ScratchImage& canvas)
{
    const HRESULT result = canvas.Initialize2D(input.format, width, height, 1, 1);
    if (FAILED(result)) return result;
    const Image& image = *canvas.GetImage(0, 0, 0);
    std::memset(image.pixels, 0, image.slicePitch);
    const bool compressed = IsCompressed(input.format);
    const size_t rows = compressed ? (height + 3) / 4 : height;
    const size_t copyRows = (std::min)(rows, compressed ? (input.height + 3) / 4 : input.height);
    if (input.format == DXGI_FORMAT_BC1_UNORM) {
        constexpr uint8_t transparent[] = {0, 0, 255, 255, 255, 255, 255, 255};
        for (size_t y = 0; y < rows; ++y)
            for (size_t x = 0; x < image.rowPitch; x += sizeof(transparent))
                std::memcpy(image.pixels + y * image.rowPitch + x, transparent, sizeof(transparent));
    }
    for (size_t y = 0; y < copyRows; ++y)
        std::memcpy(image.pixels + y * image.rowPitch, input.pixels + y * input.rowPitch,
            (std::min)(input.rowPitch, image.rowPitch));
    return S_OK;
}

HRESULT ConvertLevel(LevelWriter write, void* output, UINT level, const Image& image, DXGI_FORMAT target)
{
    if (target == image.format) return write(output, level, image);
    ScratchImage converted;
    const HRESULT result = IsCompressed(target)
        ? Compress(image, target, TEX_COMPRESS_DEFAULT, 0.5f, converted)
        : Convert(image, target, TEX_FILTER_FORCE_NON_WIC, 0.5f, converted);
    if (FAILED(result)) return result;
    return write(output, level, *converted.GetImage(0, 0, 0));
}
}

UINT DefaultExtent(UINT value)
{
    constexpr UINT maxExtent = 1u << 31;
    if (value > maxExtent)
        return 0;
    UINT rounded = 1;
    while (rounded < value) rounded *= 2;
    return rounded;
}

DXGI_FORMAT DefaultFormat(DXGI_FORMAT source)
{
    switch (source) {
    case DXGI_FORMAT_BC1_UNORM:
    case DXGI_FORMAT_BC2_UNORM:
    case DXGI_FORMAT_B5G5R5A1_UNORM: return source;
    default: return DXGI_FORMAT_B8G8R8A8_UNORM;
    }
}

HRESULT WriteLevels(const ScratchImage& source, Layout layout, Filter filter,
    std::uint32_t colorKey, LevelWriter write, void* output)
{
    const auto& metadata = source.GetMetadata();
    const auto width = layout.width;
    const auto height = layout.height;
    HRESULT result;
    const auto filterMode = filter == Filter::Box ? TEX_FILTER_BOX : TEX_FILTER_POINT;
    const bool sameSize = width == metadata.width && height == metadata.height;
    const auto count = layout.levels;
    const UINT existing = sameSize ? static_cast<UINT>((std::min)(metadata.mipLevels, size_t(count))) : 1;
    ScratchImage canvas;
    for (UINT level = 0; level < existing; ++level) {
        const Image& original = *source.GetImage(level, 0, 0);
        if (sameSize && !colorKey && original.format == layout.format) {
            result = write(output, level, original);
        } else if (!colorKey && filter == Filter::Copy && original.format == layout.format
            && IsCompressed(original.format) && original.width % 4 == 0 && original.height % 4 == 0) {
            // The NPOT source fits on whole blocks. Pad the canvas without
            // re-encoding the original image and introducing block error.
            result = CopyCanvas(original, width, height, canvas);
            if (FAILED(result)) return result;
            result = write(output, level, *canvas.GetImage(0, 0, 0));
        } else {
            ScratchImage pixels;
            result = ToBgra(original, pixels);
            if (FAILED(result)) return result;
            ApplyColorKey(*pixels.GetImage(0, 0, 0), colorKey);
            if (!sameSize) {
                // Wyd uses triangle filtering for a box resize outside a 2:1 reduction.
                const auto resizeMode = width * 2 == original.width && height * 2 == original.height
                    ? TEX_FILTER_BOX : TEX_FILTER_TRIANGLE;
                result = filter == Filter::Copy
                    ? CopyCanvas(*pixels.GetImage(0, 0, 0), width, height, canvas)
                    : Resize(*pixels.GetImage(0, 0, 0), width, height, resizeMode | TEX_FILTER_FORCE_NON_WIC, canvas);
                if (FAILED(result)) return result;
            }
            result = ConvertLevel(write, output, level, *(sameSize ? pixels : canvas).GetImage(0, 0, 0), layout.format);
        }
        if (FAILED(result)) return result;
    }

    if (count > existing) {
        ScratchImage seed;
        const Image* parent = canvas.GetImage(0, 0, 0);
        if (!parent || IsCompressed(parent->format)) {
            result = ToBgra(parent ? *parent : *source.GetImage(existing - 1, 0, 0), seed);
            if (FAILED(result)) return result;
            parent = seed.GetImage(0, 0, 0);
            ApplyColorKey(*parent, colorKey);
        }
        ScratchImage mips;
        result = GenerateMipMaps(*parent, filterMode | TEX_FILTER_FORCE_NON_WIC, count - existing + 1, mips);
        if (FAILED(result)) return result;
        for (UINT level = existing; level < count; ++level) {
            result = ConvertLevel(write, output, level, *mips.GetImage(level - existing + 1, 0, 0), layout.format);
            if (FAILED(result)) return result;
        }
    }
    return S_OK;
}
}
