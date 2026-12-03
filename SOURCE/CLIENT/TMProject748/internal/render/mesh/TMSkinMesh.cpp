#include "pch.h"
#include "CFrame.h"
#include "TMObject.h"
#include "TMEffectSWSwing.h"
#include "TMSkinMesh.h"
#include "CostumeSelection.h"
#include "TMGlobal.h"
#include "TMEffectBillBoard.h"
#include "TMHuman.h"
#include "HumanAnglePolicy.h"
#include "CMesh.h"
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

	for (int i = 0; i < MAX_VALID_FRAME_TO_ANIMATE; ++i)
		m_pframeToAnimate[i] = 0;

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

	m_dwTexAni = 0;
	m_cTexAni = 0;
	m_nMeshType = nMeshType;
	m_nCosType = nCos;
	m_bMount = mount;

	WydMatrixIdentity(&m_BaseMatrix);
	m_Cos = 1;
}

TMSkinMesh::~TMSkinMesh()
{
	ReleaseFrames();

	for (int i = 0; i < 2; ++i)
	{
		if (m_pSwingEffect[i] != nullptr)
		{
			m_pSwingEffect[i]->RemoveEnchant();
			g_pObjectManager->DeleteObject(m_pSwingEffect[i]);
			m_pSwingEffect[i] = nullptr;
		}
	}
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
	m_bMeshGenerated = 0;
	// Every restore pairs legacy costume parts from the first cycle position.
	m_Cos = 1;
	ReleaseFrames();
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

	// Validated prefixes are at most 115 bytes; numeric suffixes fit MAX_PATH.
	char szName[MAX_PATH]{};
	char szTexture[MAX_PATH]{};

	unsigned short* look = (unsigned short*)& m_Look;
	unsigned char* sanc = (unsigned char*)& m_Sanc;
	const auto* costumeRenderer = costume748::FindRenderer(m_nCosType);

	for (unsigned int i = 0; i < MeshManager::m_BoneAnimationList[m_nBoneAniIndex].numParts; ++i)
	{
		bool god2cos = false;
		if (look[2 * i] == '_' || look[2 * i] == 'a' || look[2 * i] == 'N' || look[2 * i] == 'L')
			god2cos = true;

		sprintf_s(szName, "%s%02d%02d.msh", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName,
			i + 1,
			look[2 * i] + 20 * m_bExpand + 1);

		if (m_nBoneAniIndex == 45 || m_nBoneAniIndex == 46 || m_nBoneAniIndex == 53 || m_nBoneAniIndex == 54)
		{
			sprintf_s(szName, "%s%02d%02d.msh", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName, i + 1, 1);
		}

		// Meshs that use only one texture must be in God2Exception
		if (God2Exception(i))
		{
			sprintf_s(szTexture, "%s%02d%02d.wyt", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName,
				1, (look[2 * i + 1] & 0xFFF) + look[2 * i] + 20 * m_bExpand + 1);
			if (m_nBoneAniIndex == 53)
				sprintf_s(szTexture, "%s%02d%02d.wyt", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName, i + 1, 1);
		}
		else
		{
			sprintf_s(szTexture, "%s%02d%02d.wyt", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName,
				i + 1,
				(look[2 * i + 1] & 0xFFF) + look[2 * i] + 20 * m_bExpand + 1);

			if (m_nBoneAniIndex == 45 || m_nBoneAniIndex == 46 || m_nBoneAniIndex == 53 || m_nBoneAniIndex == 54)
			{
				sprintf_s(szTexture, "%s%02d%02d.wyt", MeshManager::m_BoneAnimationList[m_nBoneAniIndex].szAniName, i + 1, 1);
			}

			if (!strcmp(szName, "mesh\\ch010218.msh") && !strcmp(szTexture, "mesh\\ch010219.wyt"))
			{
				sprintf(szTexture, "mesh\\ch010214.wyt");
			}
			else if (MantleException(szTexture))
			{
				sprintf(szName, "mesh\\mt010131.msh");
			}
			else if (!strcmp(szTexture, "mesh\\mt010124.wyt"))
			{
				sprintf(szName, "mesh\\mt010124.msh");
			}
			else if (!strcmp(szTexture, "mesh\\mt010132.wyt") || !strcmp(szTexture, "mesh\\mt010133.wyt") ||
				!strcmp(szTexture, "mesh\\mt010134.wyt") || !strcmp(szTexture, "mesh\\mt010135.wyt") ||
				!strcmp(szTexture, "mesh\\mt010136.wyt") || !strcmp(szTexture, "mesh\\mt010137.wyt"))
			{
				sprintf(szName, "mesh\\mt010131.msh");
			}
			else if (!strcmp(szTexture, "mesh\\mt010124.wyt"))
				sprintf(szName, "mesh\\mt010124.msh");
		}

		if (m_nCosType == 100 && m_nBoneAniIndex == 85)
			SetHardcoreMantle(szTexture, szName);

		if (szTexture[5] == 'c' && szTexture[6] == 'h' && szTexture[8] == '2' && szTexture[11] == '1' && szTexture[12] == '3')
		{
			if (szTexture[10] == '1')
				sprintf(szTexture, "mesh\\ch010130.wyt");
			if (szTexture[10] == '4')
				sprintf(szTexture, "mesh\\ch010430.wyt");
			if (szTexture[10] == '5')
				sprintf(szTexture, "mesh\\ch010530.wyt");
		}

		if (!strcmp(szTexture, "mesh\\ch020315.wyt"))
		{
			sprintf(szTexture, "mesh\\ch020314.wyt");
		}
		else if (!strcmp(szTexture, "mesh\\bm010102.wyt"))
		{
			sprintf(szTexture, "mesh\\mi010105.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr13", 9))
		{
			sprintf(szTexture, "mesh\\tr130101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr14", 9))
		{
			sprintf(szTexture, "mesh\\tr130101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr15", 9))
		{
			sprintf(szTexture, "mesh\\tr130101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr16", 9))
		{
			sprintf(szTexture, "mesh\\tr130101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr17", 9))
		{
			sprintf(szTexture, "mesh\\tr130101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr190101", 13))
		{
			sprintf(szTexture, "mesh\\tr180101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr190102", 13))
		{
			sprintf(szTexture, "mesh\\tr180102.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr200101", 13))
		{
			sprintf(szTexture, "mesh\\tr180101.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\tr200102", 13))
		{
			sprintf(szTexture, "mesh\\tr180102.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\ch010237", 13))
		{
			sprintf(szTexture, "mesh\\ch010137.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\ch010238", 13))
		{
			sprintf(szTexture, "mesh\\ch010138.wyt");
		}
		else if (!strncmp(szTexture, "mesh\\ch020217", 13))
		{
			sprintf(szTexture, "mesh\\ch020117.wyt");
		}

		const bool handEquipment = m_nBoneAniIndex < 19 && (i == 6 || i == 7);
		const costume748::Part* costumePart = nullptr;
		const auto costumeAction = costume748::ResolvePart(costumeRenderer, i, costumePart);
		if (costumeAction == costume748::PartAction::Skip)
			continue;
		if (costumeAction == costume748::PartAction::Replace)
		{
			strcpy_s(szTexture, costumePart->texture);
			strcpy_s(szName, costumePart->mesh);
		}
		else if (!handEquipment && !costumeRenderer && m_nCosType != 0 && m_nCosType != 100)
			SetCostume(m_nCosType, szTexture, szName);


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

			if (!strcmp(szTexture, "mesh\\LB010101.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1840;
			}
			else if (!strcmp(szTexture, "mesh\\LB010201.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1840;
			}
			else if (!strcmp(szTexture, "mesh\\LB010301.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1841;
			}
			else if (!strcmp(szTexture, "mesh\\LK010101.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1842;
			}
			else if (!strcmp(szTexture, "mesh\\LK010201.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1842;
			}
			else if (!strcmp(szTexture, "mesh\\LK010301.wyt"))
			{
				tmpMesh->m_nTextureIndex = 1843;
			}
			else
				tmpMesh->m_nTextureIndex = g_pTextureManager->GetModelTextureIndex(szTexture);

			tmpMesh->m_sMultiType = nSanc;
			tmpMesh->m_sLegendType = nLegnd;

			if (i == 1 && m_Look.Mesh1 == 40)
				tmpMesh->m_bHead = 1;
			if (m_bMount)
				tmpMesh->m_bMount = 1;
			if (god2cos)
				tmpMesh->m_god2cos = 1;

			unsigned char nColor = *((unsigned char*)& m_Color.Sanc0 + i);
			if (m_nCosType)
				tmpMesh->m_bHead = 1;

			switch (nColor)
			{
			case 116:
				tmpMesh->m_sLegendType = 116;
				break;
			case 117:
				tmpMesh->m_sLegendType = 117;
				break;
			case 118:
				tmpMesh->m_sLegendType = 118;
				break;
			case 119:
				tmpMesh->m_sLegendType = 119;
				break;
			case 120:
				tmpMesh->m_sLegendType = 120;
				break;
			case 121:
				tmpMesh->m_sLegendType = 121;
				break;
			case 122:
				tmpMesh->m_sLegendType = 122;
				break;
			case 123:
				tmpMesh->m_sLegendType = 123;
				break;
			case 124:
				tmpMesh->m_sLegendType = 124;
				break;
			case 125:
				tmpMesh->m_sLegendType = 125;
				break;
			}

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
					LOG_WRITELOG("Can't Find Parent Node in ID : %d, MshName : %s\r\n", tmpMesh->m_dwID, szName);
					delete tmpMesh;
				}
			}
			else if (tmpMesh->LoadMesh(szName) == 1)
			{
				CFrame* parent = m_pRoot->FindFrame(tmpMesh->m_dwID);

				if (parent)
					parent->AttachMesh(tmpMesh);
				else
				{
					LOG_WRITELOG("Can't Find Parent Node in ID : %d, MshName : %s\r\n", tmpMesh->m_dwID, szName);
					delete tmpMesh;
				}

			}
			else if (tmpMesh)
			{
				//std::cout << "Can't Load " << szName << " mesh.\n";
				delete tmpMesh;
			}
		}
	}

	m_pRoot->LinkBones(m_pRoot);
	return 0;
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

	const float* before;
	float* ori;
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
			int mod = dwOffset % 4;

			if (mod == 0)
			{
				m_pframeToAnimate[j]->m_matRot = matRot[0];
			}
			else
			{
				WydMATRIX NewMat = matRot[0];

				before = reinterpret_cast<const float*>(&animation.matAnimation[j + nextAddress]);

				ori = (float*)&NewMat;

				if (mod == 1)
				{
					for (int i = 0; i < 16; ++i)
					{
						*ori = (float)((float)((float)(*ori + *ori) + *ori) + *before) / 4.0f;
						++ori;
						++before;
					}
				}
				else if (mod == 2)
				{
					for (int m = 0; m < 16; ++m)
					{
						*ori = (float)(*ori + *before) / 2.0f;
						++ori;
						++before;
					}
				}
				else if (mod == 3)
				{
					for (int n = 0; n < 16; ++n)
					{
						*ori = (float)((float)((float)(*ori + *before) + *before) + *before) / 4.0f;
						++ori;
						++before;
					}
				}

				m_pframeToAnimate[j]->m_matRot = NewMat;
			}
		}
		else
		{
			before = reinterpret_cast<const float*>(&animation.matAnimation[j + previousAddress]);

			WydMATRIX NewMat = matRot[0];

			if (useQuaternion)
			{
				int InvTick = 10 - dwOffset;
				WydMATRIX QuatMat;
				WydQUATERNION NewQuat;

				WydQuaternionSlerp(
					&NewQuat,
					&animation.matQuaternion[j + addr],
					&animation.matQuaternion[j + previousAddress],
					(float)InvTick / 10.0f);

				WydMatrixRotationQuaternion(&QuatMat, &NewQuat);

				ori = (float*)&NewMat;
				float* now = (float*)&QuatMat;

				ori += 12;
				before += 12;
				now += 12;

				for (int l = 0; l < 3; ++l)
				{
					*now = (float)((float)((float)dwOffset * *ori) + (float)((float)InvTick * *before)) / 10.0f;
					++ori;
					++before;
					++now;
				}

				m_pframeToAnimate[j]->m_matRot = QuatMat;
			}
			else
			{
				ori = (float*)&NewMat;
				int offset_ = 10 - dwOffset;
				for (int k = 0; k < 16; ++k)
				{
					*ori = (float)((float)((float)dwOffset * *ori) + (float)((float)offset_ * *before)) / 10.0f;
					++ori;
					++before;
				}
				m_pframeToAnimate[j]->m_matRot = NewMat;
			}
		}
	}
	m_bMeshGenerated = 1;
}

void TMSkinMesh::InitMaterial(WydMaterial material)
{
	m_materials = material;
}

int TMSkinMesh::Render(float fLen, float fScale, float fLen2, bool modulateTextureAlpha)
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
			if (m_nBoneAniIndex == 48)
			{
				WydMatrixScaling(&matScale, 0.85f, 0.85f, 0.85f);
				WydMatrixMultiply(&matTemp, &matTemp, &matScale);
				WydMatrixMultiply(&m_pRoot->m_matRot, &matTemp, &m_pRoot->m_matRot);
			}
			if (m_nBoneAniIndex == 47)
			{
				m_vScale.x = 1.5f;
				m_vScale.y = 1.5f;
				m_vScale.z = 1.5f;
			}


			WydMatrixTranslation(&m_pRoot->m_matRot, m_vPosition.x, m_vPosition.y, m_vPosition.z);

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
		if (m_dwTexAni == 0)
			m_dwTexAni = g_pTimerManager->GetServerTime();

		unsigned int dwNowTime = g_pTimerManager->GetServerTime();
		float fProgress = (float)((m_dwTexAni - dwNowTime) % 3000);
		fProgress = sinf(WydToRadian(180) * (float)(fProgress / 3000.0f));
		fProgress = fProgress / 2.0f;

		WydMaterial materials{};
		materials.Diffuse.r = 1.0f;
		materials.Diffuse.g = 1.0f;
		materials.Diffuse.b = 1.0f;
		materials.Specular.r = m_materials.Diffuse.r;
		materials.Specular.g = m_materials.Diffuse.g;
		materials.Specular.b = m_materials.Diffuse.b;
		materials.Specular.a = m_materials.Diffuse.a;
		materials.Power = 0.0f;
		materials.Emissive.r = (float)(fProgress) + 0.40000001f;
		materials.Emissive.g = (float)(fProgress) + 0.40000001f;
		materials.Emissive.b = (float)(fProgress) + 0.40000001f;
		InitMaterial(materials);
	}

	g_pDevice->SetRenderState(D3DRENDERSTATETYPE::D3DRS_FOGENABLE, g_pDevice->m_bFog);
	m_pRoot->UpdateFrames(&mCur);
	m_pRoot->Render(modulateTextureAlpha);
	RenderSkinMeshEffect();
	return 1;
}

HRESULT TMSkinMesh::InvalidateDeviceObjects()
{
	if (m_pRoot != nullptr)
		m_pRoot->InvalidateDeviceObjects();

	return 0;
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
