#include "pch.h"
#include "TMLight.h"
#include "TMCamera.h"
#include "TMGlobal.h"

#include <algorithm>
#include <array>

namespace
{
	struct VisibleLight
	{
		float distance{};
		WydLight light{};
	};

	std::array<VisibleLight, 6> frameLights{};
	unsigned int frameLightCount{};
}

unsigned int TMLight::m_selectionLightCount = 0;

TMLight::TMLight(WydColorValue col, int bEnable, float range) :
	TreeNode(0)
{
	m_bVisible = 1;
	m_bEnable = bEnable;

	memset(&m_Light, 0, sizeof(m_Light));

	m_Light.Type = D3DLIGHTTYPE::D3DLIGHT_POINT;
	m_Light.Attenuation0 = 0.001f;
	m_Light.Attenuation1 = 0.001f;
	m_Light.Attenuation2 = 0.001f;
	m_Light.Ambient = col;
	m_Light.Specular = col;
	m_Light.Diffuse = col;
	m_Light.Range = range;
}

void TMLight::BeginFrame()
{
	frameLightCount = 0;
}

bool TMLight::PublishFrame(RenderDevice& renderer)
{
	static_assert(frameLights.size() == std::tuple_size_v<decltype(renderer.pointLights)>);
	for (unsigned int i = 0; i < frameLights.size(); ++i)
		renderer.pointLights[i] = i < frameLightCount ? frameLights[i].light : WydLight{};
	return true;
}

void TMLight::InitPosition(float fX, float fY, float fZ)
{
	m_Light.Position.x = fX;
	m_Light.Position.y = fY;
	m_Light.Position.z = fZ;
	m_vecPosition.x = fX;
	m_vecPosition.y = fZ;

	unsigned int dwR = (unsigned int)(float)(m_Light.Ambient.r * 255.0f);
	unsigned int dwG = (unsigned int)(float)(m_Light.Ambient.g * 255.0f);
	unsigned int dwB = (unsigned int)(float)(m_Light.Ambient.b * 255.0f);
	unsigned int dwA = (unsigned int)(float)(m_Light.Ambient.a * 255.0f);

	unsigned int dwColor = dwB | (dwG << 8) | (dwR << 16) | (dwA << 24);
	for (int i = 0; i < 5; ++i)
	{
		TMVector2 vec((float)(fX - 1.0f) + (float)i, (float)(fZ - 3.0f) + (float)i);
		g_pCurrentScene->GroundSetColor(vec, dwColor);
	}
}

int TMLight::FrameMove(unsigned int)
{
	const auto* camera = g_pObjectManager->m_pCamera;
	if (!camera || m_bEnable != 1 || IsVisible() != 1)
		return 1;

	const float x = m_vecPosition.x - camera->m_cameraPos.x;
	const float z = m_vecPosition.y - camera->m_cameraPos.z;
	const float distance = x * x + z * z;
	const auto end = frameLights.begin() + frameLightCount;
	const auto slot = std::upper_bound(frameLights.begin(), end, distance,
		[](float value, const VisibleLight& light) { return value < light.distance; });
	if (slot == frameLights.end())
		return 1;

	const auto writeEnd = end == frameLights.end() ? end : end + 1;
	std::move_backward(slot, writeEnd - 1, writeEnd);
	*slot = { distance, m_Light };
	if (frameLightCount < frameLights.size())
		++frameLightCount;
	return 1;
}

int TMLight::IsVisible()
{
	if (g_pCurrentScene->GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
	{
		m_bVisible = 1;
		return 1;
	}
	
	TMCamera* pCamera = g_pObjectManager->m_pCamera;

	TMVector3 vecCam{ pCamera->m_cameraPos };

	float fSightLen = pCamera->m_fSightLength;

	if (fSightLen < 5.0f)
		fSightLen = 5.0f;

	float fL = (fSightLen * 0.80000001f) * 2.0f;
	float fDXY = vecCam.z - vecCam.x;
	float fAXY = vecCam.z + vecCam.x;
	float fMore = 1.0f;
	float fLen = 1.0f;

	if (pCamera->m_fVerticalAngle >= -0.39269909f)
	{
		fMore = 1.6f;
		fL = 7.1999998f;
		fLen = 1.4f;
		fDXY -= 2.0f;
		fAXY += 2.0f;
	}

	float fRadius = m_Light.Range;

	if (m_vecPosition.y < ((m_vecPosition.x + fDXY) + ((fMore * fL) / 1.414f)) &&
		m_vecPosition.y > (((m_vecPosition.x + fDXY) + (fL / 1.414f)) - (fL * 1.414f)) &&
		m_vecPosition.y > (-m_vecPosition.x + fAXY) &&
		m_vecPosition.y < ((-m_vecPosition.x + fAXY) + (((fMore * 1.414f) * fL) * fLen)))
	{
		m_bVisible = 1;
		return 1;
	}

	if (pCamera->m_fVerticalAngle < -0.39269909f)
	{
		if ((m_vecPosition.y + fRadius) < ((m_vecPosition.x + fDXY) + (fL / 1.414f)) &&
			(m_vecPosition.y + fRadius) > (((m_vecPosition.x + fDXY) + (fL / 1.414f)) - (fL * 1.414f)) &&
			(m_vecPosition.y + fRadius) > (-m_vecPosition.x + fAXY) &&
			(m_vecPosition.y + fRadius) < ((-m_vecPosition.x + fAXY) + ((fL * 1.414f) * fLen)))
		{
			m_bVisible = 1;
			return 1;
		}

		if ((m_vecPosition.y - fRadius) < ((m_vecPosition.x + fDXY) + (fL / 1.414f)) &&
			(m_vecPosition.y - fRadius) > (((m_vecPosition.x + fDXY) + (fL / 1.414f)) - (fL * 1.414f)) &&
			(m_vecPosition.y - fRadius) > (-m_vecPosition.x + fAXY) &&
			(m_vecPosition.y - fRadius) < ((-m_vecPosition.x + fAXY) + ((fL * 1.414f) * fLen)))
		{
			m_bVisible = 1;
			return 1;
		}
	}
	else if ((m_vecPosition.y - fRadius) < ((m_vecPosition.x + fDXY) + ((fMore * fL) / 1.414f)) &&
		(m_vecPosition.y - fRadius) > (((m_vecPosition.x + fDXY) + (fL / 1.414f)) - (fL * 1.414f)) &&
		(m_vecPosition.y - fRadius) > (-m_vecPosition.x + fAXY) &&
		(m_vecPosition.y - fRadius) < ((-m_vecPosition.x + fAXY) + (((fMore * 1.414f) * fL) * fLen)))
	{
		m_bVisible = 1;
		return 1;
	}

	m_bVisible = 0;
	return 0;
}
