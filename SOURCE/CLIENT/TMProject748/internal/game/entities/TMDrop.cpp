#include "pch.h"
#include "TMDrop.h"
#include "TMCamera.h"
#include "TMObject.h"
#include "TMEffectBillBoard2.h"
#include "TMGlobal.h"
#include "../../render/effects/core/EffectTiming.h"
#include "../../render/d3d11/FrameRenderer11.h"

TMDrop::TMDrop(TMVector2 vec)
{
    m_vertex[0].position = { -0.015f, -0.30000001f, 0.0f };
    m_vertex[1].position = { 0.015f, -0.30000001f, 0.0f };
    m_vertex[2].position = { 0.015f, 0.30000001f, 0.0f };
    m_vertex[3].position = { -0.015f, 0.30000001f, 0.0f };
    m_vertex[0].tu = 0.02f;
    m_vertex[0].tv = 0.02f;
    m_vertex[1].tu = 0.98000002f;
    m_vertex[1].tv = 0.02f;
    m_vertex[2].tu = 0.98000002f;
    m_vertex[2].tv = 0.98000002f;
    m_vertex[3].tu = 0.02f;
    m_vertex[3].tv = 0.98000002f;
    m_vertex[0].diffuse = 0x33333333;
    m_vertex[1].diffuse = 0x33333333;
    m_vertex[2].diffuse = 0x33333333;
    m_vertex[3].diffuse = 0x33333333;
    m_vecPos = vec;

    for (int i = 0; i < 10; ++i)
    {
        m_vecDropPosition[i].x = (m_vecPos.x + 1.0f) - ((float)(rand() % 5) / 4.0f);
        m_vecDropPosition[i].z = m_vecPos.y - ((float)(rand() % 5) / 4.0f);
        m_vecDropPosition[i].y = (float)(rand() % 10);

        m_fSpeed[i] = (float)(rand() % 3) * 0.079999998f;

        if (m_fSpeed[i] == 0.0f)
            m_fSpeed[i] = 0.23999999f;
    }
}

TMDrop::~TMDrop()
{
}

int TMDrop::Render()
{
    auto* renderer = g_pDevice->NativeFrame();
    if (!renderer)
        return 1;
    const FrameRenderer11::EffectStyle style{textured_draw11::Blend::Additive,
        textured_draw11::Cull::None, true};

    for (int i = 0; i < 10; ++i)
    {
        WydMatrixTranslation(&m_matEffect, m_vecDropPosition[i].x, m_vecDropPosition[i].y, m_vecDropPosition[i].z);
        renderer->DrawEffectQuad(m_vertex, 9, m_matEffect, style, *g_pDevice);
    }

    return 1;
}

int TMDrop::FrameMove(unsigned int dwServerTime)
{
    if (!m_bVisible)
    {
        m_previousVisibleTick.reset();
        return 1;
    }

    constexpr unsigned int maxStepMs = 100;
    const unsigned int elapsed = m_previousVisibleTick
        ? (std::min)(effect_timing::ClampedAge(dwServerTime, *m_previousVisibleTick), maxStepMs)
        : 0u;
    m_previousVisibleTick = dwServerTime;
    const float fElapsedTime = static_cast<float>(elapsed) * 0.1f;

    for (int i = 0; i < 10; ++i)
    {
        if (m_vecDropPosition[i].y <= 0.0f)
        {
            if (!(rand() % 5))
            {
                auto pEffect = new TMEffectBillBoard2(10, 700, 0.0099999998f, 0.0099999998f, 0.0099999998f, 0.00079999998f, 0);

                if (pEffect != nullptr)
                {
                    pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                    pEffect->m_vecPosition.x = m_vecDropPosition[i].x;
                    pEffect->m_vecPosition.z = m_vecDropPosition[i].z;

                    TMVector2 vec{ pEffect->m_vecPosition.x, pEffect->m_vecPosition.z };

                    float fHeight = (float)g_pCurrentScene->GroundGetMask(vec);
                    if (fHeight == 127.0f)
                        fHeight = 0.0f;

                    if (g_pCurrentScene->GroundIsInWater({ pEffect->m_vecPosition.x, pEffect->m_vecPosition.z }, -100.0f, &fHeight) == 1)
                        fHeight += 0.25f;

                    pEffect->m_vecPosition.y = (fHeight * 0.1f) + 0.25f;
                    g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);

                    // Same focus guard as the respawn position below.
                    TMObject* pFocused = g_pObjectManager->m_pCamera->GetFocusedObject();
                    float fDis = pFocused ? pFocused->m_vecPosition.DistanceFrom(vec) : 4.0f;

                    if (fDis < 4.0f && g_pSoundManager != nullptr)
                    {
                        auto pSoundData = g_pSoundManager->GetSoundData(8);

                        if (pSoundData)
                            pSoundData->Play(0, 0);
                    }
                }
            }
            TMObject* pObj = g_pObjectManager->m_pCamera->GetFocusedObject();

            if (pObj != nullptr)
            {
                m_vecDropPosition[i].y = pObj->m_fHeight + 10.0f;
                m_vecDropPosition[i].x = (m_vecPos.x + 1.0f) - ((float)(rand() % 5) / 4.0f);
                m_vecDropPosition[i].z = m_vecPos.y - ((float)(rand() % 5) / 4.0f);
            }
        }
        else
        {
            m_vecDropPosition[i].y -= ((m_fSpeed[i] * fElapsedTime) * 0.5f);
        }
    }
    return 1;
}
