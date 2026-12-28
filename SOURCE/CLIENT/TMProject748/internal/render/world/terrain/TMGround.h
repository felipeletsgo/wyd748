#pragma once

#include "TerrainTextureCoordinates.h"
#include "../../../application/EffectEmissionClock.h"

#include "TreeNode.h"
#include "Structures.h"
#include "TerrainTileMapReader.h"

// FileTileInfo (KR terrain tile layout) lives in TerrainTileMapReader.h.

class TMSea;
class TMGround : public TreeNode
{
public:
    TMGround();
    ~TMGround();

    void RestoreDeviceObjects() override;
    void SetPos(int nX, int nY);
    int Attach(TMGround* pGround);
    int LoadTileMap(const char* szFileName);
    int Render() override;
    int FrameMove(unsigned int dwServerTime) override;
    WydVECTOR3 GetPickPos();
    float GetHeight(TMVector2 vecPosition);
    WydColorValue GetColor(TMVector2 vecPosition);
    int GetTileType(TMVector2 vecPosition);
    void SetColor(TMVector2 vecPosition, unsigned int dwColor);
    TMVector3 GetNormalInGround(int nX, int nY);
    int SetMiniMapData();
    void SetAttatchEnable(int nX, int nY);
    // Copies the last row or column to the first one of the next field (right or down).
    void ShareBorder(TMGround& next) const;
    int IsInWater(TMVector2 vecPosition, float fHeight, float* pfWaterHeight);
    float GetWaterHeight(TMVector2 vecPosition, float* pfWaterHeight, unsigned int now);

public:
    static constexpr auto& TileCoordList = terrain_texture_coordinates::Front;
    static constexpr auto& BackTileCoordList = terrain_texture_coordinates::Back;
    static int m_nCheckSum[64][32];
    effect_emission::Clock m_lavaEmission;
    unsigned int m_lavaSteps = 0;
    static int m_bFirst;
    static float m_fMiniMapScale;

public:
    char m_MapName[128];
    unsigned int m_dwLastEffectTime;
    unsigned int m_dwServertime;
    TMGround* m_pLeftGround;
    TMGround* m_pRightGround;
    TMGround* m_pUpGround;
    TMGround* m_pDownGround;
    int m_bVisible;
    int m_bDungeon;
    FileTileInfo m_TileMapData[4096];
    char m_pMaskData[128][128];
    char m_pVAttrData[128][128];
    TMVector3 m_TileNormalVector[4096]{};
    WydMaterial m_materials{};
    RDLNVERTEX2 m_vertex[4]{};
    IVector2 m_vecOffsetIndex;
    TMVector2 m_vecOffset{};
    char m_cLeftEnable;
    char m_cRightEnable;
    char m_cUpEnable;
    char m_cDownEnable;
    TMSea* m_pSeaList[10];
    int m_nSeaIndex;
    float m_fEffHeight;
    TMVector2 m_vecEffset;
    unsigned int m_dwEffStart;

private:
	// Helpers extracted from TMGround::Render.
	void EmitLavaEffects(int nX, int nY);
	// Helpers extracted from TMGround::Render.
	void BuildTileVertices(int& nTickX, int& nTickY, int& nX, int& nY);
};
