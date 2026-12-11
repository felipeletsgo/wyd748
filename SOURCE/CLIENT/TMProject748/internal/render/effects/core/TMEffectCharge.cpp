#include "pch.h"
#include "EffectVisualMath.h"
#include "TMObject.h"
#include "TMEffectCharge.h"
#include "TMGlobal.h"
#include "TMMesh.h"
#include "TMHuman.h"
#include "EffectTiming.h"
#include "../../d3d11/FrameRenderer11.h"

TMEffectCharge::TMEffectCharge(TMObject* pParent, int nType, unsigned int dwColor) :
	TMEffect()
{
    m_dwLifeTime = 1000;
    m_fProgress = 0.0;
    m_fAngle = 0.0;
    m_pOwner = pParent;

    if (m_pOwner)
        m_vecPosition = { m_pOwner->m_vecPosition.x, m_pOwner->m_fHeight, m_pOwner->m_vecPosition.y };
    else
        m_vecPosition = {};

    m_nType = nType;
    m_dwStartTime = g_pTimerManager->GetServerTime();
    if (m_nType == 2)
        m_dwStartTime += 300 * (unsigned int)rand();

    m_dwRand = (unsigned int)rand();
    SetColor(dwColor);
}

TMEffectCharge::~TMEffectCharge()
{
}

int TMEffectCharge::Render()
{
    if (g_bHideEffect == 1)
        return 1;
    if (m_fProgress < 0.05f)
        return 1;
    if (m_bVisible == 1)
    {
        const float ownerScale = m_pOwner && m_pOwner->m_dwObjType == 3 ? 1.8f : 1.0f;
        const float horizontalScale = (m_nType == 3 ? 1.4f : 0.8f) * ownerScale;
        const int texture = m_nType == 0 ? 57 : 99;
        if (auto* renderer = g_pDevice->NativeFrame())
        {
            for (int meshIndex : {704, 705})
            {
                if (auto* mesh = g_pMeshManager->GetCommonMeshData(meshIndex, 1, 180000))
                {
                    const auto world = mesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
                        -m_fAngle, 0, WydToRadian(90), horizontalScale, mesh->m_fScaleV);
                    renderer->DrawAdditiveEffectMesh(*mesh, world, *g_pDevice, m_dwMeshColor, texture);
                }
            }
        }
    }

    return 1;
}

int TMEffectCharge::IsVisible()
{
    auto pMesh = g_pMeshManager->GetCommonMeshData(704, 1, 180000);
    if (pMesh)
        m_fRadius = pMesh->m_fRadius;
    else
        m_fRadius = 1.0f;

    return TMEffect::IsVisible();
}

void TMEffectCharge::SetColor(unsigned int dwColor)
{
    m_dwA = (dwColor & 0xFF000000) >> 24;
    m_dwR = (0xFF0000 & dwColor) >> 16;
    m_dwG = (dwColor & 0xFF00) >> 8;
    m_dwB = (unsigned char)dwColor;
}

int TMEffectCharge::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();
    IsVisible();
    if (m_dwLifeTime)
        m_fProgress = static_cast<float>(effect_timing::ClampedAge(dwServerTime, m_dwStartTime)) /
            static_cast<float>(m_dwLifeTime);
    if (m_fProgress <= 1.0f)
    {
        float fDif = fabsf(sinf(m_fProgress * WydToRadian(180)));
        float fLoc = 0.0f;
        if (m_nType == 3)
            fLoc = fDif;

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

            m_vecPosition.y += fLoc;
        }

        // Keep the instance alpha when fading the shared mesh color.
        m_dwMeshColor = effect_visual::FadeArgb(m_dwA, m_dwR, m_dwG, m_dwB, fDif);

        if (m_nType == 1)
            m_vecPosition.y = m_vecPosition.y + m_fProgress;

        fDif = fabsf(sinf((m_fProgress * WydToRadian(180)) / 2.0f));

        m_fAngle = ((fDif * WydToRadian(180)) * 6.0f) + ((float)((m_dwRand + m_dwStartTime) % 10) / 10.0f);
    }
    else if (m_nType == 2)
        m_dwStartTime = dwServerTime;
    else
        g_pObjectManager->DeleteObject(this);

    return 1;
}
