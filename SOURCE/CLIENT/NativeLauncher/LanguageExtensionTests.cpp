#include "LanguageExtension.cpp"
#include <cstdio>

namespace {
int failures = 0;
int starts = 0;
void Check(bool condition, const char* message)
{
    if (!condition) {
        std::printf("FAIL: %s\n", message);
        ++failures;
    }
}
LRESULT CALLBACK OriginalProc(HWND window, UINT message, WPARAM wParam, LPARAM lParam)
{
    if (message == WM_COMMAND && LOWORD(wParam) == native_launcher_language::kStartControl)
        ++starts;
    return DefWindowProcA(window, message, wParam, lParam);
}
HWND Fixture()
{
    HWND window = CreateWindowExA(0, "WYD.Language.Test", "", WS_OVERLAPPED, 0, 0, 640, 480,
        nullptr, nullptr, GetModuleHandleW(nullptr), nullptr);
    CreateWindowExA(0, "COMBOBOX", "", WS_CHILD | CBS_DROPDOWNLIST, 0, 0, 160, 100,
        window, reinterpret_cast<HMENU>(native_launcher_language::kLanguageControl), GetModuleHandleW(nullptr), nullptr);
    return window;
}

LRESULT CALLBACK CloseUnexpectedWarning(int code, WPARAM wParam, LPARAM lParam)
{
    if (code == HCBT_ACTIVATE) {
        HWND window = reinterpret_cast<HWND>(wParam);
        wchar_t name[16]{};
        GetClassNameW(window, name, static_cast<int>(std::size(name)));
        if (std::wcscmp(name, L"#32770") == 0)
            PostMessageW(window, WM_COMMAND, IDOK, 0);
    }
    return CallNextHookEx(nullptr, code, wParam, lParam);
}
}

#include "HttpsTransportTests.h"
#include "HttpsProbe.h"

int wmain(int argc, wchar_t** argv)
{
    using namespace native_launcher_language;
    if (argc >= 2 && std::wcscmp(argv[1], L"--https-replay") == 0) {
        std::string path;
        if (argc != 6 || !launcher_probe::ReadFeed(argv[2], argv[3], path)) return 1;
        if (path.empty()) return 0;
        if (!launcher_probe::VerifyZip(argv[4], argv[5])) return 1;
        std::puts(path.c_str());
        return 0;
    }
    WNDCLASSA klass{};
    klass.lpfnWndProc = OriginalProc;
    klass.hInstance = GetModuleHandleW(nullptr);
    klass.lpszClassName = "WYD.Language.Test";
    Check(RegisterClassA(&klass) != 0, "register hidden fixture class");
    wchar_t temporary[MAX_PATH]{};
    Check(GetTempPathW(MAX_PATH, temporary) != 0, "resolve temporary preference directory");
    const std::wstring preference = std::wstring(temporary) + L"wyd-native-language-" +
        std::to_wstring(GetCurrentProcessId()) + L".txt";
    DeleteFileW(preference.c_str());
    HWND window = Fixture();
    Check(window != nullptr, "create hidden native controls");
    Check(Attach(window, preference), "attach production subclass");
    Check(!Attach(window, preference), "reject duplicate attachment");
    Check(SendDlgItemMessageW(window, kLanguageControl, CB_GETCOUNT, 0, 0) == 2, "exactly two language options");
    Check(SendDlgItemMessageW(window, kLanguageControl, CB_GETCURSEL, 0, 0) == 0, "absent preference defaults to English");
    SendMessageW(window, WM_COMMAND, MAKEWPARAM(kStartControl, BN_CLICKED), 0);
    Check(starts == 1 && GetFileAttributesW(preference.c_str()) == INVALID_FILE_ATTRIBUTES,
        "CS-112 Start uses the English default without creating a preference");
    SendDlgItemMessageW(window, kLanguageControl, CB_SETCURSEL, 1, 0);
    SendMessageW(window, WM_COMMAND, MAKEWPARAM(kLanguageControl, CBN_SELCHANGE), 0);
    Check(client_language::Read(preference) == client_language::Language::Portuguese, "selection saves Portuguese");
    Check(GetFileAttributesW(preference.c_str()) != INVALID_FILE_ATTRIBUTES, "preference exists after selection");
    Check(SetFileAttributesW(preference.c_str(), FILE_ATTRIBUTE_READONLY) != FALSE,
        "protect the saved Portuguese preference against replacement");
    const HHOOK warning = SetWindowsHookExW(WH_CBT, CloseUnexpectedWarning, nullptr, GetCurrentThreadId());
    Check(warning != nullptr, "install fixture warning dismiss hook");
    if (warning) {
        SendMessageW(window, WM_COMMAND, MAKEWPARAM(kStartControl, BN_CLICKED), 0);
        Check(starts == 2 && client_language::Read(preference) == client_language::Language::Portuguese,
            "CS-112 Start reaches the native handler with a read-only Portuguese preference");
        UnhookWindowsHookEx(warning);
    }
    Check(SetFileAttributesW(preference.c_str(), FILE_ATTRIBUTE_NORMAL) != FALSE,
        "make the temporary preference writable again");
    SendMessageW(window, WM_COMMAND, MAKEWPARAM(1004, BN_CLICKED), 0);
    Check(starts == 2, "Settings is not treated as Start");
    DestroyWindow(window);
    window = Fixture();
    Check(Attach(window, preference), "attach after launcher recreation");
    Check(SendDlgItemMessageW(window, kLanguageControl, CB_GETCURSEL, 0, 0) == 1, "Portuguese persists after recreation");
    SendDlgItemMessageW(window, kLanguageControl, CB_SETCURSEL, 0, 0);
    SendMessageW(window, WM_COMMAND, MAKEWPARAM(kLanguageControl, CBN_SELCHANGE), 0);
    Check(client_language::Read(preference) == client_language::Language::English, "English selection is persisted");
    DestroyWindow(window);
    Check(DeleteFileW(preference.c_str()) != FALSE, "remove temporary preference");
    RunHttpsTests();
    if (argc >= 2) {
        HMODULE library = LoadLibraryW(argv[1]);
        Check(library != nullptr, "load built x86 extension DLL");
        if (library) {
            auto initialize = reinterpret_cast<BOOL (__stdcall*)()>(GetProcAddress(library, "InitializeClientLanguage"));
            Check(initialize != nullptr, "undecorated bootstrap export is present");
            // Keep the DLL loaded while its current-thread hook is installed.
            if (initialize) {
                Check(initialize() == FALSE, "DLL rejects an unrelated host before native activation");
            }
        }
    } else {
        Check(false, "built DLL path is required");
    }
    if (argc >= 3 && std::wcscmp(argv[2], L"--https-live") == 0) {
        Check(argc == 5, "supply release number and ZIP SHA-256 from the receipt");
        if (!failures) RunLiveHttpsProbe(argv[3], argv[4]);
    }
    std::printf("Native launcher language tests: %d failures\n", failures);
    return failures ? 1 : 0;
}
