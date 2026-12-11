#include "pch.h"
#include "TMSkillIceSpear.h"
#include "EffectTiming.h"
#include "TMShade.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "TMFieldScene.h"
#include "TMSkillFreezeBlade.h"
#include "TMMesh.h"
#include "../../d3d11/FrameRenderer11.h"

TMSkillIceSpear::TMSkillIceSpear(TMVector3 vecStart, TMVector3 vecTarget, int, TMObject* pOwner) :
	TMEffect()
{
    m_fAngle = 0.0f;
    m_fProgress = 0.0f;
    m_vecPosition = m_vecStartPos = vecStart;    
    m_vecTargetPos = vecTarget;
    m_dwStartTime = g_pTimerManager->GetServerTime();

    GetSoundAndPlay(154, 0, 0);

    TMVector3 vecD{ vecTarget - vecStart };
    float fLength = vecD.Length();

    m_dwLifeTime = 100 * (unsigned int)fLength;
    if (!m_dwLifeTime)
        m_dwLifeTime = 1;
    if (m_dwLifeTime > 5000)
        m_dwLifeTime = 5000;

    m_pLightMap = new TMShade(4, 7, 1.0f);
    if (m_pLightMap)
    {
        m_pLightMap->SetColor(0x33333344);
        m_pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    }

    m_pOwner = pOwner;
    GetSoundAndPlay(160, 0, 0);    
}

TMSkillIceSpear::~TMSkillIceSpear()
{
    SAFE_DELETE(m_pLightMap);
}

void TMSkillIceSpear::SpawnImpact()
{
    if (!g_bHideEffect && g_pCurrentScene && g_pCurrentScene->m_pEffectContainer)
        g_pCurrentScene->m_pEffectContainer->AddChild(new TMSkillFreezeBlade(
            { m_vecTargetPos.x, m_vecTargetPos.y - 1.0f, m_vecTargetPos.z }, 1, 0, 0));
}

int TMSkillIceSpear::Render()
{
    if (!m_bVisible || m_fProgress < 0.05f)
        return 1;

    auto pMesh = g_pMeshManager->GetCommonMeshData(708, 1, 180000);
    if (!pMesh)
        return 1;

    if (auto* renderer = g_pDevice->NativeFrame())
    {
        const auto world = pMesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
            m_fAngle, 0, WydToRadian(90));
        renderer->DrawAdditiveEffectMesh(*pMesh, world, *g_pDevice, 0xFFFFFFFFu, 19, true);
    }

    if (m_pLightMap)
        m_pLightMap->RenderUnder();

    return 1;
}

int TMSkillIceSpear::IsVisible()
{
    auto pMesh = g_pMeshManager->GetCommonMeshData(708, 1, 180000);
    if (pMesh)
        m_fRadius = pMesh->m_fRadius;
    else
        m_fRadius = 1.0f;

    return TMEffect::IsVisible();
}

int TMSkillIceSpear::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();
    
    if (!UpdateVisibility())
        return 0;


    m_fProgress = static_cast<float>(effect_timing::ClampedAge(dwServerTime, m_dwStartTime)) /
        static_cast<float>(m_dwLifeTime);
    if (m_fProgress > 0.5f && m_pOwner)
        m_pOwner = nullptr;

    if (m_pOwner)
    {
        m_vecTargetPos.x = m_pOwner->m_vecPosition.x;
        m_vecTargetPos.z = m_pOwner->m_vecPosition.y;
        m_vecTargetPos.y = m_pOwner->m_fHeight + 1.0f;
    }

    TMVector3 vecDPos{ m_vecTargetPos - m_vecStartPos };
    m_fAngle = atan2f(vecDPos.x, vecDPos.z) - WydToRadian(90);
    if (m_fProgress < 1.0f)
    {
        m_vecPosition = (m_vecStartPos * (1.0f - m_fProgress)) + (m_vecTargetPos * m_fProgress);
        if (m_pLightMap)
            m_pLightMap->SetPosition({ m_vecPosition.x, m_vecPosition.z });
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
