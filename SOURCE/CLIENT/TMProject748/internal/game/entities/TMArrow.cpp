#include "pch.h"
#include "../../platform/diagnostics/PerfTrace.h"
#include "TMEffectBillBoard3.h"
#include "TMEffectMesh.h"
#include "TMArrow.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "TMCamera.h"
#include "TMMesh.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMShade.h"
#include "TMScene.h"
#include "TMHuman.h"
#include "TMEffectParticle.h"
#include "EntitySafetyPolicy.h"
#include "../../render/d3d11/FrameRenderer11.h"

// The scene owns the beam and lets it fade after the arrow retires.
class TMArrow::Beam final : public TMEffectBillBoard3
{
public:
    Beam(TMArrow& arrow, TMVector3 start, unsigned int color, float scale)
        : TMEffectBillBoard3(start, {start.x, start.y - 0.1f, start.z}, 410, color, 1000, scale, scale),
          m_arrow(&arrow)
    {
    }

    ~Beam() override
    {
        if (m_arrow)
            m_arrow->m_pBeam = nullptr;
    }

    void DetachArrow() { m_arrow = nullptr; }

private:
    TMArrow* m_arrow;
};

TMArrow::TMArrow(TMVector3 vecStart, TMVector3 vecTarget, int nLevel, int nType, char cAvatar, int nColor, int nDestID, bool critical)
	: TreeNode(0),
	m_critical(critical),
	m_vecStartPos{},
	m_vecTargetPos{},
	m_vecCurrentPos{},
	m_vecRotatePos1{},
	m_vecRotatePos2{},
	m_vecRotatePos3{}
{
	m_fAngle = 0.0f;
	m_fRotAngle = 0.0f;
	m_vecCurrentPos = m_vecStartPos = vecStart;
	m_vecTargetPos = vecTarget;
	m_nLevel = nLevel;
	m_nType = nType;
	m_dwStartTime = g_pTimerManager->GetServerTime();
	m_pEffectMesh = 0;
	// Type 10000, unknown types and unlisted levels of 153 set no mesh or
	// lifetime below; -1 makes GetCommonMesh return no mesh.
	m_nMeshIndex = -1;
	m_dwLifeTime = 0;
	m_bVisible = 0;
	m_vecRotatePos1.x = 0.0f;
	m_vecRotatePos1.y = 0.0f;
	m_vecRotatePos2.x = 0.0f;
	m_vecRotatePos2.y = 0.0f;
	m_vecRotatePos3.x = 0.0f;
	m_vecRotatePos3.y = 0.0f;

	auto vecD = vecTarget - vecStart;
	float fLength = vecD.Length();

    switch (m_nType)
    {
    case 151:
    {
        m_nMeshIndex = 800;
        m_fRotAngle = 0.0;
        if (nLevel > 0)
        {
            const static unsigned int dwColor[3]{ 0x00885522, 0x0AA00, 0x00AA00FF };
            m_pEffectMesh = new TMEffectMesh(28, dwColor[entity_arrow::EffectColorIndex(nLevel)], m_fRotAngle, 1);
            if (m_pEffectMesh)
            {
                m_pEffectMesh->m_fScaleH = 1.3f;
                m_pEffectMesh->m_fScaleV = 1.3f;
            }
        }

        GetSoundAndPlay(133, 0, 0);
        m_dwLifeTime = 50 * (unsigned int)fLength;
    }
    break;
    case 152:
    {
        m_dwLifeTime = 50 * (unsigned int)fLength;
        if (!nLevel)
            m_nMeshIndex = 871;
        if (nLevel == 1)
            m_nMeshIndex = 872;
        if (nLevel == 2)
        {
            m_nMeshIndex = 863;
            m_pEffectMesh = new TMEffectMesh(28, 0xFF001020, m_fRotAngle, 1);
            if (m_pEffectMesh)
            {
                m_pEffectMesh->m_fScaleH = 2.0f;
                m_pEffectMesh->m_fScaleV = 2.0f;
            }
            m_dwLifeTime = 70 * (unsigned int)fLength;
        }
        GetSoundAndPlay(134, 0, 0);
    }
    break;
    case 153:
    {
        if (!nLevel)
            m_nMeshIndex = 873;
        if (nLevel == 1)
            m_nMeshIndex = 874;
        if (nLevel == 2)
            m_nMeshIndex = 875;
        if (nLevel == 3)
            m_nMeshIndex = 876;
        if (nLevel == 4)
            m_nMeshIndex = 877;
        if (nLevel == 5)
            m_nMeshIndex = 892;
        if (nLevel == 6)
            m_nMeshIndex = 907;
        if (nLevel == 7)
            m_nMeshIndex = 908;
        if (nLevel == 8)
            m_nMeshIndex = 909;
        if (nLevel == 9)
            m_nMeshIndex = 37;
        if (nLevel == 10)
            m_nMeshIndex = 767;
        if (nLevel == 11)
            m_nMeshIndex = 2814;
        if (nLevel == 99)
            m_nMeshIndex = 2921;
        m_fRotAngle = 0.0;
        m_dwLifeTime = 100 * (unsigned int)fLength;
    }
    break;
    case 104:
        m_nMeshIndex = 879;
        m_dwLifeTime = 150 * (unsigned int)fLength;
        break;
    case 105:
        if (!nLevel)
            m_nMeshIndex = 885;
        if (nLevel == 1)
            m_nMeshIndex = 919;
        m_dwLifeTime = 100 * (unsigned int)fLength;
        break;
    case 10000:
        m_dwLifeTime = 50 * (unsigned int)fLength;
        break;
    case 10001:
        m_dwLifeTime = 100 * (unsigned int)fLength;
        m_nMeshIndex = 2840;
        nColor = 5;
        break;
    case 10002:
        m_dwLifeTime = 1000;
        m_nMeshIndex = 2840;
        nColor = 5;
        break;
    case 10003:
        m_dwLifeTime = 800;
        m_nMeshIndex = 800;
        nColor = 5;
        break;
    }

    if (!m_dwLifeTime)
        m_dwLifeTime = 1;
    if (m_dwLifeTime > 5000)
        m_dwLifeTime = 5000;
    if (nColor == 8 || nColor == 7 || nColor == 6 || nColor == 5)
        m_nColor = nColor;
    else
        m_nColor = 0;

    if (m_nType == 151 || m_nType == 152 || m_nType == 153 || m_nType == 10000 || m_nType == 10001)
    {
        float BeamSize = 0.079999998f;
        unsigned int BeamColor = 0x00777777;
        if (m_nType == 152)
            BeamSize = 0.1f;
        if (m_nType == 153)
            BeamSize = 0.4f;
        switch (nColor)
        {
        case 8:
            BeamColor = 0x00883333;
            break;
        case 7:
            BeamColor = 0x00884388;
            break;
        case 6:
            BeamColor = 0x338843;
            break;
        case 5:
            BeamColor = 0x222288;
            break;
        }
        if (m_nType == 10000)
        {
            BeamSize = 0.05f;
            BeamColor = 0xFFAAAAFF;
        }
        else if (m_nType == 10001)
        {
            BeamSize = 0.5f;
            BeamColor = 0xFF7777FF;
        }
        m_pBeam = new Beam(*this, vecStart, BeamColor, BeamSize);
    }

    if (m_pBeam)
    {
        m_pBeam->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        m_pBeam->m_nFade = 1;
        m_pBeam->m_dwLifeTime = m_dwLifeTime + 2000;
        g_pCurrentScene->m_pEffectContainer->AddChild(m_pBeam);
    }

    m_nDestID = nDestID;
    m_cAvatar = cAvatar;
}

TMArrow::~TMArrow()
{
    if (m_pBeam)
        m_pBeam->DetachArrow();

    // The arrow owns m_pEffectMesh (never added to a container). ReleaseEffect
    // frees it on impact; scene teardown deletes the arrow without impact.
    SAFE_DELETE(m_pEffectMesh);
}

int TMArrow::Render()
{
    if (m_bVisible != 1 || m_nType == 10000)
        return 1;

    const bool effect = m_nType == 10001;
    const bool spinning = m_nType == 10003;
    int colorOverlay = 153 + 10;
    switch (m_nColor)
    {
    case 6: colorOverlay = 166 + 10; break;
    case 7: colorOverlay = 246 + 10; break;
    case 8: colorOverlay = 260 + 10; break;
    }
    const bool compatibility = g_pDevice->m_bIntel || g_pDevice->m_bG400;
    using MeshStyle = textured_draw11::WorldMeshStyle;
    auto* renderer = g_pDevice->NativeFrame();
    if (!renderer)
        return 1;
    auto* pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, effect, 180000);
    auto style = renderer->InheritEffectStyle(*g_pDevice);
    style.minAlpha = 0;
    if (spinning)
    {
        style.baseColor = MeshStyle::BaseColor::SmoothAdd;
        style.overlay = MeshStyle::Overlay::AddSigned2x;
        style.overlayTexture = 6;
    }
    else if (m_nColor)
    {
        style.baseColor = MeshStyle::BaseColor::Modulate;
        style.overlay = compatibility ? MeshStyle::Overlay::Add : MeshStyle::Overlay::SmoothAdd;
        style.overlayTexture = colorOverlay;
    }

    if (pMesh)
    {
        const bool orbiting = m_nType == 10002 || spinning;
        const float scale = spinning ? 1.5f : 0.55f;
        const float width = orbiting ? scale : pMesh->m_fScaleH;
        const float height = orbiting ? scale : pMesh->m_fScaleV;
        const auto draw = [&](const TMVector3& pos, float yaw, float pitch, float roll)
        {
            const auto world = pMesh->WorldTransform(pos.x, pos.y, pos.z, yaw, pitch, roll, width, height);
            renderer->DrawEffectMesh(*pMesh, world, style, *g_pDevice);
        };
        switch (m_nType)
        {
        case 151:
            draw(m_vecCurrentPos, m_fAngle, m_fRotAngle - WydToRadian(90), 0);
            break;
        case 104:
        case 152:
            draw(m_vecCurrentPos, m_fAngle - WydToRadian(90), WydToRadian(90), 0);
            break;
        case 10001:
            draw(m_vecCurrentPos, m_fAngle - WydToRadian(90), -0.69813174f, 0.78539819f);
            break;
        case 10002:
        case 10003:
        {
            const TMVector2 offsets[] = {m_vecRotatePos1, m_vecRotatePos2, m_vecRotatePos3};
            const float rise = m_vecRotatePos1.x / 3.0f + (spinning ? 0.1f : 0.3f);
            const float yaw[] = {m_vecRotatePos1.x * 2.0f - 1.6f, m_vecRotatePos2.x * 2.0f,
                m_vecRotatePos2.x * 2.0f + 4.2f};
            for (int i = 0; i < 3; ++i)
            {
                const auto& offset = offsets[i];
                const TMVector3 position{m_vecCurrentPos.x + offset.x, m_vecCurrentPos.y + rise,
                    m_vecCurrentPos.z + offset.y};
                draw(position, spinning ? yaw[i] : offset.x * 4.0f,
                    spinning ? offset.x * 2.0f : 0.0f, spinning ? offset.x / 2.0f : 0.0f);
            }
            break;
        }
        default:
            draw(m_vecCurrentPos, m_fAngle, WydToRadian(90), 0);
            break;
        }
    }

    if (m_pEffectMesh)
        m_pEffectMesh->Render();

    return 1;
}

int TMArrow::IsVisible()
{
    if (g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
    {
        m_bVisible = 1;
        return 1;
    }

    auto pCamera = g_pObjectManager->m_pCamera;
    if (pCamera->m_nMethod)
    {
        if ((float)(fabsf(pCamera->m_fCX - m_vecCurrentPos.x) + fabsf(pCamera->m_fCY - m_vecCurrentPos.z)) < 18.0f)
        {
            m_bVisible = TMArrow::IsInView();
            return m_bVisible;
        }
    }
    else if (m_vecCurrentPos.x > pCamera->m_fX1 && pCamera->m_fX2 > m_vecCurrentPos.x && m_vecCurrentPos.z > pCamera->m_fY1 && pCamera->m_fY2 > m_vecCurrentPos.z)
    {
        m_bVisible = TMArrow::IsInView();
        return m_bVisible;
    }

    m_bVisible = 0;
    return 0;
}

int TMArrow::IsInView()
{
    if (g_pObjectManager->m_pCamera->m_fVerticalAngle >= -0.39269909f)
        return 1;

    bool bVisible = false;
    WydVECTOR3 vTemp{};
    WydVECTOR3 vPosTransformed{};
    WydVECTOR3 vecPos[9]{};
    for (int i = 0; i < 9; ++i)
    {
        vecPos[i].x = m_vecCurrentPos.x;
        vecPos[i].y = m_vecCurrentPos.y;
        vecPos[i].z = m_vecCurrentPos.z;
    }

    vecPos[1].x = vecPos[1].x - 1.0f;
    vecPos[2].x = vecPos[2].x + 1.0f;
    vecPos[3].z = vecPos[3].z - 1.0f;
    vecPos[4].z = vecPos[4].z + 1.0f;
    vecPos[5].x = vecPos[5].x - 1.0f;
    vecPos[5].z = vecPos[5].z - 1.0f;
    vecPos[6].x = vecPos[6].x - 1.0f;
    vecPos[6].z = vecPos[6].z + 1.0f;
    vecPos[7].x = vecPos[7].x + 1.0f;
    vecPos[7].z = vecPos[7].z - 1.0f;
    vecPos[8].x = vecPos[8].x + 1.0f;
    vecPos[8].z = vecPos[8].z + 1.0f;

    for (int i = 0; i < 9; ++i)
    {
        WydVec3TransformCoord(&vTemp, &vecPos[i], &g_pDevice->m_matView);
        WydVec3TransformCoord(&vPosTransformed, &vTemp, &g_pDevice->m_matProj);
        if (vPosTransformed.z >= -0.0099999998f && vPosTransformed.z < 1.0f)
        {
            int vPosInX = (int)(((vPosTransformed.x + 1.0f) * (float)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift)) / 2.0f);
            int vPosInY = (int)(((-vPosTransformed.y + 1.0f) * (float)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift)) / 2.0f);
            if (vPosInX > -30 && vPosInX < (int)(g_pDevice->m_dwScreenWidth - g_pDevice->m_nWidthShift + 30) && 
                vPosInY > -30 && vPosInY < (int)(g_pDevice->m_dwScreenHeight - g_pDevice->m_nHeightShift + 30))
            {
                return 1;
            }
        }
    }
    return bVisible;
}

int TMArrow::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();
    auto pMesh = g_pMeshManager->GetCommonMeshData(m_nMeshIndex, m_nType == 10001, 180000u);
    const float fProgress = m_dwStartTime <= dwServerTime
        ? static_cast<float>(dwServerTime - m_dwStartTime) / static_cast<float>(m_dwLifeTime)
        : 0.0f;
    const bool spinning = m_nType == 10002 || m_nType == 10003;
    const bool hasVisual = pMesh || m_nType == 10000;
    if (fProgress > 1.0f || (!spinning && fProgress >= 1.0f))
    {
        if (hasVisual)
        {
            m_vecCurrentPos = m_vecTargetPos;
            ReleaseEffect();
        }
        g_pObjectManager->DeleteObject(this);
        return hasVisual && !spinning;
    }
    if (!hasVisual)
        return 0;

    IsVisible();

    if (m_nType == 10002)
    {
        m_vecRotatePos1.x = sinf(fProgress * 4.0f) * (1.5f - fProgress);
        m_vecRotatePos1.y = cosf(fProgress * 4.0f) * (1.5f - fProgress);
        m_vecRotatePos2.x = sinf((fProgress - 0.5f) * 4.0f) * (1.5f - fProgress);
        m_vecRotatePos2.y = cosf((fProgress - 0.5f) * 4.0f) * (1.5f - fProgress);
        m_vecRotatePos3.x = sinf((fProgress - 1.0f) * 4.0f) * (1.5f - fProgress);
        m_vecRotatePos3.y = cosf((fProgress - 1.0f) * 4.0f) * (1.5f - fProgress);

        return 0;
    }
    if (m_nType == 10003)
    {
        m_vecRotatePos1.x = sinf(fProgress * 4.0f) * (1.9f - fProgress);
        m_vecRotatePos1.y = cosf(fProgress * 4.0f) * (1.9f - fProgress);
        m_vecRotatePos2.x = sinf((fProgress - 0.5f) * 4.0f) * (1.9f - fProgress);
        m_vecRotatePos2.y = cosf((fProgress - 0.5f) * 4.0f) * (1.9f - fProgress);
        m_vecRotatePos3.x = sinf((fProgress - 1.0f) * 4.0f) * (1.9f - fProgress);
        m_vecRotatePos3.y = cosf((fProgress - 1.0f) * 4.0f) * (1.9f - fProgress);
        return 0;
    }

    auto vecDPos = m_vecTargetPos - m_vecStartPos;
    m_fAngle = atan2f(vecDPos.x, vecDPos.z) + WydToRadian(90);
    m_fRotAngle = atan2f(vecDPos.x, vecDPos.y);
    if (m_nType == 153)
        m_fAngle = (((float)(dwServerTime % 300) / 300.0f) * WydToRadian(180)) * 2.0f;
   
    m_vecCurrentPos = (m_vecStartPos * (1.0f - fProgress)) + (m_vecTargetPos * fProgress);
    if (m_nType == 152 && m_nLevel == 2)
        m_vecCurrentPos.y = (sinf((fProgress * WydToRadian(180)) * 4.0f) * 0.1f) + m_vecCurrentPos.y;
    if (m_pEffectMesh)
    {
        m_pEffectMesh->m_fAngle = m_fAngle + WydToRadian(180);
        m_pEffectMesh->m_vecPosition = m_vecCurrentPos;
        m_pEffectMesh->m_nTextureIndex = m_nType == 152 ? (dwServerTime % 320 / 80 + 101) : (dwServerTime % 320 / 80 + 11);
        m_pEffectMesh->FrameMove(dwServerTime);
    }
    
    unsigned int dwColor = 0xFFAAAAEE;
    if (m_nType == 151 && m_nLevel == 1)
        dwColor = 0xFFFFAA00;
    if (m_nType == 151 && m_nLevel == 2)
        dwColor = 0xFF00AA00;

    int nRand = rand() % 5;
    const unsigned int emissions = m_trailEmission.Steps(dwServerTime, m_bVisible && !g_bHideEffect);
    for (unsigned int emission = m_nType != 10000 ? emissions : 0; emission; --emission)
    {
        perf_trace::OnEmission(perf_trace::Emitter::ArrowTrail);
        auto pBill = new TMEffectBillBoard(0,
            1000,
            ((float)nRand * 0.2f) + 0.2f,
            ((float)nRand * 0.2f) + 0.2f,
            ((float)nRand * 0.2f) + 0.2f,
            0.001f,
            1,
            80);

        pBill->m_vecPosition = { m_vecCurrentPos.x, m_vecCurrentPos.y - 0.5f, m_vecCurrentPos.z };
        pBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pBill->m_bStickGround = 1;
        pBill->SetColor(dwColor);
        g_pCurrentScene->m_pEffectContainer->AddChild(pBill);

    }
    for (unsigned int emission = m_nMeshIndex == 919 && fProgress > 0.2 ? emissions : 0; emission; --emission)
    {
        float fRand = (float)(rand() % 5);
        float fBase = 0.3f;

        auto pFire = new TMEffectBillBoard(11,
            1000,
            (float)(0.039999999f * fRand) + fBase,
            (float)(0.039999999f * fRand) + fBase,
            (float)(0.039999999f * fRand) + fBase,
            0.001f,
            1,
            80);
        pFire->SetColor(0xFFAA8855);
        pFire->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pFire->m_nFade = 1;
        pFire->m_nParticleType = 1;
        pFire->m_fParticleV = 1.0f;
        pFire->m_vecPosition = { m_vecCurrentPos.x, m_vecCurrentPos.y, m_vecCurrentPos.z };
        pFire->m_vecStartPos = pFire->m_vecPosition;
        g_pCurrentScene->m_pEffectContainer->AddChild(pFire);

    }
    if (m_pBeam && !m_pBeam->m_cDeleted && fProgress > 0.2f && m_dwStartTime + m_dwLifeTime + 2000 > dwServerTime)
    {
        WydVECTOR3 vecMyToTarget{ m_vecStartPos.x - m_vecTargetPos.x, m_vecStartPos.y - m_vecTargetPos.y, m_vecStartPos.z - m_vecTargetPos.z };
        WydVec3Normalize(&vecMyToTarget, &vecMyToTarget);
        
        auto vecMyVec = ((m_vecStartPos * 2.0f) + m_vecTargetPos) / 3.0f;
        if (m_nType == 10001)
            vecMyVec = m_vecStartPos;

        m_pBeam->SetPosition(m_vecCurrentPos, {(m_vecStartPos * (1.0f - fProgress) + (vecMyVec * fProgress))});
    }

    return 1;
}

void TMArrow::ReleaseEffect()
{
    SAFE_DELETE(m_pEffectMesh);
    
    if (m_pBeam && !m_pBeam->m_cDeleted)
    {
        unsigned int dwShortTime = g_pTimerManager->GetServerTime();
        if (m_dwStartTime + m_dwLifeTime + 2000 > dwShortTime)
        {
            m_pBeam->m_dwLifeTime = dwShortTime - m_pBeam->m_dwCreateTime + 100;
            m_pBeam->SetShort(dwShortTime);
        }
    }

    if (m_nType == 10000 || m_nType == 10002)
        return;

    if (m_nType == 10003)
    {
        auto pLightMap = new TMShade(3, 7, 1.0f);
        pLightMap->SetColor(0x80FFFFFF);
        pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pLightMap->SetPosition({ m_vecCurrentPos.x, m_vecCurrentPos.z });
        pLightMap->m_dwLifeTime = 400;
        g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);
        return;
    }
    if (m_nType == 152 && m_nLevel == 2)
    {
        const static unsigned int dwCol[2]{ 0xFFFFFFFF, 0xFF003377 };
        auto pLightMap = new TMShade(1, 7, 1.0f);
    
        pLightMap->SetColor(dwCol[1]);
        pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pLightMap->SetPosition({ m_vecCurrentPos.x, m_vecCurrentPos.z });
        pLightMap->m_dwLifeTime = 800;
        g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);

        for (int i = 0; i < 2; ++i)
        {
            auto pEffect = new TMEffectBillBoard(
                56,
                700,
                ((float)i * 0.2f) + 0.5f,
                ((float)i * 0.2f) + 0.5f,
                ((float)i * 0.2f) + 0.5f,
                0.001f,
                1,
                80);

            pEffect->SetColor(dwCol[i]);
            pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            pEffect->m_nFade = 1;
            pEffect->m_vecPosition = m_vecCurrentPos;
            g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
        }
    }
    else if (m_nType == 10001)
    {
        auto pEffect2 = new TMEffectBillBoard2(8, 1000, 0.0099999998f, 0.0099999998f, 0.0099999998f, 0.003f, 0);

        pEffect2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pEffect2->m_vecPosition = m_vecTargetPos;
        pEffect2->m_vecPosition.y -= 0.60000002f;
        g_pCurrentScene->m_pEffectContainer->AddChild(pEffect2);

        auto pLightMap = new TMShade(4, 7, 1.0f);
        pLightMap->SetColor(0xFF7777FF);
        pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pLightMap->SetPosition({ m_vecTargetPos.x, m_vecTargetPos.z });
        pLightMap->m_dwLifeTime = 800;
        g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);
    }
    if (m_nType == 105 || m_nType == 10001)
    {
        GetSoundAndPlay(26, 0, 0);
        return;
    }

    GetSoundAndPlay(24, 0, 0);

    float fWeaponLen = 1.0f;
    float fLevel = 0.5f;
    TMVector3 vec{ m_vecCurrentPos.x, m_vecCurrentPos.y, m_vecCurrentPos.z };
    
    WydVECTOR3 vecMyToTarget{ m_vecTargetPos.x - m_vecCurrentPos.x, 0.0f, m_vecTargetPos.z - m_vecCurrentPos.z };
    WydVec3Normalize(&vecMyToTarget, &vecMyToTarget);
    
    unsigned int dwCenterColor = 0x80FFFFFF;
    unsigned int dwOtherColor = 0x0052A9E5;
    unsigned int dwLightColor = 0x00334388;

    switch (m_nColor)
    {
    case 8:
        dwCenterColor = 0x80FFCCCC;
        dwOtherColor = 0x00E57777;
        dwLightColor = 0x00883333;
        break;
    case 7:
        dwCenterColor = 0x80FFCCFF;
        dwOtherColor = 0x00CC88CC;
        dwLightColor = 0x00884388;
        break;
    case 6:
        dwCenterColor = 0x80CCFFCC;
        dwOtherColor = 0x0088E588;
        dwLightColor = 0x00338843;
        break;
    case 5:
        dwCenterColor = 0x80CCCCFF;
        dwOtherColor = 0x005253E5;
        dwLightColor = 0x00222288;
        break;
    }

    if (m_nType == 153)
    {
        auto vecDPos = m_vecTargetPos - m_vecStartPos;
        m_fAngle = atan2f(vecDPos.x, vecDPos.z) + WydToRadian(90);
    }
    if (m_cAvatar == 1)
    {
        dwCenterColor = 0xFFFFFFFF;
        dwOtherColor = 0xFFFFFFFF;
        dwLightColor = 0xFFFFFFFF;
    }

    TMEffectMesh* pMeshEffect = new TMEffectMesh(531, dwCenterColor, m_fAngle, 4);
    pMeshEffect->m_nTextureIndex = 229;
    pMeshEffect->m_dwLifeTime = 200;
    pMeshEffect->m_dwCycleTime = 200;
    pMeshEffect->m_vecPosition = vec;
    pMeshEffect->m_fScaleH = 1.0f;
    pMeshEffect->m_fScaleV = 1.0f;
    pMeshEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    pMeshEffect->m_cShine = 0;
    g_pCurrentScene->m_pEffectContainer->AddChild(pMeshEffect);

    auto pLightMap = new TMShade(7, 118, 1.0f);
    if (m_critical)
        pLightMap->SetColor(0x00883333);
    else
        pLightMap->SetColor(dwLightColor);
    pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    pLightMap->SetPosition({ (vecMyToTarget.x * 0.5f) + vec.x, (vecMyToTarget.z * 0.5f) + vec.z });
    pLightMap->m_dwLifeTime = 200;
    g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);

    if (m_nDestID)
    {
        auto pAttackDest = g_pObjectManager->GetHumanByID(m_nDestID);
        if (pAttackDest)
        {
            pAttackDest->m_bPunchEffect = 1;
            pAttackDest->m_dwPunchEffectTime = g_pTimerManager->GetServerTime();
        }
    }

    TMVector3 vecDir = *reinterpret_cast<TMVector3*>(&vecMyToTarget);
    if (m_critical)
    {
        auto pParticle = new TMEffectParticle({ vec + (vecDir * 0.3f) }, 5, 50, 1.0f, 0x00883333, 0, 231, 1.0f, 1, vecDir, 300);
        g_pCurrentScene->m_pEffectContainer->AddChild(pParticle);

        auto vecTargetPos = vec;
        auto pBill1 = new TMEffectBillBoard(230, 600, 3.0f, 3.0f, 3.0f, 0.0005f, 1, 80);
        pBill1->m_bLookCam = 0;
        pBill1->m_vecPosition = vecTargetPos + (vecDir * 0.5f);
        pBill1->m_vecRotAxis = vecDir;
        pBill1->m_fAxisAngle = (m_fAngle + WydToRadian(90)) + 0.05f;
        pBill1->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pBill1->m_nParticleType = 14;
        pBill1->m_fScaleVelX = 0.001f;
        pBill1->m_fScaleVelY = 0.001f;
        pBill1->m_fScaleVelZ = 0.001f;
        if (m_critical)
        {
            pBill1->m_fScaleVelX = 0.002f;
            pBill1->m_fScaleVelY = 0.002f;
            pBill1->m_fScaleVelZ = 0.002f;
            pBill1->SetColor(0x00883333);
        }
        else
        {
            pBill1->SetColor(dwOtherColor);
        }
        g_pCurrentScene->m_pEffectContainer->AddChild(pBill1);

        auto pBill2 = new TMEffectBillBoard(230, 600, 3.0f, 3.0f, 3.0f, 0.0005f, 1, 80);
        pBill2->m_vecPosition = vecTargetPos + (vecDir * 0.5f);
        pBill2->m_vecRotAxis = vecDir;
        pBill2->m_fAxisAngle = (m_fAngle + WydToRadian(90)) - 0.05f;
        pBill2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        pBill2->m_nParticleType = 15;
        pBill2->m_fScaleVelX = 0.001f;
        pBill2->m_fScaleVelY = 0.001f;
        pBill2->m_fScaleVelZ = 0.001f;
        if (m_critical)
        {
            pBill2->m_fScaleVelX = 0.002f;
            pBill2->m_fScaleVelY = 0.002f;
            pBill2->m_fScaleVelZ = 0.002f;
            pBill2->SetColor(0x00883333);
        }
        else
        {
            pBill2->SetColor(dwOtherColor);
        }
        g_pCurrentScene->m_pEffectContainer->AddChild(pBill2);
    }
}
