#include "pch.h"
#include "TimerManager.h"
#include "TMGlobal.h"
#include "TMLog.h"

TimerManager::TimerManager()
{
    m_dwLastSetServerTime = 0;
    m_dwRealTime = 0;
    m_dwDelayTime = 0;
    m_dwLastMin = 0;
    g_pTimerManager = this;
}

TimerManager::~TimerManager()
{
    if (g_pTimerManager == this)
        g_pTimerManager = nullptr;
}

void TimerManager::SetServerTime(DWORD dwServerTime)
{
    m_dwServerTime = dwServerTime;
    m_dwLastSetServerTime = dwServerTime;
    m_dwBaseTime = timeGetTime();

    time(&m_time);
}

DWORD TimerManager::GetServerTime()
{
    DWORD elapsedTime = timeGetTime() - m_dwBaseTime;

    CurrentTime = elapsedTime + m_dwServerTime;

    DWORD dwMin = elapsedTime / 60000;

    if (m_dwLastMin != dwMin)
    {
        time_t CurrTime;
        time(&CurrTime);

        int lDiffTime = (int)(CurrTime - m_time);

        DWORD dwDiffTime = elapsedTime / 1000;

        if (lDiffTime != dwDiffTime && m_dwLastMin)
            LOG_WRITELOG("Wrong Match Time Clock [%d] [%lu]\n", lDiffTime, dwDiffTime);

        m_dwLastMin = dwMin;
    }

    return m_dwDelayTime + CurrentTime;
}

void TimerManager::SetRealTime(DWORD dwTime)
{
    m_dwRealTime = dwTime;
}

DWORD TimerManager::GetRealTime()
{
    return m_dwRealTime;
}
