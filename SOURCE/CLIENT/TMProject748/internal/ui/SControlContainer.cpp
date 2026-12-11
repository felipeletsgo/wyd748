#include "pch.h"
#include "TMFieldScene.h"
#include "SControlContainer.h"
#include "SControl.h"
#include "TMGlobal.h"
#include "WYD748Assets.h"
#include "ClientDiagnostics.h"
#include "RenderControlList.h"
#include <memory>

SControlContainer::SControlContainer(TMScene* pScene) 
	: TreeNode(0)
	, m_pScene(pScene)
{
	m_pFocusControl = nullptr;
	m_pPickedControl = nullptr;

	std::unique_ptr<SCursor> cursor(new SCursor(0, g_pDevice->m_dwScreenWidth / 2.0f, g_pDevice->m_dwScreenHeight / 2.0f, 32.0f, 32.0f));
	std::unique_ptr<SControl> root(new SControl(0.0f, 0.0f, 0.0f, 0.0f));

	m_bInvisibleUI = 0;

	memset(m_pDrawControl, 0, sizeof m_pDrawControl);
	memset(m_pModalControl, 0, sizeof m_pModalControl);
	m_pCursor = cursor.release();
	m_pControlRoot = root.release();
}

SControlContainer::~SControlContainer()
{
	DiscardFrameReferences();
	// Focus, pick and modal pointers borrow controls owned by scene objects.
	// Their owners can be gone before the container destructor runs.
	m_pFocusControl = nullptr;
	m_pPickedControl = nullptr;
	memset(m_pModalControl, 0, sizeof m_pModalControl);

	SAFE_DELETE(m_pControlRoot);
	SAFE_DELETE(m_pCursor);
}

void SControlContainer::DiscardFrameReferences()
{
	for (auto& list : m_pDrawControl)
		render_control_list::Discard(list);
}

SControl* SControlContainer::ActiveModalControl() const
{
	for (auto* control : m_pModalControl)
		if (control && !control->m_cDeleted && control->m_bVisible == 1 && control->m_bModal == 1)
			return control;
	return nullptr;
}

SControl* SControlContainer::MouseEventRoot() const
{
	if (auto* modal = ActiveModalControl())
		return modal;
	return m_pControlRoot;
}

SControl* SControlContainer::ActiveMessageBox() const
{
	auto* modal = ActiveModalControl();
	return modal && modal->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_MESSAGEBOX ? modal : nullptr;
}

SControl* SControlContainer::InputFocusControl() const
{
	for (auto* control = m_pFocusControl; control; control = static_cast<SControl*>(control->m_pTop))
	{
		if (control->m_cDeleted || !control->m_bVisible)
			break;
		if (control == m_pControlRoot)
			return m_pFocusControl;
	}
	return nullptr;
}

int SControlContainer::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)
{
	if (m_pCursor->m_bVisible)
		m_pCursor->OnMouseEvent(dwFlags, wParam, nX, nY);

	int ParentPosX{ 0 };
	int ParentPosY{ 0 };
	int bProcessed{ 0 };

	auto pRootControl = MouseEventRoot();
	auto pCurrentControl = pRootControl;

	if (pCurrentControl == nullptr)
		return 1;

	// A modal can dismiss itself while handling this event.
	const bool modalOwnsEvent = pRootControl != m_pControlRoot;
	int before{ 0 };
	do
	{
		if (!pCurrentControl->m_cDeleted && pCurrentControl->m_bVisible)
		{
			before = pCurrentControl->m_bFocused;

			int ret = pCurrentControl->OnMouseEvent(dwFlags, wParam, nX - ParentPosX, nY - ParentPosY);
			if (pCurrentControl->m_bFocused && !before && ret == 1 && pCurrentControl->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT)
				SetFocusedControl(pCurrentControl);

			if (ret == 1)
				bProcessed = 1;

			if (pCurrentControl->m_pDown)
			{
				ParentPosX += static_cast<int>(pCurrentControl->m_nPosX);
				ParentPosY += static_cast<int>(pCurrentControl->m_nPosY);

				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pDown);
				continue;
			}
		}

		while (pCurrentControl != pRootControl)
		{
			if (pCurrentControl->m_pNextLink != nullptr)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pNextLink);
				break;
			}

			pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pTop);

			if (pCurrentControl == nullptr)
				break;

			ParentPosX -= static_cast<int>(pCurrentControl->m_nPosX);
			ParentPosY -= static_cast<int>(pCurrentControl->m_nPosY);
		}
	} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);

	if (!bProcessed)
	{
		auto pPanel = g_pCurrentScene->m_pDescPanel;
		if (pPanel)
			pPanel->SetVisible(0);
	}

	return modalOwnsEvent || bProcessed;
}

int SControlContainer::OnKeyDownEvent(unsigned int iKeyCode)
{
	if (ActiveMessageBox())
		return 1;

	auto pCurrentControl = m_pControlRoot;
	auto pRootControl = m_pControlRoot;

	if (pCurrentControl == nullptr)
		return 0;

	do
	{
		if (!pCurrentControl->m_cDeleted && pCurrentControl->m_bVisible == 1)
		{
			if (pCurrentControl->OnKeyDownEvent(iKeyCode))
				return 1;

			if (pCurrentControl->m_pDown)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pDown);

				continue;
			}
		}

		do
		{
			if (pCurrentControl->m_pNextLink != nullptr)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pNextLink);
				break;
			}

			pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pTop);
		} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);
	} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);

	return 0;
}

int SControlContainer::OnKeyUpEvent(unsigned int iKeyCode)
{
	if (ActiveMessageBox())
		return 1;

	// Mirror the depth-first traversal used by OnKeyDownEvent.  The imported
	// source had both predicates inverted: it dispatched only deleted controls
	// and then descended through this container's child instead of the current
	// control's child.  Native 7.48 UI shortcuts require live visible controls to
	// receive KeyUp without corrupting traversal state.
	auto pCurrentControl = m_pControlRoot;
	auto pRootControl = m_pControlRoot;

	if (pCurrentControl == nullptr)
		return 0;

	do
	{
		if (!pCurrentControl->m_cDeleted && pCurrentControl->m_bVisible == 1)
		{
			if (pCurrentControl->OnKeyUpEvent(iKeyCode))
				return 1;

			if (pCurrentControl->m_pDown)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pDown);

				continue;
			}
		}

		do
		{
			if (pCurrentControl->m_pNextLink != nullptr)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pNextLink);
				break;
			}

			pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pTop);
		} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);
	} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);

	return 0;
}

int SControlContainer::OnModalCharEvent(char iCharCode, int lParam)
{
	auto* modal = ActiveMessageBox();
	if (!modal)
		return 0;
	modal->OnCharEvent(iCharCode, lParam);
	return 1;
}

int SControlContainer::OnCharEvent(char iCharCode, int lParam)
{
	if (OnModalCharEvent(iCharCode, lParam))
		return 1;
	auto* focus = InputFocusControl();
	return focus ? focus->OnCharEvent(iCharCode, lParam) : 0;
}

int SControlContainer::OnChangeIME()
{
	auto* focus = ActiveMessageBox() ? nullptr : InputFocusControl();
	return focus ? focus->OnChangeIME() : 0;
}

int SControlContainer::OnIMEEvent(char* ipComposeString)
{
	if (ActiveMessageBox())
		return 1;
	auto* focus = InputFocusControl();
	return focus ? focus->OnIMEEvent(ipComposeString) : 0;
}

void SControlContainer::SetFocusedControl(SControl* pControl)
{
	if (!pControl || g_nKeyType != 1 || pControl->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT)
		ApplyFocus(pControl);
}

void SControlContainer::ClearFocusedControl(SControl* control)
{
	if (control && m_pFocusControl == control)
		ApplyFocus(nullptr);
}

void SControlContainer::ApplyFocus(SControl* pControl)
{
	if (m_pFocusControl && m_pFocusControl != pControl)
		m_pFocusControl->SetFocused(0);
	m_pFocusControl = pControl;
	if (m_pFocusControl)
		m_pFocusControl->SetFocused(1);

	TMScene* pScene = g_pCurrentScene;
	if (!pScene)
		return;

	// The 7.48 field resource omits the optional IME and chat panels.
	if (pScene->m_eSceneType != ESCENE_TYPE::ESCENE_FIELD)
	{
		const bool editable = m_pFocusControl && m_pFocusControl->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT;
		if (pScene->m_pAlphaNative)
			pScene->m_pAlphaNative->SetVisible(editable);
		if (!editable && pScene->m_pTextIMEDesc)
			pScene->m_pTextIMEDesc->SetVisible(0);
	}

	if (!g_pEventTranslator)
		return;
	if (m_pFocusControl && m_pFocusControl->IsIMENative())
		g_pEventTranslator->SetIMENative();
	else
		g_pEventTranslator->SetIMEAlphaNumeric();
}

int SControlContainer::OnControlEvent(DWORD idwControlID, DWORD idwEvent)
{
	// WYD 7.48 FieldScene2.bin reuses small control IDs contextually. Ghidra's
	// FUN_004662c5 consumes those raw IDs (not the 7.59 ResourceControl aliases),
	// so the field scene must decide their meaning before any translation.
	const bool nativeFieldScene = m_pScene && m_pScene->m_eSceneType == ESCENE_TYPE::ESCENE_FIELD;
	const DWORD dispatchID = nativeFieldScene ? idwControlID : WYD748_TranslateControlID(idwControlID);
	// Keep the original and translated IDs in the crash log.  FieldScene2.bin
	// reuses legacy IDs, so a dump without this boundary cannot identify which
	// visible 7.48 button selected a newer handler.
	WYD748_DiagnosticsLog("UI event original=%u translated=%u event=%u scene=%u\r\n",
		idwControlID, dispatchID, idwEvent,
		m_pScene ? static_cast<unsigned int>(m_pScene->m_eSceneType) : 0u);
	return m_pScene ? m_pScene->OnControlEvent(dispatchID, idwEvent) : 0;
}

void SControlContainer::AddItem(SControl* pControl)
{
	m_pControlRoot->AddChild(pControl);
}

int SControlContainer::FrameMove(unsigned int dwServerTime)
{
	TMVector2 vParentPos{};
	auto pCurrentControl = m_pControlRoot;
	auto pRootControl = m_pControlRoot;
	int vControlLayer = 0;
	if (pCurrentControl == nullptr)
		return 1;

	if (m_bInvisibleUI == 1)
		return 1;

	do
	{
		if (!pCurrentControl->m_cDeleted)
		{
			if (pCurrentControl->m_bVisible == 1)
			{
				pCurrentControl->FrameMove2(m_pDrawControl, vParentPos,
					render_control_list::ClampTraversalLayer(vControlLayer, MAX_DRAW_CONTROL), 0);

				if (pCurrentControl->m_pDown)
				{
					vParentPos.x += pCurrentControl->m_nPosX;
					vParentPos.y += pCurrentControl->m_nPosY;
					++vControlLayer;

					pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pDown);
					continue;
				}
			}
		}
		do
		{
			if (pCurrentControl->m_pNextLink != nullptr)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pNextLink);
				break;
			}

			pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pTop);
			if (!pCurrentControl)
				break;
			vParentPos.x -= pCurrentControl->m_nPosX;
			vParentPos.y -= pCurrentControl->m_nPosY;
		} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);
	} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);

	if (m_pCursor->m_bVisible)
		m_pCursor->FrameMove2(m_pDrawControl, vParentPos, 29, 0);

	return 1;
}

SControl* SControlContainer::FindControl(unsigned int dwID)
{
	// Native 7.48 IDs are authoritative and can collide after normalization.
	// Search the RC tree by the exact raw ID first; only modern callers that did
	// not find an exact control may use the compatibility alias as a fallback.
	auto findMatchingControl = [this](unsigned int wantedID, bool translate) -> SControl*
	{
		SControl* pCurrentControl = m_pControlRoot;
		SControl* pRootControl = m_pControlRoot;
		if (!pCurrentControl)
			return nullptr;

		do
		{
			if (!pCurrentControl->m_cDeleted)
			{
				const unsigned int actualID = pCurrentControl->GetControlID();
				if ((!translate && actualID == wantedID) ||
					(translate && WYD748_TranslateControlID(actualID) == wantedID))
					return pCurrentControl;
			}

			// RC trees can retain a deleted wrapper while live native children remain
			// linked below it.  Deleted controls must not match, but skipping their
			// subtree made Character control 259 unreachable and left its auxiliary
			// black bar visible.  Traverse children independently of wrapper state.
			if (pCurrentControl->m_pDown)
			{
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pDown);
				continue;
			}

			do
			{
				if (pCurrentControl->m_pNextLink != nullptr)
				{
					pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pNextLink);
					break;
				}
				pCurrentControl = static_cast<SControl*>(pCurrentControl->m_pTop);
			} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);
		} while (pCurrentControl != pRootControl && pCurrentControl != nullptr);
		return nullptr;
	};

	if (auto exact = findMatchingControl(dwID, false))
		return exact;
	return findMatchingControl(WYD748_TranslateControlID(dwID), true);
}
