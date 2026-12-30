#pragma once

#include <windows.h>

#define SAFE_DELETE(p)       { if(p) { delete (p);     (p)=NULL; } }
#define SAFE_DELETE_ARRAY(p) { if(p) { delete[] (p);   (p)=NULL; } }
#define SAFE_RELEASE(p)      { if(p) { (p)->Release(); (p)=NULL; } }
#include <cstdint>
#include <vector>

class D3DDevice
{
public:	
	D3DDevice();

	virtual int Initialize(HWND hWnd);			
	virtual ~D3DDevice();
	

protected:
	static HRESULT SaveScreenshot(UINT width, UINT height, const std::vector<std::uint8_t>& pixels);

public:
	static int m_bDxt;
	unsigned int m_dwScreenWidth = 0;
	unsigned int m_dwScreenHeight = 0;
	unsigned int m_dwBitCount = 32;
	HWND m_hWnd;
	float m_fFPS;
	// NVIDIA adapters use a different alpha reference for faded objects.
	bool m_bNVIDIA = false;

	static int m_nMipMap;
};
