#include "pch.h"
#include "D3DDevice.h"
#include "AdapterQuirks.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "ScreenshotJpeg.h"
#include <vector>

int D3DDevice::m_bDxt = 1;
int D3DDevice::m_nMipMap = 20;

void D3DDevice::ApplyAdapterQuirks(const adapter_quirks::Detected& quirks)
{
	m_iVGAID = quirks.vgaId;
	m_bNVIDIA = quirks.nvidia;
	m_bTNT = quirks.tnt;
	m_bSavage = quirks.savage;
	m_bG400 = quirks.g400;
	m_bIntel = quirks.intel;
}

D3DDevice::D3DDevice()
{
	m_hWnd = nullptr;
	m_bWindowed = true;
	m_iVGAID = -1;
	m_bSavage = 0;
	m_bNVIDIA = 0;
	m_bIntel = 0;
	m_bG400 = 0;
	m_fTime = 0;
	m_fElapsedTime = 0;
	m_fFPS = 0;
	Pause(true);
}

D3DDevice::~D3DDevice() = default;

int D3DDevice::Initialize(HWND hWnd)
{
	if (!m_hWnd)
		m_hWnd = hWnd;
	const HRESULT result = OneTimeSceneInit();
	return FAILED(result) ? DisplayErrorMsg(result, MSGERR_APPMUSTEXIT) : S_OK;
}

void D3DDevice::Pause(bool bPause)
{
	static DWORD dwAppPausedCount = 0;

	dwAppPausedCount += (bPause ? +1 : -1);
	g_pApp->m_bActive = dwAppPausedCount == 0;
}

HRESULT D3DDevice::DisplayErrorMsg(HRESULT hr, unsigned int dwType)
{
	static bool s_bFatalErrorReported = false;
	TCHAR strMsg[512];

	// If a fatal error message has already been reported, the app
	// is already shutting down, so don't show more error messages.
	if (s_bFatalErrorReported)
		return hr;

	switch (hr)
	{
	case D3DAPPERR_NODIRECT3D:
		_tcscpy(strMsg, _T("Could not initialize Direct3D. You may\n")
			_T("want to check that the latest version of\n")
			_T("DirectX is correctly installed on your\n")
			_T("system.  Also make sure that this program\n")
			_T("was compiled with header files that match\n")
			_T("the installed DirectX DLLs."));
		break;

	case D3DAPPERR_NOCOMPATIBLEDEVICES:
		_tcscpy(strMsg, _T("Could not find any compatible Direct3D\n")
			_T("devices."));
		break;

	case D3DAPPERR_NOWINDOWABLEDEVICES:
		_tcscpy(strMsg, _T("This sample cannot run in a desktop\n")
			_T("window with the current display settings.\n")
			_T("Please change your desktop settings to a\n")
			_T("16- or 32-bit display mode and re-run this\n")
			_T("sample."));
		break;

	case D3DAPPERR_NOHARDWAREDEVICE:
		_tcscpy(strMsg, _T("No hardware-accelerated Direct3D devices\n")
			_T("were found."));
		break;

	case D3DAPPERR_HALNOTCOMPATIBLE:
		_tcscpy(strMsg, _T("This sample requires functionality that is\n")
			_T("not available on your Direct3D hardware\n")
			_T("accelerator."));
		break;

	case D3DAPPERR_NOWINDOWEDHAL:
		_tcscpy(strMsg, _T("Your Direct3D hardware accelerator cannot\n")
			_T("render into a window.\n")
			_T("Press F2 while the app is running to see a\n")
			_T("list of available devices and modes."));
		break;

	case D3DAPPERR_NODESKTOPHAL:
		_tcscpy(strMsg, _T("Your Direct3D hardware accelerator cannot\n")
			_T("render into a window with the current\n")
			_T("desktop display settings.\n")
			_T("Press F2 while the app is running to see a\n")
			_T("list of available devices and modes."));
		break;

	case D3DAPPERR_NOHALTHISMODE:
		_tcscpy(strMsg, _T("This sample requires functionality that is\n")
			_T("not available on your Direct3D hardware\n")
			_T("accelerator with the current desktop display\n")
			_T("settings.\n")
			_T("Press F2 while the app is running to see a\n")
			_T("list of available devices and modes."));
		break;

	case D3DAPPERR_MEDIANOTFOUND:
	case HRESULT_FROM_WIN32(ERROR_FILE_NOT_FOUND):
		_tcscpy(strMsg, _T("Could not load required media."));
		break;

	case D3DAPPERR_RESETFAILED:
		_tcscpy(strMsg, _T("Could not reset the Direct3D device."));
		break;

	case D3DAPPERR_NONZEROREFCOUNT:
		_tcscpy(strMsg, _T("A D3D object has a non-zero reference\n")
			_T("count (meaning things were not properly\n")
			_T("cleaned up)."));
		break;

	case D3DAPPERR_NULLREFDEVICE:
		_tcscpy(strMsg, _T("Warning: Nothing will be rendered.\n")
			_T("The reference rendering device was selected, but your\n")
			_T("computer only has a reduced-functionality reference device\n")
			_T("installed.  Install the DirectX SDK to get the full\n")
			_T("reference device.\n"));
		break;

	case E_OUTOFMEMORY:
		_tcscpy(strMsg, _T("Not enough memory."));
		break;


	default:
		_tcscpy(strMsg, _T("Generic application error. Enable\n")
			_T("debug output for detailed information."));
	}

	if (MSGERR_APPMUSTEXIT == dwType)
	{
		s_bFatalErrorReported = true;
		_tcscat(strMsg, _T("\n\nThis sample will now exit."));
		MessageBox(NULL, strMsg, "Error", MB_ICONERROR | MB_OK);

		// Close the window after the caller unwinds. A synchronous close ran
		// the full application teardown inside this object's own method and
		// deleted the device that the caller still used.
		if (m_hWnd)
			PostMessage(m_hWnd, WM_CLOSE, 0, 0);
	}
	else
	{
		if (MSGWARN_SWITCHEDTOREF == dwType)
			_tcscat(strMsg, _T("\n\nSwitching to the reference rasterizer,\n")
				_T("a software device that implements the entire\n")
				_T("Direct3D feature set, but runs very slowly."));
		MessageBox(NULL, strMsg, "Error", MB_ICONWARNING | MB_OK);
	}

	return hr;
}


HRESULT D3DDevice::OneTimeSceneInit()
{
	return 0;
}

HRESULT D3DDevice::InitDeviceObjects()
{
	return 0;
}

HRESULT D3DDevice::RestoreDeviceObjects()
{
	return 0;
}

HRESULT D3DDevice::FrameMove()
{
	return 0;
}

HRESULT D3DDevice::Render()
{
	return 0;
}

HRESULT D3DDevice::InvalidateDeviceObjects()
{
	return 0;
}

HRESULT D3DDevice::DeleteDeviceObjects()
{
	return 0;
}

HRESULT D3DDevice::FinalCleanup()
{
	return 0;
}

HRESULT D3DDevice::SaveScreenshot(UINT width, UINT height, const std::vector<std::uint8_t>& pixels)
{
	return SaveNextBgr24Jpeg(L"ScreenShot", width, height, pixels);
}
