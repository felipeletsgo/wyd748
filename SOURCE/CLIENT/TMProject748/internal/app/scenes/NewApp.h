#pragma once
#include "ExtractedFlow.h"
#include "ComApartment.h"

class EventTranslator;
class RenderDevice;
class CSoundManager;
class DS_SOUND_MANAGER;
class TimerManager;
class ObjectManager;
class CPSock;

struct SaveUpdatAndConfig
{
    short Version;
    short Config[14];
};

class NewApp
{
public:
    NewApp();
    virtual ~NewApp();

    virtual HRESULT Initialize(HINSTANCE hInstance, int nFull);
    HRESULT InitDevice();
    void InitMusicList();
    virtual HRESULT Finalize();
    virtual DWORD Run();
    virtual HRESULT RenderScene();
    // Writes one opt-in perf_trace sample (WYD_PERF_LOG).
    void WritePerfSample();
    // True when the window is unfocused or minimized (light profile).
    bool IsIdleWindow() const;
    virtual void SetObjectManager(ObjectManager* pManager);
    virtual EventTranslator* GetEventTranslator();

    HWND GetSafeHwnd();
    void MixHelp();
    HRESULT MsgProc(HWND hWnd, DWORD uMsg, DWORD wParam, int lParam);


public:
    HWND m_hWnd;
    int m_bActive;
    unsigned int m_dwScreenWidth;
    unsigned int m_dwScreenHeight;
    unsigned int m_dwColorBit;
    int m_bwFullScreen;
    char m_szServerIP[128];
    RenderDevice* m_pRenderDevice;
    CSoundManager* m_pSoundManager;
    DS_SOUND_MANAGER* m_pBGMManager;
    EventTranslator* m_pEventTranslator;
    TimerManager* m_pTimerManager;
    ObjectManager* m_pObjectManager;
    CPSock* m_pSocketManager;
    int m_nSound;
    int m_nMusic;
    int m_nCameraView;
    bool m_binactive;

private:
	static constexpr DWORD WindowedStyle = WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX;

	// The UI thread's single-threaded apartment for the application lifetime.
	// Initialized before ShellExecute, DirectShow and WebView2; released after
	// Finalize and the destructor body. A store window close therefore never
	// drops the last apartment reference while WebView2 work can be pending.
	com_apartment::Reference m_comApartment{COINIT_APARTMENTTHREADED};

	// Helpers extracted from NewApp::MsgProc.
	void OnInputLanguageChange(HWND& hWnd);
	bool SetNativeFullscreen(bool enabled);
	void ForwardNativeMouse(HWND window, DWORD message, DWORD keys, int position);
	WINDOWPLACEMENT m_windowedPlacement{sizeof(WINDOWPLACEMENT)};
	ExtractedFlow OnKeyDownMessage(DWORD& wParam, bool wasDown);
	ExtractedFlow OnNetworkMessage(DWORD& wParam, int& lParam);
	HRESULT OnCloseMessage(HWND& hWnd);
};
