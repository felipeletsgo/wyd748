#pragma once
#include "ExtractedFlow.h"

#include "D3DDevice.h"
#include "Structures.h"
#include "../../render/ScreenQuads.h"
#include "../../render/ScreenTexture.h"
#include "DeviceFrame.h"
#include "FrameRateSampler.h"
#include <memory>
class FrameRenderer11;

class TMFont2;
class TextureManager;
class MeshManager;
class GeomControl;

class RenderDevice : public D3DDevice
{
public:
	RenderDevice(DWORD dwScreenWidth, DWORD dwScreenHeight, DWORD dwBitCount, int bFullScreen);
	~RenderDevice();

	int Initialize(HWND hWnd) override;

	virtual void Finalize();
	virtual void SetViewPort(int nStartX, int nStartY, int nWidth, int nHeight);
	virtual int Lock(int bClear);
	virtual int Unlock(int bEnd);

	struct SceneFogParameters
	{
		DWORD color = 0;
		float start = 0.0f;
		float end = 0.0f;
	};
	const SceneFogParameters& SceneFog() const { return m_sceneFog; }
	FrameRenderer11* NativeFrame() const { return m_nativeFrame.get(); }
	void CaptureScreen() { m_captureNativeFrame = true; }
	// Two of the fixed-function light slots are reserved for directional lights.
	std::array<WydLight, 6> pointLights{};

	void SetWindowedFullScreen();
	void RestoreWindowMode();
	int ChangeDisplay(DWORD x, DWORD y, DWORD bpp, DWORD ref);
	HRESULT GetCurrentDisplayMode(PDEVMODE devMode);

	HRESULT RestoreDeviceObjects() override;
	HRESULT InvalidateDeviceObjects() override;

	void SetRenderState(D3DRENDERSTATETYPE State, DWORD Value);
	int InitMeshManager();
	int InitializeRenderingState();
	int SetRenderStateBlock(int nIndex);
	int SetViewVector(TMVector3 ivCamera, TMVector3 ivLookat);
	HRESULT SetProjectionMatrix();
	int SetMatrixForUI();

	void GetPickRayVector(WydVECTOR3* pRickRayOrig, WydVECTOR3* pPickRayDir);

	void RenderRect(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY, ScreenTexture* pTexture,
		float fScaleX, float fScaleY);
	void RenderRectCoord(float iDestX, float iDestY, float iCX, float iCY, ScreenTexture* pTexture, DWORD dwColor, float fU, float fV);
	void RenderRectNoTex(float iX, float iY, float iCX, float iCY, DWORD dwColor, int bTrans);
	void RenderRectTex(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY,
		float DestCX, float DestCY, ScreenTexture* pTexture, DWORD dwColor, int bTrans, float fAngle, float fScale);
	using DamageGlyph = screen_quads::DamageGlyph;
	static constexpr unsigned MaxDamageGlyphs = screen_quads::MaxDamageGlyphs;
	void RenderDamageGlyphs(const DamageGlyph* glyphs, unsigned count,
		ScreenTexture* texture, DWORD color, float scale);
	void RenderRectRot(float iStartX, float iStartY, float iCX, float iCY, float iDestX, float iDestY, float nCenX, float nCenY,
		float fAngle, ScreenTexture* pTexture, float fScaleX, float fScaleY);

	void RenderGeomRectImage(GeomControl* ipControl);
	void RenderGeomRectImageCore(GeomControl* ipControl);
	void RenderGeomControl(GeomControl* ipControl);
	void RenderGeomControlBG(GeomControl* ipControl, DWORD dwColor, int nTextureIndex);

public:
	unsigned int m_dwStartTime;
	WydViewport m_viewport;
	int m_nWidthShift;
	int m_nHeightShift;
	WydMATRIX m_matProj;
	WydMATRIX m_matView;
	WydMATRIX m_matWaterView;
	WydMATRIX m_matWorld;
	WydVECTOR3 m_vCamera;
	WydVECTOR3 m_vLookatPos;
	WydVECTOR3 m_vPickRayDir;
	WydVECTOR3 m_vPickRayOrig;
	WydColorValue m_colorLight;
	WydColorValue m_colorBackLight;
	WydColorValue m_colNormalAmbient;
	TMFont2* m_pFont2;
	TMFont2* m_pFont;
	TextureManager* m_pTextureManager;
	MeshManager* m_pMeshManager;
	RDTLVERTEX m_CtrlVertex[4];
	RDTLVERTEX m_CtrlProgressVertex[10];
	RDTLVERTEX2 m_CtrlVertex2[4];
	RDTLVERTEX2 m_CtrlVertexC2[4];
	RDTLVERTEX2 m_MiniMapVertex2[4];
	WydLight m_light[2];

	static int m_nBright;

	HFONT m_hFont;
	HDC m_hDC;
	HBITMAP m_hbmBitmap;
	BITMAPINFO m_bmi;
	unsigned int* m_pBitmapBits;
	unsigned int m_dwRenderStateList[256];
	UINT m_worldAnisotropy = 0;
	unsigned int m_dwClearColor;
	unsigned int m_dwActualClearColor;
	int m_bFog;
	int m_bShowEffects;
	float m_fFogStart;
	float m_fFogEnd;
	int m_bFull;
	int m_bLoadMeshManager;
	int m_bShowTraje;

	static DWORD m_dwCurrScreenX;
	static DWORD m_dwCurrScreenY;
	static DWORD m_dwCurrBpp;
	static DWORD m_dwCurrRefreshRate;

	float m_fFPS;

	static int m_nFontSize;
	static int m_nLargeFontSize;
	static int m_nFontTextureSize;
	static int m_nFontTextureSizeY;
	static float m_fWidthRatio;
	static float m_fHeightRatio;
	// 2D UI scale. The 7.48 client runs UI mode 2 (FUN_0055bc0a), where every
	// control keeps its resource pixel size (FUN_0040104c multiplies by 1.0)
	// and only anchored roots follow the viewport. m_fWidthRatio/HeightRatio
	// remain W/800 and H/600 for the places the native client still scales.
	static float m_fUIScaleX;
	static float m_fUIScaleY;
	// Texture-space rotation for one registered control (the field minimap):
	// the quad stays axis-aligned inside its frame while the sampled image
	// rotates, so the rotated map never escapes the native border.
	static const GeomControl* m_pTextureRotationControl;
	static float m_fTextureRotation;
	float m_fActiveTextureRotation = 0.0f;
	// Converts a 7.48 layout length (800x600 pixels) to screen pixels.
	static float UiPx(float value) { return value * m_fUIScaleX; }
	static float m_fFOVY;
	static int m_bDungeon;

	int m_bDrawFPS;

	// Lost-device recovery state; a terminal state requests one orderly exit.
	bool m_bRecoveryExitRequested = false;
	frame_rate::Sampler m_frameRate;

	static int m_bCameraRot;

private:
	void DrawFrameDiagnostics();
	void UpdateClearColor();
	HRESULT CheckNativeFrame(HRESULT result);
	void SaveNativeFrame();
	SceneFogParameters m_sceneFog;
	std::unique_ptr<FrameRenderer11> m_nativeFrame;
	bool m_captureNativeFrame = false;
	// Helpers extracted from RenderDevice::RenderGeomRectImage.
	ExtractedFlow RenderTexturedGeomRect(GeomControl*& ipControl);
	// Helpers extracted from RenderDevice::RenderGeomRectImage.
	void RenderGuildMarkImage(GeomControl*& ipControl);
};
