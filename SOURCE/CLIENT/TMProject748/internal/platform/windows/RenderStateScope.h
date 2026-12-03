#pragma once

#include "RenderMath.h"

template<D3DRENDERSTATETYPE... Slots>
class ScopedRenderState
{
public:
    template<std::size_t Size>
    explicit ScopedRenderState(unsigned int (&state)[Size])
        : state_(state), saved_{state[Slots]...}
    {
        static_assert(((Slots < Size) && ...));
    }

    ~ScopedRenderState()
    {
        std::size_t index = 0;
        ((state_[Slots] = saved_[index++]), ...);
    }

    ScopedRenderState(const ScopedRenderState&) = delete;
    ScopedRenderState& operator=(const ScopedRenderState&) = delete;

private:
    unsigned int* state_;
    unsigned int saved_[sizeof...(Slots)];
};

using ScopedSkinRenderState = ScopedRenderState<D3DRS_ALPHABLENDENABLE,
    D3DRS_SRCBLEND, D3DRS_DESTBLEND, D3DRS_ALPHAFUNC, D3DRS_ALPHAREF,
    D3DRS_ALPHATESTENABLE, D3DRS_ZWRITEENABLE, D3DRS_FOGENABLE, D3DRS_FOGVERTEXMODE>;
