#include "pch.h"
#include "ClientSettings.h"
#include "TMSnow.h"
#include "WeatherPresentation.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMUtil.h"
#include "TMObject.h"
#include "../../d3d11/FrameRenderer11.h"

TMSnow::TMSnow(float fScale) : 
	TMEffect(),
	m_vecSnowPosition{}
{
    m_fScale = fScale * 0.05f;
    m_dwOldServerTime = 0;
    m_bShow = m_bVisible = 0;
    m_vertex[0].position = { -0.05f * fScale, -0.05f * fScale, 0.0f };
    m_vertex[1].position = { 0.05f * fScale, -0.05f * fScale, 0.0f };
    m_vertex[2].position = { 0.05f * fScale, 0.05f * fScale, 0.0f };
    m_vertex[3].position = { -0.05f * fScale, 0.05f * fScale, 0.0f };

    m_vertex[0].tu = 0.02f;
    m_vertex[0].tv = 0.02f;
    m_vertex[1].tu = 0.98f;
    m_vertex[1].tv = 0.02f;
    m_vertex[2].tu = 0.98f;
    m_vertex[2].tv = 0.98f;
    m_vertex[3].tu = 0.02f;
    m_vertex[3].tv = 0.98f;
    m_vertex[0].diffuse = 0xAAAAAAAA;
    m_vertex[1].diffuse = 0xAAAAAAAA;
    m_vertex[2].diffuse = 0xAAAAAAAA;
    m_vertex[3].diffuse = 0xAAAAAAAA;

    m_fHalfSize = weather_area::HalfSize(g_ClientSettings.weatherArea);
    m_nFlakes = weather_area::ParticleCount(weather_area::kNativeSnowFlakes, m_fHalfSize,
        weather_area::kMaxSnowFlakes);
    for (int i = 0; i < m_nFlakes; ++i)
    {
        m_vecSnowPosition[i].x = weather_area::RandomOffset(m_fHalfSize, rand());
        m_vecSnowPosition[i].z = weather_area::RandomOffset(m_fHalfSize, rand());
        m_vecSnowPosition[i].y = (float)(rand() % 10);
        m_fSpeed[i] = (float)(rand() % 3) * 0.039999999f;
        if (m_fSpeed[i] == 0.0f)
            m_fSpeed[i] = 0.23999999f;
    }
}

TMSnow::~TMSnow()
{
    StopAmbientSound();
}

void TMSnow::StopAmbientSound()
{
    // Heavy snow adds geometry, not a second owner of the same looping sound.
    if (weather_presentation::OwnsSnowSound(m_fScale) && g_pSoundManager)
        g_pSoundManager->StopSound(113);
}

void TMSnow::SetActive(bool active)
{
    weather_presentation::SetActive(*this, active);
    if (!active)
        StopAmbientSound();
}

int TMSnow::Render()
{
    if (!m_bShow || !m_bVisible || IdleHidesAmbient() || g_bHideBackground == 1 || g_bHideEffect == 1)
    {
        StopAmbientSound();
        return 1;
    }

    if (weather_presentation::OwnsSnowSound(m_fScale))
        GetSoundAndPlayIfNot(113, 0, 0);


    TMVector2 vecCam{ 0.0f, 0.0f };
    auto* pObj = g_pObjectManager->m_pCamera->GetFocusedObject();
    if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELECT_SERVER)
    {
        vecCam.x = g_pObjectManager->m_pCamera->m_cameraPos.x - 0.5f;
        vecCam.y = g_pObjectManager->m_pCamera->m_cameraPos.z + 4.5f;
    }
    else if (pObj)
    {
        vecCam.x = pObj->m_vecPosition.x;
        vecCam.y = pObj->m_vecPosition.y;
    }
    else
    {
        vecCam.x = g_pObjectManager->m_pCamera->m_vecCamPos.x + 2.5f;
        vecCam.y = g_pObjectManager->m_pCamera->m_vecCamPos.y + 2.5f;
    }

    TMVector3 vecPosXAxis{ g_pDevice->m_matView._11, g_pDevice->m_matView._21, g_pDevice->m_matView._31 };
    TMVector3 vecPosYAxis{ g_pDevice->m_matView._12, g_pDevice->m_matView._22, g_pDevice->m_matView._32 };
    TMVector3 vecNegXAxis{ -vecPosXAxis.x, -vecPosXAxis.y, -vecPosXAxis.z };
    TMVector3 vecNegYAxis{ -vecPosYAxis.x, -vecPosYAxis.y, -vecPosYAxis.z };

    m_vertex[0].position = (vecNegXAxis + vecPosYAxis) * m_fScale;
    m_vertex[1].position = (vecPosXAxis + vecPosYAxis) * m_fScale;
    m_vertex[2].position = (vecPosXAxis + vecNegYAxis) * m_fScale;
    m_vertex[3].position = (vecNegXAxis + vecNegYAxis) * m_fScale;

    float fCamHeight = 0.0f;
    if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELECT_SERVER)
        fCamHeight = g_pObjectManager->m_pCamera->m_cameraPos.y - 2.0f;
    else if (pObj)
        fCamHeight = pObj->m_fHeight;

    // All visible flakes go out in one triangle list in world space.
    int quads = 0;
    for (int i = 0; i < m_nFlakes; ++i)
    {
        int nX4 = weather_area::AttributeCell(m_vecSnowPosition[i].x);
        int nY4 = weather_area::AttributeCell(m_vecSnowPosition[i].z);

        int bValue = g_pAttribute[nY4][nX4];
        if (!(bValue & 8))
        {
            char cCol = (char)((m_vecSnowPosition[i].y - fCamHeight) * 24.0f);
            if (m_vecSnowPosition[i].y > (fCamHeight + 7.0f))
                cCol = -86;
            if (fCamHeight > m_vecSnowPosition[i].y)
                cCol = 0;

            m_vertex[0].diffuse = (unsigned char)cCol | ((unsigned char)cCol << 8) | ((unsigned char)cCol << 16) | ((unsigned char)cCol << 24);
            m_vertex[3].diffuse = m_vertex[0].diffuse;
            m_vertex[2].diffuse = m_vertex[3].diffuse;
            m_vertex[1].diffuse = m_vertex[2].diffuse;

            weather_area::AppendQuad(m_batch, quads++, m_vertex,
                m_vecSnowPosition[i].x, m_vecSnowPosition[i].y, m_vecSnowPosition[i].z);
        }
    }
    if (quads > 0)
    {
        WydMATRIX matIdentity{};
        WydMatrixIdentity(&matIdentity);
        using namespace textured_draw11;
        const auto cullState = g_pDevice->m_dwRenderStateList[D3DRS_CULLMODE];
        const auto cull = cullState == D3DCULL_CCW ? Cull::CounterClockwise :
            cullState == D3DCULL_CW ? Cull::Clockwise : Cull::None;
        if (auto* renderer = g_pDevice->NativeFrame())
            renderer->DrawEffectStream(m_batch, quads * 6, nullptr, 0, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST,
                2, matIdentity, {Blend::Additive, cull, true}, *g_pDevice);
    }

    return 1;
}

int TMSnow::FrameMove(unsigned int dwServerTime)
{
    if (!m_bShow || !m_bVisible)
    {
        m_dwOldServerTime = 0;
        return 1;
    }

    float fElapsedTime = static_cast<float>(weather_presentation::Elapsed(dwServerTime, m_dwOldServerTime)) * 0.02f;

    TMVector2 vecCam{};
    auto pObj = g_pObjectManager->m_pCamera->GetFocusedObject();
    if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELECT_SERVER)
    {
        vecCam.x = g_pObjectManager->m_pCamera->m_cameraPos.x - 0.5f;
        vecCam.y = g_pObjectManager->m_pCamera->m_cameraPos.z + 4.5f;
    }
    else if (pObj)
    {
        vecCam.x = pObj->m_vecPosition.x;
        vecCam.y = pObj->m_vecPosition.y;
    }
    else
    {
        vecCam.x = g_pObjectManager->m_pCamera->m_vecCamPos.x + 2.5f;
        vecCam.y = g_pObjectManager->m_pCamera->m_vecCamPos.y + 2.5f;
    }

    float fCamHeight = 0.0f;
    if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELECT_SERVER)
        fCamHeight = g_pObjectManager->m_pCamera->m_cameraPos.y - 2.0f;
    else if (pObj)
        fCamHeight = pObj->m_fHeight;

    for (int i = 0; i < m_nFlakes; ++i)
    {
        float fSin = sinf(((((float)i * 2.0f) / (float)m_nFlakes) * WydToRadian(180)) * 2.0f);
        if (m_vecSnowPosition[i].y > fCamHeight)
        {
            m_vecSnowPosition[i].y = m_vecSnowPosition[i].y - (m_fSpeed[i] * fElapsedTime);
            m_vecSnowPosition[i].x = (fSin * 0.0099999998f) + m_vecSnowPosition[i].x;
        }
        else
        {
            // The native respawn "4 - (rand() % 32) / 3" covers -6.33..4;
            // spread the flakes evenly over the configured area instead.
            m_vecSnowPosition[i].y = (fCamHeight + 7.0f) + ((float)(rand() % 10) * 0.5f);
            m_vecSnowPosition[i].x = weather_area::RandomOffset(m_fHalfSize, rand()) + vecCam.x;
            m_vecSnowPosition[i].z = weather_area::RandomOffset(m_fHalfSize, rand()) + vecCam.y;
        }
    }

    m_dwOldServerTime = dwServerTime;
    return 1;
}
