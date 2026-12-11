#pragma once

#include <dinput.h>
#include "../application/ModalInputPolicy.h"
#include "../application/ImeContextBinding.h"

class IEventListener
{
public:
	virtual int OnControlEvent(DWORD idwControlID, DWORD idwEvent) = 0;
};

class EventTranslator
{
public:
	EventTranslator();
	virtual ~EventTranslator();

	BOOL Initialize(HWND hWnd);
	int InitializeIME();
	int InitializeInputDevice(HWND hWnd);

	void Finalize();
	void FinalizeIME();

	BOOL IsNative();

	void SetIMENative();
	void SetIMEAlphaNumeric();

	void SetVisibleCandidateList(int lParam, int bVisible);


	int ReadInputEventData(bool captured = false);
	int CameraEventData();
	void ResetInputState();
	void SuppressHeldLeftMouse() { m_suppressHeldLeftMouse = true; }
	bool IsHeldLeftMouseSuppressed() const { return m_suppressHeldLeftMouse; }

	void OnKeyDown(unsigned int iKeyCode);
	void OnKeyUp(unsigned int iKeyCode);
	void OnChar(char iCharCode, int lParam);
	void OnIME(char iCharCode, int lParam);


	void OnLMousePressed();
	void OnRMousePressed();
	void OnRMouseReleased();
	void OnMouseEvent(unsigned int nFlags, unsigned int wParam, int ix, int iy);

private:	
	IDirectInput8* m_pDI;
	IDirectInputDevice8* m_pMouseDevice;
	bool m_hasMouseSample = false;
	bool m_suppressHeldLeftMouse = false;
	ModalInputPolicy m_modalInput;

public:
	int dx = 0;
	int dy = 0;
	int wheel = 0;
	int viewchange = 0;
	int button[3]{};
	int m_bKey[256];
	int m_bAlt;
	int m_bCtrl = 0;
	int m_bRBtn;
	int m_bShift;
	HWND m_hWnd;
	unsigned int m_wParam;
	// The created IME context and the one it replaced (C-26).
	ime_context::Binding<HWND, HIMC> m_imeBinding;
	char m_szResultStr[512];
	LPCANDIDATELIST m_lpCandList;
};
