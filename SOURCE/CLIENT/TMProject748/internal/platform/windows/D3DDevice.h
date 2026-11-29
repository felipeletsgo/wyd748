#pragma once

#include <windows.h>

#define SAFE_DELETE(p)       { if(p) { delete (p);     (p)=NULL; } }
#define SAFE_DELETE_ARRAY(p) { if(p) { delete[] (p);   (p)=NULL; } }
#define SAFE_RELEASE(p)      { if(p) { (p)->Release(); (p)=NULL; } }
#include <cstdint>
#include <vector>

namespace adapter_quirks { struct Detected; }

enum APPMSGTYPE { MSG_NONE, MSGERR_APPMUSTEXIT, MSGWARN_SWITCHEDTOREF };

#define D3DAPPERR_NODIRECT3D          0x82000001
#define D3DAPPERR_NOWINDOW            0x82000002
#define D3DAPPERR_NOCOMPATIBLEDEVICES 0x82000003
#define D3DAPPERR_NOWINDOWABLEDEVICES 0x82000004
#define D3DAPPERR_NOHARDWAREDEVICE    0x82000005
#define D3DAPPERR_HALNOTCOMPATIBLE    0x82000006
#define D3DAPPERR_NOWINDOWEDHAL       0x82000007
#define D3DAPPERR_NODESKTOPHAL        0x82000008
#define D3DAPPERR_NOHALTHISMODE       0x82000009
#define D3DAPPERR_NONZEROREFCOUNT     0x8200000a
#define D3DAPPERR_MEDIANOTFOUND       0x8200000b
#define D3DAPPERR_RESETFAILED         0x8200000c
#define D3DAPPERR_NULLREFDEVICE       0x8200000d

class D3DDevice
{
public:	
	D3DDevice();
	void ApplyAdapterQuirks(const adapter_quirks::Detected& quirks);

	virtual int Initialize(HWND hWnd);			
	virtual void Pause(bool bPause);
	virtual ~D3DDevice();
	
	HRESULT DisplayErrorMsg(HRESULT hr, unsigned int dwType);
	virtual HRESULT OneTimeSceneInit();
	virtual HRESULT InitDeviceObjects();
	virtual HRESULT RestoreDeviceObjects();
	virtual HRESULT FrameMove();
	virtual HRESULT Render();
	virtual HRESULT InvalidateDeviceObjects();
	virtual HRESULT DeleteDeviceObjects();
	virtual HRESULT FinalCleanup();

protected:
	static HRESULT SaveScreenshot(UINT width, UINT height, const std::vector<std::uint8_t>& pixels);

public:
	static int m_bDxt;
	int m_bG400;
	bool m_bWindowed;
	unsigned int m_dwScreenWidth;
	unsigned int m_dwScreenHeight;
	unsigned int m_dwBitCount;
	int m_iVGAID;
	HWND m_hWnd;
	float m_fTime;
	float m_fElapsedTime;
	float m_fFPS;
	int m_bSavage;
	int m_bNVIDIA;
	int m_bIntel;
	int m_bTNT;

	static int m_nMipMap;
};
