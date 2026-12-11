#include "pch.h"
#include "TMScene.h"
#include "TMEffectBillBoard.h"
#include "TMSkillDoubleSwing.h"
#include "EffectTiming.h"
#include "TMUtil.h"
#include "TMShade.h"
#include "TMGlobal.h"
#include "TMMesh.h"
#include "TMObject.h"
#include "TMSkillFire.h"
#include "../../d3d11/FrameRenderer11.h"

TMSkillDoubleSwing::TMSkillDoubleSwing(TMVector3 vecStart, TMVector3 vecTarget, int nLevel, TMObject* pOwner)
    : TMEffect()
{
    m_fAngle = 0.0;
    m_fAngle2 = 0.0;
    m_fProgress = 0.0;
    m_nMeshIndex = 702;

    m_vecPosition = m_vecStartPos = vecStart;
    m_vecTargetPos = vecTarget;
    m_nLevel = nLevel;
    m_dwStartTime = g_pTimerManager->GetServerTime();
    GetSoundAndPlay(160, 0, 0);

    auto vecD = vecTarget - vecStart;
    float fLength = vecD.Length();
    m_dwLifeTime = 300 * (unsigned int)fLength;
    if (!m_dwLifeTime)
        m_dwLifeTime = 1;
    if (m_dwLifeTime > 5000)
        m_dwLifeTime = 5000;

    m_pLightMap = nullptr;
    switch (m_nLevel)
    {
    case 0:
        m_pLightMap = new TMShade(3, 7, 1.0f);
        if (m_pLightMap)
            m_pLightMap->SetColor(0x00005533);
        break;
    case 1:
        m_pLightMap = new TMShade(5, 7, 1.0f);
        if (m_pLightMap)
            m_pLightMap->SetColor(0x0076FFFE + 2);
        break;
    case 2:
        m_pLightMap = new TMShade(3, 7, 1.0f);
        if (m_pLightMap)
            m_pLightMap->SetColor(0x00003355);
        break;
    case 3:
        m_pLightMap = new TMShade(3, 7, 1.0f);
        if (m_pLightMap)
            m_pLightMap->SetColor(0x00553352 + 3);
        break;
    case 4:
        m_pLightMap = new TMShade(0, 7, 1.0f);
        if (m_pLightMap)
            m_pLightMap->SetColor(0x0076FFFE + 2);
        break;
    }

    if (m_pLightMap)
        m_pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

    m_pOwner = pOwner;
    g_pCurrentScene->m_pEffectContainer->AddChild(m_pLightMap);

    m_pCenterLight = 0;
    m_pCenterLight2 = 0;
    m_pCenterFlare = 0;
    if (m_nLevel == 2)
        m_nMeshIndex = 12;
    if (m_nLevel == 2 || m_nLevel == 3)
    {
        m_pCenterLight = new TMEffectBillBoard(56, 0, 1.0f, 1.0f, 1.0f, 0.0f, 1, 80);
        if (m_pCenterLight)
        {
            m_pCenterLight->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            m_pCenterLight->m_nFade = 0;
            m_pCenterLight->m_vecPosition = m_vecTargetPos;
            m_pCenterLight->m_vecPosition.y -= 0.5f;
            if (m_nLevel == 2)
                m_pCenterLight->SetColor(0xFF55EEFF);
            else
                m_pCenterLight->SetColor(0xFFFF55EE);
            g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterLight);
        }

        m_pCenterLight2 = new TMEffectBillBoard(2, 0, 0.5f, 0.5f, 0.5f, 0.0f, 1, 80);
        if (m_pCenterLight2)
        {
            m_pCenterLight2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            m_pCenterLight2->m_nFade = 0;
            m_pCenterLight2->m_vecPosition = m_vecTargetPos;
            m_pCenterLight2->m_vecPosition.y -= 0.5f;
            g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterLight2);
        }

        m_pCenterFlare = new TMEffectBillBoard(60, 0, 2.5f, 2.0f, 2.5f, 0.0f, 1, 80);
        if (m_pCenterFlare)
        {
            m_pCenterFlare->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            m_pCenterFlare->m_nFade = 0;
            m_pCenterFlare->m_vecPosition = m_vecTargetPos;
            m_pCenterFlare->m_vecPosition.y -= 0.5f;
            if (m_nLevel == 2)
                m_pCenterFlare->SetColor(0x33003344);
            else
                m_pCenterFlare->SetColor(0x33440033);
            g_pCurrentScene->m_pEffectContainer->AddChild(m_pCenterFlare);
        }
    }
}

TMSkillDoubleSwing::~TMSkillDoubleSwing()
{
    g_pObjectManager->DeleteObject(m_pCenterLight);
    g_pObjectManager->DeleteObject(m_pCenterLight2);
    g_pObjectManager->DeleteObject(m_pCenterFlare);
    g_pObjectManager->DeleteObject(m_pLightMap);
}

int TMSkillDoubleSwing::Render()
{
    if (!m_bVisible || m_fProgress < 0.050000001)
        return 1;

    auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);
    if (!pMesh)
        return 0;

    float scaleH = pMesh->m_fScaleH;
    float scaleV = pMesh->m_fScaleV;
    if (!m_nLevel)
    {
        scaleH = 1.5f;
        scaleV = 1.5f;
    }
    else if (m_nLevel == 1)
    {
        scaleH = 5.0f;
        scaleV = 2.0f;
    }
    else if (m_nLevel == 4)
    {
        scaleH = 5.8f;
        scaleV = 3.0f;
    }

    if (m_nLevel != 3)
    {
        unsigned int dwCol = 0xFFAAAAAA;
        if (m_nLevel == 1)
            dwCol = 0xFFFF0000;
        if (m_nLevel == 4)
            dwCol = 0xFFDD4400;
        using namespace textured_draw11;
        const auto world = pMesh->WorldTransform(m_vecPosition.x, m_vecPosition.y, m_vecPosition.z,
            m_fAngle, m_fAngle2, WydToRadian(90), scaleH, scaleV);
        if (auto* renderer = g_pDevice->NativeFrame())
            renderer->DrawEffectMesh(*pMesh, world, {Blend::Additive, Cull::None, true, true, 180000},
                *g_pDevice, dwCol, 91);
    }

    return 1;
}

int TMSkillDoubleSwing::IsVisible()
{
    auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);
    if (pMesh)
        m_fRadius = pMesh->m_fRadius;
    else
        m_fRadius = 1.0f;

    return TMEffect::IsVisible();
}

int TMSkillDoubleSwing::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();

    // Lifetime must advance even when the mesh failed to load or is offscreen.
    m_fProgress = static_cast<float>(effect_timing::ClampedAge(dwServerTime, m_dwStartTime)) /
        static_cast<float>(m_dwLifeTime);
    if (m_fProgress >= 1.0f || (m_nLevel == 4 && m_fProgress > 0.5f))
    {
        // Spawn the follow-up only on natural expiry, never during scene teardown.
        if (!m_cDeleted && m_nLevel == 4 && g_pCurrentScene && g_pCurrentScene->m_pEffectContainer)
            g_pCurrentScene->m_pEffectContainer->AddChild(new TMSkillFire(m_vecTargetPos, 0, nullptr, 0xFFFFFFFF, 0x22331100));
        g_pObjectManager->DeleteObject(this);
        return 1;
    }

    auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, 1, 180000);
    if (!pMesh)
        return 0;
    if (!UpdateVisibility())
        return 0;

    if (m_fProgress > 0.5f && m_pOwner)
        m_pOwner = 0;
    if (m_pOwner)
    {
        m_vecTargetPos.x = m_pOwner->m_vecPosition.x;
        m_vecTargetPos.z = m_pOwner->m_vecPosition.y;
        m_vecTargetPos.y = m_pOwner->m_fHeight + 1.0f;
    }

    auto vecDPos = m_vecTargetPos - m_vecStartPos;
    m_fAngle = atan2f(vecDPos.x, vecDPos.z) - WydToRadian(90);
    if (m_nLevel == 2)
        m_fAngle2 = ((float)(dwServerTime % 1000) * WydToRadian(360)) / 1000.0f;

    if (m_nLevel == 4)
        m_vecPosition = (m_vecStartPos * (1.0f - m_fProgress)) + ((m_vecTargetPos + (vecDPos * 2.0f)) * m_fProgress);
    else
        m_vecPosition = (m_vecStartPos * (1.0f - m_fProgress)) + ((m_vecTargetPos + (vecDPos * 3.0f)) * m_fProgress);

    if (m_nLevel == 2 || m_nLevel == 3)
    {
        if (m_pCenterLight)
            m_pCenterLight->m_vecPosition = m_vecPosition;
        if (m_pCenterLight2)
            m_pCenterLight2->m_vecPosition = m_vecPosition;
        if (m_pCenterFlare)
            m_pCenterFlare->m_vecPosition = m_vecPosition;
    }

    if (m_pLightMap)
        m_pLightMap->SetPosition({ m_vecPosition.x, m_vecPosition.z });
    if (m_nLevel != 3 && effect_timing::EmissionDue(dwServerTime, m_dwStartTime, m_lastEmission, 100))
    {
        int nRand = rand() % 5;
        auto pBill = new TMEffectBillBoard(
            0,
            1000,
            ((float)nRand * 0.2f) + 0.3f,
            ((float)nRand * 0.2f) + 0.3f,
            ((float)nRand * 0.2f) + 0.3f,
            0.001f,
            1,
            80);
        pBill->m_vecPosition = { m_vecPosition.x, m_vecPosition.y - 0.5f, m_vecPosition.z };
        pBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pBill->m_bStickGround = 1;       
        if (m_nLevel == 0)
            pBill->SetColor(0xFFAAFFEE);
        else if (m_nLevel == 1)
            pBill->SetColor(0xFFFF9999);
        g_pCurrentScene->m_pEffectContainer->AddChild(pBill);

        m_lastEmission = dwServerTime;
    }

    return 1;
}
