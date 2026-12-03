#include "pch.h"
#include "TMMesh.h"
#include "TMEffectMesh.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "EffectGuards.h"
#include "EffectTiming.h"
#include "../../d3d11/FrameRenderer11.h"

#include <algorithm>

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

	IsVisible();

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
	if (m_bShow && g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)
	{
		const auto* mesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);
		if (!mesh)
			return m_bVisible = 0;

		float scale = (std::max)(fabsf(m_fScaleH), fabsf(m_fScaleV));
		if (m_nType == 2 || m_nType == 4)
			scale *= 3.0f;
		// Mesh data stores the largest axis extent. Bound all rotated corners.
		m_fRadius = sqrtf(3.0f) * mesh->m_fRadius * scale;
	}
	return TMEffect::IsVisible();
}
