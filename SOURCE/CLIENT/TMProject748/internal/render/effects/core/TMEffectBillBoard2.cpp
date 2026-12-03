#include "pch.h"
#include "TMEffectBillBoard2.h"
#include "EffectTiming.h"
#include "EffectVisualMath.h"
#include "TMGlobal.h"
#include "TMObject.h"
#include "../../d3d11/FrameRenderer11.h"

TMEffectBillBoard2::TMEffectBillBoard2(int nTextureIndex, unsigned int dwLifeTime, float fScaleX, float fScaleY, float fScaleZ, float fVelocity, unsigned int dwVel) :
	TMEffect(),
	m_vecScale{}
{
	m_fAxisAngle = 0.0f;
	m_fLocalHeight = 0.0f;
	m_fProgress = 0.0f;
	m_dwLifeTime = dwLifeTime;
	m_vecScale.x = fScaleX;
	m_vecScale.y = fScaleY;
	m_vecScale.z = fScaleZ;
	m_fScaleVel = fVelocity;
	m_dwRotVel = dwVel;
	m_nTextureIndex = nTextureIndex;
	m_nFade = 1;
	m_pOwner = 0;
	m_bSlope = 0;

	m_vecPosition = TMVector3{ 0.0f, 0.0f, 0.0f };

	m_vertex[0].position = TMVector3{ -0.5f, 0.0f, -0.5f };
	m_vertex[1].position = TMVector3{ 0.5f, 0.0f, -0.5f };
	m_vertex[2].position = TMVector3{ 0.5f, 0.0f, 0.5f };
	m_vertex[3].position = TMVector3{ -0.5f, 0.0f, 0.5f };

	m_vertex[0].tu = 0.02f;
	m_vertex[0].tv = 0.02f;
	m_vertex[1].tu = 0.98000002f;
	m_vertex[1].tv = 0.02f;
	m_vertex[2].tu = 0.98000002f;
	m_vertex[2].tv = 0.98000002f;
	m_vertex[3].tu = 0.02f;
	m_vertex[3].tv = 0.98000002f;

	SetColor(0xFFFFFFFF);
}

TMEffectBillBoard2::~TMEffectBillBoard2()
{
}

int TMEffectBillBoard2::Render()
{
	if (g_bHideEffect == 1 && m_nFade != 4)
		return 1;

	if (m_dwLifeTime && m_fProgress < 0.050000001)
		return 1;

	if (IsVisible() == 1)
	{
		using namespace textured_draw11;
		const bool bright = m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT;
		if (auto* renderer = g_pDevice->NativeFrame())
			renderer->DrawEffectQuad(m_vertex, m_nTextureIndex, m_matEffect,
				{bright ? Blend::Additive : Blend::Alpha, Cull::Clockwise, bright}, *g_pDevice);
	}
	return 1;
}

void TMEffectBillBoard2::SetColor(unsigned int dwColor)
{
	for (int i = 0; i < 4; ++i)
		m_vertex[i].diffuse = dwColor;

	m_dwA = (dwColor & 0xFF000000) >> 24;
	m_dwR = ((unsigned int)0xFF0000 & dwColor) >> 16;
	m_dwG = (dwColor & 0xFF00) >> 8;
	m_dwB = static_cast<unsigned char>(dwColor);
}

int TMEffectBillBoard2::FrameMove(unsigned int dwServerTime)
{
	dwServerTime = g_pTimerManager->GetServerTime();

	if (!m_createTime)
		m_createTime = dwServerTime;

	const auto age = effect_timing::ClampedAge(dwServerTime, *m_createTime);
	if (m_dwLifeTime && age > m_dwLifeTime)
	{
		g_pObjectManager->DeleteObject(static_cast<TreeNode*>(this));
		return 1;
	}

	if (m_pOwner)
	{
		m_vecPosition.x = m_pOwner->m_vecPosition.x;
		m_vecPosition.z = m_pOwner->m_vecPosition.y;
		m_vecPosition.y = m_pOwner->m_fHeight + m_fLocalHeight;
	}

	if (m_dwLifeTime)
	{
		m_fProgress = static_cast<float>(age) / static_cast<float>(m_dwLifeTime);
	}

	if (!m_dwLifeTime)
	{
		if (m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT)
		{
			m_fProgress = (float)((dwServerTime + (int)m_vecPosition.z + (int)m_vecPosition.x + 300 * ((unsigned int)this % 10)) % 1000) / 1000.0f;
		}
		else
		{
			m_fProgress = 0.30000001f;
		}
	}

	switch (m_nFade)
	{
	case 1:
	{
		DWORD dwA = (unsigned int)((float)m_dwA * fabsf(sinf(m_fProgress * WydToRadian(180))));
		DWORD dwR = (unsigned int)((float)m_dwR * fabsf(sinf(m_fProgress * WydToRadian(180))));
		DWORD dwG = (unsigned int)((float)m_dwG * fabsf(sinf(m_fProgress * WydToRadian(180))));
		DWORD dwB = (unsigned int)((float)m_dwB * fabsf(sinf(m_fProgress * WydToRadian(180))));

		for (int i = 0; i < 4; ++i)
		{
			m_vertex[i].diffuse = (unsigned int)(dwB | (dwG << 8) | (dwR << 16) | (dwA << 24));
		}
	}
	break;
	case 2:
	{
		float fVel = (float)((dwServerTime + 200 * ((unsigned int)this % 100)) % 5000) / 5000.0f;

		DWORD dwA = (unsigned int)(((0.2f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.80000001f) * (float)m_dwA);
		DWORD dwR = (unsigned int)(((0.2f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.80000001f) * (float)m_dwR);
		DWORD dwG = (unsigned int)(((0.2f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.80000001f) * (float)m_dwG);
		DWORD dwB = (unsigned int)(((0.2f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.80000001f) * (float)m_dwB);

		for (int j = 0; j < 4; ++j)
		{
			m_vertex[j].diffuse = (unsigned int)(dwB | (dwG << 8) | (dwR << 16) | (dwA << 24));
		}
	}
	break;
	case 3:
	case 4:
	{
		float fVel = (float)((dwServerTime + 200 * ((unsigned int)this % 100)) % 5000) / 5000.0f;

		DWORD dwA = (unsigned int)(((0.80000001f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.2f) * (float)m_dwA);
		DWORD dwR = (unsigned int)(((0.80000001f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.2f) * (float)m_dwR);
		DWORD dwG = (unsigned int)(((0.80000001f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.2f) * (float)m_dwG);
		DWORD dwB = (unsigned int)(((0.80000001f * fabsf(sinf((fVel * WydToRadian(180)) * 2.0f))) + 0.2f) * (float)m_dwB);

		for (int k = 0; k < 4; ++k)
		{
			m_vertex[k].diffuse = (unsigned int)(dwB | (dwG << 8) | (dwR << 16) | (dwA << 24));
		}
	}
	break;
	}

	if (m_dwRotVel)
	{
		m_fAxisAngle = effect_visual::BillboardAxisAngle(dwServerTime, m_dwRotVel);
	}

	if (UpdateVisibility())
	{
		WydMATRIX matTrans{};
		WydMATRIX matScale{};

		TMVector3 vecScale{ m_vecScale };

		if (m_dwLifeTime)
		{
			const float growth = static_cast<float>(age) * m_fScaleVel;
			vecScale.x += growth;
			vecScale.y += growth;
			vecScale.z += growth;
		}
		else if (m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT)
		{
			vecScale.x = ((m_fProgress * 500.0f) * m_fScaleVel) + m_vecScale.x;
			vecScale.y = ((m_fProgress * 500.0f) * m_fScaleVel) + m_vecScale.y;
			vecScale.z = ((m_fProgress * 500.0f) * m_fScaleVel) + m_vecScale.z;
		}

		m_fRadius = 0.5f * (fabsf(vecScale.x) + fabsf(vecScale.z));
		WydMatrixIdentity(&m_matEffect);
		WydMatrixScaling(&matScale, vecScale.x, vecScale.y, vecScale.z);
		WydMatrixTranslation(&matTrans, m_vecPosition.x, m_vecPosition.y, m_vecPosition.z);
		WydMatrixRotationYawPitchRoll(&m_matEffect, m_fAxisAngle + 0.78539819f, 0, 0);
		WydMatrixMultiply(&m_matEffect, &m_matEffect, &matScale);
		WydMatrixMultiply(&m_matEffect, &m_matEffect, &matTrans);
	}
	return 1;
}

void TMEffectBillBoard2::SetLifeTime(unsigned int dwLifeTime)
{
	m_dwLifeTime = dwLifeTime;
}
