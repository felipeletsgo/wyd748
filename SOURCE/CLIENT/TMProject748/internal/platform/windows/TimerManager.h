#pragma once

// Keep the real clock separate from the estimated server clock.
class TimerManager
{
public:
	TimerManager();
	virtual ~TimerManager();

	// Ajusta/lê a estimativa de tempo do servidor usada pelas animações.
	virtual void SetServerTime(DWORD dwServerTime);
	virtual DWORD GetServerTime();
	// Ajusta/lê o relógio real mantido separadamente da sincronização do servidor.
	virtual void SetRealTime(DWORD dwTime);
	virtual DWORD GetRealTime();
public:
	DWORD m_dwLastSetServerTime;
	DWORD m_dwServerTime;
	DWORD m_dwBaseTime;
	DWORD m_dwRealTime;
	DWORD m_dwDelayTime;
	LONGLONG m_time;
	DWORD m_dwLastMin;
};
