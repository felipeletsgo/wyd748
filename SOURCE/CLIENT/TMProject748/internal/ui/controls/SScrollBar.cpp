#include "pch.h"
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "EventTranslator.h"
#include "SGrid.h"
#include "SControl.h"
#include "TMGlobal.h"
#include "ScrollbarLayout.h"
#include <algorithm>

SScrollBar::SScrollBar(int inCurrent, int inMax, float inX, float inY, float inWidth, float inHeight, unsigned int dwStyle, unsigned int idwBarColor, unsigned int idwColor, int bChat)
	: SControl(inX, inY, inWidth, inHeight)
{
	m_dwStyle = dwStyle;
	m_nCurrent = inCurrent;
	m_nMax = inMax;
	m_nBtnSize = 17.0f;
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_SCROLLBAR;

	// Attach each allocation immediately so base-class unwinding owns it if
	// a later panel allocation fails. Preserve the original sibling order.
	const auto attachPanel = [this](SPanel* panel, unsigned int id) noexcept {
		panel->SetControlID(id);
		AddChild(panel);
		return panel;
	};

	if (m_dwStyle == 0 && g_UIVer == 2)
	{
		// Native FUN_0040586f (UI mode 2) builds the vertical bar from the 7.48
		// texture sets 423..426, attaching up, down, thumb and track in that
		// order. The 7.69 sets 174..176/510 drew a stray block and no track.
		m_nBarSize = inWidth;
		const float x = bChat ? -5.0f : 0.0f;
		m_pUpPanel = attachPanel(new SPanel(423, x, 0.0f, 10.0f, m_nBtnSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		// SPanel scales constructor coordinates; do not pass m_nHeight here.
		m_pDownPanel = attachPanel(new SPanel(424, x, scrollbar_layout::DownArrowY(inHeight, 1.0f), 10.0f, m_nBtnSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);
		m_nScrollLength = (int)m_nHeight;
		m_pBar = attachPanel(new SPanel(425, x + 1.0f, 0.0f, 10.0f - 2.0f, m_nBtnSize, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pBackground1 = attachPanel(new SPanel(426, x, 0.0f, 10.0f, inHeight, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);
	}
	else if (m_dwStyle == 0)
	{
		m_nBarSize = inWidth;
		float nStartXPos = 0;

		if (bChat)
			nStartXPos = -5;
		m_pBar = attachPanel(new SPanel(176, (float)nStartXPos + 1.0f, 0.0f, 12.0f - 2.0f, 17.0f, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pUpPanel = attachPanel(new SPanel(174, (float)nStartXPos, 0.0f, 13.0f, m_nBtnSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		m_pDownPanel = attachPanel(new SPanel(175, (float)nStartXPos, 0.0f, 13.0f, m_nBtnSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);
		m_nScrollLength = (int)(float)(m_nHeight - (m_nBtnSize * 0.0));
		m_pBackground1 = attachPanel(new SPanel(510, (float)nStartXPos, 0.0f, 10.0f, inHeight, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);
		m_pBackground1->GetGeomControl()->eRenderType = RENDERCTRLTYPE::RENDER_IMAGE_STRETCH;
	}
	else
	{
		m_pBar = attachPanel(new SPanel(-2, 0.0f, 0.0f, m_nBarSize, m_nBarSize, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pUpPanel = attachPanel(new SPanel(-2, 0.0, 0.0, m_nBtnSize, m_nHeight, 0x44444444, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		m_pDownPanel = attachPanel(new SPanel(-2, m_nWidth - m_nBtnSize, 0.0f, m_nBtnSize, m_nHeight, 0x44444444, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);
		m_nScrollLength = (int)(m_nWidth - (m_nBtnSize * 1.0f));

		m_pBackground1 = attachPanel(new SPanel(-2, 0.0f, 0.0f, m_nWidth, inHeight, 0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);

		if(m_pBackground1 != nullptr)
			m_pBackground1->GetGeomControl()->nTextureIndex = 0;
	}

	Update();
}

SScrollBar::~SScrollBar()
{
}

void SScrollBar::SetCurrentPos(int inCurrent)
{
	m_nCurrent = inCurrent;
	Update();
}

int SScrollBar::GetCurrentPos()
{
	return m_nCurrent;
}

void SScrollBar::SetMaxValue(int inMax)
{
	m_nMax = (std::max)(0, inMax);
	Update();
}

int SScrollBar::GetMaxValue()
{
	return m_nMax;
}

void SScrollBar::SetSize(float nWidth, float nHeight)
{
	SControl::SetSize(nWidth, nHeight);
	if (m_dwStyle == 0 && g_UIVer == 2)
	{
		// Keep the constructor's UI2 geometry (sets 423..426) when the chat
		// list grows with '+': the down arrow follows the new bottom and the
		// track stretches to the full height instead of keeping its old size.
		m_pDownPanel->SetPos(m_pDownPanel->m_nPosX,
			scrollbar_layout::DownArrowY(m_nHeight, RenderDevice::m_fUIScaleY));
		m_pBackground1->SetSize(m_pBackground1->m_nWidth, m_nHeight);
		m_nScrollLength = (int)m_nHeight;
		Update();
	}
	else if (m_dwStyle == 0)
	{
		m_pDownPanel->SetPos(m_pDownPanel->m_nPosX, (float)(m_nHeight - m_nBtnSize) / 1.0f);
		m_nScrollLength = (int)(nHeight - (m_nBtnSize * 2.0f));
		Update();
	}
}

void SScrollBar::Up()
{
	if (m_nCurrent > 5)
	{
		m_nCurrent -= 5;
	}
	else if (m_nCurrent > 0)
	{
		m_nCurrent = 0;
	}

	Update();
}

void SScrollBar::Down()
{
	if (m_nCurrent < m_nMax - 5)
	{
		m_nCurrent += 5;
	}
	else if (m_nCurrent < m_nMax)
	{
		m_nCurrent = m_nMax;
	}

	Update();
}



void SScrollBar::Update()
{
	if (m_nCurrent < 0)
		m_nCurrent = 0;
	if (m_nCurrent > m_nMax)
		m_nCurrent = m_nMax;

	const float travel = (std::max)(0.0f, static_cast<float>(m_nScrollLength) - m_nBarSize);
	m_nScrollPos = m_nMax > 0 ? static_cast<int>(travel * m_nCurrent / m_nMax) : 0;
	if (m_dwStyle == 0)
		m_pBar->SetPos(m_pBar->m_nPosX, static_cast<float>(m_nScrollPos) + m_nBtnSize);
	else
		m_pBar->SetPos(static_cast<float>(m_nScrollPos) + m_nBtnSize, 0.0f);

	if (m_pEventListener != nullptr)
		m_pEventListener->OnControlEvent(m_dwControlID, m_nCurrent);
}

int SScrollBar::OnControlEvent(DWORD idwControlID, DWORD idwEvent)
{
	return 1;
}

void SScrollBar::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	;
}

int SScrollBar::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (m_bSelectEnable == 0)
		return 0;

	int bInUp = m_pUpPanel->PtInControl((int)((float)nX - m_nPosX), (int)((float)nY - m_nPosY));
	int bInDown = m_pDownPanel->PtInControl((int)((float)nX - m_nPosX), (int)((float)nY - m_nPosY));
	int bInBar = PointInRect(nX, nY, (float)(m_nPosX + m_nWidth) - 5.0f, m_nPosY + m_nBtnSize, 15.0f, m_nHeight - (float)(2.0f * m_nBtnSize));



	if (bInUp && dwFlags == WM_LBUTTONUP)
		Up();
	if (bInDown && dwFlags == WM_LBUTTONUP)
		Down();

	const float travel = static_cast<float>(m_nScrollLength) - m_nBarSize;
	if (bInBar && dwFlags == WM_MOUSEMOVE && (wParam & MK_LBUTTON) && travel > 0 && m_nMax > 0)
	{
		if (m_dwStyle != 0)
			m_nScrollPos = static_cast<int>((float)nX - (float)(m_nPosX + m_nBtnSize));
		else
			m_nScrollPos = static_cast<int>((float)nY - (float)(m_nPosY + m_nBtnSize));

		m_nCurrent = static_cast<int>(std::clamp(m_nScrollPos / travel, 0.0f, 1.0f) * m_nMax);
		Update();
	}

	return 0;
}
