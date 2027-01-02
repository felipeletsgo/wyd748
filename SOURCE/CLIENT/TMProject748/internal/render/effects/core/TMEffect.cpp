#include "pch.h"
#include "TMEffect.h"
#include "PerfTrace.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "EffectVisibility.h"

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
    return ShouldShow();
}

bool TMEffect::ShouldShow() const
{
    return m_bShow || !g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD;
}

int TMEffect::IsVisible()
{
    if (!g_pCurrentScene || g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
        return m_bVisible = 1;
    if (!m_bShow)
        return m_bVisible = 0;

    return m_bVisible = effect_visibility::InFieldView(
        {m_vecPosition.x, m_vecPosition.y, m_vecPosition.z}, m_fRadius);
}

bool effect_visibility::InFieldView(const WydVECTOR3& position, float radius)
{
    const auto* camera = g_pObjectManager ? g_pObjectManager->m_pCamera : nullptr;
    if (!g_pDevice || !camera || !g_pCurrentScene ||
        g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
        return true;
    return IntersectsView(position, radius, g_pDevice->m_matView, g_pDevice->m_matProj,
        FieldDepth(g_pDevice->m_fFogEnd, camera->m_fSightLength));
}

float effect_visibility::FieldReach()
{
    const auto* camera = g_pObjectManager ? g_pObjectManager->m_pCamera : nullptr;
    if (!g_pDevice || !camera || !g_pCurrentScene ||
        g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
        return 0.0f;
    return CornerDistance(FieldDepth(g_pDevice->m_fFogEnd, camera->m_fSightLength), g_pDevice->m_matProj);
}
