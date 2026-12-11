#pragma once

#include <mmsystem.h> 
#include <mmreg.h> 
#include <dsound.h> 
#include <memory>

// CPP Files: http://read.pudn.com/downloads154/sourcecode/windows/directx/683385/[Beginning[1].DirectX9]%E4%BB%A3%E7%A0%81/chapter10/example2/dsutil.cpp__.htm

//----------------------------------------------------------------------------- 
// Classes used by this header 
//----------------------------------------------------------------------------- 
class CSoundManager;
class CSound;
class CWaveFile;

constexpr auto MAX_SOUNDLIST = 512;

#if !defined DDERR_NOTINITIALIZED
#define DDERR_NOTINITIALIZED 0x800401F0
#endif

struct stSoundData
{
	CSound* pSoundData;
	char szFileName[256];
	int nChannel;
};

//----------------------------------------------------------------------------- 
// Name: class CSoundManager 
// Desc:  
//----------------------------------------------------------------------------- 
class CSoundManager
{
protected:
	LPDIRECTSOUND8 m_pDS;
	stSoundData m_stSoundDataList[MAX_SOUNDLIST];
	HRESULT LoadSoundData();

public:
	int m_nSoundVolume;
	int m_bMute;	
	LPDIRECTSOUND3DLISTENER m_pDSListener;
	DS3DLISTENER m_dsListenerParams;

public:
	CSoundManager();
	~CSoundManager();

	HRESULT Initialize(HWND hWnd, DWORD dwCoopLevel, DWORD dwPrimaryChannels, DWORD dwPrimaryFreq, DWORD dwPrimaryBitRate);
	HRESULT SetPrimaryBufferFormat(DWORD dwPrimaryChannels, DWORD dwPrimaryFreq, DWORD dwPrimaryBitRate);
	HRESULT Get3DListenerInterface(LPDIRECTSOUND3DLISTENER* ppDSListener);

	HRESULT Create(CSound** ppSound, LPTSTR strWaveFileName, DWORD dwCreationFlags = 0, GUID guid3DAlgorithm = GUID_NULL, DWORD dwNumBuffers = 1);
	CSound* GetSoundData(int nIndex);
	void StopSound(int nIndex);
	void SetSoundVolume(int nVolume);
};

//----------------------------------------------------------------------------- 
// Name: class CSound 
// Desc: Encapsulates functionality of a DirectSound buffer. 
//----------------------------------------------------------------------------- 
class CSound
{
protected:
	LPDIRECTSOUNDBUFFER* m_apDSBuffer;
	DWORD                m_dwDSBufferSize;
	CWaveFile* m_pWaveFile;
	DWORD                m_dwNumBuffers;

	// Duplicate DirectSound buffers share the sample memory.
	bool m_samplesNeedRefill = false;
	HRESULT RestoreBuffer(LPDIRECTSOUNDBUFFER pDSB);

public:
	CSound(LPDIRECTSOUNDBUFFER* apDSBuffer, DWORD dwDSBufferSize, DWORD dwNumBuffers, CWaveFile* pWaveFile);
	virtual ~CSound();

	unsigned int GetBufferCount();
	HRESULT FillBufferWithSound(LPDIRECTSOUNDBUFFER pDSB, BOOL bRepeatWavIfBufferLarger);
	LPDIRECTSOUNDBUFFER GetFreeBuffer();
	LPDIRECTSOUNDBUFFER GetBuffer(DWORD dwIndex);

	HRESULT Play(DWORD dwPriority = 0, DWORD dwFlags = 0, LONG lVolume = 0, LONG lFrequency = -1, LONG lPan = 0);
	HRESULT Stop();
	HRESULT Reset();
	BOOL    IsSoundPlaying();
};

// Reads wave data from a file or a compiled resource.
class CWaveFile
{
public:
	WAVEFORMATEX* m_pwfx{};
	HMMIO m_hmmio{};
	MMCKINFO m_ck{};
	MMCKINFO m_ckRiff{};
	DWORD m_dwSize{};

protected:
	std::unique_ptr<char[]> m_resourceBuffer;
	HRESULT ReadMMIO();

public:
	CWaveFile();
	~CWaveFile();

	HRESULT Open(LPTSTR strFileName);
	HRESULT Close();

	HRESULT Read(BYTE* pBuffer, DWORD dwSizeToRead, DWORD* pdwSizeRead);

	DWORD   GetSize();
	HRESULT ResetFile();
};
