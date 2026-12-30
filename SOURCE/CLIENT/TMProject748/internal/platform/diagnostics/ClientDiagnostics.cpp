#include "pch.h"
#include "ClientDiagnostics.h"
#include "CrashCapture.h"
#include "WerCrashCapture.h"
#include "ModuleSiblingPath.h"
#include "SControlContainer.h"
#include "SControl.h"

#include <algorithm>
#include <cstdarg>
#include <string>
#include <unordered_set>
#include <vector>

namespace
{
    constexpr char kDiagnosticsFile[] = "client-debug.log";
    constexpr char kPreviousDiagnosticsFile[] = "client-debug.previous.log";
    constexpr unsigned long long kMaxDiagnosticsBytes = 1024 * 1024;
    constexpr char kPacketTraceEnvironment[] = "WYD748_TRACE_PACKETS";
    const ULONGLONG kDiagnosticsStart = GetTickCount64();

    bool IsPacketTraceEnabled()
    {
        char value[8]{};
        const DWORD length = GetEnvironmentVariableA(
            kPacketTraceEnvironment, value, static_cast<DWORD>(sizeof(value)));
        if (length == 0 || length >= sizeof(value))
            return false;

        return _stricmp(value, "1") == 0 ||
            _stricmp(value, "true") == 0 ||
            _stricmp(value, "yes") == 0 ||
            _stricmp(value, "on") == 0;
    }

    void BuildModuleSiblingPath(const char* fileName, char (&path)[MAX_PATH])
    {
        // An executable path near MAX_PATH cannot hold the sibling name. Use
        // the bare name (current directory) instead of a CRT fail-fast.
        char module[MAX_PATH]{};
        const DWORD length = GetModuleFileNameA(nullptr, module, MAX_PATH);
        if (length == 0 || length >= MAX_PATH ||
            !diagnostics_path::ReplaceFileName(module, fileName, path, MAX_PATH))
            strcpy_s(path, fileName);
    }

    const char* ControlTypeName(const CONTROL_TYPE type)
    {
        // Keep the diagnostic vocabulary stable across builds so a captured
        // 7.48 window can be compared with its source and RC definition.
        switch (type)
        {
        case CONTROL_TYPE::CTRL_TYPE_CURSOR: return "cursor";
        case CONTROL_TYPE::CTRL_TYPE_PANEL: return "panel";
        case CONTROL_TYPE::CTRL_TYPE_BUTTON: return "button";
        case CONTROL_TYPE::CTRL_TYPE_CHECKBOX: return "checkbox";
        case CONTROL_TYPE::CTRL_TYPE_RADIOBUTTON: return "radio";
        case CONTROL_TYPE::CTRL_TYPE_RADIOBUTTONSET: return "radio-set";
        case CONTROL_TYPE::CTRL_TYPE_LISTBOX: return "list";
        case CONTROL_TYPE::CTRL_TYPE_LISTBOXITEM: return "list-item";
        case CONTROL_TYPE::CTRL_TYPE_MESSAGEBOX: return "message-box";
        case CONTROL_TYPE::CTRL_TYPE_MESSAGEPANEL: return "message-panel";
        case CONTROL_TYPE::CTRL_TYPE_PROGRESSBAR: return "progress";
        case CONTROL_TYPE::CTRL_TYPE_SCROLLBAR: return "scroll";
        case CONTROL_TYPE::CTRL_TYPE_TEXT: return "text";
        case CONTROL_TYPE::CTRL_TYPE_EDITABLETEXT: return "edit";
        case CONTROL_TYPE::CTRL_TYPE_DIALOG: return "dialog";
        case CONTROL_TYPE::CTRL_TYPE_3DOBJ: return "3d-object";
        case CONTROL_TYPE::CTRL_TYPE_GRID: return "grid";
        default: return "none";
        }
    }

    std::string SanitizedLabel(const char* text)
    {
        std::string label = text ? text : "";
        std::replace(label.begin(), label.end(), '\r', ' ');
        std::replace(label.begin(), label.end(), '\n', ' ');
        std::replace(label.begin(), label.end(), '\t', ' ');
        if (label.size() > 80)
            label.resize(80);
        return label;
    }

    void CollectWindowLabels(TreeNode* node, std::vector<std::string>& labels,
        std::unordered_set<TreeNode*>& seen)
    {
        if (!node || labels.size() >= 16 || !seen.insert(node).second)
            return;

        auto control = dynamic_cast<SControl*>(node);
        if (control)
        {
            // Never persist editable text: it may contain an account name,
            // password, whisper or other player-supplied private value.
            if (control->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_TEXT)
            {
                auto text = static_cast<SText*>(control);
                const std::string label = SanitizedLabel(text->GetText());
                if (!label.empty())
                    labels.push_back(label);
            }
            else if (control->m_eCtrlType == CONTROL_TYPE::CTRL_TYPE_BUTTON)
            {
                auto button = static_cast<SButton*>(control);
                if (button->m_pAltText)
                {
                    const std::string label = SanitizedLabel(button->m_pAltText->GetText());
                    if (!label.empty())
                        labels.push_back(label);
                }
            }
        }

        for (TreeNode* child = node->m_pDown; child && labels.size() < 16; child = child->m_pNextLink)
            CollectWindowLabels(child, labels, seen);
    }

    void AppendLine(const char* text)
    {
		char diagnosticsPath[MAX_PATH]{};
		BuildModuleSiblingPath(kDiagnosticsFile, diagnosticsPath);
        // Checked once, at the first line of this process.
        static const bool rotated = [&diagnosticsPath] {
            char previous[MAX_PATH]{};
            BuildModuleSiblingPath(kPreviousDiagnosticsFile, previous);
            return diagnostics_path::RotateLog(diagnosticsPath, previous, kMaxDiagnosticsBytes);
        }();
        static_cast<void>(rotated);
        HANDLE file = CreateFileA(
			diagnosticsPath,
            FILE_APPEND_DATA,
            FILE_SHARE_READ | FILE_SHARE_WRITE,
            nullptr,
            OPEN_ALWAYS,
            FILE_ATTRIBUTE_NORMAL,
            nullptr);
        if (file == INVALID_HANDLE_VALUE)
            return;

        SYSTEMTIME now{};
        GetSystemTime(&now);
        char record[2048]{};
        _snprintf_s(record, sizeof(record), _TRUNCATE,
            "[%04u-%02u-%02uT%02u:%02u:%02u.%03uZ pid=%lu tid=%lu elapsed_ms=%llu] %s",
            now.wYear, now.wMonth, now.wDay, now.wHour, now.wMinute, now.wSecond,
            now.wMilliseconds, GetCurrentProcessId(), GetCurrentThreadId(), GetTickCount64() - kDiagnosticsStart, text);
        DWORD written = 0;
        WriteFile(file, record, static_cast<DWORD>(strlen(record)), &written, nullptr);
        CloseHandle(file);
    }

    void DumpNode(TreeNode* node, int depth, std::unordered_set<TreeNode*>& seen)
    {
        if (!node || !seen.insert(node).second)
            return;

        auto control = dynamic_cast<SControl*>(node);
        if (control)
        {
            char line[512]{};
			auto parent = control->m_pTop ? dynamic_cast<SControl*>(control->m_pTop) : nullptr;
            _snprintf_s(line, _TRUNCATE,
                "UI depth=%d id=%u type=%s(%d) visible=%d enabled=%d modal=%d x=%.1f y=%.1f w=%.1f h=%.1f parent=%u\r\n",
                depth,
                control->GetControlID(),
                ControlTypeName(control->m_eCtrlType),
                static_cast<int>(control->m_eCtrlType),
                control->m_bVisible,
                control->m_bEnable,
                control->m_bModal,
                control->m_nPosX,
                control->m_nPosY,
                control->m_nWidth,
                control->m_nHeight,
                parent ? parent->GetControlID() : 0u);
            AppendLine(line);
        }

        for (TreeNode* child = node->m_pDown; child; child = child->m_pNextLink)
            DumpNode(child, depth + 1, seen);
    }

    void DumpTopLevelWindows(SControlContainer* container)
    {
        if (!container || !container->m_pControlRoot)
            return;

        // A top-level catalog records undocumented 7.48 panels (including GM
        // and event tools) without relying on screenshots or guessed IDs.
        for (TreeNode* node = container->m_pControlRoot->m_pDown; node; node = node->m_pNextLink)
        {
            auto window = dynamic_cast<SControl*>(node);
            if (!window)
                continue;

            std::vector<std::string> labels;
            std::unordered_set<TreeNode*> seen;
            CollectWindowLabels(node, labels, seen);

            std::string joined;
            for (const std::string& label : labels)
            {
                if (!joined.empty())
                    joined += " | ";
                joined += label;
            }

            WYD748_DiagnosticsLog(
                "UI window id=%u type=%s visible=%d enabled=%d x=%.1f y=%.1f w=%.1f h=%.1f labels=\"%s\"\r\n",
                window->GetControlID(),
                ControlTypeName(window->m_eCtrlType),
                window->m_bVisible,
                window->m_bEnable,
                window->m_nPosX,
                window->m_nPosY,
                window->m_nWidth,
                window->m_nHeight,
                joined.c_str());
        }
    }
}

void WYD748_LayoutProbe(SControlContainer* container, unsigned int screenWidth,
    unsigned int screenHeight, float uiScale)
{
    static int enabled = -1;
    if (enabled < 0)
    {
        char value[8]{};
        const DWORD length = GetEnvironmentVariableA("WYD748_LAYOUT_PROBE", value,
            static_cast<DWORD>(sizeof(value)));
        enabled = length > 0 && length < sizeof(value) && value[0] != '0' ? 1 : 0;
    }
    if (!enabled || !container || !container->m_pControlRoot)
        return;

    // Signature of the visible top-level windows and their rectangles.
    std::string signature;
    char entry[192]{};
    for (TreeNode* node = container->m_pControlRoot->m_pDown; node; node = node->m_pNextLink)
    {
        auto window = dynamic_cast<SControl*>(node);
        if (!window || !window->m_bVisible)
            continue;
        _snprintf_s(entry, _TRUNCATE, "%u:%.1f,%.1f,%.1f,%.1f;", window->GetControlID(), window->m_nPosX,
            window->m_nPosY, window->m_nWidth, window->m_nHeight);
        signature += entry;
    }
    static std::string last;
    static SControlContainer* lastContainer = nullptr;
    static unsigned int lastWidth = 0, lastHeight = 0;
    static float lastScale = 0.0f;
    if (signature == last && container == lastContainer &&
        screenWidth == lastWidth && screenHeight == lastHeight && uiScale == lastScale)
        return;
    last = signature;
    lastContainer = container;
    lastWidth = screenWidth;
    lastHeight = screenHeight;
    lastScale = uiScale;

    WYD748_DiagnosticsLog("LAYOUT screen=%ux%u scale=%.2f\r\n", screenWidth, screenHeight, uiScale);
    for (TreeNode* node = container->m_pControlRoot->m_pDown; node; node = node->m_pNextLink)
    {
        auto window = dynamic_cast<SControl*>(node);
        if (!window || !window->m_bVisible)
            continue;
        const float centreX = window->m_nPosX + window->m_nWidth * 0.5f - screenWidth * 0.5f;
        const float centreY = window->m_nPosY + window->m_nHeight * 0.5f - screenHeight * 0.5f;
        WYD748_DiagnosticsLog(
            "LAYOUT window id=%u type=%s x=%.1f y=%.1f w=%.1f h=%.1f centre_offset=%.1f,%.1f\r\n",
            window->GetControlID(), ControlTypeName(window->m_eCtrlType), window->m_nPosX,
            window->m_nPosY, window->m_nWidth, window->m_nHeight, centreX, centreY);
    }
}

void WYD748_InstallDiagnostics()
{
    char executable[MAX_PATH]{};
    const DWORD length = GetModuleFileNameA(nullptr, executable, MAX_PATH);
    if (!length || length >= MAX_PATH)
    {
        WYD748_DiagnosticsLog("CRASH capture unavailable stage=executable error=invalid_path\r\n");
        return;
    }
    char directory[MAX_PATH]{};
    strcpy_s(directory, executable);
    char* slash = strrchr(directory, '\\');
    if (slash) *slash = '\0';
    else strcpy_s(directory, ".");
    if (strlen(directory) + sizeof("\\dumps") > sizeof(directory))
    {
        WYD748_DiagnosticsLog("CRASH capture unavailable stage=directory error=filename_too_long\r\n");
        return;
    }
    strcat_s(directory, "\\dumps");
    if (!CreateDirectoryA(directory, nullptr) && GetLastError() != ERROR_ALREADY_EXISTS)
        WYD748_DiagnosticsLog("CRASH dump directory creation failed error=%lu\r\n", GetLastError());
    const bool installed = wyd_crash::Install(directory, AppendLine);
    const HRESULT wer = wyd_wer::Install(directory);
    WYD748_DiagnosticsLog("CRASH fastfail reporter=%s result=0x%08lX\r\n",
        SUCCEEDED(wer) ? "ready" : "unavailable", static_cast<unsigned long>(wer));
    WYD748_DiagnosticsLog("SESSION diagnostics=%s exe=%s module_base=%p build=%s %s\r\n",
        installed ? "ready" : "unavailable", executable,
        static_cast<void*>(GetModuleHandleW(nullptr)), __DATE__, __TIME__);
}

void WYD748_DiagnosticsLog(const char* format, ...)
{
    if (!format)
        return;

    char line[1024]{};
    va_list args;
    va_start(args, format);
    _vsnprintf_s(line, sizeof(line), _TRUNCATE, format, args);
    va_end(args);
    AppendLine(line);
}

void WYD748_DiagnosticsPacket(const char* direction, unsigned int opcode, std::size_t size)
{
    if (!IsPacketTraceEnabled())
        return;

    WYD748_DiagnosticsLog("NET %s opcode=0x%04X size=%zu\r\n",
        direction ? direction : "?", opcode, size);
}

void WYD748_DumpControlTree(SControlContainer* container, const char* reason)
{
    if (!container)
    {
        WYD748_DiagnosticsLog("UI dump skipped reason=%s container=null\r\n", reason ? reason : "unknown");
        return;
    }

    WYD748_DiagnosticsLog("UI dump begin reason=%s\r\n", reason ? reason : "unknown");
    DumpTopLevelWindows(container);
    std::unordered_set<TreeNode*> seen;
    DumpNode(container->m_pControlRoot, 0, seen);
    WYD748_DiagnosticsLog("UI dump end controls=%zu\r\n", seen.size());
}
