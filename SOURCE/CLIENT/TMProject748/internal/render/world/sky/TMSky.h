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
    static constexpr int StarCount = 120; // 7.48 has 20.
    TMEffectBillBoard m_ebStars[StarCount];
    TMEffectBillBoard m_ebMoon[2];

    // Sun color from Env/Lighting.txt and alpha for the sky state.
    static WydColorValue SunLight(int state);
    // Red, green and blue of the fog for the sky state in the current scene.
    static const unsigned int (&FogColor(int state))[3];
    static const float FogList[12][2];

private:
    unsigned int skyTint_ = 0x00808080;
};
