#include "pch.h"
#include "EffectVisualMath.h"
#include "TMObject.h"
#include "TMEffectBillBoard.h"
#include "TMEffectMeshRotate.h"
#include "TMMesh.h"
#include "TMGlobal.h"
#include "../../d3d11/FrameRenderer11.h"
#include "EffectTiming.h"

TMEffectMeshRotate::TMEffectMeshRotate(TMVector3 vecPosition, int nType, TMObject* pOwner, int bFire, int bCenter) :
	m_vecStartPos{ vecPosition }
{
	m_nType = nType;
	m_fRadius = 1.0f;
	m_fScale = 1.0f;

	if (m_nType == 1)
		m_dwRotateTime = 2000;
	else
		m_dwRotateTime = 1000;

	m_bScale = 0;
	m_vecPosition = m_vecStartPos;

	m_dwStartTime = 100 * ((unsigned int)this % 10) + g_pTimerManager->GetServerTime();
	if (m_nType == 2)
		m_dwStartTime = g_pTimerManager->GetServerTime();
	m_pOwner = pOwner;
	m_bCenter = bCenter;
	m_nMeshIndex = -1;
	m_pBillBoard = 0;
	m_dwLifeTime = 0;

	if (bFire == 1)
	{
		if (m_nType == 0)
		{
			m_pBillBoard = new TMEffectBillBoard(11, 0, 0.80000001f, 1.0f, 0.80000001f, 0.0f, 8, 80);

			if (m_pBillBoard)
			{
				m_pBillBoard->SetColor(0xFF440000);
				m_pBillBoard->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
				m_pBillBoard->m_nFade = 0;
				m_pBillBoard->m_vecPosition = m_vecStartPos;
				g_pCurrentScene->m_pEffectContainer->AddChild(m_pBillBoard);
			}
		}
		else if (m_nType == 1)
		{
			m_pBillBoard = new TMEffectBillBoard(56, 0, 1.5f, 1.5f, 1.5f, 0.0f, 1, 80);

			if (m_pBillBoard)
			{
				m_pBillBoard->SetColor(0xFF55AAFF);
				m_pBillBoard->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
				m_pBillBoard->m_nFade = 2;
				m_pBillBoard->m_vecPosition = m_vecStartPos;
				g_pCurrentScene->m_pEffectContainer->AddChild(m_pBillBoard);
			}
		}
	}

	// Render can run once before the first FrameMove sets the yaw.
	m_fAngle = 0.0f;
	m_fAngle2 = 0.0f;
	SetColor(0xFFFFFFFF);
}

TMEffectMeshRotate::~TMEffectMeshRotate()
{
	if (m_pBillBoard != nullptr)
		g_pObjectManager->DeleteObject(m_pBillBoard);
}

int TMEffectMeshRotate::Render()
{
	if (g_bHideEffect == 1)
		return 1;
	if (!m_bVisible || !ShouldShow())
		return 0;

	const bool bBright = m_efAlphaType == EEFFECT_ALPHATYPE::EF_BRIGHT;
	const float pitch = m_nType == 1 ? m_fAngle2 : 0.0f;
	const auto brightColor = [&]
	{
		const float fade = m_nType == 1 ? 1.0f : sinf(m_fScale * 3.1415927f);
		const auto alpha = static_cast<unsigned int>(m_dwA * fade);
		const auto red = static_cast<unsigned int>(m_dwR * fade);
		const auto green = static_cast<unsigned int>(m_dwG * fade);
		const auto blue = static_cast<unsigned int>(m_dwB * fade);
		return blue | (green << 8) | (red << 16) | (alpha << 24);
	};
	const auto litMaterial = [&]
	{
		auto color = g_pCurrentScene->GroundGetColor(TMVector2{m_vecPosition.x, m_vecPosition.z});
		color.r = effect_visual::LitChannel(color.r, g_pDevice->m_colorLight.r, 0.2f, 0.3f);
		color.g = effect_visual::LitChannel(color.g, g_pDevice->m_colorLight.g, 0.2f, 0.3f);
		color.b = effect_visual::LitChannel(color.b, g_pDevice->m_colorLight.b, 0.2f, 0.3f);
		color.a = 1.0f;
		WydMaterial material{};
		material.Ambient = material.Diffuse = material.Emissive = color;
		material.Specular = {1.0f, 1.0f, 1.0f, 0.0f};
		return material;
	};

	auto* pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, bBright ? 1 : 0, 180000);
	auto* renderer = g_pDevice->NativeFrame();
	if (!pMesh || !renderer)
		return 0;

	const auto world = pMesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
		m_fAngle, pitch, 1.5707964f, m_fScale, m_fScale);
	if (bBright)
		renderer->DrawAdditiveEffectMesh(*pMesh, world, *g_pDevice, brightColor(), std::nullopt);
	else
	{
		using namespace textured_draw11;
		const auto material = litMaterial();
		const auto cull = g_pDevice->m_dwRenderStateList[D3DRS_CULLMODE];
		const auto winding = cull == D3DCULL_CCW ? Cull::CounterClockwise :
			cull == D3DCULL_CW ? Cull::Clockwise : Cull::None;
		renderer->DrawEffectMesh(*pMesh, world, {Blend::Alpha, winding, false, true, 180000, &material}, *g_pDevice);
	}
	return 1;
}

void TMEffectMeshRotate::HideForRender()
{
	m_bVisible = 0;
	if (m_pBillBoard)
		m_pBillBoard->m_bShow = 0;
}

int TMEffectMeshRotate::FrameMove(unsigned int dwServerTime)
{
	dwServerTime = g_pTimerManager->GetServerTime();

	const bool timed = m_nType == 2 || m_nType == 3;
	const auto age = effect_timing::ClampedAge(dwServerTime, m_dwStartTime);
	if (timed && m_dwLifeTime && age > m_dwLifeTime)
	{
		g_pObjectManager->DeleteObject(this);
		return 1;
	}
	const auto phaseTime = timed ? m_dwStartTime + age : dwServerTime;
	const float phase = static_cast<float>(effect_timing::CountdownPhase(m_dwStartTime, phaseTime, m_dwRotateTime)) /
		static_cast<float>(m_dwRotateTime);
	const float fAngle = phase * 3.1415927f * 2.0f;

	if (m_nType == 1 && m_pOwner)
	{
		m_fAngle = m_pOwner->m_fAngle;
		m_fAngle2 = 0.0f;
	}
	else
	{
		m_fAngle = fAngle * 2.0f;
	}
	if (m_pOwner)
	{
		if (m_bCenter)
		{
			m_vecPosition.x = m_pOwner->m_vecPosition.x;
			m_vecPosition.z = m_pOwner->m_vecPosition.y;
			m_vecPosition.y = m_pOwner->m_fHeight;
		}
		else
		{
			m_vecPosition.x = (cosf(fAngle) * 1.0f) + m_pOwner->m_vecPosition.x;
			m_vecPosition.z =(sinf(fAngle) * 1.0f) + m_pOwner->m_vecPosition.y;
			m_vecPosition.y = m_pOwner->m_fHeight + 1.0f;
		}
	}
	else
	{
		if (m_bCenter)
		{
			m_vecPosition.x = m_vecStartPos.x;
			m_vecPosition.z = m_vecStartPos.z;
		}
		else
		{
			m_vecPosition.x = (cosf(fAngle) * 1.0f) + m_vecStartPos.x;
			m_vecPosition.z = (sinf(fAngle) * 1.0f) + m_vecStartPos.z;
		}
		m_vecPosition.y = m_vecStartPos.y;
	}

	if (m_pBillBoard)
	{
		m_pBillBoard->m_bShow = m_bShow && g_bHideEffect != 1;
		m_pBillBoard->m_vecPosition = m_vecPosition;

		if (m_nType != 1)
			m_pBillBoard->m_vecPosition.y += 0.2f;
	}
	if (m_bScale == 1)
		m_fScale = (sinf(fAngle) * 0.1f) + 0.69999999f;
	if (m_nType == 3) m_vecPosition.y -= 0.80000001f;

	// Use this frame's position. A hidden frame must not stop lifetime updates.
	const bool visible = IsVisible() != 0;
	const bool canEmit = visible && g_bHideEffect != 1;
    for (unsigned int emission = m_emissionClock.Steps(dwServerTime, canEmit); emission; --emission)
    {
        switch (m_nType)
        {
        case 1:
        {
            int nRand = rand() % 5;

            auto pEffect = new TMEffectBillBoard(
                0,
                800,
                ((float)nRand * 0.050000001f) + 0.02f,
                ((float)nRand * 0.1f) + 0.02f,
                ((float)nRand * 0.050000001f) + 0.02f,
                0.00050000002f,
                1,
                80);

            if (pEffect)
            {
                pEffect->m_vecStartPos = pEffect->m_vecPosition = m_vecPosition;
                pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pEffect->m_bStickGround = 0;
                pEffect->m_nParticleType = 1;
                pEffect->m_fParticleV = 0.0f;
                pEffect->SetColor(0x0FF6688AA);
                g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
            }
        }
        break;
        case 2:
        {
            int nRand = rand() % 20 + 5;

            auto pEffect = new TMEffectBillBoard(
                0,
                900,
                (float)nRand * 0.2f,
                (float)nRand * 0.2f,
                (float)nRand * 0.2f,
                0.00050000002f,
                1,
                80);

            if (pEffect)
            {
                pEffect->m_vecStartPos = pEffect->m_vecPosition = m_vecPosition;
                pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pEffect->m_bStickGround = 0;
                pEffect->m_nParticleType = 3;
                pEffect->m_fParticleV = 2.0f;
                pEffect->SetColor(0xFF6677CC);
                g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
            }
        }
        break;
        case 3:
        {
            int nRand = rand() % 20 + 3;

            auto pEffect = new TMEffectBillBoard(
                0,
                1500,
                (float)nRand * 0.2f,
                (float)nRand * 0.2f,
                (float)nRand * 0.2f,
                0.0000099999997f,
                1,
                80);

            if (pEffect)
            {
                pEffect->m_vecStartPos = pEffect->m_vecPosition = m_vecPosition;
                pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pEffect->m_bStickGround = 0;
                pEffect->m_nParticleType = 3;
                pEffect->m_fParticleH = 1.0f;
                pEffect->m_fParticleV = 5.0f;
                pEffect->SetColor(0xFFFF0000);
                g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
            }
        }
        break;
        }
    }


	return 1;
}

void TMEffectMeshRotate::SetColor(unsigned int dwColor)
{
	m_dwA = (dwColor & 0xFF000000) >> 24;
	m_dwR = (dwColor & 0xFF0000) >> 16;
	m_dwG = (dwColor & 0xFF00) >> 8;
	m_dwB = static_cast<unsigned char>(dwColor);
}
