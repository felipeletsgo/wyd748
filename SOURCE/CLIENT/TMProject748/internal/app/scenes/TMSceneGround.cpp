#include "pch.h"
#include "RenderDevice.h"
#include "ClientSettings.h"
// TMScene split by responsibility; the scene lifecycle and dispatch stay in TMScene.cpp.
#include "SControlContainer.h"
#include "SGrid.h"
#include "UIBinary.h"
#include "TMGround.h"
#include "TerrainQueryPolicy.h"
#include "HeightWindowBounds.h"
#include "TMHouse.h"
#include "TMSky.h"
#include "TMSun.h"
#include "TMLight.h"
#include "TMCamera.h"
#include "TMObjectContainer.h"
#include "TMItem.h"
#include "TMGate.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "TMScene.h"
#include "TMFieldScene.h"
#include "TMEffectFirework.h"
#include "TMSnow.h"
#include "TMRain.h"
#include "WYD748Assets.h"

int TMScene::GroundNewAttach(EDirection eDir)
{
	if (m_bCriticalError == 1 || !m_pGround)
		return 0;

	int x{};
	int y{};

	if (eDir == EDirection::EDIR_LEFT)
	{
		if (m_pGround->m_pLeftGround || m_pGround->m_cLeftEnable != 1)
			return 0;

		x = m_pGround->m_vecOffsetIndex.x - 1;
		y = m_pGround->m_vecOffsetIndex.y;
	}
	else if (eDir == EDirection::EDIR_RIGHT)
	{
		if (m_pGround->m_pRightGround || m_pGround->m_cRightEnable != 1)
			return 0;

		x = m_pGround->m_vecOffsetIndex.x + 1;
		y = m_pGround->m_vecOffsetIndex.y;
	}
	else if (eDir == EDirection::EDIR_UP)
	{
		if (m_pGround->m_pUpGround || m_pGround->m_cUpEnable != 1)
			return 0;

		x = m_pGround->m_vecOffsetIndex.x;
		y = m_pGround->m_vecOffsetIndex.y - 1;
	}
	else if (eDir == EDirection::EDIR_DOWN)
	{
		if (m_pGround->m_pDownGround || m_pGround->m_cDownEnable != 1)
			return 0;

		x = m_pGround->m_vecOffsetIndex.x;
		y = m_pGround->m_vecOffsetIndex.y + 1;
	}

	// Object creation uses the loaded field's class. Restore the active field
	// class when the synchronous prefetch ends, including on failure.
	const struct RestoreDungeonClass
	{
		int active = RenderDevice::m_bDungeon;
		~RestoreDungeonClass() { RenderDevice::m_bDungeon = active; }
	} restoreDungeonClass;

	// Clear the scratch height map only for an attach that can proceed; a
	// present or disabled neighbor returns above without the 16 KB clear.
	static char heightMapData[128][128]{};
	memset(heightMapData, 0, sizeof(heightMapData));

	char fileNameTrn[128]{};
	char fileNameDat[128]{};

	sprintf_s(fileNameTrn, "Env\\Field%02d%02d.trn", x, y);
	sprintf_s(fileNameDat, "Env\\Field%02d%02d.dat", x, y);

	int gId = (m_nCurrentGroundIndex + 1) % 2;

	if (m_pGroundList[gId])
	{
		if (m_pGroundList[gId]->m_vecOffsetIndex.x == m_pGround->m_vecOffsetIndex.x + 1 &&
			m_pGroundList[gId]->m_vecOffsetIndex.y == m_pGround->m_vecOffsetIndex.y)
		{
			for (int i = 0; i < 128; ++i)
				memcpy(heightMapData[i], m_HeightMapData[i], 128);
		}
		else if (m_pGroundList[gId]->m_vecOffsetIndex.x == m_pGround->m_vecOffsetIndex.x &&
			m_pGroundList[gId]->m_vecOffsetIndex.y == m_pGround->m_vecOffsetIndex.y + 1)
		{
			for (int i = 0; i < 128; ++i)
				memcpy(heightMapData[i], m_HeightMapData[i], 128);
		}
		else if (m_pGroundList[gId]->m_vecOffsetIndex.x == m_pGround->m_vecOffsetIndex.x - 1 &&
			m_pGroundList[gId]->m_vecOffsetIndex.y == m_pGround->m_vecOffsetIndex.y)
		{
			for (int i = 0; i < 128; ++i)
				memcpy(heightMapData[i], &m_HeightMapData[i][128], 128);
		}
		else if (m_pGroundList[gId]->m_vecOffsetIndex.x == m_pGround->m_vecOffsetIndex.x &&
			m_pGroundList[gId]->m_vecOffsetIndex.y == m_pGround->m_vecOffsetIndex.y - 1)
		{
			for (int i = 0; i < 128; ++i)
				memcpy(heightMapData[i], m_HeightMapData[i + 128], 128);
		}
	}
	else
	{
		for (int i = 0; i < 128; ++i)
			memcpy(heightMapData[i], m_HeightMapData[i], 128);
	}

	TMGround* cachedGround = nullptr;
	TMObjectContainer* cachedObjects = nullptr;
	const bool fromCache = TakeCachedField(x, y, cachedGround, cachedObjects);
	auto pGround = fromCache ? cachedGround : new TMGround();

	if (!fromCache && !pGround->LoadTileMap(fileNameTrn))
	{
		LOG_WRITELOG("TerrainFile Not Found or Invalid : %s\r\n", fileNameTrn);
		if (!m_bCriticalError)
			LogMsgCriticalError(10, 0, 0, 0, 0);
		m_bCriticalError = 1;
		delete pGround;
		return 0;
	}
	if (pGround->m_vecOffsetIndex.x != x || pGround->m_vecOffsetIndex.y != y)
	{
		LOG_WRITELOG("TerrainFile Position Mismatch : %s\r\n", fileNameTrn);
		if (!m_bCriticalError)
			LogMsgCriticalError(10, 0, 0, 0, 0);
		m_bCriticalError = 1;
		SAFE_DELETE(cachedObjects);
		delete pGround;
		return 0;
	}

	// The replaced neighbor goes to the field cache (or is deleted).
	ReleaseFieldSlot(gId);
	if (fromCache)
		RenderDevice::m_bDungeon = pGround->m_bDungeon; // LoadTileMap side effect

	m_pGroundList[gId] = pGround;

	m_pGroundObjectContainer->AddChild(m_pGroundList[gId]);

	// Attach must precede object creation: light effects in Field*.dat use
	// GroundGetColor/GroundSetColor through the scene's neighbor links.
	FileTileInfo previousBorder[64]{};
	TMVector3 previousNormals[64]{};
	const bool changesCurrentBorder =
		eDir == EDirection::EDIR_LEFT || eDir == EDirection::EDIR_UP;
	if (changesCurrentBorder)
	{
		for (int i = 0; i < 64; ++i)
		{
			const int index = eDir == EDirection::EDIR_LEFT ? i * 64 : i;
			previousBorder[i] = m_pGround->m_TileMapData[index];
			previousNormals[i] = m_pGround->m_TileNormalVector[index];
		}
	}

	if (!m_pGroundList[m_nCurrentGroundIndex] ||
		!m_pGroundList[m_nCurrentGroundIndex]->Attach(m_pGroundList[gId]))
	{
		SAFE_DELETE(cachedObjects); // objects go before their ground
		SAFE_DELETE(m_pGroundList[gId]);
		LOG_WRITELOG("TerrainFile Attach Failed : %s\r\n", fileNameTrn);
		if (!m_bCriticalError)
			LogMsgCriticalError(10, 0, 0, 0, 0);
		m_bCriticalError = 1;
		return 0;
	}

	m_pObjectContainerList[gId] = fromCache ? cachedObjects : new TMObjectContainer(m_pGroundList[gId]);

	if (!fromCache && !m_pObjectContainerList[gId]->Load(fileNameDat))
	{
		SAFE_DELETE(m_pObjectContainerList[gId]);
		if (m_pGround->m_pLeftGround == m_pGroundList[gId])
			m_pGround->m_pLeftGround = nullptr;
		if (m_pGround->m_pRightGround == m_pGroundList[gId])
			m_pGround->m_pRightGround = nullptr;
		if (m_pGround->m_pUpGround == m_pGroundList[gId])
			m_pGround->m_pUpGround = nullptr;
		if (m_pGround->m_pDownGround == m_pGroundList[gId])
			m_pGround->m_pDownGround = nullptr;
		if (changesCurrentBorder)
		{
			for (int i = 0; i < 64; ++i)
			{
				const int index = eDir == EDirection::EDIR_LEFT ? i * 64 : i;
				m_pGround->m_TileMapData[index] = previousBorder[i];
				m_pGround->m_TileNormalVector[index] = previousNormals[i];
			}
		}

		SAFE_DELETE(m_pGroundList[gId]);

		LOG_WRITELOG("DataFile Not Found : %s\r\n", fileNameDat);

		if (!m_bCriticalError)
			LogMsgCriticalError(12, 0, 0, 0, 0);

		m_bCriticalError = 1;
		return 0;
	}

	if (m_pObjectContainerList[m_nCurrentGroundIndex])
	{
		if (eDir == EDirection::EDIR_DOWN)
			m_pObjectContainerList[m_nCurrentGroundIndex]->SetPrevNode(m_pObjectContainerList[gId]);
		else
			m_pObjectContainerList[m_nCurrentGroundIndex]->SetNextNode(m_pObjectContainerList[gId]);
		if (fromCache)
			cachedObjects->SetFloatEffectContainer(m_pEffectContainer);
	}

	g_pTextureManager->ReleaseNotUsingTexture();

	memset(m_HeightMapData, 0, sizeof(m_HeightMapData));

	switch (eDir)
	{
	case EDirection::EDIR_LEFT:
		for (int i = 0; i < 128; ++i)
		{
			memcpy(m_HeightMapData[i], m_pGround->m_pLeftGround->m_pMaskData[i], 128);
			memcpy(&m_HeightMapData[i][128], heightMapData[i], 128);
		}
		g_HeightPosX = (int)m_pGround->m_pLeftGround->m_vecOffset.x;
		g_HeightPosY = (int)m_pGround->m_pLeftGround->m_vecOffset.y;
		break;
	case EDirection::EDIR_RIGHT:
		for (int i = 0; i < 128; ++i)
		{
			memcpy(&m_HeightMapData[i][128], m_pGround->m_pRightGround->m_pMaskData[i], 128);
			memcpy(m_HeightMapData[i], heightMapData[i], 128);
		}
		g_HeightPosX = (int)m_pGround->m_vecOffset.x;
		g_HeightPosY = (int)m_pGround->m_vecOffset.y;
		break;
	case EDirection::EDIR_UP:
		for (int i = 0; i < 128; ++i)
		{
			memcpy(&m_HeightMapData[i], m_pGround->m_pUpGround->m_pMaskData[i], 128);
			memcpy(&m_HeightMapData[i + 128], heightMapData[i], 128);
		}
		g_HeightPosX = (int)m_pGround->m_pUpGround->m_vecOffset.x;
		g_HeightPosY = (int)m_pGround->m_pUpGround->m_vecOffset.y;
		break;
	case EDirection::EDIR_DOWN:
		for (int i = 0; i < 128; ++i)
		{
			memcpy(&m_HeightMapData[i + 128], m_pGround->m_pDownGround->m_pMaskData[i], 128);
			memcpy(&m_HeightMapData[i], heightMapData[i], 128);
		}
		g_HeightPosX = (int)m_pGround->m_vecOffset.x;
		g_HeightPosY = (int)m_pGround->m_vecOffset.y;
		break;
	}

	BASE_ApplyAttribute((char*)m_HeightMapData, 256);

	memcpy(m_GateMapData, m_HeightMapData, sizeof(m_HeightMapData));
	RefreshGroundObjects();


	m_pGround->SetMiniMapData();

	m_nAdjustTime = 0;
	m_dwInitTime = g_pTimerManager->GetServerTime();

	return 1;
}

WydVECTOR3 TMScene::GroundGetPickPos()
{
	WydVECTOR3 vPickPos{ 0.0f, -10000.0f, 0.0f };
	WydVECTOR3 vPickTempPos{ 0.0f, -10000.0f, 0.0f };
	const float focusHeight = m_pMyHuman ? m_pMyHuman->m_fHeight : -9000.0f;

	if (!m_pGround)
		return vPickPos;

	vPickTempPos = m_pGround->GetPickPos();

	if (vPickTempPos.y > -5000.0f && fabsf(focusHeight - vPickTempPos.y) < 4.0f)
		vPickPos = vPickTempPos;

	if (vPickPos.y >= -5000.0f && fabsf(focusHeight - vPickPos.y) < 2.0f)
		return vPickPos;

	if (m_pGround->m_pLeftGround)
	{
		vPickTempPos = m_pGround->m_pLeftGround->GetPickPos();

		const float heightDifference = fabsf(focusHeight - vPickTempPos.y);
		if (vPickTempPos.y > -5000.0f &&
			(heightDifference < fabsf(focusHeight - vPickPos.y) || heightDifference < 4.0f))
		{
			vPickPos = vPickTempPos;

			if (heightDifference < 2.0f)
				return vPickPos;
		}
	}

	if (m_pGround->m_pRightGround)
	{
		vPickTempPos = m_pGround->m_pRightGround->GetPickPos();

		const float heightDifference = fabsf(focusHeight - vPickTempPos.y);
		if (vPickTempPos.y > -5000.0f && heightDifference < fabsf(focusHeight - vPickPos.y))
		{
			vPickPos = vPickTempPos;

			if (heightDifference < 4.0f)
				return vPickPos;
		}
	}

	if (m_pGround->m_pUpGround)
	{
		vPickTempPos = m_pGround->m_pUpGround->GetPickPos();

		const float heightDifference = fabsf(focusHeight - vPickTempPos.y);
		if (vPickTempPos.y > -5000.0f && heightDifference < fabsf(focusHeight - vPickPos.y))
		{
			vPickPos = vPickTempPos;

			if (heightDifference < 4.0f)
				return vPickPos;
		}
	}

	if (m_pGround->m_pDownGround)
	{
		vPickTempPos = m_pGround->m_pDownGround->GetPickPos();

		const float heightDifference = fabsf(focusHeight - vPickTempPos.y);
		if (vPickTempPos.y > -5000.0f && heightDifference < fabsf(focusHeight - vPickPos.y))
		{
			vPickPos = vPickTempPos;

			if (heightDifference < 4.0f)
				return vPickPos;

		}
	}

	return vPickPos;
}

int TMScene::GroundGetTileType(TMVector2 position)
{
	auto* owner = terrain_tile_samples::Owner(m_pGround, position.x, position.y);
	return owner ? owner->GetTileType(position) : 0;
}

bool TMScene::TryActorHeight(TMVector2 position, bool gate, float& height) const
{
	// The unused half of the window contains zeroes, a valid height on loaded terrain.
	if (!terrain_tile_samples::Owner(m_pGround, position.x, position.y))
		return false;
	const int index = height_window::Index(static_cast<int>(position.x), static_cast<int>(position.y),
		g_HeightPosX, g_HeightPosY, 256, 256);
	if (index < 0)
		return false;
	const auto& mask = gate ? m_GateMapData : m_HeightMapData;
	const int sample = mask[index / 256][index % 256];
	if (sample == height_window::BlockedHeight)
		return false;
	height = sample * 0.1f;
	return true;
}

int TMScene::GroundGetMask(TMVector2 vecPosition)
{
	int nXIndex = (int)vecPosition.x - g_HeightPosX;
	int nYIndex = (int)vecPosition.y - g_HeightPosY;

	if (nXIndex < 0)
		nXIndex = 0;

	if (nYIndex < 0)
		nYIndex = 0;

	if (nXIndex >= 256)
		nXIndex = 255;

	if (nYIndex >= 256)
		nYIndex = 255;

	return m_HeightMapData[nYIndex][nXIndex];
}

int TMScene::GroundGetMask(IVector2 vecPosition)
{
	int nXIndex = vecPosition.x - g_HeightPosX;
	int nYIndex = vecPosition.y - g_HeightPosY;

	if (nXIndex < 0)
		nXIndex = 0;

	if (nYIndex < 0)
		nYIndex = 0;

	if (nXIndex >= 256)
		nXIndex = 255;

	if (nYIndex >= 256)
		nYIndex = 255;

	return m_HeightMapData[nYIndex][nXIndex];
}

float TMScene::GroundGetHeight(TMVector2 position)
{
	auto* owner = terrain_tile_samples::Owner(m_pGround, position.x, position.y);
	return owner ? owner->GetHeight(position) : -10000.0f;
}

WydColorValue TMScene::GroundGetColor(TMVector2 vecPosition)
{
	WydColorValue color{ 1.0f, 1.0f, 1.0f, 1.0f };

	if (m_pGround != nullptr)
	{
		if (vecPosition.x >= m_pGround->m_vecOffset.x &&
			vecPosition.x < (m_pGround->m_vecOffset.x + 128.0f) &&
			vecPosition.y >= m_pGround->m_vecOffset.y &&
			vecPosition.y < (m_pGround->m_vecOffset.y + 128.0f))
		{
			color = m_pGround->GetColor(vecPosition);
		}

		else if (m_pGround->m_pLeftGround
			&& vecPosition.x >= m_pGround->m_pLeftGround->m_vecOffset.x
			&& vecPosition.x < (m_pGround->m_pLeftGround->m_vecOffset.x + 128.0f)
			&& vecPosition.y >= m_pGround->m_pLeftGround->m_vecOffset.y
			&& vecPosition.y < (m_pGround->m_pLeftGround->m_vecOffset.y + 128.0f))
		{
			color = m_pGround->m_pLeftGround->GetColor(vecPosition);
		}

		else if (m_pGround->m_pRightGround
			&& vecPosition.x >= m_pGround->m_pRightGround->m_vecOffset.x
			&& vecPosition.x < (m_pGround->m_pRightGround->m_vecOffset.x + 128.0f)
			&& vecPosition.y >= m_pGround->m_pRightGround->m_vecOffset.y
			&& vecPosition.y < (m_pGround->m_pRightGround->m_vecOffset.y + 128.0f))
		{
			color = m_pGround->m_pRightGround->GetColor(vecPosition);
		}

		else if (m_pGround->m_pUpGround
			&& vecPosition.x >= m_pGround->m_pUpGround->m_vecOffset.x
			&& vecPosition.x < (m_pGround->m_pUpGround->m_vecOffset.x + 128.0f)
			&& vecPosition.y >= m_pGround->m_pUpGround->m_vecOffset.y
			&& vecPosition.y < (m_pGround->m_pUpGround->m_vecOffset.y + 128.0f))
		{
			color = m_pGround->m_pUpGround->GetColor(vecPosition);
		}

		else if (m_pGround->m_pDownGround
			&& vecPosition.x >= m_pGround->m_pDownGround->m_vecOffset.x
			&& vecPosition.x < (m_pGround->m_pDownGround->m_vecOffset.x + 128.0f)
			&& vecPosition.y >= m_pGround->m_pDownGround->m_vecOffset.y
			&& vecPosition.y < (m_pGround->m_pDownGround->m_vecOffset.y + 128.0f))
		{
			color = m_pGround->m_pDownGround->GetColor(vecPosition);
		}
	}

	return color;
}

void TMScene::GroundSetColor(TMVector2 vecPosition, unsigned int dwColor)
{
	if (!m_pGround)
		return;

	if (vecPosition.x >= m_pGround->m_vecOffset.x && vecPosition.x < (m_pGround->m_vecOffset.x + 128.0f) &&
		vecPosition.y >= m_pGround->m_vecOffset.y && vecPosition.y < (m_pGround->m_vecOffset.y + 128.0f))
	{
		m_pGround->SetColor(vecPosition, dwColor);
	}
	else if (m_pGround->m_pLeftGround
		&& vecPosition.x >= m_pGround->m_pLeftGround->m_vecOffset.x
		&& vecPosition.x < (m_pGround->m_pLeftGround->m_vecOffset.x + 128.0f)
		&& vecPosition.y >= m_pGround->m_pLeftGround->m_vecOffset.y
		&& vecPosition.y < (m_pGround->m_pLeftGround->m_vecOffset.y + 128.0f))
	{
		m_pGround->m_pLeftGround->SetColor(vecPosition, dwColor);
	}
	else if (m_pGround->m_pRightGround
		&& vecPosition.x >= m_pGround->m_pRightGround->m_vecOffset.x
		&& vecPosition.x < (m_pGround->m_pRightGround->m_vecOffset.x + 128.0f)
		&& vecPosition.y >= m_pGround->m_pRightGround->m_vecOffset.y
		&& vecPosition.y < (m_pGround->m_pRightGround->m_vecOffset.y + 128.0f))
	{
		m_pGround->m_pRightGround->SetColor(vecPosition, dwColor);
	}
	else if (m_pGround->m_pUpGround
		&& vecPosition.x >= m_pGround->m_pUpGround->m_vecOffset.x
		&& vecPosition.x < (m_pGround->m_pUpGround->m_vecOffset.x + 128.0f)
		&& vecPosition.y >= m_pGround->m_pUpGround->m_vecOffset.y
		&& vecPosition.y < (m_pGround->m_pUpGround->m_vecOffset.y + 128.0f))
	{
		m_pGround->m_pUpGround->SetColor(vecPosition, dwColor);
	}
	else if (m_pGround->m_pDownGround
		&& vecPosition.x >= m_pGround->m_pDownGround->m_vecOffset.x
		&& vecPosition.x < (m_pGround->m_pDownGround->m_vecOffset.x + 128.0f)
		&& vecPosition.y >= m_pGround->m_pDownGround->m_vecOffset.y
		&& vecPosition.y < (m_pGround->m_pDownGround->m_vecOffset.y + 128.0f))
	{
		m_pGround->m_pDownGround->SetColor(vecPosition, dwColor);
	}
}

int TMScene::GroundIsInWater(TMVector2 vecPosition, float fHeight, float* pfWaterHeight)
{
	if (!m_pGround)
		return 0;

	if (vecPosition.x >= m_pGround->m_vecOffset.x && (float)(m_pGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_vecOffset.y && (float)(m_pGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->IsInWater(vecPosition, fHeight, pfWaterHeight);
	}
	if (m_pGround->m_pLeftGround &&
		vecPosition.x >= m_pGround->m_pLeftGround->m_vecOffset.x && (float)(m_pGround->m_pLeftGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pLeftGround->m_vecOffset.y && (float)(m_pGround->m_pLeftGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pLeftGround->IsInWater(vecPosition, fHeight, pfWaterHeight);
	}
	if (m_pGround->m_pRightGround
		&& vecPosition.x >= m_pGround->m_pRightGround->m_vecOffset.x && (float)(m_pGround->m_pRightGround->m_vecOffset.x + 128.0f) > vecPosition.x
		&& vecPosition.y >= m_pGround->m_pRightGround->m_vecOffset.y && (float)(m_pGround->m_pRightGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pRightGround->IsInWater(vecPosition, fHeight, pfWaterHeight);
	}
	if (m_pGround->m_pUpGround
		&& vecPosition.x >= m_pGround->m_pUpGround->m_vecOffset.x && (float)(m_pGround->m_pUpGround->m_vecOffset.x + 128.0f) > vecPosition.x
		&& vecPosition.y >= m_pGround->m_pUpGround->m_vecOffset.y && (float)(m_pGround->m_pUpGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pUpGround->IsInWater(vecPosition, fHeight, pfWaterHeight);
	}
	if (m_pGround->m_pDownGround
		&& vecPosition.x >= m_pGround->m_pDownGround->m_vecOffset.x && (float)(m_pGround->m_pDownGround->m_vecOffset.x + 128.0f) > vecPosition.x
		&& vecPosition.y >= m_pGround->m_pDownGround->m_vecOffset.y && (float)(m_pGround->m_pDownGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pDownGround->IsInWater(vecPosition, fHeight, pfWaterHeight);
	}

	return 0;
}

int TMScene::GroundIsInWater2(TMVector2 vecPosition, float* pfWaterHeight)
{
	if (!m_pGround)
		return 0;

	if (vecPosition.x >= m_pGround->m_vecOffset.x && (float)(m_pGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_vecOffset.y && (float)(m_pGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->IsInWater(vecPosition, (float)GroundGetMask(vecPosition) * 0.1f, pfWaterHeight);
	}
	if (m_pGround->m_pLeftGround &&
		vecPosition.x >= m_pGround->m_pLeftGround->m_vecOffset.x && (float)(m_pGround->m_pLeftGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pLeftGround->m_vecOffset.y && (float)(m_pGround->m_pLeftGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pLeftGround->IsInWater(vecPosition, (float)GroundGetMask(vecPosition) * 0.1f, pfWaterHeight);
	}
	if (m_pGround->m_pRightGround &&
		vecPosition.x >= m_pGround->m_pRightGround->m_vecOffset.x && (float)(m_pGround->m_pRightGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pRightGround->m_vecOffset.y && (float)(m_pGround->m_pRightGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pRightGround->IsInWater(vecPosition, (float)GroundGetMask(vecPosition) * 0.1f, pfWaterHeight);
	}
	if (m_pGround->m_pUpGround &&
		vecPosition.x >= m_pGround->m_pUpGround->m_vecOffset.x && (float)(m_pGround->m_pUpGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pUpGround->m_vecOffset.y && (float)(m_pGround->m_pUpGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pUpGround->IsInWater(vecPosition, (float)GroundGetMask(vecPosition) * 0.1f, pfWaterHeight);
	}
	if (!m_pGround->m_pDownGround ||
		vecPosition.x < m_pGround->m_pDownGround->m_vecOffset.x || (float)(m_pGround->m_pDownGround->m_vecOffset.x + 128.0f) <= vecPosition.x ||
		vecPosition.y < m_pGround->m_pDownGround->m_vecOffset.y || (float)(m_pGround->m_pDownGround->m_vecOffset.y + 128.0f) <= vecPosition.y)
	{
		return 0;
	}

	return m_pGround->m_pDownGround->IsInWater(vecPosition, (float)GroundGetMask(vecPosition) * 0.1f, pfWaterHeight);
}

float TMScene::GroundGetWaterHeight(TMVector2 vecPosition, float* pfWaterHeight, unsigned int now)
{
	if (!m_pGround)
		return -100.0f;

	if (vecPosition.x >= m_pGround->m_vecOffset.x && (float)(m_pGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_vecOffset.y && (float)(m_pGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->GetWaterHeight(vecPosition, pfWaterHeight, now);
	}
	if (m_pGround->m_pLeftGround &&
		vecPosition.x >= m_pGround->m_pLeftGround->m_vecOffset.x && (float)(m_pGround->m_pLeftGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pLeftGround->m_vecOffset.y && (float)(m_pGround->m_pLeftGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pLeftGround->GetWaterHeight(vecPosition, pfWaterHeight, now);
	}
	if (m_pGround->m_pRightGround &&
		vecPosition.x >= m_pGround->m_pRightGround->m_vecOffset.x && (float)(m_pGround->m_pRightGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pRightGround->m_vecOffset.y && (float)(m_pGround->m_pRightGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pRightGround->GetWaterHeight(vecPosition, pfWaterHeight, now);
	}
	if (m_pGround->m_pUpGround &&
		vecPosition.x >= m_pGround->m_pUpGround->m_vecOffset.x && (float)(m_pGround->m_pUpGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pUpGround->m_vecOffset.y && (float)(m_pGround->m_pUpGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
		return m_pGround->m_pUpGround->GetWaterHeight(vecPosition, pfWaterHeight, now);
	}
	if (m_pGround->m_pDownGround &&
		vecPosition.x >= m_pGround->m_pDownGround->m_vecOffset.x && (float)(m_pGround->m_pDownGround->m_vecOffset.x + 128.0f) > vecPosition.x &&
		vecPosition.y >= m_pGround->m_pDownGround->m_vecOffset.y && (float)(m_pGround->m_pDownGround->m_vecOffset.y + 128.0f) > vecPosition.y)
	{
	    return m_pGround->m_pDownGround->GetWaterHeight(vecPosition, pfWaterHeight, now);
	}

	return -100.0f;
}

int TMScene::GetMask2(TMVector2 vecPosition)
{
	int nMaskX = (int)(vecPosition.x - (float)g_HeightPosX);
	int nMaskY = (int)(vecPosition.y - (float)g_HeightPosY);

	if (nMaskX >= 0 && nMaskY >= 0 && nMaskX < 256 && nMaskY < 256)
		return m_GateMapData[nMaskY][nMaskX];

	return -10000;
}

void TMScene::Warp()
{
	if (m_bCriticalError == 1)
		return;

	auto pFocusedObject = static_cast<TMObject*>(m_pMyHuman);

	if (pFocusedObject)
	{
		if (m_pGround)
			Warp2((int)(pFocusedObject->m_vecPosition.x / 128.0f), (int)(pFocusedObject->m_vecPosition.y / 128.0f));
	}
}

void TMScene::Warp2(int nZoneX, int nZoneY)
{
	if (m_bCriticalError == 1 || !m_pGround)
		return;

	m_bAutoRun = 0;
	if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && static_cast<TMFieldScene*>(this)->m_pAutoRunBtn)
		static_cast<TMFieldScene*>(this)->m_pAutoRunBtn->SetSelected(m_bAutoRun);

	TMGround* pNeighbor = nullptr;
	if (m_pGround->m_pLeftGround)
		pNeighbor = m_pGround->m_pLeftGround;
	if (m_pGround->m_pRightGround)
		pNeighbor = m_pGround->m_pRightGround;
	if (m_pGround->m_pUpGround)
		pNeighbor = m_pGround->m_pUpGround;
	if (m_pGround->m_pDownGround)
		pNeighbor = m_pGround->m_pDownGround;

	if (!pNeighbor &&
		(nZoneX != m_pGround->m_vecOffsetIndex.x || nZoneY != m_pGround->m_vecOffsetIndex.y) ||
		pNeighbor &&
		(nZoneX != m_pGround->m_vecOffsetIndex.x && nZoneX != pNeighbor->m_vecOffsetIndex.x ||
		 nZoneY != m_pGround->m_vecOffsetIndex.y && nZoneY != pNeighbor->m_vecOffsetIndex.y))
	{
		char szMapPath[128]{};
		char szDataPath[128]{};
		sprintf(szMapPath, "env\\Field%02d%02d.trn", nZoneX, nZoneY);
		sprintf(szDataPath, "env\\Field%02d%02d.dat", nZoneX, nZoneY);

		TMGround* cachedGround = nullptr;
		TMObjectContainer* cachedObjects = nullptr;
		const bool fromCache = TakeCachedField(nZoneX, nZoneY, cachedGround, cachedObjects);
		TMGround* pGround = fromCache ? cachedGround : new TMGround();

		if (!fromCache && !pGround->LoadTileMap(szMapPath))
		{
			if (!m_bCriticalError)
				LogMsgCriticalError(10, 0, 0, 0, 0);

			m_bCriticalError = 1;
			delete pGround;
			return;
		}
		if (pGround->m_vecOffsetIndex.x != nZoneX || pGround->m_vecOffsetIndex.y != nZoneY)
		{
			LOG_WRITELOG("TerrainFile Position Mismatch : %s\r\n", szMapPath);
			if (!m_bCriticalError)
				LogMsgCriticalError(10, 0, 0, 0, 0);
			m_bCriticalError = 1;
			SAFE_DELETE(cachedObjects);
			delete pGround;
			return;
		}

		m_pGround = pGround;

		for (int i = 0; i < 2; ++i)
			ReleaseFieldSlot(i);
		if (fromCache)
			RenderDevice::m_bDungeon = pGround->m_bDungeon; // LoadTileMap side effect

		g_HeightPosX = nZoneX << 7;
		g_HeightPosY = nZoneY << 7;

		m_nCurrentGroundIndex = 0;
		m_pGroundList[0] = m_pGround;

		m_pObjectContainerList[0] = fromCache ? cachedObjects : new TMObjectContainer(m_pGround);

		if (!fromCache && !m_pObjectContainerList[0]->Load(szDataPath))
		{
			LOG_WRITELOG("DataFile Not Found : %s\r\n", szDataPath);
			if (!m_bCriticalError)
				LogMsgCriticalError(11, 0, 0, 0, 0);

			m_bCriticalError = 1;
			SAFE_DELETE(m_pObjectContainerList[0]);
			SAFE_DELETE(m_pGroundList[0]);
			m_pGround = nullptr;
			return;
		}

		memset(m_HeightMapData, 0, sizeof(m_HeightMapData));

		for (int nY = 0; nY < 128; ++nY)
			memcpy(m_HeightMapData[nY], m_pGround->m_pMaskData[nY], 128);

		m_pGround->SetMiniMapData();
		m_pGroundObjectContainer->AddChild(m_pObjectContainerList[0]);
		m_pGroundObjectContainer->AddChild(m_pGroundList[0]);
		if (fromCache)
			cachedObjects->SetFloatEffectContainer(m_pEffectContainer);

		BASE_ApplyAttribute((char*)m_HeightMapData, 256);

		memcpy(m_GateMapData, m_HeightMapData, sizeof(m_GateMapData));
		RefreshGroundObjects();

		m_nAdjustTime = 0;
		m_dwInitTime = g_pTimerManager->GetServerTime();
	}
	else if (pNeighbor && nZoneX == pNeighbor->m_vecOffsetIndex.x && nZoneY == pNeighbor->m_vecOffsetIndex.y)
	{
		m_pGround = pNeighbor;
		RenderDevice::m_bDungeon = m_pGround->m_bDungeon;
		m_nCurrentGroundIndex = (m_nCurrentGroundIndex + 1) % 2;
		m_pGround->SetMiniMapData();
	}
	if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
	{
		auto pFieldScene = static_cast<TMFieldScene*>(this);
		if (g_pSoundManager)
			g_pSoundManager->StopSound(TMHouse::WaterfallSound);
		if (RenderDevice::m_bDungeon && RenderDevice::m_bDungeon != 3 && RenderDevice::m_bDungeon != 4)
			pFieldScene->UpdateScoreUI();
		else if (g_pObjectManager && g_pObjectManager->m_pCamera)
			g_pObjectManager->m_pCamera->m_fHorizonAngle = 0.78539819f;

		// The compact 7.48 interface can omit the minimap panel.
		if (pFieldScene->m_pMiniMapPanel)
			pFieldScene->m_pMiniMapPanel->m_GCPanel.dwColor = 0x80FFFFFF;
		// A terrain override changes presentation, never the last server value.
		pFieldScene->UpdateWeatherEffects();
	}
}

void TMScene::RefreshGroundObjects()
{
	// Object packets can arrive before the warp that loads their region
	// (teleport visibility precedes the ground swap). The gate mask was then
	// written outside the old window and dropped by the rebuild, and every
	// object took its height from the old window's clamped edge, leaving gates,
	// towers and obelisks buried or invisible. Re-seat them once their region
	// is part of the new window, using the same rules as OnPacketCreateItem.
	if (!m_pItemContainer || !m_pGround)
		return;
	for (TreeNode* node = m_pItemContainer->m_pDown; node; node = node->m_pNextLink)
	{
		auto* item = dynamic_cast<TMItem*>(node);
		if (!item)
			continue;
		const int x = (int)item->m_vecPosition.x;
		const int y = (int)item->m_vecPosition.y;
		if (x - g_HeightPosX < 0 || y - g_HeightPosY < 0 || x - g_HeightPosX >= 256 || y - g_HeightPosY >= 256)
			continue;
		const TMVector2 position(item->m_vecPosition.x, item->m_vecPosition.y);
		if (auto* gate = dynamic_cast<TMGate*>(item))
		{
			float height = m_pGround->GetHeight(position);
			if (height < -500.0f)
			{
				auto* other = m_pGroundList[(m_nCurrentGroundIndex + 1) % 2];
				if (other)
					height = other->GetHeight(position);
			}
			if (height >= -500.0f)
				gate->InitPosition(position.x, height, position.y);
			STRUCT_ITEM stItem{};
			stItem.sIndex = gate->m_stItem.sIndex;
			const int mask = BASE_GetItemAbility(&stItem, 34);
			if (mask > 0 && gate->m_nMaskHeight >= 0)
				BASE_UpdateItem2(mask, x, y, (char*)m_HeightMapData,
					(int)(gate->m_fAngle / WydToRadian(90)), gate->m_nMaskHeight, (const char*)m_GateMapData);
			continue;
		}
		item->InitPosition(position.x, GroundGetMask(position) * 0.1f + 0.1f, position.y);
	}
}

void TMScene::ReleaseFieldSlot(int slot)
{
	TMGround* ground = m_pGroundList[slot];
	TMObjectContainer* objects = m_pObjectContainerList[slot];
	m_pGroundList[slot] = nullptr;
	m_pObjectContainerList[slot] = nullptr;

	for (TMGround* other : m_pGroundList)
	{
		if (!other || !ground)
			continue;
		if (other->m_pLeftGround == ground)
			other->m_pLeftGround = nullptr;
		if (other->m_pRightGround == ground)
			other->m_pRightGround = nullptr;
		if (other->m_pUpGround == ground)
			other->m_pUpGround = nullptr;
		if (other->m_pDownGround == ground)
			other->m_pDownGround = nullptr;
	}
	if (m_pGround == ground)
		m_pGround = nullptr;
	StoreField(ground, objects);
}

void TMScene::StoreField(TMGround* ground, TMObjectContainer* objects)
{
	int capacity = g_ClientSettings.fieldCache;
	if (capacity > field_cache::kMaxEntries)
		capacity = field_cache::kMaxEntries;
	if (!ground || !objects || capacity <= 0)
	{
		SAFE_DELETE(objects);
		SAFE_DELETE(ground);
		return;
	}

	// Detached nodes are neither updated nor rendered while cached.
	objects->SetFloatEffectContainer(nullptr);
	objects->Unlink();
	ground->Unlink();
	ground->m_pLeftGround = nullptr;
	ground->m_pRightGround = nullptr;
	ground->m_pUpGround = nullptr;
	ground->m_pDownGround = nullptr;

	const int index = field_cache::ChooseSlot(m_fieldCache, capacity);
	auto& entry = m_fieldCache[index];
	if (entry.Used())
	{
		SAFE_DELETE(entry.objects);
		SAFE_DELETE(entry.ground);
	}
	entry.x = ground->m_vecOffsetIndex.x;
	entry.y = ground->m_vecOffsetIndex.y;
	entry.ground = ground;
	entry.objects = objects;
	entry.lastUse = ++m_fieldCacheClock;
}

bool TMScene::TakeCachedField(int x, int y, TMGround*& ground, TMObjectContainer*& objects)
{
	for (int i = 0; i < ground_neighbor::kBackgroundFields; ++i)
	{
		auto& entry = m_backgroundFields[i];
		if (!m_backgroundUsed[i] || entry.x != x || entry.y != y)
			continue;
		ground = entry.ground;
		objects = entry.objects;
		entry = {};
		m_backgroundUsed[i] = false;
		if (!ground)
			break;
		objects->SetFloatEffectContainer(nullptr);
		objects->Unlink();
		ground->Unlink();
		return true;
	}

	const int index = field_cache::Find(m_fieldCache, field_cache::kMaxEntries, x, y);
	if (index < 0)
		return false;
	auto& entry = m_fieldCache[index];
	ground = entry.ground;
	objects = entry.objects;
	entry = {};
	return true;
}

TMGround* TMScene::ShownField(int x, int y) const
{
	for (TMGround* ground : m_pGroundList)
		if (ground && ground->m_vecOffsetIndex.x == x && ground->m_vecOffsetIndex.y == y)
			return ground;
	for (int i = 0; i < ground_neighbor::kBackgroundFields; ++i)
		if (m_backgroundUsed[i] && m_backgroundFields[i].ground && m_backgroundFields[i].x == x && m_backgroundFields[i].y == y)
			return m_backgroundFields[i].ground;
	return nullptr;
}

void TMScene::ReleaseBackgroundField(int index)
{
	auto entry = m_backgroundFields[index];
	m_backgroundFields[index] = {};
	m_backgroundUsed[index] = false;
	if (entry.ground)
		StoreField(entry.ground, entry.objects);
}

bool TMScene::LoadBackgroundField(int index, int x, int y)
{
	TMGround* ground = nullptr;
	TMObjectContainer* objects = nullptr;
	// The loaders change the dungeon class and read the terrain color through the
	// active ground. Restore both; this field never becomes the active one here.
	const struct RestoreActiveField
	{
		TMScene& scene;
		TMGround* active = scene.m_pGround;
		int dungeon = RenderDevice::m_bDungeon;
		~RestoreActiveField() { scene.m_pGround = active; RenderDevice::m_bDungeon = dungeon; }
	} restoreActiveField{ *this };

	auto& entry = m_backgroundFields[index];
	if (!TakeCachedField(x, y, ground, objects))
	{
		char terrain[32]{};
		char scenery[32]{};
		sprintf_s(terrain, "Env\\Field%02d%02d.trn", x, y);
		sprintf_s(scenery, "Env\\Field%02d%02d.dat", x, y);
		ground = new TMGround();
		bool loaded = ground->LoadTileMap(terrain) &&
			ground->m_vecOffsetIndex.x == x && ground->m_vecOffsetIndex.y == y;
		if (loaded)
		{
			m_pGround = ground;
			objects = new TMObjectContainer(ground);
			loaded = objects->Load(scenery) != 0;
		}
		if (!loaded)
		{
			LOG_WRITELOG("Background Field Not Loaded : %s\r\n", terrain);
			SAFE_DELETE(objects);
			SAFE_DELETE(ground);
		}
	}
	entry.x = x;
	entry.y = y;
	m_backgroundUsed[index] = true;
	if (ground && !terrain_region::HasOpenSky(ground->m_bDungeon))
	{
		StoreField(ground, objects);
		ground = nullptr;
	}
	if (!ground)
		return false;

	entry.ground = ground;
	entry.objects = objects;
	m_pGroundObjectContainer->AddChild(objects);
	m_pGroundObjectContainer->AddChild(ground);
	objects->SetFloatEffectContainer(m_pEffectContainer);
	return true;
}

void TMScene::UpdateBackgroundFields()
{
	if (m_bCriticalError == 1 || !m_pGround || !m_pMyHuman)
		return;

	const auto* camera = g_pObjectManager ? g_pObjectManager->m_pCamera : nullptr;
	const bool outdoors = terrain_region::HasOpenSky(m_pGround->m_bDungeon) && camera && !camera->m_bInWater;
	const int fieldX = m_pGround->m_vecOffsetIndex.x;
	const int fieldY = m_pGround->m_vecOffsetIndex.y;
	const float x = m_pMyHuman->m_vecPosition.x - m_pGround->m_vecOffset.x;
	const float y = m_pMyHuman->m_vecPosition.y - m_pGround->m_vecOffset.y;
	const auto needed = [&](int sideX, int sideY, bool shown) {
		return outdoors && sideX >= -1 && sideX <= 1 && sideY >= -1 && sideY <= 1 &&
			ground_neighbor::InBackground(ground_neighbor::FieldDistance(x, y, sideX, sideY), shown);
	};

	bool changed = false;
	for (int i = 0; i < ground_neighbor::kBackgroundFields; ++i)
	{
		if (m_backgroundUsed[i] && !needed(m_backgroundFields[i].x - fieldX, m_backgroundFields[i].y - fieldY, true))
			ReleaseBackgroundField(i);
	}

	// A closed side has no visible passage. A diagonal field also needs both sides.
	const auto opens = [](const TMGround* ground, int sideX, int sideY) {
		return ground && (sideX < 0 ? ground->m_cLeftEnable : sideX > 0 ? ground->m_cRightEnable :
			sideY < 0 ? ground->m_cUpEnable : ground->m_cDownEnable) == 1;
	};
	const int nearX = x < 64.0f ? -1 : 1;
	const int nearY = y < 64.0f ? -1 : 1;
	const int sides[3][2]{ { nearX, 0 }, { 0, nearY }, { nearX, nearY } };
	for (const auto& side : sides)
	{
		const int targetX = fieldX + side[0];
		const int targetY = fieldY + side[1];
		if (!needed(side[0], side[1], false) || ShownField(targetX, targetY))
			continue;
		const bool diagonal = side[0] && side[1];
		const auto* beside = ShownField(targetX, fieldY);
		const auto* above = ShownField(fieldX, targetY);
		if (!(diagonal ? ground_neighbor::ShowsDiagonal(beside != nullptr, above != nullptr,
				opens(beside, 0, side[1]) || opens(above, side[0], 0))
			: opens(m_pGround, side[0], side[1])))
			continue;

		float shown[ground_neighbor::kBackgroundFields];
		bool rejected = false;
		for (int i = 0; i < ground_neighbor::kBackgroundFields; ++i)
		{
			const auto& entry = m_backgroundFields[i];
			rejected = rejected || (m_backgroundUsed[i] && entry.x == targetX && entry.y == targetY);
			shown[i] = m_backgroundUsed[i] ?
				ground_neighbor::FieldDistance(x, y, entry.x - fieldX, entry.y - fieldY) : -1.0f;
		}
		const int slot = ground_neighbor::BackgroundSlot(shown,
			ground_neighbor::FieldDistance(x, y, side[0], side[1]));
		if (rejected || slot < 0)
			continue;
		if (m_backgroundUsed[slot])
			ReleaseBackgroundField(slot);
		// Load one field per frame to keep the pause short.
		changed = LoadBackgroundField(slot, targetX, targetY);
		if (changed)
			g_pTextureManager->ReleaseNotUsingTexture();
		break;
	}

	// After a field change, a kept field can be a diagonal without both sides.
	for (int i = 0; !changed && i < ground_neighbor::kBackgroundFields; ++i)
	{
		const auto& entry = m_backgroundFields[i];
		if (m_backgroundUsed[i] && entry.x != fieldX && entry.y != fieldY &&
			!(ShownField(entry.x, fieldY) && ShownField(fieldX, entry.y)))
			ReleaseBackgroundField(i);
	}

	// Fields join at one shared row or column. Close the seams of new pairs.
	if (!changed && m_backgroundPair[0] == m_pGroundList[0] && m_backgroundPair[1] == m_pGroundList[1])
		return;
	m_backgroundPair[0] = m_pGroundList[0];
	m_backgroundPair[1] = m_pGroundList[1];
	for (int column = fieldX - 1; column <= fieldX + 1; ++column)
	{
		for (int row = fieldY - 1; row <= fieldY + 1; ++row)
		{
			auto* ground = ShownField(column, row);
			if (!ground)
				continue;
			if (auto* right = ShownField(column + 1, row))
				ground->ShareBorder(*right);
			if (auto* down = ShownField(column, row + 1))
				ground->ShareBorder(*down);
		}
	}
}

void TMScene::ClearFieldCache()
{
	for (auto& entry : m_fieldCache)
	{
		SAFE_DELETE(entry.objects);
		SAFE_DELETE(entry.ground);
		entry = {};
	}
}
