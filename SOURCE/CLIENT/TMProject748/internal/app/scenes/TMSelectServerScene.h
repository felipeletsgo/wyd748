#pragma once
#include "ExtractedFlow.h"

#include "TMScene.h"
#include "Structures.h"
#include "../../application/AccountLoginAttempt.h"
#include "../../application/LoginScenePolicy.h"

class SPanel;
class SButton;
class SEditableText;
class TMHuman;
class TMSnow;

class TMSelectServerScene : public TMScene
{
public:
	TMSelectServerScene();
	~TMSelectServerScene();

	int InitializeScene() override;
	int OnControlEvent(unsigned int idwControlID, unsigned int idwEvent) override;
	int OnCharEvent(char iCharCode, int lParam) override;
	int OnPacketEvent(unsigned int dwCode, char* buf) override;
	int FrameMove(unsigned int dwServerTime) override;

	void SetAlphaServer(unsigned int dwStartTime, unsigned int dwServerTime, unsigned int dwTerm, int bFade);
	void SetAlphaLogin(unsigned int dwStartTime, unsigned int dwServerTime, unsigned int dwTerm, int bFade);
	void InitializeUI();

private:
	// Helpers extracted from TMSelectServerScene::OnControlEvent.
	ExtractedFlow OnServerGroupList(unsigned int idwEvent, int nMaxGroupN, int& extractedResult);
	int OnServerSelectOk(const int& nMaxGroupN);
	ExtractedFlow OnLoginOk(int& extractedResult);
	bool ExpireLoginAttempt();
	AccountLoginAttempt m_loginAttempt;
	unsigned long long m_channelStatusRevision = 0;

	// Demo scene behind the login. The human container owns the actors.
	void CreateDemoActors();
	void AdvanceDemoScene(unsigned int dwServerTime);
	const login_scene::Scene* m_pDemoScene = nullptr;
	int m_nDemoStep = 0;
	TMHuman* m_pDemoActors[login_scene::kMaximumActors]{};
	IVector2 m_vecDemoTargets[login_scene::kMaximumActors]{};

public:
	unsigned int LastSendMsgTime = 0;
	SPanel* m_pLogoPanels[2]{};
	SPanel* m_pLoginPanel = nullptr;
	SText* m_pLoginPanelText = nullptr;
	SText* m_pLoginIDText = nullptr;
	SText* m_pLoginPasswordText = nullptr;
	SText* m_pSelServerText = nullptr;
	SText* m_pSelChannelText = nullptr;
	SButton* m_pLoginBtns[3]{};
	int m_nMaxGroup = 0;
	int m_nVisibleGroupCount = 0;
	int m_nVisibleGroupSlots[10]{};
	int m_nAdmitGroup = -1;
	SPanel* m_pGroupPanel[10]{};
	SPanel* m_pGroupBlank = nullptr;
	SPanel* m_pGroupBtn = nullptr;
	TMSnow* m_pSnow = nullptr;
	SEditableText* m_pEditID = nullptr;
	SEditableText* m_pEditPW = nullptr;
	char m_cLogin = 0;
	unsigned int m_dwLoginTime = 0;
	unsigned int m_dwLastClickLoginBtnTime = 0;
	SPanel* m_pNServerSelect = nullptr;
	SListBox* m_pNServerGroupList = nullptr;
	// The 7.48 Scene2 header is assembled from three passive image panels;
	// declaring them as buttons misrepresents the control ABI and ownership.
	SPanel* m_pSelectSvPanel[3]{};
	SListBox* m_pNServerList = nullptr;
};
