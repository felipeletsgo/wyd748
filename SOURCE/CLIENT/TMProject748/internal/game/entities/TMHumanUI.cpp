#include "pch.h"
#include "TMHuman.h"
#include "TMGlobal.h"
#include "SControl.h"
#include "TMScene.h"
#include "TMEffectMeshRotate.h"
#include "TMEffectSkinMesh.h"
#include "SControlContainer.h"
#include "ObjectManager.h"
#include "TMCamera.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMObjectContainer.h"
#include "../../application/BoundedText.h"
#include "../../application/TabLabel.h"
#include "HumanVisualPolicy.h"

void TMHuman::SetTabLabel(const char* text, unsigned char color)
{
    // InitObject can pass the owned buffer back to this setter.
    if (text != m_szNickName)
        tab_label::CopyText(m_szNickName, text);
    m_tabColor = color < 9 ? color : 0;
    if (m_pNickNameLabel)
    {
        m_pNickNameLabel->SetText(m_szNickName, 1);
        m_pNickNameLabel->SetTextColor(tab_label::Color(m_tabColor));
    }
}

bool TMHuman::IsHiddenFromObserver() const
{
    const auto* observer = g_pCurrentScene->m_pMyHuman;
    return m_cHide || (m_cShadow == 1 && observer != this && (!observer || !observer->m_JewelGlasses));
}

void TMHuman::ClearMouseOver()
{
    m_bMouseOver = 0;
    if (g_pCurrentScene && g_pCurrentScene->m_pMouseOverHuman == this)
        g_pCurrentScene->m_pMouseOverHuman = nullptr;
}

bool TMHuman::IsPicked(const PickRay& ray) const
{
    const auto& pick = TMHuman::m_vecPickSize[m_cMount > 0 ? m_nMountSkinMeshType : m_nSkinMeshType];
    const float x = m_vecPosition.x, z = m_vecPosition.y;
    const float bottom = m_fHeight, top = pick.y * m_fScale + m_fHeight;
    const auto hitsFloor = [&](float radius)
    {
        return ray.HitsQuad({ x - radius, bottom, z - radius }, { x - radius, bottom, z + radius },
            { x + radius, bottom, z - radius }, { x + radius, bottom, z + radius });
    };

    // The two large structures use a flat area on the ground.
    const int structure = m_stLookInfo.LeftMesh;
    const bool large = (structure == 2888 || structure == 2889) && g_pMeshManager->GetCommonMeshData(structure, 0, 3_min);
    const float structureRadius = structure == 2888 ? 3.0f : 4.0f;
    if (large && hitsFloor(structureRadius))
        return true;
    if (IAmkhepra())
    {
        const float half = (large ? structureRadius : pick.x * m_fScale + 0.5f) - 0.2f;
        if (ray.HitsQuad({ x - half, top, z }, { x + half, top, z }, { x - half, bottom, z }, { x + half, bottom, z }))
            return true;
    }

    // Bit 0 selects the side on X, bit 1 the lower face and bit 2 the side on Z.
    const float radius = pick.x * m_fScale;
    WydVECTOR3 corner[8];
    for (int i = 0; i < 8; ++i)
        corner[i] = { i & 1 ? x + radius : x - radius, i & 2 ? bottom : top, i & 4 ? z + radius : z - radius };
    // One diagonal plane, then the four walls.
    static constexpr unsigned char kTriangles[][3]{ { 0, 3, 4 }, { 3, 7, 4 }, { 4, 0, 2 }, { 2, 6, 4 }, { 0, 1, 3 },
        { 3, 2, 0 }, { 1, 5, 7 }, { 7, 3, 1 }, { 5, 4, 6 }, { 6, 7, 5 } };
    for (const auto& triangle : kTriangles)
        if (ray.Hits(corner[triangle[0]], corner[triangle[1]], corner[triangle[2]]))
            return true;
    return IAmkhepra() && hitsFloor(radius);
}

int TMHuman::IsMouseOver()
{
    if (m_dwDelayDel)
        return 0;

    if (!g_pCurrentScene)
    {
        ClearMouseOver();
        return 0;
    }

    if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELECT_SERVER)
    {
        m_bMouseOver = 0;
        return 0;
    }
    if (IsHiddenFromObserver())
    {
        ClearMouseOver();
        return 0;
    }

    if (g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD || g_pObjectManager->m_cShortSkill[g_pObjectManager->m_cSelectShortSkill] != 31)
    {
        if (m_eMotion == ECHAR_MOTION::ECMOTION_DEAD || m_eMotion == ECHAR_MOTION::ECMOTION_DIE || m_cDie == 1)
        {
            if (g_pCurrentScene->m_pMouseOverHuman == this)
                g_pCurrentScene->m_pMouseOverHuman = nullptr;

            m_bMouseOver = 0;
            return 0;
        }
    }
    else
    {
        if (m_eMotion != ECHAR_MOTION::ECMOTION_DEAD && m_eMotion != ECHAR_MOTION::ECMOTION_DIE && m_cDie != 1)
        {
            if (g_pCurrentScene->m_pMouseOverHuman == this)
                g_pCurrentScene->m_pMouseOverHuman = nullptr;

            m_bMouseOver = 0;
            return 0;
        }
    }

    PickRay ray;
    if (!g_pDevice || !g_pDevice->GetPickRayVector(ray.origin, ray.direction))
    {
        ClearMouseOver();
        return 0;
    }

    TMVector3 vecCam = g_pObjectManager->m_pCamera->m_cameraPos;

    TMHuman* pOldOverHuman = g_pCurrentScene->m_pMouseOverHuman;
    TMHuman* pFocusedObject = g_pCurrentScene->m_pMyHuman;

    const bool wasMouseOver = m_bMouseOver != 0;
    const bool bMouseOver = m_pNameLabel && m_pNameLabel->IsOver() || IsPicked(ray);
    if (bMouseOver && !pFocusedObject)
    {
        g_pCurrentScene->m_pMouseOverHuman = this;
        m_bMouseOver = 1;
    }
    if (g_pObjectManager->m_pCamera && pFocusedObject != this)
    {
        if (bMouseOver == 1)
        {
            TMVector2 vec2{ vecCam.x, vecCam.z };
            if (!pOldOverHuman || vec2.DistanceFrom(pOldOverHuman->m_vecPosition) > vec2.DistanceFrom(m_vecPosition))
            {
                if (g_pCurrentScene->m_pMouseOverHuman)
                    g_pCurrentScene->m_pMouseOverHuman->m_bMouseOver = 0;

                g_pCurrentScene->m_pMouseOverHuman = this;
                m_bMouseOver = 1;
            }
        }
        else if (g_pCurrentScene->m_pMouseOverHuman == this)
        {
            ClearMouseOver();
        }
    }
    if (bMouseOver == 1)
    {
        float fDis = TMVector2(vecCam.x, vecCam.z).DistanceFrom(m_vecPosition);

        if (fDis < 1.5f)
        {
            m_bMouseOver = 0;
            g_pCurrentScene->m_pMouseOverHuman = pOldOverHuman == this ? nullptr : pOldOverHuman;
            return 0;
        }
        else if (pOldOverHuman)
        {
            if (pFocusedObject != this)
            {
                if (m_dwID < 1000)
                {
                    if (pOldOverHuman->m_dwID >= 1000 && pOldOverHuman->m_cSummons == 1)
                    {
                        if (g_pCurrentScene->m_pMouseOverHuman)
                            g_pCurrentScene->m_pMouseOverHuman->m_bMouseOver = 0;

                        m_bMouseOver = 1;
                        g_pCurrentScene->m_pMouseOverHuman = this;
                    }
                }
            }
        }
    }
    if (!wasMouseOver && bMouseOver && g_pCurrentScene->m_pMouseOverHuman == this &&
        g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD && g_pSoundManager)
    {
        auto* pSoundData = g_pSoundManager->GetSoundData(52);
        if (pSoundData && !pSoundData->IsSoundPlaying())
            pSoundData->Play();
    }

    m_bMouseOver = bMouseOver;
    return bMouseOver;
}

int TMHuman::OnCharEvent(char iCharCode, int lParam)
{
    if (m_dwDelayDel)
        return 0;

    return TreeNode::OnCharEvent(iCharCode, lParam);
}

void TMHuman::UpdateLabelPosition(bool commonMesh)
{
    // Both animated humans/NPCs and common meshes use this visibility gate.
    if (!g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD ||
        IsHiddenFromObserver() ||
        static_cast<TMFieldScene*>(g_pCurrentScene)->IsHelpExtensionVisible())
    {
        HideLabel();
        return;
    }

    // Layout uses the controls created together by the scene-bound actor.
    if (!m_pNameLabel || !m_pProgressBar || !m_pProgressBar1 || !m_pMountHPBar ||
        !m_pTitleProgressBar || !m_pTitleNameLabel || !m_pKillLabel || !m_pNickNameLabel ||
        !m_pChatMsg || !m_pAutoTradeDesc || !m_pAutoTradePanel)
    {
        HideLabel();
        return;
    }

    LabelPosition(commonMesh);
}

// `commonMesh` selects the layout of actors that use a common mesh instead of a skeleton.
void TMHuman::LabelPosition(bool commonMesh)
{
    if (m_dwDelayDel)
        return;

    auto& scene = *static_cast<TMFieldScene*>(g_pCurrentScene);
    const bool target = scene.m_pMyHuman && m_dwID == scene.m_pMyHuman->m_nAttackDestID && !m_cDie;
    const bool hovered = scene.m_pMouseOverHuman == this;
    m_pTitleNameLabel->SetVisible(0);
    m_pTitleProgressBar->SetVisible(target);

    // Carbunkle shop actors use these head indices, but an active 7.48
    // TradeDesc keeps their AutoTrade sign visible independently of hover.
    if (!hovered && !m_TradeDesc[0] && (m_sHeadIndex == 216 || m_sHeadIndex == 226 || m_sHeadIndex == 298))
    {
        HideNameplate(true);
        return;
    }

    if (g_nUpdateGuildName > 0 && m_dwID < 1000 && (int)m_usGuild > 0)
        UpdateGuildName();
    if (g_bEvent == 1)
        return;

    // FUN_00504a80 evaluates TradeDesc before the generic non-hover cull;
    // an open 7.48 shop therefore keeps its title and panel in this path.
    // Every player ID is below 1000, so only a plain monster is culled here.
    const bool culled = !hovered && !m_TradeDesc[0] && !IsMerchant() && m_bParty != 1 && (int)m_usGuild <= 0 &&
        m_dwID >= 1000 && (m_sHeadIndex != 271 || !(m_stScore.Merchant & 0xF)) && !target;
    int x = 0, y = 0;
    if (culled)
    {
        HideNameplate(true);
        ShowTitle(IAmkhepra() && m_cDie != 1);
    }
    else if (!ProjectLabel(x, y))
    {
        HideLabel();
        ShowTitle(IAmkhepra() && m_cDie != 1);
    }
    else
    {
        ShowLabel(scene, commonMesh, x, y);
    }
    FinishLabelVisibility(scene, target);
}

void TMHuman::ShowTitle(bool visible)
{
    m_pTitleProgressBar->SetVisible(visible);
    m_pTitleNameLabel->SetVisible(visible);
}

// Screen anchor of the label. False when the actor is outside the view.
bool TMHuman::ProjectLabel(int& x, int& y) const
{
    const WydVECTOR3 head{ m_vecPosition.x,
        ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) + m_fHeight) + 0.2f, m_vecPosition.y };
    WydVECTOR3 view, screen;
    WydVec3TransformCoord(&view, &head, &g_pDevice->m_matView);
    WydVec3TransformCoord(&screen, &view, &g_pDevice->m_matProj);
    if (screen.z < 0.0f || screen.z >= 1.0f)
        return false;

    const float sight = g_pObjectManager->m_pCamera->m_fSightLength;
    const float height = (float)(g_pDevice->m_dwScreenHeight - 1);
    x = (int)(((screen.x + 1.0f) * (float)(g_pDevice->m_dwScreenWidth)) / 2.0f);
    y = m_cMount ? (int)((-screen.y + 0.76f) * height / 2.0f) + (int)(sight * 3.5f)
        : (int)((-screen.y + 1.16f) * height / 2.0f) - 3 * (int)sight;
    return x > 0 && x < (int)g_pDevice->m_dwScreenWidth && y > 0 && y < (int)g_pDevice->m_dwScreenHeight;
}

void TMHuman::ShowLabel(TMFieldScene& scene, bool commonMesh, int vPosInX, int vPosInY)
{
    const auto* pFocused = scene.m_pMyHuman;
    const bool khepra = IAmkhepra() == 1;
    const float scaleX = RenderDevice::m_fUIScaleX, scaleY = RenderDevice::m_fUIScaleY;
    const int sectorX = (int)m_vecPosition.x >> 7, sectorY = (int)m_vecPosition.y >> 7;

    if (m_dwID < 1000 && !m_ucChaosLevel)
    {
        float fProgress = (float)(g_pTimerManager->GetServerTime() % 2000);
        fProgress = sinf((float)(fProgress * WydToRadian(180)) / 2000.0f);
        m_pNameLabel->SetTextColor(((unsigned int)(float)(fProgress * 255.0f) << 16) | 0xFF000000);
    }

    // The level tint compares with the local human, which can be
    // absent while the field scene tears down.
    if (pFocused && m_sHeadIndex > 40)
    {
        const long long level = static_cast<long long>(pFocused->m_stScore.Level) + (pFocused->Is2stClass() == 2 ? 400 : 0);
        const bool weak = level - 40 >= static_cast<long long>(m_stScore.Level) && m_stScore.Level < 350;
        m_pTitleProgressBar->m_GCProgress.dwColor = weak ? 0xFF737373 : 0xFFFF0000;
    }

    m_pNameLabel->SetVisible(m_cDie != 1);
    if (m_pTitleProgressBar->m_bVisible == 1)
        m_pTitleNameLabel->SetVisible(1);
    m_pNickNameLabel->SetVisible(1);
    if (m_dwID < 1000 && (m_nCurrentKill > 0 || (int)m_nTotalKill > 0))
        m_pKillLabel->SetVisible(!(sectorX > 16 && sectorX < 20 && sectorY > 29 && pFocused != this) &&
            !(sectorX == 17 && sectorY == 28));
    m_pAutoTradeDesc->SetVisible(m_TradeDesc[0] != 0);
    m_pAutoTradePanel->SetVisible(m_TradeDesc[0] != 0);
    if (pFocused != this)
    {
        m_pProgressBar->SetVisible(!khepra);
        m_pProgressBar1->SetVisible(commonMesh && !khepra);
        m_pMountHPBar->SetVisible(0);
    }

    // The offsets follow the font size of each interface scale.
    vPosInY = (int)((float)vPosInY + (scaleY * 13.0f));
    vPosInY += m_cMount ? (int)((scaleY * 2.0f) * 4.0f) : -(int)((scaleY * 2.0f) * 16.0f);
    if (1.0 == scaleY)
        vPosInY += m_cMount ? -(int)(scaleY * 8.0f) : (int)(scaleY * 10.0f);
    else if (scaleY >= 1.7)
        vPosInY += m_cMount ? (int)(scaleY * 15.0f) : -(int)(scaleY * 6.0f);

    const float centerX = (float)vPosInX;
    if (khepra)
        ShowTitle(true);
    else
        PlaceBars(commonMesh, centerX, (float)vPosInY);

    const float chatGap = commonMesh ? 38.0f : (m_cMount ? 44.0f : 25.0f) * scaleY;
    m_pChatMsg->SetRealPos(vPosInX - m_pChatMsg->m_nWidth * 0.5f, vPosInY - chatGap - m_pChatMsg->m_nHeight);

    // Native FUN_00504a80 (UI mode 2) anchors the title 13 pixels below
    // NewUI_AutoTrade_BG (140/150 centering widths respectively).
    m_pAutoTradeDesc->SetRealPos(centerX - ((140.0f * scaleX) / 2.0f), (float)vPosInY);
    m_pAutoTradePanel->SetRealPos(centerX - ((150.0f * scaleX) / 2.0f), (float)vPosInY - (float)(13.0f * scaleY));

    const float nameY = (float)vPosInY - (m_cMount && !m_pAutoTradeDesc->IsVisible() ? 20.0f : 0.0f);
    const auto textLeft = [&](SText& text) { return centerX - (((float)(6 * ((int)strlen(text.GetText()) + 2)) * scaleX) / 2.0f); };
    m_pNameLabel->SetRealPos(textLeft(*m_pNameLabel), nameY);
    if (m_stGuildMark.pGuildMark)
        m_stGuildMark.pGuildMark->SetRealPos(textLeft(*m_pNameLabel) - 10.0f, nameY + 2.0f);
    m_pNickNameLabel->SetRealPos(textLeft(*m_pNickNameLabel), nameY - (float)(28.0f * scaleX));

    if (sectorX > 1 && sectorX < 11 && sectorY < 5)
    {
        m_pProgressBar->SetVisible(1);
        m_pProgressBar1->SetVisible(1);
        m_pMountHPBar->SetVisible(0);
        ShowTitle(false);
    }
    else if (m_nClass == 1 || m_nClass == 2 || m_nClass == 4 || m_nClass == 8 || m_nClass == 26 ||
        m_nClass == 33 && !m_stLookInfo.FaceMesh || m_sHeadIndex == 271 && m_stScore.Merchant & 0xF)
    {
        const bool showBars = _locationCheck(m_vecPosition, 14, 28) && m_sHeadIndex == 51;
        m_pProgressBar->SetVisible(showBars);
        m_pProgressBar1->SetVisible(showBars);
        m_pMountHPBar->SetVisible(0);
        if (!showBars)
        {
            ShowTitle(false);
            if (!commonMesh)
                m_pKillLabel->SetVisible(1);
        }
    }
    if (pFocused)
        ShowBars(scene, *pFocused, commonMesh);
}

void TMHuman::PlaceBars(bool commonMesh, float centerX, float y)
{
    if (commonMesh)
    {
        const float barX = centerX - 34.0f;
        const float hpY = y - (m_cMount ? 5.0f : 25.0f);
        constexpr float mpHeight = 8.0f;
        m_pProgressBar->SetRealPos(barX, hpY);
        m_pProgressBar1->SetRealPos(barX, hpY - mpHeight);
        m_pMountHPBar->SetRealPos(barX, y - 30.0f);
        m_pProgressBar->SetSize(72.0f, 7.0f);
        m_pProgressBar1->SetSize(75.0f, mpHeight);
        m_pMountHPBar->SetSize(72.0f, 7.0f);
    }
    else
    {
        const float barX = centerX - BASE_ScreenResize(35.0f);
        m_pProgressBar->SetRealPos(barX, m_cMount ? (y - BASE_ScreenResize(13.5f)) - 12.5f : y - BASE_ScreenResize(12.0f));
        m_pProgressBar1->SetRealPos(barX, m_cMount ? (y - BASE_ScreenResize(15.5f)) - 15.6f : y - BASE_ScreenResize(17.0f));
        m_pMountHPBar->SetRealPos(barX, (y - BASE_ScreenResize(18.0f)) - 18.0f);
        m_pProgressBar->SetSize(BASE_ScreenResize(72.0f), BASE_ScreenResize(1.5f) + 6.0f);
        m_pProgressBar1->SetSize(BASE_ScreenResize(72.0f), BASE_ScreenResize(1.5f) + 7.0f);
        m_pMountHPBar->SetSize(BASE_ScreenResize(72.0f), BASE_ScreenResize(1.5f) + 6.0f);
    }

    for (auto* bar : { m_pMountHPBar, m_pProgressBar, m_pProgressBar1 })
    {
        bar->Update();
        bar->m_GCProgress.nHeight = bar->m_nHeight - (bar == m_pProgressBar1 ? 5.0f : 4.0f);
    }
}

void TMHuman::ShowBars(const TMFieldScene& scene, const TMHuman& owner, bool commonMesh)
{
    const bool own = &owner == this;
    const bool sameCape = owner.m_cMantua > 0 && m_cMantua > 0 && owner.m_cMantua == m_cMantua;
    const bool relevant = !commonMesh || m_bParty == 1 || IsInPKZone() == 1 ||
        owner.m_cMantua > 0 && m_cMantua > 0 || own && m_cMount == 1;
    if (relevant && !IsMerchant() && m_sHeadIndex != 57 && !m_pAutoTradeDesc->IsVisible())
    {
        if (commonMesh || m_sHeadIndex <= 43)
            m_pProgressBar1->SetVisible(1);
        m_pProgressBar->SetVisible(1);
        if (!own && scene.m_pMouseOverHuman == this)
        {
            if (IAmkhepra())
            {
                m_pProgressBar->SetVisible(0);
                if (commonMesh)
                    m_pProgressBar1->SetVisible(0);
            }
            ShowTitle(true);
        }
    }
    m_pMountHPBar->SetVisible(0);
    if (own && m_cMount == 1 && (m_sMountIndex < 27 || m_sMountIndex > 30))
        m_pMountHPBar->SetVisible(1);

    auto& health = m_pProgressBar->m_GCProgress.dwColor;
    auto& title = m_pTitleProgressBar->m_GCProgress.dwColor;
    health = 0xFFFF0000;
    m_pProgressBar1->m_GCProgress.dwColor = commonMesh ? Blue : SlateBlue;
    if (sameCape && (g_bCastleWar || m_dwID >= 1000 && !TMFieldScene::m_bPK))
        health = 0xFF1E821E;
    if (!own && m_citizen == owner.m_citizen && m_sHeadIndex < 40)
        health = title = 0xFF00FF00;
    if (IsInCastleZone2() && !g_bCastleWar)
        health = title = 0xFFFF0000;
    if (own || m_bParty == 1 || m_usGuild && (m_usGuild == owner.m_usGuild || g_pObjectManager->m_usAllyGuild == m_usGuild))
    {
        health = 0xFF1E821E;
        title = 0xFF006400;
    }
}

void TMHuman::FinishLabelVisibility(TMFieldScene& scene, bool targetMob)
{
    if (IsInTown() == 1 && m_nClass == 16)
        m_pProgressBar->SetVisible(0);

    if (m_pAutoTradeDesc->IsVisible() == 1)
    {
        m_pProgressBar->SetVisible(0);
        m_pProgressBar1->SetVisible(0);
        m_pKillLabel->SetVisible(0);
    }
    if (m_bIgnoreHeight == 1)
        m_pMountHPBar->SetVisible(0);

    // The global name-label toggle must not hide an active 7.48 shop sign;
    // native AutoTrade visibility is governed by TradeDesc, not mouse hover.
    if (!scene.m_bShowNameLabel && scene.m_pMouseOverHuman != this && !targetMob)
        HideNameplate(!m_TradeDesc[0]);
    scene.RefreshGuildMarkLabel(m_stGuildMark,
        m_pNameLabel->IsVisible() && !m_TradeDesc[0] && !m_pAutoTradeDesc->IsVisible());
}

void TMHuman::HideLabel()
{
    HideNameplate(true);
    for (SControl* label : { static_cast<SControl*>(m_pChatMsg), static_cast<SControl*>(m_pTitleProgressBar),
        static_cast<SControl*>(m_pTitleNameLabel) })
        if (label)
            label->SetVisible(0);
}

// Hides everything except the chat balloon and the target title.
void TMHuman::HideNameplate(bool hideShopSign)
{
    SControl* const labels[] = {
        m_pProgressBar, m_pProgressBar1, m_pMountHPBar, m_pNameLabel, m_stGuildMark.pGuildMark,
        m_pNickNameLabel, m_pKillLabel, hideShopSign ? m_pAutoTradeDesc : nullptr,
        hideShopSign ? m_pAutoTradePanel : nullptr
    };
    for (auto* label : labels)
        if (label)
            label->SetVisible(0);
}

void TMHuman::SetChatMessage(const char* szString)
{
    if (m_dwDelayDel || !szString || !m_pChatMsg || !g_pTimerManager)
        return;

    char temp[256]{};
    // Native FUN_00504748 puts the name of the label before the message.
    const char* name = m_pNameLabel ? m_pNameLabel->GetText() : nullptr;
    if (!name || !name[0])
        name = m_szName;
    _snprintf_s(temp, _TRUNCATE, "%s: %s", name, szString);
    m_dwStartChatMsgTime = g_pTimerManager->GetServerTime();
    m_pChatMsg->SetText(temp, 0);

    const auto& font = m_pChatMsg->m_Font;
    const auto lineWidths = font.m_szStringSize;
    const int width = *std::max_element(lineWidths, lineWidths + _countof(font.m_szStringSize));
    const int height = font.m_nLineNumber * RenderDevice::m_nFontSize;
    m_pChatMsg->SetSize(width + 20.0f * RenderDevice::m_fUIScaleX,
        (std::max)(40.0f * RenderDevice::m_fUIScaleY,
            height + 16.0f * RenderDevice::m_fUIScaleY));
}

void TMHuman::SetInMiniMap(unsigned int dwCol)
{
    if (!m_pInMiniMap)
    {
        if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
        {
            auto pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);

            if (g_pCurrentScene->m_pMyHuman != this)
            {
                // Control 289 can be absent; create the marker only when the
                // minimap panel exists to own it.
                if (pFScene->m_pMiniMapPanel)
                {
                    m_pInMiniMap = new SPanel(-2, 0.0f, 0.0f, 4.0f, 4.0f, dwCol, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
                    m_pInMiniMap->m_bSelectEnable = 0;
                    pFScene->m_pMiniMapPanel->AddChild(m_pInMiniMap);
                }
            }
        }
    }
    else
        m_pInMiniMap->m_GCPanel.dwColor = dwCol;
}

void TMHuman::UpdateGuildName()
{
    if (!m_dwDelayDel)
    {
        m_stGuildMark.bHideGuildmark = !m_usGuild;
        if (!m_usGuild)
        {
            if (m_stGuildMark.pGuildMark)
                m_stGuildMark.pGuildMark->SetVisible(0);
        }
        else
        {
            m_stGuildMark.nSubGuild = BASE_GetSubGuild(m_sGuildLevel);
            m_stGuildMark.nGuild = m_usGuild & 0xFFF;
            m_stGuildMark.nGuildChannel = (m_usGuild >> 12) & 0xF;
            m_stGuildMark.sGuildIndex = m_sGuildLevel;

            if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD &&
                (!m_pAutoTradeDesc || !m_pAutoTradeDesc->IsVisible()))
            {
                auto* pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
                pFScene->Guildmark_Create(&m_stGuildMark);
            }
        }
    }
}
