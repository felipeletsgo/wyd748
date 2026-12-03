#pragma once

#include "TreeNode.h"
#include "EventTranslator.h"
#include "GeomObject.h"

constexpr auto MAX_DRAW_CONTROL = 30;

class SControl;
class TMScene;
class SCursor;
class SControlContainer : public TreeNode, public IEventListener
{
public:
    SControlContainer(TMScene* pScene);
    ~SControlContainer();
    void DiscardFrameReferences();
    int OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY) override;
    SControl* MouseEventRoot() const;
    SControl* ActiveMessageBox() const;
    SControl* InputFocusControl() const;
    int OnModalCharEvent(char iCharCode, int lParam);
    int OnKeyDownEvent(unsigned int iKeyCode) override;
    int OnKeyUpEvent(unsigned int iKeyCode) override;
    int OnCharEvent(char iCharCode, int lParam) override;
    virtual int OnChangeIME();
    virtual int OnIMEEvent(char* ipComposeString);
    virtual void SetFocusedControl(SControl* pControl);
    void ClearFocusedControl(SControl* control);
    int OnControlEvent(DWORD idwControlID, DWORD idwEvent) override;
    virtual void AddItem(SControl* pControl);
    int FrameMove(unsigned int dwServerTime) override;
    virtual SControl* FindControl(unsigned int dwID);

private:
    SControl* ActiveModalControl() const;
    void ApplyFocus(SControl* control);

public:
    SControl* m_pControlRoot;
    TMScene* m_pScene;
    SCursor* m_pCursor;
    int m_bInvisibleUI;
    int m_bCleanUp;
    stGeomList m_pDrawControl[MAX_DRAW_CONTROL];
    SControl* m_pFocusControl;
    SControl* m_pPickedControl;
    SControl* m_pModalControl[8];
};
