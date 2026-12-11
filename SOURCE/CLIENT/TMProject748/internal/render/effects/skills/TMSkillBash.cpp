#include "pch.h"
#include "TMSkillBash.h"
#include "EffectTiming.h"
#include "TMSkillExplosion2.h"
#include "TMSkillSpeedUp.h"
#include "TMGlobal.h"

TMSkillBash::TMSkillBash(TMVector3 vecPosition, int)
{
	m_vecPosition = vecPosition;
	m_dwStartTime = g_pTimerManager->GetServerTime();
	m_dwLifeTime = 700;
}

TMSkillBash::~TMSkillBash()
{
}

void TMSkillBash::SpawnImpact()
{
	if (!g_pCurrentScene || !g_pCurrentScene->m_pEffectContainer)
		return;

	auto pSkillExplosion2 = new TMSkillExplosion2(m_vecPosition, 0, 0.5f, 250, 0xFFFFFFFF);

	if (pSkillExplosion2 != nullptr)
		g_pCurrentScene->m_pEffectContainer->AddChild(pSkillExplosion2);
}

int TMSkillBash::FrameMove(unsigned int dwServerTime)
{
    dwServerTime = g_pTimerManager->GetServerTime();

    if (!UpdateVisibility())
        return 0;

    const float fProgress = static_cast<float>(effect_timing::ClampedAge(dwServerTime, m_dwStartTime)) /
        static_cast<float>(m_dwLifeTime);

    if (!g_pCurrentScene)
        return 0;

    if (fProgress > 1.0f)
    {
        // The impact belongs to natural expiry. A destructor during scene
        // teardown would attach it to the next scene.
        if (!m_cDeleted)
            SpawnImpact();
        g_pObjectManager->DeleteObject(this);
    }
    else if (effect_timing::EmissionDue(dwServerTime, m_dwStartTime, m_lastEmission, 250))
    {
        TMVector3 vec
        {
            (((float)(rand() % 3) - (fProgress * 10.0f)) * 0.2f) + m_vecPosition.x,
            m_vecPosition.y,
            (((float)(rand() % 3) - (fProgress * 10.0f)) * 0.2f) + m_vecPosition.z
        };

        auto pSkillSpeedUp = new TMSkillSpeedUp(vec, 1);

        if (pSkillSpeedUp != nullptr)
            g_pCurrentScene->m_pEffectContainer->AddChild(pSkillSpeedUp);

        m_lastEmission = dwServerTime;
    }
    return 1;
}
