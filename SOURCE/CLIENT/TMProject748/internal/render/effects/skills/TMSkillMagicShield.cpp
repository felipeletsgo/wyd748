#include "pch.h"
#include "TMSkillMagicShield.h"
#include "TMObject.h"
#include "TMHuman.h"
#include "TMGlobal.h"
#include "TMMesh.h"
#include <algorithm>
#include <optional>
#include "../../d3d11/FrameRenderer11.h"

TMSkillMagicShield::TMSkillMagicShield(TMObject* pParent, int nType)
	:TMEffect()
{
	m_bView = 0;
	m_dwVisibleTime = 1000;
	m_fAngle = 0.0f;
	m_fProgress = 0.0f;
	m_fCancelScale = 1.0f;
	m_pOwner = pParent;

	if (m_pOwner)
		m_vecPosition = { m_pOwner->m_vecPosition.x, m_pOwner->m_fHeight, m_pOwner->m_vecPosition.y };
	else
		m_vecPosition = TMVector3{};

	m_nType = nType;
	m_fVectorH = 0.0f;
	SetColor(0xFFFFFFFF);
	m_dwStartTime = g_pTimerManager->GetServerTime();
}

TMSkillMagicShield::~TMSkillMagicShield()
{
}

int TMSkillMagicShield::Render()
{
	if (g_bHideEffect == 1 || m_fProgress < 0.050000001 || !m_bView || !m_bVisible)
		return 1;

	const bool cancellation = m_nType == 4;
	auto* renderer = g_pDevice->NativeFrame();
	if (!renderer)
		return 0;
	auto* pMesh1 = g_pMeshManager->GetCommonMeshData(cancellation ? 501 : 704, 1, 180000);
	auto* pMesh2 = g_pMeshManager->GetCommonMeshData(cancellation ? 502 : 705, 1, 180000);
	if (!pMesh1 || !pMesh2)
		return 0;

	std::optional<int> texture;
	switch (m_nType)
	{
	case 0: texture = 57; break;
	case 1: texture = 45; break;
	case 2:
	case 3: texture = 99; break;
	case 4: texture = 202; break;
	}

	const bool mounted = m_pOwner && m_pOwner->m_dwObjType == 3 &&
		static_cast<TMHuman*>(m_pOwner)->m_cMount == 1;

	const auto draw = [&](TMMesh* mesh, float x, float y, float yaw, float pitch, float roll, float horizontalScale)
	{
		const auto world = mesh->WorldTransform(x, y, m_vecPosition.z, yaw, pitch, roll, horizontalScale, mesh->m_fScaleV);
		renderer->DrawAdditiveEffectMesh(*mesh, world, *g_pDevice, m_dwMeshColor, texture);
	};
	if (cancellation)
	{
		const float scale = mounted ? 1.0f : m_fCancelScale;
		const float height = (m_fVectorH + 0.6f) * scale + m_vecPosition.y;
		draw(pMesh1, m_vecPosition.x - 0.5f, height, WydToRadian(-30), WydToRadian(-30),
			WydToRadian(180) - m_fAngle, 1.3f * scale);
		draw(pMesh2, m_vecPosition.x, height, WydToRadian(-30), WydToRadian(30),
			WydToRadian(180) - m_fAngle, 1.3f * scale);
	}
	else
	{
		struct Layer
		{
			float height;
			float rotation;
			float width;
		};
		constexpr Layer layers[] = {
			{ 0.0f,   0.0f, 1.0f },
			{-0.1f,  45.0f, 1.5f },
			{-0.2f,  90.0f, 2.0f },
			{ 0.1f, -45.0f, 2.0f },
			{ 0.2f, -90.0f, 1.5f }
		};
		const float scale = mounted ? 1.5f : 1.0f;
		for (const auto& layer : layers)
		{
			const float height = (m_vecPosition.y + layer.height) + m_fVectorH * scale;
			const float yaw = -m_fAngle + WydToRadian(layer.rotation);
			for (auto* mesh : {pMesh1, pMesh2})
				draw(mesh, m_vecPosition.x, height, yaw, 0, WydToRadian(90), layer.width * scale);
		}
	}

	return 1;
}

int TMSkillMagicShield::IsVisible()
{
	m_fRadius = 1.0f;
	if (m_nType == 4)
	{
		const bool mounted = m_pOwner && m_pOwner->m_dwObjType == 3 &&
			static_cast<TMHuman*>(m_pOwner)->m_cMount == 1;
		const float scale = mounted ? 1.0f : m_fCancelScale;
		const float drawOffset = fabsf((m_fVectorH + 0.6f) * scale) + 0.5f;
		for (const int meshIndex : {501, 502})
		{
			if (const auto* mesh = g_pMeshManager->GetCommonMeshData(meshIndex, 1, 180000u))
			{
				const float meshScale = (std::max)(fabsf(1.3f * scale), fabsf(mesh->m_fScaleV));
				// Bound the rotated mesh and its offset from the effect origin.
				const float radius = sqrtf(3.0f) * mesh->m_fRadius * meshScale + drawOffset;
				m_fRadius = (std::max)(m_fRadius, radius);
			}
		}
	}
	else if (const auto* mesh = g_pMeshManager->GetCommonMeshData(704, 1, 180000u))
		m_fRadius = mesh->m_fRadius;

	return TMEffect::IsVisible();
}

void TMSkillMagicShield::SetColor(unsigned int dwColor)
{
	m_dwA = (dwColor & 0xFF000000) >> 24;
	m_dwR = ((unsigned int)0xFF0000 & dwColor) >> 16;
	m_dwG = (dwColor & 0xFF00) >> 8;
	m_dwB = (unsigned char)dwColor;
}

int TMSkillMagicShield::FrameMove(unsigned int dwServerTime)
{
	if (!m_bView)
		return 1;

	m_fProgress = static_cast<float>(static_cast<int>(g_pTimerManager->GetServerTime() - m_dwStartTime)) / static_cast<float>(m_dwVisibleTime);

	if (m_fProgress > 1.0f)
	{
		m_bView = 0;
		m_bVisible = 0;

		return 1;
	}

	if (m_pOwner)
	{
		if (m_pOwner->m_dwObjType == 3)
		{
			auto pOwner = static_cast<TMHuman*>(m_pOwner);
			if (pOwner->m_cMount == 1)
				m_vecPosition = pOwner->m_vecSkinPos;
			else
				m_vecPosition = { m_pOwner->m_vecPosition.x, m_pOwner->m_fHeight, m_pOwner->m_vecPosition.y };
		}
		else
			m_vecPosition = { m_pOwner->m_vecPosition.x, m_pOwner->m_fHeight, m_pOwner->m_vecPosition.y };
	}

	float fDif = fabsf(sinf(m_fProgress * WydToRadian(180)));
	if (m_nType == 2)
		m_vecPosition.y = m_vecPosition.y - 0.30000001f;

	if (m_nType == 3)
		m_vecPosition.y = m_vecPosition.y + fDif;

	if (!UpdateVisibility())
		return 0;

	const bool cancellation = m_nType == 4;
	if (cancellation)
		fDif *= 0.5f;

	// Render applies the instance color without changing the cached meshes.
	const auto dwA = cancellation ? static_cast<unsigned int>(static_cast<float>(m_dwA) * fDif) << 24 : 0u;
	const auto dwR = static_cast<unsigned int>(static_cast<float>(m_dwR) * fDif) << 16;
	const auto dwG = static_cast<unsigned int>(static_cast<float>(m_dwG) * fDif) << 8;
	const auto dwB = static_cast<unsigned int>(static_cast<float>(m_dwB) * fDif);
	m_dwMeshColor = dwB | dwG | dwR | dwA;
	m_fAngle = (float)(m_fProgress * WydToRadian(180)) * 2.0f;

	return 1;
}

void TMSkillMagicShield::StartVisible(unsigned int dwServerTime)
{
	m_dwStartTime = g_pTimerManager->GetServerTime();
	m_bView = 1;
}
