#include "pch.h"
#include "LightingProfile.h"
#include "ClientSettings.h"
#include <cmath>
#include <cstdint>
#include <cstring>
// RenderDevice split by responsibility; device lifecycle stays in RenderDevice.cpp.
#include "RenderDevice.h"
#include "TMGlobal.h"
#include "TMFieldScene.h"
#include "TMCamera.h"
#include "../../render/d3d11/FrameRenderer11.h"
#include "../../render/d3d11/LegacyDrawState11.h"

void RenderDevice::SetRenderState(D3DRENDERSTATETYPE State, DWORD Value)
{
	if (static_cast<unsigned>(State) < std::size(m_dwRenderStateList))
		m_dwRenderStateList[State] = Value;
}

textured_draw11::SkinPassState RenderDevice::InheritSkinPass(bool forceBlend) const
{
	using textured_draw11::Depth;
	const auto& state = m_dwRenderStateList;
	return {
		legacy_draw_state11::SkinBlend(state, forceBlend),
		state[D3DRS_ZENABLE] == D3DZB_FALSE ? Depth::Disabled :
			state[D3DRS_ZWRITEENABLE] == TRUE ? Depth::Write : Depth::Read,
		static_cast<std::uint8_t>(state[D3DRS_ALPHAREF]),
		state[D3DRS_ALPHAFUNC] != D3DCMP_ALWAYS
	};
}

int RenderDevice::InitializeRenderingState()
{
	WydMatrixIdentity(&m_matWorld);
	m_worldAnisotropy = 0;
	std::fill_n(m_dwRenderStateList, std::size(m_dwRenderStateList), ~0u);
	return 1;
}

int RenderDevice::SetRenderStateBlock(int nIndex)
{
	if (nIndex == 1)
	{
		m_light[0].Diffuse = m_colorLight;
		m_light[0].Specular = m_colorLight;
		m_light[1].Diffuse = m_colorBackLight;
		m_light[1].Specular = m_colorBackLight;

		if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD &&
			static_cast<TMFieldScene*>(g_pCurrentScene)->m_berielAura.Active())
		{
			m_light[0].Diffuse = {};
			m_light[0].Specular = {};
		}

		m_light[0].Direction = WydVECTOR3(1.0f, -1.0f, -1.0f);
		m_light[1].Direction = WydVECTOR3(0.0f, 0.0f, 1.0f);

		if (g_pDevice->m_iVGAID == 1)
		{
			if (g_pDevice->m_dwBitCount == 32)
				SetRenderState(D3DRS_ALPHAREF, 0xFF000000);
			else
				SetRenderState(D3DRS_ALPHAREF, 0xF000);
		}
		else if (g_pDevice->m_dwBitCount == 32)
		{
			SetRenderState(D3DRS_ALPHAREF, 0xDD);
		}
		else
		{
			SetRenderState(D3DRS_ALPHAREF, 0xD);
		}

		SetRenderState(D3DRS_ALPHABLENDENABLE, 1);
		SetRenderState(D3DRS_ALPHATESTENABLE, 1);
		SetRenderState(D3DRS_ALPHAFUNC, 7);
		SetRenderState(D3DRS_AMBIENT, g_LightingProfile.AmbientColor());
		SetRenderState(D3DRS_ZENABLE, 1);
		SetRenderState(D3DRS_ZWRITEENABLE, 1);
		SetRenderState(D3DRS_LIGHTING, 1);
		SetRenderState(D3DRS_CULLMODE, D3DCULL_CCW);
		SetRenderState(D3DRS_SRCBLEND, 2);
		SetRenderState(D3DRS_DESTBLEND, 6);
		SetRenderState(D3DRS_FOGENABLE, m_bFog);

		m_dwActualClearColor = m_dwClearColor;
		const float sightLength = g_pApp->m_pObjectManager->m_pCamera->m_fSightLength;
		// The native client (0x42E4FC) sends the sky range unchanged. The login scene
		// keeps that range. The field keeps its extended view.
		const bool nativeRange = g_pCurrentScene &&
			g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELECT_SERVER;
		const float fogStart = nativeRange ? m_fFogStart : m_fFogStart + sightLength - 8.0f;
		const float fogEnd = nativeRange ? m_fFogEnd : m_fFogEnd + sightLength - 15.0f;

		m_sceneFog = {m_dwClearColor, fogStart, fogEnd};
		SetRenderState(D3DRS_DIFFUSEMATERIALSOURCE, 1);
		// World textures use anisotropic filtering when ClientSettings enables it.
		m_worldAnisotropy = EffectiveAnisotropy(g_ClientSettings.anisotropy, D3D11_REQ_MAXANISOTROPY, true);
	}

	return 1;
}

int RenderDevice::SetViewVector(TMVector3 ivCamera, TMVector3 ivLookat)
{
	WydVECTOR3 upVector(0.0f, 1.0f, 0.0f);
	m_vCamera = WydVECTOR3(ivCamera.x, ivCamera.y, ivCamera.z);
	m_vLookatPos = WydVECTOR3(ivLookat.x, ivLookat.y, ivLookat.z);

	WydMatrixLookAtLH(&m_matView, &m_vCamera, &m_vLookatPos, &upVector);

	return 1;
}

HRESULT RenderDevice::SetProjectionMatrix()
{
	WydMatrixPerspectiveFovLH(&m_matProj,
		RenderDevice::m_fFOVY * WydToRadian(180),
		(float)((float)(m_dwScreenWidth - m_nWidthShift) / (float)(m_dwScreenHeight - m_nHeightShift)) * 1.0f,
		g_ClipNear * 1.4f,
		g_ClipFar);

	return S_OK;
}

int RenderDevice::SetMatrixForUI()
{
	const auto width = m_dwScreenWidth;
	const auto height = m_dwScreenHeight;
	if (!width || !height)
		return 0;

	WydMATRIX matUIProjection;
	// The 7.48 native UI path (FUN_00430c46) uses the viewport aspect ratio
	// verbatim; a horizontal correction factor creates radial drift across grids.
	WydMatrixPerspectiveFovLH(&matUIProjection, 0.1f, static_cast<float>(width) / height, 10.0f, 100.0f);

	WydMATRIX matView;
	WydVECTOR3 upVector(0.0f, 1.0f, 0.0f);
	WydVECTOR3 vecCam(0.0f, 0.0f, 50.0f);
	WydVECTOR3 vecLookAt(0.0f, 0.0f, 0.0f);
	WydMatrixLookAtLH(&matView, &vecCam, &vecLookAt, &upVector);

	if (auto* renderer = NativeFrame())
		renderer->SetInventoryCamera(matView, matUIProjection);

	return 1;
}

bool RenderDevice::GetPickRayVector(WydVECTOR3& origin, WydVECTOR3& direction) const
{
	const auto width = static_cast<std::int64_t>(m_dwScreenWidth) - m_nWidthShift;
	const auto height = static_cast<std::int64_t>(m_dwScreenHeight) - m_nHeightShift;
	const float projectionX = m_matProj.m[0][0];
	const float projectionY = m_matProj.m[1][1];
	if (!g_pCursor || width <= 0 || height <= 0 || projectionX == 0.0f || projectionY == 0.0f ||
		!std::isfinite(projectionX) || !std::isfinite(projectionY))
		return false;

	WydMATRIX inverse;
	if (!WydMatrixInverse(&inverse, nullptr, &m_matView))
		return false;

	const float x = (2.0f * g_pCursor->m_nPosX / static_cast<float>(width) - 1.0f) / projectionX;
	const float y = -(2.0f * g_pCursor->m_nPosY / static_cast<float>(height) - 1.0f) / projectionY;
	const WydVECTOR3 rayOrigin{inverse.m[3][0], inverse.m[3][1], inverse.m[3][2]};
	const WydVECTOR3 rayDirection{
		x * inverse.m[0][0] + y * inverse.m[1][0] + inverse.m[2][0],
		x * inverse.m[0][1] + y * inverse.m[1][1] + inverse.m[2][1],
		x * inverse.m[0][2] + y * inverse.m[1][2] + inverse.m[2][2]};
	const auto finite = [](const WydVECTOR3& value) {
		return std::isfinite(value.x) && std::isfinite(value.y) && std::isfinite(value.z);
	};
	if (!finite(rayOrigin) || !finite(rayDirection) ||
		(rayDirection.x == 0.0f && rayDirection.y == 0.0f && rayDirection.z == 0.0f))
		return false;

	origin = rayOrigin;
	direction = rayDirection;
	return true;
}
