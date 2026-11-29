#include "pch.h"
#include "TMHouse.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMMesh.h"
#include "TMEffectBillBoard.h"
#include "TMGround.h"
#include "TMEffectParticle.h"
#include <optional>
#include "../../d3d11/FrameRenderer11.h"

unsigned int TMHouse::m_dwVisibleWaterFall;

TMHouse::TMHouse(char cHouseType)
	: TMObject()
{
	m_cOpenHouse = 0;
	m_cHouseType = cHouseType;
	m_fWindMillAngle = 0.0f;
	m_dwLastParticle = 0;
	m_fGroundHeight = 0.0f;
	m_bCheckKey = 0;
}

TMHouse::~TMHouse()
{
}

int TMHouse::InitObject()
{
    m_sWaterIndex = 280;
    switch (m_dwObjType)
    {
    case 273:
        m_sWaterIndex = 280;
        break;
    case 274:
        m_sWaterIndex = 281;
        break;
    case 195:
        m_sWaterIndex = 196;
        break;
    case 292:
        m_sWaterIndex = 293;
        break;
    case 697:
        m_sWaterIndex = 698;
        break;
    case 699:
        m_sWaterIndex = 700;
        break;
    case 490:
        m_sWaterIndex = 491;
        break;
    case 1520:
        m_sWaterIndex = 1521;
        break;
    case 1526:
        m_sWaterIndex = 1527;
        break;
    case 1535:
        m_sWaterIndex = 1536;
        break;
    case 1695:
        m_sWaterIndex = 1696;
        break;
    case 1665:
        m_sWaterIndex = 1666;
        break;
    case 2005:
        m_sWaterIndex = 2006;
        break;
    case 1993:
        m_sWaterIndex = 1994;
        break;
    }

    return TMObject::InitObject();
}

void TMHouse::InitAngle(float fYaw, float fPitch, float fRoll)
{
    TMObject::InitAngle(fYaw, fPitch, fRoll);

    if (m_cHouseType == 5)
    {
        m_vecPos1.x = cosf(-m_fAngle + 0.8975979f) * 1.8f;
        m_vecPos1.y = sinf(-m_fAngle + 0.8975979f) * 1.8f;
        m_vecPos2.x = -cosf(-m_fAngle - 0.8975979f) * 1.8f;
        m_vecPos2.y = -sinf(-m_fAngle - 0.8975979f) * 1.8f;
    }
}

int TMHouse::Render()
{
    if (g_bHideBackground == 1)
        return 0;

    using textured_draw11::Blend;
    using textured_draw11::Cull;
    using textured_draw11::WorldMeshStyle;
    using Animation = FrameRenderer11::MeshUvAnimation;
    auto* renderer = g_pDevice->NativeFrame();
    if (!renderer)
        return 1;
    auto style = renderer->InheritEffectStyle(*g_pDevice);
    style.blend = Blend::Opaque;
    auto getMesh = [](int index) { return g_pMeshManager->GetCommonMeshData(index, 0, 180000); };
    auto draw = [&](TMMesh& mesh, float x, float y, float z, float yaw, float pitch, float roll,
        char animation = 0, std::optional<int> firstTexture = std::nullopt)
    {
        switch (animation) {
        case 4: style.uvAnimation = Animation::WaterfallOverlay; break;
        case 6: style.uvAnimation = Animation::Vertical; break;
        case 7: style.uvAnimation = Animation::FastU; break;
        case 100: style.uvAnimation = Animation::SlowU; break;
        case 101: style.uvAnimation = Animation::Diagonal; break;
        default: style.uvAnimation = Animation::None; break;
        }
        renderer->DrawEffectMesh(mesh, mesh.WorldTransform(x, y, z, yaw, pitch, roll),
            style, *g_pDevice, std::nullopt, firstTexture);
    };

    auto pCamera = g_pObjectManager->m_pCamera;
    const auto isNearFocus = [&] {
        return fabsf(pCamera->m_pFocusedObject->m_vecPosition.x - m_vecPosition.x) < 6.0f &&
            fabsf(pCamera->m_pFocusedObject->m_vecPosition.y - m_vecPosition.y) < 6.0f;
    };
    if (m_cHouseType == 11)
    {
        if (!pCamera->m_pFocusedObject)
            return 1;

        const bool bAlpha = isNearFocus();
        if (bAlpha)
            style.blend = renderer->InheritEffectStyle(*g_pDevice, true).blend;

        auto pMesh = getMesh(m_dwObjType);
        if (!pMesh)
            return 0;

        draw(*pMesh, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0);

    }
    else
    {
        TMObject::Render();
        style = renderer->InheritEffectStyle(*g_pDevice);
        style.blend = Blend::Opaque;
        style.depthWrite = true;
        style.fog = g_pDevice->m_bFog;
        auto* base = getMesh(m_dwObjType);
        const int texture = base ? base->FirstModelTexture() : -1;
        if ((texture >= 0 && g_pTextureManager->m_stModelTextureList[texture].cAlpha != 'N') ||
            (m_dwObjType >= 156 && m_dwObjType <= 185))
        {
            style.minAlpha = g_pDevice->m_dwBitCount == 32 ? 0xAA : 0xFF;
            if (!m_nAlpha)
                style.blend = Blend::Alpha;
        }
    }

    if (m_bVisible == 1)
    {
        if (m_cHouseType == 0)
        {
            if (!pCamera->m_pFocusedObject)
                return 1;

            if (!m_cOpenHouse)
            {
                const bool bAlpha = isNearFocus();
                if (bAlpha)
                {
                    const bool sourceAlpha = style.minAlpha != 0 ||
                        g_pDevice->m_dwRenderStateList[D3DRS_SRCBLEND] == D3DBLEND_SRCALPHA;
                    style.blend = sourceAlpha ? Blend::SourceAlphaDestinationColor : Blend::DestinationColor;
                }

                auto pMesh = getMesh(m_dwObjType + 1);
                if (!pMesh)
                    return 0;

                draw(*pMesh, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0);

            }
        }
        else if (m_cHouseType == 1)
        {
            auto pMesh = getMesh(m_dwObjType + 1);
            if (!pMesh)
                return 0;

            draw(*pMesh, m_vecPosition.x, m_fHeight + 5.2199998f, m_vecPosition.y,
                m_fAngle - 1.5707964f, m_fWindMillAngle, 1.5707964f);
        }
        else if (m_cHouseType == 2 || m_cHouseType == 3)
        {
            WydMaterial materials{};
            materials.Ambient.r = 0.5f;
            materials.Ambient.g = 0.5f;
            materials.Ambient.b = 0.5f;
            materials.Diffuse.r = 0.5f;
            materials.Diffuse.g = 0.5f;
            materials.Diffuse.b = 0.5f;
            materials.Specular.r = 0.5f;
            materials.Specular.g = 0.5f;
            materials.Specular.b = 0.5f;
            materials.Specular.a = materials.Diffuse.a;
            materials.Emissive.r = 0.0f;
            materials.Emissive.g = 0.0f;
            materials.Emissive.b = 0.0f;
            materials.Emissive.a = 0.0f;
            materials.Ambient.a = 0.0f;
            materials.Diffuse.a = 0.5f;

            renderer->SetWorldMaterial(materials);
            style.cull = Cull::None;
            style.baseColor = WorldMeshStyle::BaseColor::Modulate;

            auto pMesh = getMesh(m_sWaterIndex);
            if (!pMesh)
                return 0;

            if (RenderDevice::m_bDungeon && RenderDevice::m_bDungeon != 3 && RenderDevice::m_bDungeon != 4)
            {
                style.material = &renderer->WorldMaterial();
                style.blend = Blend::Alpha;
                style.minAlpha = 0;
                style.depthWrite = false;

                const bool clearWater = m_dwObjType == 292 || m_dwObjType == 490 || m_dwObjType == 1526 ||
                    m_dwObjType == 1665 || m_dwObjType == 2005;
                draw(*pMesh, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 7, clearWater ? 1 : 8);
            }
            else
            {
                style.material = &renderer->WorldMaterial();
                style.blend = Blend::SourceColorAdditive;
                style.overlayTexture = 2;
                style.overlayIsModel = true;
                style.overlay = WorldMeshStyle::Overlay::Modulate2x;
                draw(*pMesh, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 4, 2);
            }

        }
        else if (m_cHouseType == 4)
        {
            auto pMesh1 = getMesh(m_dwObjType + 1);
            auto pMesh2 = getMesh(m_dwObjType + 2);
            if (!pMesh1)
                return 0;
            if (!pMesh2)
                return 0;

            draw(*pMesh1, m_vecPosition.x, m_fHeight + 0.44999999f, m_vecPosition.y, -m_fWindMillAngle, 0, 0);

            draw(*pMesh1, m_vecPosition.x, m_fHeight + 2.7f, m_vecPosition.y, -m_fWindMillAngle, 0, 0);

            draw(*pMesh2, m_vecPosition.x, m_fHeight + 2.0f, m_vecPosition.y, m_fWindMillAngle, 0, 0);
        }
        else if (m_cHouseType == 5)
        {
            auto pMesh1 = getMesh(m_dwObjType + 1);
            auto pMesh2 = getMesh(m_dwObjType + 2);
            if (!pMesh1)
                return 0;
            if (!pMesh2)
                return 0;

            draw(*pMesh1, m_vecPosition.x + m_vecPos1.x, m_fHeight + 1.2f, m_vecPosition.y + m_vecPos1.y,
                m_fAngle - 1.5707964f, m_fWindMillAngle, 1.5707964f);
            draw(*pMesh1, m_vecPosition.x + m_vecPos2.x, m_fHeight + 1.2f, m_vecPosition.y + m_vecPos2.y,
                m_fAngle - 1.5707964f, -m_fWindMillAngle, 1.5707964f);
            draw(*pMesh2, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0);
        }
        else if (m_cHouseType == 6)
        {
            auto pMesh1 = getMesh(m_dwObjType + 1);
            if (!pMesh1)
                return 0;

            draw(*pMesh1, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 6);
        }
        else if (m_cHouseType == 7)
        {
            auto pMesh1 = getMesh(m_dwObjType + 20);
            if (!pMesh1)
                return 0;

            draw(*pMesh1, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 101);
        }
        else if (m_cHouseType == 8)
        {
            auto pMesh1 = getMesh(m_dwObjType + 32);
            if (!pMesh1)
                return 0;

            draw(*pMesh1, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 100);
        }
        else if (m_cHouseType == 9)
        {
            auto pMesh1 = getMesh(m_dwObjType + 61);
            if (!pMesh1)
                return 0;

            draw(*pMesh1, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 6);
        }
        else if (m_cHouseType == 10)
        {
            auto pMesh1 = getMesh(m_dwObjType);
            if (!pMesh1)
                return 0;
            style.blend = Blend::SourceColorInverseSourceColor;
            style.minAlpha = 0;
            style.depthWrite = false;
            style.cull = Cull::None;
            style.textureAlphaOnly = true;
            style.baseColor = WorldMeshStyle::BaseColor::Modulate;
            style.material = &renderer->WorldMaterial();
            style.useEffectTextures = true;
            draw(*pMesh1, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, 0, 0, 100, 234);
        }
    }
    return 1;
}

int TMHouse::FrameMove(unsigned int dwServerTime)
{
    IsVisible();

    dwServerTime = g_pTimerManager->GetServerTime();

    m_fWindMillAngle = (float)((float)(dwServerTime % 20000) / 10000.0f) * 3.1415927f;

    auto pObj = g_pObjectManager->m_pCamera->GetFocusedObject();
    if (!pObj)
        return 1;

    m_cOpenHouse = pObj->IsInHouse() == 1;
    if (m_cHouseType == 2 && m_bVisible == 1 && dwServerTime - m_dwLastParticle > 200)
    {
        static const float fAngle[6]{-1.3463968f, 0.0f, 1.5707964f, 3.1415927f, 4.712389f, 5.1050882f };

        int nMin = 1;
        int nMax = 6;
        float fLen = 1.8f;
        float fTempAngle = 0.0f;

        if (m_dwObjType == 274)
        {
            nMin = 0;
            nMax = 1;
            fLen = 1.0f;
        }
        else  if (m_dwObjType == 195)
        {
            nMin = 0;
            nMax = 4;
            fLen = 0.8f;
        }
        else  if (m_dwObjType == 697)
        {
            nMin = 0;
            nMax = 1;
            fLen = -1.0f;
        }
        else  if (m_dwObjType == 699)
        {
            nMin = 0;
            nMax = 4;
            fLen = 1.0f;
        }
        if (m_dwObjType == 1520 || m_dwObjType == 1535 || m_dwObjType == 1695)
        {
            nMin = 0;
            nMax = 0;
        }
        else if (m_dwObjType == 1993)
        {
            nMin = 0;
            nMax = 4;
            fLen = 1.5f;
            fTempAngle = 0.78539819f;
        }

        if (!g_bHideEffect)
        {
            for (int i = nMin; i < nMax; ++i)
            {
                int nRand = rand() % 5;
                auto mpBill = new TMEffectBillBoard(151,
                    1500,
                    ((float)nRand * 0.1F) + 0.1F,
                    ((float)nRand * 0.15000001F) + 0.12F,
                    ((float)nRand * 0.1F) + 0.1F,
                    0.0005F,
                    1,
                    80);

                if (mpBill)
                {
                    float fX = -cosf((float)(m_fAngle + fTempAngle) + fAngle[i]) * fLen;
                    float fY = sinf((float)(m_fAngle + fTempAngle) + fAngle[i]) * fLen;

                    mpBill->m_vecPosition = TMVector3(
                        (m_vecPosition.x + fX) - (nRand * 0.05f),
                        m_fHeight + 0.3f,
                        (m_vecPosition.y + fY) - ((float)nRand * 0.05f));

                    mpBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
                    mpBill->m_bStickGround = 1;
                    mpBill->SetColor(0xFFFFFFFF);
                    g_pCurrentScene->m_pEffectContainer->AddChild(mpBill);
                }
            }
        }
        m_dwLastParticle = dwServerTime;
    }
    else if (m_cHouseType == 3 && m_bVisible == 1)
    {
        if (m_dwObjType == 1665)
            return 1;
        if ((m_dwObjType == 1526 || m_dwObjType == 2005) && dwServerTime - m_dwLastParticle < WaterfallRefreshMs)
            return 1;
        if (dwServerTime - m_dwLastParticle < 100)
            return 1;

        int nRand = rand() % 5;
        float fUnit = 0.1f;
        float fLen = 3.2f;
        float fBaseSize = 0.4f;
        int nCount = 2;
        float fDetail = 0.0;
        float fOffset = -1.9f;
        if (m_dwObjType == 1526 || m_dwObjType == 2005)
        {
            fLen = 4.0f;
            nCount = 4;
            fBaseSize = 0.8f;
            fUnit = 0.2f;
            fDetail = 1.0f;

            if (m_dwObjType == 2005)
            {
                fLen = 2.5f;
                fDetail = 6.4f;
            }

            auto pScene = g_pCurrentScene;
            if (g_pCurrentScene->m_pGround && pScene->m_pGround->m_vecOffsetIndex.x == 9 && pScene->m_pGround->m_vecOffsetIndex.y == 28)
                fOffset = 0.0;

            auto pCamera = g_pObjectManager->m_pCamera;

            TMVector2 vecEff;
            vecEff.x = (float)(-cosf(((fDetail * 0.3f) + m_fAngle) + 1.5707964f) * fLen) + m_vecPosition.x;
            vecEff.y = (float)(sinf(((fDetail * 0.3f) + m_fAngle) + 1.5707964f) * fLen) + m_vecPosition.y;
            
            float fDis = pCamera->m_pFocusedObject->m_vecPosition.DistanceFrom(vecEff);

            if (fDis < 7.0)
            {
                TMHouse::m_dwVisibleWaterFall = dwServerTime;

                auto pSoundManager = g_pSoundManager;
                if (pSoundManager)
                {
                    auto pSoundData = pSoundManager->GetSoundData(WaterfallSound);
                    if (pSoundData && !pSoundData->IsSoundPlaying())
                        pSoundData->Play(0, DSBPLAY_LOOPING);
                }               
            }
        }
        if (!g_bHideEffect)
        {
            for (int k = 0; k < nCount; ++k)
            {
                auto pChild = new TMEffectBillBoard(151,
                    1500,
                    (((float)nRand * 0.15f) + fBaseSize) + ((float)k * 0.3f),
                    (((float)nRand * 0.15f) + fBaseSize) + ((float)k * 0.3f),
                    (((float)nRand * 0.15f) + fBaseSize) + ((float)k * 0.3f),
                    0.0005f,
                    1,
                    80);

                if (pChild)
                {
                    float fX = -cosf((((fDetail * 0.3f) + m_fAngle) - ((float)k * fUnit)) + 1.5707964f) * fLen;
                    float fY = sinf((((float)(fDetail * 0.3f) + m_fAngle) - ((float)k * fUnit)) + 1.5707964f) * fLen;

                    TMVector3 vecPos{};
                    if (m_dwObjType == 1526)
                        vecPos = TMVector3((m_vecPosition.x + fX) - ((float)nRand * 0.15f), m_fHeight + fOffset, (m_vecPosition.y + fY) - ((float)nRand * 0.15f));
                    else
                        vecPos = TMVector3((m_vecPosition.x + fX) - ((float)nRand * 0.05f), m_fHeight + 0.3f, (m_vecPosition.y + fY) - ((float)nRand * 0.05f));

                    pChild->m_vecPosition = vecPos;
                    pChild->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
                    pChild->m_nFade = 3;
                    pChild->m_bStickGround = 1;
                    pChild->SetColor(0xFFFFFFFF);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pChild);
                }
            }
        }
        m_dwLastParticle = dwServerTime;
    }
    else if (m_cHouseType == 4 && dwServerTime - m_dwLastParticle > 200)
    {
        int nTexIndex = 0;
        EEFFECT_ALPHATYPE eAlpha = EEFFECT_ALPHATYPE::EF_BRIGHT;
        unsigned int dwCol = 0xFF00AAFF;

        if (RenderDevice::m_bDungeon == 2)
        {
            nTexIndex = 151;
            eAlpha = EEFFECT_ALPHATYPE::EF_DEFAULT;
            dwCol = -1;
        }
        if (!g_bHideEffect)
        {
            const int emitterCount = m_bVisible ? 5 : 0;
            for (int j = 0; j < emitterCount; ++j)
            {
                int nRand = rand() % 10 - 5;

                auto mpBill = new TMEffectBillBoard(nTexIndex,
                    100 * nRand + 1500,
                    ((float)nRand * 0.1f) + 0.3f,
                    ((float)nRand * 0.6f) + 1.5f,
                    ((float)nRand * 0.1f) + 0.3f,
                    0.000099999997f,
                    1,
                    80);

                if (mpBill)
                {
                    mpBill->m_vecPosition = TMVector3(((float)nRand * 0.05f) + m_vecPosition.x, m_fHeight + 1.0f, ((float)nRand * 0.05f) + m_vecPosition.y);
                    mpBill->m_vecStartPos = mpBill->m_vecPosition;

                    mpBill->m_efAlphaType = eAlpha;
                    mpBill->m_bStickGround = 0;
                    mpBill->m_nParticleType = 1;
                    mpBill->m_fParticleV = 1.5f;
                    mpBill->SetColor(dwCol);
                    g_pCurrentScene->m_pEffectContainer->AddChild(mpBill);
                }

                auto pParticle = new TMEffectParticle(TMVector3(m_vecPosition.x, m_fHeight + 1.0f, m_vecPosition.y),
                    0,
                    3,
                    0.05f,
                    0xFF005588,
                    0,
                    56,
                    1.0f,
                    1,
                    TMVector3(0.0f, 0.0f, 0.0f),
                    1000);

                if (pParticle)
                    g_pCurrentScene->m_pEffectContainer->AddChild(pParticle);
            }

            auto pCamera = g_pObjectManager->m_pCamera;
            float fLen = pCamera->m_vecCamPos.DistanceFrom(m_vecPosition);

            if (fLen < 3.0f)
            {
                auto pSoundManager = g_pSoundManager;
                if (pSoundManager)
                {
                    auto pSoundData = pSoundManager->GetSoundData(39);
                    if (pSoundData && !pSoundData->IsSoundPlaying())
                        pSoundData->Play(0, 0);
                }
            }
        }
        m_dwLastParticle = dwServerTime;
    }

	return 1;
}

int TMHouse::IsVisible()
{
    auto pMesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 180000);
    if (!pMesh)
    {
        m_bVisible = 0;
        return 0;
    }

    auto pCamera = g_pObjectManager->m_pCamera;
    WydVECTOR3 VecCam{ pCamera->m_cameraPos.x, pCamera->m_cameraPos.z, pCamera->m_cameraPos.y };
    WydVECTOR3 Vec = WydVECTOR3(m_vecPosition.x, m_vecPosition.y, m_fHeight) - VecCam;

    if (pMesh->m_fRadius >= WydVec3Length(&Vec))
    {
        m_bVisible = 1;
        return 1;
    }

    auto pV2 = WydVECTOR3(pCamera->m_vecCamDir.x, pCamera->m_vecCamDir.z, pCamera->m_vecCamDir.y);
    if (WydVec3Dot(&Vec, &pV2) <= 0.0f)
    {
        m_bVisible = 0;
        return 0;
    }

    m_bVisible = IsInView();
	return m_bVisible;
}
