#include "pch.h"
#include "TMObject.h"
#include "MapRegion.h"
#include "TMGlobal.h"
#include "TMSkinMesh.h"
#include "Basedef.h"
#include "TMLog.h"
#include "TMCamera.h"
#include "TMMesh.h"
#include "TMGround.h"
#include "TMSky.h"
#include "../../render/effects/core/EffectVisibility.h"
#include "../../render/d3d11/FrameRenderer11.h"

namespace
{
// Entry 0 is the object position. Entries 1..8 are the corners: X alternates,
// Z changes every two entries and Y after four.
void BoxCorners(WydVECTOR3 (&corners)[9], const WydVECTOR3& center, const WydVECTOR3& nearLow, const WydVECTOR3& farHigh)
{
	corners[0] = center;
	for (int i = 0; i < 8; ++i)
		corners[i + 1] = { center.x + (i & 1 ? farHigh.x : nearLow.x), center.y + (i & 4 ? farHigh.y : nearLow.y),
			center.z + (i & 2 ? farHigh.z : nearLow.z) };
}

// Corners of the mesh box after the rotation and the scale of the object.
void MeshCorners(WydVECTOR3 (&corners)[9], const WydVECTOR3& center, float angle, const TMMesh& mesh, float scale)
{
	BoxCorners(corners, center, { mesh.m_fMinX, mesh.m_fMinZ, -mesh.m_fMinY }, { mesh.m_fMaxX, mesh.m_fMaxZ, -mesh.m_fMaxY });
	WydMATRIX matScale, matPosition, mat;
	WydMatrixScaling(&matScale, mesh.m_fScaleH * scale, mesh.m_fScaleV * scale, mesh.m_fScaleH * scale);
	WydMatrixRotationYawPitchRoll(&mat, angle, -WydToRadian(90), 0);
	WydMatrixMultiply(&mat, &g_pDevice->m_matWorld, &mat);
	WydMatrixMultiply(&mat, &mat, &matScale);
	for (auto& corner : corners)
	{
		WydMATRIX placed;
		WydMatrixTranslation(&matPosition, corner.x, corner.y, corner.z);
		WydMatrixMultiply(&placed, &mat, &matPosition);
		corner = { placed._41, placed._42, placed._43 };
	}
}
}

TMObject::TMObject()
	: TreeNode(0)
{
	ResetObject();
}

TMObject::~TMObject()
{
	if (g_pObjectManager->m_pTargetObject == this)
		g_pObjectManager->m_pTargetObject = nullptr;

	SAFE_DELETE(m_pSkinMesh);
}

int TMObject::InitObject()
{
	return 1;
}

void TMObject::InitPosition(float fX, float fY, float fZ)
{
	SetPosition(fX, fY, fZ);
}

void TMObject::InitAngle(float fYaw, float fPitch, float fRoll)
{
	SetAngle(fYaw, fPitch, fRoll);
}

void TMObject::SetPosition(float fX, float fY, float fZ)
{
	m_vecPosition.x = fX;
	m_vecPosition.y = fZ;
	m_fHeight = fY;

	if (m_pSkinMesh != nullptr)
		m_pSkinMesh->SetPosition(fX, fY, fZ);
}

void TMObject::SetAngle(float fYaw, float fPitch, float fRoll)
{
	m_fAngle = fPitch;
	if (m_pSkinMesh)
		m_pSkinMesh->SetAngle(fYaw, fPitch, fRoll);
}

int TMObject::FrameMove(unsigned int dwServerTime)
{
	if (!isVisualKey() && m_dwObjType != 3)
		return 0;

	dwServerTime = g_pTimerManager->GetServerTime();

	// Four objects of the map stand on the ground level, not on the terrain.
	struct Fixed { unsigned int type; int x, y; };
	static constexpr Fixed kGroundLevel[]{ { 443, 2540, 2086 }, { 454, 2542, 2090 }, { 454, 2540, 2082 }, { 449, 2540, 2094 } };
	for (const auto& fixed : kGroundLevel)
		if (m_dwObjType == fixed.type && (int)m_vecPosition.x == fixed.x && (int)m_vecPosition.y == fixed.y)
			m_fHeight = 0.0f;

	return 1;
}

int TMObject::Render()
{
	if (g_bHideBackground == 1)
		return 0;
	const auto scene = g_pCurrentScene->GetSceneType();
	const bool fieldScene = scene == ESCENE_TYPE::ESCENE_FIELD;
	if (!fieldScene && !isVisualKey())
	{
		if (m_dwObjType != 1562)
			return 0;
		if (scene != ESCENE_TYPE::ESCENE_SELCHAR)
			return 0;
	}
	if (m_dwObjType == -1)
		return 1;
	if (m_bNullObj == 1)
		return 1;
	if (!fieldScene && !IsVisible())
		return 1;

	auto* mesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 3_min);
	if (!mesh)
		return 0;
	if (fieldScene && !FrameRenderer11::IsStaticObjectInView(*mesh,
		m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle, *g_pDevice))
		return 1;

	WydMaterial materials{};
	WydColorValue color;
	if (!RenderDevice::m_bDungeon || RenderDevice::m_bDungeon == 3 || RenderDevice::m_bDungeon == 4)
	{
		color.r = 0.69999999f;
		color.g = 0.69999999f;
		color.b = 0.69999999f;
		color.a = 1.0f;
		materials.Emissive.r = 0.30000001f;
		materials.Emissive.g = 0.30000001f;
		materials.Emissive.b = 0.30000001f;
		materials.Emissive.a = 1.0f;
		materials.Diffuse.r = 0.69999999f;
		materials.Diffuse.g = 0.69999999f;
		materials.Diffuse.b = 0.69999999f;
		materials.Diffuse.a = 1.0f;
		materials.Specular.r = 0.69999999f;
		materials.Specular.g = 0.69999999f;
		materials.Specular.b = 0.69999999f;
		materials.Specular.a = 1.0f;
		materials.Power = 0.0;
	}
	else
	{
		WydColorValue result = g_pCurrentScene->GroundGetColor(m_vecPosition);
		MixRgb(result, result, 0.5f, g_pDevice->m_colorLight, 0.5f);
		result.a = 1.0f;
		materials.Diffuse = result;
		materials.Specular = { 1.0f, 1.0f, 1.0f, 1.0f };
		materials.Emissive.a = 1.0f;
		// The native material uses the blended red intensity in all emissive channels.
		materials.Emissive.r = (float)(g_pDevice->m_colorBackLight.r * 0.3f) + (float)(result.r * 0.4f);
		materials.Emissive.g = (float)(g_pDevice->m_colorBackLight.g * 0.3f) + (float)(result.r * 0.4f);
		materials.Emissive.b = (float)(g_pDevice->m_colorBackLight.b * 0.3f) + (float)(result.r * 0.4f);
	}


	int nAlpha = 0;
	if (fieldScene)
	{
		const auto cell = map_region::CellOf(m_vecPosition);
		if (m_bAlphaObj == 1 || (cell.x == 31 && cell.y == 31) ||
			map_region::IsKefraCastle(cell) ||
			((cell.x == 13 || cell.x == 14) && cell.y == 28))
		{
			nAlpha = isCamPos();
			if (nAlpha)
				m_nAlpha = nAlpha;
		}
	}

	if (m_nAlpha != 0)
	{
		if (!nAlpha)
		{
			if (m_AlphaColor >= 0.94999999f)
			{
				m_AlphaColor = 1.0f;
				m_nAlpha = 0;
			}
			else
				m_AlphaColor += 0.05f;
		}
		else if (m_AlphaColor <= 0.75f)
			m_AlphaColor = 0.69999999f;
		else
			m_AlphaColor -= 0.02f;;

		color.b = 0.69f;
		color.g = 0.69f;
		color.r = 0.69f;
		color.a = m_AlphaColor;
		materials.Diffuse.r = 0.69f;
		materials.Diffuse.g = 0.69f;
		materials.Diffuse.b = 0.69f;
		materials.Diffuse.a = color.a;

	}
	else
	{
		m_AlphaColor = 1.0f;
	}

	const bool cutout = (mesh->TextureAlpha(*g_pTextureManager) != 'N') ||
		(m_dwObjType >= 156 && m_dwObjType <= 185);
	const bool reflective = m_dwObjType == 1934 || m_dwObjType == 1976 || m_dwObjType == 1977;
	const int reflection = reflective && g_pCurrentScene->m_pSky ? g_pCurrentScene->m_pSky->m_nTextureIndex : -1;
	if (auto* renderer = g_pDevice->NativeFrame())
		renderer->DrawStaticObject(*mesh, m_vecPosition.x, m_fHeight, m_vecPosition.y, m_fAngle,
			materials, m_nAlpha != 0, cutout, nAlpha == 2 && !m_bAlphaObj, reflection, *g_pDevice,
			*g_pTextureManager);

	return 1;
}

bool TMObject::IsSceneryVisible()
{
	m_bVisible = m_pSkinMesh && isVisualKey() &&
		FrameRenderer11::IsSceneryInView(*m_pSkinMesh, *g_pDevice);
	return m_bVisible != 0;
}

int TMObject::IsVisible()
{
	if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR)
	{
		if (m_dwObjType == 1562)
		{
			m_bVisible = 1;
			return 1;
		}
		if (m_dwObjType == 3)
		{
			m_bVisible = 1;
			return 1;
		}
		if (m_dwObjType == 506)
		{
			m_bVisible = 1;
			return 1;
		}
	}

	TMMesh * pMesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 3_min);
	if (pMesh == nullptr)
	{
		m_bVisible = 0;
		return 0;
	}

	TMCamera* pCamera = g_pObjectManager->m_pCamera;
	WydVECTOR3 VecCam = WydVECTOR3(pCamera->m_cameraPos.x, pCamera->m_cameraPos.z, pCamera->m_cameraPos.y);
	WydVECTOR3 Vec = WydVECTOR3(m_vecPosition.x, m_vecPosition.y, m_fHeight) - VecCam;

	if (pMesh->m_fRadius >= WydVec3Length(&Vec))
	{
		m_bVisible = 1;
		return 1;
	}

	auto pV2 = WydVECTOR3(pCamera->m_vecCamDir.x, pCamera->m_vecCamDir.z, pCamera->m_vecCamDir.y);
	if (WydVec3Dot(&Vec, &pV2) <= 0.0f)
	{
		m_bVisible = 0;
		return 0;
	}

	m_bVisible = IsInView();

	return m_bVisible;
}

int TMObject::IsInTown()
{
	int nX4 = (int)m_vecPosition.x / 4;
	int nY4 = (int)m_vecPosition.y / 4;
	
	if (nY4 < 1024 && nX4 < 1024 && nY4 >= 0 && nX4 >= 0)
		return (g_pAttribute[nY4][nX4] & 1) != 0;

	LOG_WRITELOG("\nWrong Position [X:%d Y:%d]\n", nX4, nY4);

	// During a scene transition the camera can have no focus; the critical
	// error report below compares against the focused position.
	TMObject* pFocused = g_pObjectManager->m_pCamera ? g_pObjectManager->m_pCamera->GetFocusedObject() : nullptr;
	if (pFocused == nullptr)
		return 0;

	TMVector2 vec = pFocused->m_vecPosition;

	int nMyX128 = (int)vec.x / 128;
	int nMyY128 = (int)vec.y / 128;

	if (nMyX128 == 13 && nMyY128 == 31 || nMyX128 == 14 && nMyY128 == 30 || nMyX128 == 15 && nMyY128 == 31 || nMyX128 == 18 && nMyY128 == 30)
	{
		g_pCurrentScene->m_bCriticalError = 0;
	}
	else
	{
		if (!g_pCurrentScene->m_bCriticalError)
			g_pCurrentScene->LogMsgCriticalError(6, m_dwID, m_dwObjType, (int)m_vecPosition.x, (int)m_vecPosition.y);
		
		g_pCurrentScene->m_bCriticalError = 1;
	}

	return 0;
}

int TMObject::IsInPKZone()
{
	int nX4 = (int)m_vecPosition.x / 4;
	int nY4 = (int)m_vecPosition.y / 4;

	if (nY4 < 1024 && nX4 < 1024 && nY4 >= 0 && nX4 >= 0)
		return (g_pAttribute[nY4][nX4] & 0x40) != 0;

	LOG_WRITELOG("\nWrong Position [X:%d Y:%d]\n", nX4, nY4);

	if (!g_pCurrentScene->m_bCriticalError)
		g_pCurrentScene->LogMsgCriticalError(7, m_dwID, m_dwObjType, (int)m_vecPosition.x, (int)m_vecPosition.y);
	
	g_pCurrentScene->m_bCriticalError = 1;
	return 0;
}

int TMObject::IsInCastleZone2()
{
	int nX = (int)m_vecPosition.x;
	int nY = (int)m_vecPosition.y;

	if (nX >> 7 == 8 && nY >> 7 == 13 || 
		nX >> 7 == 8 && nY >> 7 == 15 || 
		nX >> 7 == 8 && nY >> 7 == 16 || 
		nX >> 7 == 9 && nY >> 7 == 15 || 
		nX >> 7 == 9 && nY >> 7 == 16)
		return 1;

	return 0;
}

int TMObject::IsInHouse()
{
	int nX4 = (int)m_vecPosition.x / 4;
	int nY4 = (int)m_vecPosition.y / 4;
	if (nY4 < 1024 && nX4 < 1024 && nY4 >= 0 && nX4 >= 0)
		return (g_pAttribute[nY4][nX4] & 8) != 0;

	LOG_WRITELOG("\nWrong Position [X:%d Y:%d]\n", nX4, nY4);

	if (!g_pCurrentScene->m_bCriticalError)
			g_pCurrentScene->LogMsgCriticalError(9, m_dwID, m_dwObjType, (int)m_vecPosition.x, (int)m_vecPosition.y);

	g_pCurrentScene->m_bCriticalError = 1;
	return 0;
}

int TMObject::IsInView()
{
	TMCamera* pCamera = g_pObjectManager->m_pCamera;
	TMMesh* pMesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 3_min);
	if (!pMesh)
		return 0;

	WydVECTOR3 vPosTransformed[9]{};
	WydVECTOR3 vecPos[9]{};

	WydVECTOR3 vecCenter = WydVECTOR3(m_vecPosition.x, 0.0f, m_vecPosition.y);

	WydVECTOR3 vTemp = vecCenter - WydVECTOR3(pCamera->m_cameraPos.x, 0.0f, pCamera->m_cameraPos.z);
	const float reach = (std::max)(g_pDevice->m_fFogEnd, effect_visibility::FieldReach());
	if (WydVec3Length(&vTemp) > reach + pMesh->m_fRadius)
		return 0;

	if (m_dwObjType == 3)
	{
		const float side = (pMesh->m_fRadius * pMesh->m_fScaleH) * m_fScale;
		const float up = (pMesh->m_fRadius * pMesh->m_fScaleV) * m_fScale;
		BoxCorners(vecPos, { m_vecPosition.x, m_fHeight, m_vecPosition.y }, { -side, -up, side }, { side, up, -side });
	}
	else
	{
		MeshCorners(vecPos, { m_vecPosition.x, m_fHeight, m_vecPosition.y }, m_fAngle, *pMesh, m_fScale);
	}

	int bFront = 0;
	for (int i = 0; i < 9; ++i)
	{
		vTemp = vecPos[i] - WydVECTOR3(pCamera->m_cameraPos.x, pCamera->m_cameraPos.y, pCamera->m_cameraPos.z);
		if (reach + 3.0f > WydVec3Length(&vTemp))
		{
			WydVec3Project(&vPosTransformed[i], &vecPos[i], &g_pDevice->m_viewport, &g_pDevice->m_matProj, &g_pDevice->m_matView,	&g_pDevice->m_matWorld);

			if (vPosTransformed[i].z >= -0.01f && vPosTransformed[i].z < 1.0f)
			{
				int vPosInX = (int)vPosTransformed[i].x;
				int vPosInY = (int)vPosTransformed[i].y;
				if (vPosInX > 0	&& vPosInX < (int)g_pDevice->m_viewport.Width && 
					vPosInY > 0 && vPosInY < (int)g_pDevice->m_viewport.Height)
				{
					return 1;
				}
			}

			if (i == 0 && vPosTransformed[i].z < 1.0f)
				bFront = 1;
		}
	}

	if (bFront != 1)
		return 0;

	RECT rcRect;
	SetRect(&rcRect, (int)vPosTransformed[0].x, (int)vPosTransformed[0].y, (int)vPosTransformed[0].x, (int)vPosTransformed[0].y);
	RECT WinRect;
	SetRect(&WinRect, 0, 0, g_pDevice->m_viewport.Width, g_pDevice->m_viewport.Height);

	for (int i = 1; i < 9; ++i)
	{
		if (rcRect.left > (int)vPosTransformed[i].x)
			rcRect.left = (int)vPosTransformed[i].x;

		if (rcRect.top > (int)vPosTransformed[i].y)
			rcRect.top = (int)vPosTransformed[i].y;

		if (rcRect.right < (int)vPosTransformed[i].x)
			rcRect.right = (int)vPosTransformed[i].x;

		if (rcRect.bottom < (int)vPosTransformed[i].y)
			rcRect.bottom = (int)vPosTransformed[i].y;
	}

	RECT returnRect;
	return IntersectRect(&returnRect, &rcRect, &WinRect) == 1;
}

int TMObject::RegisterMask(TMGround* pGround, float fX, float fY)
{
	if (!pGround || m_nMaskIndex < 0 || m_nMaskIndex >= MAX_OBJECT_MASK)
		return 0;

	char cTempMask[16][16];
	memset(cTempMask, 0, sizeof(cTempMask));

	float revAngle = WydToRadian(180) - m_fAngle * -1.0f;
	for (int y = 0; y < 16; ++y)
	{
		for (int x = 0; x < 16; ++x)
		{
			float fx = (float)x + 0.5f - 7.5f;
			float fy = (float)y + 0.5f - 7.5f;
			float tx = (cos(revAngle) * fx) - (sin(revAngle) * fy);
			float ty = (sin(revAngle) * fx) + (cos(revAngle) * fy);

			int intx = (int)(tx + 7.5f);
			int inty = (int)(ty + 7.5f);

			if (intx >= 0 && inty >= 0 && intx < 16 && inty < 16)
				cTempMask[y][x] = MeshManager::m_aObjectMask[m_nMaskIndex][inty][intx];
		}
	}

	int nBaseX = (int)fX - 7;
	int nBaseY = (int)fY - 7;

	for (int y = 0; y < 16; ++y)
	{
		for (int i = 0; i < 16; ++i)
		{
			const int maskX = i + nBaseX;
			const int maskY = y + nBaseY;
			if (maskX >= 0 && maskX < 128 && maskY >= 0 && maskY < 128 && cTempMask[y][i])
			{
				int nTemp = (int)((m_fHeight / 0.1f) + (float)(3 * cTempMask[y][i]));
				if (m_fHeight > 0.0f)
					++nTemp;
				if (nTemp > 127)
					nTemp = 127;
				if ((char)nTemp > pGround->m_pMaskData[maskY][maskX])
					pGround->m_pMaskData[maskY][maskX] = nTemp;
			}
		}
	}

	return 1;
}

int TMObject::IsMouseOver()
{
	return 0;
}

int TMObject::isVisualKey()
{
	return m_bCheckKey != 1 || 
		InCameraSector(kAllSectors);
}

int TMObject::isCamPos()
{
	TMMesh *pMesh = g_pMeshManager->GetCommonMeshData(m_dwObjType, 0, 3_min);
	if (!pMesh)
		return 0;

	if (g_pCurrentScene->GroundGetMask(m_vecPosition) < 126)
		return 0;

	TMCamera* pCamera = g_pObjectManager->m_pCamera;
	if (pCamera == nullptr || pCamera->m_pFocusedObject == nullptr)
		return 0;

	WydVECTOR3 VecCenter = WydVECTOR3(pCamera->m_pFocusedObject->m_vecPosition.x, pCamera->m_pFocusedObject->m_vecPosition.y, pCamera->m_pFocusedObject->m_fHeight);
	WydVECTOR3 Vec = WydVECTOR3(m_vecPosition.x, m_vecPosition.y, m_fHeight) - VecCenter;

	auto pV2 = WydVECTOR3(pCamera->m_vecCamDir.x, pCamera->m_vecCamDir.z, pCamera->m_vecCamDir.y);
	if (WydVec3Dot(&Vec, &pV2) > 0.0f)
		return 0;

	WydVECTOR3 CamPos(pCamera->m_cameraPos.x, pCamera->m_cameraPos.y, pCamera->m_cameraPos.z);
	WydVECTOR3 CamDir(pCamera->m_vecCamDir.x, pCamera->m_vecCamDir.y, pCamera->m_vecCamDir.z);

	WydVECTOR3 vecPos[9]{};
	MeshCorners(vecPos, { m_vecPosition.x, m_fHeight, m_vecPosition.y }, m_fAngle, *pMesh, 1.0f);

	const PickRay view{ CamPos, CamDir };
	static constexpr unsigned char kTriangles[][3]{ { 1, 2, 5 }, { 5, 6, 1 }, { 1, 4, 6 }, { 6, 8, 4 }, { 3, 4, 7 },
		{ 7, 8, 4 }, { 1, 3, 5 }, { 5, 7, 3 } };
	int nAlpha = 0;
	for (const auto& triangle : kTriangles)
		if (view.Hits(vecPos[triangle[0]], vecPos[triangle[1]], vecPos[triangle[2]]))
		{
			nAlpha = 1;
			break;
		}

	if (nAlpha == 1)
	{
		TMVector2 Position(CamPos.x, CamPos.z);
		if (g_pCurrentScene->GroundGetMask(Position) > 125)
			nAlpha = 2;
	}

	return nAlpha;
}

void TMObject::ResetObject()
{
	m_dwID = -1;
	m_bCheckKey = 1;
	m_dwObjType = -1;
	m_pSkinMesh = 0;
	m_bVisible = 0;
	m_bNullObj = 0;
	m_fAngle = 0.0;
	m_fScale = 1.0f;
	m_vecSkinPos = TMVector3(0.0f, 0.0, 0.0f);
	m_nTextureSetIndex = -1;
	m_nMaskIndex = -1;

	// CFrame writes all eleven bone positions, including entry 10.
	for (auto& vecTempPos : m_vecTempPos)
	{
		vecTempPos = TMVector3(0.0f, 0.0, 0.0f);
	}

	m_nAlpha = 0;
	m_AlphaColor = 0.0;
	m_bAlphaObj = 0;
	m_cDeleted = 0;
	m_dwKey = -1;

	m_vecPosition = TMVector2(0.0f, 0.0f);

	m_fHeight = 0.0;
	m_nSkinMeshType = 0;
}
