#include "pch.h"
#include "CameraZoom.h"
#include "../../../platform/diagnostics/PerfTrace.h"
// TMGround split by responsibility; terrain lifecycle and loading stay in TMGround.cpp.
#include "TMSea.h"
#include "TMGlobal.h"
#include "TMGround.h"
#include "TMCamera.h"
#include "TMEffectBillBoard.h"
#include "TMSkillFire.h"
#include "TerrainQueryPolicy.h"
#include "../../d3d11/FrameRenderer11.h"

#include <algorithm>
#include <limits>

int TMGround::Render()
{
    if (g_bHideBackground)
        return 0;

    if (!m_bVisible)
        return 1;

    TMCamera* pCamera = g_pObjectManager->m_pCamera;
    if (pCamera->m_fVerticalAngle > 0.4f)
        return 1;

    if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)
        return 1;

    auto* nativeFrame = g_pDevice->NativeFrame();
    if (!nativeFrame || !nativeFrame->Active())
        return 1;
    nativeFrame->BeginGround();

    m_lavaSteps = m_lavaEmission.Steps(g_pTimerManager->GetServerTime(), !g_bHideEffect);

    WydVECTOR3 vTemp;
    WydVECTOR3 vPosTransformed;
    const float viewportWidth = static_cast<float>(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift);
    const float viewportHeight = static_cast<float>(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift);
    const float horizontalMargin = 50.0f * RenderDevice::m_fWidthRatio;
    const float verticalMargin = 50.0f * RenderDevice::m_fHeightRatio;
    WydMATRIX matScale;
    WydMATRIX matPos;

    WydMatrixScaling(&matScale, 2.0f, 0.1f, 2.0f);
    WydMatrixTranslation(&matPos, m_vecOffset.x, 0, m_vecOffset.y);
    WydMatrixMultiply(&matScale, &g_pDevice->m_matWorld, &matScale);
    WydMatrixMultiply(&matScale, &matScale, &matPos);


    TMVector3 vecCam = pCamera->m_cameraPos;

    int nCamPosX = ((int)(vecCam.x - m_vecOffset.x) / 2);
    int nCamPosY = ((int)(vecCam.z - m_vecOffset.y) / 2);


    const bool fieldScene = g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD;
    const int cameraTilePadding = fieldScene
        ? camera_zoom::GroundRenderPadding(pCamera->m_fSightLength) : 0;
    int nLen = (int)(pCamera->m_fSightLength + 1.0f) + cameraTilePadding / 2;

    if ((RenderDevice::m_bDungeon == 2
        || RenderDevice::m_bDungeon == 3
        || RenderDevice::m_bDungeon == 4
        || !RenderDevice::m_bDungeon)
        && g_pObjectManager->m_pCamera->m_fVerticalAngle > -0.69999999f)
    {
        nLen = 13 + cameraTilePadding;
    }

    if (nLen < 6)
        nLen = 6;

    nLen += 2;

    if ((int)vecCam.x >> 7 > 26
        && (int)vecCam.x >> 7 < 31
        && (int)vecCam.z >> 7 > 20
        && (int)vecCam.z >> 7 < 25)
    {
        if (g_pObjectManager->m_pCamera->m_fVerticalAngle > -0.60000002f)
        {
            nLen += 10;
        }
        else if (g_pObjectManager->m_pCamera->m_fVerticalAngle > -0.66000003f)
        {
            nLen += 4;
        }
        else if (g_pObjectManager->m_pCamera->m_fVerticalAngle > -0.68000001f)
        {
            nLen += 3;
        }
    }
    else if (g_pObjectManager->m_pCamera->m_fVerticalAngle > -0.60000002f)
        nLen += 3;

    // Draw through the outdoor fog before the edge of the tile window.
    const bool outdoors = fieldScene && !RenderDevice::m_bDungeon && !pCamera->m_bInWater;
    if (outdoors)
        nLen = (std::max)(nLen, camera_zoom::OutdoorGroundRadius);

    // Ground past the fog has one flat color. Leave the sky there, as for scenery.
    const bool openSky = fieldScene && terrain_region::HasOpenSky(RenderDevice::m_bDungeon) && !pCamera->m_bInWater;
    const float farthestDepth = openSky && g_pDevice->m_bFog
        ? g_pDevice->SceneFog().end : (std::numeric_limits<float>::max)();

    const int forwardX = nCamPosX + static_cast<int>(nLen * cosf(pCamera->m_fHorizonAngle));
    const int forwardY = nCamPosY + static_cast<int>(nLen * sinf(pCamera->m_fHorizonAngle));
    const int centerX = (forwardX + nCamPosX) / 2;
    const int centerY = (forwardY + nCamPosY) / 2;
    const int nMinX = centerX - nLen;
    const int nMinY = centerY - nLen;
    const int nMaxX = nLen + centerX;
    const int nMaxY = nLen + centerY;

    const int firstX = (std::max)(nMinX, 0);
    const int lastX = (std::min)(nMaxX, terrain_tile_samples::kTilesPerSide);
    const int firstY = (std::max)(nMinY, 0);
    const int lastY = (std::min)(nMaxY, terrain_tile_samples::kTilesPerSide);
    int xSteps[terrain_tile_samples::kTilesPerSide];
    for (int x = firstX; x < lastX; ++x)
        xSteps[x] = terrain_tile_samples::StepForAxis(nCamPosX, x);

    float quakeHeight = 0.0f;
    const bool quakeActive = terrain_quake::Amplitude(m_dwServertime, m_dwEffStart, m_fEffHeight, quakeHeight);
    const bool usesBackTexture = !m_bDungeon || m_bDungeon == 3 || m_bDungeon == 4;
    const bool dungeonSpecials = terrain_dungeon_material::SpecialsEnabled(m_vecOffsetIndex.x, m_vecOffsetIndex.y);
    int dungeonOverlay = terrain_dungeon_material::NoOverlay;

    for (int nY = firstY; nY < lastY; ++nY)
    {
        int nTickY = terrain_tile_samples::StepForAxis(nCamPosY, nY);
        if (nTickY != 0)
        {
            for (int nX = firstX; nX < lastX; ++nX)
            {
                int nTickX = xSteps[nX];
                if (nTickX == 0)
                    continue;

                char bCoordIndex = m_TileMapData[nX + (nY << 6)].byTileCoord;
                const int frontTexture = m_TileMapData[nX + (nY << 6)].wTileIndex + TerrainFrontTextureBase;
                int nTexIndex = frontTexture;

                if (!usesBackTexture)
                {
                    using namespace terrain_dungeon_material;
                    const auto material = Resolve(frontTexture, dungeonSpecials, dungeonOverlay);
                    dungeonOverlay = material.overlay;
                    for (int corner = 0; corner < 4; ++corner) {
                        auto& vertex = m_vertex[corner];
                        SetCoordinates(material.surface, TileCoordList[static_cast<unsigned char>(bCoordIndex)][corner],
                            corner, m_dwServertime, vertex.tu1, vertex.tv1, vertex.tu2, vertex.tv2);
                        // Preserve one emission attempt per corner, including offscreen tiles.
                        if (material.surface == Surface::Lava && !g_bHideEffect)
                            EmitLavaEffects(nX, nY);
                    }
                    if (material.BindsOverlay())
                        nTexIndex = material.front;
                }

                BuildTileVertices(nTickX, nTickY, nX, nY);
                if (quakeActive)
                {
                    for (int j = 0; j < 4; j++)
                    {
                        float fCos = cosf(((m_vecEffset.x - m_vertex[j].position.x)
                            * (m_vecEffset.y - m_vertex[j].position.z))
                            / 10.0f + (float)((float)m_dwServertime / 300.0f));

                        m_vertex[j].position.y = (float)(fCos * quakeHeight) + m_vertex[j].position.y;
                    }
                }

                const int backTexture = m_TileMapData[nX + (nY << 6)].wBackTileIndex + TerrainBackTextureBase;

                bool onScreen = false;
                bool insideFog = false;

                for (int m = 0; m < 4; ++m)
                {
                    WydVECTOR3 tempVec;
                    tempVec.x = (m_vertex[m].position.x * 2.0f) + m_vecOffset.x;
                    tempVec.y = m_vertex[m].position.y * 0.1f;
                    tempVec.z = (m_vertex[m].position.z * 2.0f) + m_vecOffset.y;

                    WydVec3TransformCoord(&vTemp, &tempVec, &g_pDevice->m_matView);
                    WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);
                    insideFog = insideFog || vTemp.z < farthestDepth;

                    if (vPosTransformed.z >= 0.0f && vPosTransformed.z < 1.0f)
                    {
                        const int vPosInX = static_cast<int>((vPosTransformed.x + 1.0f) * viewportWidth / 2.0f);
                        const int vPosInY = static_cast<int>((1.0f - vPosTransformed.y) * viewportHeight / 2.0f);

                        if (vPosInX > -horizontalMargin && vPosInX < viewportWidth + horizontalMargin
                            && vPosInY > -verticalMargin && vPosInY < viewportHeight + verticalMargin)
                        {
                            onScreen = true;
                        }
                    }
                    if (onScreen && insideFog)
                        break;
                }
                if (onScreen && insideFog)
                {
                    if (usesBackTexture)
                    {
                        const auto& frontUV = TileCoordList[(unsigned char)bCoordIndex];
                        const auto& backUV = BackTileCoordList[(unsigned char)m_TileMapData[nX + (nY << 6)].byBackTileCoord];
                        for (int k = 0; k < 4; ++k)
                        {
                            m_vertex[k].tu1 = frontUV[k][0];
                            m_vertex[k].tv1 = frontUV[k][1];
                            m_vertex[k].tu2 = backUV[k][0];
                            m_vertex[k].tv2 = backUV[k][1];
                        }
                    }
                    const auto overlay = usesBackTexture ? textured_draw11::TerrainOverlay::Modulate :
                        (dungeonOverlay >= 0 ? textured_draw11::TerrainOverlay::Modulate2x : textured_draw11::TerrainOverlay::Disabled);
                    nativeFrame->AddTile(m_vertex, nTexIndex, usesBackTexture ? backTexture : dungeonOverlay,
                        overlay, *g_pTextureManager);
                }
            }
        }
    }

    WydMATRIX worldView;
    WydMatrixMultiply(&worldView, &matScale, &g_pDevice->m_matView);
    nativeFrame->DrawGround(worldView, m_materials, *g_pDevice);

    if (m_dwServertime - m_dwLastEffectTime > 2000)
        m_dwLastEffectTime = m_dwServertime;


    return 1;
}

void TMGround::EmitLavaEffects(int nX, int nY)
{
    for (unsigned int emission = m_lavaSteps; emission; --emission)
    {
        int nRandV = rand();

        TMVector3 vecPos = TMVector3((float)((float)((float)nX * 2.0f) + m_vecOffset.x) + 0.5f,
            (float)((float)m_TileMapData[nX + (nY << 6)].cHeight * 0.1f) + 1.5f,
            (float)((float)((float)nY * 2.0f) + m_vecOffset.y) + 0.5f);

        if (nRandV % 200 < 2)
        {
            int nRand = rand() % 10;

            perf_trace::OnEmission(perf_trace::Emitter::Lava);
            TMEffectBillBoard* mpBill = new TMEffectBillBoard(0, 1000,
                (float)((float)nRand * 0.19f) + 0.02f,
                (float)((float)nRand * 0.60000002f) + 0.02f,
                (float)((float)nRand * 0.19f) + 0.02f,
                0.000099999997f, 1, 80);

            if (mpBill)
            {
                vecPos.x = (float)((float)(rand() % 10 - 5) * 0.02f) + vecPos.x;
                vecPos.z = (float)((float)(rand() % 10 - 5) * 0.02f) + vecPos.z;

                mpBill->m_vecPosition = vecPos;
                mpBill->m_vecStartPos = vecPos;

                mpBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                mpBill->m_bStickGround = 0;
                mpBill->m_nParticleType = 1;
                mpBill->m_fParticleV = 0.69999999f;
                mpBill->SetColor(0xFFFFAA00);

                g_pCurrentScene->m_pEffectContainer->AddChild(mpBill);
            }
        }
        if (m_dwServertime - m_dwLastEffectTime > 2000
            && !(nX % 2)
            && !(nY % 3)
            && (nRandV % 100 < 1))
        {
            int glowRand = (rand() % 7);

            perf_trace::OnEmission(perf_trace::Emitter::Lava);
            auto pGlow = new TMEffectBillBoard(56, 20000, 0.2f, 0.2f, 0.2f, 0.0f, 1, 80);

            if (pGlow)
            {
                pGlow->m_vecPosition = TMVector3(
                    vecPos.x,
                    (float)(vecPos.y + 1.5f) + (float)((float)glowRand * 0.2f),
                    vecPos.z);

                pGlow->m_vecStartPos = pGlow->m_vecPosition;

                pGlow->m_fCircleSpeed = (float)((float)glowRand * 0.1f) + 1.5f;
                pGlow->m_fParticleH = (float)((float)glowRand * 0.30000001f) + 3.0f;
                pGlow->m_fParticleV = (float)((float)glowRand * 0.050000001f) + 0.2f;
                pGlow->m_nParticleType = glowRand % 3 + 6;
                pGlow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pGlow->SetColor(0xFFFFAA00);

                g_pCurrentScene->m_pEffectContainer->AddChild(pGlow);
            }

            perf_trace::OnEmission(perf_trace::Emitter::Lava);
            pGlow = new TMEffectBillBoard(60, 20000, 0.07f, 0.07f, 0.07f, 0.0f, 1, 80);

            if (pGlow)
            {
                pGlow->m_vecPosition = TMVector3(
                    vecPos.x,
                    (float)(vecPos.y + 1.5f) + (float)((float)glowRand * 0.2f),
                    vecPos.z);

                pGlow->m_vecStartPos = pGlow->m_vecPosition;

                pGlow->m_fCircleSpeed = (float)((float)glowRand * 0.1f) + 1.5f;
                pGlow->m_fParticleH = (float)((float)glowRand * 0.30000001f) + 3.0f;
                pGlow->m_fParticleV = (float)((float)glowRand * 0.050000001f) + 0.2f;
                pGlow->m_nParticleType = glowRand % 3 + 6;
                pGlow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pGlow->SetColor(0xFFFFFF00);

                g_pCurrentScene->m_pEffectContainer->AddChild((TreeNode*)pGlow);
            }

            if (glowRand < 3)
            {
                auto pFire = new TMSkillFire(vecPos, 1, 0, 0xFFFFFFFF, 0x22331100);

                if (pFire)
                    g_pCurrentScene->m_pEffectContainer->AddChild(pFire);
            }
        }
    }
}

// Extracted from TMGround::Render.
void TMGround::BuildTileVertices(int& nTickX, int& nTickY, int& nX, int& nY)
{
                // One rule for interior, edge and corner tiles: a corner past the
                // last row or column repeats that row or column. The legacy
                // branches omitted (63, 63), which redrew the previous quad there
                // (A25-06); every other tile keeps the same samples.
                terrain_tile_samples::Quad quad{};
                if (!terrain_tile_samples::Resolve(nX, nY, nTickX, nTickY, quad))
                    return;

                m_vertex[0].diffuse = m_TileMapData[quad.i00].dwColor;
                m_vertex[1].diffuse = m_TileMapData[quad.i01].dwColor;
                m_vertex[2].diffuse = m_TileMapData[quad.i10].dwColor;
                m_vertex[3].diffuse = m_TileMapData[quad.i11].dwColor;

                m_vertex[0].normal = m_TileNormalVector[quad.i00];
                m_vertex[1].normal = m_TileNormalVector[quad.i01];
                m_vertex[2].normal = m_TileNormalVector[quad.i10];
                m_vertex[3].normal = m_TileNormalVector[quad.i11];

                m_vertex[0].position = TMVector3((float)nX, (float)m_TileMapData[quad.i00].cHeight, (float)nY);
                m_vertex[1].position = TMVector3((float)nX,
                    (float)m_TileMapData[quad.i01].cHeight,
                    (float)(nTickY + nY));
                m_vertex[2].position = TMVector3((float)(nTickX + nX),
                    (float)m_TileMapData[quad.i10].cHeight,
                    (float)nY);
                m_vertex[3].position = TMVector3((float)(nTickX + nX),
                    (float)m_TileMapData[quad.i11].cHeight,
                    (float)(nTickY + nY));
}
