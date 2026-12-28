#pragma once
#include "ExtractedFlow.h"
#include "GroundNeighborPolicy.h"
#include "../../application/SceneCountdown.h"

#include <cstdio>
#include <cstddef>
#include <optional>
#include "TreeNode.h"
#include "Structures.h"
#include "Basedef.h"
#include "FieldCachePolicy.h"
#include "../../ui/CaptionPlacement.h"

// Defined in ui/controls/SControlBase.h; the RC reader helpers only take it by reference.
enum class CONTROL_TYPE : int;

enum class ESCENE_TYPE
{
    ESCENE_NONE = 0x0,
    ESCENE_FIELD = 0x7530,
    ESCENE_SELCHAR = 0x7531,
    ESCENE_SELECT_SERVER = 0x7534,
};

enum class EDirection
{
    EDIR_LEFT = 0x0,
    EDIR_RIGHT = 0x1,
    EDIR_UP = 0x2,
    EDIR_DOWN = 0x3,
};

struct stCameraTick
{
    unsigned int dwTick;
    short sLocal;
    float fX;
    float fY;
    float fZ;
    float fHorizonAngle;
    float fVerticalAngle;
};

class SControlContainer;
class SListBox;
class TMGround;
class TMSky;
class TMSun;
class TMHuman;
class SControl;
class SText;
class TMObjectContainer;
class TMItem;
class SMessagePanel;
class SMessageBox;

class TMScene : public TreeNode
{
public:
    TMScene();
    virtual ~TMScene();

    virtual int LoadRC(const char* szFileName);
    virtual int ReadRCBin(char* szBinFileName);
    // Center resource captions in the window artwork. Call after LoadRC.
    void PlaceCaptions(const caption_placement::Row* rows, std::size_t count);
    virtual int InitializeScene();
    int OnPacketEvent(unsigned int dwCode, char* pSBuffer) override;
    int OnKeyDownEvent(unsigned int iKeyCode) override;
    int OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY) override;
    int OnKeyUpEvent(unsigned int iKeyCode) override;
    int OnCharEvent(char iCharCode, int lParam) override;
    virtual int OnIMEEvent(char* ipComposeString);
    virtual int OnChangeIME();
    virtual int OnControlEvent(unsigned int idwControlID, unsigned int idwEvent) = 0;
    virtual int OnAccel(int nMsg);
    int FrameMove(unsigned int dwServerTime) override;
    ESCENE_TYPE GetSceneType();
    int GroundNewAttach(EDirection eDir);
    WydVECTOR3 GroundGetPickPos();
    int GroundGetTileType(TMVector2 vecPosition);
    bool TryActorHeight(TMVector2 position, bool gate, float& height) const;
    int GroundGetMask(TMVector2 vecPosition);
    int GroundGetMask(IVector2 vecPosition);
    float GroundGetHeight(TMVector2 vecPosition);
    WydColorValue GroundGetColor(TMVector2 vecPosition);
    void GroundSetColor(TMVector2 vecPosition, unsigned int dwColor);
    int GroundIsInWater(TMVector2 vecPosition, float fHeight, float* pfWaterHeight);
    int GroundIsInWater2(TMVector2 vecPosition, float* pfWaterHeight);
    float GroundGetWaterHeight(TMVector2 vecPosition, float* pfWaterHeight, unsigned int now);
    int GetMask2(TMVector2 vecPosition);
    void Warp();
    void Warp2(int nZoneX, int nZoneY);
    // After a height-window rebuild, re-stamps known gates onto
    // m_HeightMapData and re-seats ground objects inside the new window.
    void RefreshGroundObjects();
    void CameraAction();
    void ReadCameraPos(const char* szFileName);
    int LoadMsgText(SListBox* pListBox, const char* szFileName);
    int LoadMsgText2(SListBox* pListBox, const char* szFileName, int nStartLine, int nEndLine);
    int LoadMsgText3(SListBox* pListBox, const char* szFileName, int nLv, int ntrans);
    unsigned int LoadMsgText4(char* pStr, int dwStrSize, const char* szFileName, int nLv, int ntrans);
    int LoadMsgLevel(char* LevelQuest, std::size_t capacity, const char* szFileName, char cType);
    void LogMsgCriticalError(int Type, int ID, int nMesh, int X, int Y);

public:
    ESCENE_TYPE m_eSceneType{}; // 36
    SControlContainer* m_pControlContainer{}; // 40
    TreeNode* m_pEffectContainer{}; // 44
    TreeNode* m_pShadeContainer{};
    TreeNode* m_pHumanContainer{};
    TreeNode* m_pItemContainer{};
    TreeNode* m_pExtraContainer{};
    TMGround* m_pGround{};
    TMSky* m_pSky{};
    TMSun* m_pSun{};
    TMHuman* m_pMyHuman{};
    int m_bShowNameLabel{};
    int m_bCriticalError{};
    SControl* m_pDescPanel{};
    SText* m_pTextCandidate[10]{};
    SText* m_pTextCompose{};
    SText* m_pTextComposeB{};
    SText* m_pTextIMEDesc{};
    SText* m_pAlphaNative{};
    unsigned short m_TargetAffect[32]{};
    TreeNode* m_pGroundObjectContainer{};
    TMGround* m_pGroundList[2]{};
    TMObjectContainer* m_pObjectContainerList[2]{};
    int m_nCurrentGroundIndex{};
    TMHuman* m_pMouseOverHuman{};
    TMItem* m_pMouseOverItem{};
    SMessagePanel* m_pMessagePanel{};
    SMessageBox* m_pMessageBox{};
    SMessageBox* m_pMessageBox2{};
    char m_HeightMapData[256][256]{};
    char m_GateMapData[256][256]{};
    short m_sPlayDemo{};
    unsigned int m_dwStartCamTime{};
    int m_bAutoRun{};
    int m_bReverse{};
    unsigned int m_dwInitTime{};
    int m_nAdjustTime{};
    int m_nCameraLoop{};
    stCameraTick m_stCameraTick[1000]{};
    using PendingChannelTransfer = channel_timing::Pending;
    std::optional<PendingChannelTransfer> m_pendingChannelTransfer{};
    bool ChannelTransferPending(unsigned int now) const
    {
        return m_pendingChannelTransfer && m_pendingChannelTransfer->Active(now);
    }

    // Released terrain fields kept for revisits (ClientSettings FieldCache).
    field_cache::Entry<TMGround, TMObjectContainer> m_fieldCache[field_cache::kMaxEntries]{};
    unsigned int m_fieldCacheClock = 0;
    // Moves the field of a ground slot to the cache, or deletes it when the
    // cache is disabled. The remaining slot's neighbor links are cleared.
    void ReleaseFieldSlot(int slot);
    // Detaches a field from the scene and moves it to the cache.
    void StoreField(TMGround* ground, TMObjectContainer* objects);
    // Takes the cached field (x, y); returns false when it is not cached.
    bool TakeCachedField(int x, int y, TMGround*& ground, TMObjectContainer*& objects);
    void ClearFieldCache();

    // Near fields that are only drawn (GroundNeighborPolicy.h). A field that cannot
    // be shown keeps its position with a null ground, so it is not loaded again.
    field_cache::Entry<TMGround, TMObjectContainer> m_backgroundFields[ground_neighbor::kBackgroundFields]{};
    bool m_backgroundUsed[ground_neighbor::kBackgroundFields]{};
    TMGround* m_backgroundPair[2]{}; // ground slots at the last border update
    void UpdateBackgroundFields();
    void ReleaseBackgroundField(int index);
    bool LoadBackgroundField(int index, int x, int y);
    TMGround* ShownField(int x, int y) const;

private:
	// Helpers extracted from TMScene::OnMessagePanelPacket.
	int OnIndexedSceneMessage(MSG_STANDARD*& pStd);
	ExtractedFlow ShowFireworkMessage(MSG_MessagePanel*& pMsgPanel, int& extractedResult);
	void AppendMessagePanelToChat(MSG_MessagePanel*& pMsgPanel);
	// Helpers extracted from TMScene::OnPacketEvent.
	int OnMessagePanelPacket(MSG_STANDARD*& pStd);
	// Helpers extracted from TMScene::OnPacketEvent.
	ExtractedFlow OnShoutMessage(MSG_STANDARD*& pStd, int& extractedResult);
	// Helpers extracted from TMScene::ReadRCBin.
	ExtractedFlow ReadRCPanel(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRCGrid(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRC3DObj(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRCButton(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, const bool& legacyInlineCaptions, int& extractedResult);
	ExtractedFlow ReadRCText(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, const bool& legacyInlineCaptions, int& extractedResult);
	ExtractedFlow ReadRCEditableText(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRCProgressBar(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRCCheckBox(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
	ExtractedFlow ReadRCListBox(FILE*& fpBinary, const CONTROL_TYPE& nControlType, char*& szBinFileName, int& extractedResult);
};
