#include "SourceMethod.h"
#include "../internal/core/CameraInput.h"
#include "../internal/core/CameraZoom.h"
#include "../internal/core/UiLayout.h"
#include "../internal/application/NativeSpecialSkills.h"
#include "../internal/application/NativeCostumeSlot.h"
#include "../internal/application/InstanceTimerProjection.h"

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

namespace {
struct FakeMouse
{
    HRESULT result = S_OK;
    HRESULT acquireResult = S_OK;
    DIMOUSESTATE2 sample{};
    unsigned int reads = 0;
    unsigned int acquisitions = 0;
    DWORD lastSize = 0;

    HRESULT GetDeviceState(DWORD size, void* output)
    {
        ++reads;
        lastSize = size;
        // Simulate a driver writing data even when the operation fails.
        *static_cast<DIMOUSESTATE2*>(output) = sample;
        return result;
    }
    HRESULT Acquire() { ++acquisitions; return acquireResult; }
};

std::string ReadAppSource(const char* relative)
{
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length == MAX_PATH)
        return {};
    auto current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 8 && !current.empty(); ++depth) {
        std::ifstream input(current / "SOURCE/CLIENT/TMProject748" / relative, std::ios::binary);
        if (input) {
            std::string source{std::istreambuf_iterator<char>(input), {}};
            source.erase(std::remove(source.begin(), source.end(), '\r'), source.end());
            return source;
        }
        current = current.parent_path();
    }
    return {};
}
}

// Native FUN_0055bc0a reads [CLASSIC] but always writes UI mode 2 after closing
// config.txt (0x0055c136). The client must not let CLASSIC=1 select the classic
// atlases again, or the HUD mixes classic and modern icons.
int RunUiModeContractTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool passed, const char* message) {
        ++checks;
        if (!passed) {
            ++failures;
            std::fprintf(stderr, "FAIL ui mode: %s\n", message);
        }
    };

    const auto app = ReadAppSource("internal/app/scenes/NewApp.cpp");
    const auto startup = source_contract::Method(app, "HRESULT NewApp::InitDevice()");
    const auto destructor = source_contract::Method(app, "NewApp::~NewApp()");
    const auto finalize = source_contract::Method(app, "HRESULT NewApp::Finalize()");
    const auto window = ReadAppSource("internal/app/scenes/NewAppWindow.cpp");
    const auto windowHeader = ReadAppSource("internal/app/scenes/NewApp.h");
    const auto fullscreen = source_contract::Method(window, "bool NewApp::SetNativeFullscreen(bool enabled)");
    check(windowHeader.find("WindowedStyle = WS_CAPTION | WS_SYSMENU | WS_MINIMIZEBOX;") != std::string::npos &&
        app.find("windowStyle = WindowedStyle | WS_VISIBLE;") != std::string::npos &&
        app.find("AdjustWindowRect(&rc, windowStyle, FALSE);") != std::string::npos &&
        source_contract::Before(fullscreen, "(style & ~WS_POPUP) | WindowedStyle", "SetWindowPlacement(m_hWnd, &m_windowedPlacement)"),
        "initial and restored window sizes use the launcher resolution and the same fixed frame");
    check(source_contract::Before(window, "case WM_SYSCOMMAND:", "const DWORD command = wParam & 0xFFF0u;") &&
        window.find("if (command == SC_SIZE || command == SC_MAXIMIZE)\n\t\t\treturn 0;") != std::string::npos,
        "the window rejects sizing and maximization commands");
    const auto close = source_contract::Method(window, "HRESULT NewApp::OnCloseMessage(HWND& hWnd)");
    const auto clock = source_contract::Method(ReadAppSource("internal/platform/windows/TimerManager.cpp"),
        "TimerManager::TimerManager()");
    check(source_contract::InOrder(clock.find("SetServerTime(0);"), clock.find("g_pTimerManager = this;")) &&
        source_contract::InOrder(startup.find("new TimerManager()"), startup.find("new ObjectManager()")) &&
        app.find("StartTimer()") == std::string::npos,
        "CS-001 the server clock is ready before scene owners can read it");
    check(window.find("if (LOWORD(wParam) != WA_INACTIVE)") != std::string::npos,
        "CS-002 a minimized inactive notification is decoded by its activation word");
    check(source_contract::InOrder(app.find("NewApp app;"), app.find("app.Initialize(")) &&
        source_contract::InOrder(destructor.find("Finalize();"), destructor.find("DestroyWindow(")) &&
        source_contract::InOrder(close.find("Finalize();"), close.find("DestroyWindow(")) &&
        finalize.find("SAFE_DELETE(m_pRenderDevice);") != std::string::npos,
        "CS-009 both shutdown routes release the render device before destroying its window");
    check(source_contract::InOrder(startup.find("if (m_nMusic > 0)"), startup.find("InitMusicList();")) &&
        source_contract::InOrder(startup.find("InitMusicList();"), startup.find("new DS_SOUND_MANAGER(")),
        "CS-010 the music catalog loads before playback independently of sound effects");
    const auto cursor = source_contract::Method(ReadAppSource("internal/ui/controls/SCursor.cpp"),
        "SCursor::~SCursor()");
    const auto text = source_contract::Method(ReadAppSource("internal/ui/controls/SText.cpp"),
        "SText::~SText()");
    check(cursor.find("if (m_GeomItem.nLayer >= 0)") != std::string::npos &&
        cursor.find("if (m_eStyle == ECursorStyle::TMC_CURSOR_PICKUP)") == std::string::npos,
        "B18#13 cursor cleanup follows the queued geometry layer after style changes");
    check(text.find("if (m_cComma == 2)") == std::string::npos &&
        text.find("m_GCText2.nLayer >= 0") != std::string::npos &&
        text.find("m_GCText3.nLayer >= 0") != std::string::npos &&
        text.find("m_GCText4.nLayer >= 0") != std::string::npos,
        "B18#13 text cleanup removes auxiliary geometry after comma mode changes");
    check(source_contract::InOrder(cursor.find("if (g_pCursor == this)"), cursor.find("g_pCursor = nullptr;")),
        "CS-068 teardown only clears the cursor published by the dying instance");

    const auto alphaNumeric = source_contract::Method(ReadAppSource("internal/core/EventTranslator.cpp"),
        "void EventTranslator::SetIMEAlphaNumeric()");
    check(source_contract::Before(alphaNumeric, "ImmGetContext(m_hWnd)", "ImmGetOpenStatus(hIMC)") &&
        source_contract::Before(alphaNumeric, "ImmGetOpenStatus(hIMC)", "ImmReleaseContext(m_hWnd, hIMC)"),
        "CS-069 conversion uses one input context");
    const auto composeEnd = window.find("case WM_IME_ENDCOMPOSITION:");
    const auto clearCompose = window.find("controls->OnIMEEvent(emptyComposition);", composeEnd);
    const auto composeUpdate = window.find("case WM_IME_COMPOSITION:", composeEnd);
    const auto setFocus = source_contract::Method(ReadAppSource("internal/ui/controls/SEditableText.cpp"),
        "void SEditableText::SetFocused(int bFocused)");
    check(source_contract::InOrder(composeEnd, clearCompose) &&
        source_contract::InOrder(clearCompose, composeUpdate) &&
        source_contract::Before(setFocus, "if (!bFocused)", "m_strComposeText[0] = 0;"),
        "CS-070 the Windows message and focus loss clear pending composition");
    const auto mouseButton = source_contract::Method(ReadAppSource("internal/ui/controls/SButton.cpp"),
        "int SButton::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    const auto buttonRelease = source_contract::From(mouseButton, "case WM_LBUTTONUP:");
    check(source_contract::Before(buttonRelease, "m_bPressed = 0;", "dwServerTime - m_dwOldTime > 500") &&
        source_contract::Before(buttonRelease, "m_dwOldTime = dwServerTime;", "m_pEventListener->OnControlEvent"),
        "CS-071 release consumes the press before throttling or dispatch");
    const auto controlType = source_contract::Method(ReadAppSource("internal/ui/controls/SControlBase.cpp"),
        "CONTROL_TYPE SControl::GetControlType()");
    const auto fieldUi = ReadAppSource("internal/app/scenes/TMFieldSceneUI.cpp");
    check(controlType.find("return m_eCtrlType;") != std::string::npos &&
        source_contract::Before(fieldUi, "control->GetControlType() == CONTROL_TYPE::CTRL_TYPE_LISTBOX",
            "LoadMsgText(static_cast<SListBox*>(control), path);"),
        "B18#01 mix descriptions load through the concrete control type");
    const auto checkbox = source_contract::Method(ReadAppSource("internal/ui/controls/SCheckBox.cpp"),
        "int SCheckBox::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(checkbox, "if (!m_bSelectEnable)", "m_bValue = m_bValue == 0;") &&
        source_contract::Before(checkbox, "m_bOver = PointInRect(", "if (!m_bOver)") &&
        source_contract::Before(checkbox, "if (!m_bOver)", "m_bValue = m_bValue == 0;"),
        "B18#02 disabled and missed clicks leave checkbox value and listener untouched");
    const auto containerMouse = source_contract::Method(ReadAppSource("internal/ui/SControlContainer.cpp"),
        "int SControlContainer::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    const auto fieldMouse = source_contract::Method(ReadAppSource("internal/app/scenes/TMFieldSceneInput.cpp"),
        "int TMFieldScene::OnMouseEventCompat(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(containerMouse, "while (pCurrentControl != pRootControl)",
        "if (pCurrentControl->m_pNextLink != nullptr)") &&
        source_contract::Before(containerMouse, "const bool modalOwnsEvent = pRootControl != m_pControlRoot;",
            "pCurrentControl->OnMouseEvent(") &&
        containerMouse.find("return modalOwnsEvent || bProcessed;") != std::string::npos &&
        source_contract::Before(fieldMouse, "m_pControlContainer->ActiveModalControl();", "!bItemPanelHit && !modalActive;"),
        "B18#03 the modal subtree owns its mouse event even during dismissal and PGT input");
    const auto tooltipSize = source_contract::Method(ReadAppSource("internal/ui/SGridTooltip.cpp"),
        "void SGridControl::UpdateDescPanelHeight()");
    check(source_contract::Before(tooltipSize, "lastParamText->m_nPosY + lastParamText->m_nHeight",
        "pFScene->m_pDescPanel->SetHeight(descPanelHeight);"),
        "B11#01 default tooltip height uses the initialized layout row");
    const auto listSource = ReadAppSource("internal/ui/controls/SListBox.cpp");
    const auto range = source_contract::Method(listSource, "void SListBox::UpdateScrollRange(bool showEnd)");
    check(source_contract::Before(range, "LastStartItemIndex();", "m_pScrollBar->SetMaxValue(last);") &&
        source_contract::Method(listSource, "void SListBox::SetSize(float nWidth, float nHeight)")
            .find("UpdateScrollRange();") != std::string::npos &&
        source_contract::Method(listSource, "int SListBox::DeleteItem(int inItemIndex)")
            .find("UpdateScrollRange();") != std::string::npos,
        "CS-072 list resize and removal synchronize the scrollbar with the viewport");
    const auto buttonSource = ReadAppSource("internal/ui/controls/SButton.cpp");
    const auto buttonCtor = source_contract::Method(buttonSource,
        "SButton::SButton(int inTextureSetIndex, float inX, float inY, float inWidth, float inHeight, "
        "unsigned int idwColor, int bSound, const char* istrText)\n"
        "\t: SPanel(inTextureSetIndex, inX, inY, inWidth, inHeight, idwColor, RENDERCTRLTYPE::RENDER_IMAGE_STRETCH)");
    const auto editSource = ReadAppSource("internal/ui/controls/SEditableText.cpp");
    check(source_contract::Before(buttonCtor, "bounded_text::Copy(caption, istrText", "BASE_UnderBarToSpace(caption)") &&
        source_contract::Before(editSource, "editable_text_bounds::CopyPrefix(m_strText, istrText", "BASE_UnderBarToSpace(m_strText)") &&
        source_contract::Lacks(editSource, "BASE_UnderBarToSpace(const_cast"),
        "B18#04 both constructors normalize their own copies of the input");
    const auto captionDraw = source_contract::Method(ReadAppSource("internal/platform/windows/RenderDevicePrimitives.cpp"),
        "void RenderDevice::RenderGeomControl(GeomControl* ipControl)");
    check(source_contract::Lacks(buttonCtor, "m_nPosX") && source_contract::Lacks(buttonCtor, "m_nPosY") &&
        source_contract::Before(captionDraw, "font_layout::CenterCaption(", "ipControl->pFont->GetSingleLineWidth()"),
        "BUG-105 button captions use the measured width and leave the button at its resource position");
    const auto serverScene = ReadAppSource("internal/app/scenes/TMSelectServerScene.cpp");
    check(source_contract::Lacks(serverScene, "m_nPosY += 2") && source_contract::Lacks(serverScene, "m_nPosX += 1") &&
        source_contract::Before(serverScene, "PlaceCaptions(caption_placement::ServerSelection", "InitializeUI();"),
        "BUG-105 the server lists use scaled offsets");
    const auto buttonDraw = source_contract::Method(buttonSource,
        "void SButton::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    check(source_contract::Before(mouseButton, "m_bOver = PointInRect(", "m_pAltText->SetVisible(m_bOver || m_cAlwaysAlt != 0)") &&
        source_contract::Before(buttonDraw, "m_bVisible && (m_cAlwaysAlt != 0 || m_pAltText->IsVisible())",
            "m_pAltText->FrameMove2("),
        "B18#05 the button draws a permanent caption before and after mouse input");
    const auto panelInput = source_contract::Method(ReadAppSource("internal/ui/controls/SPanel.cpp"),
        "int SPanel::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    const auto editChar = source_contract::Method(editSource,
        "int SEditableText::OnCharEvent(char iCharCode, int lParam)");
    check(source_contract::Before(panelInput, "if (controls && m_bPickable", "controls->m_pPickedControl = this;") &&
        source_contract::Before(panelInput, "if (controls && controls->m_pPickedControl == this)",
            "controls->m_pPickedControl = nullptr;") &&
        source_contract::Before(editChar, "if (g_pCurrentScene && g_pCurrentScene->m_pControlContainer)",
            "g_pCurrentScene->m_pControlContainer->ClearFocusedControl(this);"),
        "B18#06 optional input owners guard capture and release their own focus");
    const auto listEvent = source_contract::Method(listSource,
        "int SListBox::OnControlEvent(DWORD idwControlID, DWORD idwEvent)");
    const auto listInput = source_contract::Method(listSource,
        "int SListBox::OnMouseEvent(unsigned int dwFlags, unsigned int wParam, int nX, int nY)");
    check(source_contract::Before(listEvent, "idwEvent == 2 && m_pScrollBar", "m_pScrollBar->Up();") &&
        source_contract::Before(listEvent, "idwEvent == 4 && m_pScrollBar", "m_pScrollBar->Down();") &&
        source_contract::Before(listInput, "m_nVisibleCount <= 0", "grid_cell_geometry::CellAt(") &&
        source_contract::Before(listInput, "row < m_nVisibleCount && row < m_nNumItem - m_nStartItemIndex", "GetItem(itemIndex)") &&
        source_contract::Before(listInput, "GetItem(itemIndex) || m_dwControlID == 12545",
            "m_nSelectedItem = GetItem(itemIndex) ? itemIndex : -1;"),
        "B18#07 optional paging and mouse release respect the visible populated rows");
    const auto textSource = ReadAppSource("internal/ui/controls/SText.cpp");
    const auto textDraw = source_contract::Method(textSource,
        "void SText::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    const auto setText = source_contract::Method(textSource, "void SText::SetText(char* istrText, int bCheckZero)");
    check(source_contract::Before(textDraw, "g_pDevice ? g_pDevice->m_hDC : nullptr", "dc && resource_text::Measure(dc, display") &&
        source_contract::Before(textDraw, "display[i] = overlay->strString[i];", "dc && resource_text::Measure(dc, display") &&
        source_contract::Before(textDraw, "resource_text::Measure(dc, overlay->strString", "actual.cx - padded.cx"),
        "B18#08 center alignment measures the full amount and accounts for glyph widths");
    check(source_contract::Before(setText, "if (m_cComma != 2)", "m_Font.SetText(") &&
        source_contract::Before(setText, "return;\n\t}", "GeomControl* layers[]") &&
        source_contract::Before(setText, "layers[group]->strString[index] =", "layers[index]->pFont->SetText("),
        "B18#09 layered amounts reach only the raster call after the groups are complete");
    const auto progress = source_contract::Method(ReadAppSource("internal/ui/controls/SProgressBar.cpp"),
        "void SProgressBar::Update()");
    check(source_contract::Before(progress, "if (m_nMax <= 0)", "m_nCurrent = 0;") &&
        source_contract::Before(progress, "std::clamp(m_nCurrent, 0, m_nMax)", "m_nProgressWidth ="),
        "B18#10 progress normalization precedes fill projection");
    const auto editUpdate = source_contract::Method(editSource, "void SEditableText::Update()");
    check(editUpdate.find("m_GCText.pFont->SetText(m_GCText.strString, m_GCText.dwColor, 0);") != std::string::npos,
        "B18#11 the editable text uses its assigned color outside the caret path");
    const auto messageBox = ReadAppSource("internal/ui/controls/SMessageBox.cpp");
    const auto messagePanel = ReadAppSource("internal/ui/controls/SMessagePanel.h");
    const auto setMessage = source_contract::Method(messageBox,
        "void SMessageBox::SetMessage(char* istrMessage, unsigned int dwMessageValue, char* istrMessage2)");
    check(source_contract::Before(messageBox, "istrMessage = istrMessage ? istrMessage :", "new SText(-1, istrMessage") &&
        source_contract::Before(setMessage, "bounded_text::Prepare(text, istrMessage", "strlen(text)") &&
        source_contract::Before(setMessage, "if (istrMessage2)", "resource_text::PromptBreak(") &&
        messagePanel.find("using SPanel::SetVisible;") != std::string::npos,
        "B18#12 optional messages preserve both visibility entry points");
    const auto messagePanelSource = ReadAppSource("internal/ui/controls/SMessagePanel.cpp");
    const auto sceneOwners = ReadAppSource("internal/core/ObjectManager.cpp");
    const auto transition = source_contract::Method(sceneOwners, "void ObjectManager::SetCurrentScene(TMScene* pScene)");
    const auto copyNotice = "currentMessage->m_pText->SetText(previousMessage->m_pText->GetText(), 0)";
    check(source_contract::Before(messagePanelSource, "m_pText = new SText(", "AddChild(m_pText);") &&
        transition.find(copyNotice) != std::string::npos &&
        source_contract::Lacks(messagePanel, "m_pText2") && source_contract::Lacks(sceneOwners, "m_pText2"),
        "B18#14 scene replacement carries only the visible notification text");
    check(source_contract::Before(transition, "previousMessage && currentMessage && previousMessage->m_pText && currentMessage->m_pText",
        copyNotice) && source_contract::Before(transition, copyNotice, "DeleteObject(m_pPreviousScene)"),
        "B06#05 scene replacement checks both text controls before copying the notice");
    const auto reel = ReadAppSource("internal/ui/controls/SReelPanel.cpp");
    const auto reelFrame = source_contract::Method(reel,
        "void SReelPanel::FrameMove2(stGeomList* pDrawList, TMVector2 ivParentPos, int inParentLayer, int nFlag)");
    check(source_contract::Before(reel, "new SPanel(350,", "AddChild(box);") &&
        source_contract::Lacks(reel, "new SPanel(351,") &&
        source_contract::Before(reelFrame, "if (!m_bRoling && m_dwStopTime == 0)",
            "m_pGamBleBox[index]->SetVisible(m_bGamBleBox[index]);"),
        "B18#14 a stopped reel still displays its nine result cells");
    check(source_contract::Lacks(messageBox, "g_UIVer") &&
        source_contract::Before(messageBox, "new SPanel(164, 0.0f, 0.0f, 232.0f, 107.0f", "AddChild(m_pPanel1);") &&
        source_contract::Before(messageBox, "AddChild(m_pCancelButton);", "AddChild(m_pPanelBtn2);") &&
        source_contract::Before(messageBox, "AddChild(m_pPanelBtn2);", "AddChild(m_pPanel1);"),
        "B18#16 confirmation controls retain the 7.48 drawing and click order");
    std::size_t centeredTexts = 0;
    for (auto at = messageBox.find("SText::TEXT_ALIGN_CENTER"); at != std::string::npos;
         at = messageBox.find("SText::TEXT_ALIGN_CENTER", at + 1))
        ++centeredTexts;
    check(centeredTexts == 4 && source_contract::Lacks(setMessage, "SetSize(") &&
        messageBox.find("kMessageLeft = (kFrameWidth - kMessageTextWidth) * 0.5f") != std::string::npos,
        "BUG-118 the confirmation caption and its three text rows are centered in the frame");
    const auto affect = source_contract::Method(fieldUi, "int TMFieldScene::Affect_Main(unsigned int dwServerTime)");
    const auto caption = affect.find("m_pAffectDesc->SetText(");
    check(source_contract::InOrder(affect.find("if (tooltip.icon)"), caption) &&
        affect.find("m_pAffectDesc->SetText(", caption + 1) == std::string::npos &&
        affect.find("m_pAffectDesc->SetVisible(tooltip.icon != nullptr)") != std::string::npos,
        "CS-075 only the final hovered caption can change the cached text");
    check(source_contract::Before(affect, "8LL * nativeTime", "std::clamp(nativeSeconds") &&
        source_contract::Before(affect, "if (nativeTime >= 10)", "const auto blinkDelay") &&
        affect.find("GetTimeString(timeText, tooltip.seconds, tooltip.nativeTime);") != std::string::npos,
        "affect tooltips use one duration snapshot and skip blinking for long effects");

    // Native scene construction uses one 300x16 candidate row at (28, H-20).
    for (const float width : {640.0f, 799.0f, 800.0f, 1024.0f, 1920.0f})
        for (const float height : {480.0f, 600.0f, 768.0f, 1080.0f})
            for (const float scale : {1.0f, 1.25f, 1.8f, 2.0f})
            {
                const auto rect = ImeCandidateLayout(width, height, scale);
                check(rect.x == 28.0f && rect.height == 16.0f &&
                    rect.width == (width < 800.0f ? 350.0f : 300.0f),
                    "the candidate line preserves native geometry and the physical-width threshold");
                check(std::fabs(rect.y * scale - (height - 20.0f * scale)) < 0.001f,
                    "the candidate line stays twenty scaled pixels above the viewport bottom");
            }
    const auto scene = ReadAppSource("internal/app/scenes/TMScene.cpp");
    check(scene.find("const auto candidateRect = ImeCandidateLayout(") != std::string::npos &&
        scene.find("candidateRect.x, candidateRect.y, candidateRect.width, candidateRect.height,") != std::string::npos,
        "scene construction uses the tested IME layout");
    check(scene.find("m_pTextCandidate[0] = new SText") != std::string::npos &&
        scene.find("m_pTextCandidate[nImeCounta] = new SText") == std::string::npos &&
        scene.find("m_pTextCandidate[nImeCount] = 0;") != std::string::npos,
        "only the first candidate control is constructed; spare pointers remain null");
    check(scene.find("m_pTextCandidate[0]->SetVisible(0);") != std::string::npos &&
        scene.find("m_pControlContainer->AddItem(static_cast<SControl*>(m_pTextCandidate[0]));") != std::string::npos,
        "the candidate row starts hidden and belongs to the scene control container");
    check(!app.empty(), "NewApp source is available");
    check(app.find("\tg_UIVer = 2;\n") != std::string::npos, "the client always selects UI mode 2");
    check(app.find("g_UIVer = Config.Config[9];") == std::string::npos &&
        app.find("g_UIVer = 1;") == std::string::npos, "config.txt CLASSIC cannot select the classic UI");

    const auto grid = ReadAppSource("internal/ui/SGridItem.cpp");
    check(grid.find("m_GCObj.nTextureSetIndex = g_UIVer == 2 ? 199 : 1;") != std::string::npos,
        "image items take the modern atlas from the single UI mode");

    // FUN_004528c5 mirrors the selected skill damage into Character text 0x450.
    const auto input = ReadAppSource("internal/app/scenes/TMFieldSceneInput.cpp");
    const auto skillKey = source_contract::Method(input, "int TMFieldScene::SelectShortSkill(int slot)");
    const auto damage = source_contract::Method(input, "void TMFieldScene::RefreshSelectedSkillDamage()");
    check(skillKey.find("RefreshSelectedSkillDamage();") != std::string::npos &&
        damage.find("FindControl(TMT_CI_ATRT)") != std::string::npos &&
        damage.find("for (SText* target : {m_pSkillDam, pCharSkillDam})") != std::string::npos,
        "skill damage reaches both the HUD cell and Character text 0x450");

    // FieldScene2 has a single EXP progress bar (1171); the later client's ten
    // EXP segments (65655..) are absent, so C.C. must anchor on the native bar.
    const auto automation = ReadAppSource("internal/app/scenes/TMFieldSceneAutomation.cpp");
    check(automation.find("FindControl(TMP_EXP_PROGRESS)") != std::string::npos &&
        automation.find("P_EXP_PROGRESS1") == std::string::npos,
        "the C.C. dialog anchors on the native EXP bar");

    // FUN_004662c5 0x279: System "server" opens panel 0x3000 (list 0x3001)
    // and quits only when that panel is missing; 0x3001 refuses above 699.
    const auto field = ReadAppSource("internal/app/scenes/TMFieldScene.cpp");
    const auto ui = ReadAppSource("internal/app/scenes/TMFieldSceneUI.cpp");
    const auto fieldInit = source_contract::Method(ui, "int TMFieldScene::InitializeCompatFieldScene()");
    check(fieldInit.find("FindControl(TMP_SELECTER)") != std::string::npos &&
        fieldInit.find("selector->SetVisible(0);") != std::string::npos &&
        fieldInit.find("background->SetNextNode(selector);") != std::string::npos,
        "the flyout starts with its opaque selector hidden and ordered before the icons");
    const auto menuSelector = source_contract::Method(ui, "void TMFieldScene::UpdateMainMenuSelector()");
    const auto menuVisible = menuSelector.find("m_pMiniPanel->IsVisible()");
    const auto showSelector = menuSelector.find("selector->SetVisible(1);");
    check(menuVisible != std::string::npos && showSelector != std::string::npos &&
        menuSelector.find("selector->SetVisible(0);") < menuVisible &&
        menuSelector.find("button->IsVisible() && button->IsOver()") < showSelector &&
        menuSelector.find("selector->SetPos(button->m_nPosX - 1.0f, button->m_nPosY - 1.0f);") != std::string::npos,
        "only a hovered flyout button receives the selector at its one-pixel inset");
    const auto menuFrame = source_contract::Method(field, "int TMFieldScene::FrameMove(unsigned int dwServerTime)");
    const auto submitControls = menuFrame.find("TMScene::FrameMove(dwServerTime);");
    check(submitControls != std::string::npos && menuFrame.find("UpdateMainMenuSelector();") < submitControls,
        "the flyout selector updates before the controls enter the render queue");
    check(ui.find("m_pHelpList[1]->m_nMaxCount = 256;") != std::string::npos &&
        ui.find("TMScene::LoadMsgText2(m_pHelpList[1], \"UI\\\\command.txt\", 0, 255);") != std::string::npos,
        "the complete Help guide loads beyond the former hundred-row limit");
    const auto helpTabs = source_contract::Method(ui, "void TMFieldScene::SelectHelpTab(int tabIndex)");
    check(helpTabs.find("LoadMsgText2(m_pHelpList[0], \"UI\\\\interface.txt\", 0, 99);") != std::string::npos &&
        helpTabs.find("LoadMsgText2(m_pHelpList[0], \"UI\\\\chat.txt\", 0, 99);") != std::string::npos,
        "the first Help tab and the chat tab load their own guides into the shared list");
    for (const float width : {800.0f, 1024.0f, 1280.0f, 1920.0f, 2560.0f})
        for (const float height : {600.0f, 768.0f, 1080.0f, 1440.0f})
            for (const float scale : {0.5f, 1.0f, 1.25f, 1.8f})
            {
                const float panelWidth = 492.0f * scale, panelHeight = 430.0f * scale;
                const auto origin = CenteredPanelOrigin(width, height, panelWidth, panelHeight);
                check(std::fabs(origin.x + panelWidth * 0.5f - width * 0.5f) < 0.001f &&
                    std::fabs(origin.y + panelHeight * 0.5f - height * 0.5f) < 0.001f,
                    "Help center matches the viewport at each resolution and UI scale");
            }
    for (const char* method : {"void TMFieldScene::PositionCompatQuestPanel()",
        "void TMFieldScene::PositionCompatHelpPanel()"})
        check(source_contract::Method(ui, method).find("CenteredPanelOrigin(") != std::string::npos,
            "Help and Quest share the tested pixel centering policy");
    const auto helpKey = source_contract::Method(input, "int TMFieldScene::OnKeyHelp(char iCharCode, int lParam)");
    check(helpKey.find("PositionCompatHelpPanel();") != std::string::npos &&
        source_contract::Method(ui, "void TMFieldScene::SelectHelpTab(int tabIndex)")
            .find("PositionCompatHelpPanel();") != std::string::npos,
        "Help reopening and page changes refresh the complete window position");
    const auto compatControls = source_contract::Method(field,
        "ExtractedFlow TMFieldScene::OnCompatFieldControl(unsigned int& dwServerTime, unsigned int& idwControlID, int& extractedResult)");
    const auto helpMenu = compatControls.find("case B_HELP:");
    if (helpMenu == std::string::npos) {
        check(false, "the Helper menu uses the shared open and close path");
    } else {
        const auto nextControl = compatControls.find("case ", helpMenu + 1);
        const auto menuToggle = compatControls.substr(helpMenu, nextControl - helpMenu);
        check(menuToggle.find("OnKeyHelp('h', 0);") != std::string::npos &&
            source_contract::InOrder(helpKey.find("SelectHelpTab(0);"), helpKey.find("SetHelpPanelVisible(bVisible == 0);")),
            "the Helper menu uses the shared toggle and selects the default page before reopening");
    }
    const auto submission = source_contract::Method(field,
        "ExtractedFlow TMFieldScene::OnChatEditSubmit(unsigned int& dwServerTime, STRUCT_MOB*& pMobData, int& extractedResult)");
    const auto controlEvent = source_contract::Method(field,
        "int TMFieldScene::OnControlEvent(unsigned int idwControlID, unsigned int idwEvent)");
    check(source_contract::Before(controlEvent, "isChatEdit && !m_pEditChat", "OnChatEditSubmit("),
        "B02#05 field chat events require the editor before submission and history");
    check(source_contract::Before(submission, "!pPartyList ||", "pPartyList->m_nNumItem <= 0"),
        "B02#05 party chat checks its list before reading the member count");
    const auto inventoryClose = source_contract::From(compatControls, "case 368:");
    const auto characterClose = source_contract::From(compatControls, "case 533:");
    const auto skillClose = source_contract::From(compatControls, "case 1913:");
    check(source_contract::Before(inventoryClose, "m_pInvenPanel && m_pInvenPanel->IsVisible()", "SetVisibleInventory()") &&
        source_contract::Before(inventoryClose, "m_pShopPanel && m_pShopPanel->IsVisible()", "SetVisibleShop(0)") &&
        source_contract::Before(inventoryClose, "FindControl(TMB_EQUIP)", "button->SetSelected(0)") &&
        source_contract::Before(characterClose, "if (m_pCPanel)", "m_pCPanel->SetVisible(0)") &&
        source_contract::Before(characterClose, "FindControl(TMB_CHAR)", "button->SetSelected(0)") &&
        source_contract::Before(skillClose, "CloseSkillMaster()", "m_pSkillPanel->SetVisible(0)") &&
        source_contract::Before(skillClose, "FindControl(TMB_SKILL)", "button->SetSelected(0)"),
        "native close events retain the panel guards, inventory cascade and button reset");
    for (const auto test : {"B_INV_CLOSE)", "B_CHAR_CLOSE)", "B_SKILL_CLOSE)",
        "B_CCMODE_SYSTEM)", "B_CCMODE_DLG_MOUNT)", "B_CCMODE_DLG_HP)", "B_CCMODE_DLG_MODE)",
        "P_CCMODE_DLG_PONT)", "B_CHAR)", "B_EQUIP)", "B_SYSTEM)", "B_AUTOTRADEBTN)",
        "B_QUESTLOG ||", "668)"})
        check(source_contract::Lacks(controlEvent, std::string("idwControlID == ") + test),
            "field dispatch has one owner for the shipped control");
    const auto noticeOk = source_contract::From(controlEvent, "if (idwControlID == TMB_MSG_OK)");
    check(source_contract::Before(noticeOk, "if (!m_pMsgPanel)", "m_pMsgPanel->SetVisible(0)") &&
        source_contract::Before(noticeOk, "m_pMsgPanel->SetVisible(0)", "m_pControlContainer->SetFocusedControl(0)"),
        "B02#05 an absent notice panel cannot consume the current focus");
    check(source_contract::Lacks(controlEvent, "m_pRPSGamePanel") && source_contract::Lacks(controlEvent, "\"_RPS_\""),
        "B02#05 the unbound RPS controls do not enter a whisper send path");
    const auto guildMenu = source_contract::Method(field, "ExtractedFlow TMFieldScene::OnPgtGuildButton(int& extractedResult)");
    const auto inviteBegin = controlEvent.find("if (idwControlID == 863)");
    const auto inviteEnd = controlEvent.find("if (idwControlID == 912)");
    const auto inviteMenu = source_contract::InOrder(inviteBegin, inviteEnd)
        ? controlEvent.substr(inviteBegin, inviteEnd - inviteBegin) : std::string{};
    check(guildMenu.find("m_pBtnPGTGuildWar->SetVisible(CanDeclareGuildWar(m_pMyHuman, m_pPGTOver->m_usGuild))") != std::string::npos &&
        source_contract::Lacks(guildMenu, "m_pBtnPGTGuildWar->SetVisible(1)") &&
        source_contract::Before(inviteMenu, "rank >= 3 && rank <= 9", "m_pBtnPGTGICommon->SetVisible(canRecruit)") &&
        inviteMenu.find("m_pPGTOver != m_pMyHuman && !m_pPGTOver->m_usGuild") != std::string::npos &&
        source_contract::Lacks(inviteMenu, "m_pBtnPGTGICommon->SetVisible(0)"),
        "B02#03 each guild submenu sets the final button visibility directly");
    const auto warPrompt = source_contract::From(controlEvent, "if (idwControlID == TMB_PGT_GWAR)");
    const auto confirms = source_contract::Method(field,
        "int TMFieldScene::OnMsgBoxEvent(unsigned int idwControlID, unsigned int idwEvent, unsigned int dwServerTime)");
    const auto warConfirmation = source_contract::From(confirms, "case TMB_PGT_GWAR:");
    check(source_contract::Before(warPrompt, "CanDeclareGuildWar(m_pMyHuman, m_pPGTOver->m_usGuild)", "m_pMessageBox->SetMessage(") &&
        source_contract::Before(warConfirmation, "CanDeclareGuildWar(m_pMyHuman, targetGuild)", "SendPacket("),
        "B02#03 guild war uses the same eligibility at visibility, prompt, and confirmation");
    const auto serverCommand = submission.find("command == chat_submit::Command::ServerQuery");
    const auto session = ReadAppSource("internal/app/scenes/TMFieldSceneSessionPackets.cpp");
    const auto transfer = source_contract::Method(session,
        "bool TMFieldScene::RequestChannelTransfer(MSG_MessageWhisper& request)");
    check(source_contract::InOrder(serverCommand, submission.find("? RequestChannelTransfer(stMsgWhisper)")) &&
        field.find("RequestChannelTransfer(stWhisper)") != std::string::npos &&
        source_contract::InOrder(transfer.find("ChannelTransferPending(timeGetTime())"), transfer.find("SendOneMessage(")) &&
        source_contract::InOrder(transfer.find("SendOneMessage("), transfer.find("m_pendingChannelTransfer = PendingChannelTransfer")),
        "chat and panel preserve the first pending transfer and arm it after an accepted send");
    const auto replay = source_contract::Method(session, "bool TMFieldScene::OnChannelTransferDisconnect()");
    const auto connect = source_contract::Method(session,
        "bool TMFieldScene::ConnectChannelTransfer(const MSG_CNFRemoveServer& ticket, int requestedChannel)");
    const auto fail = source_contract::Method(session,
        "void TMFieldScene::FailChannelTransfer(const char* message)");
    const auto publish = source_contract::Method(session, "void TMFieldScene::PublishChannelTransfer()");
    const auto entry = source_contract::Method(session,
        "int TMFieldScene::OnPacketCNFCharacterLogin(MSG_CNFCharacterLogin* pStd)");
    check(source_contract::Before(replay, "m_pendingChannelTransfer.reset()", "ConnectChannelTransfer(ticket, requestedChannel)") &&
        source_contract::Before(connect, "ResolveGameEndpoint", "ConnectServer") &&
        source_contract::Before(connect, "if (!g_pSocketManager->SendPacket", "m_channelTransferTarget = target") &&
        source_contract::Lacks(connect, "m_nServerIndex ="),
        "G10 consume the ticket once and queue the login before retaining the candidate");
    check(source_contract::Before(fail, "CloseSocket()", "SetCurrentState(") &&
        source_contract::Before(fail, "SetVisible(1, 1)", "SetCurrentState(") &&
        source_contract::Before(publish, "m_nServerIndex = m_channelTransferTarget->channel",
            "m_channelTransferTarget.reset()") &&
        source_contract::Before(entry, "PublishChannelTransfer()", "TM_FIELD2_STATE"),
        "G10 carry the transport notice into selection and publish the destination on entry");
    const auto fieldPackets = source_contract::Method(field,
        "int TMFieldScene::OnPacketEvent(unsigned int dwCode, char* buf)");
    check(source_contract::Before(fieldPackets, "g_pCurrentScene != this", "HandleChannelTransferNotice(") &&
        source_contract::Before(fieldPackets, "ConnectionGeneration()", "HandleChannelTransferNotice(") &&
        source_contract::Before(fieldPackets, "ExpireChannelTransfer()", "HandleChannelTransferNotice("),
        "G02 only the current field and connection can settle a transfer before its deadline");
    const auto party = source_contract::Method(ui, "void TMFieldScene::PositionCompatPartyPanel()");
    check(party.find("PartyHintOffsetX(m_pPartyBtn->m_nWidth,") != std::string::npos &&
        party.find("m_pAltText->m_nPosX +") == std::string::npos,
        "reopening the Party panel recomputes the hint from the button width");
    for (const float scale : {0.5f, 1.0f, 1.25f, 1.8f, 4.0f})
    {
        float hintX = 0.0f;
        for (int opening = 0; opening < 100; ++opening)
            hintX = PartyHintOffsetX(20.0f * scale, scale);
        check(hintX == 15.0f * scale, "Party hint offset is stable at every supported scale");
    }

    FakeMouse mouse;
    mouse.sample.lX = 8;
    mouse.sample.lY = -4;
    mouse.sample.lZ = 120;
    mouse.sample.rgbButtons[2] = 0x80;
    DIMOUSESTATE2 sample{};
    check(PollCameraMouse(&mouse, sample) && sample.lX == 8 && sample.lY == -4 &&
        sample.lZ == 120 && sample.rgbButtons[2] == 0x80 && mouse.acquisitions == 0 &&
        mouse.lastSize == sizeof(DIMOUSESTATE2), "successful polling delivers a complete current sample");
    for (const HRESULT failure : {DIERR_INPUTLOST, DIERR_NOTACQUIRED, E_FAIL})
    {
        mouse.result = failure;
        mouse.acquireResult = DIERR_INPUTLOST;
        const auto before = mouse.acquisitions;
        const auto readsBefore = mouse.reads;
        check(!PollCameraMouse(&mouse, sample) && mouse.acquisitions == before + 1 &&
            mouse.reads == readsBefore + 1 && sample.lX == 0 && sample.lY == 0 &&
            sample.lZ == 0 && sample.rgbButtons[2] == 0,
            "failed polling discards deltas and attempts reacquisition only once per frame");
    }
    mouse.result = S_OK;
    mouse.sample = {};
    check(PollCameraMouse(&mouse, sample) && sample.lZ == 0 && sample.rgbButtons[2] == 0,
        "focus recovery does not replay old wheel or rotation input");
    sample.lZ = 120;
    check(!PollCameraMouse<FakeMouse>(nullptr, sample) && sample.lZ == 0,
        "a missing input device produces no sample");
    const auto translator = ReadAppSource("internal/core/EventTranslator.cpp");
    const auto inputInit = source_contract::Method(translator,
        "int EventTranslator::InitializeInputDevice(HWND hWnd)");
    check(inputInit.find("Finalize();") != std::string::npos &&
        inputInit.find("if (FAILED(m_pDI->CreateDevice") != std::string::npos &&
        source_contract::InOrder(inputInit.find("Finalize();"), inputInit.find("return 0;")),
        "B06#03 DirectInput setup failures release previously created interfaces");
    const auto candidates = source_contract::Method(translator, "void EventTranslator::SetVisibleCandidateList(int lParam, int bVisible)");
    check(candidates.find("SText* pCandidateText = pScene->m_pTextCandidate[0];") != std::string::npos &&
        candidates.find("if (pScene->m_pTextCandidate[i] != nullptr)") != std::string::npos &&
        candidates.find("pCandidateText->SetText(candidateText, 0);") != std::string::npos,
        "candidate notifications use the single row and tolerate absent spare controls");
    const auto poll = source_contract::Method(translator, "int EventTranslator::ReadInputEventData(bool captured)");
    const auto camera = source_contract::Method(translator, "int EventTranslator::CameraEventData()");
    check(poll.find("m_hasMouseSample = PollCameraMouse(m_pMouseDevice, dims2);") != std::string::npos &&
        poll.find("dx = dy = wheel = viewchange = 0;") != std::string::npos,
        "the input translator uses the tested polling path and clears transient deltas");
    check(source_contract::InOrder(camera.find("if (!m_hasMouseSample)"), camera.find("TMCamera* pCamera")) &&
        source_contract::InOrder(camera.find("m_hasMouseSample = false;"), camera.find("TMCamera* pCamera")) &&
        camera.find("CameraZoomDistance(") != std::string::npos,
        "camera updates require and consume a fresh sample before accessing camera state");
    for (const int view : {0, 1})
        for (const int rotation : {0, 1})
            for (const int rawWheel : {-120, 120})
            {
                const int wheel = rotation ? -rawWheel : rawWheel;
                const int direction = view == 0 ? rawWheel : wheel;
                check(CameraZoomDistance(5.0f, 1.2f, 10.0f, view, wheel, rawWheel) ==
                    (direction < 0 ? 4.5f : 5.5f),
                    "zoom direction and displacement agree for both camera settings");
                const float atNear = CameraZoomDistance(1.2f, 1.2f, 10.0f, view, wheel, rawWheel);
                const float atFar = CameraZoomDistance(10.0f, 1.2f, 10.0f, view, wheel, rawWheel);
                check(atNear >= 1.2f && atNear <= 1.7f && atFar >= 9.5f && atFar <= 10.0f,
                    "scrolling respects near and far limits and can leave either limit");
            }
    check(CameraZoomDistance(5.0f, 1.2f, 10.0f, 0, -24000, -24000) == 1.2f &&
        CameraZoomDistance(5.0f, 1.2f, 10.0f, 0, 24000, 24000) == 10.0f,
        "multiple wheel notches cannot overshoot the camera bounds");
    check(CameraZoomDistance(5.0f, 1.2f, 10.0f, 0, 0, 0) == 5.0f,
        "no wheel movement preserves the distance");

    for (const int view : {0, 1})
        for (const int rotation : {0, 1})
            for (const float nearLimit : {1.2f, 2.5f})
            {
                const int rawOut = view == 1 && rotation ? -120 : 120;
                const int wheelOut = rotation ? -rawOut : rawOut;
                float distance = camera_zoom::FieldDefaultDistance;
                check(distance > camera_zoom::LegacyDistance &&
                    distance < camera_zoom::FieldMaximumDistance,
                    "field entry leaves room for further zoom out");
                for (int step = 0; step < 12; ++step)
                    distance = CameraZoomDistance(distance, nearLimit,
                        camera_zoom::FieldMaximumDistance, view, wheelOut, rawOut);
                check(distance == 24.0f,
                    "both camera settings can pass the previous limit and stop at 24");
                distance = CameraZoomDistance(distance, nearLimit,
                    camera_zoom::FieldMaximumDistance, view, -wheelOut, -rawOut);
                check(distance == 23.5f,
                    "zoom can return from the expanded maximum without locking");
                distance = CameraZoomDistance(distance, nearLimit,
                    camera_zoom::FieldMaximumDistance, view, -wheelOut * 200, -rawOut * 200);
                check(distance == nearLimit,
                    "expanded zoom preserves mounted and unmounted near limits");
            }
    check(camera_zoom::GroundTilePadding(3.5f) == 0 &&
        camera_zoom::GroundTilePadding(20.0f) == 0 &&
        camera_zoom::GroundTilePadding(20.5f) == 1 &&
        camera_zoom::GroundTilePadding(22.0f) == 1 &&
        camera_zoom::GroundTilePadding(22.5f) == 2 &&
        camera_zoom::GroundTilePadding(24.0f) == 2 &&
        camera_zoom::GroundTilePadding(30.0f) == 2,
        "terrain query padding follows zoom and stays bounded at two tile rings");
    check(camera_zoom::GroundRenderPadding(20.0f) == 0 &&
        camera_zoom::GroundRenderPadding(camera_zoom::FieldDefaultDistance) == 4 &&
        camera_zoom::GroundRenderPadding(camera_zoom::FieldMaximumDistance) == 8 &&
        camera_zoom::GroundRenderPadding(100.0f) == 8,
        "extended zoom uses a wider but bounded draw window");
    check(camera_zoom::GroundPrefetchDistance(14, 20.0f, false) == 14 &&
        camera_zoom::GroundPrefetchDistance(20, 20.0f, false) == 20 &&
        camera_zoom::GroundPrefetchDistance(14, camera_zoom::FieldDefaultDistance, false) == 30 &&
        camera_zoom::GroundPrefetchDistance(20, camera_zoom::FieldMaximumDistance, false) == 36 &&
        camera_zoom::GroundPrefetchDistance(14, 100.0f, false) == 36,
        "dungeon and underwater preloading keep the zoom-based limit");
    check(camera_zoom::GroundPrefetchDistance(14, 7.0f, true) == 64 &&
        camera_zoom::GroundPrefetchDistance(14, camera_zoom::FieldDefaultDistance, true) == 64 &&
        camera_zoom::GroundPrefetchDistance(20, camera_zoom::FieldMaximumDistance, true) == 64,
        "outdoor terrain preloads beyond the old view at each zoom");
    const auto zoomWorld = ReadAppSource("internal/app/scenes/TMFieldSceneWorld.cpp");
    const auto initCamera = source_contract::Method(zoomWorld, "void TMFieldScene::InitCameraView()");
    const auto changeCamera = source_contract::Method(zoomWorld, "void TMFieldScene::SetCameraView()");
    check(initCamera.find("if (m_pSky)\n\t\tm_pSky->m_bVisible = 0;") != std::string::npos &&
        source_contract::Before(changeCamera, "if (m_pSky)\n\t\tm_pSky->m_bVisible = 0;", "pBtnCamera->SetSelected(0);"),
        "camera entry and cycling tolerate an absent sky and keep the same button state");
    check(initCamera.find("m_fMaxCamLen = camera_zoom::FieldMaximumDistance;") != std::string::npos &&
        initCamera.find("m_fSightLength = camera_zoom::FieldDefaultDistance;") != std::string::npos &&
        initCamera.find("m_fWantLength = camera_zoom::FieldDefaultDistance;") != std::string::npos &&
        changeCamera.find("m_fSightLength = camera_zoom::FieldDefaultDistance;") != std::string::npos,
        "field entry and the normal camera preset share the farther default");
    check(camera.find("? camera_zoom::FieldDefaultDistance : pCamera->m_fMaxCamLen;") != std::string::npos &&
        camera.find("targetDistance * fProgress;") != std::string::npos,
        "the entry animation ends at the field default instead of the wheel maximum");
    const auto entryStart = camera.find("else if (pCamera->m_nEarthLevel == 10)");
    const auto entryEnd = camera.find("else", entryStart + 4);
    check(source_contract::Before(initCamera, "m_fBackVerticalAngle = pCamera->m_fVerticalAngle;", "pCamera->EarthQuake(10);") &&
        source_contract::Before(initCamera, "m_fBackHorizonAngle = pCamera->m_fHorizonAngle;", "pCamera->EarthQuake(10);") &&
        entryStart != std::string::npos && entryEnd != std::string::npos &&
        camera.substr(entryStart, entryEnd - entryStart).find("m_fBack") == std::string::npos &&
        camera.substr(entryStart, entryEnd - entryStart).find("m_fWantLength =") == std::string::npos,
        "field entry retains the final camera pose across missing or partial mouse samples");
    const auto zoomPackets = ReadAppSource("internal/game/entities/TMHumanPackets.cpp");
    const auto teleportCamera = source_contract::Method(zoomPackets, "int TMHuman::OnPacketIllusion(MSG_STANDARD* pStd)");
    const auto enterDungeon = teleportCamera.find("if (bDestIsDungeon == 1 && !bNowIsDungeon)");
    const auto leaveDungeon = teleportCamera.find("else if (bNowIsDungeon == 1 && !bDestIsDungeon)");
    check(enterDungeon != std::string::npos && leaveDungeon != std::string::npos &&
        teleportCamera.find("m_fMaxCamLen = camera_zoom::FieldMaximumDistance;", enterDungeon) < leaveDungeon &&
        teleportCamera.find("m_fMaxCamLen = camera_zoom::FieldMaximumDistance;", leaveDungeon) != std::string::npos &&
        teleportCamera.find("m_fMaxCamLen = 20.0f;") == std::string::npos,
        "both dungeon transitions retain the expanded zoom limit");
    const auto zoomRender = ReadAppSource("internal/render/world/terrain/TMGroundRender.cpp");
    const auto zoomQueries = ReadAppSource("internal/render/world/terrain/TMGroundQueries.cpp");
    check(zoomRender.find("camera_zoom::GroundRenderPadding(pCamera->m_fSightLength)") != std::string::npos &&
        zoomRender.find("nLen = 13 + cameraTilePadding;") != std::string::npos &&
        zoomRender.find("+ cameraTilePadding / 2;") != std::string::npos &&
        zoomQueries.find("camera_zoom::GroundTilePadding(pCamera->m_fSightLength)") != std::string::npos &&
        zoomQueries.find("int nClipIndex = 25 + cameraTilePadding * 2;") != std::string::npos &&
        zoomQueries.find("const int pickRadius = 12 + cameraTilePadding;") != std::string::npos,
        "terrain drawing uses the wider render padding and cursor queries keep their own bounds");
    const auto sceneFrame = source_contract::Method(ReadAppSource("internal/app/scenes/TMScene.cpp"),
        "int TMScene::FrameMove(unsigned int dwServerTime)");
    check(source_contract::Before(sceneFrame,
            "camera_zoom::GroundPrefetchDistance(nShold, camera->m_fSightLength,",
            "if (dX >= 0 && dX < prefetchDistance)") &&
        sceneFrame.find("if (dY >= 0 && dY < prefetchDistance)") != std::string::npos &&
        sceneFrame.find("ground_neighbor::Crossed(dX, dY, static_cast<float>(nShold))") != std::string::npos,
        "field streaming uses expanded preload distance while switches use the original distance");
    const auto opener = source_contract::Method(ui, "int TMFieldScene::OpenNativeServerPanel()");
    check(field.find("case 633: // native System: select server\n\t\t{ extractedResult = OpenNativeServerPanel();") != std::string::npos,
        "System button 633 opens the native channel panel");
    check(opener.find("if (!m_pServerPanel)") != std::string::npos &&
        opener.find("capacity, 0, 0, {currentGroup, channel}") != std::string::npos &&
        opener.find("m_pServerPanel->SetVisible(1);") != std::string::npos,
        "the channel panel lists the current group and quits only without a panel");
    check(source_contract::Before(opener, "if (!m_pMyHuman || !g_pSocketManager || !g_pTimerManager)",
            "g_pSocketManager->SendPacket(") &&
        source_contract::Before(opener, "if (!g_pObjectManager)", "g_pObjectManager->m_nServerGroupIndex") &&
        source_contract::Before(opener, "if (m_pControlContainer)", "m_pControlContainer->FindControl(TMB_SYSTEM)") &&
        source_contract::Before(opener, "if (m_pMessagePanel)", "m_pMessagePanel->SetVisible(0, 1);") &&
        source_contract::Lacks(opener, "m_pMessagePanel->SetVisible(1, 0);"),
        "channel selection tolerates missing controls and avoids showing an unused loading notice");
    check(field.find("else if (availability == ChannelCapacity::State::Available)") != std::string::npos,
        "a transfer requires fresh capacity from the listener");
    check(ui.find("FindControl(TML_MOVE_SELECT_SERVER)") != std::string::npos &&
        ui.find("m_pServerList->SetEventListener(m_pControlContainer);") != std::string::npos,
        "the native channel list 0x3001 is bound and routed to the field scene");

    // Shutdown released the bone animation buffers twice (NewApp::Finalize and
    // ~MeshManager), crashing on exit from the field.
    const auto meshManager = ReadAppSource("internal/render/mesh/MeshManager.cpp");
    const auto release = source_contract::Method(meshManager, "void MeshManager::ReleaseBoneAnimations()");
    check(finalize.find("free(MeshManager::m_BoneAnimationList") == std::string::npos &&
        finalize.find("MeshManager::ReleaseBoneAnimations();") != std::string::npos &&
        release.find("animation = {};") != std::string::npos,
        "bone animation buffers have one idempotent release");

    // FUN_004f59b4 tints ground items with meshes 737..739 by dwColor[mesh - 737];
    // the 7.69 offset 2980 indexed far outside the three colors.
    const auto item = ReadAppSource("internal/game/entities/TMItem.cpp");
    const auto itemRender = source_contract::Method(item, "int TMItem::Render()");
    check(itemRender.find("if (nMeshIndex < 737 || nMeshIndex > 739)") != std::string::npos &&
        itemRender.find("dwColor[nMeshIndex - 737]") != std::string::npos &&
        itemRender.find("nMeshIndex - 2980") == std::string::npos,
        "tinted item meshes index the native color table");

    // FUN_0051a939: an enemy-guild summon is protected outside the castle while
    // no war runs, and a same-cape target always; 7.69 inverted the guild test.
    const auto combat = ReadAppSource("internal/game/entities/TMHumanCombat.cpp");
    const auto moveAttack = source_contract::Method(combat, "void TMHuman::MoveAttack(TMHuman* pTarget)");
    check(moveAttack.find("pTarget->m_cSummons == 1 && g_pObjectManager->m_usWarGuild != pTarget->m_usGuild && pTarget->m_usGuild)") != std::string::npos &&
        moveAttack.find("(!g_bCastleWar && outsideCastle) || (m_cMantua > 0 && pTarget->m_cMantua == m_cMantua)") != std::string::npos,
        "move-attack protects enemy-guild summons like the native filter");

    // FUN_00503a8c chooses the cape placement by skin class (25/26/33/40), so
    // the Titan cape has no lift and the Eden face uses the Beast Master table.
    const auto humanRender = ReadAppSource("internal/game/entities/TMHumanRender.cpp");
    check(humanRender.find("m_sHeadIndex == 2") == std::string::npos &&
        humanRender.find("m_pMantua->Render(0.07f, 1.2f, -0.12f);") != std::string::npos &&
        humanRender.find("m_pMantua->Render(0.01f, 1.0f, 0.0f);") != std::string::npos,
        "cape placement follows the native skin class");

    // FUN_004431e4 (UI mode 2): special bits 24..31 become items 5096..5103 in
    // the 4x2 grid 571. Dropping this loop made Sephira books learn invisibly.
    for (int i = 0; i < native_special_skill::SlotCount; ++i)
    {
        const auto cell = native_special_skill::SlotCell(i);
        check(native_special_skill::Bit(i) == (1u << (24 + i)) &&
            native_special_skill::ItemIndex(i) == 5096 + i &&
            cell.x == i % 4 && cell.y == i / 4,
            "special skill slots follow the native modern-UI projection");
    }
    check(native_special_skill::ItemIndex(1) == 5000 + 97 && native_special_skill::Bit(1) == 0x02000000u &&
        native_special_skill::ItemIndex(5) == 5000 + 101 && native_special_skill::Bit(5) == 0x20000000u,
        "Conjure Cannon and Spectral Force map to the server's learned bits 25 and 29");
    const auto learnedUi = source_contract::Method(fieldUi, "void TMFieldScene::UpdateCompatLearnedSkillUI()");
    check(learnedUi.find("native_special_skill::SlotCount") != std::string::npos &&
        learnedUi.find("m_pGridSkillBelt->AddItem(pControlItem, cell.x, cell.y)") != std::string::npos &&
        learnedUi.find("m_pGridSkillBelt->PickupItem(cell.x, cell.y)") != std::string::npos,
        "the learned-skill projection fills and clears the special skill grid");
    // FUN_00435b13 types only belts 573/586 as grid 5; grid 571 is a skill list
    // whose items are picked up and dropped on a belt like class skills.
    const auto skillsSource = ReadAppSource("internal/app/scenes/TMFieldSceneSkills.cpp");
    const auto beltInit = source_contract::Method(skillsSource, "void TMFieldScene::InitializeCompatSkillBelts()");
    const auto autoTarget = source_contract::Method(automation, "void TMFieldScene::SetAutoTarget(bool enabled)");
    check(source_contract::InOrder(beltInit.find("FindControl(TMP_SKILL_SEL)"), beltInit.find("SetAutoTarget(true);")) &&
        autoTarget.find("m_cAutoAttack = enabled;") != std::string::npos &&
        autoTarget.find("m_pAutoSkillPanel->SetVisible(m_cAutoAttack);") != std::string::npos,
        "field entry turns on auto-attack and its red bar after binding the indicator");
    check(beltInit.find("m_pGridSkillBelt->m_eGridType") == std::string::npos &&
        beltInit.find("m_pGridSkillBelt2->m_eGridType = TMEGRIDTYPE::GRID_SKILLB;") != std::string::npos &&
        beltInit.find("m_pGridSkillBelt3->m_eGridType = TMEGRIDTYPE::GRID_SKILLB;") != std::string::npos,
        "the special skill list is not a shortcut belt");
    const auto shortcutKeys = ReadAppSource("internal/app/scenes/TMFieldSceneInput.cpp");
    const auto autoTargetKey = source_contract::Method(shortcutKeys, "int TMFieldScene::OnKeyAutoTarget(char iCharCode, int lParam)");
    check(autoTargetKey.find("SetAutoTarget(!m_cAutoAttack);") != std::string::npos,
        "T toggles the initialized auto-attack state through the indicator setter");
    check(shortcutKeys.find("SetShortSkill(CodeIndex + nBase, pItem);") != std::string::npos &&
        shortcutKeys.find("m_pGridSkillBelt->m_nColumnGridCount") != std::string::npos &&
        shortcutKeys.find("SetShortSkill(nBase, pItem);") == std::string::npos,
        "hovering a special skill binds it to the pressed key through the grid layout");

    // FUN_00486808/FUN_004a626e: Equip[13] feeds the familiar field. Zeroing it
    // as a costume-only slot hid equipped Imp, Naiads and Angel familiars.
    const auto effects = ReadAppSource("internal/game/entities/TMHumanEffects.cpp");
    const auto setFamiliar = source_contract::Method(effects, "void TMHuman::SetFamiliarItem(short itemIndex)");
    check(setFamiliar.find("if (m_sFamiliar != itemIndex && m_pFamiliar)") != std::string::npos &&
        setFamiliar.find("m_pFamiliar = nullptr;") != std::string::npos &&
        setFamiliar.find("m_sFamiliar = itemIndex;") != std::string::npos,
        "a changed familiar disposes the previous pet before the new item is published");
    const auto frameEffect = source_contract::Method(effects, "void TMHuman::FrameMoveEffect(unsigned int dwServerTime)");
    check(frameEffect.find("g_pObjectManager->DeleteObject(m_pFamiliar);\n        m_pFamiliar = nullptr;") != std::string::npos,
        "a shadowed human keeps no pointer to its released familiar");
    // Native FUN_00506f9d: persistent buff parameters are independent of
    // character scale. These source contracts do not prove pixel parity.
    const auto buffCode = [](const std::string& body) {
        auto code = source_contract::MaskCpp(body);
        code.erase(std::remove_if(code.begin(), code.end(), [](unsigned char c) {
            return std::isspace(c) != 0;
        }), code.end());
        return code;
    };
    // Native FUN_0052433D: visual 8 sets the Speed Up flag (human +0x783).
    const auto human = ReadAppSource("internal/game/entities/TMHuman.cpp");
    const auto checkAffect = buffCode(source_contract::Method(human, "void TMHuman::CheckAffect()"));
    const auto berserk = checkAffect.find("case8:");
    check(berserk != std::string::npos &&
        source_contract::InOrder(checkAffect.find("m_cSpeedUp=1;", berserk), checkAffect.find("case9:", berserk)),
        "Berserk visual 8 enables the native Speed Up weapon effect");
    const auto ownerAffect = buffCode(source_contract::Method(ReadAppSource("internal/game/entities/TMHumanPackets.cpp"),
        "int TMHuman::OnPacketUpdateAffect(MSG_STANDARD* pStd)"));
    check(checkAffect.find("m_DilpunchJewel") == std::string::npos &&
        source_contract::InOrder(ownerAffect.find("m_DilpunchJewel=0;"), ownerAffect.find("m_DilpunchJewel=1;")) &&
        ownerAffect.find("if(pUpdateAffect->Affect[i].Value&0x1)m_DilpunchJewel=1;") != std::string::npos,
        "only full owner affects set or clear the Dilpunch jewel after initialization");
    // Scope the negative check to the case 9 statements (up to its first break),
    // so an absent or reordered assignment cannot satisfy it.
    const auto magicWeapon = checkAffect.find("case9:");
    const auto magicWeaponEnd = checkAffect.find("break;", magicWeapon);
    check(source_contract::InOrder(magicWeapon, magicWeaponEnd) &&
        checkAffect.substr(magicWeapon, magicWeaponEnd - magicWeapon).find("m_cShadow=1;") == std::string::npos &&
        source_contract::InOrder(checkAffect.find("case28:"), checkAffect.find("m_cShadow=1;")),
        "Magic Weapon visual 9 does not set the Invisibility flag");
    const auto skillAmpContract = [&](const std::string& body) {
        const auto code = buffCode(body);
        return code.find("newTMEffectBillBoard2(93,0,1.5f,1.5f,1.5f,0.0f,5000)") != std::string::npos &&
            code.find("m_pSkillAmp->m_nFade=3;") != std::string::npos &&
            code.find("m_pSkillAmp->SetColor(0x88888800);") != std::string::npos;
    };
    check(skillAmpContract(frameEffect), "Skill Amp keeps the native plane scale, fade and color");
    auto reducedAura = frameEffect;
    const auto nativeAura = reducedAura.find("93, 0, 1.5f, 1.5f, 1.5f");
    if (nativeAura != std::string::npos)
        reducedAura.replace(nativeAura, std::string("93, 0, 1.5f, 1.5f, 1.5f").size(), "93, 0, 0.5f, 0.5f, 0.5f");
    check(nativeAura != std::string::npos && !skillAmpContract(reducedAura),
        "the Skill Amp contract rejects the one-third-size regression");
    const auto amp = buffCode(source_contract::Method(frameEffect, "if (m_cSKillAmp == 1)"));
    const auto aura = buffCode(source_contract::Method(frameEffect, "if (m_cAurora == 1)"));
    const auto shadow = buffCode(source_contract::Method(frameEffect, "if (m_cShadow == 1 && g_pCurrentScene->m_pMyHuman == this)"));
    const auto visuals = buffCode(ReadAppSource("internal/game/entities/HumanVisualPolicy.h"));
    check(visuals.find("Lift=0.05f;") != std::string::npos &&
        buffCode(frameEffect).find("groundBuffPosition{m_vecPosition.x,m_fHeight+ground_buff_visual::Lift,m_vecPosition.y}") != std::string::npos &&
        source_contract::InOrder(amp.find("m_vecPosition=groundBuffPosition;"), amp.rfind("m_vecPosition=groundBuffPosition;")) &&
        aura.find("m_pAurora->m_vecPosition=groundBuffPosition;") != std::string::npos &&
        source_contract::InOrder(shadow.find("m_vecPosition=groundBuffPosition;"), shadow.rfind("m_vecPosition=groundBuffPosition;")),
        "the three persistent ground planes follow the shared terrain anchor");
    const auto humanPackets = ReadAppSource("internal/game/entities/TMHumanPackets.cpp");
    const auto auraRecovery = buffCode(source_contract::Method(humanPackets, "int TMHuman::OnPacketSetHpDam(MSG_STANDARD* pStd)"));
    check(auraRecovery.find("m_cAurora==1&&!m_cDie&&pSetHpDam->Hp>0&&pSetHpDam->Dam>=0") != std::string::npos &&
        auraRecovery.find("m_fHeight+ground_buff_visual::Lift") != std::string::npos &&
        source_contract::InOrder(auraRecovery.find("newTMEffectStart(position,2,nullptr)"),
            auraRecovery.find("pSetHpDam->Dam==0&&pSetHpDam->Hp==m_stScore.CurHP")),
        "Aura of Life plays the ground ring even when the recovery delta is zero");
    const auto ampRelease = buffCode(source_contract::Method(frameEffect, "else if (m_pSkillAmp)"));
    check(source_contract::InOrder(ampRelease.find("DeleteObject(m_pSkillAmp)"), ampRelease.find("m_pSkillAmp=nullptr;")),
        "removing Skill Amp releases its persistent plane before clearing the pointer");
    const auto hidden = buffCode(source_contract::Method(effects, "ExtractedFlow TMHuman::UpdateHiddenEffects()"));
    check(hidden.find("m_pSkillAmp->m_bShow=0;") != std::string::npos,
        "hidden humans do not leak the restored Skill Amp aura");
    const auto code = buffCode(frameEffect);
    const auto lighten = buffCode(source_contract::Method(frameEffect, "if (hasLighten && !g_bHideEffect)"));
    check(lighten.find("floatfScale=1.0f;") != std::string::npos &&
        lighten.find("fScale=1.3f;") != std::string::npos &&
        lighten.find("TMVector3{m_vecSkinPos.x,m_vecSkinPos.y+1.2f,m_vecSkinPos.z}") != std::string::npos,
        "Lighten retains native foot and mounted scales and follows the skin anchor");
    const auto shield = ReadAppSource("internal/render/effects/skills/TMSkillMagicShield.cpp");
    const auto shieldRender = buffCode(source_contract::Method(shield, "int TMSkillMagicShield::Render()"));
    check(shieldRender.find("{0.1f,-45.0f,2.0f},{0.2f,-90.0f,1.5f}") != std::string::npos &&
        shieldRender.find("height=(m_vecPosition.y+layer.height)+m_fVectorH*scale") != std::string::npos &&
        shieldRender.find("yaw=-m_fAngle+WydToRadian(layer.rotation)") != std::string::npos &&
        shieldRender.find("for(auto*mesh:{pMesh1,pMesh2})draw(mesh,m_vecPosition.x,height,yaw,0,") != std::string::npos,
        "both shield meshes lift their negative-angle layers");
    check(shieldRender.find("WydToRadian(-30),WydToRadian(-30),WydToRadian(180)-m_fAngle") != std::string::npos &&
        shieldRender.find("WydToRadian(-30),WydToRadian(30),WydToRadian(180)-m_fAngle") != std::string::npos,
        "Cancellation renders the two opposing native inclinations");
    check(code.find("dwServerTime%1000)/1000.0f") != std::string::npos &&
        code.find("dwServerTime-m_dwElimental>500") != std::string::npos,
        "Immunity rotation and Elemental emission use native periods");
    const auto mana = buffCode(source_contract::Method(frameEffect,
        "for (unsigned int emission = m_manaEmission.Steps(dwServerTime, !g_bHideSkillBuffEffect && m_cManaControl == 1 && m_bVisible == 1); emission; --emission)"));
    check(mana.find("newTMEffectBillBoard(56,1500,") != std::string::npos &&
        mana.find("newTMEffectBillBoard(0,1500,") != std::string::npos &&
        mana.find("AddChild(mpBill);") != std::string::npos &&
        mana.find("AddChild(mpBill2);") != std::string::npos &&
        mana.find("if(mpBill)") != std::string::npos && mana.find("if(mpBill2)") != std::string::npos,
        "visible Mana Control emits both owned finite-lived particles with allocation guards");
    check(mana.find("m_fParticleV=-1.2f;") != std::string::npos &&
        mana.find("m_fParticleV=1.5f;") != std::string::npos &&
        mana.find("*0.07f+m_vecPosition.y") != std::string::npos &&
        mana.find("*0.1f+m_vecPosition.y") != std::string::npos,
        "Mana Control retains native particle directions and spread");
    const auto scaleSkin = buffCode(source_contract::Method(effects,
        "void SetEffectSkinScale(TMEffectSkinMesh& effect, float scale)"));
    check(code.find("SetEffectSkinScale(*m_pProtector,0.5f);") != std::string::npos &&
        scaleSkin.find("if(effect.m_pSkinMesh)effect.m_pSkinMesh->m_vScale={scale,scale,scale};") != std::string::npos,
        "Protector retains native scale on each axis when its skin exists");
    const auto critical = buffCode(source_contract::Method(frameEffect,
        "if (!g_bHideSkillBuffEffect && m_cCriticalArmor == 1)"));
    check(critical.find("m_fScaleH=0.7f;") != std::string::npos &&
        critical.find("m_fScaleV=0.7f;") != std::string::npos &&
        critical.find("m_vecSkinPos.y)-0.3f") != std::string::npos &&
        critical.find("m_fHeight)+0.3f") != std::string::npos &&
        critical.find("m_fHeight),m_vecPosition.y") != std::string::npos,
        "Critical Armor preserves native nonzero scales and creation/follow heights");
    check(code.find("m_pSoul[i]->m_fScale=0.4f;") != std::string::npos &&
        code.find("/2.0f+m_vecSkinPos.y") != std::string::npos &&
        code.find("/2.0f+m_fHeight") != std::string::npos,
        "Soul preserves native mesh scale and initial half-height anchors");
    check(code.find("newTMEffectBillBoard2(94,0,1.5f,1.5f,1.5f,0.0,3000)") != std::string::npos &&
        code.find("newTMEffectBillBoard2(94,0,1.2f,1.2f,1.2f,0.0f,5000)") != std::string::npos,
        "the neighboring Aurora and Shadow planes keep their native scales and cycles");
    const auto slowSlash = buffCode(source_contract::Method(humanRender, "else if(m_cSlowSlash == 1)"));
    check(slowSlash.find("color.r=fR/2.0f;") != std::string::npos &&
        source_contract::InOrder(slowSlash.find("m_materials.Specular=color;"), slowSlash.find("color.r=fR;")) &&
        source_contract::InOrder(slowSlash.find("color.r=fR;"), slowSlash.find("m_materials.Diffuse=color;")),
        "Slow Slash retains half-strength emission and full-strength diffuse red");
    const auto swings = ReadAppSource("internal/render/effects/core/TMEffectSWSwing.cpp");
    const auto fire = buffCode(source_contract::Method(swings,
        "for (unsigned int emission = (m_cFireEffect == 1 && !g_bHideEffect) ? emissions : 0; emission; --emission)"));
    check(fire.find("pChild->SetColor(0xFFFFFFFF);") != std::string::npos,
        "the deferred skill 17 weapon particles use the native white tint");
    const auto magic = buffCode(source_contract::Method(swings,
        "if (m_cMagicWeapon == 1 && !g_bHideEffect && m_emitters.TryEmit(swing_emitter::MagicWeapon, dwServerTime))"));
    check(magic.find("j<3;") != std::string::npos && magic.find("rand()%5") != std::string::npos &&
        magic.find("newTMEffectBillBoard(56,500,") != std::string::npos &&
        magic.find("newTMEffectBillBoard(60,500,") != std::string::npos,
        "Magic Weapon emits three native pairs with bounded randomness and finite lifetimes");
    check(magic.find("0.2f-(float)j*0.01f,0.2f-(float)j*0.01f,0.2f-(float)j*0.01f,0.002f,1,80") != std::string::npos &&
        magic.find("fRand*0.01f+0.2f,fRand*0.01f+0.2f,fRand*0.01f+0.2f,0.0005f,1,80") != std::string::npos,
        "both Magic Weapon particle families retain native dimensions and velocities");
    check(magic.find("SetColor(dwColor[j]);") != std::string::npos &&
        magic.find("dwColor[0]=0xFF550088;") != std::string::npos &&
        magic.find("dwColor[1]=0xFF555500;") != std::string::npos &&
        magic.find("dwColor[2]=0xFF005500;") != std::string::npos &&
        magic.find("SetColor(0xFF333355);") != std::string::npos &&
        magic.find("m_fAxisAngle=(float)(3.1415927f*fRand)/3.0f;") != std::string::npos,
        "Magic Weapon retains its native colored cores and secondary rotation");
    check(magic.find("if(pChild)") != std::string::npos && magic.find("if(pChild2)") != std::string::npos &&
        magic.find("AddChild(pChild);") != std::string::npos && magic.find("AddChild(pChild2);") != std::string::npos &&
        magic.find("vecStartOut.y+0.2f") != std::string::npos &&
        magic.find("m_emitters.TryEmit(swing_emitter::MagicWeapon,dwServerTime)") != std::string::npos,
        "weapon emissions keep allocation guards, scene ownership, height and their own clock");
    const auto equipment = buffCode(ReadAppSource("internal/render/mesh/CMesh.cpp"));
    check(equipment.find("m_pParentSkin->m_pSwingEffect[hand->hand]") != std::string::npos &&
        equipment.find("if(equipment&&swing->m_nWeaponType==101)") != std::string::npos &&
        equipment.find("constauto&center=equipment->m_vecCenter;") != std::string::npos &&
        equipment.find("swing->m_magicWeaponBowCenter=WydVECTOR3{center.x,center.y,center.z};") != std::string::npos &&
        equipment.find("swing->m_magicWeaponBowCenter.reset();") != std::string::npos,
        "a bow uses the drawn model center for its own hand and clears it when the bow is absent");
    check(magic.find("*m_magicWeaponBowCenter+WydVECTOR3{0.0f,0.0f,(4.5f-sample)*step}") != std::string::npos &&
        magic.find("WydVECTOR3{0.0f,0.0f,m_fWeaponLength-sample*step}") != std::string::npos &&
        magic.find("vecStartOut.y:vecStartOut.y+0.2f") != std::string::npos &&
        magic.find("pChild->m_vecPosition=position;") != std::string::npos &&
        magic.find("pChild2->m_vecPosition=position;") != std::string::npos,
        "both Magic Weapon particle families are centered on bows and keep the previous anchor for other weapons");
    const auto armor = buffCode(source_contract::Method(swings,
        "if (m_cArmorClass == 1 && !g_bHideEffect && m_emitters.TryEmit(swing_emitter::ArmorClass, dwServerTime))"));
    check(armor.find("(float)(fRand*0.01f)+0.1f,(float)(fRand*0.01f)+0.1f,(float)(fRand*0.01f)+0.1f") != std::string::npos &&
        armor.find("0.009f") == std::string::npos,
        "Armor Class secondary particles retain native spread");
    const auto enchant = buffCode(source_contract::Method(swings, "if (m_bEnchant)"));
    check(enchant.find("0.0001f,1,80") != std::string::npos &&
        enchant.find("newTMEffectBillBoard(56,0,1.0f,1.0f,1.0f,0.0f,1,80)") != std::string::npos &&
        enchant.find("vecIn=WydVECTOR3(0.0f,0.0f,m_fEffectLength);WydVec3Transform(&vecStartOut,&vecIn,&m_matEffect);") != std::string::npos,
        "Enchant retains native particle velocity and anchors its full-size plane along the weapon");
    const auto appearance = ReadAppSource("internal/game/entities/TMHumanAppearance.cpp");
    const auto inventoryPackets = ReadAppSource("internal/app/scenes/TMFieldSceneInventoryPackets.cpp");
    const auto selectChar = ReadAppSource("internal/app/scenes/TMSelectCharScene.cpp");
    check(appearance.find("SetFamiliarItem(pMobData->Equip[costume_slot::FamiliarSlot].sIndex);") != std::string::npos &&
        appearance.find("SetFamiliarItem(static_cast<short>(sEquip[costume_slot::FamiliarSlot]));") != std::string::npos &&
        inventoryPackets.find("m_pMyHuman->SetFamiliarItem(pMobData->Equip[costume_slot::FamiliarSlot].sIndex);") != std::string::npos &&
        selectChar.find("m_pHuman[i]->SetFamiliarItem(pSelChar->Equip[i][costume_slot::FamiliarSlot].sIndex);") != std::string::npos,
        "self, other players and character selection project slot 13 as the familiar");

    // WYD-Go costume-slot extension (server model/costume_slot.go): mesh-36
    // slot-13 costumes equip in slot 12, so a costume and a familiar coexist.
    static_assert(costume_slot::CostumeSlot == 12 && costume_slot::FamiliarSlot == 13 &&
        costume_slot::CostumeSlotMask == 4096 && costume_slot::NativeCostumeSlotMask == 8192);
    check(costume_slot::RemapPosition(36, 8192) == 4096 && costume_slot::RemapPosition(36, 4096) == 4096 &&
        costume_slot::RemapPosition(46, 8192) == 8192 && costume_slot::RemapPosition(2773, 8192) == 8192 &&
        costume_slot::RemapPosition(36, 4) == 4 && costume_slot::RemapPosition(10, 4096) == 4096,
        "only native slot-13 costumes move to the costume slot");
    check(costume_slot::IsCostume(36, 4096) && costume_slot::IsCostume(36, 8192) &&
        !costume_slot::IsCostume(10, 4096) && !costume_slot::IsCostume(36, 4),
        "a guild medal in slot 12 is not a costume");
    const auto assets = ReadAppSource("internal/core/WYD748Assets.cpp");
    check(assets.find("destination.nPos = costume_slot::RemapPosition(source.IndexMesh, source.Position);") != std::string::npos,
        "ItemList.bin positions follow the server costume-slot catalog");
    check(appearance.find("m_sCostume = pMobData->Equip[costume_slot::CostumeSlot].sIndex;") != std::string::npos &&
        appearance.find("const int nCostumeIndex = sEquip[costume_slot::CostumeSlot];") != std::string::npos &&
        inventoryPackets.find("m_pMyHuman->m_sCostume = pMobData->Equip[costume_slot::CostumeSlot].sIndex;") != std::string::npos &&
        selectChar.find("m_pHuman[i]->m_sCostume = pSelChar->Equip[i][costume_slot::CostumeSlot].sIndex;") != std::string::npos,
        "self, other players and character selection draw the costume from slot 12");
    const auto fieldInput = ReadAppSource("internal/app/scenes/TMFieldSceneInput.cpp");
    const auto guildKey = source_contract::Method(fieldInput, "int TMFieldScene::OnKeyGuildBoard(char iCharCode, int lParam)");
    check(guildKey.find("ToggleHelpTab(field_help::GuildTab);") != std::string::npos &&
        source_contract::Lacks(guildKey, "MSG_UseItem"),
        "F opens the Guild tab and consumes no item");

    // FUN_004662c5: the Inventory X (0x170) runs the FUN_00447691 cascade, so a
    // Cargo opened with the Inventory closes with it.
    const auto fieldScene = ReadAppSource("internal/app/scenes/TMFieldScene.cpp");
    const auto duration = source_contract::Method(fieldScene,
        "void TMFieldScene::GetTimeString(char (&text)[128], int seconds, int nativeTime)");
    check(duration.find("bounded_text::Format(text, g_pMessageStringTable[291], daysLeft);") != std::string::npos &&
        source_contract::Lacks(duration, "m_stAffect[") && source_contract::Lacks(duration, "sprintf("),
        "affect duration formatting uses bounded text and has no dependency on the current player");
    const auto money = source_contract::Method(fieldScene, "ExtractedFlow TMFieldScene::OnMoneyButton(int& extractedResult)");
    check(source_contract::Before(money, "if (m_pCargoPanel && m_pCargoPanel->IsVisible() == 1)",
            "else if (m_pTradePanel && m_pTradePanel->IsVisible() == 1)") &&
        source_contract::Before(money, "m_nCoinMsgType = 1;", "else if (m_pInputGoldPanel->IsVisible())") &&
        source_contract::Lacks(money, "m_pCargoPanel1"),
        "the money button uses one active Cargo, trade, or close branch");
    const auto fieldEvents = ReadAppSource("internal/app/scenes/TMFieldSceneEvents.cpp");
    check(source_contract::Before(fieldScene, "idwControlID - TMB_FIREWORK_BTN00 < _countof(m_pFireWorkButton)",
            "UpdateFireWorkButton(idwControlID - TMB_FIREWORK_BTN00);") &&
        fieldEvents.find("SetControlID(TMB_FIREWORK_BTN00 + i)") != std::string::npos &&
        fieldEvents.find("nIndex < static_cast<int>(_countof(m_pFireWorkButton))") != std::string::npos,
        "firework creation, dispatch and update share the actual button bounds");
    const auto closeStart = fieldScene.find("case 368: // native inventory/shop close button");
    const auto closeEnd = fieldScene.find("case 533:", closeStart);
    const auto closeBody = closeStart != std::string::npos && closeEnd != std::string::npos
        ? fieldScene.substr(closeStart, closeEnd - closeStart) : std::string{};
    check(closeBody.find("if (m_pInvenPanel && m_pInvenPanel->IsVisible())\n\t\t\tSetVisibleInventory();") != std::string::npos &&
        closeBody.find("m_pInvenPanel->SetVisible(0)") == std::string::npos,
        "the Inventory X closes Cargo and the other peers through the native cascade");
    // Server ExpiryDisplayEffects projects the costume expiry date; every
    // costume, including imported KR rows above 4420, must show it.
    const auto tooltip = ReadAppSource("internal/ui/SGridTooltip.cpp");
    check(tooltip.find("costume_slot::IsCostume(g_pItemList[pItem->m_pItem->sIndex].nIndexMesh,") != std::string::npos,
        "the costume tooltip shows the projected expiry for every costume");
    // Mounted speed is fixed; EF_RUNSPEED on a mount row is the server's final
    // speed, never a "Moving Speed Increase" bonus line.
    check(tooltip.find("if (dwEFParam[l] == EF_RUNSPEED && (g_pItemList[pItem->m_pItem->sIndex].nPos & 0x4000))\n\t\t\tcontinue;") != std::string::npos,
        "the mount tooltip omits the run-speed bonus line");
    // The native minimap control stores -45 degrees to match the default
    // camera, the arrow and TMHuman markers. The renderer rotates the texture
    // inside the axis-aligned panel instead of turning the crop into a diamond.
    const auto minimapUi = ReadAppSource("internal/app/scenes/TMFieldSceneUI.cpp");
    const auto primitives = ReadAppSource("internal/platform/windows/RenderDevicePrimitives.cpp");
    check(minimapUi.find("RenderDevice::m_pTextureRotationControl = m_pMiniMapPanel->GetGeomControl();\n\t\t\tRenderDevice::m_fTextureRotation = -0.78539819f;") != std::string::npos &&
        minimapUi.find("m_pMiniMapPanel->GetGeomControl()->fAngle = 0.0f;") != std::string::npos &&
        primitives.find("ipControl == m_pTextureRotationControl") != std::string::npos &&
        primitives.find("const float fSin = sinf(-m_fActiveTextureRotation);") != std::string::npos,
        "the minimap texture uses the native -45 degree orientation inside its frame");
    // WYD.exe 0x47a336/FUN_0044ca65: the UI2 header above the compact map
    // shows "<server group>-<channel>" and is hidden while expanded.
    const auto minimapWorld = ReadAppSource("internal/app/scenes/TMFieldSceneWorld.cpp");
    const auto minimapFrame = ReadAppSource("internal/app/scenes/TMFieldScene.cpp");
    check(minimapWorld.find("m_pMiniMapServerPanel->SetPos(0, px(-19.0f));") != std::string::npos &&
        minimapWorld.find("m_pMiniMapServerPanel->SetVisible(ui2 && layout.visible && !layout.expanded);") != std::string::npos &&
        minimapFrame.find("sprintf_s(server, \"%s-%d\", g_szServerNameList[group], g_pObjectManager->m_nServerIndex);") != std::string::npos,
        "the compact minimap header shows the native server and channel label");
    // FPS/ping row under the minimap coordinates; ping is the socket's TCP RTT.
    const auto socketSource = ReadAppSource("internal/platform/windows/CPSock.cpp");
    check(minimapFrame.find("sprintf_s(stats, \"FPS: %d  Ping: %d ms\"") != std::string::npos &&
        minimapWorld.find("m_pNetStatsText->SetPos(0, mapSize + px(coordinatesInside ? 2.0f : 20.0f));") != std::string::npos &&
        socketSource.find("SIO_TCP_INFO") != std::string::npos &&
        minimapFrame.find("if (!_stricmp(str1, \"fps\"))") != std::string::npos &&
        minimapWorld.find("m_pNetStatsText->SetVisible(layout.visible && m_bShowNetStats);") != std::string::npos,
        "the local /fps command toggles FPS and TCP round-trip time below the minimap coordinates");
    const auto humanAnimation = ReadAppSource("internal/game/entities/TMHumanAnimation.cpp");
    check(humanAnimation.find("else if (animationSkin == 3)\n                    m_pSkinMesh->SetAnimation(g_MobAniTable[animationSkin].dwAniTable[(int)eMotion + 28]);") != std::string::npos &&
        humanAnimation.find("else if (!m_pSkinMesh->SetAnimation(human_animation::HumanClip(MeshManager::m_sAnimationArray, animationSkin, m_nWeaponTypeIndex,\n                        g_MobAniTable[animationSkin].dwAniTable[(int)eMotion]))") != std::string::npos,
        "wolf and bear select an absolute mounted cut and use the unmounted animation bank");
    // A gate received before its region's warp must survive the height-window
    // rebuild; otherwise the client walks through a gate the server enforces.
    const auto sceneGround = ReadAppSource("internal/app/scenes/TMSceneGround.cpp");
    const auto worldScene = ReadAppSource("internal/app/scenes/TMFieldSceneWorld.cpp");
    const auto inventoryScene = ReadAppSource("internal/app/scenes/TMFieldSceneInventoryPackets.cpp");
    const auto groundAttach = source_contract::Method(sceneGround, "int TMScene::GroundNewAttach(EDirection eDir)");
    const auto groundWarp = source_contract::Method(sceneGround, "void TMScene::Warp2(int nZoneX, int nZoneY)");
    const auto reapplyGates = [](const std::string& method) {
        return source_contract::Before(method, "memcpy(m_GateMapData, m_HeightMapData,",
            "RefreshGroundObjects();");
    };
    check(reapplyGates(groundAttach) && reapplyGates(groundWarp) &&
        worldScene.find("pItem->m_nMaskHeight = static_cast<unsigned char>(pMsg->Height);") != std::string::npos &&
        inventoryScene.find("pItem->m_nMaskHeight = static_cast<unsigned char>(pMsg->Height);") != std::string::npos,
        "both height rebuilds re-seat ground objects and re-stamp known gates");
    const auto gateFrame = source_contract::Method(ReadAppSource("internal/game/entities/TMGate.cpp"),
        "int TMGate::FrameMove(unsigned int dwServerTime)");
    check(gateFrame.find("m_vecTargetPos") == std::string::npos &&
        gateFrame.find("m_stItem.sIndex == 359") == std::string::npos &&
        worldScene.find("pItem->m_sAuth = 1;") != std::string::npos &&
        inventoryScene.find("pItem->m_sAuth = 1;") != std::string::npos,
        "a movement target cannot close an authoritative gate before server removal");
    // Mesh 36 remains the costume identity but resolves to sword16.msa; grid
    // and ground items present costumes with the KR costume mesh instead.
    static_assert(costume_slot::IconMesh == 2885 && costume_slot::IconMesh != costume_slot::CostumeMesh);
    const auto meshIndex = source_contract::Method(ReadAppSource("internal/core/BasedefAppearance.cpp"),
        "int BASE_GetMeshIndex(short sIndex)");
    check(meshIndex.find("if (costume_slot::IsCostume(g_pItemList[sIndex].nIndexMesh, g_pItemList[sIndex].nPos))\n        return costume_slot::IconMesh;") != std::string::npos,
        "costume grid and ground icons use the costume mesh, not the sword");
    const auto timedTooltip = source_contract::Method(tooltip,
        "void SGridControl::DescribeTimedItem(SGridControlItem*& pItem, TMFieldScene*& pFScene, int& nLineId, char (&szDesc)[128])");
    check(timedTooltip.find("sprintf(szDesc, \"%s %s %s\", formattedDate, formattedHour, formattedMin);") != std::string::npos &&
        timedTooltip.find("g_pMessageStringTable[298]") == std::string::npos,
        "the familiar tooltip shows only the remaining day/hour/minute");
    // 0x3A1 starts the green countdown for instances and quest zones; the
    // field FrameMove must refresh it every frame.
    check(instance_timer::Remaining(600, 1000, 1000) == 600 &&
        instance_timer::Remaining(600, 1000, 1999) == 600 &&
        instance_timer::Remaining(600, 1000, 2000) == 599 &&
        instance_timer::Remaining(600, 1000, 600000) == 1 &&
        instance_timer::Remaining(600, 1000, 601000) == 0 &&
        instance_timer::Remaining(600, 1000, 602000) == 0,
        "the countdown expires at the server duration without rounding early");
    check(instance_timer::Remaining(0, 0, 0) == 0 &&
        instance_timer::Remaining(-1, 0, 0) == 0 &&
        instance_timer::Remaining(600, 0xFFFFFF00u, 0x000002E8u) == 599 &&
        instance_timer::Remaining(60, 5000, 5000) == 60,
        "stop, invalid duration, tick wrap and a replaced countdown are safe");
    check(instance_timer::Remaining(600, 1000, 915) == 600 &&
        instance_timer::Remaining(600, 1000, 1999) == 600,
        "the instance countdown survives a backward clock correction before its first tick");
    const auto events = ReadAppSource("internal/app/scenes/TMFieldSceneEvents.cpp");
    const auto remainHud = source_contract::Method(events, "int TMFieldScene::OnPacketRemainCount(MSG_STANDARDPARM* pStd)");
    const auto countLayout = source_contract::Method(ReadAppSource("internal/app/scenes/TMFieldSceneUI.cpp"),
        "void PositionInstanceCount(SText& count)");
    check(remainHud.find("PositionInstanceCount(*m_pRemainText)") != std::string::npos &&
        countLayout.find("m_dwScreenWidth * 0.5f - RenderDevice::UiPx(50.0f)") != std::string::npos &&
        countLayout.find("RenderDevice::UiPx(5.0f)") != std::string::npos,
        "keep the remaining count above the timer and clear of the minimap");
    const auto flightPanel = source_contract::Method(ReadAppSource("internal/app/scenes/TMFieldSceneMovement.cpp"),
        "int TMFieldScene::AirMove_ShowUI(bool bShow)");
    check(flightPanel.find("AddFlightRow(") != std::string::npos &&
        flightPanel.find("%.18s") == std::string::npos && flightPanel.find("kTravelCost") != std::string::npos,
        "flight destinations use separate cells and a compact cost header");
    const auto timerHud = source_contract::Method(events, "void TMFieldScene::UpdateInstanceTimerHud(unsigned int dwServerTime)");
    check(timerHud.find("instance_timer::Remaining(m_nLastTime, m_dwStartRankTime, dwServerTime)") != std::string::npos &&
        timerHud.find("sprintf_s(szTime, \"%02d : %02d\", remaining / 60, remaining % 60);") != std::string::npos &&
        timerHud.find("m_pRankTimeText->SetVisible(0);") != std::string::npos &&
        fieldScene.find("UpdateInstanceTimerHud(dwServerTime);") != std::string::npos,
        "the field scene draws and expires the instance/quest countdown");
    const auto fieldEventsHeader = ReadAppSource("internal/app/scenes/TMFieldScene.h");
    check(source_contract::Lacks(fieldEventsHeader, "m_pQuizPanel") &&
        source_contract::Lacks(fieldEventsHeader, "m_szEventTextTemp") &&
        source_contract::Lacks(fieldEventsHeader, "m_pQuestRemainTime") &&
        source_contract::Lacks(fieldEventsHeader, "m_dwQuestStartTime") &&
        source_contract::Lacks(fieldEventsHeader, "m_dwRemainTime") &&
        source_contract::Lacks(fieldEventsHeader, "m_bInstanceRemainOn"),
        "the obsolete event state and empty local timer control are absent");
    const auto questStart = source_contract::Method(events, "int TMFieldScene::OnPacketRunQuest12Start(MSG_STANDARDPARM* pStd)");
    check(source_contract::Lacks(fieldEventsHeader, "m_nQuest12MaxMobs") &&
        questStart.find("static_cast<int>(pStd->Parm)") != std::string::npos &&
        questStart.find("m_pRemainText->SetVisible(1)") != std::string::npos &&
        questStart.find("m_pRemainText->SetVisible(0)") != std::string::npos,
        "the quest counter formats the packet value and keeps its show/clear paths");
    check(source_contract::Before(fieldScene, "case field_notice::LongPanelOpcode:",
            "return field_notice::Accepts(pStd->Type, pStd->Size);") &&
        source_contract::Lacks(events, "OnPacketLongMessagePanel") &&
        fieldScene.find("return OnPacketQuizEvent(pStd);") != std::string::npos &&
        fieldScene.find("return OnPacketInstanceQuestion(pStd);") != std::string::npos,
        "legacy panel frames are consumed and the two live question routes remain bound");
    const auto inventory = ReadAppSource("internal/app/scenes/TMFieldSceneInventory.cpp");
    const auto cascade = source_contract::Method(inventory, "void TMFieldScene::SetVisibleInventory()");
    const auto closePeers = source_contract::Method(inventory, "void TMFieldScene::CloseInventoryPeers(const SPanel* nextPanel)");
    check(cascade.find("CloseInventoryPeers();") != std::string::npos &&
        closePeers.find("shouldClose(m_pCargoPanel)") != std::string::npos &&
        closePeers.find("SetVisibleCargo(0);") != std::string::npos,
        "the inventory cascade still closes Cargo");
    check(appearance.find("m_sFamiliar = 0;") == std::string::npos &&
        inventoryPackets.find("m_sFamiliar = 0;") == std::string::npos &&
        selectChar.find("m_sFamiliar = 0;") == std::string::npos,
        "no equipment projection discards the slot-13 familiar");
    const auto dropHumanRender=ReadAppSource("internal/game/entities/TMHumanRender.cpp");
    const auto dropHumanUI=ReadAppSource("internal/game/entities/TMHumanUI.cpp");
    const auto labelProjection=source_contract::Method(dropHumanUI,"void TMHuman::UpdateLabelPosition(bool commonMesh)");
    check(dropHumanRender.find("UpdateLabelPosition(false);")!=std::string::npos &&
        dropHumanRender.find("UpdateLabelPosition(true);")!=std::string::npos &&
        dropHumanRender.find("\n            LabelPosition();")==std::string::npos &&
        dropHumanRender.find("\n    LabelPosition2();")==std::string::npos &&
        source_contract::InOrder(labelProjection.find("IsHelpExtensionVisible()"),labelProjection.find("HideLabel();")) &&
        source_contract::InOrder(labelProjection.find("HideLabel();"),labelProjection.find("LabelPosition2();")) &&
        source_contract::InOrder(labelProjection.find("HideLabel();"),labelProjection.find("LabelPosition();")),
        "both human mesh paths hide world overlays before projecting labels while drop search is open");
    const auto dropItem=ReadAppSource("internal/game/entities/TMItem.cpp");
    const auto itemProjection=source_contract::Method(dropItem,"void TMItem::LabelPosition()");
    check(itemProjection.find("IsHelpExtensionVisible()")!=std::string::npos &&
        itemProjection.find("m_stGuildMark.pGuildMark->SetVisible(0);")!=std::string::npos,
        "ground-item and gate labels use the same drop-search visibility rule");
    const auto dropScene=ReadAppSource("internal/app/scenes/TMFieldSceneDropList.cpp");
    const auto openDrop = source_contract::Method(dropScene, "void TMFieldScene::OpenDropSearch()");
    const auto closeDrop = source_contract::Method(dropScene, "void TMFieldScene::CloseDropSearch()");
    const auto dropControls = source_contract::Method(dropScene, "int TMFieldScene::DropSearchControl(unsigned int id)");
    const auto back = dropControls.find("case Back:");
    check(source_contract::InOrder(dropControls.find("m_dropSelection = m_dropCatalogSelections[row]"),
        dropControls.find("m_dropCatalogOffset = m_dropOffset")) &&
        source_contract::InOrder(back, dropControls.find("m_dropSearchEdit->SetText(m_dropQuery)", back)) &&
        source_contract::InOrder(back, dropControls.find("SearchDrops(m_dropCatalogOffset)", back)),
        "Drop list follows the exact clicked row and Back restores the submitted search and page");
    const auto manager = ReadAppSource("internal/app/scenes/TMFieldScenePartyManager.cpp");
    const auto openParty = source_contract::Method(manager, "void TMFieldScene::OpenPartyManager()");
    const auto closeParty = source_contract::Method(manager, "void TMFieldScene::ClosePartyManager()");
    const auto resetPartyPrompt = source_contract::Method(manager, "void TMFieldScene::ResetPartyPrompt()");
    const auto partyControls = source_contract::Method(manager, "void TMFieldScene::UpdatePartyControls()");
    check(partyControls.find("const bool canAct = m_partyHasState && !m_partyPending;") != std::string::npos &&
        partyControls.find("m_partyPassword->SetEnable(password);") != std::string::npos &&
        partyControls.find("button(ConfirmPrompt, prompt, canAct);") != std::string::npos,
        "DA-04 a pending refresh blocks submission and leaves the password editable");
    const auto selectHelp = source_contract::Method(ui, "void TMFieldScene::SelectHelpTab(int tabIndex)");
    const auto board = ReadAppSource("internal/app/scenes/TMFieldSceneGuildBoard.cpp");
    const auto boardControls = source_contract::Method(board, "int TMFieldScene::GuildBoardControl(unsigned int id, unsigned int event)");
    check(source_contract::InOrder(selectHelp.find("CloseGuildBoard();"), selectHelp.find("OpenGuildBoard();")) &&
        source_contract::Method(manager, "void TMFieldScene::SetHelpPanelVisible(bool visible)").find("CloseGuildBoard();") != std::string::npos &&
        boardControls.find("ask(GuildPrompt::Expel") != std::string::npos && boardControls.find("ask(GuildPrompt::Leave") != std::string::npos &&
        source_contract::InOrder(boardControls.find("if (id != ConfirmPrompt) return 1;"), boardControls.find("guild_board::Expel, state.Offset")),
        "the Guild tab closes with Helper and asks before removal or departure");
    check(openDrop.find("AttachPage(m_pHelpPanel, panel, m_pControlContainer);") != std::string::npos &&
        openParty.find("AttachPage(m_pHelpPanel, panel, m_pControlContainer);") != std::string::npos &&
        selectHelp.find("human->HideLabel();") != std::string::npos &&
        selectHelp.find("item->LabelPosition();") != std::string::npos,
        "Party and Drop list use the Helper tree and suppress queued world labels");
    check(closeDrop.find("ReleaseEdit(m_pControlContainer, m_dropSearchEdit);") != std::string::npos &&
        closeParty.find("ResetPartyPrompt();") != std::string::npos &&
        resetPartyPrompt.find("ReleaseEdit(m_pControlContainer, m_partyPassword);") != std::string::npos &&
        resetPartyPrompt.find("m_partyPassword->SetText(nullptr);") != std::string::npos &&
        source_contract::InOrder(selectHelp.find("ClosePartyManager();"), selectHelp.find("OpenDropSearch();")) &&
        source_contract::InOrder(selectHelp.find("CloseDropSearch();"), selectHelp.find("OpenPartyManager();")),
        "Switching Helper tabs releases edit focus and clears the party password");
    return failures;
}
