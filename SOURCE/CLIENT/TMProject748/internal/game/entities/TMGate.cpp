#include "pch.h"
#include "TMEffectBillBoard2.h"
#include "TMGate.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "TMFieldScene.h"
#include "TMMesh.h"
#include "TMCamera.h"
#include "EntitySafetyPolicy.h"
#include "../../render/effects/core/EffectTiming.h"
#include "../../render/d3d11/FrameRenderer11.h"

TMGate::TMGate()
	: TMItem(),
	m_fOpenAngle(0.0f), m_eState(EGATE_STATE::EGATE_CLOSED), m_dwLastSetTime(0),
	m_fWidth(1.2f), m_sAuth(0), m_sType(0),
	m_StdMinus(0.0f), m_StdPlus(2.0f), m_RotMinus(0.0f), m_RotPlus(2.0f)
{
	m_stItem = {};
}

TMGate::~TMGate()
{
    RetireGateGlow();
}

void TMGate::RetireGateGlow()
{
    if (!m_pGateGlow)
        return;

    m_pGateGlow->m_pOwner = nullptr;
    if (g_pObjectManager)
        g_pObjectManager->DeleteObject(m_pGateGlow);
    else
        SAFE_DELETE(m_pGateGlow);
    m_pGateGlow = nullptr;
}

void TMGate::InitGate(STRUCT_ITEM stItem)
{
    m_eState = EGATE_STATE::EGATE_CLOSED;
    m_dwLastSetTime = 0;
    m_fOpenAngle = 0.0f;
    m_fWidth = 1.2f;
    m_StdMinus = 0.0f;
    m_StdPlus = 2.0f;
    m_RotMinus = 0.0f;
    m_RotPlus = 2.0f;
    // Check the new item, not the previous m_stItem; 6500 is past the catalog.
    if (human_equipment::IsCatalogIndex(stItem.sIndex))
    {
        RetireGateGlow();
        m_sItemIndex = stItem.sIndex;
        m_nLeftIndex = g_pItemList[m_sItemIndex].nIndexMesh;
        m_nRightIndex = g_pItemList[m_sItemIndex].nIndexMesh;
        m_stItem = stItem;
        switch (m_nRightIndex)
        {
        case 121:
            m_fWidth = 1.2f;
            m_StdMinus = 1.0f;
            m_StdPlus = 3.0f;
            m_RotMinus = 1.0f;
            m_RotPlus = 3.0f;
            break;
        case 136:
            m_nLeftIndex = 137;
            m_fWidth = 1.1f;
            m_StdMinus = 1.3f;
            m_StdPlus = 2.4f;
            m_RotMinus = 1.3f;
            m_RotPlus = 2.4f;
            break;
        case 141:
            m_StdMinus = 1.0f;
            m_StdPlus = 1.0f;
            m_RotMinus = 1.0f;
            m_RotPlus = 1.0f;
            break;
        case 989:
        case 990:
        case 991:
        case 992:
        {
            m_StdMinus = 1.0f;
            m_StdPlus = 1.0f;
            m_RotMinus = 1.0f;
            m_RotPlus = 1.0f;
            auto* effectContainer = g_pCurrentScene ? g_pCurrentScene->m_pEffectContainer : nullptr;
            if (!effectContainer)
                break;

            m_pGateGlow = new TMEffectBillBoard2(2, 0, 1.8f, 1.8f, 1.8f, 0.0f, 0);
            if (m_pGateGlow)
            {
                m_pGateGlow->m_pOwner = this;
                m_pGateGlow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                m_pGateGlow->m_nFade = 2;
                m_pGateGlow->m_fLocalHeight = 0.3f;
                if (m_nRightIndex == 989)
                    m_pGateGlow->SetColor(0xFF004488);
                if (m_nRightIndex == 990)
                    m_pGateGlow->SetColor(0xFF666600);
                if (m_nRightIndex == 991)
                    m_pGateGlow->SetColor(0xFF008800);
                if (m_nRightIndex == 992)
                    m_pGateGlow->SetColor(0xFF880000);
                effectContainer->AddChild(m_pGateGlow);
            }
        }
        break;
        case 148:
            m_StdMinus = 0.0;
            m_StdPlus = 0.0;
            m_RotMinus = 0.0;
            m_RotPlus = 0.0;
            break;
        case 480:
            m_nLeftIndex = 480;
            m_fWidth = 1.14f;
            m_StdMinus = 1.3f;
            m_StdPlus = 2.4f;
            m_RotMinus = 1.3f;
            m_RotPlus = 2.4f;
            break;
        case 1749:
            m_fWidth = 1.65f;
            break;
        case 2784:
            m_fWidth = 1.0f;
            m_StdMinus = 10.0f;
            m_StdPlus = 10.0f;
            m_RotMinus = 10.0f;
            m_RotPlus = 10.0f;
            break;
        default:
            m_StdMinus = 1.0f;
            m_StdPlus = 3.0f;
            m_RotMinus = 1.0f;
            m_RotPlus = 3.0f;
            break;
        }

        m_sType = m_nLeftIndex == 148 || m_nLeftIndex == 150;
        if (m_nLeftIndex == 141)
            m_sType = 2;
        if (m_nRightIndex >= 989 && m_nRightIndex <= 992)
            m_sType = 1;
        if (m_nRightIndex == 2784)
            m_sType = 1;
    }
}

int TMGate::Render()
{
    if (m_stItem.sIndex == 359)
        return 1;
    if (IsVisible() == 1)
    {
        // Gate meshes are opaque. Their glow is a separate scene node.
        auto* renderer = g_pDevice->NativeFrame();
        if (!renderer)
            return 1;
        renderer->SetWorldMaterial(m_Materials);
        auto style = renderer->InheritEffectStyle(*g_pDevice);
        style.blend = textured_draw11::Blend::Opaque;
        auto getMesh = [](int index) { return g_pMeshManager->GetCommonMeshData(index, 0, 180000); };
        if (m_stItem.sIndex >= 3145 && m_stItem.sIndex <= 3149)
            return TMItem::Render();

        const auto draw = [&](int index, const WydMATRIX& world) {
            auto* mesh = getMesh(index);
            if (!mesh)
                return false;
            renderer->DrawEffectMesh(*mesh, world, style, *g_pDevice);
            return true;
        };

        auto pMesh = getMesh(m_nLeftIndex);
        if (!pMesh)
            return 0;
        const int texture = pMesh->FirstModelTexture();
        if (texture >= 0 && g_pTextureManager->m_stModelTextureList[texture].cAlpha == 'N')
        {
            style.overlayTexture = 6;
            style.overlayUsesBaseUv = true;
        }
        style.baseColor = textured_draw11::WorldMeshStyle::BaseColor::Modulate;

        if (!m_sType)
        {
            float fDetail = 0.0f;
            if (m_nRightIndex == 136)
                fDetail = 0.2f;
            else if (m_nRightIndex == 1749)
                fDetail = 0.75f;
            if (m_sItemIndex == 773)
                fDetail = 0.61f;
            if (m_sItemIndex == 800)
                fDetail = 0.61f;

            WydMATRIX mat;
            WydMATRIX matPosition;
            WydMATRIX mat2;
            WydMATRIX matPosition2;
            WydMatrixIdentity(&mat);
            WydMatrixIdentity(&mat2);
            WydMatrixTranslation(&matPosition, m_vecPosition.x, m_fHeight, m_vecPosition.y);
            WydMatrixRotationYawPitchRoll(&mat, m_fAngle, 0, 0);
            WydMatrixMultiply(&mat, &mat, &matPosition);
            WydMatrixTranslation(&matPosition2, m_fWidth + fDetail, 0, 0);
            WydMatrixRotationYawPitchRoll(&mat2, -m_fOpenAngle + WydToRadian(180), -WydToRadian(90), 0);
            WydMatrixMultiply(&mat2, &mat2, &matPosition2);
            WydMatrixMultiply(&mat, &mat2, &mat);
            if (!draw(m_nLeftIndex, mat))
                return 0;

            WydMatrixIdentity(&mat);
            WydMatrixIdentity(&mat2);
            WydMatrixTranslation(&matPosition, m_vecPosition.x, m_fHeight, m_vecPosition.y);
            WydMatrixRotationYawPitchRoll(&mat, m_fAngle, 0, 0);
            WydMatrixMultiply(&mat, &mat, &matPosition);
            WydMatrixTranslation(&matPosition2, (float)(-2.0f * m_fWidth) + fDetail, 0, 0);
            WydMatrixRotationYawPitchRoll(&mat2, m_fOpenAngle, -WydToRadian(90), 0);
            WydMatrixMultiply(&mat2, &mat2, &matPosition2);
            WydMatrixMultiply(&mat, &mat2, &mat);
            if (!draw(m_nRightIndex, mat))
                return 0;
        }
        else if (m_sType == 1)
        {
            float fDetail = 1.2f;
            float fDetail2 = 0.0f;
            float fHeight = m_fHeight - m_fOpenAngle;
            if (m_nRightIndex >= 989 && m_nRightIndex <= 992)
            {
                fDetail = 0.0f;
                fDetail2 = -1.2f;
                fHeight = (float)(m_fHeight - m_fOpenAngle) - 0.89999998f;
                if (m_pGateGlow)
                    m_pGateGlow->m_fLocalHeight = -m_fOpenAngle + 0.2f;
            }
            else if (m_nRightIndex == 2784)
                return 1;

            WydMATRIX pOut;
            WydMATRIX matPosition;
            WydMATRIX mat2;
            WydMATRIX matPosition2;
            WydMatrixIdentity(&pOut);
            WydMatrixIdentity(&mat2);
            WydMatrixTranslation(&matPosition, m_vecPosition.x + fDetail2, fHeight, m_vecPosition.y + fDetail);
            WydMatrixRotationYawPitchRoll(&pOut, m_fAngle, 0, 0);
            WydMatrixMultiply(&pOut, &pOut, &matPosition);
            WydMatrixTranslation(&matPosition2, m_fWidth, 0, 0);
            WydMatrixRotationYawPitchRoll(&mat2, WydToRadian(180), -WydToRadian(90), 0);
            WydMatrixMultiply(&mat2, &mat2, &matPosition2);
            WydMatrixMultiply(&pOut, &mat2, &pOut);
            if (!draw(m_nLeftIndex, pOut))
                return 0;
        }
        else if (m_sType == 2)
        {
            WydMATRIX pOut;
            WydMATRIX matPosition;
            WydMATRIX mat2;
            WydMATRIX matPosition2;
            WydMatrixIdentity(&pOut);
            WydMatrixIdentity(&mat2);
            WydMatrixTranslation(&matPosition, m_vecPosition.x + 0.3f, m_fHeight + m_fOpenAngle, m_vecPosition.y + 1.2f);
            WydMatrixRotationYawPitchRoll(&pOut, m_fAngle, 0, 0);
            WydMatrixMultiply(&pOut, &pOut, &matPosition);
            WydMatrixTranslation(&matPosition2, m_fWidth, 0, 0);
            WydMatrixRotationYawPitchRoll(&mat2, WydToRadian(180), -WydToRadian(90), 0);
            WydMatrixMultiply(&mat2, &mat2, &matPosition2);
            WydMatrixMultiply(&pOut, &mat2, &pOut);
            if (!draw(m_nLeftIndex, pOut))
                return 0;
        }

    }
    auto pFocused = g_pCurrentScene->m_pMyHuman;
    if (pFocused && 
        ((float)(pFocused->m_vecTargetPos.x - 33) > m_vecPosition.x || m_vecPosition.x > (float)(pFocused->m_vecTargetPos.x + 33) || 
         (float)(pFocused->m_vecTargetPos.y - 33) > m_vecPosition.y || m_vecPosition.y > (float)(pFocused->m_vecTargetPos.y + 33))
         && (TMGate*)g_pCurrentScene->m_pMouseOverItem == this)
    {
        g_pCurrentScene->m_pMouseOverItem = nullptr;
    }

    return 1;
}

int TMGate::FrameMove(unsigned int dwServerTime)
{
    if (m_stItem.sIndex >= 3145 && m_stItem.sIndex <= 3149)
        return TMItem::FrameMove(dwServerTime);

    if (m_dwID == 10054 && m_fHeight < -500.0f)
    {
        m_fHeight = 0.0f;
        m_sAuth = 0;
    }
    // The server owns gate state and removes the item when the player's actual
    // position leaves its view. A distant movement target must not close an
    // otherwise visible gate or stamp closed collision before that removal.
    if (!m_sAuth && m_stItem.sIndex > 0)
    {
        int nMaskIndex = BASE_GetItemAbility(&m_stItem, 34);
        BASE_UpdateItem2(nMaskIndex, (int)m_vecPosition.x, (int)m_vecPosition.y,
            (char*)g_pCurrentScene->m_HeightMapData, (int)(m_fAngle / WydToRadian(90)), 126);
    }
    constexpr unsigned int transitionMs = 1000;
    if (m_eState == EGATE_STATE::EGATE_CLOSED || m_eState == EGATE_STATE::EGATE_LOCKED)
        m_fOpenAngle = 0.0f;
    else if (m_eState == EGATE_STATE::EGATE_CLOSING || m_eState == EGATE_STATE::EGATE_LOCKING)
    {
        const unsigned int elapsed = (std::min)(effect_timing::ClampedAge(dwServerTime, m_dwLastSetTime), transitionMs);
        m_fOpenAngle = WydToRadian(90) * (1.0f - static_cast<float>(elapsed) / transitionMs);
        if (elapsed == transitionMs)
            m_eState = m_eState == EGATE_STATE::EGATE_CLOSING ? EGATE_STATE::EGATE_CLOSED : EGATE_STATE::EGATE_LOCKED;
    }
    else if (m_eState == EGATE_STATE::EGATE_OPEN)
        m_fOpenAngle = WydToRadian(90);
    else if (m_eState == EGATE_STATE::EGATE_OPENING)
    {
        const unsigned int elapsed = (std::min)(effect_timing::ClampedAge(dwServerTime, m_dwLastSetTime), transitionMs);
        m_fOpenAngle = WydToRadian(90) * (static_cast<float>(elapsed) / transitionMs);
        if (elapsed == transitionMs)
            m_eState = EGATE_STATE::EGATE_OPEN;
    }
    if (m_bVisible == 1)
    {
        LabelPosition();
        
        auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
        auto color = pScene->GroundGetColor(m_vecPosition);

        m_Materials = {};
        if (IsMouseOver() == 1)
        {
            m_Materials.Emissive.r = 1.0f;
            m_Materials.Emissive.g = 1.0f;
            m_Materials.Emissive.b = 1.0f;
        }
        else
        {
            color.r = 0.7f;
            color.g = 0.7f;
            color.b = 0.7f;
            m_Materials.Emissive.r = 0.3f;
            m_Materials.Emissive.g = 0.3f;
            m_Materials.Emissive.b = 0.3f;
        }

        m_Materials.Diffuse = color;
        m_Materials.Specular = m_Materials.Diffuse; 
        m_Materials.Power = 0.0f;
    }

    return 1;
}

void TMGate::SetState(EGATE_STATE eState)
{
    if ((m_eState != EGATE_STATE::EGATE_OPEN || eState != EGATE_STATE::EGATE_OPENING) &&
        (m_eState != EGATE_STATE::EGATE_CLOSED || eState != EGATE_STATE::EGATE_CLOSING) &&
        (m_eState != EGATE_STATE::EGATE_LOCKED || eState != EGATE_STATE::EGATE_LOCKING))
    {
        if ((eState == EGATE_STATE::EGATE_CLOSING || eState == EGATE_STATE::EGATE_OPENING) && m_nRightIndex == 141 && g_pSoundManager)
            GetSoundAndPlay(57, 0, 0);

        m_dwLastSetTime = g_pTimerManager->GetServerTime();
        m_eState = eState;
    }
}

int TMGate::IsMouseOver()
{
    if (m_stItem.sIndex >= 3145 && m_stItem.sIndex <= 3149)
        return TMItem::IsMouseOver();
    if (m_nRightIndex >= 989 && m_nRightIndex <= 992)
    {
        m_bMouseOver = 0;
        return 0;
    }
    else if (m_nRightIndex == 1749)
    {
        m_bMouseOver = 0;
        return 0;
    }
    else if (m_StdPlus < 0.01f && m_StdPlus > -0.01f)
    {
        m_bMouseOver = 0;
        return 0;
    }
    else if (m_eState != EGATE_STATE::EGATE_LOCKED && m_nRightIndex != 2784)
    {
        m_bMouseOver = 0;
        return 0;
    }

    WydVECTOR3 vPickRayDir;
    WydVECTOR3 vPickRayOrig;
    if (!g_pCurrentScene || !g_pDevice || !g_pDevice->GetPickRayVector(vPickRayOrig, vPickRayDir))
    {
        ClearMouseOver();
        return 0;
    }
    auto pOldOverItem = g_pCurrentScene->m_pMouseOverItem;
    auto pFocusedObject = g_pCurrentScene->m_pMyHuman;
    const float HeightPlus = 2.0f;
    const float PosXPlus = m_nRightIndex == 2784 ? 1.3f : 0.0f;

    bool bMouseOver = false;
    int tAngle = (int)(m_fAngle / WydToRadian(90));
    if (!tAngle || tAngle == 2)
    {
        WydVECTOR3 v0{ m_vecPosition.x - m_StdMinus, m_fHeight + HeightPlus, m_vecPosition.y };
        WydVECTOR3 v1{ m_vecPosition.x + m_StdPlus, m_fHeight + HeightPlus, m_vecPosition.y };
        WydVECTOR3 v2{ m_vecPosition.x - m_StdMinus, m_fHeight, m_vecPosition.y };
        WydVECTOR3 v3{ m_vecPosition.x + m_StdPlus, m_fHeight, m_vecPosition.y };
        if (WydIntersectTri(&v0, &v2, &v1, &vPickRayOrig, &vPickRayDir, 0, 0, 0) == 1)
        {
            if (!pFocusedObject || m_nRightIndex == 2784)
                g_pCurrentScene->m_pMouseOverItem = this;

            bMouseOver = 1;
        }
        if (!bMouseOver && WydIntersectTri(&v2, &v3, &v1, &vPickRayOrig, &vPickRayDir, 0, 0, 0) == 1)
        {
            if (!pFocusedObject || m_nRightIndex == 2784)
                g_pCurrentScene->m_pMouseOverItem = this;

            bMouseOver = 1;
        }
    }
    else
    {
        WydVECTOR3 v0{ m_vecPosition.x + PosXPlus, m_fHeight + HeightPlus, m_vecPosition.y - m_RotMinus };
        WydVECTOR3 v1{ m_vecPosition.x + PosXPlus, m_fHeight + HeightPlus, m_vecPosition.y + m_RotPlus };
        WydVECTOR3 v2{ m_vecPosition.x + PosXPlus, m_fHeight, m_vecPosition.y - m_RotMinus };
        WydVECTOR3 v3{ m_vecPosition.x + PosXPlus, m_fHeight, m_vecPosition.y + m_RotPlus };
        if (WydIntersectTri(&v0, &v2, &v1, &vPickRayOrig, &vPickRayDir, 0, 0, 0) == 1)
        {
            if (!pFocusedObject || m_nRightIndex == 2784)
                g_pCurrentScene->m_pMouseOverItem = this;
            bMouseOver = 1;
        }
        if (!bMouseOver && WydIntersectTri(&v2, &v3, &v1, &vPickRayOrig, &vPickRayDir, 0, 0, 0) == 1)
        {
            if (!pFocusedObject || m_nRightIndex == 2784)
                g_pCurrentScene->m_pMouseOverItem = this;
            bMouseOver = 1;
        }
    }
    if (pFocusedObject && bMouseOver == 1)
    {
        if (!pOldOverItem || fabsf(pOldOverItem->m_vecPosition.y - pFocusedObject->m_vecPosition.y) >= fabsf(m_vecPosition.y - pFocusedObject->m_vecPosition.y))
        {
            if (fabsf(m_vecPosition.x - pFocusedObject->m_vecPosition.x) <= 2.0f && fabsf(m_vecPosition.y - pFocusedObject->m_vecPosition.y) <= 2.0)
            {
                g_pCurrentScene->m_pMouseOverItem = this;
            }
        }
    }

    m_bMouseOver = bMouseOver;
    return bMouseOver;
}
