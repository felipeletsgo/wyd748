#include "pch.h"
#include "CFrame.h"
#include "TMObject.h"
#include "TMEffectSWSwing.h"
#include "TMSkinMesh.h"
#include "TMSkinMeshCostumes.h"
#include "CostumeSelection.h"
#include "TMGlobal.h"
#include "TMEffectBillBoard.h"
#include "TMHuman.h"
#include "HumanAnglePolicy.h"
#include "CMesh.h"
#include "TMMesh.h"
#include "TMLog.h"
#include "../../application/SkinFrameValidation.h"

int TMSkinMesh::m_nSmooth = 1;

TMSkinMesh::TMSkinMesh(LOOK_INFO* pLook, SANC_INFO* pSanc, int nBoneAniIndex, int bExpand, SANC_INFO* pColor, short nMeshType, short nCos, int mount)
{
	m_nBoneAniIndex = nBoneAniIndex;
	m_bExpand = bExpand;
	m_bMeshGenerated = 0;
	m_bBaseMat = 0;
	m_cDefaultAlpha = 1;

	m_vPosition = WydVECTOR3(0.0f, 0.0f, 0.0f);
	m_vAngle = WydVECTOR3(0.0f, 0.0f, 0.0f);
	m_vScale = WydVECTOR3(1.0f, 1.0f, 1.0f);

	m_pRoot = nullptr;
	m_nAniBaseIndex = 0;
	m_dwLastUsedTime = 0;
	m_dwShowTime = 0;
	m_nAniIndex = 0;
	m_dwFPS = 30;
	m_dwStartOffset = 0;
	m_pOwner = 0;

	memcpy(&m_Look, pLook, sizeof(m_Look));

	if (pSanc)
		memcpy(&m_Sanc, pSanc, sizeof(m_Sanc));
	else
		memset(&m_Sanc, 0, sizeof(m_Sanc));

	// FrameMove reads both values for every skeleton. Characters start their
	// cuts at frame 0; trees, grass and similar skins get a phase offset.
	m_dwStartTime = 0;
	if (nBoneAniIndex >= MAX_ANI_TYPE)
		m_dwStartTime = 500 * (((m_nBoneAniIndex >> 1) % 5) + rand() % 5);

	memset(&m_materials, 0, sizeof(m_materials));

	m_materials.Diffuse.r = 1.0f;
	m_materials.Diffuse.g = 1.0f;
	m_materials.Diffuse.b = 1.0f;
	m_materials.Specular = m_materials.Diffuse;
	m_materials.Power = 0.0f;
	m_materials.Emissive.r = 0.3f;
	m_materials.Emissive.g = 0.3f;
	m_materials.Emissive.b = 0.3f;
	m_dwOffset = 0;
	m_pSwingEffect[0] = 0;
	m_pSwingEffect[1] = 0;
	m_cRotate[0] = 0;
	m_cRotate[1] = 0;

	m_cEnableMultiTex = 1;
	if (m_nBoneAniIndex == 1)
		m_fLenDetail = 0.07f;
	else
		m_fLenDetail = 0.1f;

	if (pColor)
		memcpy(&m_Color, pColor, sizeof(m_Color));
	else
		memset(&m_Color, 0, sizeof(m_Color));

	memset(m_matMantua, 0, sizeof(m_matMantua));

	m_nMeshType = nMeshType;
	m_nCosType = nCos;
	m_bMount = mount;

	WydMatrixIdentity(&m_BaseMatrix);
	WydMatrixIdentity(&m_OutMatrix);
	m_Cos = 1;
}

TMSkinMesh::~TMSkinMesh()
{
	ReleaseFrames();

	for (int hand = 0; hand < 2; ++hand)
		RetireSwingEffect(hand);
}

void TMSkinMesh::RetireSwingEffect(int hand)
{
	auto* swing = m_pSwingEffect[hand];
	if (!swing)
		return;

	m_pSwingEffect[hand] = nullptr;
	swing->m_pParentSkin = nullptr;
	swing->RemoveEnchant();
	if (g_pObjectManager)
		g_pObjectManager->DeleteObject(swing);
	else
		swing->m_cDeleted = 1;
}

void TMSkinMesh::ReleaseFrames()
{
	// ID lookup slots are aliases, not owners (some shipped bones repeat IDs).
	for (auto* frame : m_ownedFrames) delete frame;
	m_ownedFrames.clear();
	memset(m_pframeToAnimate, 0, sizeof(m_pframeToAnimate));
	m_pRoot = nullptr;
}

TMHuman* TMSkinMesh::HumanOwner() const
{
	return m_pOwner && m_pOwner->m_dwObjType == 3
		? static_cast<TMHuman*>(m_pOwner)
		: nullptr;
}

HRESULT TMSkinMesh::RestoreDeviceObjects()
{
	m_partExtent = 0.0f;
	m_bMeshGenerated = 0;
	// Every restore pairs legacy costume parts from the first cycle position.
	m_Cos = 1;
	ReleaseFrames();
	WydMatrixIdentity(&m_OutMatrix);
	if (m_nBoneAniIndex < 0 || m_nBoneAniIndex >= MAX_BONE_ANIMATION_LIST)
		return E_INVALIDARG;
	const auto& animation = MeshManager::m_BoneAnimationList[m_nBoneAniIndex];
	if (!skin_frames::Valid(animation.pBone, animation.numBoneBytes, animation.numBone,
		animation.numParts, animation.szAniName, sizeof(animation.szAniName)))
	{
		LOG_WRITELOG("Invalid skin frame hierarchy index=%d\r\n", m_nBoneAniIndex);
		return E_INVALIDARG;
	}
	m_ownedFrames.reserve(animation.numBone + 1);

	m_pRoot = new CFrame(0);

	if (m_pRoot == nullptr)
		return 0x80004005;

	m_pframeToAnimate[0] = m_pRoot;
	m_ownedFrames.push_back(m_pRoot);
	m_pRoot->m_pParentSkin = this;

	for (size_t i = 0; i < MeshManager::m_BoneAnimationList[m_nBoneAniIndex].numBone; ++i)
	{
		unsigned int parent_ID = MeshManager::m_BoneAnimationList[m_nBoneAniIndex].pBone[2 * i];
		unsigned int parent_temp = parent_ID;
		if (parent_ID == -1)
			parent_ID = 0;

		unsigned int my_ID = MeshManager::m_BoneAnimationList[m_nBoneAniIndex].pBone[2 * i + 1];

		CFrame* tmp = new CFrame(my_ID);
		if (tmp == nullptr)
			return 0x80004005;
		m_ownedFrames.push_back(tmp);

		tmp->m_dwParentID = parent_temp;
		tmp->m_pParentSkin = this;
		m_pframeToAnimate[my_ID] = tmp;

		CFrame* parent = m_pRoot->FindFrame(parent_ID);
		if (parent != nullptr)
			parent->AddFrame(tmp);
	}

	unsigned short* look = (unsigned short*)& m_Look;
	unsigned char* sanc = (unsigned char*)& m_Sanc;
	const auto* costumeRenderer = costume748::FindRenderer(m_nCosType);

	for (unsigned int i = 0; i < animation.numParts; ++i)
	{
		auto names = skin_part::Choose(m_nBoneAniIndex, animation.szAniName, i,
			{ look[2 * i], look[2 * i + 1] & 0xFFF, m_bExpand });
		if (m_nCosType == 100 && m_nBoneAniIndex == 85)
			skin_part::HardcoreMantle(m_Look.Skin0, names);
		skin_part::ReplaceTexture(names.texture);

		const bool handEquipment = m_nBoneAniIndex < 19 && (i == 6 || i == 7);
		const costume748::Part* costumePart = nullptr;
		const auto costumeAction = costume748::ResolvePart(costumeRenderer, i, costumePart);
		if (costumeAction == costume748::PartAction::Skip)
			continue;
		if (costumeAction == costume748::PartAction::Replace)
		{
			strcpy_s(names.texture, costumePart->texture);
			strcpy_s(names.mesh, costumePart->mesh);
		}
		else if (!handEquipment && !costumeRenderer && m_nCosType != 0 && m_nCosType != 100)
			skin_part::BaseCostume(m_nCosType, m_Cos, names);

		if (costumeAction == costume748::PartAction::Replace || (int)* look < 90 || !i || look[2 * i])
		{
			CMesh* tmpMesh = new CMesh(this);

			if (tmpMesh == nullptr)
				return 0x80004005;

			unsigned char nSanc = (unsigned char)sanc[i];
			unsigned char nLegnd = (unsigned char)sanc[i + 8];

			if (nSanc > 15)
				nSanc = 15;
			if (nLegnd > 15)
				nLegnd = 15;

			tmpMesh->m_nTextureIndex = skin_part::FixedTexture(names.texture);
			if (!tmpMesh->m_nTextureIndex)
				tmpMesh->m_nTextureIndex = g_pTextureManager->GetModelTextureIndex(names.texture);

			tmpMesh->m_sMultiType = nSanc;
			tmpMesh->m_sLegendType = nLegnd;

			if (i == 1 && m_Look.Mesh1 == 40)
				tmpMesh->m_bHead = 1;
			if (m_bMount)
				tmpMesh->m_bMount = 1;

			unsigned char nColor = *((unsigned char*)& m_Color.Sanc0 + i);
			if (m_nCosType)
				tmpMesh->m_bHead = 1;

			// Dyes 116..125 replace the legend effect of the part.
			if (nColor >= 116 && nColor <= 125)
				tmpMesh->m_sLegendType = nColor;

			if (handEquipment)
			{
				if (i == 6)
				{
					tmpMesh->m_dwID = g_dwHandIndex[m_nBoneAniIndex][0];
				}
				else if (i == 7)
				{
					tmpMesh->m_dwID = g_dwHandIndex[m_nBoneAniIndex][1];
				}

				CFrame* parent = m_pRoot->FindFrame(tmpMesh->m_dwID);
				if (parent != nullptr)
				{
					parent->AttachMesh(tmpMesh);
					tmpMesh->InitEffect();
				}
				else
				{
					LOG_WRITELOG("Can't Find Parent Node in ID : %d, MshName : %s\r\n", tmpMesh->m_dwID, names.mesh);
					delete tmpMesh;
				}
			}
			else if (tmpMesh->LoadMesh(names.mesh) == 1)
			{
				CFrame* parent = m_pRoot->FindFrame(tmpMesh->m_dwID);

				if (parent)
				{
					m_partExtent = (std::max)(m_partExtent, tmpMesh->m_pMesh->m_fRadius);
					parent->AttachMesh(tmpMesh);
				}
				else
				{
					LOG_WRITELOG("Can't Find Parent Node in ID : %d, MshName : %s\r\n", tmpMesh->m_dwID, names.mesh);
					delete tmpMesh;
				}

			}
			else if (tmpMesh)
			{
				delete tmpMesh;
			}
		}
	}

	m_pRoot->LinkBones(m_pRoot);
	return 0;
}

namespace
{
WydMATRIX MixMatrix(const WydMATRIX& a, int aParts, const WydMATRIX& b, int bParts)
{
	WydMATRIX result;
	for (int row = 0; row < 4; ++row)
		for (int column = 0; column < 4; ++column)
			result.m[row][column] = (a.m[row][column] * aParts + b.m[row][column] * bParts) / static_cast<float>(aParts + bParts);
	return result;
}
}

void TMSkinMesh::FrameMove(unsigned int dwServerTime)
{
	dwServerTime = m_dwStartTime + g_pTimerManager->GetServerTime();
	dwServerTime -= m_dwStartOffset;

	if (m_dwFPS == 0)
		m_dwFPS = 30;

	constexpr unsigned int cutCapacity = sizeof(stBoneAni::numAniCut) / sizeof(stBoneAni::numAniCut[0]);
	if (!skin_animation::ValidSkeleton(m_nBoneAniIndex, MAX_BONE_ANIMATION_LIST))
		return;

	const auto& animation = MeshManager::m_BoneAnimationList[m_nBoneAniIndex];
	const auto numAniFrame = animation.numAniFrame;
	if (!animation.matAnimation || numAniFrame == 0 || numAniFrame > MAX_FRAME_TO_ANIMATE ||
		!skin_animation::ValidCut(m_nAniIndex, animation.numAniTypeCount, cutCapacity))
		return;

	const auto loadedTicks = g_nMaxSizeOffset[m_nBoneAniIndex] / sizeof(WydMATRIX) / numAniFrame;
	unsigned int dwOffset = dwServerTime / m_dwFPS;
	const auto dwMod = skin_animation::PlayableTicks(m_nBoneAniIndex, animation.numAniCut[m_nAniIndex]);

	if (dwMod == 0)
		return;

	dwOffset %= 4 * dwMod;
	const skin_animation::PoseSample sample{m_nAniIndex, static_cast<unsigned int>(m_nAniBaseIndex), dwMod, dwOffset / 4};
	unsigned int tick;
	if (!sample.TryTick(loadedTicks, tick))
		return;

	m_dwOffset = sample.offset;
	m_lastPoseSample = sample;
	const auto addr = numAniFrame * tick;
	if (dwOffset >= 10)
		m_blendSample = {};

	if (dwMod == 1 || !TMSkinMesh::m_nSmooth || g_pDevice->m_fFPS < 10.0f)
	{
		for (size_t Frame = 0; Frame < numAniFrame; ++Frame)
		{
			if (m_pframeToAnimate[Frame] != nullptr)
			{
				const auto* matRot = &animation.matAnimation[Frame + addr];
				m_pframeToAnimate[Frame]->m_matRot = *matRot;
			}
		}
		m_bMeshGenerated = 1;
		return;
	}

	unsigned int previousTick = 0;
	const bool useQuaternion = m_nBoneAniIndex == 1 || m_nBoneAniIndex == 0;
	const bool blend = m_blendSample.cut > 0 &&
		(!useQuaternion || animation.matQuaternion) && m_blendSample.TryTick(loadedTicks, previousTick);
	const auto previousAddress = numAniFrame * previousTick;
	const auto nextAddress = (sample.base + (sample.offset + 1) % sample.count) * numAniFrame;
	for (size_t j = 0; j < numAniFrame; ++j)
	{
		if (m_pframeToAnimate[j] == nullptr)
			continue;

		const auto* matRot = &animation.matAnimation[j + addr];
		if (!blend)
		{
			// Each animation tick has four smoothing steps.
			const int step = dwOffset % 4;
			m_pframeToAnimate[j]->m_matRot = step == 0 ? matRot[0]
				: MixMatrix(matRot[0], 4 - step, animation.matAnimation[j + nextAddress], step);
			continue;
		}

		const int elapsed = dwOffset;
		const int remaining = 10 - elapsed;
		auto& frame = m_pframeToAnimate[j]->m_matRot;
		const WydMATRIX mixed = MixMatrix(matRot[0], elapsed, animation.matAnimation[j + previousAddress], remaining);
		if (useQuaternion)
		{
			WydQUATERNION rotation;
			WydQuaternionSlerp(&rotation, &animation.matQuaternion[j + addr],
				&animation.matQuaternion[j + previousAddress], (float)remaining / 10.0f);
			WydMatrixRotationQuaternion(&frame, &rotation);
			frame._41 = mixed._41;
			frame._42 = mixed._42;
			frame._43 = mixed._43;
		}
		else
			frame = mixed;
	}
	m_bMeshGenerated = 1;
}

void TMSkinMesh::InitMaterial(WydMaterial material)
{
	m_materials = material;
}

int TMSkinMesh::Render(float fLen, float fScale, float fLen2, bool modulateTextureAlpha,
	const textured_draw11::SkinPassState* skinPass)
{
	if (m_bMeshGenerated == 0)
		return 0;

	if (m_pRoot == nullptr)
		return 0;

	if (m_bBaseMat >= 1 && m_bBaseMat <= 5)
	{
		m_pRoot->m_matRot = m_BaseMatrix;
		WydMATRIX matPos;
		WydMATRIX matScale;
		WydMATRIX matTemp;
		WydMatrixIdentity(&matTemp);
		WydMatrixScaling(&matScale, fScale, fScale, fScale);
		WydMatrixTranslation(&matPos, fLen2, fLen, 0);
		WydMatrixMultiply(&matTemp, &m_matMantua, &matPos);
		WydMatrixMultiply(&matTemp, &matTemp, &matScale);
		WydMatrixMultiply(&m_pRoot->m_matRot, &matTemp, &m_pRoot->m_matRot);
	}
	else
	{
		WydMATRIX matTemp;
		WydMATRIX matScale;
		WydMatrixIdentity(&m_pRoot->m_matRot);
		WydMatrixIdentity(&matTemp);
		WydMatrixTranslation(&m_pRoot->m_matRot, m_vPosition.x, m_vPosition.y, m_vPosition.z);
		if (m_nBoneAniIndex >= 45 && m_nBoneAniIndex <= 57)
		{
			if (m_nBoneAniIndex == 47)
			{
				m_vScale.x = 1.5f;
				m_vScale.y = 1.5f;
				m_vScale.z = 1.5f;
			}
			if ((m_nBoneAniIndex == 45 && m_nAniIndex != 7 && m_nAniIndex != 8 && m_nAniIndex != 9) 
				|| m_nBoneAniIndex != 45)
			{				
				WydMatrixRotationYawPitchRoll(&matTemp, m_vAngle.y + WydToRadian(90), m_vAngle.x, m_vAngle.z);
			}
		}
		else
		{		
			WydMatrixRotationYawPitchRoll(
				&matTemp,
				m_vAngle.y - WydToRadian(90),
				m_vAngle.x - WydToRadian(90),
				m_vAngle.z);
		}

		WydMatrixScaling(&matScale, m_vScale.x, m_vScale.y, m_vScale.z);
		TMHuman* pHumanOwner = HumanOwner();
		if (human_angle::MirrorBodyZ(m_nMeshType,
			pHumanOwner ? pHumanOwner->m_nWeaponTypeL : 0, pHumanOwner != nullptr))
		{
			WydMATRIX matFlip;
			WydMatrixIdentity(&matFlip);
			matFlip._33 = -1.0f;
			WydMatrixMultiply(&matScale, &matScale, &matFlip);
		}
		WydMatrixMultiply(&matTemp, &matTemp, &matScale);
		WydMatrixMultiply(&m_pRoot->m_matRot, &matTemp, &m_pRoot->m_matRot);
	}

	WydMATRIX mCur;
	WydMatrixIdentity(&mCur);

	if (m_nBoneAniIndex == 44)
	{
		constexpr unsigned int periodMs = 3000;
		const auto age = m_emissivePulseClock.Advance(g_pTimerManager->GetServerTime());
		const float phase = static_cast<float>(age % periodMs) / periodMs;
		const float emissive = 0.4f + 0.5f * sinf(WydToRadian(180) * phase);

		WydMaterial materials{};
		materials.Diffuse.r = 1.0f;
		materials.Diffuse.g = 1.0f;
		materials.Diffuse.b = 1.0f;
		materials.Specular.r = m_materials.Diffuse.r;
		materials.Specular.g = m_materials.Diffuse.g;
		materials.Specular.b = m_materials.Diffuse.b;
		materials.Specular.a = m_materials.Diffuse.a;
		materials.Power = 0.0f;
		materials.Emissive.r = emissive;
		materials.Emissive.g = emissive;
		materials.Emissive.b = emissive;
		InitMaterial(materials);
	}

	if (!skinPass)
		g_pDevice->SetRenderState(D3DRENDERSTATETYPE::D3DRS_FOGENABLE, g_pDevice->m_bFog);
	m_pRoot->UpdateFrames(&mCur);
	m_pRoot->Render(modulateTextureAlpha, skinPass);
	RenderSkinMeshEffect();
	return 1;
}

int TMSkinMesh::SetAnimation(int nIndex)
{
	constexpr unsigned int cutCapacity = sizeof(stBoneAni::numAniCut) / sizeof(stBoneAni::numAniCut[0]);
	if (!skin_animation::ValidSkeleton(m_nBoneAniIndex, MAX_BONE_ANIMATION_LIST) ||
		!skin_animation::ValidCut(nIndex, MeshManager::m_BoneAnimationList[m_nBoneAniIndex].numAniTypeCount, cutCapacity))
		return 0;

	if (m_nAniIndex == nIndex && !m_restartAnimation)
		return 0;

	m_blendSample = m_restartAnimation ? skin_animation::PoseSample{} : m_lastPoseSample;
	m_restartAnimation = false;

	m_dwStartOffset = g_pTimerManager->GetServerTime();
	m_nAniIndex = nIndex;
	m_nAniBaseIndex = 0;

	for (int i = 0; i < m_nAniIndex; ++i)
		m_nAniBaseIndex += MeshManager::m_BoneAnimationList[m_nBoneAniIndex].numAniCut[i];

	if (m_pOwner != nullptr)
	{
		if (m_nBoneAniIndex < 19)
			SetSwingMatrix();
	}

	return 1;
}

void TMSkinMesh::SetPosition(float fX, float fY, float fZ)
{
	m_vPosition.x = fX;
	m_vPosition.y = fY;
	m_vPosition.z = fZ;
}

void TMSkinMesh::SetAngle(WydVECTOR3 vAngle)
{
	m_vAngle = vAngle;
}

void TMSkinMesh::SetAngle(float fYaw, float fPitch, float fRoll)
{
	m_vAngle.x = fYaw;
	m_vAngle.y = fPitch;
	m_vAngle.z = fRoll;
}

void TMSkinMesh::SetSwingMatrix()
{
	constexpr unsigned int cutCapacity = std::size(stBoneAni{}.numAniCut);
	if ((!m_pSwingEffect[0] && !m_pSwingEffect[1]) || m_nBoneAniIndex < 0 ||
		m_nBoneAniIndex >= 19 || m_nAniBaseIndex < 0)
		return;

	const auto& animation = MeshManager::m_BoneAnimationList[m_nBoneAniIndex];
	const auto bones = animation.numAniFrame;
	if (!animation.matAnimation || bones == 0 || bones > MAX_FRAME_TO_ANIMATE ||
		!skin_animation::ValidCut(m_nAniIndex, animation.numAniTypeCount, cutCapacity))
		return;

	const auto loadedTicks = g_nMaxSizeOffset[m_nBoneAniIndex] / sizeof(WydMATRIX) / bones;
	const auto baseTick = static_cast<std::size_t>(m_nAniBaseIndex);
	if (baseTick >= loadedTicks)
		return;
	const auto* matrices = animation.matAnimation + bones * baseTick;

	for (int hand = 0; hand < 2; ++hand)
	{
		auto* swing = m_pSwingEffect[hand];
		if (!swing)
			continue;

		swing->m_nNumTicks = 0;
		for (auto& rotation : swing->m_matRot)
			WydMatrixIdentity(&rotation);

		const auto handBone = g_dwHandIndex[m_nBoneAniIndex][hand];
		if (handBone >= bones || swing->m_dwNumIndex > std::size(swing->m_dwIndices))
			continue;

		// The last parent entry is the chain terminator.
		const auto parents = swing->m_dwNumIndex ? swing->m_dwNumIndex - 1 : 0;
		if (std::any_of(swing->m_dwIndices, swing->m_dwIndices + parents,
			[bones](unsigned int bone) { return bone >= bones; }))
			continue;

		const auto ticks = (std::min)({ static_cast<std::size_t>(animation.numAniCut[m_nAniIndex]),
			loadedTicks - baseTick, std::size(swing->m_matRot) });
		for (std::size_t tick = 0; tick < ticks; ++tick)
		{
			const auto* pose = matrices + bones * tick;
			auto rotation = pose[handBone];
			for (unsigned int parent = 0; parent < parents; ++parent)
				rotation = rotation * pose[swing->m_dwIndices[parent]];
			swing->m_matRot[tick] = rotation;
		}
		swing->m_nNumTicks = static_cast<int>(ticks);
	}
}

void TMSkinMesh::SetVecMantua(int nType, int nSkinIndex)
{
	m_bBaseMat = nType;
	float fMantuaUp = 0.0f;
	switch (nSkinIndex)
	{
	case 25:
		fMantuaUp = 0.1f;
		break;
	case 28:
		fMantuaUp = 0.15f;
		break;
	case 20:
		fMantuaUp = 0.5f;
		break;
	case 39:
		fMantuaUp = 0.25f;
		break;
	case 29:
		fMantuaUp = 0.18f;
		break;
	case 31:
		fMantuaUp = 0.15f;
		break;
	case 30:
		fMantuaUp = 0.25f;
		break;
	case 38:
		fMantuaUp = 0.26f;
		break;
	case 40:
		fMantuaUp = 0.18f;
		break;
	}

	switch (nType)
	{
	case 1:
		WydMatrixRotationYawPitchRoll(&m_matMantua, -WydToRadian(90), fMantuaUp + -WydToRadian(180), 0);
		break;
	case 2:
		WydMatrixRotationYawPitchRoll(&m_matMantua, -WydToRadian(90), fMantuaUp + WydToRadian(90), 0);
		break;
	case 3:
		WydMatrixRotationYawPitchRoll(
			&m_matMantua,
			WydToRadian(90),
			(fMantuaUp + -WydToRadian(90)) - (fMantuaUp + WydToRadian(30)),
			0);
		break;
	case 4:
		WydMatrixRotationYawPitchRoll(&m_matMantua, WydToRadian(90), -1.3707963f, 0);
		break;
	case 5:
		WydMatrixRotationYawPitchRoll(&m_matMantua, -WydToRadian(90), 1.9707963f, 0);
		break;
	}
}

void TMSkinMesh::RenderSkinMeshEffect()
{
	if (!m_bMount)
		return;

	auto* owner = HumanOwner();
	if (!owner || owner->m_pMount != this || !owner->m_cMount ||
		!g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)
		return;

	if (m_nBoneAniIndex == 31 && m_Look.Mesh0 == 8)
		RenderEffect_HorseFireLeg();
	else if (m_nBoneAniIndex == 20 && m_Look.Mesh0 == 6 && owner->m_bVisible == 1)
		owner->RenderEffect_BoneDragon(g_pTimerManager->GetServerTime(), m_lastDragonMountEffectTime);
	else if (m_nBoneAniIndex == 28 && m_Look.Mesh0 == 3)
		owner->RenderEffect_Pig_Wolf(g_pTimerManager->GetServerTime(), m_mountEffectEmission);
}

void TMSkinMesh::RenderEffect_HorseFireLeg()
{
	TMEffectBillBoard* mpBill[4];

    for (unsigned int emission = m_mountEffectEmission.Steps(g_pTimerManager->GetServerTime(), m_pOwner && m_pOwner->m_bVisible == 1); emission; --emission)
    for (int i = 0; i < 4; i++){
        int j = rand() % 5;

        mpBill[i] = new TMEffectBillBoard(0, j + 500, 0.0f, 0.0f, 0.0f, 0.001f, 0, 80);

        if (mpBill[i])
        {
            mpBill[i]->m_vecPosition = TMVector3(((rand() % 5 - 2) * 0.05f) + m_pOwner->m_vecTempPos[i].x,
                m_pOwner->m_vecTempPos[i].y, ((rand() % 5 - 2) * 0.05f) + m_pOwner->m_vecTempPos[i].z);

            mpBill[i]->m_vecStartPos = mpBill[i]->m_vecPosition;
            mpBill[i]->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            mpBill[i]->m_bStickGround = 1;
            mpBill[i]->m_nParticleType = 1;
            mpBill[i]->m_fParticleV = 0.05f;

            mpBill[i]->SetColor(j > 3 ? 0xFFFF1111 : 0xFFFFFFFF);

            g_pCurrentScene->m_pEffectContainer->AddChild((TreeNode*)mpBill[i]);
        }

    }
}
