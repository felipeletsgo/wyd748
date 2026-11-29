#include "pch.h"
#include "LightingProfile.h"
#include "ClientSettings.h"
#include "NativeInventoryLighting.h"
#include <cstring>
// RenderDevice split by responsibility; device lifecycle stays in RenderDevice.cpp.
#include "RenderDevice.h"
#include "TMGlobal.h"
#include "TMFieldScene.h"
#include "TMCamera.h"
#include "../../render/d3d11/FrameRenderer11.h"

void RenderDevice::SetRenderState(D3DRENDERSTATETYPE State, DWORD Value)
{
	if (static_cast<unsigned>(State) < std::size(m_dwRenderStateList))
		m_dwRenderStateList[State] = Value;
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
		constexpr bool inventoryLighting = false;
		if (inventoryLighting)
		{
			native_inventory_lighting::Prepare(m_light);
		}
		else
		{
			m_light[0].Diffuse = m_colorLight;
			m_light[0].Specular = m_colorLight;
			m_light[1].Diffuse = m_colorBackLight;
			m_light[1].Specular = m_colorBackLight;

			if (g_pCurrentScene != nullptr && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)
			{
				if (static_cast<TMFieldScene*>(g_pCurrentScene)->m_bShowBoss == 1)
				{
					m_light[0].Diffuse.a = 0.0;
					m_light[0].Diffuse.b = 0.0;
					m_light[0].Diffuse.g = 0.0;
					m_light[0].Diffuse.r = 0.0;
					m_light[0].Specular.a = 0.0;
					m_light[0].Specular.b = 0.0;
					m_light[0].Specular.g = 0.0;
					m_light[0].Specular.r = 0.0;
				}
				static_cast<TMFieldScene*>(g_pCurrentScene)->m_bShowBoss = 0;
			}
		}
		m_light[0].Direction = WydVECTOR3(1.0f, -1.0f, -1.0f);
		m_light[1].Direction = WydVECTOR3(0.0f, 0.0f, 1.0f);



		if (inventoryLighting)
		{
			SetRenderState(D3DRS_ALPHAREF, native_inventory_lighting::AlphaReference(m_dwBitCount));
			SetRenderState(D3DRS_CLIPPING, 0);
		}
		else if (g_pDevice->m_iVGAID == 1)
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
		SetRenderState(D3DRS_AMBIENT, inventoryLighting ? native_inventory_lighting::Ambient : g_LightingProfile.AmbientColor());
		SetRenderState(D3DRS_ZENABLE, 1);
		SetRenderState(D3DRS_ZFUNC, 4);
		SetRenderState(D3DRS_ZWRITEENABLE, 1);
		SetRenderState(D3DRS_LIGHTING, 1);
		SetRenderState(D3DRS_SPECULARENABLE, 0);
		SetRenderState(D3DRS_CULLMODE, 3);
		SetRenderState(D3DRS_SHADEMODE, 2);
		SetRenderState(D3DRS_COLORVERTEX, 1);
		SetRenderState(D3DRS_NORMALIZENORMALS, 1);
		SetRenderState(D3DRS_DITHERENABLE, 1);
		SetRenderState(D3DRS_SRCBLEND, 2);
		SetRenderState(D3DRS_DESTBLEND, 6);
		SetRenderState(D3DRS_FOGENABLE, m_bFog);
		SetRenderState(D3DRS_RANGEFOGENABLE, 0);

		m_dwActualClearColor = m_dwClearColor;
		const float sightLength = g_pApp->m_pObjectManager->m_pCamera->m_fSightLength;
		const float fogStart = m_fFogStart + sightLength - 8.0f;
		const float fogEnd = m_fFogEnd + sightLength - 15.0f;

		m_sceneFog = {m_dwClearColor, fogStart, fogEnd};
		SetRenderState(D3DRS_DIFFUSEMATERIALSOURCE, 1);
		SetRenderState(D3DRS_SPECULARMATERIALSOURCE, inventoryLighting ? 2 : 1);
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

void RenderDevice::GetPickRayVector(WydVECTOR3* pRickRayOrig, WydVECTOR3* pPickRayDir)
{
	WydVECTOR3 v;
	v.x = (((2.0f * g_pCursor->m_nPosX) / (float)(m_dwScreenWidth - m_nWidthShift)) - 1.0f) / m_matProj.m[0][0];
	v.y = -(((2.0f * g_pCursor->m_nPosY) / (float)(m_dwScreenHeight - m_nHeightShift)) - 1.0f) / m_matProj.m[1][1];
	v.z = 1.0f;

	WydMATRIX matViewInv;
	WydMatrixInverse(&matViewInv, 0, &m_matView);

	pPickRayDir->x = (float)((v.x * matViewInv.m[0][0]) + (v.y * matViewInv.m[1][0]) + (v.z * matViewInv.m[2][0]));
	pPickRayDir->y = (float)((v.x * matViewInv.m[0][1]) + (v.y * matViewInv.m[1][1]) + (v.z * matViewInv.m[2][1]));
	pPickRayDir->z = (float)((v.x * matViewInv.m[0][2]) + (v.y * matViewInv.m[1][2]) + (v.z * matViewInv.m[2][2]));

	pRickRayOrig->x = matViewInv.m[3][0];
	pRickRayOrig->y = matViewInv.m[3][1];
	pRickRayOrig->z = matViewInv.m[3][2];
}
