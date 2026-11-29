#include "pch.h"
// BASE_* functions split by domain; declarations stay in Basedef.h, global tables and loaders in Basedef.cpp.
#include "Basedef.h"
#include "GroundItemCollision.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "ItemEffect.h"
#include "NativeItemVolatile.h"
#include "WYD748Assets.h"
#include "ServerListAsset.h"
#include "../../render/world/terrain/HeightWindowBounds.h"
#include <WinInet.h>
#include <cstdlib>

// Navigation, terrain, and coordinate projection.
int BASE_GetRoute(int x, int y, int* targetx, int* targety, char* Route, int distance, char* pHeight, int MH)
{
    if (!targetx || !targety || !Route || !pHeight)
        return 0;
    int lastx = x;
    int lasty = y;
    int tx = *targetx;
    int ty = *targety;
    memset(Route, 0, 24);

    for (int i = 0; i < distance && i < 23; ++i)
    {
        if (x - g_HeightPosX < 1 || y - g_HeightPosY < 1 || x - g_HeightPosX > g_HeightWidth - 2 || y - g_HeightPosY > g_HeightHeight - 2)
        {
            Route[i] = 0;
            break;
        }

        const int index = x - g_HeightPosX + g_HeightWidth * (y - g_HeightPosY);
        const int currentHeight = pHeight[index];
        const auto canStep = [&](int dx, int dy) {
            return height_window::StepHeightAllowed(currentHeight, pHeight[index + dx + g_HeightWidth * dy], MH);
        };
        const bool n = canStep(0, -1);
        const bool ne = canStep(1, -1);
        const bool e = canStep(1, 0);
        const bool se = canStep(1, 1);
        const bool s = canStep(0, 1);
        const bool sw = canStep(-1, 1);
        const bool w = canStep(-1, 0);
        const bool nw = canStep(-1, -1);
        if (tx == x && ty == y)
        {
            Route[i] = 0;
            break;
        }
        if (tx == x && ty > y && s)
        {
            Route[i] = 56;
            ++y;
        }
        else if (tx == x && ty < y && n)
        {
            Route[i] = 50;
            --y;
        }
        else if (tx > x
            && ty < y
            && ne
            && (n || e))
        {
            Route[i] = 51;
            ++x;
            --y;
        }
        else if (tx > x && ty == y && e)
        {
            Route[i] = 54;
            ++x;
        }
        else if (tx > x
            && ty > y
            && se
            && (s || e))
        {
            Route[i] = 57;
            ++x;
            ++y;
        }
        else if (tx < x
            && ty > y
            && sw
            && (s || w))
        {
            Route[i] = 55;
            --x;
            ++y;
        }
        else if (tx < x && ty == y && w)
        {
            Route[i] = 52;
            --x;
        }
        else if (tx < x
            && ty < y
            && nw
            && (n || w))
        {
            Route[i] = 49;
            --x;
            --y;
        }
        else if (tx > x && ty < y && e)
        {
            Route[i] = 54;
            ++x;
        }
        else if (tx > x && ty < y && n)
        {
            Route[i] = 50;
            --y;
        }
        else if (tx > x && ty > y && e)
        {
            Route[i] = 54;
            ++x;
        }
        else if (tx > x && ty > y && s)
        {
            Route[i] = 56;
            ++y;
        }
        else if (tx < x && ty > y && w)
        {
            Route[i] = 52;
            --x;
        }
        else if (tx < x && ty > y && s)
        {
            Route[i] = 56;
            ++y;
        }
        else if (tx < x && ty < y && w)
        {
            Route[i] = 52;
            --x;
        }
        else if (tx < x && ty < y && n)
        {
            Route[i] = 50;
            --y;
        }
        else
        {
            if (tx == x + 1 || ty == y + 1 || tx == x - 1 || ty == y - 1)
            {
                Route[i] = 0;
                break;
            }
            if (tx == x
                && ty > y
                && se
                && (s || e))
            {
                Route[i] = 57;
                ++x;
                ++y;
            }
            else if (tx == x
                && ty > y
                && sw
                && (s || w))
            {
                Route[i] = 55;
                --x;
                ++y;
            }
            else if (tx == x
                && ty < y
                && ne
                && (n || e))
            {
                Route[i] = 51;
                ++x;
                --y;
            }
            else if (tx == x
                && ty < y
                && nw
                && (n || w))
            {
                Route[i] = 49;
                --x;
                --y;
            }
            else if (tx < x
                && ty == y
                && sw
                && (s || w))
            {
                Route[i] = 55;
                --x;
                ++y;
            }
            else if (tx < x
                && ty == y
                && nw
                && (n || w))
            {
                Route[i] = 49;
                --x;
                --y;
            }
            else if (tx > x
                && ty == y
                && se
                && (s || e))
            {
                Route[i] = 57;
                ++x;
                ++y;
            }
            else
            {
                if (tx <= x
                    || ty != y
                    || !ne
                    || (!n && !e))
                {
                    Route[i] = 0;
                    break;
                }
                Route[i] = 51;
                ++x;
                --y;
            }
        }
    }

    if (lastx == x && lasty == y)
        return 0;

    *targetx = x;
    *targety = y;
    return lastx != x || lasty != y;
}

int BASE_GetDistance(int x1, int y1, int x2, int y2)
{
    int dy;
    int dx;
    if (x1 <= x2)
        dx = x2 - x1;
    else
        dx = x1 - x2;
    if (y1 <= y2)
        dy = y2 - y1;
    else
        dy = y1 - y2;
    if (dx <= 6 && dy <= 6)
        return g_pDistanceTable[dy][dx];
    if (dx <= dy)
        return dy + 1;

    return dx + 1;
}

int BASE_GetVillage(int x, int y)
{
    for (int i = 0; i < 5; ++i)
    {
        if (world_zone::Contains(x, y, g_pGuildZone[i].vx1, g_pGuildZone[i].vy1,
            g_pGuildZone[i].vx2, g_pGuildZone[i].vy2))
            return i;
    }

    return MAX_GUILDZONE;
}

char BASE_GetAttr(int nX, int nY)
{
    const int column = attribute_map::Cell(nX);
    const int row = attribute_map::Cell(nY);
    return column >= 0 && row >= 0 ? g_pAttribute[row][column] : 0;
}

namespace
{
enum class HitMode { Approach, Exact };

struct HitPosition
{
    int x, y;
};

// Match the server's grid traversal, including the origin and final step.
HitPosition TraceHitPosition(int x, int y, int tx, int ty, const char* heights, int limit, HitMode mode)
{
    const auto sample = [heights](int worldX, int worldY) {
        return height_window::Sample(heights, worldX, worldY, g_HeightPosX, g_HeightPosY,
            g_HeightWidth, g_HeightHeight);
    };

    constexpr int blocked = height_window::BlockedHeight;
    int previousHeight = sample(x, y);
    if (x <= 0 || y <= 0 || tx <= 0 || ty <= 0 ||
        previousHeight == blocked || sample(tx, ty) == blocked)
        return {};
    if (mode == HitMode::Approach && BASE_GetDistance(x, y, tx, ty) > 30)
        return {};

    const int dx = std::abs(tx - x);
    const int dy = std::abs(ty - y);
    const int stepX = x < tx ? 1 : -1;
    const int stepY = y < ty ? 1 : -1;
    int error = dx - dy;
    while (x != tx || y != ty)
    {
        const int previousX = x;
        const int previousY = y;
        const int twiceError = 2 * error;
        if (twiceError > -dy)
        {
            error -= dy;
            x += stepX;
        }
        if (twiceError < dx)
        {
            error += dx;
            y += stepY;
        }

        const int height = sample(x, y);
        if (height == blocked || (x != previousX && y != previousY &&
            sample(x, previousY) == blocked && sample(previousX, y) == blocked))
            return {};
        if (!height_window::StepHeightAllowed(previousHeight, height, limit))
        {
            // Approach callers distinguish a cliff from a closed wall.
            return mode == HitMode::Approach ? HitPosition{previousX, previousY} : HitPosition{};
        }
        previousHeight = height;
    }
    return {tx, ty};
}
}

void BASE_GetHitPosition(int sx, int sy, int* tx, int* ty, char* pHeight, int MH)
{
    if (!tx || !ty)
        return;
    const auto hit = TraceHitPosition(sx, sy, *tx, *ty, pHeight, MH, HitMode::Approach);
    *tx = hit.x;
    *ty = hit.y;
}

int BASE_Get3DTo2DPos(float fX, float fY, float fZ, int* pX, int* pY)
{
    WydVECTOR3 vTemp;
    WydVECTOR3 vPosTransformed;
    WydVECTOR3 vecPos;

    vecPos.x = fX;
    vecPos.y = fY;
    vecPos.z = fZ;

    WydVec3TransformCoord(&vTemp, &vecPos, &g_pDevice->m_matView);
    WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);

    if (vPosTransformed.z < 0.0f)
        return 0;
    if (vPosTransformed.z >= 1.0f)
        return 0;

    int vPosInX = (int)(((vPosTransformed.x + 1.0f) * (float)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift)) / 2.0f);
    int vPosInY = (int)(((-vPosTransformed.y + 1.0f) * (float)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)) / 2.0f);

    if (vPosInX <= 0 || vPosInX >= (int)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift) ||
        vPosInY <= 0 || vPosInY >= (int)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift))
    {
        return 0;
    }

    *pX = vPosInX;
    *pY = vPosInY;
    return 1;
}

void BASE_GetHitPosition2(int sx, int sy, int* tx, int* ty, char* pHeight, int MH)
{
    if (!tx || !ty)
        return;
    const auto hit = TraceHitPosition(sx, sy, *tx, *ty, pHeight, MH, HitMode::Exact);
    *tx = hit.x;
    *ty = hit.y;
}

void BASE_SetBit(char* byte, int pos)
{
    byte[pos / 8] |= 1 << pos % 8;
}

int BASE_UpdateItem2(int maskidx, int CurrentState, int NextState, int xx, int yy, char* pHeight, int rotate, int height,
    const char* pBaseHeight)
{
    constexpr int maskCount = static_cast<int>(sizeof(g_pGroundMask) / sizeof(g_pGroundMask[0]));
    constexpr int rotationCount = static_cast<int>(sizeof(g_pGroundMask[0]) / sizeof(g_pGroundMask[0][0]));
    if (maskidx < 0 || maskidx >= maskCount || rotate < 0 || rotate >= rotationCount || !pHeight)
        return 0;

    return ground_item_collision::ApplyMask(g_pGroundMask[maskidx][rotate], xx, yy,
        pHeight, pBaseHeight, g_HeightPosX, g_HeightPosY, g_HeightWidth, g_HeightHeight, height);
}
