#pragma once

#include "../../platform/windows/RenderMath.h"
#include "TexturedDraw11.h"

namespace legacy_draw_state11 {

constexpr textured_draw11::Cull CullMode(unsigned value)
{
    using textured_draw11::Cull;
    if (value == D3DCULL_CCW) return Cull::CounterClockwise;
    if (value == D3DCULL_CW) return Cull::Clockwise;
    return Cull::None;
}

constexpr textured_draw11::Blend SkinBlend(const unsigned int* state, bool forceBlend = false)
{
    using textured_draw11::Blend;
    if (!forceBlend && state[D3DRS_ALPHABLENDENABLE] != TRUE) return Blend::Opaque;
    const bool sourceAlpha = state[D3DRS_SRCBLEND] == D3DBLEND_SRCALPHA;
    if (state[D3DRS_DESTBLEND] == D3DBLEND_DESTCOLOR) {
        if (sourceAlpha) return Blend::SourceAlphaDestinationColor;
        return state[D3DRS_SRCBLEND] == D3DBLEND_SRCCOLOR ? Blend::SquareColors : Blend::DestinationColor;
    }
    if (state[D3DRS_DESTBLEND] == D3DBLEND_ONE) return sourceAlpha ? Blend::Additive : Blend::AdditiveOne;
    return sourceAlpha ? Blend::Alpha : Blend::Premultiplied;
}

}
