#include "pch.h"
#include "../../application/BoundedText.h"
#include "../../platform/windows/ResourceTextGdi.h"
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "EventTranslator.h"
#include "SGrid.h"
#include "SControl.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMFieldScene.h"

namespace
{
	constexpr float kFrameWidth = 232.0f;
	constexpr float kMessageTextWidth = 210.0f;
	constexpr float kMessageLeft = (kFrameWidth - kMessageTextWidth) * 0.5f;
}

SMessageBox::SMessageBox(const char* istrMessage, char ibyMessageBoxType, float inX, float inY)
	: SPanel(-2, inX, inY, 256.0f, 128.0f,
		0x1010101, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH)
{
	// Native FUN_00403EB8 uses texture sets 164/165 and a 232x107 visible frame.
	m_pPanel1 = nullptr;
	m_pMessage = nullptr;
	m_pMessage2 = nullptr;
	m_pCaption = nullptr;
	m_pOKButton = nullptr;
	m_pCancelButton = nullptr;
	m_pPanelBtn1 = nullptr;
	m_pPanelBtn2 = nullptr;

	m_dwArg = 0;
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_MESSAGEBOX;
	m_dwControlID = 4617;
	m_dwMessage = -1;

	SetCenterPos(m_dwControlID, inX, inY, 232.0f, 128.0f);
	istrMessage = istrMessage ? istrMessage : "";

	m_pPanel1 = new SPanel(164, 0.0f, 0.0f, 232.0f, 107.0f,
		0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	m_pMessage = new SText(-1, istrMessage, 0xFFFFFFFF, kMessageLeft, 36.0f,
		kMessageTextWidth, 12.0f, -1, 1, 0, SText::TEXT_ALIGN_CENTER);
	m_pMessage2 = new SText(-1, istrMessage, 0xFFFFFFFF, kMessageLeft, 52.0f,
		kMessageTextWidth, 12.0f, -1, 1, 0, SText::TEXT_ALIGN_CENTER);
	m_detail = new SText(-1, "", 0xFFFFFFFF, kMessageLeft, 31.0f,
		kMessageTextWidth, 12.0f, -1, 1, 0, SText::TEXT_ALIGN_CENTER);
	m_pCaption = new SText(-1, g_pMessageStringTable[237], 0xFFFFFFFF, 0.0f, 8.0f,
		kFrameWidth, 12.0f, -1, 1, 0, SText::TEXT_ALIGN_CENTER);

	m_bPickable = 1;

	if (m_pCaption != nullptr)
		AddChild(m_pCaption);
	if (m_pMessage != nullptr)
		AddChild(m_pMessage);
	if (m_pMessage2 != nullptr)
		AddChild(m_pMessage2);
	AddChild(m_detail);
	m_detail->SetVisible(0);

	m_pMessage->SetText((char*)"", 0);
	m_pMessage2->SetText((char*)"", 0);
	m_byMessageBoxType = ibyMessageBoxType;

	if (ibyMessageBoxType == TMC_MESSAGEBOX_MESSAGE)
	{
		// Attach the skins after the buttons for reverse-order rendering.
		m_pPanelBtn1 = new SPanel(165, 20.0f, 76.0f, 88.0f, 23.0f,
			0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
		m_pPanelBtn2 = new SPanel(165, 124.0f, 76.0f, 88.0f, 23.0f,
			0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
		m_pOKButton = new SButton(-2, 12.0f, 77.0f, 103.0f, 21.0f,
			0, 1, g_pMessageStringTable[238]);

		if (m_pOKButton != nullptr)
		{
			m_pOKButton->SetControlID(1);
			m_pOKButton->SetEventListener(this);
			AddChild(m_pOKButton);
		}

		m_pCancelButton = new SButton(-2, 117.0f, 77.0f, 103.0f, 21.0f,
			0, 1, g_pMessageStringTable[239]);
		if (m_pCancelButton != nullptr)
		{
			m_pCancelButton->SetControlID(2);
			m_pCancelButton->SetEventListener(this);
			AddChild(m_pCancelButton);
		}
	}
	else if (ibyMessageBoxType == TMC_MESSAGEBOX_OK)
	{
		m_pPanelBtn1 = new SPanel(165, 70.0f, 76.0f, 88.0f, 23.0f,
			0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
		m_pOKButton = new SButton(-2, 70.0f, 76.0f, 88.0f, 23.0f,
			0, 1, g_pMessageStringTable[238]);

		if (m_pOKButton != nullptr)
		{
			m_pOKButton->SetControlID(1);
			m_pOKButton->SetEventListener(this);
			AddChild(m_pOKButton);
		}
	}

	if (m_pPanelBtn1 != nullptr)
		AddChild(m_pPanelBtn1);
	if (m_pPanelBtn2 != nullptr)
		AddChild(m_pPanelBtn2);

	if (m_pPanel1 != nullptr)
		AddChild(m_pPanel1);
}

SMessageBox::~SMessageBox()
{
}

int SMessageBox::OnControlEvent(DWORD idwControlID, DWORD idwEvent)
{
	if (idwEvent || !IsVisible())
		return 0;
	const bool confirm = m_pOKButton && idwControlID == m_pOKButton->GetControlID();
	const bool cancel = m_pCancelButton && idwControlID == m_pCancelButton->GetControlID();
	if (!confirm && !cancel)
		return 0;

	SetVisible(0);
	if (m_pEventListener)
		m_pEventListener->OnControlEvent(m_dwControlID, confirm ? TMC_MESSAGE_OK : TMC_MESSAGE_CANCEL);
	return 1;
}

void SMessageBox::SetDetail(char* text)
{
	const bool hasDetail = text && *text;
	const float scaleY = RenderDevice::m_fUIScaleY;
	m_pMessage->SetPos(m_pMessage->m_nPosX, (hasDetail ? 44.0f : 36.0f) * scaleY);
	m_pMessage2->SetPos(m_pMessage2->m_nPosX, (hasDetail ? 57.0f : 52.0f) * scaleY);
	m_detail->SetText(text, 0);
	m_detail->SetVisible(hasDetail);
}

void SMessageBox::SetAnswers(const char* confirm, const char* cancel)
{
	if (m_pOKButton)
		m_pOKButton->SetText(const_cast<char*>(confirm ? confirm : g_pMessageStringTable[238]));
	if (m_pCancelButton)
		m_pCancelButton->SetText(const_cast<char*>(cancel ? cancel : g_pMessageStringTable[239]));
}

void SMessageBox::SetMessage(char* istrMessage, unsigned int dwMessageValue, char* istrMessage2)
{
	SetDetail(nullptr);
	SetAnswers(nullptr, nullptr);
	m_dwMessage = dwMessageValue;
	m_npcTarget = 0;

	char text[256]{};
	bounded_text::Prepare(text, istrMessage, sizeof(text) - 1, false);
	char second[256]{};
	const int width = static_cast<int>(kMessageTextWidth * RenderDevice::m_fUIScaleX);
	if (istrMessage2)
		bounded_text::Prepare(second, istrMessage2, sizeof(second) - 1, false);
	else
	{
		const int length = static_cast<int>(strlen(text));
		const int end = resource_text::PromptBreak(g_pDevice ? g_pDevice->m_hDC : nullptr, text, length, width);
		bounded_text::Copy(second, text + end, length - end);
		text[end] = 0;
	}
	m_pMessage->SetText(text, 0);
	m_pMessage2->SetText(second, 0);
}

void SMessageBox::SetWrappedMessage(const char* message, unsigned int messageValue)
{
	char text[256]{};
	bounded_text::Prepare(text, message, sizeof(text) - 1, false);
	const auto dc = g_pDevice ? g_pDevice->m_hDC : nullptr;
	const int width = static_cast<int>(kMessageTextWidth * RenderDevice::m_fUIScaleX);
	const int length = static_cast<int>(strlen(text));
	const int end = resource_text::PromptBreak(dc, text, length, width);
	if (resource_text::PromptWidth(dc, text + end, length - end) <= width)
	{
		SetMessage(text, messageValue, nullptr);
		return;
	}

	char first[256]{};
	bounded_text::Copy(first, text, end);
	SetMessage(text + end, messageValue, nullptr);
	SetDetail(first);
}

void SMessageBox::SetMessage(unsigned int dwMessageValue)
{
	SetDetail(nullptr);
	SetAnswers(nullptr, nullptr);
	m_dwMessage = dwMessageValue;
	m_npcTarget = 0;
}

int SMessageBox::OnCharEvent(char iCharCode, int lParam)
{
	if (lParam & (1 << 30))
		return 0;

	if (iCharCode == VK_RETURN || iCharCode == 'Y' || iCharCode == 'y')
		return OnControlEvent(TMC_OKBUTTON_ID, 0);
	if (iCharCode == VK_ESCAPE && m_byMessageBoxType == TMC_MESSAGEBOX_OK && !m_pEventListener && IsVisible())
	{
		SetVisible(0);
		return 1;
	}
	if (iCharCode == VK_ESCAPE || iCharCode == 'N' || iCharCode == 'n')
		return OnControlEvent(TMC_CANCELBUTTON_ID, 0);
	return 0;
}

void SMessageBox::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	SControl::FrameMove2(pDrawList, ivParentPos, inParentLayer, nFlag);
}

int SMessageBox::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (m_bSelectEnable == 0)
		return 0;

	m_bOver = PointInRect(nX, nY, m_nPosX, m_nPosY, m_nWidth, m_nHeight);

	if (dwFlags == WM_LBUTTONDOWN && m_bOver == 1 && g_pCurrentScene == nullptr)
		return 1;

	return SPanel::OnMouseEvent(dwFlags, wParam, nX, nY);
}
