#include "pch.h"
#include "../../d3d11/FrameRenderer11.h"
#include "TMSea.h"
#include "../../effects/core/EffectVisibility.h"
#include "TMCamera.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "ObjectFileRecordLayout.h"
#include <cmath>

namespace {
bool IsFogWater(const TMVector2& position)
{
    const int x = static_cast<int>(position.x) >> 7;
    const int y = static_cast<int>(position.y) >> 7;
    return (x == 28 || x == 29) && (y == 22 || y == 23);
}

bool IsDungeonWater()
{
    const int dungeon = RenderDevice::m_bDungeon;
    return dungeon != 0 && dungeon != 3 && dungeon != 4;
}
}

TMSea::TMSea()
    : TMObject()
{
	m_dwObjType = 2;
	m_fAngle = 0.0f;
	m_bAlpha = 1;
}

TMSea::~TMSea()
{
}

int TMSea::Render()
{
    if (g_bHideBackground == 1)
        return 0;

    if (!IsVisible())
        return 0;

    if (auto* renderer = g_pDevice->NativeFrame(); renderer && !indices_.empty())
    {
        using Surface = FrameRenderer11::WaterSurface;
        const auto surface = IsFogWater(m_vecPosition) ? Surface::Fog :
            IsDungeonWater() ? Surface::Dungeon : Surface::Open;
        WydMATRIX world;
        WydMatrixTranslation(&world, m_vecPosition.x, m_fHeight, m_vecPosition.y);
        WydMatrixMultiply(&world, &g_pDevice->m_matWorld, &world);
        renderer->DrawWater(vertices_, indices_, world, surface, m_bAlpha == 1, *g_pDevice);
    }
    return 1;
}

void TMSea::FillGridVertices(RDLVERTEX2* vertices) const
{
    for (int y = 0; y <= m_nGridNumY; ++y)
    {
        for (int x = 0; x <= m_nGridNumX; ++x)
        {
            auto& vertex = vertices[x + y * (m_nGridNumX + 1)];
            vertex.position = {static_cast<float>(x - m_nGridNumX / 2) * 2.0f, 0.0f,
                static_cast<float>(y - m_nGridNumY / 2) * 2.0f};
            vertex.tu1 = static_cast<float>(x) / 2.0f;
            vertex.tv1 = static_cast<float>(y) / 2.0f;
            vertex.tu2 = static_cast<float>(x) / 12.0f;
            vertex.tv2 = static_cast<float>(y) / 12.0f;
        }
    }
}

void TMSea::FillGridIndices(unsigned short* indices) const
{
    const int stride = m_nGridNumX + 1;
    for (int y = 0; y < m_nGridNumY; ++y)
    {
        for (int x = 0; x < m_nGridNumX; ++x)
        {
            const auto top = static_cast<unsigned short>(x + y * stride);
            const auto bottom = static_cast<unsigned short>(top + stride);
            *indices++ = top;
            *indices++ = bottom;
            *indices++ = top + 1;
            *indices++ = bottom;
            *indices++ = bottom + 1;
            *indices++ = top + 1;
        }
    }
}

int TMSea::InitObject()
{
    if (m_nGridNumX > 0)
        return 0;

    m_nGridNumX = m_nMaskIndex / 2;
    m_nGridNumY = m_nTextureSetIndex / 2;
    m_nMaskIndex = 0;
    if (!SeaGridIsValid(m_nGridNumX, m_nGridNumY))
    {
        LOG_WRITELOG("Invalid sea grid %d x %d\r\n", m_nGridNumX, m_nGridNumY);
        m_nGridNumX = m_nGridNumY = 0;
        return 0;
    }

    vertices_.resize((m_nGridNumX + 1) * (m_nGridNumY + 1));
    indices_.resize(6 * m_nGridNumX * m_nGridNumY);
    FillGridVertices(vertices_.data());
    FillGridIndices(indices_.data());
    return 1;
}


float TMSea::Wave::Height(int column) const
{
    return std::sin(column * frequency + phase) * amplitude - base;
}

bool TMSea::SurfaceReady() const
{
    return !vertices_.empty();
}

bool TMSea::ContainsGrid(float x, float y) const
{
    const float left = m_vecPosition.x - (m_nGridNumX / 2) * 2.0f;
    const float top = m_vecPosition.y - (m_nGridNumY / 2) * 2.0f;
    return x >= left && x < left + m_nGridNumX * 2.0f &&
        y >= top && y < top + m_nGridNumY * 2.0f;
}

bool TMSea::ContainsSurface(float x, float y) const
{
    return SurfaceReady() && ContainsGrid(x, y);
}

float TMSea::GetHeight(float x, float y, unsigned int now)
{
    if (!ContainsGrid(x, y))
        return -100.0f;
    // A float can run before the sea node in the scene traversal.
    FrameMove(now);
    if (!SurfaceReady())
        return -100.0f;
    const float left = m_vecPosition.x - (m_nGridNumX / 2) * 2.0f;
    const float column = (x - left) / 2.0f;
    const int first = static_cast<int>(column);
    const float height = m_wave.Height(first);
    return height + (m_wave.Height(first + 1) - height) * (column - first);
}

int TMSea::FrameMove(unsigned int dwServerTime)
{
    if (m_nGridNumX == 0 || m_lastUpdate == dwServerTime)
        return 1;
    m_lastUpdate = dwServerTime;
    UpdateGridVertices(vertices_.data(), dwServerTime);
    return 1;
}

void TMSea::UpdateGridVertices(RDLVERTEX2* vertices, unsigned int now)
{
    const bool fog = IsFogWater(m_vecPosition);
    const bool dungeon = IsDungeonWater();
    const float waveProgress = static_cast<float>(now % 12000) / 6000.0f;
    const float fogProgress = static_cast<float>(now % 18000) / 18000.0f;
    constexpr float pi = 3.1415927f;
    m_wave = fog ? Wave{pi / 4.5f, waveProgress * 2.0f, 0.9f, 0.1f} :
        Wave{pi / 2.0f, waveProgress * pi * 2.0f, 0.05f, RenderDevice::m_bDungeon == 2 ? 0.05f : 0.1f};
    for (int y = 0; y <= m_nGridNumY; ++y)
    {
        for (int x = 0; x <= m_nGridNumX; ++x)
        {
            auto& vertex = vertices[x + y * (m_nGridNumX + 1)];
            vertex.position.y = m_wave.Height(x);
            if (fog)
            {
                vertex.tv1 = static_cast<float>(y) / 9.5f + fogProgress;
                vertex.tu1 = static_cast<float>(x) / 9.5f;
                vertex.tv2 = static_cast<float>(y) / 3.8f;
                vertex.tu2 = static_cast<float>(x) / 3.8f + fogProgress;
            }
            else if (dungeon)
            {
                vertex.tv1 = static_cast<float>(y) / 1.2f + waveProgress / 2.0f;
                vertex.tu1 = static_cast<float>(x) / 1.8f;
            }
            else
            {
                vertex.tv2 = static_cast<float>(y) / 3.0f + waveProgress / 2.0f;
            }
        }
    }
}

int TMSea::IsVisible()
{
    if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELECT_SERVER)
        return 1;

    if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
    {
        // The grid spans two world units per cell. Use the sphere around it.
        const float radius = std::hypot(static_cast<float>(m_nGridNumX), static_cast<float>(m_nGridNumY));
        m_bVisible = effect_visibility::InFieldView({ m_vecPosition.x, m_fHeight, m_vecPosition.y }, radius);
        return m_bVisible;
    }

    if (TMObject::IsVisible() == 1)
        return 1;

    if (g_pObjectManager->m_pCamera->m_pFocusedObject &&
        g_pObjectManager->m_pCamera->m_pFocusedObject->m_vecPosition.DistanceFrom(m_vecPosition) < 36.0f)
    {
        m_bVisible = 1;
    }
    else
    {
        m_bVisible = 0;
    }

    return m_bVisible;
}
