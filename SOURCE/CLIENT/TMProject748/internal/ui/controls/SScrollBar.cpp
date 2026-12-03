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
	constexpr float buttonSize = 17.0f;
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
		const float x = bChat ? -5.0f : 0.0f;
		m_pUpPanel = attachPanel(new SPanel(423, x, 0.0f, 10.0f, buttonSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		// SPanel scales constructor coordinates; do not pass m_nHeight here.
		m_pDownPanel = attachPanel(new SPanel(424, x, scrollbar_layout::DownArrowY(inHeight, 1.0f), 10.0f, buttonSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);
		m_pBar = attachPanel(new SPanel(425, x + 1.0f, 0.0f, 10.0f - 2.0f, buttonSize, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pBackground1 = attachPanel(new SPanel(426, x, 0.0f, 10.0f, inHeight, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);
	}
	else if (m_dwStyle == 0)
	{
		float nStartXPos = 0;

		if (bChat)
			nStartXPos = -5;
		m_pBar = attachPanel(new SPanel(176, (float)nStartXPos + 1.0f, 0.0f, 12.0f - 2.0f, 17.0f, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pUpPanel = attachPanel(new SPanel(174, (float)nStartXPos, 0.0f, 13.0f, buttonSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		m_pDownPanel = attachPanel(new SPanel(175, nStartXPos, inHeight - buttonSize, 13.0f, buttonSize, 0xAAAA00FF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);
		m_pBackground1 = attachPanel(new SPanel(510, (float)nStartXPos, 0.0f, 10.0f, inHeight, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);
		m_pBackground1->GetGeomControl()->eRenderType = RENDERCTRLTYPE::RENDER_IMAGE_STRETCH;
	}
	else
	{
		m_pBar = attachPanel(new SPanel(-2, 0.0f, 0.0f, inHeight, inHeight, 0, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 2);
		m_pUpPanel = attachPanel(new SPanel(-2, 0.0f, 0.0f, buttonSize, inHeight, 0x44444444, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 0);
		m_pDownPanel = attachPanel(new SPanel(-2, inWidth - buttonSize, 0.0f, buttonSize, inHeight, 0x44444444, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 1);

		m_pBackground1 = attachPanel(new SPanel(-2, 0.0f, 0.0f, inWidth, inHeight, 0x77777777, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH), 3);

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
	}
	else if (m_dwStyle == 0)
	{
		m_pDownPanel->SetPos(m_pDownPanel->m_nPosX, m_nHeight - m_pDownPanel->m_nHeight);
		m_pBackground1->SetSize(m_pBackground1->m_nWidth, m_nHeight);
	}
	else
	{
		m_pDownPanel->SetPos(m_nWidth - m_pDownPanel->m_nWidth, m_pDownPanel->m_nPosY);
		m_pBackground1->SetSize(m_nWidth, m_nHeight);
	}
	Update();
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

	const float position = TrackLayout().ThumbPosition(m_nCurrent, m_nMax);
	if (m_dwStyle == 0)
		m_pBar->SetPos(m_pBar->m_nPosX, position);
	else
		m_pBar->SetPos(position, m_pBar->m_nPosY);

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

scrollbar_layout::Track SScrollBar::TrackLayout() const
{
	if (m_dwStyle == TMSCROLL_STYLE_V)
	{
		const float left = (std::min)(m_pBackground1->m_nPosX, m_pBar->m_nPosX);
		const float right = (std::max)(m_pBackground1->m_nPosX + m_pBackground1->m_nWidth,
			m_pBar->m_nPosX + m_pBar->m_nWidth);
		return {m_pUpPanel->m_nPosY + m_pUpPanel->m_nHeight, m_pDownPanel->m_nPosY,
			left, right - left, m_pBar->m_nHeight};
	}
	return {m_pUpPanel->m_nPosX + m_pUpPanel->m_nWidth, m_pDownPanel->m_nPosX,
		m_pBackground1->m_nPosY, m_pBackground1->m_nHeight, m_pBar->m_nWidth};
}

bool SScrollBar::HitPanel(const SPanel& panel, int x, int y) const
{
	return PointInRect(x, y, m_nPosX + panel.m_nPosX, m_nPosY + panel.m_nPosY,
		panel.m_nWidth, panel.m_nHeight);
}

bool SScrollBar::HitTest(int x, int y) const
{
	if (!m_bSelectEnable || !m_bVisible)
		return false;
	const bool vertical = m_dwStyle == TMSCROLL_STYLE_V;
	return TrackLayout().Contains(vertical ? y - m_nPosY : x - m_nPosX,
		vertical ? x - m_nPosX : y - m_nPosY) ||
		HitPanel(*m_pUpPanel, x, y) || HitPanel(*m_pDownPanel, x, y);
}


int SScrollBar::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (!HitTest(nX, nY))
		return 0;

	if (dwFlags == WM_LBUTTONUP)
	{
		if (HitPanel(*m_pUpPanel, nX, nY))
			Up();
		else if (HitPanel(*m_pDownPanel, nX, nY))
			Down();
		return 1;
	}

	if (dwFlags == WM_LBUTTONDOWN || (dwFlags == WM_MOUSEMOVE && (wParam & MK_LBUTTON)))
	{
		const auto track = TrackLayout();
		const bool vertical = m_dwStyle == TMSCROLL_STYLE_V;
		const float along = vertical ? nY - m_nPosY : nX - m_nPosX;
		const float across = vertical ? nX - m_nPosX : nY - m_nPosY;
		if (track.Contains(along, across) && track.Travel() > 0.0f && m_nMax > 0)
		{
			const int target = track.ItemAt(along, m_nMax);
			if (target != m_nCurrent)
				SetCurrentPos(target);
		}
		return 1;
	}

	return 0;
}
