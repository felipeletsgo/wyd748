#pragma once

#include "TMObject.h"
#include "TMEffectBillBoard.h"

class TMMesh;
class TMSky : public TMObject
{
public:
    TMSky();
    ~TMSky();

    int Render() override;
    int FrameMove(unsigned int dwServerTime) override;
    void SetWeatherState(int nState);

public:
    int m_nTextureIndex;
    int m_nState;
    unsigned int m_dwStartTime;
    unsigned int m_dwChangeTime;
    TMEffectBillBoard m_ebStars[20];
    TMEffectBillBoard m_ebMoon[2];
    unsigned int m_dwR[4];
    unsigned int m_dwG[4];
    unsigned int m_dwB[4];

    // Sun color from Env/Lighting.txt and alpha for the sky state.
    static WydColorValue SunLight(int state);
    static const float FogList[12][2];

private:
    unsigned int skyTint_ = 0x00808080;
};
