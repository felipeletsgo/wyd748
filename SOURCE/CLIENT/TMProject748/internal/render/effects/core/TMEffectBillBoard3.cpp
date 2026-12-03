#include "pch.h"
#include "TMEffectBillBoard3.h"
#include "TMGlobal.h"
#include "TMHuman.h"
#include "EffectTiming.h"
#include "EffectVisibility.h"
#include "../../d3d11/FrameRenderer11.h"

TMEffectBillBoard3::TMEffectBillBoard3(TMVector3 vecStart, TMVector3 vecEnd, int nTextureIndex, unsigned int dwColor, unsigned int dwLifeTime, float fScaleH, float fScaleV) :
	m_vecStartPos{},
	m_vecEndPos{}
{
	m_fScaleH = fScaleH;
	m_fScaleV = fScaleV;
	m_nTextureIndex = nTextureIndex;
	m_dwLifeTime = dwLifeTime;
	m_nFade = 0;

	m_vertex1[0].position = TMVector3{ vecStart.x, vecStart.y - m_fScaleV, vecStart.z };
	m_vertex1[1].position = TMVector3{ vecEnd.x, vecEnd.y - m_fScaleV, vecEnd.z };
	m_vertex1[2].position = TMVector3{ vecEnd.x, vecEnd.y + m_fScaleV, vecEnd.z };
	m_vertex1[3].position = TMVector3{ vecStart.x, vecStart.y + m_fScaleV, vecStart.z };

	m_vertex1[0].tu = 0.02f;
	m_vertex1[0].tv = 0.98000002f;
	m_vertex1[1].tu = 0.98000002f;
	m_vertex1[1].tv = 0.98000002f;
	m_vertex1[2].tu = 0.98000002f;
	m_vertex1[2].tv = 0.02f;
	m_vertex1[3].tu = 0.02f;
	m_vertex1[3].tv = 0.02f;

	m_vertex2[0].position = TMVector3{ vecStart.x - m_fScaleV, vecStart.y, vecStart.z };
	m_vertex2[1].position = TMVector3{ vecEnd.x - m_fScaleV, vecEnd.y, vecEnd.z };
	m_vertex2[2].position = TMVector3{ vecEnd.x + m_fScaleV, vecEnd.y, vecEnd.z };
	m_vertex2[3].position = TMVector3{ vecStart.x + m_fScaleV, vecStart.y, vecStart.z };

	m_vertex2[0].tu = 0.02f;
	m_vertex2[0].tv = 0.98000002f;
	m_vertex2[1].tu = 0.98000002f;
	m_vertex2[1].tv = 0.98000002f;
	m_vertex2[2].tu = 0.98000002f;
	m_vertex2[2].tv = 0.02f;
	m_vertex2[3].tu = 0.02f;
	m_vertex2[3].tv = 0.02f;
	SetColor(dwColor);
	m_dwShortTime = 0;
	m_dwCreateTime = g_pTimerManager->GetServerTime();
}

TMEffectBillBoard3::~TMEffectBillBoard3()
{
}

int TMEffectBillBoard3::Render()
{
	if (g_bHideEffect == 1)
		return 1;

	if (!m_bVisible)
		return 0;
	if (m_visibilityFollowsOwner && (!m_pOwner || static_cast<const TMHuman*>(m_pOwner)->IsHiddenFromObserver()))
		return 0;

	using namespace textured_draw11;
	WydMatrixIdentity(&m_matEffect);
	const bool bright = m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT;
	const FrameRenderer11::EffectStyle style{bright ? Blend::Additive : Blend::Alpha, Cull::None, bright};
	if (auto* renderer = g_pDevice->NativeFrame())
	{
		renderer->DrawEffectQuad(m_vertex1, m_nTextureIndex, m_matEffect, style, *g_pDevice);
		renderer->DrawEffectQuad(m_vertex2, m_nTextureIndex, m_matEffect, style, *g_pDevice);
	}

	return 1;
}

void TMEffectBillBoard3::BindVisibilityTo(TMHuman* owner)
{
	m_pOwner = owner;
	m_visibilityFollowsOwner = true;
}

void TMEffectBillBoard3::SetColor(unsigned int dwColor)
{
	for (int i = 0; i < 4; ++i)
	{
		m_vertex1[i].diffuse = dwColor;
		m_vertex2[i].diffuse = dwColor;
	}
	m_dwA = (dwColor & 0xFF000000) >> 24;
	m_dwR = (dwColor & 0xFF0000) >> 16;
	m_dwG = (dwColor & 0xFF00) >> 8;
	m_dwB = static_cast<unsigned char>(dwColor);
}

int TMEffectBillBoard3::FrameMove(unsigned int dwServerTime)
{
	dwServerTime = g_pTimerManager->GetServerTime();

	m_vecPosition = m_vertex1[0].position;

	const auto& end = m_vertex1[2].position;
	const TMVector3 center = (m_vecPosition + end) * 0.5f;
	const TMVector3 span = m_vecPosition - end;
	const float radius = 0.5f * (fabsf(span.x) + fabsf(span.y) + fabsf(span.z)) + fabsf(m_fScaleV);
	m_bVisible = ShouldShow() && effect_visibility::InFieldView({center.x, center.y, center.z}, radius);

	float fProgress = 0.0f;

	if (m_dwLifeTime)
		fProgress = (float)(dwServerTime - m_dwCreateTime) / (float)m_dwLifeTime;
	else
		fProgress = (float)(dwServerTime % 1000) / 1000.0f;
	
	if (m_dwLifeTime && (dwServerTime - m_dwCreateTime) > m_dwLifeTime)
	{
		m_bVisible = 0;
		g_pObjectManager->DeleteObject(this);
	}

	if (m_nFade == 1 && fProgress < 1.0f)
	{
		float fAlpha = sinf(fProgress * 3.1415927f);
		unsigned int dwA = (unsigned int)((float)m_dwA * fAlpha);
		unsigned int dwR = (unsigned int)((float)m_dwR * fAlpha);
		unsigned int dwG = (unsigned int)((float)m_dwG * fAlpha);
		unsigned int dwB = (unsigned int)((float)m_dwB * fAlpha);

		for (int i = 0; i < 4; ++i)
		{
			m_vertex1[i].diffuse = dwB | (dwG << 8) | (dwR << 16) | (dwA << 24);
			m_vertex2[i].diffuse = dwB | (dwG << 8) | (dwR << 16) | (dwA << 24);
		}
	}

	if (m_dwShortTime)
	{
		// A short time at or after the expiry gives a complete window instead
		// of a division by zero or a wrapped denominator.
		float fShort = effect_timing::ShortWindowProgress(dwServerTime, m_dwShortTime, m_dwCreateTime, m_dwLifeTime);
		
		TMVector3 vecStartPos{ m_vecPosition.x, m_vecPosition.y + m_fScaleV, m_vecPosition.z };
		TMVector3 vecEndPos
		{	m_vertex1[1].position.x,
			m_vertex1[1].position.y + m_fScaleV,
			m_vertex1[1].position.z 
		};

		SetPosition(vecStartPos, (vecEndPos * (1.0f - fShort)) + (vecStartPos * fShort));
	}
	return 1;
}

void TMEffectBillBoard3::SetPosition(TMVector3 vecStart, TMVector3 vecEnd)
{
	m_vertex1[0].position = TMVector3{ vecStart.x, vecStart.y - m_fScaleV, vecStart.z };
	m_vertex1[1].position = TMVector3{ vecEnd.x, vecEnd.y - m_fScaleV, vecEnd.z };
	m_vertex1[2].position = TMVector3{ vecEnd.x, vecEnd.y + m_fScaleV, vecEnd.z };
	m_vertex1[3].position = TMVector3{ vecStart.x, vecStart.y + m_fScaleV, vecStart.z };
	m_vertex2[0].position = TMVector3{ vecStart.x - m_fScaleV, vecStart.y, vecStart.z };
	m_vertex2[1].position = TMVector3{ vecEnd.x - m_fScaleV, vecEnd.y, vecEnd.z };
	m_vertex2[2].position = TMVector3{ vecEnd.x + m_fScaleV, vecEnd.y, vecEnd.z };
	m_vertex2[3].position = TMVector3{ vecStart.x + m_fScaleV, vecStart.y, vecStart.z };
}

void TMEffectBillBoard3::SetShort(unsigned int dwTime)
{
	m_dwShortTime = dwTime;
}
