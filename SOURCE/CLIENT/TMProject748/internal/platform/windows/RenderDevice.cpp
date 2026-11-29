#include "pch.h"
#include "TextureManager.h"
#include "MeshManager.h"
#include "TMFont2.h"
#include "RenderDevice.h"
#include "FontGdiResources.h"
#include "DeviceFrame.h"
#include "DisplayModeQuery.h"
#include "TMGlobal.h"
#include "TMLog.h"
#include "PerfTrace.h"
#include "TMSky.h"
#include "TMFieldScene.h"
#include "TMCamera.h"
#include "TMMesh.h"
#include "../../render/d3d11/FrameRenderer11.h"
#include "ScreenshotPixels.h"

int RenderDevice::m_nBright = 50;
DWORD RenderDevice::m_dwCurrScreenX = 965;
DWORD RenderDevice::m_dwCurrScreenY = 600;
DWORD RenderDevice::m_dwCurrBpp = 32;
DWORD RenderDevice::m_dwCurrRefreshRate = 60;
int RenderDevice::m_nFontSize = 12;
int RenderDevice::m_nLargeFontSize = 40;
int RenderDevice::m_nFontTextureSize = 512;
int RenderDevice::m_nFontTextureSizeY = 64;
float RenderDevice::m_fWidthRatio = 1.0f;
float RenderDevice::m_fHeightRatio = 1.0f;
float RenderDevice::m_fUIScaleX = 1.0f;
float RenderDevice::m_fUIScaleY = 1.0f;
const GeomControl* RenderDevice::m_pTextureRotationControl = nullptr;
float RenderDevice::m_fTextureRotation = 0.0f;
float RenderDevice::m_fFOVY = 0.25f;
int RenderDevice::m_bCameraRot = 1;
int RenderDevice::m_bDungeon = 0;

RenderDevice::RenderDevice(DWORD dwScreenWidth, DWORD dwScreenHeight, DWORD dwBitCount, int bFullScreen)
{
	m_pFont = nullptr;
	m_pTextureManager = nullptr;
	m_pMeshManager = nullptr;

	m_dwClearColor = 0;
	m_dwActualClearColor = m_dwClearColor;
	m_dwScreenWidth = dwScreenWidth;
	m_dwScreenHeight = dwScreenHeight;
	m_dwBitCount = dwBitCount;
	m_bFull = bFullScreen;
	m_nWidthShift = 0;
	m_nHeightShift = 0;
	m_bLoadMeshManager = 0;
	m_fFPS = 0.0f;
	m_fFogStart = 60.0f;
	m_fFogEnd = 156.0f;
	m_dwStartTime = 0;
	m_bFog = 1;
	m_bShowEffects = 0;

	RenderDevice::m_fWidthRatio = (float)m_dwScreenWidth / WYD748_UI_BASE_WIDTH;
	RenderDevice::m_fHeightRatio = (float)m_dwScreenHeight / WYD748_UI_BASE_HEIGHT;

	m_bSavage = 0;


	memset(m_dwRenderStateList, -1, sizeof(m_dwRenderStateList));
	memset(&m_hbmBitmap, 0, sizeof(m_hbmBitmap));
	memset(&m_hDC, 0, sizeof(m_hDC));
	memset(&m_hFont, 0, sizeof(m_hFont));
	memset(&m_bmi, 0, sizeof(m_bmi));
	memset(&m_pBitmapBits, 0, sizeof(m_pBitmapBits));


	for (int i = 0; i < 2; ++i)
	{
		memset(&m_light[i], 0, sizeof(m_light[i]));
		m_light[i].Type = D3DLIGHTTYPE::D3DLIGHT_DIRECTIONAL;
		m_light[i].Ambient.r = 0.0f;
		m_light[i].Ambient.g = 0.0f;
		m_light[i].Ambient.b = 0.0f;

		if (i == 0)
		{
			m_light[0].Direction = WydVECTOR3(-10.0f, 10.0f, -6.0f);
			
			WydVECTOR3 vecDir(m_light[0].Direction.x, m_light[0].Direction.y, m_light[0].Direction.z);
			WydVec3Normalize((WydVECTOR3*)&m_light[0].Direction, &vecDir);
		}
		else if (i == 1)
		{
			m_light[1].Direction = WydVECTOR3(10.0f, -14.0f, 6.0f);

			WydVECTOR3 vecDir(m_light[1].Direction.x, m_light[1].Direction.y, m_light[1].Direction.z);
			WydVec3Normalize((WydVECTOR3*)&m_light[1].Direction, &vecDir);
		}
	}


	m_colorLight.r = 1.0f;
	m_colorLight.g = 1.0f;
	m_colorLight.b = 1.0f;
	m_colorBackLight.r = 0.69f;
	m_colorBackLight.g = 0.69f;
	m_colorBackLight.b = 0.69f;

	m_vPickRayDir = WydVECTOR3(0.0f, 0.0f, 0.0f);
	m_vPickRayOrig = WydVECTOR3(0.0f, 0.0f, 0.0f);

	// TODO: add a throw here if the g_pDevice is not null
	g_pDevice = this;
}

RenderDevice::~RenderDevice()
{
	m_nativeFrame.reset();
	Finalize();
	g_pDevice = nullptr;
}

HRESULT RenderDevice::CheckNativeFrame(HRESULT result)
{
	if (FAILED(result) && !m_bRecoveryExitRequested) {
		m_bRecoveryExitRequested = true;
		LOG_WRITELOG("Native DX11 frame failed: HRESULT 0x%08lX\n", static_cast<unsigned long>(result));
		PostMessage(m_hWnd, WM_CLOSE, 0, 0);
	}
	return result;
}

void RenderDevice::SaveNativeFrame()
{
	UINT width = 0;
	UINT height = 0;
	std::vector<std::uint32_t> pixels;
	HRESULT result = m_nativeFrame->ReadFrame(width, height, pixels);
	if (result == S_FALSE) return;
	m_captureNativeFrame = false;
	if (result == S_OK) {
		std::vector<std::uint8_t> rows(pixels.size() * 3);
		for (UINT y = 0; y < height; ++y)
			screenshot_pixels::RowToBgr24(
				reinterpret_cast<const std::uint8_t*>(pixels.data() + static_cast<size_t>(y) * width),
				width, rows.data() + static_cast<size_t>(y) * width * 3);
		result = SaveScreenshot(width, height, rows);
	}
	if (FAILED(result))
		LOG_WRITELOG("Can't capture screen: 0x%08lX\r\n", static_cast<unsigned long>(result));
}

int RenderDevice::Initialize(HWND hWnd)
{
	if (D3DDevice::Initialize(hWnd) != S_OK)
		return 0;

	m_nativeFrame = std::make_unique<FrameRenderer11>(*this, m_dwScreenWidth, m_dwScreenHeight);
	if (FAILED(CheckNativeFrame(m_nativeFrame->Open(hWnd))))
		return 0;
	if (FAILED(RestoreDeviceObjects()))
		return 0;

	if (m_pTextureManager == nullptr)
	{
		m_pTextureManager = new TextureManager();

		if (!m_pTextureManager->InitTextureManager())
		{
			LOG_WRITELOG("Initialize Texture Manager Failed\r\n");
			return 0;
		}

		if (m_pMeshManager != nullptr)
			m_pMeshManager->RestoreDeviceObjects();
		// No renderer reads the imported bloom and accumulation targets. They
		// were the only DEFAULT-pool textures and made every Reset fail, so
		// the client no longer creates them.
	}

	if (m_pFont == nullptr)
	{
		m_pFont = new TMFont2();
	}


	if (!InitializeRenderingState())
	{
		LOG_WRITELOG("Error Rendering State\r\n");
		return 0;
	}

	m_MiniMapVertex2[0].position = m_CtrlVertex[0].position = m_CtrlVertex2[0].position = m_CtrlVertexC2[0].position = TMVector3(0.0f, 0.0f, 0.01f);

	m_CtrlVertex[0].rhw = 1.0f;
	m_CtrlVertex2[0].rhw = 1.0f;
	m_CtrlVertexC2[0].rhw = 1.0f;
	m_MiniMapVertex2[0].rhw = 1.0f;
	m_CtrlVertex[0].diffuse = 0xAAAAAAAA;
	m_CtrlVertex2[0].diffuse = 0xAAAAAAAA;
	m_CtrlVertexC2[0].diffuse = 0xAAAAAAAA;
	m_MiniMapVertex2[0].diffuse = 0xAAAAAAAA;
	m_CtrlVertex[0].tu = 0.01f;
	m_CtrlVertex2[0].tu1 = 0.01f;
	m_CtrlVertexC2[0].tu1 = 0.01f;
	m_MiniMapVertex2[0].tu1 = 0.01f;
	m_CtrlVertex[0].tv = 0.01f;
	m_CtrlVertex2[0].tv1 = 0.01f;
	m_CtrlVertexC2[0].tv1 = 0.01f;
	m_MiniMapVertex2[0].tv1 = 0.01f;

	m_MiniMapVertex2[1].position = m_CtrlVertex[1].position = m_CtrlVertex2[1].position = m_CtrlVertexC2[1].position = TMVector3(0.0f, 0.0f, 0.01f);

	m_CtrlVertex[1].rhw = 1.0f;
	m_CtrlVertex2[1].rhw = 1.0f;
	m_CtrlVertexC2[1].rhw = 1.0f;
	m_MiniMapVertex2[1].rhw = 1.0f;
	m_CtrlVertex[1].diffuse = 0xAAAAAAAA;
	m_CtrlVertex2[1].diffuse = 0xAAAAAAAA;
	m_CtrlVertexC2[1].diffuse = 0xAAAAAAAA;
	m_MiniMapVertex2[1].diffuse = 0xAAAAAAAA;
	m_CtrlVertex[1].tu = 0.99f;
	m_CtrlVertex2[1].tu1 = 0.99f;
	m_CtrlVertexC2[1].tu1 = 0.99f;
	m_MiniMapVertex2[1].tu1 = 0.99f;
	m_CtrlVertex[1].tv = 0.01f;
	m_CtrlVertex2[1].tv1 = 0.01f;
	m_CtrlVertexC2[1].tv1 = 0.01f;
	m_MiniMapVertex2[1].tv1 = 0.01f;

	m_MiniMapVertex2[2].position = m_CtrlVertex[2].position = m_CtrlVertex2[2].position = m_CtrlVertexC2[2].position = TMVector3(0.0f, 0.0f, 0.01f);

	m_CtrlVertex[2].rhw = 1.0f;
	m_CtrlVertex2[2].rhw = 1.0f;
	m_CtrlVertexC2[2].rhw = 1.0f;
	m_MiniMapVertex2[2].rhw = 1.0f;
	m_CtrlVertex[2].diffuse = 0xAAAAAAAA;
	m_CtrlVertex2[2].diffuse = 0xAAAAAAAA;
	m_CtrlVertexC2[2].diffuse = 0xAAAAAAAA;
	m_MiniMapVertex2[2].diffuse = 0xAAAAAAAA;
	m_CtrlVertex[2].tu = 0.99f;
	m_CtrlVertex2[2].tu1 = 0.99f;
	m_CtrlVertexC2[2].tu1 = 0.99f;
	m_MiniMapVertex2[2].tu1 = 0.99f;
	m_CtrlVertex[2].tv = 0.99f;
	m_CtrlVertex2[2].tv1 = 0.99f;
	m_CtrlVertexC2[2].tv1 = 0.99f;
	m_MiniMapVertex2[2].tv1 = 0.99f;

	m_MiniMapVertex2[3].position = m_CtrlVertex[3].position = m_CtrlVertex2[3].position = m_CtrlVertexC2[3].position = TMVector3(0.0f, 0.0f, 0.01f);

	m_CtrlVertex[3].rhw = 1.0f;
	m_CtrlVertex2[3].rhw = 1.0f;
	m_CtrlVertexC2[3].rhw = 1.0f;
	m_MiniMapVertex2[3].rhw = 1.0f;
	m_CtrlVertex[3].diffuse = 0xAAAAAAAA;
	m_CtrlVertex2[3].diffuse = 0xAAAAAAAA;
	m_CtrlVertexC2[3].diffuse = 0xAAAAAAAA;
	m_MiniMapVertex2[3].diffuse = 0xAAAAAAAA;
	m_CtrlVertex[3].tu = 0.01f;
	m_CtrlVertex2[3].tu1 = 0.01f;
	m_CtrlVertexC2[3].tu1 = 0.01f;
	m_MiniMapVertex2[3].tu1 = 0.01f;
	m_CtrlVertex[3].tv = 0.99f;
	m_CtrlVertex2[3].tv1 = 0.99f;
	m_CtrlVertexC2[3].tv1 = 0.99f;
	m_MiniMapVertex2[3].tv1 = 0.99f;

	return 1;
}

void RenderDevice::Finalize()
{
	RenderDevice::m_nBright = 50;

	SAFE_DELETE(m_pTextureManager);
	SAFE_DELETE(m_pMeshManager);

	SAFE_DELETE(m_pFont);
	// Initialization can fail before the base restored flag is set.
	font_gdi::NativeApi fontApi;
	if (!font_gdi::Release(fontApi, m_hDC, m_hbmBitmap, m_hFont, m_pBitmapBits, m_bmi))
		LOG_WRITELOG("Font GDI cleanup failed\r\n");
}

void RenderDevice::SetViewPort(int nStartX, int nStartY, int nWidth, int nHeight)
{
	m_viewport.X = nStartX;
	m_viewport.Y = nStartY;
	m_viewport.Width = nWidth;
	m_viewport.Height = nHeight;
	m_viewport.MinZ = 0.0f;
	m_viewport.MaxZ = 1.0f;

	if (m_nativeFrame) m_nativeFrame->SetViewport(m_viewport);

	SetProjectionMatrix();
}

void RenderDevice::UpdateClearColor()
{
	if (g_pCurrentScene == nullptr || g_pCurrentScene->m_pSky == nullptr)
		return;
	if (m_bDungeon != 0 && m_bDungeon != 3 && m_bDungeon != 4)
		m_dwActualClearColor = 0;
	else
	{
		constexpr DWORD colors[] = {0xFF335599, 0xFF333333, 0xFF441100, 0xFF222222};
		const auto state = static_cast<unsigned>(g_pCurrentScene->m_pSky->m_nState);
		if (state < std::size(colors))
			m_dwActualClearColor = colors[state];
	}
}

int RenderDevice::Lock(int bClear)
{
	if (bClear)
		UpdateClearColor();
	return m_nativeFrame && CheckNativeFrame(m_nativeFrame->BeginFrame(m_hWnd, m_dwActualClearColor)) == S_OK;
}

void RenderDevice::DrawFrameDiagnostics()
{
	if (m_pFont != nullptr)
	{
		static char szString[256];

		if (m_frameRate.Frame(timeGetTime(), m_fFPS))
		{
#ifdef _DEBUG
			sprintf(szString, "FPS: %4.3f | Objects: %d | EN: %d | Effects2: %d ", m_fFPS, g_objectnumber, g_effectnumber/*, g_totaleffect*/, m_bShowEffects);
#endif
		}

		m_bShowEffects = 0;
		// Release builds never fill the statistics text. Skip the empty
		// rasterization and texture upload instead of repeating it each frame.
		if (g_bDebugMsg == 1 && szString[0] != '\0')
		{
			m_pFont->SetText(szString, 0xFFFFFFFF, 0);
			m_pFont->Render(10, m_dwScreenHeight - 15, 0);
		}
	}
}

int RenderDevice::Unlock(int bEnd)
{
	if (!m_nativeFrame) return 0;
	if (bEnd != 1)
	{
		m_nativeFrame->CancelFrame();
		return 1;
	}
	DrawFrameDiagnostics();
	if (m_captureNativeFrame)
		SaveNativeFrame();
	m_nativeFrame->ApplyFrameBrightness(m_nBright);
	perf_trace::ScopedPhase phase(perf_trace::Phase::Present);
	return CheckNativeFrame(m_nativeFrame->Present()) == S_OK;
}

void RenderDevice::SetWindowedFullScreen()
{
	HDC hDC = CreateDCA("DISPLAY", 0, 0, nullptr);
	m_dwCurrScreenX = GetDeviceCaps(hDC, HORZRES);
	m_dwCurrScreenY = GetDeviceCaps(hDC, VERTRES);
	m_dwCurrBpp = GetDeviceCaps(hDC, BITSPIXEL);
	m_dwCurrRefreshRate = GetDeviceCaps(hDC, VREFRESH);

	DeleteDC(hDC);

	if (!ChangeDisplay(m_dwScreenWidth, m_dwScreenHeight, m_dwBitCount, RenderDevice::m_dwCurrRefreshRate))
		ChangeDisplay(m_dwScreenWidth, m_dwScreenHeight, m_dwBitCount, 0);
}

void RenderDevice::RestoreWindowMode()
{
	ChangeDisplay(RenderDevice::m_dwCurrScreenX,
		RenderDevice::m_dwCurrScreenY,
		RenderDevice::m_dwCurrBpp,
		RenderDevice::m_dwCurrRefreshRate);
}

int RenderDevice::ChangeDisplay(DWORD x, DWORD y, DWORD bpp, DWORD ref)
{
	DEVMODE mode{};
	// A failed lookup leaves no defined mode; never pass it to a global change.
	if (!GetCurrentDisplayMode(&mode))
		return 0;

	mode.dmPelsWidth = x;
	mode.dmPelsHeight = y;
	mode.dmBitsPerPel = bpp;
	if (ref)
		mode.dmDisplayFrequency = ref;

	int lResult = ChangeDisplaySettings(&mode, 0);
	return lResult == 0 || lResult == 1;
}

HRESULT RenderDevice::GetCurrentDisplayMode(PDEVMODE devMode)
{
	HDC hDC = CreateDCA("DISPLAY", 0, 0, 0);
	int iOrgX = GetDeviceCaps(hDC, HORZRES);
	int iOrgY = GetDeviceCaps(hDC, VERTRES);
	int iOrgBpp = GetDeviceCaps(hDC, BITSPIXEL);
	GetDeviceCaps(hDC, VREFRESH);
	DeleteDC(hDC);

	for (DWORD index = 0; display_mode::Query(display_mode::EnumeratePrimary, index, *devMode); ++index)
	{
		if (devMode->dmPelsWidth == static_cast<DWORD>(iOrgX) && devMode->dmPelsHeight == static_cast<DWORD>(iOrgY) &&
			devMode->dmBitsPerPel == static_cast<DWORD>(iOrgBpp))
			return 1;
	}
	return 0;
}


HRESULT RenderDevice::RestoreDeviceObjects()
{
	TextureManager::DYNAMIC_TEXTURE_WIDTH = 512;
	TextureManager::DYNAMIC_TEXTURE_HEIGHT = 512;
	SetViewPort(0, 0, m_dwScreenWidth, m_dwScreenHeight);

	// Scene objects keep their MANAGED meshes and textures across Reset, so
	// device recovery neither rebuilds nor reloads them.

	if (m_hDC == nullptr || m_hbmBitmap == nullptr || m_hFont == nullptr || m_pBitmapBits == nullptr)
	{
		// FUN_0042ced1 (UI mode 2): Tahoma unless Font.txt names another face.
		sprintf_s(g_szFontName, "Tahoma");
		FILE* fpFont = nullptr;
		fopen_s(&fpFont, FontConfig_Path, "rt");

		if (fpFont != nullptr)
		{
			font_gdi::ReadConfig(fpFont, g_szFontName, g_nFontBold);
			fclose(fpFont);
		}

	}
	font_gdi::NativeApi fontApi;
	if (!font_gdi::Ensure(fontApi, m_nFontTextureSize, m_nFontSize, g_nFontBold, g_szFontName,
		m_hDC, m_hbmBitmap, m_hFont, m_pBitmapBits, m_bmi))
	{
		LOG_WRITELOG("Font GDI restoration failed\r\n");
		return E_FAIL;
	}


	return 0;
}

HRESULT RenderDevice::InvalidateDeviceObjects()
{

	font_gdi::NativeApi fontApi;
	const bool fontReleased = font_gdi::Release(fontApi, m_hDC, m_hbmBitmap, m_hFont, m_pBitmapBits, m_bmi);
	if (!fontReleased)
		LOG_WRITELOG("Font GDI cleanup failed\r\n");
	

	return fontReleased ? S_OK : E_FAIL;
}

int RenderDevice::InitMeshManager()
{
	if (m_pMeshManager != nullptr)
		return 1;

	m_pMeshManager = new MeshManager();
	if (!m_pMeshManager->InitMeshManager())
	{
		LOG_WRITELOG("Initialize Mesh Manager Failed\r\n");
		return 0;
	}

	m_pMeshManager->RestoreDeviceObjects();
	m_bLoadMeshManager = 1;

	return 1;
}
