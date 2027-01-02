#pragma once

#include "../core/EffectTiming.h"
#include "../core/TMEffect.h"

// One screen layer of a wind gust (WYD.exe 7.48, 0x4CD800).
class TMWindGust : public TMEffect
{
public:
    TMWindGust(int index, float size, int texture);

    int IsVisible() override;
    int Render() override;
    int FrameMove(unsigned int dwServerTime) override;

private:
    effect_timing::AgeClock m_ageClock;
    unsigned int m_age = 0;
    int m_index;
    float m_size;
    int m_texture;
};
