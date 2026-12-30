#include "pch.h"
#include "D3DDevice.h"
#include "TMLog.h"
#include "ScreenshotJpeg.h"
#include <vector>

int D3DDevice::m_bDxt = 1;
int D3DDevice::m_nMipMap = 20;

D3DDevice::D3DDevice()
{
	m_hWnd = nullptr;
	m_fFPS = 0;
}

D3DDevice::~D3DDevice() = default;

int D3DDevice::Initialize(HWND hWnd)
{
	if (!m_hWnd)
		m_hWnd = hWnd;
	return S_OK;
}


HRESULT D3DDevice::SaveScreenshot(UINT width, UINT height, const std::vector<std::uint8_t>& pixels)
{
	return SaveNextBgr24Jpeg(L"ScreenShot", width, height, pixels);
}
