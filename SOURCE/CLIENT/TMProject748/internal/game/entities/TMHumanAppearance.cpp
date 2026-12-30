#include "pch.h"
#include "../../application/MountHealthContract.h"
#include "../../application/EquipmentAppearanceContract.h"
#include "../../application/NativeCostumeSlot.h"
#include "../../application/LegacyMountLook.h"
#include "../../application/WeaponStance.h"
#include "../../ui/CapePresentation748.h"
#include "../../wire/CorruptedCrystalAppearance.h"
#include "TMHuman.h"
#include "TMGlobal.h"
#include "../../render/mesh/CostumeSelection.h"
#include "WeaponPoseRefresh.h"
#include "MonsterVisualScale.h"
#include "EntitySafetyPolicy.h"
#include "SControl.h"
#include "TMScene.h"
#include "TMEffectSkinMesh.h"
#include "TMEffectSWSwing.h"
#include "ObjectManager.h"
#include "TMMesh.h"
#include "TMFieldScene.h"
#include "TMLog.h"

namespace
{
    // Members of one equipment slot. The hands cross: slot 6 is the left hand.
    struct GearPart
    {
        short HUMAN_LOOKINFO::* mesh;
        short HUMAN_LOOKINFO::* skin;
        unsigned char SANC_INFO::* grade;
        unsigned char SANC_INFO::* legend;
    };
    constexpr GearPart kGearParts[8] = {
        { &HUMAN_LOOKINFO::FaceMesh, &HUMAN_LOOKINFO::FaceSkin, &SANC_INFO::Sanc0, &SANC_INFO::Legend0 },
        { &HUMAN_LOOKINFO::HelmMesh, &HUMAN_LOOKINFO::HelmSkin, &SANC_INFO::Sanc1, &SANC_INFO::Legend1 },
        { &HUMAN_LOOKINFO::CoatMesh, &HUMAN_LOOKINFO::CoatSkin, &SANC_INFO::Sanc2, &SANC_INFO::Legend2 },
        { &HUMAN_LOOKINFO::PantsMesh, &HUMAN_LOOKINFO::PantsSkin, &SANC_INFO::Sanc3, &SANC_INFO::Legend3 },
        { &HUMAN_LOOKINFO::GlovesMesh, &HUMAN_LOOKINFO::GlovesSkin, &SANC_INFO::Sanc4, &SANC_INFO::Legend4 },
        { &HUMAN_LOOKINFO::BootsMesh, &HUMAN_LOOKINFO::BootsSkin, &SANC_INFO::Sanc5, &SANC_INFO::Legend5 },
        { &HUMAN_LOOKINFO::LeftMesh, &HUMAN_LOOKINFO::LeftSkin, &SANC_INFO::Sanc7, &SANC_INFO::Legend7 },
        { &HUMAN_LOOKINFO::RightMesh, &HUMAN_LOOKINFO::RightSkin, &SANC_INFO::Sanc6, &SANC_INFO::Legend6 },
    };

    // Models of the eight visible slots. A circlet hides the helmet.
    void WearGear(HUMAN_LOOKINFO& look, const short (&items)[8])
    {
        for (int slot = 0; slot < 8; ++slot)
        {
            const bool hidden = slot == 1 && human_equipment::IsCirclet(items[slot]);
            look.*kGearParts[slot].mesh = hidden ? 0 : g_pItemList[items[slot]].nIndexMesh;
            look.*kGearParts[slot].skin = hidden ? 0 : g_pItemList[items[slot]].nIndexTexture;
        }
    }
}

void TMHuman::SetRace(short sIndex)
{
    if (m_dwDelayDel != 0)
        return;

    if (corrupted_crystal::IsFace(m_dwID, sIndex))
    {
        m_nClass = corrupted_crystal::MonsterClass;
        m_nSkinMeshType = corrupted_crystal::SkinType;
        m_nCrystalCrackStage = corrupted_crystal::CrackStage(m_stScore.CurHP, m_stScore.MaxHP);
        m_fScale = corrupted_crystal::Scale(sIndex);
        return;
    }

    STRUCT_ITEM item{};
    item.sIndex = sIndex;
    m_nClass = BASE_GetItemAbility(&item, 18);
    m_nSkinMeshType = BASE_DefineSkinMeshType(m_nClass);

    if(sIndex == 25)
    {
        m_fScale = (((float)m_stScore.Mastery[3] * 0.003f) + 1.0f) * m_fScale;
        if (m_dwID >= 1000)
            m_fScale = monster_visual_scale::Limit(m_fScale);
    }
}

void TMHuman::SetWeaponType(int nWeaponType)
{
    if (m_dwDelayDel != 0)
        return;

    weapon_pose::Select(*this, nWeaponType);
}

void TMHuman::CheckWeapon(short sIndexL, short sIndexR)
{
    if (m_dwDelayDel != 0)
        return;

    m_cHasShield = 0;

    STRUCT_ITEM itemL{};
    STRUCT_ITEM itemR{};

    // Validate before storing: PlayAttackSound and the attack frame index
    // g_pItemList with m_sLeftIndex/m_sRightIndex without another check.
    const bool bValid = human_equipment::IsCatalogIndex(sIndexL) && human_equipment::IsCatalogIndex(sIndexR);
    m_sLeftIndex = human_equipment::CatalogIndex(sIndexL);
    itemL.sIndex = m_sLeftIndex;
    m_sRightIndex = human_equipment::CatalogIndex(sIndexR);
    itemR.sIndex = m_sRightIndex;
    m_nWeaponTypeL = BASE_GetItemAbility(&itemL, 21);
    m_nWeaponTypeR = BASE_GetItemAbility(&itemR, 21);
    unsigned int nWeaponPosL = BASE_GetItemAbility(&itemL, 17);
	unsigned int nWeaponPosR = BASE_GetItemAbility(&itemR, 17);

    if (!bValid)
    {
        LOG_WRITELOG("Check Weapon : L = %d R = %d", sIndexL, sIndexR);
        return;
    }
    if (g_pItemList[itemR.sIndex].nIndexMesh >= 0 && g_pItemList[itemL.sIndex].nIndexMesh >= 0)
    {
        TMMesh* pMesh1 = g_pMeshManager->GetCommonMeshData(g_pItemList[itemR.sIndex].nIndexMesh, 0, 3_min);
        TMMesh* pMesh2 = g_pMeshManager->GetCommonMeshData(g_pItemList[itemL.sIndex].nIndexMesh, 0, 3_min);

        if (!pMesh1 || !pMesh2)
            LOG_WRITELOG("NULL Mesh Check Weapon : L = %d R = %d", itemL.sIndex, itemR.sIndex);

        // A missing empty-hand model must not skip the catalog-driven weapon
        // posture. Keep the swing length neutral until the model is available.
        m_fSowrdLength[0] = pMesh1 ? (std::max)(0.1f, pMesh1->m_fMaxZ) : 0.1f;
        m_fSowrdLength[1] = pMesh2 ? (std::max)(0.1f, pMesh2->m_fMaxZ) : 0.1f;
        m_bSwordShadow[0] = 0;
        m_bSwordShadow[1] = 0;

        if (m_pSkinMesh)
        {
            const int mixEffect[2] = { 16 * g_pItemList[itemR.sIndex].nGrade + m_stSancInfo.Sanc6,
                16 * g_pItemList[itemL.sIndex].nGrade + m_stSancInfo.Sanc7 };
            if (m_nClass == 26 || m_nClass == 33 || m_nClass == 40)
            {
                SetWeaponType(0);
                m_bSwordShadow[0] = m_sRightIndex != 0;
                m_bSwordShadow[1] = m_sLeftIndex != 0;
                for (int hand = 0; hand < 2; ++hand)
                {
                    if (auto* swing = m_pSkinMesh->m_pSwingEffect[hand])
                    {
                        m_fSowrdLength[hand] = 0.029f;
                        swing->m_fWeaponLength = 0.029f;
                        swing->m_fEffectLength = 0.029f;
                        swing->m_cMixEffect = mixEffect[hand];
                    }
                }
                return;
            }

            const short handItem[2] = { m_sRightIndex, m_sLeftIndex };
            for (int hand = 0; hand < 2; ++hand)
            {
                auto* swing = m_pSkinMesh->m_pSwingEffect[hand];
                if (!swing)
                    continue;
                swing->m_fWeaponLength = m_fSowrdLength[hand] - 0.1f;
                swing->m_cMixEffect = mixEffect[hand];
                if (m_cWeapon != 1)
                    swing->m_cMagicWeapon = 0;
                else if (handItem[hand])
                    swing->m_cMagicWeapon = 1;
            }

            const weapon_stance::Hands hands{ m_nWeaponTypeL, m_nWeaponTypeR, nWeaponPosL, nWeaponPosR };
            weapon_stance::Stance stance;
            const bool form = weapon_stance::OfForm(m_nClass, hands, stance);
            if (!form)
                stance = weapon_stance::OfSkeleton(m_pSkinMesh->m_nBoneAniIndex, m_nSkinMeshType,
                    m_stLookInfo.FaceMesh, m_cMount != 0, hands);
            if (m_nClass == 60 && m_nWeaponTypeL == 41 && !nWeaponPosR)
                m_pSkinMesh->m_cRotate[1] = 1;
            if (stance.set != weapon_stance::kKeep)
                SetWeaponType(stance.set);
            m_bSwordShadow[0] = stance.rightShadow;
            m_bSwordShadow[1] = stance.leftShadow;
            if (form)
                return;

            m_pSkinMesh->m_cRotate[1] = m_nWeaponTypeL == 41 || m_nSkinMeshType == 11;
            if (m_nSkinMeshType == 10)
            {
                m_pSkinMesh->m_cRotate[0] = 1;
                SetWeaponType(0);
                if (m_sRightIndex)
                    m_bSwordShadow[0] = 1;
                if (m_sLeftIndex)
                    m_bSwordShadow[1] = 1;
            }
            if ((int)m_eMotion < 14)
                SetAnimation(ECHAR_MOTION::ECMOTION_STAND02, 1);
        }
    }
}

void TMHuman::SetPacketMOBItem(STRUCT_MOB* pMobData)
{
    if (!m_dwDelayDel)
    {
        // 0x114 and 0x182 copy STRUCT_MOB verbatim. An index outside the
        // catalog draws as an empty slot instead of reading past g_pItemList.
        short sItem[8]{};
        for (int i = 0; i < 8; ++i)
            sItem[i] = human_equipment::CatalogIndex(pMobData->Equip[i].sIndex);
        const short sCapeIndex = human_equipment::CatalogIndex(pMobData->Equip[15].sIndex);

        m_sHeadIndex = sItem[0];
        m_sHelmIndex = sItem[1];
        m_citizen = static_cast<unsigned char>(pMobData->Equip[0].stEffect[2].cValue);
        m_cLegend = static_cast<char>(g_pItemList[sItem[0]].nGrade);
        WearGear(m_stLookInfo, sItem);

        if (sCapeIndex > 0)
        {
            m_sMantuaIndex = sCapeIndex;
            m_wMantuaSkin = g_pItemList[sCapeIndex].nIndexTexture;
            SetMantua(m_wMantuaSkin);
            // FUN_00524ded maps the cape texture to its citizenship variant
            // (server emblem on the back) right after reading it.
            m_wMantuaSkin = static_cast<unsigned short>(SetCitizenMantle(m_wMantuaSkin));
            m_ucMantuaLegend = static_cast<char>(g_pItemList[m_sMantuaIndex].nGrade);
            m_ucMantuaSanc = static_cast<char>(cape_presentation_748::Refinement(
                BASE_GetItemSanc(&pMobData->Equip[15])));
        }
        else
        {
            m_cMantua = 0;
            m_ucMantuaSanc = 0;
        }

		// Slot 13 holds the familiar (native 7.48); the WYD-Go costume-slot
		// extension moves costumes to slot 12. 14 is the mount and 15 the cape.
		SetFamiliarItem(pMobData->Equip[costume_slot::FamiliarSlot].sIndex);
		m_sFamCount = 0;
		m_sCostume = pMobData->Equip[costume_slot::CostumeSlot].sIndex;
        for (int slot = 0; slot < 8; ++slot)
        {
            m_stSancInfo.*kGearParts[slot].grade = equipment_appearance::VisualRefinement(BASE_GetItemSanc(&pMobData->Equip[slot]));
            m_stColorInfo.*kGearParts[slot].grade = BASE_GetItemColorEffect(&pMobData->Equip[slot]);
        }
		m_cDamageRate = 1;
		// Familiar-only damage metadata from TMProject 7.59 cannot be read from
		// slot 13 because that byte range carries a 7.48 costume item.
		if (pMobData->Equip[11].sIndex == 786)
			m_cDamageRate += 16 * BASE_GetItemSanc(&pMobData->Equip[11]);

        STRUCT_ITEM& mountItem = pMobData->Equip[14];
        const int tempIndex = mountItem.sIndex;
        const int nMountHP = BASE_GetItemAbility(&mountItem, 80);
        TMFieldScene* pFScene = nullptr;
        if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD &&
            g_pCurrentScene->m_pMyHuman == this)
            pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
        // STRUCT_ITEM preserves the complete mount item ID. Consume imported KR
        // IDs before the legacy range mapper can reinterpret their low 12 bits.
        const bool hasImportedMount = SetImportedMountCostume(tempIndex);

        // SetImportedMountCostume owns the complete visual contract of its items.
        if (!hasImportedMount)
        {
            const bool shown = legacy_mount::Contains(tempIndex) && (nMountHP > 0 ||
                (tempIndex >= 2960 && tempIndex < 2999) || tempIndex >= 3980);
            if (!shown)
                m_cMount = 0;
            else
            {
                m_cLastMount = m_cMount;
                m_cMount = 1;
                SetLegacyMount(tempIndex, BASE_GetItemAbility(&mountItem, 81) / 10);
                if (!m_cLastMount && m_nMountSkinMeshType == 31)
                {
                    auto* pSoundData = g_pSoundManager ? g_pSoundManager->GetSoundData(276) : nullptr;
                    if (pSoundData && !pSoundData->IsSoundPlaying())
                        pSoundData->Play();
                    m_cLastMount = m_cMount;
                }
                if (tempIndex < 3980)
                    SetMountCostume((unsigned char)mountItem.stEffect[2].cValue);
            }
        }

        // Imported premium mounts bypass the legacy visual mapper above. They
        // still need the same overhead bar on login and equipment refresh.
        if (m_cMount == 1)
            SetMountHealthBar(tempIndex, nMountHP);

        if (pFScene)
            pFScene->UpdateMountHealthUI();
        for (int slot = 0; slot < 8; ++slot)
        {
            const auto grade = m_stSancInfo.*kGearParts[slot].grade;
            auto& legend = m_stSancInfo.*kGearParts[slot].legend;
            legend = static_cast<unsigned char>(g_pItemList[sItem[slot]].nGrade);
            if (grade > 9)
                legend = equipment_appearance::Legend(legend, grade,
                    equipment_appearance::EncodeGemVariant(BASE_GetItemTenColor(&pMobData->Equip[slot])));
        }

        if (pFScene)
        {
            int nValue = BASE_GetStaticItemAbility(&pMobData->Equip[14], 80);
            if (!mount_health::IsPremiumNoLife(pMobData->Equip[14].sIndex))
                pFScene->m_bMountDead = nValue <= 0;
            else
                pFScene->m_bMountDead = 0;
        }

        m_stOldSancInfo = m_stSancInfo;
        m_stOldColorInfo = m_stColorInfo;
        m_stOldMountSanc = m_stMountSanc;
    }
}

// Shows one mount of the 7.48 catalog. Owners and observers share this rule.
void TMHuman::SetLegacyMount(int item, int grade)
{
    const int model = legacy_mount::Model(legacy_mount::VisualItem(item));
    STRUCT_ITEM modelItem{};
    modelItem.sIndex = static_cast<short>(model);
    m_nMountSkinMeshType = BASE_DefineSkinMeshType(BASE_GetItemAbility(&modelItem, 18));
    m_sMountIndex = model - 315;
    m_bImportedMountVisual = false;
    m_stMountLook.Mesh0 = m_stMountLook.Mesh1 = g_pItemList[model].nIndexMesh;
    m_stMountLook.Skin0 = m_stMountLook.Skin1 = g_pItemList[model].nIndexTexture;
    legacy_mount::Dress(item, grade, m_nMountSkinMeshType, m_stMountLook, m_stMountSanc);
    m_fMountScale = model == 333 ? 1.1f : BASE_GetMountScale(m_nMountSkinMeshType, m_stMountLook.Mesh0);
}

void TMHuman::SetMountHealthBar(int item, int hp)
{
    if (!m_pMountHPBar)
        return;
    m_pMountHPBar->SetMaxProgress(mount_health::DisplayMaximum(item));
    m_pMountHPBar->SetCurrentProgress(mount_health::DisplayCurrent(item, hp));
}

void TMHuman::SetPacketEquipItem(unsigned short* sEquip)
{
    if (!m_dwDelayDel)
    {
        short sItem[8]{};
        for (int slot = 0; slot < 8; ++slot)
            sItem[slot] = static_cast<short>(sEquip[slot] & 0xFFF);
        m_sHeadIndex = sItem[0];
        m_sHelmIndex = sItem[1];
        m_cLegend = static_cast<char>(g_pItemList[sItem[0]].nGrade);
        WearGear(m_stLookInfo, sItem);
        if (corrupted_crystal::IsFace(m_dwID, m_sHeadIndex))
        {
            m_cLegend = 0;
            m_stLookInfo.FaceMesh = 0;
            m_stLookInfo.FaceSkin = 0;
        }
        if ((sEquip[15] & 0xFFF) > 0)
        {
            m_sMantuaIndex = sEquip[15] & 0xFFF;
            m_wMantuaSkin = g_pItemList[sEquip[15] & 0xFFF].nIndexTexture;
            SetMantua(m_wMantuaSkin);
            // FUN_00526140 applies the same citizenship emblem mapping.
            m_wMantuaSkin = static_cast<unsigned short>(SetCitizenMantle(m_wMantuaSkin));
            m_ucMantuaLegend = static_cast<char>(g_pItemList[sEquip[15] & 0xFFF].nGrade);
            m_ucMantuaSanc = static_cast<char>(cape_presentation_748::PackedRefinement(sEquip[15]));
        }
        else
        {
            m_cMantua = 0;
            m_ucMantuaSanc = 0;
        }

		// The compact 7.48 CreateMob projection uses slot 12 for the costume
		// (WYD-Go costume-slot extension), 13 for the familiar, 14 for mount and
		// 15 for cape. Unlike the refined armor slots, the costume value is a full
		// item ID; imported costumes exceed index 4095.
		const int nCostumeIndex = sEquip[costume_slot::CostumeSlot];
		m_sCostume = nCostumeIndex;
		SetFamiliarItem(static_cast<short>(sEquip[costume_slot::FamiliarSlot]));
        for (int slot = 0; slot < 8; ++slot)
        {
            m_stSancInfo.*kGearParts[slot].grade = static_cast<unsigned char>(sEquip[slot] >> 12);
            m_stSancInfo.*kGearParts[slot].legend = static_cast<unsigned char>(g_pItemList[sItem[slot]].nGrade);
        }

        if (g_pCurrentScene->m_pMyHuman == this)
            g_pObjectManager->m_stMobData.Equip[0].stEffect[0].cValue = m_stSancInfo.Sanc0;

		m_sFamCount = 0;

		m_cDamageRate = 1;
		// Familiar damage-rate metadata is deliberately absent from the 7.48
		// equipment ABI; slot 11 keeps its independent native effect below.
        if ((sEquip[11] & 0xFFF) == 786)
            m_cDamageRate += 16 * ((int)sEquip[11] >> 12);

        // Imported KR item IDs intentionally exceed the native 12-bit table.
        // Resolve them before applying the mask used only by legacy 7.48 mounts.
        const unsigned int fullMountIndex = sEquip[14];
        const bool hasImportedMount = SetImportedMountCostume(fullMountIndex);
        const int nMountIndex = fullMountIndex & 0xFFF;
        if (!hasImportedMount)
        {
            m_cMount = legacy_mount::Contains(nMountIndex) ? 1 : 0;
            if (m_cMount)
                SetLegacyMount(nMountIndex, sEquip[14] >> 12);
        }

        // Packed equipment carries the mount ID without its current HP.
        const int mountItem = hasImportedMount ? static_cast<int>(fullMountIndex) : nMountIndex;
        if (m_cMount == 1 && mount_health::IsPremiumNoLife(mountItem))
            SetMountHealthBar(mountItem, 0);

        m_stOldSancInfo = m_stSancInfo;
        m_stOldColorInfo = m_stColorInfo;
        m_stOldMountSanc = m_stMountSanc;
    }
}

void TMHuman::SetColorItem(char* sEquip2)
{
    if (m_dwDelayDel || !sEquip2) return;
    for (int slot = 0; slot < 8; ++slot)
    {
        const auto grade = m_stSancInfo.*kGearParts[slot].grade;
        const auto color = static_cast<unsigned char>(sEquip2[slot]);
        auto& legend = m_stSancInfo.*kGearParts[slot].legend;
        m_stColorInfo.*kGearParts[slot].grade = equipment_appearance::Color(grade, color);
        legend = equipment_appearance::Legend(legend, grade, color);
    }
    m_stOldSancInfo = m_stSancInfo;
    m_stOldColorInfo = m_stColorInfo;
    m_stOldMountSanc = m_stMountSanc;
}

void TMHuman::GetLegType()
{
    if (!m_dwDelayDel)
    {
        // Unclassified skeletons use the default footprint of a fresh actor.
        m_nLegType = 1;
        int nSkinMeshType = m_nSkinMeshType;
        if (m_cMount == 1)
            nSkinMeshType = m_nMountSkinMeshType;

        if (nSkinMeshType)
        {
            switch (nSkinMeshType)
            {
            case 1:
                m_nLegType = 1;
                break;
            case 11:
                m_nLegType = 4;
                break;
            case 20:
                m_nLegType = 0;
                break;
            case 21:
                m_nLegType = 2;
                break;
            case 22:
                m_nLegType = 1;
                break;
            case 23:
                m_nLegType = 0;
                break;
            case 24:
                m_nLegType = 0;
                break;
            case 2:
                m_nLegType = 1;
                break;
            case 25:
                m_nLegType = 2;
                break;
            case 26:
                m_nLegType = 3;
                break;
            case 27:
                m_nLegType = 3;
                break;
            case 3:
                m_nLegType = 1;
                break;
            case 28:
                m_nLegType = 2;
                break;
            case 29:
                m_nLegType = 2;
                break;
            case 6:
                m_nLegType = 1;
                break;
            case 4:
                m_nLegType = 2;
                break;
            case 32:
                m_nLegType = 0;
                break;
            case 7:
                m_nLegType = 2;
                break;
            case 8:
                m_nLegType = 0;
                break;
            case 69:
                m_nLegType = 0;
                break;
            case 30:
                m_nLegType = 2;
                break;
            case 31:
                m_nLegType = 2;
                break;
            case 36:
                m_nLegType = 3;
                break;
            case 35:
                m_nLegType = 5;
                break;
            case 34:
                m_nLegType = 3;
                break;
            case 38:
                m_nLegType = 2;
                break;
            case 39:
                m_nLegType = 2;
                break;
            case 40:
                m_nLegType = 0;
                break;
            case 12:
                m_nLegType = 0;
                break;
            case 43:
                m_nLegType = 0;
                break;
            case 42:
                m_nLegType = 4;
                break;
            case 10:
                m_nLegType = 1;
                break;
            case 44:
                m_nLegType = 0;
                break;
            case 5:
                m_nLegType = m_stMountLook.Mesh0 == 1;
                break;
            }
        }
    }
}

void TMHuman::SetCharHeight(unsigned int con)
{
    if (corrupted_crystal::IsFace(m_dwID, m_sHeadIndex))
    {
        m_fScale = corrupted_crystal::Scale(m_sHeadIndex);
        return;
    }

    // The owner, observers, and character selection use the same CON rule.
    if (m_dwID < 1000 || g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)
    {
        m_fScale = monster_visual_scale::ForPlayer(m_sHeadIndex, static_cast<float>(con));
        return;
    }

    // Summons keep the base size: they inherit the caster's CON. The '^' must
    // be a whole character, as in the native name label.
    if (monster_visual_scale::IsSummonName(m_szName))
    {
        const char* mark = strchr(m_szName, '^');
        if (mark && IsClearString2(m_szName, static_cast<int>(mark - m_szName)))
        {
            m_fScale = monster_visual_scale::Base;
            return;
        }
    }

    // Use the guard face for the miniature Kefra appearance. Other monsters
    // use the capped scale from their CON, which has a sign as in the native files.
    m_fScale = monster_visual_scale::ForMonster(m_sHeadIndex, static_cast<float>(static_cast<int>(con)));
}

void TMHuman::SetAvatar(char cAvatar)
{
    m_cAvatar = cAvatar;
}

void TMHuman::SetMantua(int nTexture)
{
    if (!nTexture
        || nTexture == 2
        || nTexture == 8
        || nTexture == 9
        || nTexture == 11
        || nTexture == 24
        || nTexture == 27
        || nTexture == 31
        || nTexture == 34)
    {
        m_cMantua = 1;
    }
    else if (nTexture == 1
        || nTexture == 3
        || nTexture == 12
        || nTexture == 13
        || nTexture == 14
        || nTexture == 25
        || nTexture == 28
        || nTexture == 30
        || nTexture == 32
        || nTexture == 35)
    {
        m_cMantua = 2;
    }
    else if (nTexture == 6
        || nTexture == 7
        || nTexture == 15
        || nTexture == 16
        || nTexture == 17
        || nTexture == 19
        || nTexture == 26
        || nTexture == 29
        || nTexture == 33
        || nTexture == 36)
    {
        m_cMantua = 3;
    }
    else
    {
        m_cMantua = 4;
    }
}

int TMHuman::SetCitizenMantle(int BaseSkin)
{
    if (m_citizen < 0 || m_citizen > 10)
        m_citizen = 0;
    return cape_presentation_748::CitizenMantleSkin(BaseSkin, m_citizen);
}

// Only the base costumes (types 1..5) reach this path. InitObject selects every
// other catalogued costume from its imported renderer.
int TMHuman::SetHumanCostume()
{
    const auto* costume = costume748::FindItem(m_sCostume);
    if (!costume)
        return 0;

    m_nSkinMeshType = costume->skin;
    m_nClass = 4;
    memset(&m_stColorInfo.Sanc0, 0, 6);
    memset(&m_stColorInfo.Legend0, 0, 6);
    memset(&m_stSancInfo.Sanc0, 0, 6);
    memset(&m_stSancInfo.Legend0, 0, 6);

    m_stLookInfo.FaceMesh = 0;
    m_stLookInfo.FaceSkin = 0;
    m_stLookInfo.HelmMesh = 0;
    m_stLookInfo.CoatMesh = 0;
    m_stLookInfo.PantsMesh = 0;
    m_stLookInfo.GlovesMesh = 0;
    m_stLookInfo.BootsMesh = 0;
    m_stLookInfo.CoatSkin = 0;
    m_stLookInfo.PantsSkin = 0;
    m_stLookInfo.GlovesSkin = 0;
    m_stLookInfo.BootsSkin = 0;

    return costume->maleType;
}
