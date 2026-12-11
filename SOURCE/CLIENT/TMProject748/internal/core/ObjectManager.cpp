#include "pch.h"
#include "TreeCleanup.h"
#include "ObjectManager.h"
#include "WYD748Assets.h"
#include "../application/AssetLoadValidation.h"
#include "../application/ActorLifetime.h"
#include "../game/entities/HumanPacketPolicy.h"
#include "../wire/ReceivedPacketDispatch.h"
#include "../application/ApplyCargoSlot.h"
#include "../platform/diagnostics/ClientDiagnostics.h"
#include "TMLog.h"
#include "TMGlobal.h"
#include "TMCamera.h"
#include "TMFieldScene.h"
#include "TMSelectCharScene.h"
#include "TMSelectServerScene.h"
#include "TMScene.h"
#include "TMLight.h"
#include "GeomObject.h"
#include "SControlContainer.h"
#include "SControl.h"
#include "TMObject.h"
#include "TMEffectBillBoard2.h"
#include "TMMesh.h"
#include "TMItem.h"

ObjectManager::ObjectManager()
	: m_nCargoCoin{}, m_dwCharID{}, m_stTrade{}, m_stCombineItem{}, m_stCombineItem2{},
	m_stCombineItem3{}, m_stCombineItem4{}, m_stCombineItem5{}, m_stCombineItem6{},
	m_usWarGuild{}, m_usAllyGuild{}, m_szAccountName{}, m_stMemo{}
{
	m_pRoot = nullptr;
	m_pCamera = nullptr;
	m_pPreviousScene = nullptr;

	g_pApp->SetObjectManager(this);

	InitAniSoundTable();
 

	m_pTargetObject = nullptr;

	m_pRoot = new TreeNode(0);
	m_pCamera = new TMCamera();

	m_pRoot->AddChild(m_pCamera);
	g_pCurrentScene = nullptr;

	m_eCurrentState = TM_GAME_STATE::TM_NONE_STATE;
	m_nServerGroupIndex = -1;
	m_nServerIndex = -1;
	m_bBilling = 0;
	m_nTax = 0;
	m_nFakeExp = 0;
	m_cCharacterSlot = -1;
	m_cSelectShortSkill = 0;

	memset(&m_stSelCharData, 0, sizeof(m_stSelCharData));
	memset(m_stItemCargo, 0, sizeof(m_stItemCargo));
	memset(&m_stMobData, 0, sizeof(m_stMobData));
	// Wide counters are initialized independently because they deliberately do
	// not participate in STRUCT_MOB's legacy memset/copy ABI.
	m_stMobData.CurrentScore.StatusPts = 0;
	m_stMobData.CurrentScore.MasterPts = 0;
	m_stMobData.CurrentScore.SkillPts = 0;
	memset(m_strGuildName, 0, sizeof(m_strGuildName));

	for (int i = 0; i < 20; ++i)
		m_cShortSkill[i] = -1;

	m_bCleanUp = 0;
	m_bTvControl = 0;
}

ObjectManager::~ObjectManager()
{
	// The root owns every scene. Clear the borrowed scene before destruction.
	m_retiredScenes.Forget();
	m_pPreviousScene = nullptr;
	g_pCurrentScene = nullptr;
	SAFE_DELETE(m_pRoot);
}

int ObjectManager::SelectedCharFaceIndex() const
{
	const int slot = m_cCharacterSlot;
	return selection_slot::IsValid(slot) ? m_stSelCharData.Equip[slot][0].sIndex : m_stMobData.Equip[0].sIndex;
}

void ObjectManager::OnPacketView(const PacketView& packet)
{
	// Validate receive contracts while the frame length is still available.
	// Keep the legacy path, including early consumption of MSG_SendItem.
	// Local events without frames still enter directly through OnPacketEvent.
	received_packet::Dispatch(packet, [this](const PacketView& frame)
	{
		// ReadPacketView borrows CPSock's writable buffer. Do not copy it:
		// handler normalization must update that same storage.
		OnPacketEvent(frame.opcode, const_cast<char*>(frame.data));
	});
}

bool ObjectManager::HandleSelectCharacterItem(char* buf)
{
	if (g_pCurrentScene == nullptr ||
		g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_SELCHAR ||
		buf == nullptr)
		return false;

	// CPSock already framed the buffer. Preserve the historical dispatch order:
	// consume MSG_SendItem here without dispatching to the scene's children.
	MSG_SendItem* message = reinterpret_cast<MSG_SendItem*>(buf);
	if (message->Header.Type != MSG_SendItem_Opcode)
		return false;

	if (message->DestType == 2)
		ApplyCargoSlot(m_stItemCargo, message->DestPos, message->Item);

	// Consume even invalid destinations: do not forward this packet to the
	// selection's children or permit a second update attempt.
	return true;
}

void ObjectManager::OnPacketEvent(unsigned int dwCode, char* buf)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;
	
	if (g_pCurrentScene != nullptr)
	{
		if (HandleSelectCharacterItem(buf))
			return;

		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnPacketEvent(dwCode, buf) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;

	if (g_pCurrentScene != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnMouseEvent(dwFlags, wParam, nX, nY) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::OnKeyDownEvent(unsigned int nKeyCode)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;

	if (g_pCurrentScene != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnKeyDownEvent(nKeyCode) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::OnKeyUpEvent(unsigned int nKeyCode)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;

	if (g_pCurrentScene != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnKeyUpEvent(nKeyCode) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::OnCharEvent(char nCharCode, int lParam)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;

	if (g_pCurrentScene != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnCharEvent(nCharCode, lParam) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::OnChangeIME()
{
	if (g_pCurrentScene != nullptr)
	{
		if (g_pCurrentScene->OnChangeIME())
		{
			g_pApp->GetEventTranslator()->SetIMEAlphaNumeric();
		}
	}
}

void ObjectManager::OnIMEEvent(char* ipComposeString)
{
	if (g_pCurrentScene != nullptr)
		g_pCurrentScene->OnIMEEvent(ipComposeString);
}

void ObjectManager::OnDataEvent(unsigned int wParam, int lParam)
{
	TreeNode* pCurrentNode = g_pCurrentScene;
	TreeNode* pRootNode = g_pCurrentScene;

	if (g_pCurrentScene != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				if (pCurrentNode->OnDataEvent(wParam, lParam) == 1)
					break;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}
}

void ObjectManager::FrameMove(unsigned int dwServerTime)
{
	TMLight::BeginFrame();
	TMScene* const pRootNode = g_pCurrentScene;
	if (pRootNode != nullptr)
	{
		g_objectnumber = 0;
		TreeNode* pCurrentNode = pRootNode;

		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				int res = pCurrentNode->FrameMove(dwServerTime);
				++g_objectnumber;

				// A callback can retire the tree or leave no active scene.
				if (g_pCurrentScene != pRootNode)
					break;

				if (res != 0 && pCurrentNode->m_pDown != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}
			else
				m_bCleanUp = 1;		

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);

		if (g_pCurrentScene == pRootNode && g_pDevice->m_bShowEffects)
			CountActiveEffects(pRootNode->m_pEffectContainer);

		if (g_nUpdateGuildName >= 0)
			--g_nUpdateGuildName;
	}
}

void ObjectManager::CountActiveEffects(TreeNode* pNode)
{
	g_effectnumber = 0;
	TreeNode* pCurrentNode = pNode;

	if (pNode != nullptr)
	{
		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				++g_effectnumber;

				if (pCurrentNode->m_pDown != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}
			
			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pNode && pCurrentNode != nullptr);
	}
}

namespace
{
	TreeNode* FindLiveNode(TreeNode* root, unsigned int id)
	{
		if (id == 0)
			return nullptr;

		TreeNode* node = root;
		while (node)
		{
			if (!node->m_cDeleted)
			{
				if (node->m_dwID == id)
					return node;
				if (node->m_pDown)
				{
					node = node->m_pDown;
					continue;
				}
			}

			while (node && node != root && !node->m_pNextLink)
				node = node->m_pTop;
			if (!node || node == root)
				break;
			node = node->m_pNextLink;
		}
		return nullptr;
	}
}

TreeNode* ObjectManager::GetNodeByID(unsigned int dwID)
{
	return FindLiveNode(g_pCurrentScene, dwID);
}

TMHuman* ObjectManager::GetHumanByID(unsigned int dwID)
{
	if (!g_pCurrentScene)
		return nullptr;
	return static_cast<TMHuman*>(FindLiveNode(g_pCurrentScene->m_pHumanContainer, dwID));
}

TMItem* ObjectManager::GetItemByID(unsigned int dwID)
{
	if (!g_pCurrentScene)
		return nullptr;
	return static_cast<TMItem*>(FindLiveNode(g_pCurrentScene->m_pItemContainer, dwID));
}

void ObjectManager::RenderControl()
{
	if (g_pCurrentScene != nullptr && g_pCurrentScene->m_pControlContainer != nullptr)
	{
		g_pDevice->SetMatrixForUI();

		stGeomList* pList = g_pCurrentScene->m_pControlContainer->m_pDrawControl;

		for (int i = 0; i < MAX_DRAW_CONTROL; ++i)
		{
			if (pList[i].pHeadGeom == nullptr)
				continue;

			GeomControl* pControl = pList[i].pHeadGeom;
			GeomControl* pNext = pControl->m_pNextGeom;

			while (pControl != nullptr)
			{
				g_pDevice->RenderGeomControl(pControl);

				pNext = pControl->m_pNextGeom;
				pControl->m_pNextGeom = nullptr;
				pControl = pNext;
			}

			pList[i].pHeadGeom = nullptr;
			pList[i].pTailGeom = nullptr;
		}
	}
}

void ObjectManager::RenderObject()
{
	if (g_pCurrentScene != nullptr)
	{
		TreeNode* pCurrentNode = g_pCurrentScene;
		TreeNode* pRootNode = pCurrentNode;

		do
		{
			if (!pCurrentNode->m_cDeleted)
			{
				int ret = pCurrentNode->Render();

				if (ret != 0 && pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}
			}			

			do
			{
				if (pCurrentNode->m_pNextLink != nullptr)
				{
					pCurrentNode = pCurrentNode->m_pNextLink;
					break;
				}

				pCurrentNode = pCurrentNode->m_pTop;
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
	}	
}

void ObjectManager::SetCurrentState(TM_GAME_STATE ieNewState)
{
	const TM_GAME_STATE previousState = m_eCurrentState;
	const bool forcedFieldReload = ieNewState == TM_GAME_STATE::TM_FIELD2_STATE;

	if (ieNewState == TM_GAME_STATE::TM_FIELD2_STATE)
	{
		// Native 7.48 maps the synthetic state 9 to field state 0 before scene
		// creation, while bypassing the equality guard to force a fresh FieldScene.
		m_eCurrentState = TM_GAME_STATE::TM_FIELD_STATE;
	}
	else
	{
		if (m_eCurrentState == ieNewState)
			return;

		m_eCurrentState = ieNewState;
	}

	WYD748_DiagnosticsLog(
		"STATE transition previous=%d requested=%d effective=%d forced=%d\r\n",
		static_cast<int>(previousState),
		static_cast<int>(ieNewState),
		static_cast<int>(m_eCurrentState),
		forcedFieldReload ? 1 : 0);

	m_pCamera->InitCamera();
	TMScene* pScene = nullptr;

	switch (m_eCurrentState)
	{
	case TM_GAME_STATE::TM_FIELD_STATE:
		pScene = new TMFieldScene();
		break;
	case TM_GAME_STATE::TM_SELECTCHAR_STATE:
		pScene = new TMSelectCharScene();
		break;
	case TM_GAME_STATE::TM_SELECTSERVER_STATE:
	{
		pScene = new TMSelectServerScene();
		TMEffectBillBoard2* pEffect2 = new TMEffectBillBoard2(93, 20000, 1000.0f, 1000.0f, 1000.0f, 0.002f, 0);
		if (pEffect2)
		{
			pEffect2->m_efAlphaType = EEFFECT_ALPHATYPE::EF_BRIGHT;
			pEffect2->m_vecPosition = TMVector3(10.0f, 10.0f, 10.0f);
			pEffect2->m_vecPosition.y += 0.1f;
			pScene->m_pEffectContainer->AddChild(pEffect2);
		}
	}
	break;
	}

	if (pScene != nullptr)
	{
		SetCurrentScene(pScene);
		g_pCursor->SetStyle(ECursorStyle::TMC_CURSOR_HAND);

		if (!pScene->InitializeScene())
		{
			// The previous scene is already scheduled for deletion. Do not
			// publish a failed scene to the deferred window-close handler.
			if (g_pCurrentScene == pScene)
				g_pCurrentScene = nullptr;
			SAFE_DELETE(pScene);
			MessageBox(g_pApp->m_hWnd, "Initialize Scene Fail.", "Error", MB_SYSTEMMODAL);
			PostMessage(g_pApp->m_hWnd, 16, 0, 0);
			return;
		}

		m_pRoot->AddChild(pScene);
	}
	else
	{
		MessageBox(g_pApp->m_hWnd, "Create Scene Fail.", "Error", MB_SYSTEMMODAL);
		PostMessage(g_pApp->m_hWnd, 16, 0, 0);
	}
}

void ObjectManager::SetCurrentScene(TMScene* pScene)
{
	// A replaced scene will not render again. Detach its borrowed geometry
	// before any derived destructor can destroy the controls that own it.
	if (g_pCurrentScene && g_pCurrentScene->m_pControlContainer)
		g_pCurrentScene->m_pControlContainer->DiscardFrameReferences();

	// C-13: a second transition before CleanUp keeps the older replaced scene
	// for deletion instead of overwriting its only reference.
	m_retiredScenes.Retire(m_pPreviousScene);
	m_pPreviousScene = g_pCurrentScene;
	g_pCurrentScene = pScene;

	WYD748_DiagnosticsLog(
		"SCENE transition previous=%d current=%d state=%d\r\n",
		m_pPreviousScene ? static_cast<int>(m_pPreviousScene->GetSceneType()) : -1,
		g_pCurrentScene ? static_cast<int>(g_pCurrentScene->GetSceneType()) : -1,
		static_cast<int>(m_eCurrentState));

	if (m_pPreviousScene != nullptr)
	{
		m_pPreviousScene->m_cDeleted = 1;
		auto* previousMessage = m_pPreviousScene->m_pMessagePanel;
		auto* currentMessage = pScene ? pScene->m_pMessagePanel : nullptr;
		if (previousMessage && currentMessage && previousMessage->m_pText && currentMessage->m_pText)
		{
			currentMessage->m_pText->SetText(previousMessage->m_pText->GetText(), 0);
			currentMessage->m_bVisible = previousMessage->m_bVisible;
			currentMessage->m_dwOldServerTime = previousMessage->m_dwOldServerTime;
			currentMessage->m_dwLifeTime = previousMessage->m_dwLifeTime + 6000;
		}

		DeleteObject(m_pPreviousScene);
	}
}

TMScene* ObjectManager::GetCurrentScene()
{
	return g_pCurrentScene;
}

void ObjectManager::DeleteObject(TreeNode* pNode)
{
	if (pNode == nullptr)
		return;

	if (g_pCurrentScene && g_pCurrentScene->m_pHumanContainer &&
		pNode->m_pTop == g_pCurrentScene->m_pHumanContainer)
	{
		if (auto* human = dynamic_cast<TMHuman*>(pNode))
			actor_lifetime::ClearPendingEffectTargets(human, g_pCurrentScene->m_pHumanContainer);
	}

	pNode->m_cDeleted = 1;
	m_bCleanUp = 1;

	if (g_pCurrentScene)
	{
		if (auto* owner = dynamic_cast<TMObject*>(pNode))
			g_pCurrentScene->DeleteOwner(owner);
	}
}

void ObjectManager::DeleteObject(unsigned int dwID)
{
	TreeNode* pNode = GetNodeByID(dwID);
	DeleteObject(pNode);
}

void ObjectManager::DisconnectEffectFromMob(TMHuman* pMob)
{
	if (pMob == nullptr || pMob->m_pParentScene == nullptr)
		return;

	actor_lifetime::ClearPendingEffectTargets(pMob, pMob->m_pParentScene->m_pHumanContainer);

	if (pMob->m_pParentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
	{
		TreeNode* pCurrentNode = pMob->m_pParentScene->m_pEffectContainer;
		TreeNode* pRootNode = pCurrentNode;

		if (pCurrentNode != nullptr)
		{
			do
			{
				if (pCurrentNode->m_pOwner == pMob)
					pCurrentNode->m_pOwner = nullptr;

				if (pCurrentNode->m_pDown)
				{
					pCurrentNode = pCurrentNode->m_pDown;
					continue;
				}

				do
				{
					if (pCurrentNode->m_pNextLink != nullptr)
					{
						pCurrentNode = pCurrentNode->m_pNextLink;
						break;
					}

					pCurrentNode = pCurrentNode->m_pTop;
				} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
			} while (pCurrentNode != pRootNode && pCurrentNode != nullptr);
		}
	}
}

void ObjectManager::InitAniSoundTable()
{
	FILE* fp = nullptr;
	fopen_s(&fp, "AniSound4.txt", "rt");

	if (fp == nullptr)
		return;
	
	const auto readRecord = [&](char (&line)[512]) {
		asset_load::LineResult result;
		do { result = asset_load::ReadLine(fp, line); } while (result == asset_load::LineResult::Blank);
		return result;
	};
	// Stage the complete table: malformed files never partially overwrite globals.
	stAniSoundTable table[MAX_ANI_TYPE]{};
	stAniSoundTable2 extended[4][2]{};
	bool loaded[MAX_ANI_TYPE]{};
	for (int ObjType = 0; ObjType < MAX_ANI_TYPE; ++ObjType)
	{
		char line[512]{};
		std::string label;
		int header[1]{};
		const auto result = readRecord(line);
		if (result == asset_load::LineResult::End) break;
		if (result != asset_load::LineResult::Record || !asset_load::ParseNamedIntegers(line, label, header, 128) ||
			header[0] < 0 || header[0] >= MAX_ANI_TYPE || loaded[header[0]])
		{ fclose(fp); return; }
		const int nObjType = header[0];
		loaded[nObjType] = true;

		if (nObjType < 2)
		{
			for (int i = 0; i < MAX_ANI_MOTION; ++i)
			{
				int values[9]{};
				if (readRecord(line) != asset_load::LineResult::Record || !asset_load::ParseNamedIntegers(line, label, values, 128))
				{ fclose(fp); return; }
				for (int variant = 0; variant < 4; ++variant)
				{
					extended[variant][nObjType].dwAniTable[i] = values[2 * variant];
					extended[variant][nObjType].dwSpeed[i] = values[2 * variant + 1];
				}
				table[nObjType].dwSoundTable[i] = values[8];
				table[nObjType].dwAniTable[i] = extended[0][nObjType].dwAniTable[i];
				table[nObjType].dwSpeed[i] = extended[0][nObjType].dwSpeed[i];
			}
		}
		else
		{
			for (int j = 0; j < MAX_ANI_MOTION; ++j)
			{
				int values[3]{};
				if (readRecord(line) != asset_load::LineResult::Record || !asset_load::ParseNamedIntegers(line, label, values, 128))
				{ fclose(fp); return; }
				table[nObjType].dwAniTable[j] = values[0];
				table[nObjType].dwSpeed[j] = values[1];
				table[nObjType].dwSoundTable[j] = values[2];
			}			
		}
	}

	fclose(fp);
	memcpy(g_MobAniTable, table, sizeof(table));
	memcpy(g_MobAniTableEx, extended, sizeof(extended));
}

 

TMCamera* ObjectManager::GetCamera()
{
	return m_pCamera;
}

void ObjectManager::CleanUp()
{
	if (g_pCurrentScene != nullptr)
	{
		// A destructor may retire an already visited peer. Keep that cleanup scheduled.
		m_bCleanUp = 0;
		tree_cleanup::Sweep(static_cast<TreeNode*>(g_pCurrentScene),
			[] { return TreeNode::DestructionCount(); },
			[](TreeNode* node) { delete node; });

		// The manager alone owns retirement and cleanup of replaced scenes.
		std::vector<TMScene*> retired = m_retiredScenes.TakeAll();
		TMScene* pPreviousScene = m_pPreviousScene;
		m_pPreviousScene = nullptr;
		SAFE_DELETE(pPreviousScene);
		for (TMScene* pRetiredScene : retired)
			delete pRetiredScene;
	}
}
