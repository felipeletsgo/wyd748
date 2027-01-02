#include "pch.h"
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "EventTranslator.h"
#include "SGrid.h"
#include "SControl.h"
#include "TMGlobal.h"
#include "SControlContainer.h"
#include "TMFieldScene.h"
#include "ListBoxItems.h"
#include "EditableTextBounds.h"
#include "GridInputPolicy.h"
#include <algorithm>

namespace
{
void DestroyListBoxItem(SListBoxItem* item) { delete item; }
}

SListBoxItem::SListBoxItem(const char* istrText, unsigned int idwFontColor, float inX, float inY, float inWidth, float inHeight, int ibBorder, unsigned int idwBorderColor, unsigned int dwType, unsigned int dwAlignType)
	: SText(-1, // server list borders
		istrText,
		idwFontColor,
		inX,
		inY,
		inWidth,
		inHeight,
		ibBorder,
		idwBorderColor,
		dwType,
		dwAlignType)
{
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_LISTBOXITEM;
	// Ghidra FUN_00407203 proves that the native 7.48 list item owns no
	// selection panel: SText type/border state is the translucent highlight.
	m_bBGColor = 0;
}

SListBoxItem::~SListBoxItem()
{
}

void SListBoxItem::FrameMove2(stGeomList* pDrawList, TMVector2 ivItemPos, int inParentLayer, int nFlag)
{
	if (m_bBGColor == 0)
	{
		// Ghidra FUN_00407281 uses type 2 plus a one-pixel border for the
		// selected row and type 1 with no border for every other row.
		if (nFlag == 1)
		{
			m_cBorder = 1;
			SetType(2);
		}
		else
		{
			m_cBorder = 0;
			SetType(1);
		}
	}

	SText::FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
}

int SListBoxItem::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	m_bOver = PointInRect(nX, nY, m_nPosX, m_nPosY, m_nWidth, m_nHeight);
	Update();
	return 0;
}

SListBoxPartyItem::SListBoxPartyItem(char* iStrText, unsigned int idwFontColor, float inX, float inY, float inWidth, float inHeight, unsigned int dwCharID, int nClass, int nLevel, int nHp, int nMaxHp)
	: SListBoxItem(iStrText,
		idwFontColor,
		inX,
		inY,
		inWidth,
		inHeight,
		0,
		0x77777777,
		1,
		0)
{
	m_dwCharID = dwCharID;
	m_nClass = nClass;
	m_nLevel = nLevel;
	m_nState = 0;
	m_pLevelText = 0;
	m_pHpProgress = 0;

	char szLevel[16]{};
	sprintf(szLevel, "%d", m_nLevel + 1);

	m_pLevelText = new SText(-1, szLevel, 0xFFFFFFAA, 74.0f, 3.0f, 8.0f, 12.0f, 0, 0x77777777, 1, 0);
	m_pHpProgress = new SProgressBar(7, nHp, nMaxHp, 0.0f, 15.0f, 104.0f, 8.0f, 0xFFFFFFFF, 0xFFFFFFFF, SProgressBar::TMPROGRESS_STYLE_PARTY);
	m_pDirection = new SPanel(3, 66.0f, 0.0f, 16.0f, 16.0f, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);

	char *pDest = strchr(iStrText, '^');
	if (pDest && !IsClearString2(iStrText, pDest - iStrText))
		pDest = 0;

	if (pDest != nullptr)
	{
		// The name before '^' comes from the server; keep it inside the buffer (C-39).
		char szMyMob[64]{};
		editable_text_bounds::CopyPrefix(szMyMob, iStrText,
			static_cast<std::size_t>(pDest - iStrText));
		SetText(szMyMob, 0);
	}
	else
		SetText(iStrText, 0);
}

SListBoxPartyItem::~SListBoxPartyItem()
{
	SAFE_DELETE(m_pLevelText);
	SAFE_DELETE(m_pHpProgress);
	SAFE_DELETE(m_pDirection);
}

// Native 0x513D52 turns the arrow toward a member in view. The native client also
// draws a fixed arrow for the own row and for absent members; the project hides it.
bool SListBoxPartyItem::PointToMember()
{
	const auto* me = g_pCurrentScene ? g_pCurrentScene->m_pMyHuman : nullptr;
	const auto* member = g_pObjectManager ? g_pObjectManager->GetHumanByID(m_dwCharID) : nullptr;
	const bool absent = m_nState == 3 || m_nState == 4;
	if (!me || !member || member == me || absent)
		return false;
	m_pDirection->m_GCPanel.fAngle = atan2f(me->m_vecPosition.x - member->m_vecPosition.x,
		me->m_vecPosition.y - member->m_vecPosition.y) + 2.3561945f;
	return true;
}

void SListBoxPartyItem::FrameMove2(stGeomList* pDrawList, TMVector2 ivItemPos, int inParentLayer, int nFlag)
{
	m_pLevelText->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
	m_pHpProgress->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
	if (PointToMember())
		m_pDirection->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);

	ivItemPos.x -= 4.0f;
	ivItemPos.y -= 1.0f;

	if (m_nState == 1)
	{
		if ((g_pTimerManager->GetServerTime() % 1000) / 500)
			m_GCText.dwColor = 0xFFFF0000;
		else
			m_GCText.dwColor = 0xFFFFFFFF;

		m_GCText.pFont->SetText(m_GCText.strString, m_GCText.dwColor, 0);
	}

	SListBoxItem::FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
}

SListBoxServerItem::SListBoxServerItem(int nTextureSet, char* iStrText, unsigned int idwFontColor, float inX, float inY, float inWidth, float inHeight, ChannelCapacity capacity, char cCastle, char cGoldBug, ServerChannelDestination destination)
	: SListBoxItem(iStrText,
		idwFontColor,
		inX,
		inY,
		inWidth,
		inHeight,
		0,
		0x77777777,
		1,
		0),
	m_capacity(capacity),
	m_destination(destination)
{
	m_pBusyProgress = 0;
	m_cCastle = cCastle;
	m_pCrownPanel = 0;
	m_pGoldBugPanel = 0;
	m_cGoldBug = cGoldBug;

	unsigned int dwCol1 = -1;
	unsigned int dwCol2 = -1;

	if (m_cCastle == 1)
		m_pCrownPanel = new SPanel(151, 24.0f + 104.0f, 1.0f, 16.0f, 16.0f, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);
	if (m_cGoldBug == 1)
		m_pGoldBugPanel = new SPanel(316, 24.0f + 122.0f, 1.0f, 16.0f, 16.0f, 0xFFFFFFFF, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH);

	if (nTextureSet <= -1)
	{
		dwCol1 = 0xFFFF0000;
		dwCol2 = 0xFF222222;
	}
	if (nTextureSet <= -2)
	{
		dwCol1 = 0xFF00FF99;
		dwCol2 = 0xFF222222;
	}

	if (capacity.Availability() != ChannelCapacity::State::Unknown)
		m_pBusyProgress = new SProgressBar(nTextureSet, capacity.count, capacity.limit, inWidth - 58.0f, 6.0f, 20.0f, 6.0f, dwCol1, dwCol2, 1);
}

SListBoxServerItem::~SListBoxServerItem()
{
	SAFE_DELETE(m_pGoldBugPanel);
	SAFE_DELETE(m_pCrownPanel);
	SAFE_DELETE(m_pBusyProgress);
}

void SListBoxServerItem::FrameMove2(stGeomList* pDrawList, TMVector2 ivItemPos, int inParentLayer, int nFlag)
{
	if (m_pCrownPanel != nullptr)
		m_pCrownPanel->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
	if (m_pGoldBugPanel != nullptr)
		m_pGoldBugPanel->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
	if (m_pBusyProgress != nullptr)
		m_pBusyProgress->FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);

	SListBoxItem::FrameMove2(pDrawList, ivItemPos, inParentLayer, nFlag);
}

SListBox::SListBox(int inTextureSetIndex, int inMaxCount, int inVisibleCount, float inX, float inY, float inWidth, float inHeight, unsigned int idwColor, RENDERCTRLTYPE eRenderType, int bSelectEnable, int bScrollBar, int bEditable)
	: SPanel(inTextureSetIndex, inX, inY, inWidth, inHeight, idwColor, eRenderType)
{
	m_cScrollBar = bScrollBar;
	m_cEditable = bEditable;
	m_sEditLine = 0;
	m_nMaxCount = inMaxCount;
	m_nVisibleCount = inVisibleCount;
	m_nStartItemIndex = 0;
	m_nSelectedItem = -1;
	m_pEditLine = 0;
	m_pScrollBar = 0;
	m_nNumItem = 0;

	if (m_nMaxCount > 1000)
		m_nMaxCount = 1000;

	m_bSelectEnable = bSelectEnable;
	m_eCtrlType = CONTROL_TYPE::CTRL_TYPE_LISTBOX;
	m_bRButton = 0;

	if (m_cScrollBar == 1)
	{
		m_pScrollBar = new SScrollBar(0, 0, 0.0f, 0.0f, 12.0f, inHeight - 1.0f, SScrollBar::TMSCROLL_STYLE_V, 1);

		if (m_pScrollBar != nullptr)
		{
			m_pScrollBar->SetVisible(1);
			m_pScrollBar->SetControlID(1);
			m_pScrollBar->SetEventListener(this);
			AddChild(m_pScrollBar);
		}
	}
	else if (m_cScrollBar == 2)
	{
		m_pScrollBar = new SScrollBar(0, 0, inWidth - 12.0f + 2.0f, 0.0f, 12.0f, inHeight - 1.0f, SScrollBar::TMSCROLL_STYLE_V, 0);

		if (m_pScrollBar != nullptr)
		{
			m_pScrollBar->SetVisible(1);
			m_pScrollBar->SetControlID(1);
			m_pScrollBar->SetEventListener(this);
			AddChild(m_pScrollBar);
		}
	}

	if (m_cEditable == 1)
		SetEditable();

	memset(m_pItemList, 0, sizeof(m_pItemList));

	m_fPickWidth = m_nWidth;
	m_fPickHeight = m_nHeight;
}

SListBox::~SListBox()
{
	Empty();
}

int SListBox::AddItem(SListBoxItem* ipNewItem)
{
	// The list takes ownership of a new item. A null or already listed item is
	// refused unchanged; a list without capacity deletes the item it refuses.
	const auto result = list_box_items::Add(m_pItemList, m_nNumItem, m_nMaxCount - m_cEditable, ipNewItem,
		DestroyListBoxItem);
	if (result == list_box_items::AddResult::Rejected || result == list_box_items::AddResult::Discarded)
		return 0;

	m_pItemList[m_nNumItem - 1]->m_dwID = m_nNumItem - 1;
	if (result == list_box_items::AddResult::Rotated)
		return 1;

	UpdateScrollRange(true);

	return 1;
}

int SListBox::DeleteItem(int inItemIndex)
{
	if (!list_box_items::RemoveAt(m_pItemList, m_nNumItem, inItemIndex, DestroyListBoxItem))
		return 0;

	UpdateScrollRange();

	return 1;
}

int SListBox::DeleteItem(SListBoxItem* ipItem)
{
	// Removal clears the vacated last slot, so no stale copy remains.
	return DeleteItem(list_box_items::IndexOf(m_pItemList, m_nNumItem, ipItem));
}

SListBoxItem* SListBox::GetItem(int inItemIndex)
{
	// The valid range is [0, m_nNumItem); accepting the end index leaks the
	// uninitialized sentinel into server selection and confirmation handlers.
	if (inItemIndex < 0 || inItemIndex >= m_nNumItem)
		return nullptr;

	return m_pItemList[inItemIndex];
}


void SListBox::Empty()
{
	list_box_items::Clear(m_pItemList, m_nNumItem, DestroyListBoxItem);
	UpdateScrollRange();
}

int SListBox::GetSelectedIndex()
{
	return m_nSelectedItem;
}

void SListBox::SetSelectedIndex(int nIndex)
{
	m_nSelectedItem = nIndex;
}

SListBoxServerItem* SListBox::GetServerItem(int index)
{
	return dynamic_cast<SListBoxServerItem*>(GetItem(index));
}

void SListBox::SelectServerChannel(ServerChannelDestination destination)
{
	SetSelectedIndex(-1);
	if (!destination.IsValid())
		return;
	for (int index = 0; index < m_nNumItem; ++index)
	{
		const auto row = GetServerItem(index);
		if (row && row->m_destination == destination)
		{
			SetSelectedIndex(index);
			return;
		}
	}
}

void SListBox::SetStartItemIndex(int nIndex)
{
	m_nStartItemIndex = std::clamp(nIndex, 0, LastStartItemIndex());
}

int SListBox::LastStartItemIndex() const
{
	if (m_nVisibleCount <= 0)
		return 0;

	const int rows = m_nNumItem + (m_cEditable == 1 && m_pEditLine ? 1 : 0);
	return (std::max)(0, rows - m_nVisibleCount);
}

void SListBox::UpdateScrollRange(bool showEnd)
{
	if (m_pScrollBar)
	{
		const int last = LastStartItemIndex();
		m_pScrollBar->SetMaxValue(last);
		if (showEnd && m_pScrollBar->GetCurrentPos() != last)
			m_pScrollBar->SetCurrentPos(last);
	}
	else
		SetStartItemIndex(m_nStartItemIndex);
}

void SListBox::SetSize(float nWidth, float nHeight)
{
	const float widthChange = nWidth - m_nWidth;
	SControl::SetSize(nWidth, nHeight);

	m_fPickWidth = m_nWidth;
	m_fPickHeight = m_nHeight;

	UpdateScrollRange();
	if (m_pScrollBar)
	{
		if (m_cScrollBar == 2 && widthChange != 0.0f)
			m_pScrollBar->SetPos(m_pScrollBar->m_nPosX + widthChange, m_pScrollBar->m_nPosY);
		m_pScrollBar->SetSize(m_pScrollBar->m_nWidth,
			(std::max)(0.0f, m_nHeight - RenderDevice::m_fUIScaleY));
	}
}

void SListBox::SetEditable()
{
	if (m_pEditLine == nullptr)
	{
		m_cEditable = 1;
		m_sEditLine = 0;

		m_pEditLine = new SEditableText(-2,	"", 79,	0, 0xFFFFFFFF, 0.0f, 0.0f, m_nWidth, 16.0f, 0, 0, 1, 0);
		if (m_pEditLine != nullptr)
		{
			m_pEditLine->SetVisible(1);
			m_pEditLine->SetControlID(2);

			m_pEditLine->SetEventListener(this);
			AddChild(m_pEditLine);
			UpdateScrollRange();
		}
	}
}

int SListBox::OnControlEvent(DWORD idwControlID, DWORD idwEvent)
{
	if (idwControlID == 1)
	{
		SetStartItemIndex(idwEvent);
		return 1;
	}

	if (idwControlID != 2 || !m_pEditLine)
		return 0;

	if (idwEvent == 0 || idwEvent == SEditableText::TMEDIT_MSG_MAX_STRING)
	{
		if (m_sEditLine >= m_nMaxCount - 1)
			return 1;

		char *szText = m_pEditLine->GetText();

		SListBoxItem* pItem = new SListBoxItem(szText, 0xFFFFFFFF, 0.0f, 0.0f, 300.0f, 16.0f, 0, 0x77777777, 1, 0);
		AddItem(pItem);

		m_pEditLine->SetText((char*)"");
		++m_sEditLine;

		if (idwEvent == SEditableText::TMEDIT_MSG_MAX_STRING)
			m_pEditLine->OnCharEvent(m_pEditLine->m_cTempChar, 0);
	}
	else if (idwEvent == 7)
	{
		if (m_sEditLine > 0)
		{
			SListBoxItem* ipItem = GetItem(--m_sEditLine);
			if (ipItem == nullptr)
				return 1;

			m_pEditLine->SetText(ipItem->GetText());
			DeleteItem(ipItem);
		}
	}
	else if (idwEvent == 2 && m_pScrollBar)
		m_pScrollBar->Up();
	else if (idwEvent == 4 && m_pScrollBar)
		m_pScrollBar->Down();

	return 1;
}

void SListBox::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)
{
	SPanel::FrameMove2(pDrawList, ivParentPos, inParentLayer, nFlag);
	if (m_nVisibleCount <= 0)
		return;

	int nCurrentVisibleCount = 0;
	if (m_nVisibleCount <= m_nNumItem - m_nStartItemIndex)
		nCurrentVisibleCount = m_nVisibleCount;
	else
		nCurrentVisibleCount = m_nNumItem - m_nStartItemIndex;

	for (int nIndex = 0; nIndex < nCurrentVisibleCount; ++nIndex)
	{
		const int index = nIndex + m_nStartItemIndex;
		auto* item = m_pItemList[index];
		if (!item)
			continue;
		const int selected = index == m_nSelectedItem ? 1 : 0;
		item->FrameMove2(pDrawList,
			TMVector2(ivParentPos.x + m_nPosX, ((ivParentPos.y + m_nPosY) + (((float)nIndex * m_nHeight) / (float)m_nVisibleCount))),
			inParentLayer,
			m_bSelectEnable & selected);
	}
	if (m_cEditable == 1 && m_pEditLine != nullptr)
	{
		const int row = m_sEditLine - m_nStartItemIndex;
		m_pEditLine->SetPos(0.0f, (static_cast<float>(row) * m_nHeight) / m_nVisibleCount);
		m_pEditLine->SetVisible(row >= 0 && row < m_nVisibleCount && row <= nCurrentVisibleCount);
	}
}

int SListBox::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (m_nVisibleCount <= 0 || !(m_nHeight > 0.0f) || !std::isfinite(m_nHeight) ||
		(!m_bSelectEnable && !m_cEditable))
		return 0;

	// The container visits this list before its scrollbar child.
	if (m_pScrollBar && m_pScrollBar->HitTest(nX - static_cast<int>(m_nPosX), nY - static_cast<int>(m_nPosY)))
		return 0;
	if (!PointInRect(nX, nY, m_nPosX, m_nPosY, m_fPickWidth, m_fPickHeight))
		return 0;
	if (dwFlags == WM_LBUTTONDOWN || dwFlags == WM_RBUTTONDOWN)
		return 1;
	if (dwFlags != WM_LBUTTONUP && dwFlags != WM_RBUTTONUP)
		return 0;
	// A right-click can open the travel list before the button is released.
	if (m_dwControlID == 12545 && dwFlags == WM_RBUTTONUP)
		return 1;

	if (dwFlags == WM_LBUTTONUP && m_cEditable == 1 && m_pEditLine)
	{
		if (g_pCurrentScene && g_pCurrentScene->m_pControlContainer)
			g_pCurrentScene->m_pControlContainer->SetFocusedControl(m_pEditLine);
	}

	const int row = grid_cell_geometry::CellAt(static_cast<float>(nY) - m_nPosY, m_nHeight, m_nVisibleCount);
	const int itemIndex = row >= 0 && row < m_nVisibleCount && row < m_nNumItem - m_nStartItemIndex
		? m_nStartItemIndex + row : -1;
	if (GetItem(itemIndex) || m_dwControlID == 12545)
    {
        // Blank travel rows cancel any prior destination.
        m_nSelectedItem = GetItem(itemIndex) ? itemIndex : -1;
		if (m_pEventListener != nullptr)
		{
			m_bRButton = dwFlags == WM_RBUTTONUP;
			m_pEventListener->OnControlEvent(m_dwControlID, m_nSelectedItem);
		}
	}

	return m_bSelectEnable == 1;
}
