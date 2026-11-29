#pragma once
// Widget control; split from SControl.h/.cpp. Include "SControl.h" for the whole library.
#include "TreeNode.h"
#include "Structures.h"
#include "GeomObject.h"
#include "TMFont2.h"
#include "EventTranslator.h"

#include "../ControlType.h"

class IEventListener;
class SControl : public TreeNode
{
public:
    enum { TMC_NONE_ID };

    SControl(float inPosX, float inPosY, float inWidth, float inHeight);
    ~SControl();

    int OnPacketEvent(unsigned int dwCode, char* buf) override;
    int OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY) override;
    int OnKeyDownEvent(unsigned int iKeyCode) override;
    int OnKeyUpEvent(unsigned int iKeyCode) override;
    int OnCharEvent(char iCharCode, int lParam) override;

    virtual int OnChangeIME();
    virtual int OnIMEEvent(char* ipComposeString);
    virtual int IsIMENative();

    virtual void SetControlID(unsigned int idwControlID);
    virtual unsigned int GetControlID();
    virtual unsigned int GetUniqueID();
    virtual void SetEventListener(IEventListener* ipEventListener);
    virtual void Update();
    virtual void FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag);

    virtual void SetAlwaysOnTop(int bAlwaysOnTop);
    virtual void SetVisible(int bVisible);
    virtual void SetEnable(int bEnable);
    virtual void SetFocused(int bFocused);

    int IsVisible();
    int IsFocused();
    int IsOver();
    TMVector2 GetPos();

    virtual int ChildCount();
    virtual void SetPos(float nPosX, float nPosY);
    virtual void SetSize(float nWidth, float nHeight);

    void SetRealPos(float nPosX, float nPosY);
    void SetRealSize(float nWidth, float nHeight);
    void SetStickLeft();
    void SetStickRight();
    void SetStickBottom();
    int PtInControl(int inPosX, int inPosY);

    virtual CONTROL_TYPE GetControlType();
    virtual void SetCenterPos(unsigned int dwControlID, float inPosX, float inPosY, float inWidth, float inHeight);

    void SetHeight(float nHeight);

public:
    static unsigned int m_dwStaticID;
    static int m_nGridCellSize;

public:
    int m_bAlwaysOnTop;
    int m_bVisible;
    int m_bEnable;
    int m_bFocused;
    int m_bOver;
    int m_bDeleteThisObject;
    int m_bSelectEnable;
    CONTROL_TYPE m_eCtrlType;
    unsigned int m_dwControlID;
    unsigned int m_dwUniqueID;
    float m_nPosX;
    float m_nPosY;
    float m_nWidth;
    float m_nHeight;
    IEventListener* m_pEventListener;
    int m_bModal;
    int m_cOver;
};

int PointInRect(int inPosX, int inPosY, float ifX, float ifY, float ifWidth, float ifHeight);
void RemoveRenderControlItem(stGeomList* pDrawList, GeomControl* pGeomControl, int nLayer);
int AddRenderControlItem(stGeomList* pDrawList, GeomControl* pGeomControl, int nLayer);
