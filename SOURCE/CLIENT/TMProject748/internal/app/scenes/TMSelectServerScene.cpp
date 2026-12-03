#include "pch.h"
#include "TMSelectServerScene.h"
#include "TMGlobal.h"
#include "DirShow.h"
#include "TMHuman.h"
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
#include "ServerChannelLabel.h"
#include "WYD748Assets.h"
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
	m_nTextIndex = -1;
	m_nMaxGroup = 0;
	m_dwStartCamTime = 0;
	m_dwLoginTime = 0;
	m_dwLastClickLoginBtnTime = 0;
	m_cStartRun = 0;
	m_nDemoType = 3;
	m_bAdmit = 0;
	m_bRemove = 0;
	Game_grade = 0;
	if (Game_grade)
		GameGradeScene();

	m_bAdmit = 1;
	memset(m_HeightMapData, 0, sizeof(m_HeightMapData));

	if (g_pApp->m_pBGMManager != nullptr)
		g_pApp->m_pBGMManager->PlayMusic(0);

	g_nBattleMaster = 0;
	LastSendMsgTime = 0;
}

TMSelectServerScene::~TMSelectServerScene()
{
	for (int nPerson = 0; nPerson < 50; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson] != nullptr)
		{
			m_pCheckHumanList[nPerson]->DelayDelete();
			g_pObjectManager->DeleteObject(m_pCheckHumanList[nPerson]);
			m_pCheckHumanList[nPerson] = nullptr;
		}
	}
	if (g_pSoundManager != nullptr)
	{
		if (g_pSoundManager->GetSoundData(102) != nullptr &&
			g_pSoundManager->GetSoundData(102)->IsSoundPlaying())
		{
			g_pSoundManager->GetSoundData(102)->Stop();
		}
	}
	Game_grade = 0;
}

int TMSelectServerScene::InitializeScene()
{
	// The live 7.48 client selects Scene2 and completes it with NewUI panels at
	// runtime. SelServerScene.bin is the older wooden skin, not a fallback.
	if (!LoadRC("UI\\SelServerScene2.txt"))
		return 0;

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

	_SYSTEMTIME time{};
	GetLocalTime(&time);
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

	m_pLogoPanels[0]->SetVisible(Game_grade == 0);
	m_pLogoPanels[1]->SetVisible(Game_grade == 0);

	m_pSelServerText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_SEL_SERVER_TEXT));
	m_pSelChannelText = static_cast<SText*>(m_pControlContainer->FindControl(TMT_SEL_CHANNEL_TEXT));

	if (m_pSelServerText)
		m_pSelServerText->m_nPosY += 5.0f;

	if (m_pSelChannelText)
	{
		// The 7.48 constructor moves the channel caption right by 8 and down by
		// 5; applying both offsets to X displaced its label from the panel.
		m_pSelChannelText->m_nPosX += 8.0f;
		m_pSelChannelText->m_nPosY += 5.0f;
	}

	m_pLoginPanelText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_BOX_TEXT));
	m_pLoginIDText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_ID_TEXT));
	m_pLoginPasswordText = static_cast<SText*>(m_pControlContainer->FindControl(T_LOGIN_PASSWORD_TEXT));

	// The 7.48 login artwork already contains its caption; hiding this separate
	// text avoids drawing the newer TMProject label over the legacy texture.
	if (m_pLoginPanelText)
		m_pLoginPanelText->SetVisible(0);


	float nHeight = static_cast<float>(g_pDevice->m_dwScreenHeight) * 0.5f - static_cast<float>(m_pLoginPanel->m_nHeight) * 0.5f;
	m_pLoginPanel->SetPos(static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.5f - m_pLoginPanel->m_nWidth * 0.5f, nHeight);

	if (g_pDevice->m_dwScreenWidth == 1600)
	{
		float fWidthRatio = RenderDevice::m_fWidthRatio;
		float fHeightRatio = RenderDevice::m_fHeightRatio;

		m_pLogoPanels[0]->SetRealPos(400 * fWidthRatio, 10.0f * fHeightRatio);
		m_pLogoPanels[1]->SetRealPos(400 * fWidthRatio, 10.0f * fHeightRatio);
		m_pLogoPanels[0]->SetRealSize(256 * fWidthRatio, 256.0f * fHeightRatio);
		m_pLogoPanels[1]->SetRealSize(256 * fWidthRatio, 256.0f * fHeightRatio);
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

	g_nServerGroupNum = m_nTextIndex + 1;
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

	char szMapPath[128]{ 0 };
	char szDataPath[128]{ 0 };
	memset(szMapPath, 0, sizeof szMapPath);
	memset(szDataPath, 0, sizeof szDataPath);

	 

	sprintf_s(szMapPath, "Env\\Character.trn");
	sprintf_s(szDataPath, "Env\\Character.dat");
	m_nDemoType = 2;//3 for the castle
	if (m_nDemoType)
	{ 
		switch (m_nDemoType)
		{
		case 1:
			sprintf_s(szMapPath, "Env\\Character.trn");
			sprintf_s(szDataPath, "Env\\Character.dat");

			g_HeightPosX = 2048;
			g_HeightPosY = 2048;
			break; 
		case 2:
			sprintf_s(szMapPath, "Env\\Field1616.trn");
			sprintf_s(szDataPath, "Env\\Field1616.dat");

			g_HeightPosX = 896;
			g_HeightPosY = 1536;
			break;
		case 3:
			sprintf_s(szMapPath, "Env\\Field2922.trn");
			sprintf_s(szDataPath, "Env\\Field2922.dat");

			g_HeightPosX = 3584;
			g_HeightPosY = 2684;
			break;
		}
	}
	else
	{
		sprintf_s(szMapPath, "Env\\Field1616.trn");
		sprintf_s(szDataPath, "Env\\Field1616.dat");

		g_HeightPosX = 896;
		g_HeightPosY = 1536;
		/*sprintf_s(szMapPath, "Env\\Field2723.trn");
		sprintf_s(szDataPath, "Env\\Field2723.dat");
		g_HeightPosX = 3328;
		g_HeightPosY = 2816;*/
	}

	auto ground = std::make_unique<TMGround>();

	if (!ground->LoadTileMap(szMapPath))
	{
		if (m_bCriticalError)
			LogMsgCriticalError(14, 0, 0, 0, 0);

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

		if (m_nDemoType == 2)
			GroundNewAttach(EDirection::EDIR_RIGHT);

		m_pSun = new TMSun();
		m_pSun->InitObject();

		m_pEffectContainer->AddChild(m_pSun);

		m_pSky = new TMSky();
		AddChild(m_pSky);

		memset(&time, 0, sizeof time);
		GetLocalTime(&time);

		g_nSelServerWeather = time.wDay % 4;
		//m_pSky->SetWeatherState(time.wDay % 4);
		m_pSky->SetWeatherState(1);


		++g_nSelServerWeather;
		g_nSelServerWeather %= 4;

		m_pSnow = new TMSnow(1.0f);

		if (m_pEffectContainer)
			m_pEffectContainer->AddChild(m_pSnow);

		//m_pSnow->m_bVisible = g_nSelServerWeather == 2;
		m_pSnow->m_bVisible = 0;
		memset(m_pCheckHumanList, 0, sizeof m_pCheckHumanList);

		g_pObjectManager->m_pCamera->m_vecCamPos = TMVector2(2112.55f, 2088.0f);
		g_pObjectManager->m_pCamera->m_fHorizonAngle = 4.71f;
		g_pObjectManager->m_pCamera->m_fVerticalAngle = 0.26f;



		if (!Game_grade)
		{
			ResetDemoPlayer();
			CamAction();
		}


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

	const bool featured = m_bAdmit == 1 && selectedGroup == m_nAdmitGroup;
	_SYSTEMTIME time{};
	GetLocalTime(&time);
	m_pMessagePanel->SetVisible(0, 1);
	m_pNServerList->Empty();
	m_pNServerList->SetSelectedIndex(-1);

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
			if (m_bAdmit == 1 && slot < m_nMaxGroup)
			{
				sprintf_s(label, "%s", g_pMessageStringTable[70]);
				m_pNServerList->AddItem(new SListBoxServerItem(6, label, 0xFFFFFFFF, 0.0f, 0.0f,
					static_cast<float>(g_nChannelWidth), 16.0f, -1, 0, 0, {}));
			}
			continue;
		}

		// Each featured row uses its source group's status. The endpoint table stays read-only.
		const auto status = featured ? statusFor(group) : groupStatus;
		const int count = status.Population(channel);
		if (g_szServerNameList[group][0])
		{
			if (const char* name = ServerChannelNameAt(g_szServerName, group, channel))
				sprintf_s(label, "%s-%s", g_szServerNameList[group], name);
			else
				sprintf_s(label, "%s-%d", g_szServerNameList[group], channel);
		}
		else
			sprintf_s(label, g_pMessageStringTable[68], group + 1, channel);
		if (count > 700)
			AppendFullChannelLabel(label, sizeof(label));

		const int day = status.Day() >= 1 && status.Day() <= 31 ? status.Day() : time.wDay;
		const int castle = !featured && status.Week() == 1
			? channel % 2 == ((day - 1) / 7 + 1) % 2
			: IsCastle(channel - 1);
		const int texture = m_bAdmit == 1 && (featured || dailyChannel == channel) ? -2 : -1;
		m_pNServerList->AddItem(new SListBoxServerItem(texture, label, 0xFFFFFFFF, 0.0f, 0.0f,
			static_cast<float>(g_nChannelWidth), 16.0f, count, castle, 0, {group, channel}));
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
	printf("Server endpoint: \"%s\"\n", g_pApp->m_szServerIP);

	m_pNServerSelect->SetVisible(0);
	for (int i = 0; i < 3; ++i)
		m_pLoginBtns[i]->SetVisible(1);

	m_pLoginPanel->SetVisible(1);
	m_pControlContainer->SetFocusedControl(m_pEditID);
	m_cLogin = 1;
	m_dwLoginTime = g_pTimerManager->GetServerTime();
	CheckPKNonePK(nServerIndex);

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
		if (packet->Type == 0x101)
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
	else
	{
		if (packet->Type == 0xADA)
			g_pObjectManager->m_bPlayTime = *(DWORD*)&buf[12];

		return 0;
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

	if (g_pDevice->m_bLoadMeshManager == 1)
		g_pCursor->SetVisible(1);

	if (Game_grade && !FrameMoveGameGrade(dwServerTime))
		return 0;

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

	for (int nPerson = 0; nPerson < 50; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson])
		{
			m_pCheckHumanList[nPerson]->m_fWantHeight = -4.0f;
		}
	}



	if ((int)(dwServerTime - m_dwStartCamTime) > 5000 && !m_cStartRun)
	{
		if (!m_nDemoType)
		{
			MoveHuman(0);

			m_cStartRun = 1;
		}
		else if (m_nDemoType == 1)
		{
			/*for (int i = 0; i < 50; ++i)
				MoveHuman(i);*/

				/*if (g_pSoundManager)
				{
					auto sound = g_pSoundManager->GetSoundData(2);
					if (sound && !sound->IsSoundPlaying())
						sound->Play();
				}*/

			m_cStartRun = 1;
		}
	}
	if ((int)(dwServerTime - m_dwStartCamTime) > 7000 && m_cStartRun == 1)
	{
		if (!m_nDemoType)
		{
			MoveHuman(1);
			m_cStartRun = 2;
		}
		else if (m_nDemoType == 1)
		{
			/*if (g_pSoundManager)
			{
				auto sound = g_pSoundManager->GetSoundData(1);
				if (sound && !sound->IsSoundPlaying())
					sound->Play();
			}*/

			m_cStartRun = 2;
		}
	}

	if (m_nDemoType == 1 && (int)(dwServerTime - m_dwStartCamTime) > 14000 && !m_bRemove)
	{
		RemoveHuman();
		m_bRemove = 1;
	}

	if (m_nDemoType == 3 && (int)(dwServerTime - m_dwStartCamTime) > 12000 && !m_cStartRun)
	{
		if (m_pCheckHumanList[0])
			m_pCheckHumanList[0]->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP, 0);

		m_cStartRun = 1;
	}
	if (m_nDemoType == 3 && (int)(dwServerTime - m_dwStartCamTime) > 20000 && m_cStartRun == 1)
	{
		if (m_pCheckHumanList[0])
			m_pCheckHumanList[0]->SetAnimation(ECHAR_MOTION::ECMOTION_LEVELUP, 0);

		m_cStartRun = 2;
	}

	if (!m_loginAttempt.Pending() && scene_countdown::IsPast(dwServerTime, m_dwStartCamTime, 6000))
	{
		auto pEditPassword = m_pEditPW;
		m_pLoginBtns[0]->SetEnable(1);
		pEditPassword->SetEnable(1);
	}

	return 1;
}

void TMSelectServerScene::ResetDemoPlayer()
{
	for (int nPerson = 0; nPerson < 50; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson])
		{
			m_pCheckHumanList[nPerson]->DelayDelete();
			g_pObjectManager->DeleteObject(m_pCheckHumanList[nPerson]);
			m_pCheckHumanList[nPerson] = nullptr;
		}
	}

	memset(&m_stDemoHuman, 0, sizeof(m_stDemoHuman));

	FILE* fp = nullptr;
	/*if (m_nDemoType)
	{
		switch (m_nDemoType)
		{
		case 1:
			fopen_s(&fp, "UI\\demo2.bin", "rb");
			break;
		case 2:
			fopen_s(&fp, "UI\\demo3.bin", "rb");
			break;
		case 3:
			fopen_s(&fp, "UI\\demo4.bin", "rb");
			break;
		}
	}
	else
	{
		fopen_s(&fp, "UI\\demo.bin", "rb");
	}*/

	if (fp != nullptr)
	{
		for (int i = 0; i < 50; ++i)
		{
			m_stDemoHuman[i].Mantua = 0;
			int ret = fread(&m_stDemoHuman[i], 1, sizeof(m_stDemoHuman[i]), fp);
			if (!ret)
				break;

			HUMAN_LOOKINFO stHumanLook{};
			SANC_INFO stSancInfo{};

			short sFace = m_stDemoHuman[i].nFace;
			stHumanLook.FaceMesh = g_pItemList[m_stDemoHuman[i].nFace].nIndexMesh;
			stHumanLook.FaceSkin = g_pItemList[m_stDemoHuman[i].nFace].nIndexTexture;
			stHumanLook.HelmMesh = g_pItemList[m_stDemoHuman[i].Helm].nIndexMesh;
			stHumanLook.HelmSkin = g_pItemList[m_stDemoHuman[i].Helm].nIndexTexture;
			stHumanLook.CoatMesh = g_pItemList[m_stDemoHuman[i].Body].nIndexMesh;
			stHumanLook.CoatSkin = g_pItemList[m_stDemoHuman[i].Body].nIndexTexture;
			stHumanLook.PantsMesh = g_pItemList[m_stDemoHuman[i].Body].nIndexMesh;
			stHumanLook.PantsSkin = g_pItemList[m_stDemoHuman[i].Body].nIndexTexture;
			stHumanLook.GlovesMesh = g_pItemList[m_stDemoHuman[i].Body].nIndexMesh;
			stHumanLook.GlovesSkin = g_pItemList[m_stDemoHuman[i].Body].nIndexTexture;
			stHumanLook.BootsMesh = g_pItemList[m_stDemoHuman[i].Body].nIndexMesh;
			stHumanLook.BootsSkin = g_pItemList[m_stDemoHuman[i].Body].nIndexTexture;
			stHumanLook.RightMesh = g_pItemList[m_stDemoHuman[i].Right].nIndexMesh;
			stHumanLook.RightSkin = g_pItemList[m_stDemoHuman[i].Right].nIndexTexture;
			stHumanLook.LeftMesh = g_pItemList[m_stDemoHuman[i].Left].nIndexMesh;
			stHumanLook.LeftSkin = g_pItemList[m_stDemoHuman[i].Left].nIndexTexture;
			stSancInfo.Sanc7 = m_stDemoHuman[i].nSanc;
			stSancInfo.Sanc6 = stSancInfo.Sanc7;
			stSancInfo.Sanc5 = stSancInfo.Sanc7;
			stSancInfo.Sanc4 = stSancInfo.Sanc7;
			stSancInfo.Sanc3 = stSancInfo.Sanc7;
			stSancInfo.Sanc2 = stSancInfo.Sanc7;
			stSancInfo.Legend7 = static_cast<char>(g_pItemList[m_stDemoHuman[i].Body].nGrade);
			stSancInfo.Legend6 = stSancInfo.Legend7;
			stSancInfo.Legend5 = stSancInfo.Legend7;
			stSancInfo.Legend4 = stSancInfo.Legend7;
			stSancInfo.Legend3 = stSancInfo.Legend7;
			stSancInfo.Legend2 = stSancInfo.Legend7;

			if (m_stDemoHuman[i].Body == m_stDemoHuman[i].Helm)
			{
				stSancInfo.Sanc1 = stSancInfo.Sanc2;
				stSancInfo.Legend1 = stSancInfo.Legend2;
			}

			if (ret == -1)
				break;

			m_pCheckHumanList[i] = new TMHuman(this);
			m_pCheckHumanList[i]->m_stScore.CurHP = 1;
			m_pCheckHumanList[i]->m_dwID = 10000;

			sprintf(m_pCheckHumanList[i]->m_szName, "person%d", i);

			if (m_stDemoHuman[i].nMount >= 2360 && m_stDemoHuman[i].nMount < 2390
				|| m_stDemoHuman[i].nMount >= 2960 && m_stDemoHuman[i].nMount < 3000)
			{
				m_pCheckHumanList[i]->m_cMount = 1;
				int sIndex = m_stDemoHuman[i].nMount - 2045;

				STRUCT_ITEM item{};
				item.sIndex = sIndex;
				m_pCheckHumanList[i]->m_sMountIndex = sIndex - 315;
				int nClass = BASE_GetItemAbility(&item, 18);
				m_pCheckHumanList[i]->m_nMountSkinMeshType = BASE_DefineSkinMeshType(nClass);
				m_pCheckHumanList[i]->m_stMountLook.Mesh0 = g_pItemList[sIndex].nIndexMesh;
				m_pCheckHumanList[i]->m_stMountLook.Mesh1 = m_pCheckHumanList[i]->m_stMountLook.Mesh0;
				m_pCheckHumanList[i]->m_stMountLook.Skin0 = g_pItemList[sIndex].nIndexTexture;
				m_pCheckHumanList[i]->m_stMountLook.Skin1 = m_pCheckHumanList[i]->m_stMountLook.Skin0;

				if (sIndex >= 321 && sIndex <= 325)
				{
					m_pCheckHumanList[i]->m_stMountLook.Mesh2 = sIndex - 320;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc0 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc1 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc2 = 0;
				}
				else if (sIndex >= 326 && sIndex <= 330)
				{
					m_pCheckHumanList[i]->m_stMountLook.Mesh2 = sIndex - 325;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc0 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc1 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc2 = 0;
				}
				else
				{
					m_pCheckHumanList[i]->m_stMountLook.Mesh2 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc2 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc0 = 0;
					m_pCheckHumanList[i]->m_stMountSanc.Sanc1 = 0;
				}

				m_pCheckHumanList[i]->m_fMountScale = BASE_GetMountScale(
					m_pCheckHumanList[i]->m_nMountSkinMeshType,
					m_pCheckHumanList[i]->m_stMountLook.Mesh0);

				if (sIndex == 333)
					m_pCheckHumanList[i]->m_fMountScale = 1.1f;
			}

			memcpy(&m_pCheckHumanList[i]->m_stLookInfo, &stHumanLook, sizeof(m_pCheckHumanList[i]->m_stLookInfo));
			memcpy(&m_pCheckHumanList[i]->m_stSancInfo, &stSancInfo, sizeof(m_pCheckHumanList[i]->m_stSancInfo));

			if (m_stDemoHuman[i].Mantua > 0)
			{
				m_pCheckHumanList[i]->m_cMantua = 1;
				m_pCheckHumanList[i]->m_wMantuaSkin = g_pItemList[m_stDemoHuman[i].Mantua].nIndexTexture;
				m_pCheckHumanList[i]->m_ucMantuaSanc = m_stDemoHuman[i].nSanc;
				m_pCheckHumanList[i]->m_ucMantuaLegend = static_cast<char>(g_pItemList[m_stDemoHuman[i].Mantua].nGrade);
			}

			m_vecMoveToPos[i].x = (int)m_stDemoHuman[i].fTX;
			m_vecMoveToPos[i].y = (int)m_stDemoHuman[i].fTY;
			m_pCheckHumanList[i]->m_cClone = 1;

			m_pCheckHumanList[i]->SetRace(sFace);
			m_pCheckHumanList[i]->InitObject();
			m_pCheckHumanList[i]->CheckWeapon(m_stDemoHuman[i].Left, m_stDemoHuman[i].Right);
			m_pCheckHumanList[i]->InitAngle(0.0f, ((float)m_stDemoHuman[i].nAngle * 6.2831855f) / 360.0f, 0.0f);
			m_pCheckHumanList[i]->InitPosition(m_stDemoHuman[i].fX, 0.0f, m_stDemoHuman[i].fY);

			m_pCheckHumanList[i]->m_fMaxSpeed = (float)m_stDemoHuman[i].nSpeed;
			m_pCheckHumanList[i]->m_bParty = 1;

			m_pHumanContainer->AddChild(m_pCheckHumanList[i]);
		}

		fclose(fp);
	}

	for (int nPerson = 0; nPerson < 50; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson])
		{
			m_pCheckHumanList[nPerson]->m_bVisible = 1;
			m_pCheckHumanList[nPerson]->FrameMove(0);
			m_pCheckHumanList[nPerson]->Render();
		}
	}
}

void TMSelectServerScene::CamAction()
{
	m_dwStartCamTime = g_pTimerManager->GetServerTime();
	ReadCameraPos((char*)"UI\\DemoCamAction4");
	m_dwStartCamTime = g_pTimerManager->GetServerTime();
	//m_sPlayDemo = 1;
}

void TMSelectServerScene::MoveHuman(int nIndex)
{
	if (nIndex < 0)
	{
		for (int nPerson = 0; nPerson < 50; ++nPerson)
		{
			if (m_pCheckHumanList[nPerson])
			{
				m_pCheckHumanList[nPerson]->GetRoute(m_vecMoveToPos[nPerson], 32, 0);
			}
		}
	}
	else if (m_pCheckHumanList[nIndex])
		m_pCheckHumanList[nIndex]->GetRoute(m_vecMoveToPos[nIndex], 32, 0);
}

void TMSelectServerScene::RemoveHuman()
{
	for (int nPerson = 0; nPerson < 18; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson])
		{
			m_pCheckHumanList[nPerson]->DelayDelete();
			g_pObjectManager->DeleteObject(m_pCheckHumanList[nPerson]);
			m_pCheckHumanList[nPerson] = 0;
		}
	}

	for (int nPerson = 26; nPerson < 40; ++nPerson)
	{
		if (m_pCheckHumanList[nPerson])
		{
			m_pCheckHumanList[nPerson]->DelayDelete();
			g_pObjectManager->DeleteObject(m_pCheckHumanList[nPerson]);
			m_pCheckHumanList[nPerson] = 0;
		}
	}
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
		for (int i = 0; i < 2; ++i)
		{
			if (m_pLogoPanels[i])
				m_pLogoPanels[i]->m_GCPanel.dwColor = 0x1010101;
		}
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

		for (int i = 0; i < 2; ++i)
		{
			if (m_pGroupPanel[i])
				m_pGroupPanel[i]->m_GCPanel.dwColor = 0x01010101;
		}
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
	int dwOff = 0;
	if (bFade == 1)
		dwOff = -1;

	if (!dwStartTime)
	{
		for (int i = 0; i < 2; ++i)
		{
			if (m_pLoginBtns[i])
				m_pLoginBtns[i]->m_GCPanel.dwColor = dwOff;
		}

		m_pLoginPanel->m_GCPanel.dwColor = dwOff;
	}
	else if (dwServerTime - dwStartTime < dwTerm)
	{
		float fAlpha = (dwServerTime - dwStartTime) / static_cast<float>(dwTerm);

		if (bFade == 1)
			fAlpha = 1.0f - fAlpha;

		for (int i = 0; i < 2; ++i)
		{
			if (m_pLoginBtns[i])
				m_pLoginBtns[i]->m_GCPanel.dwColor = 0x1010101;
		}

		m_pLoginPanel->m_GCPanel.dwColor = ((int)(fAlpha * 255.0f) << 24) | 0x0FFFFFF;
	}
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

	_SYSTEMTIME time{};
	GetLocalTime(&time);

	if (m_pNServerGroupList)
	{
		m_nMaxGroup = LastConfiguredServerGroup(g_pServerList);

		int local20 = (time.wDay & 0xFFFF) % 10;
		if (local20 == 0)
			local20 = 10;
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

				pGroupItem[i] = new SListBoxItem(szStr, 0xD0FFFFFF, 0.0f, 0.0f, 63.0f, 16.0f, 0, 0x77777777u, 1u, 0);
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
		m_pNServerGroupList->m_nPosY += 22.0f;
	if (m_pNServerList)
	{
		m_pNServerList->m_nPosX += 11.0f;
		m_pNServerList->m_nPosY += 27.0f;
	}
}

int TMSelectServerScene::FrameMoveGameGrade(unsigned int dwServerTime)
{
	if (dwServerTime >= m_dGameGradePrintSaveTime + m_dGameGradePrintTime)
	{
		if (m_bGameGradePlay && (!m_pNServerSelect->IsVisible() || dwServerTime > m_dGameGradePrintSaveTime + m_dGameGradePrintTime))
		{
			ResetDemoPlayer();
			CamAction();

			m_bGameGradePlay = 0;
			m_pNServerSelect->SetVisible(1);
		}

		m_GameGrade->SetVisible(0);
		m_pLogoPanels[0]->SetVisible(1);
		m_pLogoPanels[1]->SetVisible(1);
		return 1;
	}

	m_pLogoPanels[0]->SetVisible(0);
	m_pLogoPanels[1]->SetVisible(0);
	m_pNServerSelect->SetVisible(0);
	m_GameGrade->SetVisible(1);
	return 0;
}

void TMSelectServerScene::GameGradeScene()
{
	float size = 1.0f;
	if (g_pApp->m_dwScreenWidth <= 1024)
	{
		switch (g_pApp->m_dwScreenWidth)
		{
		case 1024u:
			size = 0.79f;
			break;
		case 640u:
			size = 1.25f;
			break;
		case 0x320u:
			size = 1.0f;
			break;
		}
	}
	else if (g_pApp->m_dwScreenWidth == 1280)
		size = 0.63f;
	else if (g_pApp->m_dwScreenWidth == 1600)
		size = 0.5f;

	m_GameGrade = new SPanel(553, 0.0f, 0.0f, (float)g_pApp->m_dwScreenWidth * size, (float)g_pApp->m_dwScreenHeight * size, 0x77777777u, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_GameGrade->SetControlID(4623u);
	m_GameGrade->SetPos(0, 0);

	if (m_pControlContainer)
		m_GameGrade->SetEventListener(m_pControlContainer);
	else
		m_GameGrade->SetEventListener(nullptr);

	m_pControlContainer->AddItem(m_GameGrade);

	m_GameGrade->SetVisible(1);
	m_dGameGradePrintTime = 0;
	m_bGameGradePlay = 1;
	m_dGameGradePrintSaveTime = g_pTimerManager->GetServerTime();
}
