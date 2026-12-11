#pragma once

#include <memory>
#include <vector>

class TMSkinMesh;
class CMesh;
namespace textured_draw11 { struct SkinPassState; }

// Representa um no da hierarquia de frames (ossos) de uma malha animada.
//
// A classe calcula as matrizes combinadas recursivamente e associa cada frame
// aos bones usados por TMSkinMesh. Ela tambem fornece ao renderer matrizes de
// encaixe para armas e efeitos; nao controla regras de animacao ou de combate.
class CFrame
{
public:
	CFrame(DWORD id);
	~CFrame();

	CFrame* FindFrame(DWORD dwID);
	HRESULT InvalidateDeviceObjects();
	int Render(bool modulateTextureAlpha, const textured_draw11::SkinPassState* skinPass);
	void AddFrame(CFrame* pframe);
	void AttachMesh(CMesh* mesh);
	void LinkBones(CFrame* root);
	void UpdateFrames(WydMATRIX* matCur);

public:
	DWORD m_dwID;
	DWORD m_dwParentID;
	WydMATRIX m_matRot;
	WydMATRIX m_matCombined;

	// Ligacoes nao proprietarias da arvore. O destrutor deste no nao libera
	// irmaos nem filhos; o dono da hierarquia administra esse lifecycle.
	CFrame* m_pSibling;
	CFrame* m_pFirstChild;

	// Recurso pertencente ao frame. O destrutor e InvalidateDeviceObjects
	// liberam a malha quando ela estiver presente.
	CMesh* m_pMesh;

	// Referencia nao proprietaria ao skin que recebe bones e pontos de encaixe.
	TMSkinMesh* m_pParentSkin;

private:
	std::unique_ptr<std::vector<std::unique_ptr<CMesh>>> m_extraMeshes;
};
