#include "pch.h"
#include "TMLeaf.h"
#include "LeafFade.h"
#include "TMSkinMesh.h"
#include "TMCamera.h"
#include "TMObject.h"
#include "MapRegion.h"
#include "TMGlobal.h"
#include "../../d3d11/FrameRenderer11.h"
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

    const bool fieldScene = g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD;
    if (!fieldScene && !MatchesCameraKey())
        return 0;

    TMVector2 vec
    {
        g_pObjectManager->m_pCamera->m_cameraPos.x,
        g_pObjectManager->m_pCamera->m_cameraPos.z 
    };

    const float distanceSquared = m_vecPosition.DistanceFrom2(vec);
    if (distanceSquared > leaf_fade::CullDistanceSquared || !m_pSkinMesh)
        return 1;

    if (fieldScene)
    {
        if (!FrameRenderer11::IsSceneryInView(*m_pSkinMesh, *g_pDevice))
            return 1;
        UpdateSkin();
    }

    if (m_bVisible == 1)
    {
        auto& material = m_pSkinMesh->m_materials;
        material.Specular = {1.0f, 1.0f, 1.0f, 1.0f};

        if (map_region::IsSnowField(map_region::CellOf(m_vecPosition)))
        {
            const auto groundColor = g_pCurrentScene->GroundGetColor(m_vecPosition);

            MixRgb(material.Emissive, groundColor, 0.5f, g_pDevice->m_colorLight, 0.5f);
        }
        else
        {
            MixRgb(material.Emissive, g_pDevice->m_colorLight, 0.8f, {}, 0.0f);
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

int TMLeaf::FrameMove(unsigned int)
{
    if (g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)
        return 1;

    if ((m_dwObjType != 312 || (int)m_vecPosition.x != 3632 || (int)m_vecPosition.y != 3106) &&
        !MatchesCameraKey())
    {
        return 0;
    }

    const TMVector2 cameraPosition
    {
        g_pObjectManager->m_pCamera->m_cameraPos.x,
        g_pObjectManager->m_pCamera->m_cameraPos.z
    };

    if (m_pSkinMesh && m_vecPosition.DistanceFrom2(cameraPosition) <= leaf_fade::CullDistanceSquared)
        UpdateSkin();

    return 1;
}

bool TMLeaf::MatchesCameraKey() const
{
    return InCameraSector();
}

void TMLeaf::UpdateSkin()
{
    m_bVisible = 1;

    const int mask = g_pCurrentScene->GroundGetMask(m_vecPosition);
    if (mask < 127)
        m_fHeight = static_cast<float>(mask) * 0.1f;

    m_pSkinMesh->FrameMove(g_pTimerManager->GetServerTime());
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
