#include "pch.h"
#include "CameraZoom.h"
#include "GroundNeighborPolicy.h"
#include "SControlContainer.h"
#include "SGrid.h"
#include "UIBinary.h"
#include "TMGround.h"
#include "TMSky.h"
#include "TMSun.h"
#include "TMLight.h"
#include "TMObject.h"
#include "TMCamera.h"
#include "TMObjectContainer.h"
#include "TMItem.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "TMScene.h"
#include "TMFieldScene.h"
#include "TMEffectFirework.h"
#include "TMSnow.h"
#include "TMRain.h"
#include "WYD748Assets.h"
#include "UiLayout.h"
#include "../../application/SceneSafetyPolicy.h"


namespace
{
	constexpr size_t kIndexedMessageCapacity = MAX_STRING_LENGTH;
	constexpr size_t kIndexedParameterCount = 6;
	constexpr size_t kIndexedParameterCapacity = sizeof(MSG_MessageChat::String) - 3;

	bool DecodeIndexedMessage(const MSG_STANDARD* pStd, const MSG_MessageChat*& pMessage,
		std::int16_t& relativeIndex, int& tableIndex)
	{
		if (!pStd || pStd->Size != sizeof(MSG_MessageChat))
			return false;

		pMessage = reinterpret_cast<const MSG_MessageChat*>(pStd);
		if (pMessage->String[0] != '\0')
			return false;

		// The extension keeps the legacy TMProject signed relative index, but
		// avoids the old unaligned short dereference on packet memory.
		std::memcpy(&relativeIndex, &pMessage->String[2], sizeof(relativeIndex));
		tableIndex = static_cast<int>(relativeIndex) + 1000;
		return true;
	}

	bool CopyIndexedTemplate(int tableIndex, char* output, size_t outputCapacity)
	{
		if (!output || outputCapacity == 0 || tableIndex < 0 || tableIndex >= MAX_STRING)
			return false;

		const char* source = g_pMessageStringTable[tableIndex];
		size_t length = 0;
		while (length + 1 < outputCapacity && length < MAX_STRING_LENGTH - 1 && source[length] != '\0')
			++length;

		if (length == 0)
			return false;

		std::memcpy(output, source, length);
		output[length] = '\0';
		return true;
	}

	void CopyRelativeIndexFallback(std::int16_t relativeIndex, char* output, size_t outputCapacity)
	{
		if (!output || outputCapacity == 0)
			return;

		sprintf_s(output, outputCapacity, "%d", static_cast<int>(relativeIndex));
	}

	size_t ParseIndexedParameters(const MSG_MessageChat* pMessage,
		char parameters[kIndexedParameterCount][kIndexedParameterCapacity])
	{
		std::memset(parameters, 0, kIndexedParameterCount * kIndexedParameterCapacity);
		size_t parameterIndex = 0;
		size_t parameterOffset = 0;
		size_t parameterCount = 1;

		for (size_t i = 4; i < sizeof(pMessage->String) && pMessage->String[i] != '\0'; ++i)
		{
			if (pMessage->String[i] == ',')
			{
				if (parameterIndex + 1 >= kIndexedParameterCount)
					break;

				++parameterIndex;
				parameterOffset = 0;
				parameterCount = parameterIndex + 1;
				continue;
			}

			if (parameterOffset + 1 < kIndexedParameterCapacity)
				parameters[parameterIndex][parameterOffset++] = pMessage->String[i];
		}

		return parameterCount;
	}

	void AppendIndexedText(char* output, size_t outputCapacity, size_t& outputOffset, const char* text)
	{
		if (!text)
			return;

		for (size_t i = 0; text[i] != '\0' && outputOffset + 1 < outputCapacity; ++i)
			output[outputOffset++] = text[i];
		output[outputOffset] = '\0';
	}

	void FormatIndexedTemplate(const char* messageTemplate,
		const char parameters[kIndexedParameterCount][kIndexedParameterCapacity],
		size_t parameterCount, char* output, size_t outputCapacity)
	{
		if (!output || outputCapacity == 0)
			return;

		output[0] = '\0';
		size_t outputOffset = 0;
		size_t parameterIndex = 0;
		for (size_t i = 0; messageTemplate && messageTemplate[i] != '\0' && outputOffset + 1 < outputCapacity; ++i)
		{
			if (messageTemplate[i] == '%' && messageTemplate[i + 1] == '%')
			{
				output[outputOffset++] = '%';
				output[outputOffset] = '\0';
				++i;
				continue;
			}

			if (messageTemplate[i] == '%' && messageTemplate[i + 1] == 's')
			{
				if (parameterIndex < parameterCount)
					AppendIndexedText(output, outputCapacity, outputOffset, parameters[parameterIndex]);
				++parameterIndex;
				++i;
				continue;
			}

			// Unsupported printf directives remain literal asset text. The packet
			// never becomes a format string, so malformed assets cannot consume
			// stack arguments or write outside the destination.
			output[outputOffset++] = messageTemplate[i];
			output[outputOffset] = '\0';
		}
	}

	// Every indexed notice closes after four seconds. The 600-second rows came
	// from the later client; here 484/485 name a Cube room and must not cover
	// the timed instance question.
	constexpr DWORD kIndexedMessageDurationMs = 4000;
}

TMScene::TMScene() : TreeNode(0)
{
	m_eSceneType = ESCENE_TYPE::ESCENE_NONE;
	m_pControlContainer = nullptr;
	m_pExtraContainer = nullptr;
	m_pGround = nullptr;
	m_pMouseOverHuman = nullptr;
	m_pMouseOverItem = nullptr;
	m_sPlayDemo = -1;
	m_nCurrentGroundIndex = 0;
	m_dwStartCamTime = 0;
	g_ClipFar = 70.0f;
	m_nAdjustTime = 0;
	m_dwInitTime = 0;
	m_pMyHuman = nullptr;
	m_pSky = nullptr;
	m_pSun = nullptr;
	m_pHumanContainer = nullptr;
	m_pItemContainer = nullptr;
	m_pAlphaNative = nullptr;
	m_pDescPanel = nullptr;
	m_bShowNameLabel = 0;
	m_bCriticalError = 0;
	m_bAutoRun = 0;
	m_bReverse = 0;
	TMLight::m_selectionLightCount = 0;
	m_pTextIMEDesc = 0;

	for (int nImeCount = 0; nImeCount < 10; ++nImeCount)
		m_pTextCandidate[nImeCount] = 0;

	m_pTextCompose = nullptr;
	m_pTextComposeB = nullptr;

	for (int i = 0; i < 2; ++i)
	{
		m_pGroundList[i] = 0;
		m_pObjectContainerList[i] = 0;
	}

	m_pControlContainer = new SControlContainer(this);

	m_pExtraContainer = new TreeNode(0);

	AddChild(m_pExtraContainer);

	m_pEffectContainer = new TreeNode(0);

	AddChild(m_pEffectContainer);

	m_pShadeContainer = new TreeNode(0);

	AddChild(m_pShadeContainer);

	m_pGroundObjectContainer = new TreeNode(0);

	AddChild(m_pGroundObjectContainer);

	m_pHumanContainer = new TreeNode(0);

	AddChild(m_pHumanContainer);


	// FUN_00493e70 constructs the 7.48 MessagePanel2 at 480x28.  Keep that exact
	// geometry for the shared login/notice/exit notification while the rest of the
	// HUD remains classic; the 40px branch belongs to the stock opaque composition.
	m_pMessagePanel = new SMessagePanel("Message Panel", 150.0f, 80.0f, 480.0f,
		28.0f, 2000);

	m_pMessageBox = new SMessageBox(
		"Message Box",
		0,
		(((float)g_pDevice->m_dwScreenWidth / RenderDevice::m_fUIScaleX) - 256.0f) / 2.0f,
		(((float)g_pDevice->m_dwScreenHeight / RenderDevice::m_fUIScaleY) - 152.0f) / 2.0f);

	m_pMessageBox2 = new SMessageBox(
		"Message Box",
		4,
		(((float)g_pDevice->m_dwScreenWidth / RenderDevice::m_fUIScaleX) - 256.0f) / 2.0f,
		(((float)g_pDevice->m_dwScreenHeight / RenderDevice::m_fUIScaleY) - 152.0f) / 2.0f);

	// Native candidates share one bottom row, not the later client's right column.
	const auto candidateRect = ImeCandidateLayout(
		static_cast<float>(g_pDevice->m_dwScreenWidth),
		static_cast<float>(g_pDevice->m_dwScreenHeight), RenderDevice::m_fUIScaleY);
	m_pTextCandidate[0] = new SText(-2, "", 0xFFFFFFFF,
		candidateRect.x, candidateRect.y, candidateRect.width, candidateRect.height,
		1, 0x9955AA55, 1, 0);

	m_pTextCompose = new SText(
		-2,
		"",
		0xFFFFFFFF,
		0.0f,
		((float)g_pDevice->m_dwScreenHeight / RenderDevice::m_fUIScaleY) - 36.0f,
		200.0f,
		16.0f,
		1,
		0xAA55AA55,
		1,
		0);

	m_pTextComposeB = new SText(
		-2,
		"",
		0xFFFFFF00,
		0.0f,
		((float)g_pDevice->m_dwScreenHeight / RenderDevice::m_fUIScaleY) - 36.0f,
		200.0f,
		16.0f,
		0,
		0xAA55AA55,
		1,
		0);

	m_pTextCompose->SetVisible(0);
	m_pTextComposeB->SetVisible(0);
	m_pMessagePanel->SetVisible(0, 1);
	m_pMessageBox->SetVisible(0);
	m_pMessageBox2->SetVisible(0);

	if (m_pControlContainer)
		m_pMessageBox->SetEventListener(static_cast<IEventListener*>(m_pControlContainer));
	else
		m_pMessageBox->SetEventListener(nullptr);

	// The OK-only notice dismisses locally. Control 4617 routes the confirmation.

	m_pMessageBox->m_bModal = 1;
	m_pMessageBox2->m_bModal = 1;
	m_pMessagePanel->m_bSelectEnable = 0;

	m_pControlContainer->m_pModalControl[0] = dynamic_cast<SControl*>(m_pMessageBox);
	m_pControlContainer->m_pModalControl[4] = dynamic_cast<SControl*>(m_pMessageBox2);

	m_pControlContainer->AddItem(static_cast<SControl*>(m_pMessagePanel));
	m_pControlContainer->AddItem(static_cast<SControl*>(m_pMessageBox));
	m_pControlContainer->AddItem(static_cast<SControl*>(m_pMessageBox2));

	m_pTextCandidate[0]->SetVisible(0);
	m_pControlContainer->AddItem(static_cast<SControl*>(m_pTextCandidate[0]));

	m_pControlContainer->AddItem(static_cast<SControl*>(m_pTextComposeB));
	m_pControlContainer->AddItem(static_cast<SControl*>(m_pTextCompose));

	float fHeight = ((float)g_pDevice->m_dwScreenHeight / RenderDevice::m_fUIScaleY) - 20.0f;

	m_pAlphaNative = new SText(-2, "Ch", 0xFFFFFFDD, 0.0f, fHeight, 28.0f, 16.0f, 1, 0xAA000077, 1, 0);
	m_pAlphaNative->SetVisible(0);

	m_pControlContainer->AddItem(static_cast<SControl*>(m_pAlphaNative));

	m_pTextIMEDesc = new SText(-2, "IME Desc", 0xFFFFFFDD, 30.0f, fHeight, 180.0f, 16.0f, 1, 0xAA000077, 1, 0);
	m_pTextIMEDesc->SetVisible(0);

	m_pControlContainer->AddItem(static_cast<SControl*>(m_pTextIMEDesc));

	if (g_pEventTranslator)
	{
		if (g_pEventTranslator->IsNative())
		{
			char tmp[] = "Ch";
			m_pAlphaNative->SetText(tmp, 0);
			
			char szDesc[256]{};

			ImmGetDescriptionA(GetKeyboardLayout(0), szDesc, sizeof(szDesc));

			m_pTextIMEDesc->SetText(szDesc, 0);
			m_pTextIMEDesc->SetSize((float)(8 * strlen(szDesc)) + 16.0f, 16.0f);
		}
		else
		{
			char tmp[] = "En";
			m_pAlphaNative->SetText(tmp, 0);
		}
	}

	memset(m_HeightMapData, 0, sizeof(m_HeightMapData));
	memset(m_GateMapData, 0, sizeof(m_GateMapData));

	BASE_ApplyAttribute((char*)m_HeightMapData, 256);

	for (int i = 0; i < 32; ++i)
		m_TargetAffect[i] = 0;
}

TMScene::~TMScene()
{
	ClearFieldCache();
	g_pTimerManager->m_dwDelayTime = 20000;

	unsigned int dwServerTime = g_pTimerManager->GetServerTime();

	g_pObjectManager->CountActiveEffects(m_pEffectContainer);

	SAFE_DELETE(m_pHumanContainer);

	SAFE_DELETE(m_pItemContainer);

	SAFE_DELETE(m_pControlContainer);

	// The owner sweeps and retires scenes. Reentry here traverses a scene
	// whose derived destructor and containers have already been destroyed.

	m_pGround = nullptr;


	g_pTimerManager->m_dwDelayTime = 0;
}

int TMScene::InitializeScene()
{
	SetFocus(g_pApp->m_hWnd);
	return 1;
}

int TMScene::OnPacketEvent(unsigned int dwCode, char* pSBuffer)
{
	if (g_pCurrentScene != this)
		return 0;

	auto pStd = reinterpret_cast<MSG_STANDARD*>(pSBuffer);

	if (!pStd)
	{
		// The quit countdown belongs to the connection that just closed.
		g_dwStartQuitGameTime = 0;
		if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		{
			auto* field = static_cast<TMFieldScene*>(this);
			if (field->OnChannelTransferDisconnect())
				return 1;
		}

		if (m_pMessagePanel && !m_pMessagePanel->IsVisible())
		{
			m_pMessagePanel->SetMessage(g_pMessageStringTable[13], 4000u);
			m_pMessagePanel->SetVisible(1, 1);
		}

		g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTSERVER_STATE);

		return 1;
	}

	if (pStd->Size < sizeof(MSG_STANDARD))
		return 1;

	if (pStd->Type == MSG_BillingNotice_Opcode)
	{
		if (pStd->Size != sizeof(MSG_BillingNotice))
			return 1;

		g_pObjectManager->m_bBilling = 1;
		if (m_pMessageBox)
		{
			m_pMessageBox->SetMessage(g_pMessageStringTable[132], B_CREATE_ID, nullptr);
			m_pMessageBox->SetVisible(1);
		}
		return 1;
	}

	if (!pStd->ID && (pStd->Type == MSG_MessagePanel_Opcode ||
		pStd->Type == MSG_LegacySceneMessage102_Opcode || pStd->Type == MSG_LegacySceneMessage104_Opcode ||
		pStd->Type == MSG_MessageIndexed_Opcode || pStd->Type == MSG_MessageParameterized_Opcode))
	{
		return OnMessagePanelPacket(pStd);
	}
	if (pStd->Type == MSG_MessageShout_Opcode)
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = OnShoutMessage(pStd, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}
	if (m_pControlContainer && m_pControlContainer->OnPacketEvent(dwCode, pSBuffer) == 1)
		return 1;

	TreeNode::OnPacketEvent(dwCode, pSBuffer);
	return 0;
}

// Extracted from TMScene::OnPacketEvent; behavior is unchanged.
int TMScene::OnMessagePanelPacket(MSG_STANDARD*& pStd)
{
	if (pStd->Type != MSG_MessagePanel_Opcode)
	{
		return OnIndexedSceneMessage(pStd);
	}

	if (pStd->Size != sizeof(MSG_MessagePanel))
		return 1;

	auto pMsgPanel = reinterpret_cast<MSG_MessagePanel*>(pStd);
	if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
	{
		const auto rejection = field_action_notice::ReadRejection(*pMsgPanel);
		if (rejection != field_action_notice::Rejection::None)
			static_cast<TMFieldScene*>(this)->OnFieldActionRejected(rejection);
	}

	// The 7.48 message-panel payload is 96 bytes (108 including Header).
	// The imported newer client used a 128-byte body and wrote past the
	// canonical packet, corrupting the next receive-buffer frame.
	pMsgPanel->String[sizeof(pMsgPanel->String) - 1] = 0;
	nightmare_clock::Time nightmareTime{};

	if (m_eSceneType == ESCENE_TYPE::ESCENE_SELCHAR && pMsgPanel->String[0] == '^')
	{
		char szMsg[128]{ 0 };
		sprintf_s(szMsg, "%s", &pMsgPanel->String[1]);

		m_pMessageBox2->SetMessage(szMsg, 0, nullptr);
		m_pMessageBox2->SetVisible(1);
	}
	else if (pMsgPanel->String[0] == '^')
	{
		char szMsg[128]{ 0 };
		sprintf_s(szMsg, "%s", &pMsgPanel->String[1]);

		m_pMessagePanel->SetMessage(szMsg, 7000);
		m_pMessagePanel->SetVisible(1, 1);
	}
	else if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD &&
		pMsgPanel->String[0] == '!' && pMsgPanel->String[1] == '#')
	{
		for (int i = 2; i <= 6; ++i)
		{
			if (pMsgPanel->String[i] < '0' || pMsgPanel->String[i] > '9')
				pMsgPanel->String[i] = '0';
		}

		TMFieldScene* pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
		pFScene->m_nYear = static_cast<unsigned short>(pMsgPanel->String[3] - 48)
			+ 10 * static_cast<unsigned short>(pMsgPanel->String[2] - 48);
		pFScene->m_nDays = static_cast<unsigned short>(pMsgPanel->String[6] - 48)
			+ 10 * static_cast<unsigned short>(pMsgPanel->String[5] - 48)
			+ 100 * static_cast<unsigned short>(pMsgPanel->String[4] - 48);

		return 1;
	}
	else if (pMsgPanel->String[1] == '!' && pMsgPanel->String[2] == '!' && pMsgPanel->String[3] == '!')
	{
		int extractedResult{};
		const ExtractedFlow extractedFlow = ShowFireworkMessage(pMsgPanel, extractedResult);
		if (extractedFlow == ExtractedFlow::Return)
			return extractedResult;
	}
	else if (pMsgPanel->String[1] == '!' && pMsgPanel->String[2] == '!' && pMsgPanel->String[3] == '#')
	{
		if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && pMsgPanel->String[4] == 'E')
		{
			auto pKilled = static_cast<TMHuman*>(g_pObjectManager->GetHumanByID(static_cast<TMFieldScene*>(g_pCurrentScene)->m_dwKhepraID));

			if (pKilled)
			{
				pKilled->m_stScore.CurHP = 0;
				pKilled->Die();
			}

			static_cast<TMFieldScene*>(g_pCurrentScene)->m_dwKhepraID = 0;

			for (int iSt = 0; iSt < 5; ++iSt)
				pMsgPanel->String[iSt] = '_';
		}
	}
	else if (nightmare_clock::Parse(pMsgPanel->String, nightmareTime))
	{
		if (g_pCurrentScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
		{
			TMFieldScene* pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
			pFScene->m_nightmareReplySeconds = nightmareTime.hour * 3600u +
				nightmareTime.minute * 60u + nightmareTime.second;
			pFScene->m_nightmareReplyTime = timeGetTime();
			pFScene->m_nightmareDisplayedSecond.reset();
		}
		return 1;
	}
	else if (pMsgPanel->String[0] == '2' && pMsgPanel->String[1] == '0' && pMsgPanel->String[2] == '0')
	{
		char Msg[128]{ 0 };
		if (m_pMyHuman)
			sprintf_s(Msg, "%s %d %d %d", pMsgPanel->String, g_pObjectManager->m_nServerIndex, static_cast<int>(m_pMyHuman->m_vecPosition.x),
				static_cast<int>(m_pMyHuman->m_vecPosition.y));
		else
			sprintf_s(Msg, "%s %d", pMsgPanel->String, g_pObjectManager->m_nServerIndex);

		m_pMessagePanel->SetMessage(Msg, 4000u);
		m_pMessagePanel->SetVisible(1, 1);
	}
	else
	{
		m_pMessagePanel->SetMessage(pMsgPanel->String, 4000u);
		m_pMessagePanel->SetVisible(1, 1);
	}

	AppendMessagePanelToChat(pMsgPanel);
	SControl* pLoginOK = m_pControlContainer
		? m_pControlContainer->FindControl(65873)
		: nullptr;
	if (pLoginOK)
		pLoginOK->SetEnable(1);
	return 1;

}

// Extracted from TMScene::OnMessagePanelPacket; behavior is unchanged.
int TMScene::OnIndexedSceneMessage(MSG_STANDARD*& pStd)
{
	// Native FUN_0055890A admits only these exact frame sizes, while
	// FUN_0049889A consumes both opcodes without reading their payload.
	// Silently consume malformed variants as well so they cannot fall
	// through to unrelated controls in this rebuilt dispatcher.
	if ((pStd->Type == MSG_LegacySceneMessage102_Opcode &&
		pStd->Size != sizeof(MSG_LegacySceneMessage102)) ||
		(pStd->Type == MSG_LegacySceneMessage104_Opcode &&
			pStd->Size != sizeof(MSG_LegacySceneMessage104)))
	{
		return 1;
	}

	if (pStd->Type == MSG_MessageIndexed_Opcode || pStd->Type == MSG_MessageParameterized_Opcode)
	{
		const MSG_MessageChat* pMessageChat = nullptr;
		std::int16_t relativeIndex = 0;
		int tableIndex = 0;
		if (DecodeIndexedMessage(pStd, pMessageChat, relativeIndex, tableIndex) && m_pMessagePanel)
		{
			char messageTemplate[kIndexedMessageCapacity]{};
			char messageText[kIndexedMessageCapacity]{};
			if (!CopyIndexedTemplate(tableIndex, messageTemplate, sizeof(messageTemplate)))
				CopyRelativeIndexFallback(relativeIndex, messageText, sizeof(messageText));
			else if (pStd->Type == MSG_MessageParameterized_Opcode)
			{
				char parameters[kIndexedParameterCount][kIndexedParameterCapacity]{};
				const size_t parameterCount = ParseIndexedParameters(pMessageChat, parameters);
				FormatIndexedTemplate(messageTemplate, parameters, parameterCount, messageText, sizeof(messageText));
			}
			else
			{
				std::memcpy(messageText, messageTemplate, sizeof(messageText));
				messageText[sizeof(messageText) - 1] = '\0';
			}

			m_pMessagePanel->SetMessage(messageText, kIndexedMessageDurationMs);
			m_pMessagePanel->SetVisible(1, 1);
		}
	}

	return 1;

}

// Extracted from TMScene::OnMessagePanelPacket; behavior is unchanged.
ExtractedFlow TMScene::ShowFireworkMessage(MSG_MessagePanel*& pMsgPanel, int& extractedResult)
{
	if (m_eSceneType != ESCENE_TYPE::ESCENE_FIELD || !m_pMyHuman)
		{ extractedResult = 1; return ExtractedFlow::Return; }

	auto pFocusedObject = static_cast<TMObject*>(m_pMyHuman);

	if ((int)pFocusedObject->m_vecPosition.x >> 7 == 31 && (int)pFocusedObject->m_vecPosition.y >> 7 == 31)
	{
		for (int nType = 0; nType < 5; ++nType)
		{
			for (int j = 0; j < 5; ++j)
			{
				auto pFireWork = new TMEffectFireWork({ (pFocusedObject->m_vecPosition.x) - 10.0f + (5.0f * nType), 7.0f, ((pFocusedObject->m_vecPosition.y - 10.0f) + 5.0f * j) + 8.0f }, nType);

				g_pCurrentScene->AddChild(pFireWork);
			}
		}
	}

	if (pFocusedObject->IsInTown() == 1 || (int)pFocusedObject->m_vecPosition.x >> 7 != 31 || (int)pFocusedObject->m_vecPosition.y >> 7 != 31)
	{
		m_pMessagePanel->SetMessage(pMsgPanel->String, 4000);
		m_pMessagePanel->SetVisible(1, 1);
	}
	return ExtractedFlow::Next;
}

// Extracted from TMScene::OnMessagePanelPacket; behavior is unchanged.
void TMScene::AppendMessagePanelToChat(MSG_MessagePanel*& pMsgPanel)
{
	// The later client also copied every panel message into its chat list
	// (65667), which FieldScene2 does not have: that copy only leaked one
	// list item per message. The channel toggles carried by short messages stay.
	if (strlen(pMsgPanel->String) > 50 || g_pCurrentScene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD)
		return;

	// The newer source rewrote the 96-byte panel text with strdef rows 446-451
	// before the toggle. In the 7.48 strdef those rows are unrelated server
	// messages, and six of the eight concatenations overflow the buffer
	// (CRT fail-fast). Nothing reads the rewritten text: apply only the toggle.
	TMFieldScene* pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	const auto toggle = channel_notice::Classify(pMsgPanel->String);
	const char on = toggle.on ? 1 : 0;
	switch (toggle.channel)
	{
	case channel_notice::Channel::Whisper:
		pFScene->SetWhisper(on);
		break;
	case channel_notice::Channel::Citizen:
		pFScene->SetPartyChat(on);
		break;
	case channel_notice::Channel::Guild:
		pFScene->SetGuildChat(on);
		break;
	case channel_notice::Channel::Kingdom:
	case channel_notice::Channel::None:
		break;
	}
}



// Extracted from TMScene::OnPacketEvent; behavior is unchanged.
ExtractedFlow TMScene::OnShoutMessage(MSG_STANDARD*& pStd, int& extractedResult)
{
	if (pStd->Size != sizeof(MSG_MessageShout))
		{ extractedResult = 1; return ExtractedFlow::Return; }

	MSG_MessageShout* pShoutMessage = reinterpret_cast<MSG_MessageShout*>(pStd);
	pShoutMessage->String[sizeof(pShoutMessage->String) - 2] = 0;
	pShoutMessage->String[sizeof(pShoutMessage->String) - 1] = 0;

	if (GetSceneType() != ESCENE_TYPE::ESCENE_FIELD)
		{ extractedResult = 1; return ExtractedFlow::Return; }

	TMFieldScene* pFScene = static_cast<TMFieldScene*>(g_pCurrentScene);
	if (!pFScene->m_pChatGeneral || !pFScene->m_pCHP || pFScene->m_pCHP->m_bSelectEnable)
	{
		unsigned int dwColor = kNativeShoutARGB;

		SListBox* pChatList = pFScene->m_pChatList;

		int nLen = strlen(pShoutMessage->String);

		if (pChatList)
		{
			SListBoxItem* ipNewItem = new SListBoxItem(pShoutMessage->String,
				dwColor,
				0.0f,
				0.0f,
				(float)nLen * 6.6999998f,
				16.0f,
				0,
				0xFFFFFF00,
				1u,
				0);

			ipNewItem->m_bBGColor = 0;
			pChatList->AddItem(ipNewItem);
		}

		g_pTimerManager->GetServerTime();
		{ extractedResult = 1; return ExtractedFlow::Return; }
	}
	else
		{ extractedResult = 1; return ExtractedFlow::Return; }
}


int TMScene::OnKeyDownEvent(unsigned int iKeyCode)
{
	if (g_pCurrentScene != this)
		return 0;

	if (m_pControlContainer && m_pControlContainer->OnKeyDownEvent(iKeyCode) == 1)
		return 1;

	TreeNode::OnKeyDownEvent(iKeyCode);
	return 0;
}

int TMScene::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (g_pCurrentScene != this)
		return 0;

	if (m_pControlContainer && m_pControlContainer->OnMouseEvent(dwFlags, wParam, nX, nY) == 1)
		return 1;

	TreeNode::OnMouseEvent(dwFlags, wParam, nX, nY);
	return 0;
}

int TMScene::OnKeyUpEvent(unsigned int iKeyCode)
{
	if (g_pCurrentScene != this)
		return 0;

	if (m_pControlContainer && m_pControlContainer->OnKeyUpEvent(iKeyCode) == 1)
		return 1;

	TreeNode::OnKeyUpEvent(iKeyCode);
	return 0;
}

int TMScene::OnCharEvent(char iCharCode, int lParam)
{
	if (g_pCurrentScene != this)
		return 0;

	if (m_pControlContainer && m_pControlContainer->OnCharEvent(iCharCode, lParam) == 1)
		return 1;
	
	return TreeNode::OnCharEvent(iCharCode, lParam);
}

int TMScene::OnIMEEvent(char* ipComposeString)
{
	if (g_pCurrentScene != this)
		return 0;

	if (m_pControlContainer && m_pControlContainer->OnIMEEvent(ipComposeString) == 1)
		return 1;
	
	return 0;
}

int TMScene::OnChangeIME()
{
	return m_pControlContainer && m_pControlContainer->OnChangeIME() == 1;
}

int TMScene::OnAccel(int nMsg)
{
	return 1;
}

int TMScene::FrameMove(unsigned int dwServerTime)
{
	if (g_pCurrentScene != this)
		return 1;

	if (m_pControlContainer)
		m_pControlContainer->FrameMove(dwServerTime);

	if (m_sPlayDemo >= 0)
		CameraAction();

	if (m_bCriticalError == 1)
		return 1;

	m_pMouseOverHuman = nullptr;
	m_pMouseOverItem = nullptr;

	auto pFocusedObject = static_cast<TMObject*>(m_pMyHuman);

	if (pFocusedObject && m_pGround)
	{
		float dX = pFocusedObject->m_vecPosition.x - m_pGround->m_vecOffset.x;
		float dY = pFocusedObject->m_vecPosition.y - m_pGround->m_vecOffset.y;

		int nShold = 14;

		if (((int)pFocusedObject->m_vecPosition.x >> 7) > 26 &&
			((int)pFocusedObject->m_vecPosition.x >> 7) < 31 &&
			((int)pFocusedObject->m_vecPosition.y >> 7) > 20 &&
			((int)pFocusedObject->m_vecPosition.y >> 7) < 25)
		{
			nShold = 20;
		}

		if (m_pGround->m_vecOffsetIndex.x == 17 && m_pGround->m_vecOffsetIndex.y == 10)
			nShold = 20;

		int prefetchDistance = nShold;
		if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD && g_pObjectManager && g_pObjectManager->m_pCamera)
		{
			const auto* camera = g_pObjectManager->m_pCamera;
			prefetchDistance = camera_zoom::GroundPrefetchDistance(nShold, camera->m_fSightLength,
				!m_pGround->m_bDungeon && !camera->m_bInWater);
		}

		// A crossed edge takes priority over corner prefetch.
		using ground_neighbor::Crossing;
		auto crossed = ground_neighbor::Crossed(dX, dY, static_cast<float>(nShold));
		// At a diagonal, use the vertical route if the horizontal edge is closed.
		if ((crossed == Crossing::Left && !m_pGround->m_pLeftGround && m_pGround->m_cLeftEnable != 1) ||
			(crossed == Crossing::Right && !m_pGround->m_pRightGround && m_pGround->m_cRightEnable != 1))
		{
			const auto vertical = ground_neighbor::Crossed(0, dY, static_cast<float>(nShold));
			if (vertical != Crossing::None)
				crossed = vertical;
		}
		if (crossed != Crossing::None)
		{
			auto cross = [&](EDirection direction, TMGround*& neighbor) {
				if (!neighbor && !GroundNewAttach(direction))
					return;
				if (!neighbor)
					return;
				m_pGround = neighbor;
				m_nCurrentGroundIndex = (m_nCurrentGroundIndex + 1) % 2;
				m_pGround->SetMiniMapData();
				RenderDevice::m_bDungeon = m_pGround->m_bDungeon;
			};
			switch (crossed)
			{
			case Crossing::Left: cross(EDirection::EDIR_LEFT, m_pGround->m_pLeftGround); break;
			case Crossing::Right: cross(EDirection::EDIR_RIGHT, m_pGround->m_pRightGround); break;
			case Crossing::Up: cross(EDirection::EDIR_UP, m_pGround->m_pUpGround); break;
			case Crossing::Down: cross(EDirection::EDIR_DOWN, m_pGround->m_pDownGround); break;
			default: break;
			}
			return 1;
		}

		ground_neighbor::Need needX;
		ground_neighbor::Need needY;
		EDirection dirX = EDirection::EDIR_LEFT;
		EDirection dirY = EDirection::EDIR_UP;
		if (dX >= 0 && dX < prefetchDistance)
			needX = ground_side::Demand(dX, m_pGround->m_pLeftGround != nullptr, m_pGround->m_cLeftEnable == 1,
				m_pGround->m_pRightGround != nullptr);
		else if (dX > 128 - prefetchDistance && dX < 128)
		{
			needX = ground_side::Demand(128 - dX, m_pGround->m_pRightGround != nullptr, m_pGround->m_cRightEnable == 1,
				m_pGround->m_pLeftGround != nullptr);
			dirX = EDirection::EDIR_RIGHT;
		}
		if (dY >= 0 && dY < prefetchDistance)
			needY = ground_side::Demand(dY, m_pGround->m_pUpGround != nullptr, m_pGround->m_cUpEnable == 1,
				m_pGround->m_pDownGround != nullptr);
		else if (dY > 128 - prefetchDistance && dY < 128)
		{
			needY = ground_side::Demand(128 - dY, m_pGround->m_pDownGround != nullptr, m_pGround->m_cDownEnable == 1,
				m_pGround->m_pUpGround != nullptr);
			dirY = EDirection::EDIR_DOWN;
		}
		if (ground_neighbor::ShouldAttach(needX, needY) && GroundNewAttach(dirX))
		{
			needX.attached = true;
			needY.attached = false;
		}
		if (ground_neighbor::ShouldAttach(needY, needX))
			GroundNewAttach(dirY);
		if (m_eSceneType == ESCENE_TYPE::ESCENE_FIELD)
			UpdateBackgroundFields();
	}

	return 1;
}

ESCENE_TYPE TMScene::GetSceneType()
{
	return m_eSceneType;
}

void TMScene::CameraAction()
{
	// An empty or unreadable camera path has no record to read; the final-pose
	// branch below indexes m_nCameraLoop - 1.
	if (m_dwStartCamTime == 0 || m_nCameraLoop < 1)
		return;

	DWORD dwTick = (g_pTimerManager->GetServerTime() - m_dwStartCamTime) + 100;

	TMCamera* pCamera = g_pObjectManager->m_pCamera;

	pCamera->m_fSightLength = 11.0f;

	for (int i = 0; i < (m_nCameraLoop - 1); ++i)
	{
		const DWORD start = m_stCameraTick[i].dwTick;
		const DWORD end = m_stCameraTick[i + 1].dwTick;
		if (end <= start || dwTick < start || dwTick >= end)
			continue;

		const float fRatio = static_cast<float>(dwTick - start) / static_cast<float>(end - start);

		auto fHorizonAngle = ((1.0f - fRatio) * m_stCameraTick[i].fHorizonAngle) + (m_stCameraTick[i + 1].fHorizonAngle * fRatio);

		pCamera->m_fHorizonAngle = fHorizonAngle;
		pCamera->m_fBackHorizonAngle = fHorizonAngle;

		auto fVerticalAngle = ((1.0f - fRatio) * m_stCameraTick[i].fVerticalAngle) + (m_stCameraTick[i + 1].fVerticalAngle * fRatio);

		pCamera->m_fVerticalAngle = fVerticalAngle;
		pCamera->m_fBackVerticalAngle = fVerticalAngle;

		TMVector3 vecLoc1{ 0.0f, 0.0f, 0.0f };
		TMVector3 vecLoc2{ 0.0f, 0.0f, 0.0f };

		if (m_stCameraTick[i].sLocal == 1 && m_pMyHuman != nullptr)
		{
			vecLoc1.x = m_pMyHuman->m_vecPosition.x;
			vecLoc1.y = m_pMyHuman->m_fHeight;
			vecLoc1.z = m_pMyHuman->m_vecPosition.y;
		}

		if (m_stCameraTick[i + 1].sLocal == 1 && m_pMyHuman != nullptr)
		{
			vecLoc2.x = m_pMyHuman->m_vecPosition.x;
			vecLoc2.y = m_pMyHuman->m_fHeight;
			vecLoc2.z = m_pMyHuman->m_vecPosition.y;
		}

		pCamera->m_cameraPos.x = ((vecLoc1.x + m_stCameraTick[i].fX) * (1.0f - fRatio))
			+ ((vecLoc2.x + m_stCameraTick[i + 1].fX) * fRatio);

		pCamera->m_cameraPos.y = ((vecLoc1.y + m_stCameraTick[i].fY) * (1.0f - fRatio))
			+ ((vecLoc2.y + m_stCameraTick[i + 1].fY) * fRatio);

		pCamera->m_cameraPos.z = ((vecLoc1.z + m_stCameraTick[i].fZ) * (1.0f - fRatio))
			+ ((vecLoc2.z + m_stCameraTick[i + 1].fZ) * fRatio);

		return;
	}

	if (m_stCameraTick[m_nCameraLoop - 1].dwTick <= dwTick)
	{
		pCamera->m_fHorizonAngle = m_stCameraTick[m_nCameraLoop - 1].fHorizonAngle;
		pCamera->m_fBackHorizonAngle = pCamera->m_fHorizonAngle;
		pCamera->m_fVerticalAngle = m_stCameraTick[m_nCameraLoop - 1].fVerticalAngle;
		pCamera->m_fBackVerticalAngle = pCamera->m_fVerticalAngle;

		TMVector3 vecLoc3{ 0.0f, 0.0f, 0.0f };

		if (m_pMyHuman && m_stCameraTick[m_nCameraLoop - 1].sLocal == 1)
		{
			vecLoc3.x = m_pMyHuman->m_vecPosition.x;
			vecLoc3.y = m_pMyHuman->m_fHeight;
			vecLoc3.z = m_pMyHuman->m_vecPosition.y;
		}

		pCamera->m_cameraPos.x = m_stCameraTick[m_nCameraLoop - 1].fX + vecLoc3.x;
		pCamera->m_cameraPos.y = m_stCameraTick[m_nCameraLoop - 1].fY + vecLoc3.y;
		pCamera->m_cameraPos.z = m_stCameraTick[m_nCameraLoop - 1].fZ + vecLoc3.z;
	}
}

void TMScene::ReadCameraPos(const char* szFileName)
{
	m_nCameraLoop = 0;

	memset(m_stCameraTick, 0, sizeof(m_stCameraTick));

	char szBinFileName[128]{};

	sprintf_s(szBinFileName, "%s.bin", szFileName);

	FILE* fpBin = nullptr;

	if (fopen_s(&fpBin, szBinFileName, "rb") != 0 || !fpBin)
	{
		LOG_WRITELOG("Camera path not loaded [%s]\r\n", szBinFileName);
		return;
	}

	// Use only complete records: a missing count or a short file leaves no
	// record beyond the data that was actually read.
	static_assert(sizeof(stCameraTick) == camera_path::kRecordBytes, "camera record layout changed");
	int nDeclared = 0;
	if (fread(&nDeclared, sizeof(nDeclared), 1, fpBin) != 1)
		nDeclared = 0;

	const int nRequested = camera_path::RequestedRecords(nDeclared, static_cast<int>(_countof(m_stCameraTick)));
	const size_t nRead = nRequested > 0
		? fread(m_stCameraTick, sizeof(stCameraTick), static_cast<size_t>(nRequested), fpBin) : 0;
	fclose(fpBin);

	m_nCameraLoop = camera_path::UsableRecords(nRequested, nRead);
}

void TMScene::LogMsgCriticalError(int Type, int ID, int nMesh, int X, int Y)
{
	if (!m_pMyHuman || !g_pSocketManager)
		return;

	MSG_MessageLog stLog{};
	stLog.Header.ID = m_pMyHuman->m_dwID;
	stLog.Header.Type = MSG_MessageLog_Opcode;

	if(Type == 10)
		sprintf_s(stLog.String, "00000000 , Load Tile Map Fail");
	else
		sprintf_s(stLog.String, "%08d , Critical Data Err Cl,%d,%d,%d,%d,%d, %d", ID,	nMesh, (int)m_pMyHuman->m_vecPosition.x, (int)m_pMyHuman->m_vecPosition.y,
			X,
			Y,
			Type);

	g_pSocketManager->SendPacket({
		stLog.Header.Type,
		reinterpret_cast<char*>(&stLog),
		sizeof(stLog)
	});
}
