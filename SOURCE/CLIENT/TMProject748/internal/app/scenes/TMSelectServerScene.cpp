#include "pch.h"
#include "TMSelectServerScene.h"
#include "TMGlobal.h"
#include "DirShow.h"
#include "SControlContainer.h"
#include "TMCamera.h"
#include "TMGround.h"
#include "TMSun.h"
#include "TMSky.h"
#include "TMSnow.h"
#include "TMLog.h"
#include "TMObjectContainer.h"
#include "ServerEndpoint.h"
#include "ServerStatus.h"
#include "ClientLanguage.h"
#include "ServerChannelLabel.h"
#include "WYD748Assets.h"
#include "TMHuman.h"
#include "TMUtil.h"
#include "../../application/SceneSafetyPolicy.h"
#include <algorithm>
#include <memory>

int IsCastle(int nServerIndex)
{
	int iweek = BASE_GetWeekNumber();
	return !(iweek % 7) && (int)((iweek / 7) & 2) != nServerIndex % 2;
}
 
TMSelectServerScene::TMSelectServerScene()
	: TMScene()
{
	m_eSceneType = ESCENE_TYPE::ESCENE_SELECT_SERVER;
	memset(m_HeightMapData, 0, sizeof(m_HeightMapData));

	if (g_pApp->m_pBGMManager != nullptr)
		g_pApp->m_pBGMManager->PlayMusic(0);

	g_nBattleMaster = 0;
}

TMSelectServerScene::~TMSelectServerScene()
{
	if (g_pSoundManager != nullptr)
	{
		if (g_pSoundManager->GetSoundData(102) != nullptr &&
			g_pSoundManager->GetSoundData(102)->IsSoundPlaying())
		{
			g_pSoundManager->GetSoundData(102)->Stop();
		}
	}
}

int TMSelectServerScene::InitializeScene()
{
	// The live 7.48 client selects Scene2 and completes it with NewUI panels at
	// runtime. SelServerScene.bin is the older wooden skin, not a fallback.
	if (!LoadRC("UI\\SelServerScene2.txt"))
		return 0;
	PlaceCaptions(caption_placement::ServerSelection, std::size(caption_placement::ServerSelection));

	// The 7.48 asset is a fixed binary table; load it once before building the
	// server-group controls. A text parser must never consume this file.
	if (!WYD748_LoadServerNameList(
		ServerName_Path,
		g_szServerNameList,
		_countof(g_szServerNameList),
		g_nServerCountList,
		_countof(g_nServerCountList)))
	{
		LOG_WRITELOG("Can't Read WYD 7.48 Server Name Data [sn.bin]\r\n");
		return 0;
	}

	// A truncated Scene2 resource may still parse successfully. All controls
	// used without optional guards below must exist before InitializeUI builds
	// children or the scene advances to login.
	const int requiredControls[] = {
		P_SERVER_SEL, L_SELECT_SERVERG, L_SELECT_SERVER, P_LOGIN_BOX,
		B_LOGIN_OK, B_QUIT, B_CREATE_ID, TMP_LOGO_PANEL1, TMP_LOGO_PANEL2,
		E_LOGIN_ID, E_LOGIN_PASSWORD
	};
	for (int controlID : requiredControls)
	{
		if (!m_pControlContainer->FindControl(controlID))
		{
			LOG_WRITELOG("Missing WYD 7.48 Server Scene control [%d]\r\n", controlID);
			return 0;
		}
	}

	g_pCursor->SetVisible(0);
	g_pDevice->m_dwClearColor = 0;

	memset(m_pGroupPanel, 0, sizeof m_pGroupPanel);

	// The 7.48 executable uses 140 logical pixels when stretching the channel
	// column. Set the contract before InitializeUI builds its dependent panels.
	g_nChannelWidth = 140;

	InitializeUI();

	m_pLoginPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(P_LOGIN_BOX));
	m_pLoginBtns[0] = static_cast<SButton*>(m_pControlContainer->FindControl(B_LOGIN_OK));
	m_pLoginBtns[2] = static_cast<SButton*>(m_pControlContainer->FindControl(B_QUIT));
	m_pLoginBtns[1] = static_cast<SButton*>(m_pControlContainer->FindControl(B_CREATE_ID));

	m_pLogoPanels[0] = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_LOGO_PANEL1));
	m_pLogoPanels[1] = static_cast<SPanel*>(m_pControlContainer->FindControl(TMP_LOGO_PANEL2));

	m_pLogoPanels[0]->SetVisible(1);
	m_pLogoPanels[1]->SetVisible(1);

	m_pSelServerText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_SEL_SERVER_TEXT));
	m_pSelChannelText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_SEL_CHANNEL_TEXT));

	m_pLoginPanelText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_BOX_TEXT));
	m_pLoginIDText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_ID_TEXT));
	m_pLoginPasswordText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_PASSWORD_TEXT));


	float nHeight = static_cast<float>(g_pDevice->m_dwScreenHeight) * 0.5f - static_cast<float>(m_pLoginPanel->m_nHeight) * 0.5f;
	m_pLoginPanel->SetPos(static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f - m_pLoginPanel->m_nWidth * 0.5f, nHeight);

	if (g_pDevice->m_dwScreenWidth == 1600)
	{
		float fWidthRatio = RenderDevice::m_fWidthRatio;
		float fHeightRatio = RenderDevice::m_fHeightRatio;

		m_pLogoPanels[0]->SetRealSize(256 * fWidthRatio, 256.0f * fHeightRatio);
		m_pLogoPanels[1]->SetRealSize(256 * fWidthRatio, 256.0f * fHeightRatio);
		const float centerX = static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f;
		m_pLogoPanels[0]->SetRealPos(centerX - m_pLogoPanels[0]->m_nWidth, 10.0f * fHeightRatio);
		m_pLogoPanels[1]->SetRealPos(centerX, 10.0f * fHeightRatio);
	}
	else
	{
		int nAddHeight = 0;
		if (g_pDevice->m_dwScreenWidth == 1024)
			nAddHeight = 20;
		// WYD.exe 7.48 FUN_004a8f14 adds forty pixels only at 1280-wide mode.
		// The transposed literal left the native logo/server composition displaced.
		else if (g_pDevice->m_dwScreenWidth == 1280)
			nAddHeight = 40;

		m_pLogoPanels[0]->SetPos(static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f - m_pLogoPanels[0]->m_nWidth, 10.0f * RenderDevice::m_fHeightRatio + static_cast<float>(nAddHeight));
		m_pLogoPanels[1]->SetPos(static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f, 10.0f * RenderDevice::m_fHeightRatio + static_cast<float>(nAddHeight));
	}

	m_pEditID = static_cast<SEditableText*>(m_pControlContainer->FindControl(E_LOGIN_ID));
	m_pEditPW = static_cast<SEditableText*>(m_pControlContainer->FindControl(E_LOGIN_PASSWORD));

	g_nServerGroupNum = 0;
	g_pObjectManager->m_cCharacterSlot = -1;
	g_pObjectManager->m_cSelectShortSkill = 0;

	memset(&g_pObjectManager->m_stSelCharData, 0, sizeof STRUCT_SELCHAR);
	memset(g_pObjectManager->m_stItemCargo, 0, sizeof STRUCT_ITEM * MAX_CARGO);
	//memset(g_pObjectManager->m_stItemSkinMont, 0, sizeof STRUCT_ITEM * MAX_CARGO);
	memset(&g_pObjectManager->m_stMobData, 0, sizeof STRUCT_MOB);

	for (int i = 0; i < 4; ++i)
		g_pObjectManager->m_stMobData.ShortSkill[i] = -1;

	if (g_pSocketManager)
		g_pSocketManager->CloseSocket();

	if (g_pObjectManager->m_bBilling == 1)
	{
		g_pObjectManager->m_bBilling = 0;

		m_pMessageBox->SetMessage(g_pMessageStringTable[132], 0, 0);
		m_pMessageBox->SetVisible(1);
	}


	m_cLogin = 0;

	for (int i = 0; i < 3; ++i)
	{
		if (i < 2)
			m_pLoginBtns[i]->m_GCPanel.dwColor = 0;

		if (m_pLoginBtns[i])
		{
			m_pLoginBtns[i]->SetVisible(0);
		}
	}

	m_pLoginPanel->SetVisible(0);
	m_pLoginPanel->m_GCPanel.dwColor = 0;

	g_pDevice->m_nHeightShift = 0;
	g_pObjectManager->m_pCamera->SetViewMode(0);

	memset(m_HeightMapData, 0, sizeof m_HeightMapData);

	SYSTEMTIME sceneDate{};
	GetLocalTime(&sceneDate);
	const auto& demo = login_scene::ForMinute(sceneDate.wMinute);
	const auto isPresent = [](const char* path) { return GetFileAttributesA(path) != INVALID_FILE_ATTRIBUTES; };
	if (isPresent(demo.terrain) && isPresent(demo.objects) && isPresent(demo.actors) && isPresent(demo.cameraFile))
		ReadCameraPos(demo.camera);
	// A damaged installation keeps the still view of Armia as its background.
	m_pDemoScene = m_nCameraLoop > 0 ? &demo : nullptr;

	const char* szMapPath = m_pDemoScene ? demo.terrain : "Env\\Field1616.trn";
	const char* szDataPath = m_pDemoScene ? demo.objects : "Env\\Field1616.dat";
	g_HeightPosX = m_pDemoScene ? demo.heightX : 896;
	g_HeightPosY = m_pDemoScene ? demo.heightY : 1536;

	auto ground = std::make_unique<TMGround>();

	if (!ground->LoadTileMap(szMapPath))
	{
		m_bCriticalError = 1;
		return 0;
	}

	m_pGround = ground.get();

	for (int nY = 0; nY < 128; ++nY)
		memcpy(m_HeightMapData[nY], m_pGround->m_pMaskData[nY], 128);

	g_HeightPosX = static_cast<int>(m_pGround->m_vecOffset.x);
	g_HeightPosY = static_cast<int>(m_pGround->m_vecOffset.y);

	auto objects = std::make_unique<TMObjectContainer>(m_pGround);

	if (objects->Load(szDataPath))
	{
		m_pGroundObjectContainer->AddChild(objects.get());
		m_pGroundObjectContainer->AddChild(ground.get());
		m_pObjectContainerList[0] = objects.release();
		m_pGroundList[0] = ground.release();

		if (!m_pDemoScene || m_pDemoScene->attachRight)
			GroundNewAttach(EDirection::EDIR_RIGHT);

		m_pSun = new TMSun();
		m_pSun->InitObject();

		m_pEffectContainer->AddChild(m_pSun);

		m_pSky = new TMSky();
		AddChild(m_pSky);

		SYSTEMTIME weatherDate{};
		GetLocalTime(&weatherDate);

		g_nSelServerWeather = weatherDate.wDay % 4;
		m_pSky->SetWeatherState(g_nSelServerWeather);

		++g_nSelServerWeather;
		g_nSelServerWeather %= 4;

		m_pSnow = new TMSnow(1.0f);

		if (m_pEffectContainer)
			m_pEffectContainer->AddChild(m_pSnow);

		m_pSnow->SetActive(g_nSelServerWeather == 2);

		g_pObjectManager->m_pCamera->m_vecCamPos = TMVector2(2112.55f, 2088.0f);
		g_pObjectManager->m_pCamera->m_fHorizonAngle = 4.71f;
		g_pObjectManager->m_pCamera->m_fVerticalAngle = 0.26f;


		if (m_pDemoScene)
		{
			CreateDemoActors();
			if (!g_nPlayDemo)
			{
				const auto& still = m_pDemoScene->still;
				m_nCameraLoop = 1;
				m_stCameraTick[0] = {};
				m_stCameraTick[0].fX = still.x;
				m_stCameraTick[0].fY = still.y;
				m_stCameraTick[0].fZ = still.z;
				m_stCameraTick[0].fHorizonAngle = still.horizon;
				m_stCameraTick[0].fVerticalAngle = still.vertical;
			}
			g_pObjectManager->m_pCamera->m_bStandAlone = 1;
			m_sPlayDemo = 1;
		}
		m_dwStartCamTime = g_pTimerManager->GetServerTime();

		return 1;
	}
	else
	{
		m_pGround = nullptr;
		LOG_WRITELOG("DataFile Not Found");
		MessageBoxA(g_pApp->m_hWnd,
			ui_text::RowOr(g_UIString, ui_text::kDataFileNotFound, "Data file not found."),
			ui_text::RowOr(g_UIString, ui_text::kFileLostTitle, "Missing file"), 0);
		PostMessageA(g_pApp->m_hWnd, 0x10u, 0, 0);
	}

	return 0;
}


int TMSelectServerScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)
{
	const int nMaxGroupN = m_nVisibleGroupCount;

	switch (idwControlID)
	{
	case L_SELECT_SERVERG:
	{
		int extractedResult{};
		if (m_pMessagePanel && !m_loginAttempt.Pending())
			m_pMessagePanel->SetVisible(0, 1);
		const ExtractedFlow extractedFlow = OnServerGroupList(idwEvent, nMaxGroupN, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}

	break;
	case B_SERVER_SEL_OK:
	{
		return OnServerSelectOk(nMaxGroupN);
	}
	break;
	case TMM_MESSAGE_BOX:
		if (idwEvent)
			m_pMessageBox->SetVisible(0);
		else if (m_pMessageBox->m_dwMessage == B_QUIT)
		{
			if (m_cLogin == 1)
			{
				m_loginAttempt.Resolve();
				g_pSocketManager->CloseSocket();
				m_pNServerSelect->SetVisible(1);
				for (int i = 0; i < 3; ++i)
					m_pLoginBtns[i]->SetVisible(0);

				m_pLoginPanel->SetVisible(0);
				m_pControlContainer->SetFocusedControl(nullptr);
				m_cLogin = 2;
				m_dwLoginTime = g_pTimerManager->GetServerTime();
			}
			else
				PostMessage(g_pApp->m_hWnd, 0x10u, 0, 0);
		}
		else if (m_pMessageBox->m_dwMessage == B_CREATE_ID)
			ShellExecuteA(g_pApp->m_hWnd, "open", AccountRegistration_Url, nullptr, nullptr, SW_SHOWMAXIMIZED);
		break;
	}

	switch (idwControlID)
	{
	case B_LOGIN_OK:
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = OnLoginOk(extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}
	break;
	case B_CREATE_ID:
		m_pMessageBox->SetMessage(g_pMessageStringTable[9], B_CREATE_ID, g_pMessageStringTable[10]);
		m_pMessageBox->SetVisible(1);
		break;
	case B_QUIT:
		m_pMessageBox->SetMessage(g_pMessageStringTable[11], B_QUIT, nullptr);
		m_pMessageBox->SetVisible(1);
		break;
	}

	if (idwControlID == B_SERVER_SEL_EXIT)
	{
		m_pMessageBox->SetMessage(g_pMessageStringTable[22], B_QUIT, nullptr);
		m_pMessageBox->SetVisible(1);
	}
	return 1;
}

ExtractedFlow TMSelectServerScene::OnServerGroupList(unsigned int idwEvent, int nMaxGroupN, int& extractedResult)
{
	if (m_loginAttempt.Pending() || !m_pNServerList ||
		idwEvent >= static_cast<unsigned int>(nMaxGroupN))
		{ extractedResult = 1; return ExtractedFlow::Return; }
	const int selectedGroup = g_nServerCountList[m_nVisibleGroupSlots[idwEvent]] - 1;
	if (selectedGroup < 0 || selectedGroup >= MAX_SERVERGROUP)
		{ extractedResult = 1; return ExtractedFlow::Return; }

	const bool featured = selectedGroup == m_nAdmitGroup;
	_SYSTEMTIME time{};
	GetLocalTime(&time);
	m_pNServerList->Empty();
	m_pNServerList->SetSelectedIndex(-1);

	const bool portuguese = client_language::Session() == client_language::Language::Portuguese;
	const auto statusFor = [](int group)
	{
		char endpoint[64]{};
		char body[1024]{};
		if (CopyServerEndpoint(endpoint, g_pServerList[group][0]))
			BASE_GetHttpRequest(endpoint, body, sizeof body, RequiredServerStatusValues(g_pServerList[group]));
		return ServerStatus(body);
	};
	const auto groupStatus = featured ? ServerStatus(nullptr) : statusFor(selectedGroup);
	const int groupDailyChannel = featured ? 0 : DailyServerChannel(g_pServerList[selectedGroup], time.wDay);

	for (int slot = 1; slot < MAX_SERVERNUMBER; ++slot)
	{
		const int group = featured ? selectedGroup - slot : selectedGroup;
		if (group < 0)
			break;
		if (featured && std::find(g_nServerCountList, g_nServerCountList + m_nAdmitGroup, group + 1)
			== g_nServerCountList + m_nAdmitGroup)
			continue;

		const int dailyChannel = featured ? DailyServerChannel(g_pServerList[group], time.wDay) : groupDailyChannel;
		const int channel = featured ? dailyChannel : slot;
		char endpoint[64]{};
		char label[128]{};
		if (!CopyServerEndpointAt(endpoint, g_pServerList, group, channel))
		{
			if (slot < m_nMaxGroup)
			{
				sprintf_s(label, "%s", g_pMessageStringTable[70]);
				m_pNServerList->AddItem(new SListBoxServerItem(6, label, 0xFFFFFFFF, 0.0f, 0.0f,
					static_cast<float>(g_nChannelWidth), 16.0f, {}, 0, 0, {}));
			}
			continue;
		}

		// Each featured row uses its source group's status. The endpoint table stays read-only.
		const auto status = featured ? statusFor(group) : groupStatus;
		const auto capacity = status.Capacity(channel);
		if (g_szServerNameList[group][0])
		{
			if (const char* name = ServerChannelNameAt(g_szServerName, group, channel))
				sprintf_s(label, "%s-%s", g_szServerNameList[group], name);
			else
				sprintf_s(label, "%s-%d", g_szServerNameList[group], channel);
		}
		else
			sprintf_s(label, g_pMessageStringTable[68], group + 1, channel);
		MarkChannel(label, sizeof(label), capacity.Availability(), portuguese);

		const int day = status.Day() >= 1 && status.Day() <= 31 ? status.Day() : time.wDay;
		const int castle = !featured && status.Week() == 1
			? channel % 2 == ((day - 1) / 7 + 1) % 2
			: IsCastle(channel - 1);
		const int texture = (featured || dailyChannel == channel) ? -2 : -1;
		m_pNServerList->AddItem(new SListBoxServerItem(texture, label, 0xFFFFFFFF, 0.0f, 0.0f,
			static_cast<float>(g_nChannelWidth), 16.0f, capacity, castle, 0, {group, channel}));
	}
	m_pNServerList->SetVisible(1);
	return ExtractedFlow::Next;
}

int TMSelectServerScene::OnServerSelectOk(const int& nMaxGroupN)
{
	if (m_loginAttempt.Pending() || !m_pNServerGroupList || !m_pNServerList)
		return 1;

	const int selectedGroup = m_pNServerGroupList->GetSelectedIndex();
	const auto row = m_pNServerList->GetServerItem(m_pNServerList->GetSelectedIndex());
	// Population is advisory at login. Resolve the endpoint that the row presents.
	if (!row || selectedGroup < 0 || selectedGroup >= nMaxGroupN ||
		!CopyServerEndpointAt(g_pApp->m_szServerIP, g_pServerList,
			row->m_destination.group, row->m_destination.channel))
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[24], 4000);
		m_pMessagePanel->SetVisible(1, 1);
		return 1;
	}

	const auto [nServerGroupIndex, nServerIndex] = row->m_destination;
	g_pObjectManager->m_nServerGroupIndex = nServerGroupIndex;
	g_pObjectManager->m_nServerIndex = nServerIndex;

	m_pNServerSelect->SetVisible(0);
	for (int i = 0; i < 3; ++i)
		m_pLoginBtns[i]->SetVisible(1);

	m_pLoginPanel->SetVisible(1);
	m_pControlContainer->SetFocusedControl(m_pEditID);
	m_cLogin = 1;
	m_dwLoginTime = g_pTimerManager->GetServerTime();

	return 1;

}

// Extracted from TMSelectServerScene::OnControlEvent; behavior is unchanged.
ExtractedFlow TMSelectServerScene::OnLoginOk(int& extractedResult)
{
	unsigned int LiveTime = g_pTimerManager->GetServerTime();
	if (m_cLogin != 1 || m_loginAttempt.Pending() ||
		scene_countdown::IsGateClosed(LiveTime, LastSendMsgTime, 1500))
		{ extractedResult = 1; return ExtractedFlow::Return; }

	auto pLoginOK = m_pLoginBtns[0];
	auto pEditID = m_pEditID;
	auto pEditPassword = m_pEditPW;

	if (strlen(pEditID->GetText()) < 4)
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[3], 4000);
		m_pMessagePanel->SetVisible(1, 1);

		{ extractedResult = 1; return ExtractedFlow::Return; }
	}


	if (strlen(pEditID->GetText()) > 12)
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[4], 4000);
		m_pMessagePanel->SetVisible(1, 1);

		{ extractedResult = 1; return ExtractedFlow::Return; }
	}

	if (strlen(pEditPassword->GetText()) < 4)
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[5], 4000);
		m_pMessagePanel->SetVisible(1, 1);

		{ extractedResult = 1; return ExtractedFlow::Return; }
	}

	if (strlen(pEditPassword->GetText()) > 10)
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[6], 4000);
		m_pMessagePanel->SetVisible(1, 1);

		{ extractedResult = 1; return ExtractedFlow::Return; }
	}

	if (!m_loginAttempt.Begin(GetTickCount64()))
		{ extractedResult = 1; return ExtractedFlow::Return; }
	pLoginOK->SetEnable(0);
	pEditPassword->SetEnable(0);
	m_dwLastClickLoginBtnTime = g_pTimerManager->GetServerTime();

	m_pMessagePanel->SetMessage(g_pMessageStringTable[7],
		static_cast<int>(AccountLoginAttempt::ResponseTimeoutMs));
	m_pMessagePanel->SetVisible(1, 1);


	char gameHost[128]{};
	int gamePort = TM_CONNECTION_PORT;
	if (!ResolveGameEndpoint(g_pApp->m_szServerIP, gameHost, gamePort) ||
		!g_pSocketManager->ConnectServer(gameHost, gamePort, 0, 1124))
	{
		m_loginAttempt.Resolve();
		pLoginOK->SetEnable(1);
		pEditPassword->SetEnable(1);
		m_pMessagePanel->SetMessage(g_pMessageStringTable[8], 4000);
		m_pMessagePanel->SetVisible(1, 1);
		{ extractedResult = 1; return ExtractedFlow::Return; }
	}

	g_bMoveServer = 0;

	MSG_AccountLogin stAccountLogin{};
	stAccountLogin.Header.ID = 0;
	stAccountLogin.Header.Type = MSG_AccountLogin_Opcode;
	// Protocol and compiled build identity are checked before authentication.
	client_build::IdentifyLogin(stAccountLogin);


	// The 7.48 login envelope has fixed 16/12-byte credential fields. Bounded
	// copies preserve protocol/build identity at bytes 40/44 and prevent a long
	// edit value from silently changing either field before encryption.
	strncpy_s(stAccountLogin.AccountName, pEditID->GetText(), _TRUNCATE);
	strncpy_s(stAccountLogin.AccountPassword, pEditPassword->GetText(), _TRUNCATE);
	strncpy_s(g_pObjectManager->m_szAccountDisplay, stAccountLogin.AccountName, _TRUNCATE);
	strncpy_s(g_pObjectManager->m_szAccountName, stAccountLogin.AccountName, _TRUNCATE);
	_strupr_s(g_pObjectManager->m_szAccountName);

	int nLen1 = strlen(g_pObjectManager->m_szAccountName);

	for (int i = 0; i < nLen1; ++i)
		g_pObjectManager->m_szAccountName[i] += i;

	const bool sent = g_pSocketManager->SendPacket({MSG_AccountLogin_Opcode,
		reinterpret_cast<char*>(&stAccountLogin), sizeof MSG_AccountLogin});
	SecureZeroMemory(&stAccountLogin, sizeof(stAccountLogin));
	if (!sent)
	{
		m_loginAttempt.Resolve();
		g_pSocketManager->CloseSocket();
		pLoginOK->SetEnable(1);
		pEditPassword->SetEnable(1);
		m_pMessagePanel->SetMessage(g_pMessageStringTable[8], 4000);
		m_pMessagePanel->SetVisible(1, 1);
		{ extractedResult = 1; return ExtractedFlow::Return; }
	}
	char empty[] = "";
	SecureZeroMemory(pEditPassword->m_strText, sizeof(pEditPassword->m_strText));
	pEditPassword->SetText(empty);
	LastSendMsgTime = g_pTimerManager->GetServerTime();
	return ExtractedFlow::Next;
}


int TMSelectServerScene::OnCharEvent(char iCharCode, int lParam)
{
	if (m_pControlContainer->OnModalCharEvent(iCharCode, lParam))
		return 1;

	auto pEditID = m_pEditID;
	auto pEditPassword = m_pEditPW;
	const auto* focus = m_pControlContainer->InputFocusControl();

	switch (iCharCode)
	{
	case VK_TAB:

		//// Debug test for centering.
		//m_pMessagePanel->SetMessage("0.0.0.0.0.0.0.0.0.0", 200000);
		//m_pMessagePanel->SetVisible(1, 0);


		if (focus == pEditID)
			m_pControlContainer->SetFocusedControl(pEditPassword);
		else if (focus == pEditPassword)
			m_pControlContainer->SetFocusedControl(pEditID);

		break;
	case VK_RETURN:
		if (focus == pEditPassword && m_pLoginBtns[0]->m_bEnable == 1)
			OnControlEvent(65873u, 0);
		break;
	case VK_ESCAPE:
		if (m_cLogin && m_cLogin != 2)
			m_pMessageBox->SetMessage(g_pMessageStringTable[2], 65874u, nullptr);
		else
			m_pMessageBox->SetMessage(g_pMessageStringTable[22], 65874u, nullptr);

		m_pMessageBox->SetVisible(1);
		break;
	}

	return TMScene::OnCharEvent(iCharCode, lParam);
}

bool TMSelectServerScene::ExpireLoginAttempt()
{
	if (!m_loginAttempt.Expire(GetTickCount64()))
		return false;

	g_pSocketManager->CloseSocket();
	m_pLoginBtns[0]->SetEnable(1);
	m_pEditPW->SetEnable(1);
	m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kLoginTimedOut,
		"The login request timed out. Try again."), 4000);
	m_pMessagePanel->SetVisible(1, 1);
	return true;
}

int TMSelectServerScene::OnPacketEvent(unsigned int dwCode, char* buf)
{
	if (ExpireLoginAttempt())
		return 1;
	const int sceneResult = TMScene::OnPacketEvent(dwCode, buf);
	if (!buf)
	{
		if (sceneResult == 1 && m_loginAttempt.Resolve())
		{
			m_pLoginBtns[0]->SetEnable(1);
			m_pEditPW->SetEnable(1);
			m_pMessagePanel->SetMessage(g_pMessageStringTable[8], 4000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return sceneResult;
	}

	auto packet = reinterpret_cast<MSG_STANDARD*>(buf);
	if (sceneResult == 1)
	{
		if (!m_loginAttempt.Pending() || packet->Type != 0x101)
			return 1;
		m_loginAttempt.Resolve();
		m_pLoginPanel->SetVisible(1);

		if (!m_pLoginBtns[0]->m_bEnable)
			m_pLoginBtns[0]->SetEnable(1);

		if (!m_pEditPW->m_bEnable)
			m_pEditPW->SetEnable(1);

		return 1;
	}
	if (packet->Type == MSG_CNFAccountLogin_Opcode)
	{
		if (packet->ID != kAccountLoginSceneId)
			return 1;
		if (!m_loginAttempt.Resolve())
			return 1;
		m_pMessagePanel->SetVisible(0, 1);
		g_pTimerManager->SetServerTime(packet->Tick);

		auto selChar = reinterpret_cast<MSG_CNFAccountLogin*>(buf);
		memcpy(&g_pObjectManager->m_stSelCharData, &selChar->SelChar, sizeof STRUCT_SELCHAR);


		memcpy(g_pObjectManager->m_stItemCargo, selChar->Cargo, sizeof(STRUCT_ITEM) * MAX_CARGO);

		//memcpy(g_pObjectManager->m_stItemSkinMont, selChar->SkinMont, sizeof(STRUCT_ITEM) * 168);

		g_pObjectManager->m_nCargoCoin = selChar->Coin;
		memset(g_pObjectManager->m_stMemo, 0, sizeof g_pObjectManager->m_stMemo);

		for (int i = 0; i < 16; ++i)
			g_pSocketManager->SendQueue[i] = selChar->SecretCode[i];

		g_pSocketManager->SendCount = 0;
		g_pSocketManager->RecvCount = 0;

		g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTCHAR_STATE);
		return 1;
	}
	if (packet->Type == 0x11D || packet->Type == MSG_AlreadyPlaying_Opcode)
	{
		if (!m_loginAttempt.Resolve())
			return 1;

		m_pMessagePanel->SetMessage(g_pMessageStringTable[12], 4000);
		m_pMessagePanel->SetVisible(1, 1);
		m_pLoginBtns[0]->SetEnable(1);
		m_pEditPW->SetEnable(1);
		m_pLoginPanel->SetVisible(1);
		return 1;
	}

	return 0;
}

int TMSelectServerScene::FrameMove(unsigned int dwServerTime)
{
	ExpireLoginAttempt();
	TMScene::FrameMove(dwServerTime);
	const auto statusRevision = BASE_PollHttpRequests();
	if (statusRevision != m_channelStatusRevision && !m_loginAttempt.Pending())
	{
		m_channelStatusRevision = statusRevision;
		if (m_pNServerGroupList && m_pNServerList && m_pNServerSelect && m_pNServerSelect->IsVisible())
		{
			const int group = m_pNServerGroupList->GetSelectedIndex();
			const auto row = m_pNServerList->GetServerItem(m_pNServerList->GetSelectedIndex());
			const auto destination = row ? row->m_destination : ServerChannelDestination{};
			if (group >= 0 && group < m_nVisibleGroupCount)
			{
				unsigned int event = static_cast<unsigned int>(group);
				int result = 0;
				OnServerGroupList(event, m_nVisibleGroupCount, result);
				m_pNServerList->SelectServerChannel(destination);
			}
		}
	}

	dwServerTime = g_pTimerManager->GetServerTime();

	AdvanceDemoScene(dwServerTime);

	if (g_pDevice->m_bLoadMeshManager == 1)
		g_pCursor->SetVisible(1);

	if (m_cLogin == 0)
	{
		SetAlphaServer(m_dwStartCamTime, dwServerTime, 12000, 0);
	}
	else if (m_cLogin == 1)
	{
		SetAlphaLogin(m_dwLoginTime, dwServerTime, 1000, 0);
	}
	else if (m_cLogin == 2)
	{
		SetAlphaServer(m_dwLoginTime, dwServerTime, 1000, 0);
	}

	if (!m_loginAttempt.Pending() && scene_countdown::IsPast(dwServerTime, m_dwStartCamTime, 6000))
	{
		auto pEditPassword = m_pEditPW;
		m_pLoginBtns[0]->SetEnable(1);
		pEditPassword->SetEnable(1);
	}

	return 1;
}

void TMSelectServerScene::CreateDemoActors()
{
	FILE* source = nullptr;
	if (fopen_s(&source, m_pDemoScene->actors, "rb") != 0 || !source)
		return;
	login_scene::Actor records[login_scene::kMaximumActors]{};
	const size_t count = fread(records, sizeof(records[0]), std::size(records), source);
	fclose(source);

	for (size_t i = 0; i < count; ++i)
	{
		const auto& record = records[i];
		if (!login_scene::IsValid(record, MAX_ITEMLIST))
		{
			LOG_WRITELOG("Login actor %d rejected [%s]\r\n", static_cast<int>(i), m_pDemoScene->actors);
			continue;
		}

		auto* actor = new TMHuman(this);
		m_pDemoActors[i] = actor;
		actor->m_dwID = 10000;
		actor->m_stScore.CurHP = 1;
		sprintf_s(actor->m_szName, "person%d", static_cast<int>(i));

		const auto& helm = g_pItemList[record.helm];
		const auto& body = g_pItemList[record.body];
		auto& look = actor->m_stLookInfo;
		look.FaceMesh = g_pItemList[record.face].nIndexMesh;
		look.FaceSkin = g_pItemList[record.face].nIndexTexture;
		look.HelmMesh = helm.nIndexMesh;
		look.HelmSkin = helm.nIndexTexture;
		look.CoatMesh = look.PantsMesh = look.GlovesMesh = look.BootsMesh = body.nIndexMesh;
		look.CoatSkin = look.PantsSkin = look.GlovesSkin = look.BootsSkin = body.nIndexTexture;
		look.LeftMesh = g_pItemList[record.left].nIndexMesh;
		look.LeftSkin = g_pItemList[record.left].nIndexTexture;
		look.RightMesh = g_pItemList[record.right].nIndexMesh;
		look.RightSkin = g_pItemList[record.right].nIndexTexture;

		const auto refinement = static_cast<unsigned char>(record.refinement);
		const auto legend = static_cast<unsigned char>(body.nGrade);
		auto& sanc = actor->m_stSancInfo;
		sanc.Sanc2 = sanc.Sanc3 = sanc.Sanc4 = sanc.Sanc5 = sanc.Sanc6 = sanc.Sanc7 = refinement;
		sanc.Legend2 = sanc.Legend3 = sanc.Legend4 = sanc.Legend5 = sanc.Legend6 = sanc.Legend7 = legend;
		if (record.body == record.helm)
		{
			sanc.Sanc1 = refinement;
			sanc.Legend1 = legend;
		}

		if (login_scene::IsMount(record.mount))
		{
			// Items 2360..2389 and 2960..2999 use the appearance of item - 2045.
			STRUCT_ITEM mount{};
			mount.sIndex = static_cast<short>(record.mount - 2045);
			const auto& mountItem = g_pItemList[mount.sIndex];
			actor->m_cMount = 1;
			actor->m_sMountIndex = static_cast<short>(mount.sIndex - 315);
			actor->m_nMountSkinMeshType = BASE_DefineSkinMeshType(BASE_GetItemAbility(&mount, 18));
			actor->m_stMountLook.Mesh0 = actor->m_stMountLook.Mesh1 = mountItem.nIndexMesh;
			actor->m_stMountLook.Skin0 = actor->m_stMountLook.Skin1 = mountItem.nIndexTexture;
			if (mount.sIndex >= 321 && mount.sIndex <= 330)
				actor->m_stMountLook.Mesh2 = (mount.sIndex - 321) % 5 + 1;
			actor->m_fMountScale = mount.sIndex == 333 ? 1.1f :
				BASE_GetMountScale(actor->m_nMountSkinMeshType, actor->m_stMountLook.Mesh0);
		}

		if (record.mantle > 0)
		{
			actor->m_cMantua = 1;
			actor->m_wMantuaSkin = g_pItemList[record.mantle].nIndexTexture;
			actor->m_ucMantuaSanc = static_cast<char>(record.refinement);
			actor->m_ucMantuaLegend = static_cast<char>(g_pItemList[record.mantle].nGrade);
		}

		m_vecDemoTargets[i] = IVector2(static_cast<int>(record.targetX), static_cast<int>(record.targetY));
		actor->m_cClone = 1;
		actor->SetRace(static_cast<short>(record.face));
		actor->InitObject();
		actor->CheckWeapon(static_cast<short>(record.left), static_cast<short>(record.right));
		actor->InitAngle(0.0f, WydToRadian(static_cast<float>(record.angleDegrees)), 0.0f);
		actor->InitPosition(record.x, 0.0f, record.y);
		actor->m_fMaxSpeed = static_cast<float>(record.speed);
		actor->m_bParty = 1;
		m_pHumanContainer->AddChild(actor);
	}
}

void TMSelectServerScene::AdvanceDemoScene(unsigned int dwServerTime)
{
	if (!m_pDemoScene)
		return;
	for (auto* actor : m_pDemoActors)
	{
		if (actor)
			actor->m_fWantHeight = -4.0f;
	}
	if (!g_nPlayDemo)
		return;

	switch (login_scene::NextStep(m_pDemoScene->kind, m_nDemoStep, dwServerTime - m_dwStartCamTime))
	{
	case login_scene::Step::None:
		return;
	case login_scene::Step::Charge:
		for (size_t i = 0; i < std::size(m_pDemoActors); ++i)
		{
			if (m_pDemoActors[i])
				m_pDemoActors[i]->GetRoute(m_vecDemoTargets[i], 32, 0);
		}
		GetSoundAndPlayIfNot(15, 0, 0);
		break;
	case login_scene::Step::Clash:
		GetSoundAndPlayIfNot(16, 0, 0);
		break;
	case login_scene::Step::RemoveSoldiers:
		for (size_t i = 0; i < std::size(m_pDemoActors); ++i)
		{
			if (!m_pDemoActors[i] || !login_scene::LeavesBattle(static_cast<int>(i)))
				continue;
			m_pDemoActors[i]->DelayDelete();
			g_pObjectManager->DeleteObject(m_pDemoActors[i]);
			m_pDemoActors[i] = nullptr;
		}
		break;
	case login_scene::Step::LevelUp:
		if (m_pDemoActors[0])
			m_pDemoActors[0]->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP, 0);
		break;
	}
	++m_nDemoStep;
}

void TMSelectServerScene::SetAlphaServer(unsigned int dwStartTime, unsigned int dwServerTime, unsigned int dwTerm, int bFade)
{
	int dwOff = 0;
	int dwOn = -1;

	if (bFade == 1)
	{
		dwOff = -1;
		dwOn = 0;
	}

	if (!dwStartTime)
	{
		for (int i = 0; i < 2; ++i)
			if (m_pLogoPanels[i])
				m_pLogoPanels[i]->m_GCPanel.dwColor = dwOff;
	}
	else if (dwServerTime - dwStartTime >= dwTerm)
	{
		m_pNServerSelect->m_GCPanel.dwColor = dwOn;
		for (SPanel* panel : m_pGroupPanel)
		{
			if (panel)
				panel->m_GCPanel.dwColor = dwOn;
		}

		if (m_pLogoPanels[0])
			m_pLogoPanels[0]->m_GCPanel.dwColor = dwOn;
		if (m_pLogoPanels[1])
			m_pLogoPanels[1]->m_GCPanel.dwColor = dwOn;
	}
	else
	{
		float fAlpha = (float)(dwServerTime - dwStartTime) / static_cast<float>(dwTerm);

		if (bFade == 1)
			fAlpha = 1.0f - fAlpha;

		unsigned int dwAlpha = static_cast<unsigned int>(fAlpha * 255.0f);
		if (!g_nPlayDemo)
			dwAlpha = 255;

		unsigned int dwAlphaa = 2 * dwAlpha;
		if (dwAlphaa > 255)
			dwAlphaa = 255;

		for (int l = 0; l < 10; ++l)
		{
			if (m_pGroupPanel[l])
				m_pGroupPanel[l]->m_GCPanel.dwColor = (dwAlphaa << 24) | 0x0FFFFFF;
		}

		m_pNServerSelect->m_GCPanel.dwColor = (dwAlphaa << 24) | 0x0FFFFFF;
		m_pLogoPanels[0]->m_GCPanel.dwColor = (dwAlphaa << 24) | 0x0FFFFFF;
		m_pLogoPanels[1]->m_GCPanel.dwColor = (dwAlphaa << 24) | 0x0FFFFFF;
	}
}

void TMSelectServerScene::SetAlphaLogin(unsigned int dwStartTime, unsigned int dwServerTime, unsigned int dwTerm, int bFade)
{
	const unsigned int elapsed = dwServerTime - dwStartTime;
	constexpr unsigned int captionBackground = 0x01010101u;
	unsigned int panelColor = bFade == 1 ? 0xFFFFFFFFu : 0u;
	unsigned int buttonColor = panelColor;

	if (dwStartTime && elapsed >= dwTerm)
	{
		panelColor = bFade == 1 ? 0u : 0xFFFFFFFFu;
		// The login artwork supplies the button frames behind these captions.
		buttonColor = bFade == 1 ? 0u : captionBackground;
	}
	else if (dwStartTime)
	{
		float fAlpha = elapsed / static_cast<float>(dwTerm);

		if (bFade == 1)
			fAlpha = 1.0f - fAlpha;

		panelColor = (static_cast<unsigned int>(fAlpha * 255.0f) << 24) | 0x00FFFFFFu;
		buttonColor = captionBackground;
	}

	for (int i = 0; i < 2; ++i)
		if (m_pLoginBtns[i])
			m_pLoginBtns[i]->m_GCPanel.dwColor = buttonColor;
	m_pLoginPanel->m_GCPanel.dwColor = panelColor;
}

void TMSelectServerScene::InitializeUI()
{
	SListBoxItem* pGroupItem[11];
	m_pNServerSelect = (SPanel*)m_pControlContainer->FindControl(P_SERVER_SEL);
	m_pNServerSelect->SetVisible(1);

	m_pNServerGroupList = (SListBox*)m_pControlContainer->FindControl(L_SELECT_SERVERG);
	m_pNServerList = (SListBox*)m_pControlContainer->FindControl(L_SELECT_SERVER);

	if (m_pNServerList)
		m_pNServerList->SetVisible(0);

	// SelServerScene2.bin intentionally omits the stretchable header pieces.
	// Recreate the exact 7.48 composition instead of falling back to the wooden
	// pre-7.48 resource: left cap, variable middle and right cap.
	m_pSelectSvPanel[0] = new SPanel(-392, 143.0f, 0.0f, 40.0f, 45.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pSelectSvPanel[1] = new SPanel(-393, 183.0f, 0.0f,
		static_cast<float>(g_nChannelWidth - 65), 45.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pSelectSvPanel[2] = new SPanel(-394,
		static_cast<float>(g_nChannelWidth + 118), 0.0f, 40.0f, 45.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);

	for (SPanel* panel : m_pSelectSvPanel)
		m_pNServerSelect->AddChild(static_cast<TreeNode*>(panel));

	// WYD 7.48 centers the root in both axes. Its child panels and list hitboxes
	// inherit this position, so no additional vertical offset belongs here.
	m_pNServerSelect->SetPos(((float)g_pDevice->m_dwScreenWidth - m_pNServerSelect->m_nWidth) * 0.5f,
		((float)g_pDevice->m_dwScreenHeight - m_pNServerSelect->m_nHeight) * 0.5f);

	if (m_pNServerGroupList)
	{
		m_nMaxGroup = LastConfiguredServerGroup(g_pServerList);

		// Update the shared clock before building the group list.
		g_pTimerManager->GetServerTime();

		// The helper already returns the zero-based physical group.
		m_nAdmitGroup = AggregateServerGroupFromOrder(g_nServerCountList, MAX_SERVERGROUP);

		for (int nCount = 0; nCount < 11; ++nCount)
		{
			if (g_nServerCountList[nCount] > m_nMaxGroup)
				m_nMaxGroup = g_nServerCountList[nCount];
		}

		if (m_nMaxGroup >= MAX_SERVERGROUP)
			m_nMaxGroup = MAX_SERVERGROUP - 1;

		if (g_pServerList[9][0][0])
			m_nMaxGroup = 9;

		const auto visibleGroups = VisibleServerGroupSlots(g_nServerCountList, g_pServerList, m_nMaxGroup);
		m_nVisibleGroupCount = visibleGroups.count;
		for (int row = 0; row < m_nVisibleGroupCount; ++row)
		{
			const int i = visibleGroups.slots[row];
			m_nVisibleGroupSlots[row] = i;
			int count = g_nServerCountList[i] - 1;

			if (count > -1 && g_pServerList[count][0][0])
			{
				char szStr[128]{ 0 };
				if (g_szServerNameList[count][0])
				{
					// The original 7.48 client resolves a display name through the
					// ordered group value from sn.bin. Using the loop index instead
					// mixes names whenever the table order is sparse or rearranged.
					sprintf_s(szStr, "%s", g_szServerNameList[count]);
				}
				else
					sprintf_s(szStr, g_pMessageStringTable[66], count);

				pGroupItem[i] = new SListBoxItem(szStr, 0xD0FFFFFF, 0.0f, 0.0f, 63.0f, 16.0f, 0, 0x77777777u, 1u, SText::TEXT_ALIGN_CENTER);
				m_pNServerGroupList->AddItem(pGroupItem[i]);

				// The list compacts configured groups into visible rows. Anchor each
				// skin to that row too, including when sn.bin has a missing slot.
				m_pGroupPanel[i] = new SPanel(-395, 17.0f,
					52.0f + static_cast<float>(row * 26), 109.0f, 22.0f,
					0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
				m_pNServerSelect->AddChild(static_cast<TreeNode*>(m_pGroupPanel[i]));
			}
		}
	}

	// The channel body and server-column background are added last, matching
	// the reverse child-render order used by the 7.48 control tree.
	m_pGroupBlank = new SPanel(-396, 142.0f, 45.0f,
		static_cast<float>(g_nChannelWidth + 17), 211.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pNServerSelect->AddChild(static_cast<TreeNode*>(m_pGroupBlank));

	m_pGroupBtn = new SPanel(-391, 0.0f, 0.0f, 143.0f, 256.0f,
		0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pNServerSelect->AddChild(static_cast<TreeNode*>(m_pGroupBtn));

	// SelServerScene2 stores the generic list anchors in the RC. The original
	// 7.48 InitializeUI then applies these final offsets after composing the
	// NewUI frame; omitting them separates text/hit boxes from their row skins.
	if (m_pNServerGroupList)
		m_pNServerGroupList->m_nPosY += RenderDevice::UiPx(22.0f);
	if (m_pNServerList)
	{
		m_pNServerList->m_nPosX += RenderDevice::UiPx(11.0f);
		m_pNServerList->m_nPosY += RenderDevice::UiPx(27.0f);
	}
}
