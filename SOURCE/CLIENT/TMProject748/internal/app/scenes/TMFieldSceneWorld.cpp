#include "pch.h"
#include "../../application/PortalRoutes.h"
#include "../../application/TravelSelection.h"
#include "WYD748Assets.h"
#include "CameraZoom.h"
#include "../../application/AssetLoadValidation.h"
#include "WeatherPacket.h"
#include "WeatherPresentation.h"
#include "../../wire/PlayerMobName.h"
#include "TMFieldScene.h"
#include "FieldSceneWorldSupport.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "../../ui/controls/SMessageBox.h"
#include "MapRegion.h"
#include "TMGlobal.h"
#include "TMGround.h"
#include "TMObjectContainer.h"
#include "TMUtil.h"
#include "TMItem.h"
#include "TMHouse.h"
#include "TMCamera.h"
#include "TMSun.h"
#include "TMSky.h"
#include "TMSnow.h"
#include "TMRain.h"
#include "ClientSettings.h"
#include "../../render/effects/weather/TMWindGust.h"
#include "TMSkinMesh.h"
#include "TMEffectBillBoard.h"
#include "TMEffectBillBoard2.h"
#include "TMEffectMesh.h"
#include "TMEffectDust.h"
#include "TMEffectParticle.h"
#include "TMShade.h"
#include "TMGate.h"
#include "../../ui/MiniMapLayout.h"
#include "../../ui/FieldCaptionLayout.h"
#include "TMHuman.h"
#include "../../game/entities/EntityReentryPolicy.h"
#include "../../application/SceneSafetyPolicy.h"
#include "TMEffectStart.h"
#include "TMSkillJudgement.h"
#include "TMSkillTownPortal.h"
#include "TMSkillMagicArrow.h"
#include "TMEffectLevelUp.h"
#include "TMCannon.h"
#include "TMSkillExplosion2.h"
#include "DirShow.h"
#include "NewApp.h"

namespace
{
	constexpr RECT FieldMusicBounds = { 2048, 1792, 2688, 2304 };
}

int TMFieldScene::ZonePresentation()
{
	if (!m_pMyHuman || !m_pGround)
		return 0;

	const POINT position{static_cast<LONG>(m_pMyHuman->m_vecPosition.x),
		static_cast<LONG>(m_pMyHuman->m_vecPosition.y)};
	const int tileX = position.x >> 7;
	const int tileY = position.y >> 7;
	const int dungeon = RenderDevice::m_bDungeon;
	int track = 5;
	if (g_bCastleWar2)
		track = 10;
	else if (m_pMyHuman->IsInTown())
	{
		const int village = BASE_GetVillage(position.x, position.y);
		track = PtInRect(&CastleTownBounds, position) ? 8 :
			village == 1 ? 3 : village == 3 ? 7 : 1;
	}
	else if (tileY < 26)
	{
		if (position.x >= 1665 && position.x <= 1791 && position.y >= 1537 && position.y <= 1919)
			track = 6;
		else if (dungeon == 3 || (tileX >= 27 && tileX <= 30 && tileY >= 21 && tileY <= 24))
			track = 9;
		else if (dungeon == 4 && m_pRemainText && m_pRemainText->IsVisible())
			track = 5;
		else
			track = PtInRect(&FieldMusicBounds, position) ? 2 : 4;
	}
	else if (tileX > 8 && tileX < 16)
		track = 7;
	else if (tileX == 18 && tileY == 30)
		track = 12;
	else if (tileX >= 17 && tileX <= 19 && tileY >= 30)
		track = 11;

	return track;
}

void TMFieldScene::UpdateZoneMusic()
{
	if (!g_pApp || !g_pApp->m_binactive || !g_pApp->m_pBGMManager)
		return;
	const int track = ZonePresentation();
	if (track && DS_SOUND_MANAGER::m_nMusicIndex != track)
		g_pApp->m_pBGMManager->PlayMusic(track);
}

void SetMinimapPos()
{
	FILE* fpMinimap = nullptr;
	fopen_s(&fpMinimap, "minimap.dat", "rt");

	memset(g_MinimapPos, 0, sizeof(g_MinimapPos));

	if (fpMinimap)
	{
		for (int index = 0; index < 256; ++index)
		{
			char line[512]{};
			asset_load::LineResult result;
			do { result = asset_load::ReadLine(fpMinimap, line); } while (result == asset_load::LineResult::Blank);
			int values[5]{};
			std::string name;
			if (result != asset_load::LineResult::Record || !asset_load::ParseMinimap(line, values, name))
				break;
			auto& position = g_MinimapPos[index];
			position.nX = values[0]; position.nY = values[1];
			position.nCX = values[3]; position.nCY = values[4];
			strcpy_s(position.szTarget, name.c_str());
			const int Color = values[2];

			switch (Color)
			{
			case 1:
				g_MinimapPos[index].dwColor = 0xFFFFFFFF;
				break;
			case 2:
				g_MinimapPos[index].dwColor = 0xFF44AA44;
				break;
			case 3:
				g_MinimapPos[index].dwColor = 0xFF5555FF;
				break;
			case 4:
				g_MinimapPos[index].dwColor = 0xFFAA00FF;
				break;
			}
		}

		fclose(fpMinimap);
	}
}

namespace
{
class PortalListItem final : public SListBoxItem
{
    // Use the column starts in the FieldScene2 portal panel at the design scale.
    static constexpr float DestinationX = 100.0f;
    static constexpr float CoordinatesX = 244.0f;
    static constexpr float RowHeight = 16.0f;

    SText m_field;
    SText m_destination;
    SText m_coordinates;

public:
    PortalListItem(const travel_selection::PortalRow& row, unsigned int color, const SListBox& list)
        : SListBoxItem(nullptr, color, 0.f, 0.f, 0.f, RowHeight, 0, 0x77777777u, 1u, 0),
          m_field(-1, row.field, color, 0.f, 0.f, DestinationX, RowHeight, 0, 0, 1u, 0),
          m_destination(-1, row.destination, color, DestinationX, 0.f, CoordinatesX - DestinationX, RowHeight, 0, 0, 1u, 0),
          m_coordinates(-1, row.coordinates, color, CoordinatesX, 0.f, 68.f, RowHeight, 0, 0, 1u, 0)
    {
        SetSize(list.m_nWidth, m_nHeight);
        for (auto* cell : {&m_field, &m_destination, &m_coordinates})
            cell->SetControlID(field_caption_layout::PortalRowCaption);
    }

    char* GetText() override { return m_field.GetText(); }

    void FrameMove2(stGeomList* drawList, TMVector2 rowPosition, int layer, int selected) override
    {
        SListBoxItem::FrameMove2(drawList, rowPosition, layer, selected);
        m_field.FrameMove2(drawList, rowPosition, layer, 0);
        m_destination.FrameMove2(drawList, rowPosition, layer, 0);
        m_coordinates.FrameMove2(drawList, rowPosition, layer, 0);
    }
};
}

bool AddFlightRow(SListBox& list, int x, int y, const char* destination)
{
    travel_selection::PortalRow row{};
    if (!destination || !*destination || strlen(destination) >= sizeof(row.destination))
        return false;
    sprintf_s(row.field, "%04d %04d", x, y);
    strcpy_s(row.destination, destination);
    strcpy_s(row.coordinates, "0");
    return list.AddItem(new PortalListItem(row, 0xFFFFFFFFu, list)) != 0;
}

static bool LoadPortalPage(SListBox* list, int page)
{
	if (!list)
		return false;
	list->Empty();
	travel_selection::PortalPage rows{};
	if (list->m_nMaxCount - list->m_cEditable < 10 ||
		!travel_selection::ReadPortalPage(WYD748_TextPath("UI\\PotalPos.txt").c_str(), page, rows))
		return false;
	for (auto& row : rows)
	{
        if (!list->AddItem(new PortalListItem(row, row.color | 0xFF000000u, *list)))
		{
			list->Empty();
			return false;
		}
	}
	if (list->m_pScrollBar)
		list->m_pScrollBar->SetCurrentPos(0);
	return true;
}

void TMFieldScene::SetVisiblePotal(int bShow, int nPos)
{
    travel_selection::Reset(m_pPotalList, m_pControlContainer ?
        static_cast<SButton*>(m_pControlContainer->FindControl(12546)) : nullptr);
	if (m_bAirmove_ShowUI == 1)
		AirMove_ShowUI(0);

	auto pPotalPanel = m_pPotalPanel;
	if (!pPotalPanel || (bShow && !LoadPortalPage(m_pPotalList, nPos)))
	{
		if (pPotalPanel)
			pPotalPanel->SetVisible(0);
		else if (m_pPotalList)
			m_pPotalList->Empty();
		if (m_stPotalItem.Header.ID)
			m_pendingPortalItem.Cancel();
		m_stPotalItem = {};
		return;
	}

	char strTmp1[32]{};
	strncpy_s(strTmp1, g_pMessageStringTable[382], _TRUNCATE);
	char strTmp2[32]{};
	strncpy_s(strTmp2, g_pMessageStringTable[383], _TRUNCATE);
	char coordinates[] = "X / Y";
	if (m_pPotalText1)
		m_pPotalText1->SetText(strTmp1, 0);
	if (m_pPotalText2)
		m_pPotalText2->SetText(strTmp2, 0);
	if (m_pPotalText3)
		m_pPotalText3->SetText(coordinates, 0);

	if (bShow && m_pMyHuman)
		m_pMyHuman->ClearSkillApproach();
	pPotalPanel->SetVisible(bShow);
	if (bShow == 1 && m_pSkillPanel && m_pSkillPanel->m_bVisible == 1)
		SetVisibleSkill();
	if (bShow == 1 && m_pCPanel && m_pCPanel->m_bVisible == 1)
		SetVisibleCharInfo();
	if (bShow == 1 && m_pCargoPanel && m_pCargoPanel->m_bVisible == 1)
		SetVisibleCargo(0);
	if (bShow == 1 && m_pAutoTrade && m_pAutoTrade->m_bVisible == 1)
		SetVisibleAutoTrade(0, 0);
	if (bShow == 1 && m_pInvenPanel && m_pInvenPanel->m_bVisible == 1)
		SetVisibleInventory();
	if (bShow == 1 && m_pShopPanel && m_pShopPanel->m_bVisible == 1)
		SetVisibleShop(0);
	if (bShow)
	{
		if (m_pSkillPanel)
			m_pSkillPanel->m_bVisible = 0;

		if (m_pPotalText)
		{
			const int titleRow = nPos >= 0 && nPos <= 5 ? 310 + nPos : 310;
			m_pPotalText->SetText(g_pMessageStringTable[titleRow], 0);
			m_pPotalText->SetTextColor(0xFFFFFFFF);
		}
	}
	else
	{
		memset(&m_stPotalItem, 0, sizeof(m_stPotalItem));
	}
}

void TMFieldScene::CancelPortalSelection()
{
	// The list owns only an unconfirmed scroll. The countdown owns a confirmed one.
	if (m_stPotalItem.Header.ID)
		m_pendingPortalItem.Cancel();
	SetVisiblePotal(0, 0);
}

void TMFieldScene::SetVisibleMiniMap()
{
	if (m_pMiniMapPanel == nullptr)
		return;

	SGridControl::m_sLastMouseOverIndex = -1;

	// Follow the native layout matching the loaded graph, not the INI flag.
	SPanel* pMiniMapBorder = static_cast<SPanel*>(m_pControlContainer->FindControl(290));
	const bool wasVisible = m_pMiniMapPanel->m_bVisible != 0;
	const bool ui2 = m_pMiniMapZoomIn != nullptr;
	// The native layout is computed in 800x600 layout pixels and then scaled
	// by ClientSettings UIScale, so the map grows with the rest of the HUD.
	const float uiScale = RenderDevice::m_fUIScaleX;
	const auto layout = mini_map_layout::Next(wasVisible, TMGround::m_fMiniMapScale, ui2,
		static_cast<float>(g_pDevice->m_dwScreenWidth) / uiScale,
		static_cast<float>(g_pDevice->m_dwScreenHeight) / uiScale);
	const float mapSize = layout.size * uiScale;
	auto px = [uiScale](float value) { return value * uiScale; };
	TMGround::m_fMiniMapScale = layout.scale;
	m_pMiniMapPanel->SetPos(px(layout.x), px(layout.y));
	m_pMiniMapPanel->SetSize(mapSize, mapSize);
	m_pMiniMapPanel->SetVisible(layout.visible);
	if (pMiniMapBorder)
	{
		pMiniMapBorder->SetPos(px(ui2 ? 0.0f : -4.0f), px(ui2 ? 0.0f : -4.0f));
		pMiniMapBorder->SetSize(mapSize + px(ui2 ? 0.0f : 8.0f), mapSize + px(ui2 ? 0.0f : 8.0f));
		pMiniMapBorder->SetVisible(layout.visible && (!ui2 || !layout.expanded));
	}
	// UI2 has eight separate frame pieces, not a scalable root border.
	const float edge = px(8.0f);
	const float last = mapSize - edge;
	const float middle = mapSize - 2.0f * edge;
	const float frame[8][4] = {
		{0, 0, edge, edge}, {edge, 0, middle, edge}, {last, 0, edge, edge},
		{0, edge, edge, middle}, {last, edge, edge, middle},
		{0, last, edge, edge}, {edge, last, middle, edge}, {last, last, edge, edge}};
	for (int i = 0; i < 8; ++i)
	{
		if (auto part = m_pControlContainer->FindControl(5705 + i))
		{
			part->SetPos(frame[i][0], frame[i][1]);
			part->SetSize(frame[i][2], frame[i][3]);
			part->SetVisible(layout.visible && layout.expanded);
		}
	}
	// Native UI2 (FUN_0044ca65) shows the header label above the compact map
	// at (0, -19) and hides it when the map is expanded; FrameMove fills it
	// with "<server group>-<channel>" like WYD.exe 0x47a336.
	if (m_pMiniMapServerPanel)
	{
		m_pMiniMapServerPanel->SetPos(0, px(-19.0f));
		m_pMiniMapServerPanel->SetVisible(ui2 && layout.visible && !layout.expanded);
	}
	// The compact header is a separate child and must not cover the expanded map.
	if (auto header = m_pControlContainer->FindControl(12841u))
		header->SetVisible(layout.visible && !layout.expanded);
	if (m_pMiniMapZoomIn)
	{
		m_pMiniMapZoomIn->SetPos(mapSize - px(19.0f), px(-18.0f));
		m_pMiniMapZoomIn->SetSize(px(13.0f), px(13.0f));
		m_pMiniMapZoomIn->SetVisible(layout.visible && !layout.expanded);
	}
	if (m_pMiniMapZoomOut)
	{
		m_pMiniMapZoomOut->SetPos(mapSize - px(40.0f), 0);
		m_pMiniMapZoomOut->SetSize(px(40.0f), px(38.0f));
		m_pMiniMapZoomOut->SetVisible(layout.visible && layout.expanded);
	}
	if (m_pMiniMapDir)
		m_pMiniMapDir->SetPos(mapSize * 0.5f - m_pMiniMapDir->m_nWidth * 0.5f,
			mapSize * 0.5f - m_pMiniMapDir->m_nHeight * 0.5f);
	if (m_pPositionText)
	{
		// Native UI2 compact map (FUN_0044ca65) writes "X: %4d  Y: %4d" at
		// (13, 120) inside the map; the expanded map keeps a row below it.
		if (ui2 && !layout.expanded)
			m_pPositionText->SetPos(px(13.0f), px(120.0f));
		else
			m_pPositionText->SetPos(0, mapSize + px(2.0f));
		m_pPositionText->SetSize(mapSize, px(20.0f));
		m_pPositionText->m_dwAlignType = ui2 && !layout.expanded ? SText::TEXT_ALIGN_LEFT : SText::TEXT_ALIGN_CENTER;
	}
	if (m_pNetStatsText)
	{
		// Below the coordinates: under the map when they sit inside it (UI2
		// compact), otherwise under their own row below the map.
		const bool coordinatesInside = ui2 && !layout.expanded;
		m_pNetStatsText->SetPos(0, mapSize + px(coordinatesInside ? 2.0f : 20.0f));
		m_pNetStatsText->SetSize(mapSize, px(16.0f));
		m_pNetStatsText->m_dwAlignType = SText::TEXT_ALIGN_CENTER;
		m_pNetStatsText->SetVisible(layout.visible && m_bShowNetStats);
	}

	const bool isVisible = m_pMiniMapPanel->m_bVisible != 0;
	if (isVisible && m_pGround)
		m_pGround->RestoreDeviceObjects();
	if (auto pMiniMapButton = static_cast<SButton*>(m_pControlContainer->FindControl(296)))
		pMiniMapButton->SetSelected(isVisible ? 1 : 0);
	if (m_pPositionText)
		m_pPositionText->SetVisible(isVisible ? 1 : 0);
	if (g_pSoundManager)
	{
		if (auto pSoundData = g_pSoundManager->GetSoundData(51))
			pSoundData->Play(0, 0);
	}
	return;
}

void TMFieldScene::SetCameraView()
{
	auto pCamera = g_pObjectManager->m_pCamera;
	if (pCamera->m_dwSetTime)
		return;

	m_nCameraMode += 1;
	if (m_nCameraMode > 2)
		m_nCameraMode = 0;

	if (m_bIsDungeon == 1 && m_nCameraMode == 1)
		m_nCameraMode = 2;

	if (m_nCameraMode == 0)
	{
		// Without a focused object (field transition) use the ordinary angles
		// instead of reading its position (ENTA-R5, C-09/C-23).
		const auto pFocus = g_pObjectManager->m_pCamera->GetFocusedObject();
		if (pFocus &&
			map_region::IsSnowField(map_region::CellOf(pFocus->m_vecPosition)))
		{
			pCamera->m_fVerticalAngle = -0.64114136f;
			pCamera->m_fHorizonAngle = 1.013417f;
		}
		else
		{
			pCamera->m_fVerticalAngle = -0.76999825f;
			pCamera->m_fHorizonAngle = 0.80142671f;
		}

		pCamera->m_nQuaterView = 0;
		pCamera->m_fSightLength = camera_zoom::FieldDefaultDistance;
		pCamera->m_fWantLength = camera_zoom::FieldDefaultDistance;
		pCamera->m_fCamHeight = 0.33f;
		g_pDevice->m_bFog = 1;
	}
	else if (m_nCameraMode == 1)
	{
		// Without a focused object (field transition) use the ordinary angles
		// instead of reading its position (ENTA-R5, C-09/C-23).
		const auto pFocus = g_pObjectManager->m_pCamera->GetFocusedObject();
		if (pFocus &&
			map_region::IsSnowField(map_region::CellOf(pFocus->m_vecPosition)))
		{
			pCamera->m_fVerticalAngle = -0.64114136f;
			pCamera->m_fHorizonAngle = 1.013417f;
		}
		else
		{
			pCamera->m_fVerticalAngle = -0.76999825f;
			pCamera->m_fHorizonAngle = 0.80142671f;
		}

		pCamera->m_nQuaterView = 0;
		pCamera->m_fSightLength = 11.0f;
		pCamera->m_fWantLength = 11.0f;
		pCamera->m_fCamHeight = 0.33f;
		g_pDevice->m_bFog = 1;
	}
	else if (m_nCameraMode == 2)
	{
		pCamera->m_nQuaterView = 0;
		pCamera->m_fVerticalAngle = 0.1f;
		pCamera->m_fSightLength = 3.5f;
		pCamera->m_fWantLength = 3.5f;
		pCamera->m_fCamHeight = 0.33f;
		pCamera->m_fHorizonAngle = 3.1415927f;
		g_pDevice->m_bFog = 1;
	}
	if (m_pSky)
		m_pSky->m_bVisible = 0;

	auto pBtnCamera = (SButton*)m_pControlContainer->FindControl(308);
	if (pBtnCamera)
		pBtnCamera->SetSelected(0);
}

void TMFieldScene::InitCameraView()
{
	auto pCamera = g_pObjectManager->m_pCamera;
	pCamera->m_fMaxCamLen = camera_zoom::FieldMaximumDistance;
	pCamera->m_nQuaterView = 0;
	pCamera->m_fVerticalAngle = -0.78539819f;
	pCamera->m_fSightLength = camera_zoom::FieldDefaultDistance;
	pCamera->m_fWantLength = camera_zoom::FieldDefaultDistance;
	pCamera->m_fCamHeight = 0.33000001f;
	pCamera->m_fHorizonAngle = 0.78539819f;
	g_pDevice->m_bFog = 1;
	if (m_pSky)
		m_pSky->m_bVisible = 0;
	m_bTab = 0;
	// Preserve the final view even if DirectInput loses focus during entry.
	pCamera->m_fBackVerticalAngle = pCamera->m_fVerticalAngle;
	pCamera->m_fBackHorizonAngle = pCamera->m_fHorizonAngle;
	pCamera->EarthQuake(10);
}

void TMFieldScene::SetVisibleNameLabel()
{
	m_bShowNameLabel = m_bShowNameLabel == 0;

	auto pBtnName = static_cast<SButton*>(m_pControlContainer->FindControl(307u));

	if (pBtnName)
		pBtnName->SetSelected(m_bShowNameLabel == 0);
}

void TMFieldScene::SetWeather(int nWeather)
{
	if (!IsWeatherValue(nWeather))
		return;
	// Record the server weather even while a BerialGuard aura overrides it.
	m_berielAura.SetServer(nWeather);
	g_nWeather = m_berielAura.Effective();
	UpdateWeatherEffects();
}

void TMFieldScene::UpdateBerialAura(unsigned int now)
{
	m_berielAura.Release(now);
	if (m_pMyHuman && m_pHumanContainer)
	{
		const auto& playerPos = m_pMyHuman->m_vecPosition;
		for (auto node = m_pHumanContainer->m_pDown; node; node = node->m_pNextLink)
		{
			const auto* human = static_cast<const TMHuman*>(node);
			if (human->m_nClass == beriel_aura::kGuardClass && !human->m_dwDelayDel && !human->m_cDie &&
				beriel_aura::InRange(human->m_vecPosition.x - playerPos.x, human->m_vecPosition.y - playerPos.y))
			{
				m_berielAura.Refresh(now);
				break;
			}
		}
	}
	g_nWeather = m_berielAura.Effective();
	if (m_pGround)
		RenderDevice::m_bDungeon = m_berielAura.DungeonClass(m_pGround->m_bDungeon);
}

void TMFieldScene::UpdateWeatherEffects()
{
	const int skyHour = weather_presentation::SkyHour(g_pTimerManager->GetServerTime(),
		m_pGround ? m_pGround->m_bDungeon : 0);
	const int weather = m_pMyHuman ? weather_presentation::Resolve(m_berielAura.server,
		static_cast<int>(m_pMyHuman->m_vecPosition.x) >> 7,
		static_cast<int>(m_pMyHuman->m_vecPosition.y) >> 7,
		m_pGround ? m_pGround->m_bDungeon : 0, m_berielAura.Active(), skyHour) : kWeatherClear;
	weather_presentation::Apply(weather, m_pRain, m_pSnow, m_pSnow2);
	if (m_pSky)
	{
		const int transition = weather_presentation::SkyTransition(weather, m_pSky->m_nState, skyHour);
		if (transition >= 0)
			m_pSky->SetWeatherState(transition);
	}
}

// Ambient sounds and particles around the player (WYD.exe 7.48, 0x4776C3).
void TMFieldScene::UpdateAmbience(unsigned int now)
{
	if (!m_pMyHuman || !m_pGround || !m_pEffectContainer)
		return;

	const TMVector3 player{ m_pMyHuman->m_vecPosition.x, m_pMyHuman->m_fHeight, m_pMyHuman->m_vecPosition.y };
	const field_ambience::Place place{ map_region::CellOf(m_pMyHuman->m_vecPosition), m_pGround->m_bDungeon,
		m_pSky ? m_pSky->m_nState : weather_presentation::kSkyDay, g_nWeather == kWeatherClear,
		m_pMyHuman->IsInHouse() != 0 };

	for (const int sound : field_ambience::kLoopSounds)
	{
		if (field_ambience::LoopWanted(sound, place))
			GetSoundAndPlayIfNot(sound, 0, 1);
		else if (g_pSoundManager)
			g_pSoundManager->StopSound(sound);
	}

	if (!m_ambience.tick.Due(now, field_ambience::kTick))
		return;

	const bool showParticles = !g_bHideEffect && !IdleHidesAmbient();
	const auto addParticle = [&](int texture, float size, int roll, const TMVector3& start,
		float speed, float horizontal, float vertical, int motion, unsigned int color)
	{
		auto* particle = new TMEffectBillBoard(texture, 20000, size, size, size, 0.0f, 1, 80);
		particle->m_vecPosition = start;
		particle->m_vecStartPos = start;
		particle->m_fCircleSpeed = speed + static_cast<float>(roll) * 0.1f;
		particle->m_fParticleH = horizontal;
		particle->m_fParticleV = vertical;
		particle->m_nParticleType = motion;
		particle->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
		particle->SetColor(color);
		m_pEffectContainer->AddChild(particle);
	};

	if (const int bird = field_ambience::BirdSound(place, rand()))
		GetSoundAndPlayIfNot(bird, 0, 0);
	if (showParticles && field_ambience::HasDayParticles(place))
	{
		const int roll = rand() % 7;
		const float offset = static_cast<float>(2 - roll);
		const int drift = rand() % 7;
		addParticle(field_ambience::DayTexture(place.cell), 0.2f, roll,
			{ player.x + offset, player.y + static_cast<float>(roll) * 0.2f + 1.0f, player.z + offset },
			1.0f, static_cast<float>(rand() % 7) * 0.5f + 7.0f, static_cast<float>(drift) * 0.1f + 1.0f,
			drift % 3 + 3, 0xAAAAAAAA);
	}
	if (showParticles && field_ambience::HasFireflies(place))
	{
		const int roll = rand() % 7;
		const float offset = static_cast<float>(2 - roll);
		const TMVector3 start{ player.x + offset, player.y + 1.5f + static_cast<float>(roll) * 0.2f, player.z + offset };
		const float horizontal = static_cast<float>(roll) * 0.5f + 5.0f;
		const float vertical = static_cast<float>(roll) * 0.05f + 0.2f;
		addParticle(56, 0.2f, roll, start, 1.5f, horizontal, vertical, roll % 3 + 6, 0xFFFFFF00);
		addParticle(60, 0.07f, roll, start, 1.5f, horizontal, vertical, roll % 3 + 6, 0xFFFFFF00);
	}
	if (field_ambience::HasThunder(place) && m_ambience.thunder.Due(now, field_ambience::kThunderInterval))
		GetSoundAndPlay(field_ambience::kThunderSound, 0, 0);
	if (field_ambience::HasGusts(place) && m_ambience.gusts.Due(now))
	{
		GetSoundAndPlay(field_ambience::kGustSound, 0, 0);
		for (int index = 0; showParticles && index < field_ambience::kGustQuads; ++index)
			m_pEffectContainer->AddChild(new TMWindGust(index, static_cast<float>(rand() % 5 * 50 + 300), field_ambience::GustTexture(place)));
		m_ambience.gusts.Blew(rand());
	}
	if (showParticles && field_ambience::HasFireballs(place) &&
		m_ambience.fireballs.Due(now, field_ambience::kFireballInterval))
	{
		for (int index = 0; index < field_ambience::kFireballs; ++index)
		{
			const int along = rand() % 5;
			const int across = rand() % 5;
			const TMVector3 start{ player.x - 16.0f + static_cast<float>(index + 4 * along), player.y + 8.0f,
				player.z - 12.0f + static_cast<float>(index + 2 * across) };
			const TMVector3 target{ player.x + 4.0f + static_cast<float>(index + 2 * along), player.y + 0.5f,
				player.z + 4.0f + static_cast<float>(index + across) };
			m_pEffectContainer->AddChild(new TMSkillMagicArrow(start, target, 3, nullptr));
		}
	}
}

int TMFieldScene::OnPacketCreateMobCompat(MSG_STANDARD* pStd)
{
	// The compact 7.48 field path materializes only renderable entities.  The
	// full source handler also updates party, trade, target and HUD controls;
	// those controls are absent in the legacy resource and must not be touched
	// while the character/world synchronization is being established.
	if (!pStd || !m_pHumanContainer)
		return 1;

	auto pCreateMob = reinterpret_cast<MSG_CreateMob*>(pStd);
	// Trade packets reuse byte 327 as shop-title text, never as tab color.
	const unsigned char tabColor = pStd->Type == MSG_CreateMob_Opcode
		? pCreateMob->TabColor : 0;
	// Trade packets also reuse byte 326 (Server in 0x364) for the shop title;
	// their citizenship is MSG_CreateMobTrade::Server at byte 350.
	const char citizen = static_cast<char>(create_mob_view::Citizen(
		reinterpret_cast<const unsigned char*>(pStd), pStd->Size, pStd->Type));
	auto pExisting = pCreateMob->MobID == g_pObjectManager->m_dwCharID
		? m_pMyHuman : g_pObjectManager->GetHumanByID(pCreateMob->MobID);
	if (pExisting && entity_reentry::Replace(pExisting == m_pMyHuman,
		pExisting->m_nWillDie, pExisting->m_dwDelayDel, pExisting->m_cDeleted != 0))
	{
		// Retire all target/effect references before creating the new actor.
		// DeleteObject marks the old node; normal scene cleanup owns destruction.
		CloseActorInteractions(pCreateMob->MobID);
		m_merchantPricePolicies.Erase(pCreateMob->MobID);
		pExisting->DelayDelete();
		g_pObjectManager->DeleteObject(pExisting);
		pExisting = nullptr;
	}
	if (pExisting)
	{
		// A metadata refresh must not respawn the entity or interrupt movement.
		pExisting->SetTabLabel(pCreateMob->Nick, tabColor);
		if (pExisting->m_citizen != citizen)
		{
			pExisting->m_citizen = citizen;
			pExisting->SetPacketEquipItem(pCreateMob->Equip);
			// Rebuild the cape with the new emblem and its colors (ENTA-R4, A14-08).
			pExisting->SetColorItem(reinterpret_cast<char*>(pCreateMob->Equip2));
			pExisting->RefreshMantua();
		}
		if (pCreateMob->MobID < 1000)
		{
			const auto guildRank = static_cast<unsigned char>(pCreateMob->GuildLevel);
			if (pExisting->m_usGuild != pCreateMob->Guild || pExisting->m_sGuildLevel != guildRank)
			{
				pExisting->m_usGuild = pCreateMob->Guild;
				pExisting->m_sGuildLevel = guildRank;
				if (pExisting == m_pMyHuman)
				{
					g_pObjectManager->m_stMobData.Guild = pCreateMob->Guild;
					g_pObjectManager->m_stMobData.GuildLevel = pCreateMob->GuildLevel;
				}
				pExisting->UpdateGuildName();
			}
			pExisting->m_ucChaosLevel = static_cast<unsigned char>(pCreateMob->MobName[12]);
		}
		pExisting->UpdateNameColor748();
		return 1;
	}
	if (pCreateMob->MobID == g_pObjectManager->m_dwCharID)
		return 1; // Login owns the authoritative self's lifetime.

	if (pCreateMob->MobID >= merchant_price_policy::MinMerchantID)
	{
		CloseActorInteractions(pCreateMob->MobID);
		m_merchantPricePolicies.Erase(pCreateMob->MobID);
	}

	auto pHuman = new TMHuman(this);
	if (!pHuman)
		return 1;

	pHuman->m_dwID = pCreateMob->MobID;
	pHuman->m_usGuild = pCreateMob->Guild;
	pHuman->m_citizen = citizen;
	pHuman->m_nCurrentKill = 0;
	pHuman->m_nTotalKill = 0;
	pHuman->m_ucChaosLevel = pCreateMob->MobID < 1000
		? static_cast<unsigned char>(pCreateMob->MobName[12]) : 75;
	pCreateMob->Nick[25] = 0;
	if (pCreateMob->MobID < 1000)
		player_mob_name::Decode(pCreateMob->MobName, pHuman->m_szName);
	else
		strncpy_s(pHuman->m_szName, pCreateMob->MobName, 15);
	pHuman->SetTabLabel(pCreateMob->Nick, tabColor);

	// Equipment and affects are copied before InitObject because the skin
	// builder derives the visible mesh, mount and weapon state from these fields.
	memcpy(pHuman->m_usAffect, pCreateMob->Affect, sizeof(pHuman->m_usAffect));
	pHuman->SetPacketEquipItem(pCreateMob->Equip);
	pHuman->SetColorItem(reinterpret_cast<char*>(pCreateMob->Equip2));
	memcpy(&pHuman->m_stScore, &pCreateMob->Score, sizeof(pHuman->m_stScore));
	pHuman->SetCharHeight(pHuman->m_stScore.Con);
	pHuman->SetRace(pCreateMob->Equip[0] & 0x0FFF);
	pHuman->InitObject();
	// Other characters receive their guild mark when they appear, as the own
	// character does from its score update. GuildLevel is the guild rank.
	pHuman->m_sGuildLevel = static_cast<unsigned char>(pCreateMob->GuildLevel);
	if (pCreateMob->Guild && pCreateMob->MobID < 1000)
	{
		pHuman->m_stGuildMark.bHideGuildmark = 0;
		pHuman->m_stGuildMark.nGuild = pCreateMob->Guild & 0xFFF;
		pHuman->m_stGuildMark.nGuildChannel = (pCreateMob->Guild >> 12) & 0xF;
		pHuman->m_stGuildMark.nSubGuild = BASE_GetSubGuild(pHuman->m_sGuildLevel);
		pHuman->m_stGuildMark.sGuildIndex = pHuman->m_sGuildLevel;
		Guildmark_Create(&pHuman->m_stGuildMark);
	}
	if (pStd->Type == MSG_CreateMobTrade_Opcode)
	{
		auto pCreateMobTrade = reinterpret_cast<MSG_CreateMobTrade*>(pStd);

		// The native 7.48 lifecycle uses this same field to render the shop title
		// and to enable the 0x39A click request, so the compat spawn must retain it.
		memcpy(pHuman->m_TradeDesc, pCreateMobTrade->Desc, sizeof(pHuman->m_TradeDesc));
		pHuman->m_TradeDesc[sizeof(pHuman->m_TradeDesc) - 1] = 0;
        if (m_browseSerial && m_stAutoTrade.TargetID == pHuman->m_dwID)
            RefreshShopName(pHuman);
		if (pHuman->m_pAutoTradeDesc)
			pHuman->m_pAutoTradeDesc->SetText(pHuman->m_TradeDesc, 0);
	}
	else
	{
		memset(pHuman->m_TradeDesc, 0, sizeof(pHuman->m_TradeDesc));
		if (pHuman->m_pAutoTradeDesc)
			pHuman->m_pAutoTradeDesc->SetText(pHuman->m_TradeDesc, 0);
	}
	pHuman->CheckAffect();
	pHuman->CheckWeapon(pCreateMob->Equip[6] & 0x0FFF, pCreateMob->Equip[7] & 0x0FFF);

	// Reserved's high nibble is the native direction field; preserving it makes
	// observers see the same initial facing as the authoritative 7.48 packet.
	float fAngle = 0.0f;
	switch ((static_cast<unsigned char>(pHuman->m_stScore.Merchant) >> 4) & 0x0F)
	{
	case 6: fAngle = WydToRadian(180.0f); break;
	case 9: fAngle = WydToRadian(135.0f); break;
	case 8: fAngle = WydToRadian(90.0f); break;
	case 7: fAngle = WydToRadian(45.0f); break;
	case 1: fAngle = WydToRadian(315.0f); break;
	case 2: fAngle = WydToRadian(270.0f); break;
	case 3: fAngle = WydToRadian(225.0f); break;
	default: break;
	}
	pHuman->InitAngle(0.0f, fAngle, 0.0f);

	const TMVector2 vecPosition{
		static_cast<float>(pCreateMob->PosX) + 0.5f,
		static_cast<float>(pCreateMob->PosY) + 0.5f};
	pHuman->m_cHide = (pHuman->m_dwID < 1000) && ((pHuman->m_stScore.Merchant & 1) != 0);
	// The roster outlives visible actors. Restore its projection after InitObject.
	ProjectPartyMember(pHuman->m_dwID, pHuman);
	const float localHeight = m_pGround ? m_pGround->GetHeight(vecPosition) : -10000.0f;
	if (localHeight == -10000.0f)
		pHuman->InitFieldPosition(*this, vecPosition);
	else
		pHuman->InitPosition(vecPosition.x, localHeight, vecPosition.y);
	m_pHumanContainer->AddChild(pHuman);
	if (!pHuman->m_cHide &&
		create_mob_view::EmergesFromGround(pCreateMob->CreateType, pHuman->m_nSkinMeshType))
		GetSoundAndPlay(303, 0, 0);
	// The own character shows this at the position packet of the login.
	// An invisible character must not show where it enters.
	if (!pHuman->IsHiddenFromObserver() && localHeight != -10000.0f && m_pEffectContainer &&
		pStd->Type == MSG_CreateMob_Opcode && create_mob_view::EntersWorld(pCreateMob->CreateType))
	{
		const TMVector3 position{ vecPosition.x, localHeight + 0.05f, vecPosition.y };
		m_pEffectContainer->AddChild(new TMEffectStart(position, create_mob_view::EntryLight(pHuman->m_nSkinMeshType), nullptr));
		pHuman->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP, 0);
		m_pEffectContainer->AddChild(new TMEffectLevelUp(position, 0));
	}
	return 1;
}

int TMFieldScene::OnPacketWeather(MSG_STANDARDPARM* pStd)
{
	// The dispatcher validated the 16-byte frame; ignore unknown values.
	if (!pStd || !IsWeatherValue(pStd->Parm))
		return 1;
	SetWeather(pStd->Parm);
	return 1;
}

int TMFieldScene::OnPacketKefraPortalState(const kefra_portal::State* packet)
{
	if (!m_kefraPortal.Apply(packet, sizeof(kefra_portal::State)))
		return 0;
	if (!m_kefraPortal.IsOpen() && m_pMessageBox && m_pMessageBox->IsVisible() &&
		m_pMessageBox->m_dwMessage == 16 && m_nLastPotal >= 0 &&
		m_nLastPotal < static_cast<int>(_countof(g_TeleportTable)))
	{
		const auto& portal = g_TeleportTable[m_nLastPotal];
		if (kefra_portal::IsPassagePromptCell(portal.nX, portal.nY))
		{
			CancelFieldConfirmation();
			m_bTeleportMsg = 0;
		}
	}
	return 1;
}

int TMFieldScene::OnPacketCreateItem(MSG_CreateItem* pMsg)
{
	if (!pMsg || !g_pObjectManager || !m_pGround || !m_pItemContainer ||
		!IsGroundItemDefinitionIndex(pMsg->Item.sIndex))
		return 0;

	auto pOldItem = (TMItem*)g_pObjectManager->GetItemByID(pMsg->ItemID);
	const bool isGate = BASE_GetItemAbility(&pMsg->Item, 34) > 0;
	const bool isCannon = !isGate && g_pItemList[pMsg->Item.sIndex].nIndexMesh == 1607;
	// An existing ID may be updated in place only when its concrete renderer
	// still matches the incoming item. Casting a regular item to TMGate would
	// write gate fields beyond the allocated object.
	if (pOldItem &&
		(isGate != (dynamic_cast<TMGate*>(pOldItem) != nullptr) ||
		 isCannon != (dynamic_cast<TMCannon*>(pOldItem) != nullptr)))
		return 0;

	if (isGate)
	{
		TMGate* pItem = nullptr;

		if (pOldItem)
			pItem = static_cast<TMGate*>(pOldItem);
		else
		{
			pItem = new TMGate();
		}

		if (!pItem)
			return 1;

		pItem->InitItem(pMsg->Item);
		pItem->InitGate(pMsg->Item);

		pItem->m_dwID = pMsg->ItemID;
		pItem->m_nMaskIndex = 0;
		pItem->InitObject();
		pItem->InitAngle(0.0f, ((float)pMsg->Rotate * WydToRadian(180)) / 2.0f, 0.0f);

		float fX = (float)pMsg->GridX + 0.5f;
		float fY = (float)pMsg->GridY + 0.5f;

		float fHeight = m_pGround->GetHeight(TMVector2(fX, fY));

		if (fHeight < -500.0f)
		{
			auto pOtherGround = m_pGroundList[(m_nCurrentGroundIndex + 1) % 2];
			if (pOtherGround)
				fHeight = pOtherGround->GetHeight(TMVector2(fX, fY));
			else
			{
				TMScene::FrameMove(0);
				pOtherGround = m_pGroundList[(m_nCurrentGroundIndex + 1) % 2];
				if (pOtherGround)
					fHeight = pOtherGround->GetHeight(TMVector2(fX, fY));
			}
		}

		pItem->InitPosition(fX, fHeight, fY);
		pItem->m_sAuth = 1;

		int nMaskIndex = BASE_GetItemAbility(&pMsg->Item, 34);
		BASE_UpdateItem2(nMaskIndex, pMsg->GridX, pMsg->GridY, (char*)m_HeightMapData,
			(int)(pItem->m_fAngle / WydToRadian(90)), pMsg->Height, (const char*)m_GateMapData);

		pItem->m_nMaskHeight = static_cast<unsigned char>(pMsg->Height);
		pItem->SetState((EGATE_STATE)pMsg->State);
		if (!pOldItem)
			m_pItemContainer->AddChild(pItem);

		return 1;
	}

	TMItem* pItem = nullptr;
	if (pOldItem)
		pItem = pOldItem;
	else if (isCannon)
	{
		pItem = new TMCannon();
		pItem->m_dwObjType = 1607;
	}
	else
	{
		pItem = new TMItem();
	}

	if (!pItem)
		return 1;

	pItem->InitItem(pMsg->Item);
	pItem->m_dwID = pMsg->ItemID;
	pItem->m_nMaskIndex = 0;
	pItem->InitObject();
	pItem->InitAngle(0.0f, ((float)pMsg->Rotate * WydToRadian(180)) / 2.0f, 0.0f);

	float fX = (float)pMsg->GridX + 0.5f;
	float fY = (float)pMsg->GridY + 0.5f;

	float fHeight = GroundGetMask(TMVector2(fX, fY)) * 0.1f;
	pItem->InitPosition(fX, fHeight + 0.1f, fY);

	if (!pOldItem)
		m_pItemContainer->AddChild(pItem);

	if (pMsg->Create == 1)
	{
		if (BASE_GetItemAbility(&pMsg->Item, 38) == 2)
			GetSoundAndPlay(44, 0, 0);
		else if (pMsg->Item.sIndex == 412 || pMsg->Item.sIndex == 413 || pMsg->Item.sIndex == 4141 ||
			pMsg->Item.sIndex == 419 || pMsg->Item.sIndex == 420)
		{
			GetSoundAndPlay(48, 0, 0);
		}
		else if (pMsg->Item.sIndex == 747)
		{
			GetSoundAndPlay(306, 0, 0);
		}
		else
			GetSoundAndPlay(45, 0, 0);
	}

	return 1;
}

int TMFieldScene::OnPacketEnvEffect(MSG_STANDARD* pStd)
{
	auto pEnvEffect = reinterpret_cast<MSG_EnvEffect*>(pStd);
	if (pEnvEffect->x1 > pEnvEffect->x2 || pEnvEffect->y1 > pEnvEffect->y2 || !m_pEffectContainer)
		return 1;

	// The server rectangle has no size bound. Only the height window around
	// the player has terrain, so clip the 4 x 3 grid to it (same grid phase)
	// before allocating one effect per point.
	const auto spanY = env_effect_area::Clip(pEnvEffect->y1, pEnvEffect->y2, 3,
		g_HeightPosY, g_HeightPosY + env_effect_area::kHeightWindow);
	const auto spanX = env_effect_area::Clip(pEnvEffect->x1 + 1, pEnvEffect->x2, 4,
		g_HeightPosX, g_HeightPosX + env_effect_area::kHeightWindow);

	for (int nY = spanY.first; nY < spanY.end; nY += 3)
	{
		for (int nX = spanX.first; nX < spanX.end; nX += 4)
		{
			unsigned int dwColor = 0x44444444;

			TMVector2 vec{ (float)nX, (float)nY + 1.0f };
			float fHeight = (float)GroundGetMask(vec) * 0.1f;
			if (pEnvEffect->Effect == 32)
			{
				auto pExplosion = new TMSkillExplosion2(TMVector3(vec.x, fHeight, vec.y), 0, 1.5f, 210, dwColor);
				m_pEffectContainer->AddChild(pExplosion);
			}
		}
	}

	return 1;
}
