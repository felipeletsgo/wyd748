#include "pch.h"
#include "AssetFileOpen.h"
#include "../diagnostics/PerfTrace.h"
#include "dsutil.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "../../application/AssetLoadValidation.h"
#include "../../application/OwnedSoundBuffers.h"
#include "SoundPlayback.h"
#include "WaveFormatChunk.h"
#include <cerrno>
#include <memory>
#include <new>
#include <utility>

static_assert(sizeof(WAVEFORMATEX) == wave_format::HeaderBytes, "WAVEFORMATEX layout");
static_assert(DSBSTATUS_PLAYING == sound_playback::PlayingStatus, "DirectSound playing status bit");

namespace {
// ReadMMIO allocates the format with its trailing extra bytes as a byte array.
void FreeWaveFormat(WAVEFORMATEX*& format)
{
	delete[] reinterpret_cast<BYTE*>(format);
	format = nullptr;
}
}

CSoundManager::CSoundManager()
{
	m_pDS = nullptr;
	m_nSoundVolume = 0;

	m_bMute = 0;
	m_pDSListener = nullptr;

	for (int i = 0; i < 512; ++i)
	{
		memset(m_stSoundDataList[i].szFileName, 0, sizeof m_stSoundDataList[i].szFileName);
		m_stSoundDataList[i].pSoundData = nullptr;
		m_stSoundDataList[i].nChannel = 1;
	}
}

CSoundManager::~CSoundManager()
{
	if (g_pSoundManager == this) g_pSoundManager = nullptr;
	SAFE_RELEASE(m_pDSListener);

	for (int i = 0; i < 512; ++i)
	{
		if (m_stSoundDataList[i].pSoundData)
		{
			delete m_stSoundDataList[i].pSoundData;
			m_stSoundDataList[i].pSoundData = nullptr;
		}
	}

	SAFE_RELEASE(m_pDS);
}

HRESULT CSoundManager::LoadSoundData()
{
	FILE* file = nullptr;
	const errno_t openError = fopen_s(&file, SoundList_Path, "rt");
	if (openError != 0 || !file)
	{
		LOG_WRITELOG("Cannot open sound list %s (errno %d)\r\n", SoundList_Path, openError);
		return openError == ENOENT ? HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND) : E_FAIL;
	}

	const std::unique_ptr<FILE, decltype(&fclose)> list(file, &fclose);
	bool hasEntries = false;
	char line[512]{};
	for (;;)
	{
		const auto result = asset_load::ReadLine(list.get(), line);
		if (result == asset_load::LineResult::End) break;
		if (result == asset_load::LineResult::Blank) continue;
		int index, channels, parts;
		std::string path;
		if (result == asset_load::LineResult::Invalid ||
			!asset_load::ParseList(line, index, path, channels, parts, true, false,
				MAX_SOUNDLIST, sizeof(m_stSoundDataList[0].szFileName)))
		{
			LOG_WRITELOG("Invalid sound list %s\r\n", SoundList_Path);
			return E_INVALIDARG;
		}
		strcpy_s(m_stSoundDataList[index].szFileName, path.c_str());
		m_stSoundDataList[index].nChannel = channels;
		hasEntries = true;
	}

	if (hasEntries) return S_OK;
	LOG_WRITELOG("Empty sound list %s\r\n", SoundList_Path);
	return E_INVALIDARG;
}

HRESULT CSoundManager::Initialize(HWND hWnd, DWORD dwCoopLevel, DWORD dwPrimaryChannels, DWORD dwPrimaryFreq, DWORD dwPrimaryBitRate)
{
	if (g_pSoundManager == this)
		g_pSoundManager = nullptr;
	SAFE_RELEASE(m_pDSListener);
	for (auto& sound : m_stSoundDataList)
	{
		SAFE_DELETE(sound.pSoundData);
		sound.szFileName[0] = '\0';
		sound.nChannel = 1;
	}
	SAFE_RELEASE(m_pDS);

	HRESULT hr = LoadSoundData();
	if (FAILED(hr)) return hr;

	hr = DirectSoundCreate8(nullptr, &m_pDS, nullptr);
	if (FAILED(hr) || !m_pDS)
	{
		if (SUCCEEDED(hr)) hr = E_FAIL;
		LOG_WRITEERROR(0);
		LOG_WRITELOG("Sound error type: 0x%x\r\n", hr);
		SAFE_RELEASE(m_pDS);
		return hr;
	}

	hr = m_pDS->SetCooperativeLevel(hWnd, dwCoopLevel);
	if (FAILED(hr))
		LOG_WRITEERROR(1u);
	if (SUCCEEDED(hr))
		hr = SetPrimaryBufferFormat(dwPrimaryChannels, dwPrimaryFreq, dwPrimaryBitRate);
	if (SUCCEEDED(hr))
		hr = Get3DListenerInterface(&m_pDSListener);
	if (SUCCEEDED(hr))
	{
		m_dsListenerParams = {};
		m_dsListenerParams.dwSize = sizeof m_dsListenerParams;
		hr = m_pDSListener ? m_pDSListener->GetAllParameters(&m_dsListenerParams) : E_FAIL;
	}
	if (FAILED(hr))
	{
		SAFE_RELEASE(m_pDSListener);
		SAFE_RELEASE(m_pDS);
		return hr;
	}

	g_pSoundManager = this;
	return S_OK;
}

HRESULT CSoundManager::SetPrimaryBufferFormat(DWORD dwPrimaryChannels, DWORD dwPrimaryFreq, DWORD dwPrimaryBitRate)
{
	IDirectSoundBuffer* pDSBPrimary = nullptr;
	if (!m_pDS)
		return DDERR_NOTINITIALIZED;

	_DSBUFFERDESC dsbd{};
	memset(&dsbd, 0, sizeof dsbd);

	dsbd.dwSize = 36;
	dsbd.dwFlags = 1;
	dsbd.dwBufferBytes = 0;
	dsbd.lpwfxFormat = 0;

	HRESULT hr = m_pDS->CreateSoundBuffer(&dsbd, &pDSBPrimary, 0);
	if (FAILED(hr))
		return hr;

	tWAVEFORMATEX wfx{};
	memset(&wfx, 0, sizeof wfx);
	wfx.wFormatTag = 1;
	wfx.nChannels = (WORD)dwPrimaryChannels;
	wfx.nSamplesPerSec = dwPrimaryFreq;
	wfx.wBitsPerSample = (WORD)dwPrimaryBitRate;
	wfx.nBlockAlign = (WORD)dwPrimaryChannels * (signed int)((WORD)dwPrimaryBitRate >> 3);
	wfx.nAvgBytesPerSec = dwPrimaryFreq * wfx.nBlockAlign;

	HRESULT hra = pDSBPrimary->SetFormat(&wfx);
	SAFE_RELEASE(pDSBPrimary);
	if (FAILED(hra))
		return hra;

	return S_OK;
}

HRESULT CSoundManager::Get3DListenerInterface(LPDIRECTSOUND3DLISTENER* ppDSListener)
{
	IDirectSoundBuffer* pDSBPrimary = nullptr;

	if (!ppDSListener)
		return E_INVALIDARG;

	*ppDSListener = nullptr;
	if (!m_pDS)
		return DDERR_NOTINITIALIZED;

	_DSBUFFERDESC dsbdesc{};

	memset(&dsbdesc, 0, sizeof _DSBUFFERDESC);
	dsbdesc.dwSize = 36;
	dsbdesc.dwFlags = DSBCAPS_CTRL3D | DSBCAPS_PRIMARYBUFFER;
	
	HRESULT hr = m_pDS->CreateSoundBuffer(&dsbdesc, &pDSBPrimary, nullptr);
	if (FAILED(hr))
		return hr;

	HRESULT hra = pDSBPrimary->QueryInterface(IID_IDirectSound3DListener, (void**)ppDSListener);
	if (SUCCEEDED(hra))
	{
		SAFE_RELEASE(pDSBPrimary);

		return S_OK;
	}

	SAFE_RELEASE(pDSBPrimary);
	return hra;
}

HRESULT CSoundManager::Create(CSound** ppSound, LPTSTR strWaveFileName, DWORD dwCreationFlags, GUID guid3DAlgorithm, DWORD dwNumBuffers)
{
    if (!ppSound) return E_INVALIDARG;
    *ppSound = nullptr;
    if (!m_pDS) return DDERR_NOTINITIALIZED;
    if (!strWaveFileName || !*strWaveFileName || !dwNumBuffers || dwNumBuffers > 512)
        return E_INVALIDARG;

    try
    {
        OwnedSoundBuffers<IDirectSoundBuffer> buffers(dwNumBuffers);
        auto wave = std::make_unique<CWaveFile>();
        HRESULT hr = wave->Open(strWaveFileName);
        if (FAILED(hr)) return hr;
        if (!wave->GetSize() || !wave->m_pwfx) return E_FAIL;

        _DSBUFFERDESC description{};
        description.dwSize = sizeof(description);
        description.dwFlags = dwCreationFlags;
        description.dwBufferBytes = wave->GetSize();
        description.guid3DAlgorithm = guid3DAlgorithm;
        description.lpwfxFormat = wave->m_pwfx;
        hr = m_pDS->CreateSoundBuffer(&description, buffers.data(), nullptr);
        if (FAILED(hr)) return hr;
        if (!buffers.data()[0]) return E_FAIL;
        const HRESULT result = hr; // Preserve DS_NO_VIRTUALIZATION without accepting failure.
        for (DWORD i = 1; i < dwNumBuffers; ++i)
        {
            hr = m_pDS->DuplicateSoundBuffer(buffers.data()[0], &buffers.data()[i]);
            if (FAILED(hr)) return hr;
            if (!buffers.data()[i]) return E_FAIL;
        }
        auto sound = std::make_unique<CSound>(buffers.data(), wave->GetSize(), dwNumBuffers, wave.get());
        buffers.transfer();
        wave.release();
        hr = sound->FillBufferWithSound(sound->GetBuffer(0), false);
        if (FAILED(hr)) return hr;
        for (DWORD i = 0; i < dwNumBuffers; ++i)
        {
            hr = sound->GetBuffer(i)->SetCurrentPosition(0);
            if (FAILED(hr)) return hr;
        }
        *ppSound = sound.release();
        return result;
    }
    catch (const std::bad_alloc&) { return E_OUTOFMEMORY; }
}

CSound* CSoundManager::GetSoundData(int nIndex)
{
	if (!m_pDS || nIndex <= 0 || nIndex >= MAX_SOUNDLIST)
		return nullptr;

	if (m_nSoundVolume == -10000)
		return nullptr;

	if (!m_stSoundDataList[nIndex].pSoundData)
	{
        const char* path = m_stSoundDataList[nIndex].szFileName;
        if (!*path) return nullptr;
        if (!asset_file::Misses().ShouldTry(path, GetTickCount64())) return nullptr;
		perf_trace::ScopedIO timing("sound", path);
		const HRESULT loadResult = Create(&m_stSoundDataList[nIndex].pSoundData,
			m_stSoundDataList[nIndex].szFileName,
			DSBCAPS_CTRLVOLUME,
			GUID_NULL,
			m_stSoundDataList[nIndex].nChannel);
		timing.Complete(SUCCEEDED(loadResult));
		if (FAILED(loadResult))
		{
            if (GetFileAttributesA(path) == INVALID_FILE_ATTRIBUTES) {
                const DWORD error = GetLastError();
                if (error == ERROR_FILE_NOT_FOUND || error == ERROR_PATH_NOT_FOUND)
                    asset_file::Misses().Missing(path, GetTickCount64());
            }
			LOG_WRITELOG("Load Sound Error %d : %s\n", nIndex, m_stSoundDataList[nIndex].szFileName);

			return nullptr;
		}

		const LONG volume = sound_playback::VolumeForSound(nIndex, m_nSoundVolume);
		int nBufferCount = m_stSoundDataList[nIndex].pSoundData->GetBufferCount();
		for (int j = 0; j < nBufferCount; ++j)
		{
			IDirectSoundBuffer* buff = m_stSoundDataList[nIndex].pSoundData->GetBuffer(j);

			if(buff)
				buff->SetVolume(volume);
		}
	}

	return m_stSoundDataList[nIndex].pSoundData;
}

void CSoundManager::StopSound(int nIndex)
{
	if (nIndex <= 0 || nIndex >= MAX_SOUNDLIST)
		return;

	auto sound = m_stSoundDataList[nIndex].pSoundData;
	if (sound && sound->IsSoundPlaying() && SUCCEEDED(sound->Stop()))
		sound->Reset();
}

void CSoundManager::SetSoundVolume(int nVolume)
{
	if (nVolume > 0)
		nVolume = 0;

	if (nVolume < -10000)
		nVolume = -10000;

	m_nSoundVolume = nVolume;

	for (int i = 0; i < MAX_SOUNDLIST; ++i)
	{
		if (m_stSoundDataList[i].pSoundData)
		{
			const LONG volume = sound_playback::VolumeForSound(i, m_nSoundVolume);
			int nBufferCount = m_stSoundDataList[i].pSoundData->GetBufferCount();

			for (int j = 0; j < nBufferCount; ++j)
				if (auto* buffer = m_stSoundDataList[i].pSoundData->GetBuffer(j))
					buffer->SetVolume(volume);
		}
	}
}

HRESULT CSound::RestoreBuffer(LPDIRECTSOUNDBUFFER pDSB)
{
	if (!pDSB)
		return DDERR_NOTINITIALIZED;

	DWORD dwStatus;
	HRESULT hr = pDSB->GetStatus(&dwStatus);

	if (FAILED(hr))
		return hr;

	if (!(dwStatus & DSBSTATUS_BUFFERLOST))
		return S_FALSE;

	// Avoid an unbounded startup loop when the device cannot be restored.
	m_samplesNeedRefill = true;
	return pDSB->Restore();
}

CSound::CSound(LPDIRECTSOUNDBUFFER* apDSBuffer, DWORD dwDSBufferSize, DWORD dwNumBuffers, CWaveFile* pWaveFile)
{
	m_apDSBuffer = new IDirectSoundBuffer*[dwNumBuffers];

	for (DWORD i = 0; i < dwNumBuffers; ++i)
		m_apDSBuffer[i] = apDSBuffer[i];

	m_dwDSBufferSize = dwDSBufferSize;
	m_dwNumBuffers = dwNumBuffers;
	m_pWaveFile = pWaveFile;

}

CSound::~CSound()
{
	for (DWORD i = 0; i < m_dwNumBuffers; ++i)
		SAFE_RELEASE(m_apDSBuffer[i]);

	delete[] m_apDSBuffer;
	SAFE_DELETE(m_pWaveFile);
}

unsigned int __thiscall CSound::GetBufferCount()
{
	return m_dwNumBuffers;
}

HRESULT CSound::FillBufferWithSound(LPDIRECTSOUNDBUFFER pDSB, BOOL bRepeatWavIfBufferLarger)
{
	void* pDSLockedBuffer = nullptr;
	DWORD dwDSLockedBufferSize = 0;
	DWORD dwWavDataRead = 0;

	if (!pDSB)
		return E_INVALIDARG;

	m_samplesNeedRefill = true;
	HRESULT hr = RestoreBuffer(pDSB);
	if (FAILED(hr))
		return hr;

	hr = pDSB->Lock(0, m_dwDSBufferSize, &pDSLockedBuffer, &dwDSLockedBufferSize, 0, 0, 0);
	if (FAILED(hr))
		return hr;

	const auto finish = [&](HRESULT result) {
		const HRESULT unlocked = pDSB->Unlock(pDSLockedBuffer, dwDSLockedBufferSize, 0, 0);
		return FAILED(result) ? result : unlocked;
	};
	hr = m_pWaveFile->ResetFile();
	if (FAILED(hr)) return finish(hr);
	hr = m_pWaveFile->Read((BYTE*)pDSLockedBuffer, dwDSLockedBufferSize, &dwWavDataRead);
	if (FAILED(hr))
		return finish(hr);

	if (!dwWavDataRead)
	{
		if (m_pWaveFile->m_pwfx->wBitsPerSample == 8)
			memset(pDSLockedBuffer, 128, dwDSLockedBufferSize);
		else
			memset(pDSLockedBuffer, 0, dwDSLockedBufferSize);
	}
	else if (dwWavDataRead < dwDSLockedBufferSize)
	{
		if (!bRepeatWavIfBufferLarger)
		{
			if (m_pWaveFile->m_pwfx->wBitsPerSample == 8)
				memset((char*)pDSLockedBuffer + dwWavDataRead, 128, dwDSLockedBufferSize - dwWavDataRead);
			else
				memset((char*)pDSLockedBuffer + dwWavDataRead, 0, dwDSLockedBufferSize - dwWavDataRead);
		}
		else
		{
			for (DWORD dwReadSoFar = dwWavDataRead; dwReadSoFar < dwDSLockedBufferSize; dwReadSoFar += dwWavDataRead)
			{
				hr = m_pWaveFile->ResetFile();
				if (FAILED(hr))
					return finish(hr);

				hr = m_pWaveFile->Read((BYTE*)pDSLockedBuffer + dwReadSoFar,
					dwDSLockedBufferSize - dwReadSoFar,
					&dwWavDataRead);

				if (FAILED(hr))
					return finish(hr);
				if (!dwWavDataRead) return finish(E_FAIL);
			}
		}
	}

	hr = finish(S_OK);
	if (SUCCEEDED(hr)) m_samplesNeedRefill = false;
	return hr;
}

LPDIRECTSOUNDBUFFER CSound::GetFreeBuffer()
{
	if (!m_apDSBuffer)
		return nullptr;

	DWORD i = 0;
	for (; i < m_dwNumBuffers; ++i)
	{
		if (m_apDSBuffer[i])
		{
			DWORD dwStatus = 0;
			m_apDSBuffer[i]->GetStatus(&dwStatus);

			if (!(dwStatus & 1))
				break;
		}
	}

	if (i == m_dwNumBuffers)
		return m_apDSBuffer[rand() % m_dwNumBuffers];

	return m_apDSBuffer[i];
}

LPDIRECTSOUNDBUFFER CSound::GetBuffer(DWORD dwIndex)
{
	if (!m_apDSBuffer)
		return nullptr;

	if (dwIndex < this->m_dwNumBuffers)
		return this->m_apDSBuffer[dwIndex];

	return nullptr;
}

HRESULT CSound::Play(DWORD dwPriority, DWORD dwFlags, LONG lVolume, LONG lFrequency, LONG lPan)
{
	if (!g_pSoundManager)
		return DDERR_NOTINITIALIZED;
	if (g_pSoundManager->m_bMute == 1)
		return S_OK;

	if (!m_apDSBuffer)
		return DDERR_NOTINITIALIZED;

	IDirectSoundBuffer* pDSB = GetFreeBuffer();
	if (!pDSB)
		return E_FAIL;

	HRESULT hr = RestoreBuffer(pDSB);
	if (FAILED(hr))
		return hr;

	if (m_samplesNeedRefill)
	{
		hr = FillBufferWithSound(pDSB, false);
		if (FAILED(hr))
			return hr;

		Reset();
	}

	return pDSB->Play(0, dwPriority, dwFlags);

}

HRESULT CSound::Stop()
{
	if (!m_apDSBuffer)
		return DDERR_NOTINITIALIZED;

	HRESULT hr = S_OK;

	for (DWORD i = 0; i < m_dwNumBuffers; ++i)
	{
		if (auto* buffer = m_apDSBuffer[i])
		{
			const HRESULT result = buffer->Stop();
			if (SUCCEEDED(hr) && FAILED(result)) hr = result;
		}
	}

	return hr;
}

HRESULT CSound::Reset()
{
	if (!m_apDSBuffer)
		return DDERR_NOTINITIALIZED;

	HRESULT hr = S_OK;

	for (DWORD i = 0; i < m_dwNumBuffers; ++i)
	{
		if (auto* buffer = m_apDSBuffer[i])
		{
			const HRESULT result = buffer->SetCurrentPosition(0);
			if (SUCCEEDED(hr) && FAILED(result)) hr = result;
		}
	}

	return hr;
}

BOOL CSound::IsSoundPlaying()
{
	// Test DSBSTATUS_PLAYING. The previous "status % 1" was always zero, and
	// a missing buffer returned an HRESULT that callers read as TRUE.
	return sound_playback::AnyPlaying(m_apDSBuffer, m_dwNumBuffers) ? TRUE : FALSE;
}

HRESULT CWaveFile::ReadMMIO()
{
	this->m_pwfx = 0;
	if (mmioDescend(m_hmmio, &m_ckRiff, 0, 0))
		return E_FAIL;
	if (m_ckRiff.ckid != 1179011410 || m_ckRiff.fccType != 1163280727)
		return E_FAIL;

	_MMCKINFO ckIn{};
	ckIn.ckid = 544501094;

	if (mmioDescend(m_hmmio, &ckIn, &m_ckRiff, 0x10u))
		return E_FAIL;
	if (ckIn.cksize < 0x10)
		return E_FAIL;

	pcmwaveformat_tag pcmWaveFormat{};
	if (mmioRead(m_hmmio, (HPSTR)&pcmWaveFormat, 16) != 16)
		return E_FAIL;

	// Non-PCM formats carry cbSize extra bytes after WAVEFORMATEX. Allocate
	// them with the structure and require them to fit inside the fmt chunk.
	const WORD formatTag = pcmWaveFormat.wf.wFormatTag;
	WORD cbExtraBytes = 0;
	if (wave_format::HasExtraSize(formatTag, ckIn.cksize) &&
		mmioRead(m_hmmio, (HPSTR)&cbExtraBytes, 2) != 2)
		return E_FAIL;
	if (formatTag == wave_format::PcmTag)
		cbExtraBytes = 0;

	const size_t formatBytes = wave_format::AllocationBytes(formatTag, ckIn.cksize, cbExtraBytes);
	if (formatBytes == 0)
		return E_FAIL;

	BYTE* storage = new (std::nothrow) BYTE[formatBytes]();
	if (!storage)
		return E_FAIL;
	m_pwfx = reinterpret_cast<WAVEFORMATEX*>(storage);
	memcpy(storage, &pcmWaveFormat, 0x10u);
	m_pwfx->cbSize = cbExtraBytes;

	if (cbExtraBytes != 0 &&
		mmioRead(m_hmmio, (HPSTR)(storage + sizeof(WAVEFORMATEX)), cbExtraBytes) != cbExtraBytes)
	{
		FreeWaveFormat(m_pwfx);
		return E_FAIL;
	}

	if (!mmioAscend(m_hmmio, &ckIn, 0))
		return S_OK;

	FreeWaveFormat(m_pwfx);
	return E_FAIL;
}

CWaveFile::CWaveFile() = default;

CWaveFile::~CWaveFile()
{
	Close();

	FreeWaveFormat(m_pwfx);
}

HRESULT CWaveFile::Open(LPTSTR strFileName)
{
	const HRESULT closed = Close();
	if (FAILED(closed)) return closed;
	FreeWaveFormat(m_pwfx);
	m_dwSize = 0;

	if (!strFileName)
		return E_INVALIDARG;

	m_hmmio = mmioOpenA(strFileName, 0, MMIO_ALLOCBUF);

	if (!m_hmmio)
	{
		HRSRC__* hResInfo = FindResourceA(NULL, strFileName, "WAVE");
		if (!hResInfo)
		{
			hResInfo = FindResourceA(NULL, strFileName, "WAV");
			if (!hResInfo)
				return E_FAIL;
		}

		HGLOBAL hResData = LoadResource(NULL, hResInfo);
		if (!hResData)
			return E_FAIL;

		DWORD dwSize = SizeofResource(NULL, hResInfo);
		if (!dwSize)
			return E_FAIL;

		char* pvRes = (char*)LockResource(hResData);
		if (!pvRes)
			return E_FAIL;

		m_resourceBuffer = std::make_unique<char[]>(dwSize);
		memcpy(m_resourceBuffer.get(), pvRes, dwSize);

		_MMIOINFO mmioInfo{};
		mmioInfo.fccIOProc = FOURCC_MEM;
		mmioInfo.cchBuffer = dwSize;
		mmioInfo.pchBuffer = m_resourceBuffer.get();

		m_hmmio = mmioOpenA(NULL, &mmioInfo, MMIO_ALLOCBUF);
		if (!m_hmmio)
		{
			m_resourceBuffer.reset();
			return E_FAIL;
		}
	}

	HRESULT hr = ReadMMIO();
	if (SUCCEEDED(hr)) hr = ResetFile();
	if (FAILED(hr))
	{
		Close();
		FreeWaveFormat(m_pwfx);
		return hr;
	}

	m_dwSize = m_ck.cksize;

	return S_OK;
}

HRESULT CWaveFile::Close()
{
	const auto handle = std::exchange(m_hmmio, nullptr);
	if (!handle) return S_OK;

	const auto error = mmioClose(handle, 0);
	m_resourceBuffer.reset();
	return error == MMSYSERR_NOERROR ? S_OK : E_FAIL;
}

HRESULT CWaveFile::Read(BYTE* pBuffer, DWORD dwSizeToRead, DWORD* pdwSizeRead)
{
	if (m_hmmio)
	{
		if (pBuffer && pdwSizeRead)
		{
			if(pdwSizeRead)
				*pdwSizeRead = 0;

			_MMIOINFO mmioinfoIn{};
			if (mmioGetInfo(m_hmmio, &mmioinfoIn, 0))
				return E_FAIL;

			unsigned int cbDataIn = dwSizeToRead;
			if (dwSizeToRead > m_ck.cksize)
				cbDataIn = m_ck.cksize;

			m_ck.cksize -= cbDataIn;

			for (DWORD cT = 0; cT < cbDataIn; ++cT)
			{
				if (mmioinfoIn.pchNext == mmioinfoIn.pchEndRead)
				{
					if (mmioAdvance(m_hmmio, &mmioinfoIn, 0))
						return E_FAIL;

					if (mmioinfoIn.pchNext == mmioinfoIn.pchEndRead)
						return E_FAIL;
				}

				pBuffer[cT] = *mmioinfoIn.pchNext;
				++mmioinfoIn.pchNext;
			}

			if (mmioSetInfo(m_hmmio, &mmioinfoIn, 0))
				return E_FAIL;

			if (pdwSizeRead)
				*pdwSizeRead = cbDataIn;

			return S_OK;
		}

		return E_INVALIDARG;
	}

	return DDERR_NOTINITIALIZED;
}

DWORD CWaveFile::GetSize()
{
	return m_dwSize;
}

HRESULT CWaveFile::ResetFile()
{
	if (!m_hmmio)
		return DDERR_NOTINITIALIZED;

	if (mmioSeek(m_hmmio, m_ckRiff.dwDataOffset + 4, 0) == -1)
		return E_FAIL;

	m_ck.ckid = 1635017060;
	if (mmioDescend(m_hmmio, &m_ck, &m_ckRiff, 16))
		return E_FAIL;

	return S_OK;
}
