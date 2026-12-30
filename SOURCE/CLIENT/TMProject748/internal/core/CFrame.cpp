#include "pch.h"
#include "CMesh.h"
#include "TMSkinMesh.h"
#include "CFrame.h"
#include "TMGlobal.h"
#include "TMHuman.h"
#include "TMEffectSWSwing.h"

CFrame::CFrame(DWORD id)
{
	m_dwID = id;
	m_dwParentID = 0;
	WydMatrixIdentity(&m_matRot);
	WydMatrixIdentity(&m_matCombined);

	m_pSibling = nullptr;
	m_pFirstChild = nullptr;
	m_pMesh = nullptr;
	m_pParentSkin = nullptr;
}

CFrame::~CFrame()
{
	if (m_pMesh != nullptr)
	{
		delete m_pMesh;
		m_pMesh = nullptr;
	}
}

CFrame* CFrame::FindFrame(DWORD dwID)
{
	if (m_dwID == dwID)
		return this;

	if (m_pFirstChild != nullptr)
	{
		CFrame* pframe = m_pFirstChild->FindFrame(dwID);
		if (pframe)
			return pframe;
	}

	if (m_pSibling != nullptr)
	{
		CFrame* pframe = m_pSibling->FindFrame(dwID);
		if (pframe)
			return pframe;
	}

	return nullptr;
}

void CFrame::AttachMesh(CMesh* mesh)
{
	if (m_pMesh)
	{
		if (!m_extraMeshes)
			m_extraMeshes = std::make_unique<std::vector<std::unique_ptr<CMesh>>>();
		m_extraMeshes->emplace_back(m_pMesh);
	}
	m_pMesh = mesh;
}

int CFrame::Render(bool modulateTextureAlpha, const textured_draw11::SkinPassState* skinPass)
{
	if (m_extraMeshes)
		for (auto& mesh : *m_extraMeshes)
			mesh->Render(m_matCombined, false, modulateTextureAlpha, skinPass);

	if (m_pMesh != nullptr)
	{
		WydMATRIX matrixComb = m_matCombined;
		const int boneAniIndex = m_pParentSkin ? m_pParentSkin->m_nBoneAniIndex : -1;
		const bool hasHandBones = boneAniIndex >= 0 && boneAniIndex < 19;
		const auto* pHuman = m_pParentSkin ? m_pParentSkin->HumanOwner() : nullptr;
		if (hasHandBones && m_dwID == g_dwHandIndex[boneAniIndex][0])
		{
			WydMATRIX matrix;
			WydMATRIX matTrans;
			if (m_pParentSkin->m_cRotate[0] == 1)
			{
				WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail, 0.01f, 0.0f);
				WydMatrixRotationYawPitchRoll(&matrix, 0, 0, WydToRadian(180));
			}
			else
			{
				float fShield = 0.0f;
				if (m_pParentSkin->m_Look.Mesh7 > 1700
					&& m_pParentSkin->m_Look.Mesh7 <= 1800)
				{
					fShield = -0.05f;
				}

				WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail, fShield + 0.01f, 0);
				WydMatrixRotationYawPitchRoll(&matrix, WydToRadian(180), 0, 0);
			}

			WydMatrixMultiply(&matrix, &matTrans, &matrix);
			WydMatrixMultiply(&matrixComb, &matrix, &m_matCombined);

			if (m_pParentSkin->m_pRoot && m_pParentSkin->m_pSwingEffect[0])
			{
				m_matCombined = matrixComb;
				m_pParentSkin->m_pSwingEffect[0]->m_matEffect = m_matCombined;
				m_pParentSkin->m_pSwingEffect[0]->m_matEffectMat = matrix;
				m_pParentSkin->m_pSwingEffect[0]->m_matEffectCombine = m_pParentSkin->m_pRoot->m_matRot;
				m_pParentSkin->m_pSwingEffect[0]->m_dwSwingID = m_dwID;

				if (pHuman)
					m_pParentSkin->m_pSwingEffect[0]->m_nWeaponType = pHuman->m_nWeaponTypeR;
			}
		}
		if (hasHandBones && m_dwID == g_dwHandIndex[boneAniIndex][1])
		{
			WydMATRIX mat{};
			WydMATRIX matTrans{};

			if (m_pParentSkin->m_cRotate[1] == 1)
			{
				WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail, 0.01f, 0.0f);
				WydMatrixRotationYawPitchRoll(&mat, 3.1415927f, 0.0f, 0.0f);
			}
			else
			{
				if (m_pParentSkin->m_nBoneAniIndex == 6)
				{
					WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail * 0.5f, -0.01f, 0.0f);
				}
				else if (m_pParentSkin->m_nBoneAniIndex == 9)
				{
					WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail * 1.6f, 0.03f, 0.0f);
				}
				else
				{
					WydMatrixTranslation(&matTrans, -m_pParentSkin->m_fLenDetail, -0.01f, 0.0f);
				}

				if (m_pParentSkin->m_nBoneAniIndex == 1)
				{
					WydMatrixRotationYawPitchRoll(&mat, -0.2617994f, -0.17453294f, 3.1415927f);
				}
				else if (m_pParentSkin->m_nBoneAniIndex == 6)
				{
					WydMatrixRotationYawPitchRoll(&mat, -0.34906587f, 0.0f, 3.1415927f);
				}
				else
				{
					WydMatrixRotationYawPitchRoll(&mat, 0, 0, 3.1415927f);
				}
			}
			WydMatrixMultiply(&mat, &matTrans, &mat);
			WydMatrixMultiply(&matrixComb, &mat, &m_matCombined);

			if (m_pParentSkin->m_pRoot && m_pParentSkin->m_pSwingEffect[1])
			{
				m_matCombined = matrixComb;
				m_pParentSkin->m_pSwingEffect[1]->m_matEffect = m_matCombined;
				m_pParentSkin->m_pSwingEffect[1]->m_matEffectMat = mat;
				m_pParentSkin->m_pSwingEffect[1]->m_matEffectCombine = m_pParentSkin->m_pRoot->m_matRot;
				m_pParentSkin->m_pSwingEffect[1]->m_dwSwingID = m_dwID;

				if (pHuman)
					m_pParentSkin->m_pSwingEffect[1]->m_nWeaponType = pHuman->m_nWeaponTypeL;
			}
		}
		if (pHuman && (boneAniIndex == 0 || boneAniIndex == 1 || boneAniIndex == 2 || boneAniIndex == 4)
			&& pHuman->m_cWeapon == 1
			&& (m_pMesh->m_dwID == g_dwHandIndex[boneAniIndex][0] ||
				m_pMesh->m_dwID == g_dwHandIndex[boneAniIndex][1]))
		{
			m_pMesh->Render(matrixComb, true, false, skinPass);
			WydMATRIX matrixScale;
			WydMatrixScaling(&matrixScale,
				pHuman->m_fScale + 0.05f,
				pHuman->m_fScale + 0.05f,
				pHuman->m_fScale + 0.05f);

			WydMatrixMultiply(&matrixScale, &matrixScale, &matrixComb);

			m_pMesh->Render(matrixScale, true, false, skinPass);
		}
		else
		{
			m_pMesh->Render(matrixComb, false, modulateTextureAlpha, skinPass);
		}
	}

	if (m_pSibling != nullptr)
		m_pSibling->Render(modulateTextureAlpha, skinPass);
	if (m_pFirstChild != nullptr)
		m_pFirstChild->Render(modulateTextureAlpha, skinPass);

	return 1;
}

void CFrame::AddFrame(CFrame* pframe)
{
	if (m_pFirstChild != nullptr)
	{
		pframe->m_pSibling = m_pFirstChild->m_pSibling;
		m_pFirstChild->m_pSibling = pframe;
	}
	else
		m_pFirstChild = pframe;
}

void CFrame::LinkBones(CFrame* root)
{
	const auto link = [root](CMesh& mesh)
	{
		for (DWORD i = 0; i < mesh.m_numPalette; ++i)
		{
			if (auto* frame = root->FindFrame(mesh.m_dwNames[i]))
				mesh.m_pBoneOffset[i] = &frame->m_matCombined;
		}
	};
	if (m_pMesh)
		link(*m_pMesh);
	if (m_extraMeshes)
		for (auto& mesh : *m_extraMeshes)
			link(*mesh);

	if (m_pFirstChild != nullptr)
		m_pFirstChild->LinkBones(root);
	if (m_pSibling != nullptr)
		m_pSibling->LinkBones(root);
}

namespace
{
// The bone gives its position, with an offset in its own axes, to one effect point of the owner.
struct BonePoint
{
	int Skeleton;
	DWORD Bone;
	int Point;
	float X, Y, Z;
};

constexpr BonePoint kBonePoints[] = {
	{ 2, 8, 0, 0.0f, 0.2f, 0.0f }, { 2, 27, 1 }, { 2, 32, 2 },
	{ 4, 8, 0, -0.5f }, { 4, 25, 1 }, { 4, 31, 2 },
	{ 6, 18, 0, 0.0f, 0.5f, 0.5f },
	{ 7, 6, 0 }, { 7, 7, 1 }, { 7, 12, 2 }, { 7, 18, 3 }, { 7, 23, 4 }, { 7, 28, 5 },
	{ 8, 33, 0 }, { 8, 34, 1 }, { 8, 35, 2 }, { 8, 40, 3 }, { 8, 41, 4 }, { 8, 42, 5 }, { 8, 5, 6 },
	{ 20, 8, 0 }, { 20, 9, 1 }, { 20, 13, 2 }, { 20, 16, 3 }, { 20, 11, 4 }, { 20, 18, 5 }, { 20, 24, 6 }, { 20, 31, 7 },
	{ 20, 7, 8, 0.05f, 0.37f, 0.1f }, { 20, 7, 9, 0.05f, 0.37f, -0.1f }, { 20, 7, 10, 0.05f, 0.37f, 0.0f },
	{ 22, 25, 0 },
	{ 25, 6, 0 },
	{ 26, 14, 0, 0.25f, 0.15f, 0.0f }, { 26, 22, 1, 0.25f, 0.15f, 0.0f },
	{ 28, 10, 0 },
	{ 29, 8, 0 },
	{ 31, 14, 0, 0.3f, 0.1f, 0.0f }, { 31, 19, 1, 0.3f, 0.1f, 0.0f }, { 31, 24, 2, 0.3f, 0.1f, 0.0f },
	{ 31, 29, 3, 0.3f, 0.1f, 0.0f }, { 31, 10, 4, -0.5f, -0.25f, 0.1f },
	{ 41, 4, 0, 0.0f, 0.0f, -0.4f }, { 41, 9, 1, 0.0f, 0.0f, -0.4f }, { 41, 12, 2, 0.0f, 0.0f, -0.4f },
	{ 45, 8, 8, -0.5f, 0.0f, 0.05f }, { 45, 14, 9, -0.1f, 0.0f, -0.1f }, { 45, 20, 10, -0.1f, 0.0f, -0.1f },
	{ 46, 8, 8, 0.11f, 0.059f, 0.15f }, { 46, 8, 9, 0.11f, -0.029f, 0.15f }, { 46, 9, 10, -0.11f, 0.02f, -0.15f },
};

// The points of the skeletons with two hands. Two of them differ in the height of the points 8 and 9.
constexpr BonePoint kHumanPoints[] = {
	{ 0, 8, 0, 0.4f, 0.2f, 0.0f }, { 0, 8, 8, 0.16f, 0.08f, 0.035f }, { 0, 8, 9, 0.16f, 0.08f, -0.035f },
	{ 0, 8, 10, 0.07f, 0.1f, 0.0f }, { 0, 7, 1 }, { 0, 29, 2 }, { 0, 34, 3 },
};

// The bone that carries the attached model.
struct AttachmentBone { int Skeleton; DWORD Bone; };
constexpr AttachmentBone kAttachmentBones[] = {
	{ 0, 6 }, { 1, 6 }, { 2, 7 }, { 3, 9 }, { 4, 7 }, { 8, 16 }, { 25, 3 }, { 28, 3 }, { 29, 5 }, { 29, 7 },
	{ 30, 4 }, { 31, 4 }, { 38, 3 }, { 39, 7 }, { 40, 15 }, { 48, 1 }, { 49, 3 }, { 50, 2 }, { 51, 4 },
	{ 52, 3 }, { 54, 6 }, { 56, 6 }, { 57, 6 }, { 59, 29 },
};

// The bones of the mount with flames, in the order of the flame points.
constexpr DWORD kMountFlameBones[] = { 33, 16, 11, 21, 26, 5, 2 };

bool HasHumanPoints(int skeleton)
{
	return skeleton == 0 || skeleton == 1 || skeleton == 54 || skeleton == 56 || skeleton == 57;
}

// Some models use other axes for the attached model.
WydMATRIX AttachmentMatrix(int skeleton, const WydMATRIX& bone)
{
	WydMATRIX result = bone;
	const auto row = [&](int target, int source, float sign) {
		for (int column = 0; column < 4; ++column)
			result.m[target][column] = bone.m[source][column] * sign;
	};
	switch (skeleton)
	{
	case 48:
		row(0, 1, 1.0f); row(1, 2, -1.0f); row(2, 0, 1.0f);
		break;
	case 49: case 50: case 52:
		row(0, 0, -1.0f); row(1, 2, -1.0f); row(2, 1, 1.0f);
		break;
	case 51:
		row(1, 2, 1.0f); row(2, 1, 1.0f);
		break;
	}
	return result;
}
}

// Gives the owner the points of its effects and of the attached model.
void CFrame::PublishBone()
{
	const int skeleton = m_pParentSkin->m_nBoneAniIndex;
	const auto position = [&](float x, float y, float z) {
		WydVECTOR4 out;
		const WydVECTOR3 in(x, y, z);
		WydVec3Transform(&out, &in, &m_matCombined);
		return TMVector3{ out.x, out.y, out.z };
	};
	auto& points = m_pParentSkin->m_pOwner->m_vecTempPos;

	if (HasHumanPoints(skeleton))
	{
		const auto& hands = g_dwHandIndex[skeleton];
		if (hands[0] != 0 && m_dwID == hands[0])
			points[6] = position(0.0f, 0.0f, 0.0f);
		else if (hands[1] != 0 && m_dwID == hands[1])
			points[7] = position(0.0f, 0.0f, 0.0f);
		else for (const auto& entry : kHumanPoints)
		{
			if (entry.Bone != m_dwID)
				continue;
			const bool lower = skeleton < 2 && (entry.Point == 8 || entry.Point == 9);
			points[entry.Point] = position(entry.X, lower ? 0.079f : entry.Y, entry.Z);
		}
	}
	else for (const auto& entry : kBonePoints)
		if (entry.Skeleton == skeleton && entry.Bone == m_dwID)
			points[entry.Point] = position(entry.X, entry.Y, entry.Z);

	if (skeleton == 38)
	{
		for (int index = 0; index < static_cast<int>(std::size(kMountFlameBones)); ++index)
		{
			if (kMountFlameBones[index] != m_dwID)
				continue;
			if (auto* owner = m_pParentSkin->HumanOwner())
			{
				const TMVector3 flame = position(0.0f, 0.0f, 0.0f);
				if (m_pParentSkin == owner->m_pMount)
					owner->UpdateMountFlame(index, flame);
				else if (owner->m_nSkinMeshType == 38)
					owner->m_vecTempPos[index] = flame;
			}
		}
	}

	if (skeleton == 20 && m_dwID == (m_pParentSkin->m_Look.Mesh0 == 7 ? 3u : 4u))
		m_pParentSkin->m_OutMatrix = m_matCombined;
	for (const auto& entry : kAttachmentBones)
		if (entry.Skeleton == skeleton && entry.Bone == m_dwID)
			m_pParentSkin->m_OutMatrix = AttachmentMatrix(skeleton, m_matCombined);
}

void CFrame::UpdateFrames(WydMATRIX* matCur)
{
	WydMatrixMultiply(&m_matCombined, &m_matRot, matCur);

	if (m_pParentSkin != nullptr && m_pParentSkin->m_pOwner != nullptr)
		PublishBone();

	if (m_pFirstChild != nullptr)
	{
		if (m_matCombined.m[0][0] <= 1000.0f && m_matCombined.m[0][0] >= -1000.0f)
		{
			m_pFirstChild->UpdateFrames(&m_matCombined);
		}
	}

	if (m_pSibling != nullptr)
	{
		m_pSibling->UpdateFrames(matCur);
	}
}
