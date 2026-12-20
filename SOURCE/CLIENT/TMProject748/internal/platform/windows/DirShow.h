#pragma once

#include <mmsystem.h>
#include <dsound.h> 
#include <strmif.h>
#include <control.h>
#include "ComApartment.h"

class DS_SOUND_CHANNEL
{
public:
    DS_SOUND_CHANNEL();
    ~DS_SOUND_CHANNEL();
    char CleanGraph();
    HRESULT OnEvent(LPARAM notification);

    IGraphBuilder* GetGraphBuilder();
    HRESULT SetVolume(long  vol);

    HRESULT Run();
    HRESULT RunLoop(HWND window);
    HRESULT Stop();
    HRESULT SetPosition(long long pos);

protected:
    // Declared first: the apartment reference outlives every interface below.
    com_apartment::Reference apartment{COINIT_APARTMENTTHREADED};
    IGraphBuilder* graph_builder = nullptr;
    IMediaControl* media_control = nullptr;
    IMediaSeeking* media_seeking = nullptr;
    IBasicAudio* basic_audio = nullptr;
    IMediaEventEx* media_event = nullptr;
    bool init_flag = false;

private:
    // Releases each held interface once and disables the channel.
    void ReleaseInterfaces();
    LPARAM m_notification = 0;
    bool m_completionPending = false;
};

class DS_SOUND_MANAGER
{
public:
    enum {
        DEF_CHANNELS = 0x5,
        MIN_CHANNELS = 0x1,
        ISERROR = 0xFFFFFFFF,
    };

public:
    DS_SOUND_MANAGER(int channel_num, int lBGMVolume);
    ~DS_SOUND_MANAGER();
    int PlaySoundA(const char* path, const bool BGM_flag);
    int PlayBGM(const char* path);
    void PlayMusic(int nIndex);
    void OnEvent(LPARAM notification);

    HRESULT StopBGM();
    HRESULT SetVolume(const int which, const int vol);

public:
    static int m_nMusicIndex;
    static char m_szMusicPathOrigin[15][256];
    static char m_szMusicPath[15][256];

public:
    int m_lBGMVolume;

protected:
    DS_SOUND_CHANNEL* channels;
    bool init_flag;
    int cur_channel;
    int channel_num;

private:
    int m_failedMusicIndex = -1;
    DWORD m_musicFailedAt = 0;
};
