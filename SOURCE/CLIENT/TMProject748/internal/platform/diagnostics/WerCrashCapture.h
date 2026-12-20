#pragma once

#include <Windows.h>
#include <werapi.h>
#include <cstdio>
#include <cwchar>
#include <cstdlib>
#pragma comment(lib, "wer.lib")
#pragma comment(lib, "advapi32.lib")

namespace wyd_wer {
constexpr DWORD ContextMagic = 0x57444331;
constexpr wchar_t ModuleName[] = L"WydCrashReporter.dll";
constexpr wchar_t RegistryPath[] = L"Software\\Microsoft\\Windows\\Windows Error Reporting\\RuntimeExceptionHelperModules";
constexpr unsigned int DumpNameLimit = 32;

inline bool FormatDumpPaths(wchar_t (&path)[MAX_PATH], wchar_t (&partial)[MAX_PATH],
    const wchar_t* directory, DWORD pid, DWORD tid, unsigned int attempt)
{
    if (!directory || !directory[0] || attempt >= DumpNameLimit) return false;
    const int length = attempt == 0
        ? _snwprintf_s(path, _TRUNCATE, L"%s\\client-fastfail-p%lu-t%lu.dmp", directory, pid, tid)
        : _snwprintf_s(path, _TRUNCATE, L"%s\\client-fastfail-p%lu-t%lu-%u.dmp", directory, pid, tid, attempt);
    return length > 0 && _snwprintf_s(partial, _TRUNCATE, L"%s.partial", path) > 0;
}

inline bool SupportsDirectory(const wchar_t* directory)
{
    wchar_t path[MAX_PATH]{}, partial[MAX_PATH]{};
    return FormatDumpPaths(path, partial, directory, MAXDWORD, MAXDWORD, DumpNameLimit - 1);
}

struct Context {
    DWORD magic = ContextMagic;
    wchar_t directory[MAX_PATH]{};
};
inline Context context;
inline wchar_t modulePath[MAX_PATH]{};
inline bool installed = false;
inline void Uninstall();

// Record only values created by this client. Pre-existing registrations
// remain outside the managed removal contract, even if their data matches.
constexpr wchar_t OwnerKey[] = L"Software\\WYD-Go\\CrashReporterOwners";

inline LONG EnsureRegistration(HKEY key, const wchar_t* path, bool managed)
{
    DWORD type = 0, value = 0, size = sizeof(value);
    const LONG found = RegQueryValueExW(key, path, nullptr, &type, reinterpret_cast<BYTE*>(&value), &size);
    if (found == ERROR_SUCCESS)
        return type == REG_DWORD && size == sizeof(value) && value == 0 ? ERROR_SUCCESS : ERROR_INVALID_DATA;
    if (found != ERROR_FILE_NOT_FOUND) return found;

    HKEY owners = nullptr;
    if (managed) {
        const LONG opened = RegCreateKeyExW(HKEY_CURRENT_USER, OwnerKey, 0, nullptr, 0,
            KEY_SET_VALUE, nullptr, &owners, nullptr);
        if (opened != ERROR_SUCCESS) return opened;
    }
    value = 0;
    LONG error = RegSetValueExW(key, path, 0, REG_DWORD,
        reinterpret_cast<const BYTE*>(&value), sizeof(value));
    if (owners) {
        if (error == ERROR_SUCCESS) {
            const DWORD version = 1;
            error = RegSetValueExW(owners, path, 0, REG_DWORD,
                reinterpret_cast<const BYTE*>(&version), sizeof(version));
        }
        RegCloseKey(owners);
    }
    return error;
}

inline HRESULT Install(const char* directory, bool managed = true)
{
    if (installed) return S_OK;
    if (!directory || !MultiByteToWideChar(CP_ACP, MB_ERR_INVALID_CHARS, directory,
        -1, context.directory, MAX_PATH)) return E_INVALIDARG;
    if (!SupportsDirectory(context.directory))
        return HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE);
    const DWORD length = GetModuleFileNameW(nullptr, modulePath, MAX_PATH);
    if (!length || length >= MAX_PATH) return HRESULT_FROM_WIN32(ERROR_BAD_PATHNAME);
    wchar_t* slash = std::wcsrchr(modulePath, L'\\');
    if (!slash) return HRESULT_FROM_WIN32(ERROR_BAD_PATHNAME);
    *++slash = L'\0';
    if (static_cast<size_t>(slash - modulePath) + _countof(ModuleName) > MAX_PATH)
        return HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE);
    std::wmemcpy(slash, ModuleName, _countof(ModuleName));
    if (GetFileAttributesW(modulePath) == INVALID_FILE_ATTRIBUTES)
        return HRESULT_FROM_WIN32(GetLastError());
    // Register only this application's reporter for the current user. Keep
    // Windows crash reporting and consent policy under Windows control.
    HKEY key = nullptr;
    LONG error = RegCreateKeyExW(HKEY_CURRENT_USER, RegistryPath, 0, nullptr, 0,
        KEY_QUERY_VALUE | KEY_SET_VALUE, nullptr, &key, nullptr);
    if (error != ERROR_SUCCESS) return HRESULT_FROM_WIN32(error);
    error = EnsureRegistration(key, modulePath, managed);
    RegCloseKey(key);
    if (error != ERROR_SUCCESS) return HRESULT_FROM_WIN32(error);
    const HRESULT result = WerRegisterRuntimeExceptionModule(modulePath, &context);
    installed = SUCCEEDED(result);
    if (installed) std::atexit(Uninstall);
    return result;
}

inline void Uninstall()
{
    if (installed) WerUnregisterRuntimeExceptionModule(modulePath, &context);
    installed = false;
}
}
