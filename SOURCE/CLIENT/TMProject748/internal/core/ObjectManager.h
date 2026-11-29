#pragma once

#include "Structures.h"
#include "Basedef.h"
#include "../application/ports/PacketView.h"
#include "../application/RetiredScenes.h"
#include "../application/FieldActionPending.h"


class TreeNode;
class TMFieldScene;
class TMScene;
class TMObject;
class TMCamera;
class TMHuman;
class TMItem;

constexpr int MAX_RESOURCE_LIST = 2560;

class ObjectManager
{
public:
	enum class TM_GAME_STATE
	{
		TM_NONE_STATE = -1,
		TM_FIELD_STATE = 0,
		TM_TEST2_STATE = 1,
		TM_SEA_STATE = 2,
		TM_LOGIN_STATE = 3,
		TM_CREATEID_STATE = 4,
		TM_SELECTCHAR_STATE = 5,
		TM_CREATECHAR_STATE = 6,
		TM_SELECTSERVER_STATE = 7,
		TM_DEMO_STATE = 8,
		TM_FIELD2_STATE = 9,
	};

	ObjectManager();
	virtual ~ObjectManager();
	int SelectedCharFaceIndex() const;

	virtual void Finalize();
	virtual void OnPacketEvent(unsigned int dwCode, char* buf);
	// Emprestimo sincrono do frame validado pelo transporte. O armazenamento
	// deve ser gravavel: callbacks legados podem normaliza-lo. Nao reter a view.
	// Nao virtual para preservar os slots existentes; delega ao virtual legado.
	void OnPacketView(const PacketView& packet);
	virtual void OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY);
	virtual void OnKeyDownEvent(unsigned int nKeyCode);
	virtual void OnKeyUpEvent(unsigned int nKeyCode);
	virtual void OnCharEvent(char nCharCode, int lParam);
	virtual void OnChangeIME();
	virtual void OnIMEEvent(char* ipComposeString);
	virtual void OnDataEvent(unsigned int wParam, int lParam);
	virtual void FrameMove(unsigned int dwServerTime);
	virtual void EffectFrameMove(TreeNode* pNode, unsigned int dwServerTime);
	virtual TMScene* GetNodeByID(unsigned int dwID);
	virtual TMHuman* GetHumanByID(unsigned int dwID);
	virtual TMItem* GetItemByID(unsigned int dwID);
	virtual void RestoreDeviceObjects();
	virtual void InvalidateDeviceObjects();
	virtual void RenderControl();
	virtual void RenderObject();
	virtual void RenderTargetObject(float fHeight);
	virtual void SetCurrentState(TM_GAME_STATE ieNewState);
	virtual void SetCurrentScene(TMScene* pScene);
	virtual TMScene* GetCurrentScene();

private:
	// Trata o unico packet que atualiza o inventario antes do percurso da arvore.
	// Retorna true quando a cena de selecao consumiu o evento.
	bool HandleSelectCharacterItem(char* buf);

	public:
	void DeleteObject(TreeNode* pNode);
	void DeleteObject(unsigned int dwID);

	virtual void DisconnectEffectFromMob(TMHuman* pMob);
	virtual int InitResourceList();
	virtual void InitAniSoundTable();
 
	virtual TMCamera* GetCamera();

	void CleanUp();

public:
	STRUCT_SELCHAR m_stSelCharData;
	STRUCT_ITEM m_stItemCargo[128];
	STRUCT_MOB m_stMobData;
	int m_nFakeExp;
	int m_nAuto;
	int m_nCargoCoin;
	int m_RMBCount;
	int m_RMBShopOpen;
	unsigned int m_dwCharID;
	MSG_Trade m_stTrade;
	MSG_CombineItem m_stCombineItem;
	// Each stock 7.48 artisan owns an independent request buffer. Sharing one
	// buffer lets stale CarryPos entries leak between panels and changes opcodes.
	MSG_CombineItem m_stCombineItem2;
	MSG_CombineItem m_stCombineItem3;
	MSG_CombineItem m_stCombineItem4;
	MSG_CombineItem m_stCombineItem5;
	MSG_CombineItem m_stCombineItem6;
	field_action::Pending m_compositionReply;
	field_action::Pending m_gambleReply;
	char m_cCharacterSlot;
	char m_cSelectShortSkill;
	char m_cShortSkill[20];
	int m_nTax;
	unsigned __int16 m_usWarGuild;
	unsigned __int16 m_usAllyGuild;
	char m_cAvatar[4];
	char m_strGuildName[4][12];
	ResourceDef m_ResourceList[MAX_RESOURCE_LIST];
	TMObject* m_pTargetObject;
	int m_nServerGroupIndex;
	int m_nServerIndex;
	char m_szAccountName[16];
	// Plain login as typed, for display only (Premium Nell header).
	// m_szAccountName holds the transformed legacy account proof.
	char m_szAccountDisplay[16]{};
	char m_szGuildName[12];
	char m_strErrorMessage[256];
	TreeNode* m_pRoot;
	TM_GAME_STATE m_eCurrentState;
	TMCamera* m_pCamera;
	TMScene* m_pPreviousScene;
	int m_bCleanUp;
	int m_bBilling;
	stMemo m_stMemo[100];
	int m_bVisualControl;
	int m_bTvControl;
	stPlayTime m_stPlayTime[64];
	int m_bPlayTime;
	// Scenes replaced before m_pPreviousScene was deleted (C-13).
	RetiredScenes<TMScene> m_retiredScenes;

};
