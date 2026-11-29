#include "pch.h"
#include "TMSkillMeteorStorm.h"
#include "TMObject.h"
#include "TMShade.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectParticle.h"
#include "TMSkillExplosion2.h"
#include "TMMesh.h"
#include "TMGlobal.h"
#include "TMShade.h"
#include "../../d3d11/FrameRenderer11.h"

TMSkillMeteorStorm::TMSkillMeteorStorm(TMVector3 vecStart, TMVector3 vecTarget, int nLevel, TMObject* pOwner)
	: TMEffect()
{
	m_vecStartPos = TMVector3{};
	m_vecTargetPos = TMVector3{};

	m_fAngle = 0.0f;
	m_fProgress = 0.0f;
	m_bPlaySound = 0;

	if (!vecStart.x && !vecStart.y && !vecStart.z)
	{
		vecStart.x = vecTarget.x + 3.0f;
		vecStart.z = vecTarget.z - 3.0f;
		vecStart.y = vecTarget.y + 5.0f;
	}

	if (nLevel == 9)
		vecStart = vecTarget;

	m_vecStartPos = vecStart;
	m_vecPosition = vecStart;
	m_vecTargetPos = vecTarget;

	m_nLevel = nLevel;
	m_dwStartTime = g_pTimerManager->GetServerTime();
	m_pOwner = pOwner;
	m_pCenterLight = 0;
	m_pCenterLight2 = 0;
	m_pCenterFlare = 0;
	m_pLightMap = 0;

	auto vecD = vecTarget - vecStart;
	m_fLength = vecD.Length();

	// Levels 7 to 10 have no case below; level 10 is the skill 104 bomb.
	m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);

	if (m_nLevel)
	{
		switch (m_nLevel)
		{
		case 1:
		{
			// Native FUN_004e9cf0 advances the five-projectile Blizzard cadence.
			static unsigned int sequence = 0;
			sequence = (sequence + 1) % 5;
			m_dwLifeTime = 30 * sequence * static_cast<unsigned int>(m_fLength);
		}
		break;
		case 2:
			m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);
			break;
		case 3:
			m_dwLifeTime = 50 * static_cast<unsigned int>(m_fLength);
			break;
		case 4:
			m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);

			if (g_pSoundManager && g_pSoundManager->GetSoundData(160))
				g_pSoundManager->GetSoundData(160)->Play(0, 0);

			break;
		case 5:
			m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);
			break;
		case 6:
			m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);
			m_pLightMap = new TMShade(1, 7, 1.0f);

			if (m_pLightMap)
			{
				m_pLightMap->SetColor(0xFFFF7711);
				m_pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

				g_pCurrentScene->m_pEffectContainer->AddChild(m_pLightMap);
			}

			if (g_pSoundManager && g_pSoundManager->GetSoundData(160))
				g_pSoundManager->GetSoundData(160)->Play(0, 0);
			break;
		}
	}
	else
	{
		m_dwLifeTime = 100 * static_cast<unsigned int>(m_fLength);
		if (g_pSoundManager && g_pSoundManager->GetSoundData(160))
			g_pSoundManager->GetSoundData(160)->Play(0, 0);
	}

	if (!m_dwLifeTime)
		m_dwLifeTime = 1;

	if (m_dwLifeTime > 5000)
		m_dwLifeTime = 5000;

	// FUN_004e9cf0 creates a ground light for both native fire variants.
	if (m_nLevel == 0 || m_nLevel == 4)
	{
		m_pLightMap = new TMShade(m_nLevel == 0 ? 3 : 1, 7, 1.0f);
		m_pLightMap->SetColor(m_nLevel == 0 ? 0x33881100 : 0xFF5555AA);
		m_pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
		g_pCurrentScene->m_pEffectContainer->AddChild(m_pLightMap);
	}

	// Native 7.48 creates the luminous core for Meteor Storm and Inferno too.
	if (m_nLevel == 0 || m_nLevel == 4 || m_nLevel == 6)
	{
		const float coreScale = m_nLevel == 6 ? 2.5f : 1.0f;
		const float innerScale = m_nLevel == 6 ? 1.5f : 0.5f;
		m_pCenterLight = new TMEffectBillBoard(56, 0, coreScale, coreScale, coreScale, 0.0f, 1, 80);
		if (m_pCenterLight)
		{
			m_pCenterLight->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			m_pCenterLight->m_nFade = 0;
			m_pCenterLight->m_vecPosition = m_vecPosition;
			m_pCenterLight->m_vecPosition.y -= 0.5f;
			m_pCenterLight->SetColor(m_nLevel == 0 ? 0xFFFF7711 : 0xFF5555AA);

			g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterLight);
		}

		m_pCenterLight2 = new TMEffectBillBoard(2, 0, innerScale, innerScale, innerScale, 0.0f, 1, 80);
		if (m_pCenterLight2)
		{
			m_pCenterLight2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			m_pCenterLight2->m_nFade = 0;
			m_pCenterLight2->m_vecPosition = m_vecPosition;
			m_pCenterLight2->m_vecPosition.y -= 0.5f;
			g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterLight2);
		}

		m_pCenterFlare = new TMEffectBillBoard(60, 0, 2.5f, 2.0f, 2.5f, 0.0f, 1, 80);
		if (m_pCenterFlare)
		{
			m_pCenterFlare->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			m_pCenterFlare->m_nFade = 0;
			m_pCenterFlare->m_vecPosition = m_vecPosition;
			m_pCenterFlare->m_vecPosition.y -= 0.5f;
			m_pCenterFlare->SetColor(m_nLevel == 0 ? 0x33881100 : 0xFF5555AA);

			g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterFlare);
		}
	}
}

TMSkillMeteorStorm::~TMSkillMeteorStorm()
{
	g_pObjectManager->DeleteObject(m_pCenterLight);
	g_pObjectManager->DeleteObject(m_pCenterLight2);
	g_pObjectManager->DeleteObject(m_pCenterFlare);
	g_pObjectManager->DeleteObject(m_pLightMap);
}

void TMSkillMeteorStorm::SpawnImpact()
{
	if (!g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)
		return;

	TMEffectBillBoard* pEffect = nullptr;

	if (!m_nLevel || m_nLevel == 9)
		pEffect = new TMEffectBillBoard(33, 999, 3.5f, -1.5f, 3.5f, 0.004f, 9, 111);

	switch (m_nLevel)
	{
	case 10:
		pEffect = new TMEffectBillBoard(33, 999, 3.5f, -1.5f, 3.5f, 0.004f, 9, 111);
		break;
	case 1:
		pEffect = new TMEffectBillBoard(71, 888, 0.5f, 0.5f, 0.5f, 0.0f, 8, 111);
		break;
	case 4:
		pEffect = new TMEffectBillBoard(33, 999, 1.5f, 1.5f, 1.5f, 0.004f, 9, 111);
		break;
	case 6:
		pEffect = new TMEffectBillBoard(71, 888, 5.0f, 5.0f, 5.0f, 0.0f, 9, 90);
		break;
	}

	if (pEffect)
	{
		pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
		pEffect->m_nFade = 0;
		pEffect->m_vecPosition = m_vecTargetPos;
		pEffect->m_vecPosition.y -= 1.5f;
		g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
	}

	int nSoundIndex = 152;
	TMShade* pLightMap = nullptr;
	TMEffectBillBoard2* pEffect2 = nullptr;

	if (!m_nLevel || m_nLevel == 9)
	{
		pEffect2 = new TMEffectBillBoard2(8, 500u, 0.0099999998f, 0.00999999978f, 0.0099999998f, 0.0099999998f, 0);

		if (pEffect2)
		{
			pEffect2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			pEffect2->m_vecPosition = m_vecTargetPos;
			pEffect2->m_vecPosition.y -= 0.60000002f;

			g_pCurrentScene->m_pEffectContainer->AddChild(pEffect2);
		}

		pLightMap = new TMShade(4, 7, 1.0f);

		if (pLightMap)
			pLightMap->SetColor(0xFFFF7711);
	}

	switch (m_nLevel)
	{
	case 10:
	{
		TMEffectBillBoard2* pChild = new TMEffectBillBoard2(8, 500, 1.0f, 1.0f, 1.0f, 0.0099999998f, 0);

		if (pChild)
		{
			pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			pChild->m_vecPosition = m_vecTargetPos;
			pChild->m_vecPosition.y -= 0.60000002f;

			g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
		}

		pLightMap = new TMShade(4, 7, 1.0f);
		if (pLightMap)
			pLightMap->SetColor(0xFFFF7711);
	}
	break;
	case 1:
		nSoundIndex = 154;

		pLightMap = new TMShade(2, 7, 1.0f);
		if (pLightMap)
			pLightMap->SetColor(0xFF3333FF);
		break;
	case 3:
		pLightMap = new TMShade(2, 7, 1.0f);
		if (pLightMap)
			pLightMap->SetColor(0xFFFF7722);
		break;
	case 4:
	{
		auto pChild = new TMEffectBillBoard2(8, 500u, 0.0099999998f, 0.0099999998f, 0.0099999998f, 0.0099999998f, 0); // v204

		if (pChild)
		{
			pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			pChild->m_vecPosition = m_vecTargetPos;
			pChild->m_vecPosition.y -= 0.60000002f;
			pChild->SetColor(0xFFFF7711);

			g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
		}

		pLightMap = new TMShade(2, 7, 1.0f);
		if (pLightMap)
			pLightMap->SetColor(0xFFFF7711);
	}
	break;
	case 6:
	{
		auto pChild = new TMEffectBillBoard2(8, 1000u, 0.0099999998f, 0.0099999998f, 0.0099999998f, 0.0060000001f, 0);

		if (pChild)
		{
			pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			pChild->m_vecPosition = m_vecTargetPos;
			pChild->m_vecPosition.y -= 0.60000002f;
			pChild->SetColor(0xFFFF7711);

			g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
		}

		pLightMap = new TMShade(2, 7, 1.0f);
		if (pLightMap)
			pLightMap->SetColor(0xFFFF7711);
	}
	break;
	}

	if (pLightMap)
	{
		pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
		pLightMap->SetPosition({ m_vecTargetPos.x, m_vecTargetPos.z });
		pLightMap->m_dwLifeTime = 1500;
		// Created during FrameMove, the shade renders once before its own
		// first FrameMove: apply the start of its fade now.
		pLightMap->FrameMove(0);

		g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);
	}

	if (m_nLevel == 2)
	{
		auto pParticle4 = new TMEffectParticle(m_vecTargetPos, 4, 12, 3.0f, 0xFFFFAA00, 0, 56, 1.0f, 1, {}, 1000u); 

		if (pParticle4)
			g_pCurrentScene->m_pEffectContainer->AddChild(pParticle4);

		unsigned int dwColor = 0x44444444;
		auto pExplosion4 = new TMSkillExplosion2(m_vecTargetPos, 0, 3.0f, 210u, dwColor);
		if (pExplosion4)
			g_pCurrentScene->m_pEffectContainer->AddChild(pExplosion4);

		auto pBill4 = new TMEffectBillBoard(59, 2500u, 1.2f, 1.2f, 1.2f, 0.003f, 1, 80);
		if (pBill4)
		{
			pBill4->m_vecPosition = { m_vecTargetPos.x, m_vecTargetPos.y + 1.0f, m_vecTargetPos.z };
			pBill4->m_vecStartPos = pBill4->m_vecPosition;
			pBill4->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
			
			if (g_pDevice->m_bSavage == 1 || g_pDevice->m_bIntel == 1)
				pBill4->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

			pBill4->SetColor(0xFFFFFFFF);
			g_pCurrentScene->m_pEffectContainer->AddChild(pBill4);
		}

		struct Quadrant
		{
			float x, z;
			unsigned int explosionLifetime;
		};
		constexpr Quadrant quadrants[] = {
			{-3.0f, -3.0f, 2120u}, {-3.0f, 3.0f, 210u},
			{3.0f, -3.0f, 210u}, {3.0f, 3.0f, 210u},
		};
		for (const auto& quadrant : quadrants)
		{
			const TMVector3 center{m_vecTargetPos.x + quadrant.x, m_vecTargetPos.y, m_vecTargetPos.z + quadrant.z};
			auto pParticle = new TMEffectParticle(center, 4, 12, 0.1f, 0xFFFFAA00, 0, 56, 1.0f, 1, {}, 1000u);
			if (pParticle)
				g_pCurrentScene->m_pEffectContainer->AddChild(pParticle);

			auto pExplosion = new TMSkillExplosion2(center, 0, 3.0f, quadrant.explosionLifetime, dwColor);
			if (pExplosion)
				g_pCurrentScene->m_pEffectContainer->AddChild(pExplosion);

			auto pBill = new TMEffectBillBoard(59, 2500u, 1.2f, 1.2f, 1.2f, 0.003f, 1, 80);
			if (pBill)
			{
				pBill->m_vecPosition = {center.x, center.y + 1.0f, center.z};
				pBill->m_vecStartPos = pBill->m_vecPosition;
				pBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
				if (g_pDevice->m_bSavage == 1 || g_pDevice->m_bIntel == 1)
					pBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

				pBill->SetColor(0xFFFFFFFF);
				g_pCurrentScene->m_pEffectContainer->AddChild(pBill);
			}
		}

		nSoundIndex = 309;
	}

	if (g_pSoundManager && g_pSoundManager->GetSoundData(nSoundIndex))
		g_pSoundManager->GetSoundData(nSoundIndex)->Play(0, 0);
}

int TMSkillMeteorStorm::Render()
{
	if (!m_bVisible || m_fProgress < 0.05f)
		return 1;

	TMEffect::Render();

	auto* renderer = g_pDevice->NativeFrame();
	if (!renderer)
		return 1;
	const auto world = [&](const TMMesh& mesh, float yaw, float pitch, float width, float height)
	{
		return mesh.WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z, yaw, pitch, 0.0f, width, height);
	};
	switch (m_nLevel)
	{
	case 1:
	{
		auto* mesh = g_pMeshManager->GetCommonMeshData(708, 1, 180000);
		if (!mesh)
			return 0;
		renderer->DrawAdditiveEffectMesh(*mesh,
			world(*mesh, m_fAngle + WydToRadian(90), WydToRadian(45), 1.7f, 1.7f),
			*g_pDevice, 0xFFFFFFFFu, 19, true);
		break;
	}
	case 2:
	{
		auto* mesh = g_pMeshManager->GetCommonMeshData(1608, 0, 180000);
		if (!mesh)
			return 0;
		renderer->DrawLitEffectMesh(*mesh, world(*mesh, 0.0f, 0.0f, 3.0f, 3.0f), false, *g_pDevice);
		break;
	}
	case 3:
		for (int index = 2816; index <= 2818; ++index)
		{
			auto* mesh = g_pMeshManager->GetCommonMeshData(index, 0, 180000);
			if (!mesh)
				return 0;
			renderer->DrawAdditiveEffectMesh(*mesh, world(*mesh, m_fAngle, 0.0f, mesh->m_fScaleH, mesh->m_fScaleV),
				*g_pDevice, std::nullopt, std::nullopt, true);
		}
		break;
	case 5:
	{
		auto* mesh = g_pMeshManager->GetCommonMeshData(2840, 1, 180000);
		if (!mesh)
			return 0;
		using namespace textured_draw11;
		renderer->DrawEffectMesh(*mesh,
			world(*mesh, m_fAngle + WydToRadian(180), 0.0f, mesh->m_fScaleH, mesh->m_fScaleV),
			FrameRenderer11::UnlitWorldEffect(Blend::SourceColorInverseSourceColor, true), *g_pDevice);
		break;
	}
	}

	return 1;
}

int TMSkillMeteorStorm::IsVisible()
{
	m_fRadius = 1.0f;
	return TMEffect::IsVisible();
}

int TMSkillMeteorStorm::FrameMove(unsigned int dwServerTime)
{
	if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELECT_SERVER)
		m_pOwner = nullptr;

	dwServerTime = g_pTimerManager->GetServerTime();

	if (!UpdateVisibility())
		return 0;

	if (static_cast<float>(static_cast<int>(dwServerTime - m_dwStartTime)) < 0.0f)
		return 1;

	if (m_nLevel == 9 || m_nLevel == 10)
	{
		// Instant variants expire on their first frame.
		if (!m_cDeleted)
			SpawnImpact();
		g_pObjectManager->DeleteObject(this);
	}

	if (m_pOwner)
	{
		m_vecTargetPos.x = m_pOwner->m_vecPosition.x;
		m_vecTargetPos.z = m_pOwner->m_vecPosition.y;
		m_vecTargetPos.y = m_pOwner->m_fHeight + 1.0f;
	}

	auto vecDPos = m_vecTargetPos - m_vecStartPos;
	m_fAngle = atan2f(vecDPos.x, vecDPos.z) - WydToRadian(90);

	if (m_nLevel != 2 || m_fLength <= 33.0f || m_fDestLength >= 33.0f)
		m_fProgress = (static_cast<float>(static_cast<int>(dwServerTime - m_dwStartTime))) / static_cast<float>(m_dwLifeTime);
	else
		m_fProgress = (static_cast<float>(static_cast<int>(dwServerTime - m_dwStartTime))) / static_cast<float>(m_dwLifeTime) + 0.80f;

	if (m_fProgress < 1.0f)
	{
		m_vecPosition = (m_vecStartPos * (1.0f - m_fProgress)) + (m_vecTargetPos * m_fProgress);

		if (!m_nLevel)
		{
			if (m_pCenterLight)
				m_pCenterLight->m_vecPosition = m_vecPosition;
			if (m_pCenterLight2)
				m_pCenterLight2->m_vecPosition = m_vecPosition;
			if (m_pCenterFlare)
				m_pCenterFlare->m_vecPosition = m_vecPosition;

			if (m_pLightMap)
				m_pLightMap->SetPosition({ m_vecPosition.x, m_vecPosition.z });
		}
		else if (m_nLevel != 1 || m_bPlaySound || m_fProgress <= 0.1f)
		{
			if (m_nLevel == 4)
			{
				if (m_pCenterLight)
					m_pCenterLight->m_vecPosition = m_vecPosition;
				if (m_pCenterLight2)
					m_pCenterLight2->m_vecPosition = m_vecPosition;
				if (m_pCenterFlare)
					m_pCenterFlare->m_vecPosition = m_vecPosition;

				if (m_pLightMap)
					m_pLightMap->SetPosition({ m_vecPosition.x, m_vecPosition.z });
			}
			else if (m_nLevel == 6)
			{
				if (m_pCenterLight)
					m_pCenterLight->m_vecPosition = m_vecPosition;
				if (m_pCenterLight2)
					m_pCenterLight2->m_vecPosition = m_vecPosition;
				if (m_pCenterFlare)
					m_pCenterFlare->m_vecPosition = m_vecPosition;

				if (m_pLightMap)
					m_pLightMap->SetPosition({ m_vecPosition.x, m_vecPosition.z });
			}
		}
		else
		{
			m_bPlaySound = 1;
			if (g_pSoundManager && g_pSoundManager->GetSoundData(161))
				g_pSoundManager->GetSoundData(161)->Play(0, 0);
		}

		switch (m_nLevel)
		{
		case 2:
			m_vecPosition.y = ((sinf(m_fProgress * WydToRadian(180)) * m_fLength) * 0.2f) + m_vecPosition.y;
			break;
		case 3:
			m_fAngle = ((static_cast<float>(dwServerTime % 250)) * WydToRadian(180)) / 125.0f;
			break;
		case 6:
			m_fAngle = ((static_cast<float>(dwServerTime % 250)) * WydToRadian(180)) / 85.0f;

			m_vecPosition.x += sinf(m_fProgress * WydToRadian(180) * 16.0f);
			m_vecPosition.z += sinf(m_fProgress * WydToRadian(180) * 16.0f);
			break;
		}

        const int nTotalEffects = 4 * static_cast<int>(m_emissionClock.Steps(dwServerTime));
		for (int j = 0; j < nTotalEffects; ++j)
		{
			int nRand = rand() % 5;
			float fRand = static_cast<float>(nRand);
			auto pBill = new TMEffectBillBoard(0,
				1000u,
				fRand * 0.1f + 0.40f,
				fRand * 0.1f + 0.40f,
				fRand * 0.1f + 0.40f,
				0.001f, 1, 80);

			if (pBill)
			{
				pBill->m_vecPosition = { fRand * 0.0099999998f + m_vecPosition.x, m_vecPosition.y - 0.69999999f + fRand * 0.0099999998f, fRand * 0.0099999998f + m_vecPosition.z };
				pBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
				pBill->m_bStickGround = 1;

				if (m_nLevel)
				{
					switch (m_nLevel)
					{
					case 1:
						pBill->SetColor(0xFF3333FF);
						break;
					case 2:
						pBill->SetColor(0xFFFFEE55);
						break;
					case 3:
						pBill->SetColor(0xFF555555);
						break;
					case 4:
						pBill->SetColor(0xFFFF7711);
						break;
					case 5:
						pBill->SetColor(0xFF6677FF);
						break;
					}
				}
				else
					pBill->SetColor(0xFFFF7711);

				g_pCurrentScene->m_pEffectContainer->AddChild(pBill);

				if (j % 4 == 3 && m_nLevel == 2)
				{
					auto pChild = new TMEffectBillBoard(59, 800, fRand * 0.1f + 0.40f, fRand * 0.1f + 0.40f, fRand * 0.1f + 0.40f, 0.001f, 1, 80);
					if (pChild)
					{
						pChild->m_vecPosition = { m_vecPosition.x - 0.0099999998f, m_vecPosition.y - 0.69999999f, m_vecPosition.z - 0.0099999998f };
						pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;

						if (g_pDevice->m_bSavage == 1 || g_pDevice->m_bIntel == 1)
							pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

						pChild->m_bStickGround = 1;
						pChild->SetColor(0xFFFFFFFF);

						g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
					}
				}

				if (!m_nLevel || m_nLevel == 4)
				{
					auto pChild = new TMEffectBillBoard(59, 800, fRand * 0.1f + 0.40f, fRand * 0.1f + 0.40f, fRand * 0.1f + 0.40f, 0.001f, 1, 80);
					if (pChild)
					{
						pChild->m_vecPosition = { m_vecPosition.x - 0.0099999998f, m_vecPosition.y - 0.5f, m_vecPosition.z - 0.0099999998f };
						pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;

						if (g_pDevice->m_bSavage == 1 || g_pDevice->m_bIntel == 1)
							pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

						pChild->m_bStickGround = 1;

						if (j % 4 == 3)
						{
							pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_NONEBRIGHT;
							pChild->SetColor(0xFFFFFF28);
						}
						else
						{
							pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
							pChild->SetColor(0xFFFF7711);
						}

						g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
					}
				}
			}
		}

	}
	else
	{
		// The impact belongs to natural expiry. A destructor during scene
		// teardown would attach it to the next scene.
		if (!m_cDeleted)
			SpawnImpact();
		g_pObjectManager->DeleteObject(this);
	}

	return 1;
}
