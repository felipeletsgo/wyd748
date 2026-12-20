#include "pch.h"
#include "TMFieldScene.h"
#include "ServerEndpoint.h"
#include "../../application/FieldInteractionPolicy.h"
#include "../../application/CatalogItemSlots.h"
#include "../../application/SceneSafetyPolicy.h"
#include "../../game/entities/HumanPacketPolicy.h"
#include "SGrid.h"
#include "SControlContainer.h"
#include "TMGlobal.h"
#include "TMUtil.h"
#include "ClientDiagnostics.h"

int TMFieldScene::OnPacketCNFCharacterLogout(MSG_STANDARD* pStd)
{
	if (!pStd || !g_pObjectManager || g_pCurrentScene != this || m_channelTransferTarget)
		return 1;

	if (pStd->ID == g_pObjectManager->m_dwCharID)
	{
		m_pendingCast = {};
		if (g_pDevice)
			g_pDevice->m_nWidthShift = 0;

		// C-40: m_cCharacterSlot is -1 until a selection happens in this
		// process. Score[-1] lies before the selection cache, so refresh the
		// cache only for a selected slot 0..3 and a live local human.
		const int nSlot = g_pObjectManager->m_cCharacterSlot;
		auto pSelChar = &g_pObjectManager->m_stSelCharData;

		if (selection_slot::IsValid(nSlot) && m_pMyHuman)
		{
			memcpy(&pSelChar->Score[nSlot], &m_pMyHuman->m_stScore, sizeof(m_pMyHuman->m_stScore));
			memcpy(pSelChar->Equip[nSlot], g_pObjectManager->m_stMobData.Equip, sizeof(g_pObjectManager->m_stMobData.Equip));
			// Use the current slot. A completed structural change applies its own
			// four-slot snapshot before retiring this field scene.
			pSelChar->Exp[nSlot] = g_pObjectManager->m_stMobData.Exp;
		}

		g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTCHAR_STATE);
	}

	return 1;
}

bool TMFieldScene::RequestChannelTransfer(MSG_MessageWhisper& request)
{
	if (!g_pSocketManager || !g_pSocketManager->Sock || ExpireChannelTransfer())
		return false;
	if (m_channelTransferTarget || ChannelTransferPending(timeGetTime()))
	{
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kChannelTransferPending,
				"A channel transfer is already in progress."), 3000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return false;
	}

	m_pendingChannelTransfer.reset();
	m_stRemoveServer = {};
	const int destination = ParseChannelTransferDestination(request.String, MAX_SERVERNUMBER);
	unsigned int requestID = 0;
	if (destination && destination != g_pObjectManager->m_nServerIndex)
	{
		// Keep the sequence across scene changes on the same connection.
		static unsigned int sequence = 0;
		if (++sequence > channel_transfer_notice::SequenceMask)
			sequence = 1;
		requestID = channel_transfer_notice::RequestPrefix | sequence;
		request.Color = static_cast<int>(requestID);
	}
	if (!SendOneMessage(reinterpret_cast<char*>(&request), sizeof(request)))
	{
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(g_pMessageStringTable[8], 4000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return false;
	}

	if (requestID != 0)
		m_pendingChannelTransfer = PendingChannelTransfer{timeGetTime(), destination, requestID, g_pSocketManager->ConnectionGeneration()};
	return true;
}

bool TMFieldScene::HandleChannelTransferRefusal(const MSG_MessagePanel& packet)
{
	const auto requestID = channel_transfer_notice::ReadRefusedRequest(packet);
	if (requestID == 0)
		return false;
	if (m_channelTransferTarget || !ChannelTransferPending(timeGetTime()) ||
		m_pendingChannelTransfer->accepted || !g_pSocketManager ||
		m_pendingChannelTransfer->source != g_pSocketManager->ConnectionGeneration() ||
		m_pendingChannelTransfer->requestID != requestID)
		return true;

	m_pendingChannelTransfer.reset();
	// Let the normal message panel display the localized reason.
	return false;
}

int TMFieldScene::OnPacketCNFRemoveServer(MSG_CNFRemoveServer* pStd)
{
	// Only the origin connection can supply a ticket for the pending request.
	if (!pStd || !g_pObjectManager || !g_pSocketManager || !g_pSocketManager->Sock ||
		pStd->Header.ID != g_pObjectManager->m_dwCharID)
		return 1;

	// Native 7.48 defers an already-connected migration packet until the
	// disconnect callback, preserving the complete 0x50-byte wire image.
	int destination = 0;
	if (!m_pendingChannelTransfer || !ParseMigrationServer(pStd->TID, MAX_SERVERNUMBER, destination) ||
		!m_pendingChannelTransfer->Accept(timeGetTime(), g_pSocketManager->ConnectionGeneration(), destination))
		return 1;
	memmove(&m_stRemoveServer, pStd, sizeof(m_stRemoveServer));

	return 1;
}

bool TMFieldScene::OnChannelTransferDisconnect()
{
	if (!g_pSocketManager)
		return false;
	if (m_channelTransferTarget)
	{
		// CPSock reports disconnects after closing their stream. Keep the
		// destination if an old notification arrives while its socket is live.
		if (!g_pSocketManager->Sock)
		{
			const bool keepNotice = m_channelTransferTarget->receivedNotice &&
				m_pMessagePanel && m_pMessagePanel->IsVisible();
			FailChannelTransfer(keepNotice ? nullptr : g_pMessageStringTable[8]);
		}
		return true;
	}

	if (m_pendingChannelTransfer && g_pSocketManager->Sock)
		return true;
	if (m_pendingChannelTransfer && !ChannelTransferPending(timeGetTime()))
		ExpireChannelTransfer();
	const bool transferReady = m_pendingChannelTransfer &&
		m_pendingChannelTransfer->ClosedSource(timeGetTime(), g_pSocketManager->ConnectionGeneration());
	const int requestedChannel = transferReady ? m_pendingChannelTransfer->destination : 0;
	const auto ticket = m_stRemoveServer;
	m_pendingChannelTransfer.reset();
	m_stRemoveServer = {};
	if (!transferReady)
		return false;

	if (!ConnectChannelTransfer(ticket, requestedChannel))
		FailChannelTransfer(g_pMessageStringTable[8]);
	return true;
}

bool TMFieldScene::ConnectChannelTransfer(const MSG_CNFRemoveServer& ticket, int requestedChannel)
{
	ChannelTransferTarget target{};
	target.slot = g_pObjectManager->m_cCharacterSlot;
	char gameHost[128]{};
	int gamePort = TM_CONNECTION_PORT;
	if (!selection_slot::IsValid(target.slot) || ticket.Header.ID != g_pObjectManager->m_dwCharID ||
		!ParseMigrationServer(ticket.TID, MAX_SERVERNUMBER, target.channel) ||
		target.channel != requestedChannel ||
		!CopyServerEndpointAt(target.endpoint, g_pServerList, g_pObjectManager->m_nServerGroupIndex, target.channel) ||
		!ResolveGameEndpoint(target.endpoint, gameHost, gamePort))
		return false;

	if (m_pMessagePanel)
	{
		m_pMessagePanel->SetMessage(g_pMessageStringTable[7], 0);
		m_pMessagePanel->SetVisible(1, 0);
	}

	if (!g_pSocketManager->ConnectServer(gameHost, gamePort, 0, 1124))
		return false;

	MSG_AccountLogin stAccountLogin{};
	stAccountLogin.Header.Type = MSG_AccountLogin_Opcode;
	stAccountLogin.Header.Size = sizeof(stAccountLogin);
	client_build::IdentifyLogin(stAccountLogin);
	std::memcpy(stAccountLogin.AccountName, ticket.AccountName, sizeof(ticket.AccountName));
	std::memcpy(stAccountLogin.Zero, ticket.TID, sizeof(ticket.TID));
	if (!g_pSocketManager->SendPacket({MSG_AccountLogin_Opcode,
		reinterpret_cast<char*>(&stAccountLogin), sizeof(stAccountLogin)}))
		return false;

	g_bMoveServer = 0;
	target.generation = g_pSocketManager->ConnectionGeneration();
	target.startedAt = GetTickCount64();
	m_channelTransferTarget = target;
	return true;
}

bool TMFieldScene::ExpireChannelTransfer()
{
	if (m_pendingChannelTransfer && (!ChannelTransferPending(timeGetTime()) ||
		!g_pSocketManager || (g_pSocketManager->Sock &&
			m_pendingChannelTransfer->source != g_pSocketManager->ConnectionGeneration())))
	{
		m_pendingChannelTransfer.reset();
		m_stRemoveServer = {};
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(ui_text::RowOr(g_UIString, ui_text::kLoginTimedOut,
				"The login request timed out. Try again."), 4000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		return true;
	}
	if (!m_channelTransferTarget || !g_pSocketManager ||
		m_channelTransferTarget->generation != g_pSocketManager->ConnectionGeneration() ||
		!channel_timing::AdmissionExpired(GetTickCount64(), m_channelTransferTarget->startedAt))
		return false;

	FailChannelTransfer(ui_text::RowOr(g_UIString, ui_text::kLoginTimedOut,
		"The login request timed out. Try again."));
	return true;
}

bool TMFieldScene::HandleChannelTransferNotice(const MSG_STANDARD& packet)
{
	if (packet.ID != 0)
		return false;
	if (packet.Type == MSG_MessagePanel_Opcode)
	{
		m_channelTransferTarget->receivedNotice = true;
		return false;
	}
	if (packet.Type == MSG_AlreadyPlaying_Opcode && !m_channelTransferTarget->accountReady)
	{
		FailChannelTransfer(g_pMessageStringTable[12]);
		return true;
	}
	if (packet.Type != MSG_CNFCharacterLoginFail_Opcode)
		return false;
	if (m_channelTransferTarget->accountReady)
	{
		PublishChannelTransfer();
		if (m_pMessagePanel)
		{
			m_pMessagePanel->SetMessage(g_pMessageStringTable[21], 2000);
			m_pMessagePanel->SetVisible(1, 1);
		}
		if (g_pDevice)
			g_pDevice->m_nWidthShift = 0;
		// The next localized notice enters the new selector on this socket.
		g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTCHAR_STATE);
	}
	return true;
}

void TMFieldScene::PublishChannelTransfer()
{
	g_pObjectManager->m_nServerIndex = m_channelTransferTarget->channel;
	std::memcpy(g_pApp->m_szServerIP, m_channelTransferTarget->endpoint, sizeof(g_pApp->m_szServerIP));
	m_channelTransferTarget.reset();
}

void TMFieldScene::FailChannelTransfer(const char* message)
{
	m_channelTransferTarget.reset();
	g_bMoveServer = 0;
	g_pSocketManager->CloseSocket();
	if (message && m_pMessagePanel)
	{
		m_pMessagePanel->SetMessage(message, 4000);
		m_pMessagePanel->SetVisible(1, 1);
	}
	// The scene transition carries the panel message to the server selector.
	g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTSERVER_STATE);
}

int TMFieldScene::OnPacketCNFAccountLogin(MSG_CNFAccountLogin* pStd)
{
	if (!pStd || !g_pObjectManager || !g_pSocketManager)
		return 1;
	const auto id = pStd->Header.ID;
	if (m_channelTransferTarget)
	{
		if (id != kAccountLoginSceneId || m_channelTransferTarget->accountReady)
			return 1;
	}
	else if (!IsCharacterSelectionReturn(id, g_pObjectManager->m_dwCharID))
		return 1;

	memcpy(&g_pObjectManager->m_stSelCharData, &pStd->SelChar, sizeof(pStd->SelChar));
	memcpy(g_pObjectManager->m_stItemCargo, pStd->Cargo, sizeof(pStd->Cargo));
	g_pObjectManager->m_nCargoCoin = pStd->Coin;
	memset(g_pObjectManager->m_stMemo, 0, sizeof(g_pObjectManager->m_stMemo));

	if (!m_channelTransferTarget)
	{
		if (g_pDevice)
			g_pDevice->m_nWidthShift = 0;
		g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_SELECTCHAR_STATE);
		return 1;
	}

	g_pSocketManager->SendCount = 0;
	g_pSocketManager->RecvCount = 0;
	m_channelTransferTarget->accountReady = true;
	return 1;
}

int TMFieldScene::OnPacketCNFCharacterLogin(MSG_CNFCharacterLogin* pStd)
{
	if (!pStd || !g_pObjectManager || !g_pApp || !g_pTimerManager ||
		!m_channelTransferTarget || !m_channelTransferTarget->accountReady ||
		pStd->Slot != m_channelTransferTarget->slot ||
		!g_pObjectManager->m_stSelCharData.MobName[pStd->Slot][0])
		return 1;
	PublishChannelTransfer();

	// The compact 7.48 field resource may not provide the inherited message
	// panel.  Character materialization must not depend on that optional HUD
	// element, otherwise the valid 0x114 confirmation can crash before the
	// world scene creates the local human.
	if (m_pMessagePanel)
		m_pMessagePanel->SetVisible(0, 1);
	g_pTimerManager->SetServerTime(pStd->Header.Tick);
	g_pObjectManager->m_dwCharID = pStd->ClientID;
	memcpy(&g_pObjectManager->m_stMobData, &pStd->MOB, sizeof(pStd->MOB));
	// A09-10: later readers index g_pItemList with these slots unchecked.
	catalog_item_slots::ClearOutOfCatalog(g_pObjectManager->m_stMobData.Equip, MAX_ITEMLIST);
	catalog_item_slots::ClearOutOfCatalog(g_pObjectManager->m_stMobData.Carry, MAX_ITEMLIST);
	// The complete canonical Score is embedded in STRUCT_MOB. No legacy point
	// sidecars are copied here; doing so used stale offsets and zeroed live data.
	g_pObjectManager->m_nFakeExp = pStd->Ext1.Data[0];
	g_pObjectManager->m_stMobData.HomeTownX = pStd->PosX;
	g_pObjectManager->m_stMobData.HomeTownY = pStd->PosY;
	memcpy(g_pObjectManager->m_cShortSkill, g_pObjectManager->m_stMobData.ShortSkill, sizeof(g_pObjectManager->m_stMobData.ShortSkill));

	memcpy(&g_pObjectManager->m_cShortSkill[4], pStd->ShortSkill, sizeof(pStd->ShortSkill));
	for (int i = 0; i < 20; ++i)
	{
		if ((unsigned char)g_pObjectManager->m_cShortSkill[i] < 24)
			g_pObjectManager->m_cShortSkill[i] += 24 * g_pObjectManager->m_stMobData.Class;
	}

	m_berielAura.SetServer(pStd->Weather);
	g_nWeather = m_berielAura.Effective();

	g_pObjectManager->SetCurrentState(ObjectManager::TM_GAME_STATE::TM_FIELD2_STATE);
	return 1;
}

int TMFieldScene::OnPacketDelayQuit(MSG_SysQuit* pStd)
{
	if (!pStd)
		return 0;
	if (g_pApp && g_pApp->m_hWnd && field_interaction::ShouldCloseOnDelayAck(g_dwStartQuitGameTime))
		PostMessage(g_pApp->m_hWnd, WM_CLOSE, 0, 0);
	return 1;
}
