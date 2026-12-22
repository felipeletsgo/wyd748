#include "pch.h"
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "SGrid.h"
#include "SControl.h"
#include "ResourceControl.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMFieldScene.h"
#include "../../application/BoundedText.h"
#include <memory>

SButton::SButton(int inTextureSetIndex, float inX, float inY, float inWidth, float inHeight, unsigned int idwColor, int bSound, const char* istrText)
	: SPanel(inTextureSetIndex, inX, inY, inWidth, inHeight, idwColor, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH)
{
	m_bMouseOver = 0;
	m_bSelected = 0;
	m_cAlwaysAlt = 0;
	m_cBlink = 0;
	// A release without a press on this button must not fire it (A28-01).
	m_bPressed = 0;
	m_pAltText = 0;
	m_dwColor = idwColor;
	m_bSound = bSound;
	m_dwOldTime = 0;
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_BUTTON;
	std::unique_ptr<TMFont2> fontOwner;
	std::unique_ptr<SText> altTextOwner;

	char caption[sizeof(m_GCPanel.strString)]{};
	bounded_text::Copy(caption, istrText, sizeof(caption) - 1);
	BASE_UnderBarToSpace(caption);
	if (istrText && strcmp(caption, " ") != 0)
	{
		if (inTextureSetIndex >= -2 && inTextureSetIndex < 0)
		{
			m_GCPanel.pFont = nullptr;
			fontOwner.reset(new TMFont2());
			m_GCPanel.pFont = fontOwner.get();

			// Captions are bounded by the display string (C-39).
			bounded_text::Copy(m_GCPanel.strString, caption, sizeof(caption));

			if (m_GCPanel.pFont != nullptr)
				m_GCPanel.pFont->SetText(m_GCPanel.strString, 0xFFFFFFFF, 0);
		}

		// The SText constructor applies the UI scale; pass the 800x600 font height.
		const float layoutFontSize = (float)RenderDevice::m_nFontSize / RenderDevice::m_fUIScaleY;
		altTextOwner.reset(new SText(-1, caption, 0xFFFFFFFF, inWidth - 10.0f, 0.0f, (float)strlen(caption) * 8.0f, layoutFontSize,
			0, 0xFF333333, 1u, 0));
		m_pAltText = altTextOwner.get();
		m_pAltText->SetVisible(0);
		m_pAltText->SetAlwaysOnTop(1);

		if (inTextureSetIndex == -1 || inTextureSetIndex == -2)
		{
			// Font-size compensation measured at the 800x600 layout, then scaled.
			m_nPosX = m_nPosX
				- RenderDevice::UiPx((layoutFontSize - 12.0f) * ((float)strlen(caption) * 0.3f));
			m_nPosY = m_nPosY - RenderDevice::UiPx((layoutFontSize - 12.0f) * 0.6f);
		}
	}

	Update();
	fontOwner.release();
	altTextOwner.release();
}

SButton::~SButton()
{
	SAFE_DELETE(m_GCPanel.pFont);
	SAFE_DELETE(m_pAltText);
}

void SButton::SetText(char* istrText)
{
	if (m_pAltText != nullptr)
		m_pAltText->SetText(istrText, 0);

	snprintf(m_GCPanel.strString, sizeof(m_GCPanel.strString), "%s", istrText ? istrText : "");
	if (m_GCPanel.pFont != nullptr)
		m_GCPanel.pFont->SetText(m_GCPanel.strString, 0xFFFFFFFF, 0);
}

int SButton::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (m_bSelectEnable == 0)
		return 0;

	m_bOver = PointInRect(nX, nY, m_nPosX, m_nPosY, m_nWidth, m_nHeight);
	if (m_pAltText != nullptr)
	{
		m_pAltText->SetVisible(m_bOver || m_cAlwaysAlt != 0);
		if (m_bOver == 1)
		{
			if (m_GCPanel.nTextureSetIndex > -3 && m_GCPanel.nTextureSetIndex < 3)
			{
				m_GCPanel.eRenderType = RENDERCTRLTYPE::RENDER_TEXT_FOCUS;
				if (m_GCPanel.pFont != nullptr)
					m_GCPanel.pFont->m_dwShadeColor = 0x66FFFFFF;
			}
		}
		else
		{
			m_GCPanel.eRenderType = RENDERCTRLTYPE::RENDER_IMAGE_STRETCH;
			if (m_GCPanel.pFont != nullptr)
				m_GCPanel.pFont->m_dwShadeColor = 0xFF000000;
		}
	}

	switch (dwFlags)
	{
	case WM_MOUSEMOVE:
		if (m_bMouseOver == 1 && m_pEventListener != nullptr)
			m_pEventListener->OnControlEvent(m_dwControlID, 2);
		break;
	case WM_LBUTTONDOWN:
		if (m_bVisible == 0)
			return 1;

		if (m_bOver == 1)
		{
			m_bPressed = 1;
			m_bFocused = 1;
			Update();
			return 1;
		}
		break;
	case WM_LBUTTONUP:
	{
		const bool wasPressed = m_bPressed == 1;
		m_bPressed = 0;
		if (m_bVisible == 0)
			return 1;

		if (m_bEnable == 1 && m_bOver == 1 && wasPressed && m_pEventListener != nullptr)
		{
			Update();
			const unsigned int dwServerTime = g_pTimerManager->GetServerTime();
			if (dwServerTime - m_dwOldTime > 500)
			{
				if (m_bSound == 1 && g_pSoundManager != nullptr)
				{
					if (g_pSoundManager->GetSoundData(53))
						g_pSoundManager->GetSoundData(53)->Play(0, 0);
				}

				m_dwOldTime = dwServerTime;
				m_pEventListener->OnControlEvent(m_dwControlID, 0);
			}
			return 1;
		}
		break;
	}
	default:
		return 0;
	}

	Update();
	return 0;
}

void SButton::SetSelected(int bSelected)
{
	m_bSelected = bSelected;
	// Packet-driven state changes must update the draw texture immediately.
	Update();
}

void SButton::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	if (m_dwControlID == 4628)
		m_GCPanel.dwColor = 0xAA000077;

	if (m_cBlink != 0)
	{
		unsigned int dwServerTime = g_pTimerManager->GetServerTime();
		if ((dwServerTime / 750) % 2)
			m_GCPanel.nTextureIndex = 2;
		else if ((dwServerTime / 750) % 3)
			m_GCPanel.nTextureIndex = 1;
		else
			m_GCPanel.nTextureIndex = 0;
	}


	SPanel::FrameMove2(pDrawList, ivParentPos, inParentLayer, nFlag);
	if (m_pAltText != nullptr &&
		m_bVisible && (m_cAlwaysAlt != 0 || m_pAltText->IsVisible()) &&
		(m_GCPanel.nTextureSetIndex > 0 || m_GCPanel.nTextureSetIndex < -3))
	{
		ivParentPos = ivParentPos + TMVector2(m_nPosX, m_nPosY);

		if (g_pDevice && ivParentPos.x + m_pAltText->m_nPosX + m_pAltText->m_nWidth > (float)g_pDevice->m_dwScreenWidth)
			ivParentPos.x = ((float)g_pDevice->m_dwScreenWidth - (m_pAltText->m_nPosX * 2.0f)) - m_pAltText->m_nWidth;

		m_pAltText->FrameMove2(pDrawList, ivParentPos, 28, nFlag);
	}
}

void SButton::Update()
{
	if (m_bEnable == 0)
	{
		m_GCPanel.nTextureIndex = 4;
	}
	else if (m_bSelected == 1)
	{
		m_GCPanel.nTextureIndex = 3;
	}
	// The trade checkbox hover and press textures also show the approval mark.
	else if (m_bOver == 1 && m_dwControlID != TMB_TRADE_MYCHECK && m_dwControlID != TMB_TRADE_OPCHECK)
	{
		if (m_bPressed == 1)
			m_GCPanel.nTextureIndex = 2;
		else
			m_GCPanel.nTextureIndex = 1;
	}
	else
	{
		m_GCPanel.nTextureIndex = 0;
		if (m_GCPanel.pFont != nullptr)
			m_GCPanel.dwColor = 0x1010101;
		else
			m_GCPanel.dwColor = m_dwColor;
	}
}
