// Run the registration decision with memory-backed values only.
#include <Windows.h>
#include <werapi.h>
#include <cassert>
#include <cstdio>
#include <string>
#include <map>

namespace {
struct Value { DWORD type, data; };
using Values = std::map<std::wstring, Value>;
Values modules, ownerValues;
HKEY Key(Values& values) { return reinterpret_cast<HKEY>(&values); }
LONG QueryMemory(HKEY key, LPCWSTR path, LPDWORD, LPDWORD type, LPBYTE data, LPDWORD size)
{
    assert(key == Key(modules) && *size == sizeof(DWORD));
    if (!modules.count(path)) return ERROR_FILE_NOT_FOUND;
    *type = modules[path].type;
    memcpy(data, &modules[path].data, *size);
    return ERROR_SUCCESS;
}
LONG OpenMemory(HKEY, LPCWSTR, DWORD, LPWSTR, DWORD, REGSAM, LPSECURITY_ATTRIBUTES, PHKEY key, LPDWORD)
{
    *key = Key(ownerValues);
    return ERROR_SUCCESS;
}
LONG SetMemory(HKEY key, LPCWSTR path, DWORD, DWORD type, const BYTE* data, DWORD size)
{
    assert(size == sizeof(DWORD) && (key == Key(modules) || key == Key(ownerValues)));
    auto& value = (*reinterpret_cast<Values*>(key))[path];
    value.type = type;
    memcpy(&value.data, data, size);
    return ERROR_SUCCESS;
}
LONG CloseMemory(HKEY) { return ERROR_SUCCESS; }
}
#define RegQueryValueExW QueryMemory
#define RegCreateKeyExW OpenMemory
#define RegSetValueExW SetMemory
#define RegCloseKey CloseMemory
#include "../internal/platform/diagnostics/WerCrashCapture.h"
#undef RegQueryValueExW
#undef RegCreateKeyExW
#undef RegSetValueExW
#undef RegCloseKey

int main()
{
    constexpr auto path = L"C:\\Test\\WydCrashReporter.dll";
    auto ensure = [](const wchar_t* name, bool managed) {
        return wyd_wer::EnsureRegistration(Key(modules), name, managed);
    };
    modules[path] = {REG_SZ, 0};
    assert(ensure(path, true) == ERROR_INVALID_DATA && modules[path].type == REG_SZ && ownerValues.empty());
    modules[path] = {REG_DWORD, 2};
    assert(ensure(path, true) == ERROR_INVALID_DATA && modules[path].data == 2 && ownerValues.empty());
    modules[path] = {REG_DWORD, 0};
    assert(ensure(path, true) == ERROR_SUCCESS && ownerValues.empty());
    modules.clear();
    assert(ensure(path, false) == ERROR_SUCCESS && ownerValues.empty());
    modules.clear();
    assert(ensure(path, true) == ERROR_SUCCESS);
    assert(modules.at(path).data == 0 && ownerValues.at(path).data == 1);
    assert(ensure(path, true) == ERROR_SUCCESS && ownerValues.size() == 1);
    assert(ensure(L"C:\\Other\\WydCrashReporter.dll", true) == ERROR_SUCCESS && ownerValues.size() == 2);
    std::puts("Registration ownership tests passed");
}
