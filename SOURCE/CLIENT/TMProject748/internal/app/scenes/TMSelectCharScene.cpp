#include "pch.h"
#include "../../application/NativeCostumeSlot.h"
#include "TMSelectCharScene.h"
#include "TMCamera.h"
#include "TMGlobal.h"
#include "TMHuman.h"
#include "TMGround.h"
#include "TMSky.h"
#include "DirShow.h"
#include "SControlContainer.h"
#include "TMObjectContainer.h"
#include "TMLog.h"
#include "TMSkillJudgement.h"
#include "TMEffectSkinMesh.h"
#include "ClientDiagnostics.h"
#include "WYD748Assets.h"
#include "../../platform/windows/SocketTransport.h"
#include "../../application/RequestCharacterLogin.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../game/entities/HumanPacketPolicy.h"
#include "../../wire/CharacterLoginSender.h"
#include <memory>

TMSelectCharScene::TMSelectCharScene() :
	TMScene(),
	m_vecSelPos{},
	m_vecCrePos{}
{
	g_ClipFar = 70.0f;
	m_dwStartRise = 0;
	m_dwStartSet = 0;
	m_dwCStartRise = 0;
	m_dwCStartSet = 0;
	m_dwLastMoveTime = 0;
	m_bMovingNow = 0;
	m_pBtnLogin = nullptr;
	m_pBtnCancel = nullptr;
	m_pBtnDelete = nullptr;
	m_pBtnCreate = nullptr;
	m_pRename = nullptr;
	m_pEditRename = nullptr;
	m_pPWEdit = nullptr;
	m_pInputPWPanel = nullptr;
	m_bShowNameLabel = 0;
	m_dwLastClickLoginBtnTime = 0;
	m_fFocusHeight = 1.0f;
	m_bAni = 0;
	m_vecSelPos = TMVector2{ 2052.0f, 2052.0f };
	m_vecCrePos = TMVector2{ 2080.0f, 2080.0f };
	g_pObjectManager->m_cCharacterSlot = -1;
	g_pObjectManager->m_usWarGuild = -1;
	g_pObjectManager->m_usAllyGuild = -1;
	m_pFocused = nullptr;

	for (int i = 0; i < 4; ++i)
	{
		m_pHuman[i] = nullptr;
		m_pSampleHuman[i] = nullptr;
	}

	m_eSceneType = ESCENE_TYPE::ESCENE_SELCHAR;
	m_bSelect = 1;
}

TMSelectCharScene::~TMSelectCharScene()
{
	if (m_pFocused)
		SAFE_DELETE(m_pFocused);
}

int TMSelectCharScene::InitializeScene()
{
	char* szClass[4]{};

	char szDataPath[128]{};
	char szMapPath[128]{};

	if (!LoadRC("UI\\SelCharScene2.txt"))
	{
		LOG_WRITELOG("Can't load SelCharScene2 resource\r\n");
		return 0;
	}
	const unsigned int invalid = required_controls::FirstInvalidCharacterSelection([this](unsigned int id)
	{
		const auto control = m_pControlContainer->FindControl(id);
		return control ? control->m_eCtrlType : CONTROL_TYPE::CTRL_TYPE_NONE;
	});
	if (invalid)
	{
		LOG_WRITELOG("Missing or invalid character selection control: %u\r\n", invalid);
		return 0;
	}
	auto* nameEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(TME_CHAR_NAME));
	nameEdit->m_nMaxStringLen = 13;
	// Match the input box in NewCharacter2.wyt.
	nameEdit->SetPos(RenderDevice::UiPx(104.0f), RenderDevice::UiPx(331.0f));
	nameEdit->SetSize(RenderDevice::UiPx(116.0f), RenderDevice::UiPx(15.0f));
	// Give localized captions a full row above the nickname input.
	if (auto caption = m_pControlContainer->FindControl(TMT_CREATE_NAME_C))
	{
		caption->SetPos(RenderDevice::UiPx(21.0f), RenderDevice::UiPx(310.0f));
		caption->SetSize(RenderDevice::UiPx(210.0f), RenderDevice::UiPx(16.0f));
	}

	g_pDevice->m_dwClearColor = 0x444433;
	g_pDevice->m_nHeightShift = 0;

	g_pObjectManager->m_pCamera->SetViewMode(0);

	sprintf_s(szMapPath, "Env\\Character.trn");
	sprintf_s(szDataPath, "Env\\Character.dat");

	g_HeightPosX = 2048;
	g_HeightPosY = 2048;

	auto ground = std::make_unique<TMGround>();

	if (!ground->LoadTileMap(szMapPath))
	{
		if (!m_bCriticalError)
			LogMsgCriticalError(13, 0, 0, 0, 0);

		m_bCriticalError = 1;
		return 0;
	}

	m_pGround = ground.get();

	m_pGround->SetMiniMapData();

	auto objects = std::make_unique<TMObjectContainer>(m_pGround);

	if (objects->Load(szDataPath))
	{
		m_pGroundObjectContainer->AddChild(objects.get());
		m_pGroundObjectContainer->AddChild(ground.get());
		m_pObjectContainerList[0] = objects.release();
		m_pGroundList[0] = ground.release();

		m_pSky = new TMSky();

		AddChild(static_cast<TreeNode*>(m_pSky));

		m_pSky->SetWeatherState(3);

		m_pRain = 0;
		m_pSnow = 0;

		auto pSelBG1 = m_pControlContainer->FindControl(1283u);

		if (pSelBG1)
			pSelBG1->m_bSelectEnable = 0;

		m_pPWEdit = static_cast<SEditableText*>(m_pControlContainer->FindControl(627u));
		m_pInputPWPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(626u));

		if (m_pInputPWPanel)
		{
			m_pInputPWPanel->SetVisible(0);

			m_pInputPWPanel->m_bModal = 1;

			if (m_pPWEdit)
				m_pPWEdit->m_bEncrypt = 1;

			m_pControlContainer->m_pModalControl[1] = static_cast<SControl*>(m_pInputPWPanel);
		}

		m_pSelCharTitle = static_cast<SText*>(m_pControlContainer->FindControl(5656u));

		if (m_pSelCharTitle)
			m_pSelCharTitle->m_nPosY += 5.0f;

		m_pNameCaption = static_cast<SText*>(m_pControlContainer->FindControl(5639u));

		m_pClassCaption = static_cast<SText*>(m_pControlContainer->FindControl(5640u));

		m_pLevelCaption = static_cast<SText*>(m_pControlContainer->FindControl(5641u));

		m_pCoinCaption = static_cast<SText*>(m_pControlContainer->FindControl(5642u));

		m_pExpCaption = static_cast<SText*>(m_pControlContainer->FindControl(5643u));

		m_pStrCaption = static_cast<SText*>(m_pControlContainer->FindControl(5644u));

		m_pIntCaption = static_cast<SText*>(m_pControlContainer->FindControl(5645u));

		m_pDexCaption = static_cast<SText*>(m_pControlContainer->FindControl(5646u));

		m_pConCaption = static_cast<SText*>(m_pControlContainer->FindControl(5647u));

		m_pSp1Caption = static_cast<SText*>(m_pControlContainer->FindControl(5648u));

		m_pSp2Caption = static_cast<SText*>(m_pControlContainer->FindControl(5649u));

		m_pSp3Caption = static_cast<SText*>(m_pControlContainer->FindControl(5650u));

		m_pSp4Caption = static_cast<SText*>(m_pControlContainer->FindControl(5651u));

		m_pNewCharPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(5654u));

		m_pDelCharPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(5655u));

		m_pReturnSvrSelPanel = static_cast<SPanel*>(m_pControlContainer->FindControl(5672u));

		m_pKingDomFlag = static_cast<SPanel*>(m_pControlContainer->FindControl(1377u));

		// The native 7.48 delete-password panel is hidden until the user
		// confirms character deletion.
		if (m_pInputPWPanel)
		{
			m_pInputPWPanel->SetPos(
				(((float)g_pDevice->m_dwScreenWidth * 0.5f) - (m_pInputPWPanel->m_nWidth * 0.5f)) - RenderDevice::UiPx(10.0f),
				((float)g_pDevice->m_dwScreenHeight * 0.5f) - (m_pInputPWPanel->m_nHeight * 0.5f));
		}

		m_pSelbackpanel = static_cast<SPanel*>(m_pControlContainer->FindControl(1054274u));

		// TMP_CHAR_BACK is a later responsive-layout anchor.  When it exists,
		// preserve the native relative layout; the 7.48 RC omits that anchor and
		// is repositioned in VisibleSelectCreate using the bottom-left contract.
		if (m_pSelbackpanel)
		{
			m_pSelbackpanel->SetStickLeft();
			m_pSelbackpanel->SetStickBottom();

			m_pSelbackpanel->m_nPosX += (30.0f * RenderDevice::m_fUIScaleX);
			m_pSelbackpanel->m_nPosY -= (30.0f * RenderDevice::m_fUIScaleY);
		}

		m_pGuildCaption = static_cast<SText*>(m_pControlContainer->FindControl(1312u));
		m_pGuildCaption->m_dwAlignType = 1;

		auto pCreBG1 = m_pControlContainer->FindControl(1543u);
		auto pCreBG2 = m_pControlContainer->FindControl(1544u);

		if (pCreBG1)
			pCreBG1->m_bSelectEnable = 0;

		if (pCreBG2)
			pCreBG2->m_bSelectEnable = 0;

		m_pRename = static_cast<SPanel*>(m_pControlContainer->FindControl(1568u));

		if (m_pRename)
			m_pRename->SetVisible(0);

		m_pEditRename = static_cast<SEditableText*>(m_pControlContainer->FindControl(1569u));
		m_pBtnLogin = static_cast<SButton*>(m_pControlContainer->FindControl(4612u));
		m_pBtnCancel = static_cast<SButton*>(m_pControlContainer->FindControl(4616u));
		m_pBtnDelete = static_cast<SButton*>(m_pControlContainer->FindControl(4615u));
		m_pBtnCreate = static_cast<SButton*>(m_pControlContainer->FindControl(1545u));

		m_pCreateWin = m_pControlContainer->FindControl(1542u);

		m_pBtnDelete->SetVisible(0);

		VisibleSelectCreate(1);

		ReloadCharList(RELOAD_CHARLIST_TYPE::INITIALIZE_SCENE);

		m_pItemContainer = new TreeNode(0);

		AddChild(m_pItemContainer);
			
		WYD748CharacterSample samples[4]{};
		if (!WYD748_LoadCharacterSamples("UI\\selchar.txt", samples, 4))
		{
			LOG_WRITELOG("Invalid UI\\selchar.txt character samples\r\n");
			return 0;
		}

		{
			szClass[0] = g_pMessageStringTable[121];
			szClass[1] = g_pMessageStringTable[122];
			szClass[2] = g_pMessageStringTable[123];
			szClass[3] = g_pMessageStringTable[124];

			HUMAN_LOOKINFO stHumanLook{};
			SANC_INFO stSancInfo{};

			for (int i = 0; i < 4; ++i)
			{
				const auto& sample = samples[i];
				const int nFace = sample.face;
				const int Helm = sample.helm;
				const int Body = sample.body;
				const int Mantua = sample.mantle;
				const int Right = sample.right;
				const int Left = sample.left;
				const int nSanc = sample.refinement;
				
				memset(&stHumanLook, 0, sizeof(stHumanLook));
				memset(&stSancInfo, 0, sizeof(stSancInfo));

				int sFace = nFace;
				stHumanLook.FaceMesh = g_pItemList[nFace].nIndexMesh;
				stHumanLook.FaceSkin = g_pItemList[nFace].nIndexTexture;
				stHumanLook.HelmMesh = g_pItemList[Helm].nIndexMesh;
				stHumanLook.HelmSkin = g_pItemList[Helm].nIndexTexture;
				stHumanLook.CoatMesh = g_pItemList[Body].nIndexMesh;
				stHumanLook.CoatSkin = g_pItemList[Body].nIndexTexture;
				stHumanLook.PantsMesh = g_pItemList[Body].nIndexMesh;
				stHumanLook.PantsSkin = g_pItemList[Body].nIndexTexture;
				stHumanLook.GlovesMesh = g_pItemList[Body].nIndexMesh;
				stHumanLook.GlovesSkin = g_pItemList[Body].nIndexTexture;
				stHumanLook.BootsMesh = g_pItemList[Body].nIndexMesh;
				stHumanLook.BootsSkin = g_pItemList[Body].nIndexTexture;
				stHumanLook.RightMesh = g_pItemList[Right].nIndexMesh;
				stHumanLook.RightSkin = g_pItemList[Right].nIndexTexture;
				stHumanLook.LeftMesh = g_pItemList[Left].nIndexMesh;
				stHumanLook.LeftSkin = g_pItemList[Left].nIndexTexture;
				stSancInfo.Sanc7 = nSanc;
				stSancInfo.Sanc6 = nSanc;
				stSancInfo.Sanc5 = nSanc;
				stSancInfo.Sanc4 = nSanc;
				stSancInfo.Sanc3 = nSanc;
				stSancInfo.Sanc2 = nSanc;
				stSancInfo.Sanc1 = nSanc;
				stSancInfo.Legend5 = static_cast<unsigned char>(g_pItemList[Body].nGrade);
				stSancInfo.Legend4 = stSancInfo.Legend5;
				stSancInfo.Legend3 = stSancInfo.Legend5;
				stSancInfo.Legend2 = stSancInfo.Legend5;
				stSancInfo.Legend1 = stSancInfo.Legend5;
				stSancInfo.Legend6 = static_cast<unsigned char>(g_pItemList[Right].nGrade);
				stSancInfo.Legend7 = static_cast<unsigned char>(g_pItemList[Left].nGrade);

				if (Body == Helm)
				{
					stSancInfo.Sanc1 = stSancInfo.Sanc2;
					stSancInfo.Legend1 = stSancInfo.Legend2;
				}

				m_pSampleHuman[i] = new TMHuman(this);

				sprintf_s(m_pSampleHuman[i]->m_szName, "%s", szClass[i]);
				memcpy(&m_pSampleHuman[i]->m_stLookInfo, &stHumanLook, sizeof(stHumanLook));
				memcpy(&m_pSampleHuman[i]->m_stSancInfo, &stSancInfo, sizeof(stSancInfo));
				
				memset(&m_pSampleHuman[i]->m_stColorInfo, m_pSampleHuman[i]->m_stColorInfo.Sanc4, sizeof(m_pSampleHuman[i]->m_stColorInfo));

				if (Mantua > 0)
				{
					m_pSampleHuman[i]->m_cMantua = 1;
					m_pSampleHuman[i]->m_wMantuaSkin = g_pItemList[Mantua].nIndexTexture;
					m_pSampleHuman[i]->m_ucMantuaSanc = nSanc;
					m_pSampleHuman[i]->m_ucMantuaLegend = static_cast<char>(g_pItemList[Mantua].nGrade);
				}

				m_pSampleHuman[i]->m_stScore.CurHP = 1;
				m_pSampleHuman[i]->SetRace(sFace);
				m_pSampleHuman[i]->InitObject();
				m_pSampleHuman[i]->CheckWeapon(Left, Right);
				m_pSampleHuman[i]->InitAngle(0, -45.0f, 0);

				TMVector3 v60{ 2082.0f, 0.0f, 2077.2f };
				TMVector3 v61{ 2077.2f, 0.0f, 2082.0f };
				TMVector3 v69{};

				WydVec3Lerp((WydVECTOR3*)&v69, (WydVECTOR3*)&v60, (WydVECTOR3*)&v61, (float)i * 0.333f);
				
				m_pSampleHuman[i]->InitPosition(v69.x, v69.y, v69.z);

				m_pHumanContainer->AddChild(static_cast<TreeNode*>(m_pSampleHuman[i]));
			}

		}

		if (DS_SOUND_MANAGER::m_nMusicIndex)
		{
			if (g_pApp->m_pBGMManager)
			{
				SAFE_DELETE(g_pApp->m_pBGMManager);

				g_pApp->m_pBGMManager = new DS_SOUND_MANAGER(1, 30 * g_pApp->m_nMusic - 3000);
				g_pApp->m_pBGMManager->PlayMusic(0);
			}
		}

		return 1;
	}

	m_pGround = nullptr;
	LOG_WRITELOG("DataFile Not Found\r\n");
	MessageBoxA(g_pApp->m_hWnd, "DataFile Not Found.", "File Lost", 0);
	PostMessageA(g_pApp->m_hWnd, 0x10u, 0, 0);
	return 0;
}

int TMSelectCharScene::FrameMove(unsigned int dwServerTime)
{
	TMScene::FrameMove(dwServerTime);

	dwServerTime = g_pTimerManager->GetServerTime();
	if (!m_pendingLogin && !m_bMovingNow && dwServerTime - m_dwLastClickLoginBtnTime > 3000 &&
		m_pBtnLogin && !m_pBtnLogin->m_bEnable)
	{
		m_pBtnLogin->SetEnable(1);
		m_pBtnCancel->SetEnable(1);
		m_pBtnDelete->SetEnable(1);
	}

	const auto now = GetTickCount64();
	if ((m_pendingCreateStarted && now - *m_pendingCreateStarted >= kSelectionRequestTimeoutMs) ||
		(m_pendingLogin && now - m_pendingLogin->Started >= kSelectionRequestTimeoutMs))
	{
		ReconnectAfterUncertainSelection();
		return 1;
	}
	if (m_pBtnCreate)
		m_pBtnCreate->SetEnable(!m_pendingCreateStarted && !m_pendingLogin && !m_bMovingNow);

	if (m_bMovingNow == 1)
	{
		m_pBtnLogin->SetEnable(0);
		m_pBtnCancel->SetEnable(0);
		m_pBtnDelete->SetEnable(0);
	}

	if (dwServerTime - LastSendTime > 250000)
	{
		MSG_STANDARD stStandard{};
		stStandard.ID = 0;
		stStandard.Type = MSG_Ping_Opcode;

		g_pSocketManager->SendPacket({stStandard.Type,
			reinterpret_cast<char*>(&stStandard), sizeof MSG_STANDARD});
	}

	if (m_bCriticalError == 1)
	{
		m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kCriticalDataError,
			"Critical Data Error In Client"), 0);
		m_pMessagePanel->SetVisible(1, 0);
	}

	return 1;
}

void TMSelectCharScene::ClearCharacterCreationIntent()
{
	m_pControlContainer->ClearFocusedControl(m_pControlContainer->FindControl(4626u));
	for (auto sample : m_pSampleHuman)
	{
		if (!sample)
			continue;
		sample->m_bSelected = 0;
		if (g_pObjectManager->m_pTargetObject == sample)
			g_pObjectManager->m_pTargetObject = nullptr;
	}
}

bool TMSelectCharScene::ResolveCharacterCreation()
{
	if (!m_pendingCreateStarted)
		return false;
	m_pendingCreateStarted.reset();
	m_pBtnCreate->SetEnable(!m_bMovingNow);
	return true;
}

void TMSelectCharScene::ReconnectAfterUncertainSelection()
{
	// The outcome may be unknown. Reconnect to obtain a fresh slot snapshot.
	g_pSocketManager->CloseSocket();
	g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTSERVER_STATE);
}

void TMSelectCharScene::VisibleSelectCreate(int bSelect)
{
	m_bSelect = bSelect;

	if (bSelect != 1)
	{
		if (m_pBtnDelete && m_pBtnDelete->m_bVisible == 1)
			m_pBtnDelete->SetVisible(0);

		CamAction("UI\\CreCamAction");

		auto pSelTitle = m_pControlContainer->FindControl(1281u);
		auto pSelChar = m_pControlContainer->FindControl(1282u);

		if (pSelTitle)
			pSelTitle->SetVisible(0);

		if (pSelChar)
			pSelChar->SetVisible(0);

		if (m_pNewCharPanel)
			m_pNewCharPanel->SetVisible(0);
		if (m_pDelCharPanel)
			m_pDelCharPanel->SetVisible(0);

		auto pCreTitle = m_pControlContainer->FindControl(1537u);
		auto pCreBG1 = m_pControlContainer->FindControl(1538u);
		auto pCreBG2 = m_pControlContainer->FindControl(1539u);
		auto pCreBG3 = m_pControlContainer->FindControl(1540u);
		auto pCreBG4 = m_pControlContainer->FindControl(1541u);
		auto pCreWin = m_pControlContainer->FindControl(1542u);

		// FUN_004a250f (UI mode 2): the creation window is centred on the
		// right-hand three quarters (W/4 - w/2 + W/2) and vertically.
		if (pCreWin)
			pCreWin->SetPos(
				static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.75f - pCreWin->m_nWidth * 0.5f,
				static_cast<float>(g_pDevice->m_dwScreenHeight) * 0.5f - pCreWin->m_nHeight * 0.5f);

		if (pCreTitle)
			pCreTitle->SetVisible(1);
		if (pCreBG1)
			pCreBG1->SetVisible(1);
		if (pCreBG2)
			pCreBG2->SetVisible(1);
		if (pCreBG3)
			pCreBG3->SetVisible(1);
		if (pCreBG4)
			pCreBG4->SetVisible(1);
	}
	else
	{
		ClearCharacterCreationIntent();
		if (m_pBtnDelete && m_pBtnDelete->m_bVisible == 1)
			m_pBtnDelete->SetVisible(0);

		CamAction("UI\\SelCamAction");

		auto pSelTitle = m_pControlContainer->FindControl(1281u);
		auto pSelChar = m_pControlContainer->FindControl(1282u);

		if (pSelTitle)
			pSelTitle->SetVisible(1);

		if (m_pNewCharPanel)
			m_pNewCharPanel->SetVisible(1);
		if (m_pDelCharPanel)
			m_pDelCharPanel->SetVisible(1);
		if (m_pReturnSvrSelPanel)
			m_pReturnSvrSelPanel->SetVisible(1);

		if (m_pSelbackpanel)
		{
			if (m_pNewCharPanel)
				m_pNewCharPanel->SetPos(
					(27.0f * RenderDevice::m_fUIScaleX) + m_pSelbackpanel->m_nPosX,
					(13.0f * RenderDevice::m_fUIScaleY) + m_pSelbackpanel->m_nPosY);

			if (m_pDelCharPanel)
				m_pDelCharPanel->SetPos(
					(27.0f * RenderDevice::m_fUIScaleX) + m_pSelbackpanel->m_nPosX,
					(39.0f * RenderDevice::m_fUIScaleY) + m_pSelbackpanel->m_nPosY);

			if (m_pReturnSvrSelPanel)
				m_pReturnSvrSelPanel->SetPos(
					(27.0f * RenderDevice::m_fUIScaleX) + m_pSelbackpanel->m_nPosX,
					(64.0f * RenderDevice::m_fUIScaleY) + m_pSelbackpanel->m_nPosY);
		}
		else
		{
			// FUN_004a250f (UI mode 2) anchors the three panels at x=30 and
			// 90/65/40 pixels above the bottom edge.
			const float left = RenderDevice::UiPx(30.0f);
			const float viewportH = static_cast<float>(g_pDevice->m_dwScreenHeight);
			const float createY = viewportH - RenderDevice::UiPx(90.0f);
			const float deleteY = viewportH - RenderDevice::UiPx(65.0f);
			const float returnY = viewportH - RenderDevice::UiPx(40.0f);

			if (m_pNewCharPanel)
				m_pNewCharPanel->SetPos(left, createY);
			if (m_pDelCharPanel)
				m_pDelCharPanel->SetPos(left, deleteY);
			if (m_pReturnSvrSelPanel)
				m_pReturnSvrSelPanel->SetPos(left, returnY);
		}

		if (pSelChar)
		{
			// Native 7.48 centers this panel on the right-hand quarter of the
			// viewport. The control dimensions are already scaled by SControl.
			pSelChar->SetPos(
				(static_cast<float>(g_pDevice->m_dwScreenWidth) * 0.75f)
					- (pSelChar->m_nWidth * 0.5f),
				(static_cast<float>(g_pDevice->m_dwScreenHeight) * 0.5f)
					- (pSelChar->m_nHeight * 0.5f));
			pSelChar->SetVisible(0);
		}

		auto pCreTitle = m_pControlContainer->FindControl(1537u);
		auto pCreBG1 = m_pControlContainer->FindControl(1538u);
		auto pCreBG2 = m_pControlContainer->FindControl(1539u);
		auto pCreBG3 = m_pControlContainer->FindControl(1540u);
		auto pCreBG4 = m_pControlContainer->FindControl(1541u);
		auto pCreWin = m_pControlContainer->FindControl(1542u);

		if (pCreTitle)
			pCreTitle->SetVisible(0);
		if (pCreBG1)
			pCreBG1->SetVisible(0);
		if (pCreBG2)
			pCreBG2->SetVisible(0);
		if (pCreBG3)
			pCreBG3->SetVisible(0);
		if (pCreBG4)
			pCreBG4->SetVisible(0);
		if (pCreWin)
			pCreWin->SetVisible(0);
	}
}

void TMSelectCharScene::CamAction(const char* szAction)
{
	auto pCamera = g_pObjectManager->m_pCamera;
	pCamera->m_bStandAlone = 1;

	m_dwStartCamTime = g_pTimerManager->GetServerTime();
	ReadCameraPos(szAction);

	m_sPlayDemo = 1;
}

void TMSelectCharScene::LookSampleHuman(int nIndex, int bLook, int bSelect)
{
	TMVector3 vecStartPos{};
	TMVector3 vecLastPos{};
	TMVector3 vecCamDir{};

	int nStart = 0;
	int nEnd = 0;
	if (bLook)
	{
		nStart = 0;
		nEnd = 1;
	}
	else
	{
		nStart = 1;
		nEnd = 0;
	}

	float fEndHeight = 0.0f;
	if (bSelect)
	{
		vecStartPos = { 2044.0F, 2.0f, 2044.0f };
		fEndHeight = 1.3f;

		vecLastPos = TMVector3{ m_pHuman[nIndex]->m_vecPosition.x, m_pHuman[nIndex]->m_fHeight, m_pHuman[nIndex]->m_vecPosition.y };
	}
	else
	{
		vecStartPos = { 2072.0f, 5.5f, 2072.0f };
		fEndHeight = 5.19f;
		vecLastPos = TMVector3{ m_pSampleHuman[nIndex]->m_vecPosition.x, m_pSampleHuman[nIndex]->m_fHeight, m_pSampleHuman[nIndex]->m_vecPosition.y };
	}

	auto pCamera = g_pObjectManager->m_pCamera;
	pCamera->m_bStandAlone = 1;

	m_dwStartCamTime = g_pTimerManager->GetServerTime();

	memset(m_stCameraTick, 0, sizeof m_stCameraTick);
	m_nCameraLoop = 2;
	m_stCameraTick[0].dwTick = 0;
	m_stCameraTick[nEnd].sLocal = 0;
	m_stCameraTick[nStart].sLocal = 0;
	m_stCameraTick[nStart].fX = vecStartPos.x;
	m_stCameraTick[nStart].fY = vecStartPos.y;
	m_stCameraTick[nStart].fZ = vecStartPos.z;
	m_stCameraTick[nEnd].fHorizonAngle = 44.76f;
	m_stCameraTick[nStart].fHorizonAngle = 44.76f;
	m_stCameraTick[nEnd].fVerticalAngle = 0.0;
	m_stCameraTick[nStart].fVerticalAngle = 0.0;
	m_stCameraTick[1].dwTick = 400;

	vecStartPos = { m_stCameraTick[nStart].fX, m_stCameraTick[nStart].fY, m_stCameraTick[nStart].fZ };

	vecCamDir = pCamera->GetCameraLookatDir();

	m_stCameraTick[nEnd].fX = vecLastPos.x - (vecCamDir.x * 4.0f) + (g_pDevice->m_matView._11 * 0.5f);
	m_stCameraTick[nEnd].fY = fEndHeight;
	m_stCameraTick[nEnd].fZ = vecLastPos.z - (vecCamDir.z * 4.0f) + (g_pDevice->m_matView._31 * 0.5f);

	m_sPlayDemo = 1;
}

void TMSelectCharScene::UpdateHomeCityLabel(int slot)
{
	if (!g_pObjectManager || !m_pControlContainer || !selection_slot::IsValid(slot))
		return;
	auto label = static_cast<SText*>(m_pControlContainer->FindControl(1296u));
	if (!label)
		return;

	// The server stores the bound city in Merchant[7:6]. The position in
	// the account list can be neutral or reflect a temporary gameplay space.
	constexpr int townMessages[]{125, 126, 173, 321};
	const auto merchant = g_pObjectManager->m_stSelCharData.Score[slot].Merchant;
	const auto city = (merchant >> 6) & 3u;
	label->SetText(g_pMessageStringTable[townMessages[city]], 0);
}

void TMSelectCharScene::ReloadCharList(RELOAD_CHARLIST_TYPE type)
{
	auto pSelChar = &g_pObjectManager->m_stSelCharData;

	for (int i = 0; i < 4; ++i)
	{
		if (type == RELOAD_CHARLIST_TYPE::DELETE_CHARACTER)
		{
			if (pSelChar && !pSelChar->MobName[i][0])
			{
				if (m_pHuman[i] && m_pHuman[i]->m_pFamiliar)
					m_pHuman[i]->m_pFamiliar->m_pOwner = 0;

				if (m_pHuman[i])
					m_pHuman[i]->DelayDelete();
				g_pObjectManager->DeleteObject(m_pHuman[i]);
				m_pHuman[i] = nullptr;
				continue;
			}
		}

		if (!pSelChar || pSelChar->MobName[i][0] == 0)
			continue;

		if (m_pHuman[i] && m_pHuman[i]->m_pFamiliar)
			m_pHuman[i]->m_pFamiliar->m_pOwner = 0;

		if (m_pHuman[i])
			m_pHuman[i]->DelayDelete();
		g_pObjectManager->DeleteObject(m_pHuman[i]);
		m_pHuman[i] = nullptr;

		const int faceItemId = pSelChar->Equip[i][0].sIndex;
		int sIndex = faceItemId >= 0 ? faceItemId % MAX_ITEMLIST : 0;

		if (sIndex == 22 || sIndex == 23 || sIndex == 24 || sIndex == 25 || sIndex == 32)
			pSelChar->Equip[i][0].sIndex = g_nBattleMaster;

		// ItemList.bin has MAX_ITEMLIST entries. Keep composite item IDs in the
		// packet, but use a bounded projection after the face override.
		int itemListIndices[16]{};
		for (int slot = 0; slot < 16; ++slot)
		{
			const int itemId = pSelChar->Equip[i][slot].sIndex;
			itemListIndices[slot] = itemId >= 0 ? itemId % MAX_ITEMLIST : 0;
		}

		m_pHuman[i] = new TMHuman(this);
		m_pHuman[i]->m_nCurrentKill = 0;
		m_pHuman[i]->m_nTotalKill = 0;

		strncpy(m_pHuman[i]->m_szName, pSelChar->MobName[i], 15);

		memcpy(&m_pHuman[i]->m_stScore, &pSelChar->Score[i], sizeof(STRUCT_SCORE));

		m_pHuman[i]->m_stLookInfo.FaceMesh = g_pItemList[itemListIndices[0]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.FaceSkin = g_pItemList[itemListIndices[0]].nIndexTexture;

		if (itemListIndices[1] < 3500 ||
			itemListIndices[1] > 3502 && itemListIndices[1] != 3507)
		{
			m_pHuman[i]->m_stLookInfo.HelmMesh = g_pItemList[itemListIndices[1]].nIndexMesh;
			m_pHuman[i]->m_stLookInfo.HelmSkin = g_pItemList[itemListIndices[1]].nIndexTexture;
		}

		m_pHuman[i]->m_stLookInfo.CoatMesh = g_pItemList[itemListIndices[2]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.CoatSkin = g_pItemList[itemListIndices[2]].nIndexTexture;
		m_pHuman[i]->m_stLookInfo.PantsMesh = g_pItemList[itemListIndices[3]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.PantsSkin = g_pItemList[itemListIndices[3]].nIndexTexture;
		m_pHuman[i]->m_stLookInfo.GlovesMesh = g_pItemList[itemListIndices[4]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.GlovesSkin = g_pItemList[itemListIndices[4]].nIndexTexture;
		m_pHuman[i]->m_stLookInfo.BootsMesh = g_pItemList[itemListIndices[5]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.BootsSkin = g_pItemList[itemListIndices[5]].nIndexTexture;
		m_pHuman[i]->m_stLookInfo.LeftMesh = g_pItemList[itemListIndices[6]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.LeftSkin = g_pItemList[itemListIndices[6]].nIndexTexture;
		m_pHuman[i]->m_stLookInfo.RightMesh = g_pItemList[itemListIndices[7]].nIndexMesh;
		m_pHuman[i]->m_stLookInfo.RightSkin = g_pItemList[itemListIndices[7]].nIndexTexture;
		// Native FUN_004a626e projects slot 13 into the familiar field; the WYD-Go
		// costume-slot extension keeps costumes in slot 12.
		m_pHuman[i]->SetFamiliarItem(pSelChar->Equip[i][costume_slot::FamiliarSlot].sIndex);
		m_pHuman[i]->m_sCostume = pSelChar->Equip[i][costume_slot::CostumeSlot].sIndex;
		// Record the authoritative equipment-to-mesh projection for the rebuilt
		// client; this makes any remaining 7.48 ItemList mismatch observable.
		WYD748_DiagnosticsLog(
			"select char slot=%d equip=%u,%u,%u,%u,%u,%u,%u,%u costume=%u mount=%u cape=%u look=%d/%d,%d/%d,%d/%d,%d/%d,%d/%d\r\n",
			i,
			pSelChar->Equip[i][0].sIndex, pSelChar->Equip[i][1].sIndex,
			pSelChar->Equip[i][2].sIndex, pSelChar->Equip[i][3].sIndex,
			pSelChar->Equip[i][4].sIndex, pSelChar->Equip[i][5].sIndex,
			pSelChar->Equip[i][6].sIndex, pSelChar->Equip[i][7].sIndex,
			pSelChar->Equip[i][13].sIndex, pSelChar->Equip[i][14].sIndex,
			pSelChar->Equip[i][15].sIndex,
			m_pHuman[i]->m_stLookInfo.FaceMesh, m_pHuman[i]->m_stLookInfo.FaceSkin,
			m_pHuman[i]->m_stLookInfo.CoatMesh, m_pHuman[i]->m_stLookInfo.CoatSkin,
			m_pHuman[i]->m_stLookInfo.PantsMesh, m_pHuman[i]->m_stLookInfo.PantsSkin,
			m_pHuman[i]->m_stLookInfo.GlovesMesh, m_pHuman[i]->m_stLookInfo.GlovesSkin,
			m_pHuman[i]->m_stLookInfo.BootsMesh, m_pHuman[i]->m_stLookInfo.BootsSkin);
		m_pHuman[i]->m_wMantuaSkin = g_pItemList[itemListIndices[15]].nIndexTexture;

		m_pHuman[i]->m_citizen = static_cast<unsigned char>(pSelChar->Equip[i][0].stEffect[2].cValue);
		m_pHuman[i]->m_wMantuaSkin = m_pHuman[i]->SetCitizenMantle(m_pHuman[i]->m_wMantuaSkin);

		if (sIndex % 10 != 8 && sIndex != 21 && sIndex != 22 && sIndex != 23 && sIndex != 24 && sIndex != 25 && sIndex != 32)
		{
			m_pHuman[i]->m_stSancInfo.Sanc0 = BASE_GetItemSanc(pSelChar->Equip[i]);
		}
		else
		{
			m_pHuman[i]->m_stSancInfo.Sanc0 = 0;
		}

		m_pHuman[i]->m_stSancInfo.Sanc1 = BASE_GetItemSanc(&pSelChar->Equip[i][1]);
		m_pHuman[i]->m_stSancInfo.Sanc2 = BASE_GetItemSanc(&pSelChar->Equip[i][2]);
		m_pHuman[i]->m_stSancInfo.Sanc3 = BASE_GetItemSanc(&pSelChar->Equip[i][3]);
		m_pHuman[i]->m_stSancInfo.Sanc4 = BASE_GetItemSanc(&pSelChar->Equip[i][4]);
		m_pHuman[i]->m_stSancInfo.Sanc5 = BASE_GetItemSanc(&pSelChar->Equip[i][5]);
		m_pHuman[i]->m_stSancInfo.Sanc7 = BASE_GetItemSanc(&pSelChar->Equip[i][6]);//??
		m_pHuman[i]->m_stSancInfo.Sanc6 = BASE_GetItemSanc(&pSelChar->Equip[i][7]);//??
		m_pHuman[i]->m_ucMantuaSanc = BASE_GetItemSanc(&pSelChar->Equip[i][15]);
		m_pHuman[i]->m_stSancInfo.Legend0 = static_cast<unsigned char>(g_pItemList[itemListIndices[0]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend1 = static_cast<unsigned char>(g_pItemList[itemListIndices[1]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend2 = static_cast<unsigned char>(g_pItemList[itemListIndices[2]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend3 = static_cast<unsigned char>(g_pItemList[itemListIndices[3]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend4 = static_cast<unsigned char>(g_pItemList[itemListIndices[4]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend5 = static_cast<unsigned char>(g_pItemList[itemListIndices[5]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend7 = static_cast<unsigned char>(g_pItemList[itemListIndices[6]].nGrade);
		m_pHuman[i]->m_stSancInfo.Legend6 = static_cast<unsigned char>(g_pItemList[itemListIndices[7]].nGrade);
		m_pHuman[i]->m_ucMantuaLegend = static_cast<char>(g_pItemList[itemListIndices[15]].nGrade);

		m_pHuman[i]->m_stColorInfo.Sanc0 = BASE_GetItemColorEffect(pSelChar->Equip[i]);
		m_pHuman[i]->m_stColorInfo.Sanc1 = BASE_GetItemColorEffect(&pSelChar->Equip[i][1]);
		m_pHuman[i]->m_stColorInfo.Sanc2 = BASE_GetItemColorEffect(&pSelChar->Equip[i][2]);
		m_pHuman[i]->m_stColorInfo.Sanc3 = BASE_GetItemColorEffect(&pSelChar->Equip[i][3]);
		m_pHuman[i]->m_stColorInfo.Sanc4 = BASE_GetItemColorEffect(&pSelChar->Equip[i][4]);
		m_pHuman[i]->m_stColorInfo.Sanc5 = BASE_GetItemColorEffect(&pSelChar->Equip[i][5]);
		m_pHuman[i]->m_stColorInfo.Sanc7 = BASE_GetItemColorEffect(&pSelChar->Equip[i][6]);
		m_pHuman[i]->m_stColorInfo.Sanc6 = BASE_GetItemColorEffect(&pSelChar->Equip[i][7]);

		if (m_pHuman[i]->m_stSancInfo.Legend1 &&
			m_pHuman[i]->m_stSancInfo.Legend1 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc1 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend1 = BASE_GetItemTenColor(&pSelChar->Equip[i][1]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend1 == 4 && m_pHuman[i]->m_stSancInfo.Sanc1 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend1 = BASE_GetItemTenColor(&pSelChar->Equip[i][1]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend2 &&
			m_pHuman[i]->m_stSancInfo.Legend2 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc2 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend2 = BASE_GetItemTenColor(&pSelChar->Equip[i][2]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend2 == 4 && m_pHuman[i]->m_stSancInfo.Sanc2 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend2 = BASE_GetItemTenColor(&pSelChar->Equip[i][2]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend3 &&
			m_pHuman[i]->m_stSancInfo.Legend3 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc3 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend3 = BASE_GetItemTenColor(&pSelChar->Equip[i][3]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend3 == 4 && m_pHuman[i]->m_stSancInfo.Sanc3 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend3 = BASE_GetItemTenColor(&pSelChar->Equip[i][3]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend4 &&
			m_pHuman[i]->m_stSancInfo.Legend4 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc4 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend4 = BASE_GetItemTenColor(&pSelChar->Equip[i][4]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend4 == 4 && m_pHuman[i]->m_stSancInfo.Sanc4 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend4 = BASE_GetItemTenColor(&pSelChar->Equip[i][4]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend5 &&
			m_pHuman[i]->m_stSancInfo.Legend5 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc5 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend5 = BASE_GetItemTenColor(&pSelChar->Equip[i][5]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend5 == 4 && m_pHuman[i]->m_stSancInfo.Sanc5 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend5 = BASE_GetItemTenColor(&pSelChar->Equip[i][5]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend7 &&
			m_pHuman[i]->m_stSancInfo.Legend7 <= 4 &&
			m_pHuman[i]->m_stSancInfo.Sanc7 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend7 = BASE_GetItemTenColor(&pSelChar->Equip[i][6]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend7 == 4 && m_pHuman[i]->m_stSancInfo.Sanc7 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend7 = BASE_GetItemTenColor(&pSelChar->Equip[i][6]);
		}

		if (m_pHuman[i]->m_stSancInfo.Legend6 <= 4 && m_pHuman[i]->m_stSancInfo.Sanc6 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend6 = BASE_GetItemTenColor(&pSelChar->Equip[i][7]) + 4;
		}
		else if (m_pHuman[i]->m_stSancInfo.Legend6 == 4 && m_pHuman[i]->m_stSancInfo.Sanc6 > 9)
		{
			m_pHuman[i]->m_stSancInfo.Legend6 = BASE_GetItemTenColor(&pSelChar->Equip[i][7]);
		}

		m_pHuman[i]->m_cMantua = pSelChar->Equip[i][15].sIndex > 0;
		m_pHuman[i]->m_sMantuaIndex = pSelChar->Equip[i][15].sIndex;

		float fCon = (float)m_pHuman[i]->m_stScore.Con;

		m_pHuman[i]->SetCharHeight(fCon);
		m_pHuman[i]->SetRace(pSelChar->Equip[i][0].sIndex);

		m_pHuman[i]->m_stScore.CurHP = 1;

		int nWeaponTypeL = BASE_GetItemAbility(&pSelChar->Equip[i][6], 21);

		if (nWeaponTypeL == 41)
		{
			m_pHuman[i]->m_stLookInfo.RightMesh = m_pHuman[i]->m_stLookInfo.LeftMesh;
			m_pHuman[i]->m_stLookInfo.RightSkin = m_pHuman[i]->m_stLookInfo.LeftSkin;
		}

		m_pHuman[i]->m_sHeadIndex = pSelChar->Equip[i][0].sIndex;
		m_pHuman[i]->m_sHelmIndex = pSelChar->Equip[i][1].sIndex;

		m_pHuman[i]->InitObject();

		m_pHuman[i]->CheckWeapon(pSelChar->Equip[i][6].sIndex, pSelChar->Equip[i][7].sIndex);
		m_pHuman[i]->InitAngle(0, -45.0f, 0);

		TMVector3 vecStartPos{ 2053.0f, 0.0f, 2048.2f };
		TMVector3 vecEndPos{ 2048.2f, 0.0f, 2053.0f };
		TMVector3 vecPos{};

		WydVec3Lerp((WydVECTOR3*)&vecPos, (WydVECTOR3*)&vecStartPos, (WydVECTOR3*)&vecEndPos, (float)i * 0.333f);

		m_pHuman[i]->InitPosition(vecPos.x, vecPos.y, vecPos.z);


		unsigned short usGuild = g_pObjectManager->m_stSelCharData.Guild[i];

		m_pHuman[i]->m_usGuild = usGuild;
		usGuild &= 0x7FFFu;

		UpdateHomeCityLabel(i);
		m_pHumanContainer->AddChild(static_cast<TreeNode*>(m_pHuman[i]));
	}

	if (type == RELOAD_CHARLIST_TYPE::CREATE_CHARACTER)
	{
		auto pSoundManager = g_pSoundManager;
		if (pSoundManager)
		{
			auto pSoundData = pSoundManager->GetSoundData(57);
			if (pSoundData)
			{
				pSoundData->Play();
			}
		}

		if (!m_bSelect && m_pCreateWin->IsVisible())
			VisibleSelectCreate(1);
	}

	int bHasEmpty = 0;

	for (int i = 0; i < 4; ++i)
	{
		if (!pSelChar->MobName[i][0])
		{
			bHasEmpty = 1;
			break;
		}
	}

	auto pButton = static_cast<SButton*>(m_pControlContainer->FindControl(4613u));

	if (bHasEmpty)
	{
		m_pNewCharPanel->SetVisible(m_bSelect);

		pButton->SetEnable(1);
	}
	else
	{
		m_pNewCharPanel->SetVisible(0);

		pButton->SetEnable(0);
	}
}
