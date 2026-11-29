#pragma once

#define RECV_BUFFER_SIZE 131072
#define SEND_BUFFER_SIZE 131072

#define MAX_KEYWORD_QUEUE 16

#define INIT_CODE 521270033

#include "../../application/ports/PacketView.h"
#include <deque>
#include <functional>

class CPSock
{
public:
	CPSock();
	~CPSock();

	bool WSAInitialize();
	unsigned int ConnectServer(char* HostAddr, int Port, int ip, int WSA);
	// Starts a fresh stream; connecting and blocked sends remain queued.
	bool SendHandshake();
	int Receive();
	// ReadThenDisconnect: a graceful close left bytes in the receive window.
	// The caller frames them, then closes the stream and reports one disconnect.
	enum class EventResult { Ignored, ReadReady, Disconnected, ReadThenDisconnect };
	EventResult HandleNetworkEvent(WPARAM socket, LPARAM notification);
	// Serializes window notifications across modal message pumps. Packet storage
	// remains borrowed until the callback returns; nested events are deferred.
	void DispatchNetworkEvent(WPARAM socket, LPARAM notification,
		const std::function<bool(const PacketView&)>& onPacket,
		const std::function<void()>& onDisconnected);
	char* ReadMessage(int* ErrorCode, int* ErrorType);
	// Non-owning view over the next framed message; storage remains owned by the
	// receive ring and is invalidated by subsequent buffer operations.
	PacketView ReadPacketView(int* ErrorCode, int* ErrorType);
	int CloseSocket();
	unsigned long long ConnectionGeneration() const { return generation_; }
	int AddMessage(char* pMsg, int Size);
	int AddMessage(char* pMsg, int Size, int FixedKeyWord);
	bool SendMessageA();
	int SendOneMessage(char* Msg, int Size);
	// Synchronous, non-owning facade; requires writable header storage.
	// Invalid sizes return zero; otherwise preserve the send result.
	int SendPacket(const MutablePacketView& packet);
	int AddMessage2(char* pMsg, int Size);
	void RefreshRecvBuffer();
	// Smoothed TCP round-trip time reported by Windows (SIO_TCP_INFO), in
	// milliseconds, or -1 when unavailable. No packet is sent.
	int RoundTripMs() const;

	unsigned int Sock;
	char* pSendBuffer;
	char* pRecvBuffer;
	int nSendPosition;
	int nRecvPosition;
	int nProcPosition;
	int nSentPosition;
	int Init;
	bool Connecting;

	char SendQueue[MAX_KEYWORD_QUEUE];
	char RecvQueue[MAX_KEYWORD_QUEUE];

	int SendCount;
	int RecvCount;
	int ErrCount;

private:
	enum class ReceiveStatus { Appended, WouldBlock, Closed };
	// One recv into the free receive window, after reclaiming consumed bytes.
	ReceiveStatus ReceiveOnce();
	// Reads bytes that remain after a graceful close notification. Returns
	// true when the receive window holds bytes that still need framing.
	bool DrainReceive();

	struct PendingEvent {
		WPARAM socket;
		LPARAM notification;
		unsigned long long generation;
	};
	std::deque<PendingEvent> pendingEvents_;
	bool dispatching_ = false;
	unsigned long long generation_ = 0;
};
