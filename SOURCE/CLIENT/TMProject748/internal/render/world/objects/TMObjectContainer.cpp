#include "pch.h"
#include "TMObjectContainer.h"
#include "PerfTrace.h"
#include "TMGround.h"
#include "TerrainQueryPolicy.h"
#include "TMGlobal.h"
#include "MapRegion.h"
#include "TMObject.h"
#include "TMLight.h"
#include "TMEffectBillBoard.h"
#include "Structures.h"
#include "TMSea.h"
#include "TMButterFly.h"
#include "TMFish.h"
#include "TMLeaf.h"
#include "TMTree.h"
#include "TMShip.h"
#include "TMFloat.h"
#include "TMHouse.h"
#include "TMShade.h"
#include "TMEffectMesh.h"
#include "TMFieldScene.h"
#include "TMScene.h"
#include "TMDust.h"
#include "TMDrop.h"
#include "TMBike.h"
#include "TMLog.h"
#include "ObjectFileRecordLayout.h"
#include "KefraPortalVisual.h"
#include "HallPortalLinks.h"

#include <cstddef>
#include <memory>
#include <type_traits>
#include <unordered_map>

namespace
{
	unsigned int GroundColorByte(float channel)
	{
		if (!(channel > 0.0f))
			return 0;
		// GetColor decodes terrain channels with a divisor of 256.
		return channel >= 1.0f ? 255u : static_cast<unsigned int>(channel * 256.0f);
	}

	unsigned int AverageColor(unsigned int a, unsigned int b)
	{
		unsigned int result = 0;
		for (int shift = 0; shift < 32; shift += 8)
			result |= ((((a >> shift) & 0xFF) + ((b >> shift) & 0xFF)) >> 1) << shift;
		return result;
	}

	// Kind of a house object, or -1 for all other objects.
	int HouseKind(unsigned int type)
	{
		switch (type)
		{
		case 251: case 252: case 253: case 254: case 1696:
			return 0;
		case 474:
			return 1;
		case 195: case 273: case 274: case 697: case 699: case 1520: case 1535: case 1695: case 1993:
			return 2;
		case 292: case 490: case 1526: case 1665: case 2005:
			return 3;
		case 607:
			return 4;
		case 610:
			return 5;
		case 614:
			return 6;
		case 1750:
			return 7;
		case 1739:
			return 8;
		case 1711:
			return 9;
		case 1855:
			return 11;
		default:
			return -1;
		}
	}

	// Mesh of the shine over an object, or zero for an object without shine.
	int ShineMesh(unsigned int type)
	{
		if (type == 1528)
			return 1555;
		if (type >= 1540 && type <= 1543)
			return type + 16;
		return type == 1597 ? 1598 : 0;
	}

	bool IsAlphaObject(unsigned int type)
	{
		return type >= 1870 && type <= 1875 || type >= 1877 && type <= 1888 || type >= 1891 && type <= 1895 ||
			type == 1901 || type >= 1909 && type <= 1913 || type >= 1916 && type <= 1919 ||
			type == 1931 || type >= 1935 && type <= 1936;
	}

	bool IsKefraPortalOpen()
	{
		return g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD &&
			static_cast<TMFieldScene*>(g_pCurrentScene)->m_kefraPortal.IsOpen();
	}
	using KefraPortalObject = kefra_portal::VisualGate<TMObject, IsKefraPortalOpen>;
	using KefraPortalEffect = kefra_portal::VisualGate<TMEffectBillBoard, IsKefraPortalOpen>;
}

TMObjectContainer::TMObjectContainer(TMGround* pGround)
	: TreeNode(0)
{
	m_nObjectIndex = 0;
	m_nLightIndex = 0;
	m_pGround = pGround;

	m_pGroundEffectContainer = new TreeNode(0);

	for (int i = 0; i < MAX_OBJECT_LIST; ++i)
		m_pObjectList[i] = nullptr;

	for (int i = 0; i < MAX_LIGHT_CONTAINER; ++i)
		m_pLightContainer[i] = nullptr;

	AddChild(m_pGroundEffectContainer);
}

TMObjectContainer::~TMObjectContainer()
{
	// Field-cache eviction and load-failure paths delete this container while
	// the field scene still borrows its hall portal nodes. The subtree is still
	// alive here; clear only the slots that name this container's nodes, so a
	// newer container's portal or another scene is never touched (A15-03).
	if (g_pCurrentScene && g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD)
	{
		auto pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
		hall_portal_links::ClearIfPublished(pScene->m_pKhepraPortalEff1, m_pHallPortalEffect[0]);
		hall_portal_links::ClearIfPublished(pScene->m_pKhepraPortalEff2, m_pHallPortalEffect[1]);
		hall_portal_links::ClearIfPublished(pScene->m_pKhepraPortal, m_pHallPortalObject);
	}

	for (int i = 0; i < MAX_LIGHT_CONTAINER; ++i)
	{
		SAFE_DELETE(m_pLightContainer[i]);
	}

}

int TMObjectContainer::Load(const char* szFileName)
{
	if (!g_pCurrentScene)
		return 0;

	const bool fieldScene = g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_FIELD;
	const bool selectionScene = g_pCurrentScene->GetSceneType() == ESCENE_TYPE::ESCENE_SELCHAR;
	std::unordered_map<unsigned int, TreeNode*> cells, effectCells;
	const auto addToCell = [fieldScene](TreeNode* root, auto& index, TreeNode* object, unsigned int key)
	{
		if (!fieldScene)
		{
			root->AddChildWithKey(object, key);
			return;
		}

		// A scenery object can skip its own draw without hiding its cell.
		auto [entry, newCell] = index.try_emplace(key, nullptr);
		if (newCell)
		{
			auto* cell = new TreeNode(0);
			entry->second = cell;
			root->AddChild(cell, 0, key);
			cell->AddChild(object, 0, key);
		}
		else
		{
			// Preserve draw order within the cell.
			entry->second->m_pDown->SetNextNode(object);
			object->m_dwID = 0;
			object->m_dwKey = key;
		}
	};

	const auto addEffect = [&](TreeNode* effect, unsigned int key)
	{
		// The selection camera sees the whole hall. Do not hide its torches by cell.
		if (selectionScene)
		{
			m_pGroundEffectContainer->AddChild(effect);
			return;
		}
		addToCell(m_pGroundEffectContainer, effectCells, effect, key);
	};

	perf_trace::ScopedLoad perfLoad(perf_trace::LoadKind::Objects, szFileName);
	float m_fOffsetX = 0.0f;
	float m_fOffsetY = 0.0f;
	int pos = 0;

	if (m_pGround != nullptr)
	{
		m_fOffsetX = (float)(m_pGround->m_vecOffsetIndex.x << 6) * 2.0f;
		m_fOffsetY = (float)(m_pGround->m_vecOffsetIndex.y << 6) * 2.0f;
	}

	int Handle = _open(szFileName, _O_BINARY);

	if (Handle == -1)
		return 0;

	const int sz = _filelength(Handle);
	if (sz < 0)
	{
		_close(Handle);
		return 0;
	}
	std::unique_ptr<unsigned char[]> buff(new unsigned char[sz]);
	const int bytesRead = sz ? _read(Handle, buff.get(), sz) : 0;
	_close(Handle);
	if (bytesRead != sz || !ValidateObjectFileRecords(buff.get(), sz, MAX_OBJECT_LIST,
		std::extent_v<decltype(TMGround::m_pSeaList)>, MAX_LIGHT_CONTAINER,
		m_fOffsetX, m_fOffsetY))
		return 0;

	static_assert(sizeof(ObjectFileItem) == 36, "Unexpected Field*.dat record layout");
	static_assert(offsetof(ObjectFileItem, vecPosition) == 4, "Unexpected Field*.dat position offset");
	static_assert(offsetof(ObjectFileItem, fScaleH) == 28, "Unexpected Field*.dat scale offset");

	for (m_nObjectIndex = 0; m_nObjectIndex < MAX_OBJECT_LIST && pos < sz; ++m_nObjectIndex)
	{
		ObjectFileItem item{};
		std::uint32_t type = 0;
		std::memcpy(&type, buff.get() + pos, sizeof type);
		const auto recordSize = ObjectFileRecordSize(type);
		std::memcpy(&item, buff.get() + pos, recordSize);
		pos += static_cast<int>(recordSize);

		const unsigned int dwObjType = item.dwObjType;
		const float fHeight = item.fHeight;
		const float fAngle = item.fAngle;
		const float fScaleH = item.fScaleH;
		const float fScaleV = item.fScaleV;
		const TMVector2 world(m_fOffsetX + item.vecPosition.x, m_fOffsetY + item.vecPosition.y);
		const TMVector3 place(world.x, fHeight, world.y);
		const auto region = map_region::CellOf(world);
		const bool kefraCastle = fieldScene && map_region::IsKefraCastle(region);
		const unsigned int Key = ObjectFileSpatialKey(static_cast<int>(world.x), static_cast<int>(world.y));

		const auto addGlow = [&](int texture, const TMVector3& scale, unsigned int color, const TMVector3& position, int frames = 1)
		{
			auto* glow = new TMEffectBillBoard(texture, 0, scale.x, scale.y, scale.z, 0.0f, frames, 80);
			glow->m_nFade = 0;
			glow->SetColor(color);
			glow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			glow->m_vecPosition = position;
			addEffect(glow, Key);
			return glow;
		};
		const auto addMesh = [&](int mesh, unsigned int color, const TMVector3& position, float scaleH = 1.0f, float scaleV = 1.0f)
		{
			auto* effect = new TMEffectMesh(mesh, color, fAngle - 1.5707964f, 0);
			effect->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			effect->m_fScaleH = scaleH;
			effect->m_fScaleV = scaleV;
			effect->m_vecPosition = position;
			addEffect(effect, Key);
			return effect;
		};
		const auto animate = [](TMEffectMesh* effect, unsigned int cycle)
		{
			effect->m_cShine = 1;
			effect->m_dwCycleTime = cycle;
		};
		const auto addShade = [&](int size, int texture, unsigned int color)
		{
			auto* shade = new TMShade(size, texture, 1.0f);
			shade->SetColor(color);
			shade->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			shade->SetPosition(world);
			addEffect(shade, Key);
		};

		auto& object = m_pObjectList[m_nObjectIndex];
		if (dwObjType == 2)
		{
			TMGround* pGround = m_pGround;
			// ValidateObjectFileRecords caps seas per file; the ground never resets
			// m_nSeaIndex, so a second Load on one ground must not write past the
			// ten-entry registry (A25-10).
			if (pGround != nullptr && pGround->m_nSeaIndex >= 0 &&
				pGround->m_nSeaIndex < static_cast<int>(std::extent_v<decltype(TMGround::m_pSeaList)>))
			{
				auto* sea = new TMSea();
				if (fieldScene && map_region::IsSnowField(region))
					sea->m_bAlpha = 0;

				sea->m_nTextureSetIndex = item.nTextureSetIndex;
				sea->m_nMaskIndex = item.nMaskIndex;
				if (!sea->InitObject())
				{
					delete sea;
					continue;
				}
				sea->InitAngle(0.0f, fAngle, 0.0f);
				sea->InitPosition(place.x, place.y, place.z);
				AddChild(sea);
				pGround->m_pSeaList[pGround->m_nSeaIndex++] = sea;
			}
			continue;
		}
		else if (dwObjType == 343 || dwObjType == 4 || dwObjType == 6 || dwObjType == 7)
		{
			const int kind = dwObjType == 343 ? 0 : dwObjType == 4 ? 1 : dwObjType == 6 ? 3 : 2;
			for (int i = 0; i < 5; ++i)
			{
				auto* fly = new TMButterFly(dwObjType, kind, nullptr);
				fly->InitObject();
				fly->InitAngle(0.0f, kind == 2 ? -WydToRadian(90) : (float)(rand() % 4) * WydToRadian(180) / 12.0f, 0.0f);
				fly->InitPosition(world.x + (float)(rand() % 5) * 0.1f, (rand() % 10) * 0.2f + fHeight, world.y + (float)(rand() % 5) * 0.1f);
				if (kind == 3)
				{
					fly->m_fParticleH *= 0.5f;
					fly->m_fParticleV *= 0.5f;
				}
				else if (kind == 2)
				{
					fly->m_dwStartTime = 200 * i;
					fly->m_fParticleH = 5.0f;
					fly->m_fParticleV = 5.0f;
				}
				if (kind >= 2)
					fly->m_fCircleSpeed = i + 8.0f;
				addToCell(this, cells, fly, Key);
			}
			continue;
		}
		else if (dwObjType == 344 || dwObjType == 12)
		{
			for (int i = 0; i < 5; ++i)
			{
				auto* fish = new TMFish(dwObjType, dwObjType == 12 ? 3 : 0);
				fish->InitObject();
				fish->InitPosition(world.x + (float)(rand() % 5) * 0.05f, (float)(rand() % 10) * 0.02f + fHeight, world.y + (float)(rand() % 5) * 0.05f);
				addToCell(this, cells, fish, Key);
			}
			continue;
		}
		else if (dwObjType >= 311 && dwObjType <= 322)
		{
			if (!m_pGround)
				continue;

			auto* pLeaf = new TMLeaf(dwObjType);
			const bool large = dwObjType >= 317;
			pLeaf->m_stLookInfo.Mesh0 = large ? 2 : 0;
			pLeaf->m_stLookInfo.Skin0 = large ? (unsigned char)(dwObjType - 57)
				: map_region::IsSnowField(region) ? 9 : (unsigned char)(dwObjType - 55);

			terrain_tile_samples::StampLeaf(m_pGround->m_pVAttrData, item.vecPosition.x, item.vecPosition.y);

			pLeaf->m_dwObjType = dwObjType;
			pLeaf->m_nTextureSetIndex = item.nTextureSetIndex;
			pLeaf->m_nMaskIndex = item.nMaskIndex;
			pLeaf->InitObject();
			pLeaf->InitAngle(0.0f, fAngle, 0.0f);
			pLeaf->InitPosition(place.x, place.y, place.z);
			if (dwObjType == 312 && m_pGround->m_vecOffsetIndex.x == 28 && m_pGround->m_vecOffsetIndex.y == 24)
				m_pGroundEffectContainer->AddChild(pLeaf);
			else
				addEffect(pLeaf, Key);
			continue;
		}
		else if (dwObjType >= 331 && dwObjType <= 342 || dwObjType >= 351 && dwObjType <= 378)
			object = new TMTree(dwObjType);
		else if (dwObjType >= 487 && dwObjType <= 489)
			object = new TMShip(dwObjType);
		else if (dwObjType == 3 || dwObjType == 5)
			object = new TMFloat(dwObjType);
		else if (const int house = HouseKind(dwObjType); house >= 0)
			object = new TMHouse(static_cast<char>(house));
		else if (dwObjType == 121)
			continue;
		else if (dwObjType >= 501 && dwObjType <= 503)
		{
			// A flame with its halo, and its light on the ground.
			const bool violet = dwObjType == 503;
			const TMVector3 size(fScaleH, fScaleV, fScaleH);
			const TMVector3 halo(fScaleH * 2.8f, fScaleV * 2.8f, fScaleH * 2.8f);
			if (violet)
				addGlow(101, TMVector3(fScaleH * 0.5f, fScaleV * 0.5f, fScaleH * 0.5f), 0xFFFFFFFF,
					TMVector3(world.x, fHeight - fScaleV * 0.2f, world.y), 8);
			addGlow(2, halo, violet ? 0xFF330055 : 0x55553300, place);
			if (dwObjType == 501)
				addGlow(11, size, 0xEEEECC00, place, 8);
			else if (dwObjType == 502)
				addGlow(61, size, 0xFFFFFFFF, place, 6);
			else
				addGlow(101, size, 0xFF5500FF, place, 8);

			WydColorValue GCol = g_pCurrentScene->GroundGetColor(world);
			const unsigned int ground = GroundColorByte(GCol.a) << 24 | GroundColorByte(GCol.r) << 16 |
				GroundColorByte(GCol.g) << 8 | GroundColorByte(GCol.b);
			g_pCurrentScene->GroundSetColor(world, AverageColor(ground, violet ? 0x00AA00FF : 0x00FFAA00));

			addShade(selectionScene ? 9 : 5, 7, violet ? 0x00011033 : 0x33331100);
			continue;
		}
		else if (dwObjType == 504)
		{
			addGlow(56, TMVector3(fScaleH, fScaleV, fScaleH), 0xFFFF0000, place)->m_nFade = 2;
			continue;
		}
		else if (dwObjType == 505)
		{
			auto* glow = addGlow(79, TMVector3(fScaleH, fScaleV, fScaleH), 0x33330000, place);
			glow->m_bLookCam = 0;
			glow->m_fAxisAngle = fAngle;
			continue;
		}
		else if (dwObjType == 506)
		{
			const unsigned int color = selectionScene ? 0xFF887777 : kefraCastle ? 0xFF222288 : 0x44554444;
			animate(addMesh(dwObjType, color, place, fScaleH, fScaleV), selectionScene ? 10000 : 5000);
			g_pCurrentScene->GroundSetColor(world, 0xFFFFDDDD);
			addShade(selectionScene ? 5 : 3, 118, kefraCastle ? 0xFF222288 : 0x88998888);
			continue;
		}
		else if (dwObjType == 2035)
		{
			const bool hallPortal = kefra_portal::IsHallPortal(dwObjType, world.x, world.y);
			const auto addPortalGlow = [&](int texture, const TMVector3& scale, float height)
			{
				TMEffectBillBoard* glow = hallPortal
					? new KefraPortalEffect(texture, 0, scale.x, scale.y, scale.z, 0.0f, 1, 80)
					: new TMEffectBillBoard(texture, 0, scale.x, scale.y, scale.z, 0.0f, 1, 80);
				glow->m_nFade = 0;
				glow->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
				glow->m_vecPosition = TMVector3(world.x, fHeight + height, world.y);
				glow->m_nAnimationType = 1;
				addEffect(glow, Key);
				return glow;
			};
			auto* pEffect1 = addPortalGlow(423, TMVector3(1.7f, 3.6f, 1.7f), 3.57f);
			auto* pEffect2 = addPortalGlow(424, TMVector3(1.0f, 1.0f, 1.0f), 0.5f);
			if (hallPortal && fieldScene)
			{
				auto* pScene = static_cast<TMFieldScene*>(g_pCurrentScene);
				pScene->m_pKhepraPortalEff1 = pEffect1;
				pScene->m_pKhepraPortalEff2 = pEffect2;
				m_pHallPortalEffect[0] = pEffect1;
				m_pHallPortalEffect[1] = pEffect2;
			}

			object = hallPortal ? static_cast<TMObject*>(new KefraPortalObject()) : new TMObject();
		}
		else if (dwObjType >= 511 && dwObjType < 519)
		{
			WydColorValue colorValue{ 1.0f, 1.0f, 0.0f, 1.0f };
			float range = 4.0f;
			if (selectionScene)
			{
				// WYD.exe 7.48 (0x543BAC): range 5, and 7 for the light behind the curtain.
				range = 5.0f;
				const auto index = TMLight::m_selectionLightCount++;
				if (index < 2)
					SetRgb(colorValue, 1.0f, 0.0f, 0.0f);
				else if (index < 4)
					SetRgb(colorValue, 0.0f, 0.6f, 0.0f);
				else if (index == 4)
					range = 7.0f;
			}

			auto*& light = m_pLightContainer[m_nLightIndex++];
			light = new TMLight(colorValue, 1, range);
			light->InitPosition(place.x, place.y, place.z);
			continue;
		}
		else if (dwObjType >= 520 && dwObjType <= 530)
		{
			// Render suppresses these meshes. Do not attach a node that would
			// query the mesh on every update.
			continue;
		}
		else if (const int shine = ShineMesh(dwObjType))
		{
			addMesh(shine, 0x00223333, place);
			object = new TMObject();
		}
		else if (dwObjType == 531)
			object = new TMDust(fScaleV, 0);
		else if (dwObjType == 532)
		{
			auto* effect = addMesh(dwObjType, 0xAAAAAAAA, place, fScaleH, fScaleV);
			animate(effect, 5000);
			effect->m_cUScroll = 1;
			continue;
		}
		else if (dwObjType == 8)
			object = new TMDust(1.0f, 0);
		else if (dwObjType == 9)
			object = new TMDust(1.0f, 2);
		else if (dwObjType == 10)
		{
			addEffect(new TMDrop(world), Key);
			continue;
		}
		else if (dwObjType == 13)
			object = new TMDust(1.0f, 1);
		else if (dwObjType >= 1549 && dwObjType <= 1551)
			object = new TMBike();
		else if (dwObjType == 1980)
		{
			const TMVector3 base(world.x + 4.58f, 0.3f, world.y + 4.5f);
			addMesh(dwObjType, 0xAAAAAAAA, place);
			auto* column = addMesh(dwObjType - 1, 0xAAAAAAAA, base, 0.98f, fHeight / 15.4f + 0.72f);
			animate(column, 5000);
			column->m_cUScroll = 1;
			addMesh(dwObjType + 1, 0x88888888, base);
			continue;
		}
		else if (dwObjType == 1846)
		{
			// A chandelier with a ring of 12 flames and a ring of 8 halos.
			addMesh(dwObjType, 0xFFFFFFFF, place)->m_efAlphaType = EEFFECT_ALPHATYPE::EF_ALPHA;
			const TMVector3 halo(2.8f, 2.8f, 2.8f);
			const auto onRing = [&](int index, int count, float radius, float height)
			{
				const float turn = ((float)index * 3.1415927f) * 2.0f / (float)count;
				return TMVector3(world.x + 0.5f + cosf(turn) * radius, fHeight + height, world.y + sinf(turn) * radius);
			};
			for (int i = 0; i < 12; ++i)
			{
				const auto position = onRing(i, 12, 3.0f, 2.9f);
				addGlow(2, halo, 0x55553300, position);
				addGlow(11, TMVector3(1.0f, 1.0f, 1.0f), 0xEEEECC00, position, 8);
			}
			for (int i = 0; i < 8; ++i)
				addGlow(2, halo, 0x55553300, onRing(i, 8, 2.25f, 4.65f));
			continue;
		}
		else
			object = new TMObject();

		if (dwObjType == 657 || dwObjType == 658)
			object->m_bNullObj = 1;

		object->m_dwObjType = dwObjType;
		object->m_nTextureSetIndex = item.nTextureSetIndex;
		object->m_nMaskIndex = item.nMaskIndex;
		if (IsAlphaObject(dwObjType))
			object->m_bAlphaObj = 1;

		object->InitObject();
		object->InitAngle(0.0f, fAngle, 0.0f);
		object->InitPosition(place.x, place.y, place.z);

		if (fieldScene && kefra_portal::IsHallPortal(dwObjType, world.x, world.y))
		{
			static_cast<TMFieldScene*>(g_pCurrentScene)->m_pKhepraPortal = object;
			m_pHallPortalObject = object;
		}

		object->RegisterMask(m_pGround, item.vecPosition.x, item.vecPosition.y);

		addToCell(this, cells, object, Key);
	}

	return 1;
}

void TMObjectContainer::SetFloatEffectContainer(TreeNode* container)
{
	// Follow load order. AddChild inserts at the front of the effect list.
	for (int i = 0; i < m_nObjectIndex; ++i)
	{
		auto* object = m_pObjectList[i];
		if (object && (object->m_dwObjType == 3 || object->m_dwObjType == 5))
			static_cast<TMFloat*>(object)->SetEffectContainer(container);
	}
}

int TMObjectContainer::FrameMove(unsigned int dwServerTime)
{
	for (int i = 0; i < m_nLightIndex; ++i)
		m_pLightContainer[i]->FrameMove(dwServerTime);

	return 1;
}
