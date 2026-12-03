#include "pch.h"
#include "DirShow.h"
#include "DirShowGraph.h"
#include "TMGlobal.h"
#include "../../application/AssetLoadValidation.h"
#include <memory>
#include <new>

int DS_SOUND_MANAGER::m_nMusicIndex = -1;
int DS_SOUND_MANAGER::m_nCastleIndex = -1;
char DS_SOUND_MANAGER::m_szMusicPathOrigin[15][256] = {
	"music\\login.mp3",
	"music\\town01.mp3",
	"music\\field01.mp3",
	"music\\town02.mp3",
	"music\\field02.mp3",
	"music\\dungeon01.mp3",
	"music\\kingdom.mp3",
	"music\\dungeon02.mp3",
	"music\\town03.mp3",
	"music\\field03.mp3",
	"music\\CastleWar.mp3",
	"music\\kepra.mp3",
	"music\\khepraBoss.mp3",
	"",
	""
};

char DS_SOUND_MANAGER::m_szMusicPath[15][256] = {
	"music\\login.mp3",
	"music\\town01.mp3",
	"music\\field01.mp3",
	"music\\town02.mp3",
	"music\\field02.mp3",
	"music\\dungeon01.mp3",
	"music\\kingdom.mp3",
	"music\\dungeon02.mp3",
	"music\\town03.mp3",
	"music\\field03.mp3",
	"music\\CastleWar.mp3",
	"music\\kepra.mp3",
	"music\\khepraBoss.mp3",
	"",
	""
};

void ConvertBGM(const char* szFileName)
{
	static char byte_801BB0[172] =
	{
	  '\261', '\335', '\260', '\255', '\273', '\352', '\303', '\243', '\276', '\306', '\260', '\241', '\300', '\332', '\300', '\317', '\270', '\270', '\300', '\314', '\303', '\265', '\272',
	  '\300', '\272', '\274', '\274', '\366', '\267', '\317', '\276', '\306', '\270', '\247', '\264', '\344', '\260', '\355', '\275', '\305', '\272', '\361', '\307', '\317', '\261', '\270',
	  '\263', '\252', '\277', '\354', '\270', '\256', '\263', '\252', '\266', '\363', '\301', '\301', '\300', '\272', '\263', '\252', '\266', '\363', '\273', '\365', '\263', '\252', '\266',
	  '\363', '\300', '\307', '\276', '\356', '\270', '\260', '\300', '\314', '\264', '\302', '\300', '\317', '\302', '\357', '\300', '\317', '\276', '\356', '\263', '\263', '\264', '\317',
	  '\264', '\331', '\300', '\341', '\262', '\331', '\267', '\257', '\261', '\342', '\276', '\370', '\264', '\302', '\263', '\252', '\266', '\363', '\277', '\354', '\270', '\256', '\263',
	  '\252', '\266', '\363', '\301', '\301', '\300', '\272', '\263', '\252', '\266', '\363', '\271', '\253', '\261', '\303', '\310', '\255', '\271', '\253', '\261', '\303', '\310', '\255',
	  '\277', '\354', '\270', '\256', '\263', '\252', '\266', '\363', '\262', '\311', '\273', '\357', '\303', '\265', '\270', '\256', '\260', '\255', '\273', '\352', '\277', '\241', '\277',
	  '\354', '\270', '\256', '\263', '\252', '\266', '\363', '\262', '\311', '\0'
	};

	char source[MAX_PATH]{};
	if (!asset_load::BoneSourcePath(szFileName, source, sizeof(source))) return;
	const int handle = _open(source, _O_BINARY | _O_RDONLY);
	if (handle < 0) return;
	const int size = _filelength(handle);
	if (size <= 0) { _close(handle); return; }
	std::unique_ptr<unsigned char[]> buffer(new (std::nothrow) unsigned char[size]);
	const bool complete = buffer && _read(handle, buffer.get(), size) == size;
	_close(handle);
	if (!complete) return;
	const std::size_t keySize = sizeof(byte_801BB0) - 1;
	for (int i = 0; i < size; ++i)
		buffer[i] = static_cast<unsigned char>(buffer[i] - static_cast<unsigned char>(byte_801BB0[i % keySize]));

	// Never truncate the destination until a complete sibling file is durable.
	char temporary[MAX_PATH]{};
	if (std::strlen(szFileName) + 5 >= sizeof(temporary)) return;
	sprintf_s(temporary, "%s.tmp", szFileName);
	const int output = _open(temporary, _O_BINARY | _O_WRONLY | _O_CREAT | _O_EXCL, _S_IREAD | _S_IWRITE);
	if (output < 0) return;
	const bool written = _write(output, buffer.get(), size) == size && _commit(output) == 0;
	const bool closed = _close(output) == 0;
	if (!written || !closed || !MoveFileExA(temporary, szFileName, MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH))
		_unlink(temporary);
}

static_assert(dirshow_graph::kCompleteEvent == EC_COMPLETE,
	"graph event drain must use the DirectShow completion code");

DS_SOUND_CHANNEL::DS_SOUND_CHANNEL()
{
	// Every interface starts null (DirShow.h). A failed step leaves no
	// indeterminate pointer for the destructor to release. The apartment
	// member balances only a successful CoInitializeEx; an existing apartment
	// of another model still permits the graph.
	if (FAILED(CoCreateInstance(CLSID_FilterGraph, nullptr, CLSCTX_INPROC_SERVER | CLSCTX_INPROC_HANDLER, IID_IGraphBuilder, (LPVOID*)&graph_builder)))
	{
		graph_builder = nullptr;
		init_flag = false;
	}
	else if (!graph_builder || !dirshow_graph::QueryAll(*graph_builder,
		media_control, media_seeking, basic_audio, media_event))
	{
		init_flag = false;
	}
	else
	{
		init_flag = true;
	}
}

DS_SOUND_CHANNEL::~DS_SOUND_CHANNEL()
{
	CleanGraph();
	// The apartment member is released after this body.
	ReleaseInterfaces();
}

void DS_SOUND_CHANNEL::ReleaseInterfaces()
{
	init_flag = false;
	dirshow_graph::ReleaseAll(media_event, basic_audio, media_seeking, media_control, graph_builder);
}

void DS_SOUND_CHANNEL::InitClass()
{
	// Not used. The apartment reference stays owned by the channel lifetime.
	CleanGraph();
	ReleaseInterfaces();
}

char DS_SOUND_CHANNEL::CleanGraph()
{
	if (!init_flag || !graph_builder)
		return 0;

	if (FAILED(Stop()))
		return 0;

	IEnumFilters* pFilterEnum = nullptr;
	if (FAILED(graph_builder->EnumFilters(&pFilterEnum)) || !pFilterEnum)
		return 0;

	// Collect first: removing a filter during enumeration invalidates it.
	auto filters = dirshow_graph::CollectFilters<IBaseFilter>(*pFilterEnum);
	SAFE_RELEASE(pFilterEnum);
	dirshow_graph::RemoveAndRelease(*graph_builder, filters);

	return 1;
}

bool DS_SOUND_CHANNEL::HasFilter(IBaseFilter* filter)
{
	// not used
	return false;
}

FILTER_STATE DS_SOUND_CHANNEL::GetState()
{
	// not used
	return FILTER_STATE();
}

HRESULT DS_SOUND_CHANNEL::OnEvent(LPARAM notification)
{
	if (!m_notification || notification != m_notification || !dirshow_graph::DrainEvents(*media_event))
		return S_FALSE;

	HRESULT result = Stop();
	if (SUCCEEDED(result))
		result = SetPosition(0ll);
	return SUCCEEDED(result) ? RunLoop(g_pApp->GetSafeHwnd()) : result;
}

IGraphBuilder* DS_SOUND_CHANNEL::GetGraphBuilder()
{
	return graph_builder;
}

HRESULT DS_SOUND_CHANNEL::GetVolume(long* vol)
{
	return basic_audio ? basic_audio->get_Volume(vol) : E_FAIL;
}

HRESULT DS_SOUND_CHANNEL::SetVolume(long vol)
{
	return basic_audio ? basic_audio->put_Volume(vol) : E_FAIL;
}

HRESULT DS_SOUND_CHANNEL::SetBalance(long bal)
{
	return basic_audio ? basic_audio->put_Balance(bal) : E_FAIL;
}

HRESULT DS_SOUND_CHANNEL::Run()
{
	return media_control ? media_control->Run() : E_FAIL;
}

HRESULT DS_SOUND_CHANNEL::RunLoop(HWND window)
{
	if (!init_flag || !window)
		return E_FAIL;

	// A queued window message can outlive both a track and its manager.
	static ULONG_PTR nextNotification = 0;
	if (++nextNotification == 0)
		++nextNotification;
	const auto notification = static_cast<LPARAM>(nextNotification);

	dirshow_graph::DrainEvents(*media_event);
	const HRESULT registered = media_event->SetNotifyWindow(reinterpret_cast<OAHWND>(window),
		WM_USER + 101, notification);
	if (FAILED(registered))
		return registered;

	m_notification = notification;
	const HRESULT result = Run();
	if (FAILED(result))
		Stop();
	return result;
}

HRESULT DS_SOUND_CHANNEL::Stop()
{
	if (m_notification)
	{
		m_notification = 0;
		media_event->SetNotifyWindow(0, 0, 0);
	}
	const HRESULT result = media_control ? media_control->Stop() : E_FAIL;
	if (media_event)
		dirshow_graph::DrainEvents(*media_event);
	return result;
}

HRESULT DS_SOUND_CHANNEL::Pause()
{
	return media_control ? media_control->Pause() : E_FAIL;
}

HRESULT DS_SOUND_CHANNEL::SetPosition(long long pos)
{
	return media_seeking ? media_seeking->SetPositions(&pos, 1u, &pos, 0) : E_FAIL;
}

DS_SOUND_MANAGER::DS_SOUND_MANAGER(int channel_num, int lBGMVolume)
{
	m_hwndASFPlayer = NULL;

//	int* block = new int[24 * channel_num | -((24 * channel_num >> 32) != 0) + 4];
	channels = new DS_SOUND_CHANNEL[channel_num];

	if (channels && channel_num >= 1)
	{
		this->channel_num = channel_num;
		cur_channel = 1;
		init_flag = 1;
		m_lBGMVolume = lBGMVolume;
	}
	else
		init_flag = 0;
}

DS_SOUND_MANAGER::~DS_SOUND_MANAGER()
{
	if (channels)
		delete[] channels;

	if (m_szMusicPathOrigin[13][0])
		DeleteFileA(m_szMusicPathOrigin[13]);
	if (m_szMusicPathOrigin[14][0])
		DeleteFileA(m_szMusicPathOrigin[14]);
}

void DS_SOUND_MANAGER::InitClass(int channel_num)
{
	// not used
	if (channels)
	{
		delete[] channels;

		channels = nullptr;
	}
}

int DS_SOUND_MANAGER::PlaySoundA(const char* path, const bool BGM_flag)
{
	auto patha = path;
	if (!init_flag)
		return -1;

	int channel = 0;
	if (BGM_flag == 1)
		channel = 0;
	else
	{
		if (channel_num < 2)
			return -1;

		channel = cur_channel;
	}

	auto graph_builder = channels[channel].GetGraphBuilder();
	if (!graph_builder)
		return -1;

	struct _stat64i32 temp;
	if (_stat64i32(patha, &temp))
		return -1;

	wchar_t wFileName[260];
	MultiByteToWideChar(0, 0, patha, -1, wFileName, sizeof(wFileName) / 2);

	if (channel && channels[channel].Stop())
		return -1;

	if (!channels[channel].CleanGraph())
		return -1;

	IBaseFilter* temp_filter = nullptr;
	if (FAILED(graph_builder->AddSourceFilter(wFileName, wFileName, &temp_filter)) || !temp_filter)
		return -1;

	// The graph keeps its own filter reference; release this one on every path.
	IPin* pPin = nullptr;
	if (FAILED(temp_filter->FindPin(L"Output", &pPin)) || !pPin)
	{
		SAFE_RELEASE(temp_filter);
		return -1;
	}

	if (FAILED(graph_builder->Render(pPin)))
	{
		SAFE_RELEASE(pPin);
		SAFE_RELEASE(temp_filter);
		return -1;
	}

	SAFE_RELEASE(pPin);
	SAFE_RELEASE(temp_filter);

	if (BGM_flag)
	{
		const long volume = g_pApp->m_binactive ? m_lBGMVolume : -10000;
		if (FAILED(channels[channel].SetVolume(volume)))
		{
			channels[channel].CleanGraph();
			return -1;
		}
	}
	channels[channel].SetPosition(0ll);
	const HRESULT result = BGM_flag
		? channels[channel].RunLoop(g_pApp->GetSafeHwnd()) : channels[channel].Run();
	if (FAILED(result))
		return -1;

	if (BGM_flag == 1)
		return 0;

	auto play_channel = cur_channel;
	if (cur_channel + 1 == channel_num)
		cur_channel = 1;
	else
		++cur_channel;

	return play_channel;
}

int DS_SOUND_MANAGER::PlayBGM(const char* path)
{
	return PlaySoundA(path, 1);
}

void DS_SOUND_MANAGER::PlayMusic(int nIndex)
{
	if (!init_flag || nIndex < 0 || nIndex >= 15 || nIndex == m_nMusicIndex)
		return;
	const DWORD now = timeGetTime();
	if (nIndex == m_failedMusicIndex && now - m_musicFailedAt < 1000u)
		return;

	if (SUCCEEDED(StopBGM()))
	{
		m_nMusicIndex = -1;

		if (nIndex == 13)
			ConvertBGM(m_szMusicPathOrigin[13]);
		else if (nIndex == 14)
			ConvertBGM(m_szMusicPathOrigin[14]);

		struct _stat64i32 temp;
		const char* path = _stat64i32(m_szMusicPath[nIndex], &temp)
			? m_szMusicPathOrigin[nIndex] : m_szMusicPath[nIndex];
		if (PlayBGM(path) == 0)
		{
			m_nMusicIndex = nIndex;
			m_failedMusicIndex = -1;
			return;
		}
	}
	m_failedMusicIndex = nIndex;
	m_musicFailedAt = timeGetTime();
}

void DS_SOUND_MANAGER::PlayMusic2(int nIndex)
{
	m_nCastleIndex = nIndex;

	if (nIndex >= 0 && nIndex < 15)
	{
		StopBGM();

		if (nIndex == 13)
			ConvertBGM(m_szMusicPathOrigin[13]);
		else if (nIndex == 14)
			ConvertBGM(m_szMusicPathOrigin[14]);

		struct _stat64i32 temp;
		if (_stat64i32(m_szMusicPath[nIndex], &temp))
			PlayBGM(m_szMusicPathOrigin[nIndex]);
		else
			PlayBGM(m_szMusicPath[nIndex]);
	}
}

void DS_SOUND_MANAGER::PlayASF(char* szURL)
{
	// not used
}

void DS_SOUND_MANAGER::StopASF()
{
	// not used
}

void DS_SOUND_MANAGER::OnEvent(LPARAM notification)
{
	if (init_flag && FAILED(channels->OnEvent(notification)))
		m_nMusicIndex = -1;
}

HRESULT DS_SOUND_MANAGER::RunAll()
{
	// not used
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::StopAll()
{
	// not used
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::PauseAll()
{
	// not used
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::RunSounds()
{
	// not used
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::StopSounds()
{
	// not used
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::PauseSounds()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::StopBGM()
{
	return channels->Stop();
}

HRESULT DS_SOUND_MANAGER::Run()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::Stop()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::Pause()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::SetEntVolume()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::SetEntBalance()
{
	return E_NOTIMPL;
}

HRESULT DS_SOUND_MANAGER::SetVolume(const int which, const int vol)
{
	return channels[which].SetVolume(vol);
}

int DS_SOUND_MANAGER::GetVolume(const int which)
{
	// A failed query reports full volume, so callers still apply the
	// configured BGM volume instead of reading an indeterminate value.
	long vol = 0;
	if (FAILED(channels[which].GetVolume(&vol)))
		return 0;

	return vol;
}
