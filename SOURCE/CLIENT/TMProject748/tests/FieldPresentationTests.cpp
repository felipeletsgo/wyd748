#include "../internal/application/FieldPresentation.h"
#include "../internal/platform/windows/DirShowGraph.h"
#include <cassert>

struct Queue
{
    std::vector<long> codes;
    unsigned read{}, freed{};
    HRESULT GetEvent(long* code, LONG_PTR*, LONG_PTR*, int)
    {
        if (read == codes.size()) return E_ABORT;
        *code = codes[read++];
        return S_OK;
    }
    void FreeEventParams(long, LONG_PTR, LONG_PTR) { ++freed; }
};

int main()
{
    using namespace field_presentation;
    struct Effect { unsigned m_dwSWTextureIndex{}; bool m_bHide{}; };
    for (int mask = 0; mask < 4; ++mask)
    {
        Effect a{}, b{};
        Effect* hands[2]{mask & 1 ? &a : nullptr, mask & 2 ? &b : nullptr};
        ApplySwing(hands, 216, true);
        for (auto hand : hands) if (hand) assert(hand->m_dwSWTextureIndex == 216 && hand->m_bHide);
        ApplySwing(hands, 217, false);
        for (auto hand : hands) if (hand) assert(hand->m_dwSWTextureIndex == 217 && !hand->m_bHide);
        constexpr unsigned expected[]{221,221,222,221,223,224,221,224,221,225,221,221,221,221,221};
        for (int z = 0; z < 15; ++z)
        {
            ApplySwing(hands, SwingTexture(z, 0), false);
            for (auto hand : hands) if (hand) assert(hand->m_dwSWTextureIndex == expected[z] && !hand->m_bHide);
        }
    }
    for (int z : {5, 7})
    {
        assert(SwingTexture(z, 287) == 226 && SwingTexture(z, 283) == 227);
        assert(SwingTexture(z, 175) == 228);
    }
    assert(SwingTexture(9, 175) == 228 && SwingTexture(9, 287) == 225);
    for (int x : {26, 27, 30, 31})
    for (int y : {20, 21, 24, 25})
    {
        assert(Footstep(9,x,y)*2+182 == 346 && Footstep(9,x,y)*2+183 == 347);
        assert(Footstep(8,x,y) == (x>=27 && x<=30 && y>=21 && y<=24 ? 83 : 8));
        assert(Footstep(4,x,y) == 4);
    }
    using namespace dirshow_graph;
    bool pending = false;
    for (long terminal : {3,6})
    {
        for (int pos : {0,1,63,64,65})
        {
            Queue q;
            q.codes.assign(66, 1);
            q.codes[pos] = terminal;
            Playback result = Decide(DrainEvents(q), pending);
            assert(q.freed == 64);
            if (pos >= 64)
            {
                assert(result == Playback::Continue);
                result = Decide(DrainEvents(q), pending);
                assert(q.freed == 66);
            }
            assert(result == Playback::Fail && !pending);
        }
    }
    Queue q;
    q.codes.assign(64, 1);
    assert(Decide(DrainEvents(q), pending) == Playback::Continue);
    assert(Decide(DrainEvents(q), pending) == Playback::Loop);
    q.codes.push_back(8);
    assert(Decide(DrainEvents(q), pending) == Playback::Keep && q.freed == 65);
}
