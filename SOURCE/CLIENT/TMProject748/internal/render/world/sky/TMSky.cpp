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
#include "TerrainQueryPolicy.h"
#include "TMLight.h"
#include "../../d3d11/FrameRenderer11.h"

namespace {
TMMesh* LoadSkyMesh(unsigned int index)
{
    return g_pMeshManager->GetCommonMeshData(index, 1, 3_min);
}

// The ground clamp can move the camera after FrameMove, so the final camera
// position places the stars and the moon at their fixed distance.
void RenderAtCamera(TMEffectBillBoard& element, const TMVector3& camera)
{
    element.m_matEffect._41 = camera.x + element.m_vecPosition.x;
    element.m_matEffect._42 = camera.y + element.m_vecPosition.y;
    element.m_matEffect._43 = camera.z + element.m_vecPosition.z;
    element.Render();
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

    unsigned int dwColortemp[5]{ 0xFFFFFFFF, 0xFF8888AA, 0xFFFF9955, 0xFFFFFFAA, 0xFFAAFFAA };
    // The project draws more, larger and brighter stars than 7.48 (20, scale 0.1, alpha 0.3).
    for (int i = 0; i < StarCount; ++i)
    {
        m_ebStars[i].m_nTextureIndex = 56;
        m_ebStars[i].m_dwLifeTime = 0;
        const float size = i % 10 == 0 ? 0.36f : i % 3 == 0 ? 0.26f : 0.18f;
        m_ebStars[i].m_vecScale = TMVector3(size, size, size);
        m_ebStars[i].m_vecPosition.x = (float)(rand() % 12000 - 6000) * 0.003f;
        m_ebStars[i].m_vecPosition.z = (float)(rand() % 12000 - 6000) * 0.003f;

        // WYD.exe 7.48 (0x547BBB): the whole difference is scaled, so stars stay above the camera.
        const float distance = sqrtf(m_ebStars[i].m_vecPosition.x * m_ebStars[i].m_vecPosition.x +
            m_ebStars[i].m_vecPosition.z * m_ebStars[i].m_vecPosition.z);
        m_ebStars[i].m_vecPosition.y = (0.5f - distance / 50.0f) * 20.0f;

        m_ebStars[i].SetColor(dwColortemp[i % 5]);
        m_ebStars[i].m_fBaseAlpha = 0.7f;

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

    if (terrain_region::HasOpenSky(RenderDevice::m_bDungeon) &&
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
       // The login scene keeps the native dome depth (0x547E8A). It covers the far ground,
       // which has only the fog color and shows as a dark band. The field draws past the dome.
       using SkyDepth = FrameRenderer11::SkyDepth;
       const auto depth = g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELECT_SERVER
           ? SkyDepth::Dome : SkyDepth::Background;
       // The clear color is the fog color of the field. The dome has a darker lower rim,
       // which would show as a band where the ground ends.
       std::optional<std::uint32_t> horizon;
       if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && !pCam->m_bInWater)
           horizon = g_pDevice->m_dwClearColor;
       if (auto* renderer = g_pDevice->NativeFrame())
           renderer->DrawSky(*pMesh, mat, m_nState / 10 ? m_nTextureIndex : -1, skyTint_, *g_pDevice, depth, horizon);

       if (ShowsStarsAndMoon(m_nState, pMesh->m_nTextureIndex[0], m_nTextureIndex))
       {
           for (auto& star : m_ebStars)
               RenderAtCamera(star, vecCam);
           for (auto& moon : m_ebMoon)
               RenderAtCamera(moon, vecCam);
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
            g_pDevice->m_dwClearColor = 0;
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
        // The native client (0x548CC2) sets row 9 for the login scene, but the next
        // tests continue to the open-field profile, which replaces it.
        if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)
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
                // The native limit (90) is shorter than this fog at the field zoom.
                g_ClipFar = camera_zoom::OutdoorFarClip;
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
                        g_pDevice->m_fFogEnd = 24.0f - ((24.0f - g_pDevice->m_fFogEnd) * 0.9f);
                }
                else if ((int)g_pDevice->m_fFogEnd == 34)
                {
                    g_pDevice->m_fFogEnd = 34.0f;
                }
                else
                {
                    g_pDevice->m_fFogEnd = 34.0f - ((34.0f - g_pDevice->m_fFogEnd) * 0.9f);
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
                const auto& fogFrom = FogColor(from);
                const auto& fogTo = FogColor(to);
                const auto blend = [&](int channel) {
                    return static_cast<unsigned int>((unsigned char)((float)fogFrom[channel] * fKeep) +
                        (float)fogTo[channel] * fProgress);
                };
                const unsigned int dwR = blend(0);
                const unsigned int dwG = blend(1);
                const unsigned int dwB = blend(2);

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

    const int lightsOn = m_nState != 0 && m_nState != 2 && m_nState != 12 ? 1 : 0;
    const auto setLights = [lightsOn](TMObjectContainer* container) {
        if (!container)
            return;
        for (int i = 0; i < container->m_nLightIndex; ++i)
            container->m_pLightContainer[i]->m_bEnable = lightsOn;
    };
    for (auto* container : g_pCurrentScene->m_pObjectContainerList)
        setLights(container);
    for (const auto& field : g_pCurrentScene->m_backgroundFields)
        setLights(field.objects);

    skyTint_ = dwAlpha;

    if (ShowsStarsAndMoon(m_nState, pMesh->m_nTextureIndex[0], m_nTextureIndex))
    {
        // Positions stay camera offsets here; Render adds the final camera.
        for (auto& star : m_ebStars)
            star.FrameMove(dwServerTime);
        for (auto& moon : m_ebMoon)
            moon.FrameMove(dwServerTime);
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

const unsigned int (&TMSky::FogColor(int state))[3]
{
    const bool field = g_pCurrentScene && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD;
    return (field ? g_LightingProfile.horizon : g_LightingProfile.sky)[state];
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
            const auto& fog = FogColor(SkyStateIndex(pMesh->m_nTextureIndex[0]));
            g_pDevice->m_dwClearColor = fog[2] | (fog[1] << 8) | (fog[0] << 16);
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
