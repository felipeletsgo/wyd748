#pragma once

#include "MsaLoad.h"

#include "Structures.h"

#include "../d3d11/DeviceResources11.h"
#include <vector>
class TextureManager;
class FrameRenderer11;
namespace textured_draw11 { class Geometry; }

struct RDVERTEX2
{
	TMVector3 position;
	TMVector3 normal;
	float tu1;
	float tv1;
	float tu2;
	float tv2;
};

class TMMesh
{
public:
	TMMesh();
	virtual ~TMMesh();

	virtual int RenderForUI(int nX, int nY, float fAngle, float fScale, DWORD dwColor, int nMultiTex,
		int nTexOffset, short sLegend, DWORD ankhTint = 0);
	WydMATRIX WorldTransform(float x, float y, float z, float yaw, float pitch, float roll) const;
	WydMATRIX WorldTransform(float x, float y, float z, float yaw, float pitch, float roll,
		float horizontalScale, float verticalScale) const;

	int LoadMsa(const char* szFileName);
	const textured_draw11::Geometry* NativeGeometry(FrameRenderer11& renderer);
	void SetSkinData(std::vector<float> vertices, std::vector<std::uint16_t> indices,
		unsigned influences, unsigned palette);
	void ScrollEffectUv(float u, float v);
	const TMVector2& EffectUvOffset() const { return effectUvOffset_; }
	enum class Table : unsigned char { Caller, Model, Effect };
	Table textureTables[32]{};
	bool UsesEffect(unsigned subset, bool caller = false) const
	{
		return textureTables[subset] == Table::Caller ? caller : textureTables[subset] == Table::Effect;
	}
	int TextureRow(unsigned subset, int offset = 0) const;
	char TextureAlpha(const TextureManager& textures, unsigned subset = 0) const;
private:
	// A failed load leaves no buffers, no attribute ranges and texture row 0,
	// so a retained failed mesh draws nothing and never indexes row -1.
	void ResetToEmpty();
	std::vector<float> vertices_;
	std::vector<std::uint16_t> indices_;
	CachedDeviceResource11<textured_draw11::Geometry> geometry_;
	TMVector2 effectUvOffset_{};
	unsigned skinInfluences_ = 0;
	unsigned skinPalette_ = 0;

public:
	int m_bEffect;
	int m_bDummy;
	unsigned int m_sizeVertex;
	unsigned int m_dwFVF;
	unsigned int m_dwAttCount;
	msa_load::Range m_AttRange[32];
	int m_nTextureIndex[32];
	unsigned int m_dwLastUsedTime;
	unsigned int m_dwShowTime;
	int m_nMeshType;
	float m_fScaleH;
	float m_fScaleV;
	TMVector3 m_vecCenter;
	float m_fRadius;
	float m_fMaxX;
	float m_fMinX;
	float m_fMaxY;
	float m_fMinY;
	float m_fMaxZ;
	float m_fMinZ;
	int m_bFirst;
};
