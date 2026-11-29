#include "pch.h"
#include "TMMesh.h"
#include "TMEffectMesh.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "EffectGuards.h"
#include "EffectTiming.h"
#include "../../d3d11/FrameRenderer11.h"

TMEffectMesh::TMEffectMesh(int nMeshIndex, unsigned int dwColor, float fAngle, int nType)
	: TMEffect()
{
	m_pMesh = nullptr;
	m_nMeshIndex = nMeshIndex;
	m_fAngle = fAngle;
	m_fAngle2 = 0.0f;
	m_fAngle3 = 1.5707964f;
	m_nType = nType;
	m_fScaleH = 1.0f;
	m_fScaleV = 1.0f;
	m_fProgress = 0.0f;
	m_nTextureIndex = -1;
	m_cShine = 0;
	m_cUScroll = 0;
	m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
	m_dwLifeTime = 0;
	m_dwCycleTime = 1000;
	
	m_dwCreateTime = g_pTimerManager->GetServerTime();

	SetColor(dwColor);
}

TMEffectMesh::~TMEffectMesh()
{
}

int TMEffectMesh::Render()
{
	if (m_dwKey != -1 &&
		m_dwKey != TreeNode::m_VisualKey1 &&
		m_dwKey != TreeNode::m_VisualKey2 &&
		m_dwKey != TreeNode::m_VisualKey3 &&
		m_dwKey != TreeNode::m_VisualKey4 &&
		m_dwKey != TreeNode::m_VisualKey5 &&
		m_dwKey != TreeNode::m_VisualKey6 &&
		m_dwKey != TreeNode::m_VisualKey7 && 
		m_dwKey != TreeNode::m_VisualKey8 && 
		m_dwKey != TreeNode::m_VisualKey9)
	{
		if (m_nMeshIndex != 506)
			return 0;

		if (g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_SELCHAR)
			return 0;
	}

	if (m_bVisible == 1)
	{
		if (m_nMeshIndex >= 520 && m_nMeshIndex <= 530)
			return 0;

		auto* pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);

		if (pMesh)
		{
			const bool alpha = m_efAlphaType == EEFFECT_ALPHATYPE::EF_ALPHA;
			DWORD dwColor = m_dwColor;
			if (!alpha)
			{
				if (m_cShine == 1)
				{
					float fAlpha = (float)((sinf((m_fProgress * 3.1415927f) * 2.0f)) * 0.2f) + 0.80000001f;
	
					DWORD dwA = (unsigned int)((float)m_dwA * fAlpha);
					DWORD dwR = (unsigned int)((float)m_dwR * fAlpha);
					DWORD dwG = (unsigned int)((float)m_dwG * fAlpha);
					DWORD dwB = (unsigned int)((float)m_dwB * fAlpha);

					dwColor = dwB | (dwG << 8) | (dwR << 16) | (dwA << 24);
				}

				if (m_nType == 4)
				{
					float fAlpha = sinf(m_fProgress * 3.1415927f);

					DWORD dwA = (unsigned int)((float)m_dwA * fAlpha);
					DWORD dwR = (unsigned int)((float)m_dwR * fAlpha);
					DWORD dwG = (unsigned int)((float)m_dwG * fAlpha);
					DWORD dwB = (unsigned int)((float)m_dwB * fAlpha);

					dwColor = dwB | (dwG << 8) | (dwR << 16) | (dwA << 24);
				}

				if (m_cUScroll == 1)
					pMesh->ScrollEffectUv(m_fProgress * 0.001f, 0);
				else if (m_cUScroll == 2)
				{
					const auto phase = g_pTimerManager->GetServerTime() % 100;
					pMesh->ScrollEffectUv(0, (phase / 100.0f) * 0.1f);
				}
			}

			pMesh->m_fScaleH = m_fScaleH;
			pMesh->m_fScaleV = m_fScaleV;

			switch (m_nType)
			{
			case 2:
				pMesh->m_fScaleV = (m_fScaleH * m_fProgress) * 3.0f;
				m_fAngle = m_fProgress * 3.1415927f;
				break;
			case 3:
				m_fAngle = m_fProgress * 3.1415927f;
				break;
			case 4:
				if (m_fProgress >= 0.2)
				{
					float fSin = sinf(((m_fProgress - 0.2f) * 3.1415927f) * 0.5f);

					pMesh->m_fScaleH = (fSin + 1.5f) * m_fScaleH;
					pMesh->m_fScaleV = (fSin + 1.5f) * m_fScaleV;
				}
				else
				{
					pMesh->m_fScaleH = ((m_fProgress * 5.0f) + 0.5f) * m_fScaleH;
					pMesh->m_fScaleV = ((m_fProgress * 5.0f) + 0.5f) * m_fScaleV;
				}
				break;
			}

			const bool overrideTexture = m_nType == 1 || m_nType == 4 || m_nType == 5;
			using namespace textured_draw11;
			const bool bright = m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT;
			const auto world = pMesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
				m_fAngle, m_fAngle2, m_fAngle3);
			const FrameRenderer11::EffectStyle style{bright ? Blend::Additive : Blend::Alpha,
				alpha ? Cull::CounterClockwise : Cull::None, true, false, 180000};
			if (auto* renderer = g_pDevice->NativeFrame())
				renderer->DrawEffectMesh(*pMesh, world, style, *g_pDevice, alpha ? 0xFFFFFFFFu : dwColor,
					overrideTexture ? std::optional<int>{m_nTextureIndex} : std::nullopt);
		}
	}

	return 1;
}

int TMEffectMesh::FrameMove(unsigned int dwServerTime)
{
	if (m_dwKey != -1 &&
		m_dwKey != TreeNode::m_VisualKey1 &&
		m_dwKey != TreeNode::m_VisualKey2 && 
		m_dwKey != TreeNode::m_VisualKey3 && 
		m_dwKey != TreeNode::m_VisualKey4)
	{
		if (m_nMeshIndex != 506)
			return 0;

		if (g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_SELCHAR)
			return 0;
	}

	dwServerTime = g_pTimerManager->GetServerTime();

	auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);

	if (pMesh)
		m_fRadius = pMesh->m_fRadius;

	IsVisible(); // ?

	// A zero cycle gives progress 0 instead of a division by zero.
	m_fProgress = effect_timing::CycleProgress(dwServerTime, m_dwCreateTime, m_dwCycleTime);

	if (m_dwLifeTime)
	{
		if ((dwServerTime - m_dwCreateTime) > m_dwLifeTime)
		{
			m_bVisible = 0;
			g_pObjectManager->DeleteObject(static_cast<TreeNode*>(this));
		}
	}

	return 1;
}

void TMEffectMesh::SetColor(unsigned int dwColor)
{
	m_dwColor = dwColor;
	m_dwA = (dwColor & 0xFF000000) >> 24;
	m_dwR = ((unsigned int)0x0FF0000 & dwColor) >> 16;
	m_dwG = (dwColor & 0xFF00) >> 8;
	m_dwB = static_cast<unsigned char>(dwColor);
}

int TMEffectMesh::IsVisible()
{
	if (g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
	{
		m_bVisible = 1;
		return 1;
	}

	if (!m_bShow)
	{
		m_bVisible = 0;
		return 0;
	}

	auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 0, 180000);

	if (!pMesh)
	{
		m_bVisible = 0;
		return 0;
	}

	auto pCamera = g_pObjectManager->m_pCamera;

	WydVECTOR3 Vec{};
	WydVECTOR3 VecCam{ pCamera->m_cameraPos.x, pCamera->m_cameraPos.z, pCamera->m_cameraPos.y };

	Vec = WydVECTOR3{ m_vecPosition.x, m_vecPosition.z, m_vecPosition.y } - VecCam;

	if (pMesh->m_fRadius >= WydVec3Length(&Vec))
	{
		m_bVisible = 1;
		return 1;
	}

	auto pV = WydVECTOR3(pCamera->m_vecCamDir.x, pCamera->m_vecCamDir.z, pCamera->m_vecCamDir.y);
	if (WydVec3Dot(&Vec, &pV) <= 0.0f)
	{
		m_bVisible = 0;
		return 0;
	}

	m_bVisible = IsInView();

	return m_bVisible;
}

int TMEffectMesh::IsInView()
{
	auto pCamera = g_pObjectManager->m_pCamera;
	auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 0, 180000);
	if (!pMesh)
		return 0;

	WydVECTOR3 vTemp{};
	WydVECTOR3 vPosTransformed[9]{};
	WydVECTOR3 vecPos[9]{};

	for (int i = 0; i < 9; ++i)
	{
		vecPos[i].x = m_vecPosition.x;
		vecPos[i].z = m_vecPosition.z;
		vecPos[i].y = m_vecPosition.y;
	}

	vecPos[7].x = vecPos[7].x + pMesh->m_fMinX;
	vecPos[5].x = vecPos[7].x;
	vecPos[3].x = vecPos[7].x;
	vecPos[1].x = vecPos[7].x;
	vecPos[6].z = vecPos[6].z + -pMesh->m_fMinY;
	vecPos[5].z = vecPos[6].z;
	vecPos[2].z = vecPos[6].z;
	vecPos[1].z = vecPos[6].z;
	vecPos[4].y = vecPos[4].y + pMesh->m_fMinZ;
	vecPos[3].y = vecPos[4].y;
	vecPos[2].y = vecPos[4].y;
	vecPos[1].y = vecPos[4].y;
	vecPos[8].x = vecPos[8].x + pMesh->m_fMaxX;
	vecPos[6].x = vecPos[8].x;
	vecPos[4].x = vecPos[8].x;
	vecPos[2].x = vecPos[8].x;
	vecPos[8].z = vecPos[8].z + -pMesh->m_fMaxY;
	vecPos[7].z = vecPos[8].z;
	vecPos[4].z = vecPos[8].z;
	vecPos[3].z = vecPos[8].z;
	vecPos[8].y = vecPos[8].y + pMesh->m_fMaxZ;
	vecPos[7].y = vecPos[8].y;
	vecPos[6].y = vecPos[8].y;
	vecPos[5].y = vecPos[8].y;

	WydMATRIX matScale;
	WydMATRIX matPosition;
	WydMATRIX mat;
	WydMATRIX mat2;

	WydMatrixScaling(&matScale, pMesh->m_fScaleH, pMesh->m_fScaleV, pMesh->m_fScaleH);
	WydMatrixRotationYawPitchRoll(&mat, m_fAngle, -1.5707964f, 0);
	WydMatrixMultiply(&mat, &g_pDevice->m_matWorld, &mat);
	WydMatrixMultiply(&mat, &mat, &matScale);

	for (int i = 0; i < 9; i++)
	{
		WydMatrixTranslation(&matPosition, vecPos[i].x, vecPos[i].y, vecPos[i].z);
		WydMatrixMultiply(&mat2, &mat, &matPosition);
		vecPos[i].x = mat2._41;
		vecPos[i].y = mat2._42;
		vecPos[i].z = mat2._43;
	}

	bool bFront = false;
	for (int i = 0; i < 9; i++)
	{
		WydVECTOR3 result = vecPos[i] - WydVECTOR3(pCamera->m_cameraPos.x, pCamera->m_cameraPos.y, pCamera->m_cameraPos.z);
		if (g_pDevice->m_fFogEnd > WydVec3Length(&result))
		{
			WydVec3Project(&vPosTransformed[i], &vecPos[i], &g_pDevice->m_viewport, &g_pDevice->m_matProj,
				&g_pDevice->m_matView,
				&g_pDevice->m_matWorld);

			if (vPosTransformed[i].z >= -0.0099999998f && vPosTransformed[i].z < 1.0f)
			{
				int vPosInX = (int)vPosTransformed[i].x;
				int vPosInY = (int)vPosTransformed[i].y;
				if (vPosInX > 0 && vPosInX < (int)g_pDevice->m_viewport.Width && 
					vPosInY > 0 && vPosInY < (int)g_pDevice->m_viewport.Height)
				{
					return 1;
				}
			}

			if (i == 0 && vPosTransformed[i].z < 1.0f)
				bFront = true;
		}
	}

	if (bFront != true)
		return 0;

	if (fabsf(m_vecPosition.x - pCamera->m_cameraPos.x) >= 14.0f)
		return 0;

	if (fabsf(m_vecPosition.y - pCamera->m_cameraPos.z) >= 14.0f)
		return 0;

	RECT rcRect;
	SetRect(&rcRect, (int)vPosTransformed[0].x, (int)vPosTransformed[0].y, (int)vPosTransformed[0].x, (int)vPosTransformed[0].y);
	RECT WinRect;
	SetRect(&WinRect, 0, 0, g_pDevice->m_viewport.Width, g_pDevice->m_viewport.Height);

	for (int i = 1; i < 9; ++i)
	{
		if (rcRect.left > (int)vPosTransformed[i].x)
			rcRect.left = (int)vPosTransformed[i].x;

		if (rcRect.top > (int)vPosTransformed[i].y)
			rcRect.top = (int)vPosTransformed[i].y;

		if (rcRect.right < (int)vPosTransformed[i].x)
			rcRect.right = (int)vPosTransformed[i].x;

		if (rcRect.bottom < (int)vPosTransformed[i].y)
			rcRect.bottom = (int)vPosTransformed[i].y;
	}

	RECT returnRect;
	return IntersectRect(&returnRect, &rcRect, &WinRect) == 1;
}
