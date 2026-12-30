#include "pch.h"
#include "DirShow.h"
#include "DirShowGraph.h"
#include "TMGlobal.h"
#include "../../application/AssetLoadValidation.h"
#include <memory>
#include <new>

int DS_SOUND_MANAGER::m_nMusicIndex = -1;
char DS_SOUND_MANAGER::m_szMusicPathOrigin[13][256] = {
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
	"music\\khepraBoss.mp3"
};

char DS_SOUND_MANAGER::m_szMusicPath[13][256] = {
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
	"music\\khepraBoss.mp3"
};

static_assert(dirshow_graph::kAbortEvent == EC_ERRORABORT &&
	dirshow_graph::kStoppedEvent == EC_STREAM_ERROR_STOPPED &&
	dirshow_graph::kCompleteEvent == EC_COMPLETE,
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

HRESULT DS_SOUND_CHANNEL::OnEvent(LPARAM notification)
{
	if (!media_event || !g_pApp || !m_notification || notification != m_notification)
		return S_FALSE;

	const auto batch = dirshow_graph::DrainEvents(*media_event);
	switch (dirshow_graph::Decide(batch, m_completionPending))
	{
	case dirshow_graph::Playback::Keep:
		return S_FALSE;
	case dirshow_graph::Playback::Continue:
		if (PostMessageA(g_pApp->GetSafeHwnd(), WM_USER + 101, 0, notification))
			return S_FALSE;
		[[fallthrough]];
	case dirshow_graph::Playback::Fail:
		Stop();
		return E_FAIL;
	case dirshow_graph::Playback::Loop:
		break;
	}

	HRESULT result = Stop();
	if (SUCCEEDED(result))
		result = SetPosition(0ll);
	return SUCCEEDED(result) ? RunLoop(g_pApp->GetSafeHwnd()) : result;
}

IGraphBuilder* DS_SOUND_CHANNEL::GetGraphBuilder()
{
	return graph_builder;
}

HRESULT DS_SOUND_CHANNEL::SetVolume(long vol)
{
	return basic_audio ? basic_audio->put_Volume(vol) : E_FAIL;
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
	m_completionPending = false;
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

HRESULT DS_SOUND_CHANNEL::SetPosition(long long pos)
{
	return media_seeking ? media_seeking->SetPositions(&pos, 1u, &pos, 0) : E_FAIL;
}

DS_SOUND_MANAGER::DS_SOUND_MANAGER(int channel_num, int lBGMVolume)
	: m_lBGMVolume(lBGMVolume), channels(nullptr), init_flag(false), channel_num(0)
{
	if (channel_num < 1)
		return;
	channels = new (std::nothrow) DS_SOUND_CHANNEL[channel_num];
	if (channels)
	{
		this->channel_num = channel_num;
		init_flag = true;
	}
}

DS_SOUND_MANAGER::~DS_SOUND_MANAGER()
{
	if (channels)
		delete[] channels;
}

int DS_SOUND_MANAGER::PlayBGM(const char* path)
{
	if (!init_flag || !path || !*path)
		return -1;

	auto& playback = channels[0];
	auto graph_builder = playback.GetGraphBuilder();
	if (!graph_builder)
		return -1;

	struct _stat64i32 temp;
	if (_stat64i32(path, &temp))
		return -1;

	wchar_t wFileName[260];
	if (!MultiByteToWideChar(0, 0, path, -1, wFileName, _countof(wFileName)))
		return -1;

	if (!playback.CleanGraph())
		return -1;

	IBaseFilter* temp_filter = nullptr;
	IPin* pPin = nullptr;
	HRESULT result = graph_builder->AddSourceFilter(wFileName, wFileName, &temp_filter);
	if (SUCCEEDED(result))
		result = temp_filter ? temp_filter->FindPin(L"Output", &pPin) : E_FAIL;
	if (SUCCEEDED(result))
		result = pPin ? graph_builder->Render(pPin) : E_FAIL;
	dirshow_graph::ReleaseAll(pPin, temp_filter);

	if (SUCCEEDED(result))
	{
		const long volume = g_pApp->m_binactive ? m_lBGMVolume : -10000;
		result = playback.SetVolume(volume);
	}
	if (SUCCEEDED(result))
	{
		playback.SetPosition(0ll);
		result = playback.RunLoop(g_pApp->GetSafeHwnd());
	}
	if (FAILED(result))
	{
		playback.CleanGraph();
		return -1;
	}

	return 0;
}

void DS_SOUND_MANAGER::PlayMusic(int nIndex)
{
	if (!init_flag || nIndex < 0 || nIndex >= 13 || nIndex == m_nMusicIndex)
		return;
	const DWORD now = timeGetTime();
	if (nIndex == m_failedMusicIndex && now - m_musicFailedAt < 1000u)
		return;

	if (SUCCEEDED(StopBGM()))
	{
		m_nMusicIndex = -1;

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

void DS_SOUND_MANAGER::OnEvent(LPARAM notification)
{
	if (init_flag && FAILED(channels->OnEvent(notification)))
	{
		m_failedMusicIndex = m_nMusicIndex;
		m_musicFailedAt = timeGetTime();
		m_nMusicIndex = -1;
	}
}

HRESULT DS_SOUND_MANAGER::StopBGM()
{
	return init_flag ? channels->Stop() : E_FAIL;
}

HRESULT DS_SOUND_MANAGER::SetVolume(const int which, const int vol)
{
	if (!init_flag)
		return E_FAIL;
	if (which < 0 || which >= channel_num)
		return E_INVALIDARG;
	return channels[which].SetVolume(vol);
}
