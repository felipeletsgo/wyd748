#include "pch.h"
#include "TMLeaf.h"
#include "LeafFade.h"
#include "TMSkinMesh.h"
#include "TMCamera.h"
#include "TMObject.h"
#include "TMGlobal.h"
#include "../../d3d11/TexturedDraw11.h"

TMLeaf::TMLeaf(int nType) :
    TMObject(),
	m_stLookInfo{},
	m_stSancInfo{}
{
	m_dwObjType = nType;
	m_pSkinMesh = 0;
	m_nSkinMeshType = 61;
}

TMLeaf::~TMLeaf()
{
}

int TMLeaf::InitObject()
{
    if (!m_pSkinMesh)
        RestoreDeviceObjects();

    return 1;
}

int TMLeaf::Render()
{
    if (g_bHideBackground == 1)
        return 0;

    if (m_dwKey != -1 &&
        m_dwKey != TreeNode::m_VisualKey1 &&
        m_dwKey != TreeNode::m_VisualKey2 &&
        m_dwKey != TreeNode::m_VisualKey3 && 
        m_dwKey != TreeNode::m_VisualKey4)
    {
        return 0;
    }

    TMVector2 vec
    {
        g_pObjectManager->m_pCamera->m_cameraPos.x,
        g_pObjectManager->m_pCamera->m_cameraPos.z 
    };

    const float distanceSquared = m_vecPosition.DistanceFrom2(vec);
    if (distanceSquared > leaf_fade::CullDistanceSquared)
        return 1;

    if (m_pSkinMesh && m_bVisible == 1)
    {
        auto& material = m_pSkinMesh->m_materials;
        material.Specular = {1.0f, 1.0f, 1.0f, 1.0f};

        if ((int)m_vecPosition.x >> 7 > 26 &&
            (int)m_vecPosition.x >> 7 < 31 &&
            (int)m_vecPosition.y >> 7 > 20 && 
            (int)m_vecPosition.y >> 7 < 25)
        {
            const auto groundColor = g_pCurrentScene->GroundGetColor(m_vecPosition);

            material.Emissive.r = (groundColor.r * 0.5f) + (g_pDevice->m_colorLight.r * 0.5f);
            material.Emissive.g = (groundColor.g * 0.5f) + (g_pDevice->m_colorLight.g * 0.5f);
            material.Emissive.b = (groundColor.b * 0.5f) + (g_pDevice->m_colorLight.b * 0.5f);
        }
        else
        {
            material.Emissive.r = g_pDevice->m_colorLight.r * 0.8f;
            material.Emissive.g = g_pDevice->m_colorLight.g * 0.8f;
            material.Emissive.b = g_pDevice->m_colorLight.b * 0.8f;
        }

        const auto fade = leaf_fade::Evaluate(distanceSquared);
        material.Diffuse = {0.0f, 0.0f, 0.0f, fade.opacity};

        auto skinPass = g_pDevice->InheritSkinPass();
        skinPass.blend = textured_draw11::Blend::Alpha;
        skinPass.alphaCutout = false;
        skinPass.SetDepthWrite(false);
        m_pSkinMesh->Render(0.0f, 1.0f, 0.0f, fade.modulateTextureAlpha, &skinPass);
    }

	return 1;
}

int TMLeaf::FrameMove(unsigned int dwServerTime)
{
    if ((m_dwObjType != 312 || (int)m_vecPosition.x != 3632 || (int)m_vecPosition.y != 3106) &&
        m_dwKey != -1 &&
        m_dwKey != TreeNode::m_VisualKey1 &&
        m_dwKey != TreeNode::m_VisualKey2 &&
        m_dwKey != TreeNode::m_VisualKey3 &&
        m_dwKey != TreeNode::m_VisualKey4)
    {
        return 0;
    }

    TMVector2 vec
    {
        g_pObjectManager->m_pCamera->m_cameraPos.x,
        g_pObjectManager->m_pCamera->m_cameraPos.z 
    };

    if (m_vecPosition.DistanceFrom2(vec) > leaf_fade::CullDistanceSquared)
        return 1;

    dwServerTime = g_pTimerManager->GetServerTime();

    if (m_pSkinMesh)
    {
        m_bVisible = 1;

        int nMask = g_pCurrentScene->GroundGetMask(m_vecPosition);

        if (nMask < 127)
            m_fHeight = (float)nMask * 0.1f;

        m_pSkinMesh->FrameMove(dwServerTime);
    }

    return 1;
}

void TMLeaf::RestoreDeviceObjects()
{
    const bool createSkin = !m_pSkinMesh;
    if (createSkin)
        m_pSkinMesh = new TMSkinMesh(&m_stLookInfo, &m_stSancInfo, m_nSkinMeshType, 0, nullptr, 0, 0, 0);

    m_pSkinMesh->RestoreDeviceObjects();
    if (createSkin)
        m_pSkinMesh->m_dwFPS = 80;
}

void TMLeaf::InvalidateDeviceObjects()
{
    if (m_pSkinMesh)
        m_pSkinMesh->InvalidateDeviceObjects();
}
