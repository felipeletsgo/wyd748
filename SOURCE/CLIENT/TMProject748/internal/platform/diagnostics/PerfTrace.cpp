#include "pch.h"
#include "PerfTrace.h"

#include <psapi.h>
#include <cstdlib>

#pragma comment(lib, "psapi.lib")
#include <string>
#include <unordered_set>
#include <cstring>

namespace perf_trace {
namespace {

struct State
{
    bool initialized = false;
    bool enabled = false;
    std::FILE* file = nullptr;
    std::FILE* frameFile = nullptr;
    double frequencyMs = 0.0;
    double startMs = 0.0;
    double windowStartMs = 0.0;
    double lastFrameMs = -1.0;
    double lastCpuMs = -1.0;
    double windowCpuMs = -1.0;
    Interval interval;
    std::unordered_set<std::string> missingAssets;
};

State& GetState()
{
    static State state;
    return state;
}

double QueryMs(const State& state)
{
    LARGE_INTEGER counter{};
    QueryPerformanceCounter(&counter);
    return static_cast<double>(counter.QuadPart) / state.frequencyMs;
}

void Initialize(State& state)
{
    state.initialized = true;
    char path[MAX_PATH]{};
    const DWORD length = GetEnvironmentVariableA("WYD_PERF_LOG", path, MAX_PATH);
    if (length == 0 || length >= MAX_PATH)
        return;

    std::string target(path);
    const auto token = target.find("{pid}");
    if (token != std::string::npos)
        target.replace(token, 5, std::to_string(GetCurrentProcessId()));
    if (fopen_s(&state.file, target.c_str(), "w") != 0 || !state.file)
        return;

    LARGE_INTEGER frequency{};
    QueryPerformanceFrequency(&frequency);
    state.frequencyMs = static_cast<double>(frequency.QuadPart) / 1000.0;
    state.startMs = QueryMs(state);
    std::fputs(CsvHeader(), state.file);
    std::fflush(state.file);
    char recordFrames[2]{};
    if (GetEnvironmentVariableA("WYD_PERF_FRAMES", recordFrames, sizeof(recordFrames)) == 1 && recordFrames[0] == '1')
    {
        target += ".frames.csv";
        if (fopen_s(&state.frameFile, target.c_str(), "w") == 0 && state.frameFile)
            std::fputs("qpc_ms,frame_ms,cap_fps,budget_ms\n", state.frameFile);
    }
    state.enabled = true;
}

} // namespace

bool Enabled()
{
    State& state = GetState();
    if (!state.initialized)
        Initialize(state);
    return state.enabled;
}

double NowMs()
{
    return Enabled() ? QueryMs(GetState()) : 0.0;
}

void AddPhase(Phase phase, double ms)
{
    if (Enabled())
        GetState().interval.phaseMs[static_cast<int>(phase)] += ms;
}

void OnEffectCreated()
{
    if (Enabled())
        ++GetState().interval.effectsCreated;
}

void OnEffectDestroyed()
{
    if (Enabled())
        ++GetState().interval.effectsDestroyed;
}

void AddTerrainLoad(double ms)
{
    if (!Enabled())
        return;
    auto& in = GetState().interval;
    ++in.trnLoads;
    in.trnMs += ms;
}

void AddObjectLoad(double ms)
{
    if (!Enabled())
        return;
    auto& in = GetState().interval;
    ++in.datLoads;
    in.datMs += ms;
}

void LogLoad(const char* kind, const char* file, double ms)
{
    if (!Enabled())
        return;
    State& state = GetState();
    std::fprintf(state.file, "#load,%s,%s,%.2f\n", kind ? kind : "", file ? file : "", ms);
}

void RecordIO(const char* kind, const char* file, bool success, double ms)
{
    if (!Enabled()) return;
    auto& state = GetState();
    auto& in = state.interval;
    if (kind && std::strcmp(kind, "channel-status") == 0) {
        ++in.channelQueries;
        in.channelMs += ms;
        if (ms > in.channelMaxMs) in.channelMaxMs = ms;
        std::fprintf(state.file, "#channel,%d,%.2f\n", success ? 1 : 0, ms);
        return;
    }
    ++in.assetOpens;
    if (!success) {
        ++in.assetMisses;
        const std::string path = file ? file : "";
        if (state.missingAssets.find(path) != state.missingAssets.end())
            ++in.repeatedAssetMisses;
        else if (state.missingAssets.size() < 4096) {
            state.missingAssets.insert(path);
            std::fprintf(state.file, "#missing,%s,%.2f\n", path.c_str(), ms);
        }
    }
}

void OnEmission(Emitter emitter)
{
    if (Enabled()) ++GetState().interval.emissions[static_cast<int>(emitter)];
}

double ProcessCpuMs()
{
    FILETIME created{}, exited{}, kernel{}, user{};
    if (!GetProcessTimes(GetCurrentProcess(), &created, &exited, &kernel, &user))
        return -1.0;
    const auto toMs = [](const FILETIME& time) {
        ULARGE_INTEGER value{};
        value.LowPart = time.dwLowDateTime;
        value.HighPart = time.dwHighDateTime;
        return static_cast<double>(value.QuadPart) / 10000.0;
    };
    return toMs(kernel) + toMs(user);
}

bool EndFrame(int capFps, int waitingCapFps, double elapsedMs)
{
    if (!Enabled())
        return false;
    State& state = GetState();
    const double now = QueryMs(state);
    auto& in = state.interval;
    if (state.lastFrameMs < 0.0)
    {
        // The first boundary has no preceding interval or CPU delta.
        state.windowStartMs = state.lastFrameMs = now;
        state.lastCpuMs = ProcessCpuMs();
        char row[512]{};
        FormatRow(row, sizeof(row), (now - state.startMs) / 1000.0, 0.0, in, Snapshot{});
        std::fprintf(state.file, "#startup_ms,%.3f\n#startup_counters,%s", now - state.startMs, row);
        std::fflush(state.file);
        in = Interval{};
        return false;
    }
    const double budgetMs = FrameBudgetMs(capFps, waitingCapFps, elapsedMs);
    const double frame = now - state.lastFrameMs;
    state.lastFrameMs = now;
    ++in.frames;
    in.frameMs += frame;
    if (frame > in.maxFrameMs)
        in.maxFrameMs = frame;
    if (frame > budgetMs + kHitchMs)
        ++in.hitches;
    if (state.frameFile)
        std::fprintf(state.frameFile, "%.3f,%.3f,%d,%.3f\n", now, frame, capFps, budgetMs);
    if (now - state.windowStartMs < 1000.0)
        return false;
    state.windowCpuMs = ProcessCpuMs();
    return true;
}

void FillProcess(Snapshot& snapshot, void* window)
{
    if (!Enabled())
        return;
    State& state = GetState();
    const HWND hwnd = static_cast<HWND>(window);
    snapshot.focused = hwnd && GetForegroundWindow() == hwnd ? 1 : 0;
    snapshot.minimized = hwnd && IsIconic(hwnd) ? 1 : 0;

    PROCESS_MEMORY_COUNTERS memory{};
    if (GetProcessMemoryInfo(GetCurrentProcess(), &memory, sizeof(memory)))
        snapshot.workingSetMb = static_cast<double>(memory.WorkingSetSize) / (1024.0 * 1024.0);

    const double wall = state.lastFrameMs - state.windowStartMs;
    if (state.lastCpuMs >= 0.0 && state.windowCpuMs >= state.lastCpuMs && wall > 0.0)
        snapshot.cpuPercent = 100.0 * (state.windowCpuMs - state.lastCpuMs) / wall;
}

void WriteSample(const Snapshot& snapshot)
{
    if (!Enabled())
        return;
    State& state = GetState();
    const double now = state.lastFrameMs;
    char row[512]{};
    const int length = FormatRow(row, sizeof(row), (now - state.startMs) / 1000.0,
        (now - state.windowStartMs) / 1000.0, state.interval, snapshot);
    if (length > 0)
    {
        std::fputs(row, state.file);
        std::fflush(state.file);
    }
    if (state.frameFile)
        std::fflush(state.frameFile);
    state.interval = Interval{};
    state.windowStartMs = now;
    state.lastCpuMs = state.windowCpuMs;
}

} // namespace perf_trace
