#include "pch.h"
#include "AssetFileOpen.h"
#include "TMMesh.h"
#include "TMSkinMesh.h"
#include "CMesh.h"
#include "TMGlobal.h"
#include "TMEffectSWSwing.h"
#include "TMHuman.h"
#include "CFrame.h"
#include "SkinMeshLoad.h"
#include "TMLog.h"
#include <memory>
#include <new>
#include "../d3d11/FrameRenderer11.h"
#include <optional>

CMesh::CMesh(TMSkinMesh* pParentSkin)
{
	m_pMesh = nullptr;
    m_pBoneMatrix = nullptr;
    m_dwNames = nullptr;
    m_dwID = 0;
    m_numFaceInflunce = 0;
    m_bMeshGenerated = 0;
    memset(m_pBoneOffset, 0, sizeof(m_pBoneOffset));
    m_pParentSkin = pParentSkin;
    m_nSkinMeshIndex = -1;
    m_sLegendType = 0;
    m_sMultiType = 0;
    m_nTextureIndex = 0;
    m_numPalette = 0;
    m_numFaces = 0;
    m_bHead = 0;
    m_bMount = 0;
    m_god2cos = 0;
    m_bSheild = 0;
    m_god2Alpha = 255;
    m_god2Red = 50;
    m_god2Green = 50;
    m_god2Brue = 50;
}

CMesh::~CMesh()
{
}

namespace {
struct EquipmentAttachment
{
    int hand;
    int part;
};

std::optional<EquipmentAttachment> HandAttachment(const CMesh& mesh)
{
    const auto& skin = *mesh.m_pParentSkin;
    if (!skin.m_pOwner) return {};
    switch (skin.m_nBoneAniIndex)
    {
    case 0: case 1: case 2: case 4: case 5: case 6: case 9: case 10: case 11: case 12: case 45: case 46:
        if (mesh.m_dwID == g_dwHandIndex[skin.m_nBoneAniIndex][0])
            return EquipmentAttachment{0, skin.m_Look.Mesh6};
        if (mesh.m_dwID == g_dwHandIndex[skin.m_nBoneAniIndex][1])
            return EquipmentAttachment{1, skin.m_Look.Mesh7};
        break;
    case 47:
        // This skeleton substitutes only the special rigid weapon meshes.
        for (int i = 0; i != 2; ++i)
        {
            if (mesh.m_dwID != g_dwHandIndex[47][i]) continue;
            const int part = i == 0 ? skin.m_Look.Mesh6 : skin.m_Look.Mesh7;
            if ((part >= 2889 && part <= 2901) || (part >= 2906 && part <= 2909) ||
                (part >= 2912 && part <= 2923)) return EquipmentAttachment{i, part};
            break;
        }
        break;
    }
    return {};
}
}


bool CMesh::PrepareDraw(int& textureIndex, char& alpha) const
{
    if (!m_pParentSkin)
        return false;
    if (m_numPalette > sizeof(m_pBoneOffset) / sizeof(m_pBoneOffset[0]) ||
        (m_numPalette && !m_pBoneMatrix)) return false;
    for (std::size_t i = 0; i < m_numPalette; ++i)
        if (!m_pBoneOffset[i]) return false;

    textureIndex = m_nTextureIndex;
    if (m_pParentSkin->m_nBoneAniIndex == corrupted_crystal::SkinType)
    {
        if (const auto* owner = m_pParentSkin->HumanOwner())
            textureIndex = g_pTextureManager->GetCrystalTextureIndex(owner->m_nCrystalCrackStage, textureIndex);
    }
    alpha = textureIndex >= 0 && textureIndex < MAX_MODEL_TEXTURE
        ? g_pTextureManager->m_stModelTextureList[textureIndex].cAlpha : 'A';
    return true;
}

int CMesh::Render(const WydMATRIX& world, bool bright, bool modulateTextureAlpha,
    const textured_draw11::SkinPassState* skinPass)
{
    int textureIndex;
    char cAlpha;
    if (!PrepareDraw(textureIndex, cAlpha)) return 0;

    auto* renderer = g_pDevice->NativeFrame();
    if (!renderer || !renderer->Active()) return 1;
    if (const auto hand = HandAttachment(*this))
    {
        const int part = hand->part;
        TMMesh* equipment = nullptr;
        if ((part >= 13 && part < 1000) || (part > 2700 && part < MAX_COMMON_MESH))
            equipment = g_pMeshManager->GetCommonMeshData(part, 0, 20_min);
        if (auto* swing = m_pParentSkin->m_pSwingEffect[hand->hand])
        {
            if (equipment && swing->m_nWeaponType == 101)
            {
                const auto& center = equipment->m_vecCenter;
                swing->m_magicWeaponBowCenter = WydVECTOR3{center.x, center.y, center.z};
            }
            else
                swing->m_magicWeaponBowCenter.reset();
        }
        if (equipment)
            renderer->DrawEquipment(*this, *equipment, part, world, cAlpha, bright, *g_pDevice, *g_pTextureManager);
        return 1;
    }
    if (m_pMesh && m_numPalette)
        renderer->DrawSkin(*this, textureIndex, cAlpha, bright, modulateTextureAlpha, *g_pDevice, *g_pTextureManager, skinPass);
    return 1;
}

int CMesh::LoadMesh(char* file)
{
    if (!file || !g_pMeshManager || !g_pDevice)
        return 0;
    const std::size_t pathCapacity = sizeof(g_pMeshManager->m_stSkinMeshList[0].szFileName);
    if (strnlen_s(file, pathCapacity) >= pathCapacity || !file[0])
        return 0;
    m_nSkinMeshIndex = g_pMeshManager->GetSkinMeshIndex(file);
    if (m_nSkinMeshIndex == -1)
    {
        m_nSkinMeshIndex = g_pMeshManager->GetAvailableSkinMeshIndex();

        if (m_nSkinMeshIndex < 0 || m_nSkinMeshIndex >= MAX_SKIN_MESH_LIST)
        {
            // The cache never evicts. Report exhaustion once instead of
            // dropping parts silently.
            static bool s_bCacheFullReported = false;
            if (!s_bCacheFullReported)
            {
                s_bCacheFullReported = true;
                LOG_WRITELOG("Skin mesh cache full (%d entries); %s not loaded\r\n", MAX_SKIN_MESH_LIST, file);
            }
            return 0;
        }

        FILE* handle = asset_file::OpenFile("mesh", file);
        if (handle == nullptr)
            return 0;
        std::unique_ptr<FILE, decltype(&fclose)> input(handle, &fclose);
        if (_fseeki64(handle, 0, SEEK_END) != 0) return 0;
        const auto fileBytes = _ftelli64(handle);
        if (fileBytes < 0 || _fseeki64(handle, 0, SEEK_SET) != 0) return 0;
        skin_mesh_load::Header header{};
        skin_mesh_load::Payload payload;
        if (!skin_mesh_load::ReadExact(handle, &header, sizeof(header)) ||
            !skin_mesh_load::Plan(header, static_cast<std::uint64_t>(fileBytes),
                sizeof(m_pBoneOffset) / sizeof(m_pBoneOffset[0]), payload) ||
            !skin_mesh_load::ShaderCompatible(header))
            return 0;

        std::unique_ptr<TMMesh> pending(new (std::nothrow) TMMesh());
        if (!pending) return 0;
        auto* mesh = pending.get();
        mesh->m_dwFVF = header.fvf;
        mesh->m_sizeVertex = header.stride;
        mesh->m_AttRange[0].VertexCount = header.vertices;
        mesh->m_AttRange[0].FaceCount = header.indices;
        std::unique_ptr<WydMATRIX, decltype(&free)> matrices(
            payload.matrices ? static_cast<WydMATRIX*>(malloc(payload.matrices)) : nullptr, &free);
        std::unique_ptr<DWORD, decltype(&free)> names(
            payload.names ? static_cast<DWORD*>(malloc(payload.names)) : nullptr, &free);
        if (!skin_mesh_load::ReadExact(handle, matrices.get(), payload.matrices) ||
            !skin_mesh_load::ReadExact(handle, names.get(), payload.names)) return 0;

        const auto readVertices = [&](void* data) {
            auto* pVertex = static_cast<float*>(data);
            const std::size_t nFloatCount = header.stride / sizeof(float);
            const std::size_t nNumVertex = header.vertices;
            if (!skin_mesh_load::Positions(data, header)) return false;

            for (std::size_t i = 0; i < nNumVertex; ++i)
            {
                if (pVertex[nFloatCount * i] > mesh->m_fMaxX)
                    mesh->m_fMaxX = pVertex[nFloatCount * i];
                if (mesh->m_fMinX > pVertex[nFloatCount * i])
                    mesh->m_fMinX = pVertex[nFloatCount * i];
                if (pVertex[nFloatCount * i + 1] > mesh->m_fMaxY)
                    mesh->m_fMaxY = pVertex[nFloatCount * i + 1];
                if (mesh->m_fMinY > pVertex[nFloatCount * i + 1])
                    mesh->m_fMinY = pVertex[nFloatCount * i + 1];
                if (pVertex[nFloatCount * i + 2] > mesh->m_fMaxZ)
                    mesh->m_fMaxZ = pVertex[nFloatCount * i + 2];
                if (mesh->m_fMinZ > pVertex[nFloatCount * i + 2])
                    mesh->m_fMinZ = pVertex[nFloatCount * i + 2];
            }

            for (const float bound : {mesh->m_fMaxX, mesh->m_fMinX, mesh->m_fMaxY,
                mesh->m_fMinY, mesh->m_fMaxZ, mesh->m_fMinZ})
                if (fabsf(bound) > mesh->m_fRadius) mesh->m_fRadius = fabsf(bound);
            return true;
        };
        std::vector<float> vertices(payload.vertices / sizeof(float));
        std::vector<std::uint16_t> indices(header.indices);
        if (!skin_mesh_load::ReadExact(handle, vertices.data(), payload.vertices) ||
            !readVertices(vertices.data()) ||
            !skin_mesh_load::ReadExact(handle, indices.data(), payload.indices) ||
            !skin_mesh_load::Indices(indices.data(), header)) return 0;
        if (header.palette)
        {
            const auto stride = header.stride / sizeof(float);
            for (std::size_t i = 0; i < header.vertices; ++i)
            {
                skin_mesh_load::Vertex vertex;
                if (!skin_mesh_load::DecodeVertex(vertices.data() + i * stride, header.influences, header.palette, vertex))
                    return 0;
            }
            mesh->SetSkinData(std::move(vertices), std::move(indices), header.influences, header.palette);
        }

        // Publish only a completely initialized entry. MeshManager owns these resources.
        auto& entry = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex];
        strcpy_s(entry.szFileName, file);
        entry.m_dwID = header.id;
        entry.m_numFaceInflunce = header.influences;
        entry.m_numPalette = header.palette;
        entry.m_pBoneMatrix = matrices.release();
        entry.m_dwNames = names.release();
        entry.pMesh = pending.release();
    }

    {
        m_pMesh = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].pMesh;
        if (!m_pMesh || g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_numPalette >
            sizeof(m_pBoneOffset) / sizeof(m_pBoneOffset[0]))
            return 0;

        if (m_pMesh->m_bDummy == 1)
            return 0;

        m_pBoneMatrix = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_pBoneMatrix;
        m_dwID = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_dwID;
        m_numFaceInflunce = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_numFaceInflunce;
        m_numPalette = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_numPalette;
        m_dwNames = g_pMeshManager->m_stSkinMeshList[m_nSkinMeshIndex].m_dwNames;
        m_numFaces = m_pMesh->m_AttRange[0].FaceCount / 3;
        m_bMeshGenerated = 1;
    }

    return 1;
}

int CMesh::InitEffect()
{
    // Swing trails follow human weapons only, and an effect that no scene
    // container owns would never be attached or freed.
    if (!m_pParentSkin || !m_pParentSkin->HumanOwner() || !m_pParentSkin->m_pRoot)
        return 1;
    if (!g_pObjectManager || !g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)
        return 1;

    const int skeleton = m_pParentSkin->m_nBoneAniIndex;
    if (skeleton < 0 || skeleton >= 19)
        return 1;

    for (int i = 0; i < 2; i++)
    {
        if (m_dwID == g_dwHandIndex[skeleton][i])
        {
            TMEffectSWSwing* eff = new TMEffectSWSwing();
            if (eff != nullptr)
            {
                eff->m_pParentSkin = m_pParentSkin;
                m_pParentSkin->RetireSwingEffect(i);

                m_pParentSkin->m_pSwingEffect[i] = eff;
                CFrame* pFrame = m_pParentSkin->m_pRoot->FindFrame(m_dwID);

                eff->m_dwNumIndex = 0;
                for (int j = 0; j < 48; j++)
                {
                    if (!pFrame)
                        break;

                    eff->m_dwIndices[j] = pFrame->m_dwParentID;
                    pFrame = m_pParentSkin->m_pRoot->FindFrame(pFrame->m_dwParentID);
                    ++eff->m_dwNumIndex;

                    if (!eff->m_dwIndices[j])
                        break;
                }

                if (g_pCurrentScene != nullptr && g_pCurrentScene->m_pEffectContainer != nullptr)
                {
                    g_pCurrentScene->m_pEffectContainer->AddChild(eff);
                }
            }
        }
    }

    return 1;
}
