#pragma once
#include "../../application/EffectEmissionClock.h"
#include "../effects/core/EffectTiming.h"

#include "Structures.h"
#include "SkinAnimationIndex.h"
#include <vector>

class CFrame;
namespace textured_draw11 { struct SkinPassState; }
class TMHuman;
class TMObject;
class TMEffectSWSwing;

constexpr auto MAX_FRAME_TO_ANIMATE = 100;

class TMSkinMesh
{
public:
	TMSkinMesh(LOOK_INFO* pLook, SANC_INFO* pSanc, int nBoneAniIndex, int bExpand, SANC_INFO* pColor, short nMeshType, short nCos, int mount);
	~TMSkinMesh();

	HRESULT RestoreDeviceObjects();

	void FrameMove(unsigned int dwServerTime);
	void InitMaterial(WydMaterial material);
	int Render(float fLen, float fScale, float fLen2, bool modulateTextureAlpha = false,
		const textured_draw11::SkinPassState* skinPass = nullptr);

	HRESULT InvalidateDeviceObjects();

	int SetAnimation(int nIndex);
	void RestartAnimationOnNextSelection() { m_restartAnimation = true; }

	void SetPosition(float fX, float fY, float fZ);

	void SetAngle(WydVECTOR3 vAngle);
	void SetAngle(float fYaw, float fPitch, float fRoll);

	void SetSwingMatrix();
	void RetireSwingEffect(int hand);
	void SetVecMantua(int nType, int nSkinIndex);
	
private:
	void RenderSkinMeshEffect();
	void RenderEffect_HorseFireLeg();
    effect_emission::Clock m_mountEffectEmission;
    unsigned int m_lastDragonMountEffectTime{};
	void SetHardcoreMantle(char* szTexture, char* szName);
	void SetOldCostume(int costype, char* szTexture, char* szName);
	void SetRenewOldCostume(int costype, char* szTexture, char* szName);
	void SetCostume(int Costype, char* szTexture, char* szName);
	int MantleException(char* texture);
	BOOL God2Exception(int i);

public:
	int m_nBoneAniIndex;
	int m_bMeshGenerated;
	int m_bExpand;
	WydVECTOR3 m_vPosition;
	WydVECTOR3 m_vAngle;
	WydVECTOR3 m_vScale;
	// Largest absolute coordinate of any attached part, before instance scale.
	float m_partExtent{};
	int m_bBaseMat;
	WydMATRIX m_BaseMatrix;
	WydMATRIX m_OutMatrix;
	CFrame* m_pRoot;
	CFrame* m_pframeToAnimate[MAX_FRAME_TO_ANIMATE]{};
	LOOK_INFO m_Look;
	SANC_INFO m_Sanc;
	SANC_INFO m_Color;
	WydMaterial m_materials;
	int m_nAniBaseIndex;
	int m_nAniIndex;
	unsigned int m_dwStartTime;
	unsigned int m_dwOffset;
	unsigned int m_dwFPS;
	unsigned int m_dwStartOffset;
	unsigned int m_dwLastUsedTime;
	unsigned int m_dwShowTime;
	// Effect skins also store a non-human owner here (TMEffectSkinMesh). Read
	// TMHuman fields only through HumanOwner, which checks the object type.
	TMObject* m_pOwner;
	TMHuman* HumanOwner() const;
	TMEffectSWSwing* m_pSwingEffect[2];
	float m_fLenDetail;

	static int m_nSmooth;

	char m_cRotate[2];
	char m_cEnableMultiTex;
	char m_cDefaultAlpha;
	WydMATRIX m_matMantua;
	short m_nMeshType;
	short m_nCosType;
	int m_bMount;

private:
	effect_timing::AgeClock m_emissivePulseClock;
	skin_animation::PoseSample m_lastPoseSample;
	skin_animation::PoseSample m_blendSample;
	bool m_restartAnimation = false;
	void ReleaseFrames();
	std::vector<CFrame*> m_ownedFrames;
	int m_Cos;
};
