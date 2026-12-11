#include "pch.h"
#include "CameraZoom.h"
#include "LightingProfile.h"
#include "TMMesh.h"
#include "TMSky.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "MeshManager.h"
#include "TMSun.h"
#include "TMObject.h"
#include "TMObjectContainer.h"
#include "TMLight.h"
#include "../../d3d11/FrameRenderer11.h"

namespace {
TMMesh* LoadSkyMesh(unsigned int index)
{
    return g_pMeshManager->GetCommonMeshData(index, 1, 3_min);
}

bool ShowsStarsAndMoon(int state, int baseTexture, int nextTexture)
{
    if (baseTexture == 68 || nextTexture == 68)
        return false;
    return state == 3 || state == 13 || (state == 10 && nextTexture == 67);
}
}

const float TMSky::FogList[12][2] =
{
  {  14.0,  34.0 },
  {  25.0,  34.0 },
  {  55.0,  70.0 },
  {  25.0,  34.0 },
  {  14.0,  23.0 },
  {  14.0,  22.0 },
  {  16.0,  34.0 },
  {  16.0,  34.0 },
  {  39.0,  70.0 },
  {  19.0,  30.0 },
  {  19.0,  30.0 },
  {  19.0,  70.0 }
};

TMSky::TMSky()
{
    m_dwObjType = 1;
    m_fHeight = -5.0f;
    m_nTextureIndex = 0;
    m_fScale = 0.5f;
    m_fAngle = WydToRadian(180);
    m_dwStartTime = 0;
    m_nState = 0;
    m_dwChangeTime = 2000;

    // Sky and fog colors per sky state come from Env/Lighting.txt.
    for (int state = 0; state < 4; ++state)
    {
        m_dwR[state] = g_LightingProfile.sky[state][0];
        m_dwG[state] = g_LightingProfile.sky[state][1];
        m_dwB[state] = g_LightingProfile.sky[state][2];
    }

    unsigned int dwColortemp[5]{ 0xFFFFFFFF, 0xFF8888AA, 0xFFFF9955, 0xFFFFFFAA, 0xFFAAFFAA };
    for (int i = 0; i < 20; ++i)
    {
        m_ebStars[i].m_nTextureIndex = 56;
        m_ebStars[i].m_dwLifeTime = 0;
        m_ebStars[i].m_vecScale.x = 0.1f;
        m_ebStars[i].m_vecScale.y = 0.1f;
        m_ebStars[i].m_vecScale.z = 0.1f;
        m_ebStars[i].m_vecPosition.x = (float)(rand() % 12000 - 6000) * 0.003f;
        m_ebStars[i].m_vecPosition.z = (float)(rand() % 12000 - 6000) * 0.003f;

        m_ebStars[i].m_vecPosition.y = (0.5f -
            (sqrtf((m_ebStars[i].m_vecPosition.x * m_ebStars[i].m_vecPosition.x) + (m_ebStars[i].m_vecPosition.z * m_ebStars[i].m_vecPosition.z)) / 50.0f) 
            * 20.0f);

        m_ebStars[i].SetColor(dwColortemp[i % 5]);
        m_ebStars[i].m_fBaseAlpha = 0.03f;

        if (i % 2)
            m_ebStars[i].m_nFade = 0;
        else
            m_ebStars[i].m_nFade = 2;

        m_ebStars[i].m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    }

    m_ebMoon[0].m_nTextureIndex = 214;
    m_ebMoon[1].m_nTextureIndex = 2;

    m_ebMoon[0].m_vecPosition = TMVector3(-1.0f, 0.5f, 0.3f) * 15.0f;
    m_ebMoon[1].m_vecPosition = TMVector3(-1.0f, 0.5f, 0.3f) * 15.0f;

    m_ebMoon[0].m_dwLifeTime = 0;
    m_ebMoon[1].m_dwLifeTime = 0;
    m_ebMoon[0].m_vecScale.x = 5.0f;
    m_ebMoon[0].m_vecScale.y = 5.0f;
    m_ebMoon[0].m_vecScale.z = 5.0f;
    m_ebMoon[1].m_vecScale.x = 12.0f;
    m_ebMoon[1].m_vecScale.y = 12.0f;
    m_ebMoon[1].m_vecScale.z = 12.0f;
    m_ebMoon[0].SetColor(0xFFFFFFFF);
    m_ebMoon[1].SetColor(0x00554433);
    m_ebMoon[0].m_nFade = 0;
    m_ebMoon[1].m_nFade = 0;
    m_ebMoon[0].m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
    m_ebMoon[1].m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
}

TMSky::~TMSky()
{
}

int TMSky::Render()
{
    if (g_bHideBackground)
        return 0;

    if ((RenderDevice::m_bDungeon == 0 || RenderDevice::m_bDungeon == 3 || RenderDevice::m_bDungeon == 4) && 
        g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_SELCHAR)
    {
       TMCamera* pCam = g_pObjectManager->m_pCamera;

       TMVector3 vecCam = pCam->m_cameraPos;        
       WydMATRIX mat;
       WydMATRIX matPosition;
       WydMATRIX matScale;

       WydMatrixTranslation(&matPosition, vecCam.x, m_fHeight + 1.0f, vecCam.z);
       WydMatrixRotationYawPitchRoll(&mat, m_fAngle, -WydToRadian(90), 0);
       WydMatrixScaling(&matScale, m_fScale, m_fScale * 0.5f, m_fScale);
       WydMatrixMultiply(&mat, &g_pDevice->m_matWorld, &mat);
       WydMatrixMultiply(&mat, &mat, &matScale);
       WydMatrixMultiply(&mat, &mat, &matPosition);

       TMMesh* pMesh = LoadSkyMesh(m_dwObjType);
       if (pMesh == nullptr)
           return 0;
       if (auto* renderer = g_pDevice->NativeFrame())
           renderer->DrawSky(*pMesh, mat, m_nState / 10 ? m_nTextureIndex : -1, skyTint_, *g_pDevice);

       if (ShowsStarsAndMoon(m_nState, pMesh->m_nTextureIndex[0], m_nTextureIndex))
       {
           for (int i = 0; i < 20; ++i)
               m_ebStars[i].Render();
           m_ebMoon[0].Render();
           m_ebMoon[1].Render();
       }
    }
    else
    {
        return 0;
    }

    return 1;
}

int TMSky::FrameMove(unsigned int dwServerTime)
{
    if (g_bHideBackground)
    {
       g_pDevice->m_dwClearColor = 0;
        return 0;
    }

    TMMesh* pMesh = LoadSkyMesh(m_dwObjType);
    if (g_pCurrentScene->m_pSun != nullptr)
    {
        g_pCurrentScene->m_pSun->m_bHide = m_nState && m_nState < 10 ? 1 : 0;
        // The sun state is still updated without a mesh; the mesh is read only
        // when present (A24-S1 hardening; the loader normally keeps a mesh).
        if (m_nTextureIndex == 68 || (pMesh != nullptr && pMesh->m_nTextureIndex[0] == 68))
            g_pCurrentScene->m_pSun->m_bHide = 1;
    }

    if (pMesh == nullptr)
        return 0;


    g_ClipFar = 70.0f;
    unsigned int dwAlpha = 0x00808080;

    if (RenderDevice::m_bDungeon == 1)
    {
        const auto* focus = g_pObjectManager->m_pCamera->m_pFocusedObject;
        const TMVector2 position = focus ? focus->m_vecPosition : TMVector2(0.0f, 0.0f);
        const int cellX = static_cast<int>(position.x) >> 7;
        const int cellY = static_cast<int>(position.y) >> 7;

        if (cellX >= 17 && cellX <= 19 && cellY >= 30)
        {
            g_pDevice->m_colorLight.r = 1.0f;
            g_pDevice->m_colorLight.g = 0.8f;
            g_pDevice->m_colorLight.b = 0.8f;
            if (cellX != 18 || cellY != 30)
            {
                g_pDevice->m_fFogStart = TMSky::FogList[0][0];
                g_pDevice->m_fFogEnd = TMSky::FogList[0][1];
            }
            else
            {
                g_pDevice->m_fFogStart = TMSky::FogList[1][0];
                g_pDevice->m_fFogEnd = TMSky::FogList[1][1];
            }
            g_pDevice->m_colorBackLight.r = 0.3f;
            g_pDevice->m_colorBackLight.g = 0.0;
            g_pDevice->m_colorBackLight.b = 0.0;
            g_pDevice->m_colorLight.a = 1.0f;
            g_pDevice->m_dwClearColor = 0x160000;
        }
        else if (cellX == 31 && cellY == 31)
        {
            g_pDevice->m_colorLight.r = 1.0f;
            g_pDevice->m_colorLight.g = 1.0f;
            g_pDevice->m_colorLight.b = 1.0f;
            g_pDevice->m_fFogStart = TMSky::FogList[2][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[2][1];
            g_pDevice->m_colorBackLight.r = 0.6f;
            g_pDevice->m_colorBackLight.g = 0.6f;
            g_pDevice->m_colorBackLight.b = 0.6f;
            g_pDevice->m_colorLight.a = 1.0f;
        }
        else if (cellX >= 28 && cellX <= 30 && cellY >= 27 && cellY <= 28)
        {
            g_pDevice->m_colorLight.r = 0.89f;
            g_pDevice->m_colorLight.g = 0.89f;
            g_pDevice->m_colorLight.b = 0.89f;
            g_pDevice->m_fFogStart = TMSky::FogList[3][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[3][1];
            g_pDevice->m_colorBackLight.r = 0.0f;
            g_pDevice->m_colorBackLight.g = 0.0f;
            g_pDevice->m_colorBackLight.b = 0.0f;
            g_pDevice->m_colorLight.a = 1.0f;
            g_pDevice->m_dwClearColor = 0;
        }
        else
        {
            g_pDevice->m_colorLight.r = 1.0f;
            g_pDevice->m_colorLight.g = 1.0f;
            g_pDevice->m_colorLight.b = 1.0f;
            g_pDevice->m_colorLight.a = 1.0f;
            g_pDevice->m_colorBackLight.r = 0.4f;
            g_pDevice->m_colorBackLight.g = 0.4f;
            g_pDevice->m_colorBackLight.b = 0.4f;
            g_pDevice->m_dwClearColor = 0;
            g_pDevice->m_fFogStart = TMSky::FogList[4][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[4][1];
        }

        if (g_pCurrentScene->m_pSun != nullptr)
            g_pCurrentScene->m_pSun->m_bHide = 1;
    }
    else if (RenderDevice::m_bDungeon == 2)
    {
        g_pDevice->m_dwClearColor = 0;
        g_pDevice->m_fFogStart = TMSky::FogList[5][0];
        g_pDevice->m_fFogEnd = TMSky::FogList[5][1];
        if (g_pCurrentScene->m_pSun != nullptr)
            g_pCurrentScene->m_pSun->m_bHide = 1;

        // Without a camera focus the region light is skipped (C-23, ENTA-R5).
        const auto pFocus = g_pObjectManager->m_pCamera->m_pFocusedObject;
        const TMVector2 vec = pFocus ? pFocus->m_vecPosition : TMVector2(0.0f, 0.0f);

        if (pFocus && ((int)vec.x >> 7 == 13 || (int)vec.x >> 7 == 14) &&
            (int)vec.y >> 7 == 28)
        {
            g_pDevice->m_colorLight.r = 0.8f;
            g_pDevice->m_colorLight.g = 0.8f;
            g_pDevice->m_colorLight.b = 0.8f;
            g_pDevice->m_fFogStart = TMSky::FogList[6][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[6][1];
            g_pDevice->m_colorBackLight.r = 0.6f;
            g_pDevice->m_colorBackLight.g = 0.6f;
            g_pDevice->m_colorBackLight.b = 0.6f;
            g_pDevice->m_colorLight.a = 1.0f;
        }
        else
        {
            g_pDevice->m_colorLight.r = 1.0f;
            g_pDevice->m_colorLight.g = 1.0f;
            g_pDevice->m_colorLight.b = 1.0f;
            g_pDevice->m_colorLight.a = 1.0f;
            g_pDevice->m_colorBackLight.r = 0.2f;
            g_pDevice->m_colorBackLight.g = 0.3f;
            g_pDevice->m_colorBackLight.b = 0.2f;
        }
    }
    else if (RenderDevice::m_bDungeon == 5)
    {
        g_pDevice->m_colorLight.r = 1.0f;
        g_pDevice->m_colorLight.g = 1.0f;
        g_pDevice->m_colorLight.b = 1.0f;
        g_pDevice->m_colorLight.a = 1.0f;
        g_pDevice->m_colorBackLight.r = 0.4f;
        g_pDevice->m_colorBackLight.g = 0.4f;
        g_pDevice->m_colorBackLight.b = 0.4f;
        g_pDevice->m_dwClearColor = 0;
        g_pDevice->m_fFogStart = TMSky::FogList[4][0];
        g_pDevice->m_fFogEnd = TMSky::FogList[4][1];
    }
    else
    {
        // Open-field fill light (Env/Lighting.txt).
        g_pDevice->m_colorBackLight.r = g_LightingProfile.fill.r;
        g_pDevice->m_colorBackLight.g = g_LightingProfile.fill.g;
        g_pDevice->m_colorBackLight.b = g_LightingProfile.fill.b;
        if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELECT_SERVER)
        {
            g_pDevice->m_fFogStart = TMSky::FogList[9][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[9][1];
        }
        else if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)
        {
            g_pDevice->m_fFogStart = TMSky::FogList[11][0];
            g_pDevice->m_fFogEnd = TMSky::FogList[11][1];
            g_pDevice->m_bFog = 0;
        }
        else
        {
            // Without a camera focus the open-field profile applies (C-23, ENTA-R5).
            TMVector2 vec(0.0f, 0.0f);
            const auto pFocus = g_pObjectManager->m_pCamera->m_pFocusedObject;
            if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && pFocus)
                vec = pFocus->m_vecPosition;

            if ((int)vec.x >> 7 > 26 && (int)vec.x >> 7 < 31 &&
                (int)vec.y >> 7 > 20 && (int)vec.y >> 7 < 25)
            {
                g_pDevice->m_colorLight.r = 1.0f;
                g_pDevice->m_colorLight.g = 1.0f;
                g_pDevice->m_colorLight.b = 1.0f;
                g_pDevice->m_fFogStart = TMSky::FogList[8][0];
                g_pDevice->m_fFogEnd = TMSky::FogList[8][1];
                g_pDevice->m_colorBackLight.r = 0.6f;
                g_pDevice->m_colorBackLight.g = 0.6f;
                g_pDevice->m_colorBackLight.b = 0.6f;
                g_pDevice->m_colorLight.a = 1.0f;
                m_fScale = 0.89f;
                g_ClipFar = 90.0f;
                g_pDevice->m_dwClearColor = 0xFFFFFFFF;
                if (((int)vec.x >> 7 == 29 || (int)vec.x >> 7 == 30) &&
                    (int)vec.y >> 7 == 22 && g_pCurrentScene->m_pSun != nullptr)
                {
                    g_pCurrentScene->m_pSun->m_bHide = 1;
                }
            }
            else
            {
                g_pDevice->m_fFogStart = TMSky::FogList[7][0];
                g_pDevice->m_fFogEnd = TMSky::FogList[7][1];
                m_fScale = 0.5f;
                if (g_pObjectManager->m_pCamera->m_fVerticalAngle <= -0.5f)
                {
                    if ((int)g_pDevice->m_fFogEnd == 24)
                        g_pDevice->m_fFogEnd = 24.0f;
                    else
                        g_pDevice->m_fFogEnd = 24.0f - ((24.0f - g_pDevice->m_fFogEnd) * 0.89f);
                }
                else if ((int)g_pDevice->m_fFogEnd == 34)
                {
                    g_pDevice->m_fFogEnd = 34.0f;
                }
                else
                {
                    g_pDevice->m_fFogEnd = 34.0f - ((34.0f - g_pDevice->m_fFogEnd) * 0.89f);
                }

                if (!RenderDevice::m_bDungeon && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD &&
                    !g_pObjectManager->m_pCamera->m_bInWater)
                {
                    g_pDevice->m_fFogStart += camera_zoom::OutdoorFogStartExtension;
                    g_pDevice->m_fFogEnd += camera_zoom::OutdoorFogEndExtension;
                    g_ClipFar = camera_zoom::OutdoorFarClip;
                }
            }
        }

        g_pDevice->m_fFogStart = g_pDevice->m_fFogStart + 5.0f;
        g_pDevice->m_fFogEnd = g_pDevice->m_fFogEnd + 5.0f;
        if (m_nState / 10 == 1)
        {
            unsigned int dwElapsed = g_pTimerManager->GetServerTime() - m_dwStartTime;
            if (dwElapsed >= m_dwChangeTime)
            {
                SetWeatherState(m_nState % 10);
                g_pDevice->m_colorLight = SunLight(m_nState % 10);
            }
            else
            {
                float fProgress = (float)dwElapsed / (float)m_dwChangeTime;
                dwAlpha = 0x888888 | ((unsigned int)(float)(fProgress * 255.0f) << 24);
                if (m_nState == 13)
                {
                    unsigned int dwMoon = 0xFFFFFF | ((unsigned int)(float)(fProgress * 255.0f) << 24);
                    m_ebMoon[0].SetColor(dwMoon);
                }
                else if (m_nState == 10 && m_nTextureIndex == 67)
                {
                    unsigned int dwMoon = 0xFFFFFF | ((unsigned int)(float)((1.0f - fProgress) * 255.0f) << 24);
                    m_ebMoon[0].SetColor(dwMoon);

                    if (g_pCurrentScene->m_pSun != nullptr)
                        g_pCurrentScene->m_pSun->m_fDefSize = fProgress;
                }
                else if (m_nState > 10 && (m_nTextureIndex == 68 || m_nTextureIndex == 69) && g_pCurrentScene->m_pSun != nullptr)
                    g_pCurrentScene->m_pSun->m_fDefSize = 1.0f - fProgress;
                
                // Native FUN_005484d1 blends the previous sky texture (mesh) into
                // the next one, both indexed by texture - 67 (0x43). A mesh reloaded
                // by the cache returns its file texture, so the index is clamped to
                // the four sky states instead of reading past the tables.
                const int from = SkyStateIndex(pMesh->m_nTextureIndex[0]);
                const int to = SkyStateIndex(m_nTextureIndex);
                const float fKeep = 1.0f - fProgress;
                unsigned int dwR = static_cast<unsigned int>((unsigned char)((float)m_dwR[from] * fKeep) +
                    (float)((float)m_dwR[to] * fProgress));
                unsigned int dwG = static_cast<unsigned int>((unsigned char)((float)m_dwG[from] * fKeep) +
                    (float)((float)m_dwG[to] * fProgress));
                unsigned int dwB = static_cast<unsigned int>((unsigned char)((float)m_dwB[from] * fKeep) +
                    (float)((float)m_dwB[to] * fProgress));

                g_pDevice->m_dwClearColor = dwB | (dwG << 8) | (dwR << 16);

                // Blend the same Env/Lighting.txt colors the settled state uses,
                // so the light does not jump when the transition ends.
                const WydColorValue lightFrom = SunLight(from);
                const WydColorValue lightTo = SunLight(to);
                g_pDevice->m_colorLight.r = fKeep * lightFrom.r + lightTo.r * fProgress;
                g_pDevice->m_colorLight.g = fKeep * lightFrom.g + lightTo.g * fProgress;
                g_pDevice->m_colorLight.b = fKeep * lightFrom.b + lightTo.b * fProgress;
            }
        }
        else
        {
            SetWeatherState(m_nState % 10);
            g_pDevice->m_colorLight = SunLight(m_nState % 10);
        }
    }

    if (g_pObjectManager->m_pCamera->m_bInWater)
    {
        g_pDevice->m_fFogStart = 1.0f;
        g_pDevice->m_fFogEnd = 10.0f;

        if (m_nState == 0|| RenderDevice::m_bDungeon == 1 || RenderDevice::m_bDungeon == 2)
            g_pDevice->m_dwClearColor = 0xFF335599;        
        else if(m_nState == 1)
            g_pDevice->m_dwClearColor = 0xFF333333;
        else if(m_nState == 2)
            g_pDevice->m_dwClearColor = 0xFF441100;
        else if(m_nState == 3)
            g_pDevice->m_dwClearColor = 0xFF222222;
    }

    if (m_nState != 0 && m_nState != 2 && m_nState != 12)
    {
        for (int i = 0; i < 2; ++i)
        {
            TMObjectContainer* pContainer = g_pCurrentScene->m_pObjectContainerList[i];
            if (pContainer != nullptr)
            {
                int nLightIndex = pContainer->m_nLightIndex;
                for (int j = 0; j < nLightIndex; ++j)
                    pContainer->m_pLightContainer[j]->m_bEnable = 1;
            }
        }
    }
    else
    {
        for (int i = 0; i < 2; ++i)
        {
            TMObjectContainer* pContainer = g_pCurrentScene->m_pObjectContainerList[i];
            if (pContainer != nullptr)
            {
                int nLightIndex = pContainer->m_nLightIndex;
                for (int j = 0; j < nLightIndex; ++j)
                    pContainer->m_pLightContainer[j]->m_bEnable = 0;
            }
        }
    }

    skyTint_ = dwAlpha;

    if (ShowsStarsAndMoon(m_nState, pMesh->m_nTextureIndex[0], m_nTextureIndex))
    {
        TMVector3 vecTemp; 
        TMVector3 vecCam = g_pObjectManager->m_pCamera->GetCameraPos();
        for (int m = 0; m < 20; ++m)
        {
            vecTemp = m_ebStars[m].m_vecPosition;
            m_ebStars[m].m_vecPosition.x = m_ebStars[m].m_vecPosition.x + vecCam.x;
            m_ebStars[m].m_vecPosition.y = m_ebStars[m].m_vecPosition.y + vecCam.y;
            m_ebStars[m].m_vecPosition.z = m_ebStars[m].m_vecPosition.z + vecCam.z;
            m_ebStars[m].FrameMove(dwServerTime);
            m_ebStars[m].m_vecPosition = vecTemp;
        }

        vecTemp = m_ebMoon[0].m_vecPosition;
        m_ebMoon[0].m_vecPosition.x = m_ebMoon[0].m_vecPosition.x + vecCam.x;
        m_ebMoon[0].m_vecPosition.y = m_ebMoon[0].m_vecPosition.y + vecCam.y;
        m_ebMoon[0].m_vecPosition.z = m_ebMoon[0].m_vecPosition.z + vecCam.z;
        m_ebMoon[0].FrameMove(dwServerTime);
        m_ebMoon[0].m_vecPosition = vecTemp;

        vecTemp = m_ebMoon[1].m_vecPosition;
        m_ebMoon[1].m_vecPosition.x = m_ebMoon[1].m_vecPosition.x + vecCam.x;
        m_ebMoon[1].m_vecPosition.y = m_ebMoon[1].m_vecPosition.y + vecCam.y;
        m_ebMoon[1].m_vecPosition.z = m_ebMoon[1].m_vecPosition.z + vecCam.z;
        m_ebMoon[1].FrameMove(dwServerTime);
        m_ebMoon[1].m_vecPosition = vecTemp;
    }
    if (g_pObjectManager->m_pCamera->m_fSightLength > 10.0f)
    {
        g_pDevice->m_fFogEnd = (float)(g_pObjectManager->m_pCamera->m_fSightLength - 10.0f)
            + g_pDevice->m_fFogEnd;
    }
        
    return 1;
}

WydColorValue TMSky::SunLight(int state)
{
    constexpr float sunAlpha[]{0.1f, 1.0f, 1.0f, 1.0f};
    if (state < 0 || state >= 4)
        state = 0;
    const LightingColor& sun = g_LightingProfile.sun[state];
    return { sun.r, sun.g, sun.b, sunAlpha[state] };
}

void TMSky::SetWeatherState(int nState)
{
    TMMesh* pMesh = LoadSkyMesh(m_dwObjType);
    if (pMesh != nullptr)
    {
        if (!(nState / 10))
        {
            if (nState == 3 && m_nState != 3)
                m_ebMoon[0].SetColor(0xFFFFFFFF);
            //This code is extrem confuse, the compiler did some optimization that make the code weird
            pMesh->m_nTextureIndex[0] = nState + 67;
            const int state = SkyStateIndex(pMesh->m_nTextureIndex[0]);
            unsigned int dwR = static_cast<unsigned char>(m_dwR[state]);
            unsigned int dwG = static_cast<unsigned char>(m_dwG[state]);
            unsigned int dwB = static_cast<unsigned char>(m_dwB[state]);
            g_pDevice->m_dwClearColor = dwB | (dwG << 8) | (dwR << 16);
        }
        else if (nState / 10 == 1)
        {
            pMesh->m_nTextureIndex[0] = m_nState % 10 + 67;
            m_nTextureIndex = nState % 10 + 67;
        }

        m_nState = nState;
        m_dwStartTime = g_pTimerManager->GetServerTime();
    }
}
