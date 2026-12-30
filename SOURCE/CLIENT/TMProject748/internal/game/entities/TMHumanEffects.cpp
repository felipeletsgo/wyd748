#include "pch.h"
#include "../../application/AttackVisualTiming.h"
#include "../../wire/CorruptedCrystalAppearance.h"
#include "TMHuman.h"
#include "MapRegion.h"
#include "TMGlobal.h"
#include "TMItem.h"
#include "TMScene.h"
#include "TMSkillMagicShield.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectCharge.h"
#include "TMEffectMesh.h"
#include "TMEffectMeshRotate.h"
#include "TMEffectSkinMesh.h"
#include "TMShade.h"
#include "TMEffectSWSwing.h"
#include "ObjectManager.h"
#include "TMCamera.h"
#include "TMGround.h"
#include "TMFieldScene.h"
#include "BerielAuraPolicy.h"
#include "TMEffectParticle.h"
#include "TMUtil.h"
#include "TMObjectContainer.h"
#include "TMLight.h"
#include "TMSkillTownPortal.h"
#include "TMEffectLevelUp.h"
#include "ItemEffect.h"
#include "TMSkillJudgement.h"
#include "TMSkillSlowSlash.h"
#include "TMSkillHaste.h"
#include "TMSkillSpeedUp.h"
#include "TMSkillDoubleSwing.h"
#include "TMSkillFreezeBlade.h"
#include "TMSkillBash.h"
#include "TMSkillMagicArrow.h"
#include "TMSkillCure.h"
#include "TMSkillHeal.h"
#include "TMSkillFire.h"
#include "TMSkillIceSpear.h"
#include "TMSkillPoison.h"
#include "TMSkillSpChange.h"
#include "TMArrow.h"
#include "TMSkillThunderBolt.h"
#include "TMEffectDust.h"
#include "HumanVisualPolicy.h"
#include "EntitySafetyPolicy.h"
#include "../../render/effects/core/EffectTiming.h"

namespace
{
void SetEffectSkinScale(TMEffectSkinMesh& effect, float scale)
{
    if (effect.m_pSkinMesh)
        effect.m_pSkinMesh->m_vScale = {scale, scale, scale};
}

// Every persistent effect of an actor. The chat Effects toggles hide the second group.
template <typename Action>
void ForEachStateEffect(TMHuman& human, Action action)
{
    action(human.m_pRescue);
    action(human.m_pCancelation);
    action(human.m_pShadow);
    action(human.m_pHuntersVision);
    action(human.m_pOverExp);
    action(human.m_pBraveOverExp);
    action(human.m_pbomb);
    action(human.m_pLifeDrain);
    for (int i = 0; i < 7; ++i)
    {
        action(human.m_pEyeFire[i]);
        action(human.m_pEyeFire2[i]);
        action(human.m_pRotateBone[i]);
    }
    for (int i = 0; i < 5; ++i)
        action(human.m_pImmunity[i]);
}

template <typename Action>
void ForEachBuffEffect(TMHuman& human, Action action)
{
    action(human.m_pMagicShield);
    action(human.m_pEleStream);
    action(human.m_pEleStream2);
    action(human.m_pAurora);
    action(human.m_pSkillAmp);
    action(human.m_pCriticalArmor);
    for (int i = 0; i < 2; ++i)
    {
        action(human.m_pLightenStorm[i]);
        action(human.m_pSoul[i]);
        if (human.m_pSoul[i])
            action(human.m_pSoul[i]->m_pBillBoard);
    }
}

constexpr auto kHide = [](auto* effect)
{
    if (effect)
        effect->m_bShow = 0;
};
constexpr auto kShow = [](auto* effect) { effect_visibility::Show(effect); };

void ClearSwings(TMHuman& human, bool hideWeapon)
{
    if (!human.m_pSkinMesh)
        return;
    for (auto* swing : human.m_pSkinMesh->m_pSwingEffect)
    {
        if (!swing)
            continue;
        swing->m_nHandEffect = 0;
        swing->m_cArmorClass = 0;
        swing->m_bEnchant = 0;
        swing->m_cGoldPiece = 0;
        if (hideWeapon)
        {
            swing->m_cFireEffect = 0;
            swing->m_cAssert = 0;
            swing->m_cMagicWeapon = 0;
        }
    }
}

// Adds one bright sprite to the scene. The caller sets only the fields that differ.
TMEffectBillBoard* AddGlow(int texture, unsigned int life, const TMVector3& size, float growth,
    unsigned int color, const TMVector3& position, int frames = 1, int cycle = 80)
{
    auto* glow = new TMEffectBillBoard(texture, life, size.x, size.y, size.z, growth, frames, cycle);
    glow->SetColor(color);
    glow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    glow->m_vecPosition = position;
    g_pCurrentScene->m_pEffectContainer->AddChild(glow);
    return glow;
}

// Moves a sprite from its current position along the vertical axis.
void Drift(TMEffectBillBoard& glow, float vertical, int particle = 1)
{
    glow.m_vecStartPos = glow.m_vecPosition;
    glow.m_nParticleType = particle;
    glow.m_fParticleV = vertical;
}

// Random offset on the ground plane: `span` cells that start at -`back`.
TMVector3 Scatter(const TMVector3& center, float step, int spanX = 10, int backX = 5, int spanZ = 10, int backZ = 5)
{
    return { (float)(rand() % spanX - backX) * step + center.x, center.y,
        (float)(rand() % spanZ - backZ) * step + center.z };
}

void AddDust(const TMVector3& center, unsigned int color, unsigned int life, float size = 0.1f)
{
    AddGlow(0, life, { size, size, size }, 0.001f, color, Scatter(center, 0.05f));
}

// Keeps an attached sprite on its bone.
void Follow(TMEffectBillBoard* effect, const TMVector3& bone, float lift = 0.0f)
{
    if (!effect)
        return;
    effect->m_vecPosition = bone;
    effect->m_vecPosition.y += lift;
    effect->FrameMove(0);
}

bool ExpandsBody(const TMHuman& human) { return human.m_nClass == 4 || human.m_nClass == 8; }

void SetGhostLight(TMEffectSkinMesh& ghost, float light)
{
    ghost.m_StartColor.r = light;
    ghost.m_StartColor.g = light;
    ghost.m_StartColor.b = light;
}

// Copies the body of an actor. A mounted actor uses the mount and keeps the rider on it.
void CopyBody(TMEffectSkinMesh& ghost, const TMHuman& source, bool mounted)
{
    if (!mounted)
    {
        memcpy(&ghost.m_stLookInfo, &source.m_stLookInfo, sizeof(ghost.m_stLookInfo));
        return;
    }
    ghost.m_nSkinMeshType = source.m_nMountSkinMeshType;
    memcpy(&ghost.m_stLookInfo, &source.m_stMountLook, sizeof(ghost.m_stLookInfo));
    ghost.m_nSkinMeshType2 = source.m_nSkinMeshType;
    memcpy(&ghost.m_stLookInfo2, &source.m_stLookInfo, sizeof(ghost.m_stLookInfo2));
}

// After-image of a cast target. Its mount state, not the caster's, shapes the image.
void AddTargetGhost(const TMHuman& target, unsigned int life, int motion)
{
    const bool targetMounted = target.m_cMount > 0 && target.m_pMount;
    auto* ghost = new TMEffectSkinMesh(target.m_nSkinMeshType, {}, {}, 0, nullptr);
    CopyBody(*ghost, target, targetMounted);
    SetGhostLight(*ghost, 0.5f);
    ghost->InitObject(ExpandsBody(target));
    ghost->m_nFade = 1;
    ghost->m_dwLifeTime = life;
    ghost->InitPosition(target.m_vecPosition.x, target.m_fHeight + 0.1f, target.m_vecPosition.y);
    if (ghost->m_pSkinMesh)
        ghost->m_pSkinMesh->SetAnimation(g_MobAniTable[ghost->m_nSkinMeshType].dwAniTable[0]);
    if (targetMounted && ghost->m_pSkinMesh2)
        ghost->m_pSkinMesh2->SetAnimation(g_MobAniTable[ghost->m_nSkinMeshType2].dwAniTable[24]);
    ghost->m_fStartAngle = target.m_fAngle;
    ghost->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    ghost->m_nMotionType = motion;
    g_pCurrentScene->m_pEffectContainer->AddChild(ghost);
}

// Speed trail: the mount alone when mounted, otherwise the running body.
void AddTrail(const TMHuman& human, unsigned int start, unsigned int life)
{
    const auto* mount = human.m_cMount > 0 ? human.m_pMount : nullptr;
    auto* ghost = new TMEffectSkinMesh(mount ? human.m_nMountSkinMeshType : human.m_nSkinMeshType, {}, {}, 0, nullptr);
    memcpy(&ghost->m_stLookInfo, mount ? static_cast<const void*>(&human.m_stMountLook) : &human.m_stLookInfo,
        sizeof(ghost->m_stLookInfo));
    ghost->m_fScale = mount ? mount->m_vScale.x : human.m_fScale;
    ghost->InitPosition(mount ? mount->m_vPosition.x : human.m_vecPosition.x, human.m_fHeight + 0.1f,
        mount ? mount->m_vPosition.z : human.m_vecPosition.y);
    ghost->m_nFade = 1;
    SetGhostLight(*ghost, 0.3f);
    ghost->InitObject(!mount && ExpandsBody(human));
    ghost->m_dwStartTime = start;
    ghost->m_dwLifeTime = life;
    ghost->m_fStartAngle = human.m_fAngle;
    ghost->m_fAngle = ghost->m_fStartAngle;
    ghost->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    if (auto* skin = ghost->m_pSkinMesh)
    {
        skin->SetAnimation(mount ? static_cast<int>(g_MobAniTable[human.m_nMountSkinMeshType].dwAniTable[3]) :
            afterimage_clip::Body(g_MobAniTable, MeshManager::m_sAnimationArray,
                human.m_nSkinMeshType, human.m_nWeaponTypeIndex, (int)human.m_eMotion));
        if (const auto* source = mount ? mount : human.m_pSkinMesh)
            skin->m_dwFPS = source->m_dwFPS;
    }
    g_pCurrentScene->m_pEffectContainer->AddChild(ghost);
}

// Enlarged copy of the body for the eighth skills.
TMEffectSkinMesh* AddAvatarGhost(const TMHuman& human, float light, unsigned int life, float scale, float turn,
    ECHAR_MOTION motion, unsigned int interval)
{
    auto* ghost = new TMEffectSkinMesh(human.m_nSkinMeshType, {}, {}, 0, nullptr);
    CopyBody(*ghost, human, false);
    SetGhostLight(*ghost, light);
    ghost->InitObject(ExpandsBody(human));
    ghost->m_nFade = 1;
    ghost->m_dwLifeTime = life;
    ghost->InitPosition(human.m_vecPosition.x, human.m_fHeight + (human.m_cMount > 0 && human.m_pMount ? 0.5f : 0.0f),
        human.m_vecPosition.y);
    SetEffectSkinScale(*ghost, scale);
    ghost->m_fAngle = human.m_fAngle + turn;
    if (auto* skin = ghost->m_pSkinMesh)
    {
        skin->m_dwFPS = interval;
        skin->SetAnimation(g_MobAniTable[human.m_nSkinMeshType].dwAniTable[static_cast<int>(motion)]);
    }
    ghost->m_fStartAngle = 1.0f;
    ghost->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
    g_pCurrentScene->m_pEffectContainer->AddChild(ghost);
    return ghost;
}

// Creature that flies near an actor or toward a target: pets, the protector and summons.
TMEffectSkinMesh* AddCreature(const TMHuman& source, int skinMesh, const TMVector3& from, const TMVector3& to, int level,
    TMObject* target, short mesh, short skin, float scale, bool bright, int motion)
{
    auto* creature = new TMEffectSkinMesh(skinMesh, from, to, level, target);
    creature->m_stLookInfo.Mesh0 = creature->m_stLookInfo.Mesh1 = mesh;
    creature->m_stLookInfo.Skin0 = creature->m_stLookInfo.Skin1 = skin;
    creature->InitObject(0);
    SetEffectSkinScale(*creature, scale);
    creature->m_efAlphaType = bright ? EEFFECT_ALPHATYPE::EF_BRIGHT : EEFFECT_ALPHATYPE::EF_DEFAULT;
    creature->m_nFade = 1;
    creature->m_fStartAngle = source.m_fAngle;
    creature->m_nMotionType = motion;
    g_pCurrentScene->m_pEffectContainer->AddChild(creature);
    return creature;
}

// Icon over the head while its state is active.
void UpdateHeadIcon(TMEffectBillBoard*& icon, bool active, int texture, const TMVector3& position)
{
    if (!active)
        return g_pObjectManager->Release(icon);
    if (!icon)
    {
        icon = new TMEffectBillBoard(texture, 0, 0.4f, 0.4f, 0.4f, 0.0f, 1, 80);
        icon->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
        icon->m_nFade = 2;
        icon->m_nParticleType = 10;
        icon->m_fParticleH = 0.1f;
        icon->m_fParticleV = 0.1f;
        g_pCurrentScene->m_pEffectContainer->AddChild(icon);
    }
    icon->m_vecPosition = position;
}
}

bool effect_visibility::HidesAttachment(const TMHuman& owner, bool hideWithBuffs)
{
    const bool localActor = g_pCurrentScene && g_pCurrentScene->m_pMyHuman == &owner;
    return HidesActorEffects(owner.m_cHide, owner.m_cShadow, localActor) ||
        (hideWithBuffs && HidesBuffEffects(g_bHideSkillBuffEffect, g_bHideSkillBuffEffect2));
}

void TMHuman::RenderEffect()
{
    if (m_dwDelayDel)
        return;

    unsigned int dwServerTime = g_pTimerManager->GetServerTime();

    if (m_nClass == 23)
        RenderEffect_Hydra(dwServerTime);

    if (m_pEyeFire[0] && (m_nClass == 36 || m_nClass == 37 || m_cCoinArmor == 1))
    {
        RenderEffect_Skull();
    }
    else if (m_nClass == 32)
    {
        RenderEffect_Golem(dwServerTime);
    }
    else if (m_nClass == 34 || m_nClass == 23 || m_nClass == 21 && m_stLookInfo.FaceMesh == 10)
    {
        for (int i = 0; i < 2; ++i)
            Follow(m_pEyeFire[i], m_vecTempPos[i]);
    }
    else if (m_nClass == 16 && m_stLookInfo.FaceMesh == 6)
    {
        RenderEffect_BoneDragon(dwServerTime, m_dwGolemDustTime);
    }
    else if (m_nClass == 16 && !m_stLookInfo.FaceMesh && m_stLookInfo.FaceSkin == 1)
    {
        RenderEffect_EmeraldDragon(dwServerTime);
    }
    else if (m_nClass == 30 && (!m_stLookInfo.FaceMesh || m_stLookInfo.FaceMesh == 1 || m_stLookInfo.FaceMesh == 2))
    {
        RenderEffect_Minotauros(dwServerTime);
    }
    else if (m_nClass == 30 && m_stLookInfo.FaceMesh == 4 || m_nClass == 38 && m_stLookInfo.CoatMesh == 14 && !m_cMantua)
    {
        RenderEffect_DarkElf(dwServerTime);
    }
    else if (m_nClass == 25 && m_stLookInfo.FaceMesh == 3 && m_stLookInfo.FaceSkin == 8 || m_nClass == 25 && m_stLookInfo.FaceMesh == 12)
    {
        RenderEffect_DarkNightZombieTroll(dwServerTime);
    }
    else if (m_nClass == 28 && m_stLookInfo.FaceMesh == 2)
    {
        RenderEffect_DungeonBear(dwServerTime);
    }
    else if (m_nClass == 22 || m_nClass == 27)
    {
        RenderEffect_Pig_Wolf(dwServerTime, m_monsterEmission);
    }
    else if (m_nClass == 18 && m_eMotion == ECHAR_MOTION::ECMOTION_ATTACK02)
    {
        for (unsigned int emission = m_attackEmission.Steps(dwServerTime); emission; --emission)
            for (int i = 0; i < 2; ++i)
                AddDust(m_vecTempPos[i], 0xFFFF6666, 400 * i + 1500);
    }
    else if (m_nClass == 25 && m_stLookInfo.FaceMesh == 3 && m_fScale > 1.1751f || m_nClass == 30)
    {
        if (DustDue(dwServerTime, 100))
            for (int i = 0; i < 2; ++i)
                AddDust(m_vecTempPos[i + 1], m_nClass == 30 ? 0xFF66FF66 : 0xFFFF6666, 400 * i + 1500);
    }
    else if (m_nClass == 21 && m_stLookInfo.FaceMesh == 4)
    {
        if (DustDue(dwServerTime, 100))
            for (int i = 0; i < 4; ++i)
                AddDust(m_vecTempPos[i % 2 + 1], 0xFFFFAA66, 400 * (i / 2) + 1500);
    }
    else if (m_nClass == 29 && m_stLookInfo.FaceMesh == 1)
    {
        Follow(m_pEyeFire[0], m_vecTempPos[0]);
    }
    else if (m_nClass == 38 && m_cMantua > 0)
    {
        for (int i = 1; i < 7; ++i)
            Follow(m_pEyeFire[i], m_vecTempPos[i]);
    }
    else if (m_nClass == 33 && m_stLookInfo.FaceMesh == 1 && RenderDevice::m_bDungeon == 2)
    {
        for (int i = 0; i < 7; ++i)
        {
            if (m_pEyeFire[i])
                m_pEyeFire[i]->SetColor(0xFFFF5500);
            Follow(m_pEyeFire[i], m_vecTempPos[i], 0.3f * m_fScale);
        }
    }
    else if (m_nClass == 16 && m_stLookInfo.FaceMesh == 7)
    {
        if (DustDue(dwServerTime, 100))
            for (int i = 0; i < 2; ++i)
                AddDust({ m_vecPosition.x, m_fHeight + 0.2f, m_vecPosition.y }, 0xFFFF8800, 400 * i + 1500);
    }
    else if (m_nClass == 39)
    {
        static const int nIndex[4]{ 6, 7, 2, 3 };

        for (int i = 0; i < 4; ++i)
            Follow(m_pEyeFire[i], m_vecTempPos[nIndex[i]]);
    }
    else if (m_nClass == 56 && !m_stLookInfo.FaceMesh)
    {
        RenderEffect_Khepra(dwServerTime);
    }
    else if (m_nClass == 66 && !m_cShadow)
    {
        RenderEffect_LegendBeriel(dwServerTime);
    }
    else if (m_nClass == beriel_aura::kGuardClass)
    {
        RenderEffect_LegendBerielKeeper(dwServerTime);
    }
    else if (m_sCostume == 4161 || m_sCostume == 4162)
    {
        RenderEffect_RudolphCostume(dwServerTime);
    }

    if (m_cEnchant)
    {
        for (int hand = 0; hand < 2; ++hand)
            if (auto* swing = m_pSkinMesh->m_pSwingEffect[hand])
                Follow(swing->m_pEnchant, m_vecTempPos[6 + hand]);
    }
}

// Limits the ambient particles of one actor to one emission per interval.
bool TMHuman::DustDue(unsigned int dwServerTime, unsigned int interval)
{
    if (dwServerTime - m_dwGolemDustTime <= interval)
        return false;
    m_dwGolemDustTime = dwServerTime;
    return true;
}

// Native 7.48 projects Equip[13] into the familiar field (FUN_00486808,
// FUN_004a626e). Imported costumes share that slot; FrameMoveEffect builds a
// pet only for Imp, Naiads, Grewpain and the Angel items, so both coexist.
// A changed item disposes the current pet so the matching model is rebuilt.
void TMHuman::SetFamiliarItem(short itemIndex)
{
    if (m_sFamiliar != itemIndex && m_pFamiliar)
    {
        g_pObjectManager->DeleteObject(m_pFamiliar);
        m_pFamiliar = nullptr;
    }
    m_sFamiliar = itemIndex;
}

void TMHuman::FrameMoveEffect(unsigned int dwServerTime)
{
    if (this->m_dwDelayDel)
        return;

    auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
    // DeleteObject only queues the node; keep no pointer to a released familiar.
    if (m_cShadow == 1 && g_pCurrentScene->m_pMyHuman != this && m_pFamiliar)
    {
        g_pObjectManager->DeleteObject(m_pFamiliar);
        m_pFamiliar = nullptr;
    }

    // Observers hide a Shadow actor's effects; the local player keeps its own,
    // including the Shadow indicator plane created below.
    if (effect_visibility::HidesActorEffects(m_cHide, m_cShadow, g_pCurrentScene->m_pMyHuman == this))
    {
        UpdateHiddenEffects();
        return;
    }

    const bool buffsHidden = effect_visibility::HidesBuffEffects(g_bHideSkillBuffEffect, g_bHideSkillBuffEffect2);
    // The toggles only clear m_bShow. Restore it when their condition ends.
    ForEachStateEffect(*this, kShow);
    if (buffsHidden)
    {
        ForEachBuffEffect(*this, kHide);
        ClearSwings(*this, false);
    }
    else
    {
        ForEachBuffEffect(*this, kShow);
    }

    if (effect_timing::DeadlinePassed(dwServerTime, m_stEffectEvent.deadline))
    {
        PlayEffectEvent(dwServerTime, pScene);
    }

    // FUN_00506f9d keeps two rotating texture-109 billboards alive while the
    // 7.48 Lighten flag is set and destroys them as soon as the affect ends.
    const bool isCrystal = m_nSkinMeshType == corrupted_crystal::SkinType &&
        m_sHeadIndex == corrupted_crystal::FaceIndex;
    const bool hasLighten = isCrystal ? !m_cDie && m_stScore.CurHP > 0 : m_cLighten == 1;
    if (hasLighten && !g_bHideEffect)
    {
        if (dwServerTime - m_dwLastLighten > 500)
        {
            float fRand = (float)(rand() % 5);

            float fScale = 1.0f;
            if (isCrystal)
                fScale = 1.7f;
            else if (m_cMount == 1)
                fScale = 1.3f;

            for (int i = 0; i < 2; i++)
            {
                if (!m_pLightenStorm[i])
                {
                    m_pLightenStorm[i] = new TMEffectBillBoard(109,
                        0,
                        (((0.2f * fRand) + 1.0f) * fScale) - ((float)i * 0.40000001f),
                        (((0.2f * fRand) + 1.0f) * fScale) - ((float)i * 0.40000001f),
                        (((0.2f * fRand) + 1.0f) * fScale) - ((float)i * 0.40000001f),
                        0.0,
                        8,
                        80);

                    m_pLightenStorm[i]->SetColor(isCrystal ? 0xFFBF58FF : 0xFFFFDD00);
                    if (isCrystal)
                        m_pLightenStorm[i]->m_bShow = !buffsHidden;
                    m_pLightenStorm[i]->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                    m_pLightenStorm[i]->m_nFade = 0;
                    g_pCurrentScene->m_pEffectContainer->AddChild(m_pLightenStorm[i]);
                }
                if (m_pLightenStorm[i])
                {
                    m_pLightenStorm[i]->m_fAxisAngle = (((float)(m_pLightenStorm[i]->AnimationAgeAt(dwServerTime) % 1000) * WydToRadian(360)) / 1000.0f) + (float)i;
                    m_pLightenStorm[i]->m_vecPosition = { m_vecPosition.x + 0.5f, m_fHeight + 1.8f, m_vecPosition.y + 0.5f };
                }
            }
            m_dwLastLighten = dwServerTime;
        }
        for (int i = 0; i < 2; ++i)
        {
            if (m_pLightenStorm[i])
            {
                m_pLightenStorm[i]->m_vecPosition = isCrystal
                    ? TMVector3{ m_vecPosition.x, m_fHeight + 1.9f, m_vecPosition.y }
                    : TMVector3{ m_vecSkinPos.x, m_vecSkinPos.y + 1.2f, m_vecSkinPos.z };
            }
        }
    }
    else
    {
        for (int i = 0; i < 2; ++i)
        {
            if (m_pLightenStorm[i])
            {
                g_pObjectManager->DeleteObject(m_pLightenStorm[i]);
                m_pLightenStorm[i] = nullptr;
            }
        }
    }

    // FUN_00506f9d restarts the stock magic-shield object once per second
    // while affect flag 11 is active; CheckAffect already owns that flag.
    if (m_cShield == 1 && dwServerTime - m_dwLastMagicShield > 1000)
    {
        if (m_pMagicShield)
            m_pMagicShield->StartVisible(dwServerTime);
        m_dwLastMagicShield = dwServerTime;
    }

    if (m_cCancel == 1)
    {
        unsigned int CancelTime = 1000;
        if (m_nClass == 56 && !m_stLookInfo.FaceMesh)
            CancelTime = 3000;
        if (dwServerTime - m_dwLastCancelTime > CancelTime && m_pCancelation)
        {
            if (m_nClass == 56 && !m_stLookInfo.FaceMesh)
                m_pCancelation->m_fVectorH = (float)-(rand() % 50) / 100.0f;

            m_pCancelation->StartVisible(dwServerTime);
            m_pCancelation->m_fCancelScale = TMHuman::m_vecPickSize[m_nSkinMeshType].x * m_fScale;
            m_dwLastCancelTime = dwServerTime;
        }
    }
    if (m_cWaste == 1 && dwServerTime - m_dwLastWaste > 1000)
    {
        TMVector3 vec{ m_vecPosition.x, m_fHeight, m_vecPosition.y };
        // Waste belongs to this actor, like Elemental below; a pending attack
        // target is another actor and may already be released.
        auto pSlow = new TMSkillSlowSlash(vec, vec, 1, this);
        g_pCurrentScene->m_pEffectContainer->AddChild(pSlow);
        m_dwLastWaste = dwServerTime;
    }

    if ((m_cImmunity == 1 || m_nClass == 44) && m_cDie != 1 && !g_bHideEffect)
    {
        const static unsigned int dwColor[5]{ 0xFF99BBFF, 0xFF00FFAA, 0xFFFFAA00, 0xFF880088, 0xFFCC8888 };
        for (int i = 0; i < 2; i++)
        {
            if (m_pImmunity[i])
            {
                float fAngle = ((((float)(i % 5) * 1.0f) / 5.0f) + ((float)(dwServerTime % 1000) / 1000.0f)) * WydToRadian(360);
                if (!(i % 2))
                    m_pImmunity[i]->m_fAngle = fAngle;
                if (i % 3 == 1)
                    m_pImmunity[i]->m_fAngle2 = fAngle;
                if (m_cMount == 1)
                {
                    m_pImmunity[i]->m_vecPosition = { m_vecSkinPos.x, m_vecSkinPos.y, m_vecSkinPos.z };
                    m_pImmunity[i]->m_fScaleH = 1.5f;
                    m_pImmunity[i]->m_fScaleV = 1.5f;
                }
                else
                {
                    m_pImmunity[i]->m_vecPosition = { m_vecPosition.x, ((float)(TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f)
                        + m_fHeight,
                        m_vecPosition.y };

                    m_pImmunity[i]->m_fScaleH = 1.0f;
                    m_pImmunity[i]->m_fScaleV = 1.0f;
                }

                if (m_nClass == 44)
                {
                    m_pImmunity[i]->m_nTextureIndex = 45;
                    m_pImmunity[i]->m_fScaleH = m_fScale;
                    m_pImmunity[i]->m_fScaleV = m_fScale;
                    m_pImmunity[i]->m_vecPosition.y = (float)(m_fScale * 5.0999999f) + m_pImmunity[i]->m_vecPosition.y;
                }
            }
            else
            {
                m_pImmunity[i] = new TMEffectMesh(12, dwColor[i], 0.0f, 1);
                m_pImmunity[i]->m_nTextureIndex = 0;
                m_pImmunity[i]->m_vecPosition = m_vecSkinPos;
                g_pCurrentScene->m_pEffectContainer->AddChild(m_pImmunity[i]);
            }
        }
    }
    else
    {
        for (int i = 0; i < 5; ++i)
        {
            if (m_pImmunity[i])
            {
                g_pObjectManager->DeleteObject(m_pImmunity[i]);
                m_pImmunity[i] = nullptr;
            }
        }
    }

    if (!g_bHideSkillBuffEffect2 && m_cElimental == 1 && dwServerTime - m_dwElimental > 500)
    {
        TMVector3 vec{ m_vecPosition.x, m_fHeight, m_vecPosition.y };

        auto pSlow = new TMSkillSlowSlash(vec, vec, 2, this);
        g_pCurrentScene->m_pEffectContainer->AddChild(pSlow);

        m_dwElimental = dwServerTime;
        if (m_pEleStream)
            m_pEleStream->StartVisible(dwServerTime);
    }
    const TMVector3 groundBuffPosition{ m_vecPosition.x, m_fHeight + ground_buff_visual::Lift, m_vecPosition.y };
    if (m_cAurora == 1)
    {
        if (!m_pAurora)
        {
            m_pAurora = new TMEffectBillBoard2(94, 0, 1.5f, 1.5f, 1.5f, 0.0, 3000);
            if (m_pAurora)
            {
                m_pAurora->m_nFade = 2;
                m_pAurora->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                m_pAurora->SetColor(0x33333333);
                m_pAurora->m_bShow = !buffsHidden;
                g_pCurrentScene->m_pEffectContainer->AddChild(m_pAurora);
            }
        }
        if (m_pAurora)
            m_pAurora->m_vecPosition = groundBuffPosition;
    }
    else if (m_pAurora)
    {
        g_pObjectManager->DeleteObject(m_pAurora);
        m_pAurora = nullptr;
    }

    if (!g_bHideSkillBuffEffect && m_cDodge == 1 && (m_eMotion == ECHAR_MOTION::ECMOTION_WALK || m_eMotion == ECHAR_MOTION::ECMOTION_RUN) && dwServerTime - m_dwDodgeTime > 80)
    {
        AddTrail(*this, dwServerTime, 200);
        m_dwDodgeTime = dwServerTime;
    }

    // FUN_00506f9d: affect 15 uses a 1.5-unit texture-93 plane on terrain, not
    // at head height. Native lifts it 0.4 units (0x005A4154), which reads as
    // shin height; the owner chose the 0.05 ground-decal lift at the feet.
    if (m_cSKillAmp == 1)
    {
        if (m_pSkillAmp)
        {
            m_pSkillAmp->m_vecPosition = groundBuffPosition;
        }
        else
        {
            m_pSkillAmp = new TMEffectBillBoard2(93, 0, 1.5f, 1.5f, 1.5f, 0.0f, 5000);

            if (m_pSkillAmp)
            {
                m_pSkillAmp->m_nFade = 3;
                m_pSkillAmp->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                m_pSkillAmp->m_vecPosition = groundBuffPosition;
                m_pSkillAmp->SetColor(0x88888800);
                m_pSkillAmp->m_bShow = !buffsHidden;
                g_pCurrentScene->m_pEffectContainer->AddChild(m_pSkillAmp);
            }
        }
    }
    else if (m_pSkillAmp)
    {
        g_pObjectManager->DeleteObject(m_pSkillAmp);
        m_pSkillAmp = nullptr;
    }

    if (m_cShadow == 1 && g_pCurrentScene->m_pMyHuman == this)
    {
        if (m_pShadow)
        {
            m_pShadow->m_vecPosition = groundBuffPosition;
        }
        else
        {
            m_pShadow = new TMEffectBillBoard2(94, 0, 1.2f, 1.2f, 1.2f, 0.0f, 5000);
            m_pShadow->m_nFade = 4;
            m_pShadow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            m_pShadow->m_vecPosition = groundBuffPosition;
            m_pShadow->SetColor(0xAAAA0000);
            g_pCurrentScene->m_pEffectContainer->AddChild(m_pShadow);
        }
    }
    else if (m_pShadow)
    {
        g_pObjectManager->DeleteObject(m_pShadow);
        m_pShadow = nullptr;
    }

    if (m_nClass == 8 && m_cCoinArmor != 1 && m_pEyeFire[0])
    {
        for (int i = 0; i < 7; ++i)
        {
            if (m_pEyeFire[i])
            {
                g_pObjectManager->DeleteObject(m_pEyeFire[i]);
                m_pEyeFire[i] = nullptr;
            }
        }
    }
    const float headHeight = TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale;
    const TMVector3 headPosition = m_cMount == 1
        ? TMVector3{ m_vecSkinPos.x, headHeight + m_vecSkinPos.y - 0.3f, m_vecSkinPos.z }
        : TMVector3{ m_vecPosition.x, headHeight + m_fHeight, m_vecPosition.y };
    UpdateHeadIcon(m_pHuntersVision, m_cHuntersVision == 1 && !m_cOverExp, 438, headPosition);
    UpdateHeadIcon(m_pOverExp, m_cOverExp == 1 && !m_cHuntersVision, 439, headPosition);
    UpdateHeadIcon(m_pBraveOverExp, m_cOverExp == 1 && m_cHuntersVision == 1, 440, headPosition);

    for (unsigned int emission = m_manaEmission.Steps(dwServerTime, !g_bHideSkillBuffEffect && m_cManaControl == 1 && m_bVisible == 1); emission; --emission)
    {
        // Keep FUN_00506f9d particle parameters at the 30-Hz visual reference.
        const int nRand = rand() % 5;
        auto mpBill = new TMEffectBillBoard(56, 1500,
            (float)nRand * 0.02f + 0.02f,
            (float)nRand * 0.05f + 0.02f,
            (float)nRand * 0.02f + 0.02f, 0.0f, 1, 80);
        if (mpBill)
        {
            const float fY = TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale
                + m_fHeight - (float)nRand * 0.05f;
            const float fZ = (float)(rand() % 10 - 5) * 0.07f + m_vecPosition.y;
            mpBill->m_vecPosition = { (float)(rand() % 10 - 5) * 0.07f + m_vecPosition.x, fY, fZ };
            mpBill->m_vecStartPos = mpBill->m_vecPosition;
            mpBill->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            mpBill->m_bStickGround = 0;
            mpBill->m_nParticleType = nRand % 3;
            mpBill->m_fParticleV = -1.2f;
            mpBill->m_fParticleH = 0.1f;
            mpBill->SetColor(0xFFFF3300);
            g_pCurrentScene->m_pEffectContainer->AddChild(mpBill);
        }

        auto mpBill2 = new TMEffectBillBoard(0, 1500,
            (float)nRand * 0.1f + 0.1f,
            (float)nRand * 0.05f + 0.8f,
            (float)nRand * 0.1f + 0.1f, 0.0001f, 1, 80);
        if (mpBill2)
        {
            const float fZ = (float)(rand() % 10 - 5) * 0.1f + m_vecPosition.y;
            mpBill2->m_vecPosition = { (float)(rand() % 10 - 5) * 0.1f + m_vecPosition.x, m_fHeight, fZ };
            mpBill2->m_vecStartPos = mpBill2->m_vecPosition;
            mpBill2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            mpBill2->m_bStickGround = 0;
            mpBill2->m_nParticleType = 1;
            mpBill2->m_fParticleV = 1.5f;
            mpBill2->SetColor(0xFFFF0000);
            g_pCurrentScene->m_pEffectContainer->AddChild(mpBill2);
        }

    }

    if (!g_bHideSkillBuffEffect2 && m_cProtector == 1 && !m_pProtector)
    {
        TMVector3 vec{ m_vecPosition.x, m_fHeight + 2.5f, m_vecPosition.y };
        m_pProtector = AddCreature(*this, 32, vec, vec, 3, this, 0, 0, 0.5f, true, 5);
        m_pProtector->m_dwLifeTime = 0;
    }
    else if (!m_cProtector && m_pProtector)
    {
        g_pObjectManager->DeleteObject(m_pProtector);
        m_pProtector = nullptr;
    }

    if (!g_bHideSkillBuffEffect && m_cCriticalArmor == 1)
    {
        if (!m_pCriticalArmor)
        {
            m_pCriticalArmor = new TMEffectMesh(2838, 0xFF999999, m_fAngle, 0);
            if (m_pCriticalArmor)
            {
                m_pCriticalArmor->m_nTextureIndex = 413;
                m_pCriticalArmor->m_dwCycleTime = 1500;
                if (m_cMount == 1)
                    m_pCriticalArmor->m_vecPosition = {
                        m_vecSkinPos.x,
                        ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale)
                            + m_vecSkinPos.y)
                        - 0.3f,
                        m_vecSkinPos.z };
                else
                    m_pCriticalArmor->m_vecPosition = {
                        m_vecPosition.x,
                        ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale)
                            + m_fHeight)
                        + 0.3f,
                        m_vecPosition.y };

                m_pCriticalArmor->m_fScaleH = 0.7f;
                m_pCriticalArmor->m_fScaleV = 0.7f;
                m_pCriticalArmor->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                m_pCriticalArmor->m_cShine = 1;
                g_pCurrentScene->m_pEffectContainer->AddChild(m_pCriticalArmor);
            }
        }
        else
        {
            if (m_cMount == 1)
                m_pCriticalArmor->m_vecPosition = {
                    m_vecSkinPos.x,
                    ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale)
                        + m_vecSkinPos.y)
                    - 0.3f,
                    m_vecSkinPos.z };
            else
                m_pCriticalArmor->m_vecPosition = {
                    m_vecPosition.x,
                    ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale)
                        + m_fHeight),
                    m_vecPosition.y };
            m_pCriticalArmor->m_fAngle = m_fAngle;
        }
    }
    else if (!m_cCriticalArmor && m_pCriticalArmor)
    {
        g_pObjectManager->DeleteObject(m_pCriticalArmor);
        m_pCriticalArmor = nullptr;
    }

    if (m_cSoul == 1 && m_cDie != 1 && !m_cShadow)
    {
        for (int i = 0; i < 2; i++)
        {
            if (!m_pSoul[i])
            {
                m_pSoul[i] = new TMEffectMeshRotate({ m_vecPosition.x, (float)(m_fHeight + 0.80000001f) + (float)((float)i * 0.2f), m_vecPosition.y }, 1, this, 1, 0);
                m_pSoul[i]->m_bShow = !buffsHidden;

                if (m_cMount == 1)
                    m_pSoul[i]->m_vecPosition = { m_vecSkinPos.x, ((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f + m_vecSkinPos.y) - 0.30000001f, m_vecSkinPos.z };
                else
                    m_pSoul[i]->m_vecPosition = { m_vecPosition.x, (TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f + m_fHeight, m_vecPosition.y };

                m_pSoul[i]->m_dwStartTime = (unsigned int)((float)dwServerTime - (((float)i * 2000.0f) / 2.0f));
                m_pSoul[i]->m_nMeshIndex = 2839;
                m_pSoul[i]->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                m_pSoul[i]->m_fScale = 0.4f;
                m_pSoul[i]->SetColor(0xFF999999);
                g_pCurrentScene->m_pEffectContainer->AddChild(m_pSoul[i]);
            }
        }
    }
    else
    {
        for (int i = 0; i < 2; ++i)
        {
            if (m_pSoul[i])
            {
                g_pObjectManager->DeleteObject(m_pSoul[i]);
                m_pSoul[i] = nullptr;
            }
        }
    }

    const auto familiar = familiar_visual::Find(m_sFamiliar);
    if (familiar && !m_pFamiliar)
    {
        const TMVector3 anchor{ m_vecPosition.x,
            (TMHuman::m_vecPickSize[m_nSkinMeshType].y + 0.3f) * m_fScale + m_fHeight, m_vecPosition.y };
        m_pFamiliar = AddCreature(*this, familiar->skinMesh, anchor, anchor, familiar->level, this,
            familiar->mesh, familiar->skin, familiar->scale, familiar->bright, familiar->motion);
        m_pFamiliar->m_dwLifeTime = 0;
    }
    else if (!familiar)
    {
        g_pObjectManager->Release(m_pFamiliar);
    }

    if (dwServerTime - m_dwPunishedTime > 1500 && m_cPunish == 1)
        m_cPunish = 0;
    if (m_cPunish == 1 && dwServerTime - m_dwLastDummyTime > 300)
    {
        const bool mounted = m_cMount > 0 && m_pMount;
        auto pEffect = new TMEffectSkinMesh(m_nSkinMeshType, { 0.0f, 0.0f, 0.0f }, { 0.0f, 0.0f, 0.0f }, 0, nullptr);
        CopyBody(*pEffect, *this, mounted);
        pEffect->m_nFade = 1;
        SetGhostLight(*pEffect, 0.5f);
        pEffect->InitObject(ExpandsBody(*this));
        pEffect->m_dwStartTime = dwServerTime;
        pEffect->m_dwLifeTime = 700;
        pEffect->InitPosition(m_vecPosition.x, m_fHeight + 0.1f, m_vecPosition.y);
        pEffect->m_fStartAngle = m_fAngle;
        pEffect->m_fAngle = pEffect->m_fStartAngle;
        pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;

        // Clips follow SetAnimation: the mount mesh uses its own table value and
        // only skins 0..5 (except 3) go through m_sAnimationArray. The rider
        // row offset 24 is retained; its native value is not established.
        if (mounted)
        {
            if (pEffect->m_pSkinMesh)
                pEffect->m_pSkinMesh->SetAnimation(afterimage_clip::Mount(g_MobAniTable, m_nMountSkinMeshType, (int)m_eMotion));
            if (pEffect->m_pSkinMesh2)
                pEffect->m_pSkinMesh2->SetAnimation(afterimage_clip::Body(g_MobAniTable, MeshManager::m_sAnimationArray,
                    m_nSkinMeshType, m_nWeaponTypeIndex, (int)m_eMotion + 24));
        }
        else
        {
            if (pEffect->m_pSkinMesh)
                pEffect->m_pSkinMesh->SetAnimation(afterimage_clip::Body(g_MobAniTable, MeshManager::m_sAnimationArray,
                    m_nSkinMeshType, m_nWeaponTypeIndex, (int)m_eMotion));
        }
        if (pEffect->m_pSkinMesh && m_pSkinMesh)
            pEffect->m_pSkinMesh->m_dwFPS = m_pSkinMesh->m_dwFPS;
        pEffect->m_nMotionType = 0;

        GetSoundAndPlayIfNot(160, 0, 0);

        g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
        m_dwLastDummyTime = dwServerTime;
    }

    if (m_stEffectEvent.sEffectIndex == 102 && !m_bStartAvatarEffect)
    {
        int nCls = m_sHeadIndex % 10;
        if (nCls == 6)
            FrameMoveEffect_AvatarTrans();
        else if (nCls == 7)
            FrameMoveEffect_AvatarFoema();
        else if (nCls == 8 || m_sHeadIndex >= 22 && m_sHeadIndex <= 25 || m_sHeadIndex == 32)
            FrameMoveEffect_AvatarBMaster();
        else if (nCls == 9)
            FrameMoveEffect_AvatarHunter();

        m_bStartAvatarEffect = 1;
        m_dwAvatarEffTime = g_pTimerManager->GetServerTime();
    }

    if (m_bStartAvatarEffect == 1 && m_cAvatar == 1 && human_timer::Elapsed(dwServerTime, m_dwAvatarEffTime, 1250))
    {
        TMVector3 vPos{ m_vecPosition.x, m_fHeight + 2.0f, m_vecPosition.y };
        for (int i = 0; i < 3; ++i)
        {
            const float size = (float)i * 1.5f + 3.0f;
            AddGlow(56, 700, { size, size, (float)i * 0.5f + 3.0f }, 0.001f, 0xFFFFFFFF, vPos);
        }
        m_bStartAvatarEffect = 0;
    }
}

void TMHuman::UpdateHiddenEffects()
{
    ForEachStateEffect(*this, kHide);
    ForEachBuffEffect(*this, kHide);
    ClearSwings(*this, true);
}

void TMHuman::PlayEffectEvent(unsigned int dwServerTime, TMFieldScene* pScene)
{
        // Native 7.48 also dispatches ground casts (pTarget == nullptr).
        // Keep their skill ID: vecTo carries the destination without an actor.

        // Remote actors' effects must not change the local player's skill timers.
        if (this == pScene->m_pMyHuman && m_stEffectEvent.sEffectIndex >= 0 && m_stEffectEvent.sEffectIndex < 248)
        {
            auto& lastCast = pScene->m_dwSkillLastTime[m_stEffectEvent.sEffectIndex];
            if (!lastCast || effect_timing::HasStarted(lastCast, *m_stEffectEvent.deadline))
                lastCast = dwServerTime;
            else
                m_stEffectEvent.deadline = lastCast;
        }
        if (m_stEffectEvent.sEffectIndex >= 0 && m_stEffectEvent.sEffectIndex < 96 ||
            m_stEffectEvent.sEffectIndex >= 151 && m_stEffectEvent.sEffectIndex <= 153 ||
            m_stEffectEvent.sEffectIndex == 104 || m_stEffectEvent.sEffectIndex == 105)
        {
            TMVector3 vecStart{ m_vecPosition.x, m_fHeight + 1.0f, m_vecPosition.y };
            TMVector3 vecDest{ m_stEffectEvent.vecTo.x, m_stEffectEvent.vecTo.y, m_stEffectEvent.vecTo.z };

            if (m_stEffectEvent.sEffectIndex == 2)
            {
                auto pSlow = new TMSkillSlowSlash(vecStart, vecStart, 0, m_stEffectEvent.pTarget);
                g_pCurrentScene->m_pEffectContainer->AddChild(pSlow);
            }
            else if (m_stEffectEvent.sEffectIndex == 3)
            {
                if (m_stEffectEvent.pTarget && m_stEffectEvent.pTarget->m_pRescue)
                    m_stEffectEvent.pTarget->m_pRescue->StartVisible(dwServerTime);
                GetSoundAndPlay(158, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 8 || m_stEffectEvent.sEffectIndex == 10 || m_stEffectEvent.sEffectIndex == 18)
            {
                auto pCamera = g_pObjectManager->GetCamera();
                if (pCamera->m_pFocusedObject == this)
                    pCamera->EarthQuake(2);
                GetSoundAndPlay(160, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 11)
            {
                const float fRand = (float)(rand() % 5);
                const float width = fRand * 0.3f + 2.6f;
                const TMVector3 position{ vecStart.x, vecStart.y + 0.2f, vecStart.z };
                AddGlow(56, 700, { 1.6f, 1.6f, 1.6f }, 0.002f, 0xFF990000, position);
                AddGlow(60, 1200, { width, fRand * 0.3f + 2.3f, width }, 0.0005f, 0xFF994444, position)
                    ->m_fAxisAngle = WydToRadian(180) * fRand / 3.0f;

                GetSoundAndPlay(168, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 9)
            {
                auto pSpeedUp = new TMSkillSpeedUp(vecStart, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pSpeedUp);
            }
            else if (m_stEffectEvent.sEffectIndex == 15)
            {
                auto pCrArmor = new TMEffectMesh(2838, 0xFF999999, m_fAngle, 4);
                pCrArmor->m_nTextureIndex = 413;
                pCrArmor->m_dwLifeTime = 500;
                pCrArmor->m_dwCycleTime = 500;

                if (m_cMount == 1)
                    pCrArmor->m_vecPosition = { m_vecSkinPos.x, (((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f) + m_vecSkinPos.y) - 0.3f, m_vecSkinPos.z };
                else
                    pCrArmor->m_vecPosition = { m_vecPosition.x, (((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f) + m_fHeight) + 0.3f, m_vecPosition.y };

                pCrArmor->m_fScaleH = 2.5f;
                pCrArmor->m_fScaleV = 2.5f;
                pCrArmor->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pCrArmor->m_cShine = 0;

                g_pCurrentScene->m_pEffectContainer->AddChild(pCrArmor);
            }
            else if (m_stEffectEvent.sEffectIndex == 16 || m_stEffectEvent.sEffectIndex == 12 || m_stEffectEvent.sEffectIndex == 28)
            {
                vecDest.y += 1.0f;
                int nLevel = 0;
                if (m_stEffectEvent.sEffectIndex == 12)
                    nLevel = 1;
                if (m_stEffectEvent.sEffectIndex == 28)
                    nLevel = 2;

                auto pDouble = new TMSkillDoubleSwing(vecStart, vecDest, nLevel, nullptr);
                g_pCurrentScene->m_pEffectContainer->AddChild(pDouble);
            }
            else if (m_stEffectEvent.sEffectIndex == 17 && m_pSkinMesh)
            {
                GetSoundAndPlay(155, 0, 0);
                if (m_bSwordShadow[0] == 1 && m_pSkinMesh->m_pSwingEffect[0])
                    m_pSkinMesh->m_pSwingEffect[0]->m_cFireEffect = 1;
                if (m_bSwordShadow[1] == 1 && m_pSkinMesh->m_pSwingEffect[1])
                    m_pSkinMesh->m_pSwingEffect[1]->m_cFireEffect = 1;
                if (!m_bSwordShadow[0] && !m_bSwordShadow[1])
                {
                    if (m_pSkinMesh->m_pSwingEffect[0])
                        m_pSkinMesh->m_pSwingEffect[0]->m_cFireEffect = 1;
                    if (m_pSkinMesh->m_pSwingEffect[1])
                        m_pSkinMesh->m_pSwingEffect[1]->m_cFireEffect = 1;
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 19 && m_pSkinMesh)
            {
                GetSoundAndPlay(160, 0, 0);
                if (m_pSkinMesh->m_pSwingEffect[0])
                    m_pSkinMesh->m_pSwingEffect[0]->m_nHandEffect = 4;
                if (m_pSkinMesh->m_pSwingEffect[1])
                    m_pSkinMesh->m_pSwingEffect[1]->m_nHandEffect = 4;

                auto pFreeze = new TMSkillFreezeBlade(vecDest, 0, 0, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pFreeze);
            }
            else if (m_stEffectEvent.sEffectIndex == 20)
            {
                GetSoundAndPlay(153, 0, 0);
                if (m_stEffectEvent.pTarget)
                    AddTargetGhost(*m_stEffectEvent.pTarget, 3000, 1);
            }
            else if (m_stEffectEvent.sEffectIndex == 22)
            {
                TMVector3 vec{ vecDest.x, vecDest.y + 1.0f, vecDest.z };
                auto pBash = new TMSkillBash(vec, 1);
                g_pCurrentScene->m_pEffectContainer->AddChild(pBash);
            }
            else if (m_stEffectEvent.sEffectIndex == 23)
            {
                auto vec = vecDest;
                for (int i = 0; i < 4; i++)
                {
                    vec = { ((float)(2 * (i % 2)) + vecDest.x) - 1.0f, vecDest.y, ((float)(2 * (i / 2)) + vecDest.z) - 1.0f };
                    auto pFreeze = new TMSkillFreezeBlade(vec, 1, 0, 0);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pFreeze);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 24)
            {
                vecDest.y += 1.0f;
                auto pMagic = new TMSkillMagicArrow(vecStart, vecDest, 0, nullptr);
                g_pCurrentScene->m_pEffectContainer->AddChild(pMagic);
            }
            else if (m_stEffectEvent.sEffectIndex == 25)
            {
                auto pCure = new TMSkillCure(vecDest, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pCure);
            }
            else if (m_stEffectEvent.sEffectIndex == 27 || m_stEffectEvent.sEffectIndex == 29)
            {
                auto pHeal = new TMSkillHeal(vecDest, 0, nullptr);
                g_pCurrentScene->m_pEffectContainer->AddChild(pHeal);
            }
            else if (m_stEffectEvent.sEffectIndex == 31)
            {
                if (m_stEffectEvent.pTarget)
                {
                    auto vec = vecDest;
                    vec.y = (float)pScene->GroundGetMask(TMVector2(vecDest.x, vecDest.z)) * 0.1f;

                    auto pHaste = new TMSkillHaste(vec, 4);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pHaste);

                    auto pHaste2 = new TMSkillHaste(vecStart, 4);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pHaste2);

                    AddTargetGhost(*m_stEffectEvent.pTarget, 1500, 9);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 32)
            {
                auto pFire = new TMSkillFire(vecDest, 0, m_stEffectEvent.pTarget, 0xFFFFFFFF, 0x22331100);
                g_pCurrentScene->m_pEffectContainer->AddChild(pFire);
            }
            else if (m_stEffectEvent.sEffectIndex == 34)
            {
                vecDest.y += 1.0f;
                auto pSpear = new TMSkillIceSpear(vecStart, vecDest, 0, nullptr);
                g_pCurrentScene->m_pEffectContainer->AddChild(pSpear);
            }
            else if (m_stEffectEvent.sEffectIndex == 37)
            {
                float fScale = 1.0f;
                if (m_cMount == 1)
                    fScale = 1.3f;

                for (int i = 0; i < 2; i++)
                {
                    float fRand = (float)(rand() % 5);
                    const float stormScale = (((0.2f * fRand) + 1.0f) * fScale) - ((float)i * 0.4f);
                    auto* storm = new TMEffectBillBoard(109, 0, stormScale, stormScale, stormScale, 0.0f, 8, 80);
                    storm->SetColor(0xFFFFDD00);
                    storm->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                    storm->m_nFade = 0;
                    storm->m_dwLifeTime = 2000;
                    g_pCurrentScene->m_pEffectContainer->AddChild(storm);
                    storm->m_fAxisAngle = (((float)(storm->AnimationAgeAt(dwServerTime) % 1000) * WydToRadian(360)) / 1000.0f) + (float)i;
                    storm->m_vecPosition = { m_vecPosition.x + 0.5f, m_fHeight + 1.8f, m_vecPosition.y + 0.5f };

                    auto pEffect = new TMEffectBillBoard(109,
                        500,
                        ((0.2f * fRand) + 1.0f) * fScale,
                        ((0.2f * fRand) + 1.0f) * fScale,
                        ((0.2f * fRand) + 1.0f) * fScale,
                        0.0f,
                        8,
                        80);
                    pEffect->SetColor(0xFFFFDD00);
                    pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                    pEffect->m_nFade = 1;
                    pEffect->m_dwLifeTime = 2000;
                    pEffect->m_fAxisAngle = (((float)(pEffect->AnimationAgeAt(dwServerTime) % 1000) * WydToRadian(360)) / 1000.0f);
                    pEffect->m_vecPosition = { m_vecPosition.x + 0.5f, m_fHeight + 1.8f, m_vecPosition.y + 0.5f };
                    pEffect->m_pOwner = this;
                    g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
                }
                GetSoundAndPlay(105, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 38)
            {
                vecDest.y += 1.0f;
                vecStart.y += 1.0f;

                int nType = 1;
                if (m_nClass == 38)
                    nType = 2;

                auto pMagicArrow = new TMSkillMagicArrow(vecStart, vecDest, nType, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pMagicArrow);

                vecDest.y += 1.0f;
                auto pDoubleSwing = new TMSkillDoubleSwing(vecStart, vecDest, 4, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pDoubleSwing);
            }
            else if (m_stEffectEvent.sEffectIndex == 40 || m_stEffectEvent.sEffectIndex == 21)
            {
                unsigned int dwColor = 0xFF33FF66;
                if (m_stEffectEvent.sEffectLevel == 1)
                    dwColor = 0xFF66FFAA;
                if (m_stEffectEvent.sEffectLevel == 2)
                    dwColor = 0xFF113388;
                if (m_stEffectEvent.sEffectLevel == 3)
                    dwColor = 0xFFFF8800;

                auto pPoison = new TMSkillPoison(vecDest, dwColor, 10, 1, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pPoison);
            }
            else if (m_stEffectEvent.sEffectIndex == 41 || m_stEffectEvent.sEffectIndex == 43 || m_stEffectEvent.sEffectIndex == 90 || m_stEffectEvent.sEffectIndex == 54)
            {
                auto vec = vecDest;
                vec.y = (float)pScene->GroundGetMask(TMVector2(vecDest.x, vecDest.z)) * 0.1f;

                int nType = 0;
                if (m_stEffectEvent.sEffectIndex == 43)
                    nType = 1;
                if (m_stEffectEvent.sEffectIndex == 90)
                    nType = 2;
                if (m_stEffectEvent.sEffectIndex == 54)
                    nType = 3;

                auto pHaste = new TMSkillHaste(vec, nType);
                g_pCurrentScene->m_pEffectContainer->AddChild(pHaste);
            }
            else if (m_stEffectEvent.sEffectIndex == 42)
            {
                auto pPortal = new TMSkillTownPortal({ vecStart.x, vecStart.y - 1.0f, vecStart.z }, 0);
                g_pCurrentScene->m_pEffectContainer->AddChild(pPortal);
            }
            else if (m_stEffectEvent.sEffectIndex == 44)
            {
                const static unsigned int dwColor[3] = { 0xFF550088, 0xFF555500, 0xFF005500 };
                for (int i = 0; i < 3; i++)
                {
                    const TMVector3 position{ vecStart.x, vecStart.y + 1.3f, vecStart.z };
                    const float size = 0.4f - (float)i * 0.01f;
                    AddGlow(56, 800, { size, size, size }, 0.002f, dwColor[i], position);

                    const float fRand = (float)(rand() % 5) + 5.0f;
                    const float randomSize = fRand * 0.01f + 0.4f;
                    AddGlow(60, 500, { randomSize, randomSize, randomSize }, 0.0005f, 0xFF333355, position)
                        ->m_fAxisAngle = WydToRadian(180) * fRand / 3.0f;
                }

                GetSoundAndPlay(159, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 46)
            {
                auto pParticle1 = new TMEffectParticle(vecStart, 3, 15, 1.0f, 0xFFFF3300, 0, 122, 1.0f, 1, { 0.0f, 0.0f, 0.0f }, 1000);
                g_pCurrentScene->m_pEffectContainer->AddChild(pParticle1);
                auto pParticle2 = new TMEffectParticle(vecStart, 1, 15, 0.3f, 0xFFFF3300, 0, 56, 1.0f, 1, { 0.0f, 0.0f, 0.0f }, 1000);
                g_pCurrentScene->m_pEffectContainer->AddChild(pParticle2);
                auto pParticle3 = new TMEffectParticle(vecStart, 2, 15, 1.0f, 0xFF0033FF, 0, 122, 1.0f, 1, { 0.0f, 0.0f, 0.0f }, 1000);
                g_pCurrentScene->m_pEffectContainer->AddChild(pParticle3);
                auto pParticle = new TMEffectParticle(vecStart, 2, 15, 0.3f, 0xFF0033FF, 0, 56, 1.0f, 1, { 0.0f, 0.0f, 0.0f }, 1000);
                g_pCurrentScene->m_pEffectContainer->AddChild(pParticle);

                auto pLightMap = new TMShade(2, 7, 1.0f);
                pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                pLightMap->SetColor(0xFFAA3300);
                pLightMap->SetPosition({ vecStart.x, vecStart.z });
                pLightMap->m_dwLifeTime = 1500;
                g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);

                GetSoundAndPlay(36, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 48 || m_stEffectEvent.sEffectIndex == 49)
            {
                vecStart.y -= 1.0f;

                auto pJudgement = new TMSkillJudgement(vecStart, 3, 0.1f);
                g_pCurrentScene->m_pEffectContainer->AddChild(pJudgement);

                if (m_stEffectEvent.sEffectIndex == 48)
                    AddCreature(*this, 20, vecStart, vecDest, 0, m_stEffectEvent.pTarget, 4, 1, 0.4f, true, 2);
                else
                    AddCreature(*this, 20, vecStart, vecDest, 1, m_stEffectEvent.pTarget, 2, 0, 0.2f, false, 2);
            }
            else if (m_stEffectEvent.sEffectIndex == 50)
            {
                vecStart.x -= 0.5f;
                vecStart.y -= 1.0f;
                vecStart.z += 0.5f;

                for (int i = 0; i < 3; i++)
                {
                    vecStart.x = ((float)i * 0.60000002f) + vecStart.x;
                    vecStart.z = vecStart.z - ((float)i * 0.60000002f);

                    AddCreature(*this, 32, vecStart, vecDest, 2, m_stEffectEvent.pTarget, 0, 0, 2.0f, true, 4);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 51)
            {
                TMVector3 vec{ m_vecPosition.x, m_fHeight, m_vecPosition.y };
                auto pSlow = new TMSkillSlowSlash(vec, vec, 1, m_stEffectEvent.pTarget);
                g_pCurrentScene->m_pEffectContainer->AddChild(pSlow);

                GetSoundAndPlay(157, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 53)
            {
                for (int i = 0; i < 5; i++)
                {
                    int nRand = rand() % 10 + 10;
                    float fAddScale = (float)i * 0.3f;

                    const float width = (float)nRand * 0.1f + 0.6f + fAddScale;
                    auto* mpBill = AddGlow(0, 200 * i + 1200, { width, (float)nRand * 0.3f + 0.6f + fAddScale, width },
                        0.0001f, 0xFFFFFFFF, Scatter({ m_vecPosition.x, m_fHeight, m_vecPosition.y }, 0.02f));
                    Drift(*mpBill, mpBill->m_fParticleV);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 72 || m_stEffectEvent.sEffectIndex == 80)
            {
                if (m_stEffectEvent.pTarget)
                {
                    int nType = 0;
                    if (m_stEffectEvent.sEffectIndex == 80)
                        nType = 1;

                    const static unsigned int dwCol[2][2]{ 0xFFFFFFFF, 0xFFFFAA55, 0xFFFFFFFF, 0xFFFF0000 };
                    auto pCamera = g_pObjectManager->GetCamera();
                    if (pCamera->m_pFocusedObject == this)
                        pCamera->EarthQuake(1);

                    auto pLightMap = new TMShade(nType + 2, 7, 1.0f);
                    pLightMap->SetColor(dwCol[nType][1]);
                    pLightMap->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                    pLightMap->SetPosition({ m_stEffectEvent.pTarget->m_vecPosition.x, m_stEffectEvent.pTarget->m_vecPosition.y });
                    pLightMap->m_dwLifeTime = 800;
                    g_pCurrentScene->m_pEffectContainer->AddChild(pLightMap);

                    for (int i = 0; i < 2; i++)
                    {
                        const float size = (float)i * 0.2f + 1.0f;
                        AddGlow(4 * nType + 56, 700, { size, size, size }, (float)nType * 0.005f + 0.001f, dwCol[nType][i],
                            { m_stEffectEvent.pTarget->m_vecPosition.x, m_stEffectEvent.pTarget->m_fHeight + 1.0f,
                                m_stEffectEvent.pTarget->m_vecPosition.y });
                    }
                    GetSoundAndPlay(11 * nType + 160, 0, 0);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 74)
            {
                for (int i = 0; i < 5; i++)
                {
                    const float width = (float)i * 0.7f + 1.0f;
                    AddGlow(56, 200 * i + 500, { width, (float)i * 0.5f + 1.0f, width }, 0.0f, 0xFF55AAFF,
                        { vecStart.x, (float)i * 0.3f + vecStart.y - 0.5f, vecStart.z });
                }
                GetSoundAndPlay(174, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 76)
            {
                const static unsigned int dwColor[5]{ 0xFF99BBFF, 0xFF00FFAA, 0xFFFFAA00, 0xFF880088, 0xFFCC8888 };

                for (int i = 0; i < 5; i++)
                {
                    TMEffectMesh* pImmunity = new TMEffectMesh(12, dwColor[i], 0.0f, 1);
                    pImmunity->m_nTextureIndex = 0;
                    pImmunity->m_vecPosition = m_vecSkinPos;
                    pImmunity->m_vecPosition.y += 1.1f;
                    pImmunity->m_dwLifeTime = 50 * i + 1300;
                    pImmunity->m_fScaleH = 1.0f;
                    pImmunity->m_fScaleV = 1.0f;
                    g_pCurrentScene->m_pEffectContainer->AddChild(pImmunity);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 77)
            {
                for (int i = 0; i < 5; i++)
                {
                    const TMVector3 position{ m_vecPosition.x, m_fHeight + 0.2f + (float)i * 0.2f, m_vecPosition.y };
                    const float size = 0.2f - (float)i * 0.01f;
                    AddGlow(101, 100 * i + 500, { 0.12f - (float)i * 0.01f, size, size }, 0.002f, 0xFF5500FF, position, 8);

                    const float fRand = (float)(rand() % 5);
                    const float randomSize = fRand * 0.01f + 0.1f;
                    AddGlow(101, 100 * i + 500, { randomSize, randomSize, randomSize }, 0.0005f, 0xFFFFFFFF, position, 8)
                        ->m_fAxisAngle = WydToRadian(180) * fRand / 3.0f;
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 79)
            {
                for (int i = 0; i < 6; i++)
                    AddGlow(56, 50 * i + 800, { 2.0f, (float)i * 0.2f + 1.0f, 2.0f }, 0.0f, 0xFFFFFFFF,
                        { vecStart.x, vecStart.y + 0.2f, vecStart.z });
            }
            else if (m_stEffectEvent.sEffectIndex == 86)
            {
                auto pLevelUp = new TMEffectLevelUp({ m_vecPosition.x, m_fHeight, m_vecPosition.y }, 1);
                g_pCurrentScene->m_pEffectContainer->AddChild(pLevelUp);

                GetSoundAndPlay(37, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 87)
            {
                auto pSpChange = new TMSkillSpChange({ m_vecPosition.x, m_fHeight, m_vecPosition.y }, 0, this);
                g_pCurrentScene->m_pEffectContainer->AddChild(pSpChange);
            }
            else if (m_stEffectEvent.sEffectIndex == 88 && m_pSkinMesh)
            {
                if (m_stEffectEvent.pTarget)
                {
                    const auto* mount = m_cMount > 0 ? m_pMount : nullptr;
                    const int clip = mount ? mount->m_nAniIndex : afterimage_clip::Body(
                        g_MobAniTable, MeshManager::m_sAnimationArray, m_nSkinMeshType, m_nWeaponTypeIndex, (int)m_eMotion);
                    const auto frameInterval = mount ? mount->m_dwFPS : m_pSkinMesh->m_dwFPS;

                    for (int i = 0; i < 5; i++)
                    {
                        bool bExpand = false;
                        if (m_nClass == 4 || m_nClass == 8)
                            bExpand = true;

                        auto pEffect = new TMEffectSkinMesh(m_nSkinMeshType, { m_vecPosition.x, m_fHeight, m_vecPosition.y },
                            { m_stEffectEvent.pTarget->m_vecPosition.x, m_stEffectEvent.pTarget->m_fHeight,m_stEffectEvent.pTarget->m_vecPosition.y },
                            0, nullptr);

                        pEffect->m_fScale = m_fScale;
                        if (mount)
                        {
                            bExpand = false;
                            memcpy(&pEffect->m_stLookInfo, &m_stMountLook, sizeof(pEffect->m_stLookInfo));
                            pEffect->m_nSkinMeshType = m_nMountSkinMeshType;
                        }
                        else
                        {
                            memcpy(
                                &pEffect->m_stLookInfo,
                                &m_stLookInfo,
                                sizeof(pEffect->m_stLookInfo));
                        }

                        pEffect->m_nFade = 1;
                        pEffect->m_StartColor.r = 0.5f;
                        pEffect->m_StartColor.g = 0.3f;
                        pEffect->m_StartColor.b = 0.2f;
                        pEffect->InitObject(bExpand);
                        pEffect->m_dwStartTime = dwServerTime;
                        pEffect->m_dwLifeTime = 200 * i + 100;
                        pEffect->InitPosition(m_vecPosition.x, m_fHeight + 0.1f, m_vecPosition.y);
                        pEffect->m_fStartAngle = m_fAngle;
                        pEffect->m_fAngle = pEffect->m_fStartAngle;
                        pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                        if (pEffect->m_pSkinMesh)
                        {
                            pEffect->m_pSkinMesh->SetAnimation(clip);
                            pEffect->m_pSkinMesh->m_dwFPS = frameInterval;
                        }
                        pEffect->m_nMotionType = 6;
                        g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
                    }

                    GetSoundAndPlay(160, 0, 0);
                }
            }
            else if (m_stEffectEvent.sEffectIndex == 89 && m_pSkinMesh)
            {
                for (int i = 0; i < 5; i++)
                    AddTrail(*this, dwServerTime + 100 * i, 50 * i + 400);
            }
            else if (m_stEffectEvent.sEffectIndex == 91)
            {
                GetSoundAndPlay(169, 0, 0);
            }
            else if (m_stEffectEvent.sEffectIndex == 95)
            {
                vecDest.y += 1.2f;
                auto vecTempDest = vecDest;
                int nCount = 3;
                if (m_stEffectEvent.pTarget)
                {
                    vecTempDest = { m_stEffectEvent.pTarget->m_vecPosition.x,
                        (float)(m_stEffectEvent.pTarget->m_fScale / 1.5f)
                        + m_stEffectEvent.pTarget->m_fHeight,
                        m_stEffectEvent.pTarget->m_vecPosition.y };

                    nCount += m_stScore.Mastery[3] / 80;
                    if (nCount < 3)
                        nCount = 3;
                    if (nCount > 6)
                        nCount = 6;
                }

                auto vecTempStart = vecStart;
                int nColor = 0;

                for (int i = 0; i < nCount; i++)
                {
                    // Preserve the random sequence for subsequent effects.
                    (void)rand();
                    if (i > 1)
                        nColor = i + 3;

                    vecTempStart.x = (vecTempStart.x - 0.1f) + ((m_fScale * 1.0f) * (sinf((((float)i / 6.0f) * WydToRadian(180)) * 2.0f)));
                    vecTempStart.z = (vecTempStart.z - 0.1f) + ((m_fScale * 1.0f) * (cosf((((float)i / 6.0f) * WydToRadian(180)) * 2.0f)));
                    vecTempStart.y = m_fHeight + m_fScale;

                    unsigned int BillColor = 0x00777777;
                    switch (nColor)
                    {
                    case 8:
                        BillColor = 0x00883333;
                        break;
                    case 7:
                        BillColor = 0x00884388;
                        break;
                    case 6:
                        BillColor = 0x00338843;
                        break;
                    case 5:
                        BillColor = 0x00222288;
                        break;
                    }

                    AddGlow(56, 100 * i + 400, { 1.0f, 1.0f, 1.0f }, 0.0f, BillColor, vecTempStart)->m_nFade = 2;

                    auto pArrow = new TMArrow(vecTempStart, vecTempDest, m_stEffectEvent.sEffectLevel, 151, 0, nColor, 0,
                        m_stEffectEvent.critical);
                    pArrow->m_dwStartTime += 100 * i;
                    g_pCurrentScene->m_pEffectContainer->AddChild(pArrow);
                }
            }
            else if (m_stEffectEvent.sEffectIndex >= 151 && m_stEffectEvent.sEffectIndex <= 153 ||
                m_stEffectEvent.sEffectIndex == 104 || m_stEffectEvent.sEffectIndex == 105)
            {
                vecStart.y = ((float)(TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) * 0.69999999f) + m_fHeight;
                if (m_nSkinMeshType == 8)
                    vecStart.y = (float)(1.0f * m_fScale) + vecStart.y;

                vecDest.y += 1.2f;
                auto vecTempDest = vecDest;
                if (m_stEffectEvent.pTarget)
                {
                    vecTempDest = { m_stEffectEvent.pTarget->m_vecPosition.x,
                        (float)(m_stEffectEvent.pTarget->m_fScale / 2.5f) + m_stEffectEvent.pTarget->m_fHeight,
                        m_stEffectEvent.pTarget->m_vecPosition.y };
                }

                ++m_nDoubleCount;

                if (m_cSoul == 1 && m_pSoul[0] && m_cDie != 1 && !m_cShadow)
                {
                    auto pArrow = new TMArrow(m_pSoul[0]->m_vecPosition, vecTempDest, m_stEffectEvent.sEffectLevel,
                        10000, m_cAvatar, 0, m_nAttackDestID, m_stEffectEvent.critical);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pArrow);
                }
                if (m_stEffectEvent.sEffectIndex == 105 && m_stEffectEvent.sEffectLevel == 2)
                {
                    auto pSwing = new TMSkillDoubleSwing(vecStart, vecTempDest, 3, m_stEffectEvent.pTarget);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pSwing);
                    *m_stEffectEvent.deadline += m_bDoubleAttack == 1 ?
                        attack_visual::DoubleHitGapMs : 700;
                }
                else
                {
                    // Item 1010 in this archer's own left hand (CheckWeapon keeps it
                    // for every actor) selects arrow level 99. Keep the event's
                    // level unchanged for the double-attack re-fire.
                    int nArrowLevel = m_stEffectEvent.sEffectLevel;
                    if (m_sLeftIndex == 1010)
                        nArrowLevel = 99;

                    auto pArrow = new TMArrow(vecStart, vecTempDest, nArrowLevel, m_stEffectEvent.sEffectIndex,
                        m_cAvatar, m_stSancInfo.Legend7, m_nAttackDestID, m_stEffectEvent.critical);
                    g_pCurrentScene->m_pEffectContainer->AddChild(pArrow);
                    *m_stEffectEvent.deadline += m_bDoubleAttack == 1 ?
                        attack_visual::DoubleHitGapMs : 500;
                }
            }
        }
        if ((m_stEffectEvent.sEffectIndex < 151 || m_stEffectEvent.sEffectIndex > 153) &&
            m_stEffectEvent.sEffectIndex != 104 && m_stEffectEvent.sEffectIndex != 105 ||
            !m_bDoubleAttack || m_nDoubleCount >= 2)
        {
            m_stEffectEvent = {};
            m_nDoubleCount = 0;
        }

}


void TMHuman::FrameMoveEffect_AvatarTrans()
{
    if (m_c8thSkill == 1)
    {
        if (!g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)
            return;

        for (int i = 0; i < 4; ++i)
        {
            TMVector3 vecPos{ m_vecPosition.x, ((float)i * 0.5f) + m_fHeight, m_vecPosition.y };

            auto pAvaTrans1 = new TMArrow(vecPos, vecPos, 0, 10002, 0, 0, 0);
            if (!pAvaTrans1)
                break;

            pAvaTrans1->m_dwStartTime += 150 * i;

            g_pCurrentScene->m_pEffectContainer->AddChild(pAvaTrans1);
        }
    }
    else if (m_c8thSkill == 2)
    {
        for (int i = 0; i < 15; ++i)
        {
            auto pCrArmor = new TMEffectMesh(2838, 0x33555555, m_fAngle, 3);
            if (!pCrArmor)
                break;

            pCrArmor->m_nTextureIndex = 413;
            pCrArmor->m_dwLifeTime = 30 * i + 1000;
            pCrArmor->m_dwCycleTime = 1000 - 30 * i;

            if (m_cMount == 1)
                pCrArmor->m_vecPosition = { m_vecSkinPos.x, (((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f) + m_vecSkinPos.y) - 0.30000001f, m_vecSkinPos.z };
            else
                pCrArmor->m_vecPosition = { m_vecPosition.x, (((TMHuman::m_vecPickSize[m_nSkinMeshType].y * m_fScale) / 2.0f) + m_fHeight) + 0.30000001f, m_vecPosition.y };

            pCrArmor->m_fScaleH = ((float)i * 0.30000001f) + 1.0f;
            pCrArmor->m_fScaleV = ((float)i * 0.30000001f) + 1.0f;
            pCrArmor->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            pCrArmor->m_cShine = 1;
            g_pCurrentScene->m_pEffectContainer->AddChild(pCrArmor);
        }
    }
    else if (m_c8thSkill == 3)
    {
        for (int i = 0; i < 3; ++i)
        {
            auto pFreeze = new TMSkillFreezeBlade({ m_stEffectEvent.vecTo.x, m_stEffectEvent.vecTo.y, m_stEffectEvent.vecTo.z }, 1, 0, 1);
            if (!pFreeze)
                return;

            g_pCurrentScene->m_pEffectContainer->AddChild(pFreeze);
            pFreeze->m_dwLifeTime = 500 * i + 1000;
        }

        auto pFreeze = new TMSkillFreezeBlade({ m_stEffectEvent.vecTo.x, m_stEffectEvent.vecTo.y, m_stEffectEvent.vecTo.z }, 1, 0, 1);
        if (pFreeze != nullptr)
        {
            g_pCurrentScene->m_pEffectContainer->AddChild(pFreeze);
            pFreeze->m_dwLifeTime = 1500;
        }
    }
}

void TMHuman::FrameMoveEffect_AvatarFoema()
{
    if (m_c8thSkill == 1)
    {
        AddAvatarGhost(*this, 0.3f, 1400, 2.0f, 0.0f, ECHAR_MOTION::ECMOTION_LEVELUP, m_pSkinMesh ? m_pSkinMesh->m_dwFPS : 80);
        auto* mpBill = AddGlow(0, 1300, { 7.0f, 7.0f, 7.0f }, 0.0001f, 0xFFFFFFFF,
            { m_vecPosition.x, m_fHeight + 1.0f, m_vecPosition.y });
        Drift(*mpBill, 0.05f, 2);
        mpBill->m_bStickGround = 1;
        mpBill->m_fParticleH = 0.05f;
    }
    else if (m_c8thSkill == 2)
    {
        for (int i = 0; i < 3; ++i)
        {
            TMVector3 vecDest{ m_stEffectEvent.vecTo.x, m_stEffectEvent.vecTo.y + 2.5f, m_stEffectEvent.vecTo.z };

            const float size = (float)i * 1.5f + 2.0f;
            AddGlow(33, 1000, { size, size, size }, 0.0f, 0xFFFFFFFF, { vecDest.x, vecDest.y - 0.5f, vecDest.z },
                9, 110)->m_nFade = 0;

            const float width = (float)i + 4.0f;
            auto* pEffect2 = AddGlow(0, 1500, { width, (float)i * 2.0f + 4.0f, width }, 0.0001f, 0xFFFF5555,
                { m_vecPosition.x, m_fHeight + 2.0f, m_vecPosition.y });
            Drift(*pEffect2, 0.08f);
            pEffect2->m_bStickGround = 1;
            pEffect2->m_fParticleH = 0.08f;

            auto pEffect3 = new TMEffectBillBoard2(8, 1500, 0.00050000002f, 0.00050000002f, 0.00050000002f, 0.0049999999f, 0);

            if (pEffect3 == nullptr)
                break;

            pEffect3->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            pEffect3->m_vecPosition = vecDest;
            pEffect3->m_vecPosition.y -= (2.0f - ((float)i * 0.1f));
            pEffect3->SetColor(0xFFFF5555);
            g_pCurrentScene->m_pEffectContainer->AddChild(pEffect3);
        }
    }
    else if (m_c8thSkill == 3)
    {
        for (int j = 0; j < 8; ++j)
        {
            const float width = (float)j * 0.5f + 1.5f;
            auto* pEffect1 = AddGlow(56, 100 * j + 1000, { width, (float)j * 0.4f + 1.5f, width }, 0.0f, 0xFFFF3300,
                { m_vecPosition.x, m_fHeight + 5.0f - (float)j * 0.9f, m_vecPosition.y });
            Drift(*pEffect1, (float)j * 2.0f + 1.0f, 9);
            pEffect1->m_bStickGround = 1;
            pEffect1->m_fParticleH = pEffect1->m_fParticleV;

            auto* pEffect2 = AddGlow(0, 1000, { 5.0f, 5.0f, 5.0f }, 0.0001f, 0xFFFF0000,
                { m_vecPosition.x, m_fHeight + 2.0f, m_vecPosition.y });
            Drift(*pEffect2, 5.0f);
            pEffect2->m_fParticleH = 5.0f;
        }
    }
}

void TMHuman::FrameMoveEffect_AvatarBMaster()
{
    if (m_c8thSkill == 1)
    {
        for (int i = 0; i < 10; ++i)
        {
            auto pJudgement = new TMSkillJudgement({ m_vecPosition.x, (m_fHeight - 2.0f) + ((float)i * 0.5f), m_vecPosition.y }, 7, (float)i * 0.1f);
            if (!pJudgement)
                break;
            g_pCurrentScene->m_pEffectContainer->AddChild(pJudgement);
        }
    }
    else if (m_c8thSkill == 2)
    {
        for (int i = 0; i < 5; ++i)
        {
            auto pJudgement = new TMSkillJudgement({ m_vecPosition.x, (m_fHeight + 0.5f) - ((float)i * 0.1f), m_vecPosition.y }, 8, (float)i * 0.40000001f);
            if (!pJudgement)
                break;
            g_pCurrentScene->m_pEffectContainer->AddChild(pJudgement);

            const float width = (float)i * 1.7f + 0.3f;
            auto* pEffect = AddGlow(56, 2300, { width, (float)i * 0.5f + 0.3f, width }, 0.0f, 0x33555555,
                { m_vecPosition.x, m_fHeight - 0.5f + (float)i * 0.7f, m_vecPosition.y });
            Drift(*pEffect, (float)i + 1.0f, 9);
            pEffect->m_bStickGround = 1;
            pEffect->m_fParticleH = pEffect->m_fParticleV;
        }
    }
    else if (m_c8thSkill == 3 && m_pSkinMesh)
    {
        for (int i = 0; i < 6; ++i)
            AddAvatarGhost(*this, (float)i * 0.8f + 0.3f, 300 * i + 100, 1.9f, (float)i * 1.5f, ECHAR_MOTION::ECMOTION_ATTACK01,
                afterimage_clip::FrameInterval(m_pSkinMesh->m_dwFPS, 4u * i))->m_nMotionType = 12;
    }
}

void TMHuman::FrameMoveEffect_AvatarHunter()
{
    if (m_c8thSkill == 1)
    {
        for (int i = 0; i < 2; ++i)
        {
            const float height = m_fHeight - 3.0f - static_cast<float>(i) * 1.5f;
            auto pSoul = new TMEffectMeshRotate({ m_vecPosition.x, height, m_vecPosition.y }, 2, this, 1, 0);
            if (!pSoul)
                break;

            if (m_cMount == 1)
            {
                pSoul->m_vecPosition.x = m_vecSkinPos.x;
                pSoul->m_vecPosition.z = m_vecSkinPos.z;
            }

            pSoul->m_dwLifeTime = 1000 - 100 * i;
            pSoul->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
            pSoul->m_fScale = 6.5f;
            pSoul->SetColor(0xFF5555AA);
            g_pCurrentScene->m_pEffectContainer->AddChild(pSoul);
        }
    }
    else if (m_c8thSkill == 2)
    {
        for (int i = 0; i < 3; ++i)
        {
            auto pSpChange = new TMSkillSpChange({ m_vecPosition.x, ((float)i * 0.69999999f) + m_fHeight, m_vecPosition.y }, 1, this);
            if (!pSpChange)
                break;

            pSpChange->m_dwLifeTime = 300 * i + 700;
            g_pCurrentScene->m_pEffectContainer->AddChild(pSpChange);
        }
    }
    else if (m_c8thSkill == 3)
    {
        for (int i = 0; i < 7; ++i)
        {
            TMVector3 vecPos{ m_vecPosition.x, (m_fHeight + 0.5f) + ((float)i * 0.30000001f), m_vecPosition.y };

            auto pEffect = new TMArrow(vecPos, vecPos, m_stEffectEvent.sEffectLevel, 10003, 0, 0, 0);
            if (!pEffect)
                break;

            pEffect->m_dwStartTime += 100 * i;
            g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
        }
    }
}

void TMHuman::SetHandEffect(int nHandEffect)
{
    if (m_dwDelayDel)
        return;

    m_nHandEffect = nHandEffect;
    if (!m_pSkinMesh)
        return;
    for (int hand = 0; hand < 2; ++hand)
        if (auto* swing = m_pSkinMesh->m_pSwingEffect[hand])
            swing->m_nHandEffect = m_bSwordShadow[hand] == 1 ? m_nHandEffect : 0;
}

int TMHuman::StartKhepraDieEffect()
{
    if (!g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
        return 0;

    // The portal pointer is borrowed from a ground object container; its
    // owner must clear it when field streaming deletes that container.
    auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
    if (!pScene->m_pKhepraPortalEff1)
        return 0;

    float PtX = pScene->m_pKhepraPortalEff1->m_vecPosition.x;
    float PtY = -4.73f;
    float PtZ = pScene->m_pKhepraPortalEff1->m_vecPosition.z;
    float MyX = m_vecPosition.x;
    float MyY = m_fHeight + 1.5f;
    float MyZ = m_vecPosition.y;
    pScene->m_pKhepraPortalEff1->m_nAnimationType = 2;

    for (const auto& position : { TMVector3{ PtX - 0.8f, PtY, PtZ - 0.3f }, TMVector3{ PtX + 0.8f, PtY, PtZ + 0.3f },
        TMVector3{ PtX, PtY + 0.8f, PtZ } })
    {
        auto* pEffect = AddGlow(423, 0, { 4.0f, 4.0f, 2.7f }, 0.0f, 0x88FFFFFF, position);
        pEffect->m_nAnimationType = 3;
        pEffect->SetLifeTime(3800);
    }

    auto pThunder1 = new TMSkillThunderBolt({ MyX, MyY, MyZ }, 5);
    pScene->m_pEffectContainer->AddChild(pThunder1);

    for (const float offset : { 0.0f, -0.3f, 0.3f })
        pScene->m_pEffectContainer->AddChild(new TMEffectDust({ MyX + offset, MyY, MyZ + offset }, 50.0f, 0));

    if (pScene->m_pMyHuman &&
        map_region::IsKefraHall(map_region::CellOf(pScene->m_pMyHuman->m_vecPosition)))
    {
        auto pGround = pScene->m_pGround;
        if (pGround)
        {
            pGround->m_dwEffStart = g_pTimerManager->GetServerTime() - 100;
            pGround->m_vecEffset = { MyX, MyZ };
        }
    }

    auto pJudgement = new TMSkillJudgement({ MyX, MyY - 2.0f, MyZ }, 5, 0.1f);
    pScene->m_pEffectContainer->AddChild(pJudgement);

    pScene->m_dwKhepraDieTime = g_pTimerManager->GetServerTime();
    pScene->m_nKhepraDieFlag = 1;
    return 1;
}

void TMHuman::RenderEffect_RudolphCostume(unsigned int dwServerTime)
{
    if (DustDue(dwServerTime, 800))
        AddGlow(56, 200, { 0.1f, 0.1f, 0.1f }, 0.0f, 0xFFFF5500, m_vecTempPos[10])->m_nFade = 0;
}

void TMHuman::RenderEffect_Khepra(unsigned int dwServerTime)
{
    for (unsigned int emission = m_monsterEmission.Steps(dwServerTime, m_bVisible == 1); emission; --emission)
    {
        if (m_pCancelation && !m_cCancel)
        {
            m_cCancel = 1;
            m_pCancelation->m_dwVisibleTime = 3000;
            m_pCancelation->m_fVectorH = (float)-(rand() % 50) / 100.0f;
            m_pCancelation->SetColor(0xFFFFFFFF);
        }

        const float nRand = (float)(rand() % 5);
        Drift(*AddGlow(0, 1500, { nRand * 0.4f + 0.2f, nRand * 0.7f + 0.9f, nRand * 0.5f + 0.5f }, 0.0001f, 0xFFFF7777,
            Scatter(m_vecTempPos[0], 0.02f, 40, 5)), -3.0f);
    }
}

// Offset of the particles around both Beriel forms.
static TMVector3 BerielOffset(const TMVector3& bone) { return Scatter(bone, 0.02f, 6, 3, 40, 20); }

void TMHuman::RenderEffect_LegendBerielKeeper(unsigned int dwServerTime)
{
    for (unsigned int emission = m_monsterEmission.Steps(dwServerTime, m_bVisible == 1); emission; --emission)
    {
        if (DustDue(dwServerTime, 100))
            for (int bone = 8; bone <= 9; ++bone)
                AddGlow(56, 500, { 0.1f, 0.1f, 0.1f }, 0.0f, 0xFF0088FF, m_vecTempPos[bone])->m_nFade = 0;

        const float nRand = (float)(rand() % 20);
        Drift(*AddGlow(0, 1500, { nRand * 0.01f + 0.02f, nRand * 0.1f + 0.02f, nRand * 0.01f + 0.06f }, 0.0001f, 0xFFAAAAFF,
            BerielOffset(m_vecTempPos[10])), -0.5f);
    }
}

void TMHuman::RenderEffect_LegendBeriel(unsigned int dwServerTime)
{
    for (unsigned int emission = m_monsterEmission.Steps(dwServerTime, m_bVisible == 1); emission; --emission)
    {
        const TMVector3 chest{ m_vecTempPos[8].x, m_vecTempPos[8].y + 0.6f, m_vecTempPos[8].z };
        float nRand = (float)(rand() % 20);
        Drift(*AddGlow(0, 500, { 0.4f, nRand * 0.1f + 0.004f, nRand * 0.01f }, 0.0001f, 0xFFAAAACC, BerielOffset(chest)), 0.9f);

        nRand = (float)(rand() % 20);
        Drift(*AddGlow(0, 500, { 0.3f, nRand * 0.1f + 0.003f, nRand * 0.01f + 0.09f }, 0.0001f, 0xFF9999AA,
            BerielOffset(chest)), 0.5f);

        Drift(*AddGlow(0, 500, { 1.5f, 1.5f, 0.45f }, 0.0001f, 0xFF1111AA, BerielOffset(chest)), 0.5f);

        for (int bone = 9; bone <= 10; ++bone)
        {
            nRand = (float)(rand() % 20);
            Drift(*AddGlow(0, 700, { nRand * 0.01f + 0.1f, nRand * 0.1f + 0.001f, nRand * 0.01f + 0.03f }, 0.0001f, 0xFFFFAAAA,
                BerielOffset(m_vecTempPos[bone])), -0.5f);
        }
    }
}

void TMHuman::RenderEffect_Pig_Wolf(unsigned int dwServerTime, effect_emission::Clock& emissionClock)
{
    for (unsigned int emission = emissionClock.Steps(dwServerTime, m_bVisible == 1); emission; --emission)
    {
        const float nRand = (float)(rand() % 5);
        Drift(*AddGlow(0, 1500, { nRand * 0.01f + 0.01f, nRand * 0.03f + 0.01f, nRand * 0.01f + 0.01f }, 0.0001f,
            m_nClass == 27 ? 0xFFFFDD88 : 0xFFFFFFCC, Scatter(m_vecTempPos[0], 0.02f)), -1.0f);
    }
}

void TMHuman::RenderEffect_DungeonBear(unsigned int dwServerTime)
{
    if (!DustDue(dwServerTime, 1000))
        return;

    for (int i = 0; i < 6; ++i)
    {
        const float size = (float)(rand() % 5) * 0.1f + 0.2f * m_fScale;
        auto* pEffect = AddGlow(0, 400 * i + 1500, { size, size, size }, 0.001f, 0xFF00FF00,
            i % 2 ? m_vecTempPos[0] : TMVector3{ m_vecPosition.x, m_fHeight + 1.0f, m_vecPosition.y });
        pEffect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
        pEffect->m_fParticleV = -1.0f;
    }
}

void TMHuman::RenderEffect_Hydra(unsigned int dwServerTime)
{
    const float fps = g_pDevice->m_fFPS;
    const unsigned int interval = fps < 10.0f ? 1000 : fps < 20.0f ? 600 : fps < 30.0f ? 300 : 100;
    if (DustDue(dwServerTime, interval))
        for (int i = 0; i < 2; ++i)
            AddDust(m_vecTempPos[i], 0xFF33FF66, 400 * i + 1500);
}

void TMHuman::RenderEffect_DarkNightZombieTroll(unsigned int dwServerTime)
{
    if ((dwServerTime - m_dwLiquidTime) > 1000)
    {
        constexpr int textureIndex = 89;

        for (int i = 0; i < 2; ++i)
        {
            int nRand = rand() % 3;

            auto pEffect = new TMEffectBillBoard(
                textureIndex,
                600 * i + 2400,
                ((float)nRand * 0.1f) + (1.2f * m_fScale),
                (1.0f * m_fScale) + 0.30000001f,
                ((float)nRand * 0.1f) + (1.2f * m_fScale),
                0.00050000002f,
                1,
                80);

            if (pEffect != nullptr)
            {
                pEffect->m_vecPosition = TMVector3{
                    (((float)i * 0.30000001f) * (float)nRand) + m_vecPosition.x,
                    ((1.6f * m_fScale) + m_fHeight) - (((float)i * 0.30000001f) * (float)nRand),
                    (((float)i * 0.30000001f) * (float)nRand) + m_vecPosition.y };

                pEffect->m_vecStartPos = pEffect->m_vecPosition;
                pEffect->m_nParticleType = 1;
                pEffect->m_fParticleV = -2.0f;
                g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
            }
        }

        int nRand = rand() % 3;
        auto pCrater = new TMShade(2, textureIndex, 1.0f);
        if (pCrater != nullptr)
        {
            pCrater->m_bFI = 0;
            pCrater->m_dwLifeTime = 3000;
            pCrater->m_fAngle = ((float)nRand * 3.1415927f) / 6.0f;
            pCrater->SetColor(0xCCCCCCCC);

            TMVector2 vec
            {
                ((cosf(m_fAngle - 3.1415927f) * 0.5f) + m_vecPosition.x) + ((float)nRand * 0.2f),
                (m_vecPosition.y - (sinf(m_fAngle - 3.1415927f) * 0.5f)) + ((float)nRand * 0.2f)
            };

            pCrater->SetPosition(vec);
            g_pCurrentScene->m_pShadeContainer->AddChild(pCrater);
        }
        m_dwLiquidTime = dwServerTime;
    }
}

void TMHuman::RenderEffect_DarkElf(unsigned int dwServerTime)
{
    const int nBase = m_nClass == 38 ? 2 : 1;
    if (DustDue(dwServerTime, 100))
        for (int i = 0; i < 2; ++i)
            AddDust(m_vecTempPos[i + nBase], 0xFFFF6666, 400 * i + 1500);
}

void TMHuman::RenderEffect_Minotauros(unsigned int dwServerTime)
{
    if (DustDue(dwServerTime, 300))
        AddDust(m_vecTempPos[0], 0xFFAAAAAA, 2500, 0.005f * m_fScale);
}

void TMHuman::RenderEffect_EmeraldDragon(unsigned int dwServerTime)
{
    if (DustDue(dwServerTime, 300))
        AddDust(m_vecTempPos[0], 0xFFAAAAAA, 2500, 0.1f * m_fScale);

    for (int i = 1; i <= 2; ++i)
        Follow(m_pEyeFire2[i], m_vecTempPos[i + 7]);
}

void TMHuman::RenderEffect_BoneDragon(unsigned int dwServerTime, unsigned int& lastEffectTime)
{
    if (dwServerTime - lastEffectTime <= 300)
        return;
    for (int i = 1; i < 8; ++i)
        AddDust(m_vecTempPos[i], 0xFF00AA66, 2500, 1.5f * m_fScale);
    lastEffectTime = dwServerTime;
}

void TMHuman::RenderEffect_Golem(unsigned int dwServerTime)
{
    if (m_stLookInfo.FaceMesh == 2)
    {
        for (int i = 0; i < 6; ++i)
            Follow(m_pEyeFire[i], m_vecTempPos[i], 0.5f * m_fScale);
    }
    // Both 7.48 builds leave the emitter for every other skin of mesh 1.
    else if (m_stLookInfo.FaceMesh == 1 && !m_stLookInfo.FaceSkin && DustDue(dwServerTime, 500))
    {
        for (int i = 0; i < 6; ++i)
        {
            auto pEffect = new TMEffectBillBoard(119, 3000, m_fScale + 0.1f, m_fScale + 0.3f, m_fScale + 0.1f, 0.0001f, 1, 80);
            pEffect->m_nFade = 3;
            pEffect->m_vecStartPos = pEffect->m_vecPosition = m_vecTempPos[i];
            g_pCurrentScene->m_pEffectContainer->AddChild(pEffect);
        }
    }
}

void TMHuman::RenderEffect_Skull()
{
    static const int nPosIndex[7]{ 8, 9, 1, 6, 7, 2, 3 };

    for (int i = 0; i < 7; ++i)
        Follow(m_pEyeFire[i], m_vecTempPos[nPosIndex[i]], i >= 5 ? m_fScale * 0.3f : i >= 3 ? m_fScale * 0.1f : 0.0f);
}
