#include "../internal/platform/diagnostics/CrashCapture.h"
#include "../internal/platform/diagnostics/WerCrashCapture.h"
#include <intrin.h>
#include "../internal/ui/RenderControlList.h"
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <vector>

namespace
{
    std::string logPath;
    int checks = 0;
    int failures = 0;

    // Preserve this test module's previous registration. Do not change WER
    // policy, other applications, or a machine-wide registry key.
    struct ReporterRegistryScope {
        wchar_t path[MAX_PATH]{};
        std::vector<BYTE> previous;
        DWORD type = 0;
        bool existed = false;
        ReporterRegistryScope() {
            GetModuleFileNameW(nullptr, path, MAX_PATH);
            wchar_t* slash = std::wcsrchr(path, L'\\');
            if (!slash) return;
            *++slash = L'\0';
            wcscat_s(path, wyd_wer::ModuleName);
            HKEY key = nullptr;
            if (RegOpenKeyExW(HKEY_CURRENT_USER, wyd_wer::RegistryPath, 0, KEY_QUERY_VALUE, &key) != ERROR_SUCCESS) return;
            DWORD size = 0;
            existed = RegQueryValueExW(key, path, nullptr, &type, nullptr, &size) == ERROR_SUCCESS;
            if (existed) {
                previous.resize(size);
                RegQueryValueExW(key, path, nullptr, &type, previous.data(), &size);
            }
            RegCloseKey(key);
        }
        ~ReporterRegistryScope() {
            HKEY key = nullptr;
            if (RegOpenKeyExW(HKEY_CURRENT_USER, wyd_wer::RegistryPath, 0, KEY_SET_VALUE, &key) != ERROR_SUCCESS) return;
            if (existed) RegSetValueExW(key, path, 0, type, previous.data(), static_cast<DWORD>(previous.size()));
            else RegDeleteValueW(key, path);
            RegCloseKey(key);
        }
    };

    void Check(bool condition, const char* message)
    {
        ++checks;
        if (!condition)
        {
            ++failures;
            std::printf("FAIL: %s\n", message);
        }
    }

    void CheckReporterPaths()
    {
        wchar_t path[MAX_PATH]{}, partial[MAX_PATH]{};
        Check(wyd_wer::FormatDumpPaths(path, partial, L"d", MAXDWORD, MAXDWORD, 31),
            "measure maximum reporter suffix");
        std::wstring directory(MAX_PATH - std::wcslen(partial), L'x');
        directory[0] = L'\u00e3';
        Check(wyd_wer::SupportsDirectory(directory.c_str()), "longest supported reporter directory");
        for (unsigned int attempt = 0; attempt < 32; ++attempt) {
            Check(wyd_wer::FormatDumpPaths(path, partial, directory.c_str(), MAXDWORD, MAXDWORD, attempt),
                "every collision candidate fits");
            const std::wstring suffix = attempt ? L"-" + std::to_wstring(attempt) : L"";
            const auto expected = directory + L"\\client-fastfail-p4294967295-t4294967295" + suffix + L".dmp";
            Check(expected == path && expected + L".partial" == partial, "exact final and partial names");
        }
        Check(std::wcslen(partial) == MAX_PATH - 1, "last available character used");
        Check(!wyd_wer::SupportsDirectory((directory + L'x').c_str()), "reject one extra character");
        Check(!wyd_wer::FormatDumpPaths(path, partial, L"d", 1, 1, 32), "reject attempt outside the limit");
        Check(wyd_wer::FormatDumpPaths(path, partial, L"d", 1, 2, 0) &&
            std::wcscmp(partial, L"d\\client-fastfail-p1-t2.dmp.partial") == 0, "ordinary name preserved");
        for (size_t length = 220; length <= 238; ++length) {
            const std::string root(length, 'a');
            Check(wyd_wer::Install((root + "\\dumps").c_str(), false) ==
                HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE) && !wyd_wer::installed && !wyd_wer::modulePath[0],
                "unsupported directory fails before registration");
        }
    }

    void Log(const char* message)
    {
        HANDLE file = CreateFileA(logPath.c_str(), FILE_APPEND_DATA, FILE_SHARE_READ,
            nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
        if (file != INVALID_HANDLE_VALUE)
        {
            DWORD bytes = 0;
            WriteFile(file, message, static_cast<DWORD>(std::strlen(message)), &bytes, nullptr);
            CloseHandle(file);
        }
    }

    using Recurse = void (*)(unsigned int);
    void Overflow(unsigned int depth);
    Recurse volatile recurse = Overflow;
    volatile unsigned int consumed = 0;

    BOOL WINAPI RejectDump(HANDLE, DWORD, HANDLE, MINIDUMP_TYPE,
        const MINIDUMP_EXCEPTION_INFORMATION*, const MINIDUMP_USER_STREAM_INFORMATION*,
        const MINIDUMP_CALLBACK_INFORMATION*)
    {
        SetLastError(ERROR_DISK_FULL);
        return FALSE;
    }

    __declspec(noinline) void Overflow(unsigned int depth)
    {
        volatile char page[4096]{};
        page[depth % sizeof(page)] = static_cast<char>(depth);
        recurse(depth + 1);
        consumed += static_cast<unsigned int>(page[depth % sizeof(page)]);
    }

    DWORD WINAPI CrashThread(void*)
    {
        if (!wyd_crash::ReserveExceptionStack()) return 7;
        char line[128]{};
        sprintf_s(line, "TEST fault_tid=%lu\r\n", GetCurrentThreadId());
        Log(line);
        Overflow(0);
        return 8;
    }

    std::string Read(const std::string& path)
    {
        std::ifstream file(path, std::ios::binary);
        return std::string(std::istreambuf_iterator<char>(file), std::istreambuf_iterator<char>());
    }

    void HandledException()
    {
        __try { RaiseException(0xE1234567, 0, 0, nullptr); }
        __except (EXCEPTION_EXECUTE_HANDLER) { }
    }

    int GuardedGeometryLifecycle()
    {
        struct Geometry { Geometry* m_pNextGeom = nullptr; };
        struct List { Geometry* pHeadGeom = nullptr; Geometry* pTailGeom = nullptr; };
        auto* dying = static_cast<Geometry*>(VirtualAlloc(nullptr, 4096, MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE));
        if (!dying) return 16;
        dying->m_pNextGeom = nullptr;
        List list;
        Geometry first, replacement;
        if (!render_control_list::Append(list, &first) || !render_control_list::Append(list, dying) ||
            !render_control_list::Remove(list, dying)) return 17;
        // A stale tail now faults deterministically, rather than depending on
        // whether the allocator happens to reuse the just-destroyed icon.
        DWORD previous = 0;
        if (!VirtualProtect(dying, 4096, PAGE_NOACCESS, &previous)) return 18;
        const bool valid = render_control_list::Append(list, &replacement) &&
            first.m_pNextGeom == &replacement && list.pTailGeom == &replacement;
        VirtualFree(dying, 0, MEM_RELEASE);
        return valid ? 0 : 19;
    }

    // A heap block whose only reference is a stack local of the faulting
    // frame. Its text exists nowhere else, so finding it proves the dump kept
    // indirectly referenced heap memory (the objects a heap failure needs).
    std::string ReferencedMarker(DWORD pid)
    {
        char text[64]{};
        sprintf_s(text, "wyd-referenced-%lu-%lu", pid, pid ^ 0x5A5A1234u);
        return text;
    }

    char* PlantReferencedMarker()
    {
        auto* block = static_cast<char*>(HeapAlloc(GetProcessHeap(), 0, 64));
        if (block)
            sprintf_s(block, 64, "wyd-referenced-%lu-%lu", GetCurrentProcessId(), GetCurrentProcessId() ^ 0x5A5A1234u);
        return block;
    }

    struct CaptureResult
    {
        const char* mode;
        DWORD expected;
        DWORD wait = WAIT_FAILED;
        DWORD exitCode = STILL_ACTIVE;
        DWORD faultThread = 0;
        DWORD dumpThread = 0;
        DWORD exception = 0;
        DWORD werRegistration = MAXDWORD;
        bool dump = false;
        bool external = false;
        bool externalLog = false;
        int failuresBefore = failures;

        ~CaptureResult()
        {
            std::printf("CAPTURE case=%s wait=%lu exit=%08lX expected=%08lX dump=%d external=%d external_log=%d "
                "fault_tid=%lu dump_tid=%lu exception=%08lX wer_registration=%08lX failures=%d\n",
                mode, wait, exitCode, expected, dump, external, externalLog,
                faultThread, dumpThread, exception, werRegistration, failures - failuresBefore);
        }
    };

    void RunChild(const char* executable, const std::string& directory, const char* mode, DWORD expected)
    {
        CaptureResult result{mode, expected};
        result.external = std::strcmp(mode, "fastfail") == 0 || std::strcmp(mode, "heap-corruption") == 0;
        Check(CreateDirectoryA(directory.c_str(), nullptr) != FALSE, "create isolated capture directory");
        std::string command = std::string("\"") + executable + "\" --child \"" + directory + "\" " + mode;
        STARTUPINFOA startup{};
        startup.cb = sizeof(startup);
        PROCESS_INFORMATION child{};
        const BOOL launched = CreateProcessA(executable, command.data(), nullptr, nullptr, FALSE,
            CREATE_NO_WINDOW, nullptr, nullptr, &startup, &child);
        Check(launched != FALSE, "launch console fault child (not the game)");
        if (!launched) return;
        result.wait = WaitForSingleObject(child.hProcess, 20000);
        Check(result.wait == WAIT_OBJECT_0, "crash child terminates within timeout");
        if (result.wait != WAIT_OBJECT_0)
        {
            // Only this test's own timed-out subprocess is terminated.
            TerminateProcess(child.hProcess, 9);
            WaitForSingleObject(child.hProcess, 5000);
        }
        Check(GetExitCodeProcess(child.hProcess, &result.exitCode) != FALSE, "read the child exit code");
        Check(result.exitCode == expected, "child retains the original exception exit code");
        CloseHandle(child.hThread);
        CloseHandle(child.hProcess);
        const bool external = result.external;
        std::string log = Read(directory + "\\capture.log");
        if (external)
        {
            constexpr char registration[] = "TEST wer_registration=0x";
            const auto marker = log.find(registration);
            if (marker != std::string::npos)
                result.werRegistration = std::strtoul(log.c_str() + marker + sizeof(registration) - 1, nullptr, 16);
            const std::string werLog = Read(directory + "\\wer-crash.log");
            result.externalLog = werLog.find("dump written=1 error=0") != std::string::npos;
            log += werLog;
        }
        Check(log.find("CRASH capture ready") != std::string::npos, "worker initialized before the fault");
        Check((log.find("CRASH code=") != std::string::npos) == (expected != 0), "only unhandled exceptions are captured");

        WIN32_FIND_DATAA data{};
        HANDLE search = FindFirstFileA((directory + "\\*.dmp").c_str(), &data);
        result.dump = search != INVALID_HANDLE_VALUE;
        if (expected == 0)
        {
            Check(search == INVALID_HANDLE_VALUE, "normal exit and handled first-chance exceptions do not produce dumps");
            if (search != INVALID_HANDLE_VALUE) FindClose(search);
            return;
        }
        if (std::strcmp(mode, "write-failure") == 0 || std::strcmp(mode, "dump-failure") == 0)
        {
            Check(search == INVALID_HANDLE_VALUE, "failed write does not publish an empty dump");
            if (std::strcmp(mode, "write-failure") == 0)
                Check(log.find("stage=create error=3") != std::string::npos, "missing directory error logged");
            else
            {
                Check(log.find("dump written=0 error=112") != std::string::npos, "writer failure logged with original error");
                WIN32_FIND_DATAA partialData{};
                HANDLE partial = FindFirstFileA((directory + "\\*.partial").c_str(), &partialData);
                Check(partial != INVALID_HANDLE_VALUE, "failed dump retained only as partial evidence");
                if (partial != INVALID_HANDLE_VALUE) FindClose(partial);
            }
            Check(log.find("dump written=1") == std::string::npos, "failure never reports success");
            if (search != INVALID_HANDLE_VALUE) FindClose(search);
            return;
        }
        Check(search != INVALID_HANDLE_VALUE, "real minidump saved");
        if (search == INVALID_HANDLE_VALUE) return;
        const std::string bytes = Read(directory + "\\" + data.cFileName);
        Check(FindNextFileA(search, &data) == FALSE, "exactly one dump per fault");
        FindClose(search);
        Check(bytes.size() >= sizeof(MINIDUMP_HEADER), "dump is not empty");
        if (bytes.size() < sizeof(MINIDUMP_HEADER)) return;
        // This real access violation verifies the in-process writer retained
        // heap memory referenced only by the faulting thread's stack.
        if (std::strcmp(mode, "access") == 0)
            Check(bytes.find(ReferencedMarker(child.dwProcessId)) != std::string::npos,
                "dump keeps heap memory referenced from the faulting stack");
        // Copy to aligned writable storage for the Windows minidump reader.
        std::vector<unsigned long long> aligned((bytes.size() + 7) / 8);
        std::memcpy(aligned.data(), bytes.data(), bytes.size());
        void* dump = aligned.data();
        Check(static_cast<MINIDUMP_HEADER*>(dump)->Signature == MINIDUMP_SIGNATURE, "valid minidump signature");
        PMINIDUMP_DIRECTORY streamDirectory = nullptr;
        void* stream = nullptr;
        ULONG length = 0;
        const BOOL hasException = MiniDumpReadDumpStream(dump, ExceptionStream, &streamDirectory, &stream, &length);
        Check(hasException && length >= sizeof(MINIDUMP_EXCEPTION_STREAM), "exception stream exists");
        if (hasException && length >= sizeof(MINIDUMP_EXCEPTION_STREAM))
        {
            auto exception = static_cast<MINIDUMP_EXCEPTION_STREAM*>(stream);
            Check(exception->ExceptionRecord.ExceptionCode == expected, "dump preserves original exception code");
            const auto marker = log.find("TEST fault_tid=");
            const DWORD faultTid = marker == std::string::npos ? 0 :
                std::strtoul(log.c_str() + marker + std::strlen("TEST fault_tid="), nullptr, 10);
            result.faultThread = faultTid;
            result.dumpThread = exception->ThreadId;
            result.exception = exception->ExceptionRecord.ExceptionCode;
            Check(exception->ThreadId == faultTid && faultTid != 0, "dump identifies the faulting thread");
            const auto workerMarker = log.find("capture_tid=");
            const DWORD workerTid = workerMarker == std::string::npos ? 0 :
                std::strtoul(log.c_str() + workerMarker + std::strlen("capture_tid="), nullptr, 10);
            Check(external ? log.find("capture_pid=") != std::string::npos :
                workerTid != 0 && workerTid != faultTid, "dump written outside the faulting thread");
            const auto location = exception->ThreadContext;
            const bool contextValid = location.DataSize >= sizeof(CONTEXT) &&
                static_cast<unsigned long long>(location.Rva) + location.DataSize <= bytes.size();
            Check(contextValid, "original thread context saved");
            if (contextValid)
            {
                auto context = reinterpret_cast<const CONTEXT*>(bytes.data() + location.Rva);
                Check(context->Eip == exception->ExceptionRecord.ExceptionAddress, "context points to original fault");
                Check(context->Esp != 0, "original stack pointer saved");
            }
        }
        Check(MiniDumpReadDumpStream(dump, ModuleListStream, &streamDirectory, &stream, &length) != FALSE,
            "module list available for symbolization");
        Check(MiniDumpReadDumpStream(dump, ThreadListStream, &streamDirectory, &stream, &length) != FALSE,
            "thread stacks available for analysis");
        Check(log.find("dump written=1 error=0") != std::string::npos, "successful durable capture logged");
        Check(external || (log.find("module=") != std::string::npos && log.find("rva=0x") != std::string::npos),
            "ASLR module and relative address logged");
    }
}

int main(int argc, char** argv)
{
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX);
    if (argc == 4 && std::strcmp(argv[1], "--child") == 0)
    {
        logPath = std::string(argv[2]) + "\\capture.log";
        const bool failure = std::strcmp(argv[3], "write-failure") == 0;
        const std::string output = failure ? std::string(argv[2]) + "\\missing\\nested" : argv[2];
        if (!wyd_crash::Install(output.c_str(), Log)) return 2;
        // A later library can replace the filter. Re-arm the same worker.
        SetUnhandledExceptionFilter(nullptr);
        if (!wyd_crash::Install(output.c_str(), Log)) return 3;
        if (std::strcmp(argv[3], "fastfail") == 0 || std::strcmp(argv[3], "heap-corruption") == 0) {
            // WER must receive the failure; SEM_NOGPFAULTERRORBOX suppresses it.
            SetErrorMode(SEM_FAILCRITICALERRORS);
            WerSetFlags(WER_FAULT_REPORTING_NO_UI);
            const HRESULT registered = wyd_wer::Install(output.c_str(), false);
            char registration[64]{};
            sprintf_s(registration, "TEST wer_registration=0x%08lX\r\n", static_cast<unsigned long>(registered));
            Log(registration);
            if (FAILED(registered)) return 21;
        }
        if (std::strcmp(argv[3], "dump-failure") == 0)
            wyd_crash::state.writeDump = RejectDump;
        if (std::strcmp(argv[3], "thread-overflow") == 0)
        {
            HANDLE thread = CreateThread(nullptr, 0, CrashThread, nullptr, 0, nullptr);
            if (!thread) return 4;
            WaitForSingleObject(thread, INFINITE);
            return 5;
        }
        char line[128]{};
        sprintf_s(line, "TEST fault_tid=%lu\r\n", GetCurrentThreadId());
        Log(line);
        char* volatile referenced = PlantReferencedMarker();
        if (!referenced) return 20;
        if (std::strcmp(argv[3], "handled") == 0)
        {
            HandledException();
            return 0;
        }
        if (std::strcmp(argv[3], "geometry-lifecycle") == 0) return GuardedGeometryLifecycle();
        if (std::strcmp(argv[3], "normal") == 0) return 0;
        if (std::strcmp(argv[3], "overflow") == 0) Overflow(0);
        if (std::strcmp(argv[3], "fastfail") == 0) __fastfail(FAST_FAIL_FATAL_APP_EXIT);
        if (std::strcmp(argv[3], "heap-corruption") == 0)
        {
            EXCEPTION_RECORD record{};
            record.ExceptionCode = 0xC0000374;
            RaiseFailFastException(&record, nullptr, FAIL_FAST_GENERATE_EXCEPTION_ADDRESS);
        }
        volatile ULONG_PTR badAddress = 1;
        *reinterpret_cast<volatile int*>(badAddress) = 42;
        return 6;
    }
    char executable[MAX_PATH]{};
    CheckReporterPaths();
    if (argc == 2 && std::strcmp(argv[1], "--wer-paths") == 0) {
        std::printf("Reporter paths: %d checks, %d failures\n", checks, failures);
        return failures ? 1 : 0;
    }
    ReporterRegistryScope registryScope;
    char finalPath[MAX_PATH]{}, partial[MAX_PATH]{};
    const SYSTEMTIME longestTimestamp{MAXWORD, 12, 0, 31, 23, 59, 59, 999};
    Check(wyd_crash::FormatDumpPaths("d", longestTimestamp, MAXDWORD, MAXDWORD, finalPath, partial),
        "format the longest dump filename");
    const std::string lastFittingDirectory(MAX_PATH - std::strlen(partial), 'd');
    Check(wyd_crash::FormatDumpPaths(lastFittingDirectory.c_str(), longestTimestamp, MAXDWORD,
        MAXDWORD, finalPath, partial) && std::strlen(partial) == MAX_PATH - 1,
        "partial dump path fits up to the terminating byte");
    Check(!wyd_crash::Install((lastFittingDirectory + 'd').c_str(), nullptr) && !wyd_crash::state.installed,
        "reject a directory that fits the dump path but overflows the partial path");
    GetModuleFileNameA(nullptr, executable, MAX_PATH);
    std::string root = executable;
    root.resize(root.find_last_of('\\'));
    root += "\\crash-capture-tests-" + std::to_string(GetCurrentProcessId()) + "-" + std::to_string(GetTickCount64());
    Check(CreateDirectoryA(root.c_str(), nullptr) != FALSE, "create build-only test artifact root");
    RunChild(executable, root + "\\overflow", "overflow", EXCEPTION_STACK_OVERFLOW);
    RunChild(executable, root + "\\thread-overflow", "thread-overflow", EXCEPTION_STACK_OVERFLOW);
    RunChild(executable, root + "\\access", "access", EXCEPTION_ACCESS_VIOLATION);
    RunChild(executable, root + "\\fastfail", "fastfail", 0xC0000409);
    RunChild(executable, root + "\\heap-corruption", "heap-corruption", 0xC0000374);
    RunChild(executable, root + "\\write-failure", "write-failure", EXCEPTION_ACCESS_VIOLATION);
    RunChild(executable, root + "\\dump-failure", "dump-failure", EXCEPTION_ACCESS_VIOLATION);
    RunChild(executable, root + "\\normal", "normal", 0);
    RunChild(executable, root + "\\handled", "handled", 0);
    RunChild(executable, root + "\\geometry-lifecycle", "geometry-lifecycle", 0);
    // Keep the dumps only as failure evidence; repeated passing gates must not
    // accumulate minidumps next to the executable.
    if (failures == 0) {
        std::error_code error;
        std::filesystem::remove_all(root, error);
        Check(!error, "remove the passing run's test artifact root");
    }
    std::printf("CrashCaptureTests: %d checks, %d failures; evidence=%s\n", checks, failures,
        failures == 0 ? "removed after pass" : root.c_str());
    return failures == 0 ? 0 : 1;
}
