#include "pch.h"
#include "TMHuman.h"
#include "TMObject.h"
#include "TMEffectStart.h"
#include "TMGlobal.h"
#include "TMEffectBillBoard2.h"
#include "TMMesh.h"
#include "../../d3d11/FrameRenderer11.h"

TMEffectStart::TMEffectStart(TMVector3 vecPosition, int nType, TMHuman* pOwner) :
	TMEffect()
{
    m_dwLifeTime = 3000;
    m_fAngle = 0.0;
    m_fProgress = 0.0;
    m_vecPosition = vecPosition;
    m_nType = nType;

    if (m_nType == 4)
        m_dwLifeTime = 0;

    m_ageClock.Start(g_pTimerManager->GetServerTime());
    m_pOwner = pOwner;

    if (!m_nType)
    {
        auto pBill2 = new TMEffectBillBoard2(1, 2000, 0.5f, 0.5f, 0.5f, 0.0020000001f, 0);
        pBill2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pBill2->m_vecPosition = vecPosition;
        pBill2->m_vecPosition.y += 0.05f;
        g_pCurrentScene->m_pEffectContainer->AddChild(pBill2);
    }
}

TMEffectStart::~TMEffectStart()
{
}

int TMEffectStart::Render()
{
    if (g_bHideEffect == 1)
        return 1;
    if (m_fProgress < 0.05f)
        return 1;

    if (m_bVisible == 1)
    {
        auto pMesh = g_pMeshManager->GetCommonMeshData(703, 1, 180000);
        if (pMesh)
        {
            int texture = m_nType + 51;
            switch (m_nType)
            {
            case 2: texture = 54; break;
            case 3: texture = 20; break;
            case 4: texture = 51; break;
            case 5: texture = 152; break;
            }
            const float yaw = m_nType >= 0 && m_nType <= 5 ? m_fAngle : 0.0f;
            const auto world = pMesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
                yaw, 0, WydToRadian(90), m_fMeshScaleH, 1.0f);
            if (auto* renderer = g_pDevice->NativeFrame())
                renderer->DrawAdditiveEffectMesh(*pMesh, world, *g_pDevice, m_dwMeshColor, texture);
        }
    }
    return 1;
}

int TMEffectStart::IsVisible()
{
    auto pMesh = g_pMeshManager->GetCommonMeshData(703, 1, 180000);
    if (pMesh)
        m_fRadius = pMesh->m_fRadius;
    else
        m_fRadius = 1.0f;

    return TMEffect::IsVisible();
}

int TMEffectStart::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();
    IsVisible();
    const auto age = m_ageClock.Advance(dwServerTime);
    if (m_dwLifeTime)
        m_fProgress = static_cast<float>(age) / static_cast<float>(m_dwLifeTime);
    else
        m_fProgress = effect_timing::CycleProgress(static_cast<unsigned int>(age), 2000);

    if (m_fProgress <= 1.0f)
    {
        // Render applies this gray level and width to the shared mesh 703.
        // Render keeps the established vertical scale of 1.0.
        float fDif = fabsf(sinf(m_fProgress * WydToRadian(180)));
        const unsigned int ucColor = (unsigned char)(255.0f * fDif);
        m_dwMeshColor = ucColor | (ucColor << 8) | (ucColor << 16);

        switch (m_nType)
        {
        case 1:
            m_fMeshScaleH = (float)(m_fProgress * 0.69999999f) + 0.2f;
            break;
        case 4:
        {
            float fRest = 0.3f;
            if (m_pOwner && m_pOwner->m_dwObjType == 3 && static_cast<TMHuman*>(m_pOwner)->m_cMount == 1)
                fRest = 0.69f;

            m_fMeshScaleH = (float)(fDif * fRest) + 0.69999999f;
        }
        break;
        case 5:
            m_fMeshScaleH = (float)(fDif * 0.5f) + 0.30000001f;
            break;
        default:
            m_fMeshScaleH = (float)(fDif * 0.5f) + 0.5f;
            break;
        }

        m_fAngle = m_fProgress * WydToRadian(180);
        if (m_pOwner)
        {
            m_vecPosition.x = m_pOwner->m_vecPosition.x;
            m_vecPosition.y = m_pOwner->m_fHeight;
            m_vecPosition.z = m_pOwner->m_vecPosition.y;
        }

        return 1;
    }

    if (m_dwLifeTime)
    {
        g_pApp->m_pObjectManager->DeleteObject(this);
        return 1;
    }

    return 1;
}
