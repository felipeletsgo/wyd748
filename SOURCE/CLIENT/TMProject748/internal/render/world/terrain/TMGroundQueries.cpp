#include "pch.h"
#include "CameraZoom.h"
// TMGround split by responsibility; terrain lifecycle and loading stay in TMGround.cpp.
#include "TMSea.h"
#include "TMGlobal.h"
#include "TMGround.h"
#include "TMCamera.h"
#include "TMUtil.h"
#include "TerrainQueryPolicy.h"

WydVECTOR3 TMGround::GetPickPos()
{
    WydVECTOR3 vPickRayDir;
    WydVECTOR3 vPickRayOrig;
    if (!g_pDevice || !g_pDevice->GetPickRayVector(vPickRayOrig, vPickRayDir))
        return {0.0f, -10000.0f, 0.0f};
    WydVec3Normalize(&vPickRayDir, &vPickRayDir);

    float fU = 0.0f;
    float fV = 0.0f;
    float fDistance = 0.0f;
    TMCamera* pCamera = g_pObjectManager->m_pCamera;
    TMVector2 vecCam{};

    if (pCamera->m_pFocusedObject)
    {
        vecCam = pCamera->m_pFocusedObject->m_vecPosition;
    }
    else
    {
        vecCam.x = g_pObjectManager->m_pCamera->m_cameraPos.x;
        vecCam.y = g_pObjectManager->m_pCamera->m_cameraPos.z;
    }

    int nCamPosX = (int)(vecCam.x - m_vecOffset.x);
    int nCamPosY = (int)(vecCam.y - m_vecOffset.y);
    const int cameraTilePadding = g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD
        ? camera_zoom::GroundTilePadding(pCamera->m_fSightLength) : 0;
    int nClipIndex = 25 + cameraTilePadding * 2;

    if(fabsf(g_pObjectManager->m_pCamera->m_fVerticalAngle) > 1.0f)
        nClipIndex = (int)((pCamera->m_fSightLength * 1.5f) + 8.0f);

    for (int nY = nCamPosY - nClipIndex / 2; nY < nClipIndex + nCamPosY; ++nY)
    {
        if (nY >= 0 && nY <= 127)
        {
            for (int nX = nCamPosX - nClipIndex / 2; nX < nClipIndex + nCamPosX; ++nX)
            {
                if (nX >= 0 && nX <= 127)
                {
                    const int maskHeight = m_pMaskData[nY][nX];
                    const int nMaskHeight = maskHeight == 127 ? 400 : maskHeight;

                    WydVECTOR3 vertex[4]{};
                    vertex[0] = WydVECTOR3((float)nX + m_vecOffset.x, (float)nMaskHeight * 0.1f, (float)nY + m_vecOffset.y);
                    vertex[1] = WydVECTOR3((float)nX + m_vecOffset.x, (float)nMaskHeight * 0.1f, ((float)nY + m_vecOffset.y) + 1.0f);
                    vertex[2] = WydVECTOR3(((float)nX + m_vecOffset.x) + 1.0f, (float)nMaskHeight * 0.1f, (float)nY + m_vecOffset.y);
                    vertex[3] = WydVECTOR3(((float)nX + m_vecOffset.x) + 1.0f, (float)nMaskHeight * 0.1f, ((float)nY + m_vecOffset.y) + 1.0f);
                    if (WydIntersectTri(&vertex[0], &vertex[1], &vertex[2], &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDistance) == 1)
                    {
                        return {vertex[0].x + fV, vertex[0].y, vertex[0].z + fU};
                    }
                    if (WydIntersectTri(&vertex[3], &vertex[2], &vertex[1], &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDistance) == 1)
                    {
                        return {vertex[3].x - fV, vertex[3].y, vertex[3].z - fU};
                    }
                }
            }
        }
    }

    if (pCamera->m_fVerticalAngle <= 0.2f && g_pCurrentScene->m_bAutoRun != 1)
    {
        WydVECTOR3 vTemp;
        WydVECTOR3 vPosTransformed;

        const auto matchesMask = [this](float x, float z, float tileHeight)
        {
            // Each two-unit tile contains four one-unit mask cells.
            // The right and bottom block seams belong to neighbors.
            const float maskX = x - m_vecOffset.x;
            const float maskY = z - m_vecOffset.y;
            if (!(maskX >= 0.0f && maskX < 128.0f && maskY >= 0.0f && maskY < 128.0f))
                return false;

            const int maskHeight = m_pMaskData[static_cast<int>(maskY)][static_cast<int>(maskX)];
            return maskHeight != 127 && fabsf(maskHeight * 0.1f - tileHeight) <= 1.0f;
        };

        int nPY = (int)((float)nCamPosY / 2.0f);
        const int pickRadius = 12 + cameraTilePadding;
        int nMinX = (int)((float)nCamPosX / 2.0f) - pickRadius;
        int nMinY = nPY - pickRadius;
        int nMaxX = (int)((float)nCamPosX / 2.0f) + pickRadius;
        int nMaxY = nPY + pickRadius;

        if (nMinX < 0)
            nMinX = 0;
        if (nMinY < 0)
            nMinY = 0;
        // The loop ends are exclusive. Tile 63 belongs to this block.
        nMaxX = (std::min)(nMaxX, terrain_tile_samples::kTilesPerSide);
        nMaxY = (std::min)(nMaxY, terrain_tile_samples::kTilesPerSide);

        for (int j = nMinY; j < nMaxY; ++j)
        {
            if (j >= 0 && j <= 64)
            {
                for (int k = nMinX; k < nMaxX; ++k)
                {
                    if (k >= 0 && k <= 64)
                    {
                        // The last row and column repeat their own samples instead
                        // of reading the next row or past the tile map (A25-03).
                        terrain_tile_samples::Quad quad{};
                        if (!terrain_tile_samples::Resolve(k, j, 1, 1, quad))
                            continue;

                        const float x0 = k * 2.0f + m_vecOffset.x;
                        const float x1 = (k + 1) * 2.0f + m_vecOffset.x;
                        const float z0 = j * 2.0f + m_vecOffset.y;
                        const float z1 = (j + 1) * 2.0f + m_vecOffset.y;
                        const WydVECTOR3 vec[4]{
                            {x0, m_TileMapData[quad.i00].cHeight * 0.1f, z0},
                            {x0, m_TileMapData[quad.i01].cHeight * 0.1f, z1},
                            {x1, m_TileMapData[quad.i10].cHeight * 0.1f, z0},
                            {x1, m_TileMapData[quad.i11].cHeight * 0.1f, z1},
                        };
                        const float tileHeight = (vec[0].y + vec[1].y + vec[2].y + vec[3].y) / 4.0f;

                        if (WydIntersectTri(&vec[0], &vec[1], &vec[2], &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDistance) == 1 &&
                            matchesMask(vec[0].x + fV * 2.0f, vec[0].z + fU * 2.0f, tileHeight))
                        {
                            int bVisible = 0;
                            for (int i = 0; i < 3; ++i)
                            {
                                WydVECTOR3 vecPos;
                                vecPos = vec[i];

                                WydVec3TransformCoord(&vTemp, &vecPos, &g_pDevice->m_matView);
                                WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);
                                if (vPosTransformed.z >= 0.0f && vPosTransformed.z < 1.0f)
                                {
                                    int vPosInX = g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift;
                                    vPosInX = (int)(((vPosTransformed.x + 1.0f) * (float)vPosInX) / 2.0f);
                                    int vPosInY = g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift;
                                    vPosInY = (int)(((-vPosTransformed.y + 1.0f) * (float)vPosInY) / 2.0f);

                                    if ((float)vPosInX > (float)(-100.0f * RenderDevice::m_fWidthRatio)
                                        && (float)((float)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift)
                                            + (float)(100.0f * RenderDevice::m_fWidthRatio)) > (float)vPosInX
                                        && (float)vPosInY > (float)(-100.0f * RenderDevice::m_fHeightRatio)
                                        && (float)((float)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)
                                            + (float)(100.0 * RenderDevice::m_fHeightRatio)) > (float)vPosInY)
                                    {
                                        bVisible = 1;
                                        break;
                                    }
                                }
                            }

                            if (bVisible)
                                return {vec[0].x + fV * 2.0f, vec[0].y, vec[0].z + fU * 2.0f};
                        }
                        if (WydIntersectTri(&vec[3], &vec[2], &vec[1], &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDistance) == 1 &&
                            matchesMask(vec[3].x - fV * 2.0f, vec[3].z - fU * 2.0f, tileHeight))
                        {
                            int bVisible = 0;
                            for (int l = 1; l < 4; ++l)
                            {
                                WydVECTOR3 vecPos;
                                vecPos = vec[l];
                                WydVec3TransformCoord(&vTemp, &vecPos, &g_pDevice->m_matView);
                                WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);

                                if (vPosTransformed.z >= 0.0f && vPosTransformed.z < 1.0f)
                                {
                                    int vPosInX = g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift;
                                    vPosInX = (int)(((vPosTransformed.x + 1.0f) * (float)vPosInX) / 2.0f);
                                    int vPosInY = g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift;
                                    vPosInY = (int)(((-vPosTransformed.y + 1.0f) * (float)vPosInY) / 2.0f);


                                    if ((float)vPosInX > (float)(-100.0f * RenderDevice::m_fWidthRatio)
                                        && (float)((float)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift)
                                            + (float)(100.0f * RenderDevice::m_fWidthRatio)) > (float)vPosInX
                                        && (float)vPosInY > (float)(-100.0f * RenderDevice::m_fHeightRatio)
                                        && (float)((float)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)
                                            + (float)(100.0f * RenderDevice::m_fHeightRatio)) > (float)vPosInY)
                                    {
                                        bVisible = 1;
                                        break;
                                    }
                                }
                            }
                            if (bVisible)
                                return {vec[3].x - fV * 2.0f, vec[3].y, vec[3].z - fU * 2.0f};
                        }
                    }
                }
            }
        }
    }

    return {0.0f, -10000.0f, 0.0f};
}

float TMGround::GetHeight(TMVector2 vecPosition)
{
    float fHeight = 1.0f;

    int nX = static_cast<int>((vecPosition.x - m_vecOffset.x) / 2.0f);
    int nY = static_cast<int>((vecPosition.y - m_vecOffset.y) / 2.0f);

    // A position outside this block's 64 x 64 tiles belongs to a neighbor and
    // returns -10000 like every other neighbor position. The legacy guard let
    // direct callers pass tile 64, and the (63, 63) corner read index 4159
    // past m_TileMapData (C-05, A25-03). Edge tiles repeat their own row or
    // column; interior tiles keep the same four samples.
    terrain_tile_samples::Quad quad{};
    if (!terrain_tile_samples::Resolve(nX, nY, 1, 1, quad))
        return -10000.0f;

    WydVECTOR3 vPickRayDir{ 0.0f, -1.0f, 0.0f };
    WydVECTOR3 vPickRayOrig{ vecPosition.x, 100.0f, vecPosition.y };

    const WydVECTOR3 v0((float)((float)nX * 2.0f) + m_vecOffset.x,
        (float)m_TileMapData[quad.i00].cHeight * 0.1f,
        (float)((float)nY * 2.0f) + m_vecOffset.y);

    const WydVECTOR3 v2((float)((float)(nX + 1) * 2.0f) + m_vecOffset.x,
        (float)m_TileMapData[quad.i10].cHeight * 0.1f,
        (float)((float)nY * 2.0f) + m_vecOffset.y);

    const WydVECTOR3 v6((float)((float)nX * 2.0f) + m_vecOffset.x,
        (float)m_TileMapData[quad.i01].cHeight * 0.1f,
        (float)((float)(nY + 1) * 2.0f) + m_vecOffset.y);

    const WydVECTOR3 v8((float)((float)(nX + 1) * 2.0f) + m_vecOffset.x,
        (float)m_TileMapData[quad.i11].cHeight * 0.1f,
        (float)((float)(nY + 1) * 2.0f) + m_vecOffset.y);

    float fU = 0.0;
    float fV = 0.0;
    float fDis = 0.0f;

    if (WydIntersectTri(&v0, &v2, &v6, &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDis) == 1)
        return (100.0f - fDis);

    if (WydIntersectTri(&v8, &v6, &v2, &vPickRayOrig, &vPickRayDir, &fU, &fV, &fDis) == 1)
        return (100.0f - fDis);

    fHeight += m_TileMapData[quad.i00].cHeight;
    fHeight += m_TileMapData[quad.i10].cHeight;
    fHeight += m_TileMapData[quad.i01].cHeight;
    fHeight += m_TileMapData[quad.i11].cHeight;

    return (fHeight * 0.1f) / 4.0f;
}

WydColorValue TMGround::GetColor(TMVector2 vecPosition)
{
    int nX = static_cast<int>((vecPosition.x - m_vecOffset.x) / 2);
    int nY = static_cast<int>((vecPosition.y - m_vecOffset.y) / 2);

    // The legacy second edge branch repeated `nX == 63`, so the last row was
    // black and the (63, 63) corner and out-of-block columns read past the
    // tile map (C-05, A25-03). Outside the block the colour stays black.
    int dwColor[4]{ 0 };
    terrain_tile_samples::Quad quad{};
    if (terrain_tile_samples::Resolve(nX, nY, 1, 1, quad))
    {
        dwColor[0] = m_TileMapData[quad.i00].dwColor;
        dwColor[1] = m_TileMapData[quad.i10].dwColor;
        dwColor[2] = m_TileMapData[quad.i01].dwColor;
        dwColor[3] = m_TileMapData[quad.i11].dwColor;
    }

    WydColorValue color[4]{};
    for (int i = 0; i < 4; ++i)
    {
        color[i].r = ((0xFF0000 & dwColor[i]) >> 16) / 256.0f;
        color[i].g = ((dwColor[i] & 0xFF00) >> 8) / 256.0f;
        color[i].b = (dwColor[i] & 0xFF) / 256.0f;
    }

    float fDX = ((float)nX * 2.0f) - (vecPosition.x - m_vecOffset.x);
    float fDY = ((float)nY * 2.0f) - (vecPosition.y - m_vecOffset.y);

    WydColorValue result{};

    result.g = (((((fDX + fDY) * color[3].g) + (((4.0f - fDX) - fDY) * color[0].g)) + (((fDX + 2.0f) - fDY) * color[1].g)) + (((2.0f - fDX) + fDY) * color[2].g)) / 12.0f;
    result.b = (((((fDX + fDY) * color[3].b) + (((4.0f - fDX) - fDY) * color[0].b)) + (((fDX + 2.0f) - fDY) * color[1].b)) + (((2.0f - fDX) + fDY) * color[2].b)) / 12.0f;
    result.r = (((((fDX + fDY) * color[3].r) + (((4.0f - fDX) - fDY) * color[0].r)) + (((fDX + 2.0f) - fDY) * color[1].r)) + (((2.0f - fDX) + fDY) * color[2].r)) / 12.0f;
    result.a = 1.0f;

	return result;
}

int TMGround::GetTileType(TMVector2 vecPosition)
{
    constexpr int tilesPerSide = terrain_tile_samples::kTilesPerSide;
    constexpr float blockWidth = 2.0f * tilesPerSide;
    const float x = vecPosition.x - m_vecOffset.x;
    const float y = vecPosition.y - m_vecOffset.y;
    if (!(x >= 0.0f && x < blockWidth && y >= 0.0f && y < blockWidth))
        return 0;

    const int nX = static_cast<int>(x);
    const int nY = static_cast<int>(y);
    if (m_pVAttrData[nY][nX] == 1)
        return 1;

    const int tile = nX / 2 + (nY / 2) * tilesPerSide;
    return terrain_walk_type::ForTexture(m_TileMapData[tile].wTileIndex + TerrainFrontTextureBase);
}

void TMGround::SetColor(TMVector2 vecPosition, unsigned int dwColor)
{
    int nX = static_cast<int>(vecPosition.x - m_vecOffset.x) / 2;
    int nY = static_cast<int>(vecPosition.y - m_vecOffset.y) / 2;

    if (nX >= 0 && nX <= 63 && nY >= 0 && nY <= 63)
        m_TileMapData[nX + (nY << 6)].dwColor = dwColor;
}

TMVector3 TMGround::GetNormalInGround(int nX, int nY)
{
    constexpr int tilesPerSide = terrain_tile_samples::kTilesPerSide;
    constexpr int lastTile = tilesPerSide - 1;
    if (nX <= 0 || nX >= lastTile || nY <= 0 || nY >= lastTile)
        return {0.0f, 1.0f, 0.0f};

    const int tile = nX + nY * tilesPerSide;
    const TMVector3 center{0.0f, static_cast<float>(m_TileMapData[tile].cHeight), 0.0f};
    const TMVector3 west{-1.0f, static_cast<float>(m_TileMapData[tile - 1].cHeight), 0.0f};
    const TMVector3 south{0.0f, static_cast<float>(m_TileMapData[tile + tilesPerSide].cHeight), 1.0f};
    const TMVector3 east{1.0f, static_cast<float>(m_TileMapData[tile + 1].cHeight), 0.0f};
    const TMVector3 north{0.0f, static_cast<float>(m_TileMapData[tile - tilesPerSide].cHeight), -1.0f};

    return (ComputeNormalVector(center, west, south) + ComputeNormalVector(center, south, east) +
        ComputeNormalVector(center, east, north) + ComputeNormalVector(center, north, west)) / 4.0f;
}

int TMGround::IsInWater(TMVector2 vecPosition, float fHeight, float* pfWaterHeight)
{
    int i = 0;
    for (i = 0; ; ++i)
    {
        if (i >= 10)
            return 0;

        if (m_pSeaList[i] && m_pSeaList[i]->ContainsSurface(vecPosition.x, vecPosition.y))
            break;
    }

    if (m_pSeaList[i]->m_fHeight <= fHeight)
        return 0;

    *pfWaterHeight = m_pSeaList[i]->m_fHeight;
	return 1;
}

float TMGround::GetWaterHeight(TMVector2 vecPosition, float* pfWaterHeight, unsigned int now)
{
    for (int i = 0; i < 10; ++i)
    {
        if (m_pSeaList[i])
        {
            float fHeight = m_pSeaList[i]->GetHeight(vecPosition.x, vecPosition.y, now);

            if (fHeight > -100.0f)
            {
                *pfWaterHeight = fHeight + m_pSeaList[i]->m_fHeight;

                return *pfWaterHeight;
            }
        }
    }

    return -100.0f;
}
