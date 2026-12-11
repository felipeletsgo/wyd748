#pragma once

class TMMesh;
class TMSkinMesh;
namespace textured_draw11 { struct SkinPassState; }

// Renderable skin part with material, bone palette and equipment markers.
// Preserve the public layout for compatibility.
class CMesh
{
public:
	// pParentSkin is borrowed and must outlive this part.
	CMesh(TMSkinMesh* pParentSkin);
	~CMesh();

	// Render with the requested brightness mode and return an integer status.
	virtual int Render(const WydMATRIX& world, bool bright, bool modulateTextureAlpha = false,
		const textured_draw11::SkinPassState* skinPass = nullptr);

	// Load the named mesh without modifying or owning the caller's path buffer.
	int LoadMesh(char* file);
	// Prepare effect resources after loading the mesh.
	int InitEffect();
private:
	bool PrepareDraw(int& textureIndex, char& alpha) const;

public:
	// All resource pointers are borrowed. MeshManager owns m_pMesh, m_pBoneMatrix
	// and m_dwNames; CFrame owns the matrices referenced by m_pBoneOffset.
	// Consumers must detach before the corresponding owner releases resources.
	TMMesh* m_pMesh;
	DWORD m_dwID;
	DWORD m_numPalette;
	WydMATRIX* m_pBoneMatrix;
	WydMATRIX* m_pBoneOffset[40];
	DWORD* m_dwNames;
	DWORD m_numFaceInflunce;
	int m_bMeshGenerated;
	TMSkinMesh* m_pParentSkin;
	short m_sMultiType;
	short m_sLegendType;
	int m_nTextureIndex;
	DWORD m_numFaces;
	int m_nSkinMeshIndex;
	bool m_bHead;
	bool m_bMount;
	bool m_god2cos;
	int m_god2Alpha;
	int m_god2Red;
	int m_god2Green;
	int m_god2Brue;
	int m_bSheild;
};
