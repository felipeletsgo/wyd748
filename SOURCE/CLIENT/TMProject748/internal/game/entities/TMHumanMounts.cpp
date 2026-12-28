#include "pch.h"
#include "TMHuman.h"
#include "TMGlobal.h"
#include "TMScene.h"
#include "TMEffectBillBoard.h"
#include "TMEffectMeshRotate.h"
#include "TMEffectSkinMesh.h"
#include "TMGround.h"
#include "TMFieldScene.h"
#include "HumanVisualPolicy.h"
#include <new>

bool TMHuman::UsesAirMoveMountVisual() const
{
    // Read the field-scene member only after the scene type and owner tests.
    return g_pCurrentScene && g_pCurrentScene->m_pMyHuman == this &&
        g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD &&
        static_cast<const TMFieldScene*>(g_pCurrentScene)->m_bAirMove == 1;
}

float TMHuman::MountVisualScale() const
{
    return UsesAirMoveMountVisual() ? 1.0f : m_fMountScale;
}

void TMHuman::ApplyMountScale()
{
    if (!m_pMount)
        return;
    const float scale = (m_nClass == 40 ? 1.0f : m_fScale) * MountVisualScale();
    m_pMount->m_vScale = {scale, scale, scale};
}

void TMHuman::UpdateMount()
{
    if (UsesAirMoveMountVisual())
    {
        m_cMount = 1;
        m_nMountSkinMeshType = 40;
        SetAnimation(ECHAR_MOTION::ECMOTION_SEATING, 1);

        memset(&m_stMountLook, 0, sizeof(m_stMountLook));
        if (m_pMantua)
        {
            m_pMantua->SetVecMantua(1, 40);
            m_pMantua->SetAnimation(3);
        }
    }

    ClearMountFlames();
    SAFE_DELETE(m_pMount);

    if (m_cMount > 0)
    {
        if (m_pMount == nullptr)
        {
            m_pMount = new TMSkinMesh(&m_stMountLook,
                &m_stMountSanc,
                m_nMountSkinMeshType,
                0,
                0,
                1,
                0,
                1);

            if (m_pMount)
            {
                m_pMount->m_pOwner = this;
                if (m_pMount->m_nBoneAniIndex == 50)
                    m_pMount->m_dwFPS = 7;
                else
                    m_pMount->m_dwFPS = 40;
                ApplyMountScale();

                m_pMount->m_bBaseMat = 0;
                if (m_pSkinMesh)
                {
                    int capePosition = 2;
                    if (m_nMountSkinMeshType == 20)
                        capePosition = m_stMountLook.Mesh0 == 7 ? 4 : 3;
                    m_pSkinMesh->SetVecMantua(capePosition, m_nMountSkinMeshType);
                }
            }
        }

        if (m_pMount && SUCCEEDED(m_pMount->RestoreDeviceObjects()) &&
            m_nMountSkinMeshType == 38 && !m_bImportedMountVisual &&
            m_pParentScene && m_pParentScene->m_pEffectContainer)
        {
            // Native 7.48 Fire Tiger uses seven persistent billboards on the mount bones.
            for (int i = 0; i < std::size(m_mountFlames); ++i)
            {
                const float scale = (i == 0 ? 1.0f : i == 5 ? 3.0f : 1.2f) * m_fScale;
                auto* flame = new (std::nothrow) TMEffectBillBoard(101, 0, scale, scale, scale, 0.0f, 8, 80);
                if (!flame)
                    continue;

                flame->SetColor(0xFFFF5500);
                flame->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
                flame->m_nFade = 0;
                flame->m_bFrameMove = 0;
                flame->m_bVisible = 0;
                m_mountFlames[i] = flame;
                m_pParentScene->m_pEffectContainer->AddChild(flame);
            }
        }

        return;
    }

    if (g_pCurrentScene && g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && g_pCurrentScene->m_pMyHuman == this)
        SetSpeed();
}

void TMHuman::ClearMountFlames()
{
    // The actor is destroyed before its scene's effect container. Deletion unlinks each billboard.
    for (auto*& flame : m_mountFlames)
        SAFE_DELETE(flame);
}

void TMHuman::UpdateMountFlame(int index, const TMVector3& position)
{
    auto* flame = m_mountFlames[index];
    if (!flame)
        return;

    flame->m_vecPosition = position;
    if (index >= 1 && index <= 4)
        flame->m_vecPosition.y += 0.5f * m_fScale;
    flame->m_bVisible = 1;
    flame->FrameMove(0);
}

float TMHuman::GetMyHeight()
{
    if (g_pCurrentScene == nullptr)
        return 0.0f;

    if (m_nClass == 45 && !m_stLookInfo.LeftMesh)
    {
        m_fWantHeight = 0.0;
        return 0.0f;
    }
    else if (m_nClass == 50 && g_pCurrentScene->m_pGround)
    {
        m_fWantHeight = (float)g_pCurrentScene->GetMask2(m_vecPosition) * 0.1f;
        return m_fWantHeight;
    }

    else if (m_nSkinMeshType == 40
        || m_nSkinMeshType == 24
        || m_nSkinMeshType == 20
        || m_nSkinMeshType == 39
        || m_nSkinMeshType == 8
        || m_cMount && (m_nMountSkinMeshType == 40
            || m_nMountSkinMeshType == 20
            || m_nMountSkinMeshType == 39
            || m_nMountSkinMeshType == 45
            || m_nMountSkinMeshType == 46
            || m_nMountSkinMeshType == 47))
    {
        if (fabsf(m_fHeight - m_fWantHeight) <= 0.1f)
            return m_fWantHeight;
        else
            return (float)(m_fWantHeight
                - (float)((float)(m_fWantHeight - m_fHeight) * 0.89999998f));
    }

    else if (m_nSkinMeshType == 5 && m_stLookInfo.FaceMesh != 1)
    {
        if (fabsf(m_fHeight - m_fWantHeight) <= 0.1f)
            return m_fWantHeight;
        else
            return (float)(m_fWantHeight
                - (float)((float)(m_fWantHeight - m_fHeight) * 0.89999998f));
    }

    return m_fWantHeight;
}

bool TMHuman::SetImportedMountCostume(unsigned int itemIndex)
{
    struct ImportedMountVisual
    {
        unsigned short item;
        short type;
        float scale;
        short mesh0;
        short mesh1;
        short mesh2;
        short skin0;
        short skin1;
        short skin2;
        unsigned char sanc0;
        unsigned char sanc1;
        unsigned char sanc2;
    };

    // The original KR patch selected these visuals from the complete item ID.
    // Keep that table in source so the rebuilt 7.48 client no longer depends on
    // executable hooks or on the lossy Equip2 costume byte. A negative type is
    // an authentic KR entry whose required mesh is absent from the supplied data.
    static const ImportedMountVisual kImportedMounts[] =
    {
        {4190, 29, 1.25f, 5, 5, 0, 0, 0, 0, 13, 13, 13},
        {4191, 31, 1.00f, 8, 8, 0, 1, 1, 0, 0, 0, 0},
        {4192, 31, 1.00f, 8, 8, 0, 0, 0, 0, 12, 12, 12},
        {4193, 48, 0.80f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4194, 49, 0.70f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4195, 49, 0.70f, 0, 0, 0, 1, 0, 0, 0, 0, 0},
        {4196, 31, 0.90f, 14, 14, 0, 0, 0, 0, 13, 13, 13},
        {4197, 31, 0.90f, 14, 14, 0, 1, 1, 0, 13, 13, 13},
        {4198, 50, 1.00f, 0, 0, 0, 0, 0, 0, 13, 13, 13},
        {4199, 49, 0.70f, 1, 1, 0, 1, 1, 0, 0, 0, 0},
        {4200, 51, 1.00f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4201, 59, 1.00f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4202, 31, 1.00f, 11, 11, 0, 0, 0, 0, 12, 12, 12},
        {4203, 39, 1.00f, 1, 1, 0, 0, 0, 0, 12, 12, 12},
        {4204, 39, 1.00f, 2, 2, 0, 0, 0, 0, 12, 12, 12},
        {4205, 31, 1.00f, 12, 12, 0, 0, 0, 0, 12, 12, 12},
        {4206, 31, 1.00f, 13, 13, 0, 0, 0, 0, 13, 13, 13},
        {4207, 29, 1.00f, 6, 6, 0, 0, 0, 0, 13, 13, 13},
        {4208, 40, 1.00f, 46, 46, 0, 0, 0, 0, 8, 8, 8},
        {4209, 40, 1.00f, 46, 46, 0, 1, 1, 0, 13, 13, 13},
        {4210, 48, 0.80f, 1, 1, 0, 0, 0, 0, 13, 13, 13},
        {4211, -1, 1.00f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4212, 49, 0.70f, 3, 3, 0, 0, 0, 0, 0, 0, 0},
        {4213, 20, 0.50f, 48, 48, 0, 0, 0, 0, 13, 13, 13},
        {4214, 40, 1.00f, 46, 46, 46, 3, 3, 0, 6, 6, 6},
        {4215, 51, 1.00f, 0, 0, 0, 1, 1, 1, 6, 6, 6},
        {4216, 49, 0.70f, 4, 4, 0, 0, 0, 0, 12, 12, 12},
        {4217, 39, 1.00f, 3, 3, 0, 0, 0, 0, 12, 12, 12},
        {4218, 50, 1.00f, 1, 1, 0, 0, 0, 0, 13, 13, 13},
        {4219, 31, 1.00f, 18, 18, 0, 0, 0, 0, 10, 10, 10},
        // KR Carnival Mount: its native mesh 19 (hs010120/hs010220) is absent
        // from every supplied client, so it rendered invisible. Show the base
        // hs01 horse with its +13 glow until the authentic asset is found.
        {4220, 31, 1.00f, 0, 0, 0, 0, 0, 0, 13, 13, 13},
        {4221, 49, 0.70f, 0, 0, 0, 5, 0, 0, 0, 0, 0},
        {4222, 31, 1.00f, 20, 20, 0, 0, 0, 0, 13, 13, 13},
        {4223, 59, 1.00f, 1, 1, 1, 0, 0, 0, 7, 7, 7},
        {4224, 49, 0.70f, 0, 0, 0, 6, 0, 0, 0, 0, 0},
        {4225, 31, 0.90f, 21, 21, 0, 0, 0, 0, 10, 10, 10},
        {4226, 40, 0.90f, 48, 48, 48, 0, 0, 0, 9, 9, 9},
        {4227, 31, 1.00f, 17, 17, 0, 0, 0, 0, 15, 15, 15},
        {4228, 49, 0.80f, 7, 7, 0, 0, 0, 0, 13, 13, 13},
        {4229, 49, 0.80f, 8, 8, 0, 0, 0, 0, 13, 13, 13},
        {4230, 29, 1.25f, 10, 10, 0, 0, 0, 0, 13, 13, 13},
        {4231, 49, 0.60f, 9, 9, 0, 0, 0, 0, 12, 12, 12},
        {4232, 49, 0.70f, 0, 0, 0, 10, 0, 0, 0, 0, 0},
        {4233, 31, 1.00f, 50, 50, 0, 0, 0, 0, 0, 0, 0},
        {4234, 25, 1.00f, 3, 3, 0, 0, 0, 0, 12, 12, 0},
        {4235, -1, 1.00f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {4236, 49, 0.40f, 12, 0, 0, 0, 0, 0, 13, 0, 0},
        {4237, 49, 0.70f, 0, 0, 0, 14, 0, 0, 0, 0, 0},
        {4238, 49, 0.70f, 0, 0, 0, 13, 0, 0, 0, 0, 0},
        {4239, 49, 0.70f, 0, 0, 0, 15, 0, 0, 0, 0, 0},
        {4240, 49, 0.70f, 0, 0, 0, 16, 0, 0, 0, 0, 0},
        {4241, 49, 0.70f, 17, 17, 0, 0, 0, 0, 12, 12, 12},
        {4242, 31, 1.00f, 51, 51, 0, 0, 0, 0, 13, 13, 0},
        {4243, 31, 1.00f, 52, 52, 0, 0, 0, 0, 13, 13, 0},
        {4250, 38, 1.00f, 42, 42, 0, 0, 0, 0, 0, 0, 0},
        {4251, 38, 1.00f, 43, 43, 0, 0, 0, 0, 0, 0, 0},
        {4270, 40, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4271, 40, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4272, 40, 1.00f, 42, 42, 0, 0, 0, 0, 0, 0, 0},
        {4273, 31, 1.00f, 46, 46, 0, 0, 0, 0, 0, 0, 0},
        {4274, 31, 1.00f, 47, 47, 0, 0, 0, 0, 0, 0, 0},
        {4275, 31, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4276, 31, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4277, 29, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4278, 29, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4279, 30, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4280, 30, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4281, 38, 1.00f, 44, 44, 0, 0, 0, 0, 0, 0, 0},
        {4282, 38, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4283, 39, 1.00f, 1, 1, 0, 0, 0, 0, 0, 0, 0},
        {4284, 39, 1.00f, 2, 2, 0, 0, 0, 0, 0, 0, 0},
        {4285, 31, 1.00f, 42, 42, 0, 0, 0, 0, 0, 0, 0},
        {4286, 31, 1.00f, 43, 43, 0, 0, 0, 0, 0, 0, 0},
        {4287, 20, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4288, 20, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4289, 39, 1.00f, 40, 40, 0, 0, 0, 0, 0, 0, 0},
        {4290, 39, 1.00f, 41, 41, 0, 0, 0, 0, 0, 0, 0},
        {4291, 29, 1.00f, 42, 42, 0, 0, 0, 0, 0, 0, 0},
        {4292, 20, 1.00f, 47, 47, 0, 0, 0, 0, 0, 0, 0},
        {4293, 40, 1.00f, 43, 43, 0, 0, 0, 0, 0, 0, 0},
        {4294, 40, 1.00f, 44, 44, 0, 0, 0, 0, 0, 0, 0},
        {4295, 40, 1.00f, 45, 45, 0, 0, 0, 0, 0, 0, 0},
        {4296, 31, 1.00f, 48, 48, 0, 0, 0, 0, 0, 0, 0},
        {4297, 31, 1.00f, 49, 49, 0, 0, 0, 0, 0, 0, 0},
        {4298, 38, 1.00f, 3, 3, 0, 0, 0, 0, 8, 8, 0},
        {4299, 38, 1.00f, 4, 4, 0, 0, 0, 0, 8, 8, 0},
        {6000, 29, 1.00f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {6001, 38, 1.00f, 1, 1, 0, 0, 0, 0, 8, 8, 0},
        {6002, 38, 1.00f, 2, 2, 0, 0, 0, 0, 8, 8, 0},
        {6003, 31, 0.90f, 59, 59, 0, 0, 0, 0, 9, 9, 0},
        {6004, 31, 0.90f, 58, 58, 0, 0, 0, 0, 13, 13, 0},
        {6005, 31, 1.00f, 51, 51, 0, 0, 0, 0, 13, 13, 0},
        {6006, 31, 1.00f, 20, 20, 0, 0, 0, 0, 13, 13, 0},
        {6007, 31, 1.00f, 17, 17, 0, 0, 0, 0, 12, 12, 0},
        {6008, 20, 1.00f, 0, 0, 0, 0, 0, 0, 12, 12, 0},
        {6009, 20, 1.00f, 0, 0, 0, 8, 8, 0, 12, 12, 0},
        {6010, 59, 0.80f, 0, 0, 0, 0, 0, 0, 0, 0, 0},
        {6011, 28, 1.00f, 3, 3, 1, 0, 0, 0, 0, 0, 0},
        {6012, 20, 1.00f, 6, 6, 1, 0, 0, 0, 0, 0, 0},
        {6013, 35, 1.00f, 1, 1, 1, 0, 0, 0, 0, 0, 0},
        {6014, 31, 1.00f, 11, 11, 0, 0, 0, 0, 12, 12, 0}
    };

    const ImportedMountVisual* visual = nullptr;
    for (const ImportedMountVisual& candidate : kImportedMounts)
    {
        if (candidate.item == itemIndex)
        {
            visual = &candidate;
            break;
        }
    }

    if (!visual)
        return false;

    memset(&m_stMountLook, 0, sizeof(m_stMountLook));
    memset(&m_stMountSanc, 0, sizeof(m_stMountSanc));
    memset(&m_stOldMountSanc, 0, sizeof(m_stOldMountSanc));
    m_cLastMount = m_cMount;

    // Do not fabricate replacement visuals for unavailable authentic assets or
    // for merchant bodies, which the native costume selector also excludes.
    if (visual->type < 0 || (m_stScore.Merchant & 2))
    {
        m_cMount = 0;
        return true;
    }

    m_cMount = 1;
    m_sMountIndex = -1;
    m_bImportedMountVisual = true;
    m_nMountSkinMeshType = visual->type;
    m_fMountScale = visual->scale;
    m_stMountLook.Mesh0 = visual->mesh0;
    m_stMountLook.Mesh1 = visual->mesh1;
    m_stMountLook.Mesh2 = visual->mesh2;
    m_stMountLook.Skin0 = visual->skin0;
    m_stMountLook.Skin1 = visual->skin1;
    m_stMountLook.Skin2 = visual->skin2;
    m_stMountSanc.Sanc0 = visual->sanc0;
    m_stMountSanc.Sanc1 = visual->sanc1;
    m_stMountSanc.Sanc2 = visual->sanc2;
    m_stOldMountSanc = m_stMountSanc;
    return true;
}

void TMHuman::SetMountCostume(unsigned int index)
{
    const auto* visual = mount_costume::FindVisual(index);
    if (!visual || (m_stScore.Merchant & 2))
        return;

    m_bImportedMountVisual = true;
    m_nMountSkinMeshType = visual->meshType;
    m_fMountScale = visual->scale;
    m_stMountLook.Mesh0 = visual->meshes[0];
    m_stMountLook.Mesh1 = visual->meshes[1];
    m_stMountLook.Mesh2 = visual->meshes[2];
    if (visual->fourthMesh)
        m_stMountLook.Mesh3 = *visual->fourthMesh;
    m_stMountLook.Skin0 = visual->skins[0];
    m_stMountLook.Skin1 = visual->skins[1];
    m_stMountLook.Skin2 = visual->skins[2];

    m_stMountSanc = {};
    m_stMountSanc.Sanc0 = visual->sanc[0];
    m_stMountSanc.Sanc1 = visual->sanc[1];
    m_stMountSanc.Sanc2 = visual->sanc[2];
    m_stOldMountSanc = {};
    m_stOldMountSanc.Sanc0 = visual->previousSanc[0];
    m_stOldMountSanc.Sanc1 = visual->previousSanc[1];
    m_stOldMountSanc.Sanc2 = visual->previousSanc[2];
}
