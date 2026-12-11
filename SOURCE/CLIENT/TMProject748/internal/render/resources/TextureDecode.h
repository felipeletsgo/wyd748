#pragma once

#include <windows.h>
#include <dxgiformat.h>
#include <cstdint>

namespace DirectX {
struct Image;
class ScratchImage;
}

namespace texture_decode {
HRESULT Decode(const void* bytes, UINT size, DirectX::ScratchImage& output);

enum class Filter { Copy, Box };
struct Layout {
    UINT width, height, levels;
    DXGI_FORMAT format;
};

// Round up to a power of two. Return zero if the result does not fit.
UINT DefaultExtent(UINT value);
DXGI_FORMAT DefaultFormat(DXGI_FORMAT source);
using LevelWriter = HRESULT (*)(void*, UINT, const DirectX::Image&);
// The writer consumes a level before this function releases its pixels.
HRESULT WriteLevels(const DirectX::ScratchImage& source, Layout layout, Filter filter,
    std::uint32_t colorKey, LevelWriter write, void* output);
}
