#include "pch.h"
#include "TMEffect.h"
#include "PerfTrace.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "CameraZoom.h"

TMEffect::TMEffect() : TreeNode(0),
	m_matEffect{},
	m_vecPosition{}
{
	m_efAlphaType = EEFFECT_ALPHATYPE::EF_DEFAULT;
	m_bVisible = 1;
	m_bShow = 1;
	perf_trace::OnEffectCreated();
	m_fRadius = 1.0f;
}

TMEffect::~TMEffect()
{
	perf_trace::OnEffectDestroyed();
}

int TMEffect::Render()
{
	return 1;
}

int TMEffect::FrameMove(unsigned int dwServerTime)
{
	return 1;
}

bool TMEffect::UpdateVisibility()
{
    IsVisible();
    return m_bShow || !g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD;
}

int TMEffect::IsVisible()
{
    if (!g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
        return m_bVisible = 1;
    if (!m_bShow)
        return m_bVisible = 0;

    const auto* camera = g_pObjectManager ? g_pObjectManager->m_pCamera : nullptr;
    if (!camera)
        return m_bVisible = 1;

    const float padding = m_fRadius + 2.0f * camera_zoom::GroundTilePadding(camera->m_fSightLength);
    if (camera->m_nMethod)
        return m_bVisible = fabsf(camera->m_fCX - m_vecPosition.x) + fabsf(camera->m_fCY - m_vecPosition.z)
            <= 18.0f + 2.0f * padding;

    if (camera->m_fX1 >= camera->m_fX2 || camera->m_fY1 >= camera->m_fY2)
        return m_bVisible = 1;
    return m_bVisible = m_vecPosition.x >= camera->m_fX1 - padding &&
        m_vecPosition.x <= camera->m_fX2 + padding &&
        m_vecPosition.z >= camera->m_fY1 - padding &&
        m_vecPosition.z <= camera->m_fY2 + padding;
}
