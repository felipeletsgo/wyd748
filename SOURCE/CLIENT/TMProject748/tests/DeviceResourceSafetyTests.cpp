#include "../internal/platform/windows/AdapterQuirks.h"
#include "../internal/platform/windows/FrameRateSampler.h"
#include "../internal/render/FrameBrightness.h"
#include "../internal/platform/windows/SoundPlayback.h"
#include "../internal/platform/windows/WaveFormatChunk.h"
#include "../internal/render/resources/ModelTextureDirectory.h"
#include "../internal/render/mesh/MsaLoad.h"
#include "../internal/render/mesh/SkinMeshLoad.h"
#include "../internal/render/mesh/SkinAnimationIndex.h"
#include "../internal/render/mesh/FallbackCostumeTable.h"
#include "../internal/render/mesh/ScopeRestore.h"
#include "SourceMethod.h"
#include <dsound.h>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>

namespace {
struct Buffer {
    HRESULT result = S_OK;
    DWORD status = 0;
    HRESULT GetStatus(DWORD* value) const
    {
        if (SUCCEEDED(result) && value) *value = status;
        return result;
    }
};

struct Row {
    char szFileName[255];
};

std::filesystem::path FindRuntimeFrom(std::filesystem::path current)
{
    for (int depth = 0; depth < 8 && !current.empty(); ++depth) {
        if (std::filesystem::is_regular_file(current / "SOURCE/CLIENT/client748/Mesh/MeshList.txt"))
            return current / "SOURCE/CLIENT/client748";
        if (current == current.parent_path()) break;
        current = current.parent_path();
    }
    return {};
}

// Searches upward from the executable, then from the working directory.
std::filesystem::path FindRuntime()
{
    wchar_t executable[MAX_PATH]{};
    const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (length != 0 && length < MAX_PATH) {
        auto runtime = FindRuntimeFrom(std::filesystem::path(executable).parent_path());
        if (!runtime.empty()) return runtime;
    }
    return FindRuntimeFrom(std::filesystem::current_path());
}

std::vector<char> ReadAll(const std::filesystem::path& path)
{
    std::ifstream file(path, std::ios::binary);
    return std::vector<char>((std::istreambuf_iterator<char>(file)), std::istreambuf_iterator<char>());
}

template<class T>
bool ReadAt(const std::vector<char>& data, std::size_t& offset, T& value)
{
    if (offset > data.size() || data.size() - offset < sizeof(T)) return false;
    std::memcpy(&value, data.data() + offset, sizeof(T));
    offset += sizeof(T);
    return true;
}

// Applies the production .msa limits in the loader's order to one file image.
bool ShippedMsaPasses(const std::vector<char>& data)
{
    std::size_t offset = 0;
    std::uint32_t header[3]{};
    if (!ReadAt(data, offset, header) || !msa_load::ValidHeader(header[0], header[1], header[2])) return false;
    msa_load::Range ranges[msa_load::MaxAttributes]{};
    for (std::uint32_t i = 0; i < header[2]; ++i)
        if (!ReadAt(data, offset, ranges[i])) return false;
    if (data.size() - offset < header[2] * msa_load::TextureFieldBytes) return false;
    offset += header[2] * msa_load::TextureFieldBytes;
    std::uint32_t indexBytes = 0;
    if (!ReadAt(data, offset, indexBytes) || !msa_load::ValidIndexBytes(indexBytes, data.size() - offset)) return false;
    std::vector<std::uint16_t> indices(indexBytes / sizeof(std::uint16_t));
    std::memcpy(indices.data(), data.data() + offset, indexBytes);
    offset += indexBytes;
    std::uint32_t vertexBytes = 0;
    msa_load::VertexPlan plan;
    if (!ReadAt(data, offset, vertexBytes) ||
        !msa_load::PlanVertices(header[0], header[1], vertexBytes, data.size() - offset, plan) ||
        !msa_load::RangesFit(ranges, header[2], plan.vertices, indexBytes / sizeof(std::uint16_t))) return false;
    const auto storedFloats = header[1] / sizeof(float);
    std::vector<float> vertices(plan.vertices * storedFloats);
    std::memcpy(vertices.data(), data.data() + offset, vertices.size() * sizeof(float));
    msa_load::Bounds bounds;
    return msa_load::CalculateBounds(vertices.data(), storedFloats, plan.vertices, indices, bounds) ==
        msa_load::GeometryError::None;
}
}

int RunDeviceResourceSafetyTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: DeviceResourceSafety: %s\n", name);
        }
    };

    // A18-06: the 512-byte adapter description is classified in place.
    {
        char description[512];
        std::memset(description, 'x', sizeof(description));
        std::memcpy(description + sizeof(description) - 9, "Intel 810", 9); // no terminator
        const std::string before(description, sizeof(description));
        const auto detected = adapter_quirks::Classify(description, sizeof(description));
        check(detected.intel && std::string(description, sizeof(description)) == before,
            "long legacy description classified without copy or mutation");
        const auto bounded = adapter_quirks::Classify(description, sizeof(description) - 1);
        check(!bounded.intel, "classification never reads past its capacity");
        const auto mx = adapter_quirks::Classify("NVIDIA GeForce4 MX 440", 64);
        const auto gtx = adapter_quirks::Classify("NVIDIA GeForce GTX 1060", 64);
        const auto radeon = adapter_quirks::Classify("AMD Radeon RX 580", 64);
        const auto other = adapter_quirks::Classify("Microsoft Basic Render Driver", 64);
        check(mx.vgaId == 0 && mx.nvidia && gtx.vgaId == 1 && radeon.vgaId == 2 && !radeon.nvidia &&
            other.vgaId == -1 && !other.intel, "legacy vendor classification is preserved");
        check(adapter_quirks::Classify(nullptr, 16).vgaId == -1, "missing description is unclassified");
    }

    // A19-06: frame-rate samples continue across the timeGetTime wrap.
    {
        frame_rate::Sampler sampler;
        float fps = -1.0f;
        DWORD now = 0xFFFFF000;
        check(!sampler.Frame(now, fps), "first frame starts the interval");
        for (int i = 0; i < 58; ++i) check(!sampler.Frame(now += 30, fps), "no sample inside the interval");
        now += 2000; // crosses zero
        check(sampler.Frame(now, fps) && fps > 0.0f && fps < 60.0f, "sample published after the wrap");
        check(!sampler.Frame(now + 1000, fps), "next interval restarts after the wrap");
    }

    // CS-006: build the same destination gain for either renderer.
    {
        using frame_brightness::ForSetting;
        check(!ForSetting(-1).boost && ForSetting(-1).color == 0xff000000u, "minimum brightness clamps to black");
        check(!ForSetting(25).boost && ForSetting(25).color == 0x80000000u, "brightness 25 dims by half");
        check(!ForSetting(50).boost && ForSetting(50).color == 0, "neutral brightness needs no change");
        check(ForSetting(75).boost && ForSetting(75).color == 0xff808080u, "brightness 75 adds half of the frame");
        check(ForSetting(101).boost && ForSetting(101).color == 0xffffffffu, "maximum brightness clamps to double");
    }

    // A19-01: playback status uses DSBSTATUS_PLAYING and never an HRESULT.
    {
        check(sound_playback::PlayingStatus == DSBSTATUS_PLAYING, "playing bit matches dsound.h");
        Buffer idle, playing, looping, lostBuffer, failed;
        playing.status = DSBSTATUS_PLAYING;
        looping.status = DSBSTATUS_PLAYING | DSBSTATUS_LOOPING;
        lostBuffer.status = DSBSTATUS_BUFFERLOST;
        failed.status = DSBSTATUS_PLAYING;
        failed.result = DSERR_INVALIDCALL;
        Buffer* none[] = {nullptr, &idle};
        Buffer* second[] = {&idle, &playing};
        Buffer* loop[] = {&looping};
        Buffer* lost[] = {&lostBuffer, &failed};
        check(!sound_playback::AnyPlaying<Buffer>(nullptr, 3), "missing buffer table is not playing");
        check(!sound_playback::AnyPlaying(none, 2), "idle and absent buffers are not playing");
        check(sound_playback::AnyPlaying(second, 2), "any playing buffer reports playback");
        check(!sound_playback::AnyPlaying(second, 1), "count bounds the scan");
        check(sound_playback::AnyPlaying(loop, 1), "looping playback reports playback");
        check(!sound_playback::AnyPlaying(lost, 2), "lost buffer or failed query is not playback");
    }

    check(sound_playback::VolumeForSound(101, DSBVOLUME_MAX) == -1800,
        "rain is quieter at maximum effects volume");
    check(sound_playback::VolumeForSound(113, -600) == -2400,
        "snow remains quieter after an effects volume change");
    check(sound_playback::VolumeForSound(101, -9000) == DSBVOLUME_MIN &&
        sound_playback::VolumeForSound(113, DSBVOLUME_MIN) == DSBVOLUME_MIN,
        "weather volume respects the DirectSound minimum and mute");
    check(sound_playback::VolumeForSound(102, -600) == -600,
        "other effects retain the configured volume");

    // A19-02: non-PCM extra bytes are allocated with the structure and must fit the chunk.
    {
        check(wave_format::AllocationBytes(1, 16, 0) == sizeof(WAVEFORMATEX), "PCM keeps the 18-byte format");
        check(!wave_format::HasExtraSize(1, 18), "PCM never reads cbSize");
        check(wave_format::HasExtraSize(2, 50) && wave_format::AllocationBytes(2, 50, 32) == 50,
            "ADPCM extra bytes are allocated after WAVEFORMATEX");
        check(wave_format::AllocationBytes(2, 50, 33) == 0 && wave_format::AllocationBytes(2, 50, 65535) == 0,
            "extra bytes beyond the fmt chunk are rejected");
        check(!wave_format::HasExtraSize(3, 16) && wave_format::AllocationBytes(3, 16, 0) == 18,
            "a 16-byte non-PCM chunk has no cbSize");
        check(wave_format::AllocationBytes(1, 15, 0) == 0, "short fmt chunk rejected");
        const std::size_t bytes = wave_format::AllocationBytes(2, 50, 32);
        std::vector<unsigned char> storage(bytes + 4, 0xCD);
        std::memset(storage.data() + sizeof(WAVEFORMATEX), 0x11, 32);
        check(storage[bytes] == 0xCD && storage[bytes + 3] == 0xCD, "extra bytes end inside the allocation");
    }

    // C-30: texture names are data, never a format; the request is not rewritten.
    {
        static Row rows[5]{};
        strcpy_s(rows[0].szFileName, "Effect\\fire.wys");
        strcpy_s(rows[2].szFileName, "UI\\%n%n%s.wys");
        strcpy_s(rows[3].szFileName, "x");
        strcpy_s(rows[4].szFileName, "UI\\m0101.wyt");
        char request[32] = "Effect\\fire.wyt";
        check(model_texture_748::Find(request, rows, 5) == 0 && std::strcmp(request, "Effect\\fire.wyt") == 0,
            "extension alias matches without rewriting the caller");
        char percent[32] = "UI\\%n%n%s.wyt";
        check(model_texture_748::Find(percent, rows, 5) == 2, "percent sequences in table rows are inert");
        char shortName[4] = "ab";
        check(model_texture_748::Find(shortName, rows, 5) == -1, "short names and empty rows never match");
        char exact[32] = "UI\\m0101.wyt";
        strcpy_s(rows[1].szFileName, "UI\\M0101.WYS");
        check(model_texture_748::Find(exact, rows, 5) == 4, "existing case-sensitive match takes precedence");
        check(model_texture_748::Find("EFFECT\\FIRE.WYT", rows, 5) == 0, "fold case for texture lookup");
    }

    // C-04 and A23-05: .msa structure limits and UV-animation preconditions.
    {
        check(msa_load::ValidHeader(274, 32, 1) && msa_load::ValidHeader(322, 24, 32), "shipped layouts accepted");
        check(!msa_load::ValidHeader(274, 32, 0) && !msa_load::ValidHeader(274, 32, 33),
            "attribute count limited to the 32-entry arrays");
        check(!msa_load::ValidHeader(322, 0, 1) && !msa_load::ValidHeader(322, 13, 1) &&
            !msa_load::ValidHeader(322, 8, 1) && !msa_load::ValidHeader(322, 4096, 1), "invalid stride rejected");
        check(!msa_load::ValidHeader(274, 36, 1), "UV-animated layout must be RDVERTEX2");
        msa_load::VertexPlan plan;
        check(msa_load::PlanVertices(274, 32, 32 * 4, 128, plan) && plan.vertices == 4 &&
            plan.bufferBytes == 160 && plan.readBytes == 128 && plan.loadedStride == 40 && plan.addUv,
            "added UV set sized per vertex");
        check(msa_load::PlanVertices(322, 24, 48, 48, plan) && !plan.addUv && plan.bufferBytes == 48,
            "color mesh loaded as stored");
        check(!msa_load::PlanVertices(274, 32, 32, 32, plan) && plan.vertices == 0, "single vertex rejected");
        check(!msa_load::PlanVertices(274, 32, 32 * 4, 127, plan), "truncated vertex payload rejected");
        check(!msa_load::PlanVertices(274, 4, 0xFFFFFFFC, 0xFFFFFFFFFull, plan), "buffer size overflow rejected");
        check(!msa_load::PlanVertices(274, 0, 64, 64, plan), "zero stride rejected without division");
        msa_load::Range ranges[2]{{0, 0, 2, 0, 4}, {1, 2, 1, 2, 2}};
        check(msa_load::RangesFit(ranges, 2, 4, 9), "ranges at the buffer end accepted");
        check(!msa_load::RangesFit(ranges, 2, 3, 9), "vertex range beyond buffer rejected");
        check(!msa_load::RangesFit(ranges, 2, 4, 8), "face range beyond index buffer rejected");
        msa_load::Range wrap{0, 0xFFFFFFFF, 1, 0xFFFFFFFF, 2};
        check(!msa_load::RangesFit(&wrap, 1, 4, 9), "range arithmetic cannot wrap");
        check(!msa_load::RangesFit(ranges, 33, 4, 9) && !msa_load::RangesFit(nullptr, 1, 4, 9),
            "range table bounded");
        const float nan = (std::numeric_limits<float>::quiet_NaN)();
        const float inf = (std::numeric_limits<float>::infinity)();
        const float positions[]{nan, nan, nan, 0, -9, -2, -8, nan, -3, -5, -4, inf, 1, inf, 2, 0};
        msa_load::Bounds bounds;
        check(msa_load::CalculateBounds(positions, 4, 4, {1, 2, 1}, bounds) == msa_load::GeometryError::None &&
            bounds.minimum == std::array<float, 3>{-9, -5, -8} && bounds.maximum == std::array<float, 3>{-3, -2, -4},
            "unused non-finite positions do not affect bounds");
        check(msa_load::CalculateBounds(positions, 4, 4, {1, 2, 4}, bounds) == msa_load::GeometryError::Index,
            "an index at vertex count is rejected");
        check(msa_load::CalculateBounds(positions, 4, 4, {0, 1, 2}, bounds) == msa_load::GeometryError::Position &&
            msa_load::CalculateBounds(positions, 4, 4, {1, 2, 3}, bounds) == msa_load::GeometryError::Position,
            "referenced NaN and infinity are rejected");
        char stem[8]{};
        check(msa_load::CopyStem(stem, sizeof(stem), "abc.wyt", 8) && std::strcmp(stem, "abc") == 0, "stem stops at dot");
        check(!msa_load::CopyStem(stem, sizeof(stem), "abcdefghij", 11) && stem[0] == 0, "long stem rejected");
        const char unterminated[3] = {'a', 'b', 'c'};
        check(msa_load::CopyStem(stem, sizeof(stem), unterminated, 3) && std::strcmp(stem, "abc") == 0,
            "unterminated texture field bounded");
        check(msa_load::UvAnimatable(true, 530, 40, 3), "loaded RDVERTEX2 mesh is animatable");
        check(!msa_load::UvAnimatable(false, 530, 40, 3), "failed load without buffer is not animatable");
        check(!msa_load::UvAnimatable(true, 274, 32, 3) && !msa_load::UvAnimatable(true, 530, 32, 3),
            "other layouts are not rewritten");
    }

    // A23-07: shader palette budget and declaration stride.
    {
        skin_mesh_load::Header header{0, 1, 0, 32 + 4 * 2, 2, 27, 3, 3};
        check(skin_mesh_load::ShaderPaletteBudget == 27, "c9..c91 leave room for 27 bones before c92");
        check(skin_mesh_load::ShaderCompatible(header), "27-bone weighted mesh accepted");
        auto over = header; over.palette = 28;
        check(!skin_mesh_load::ShaderCompatible(over), "bone 28 would overlap the inverse view constants");
        auto stride = header; stride.stride = 36;
        check(!skin_mesh_load::ShaderCompatible(stride), "stride must match the influence declaration");
        auto rigid = header; rigid.palette = 0; rigid.influences = 0; rigid.stride = 24;
        check(skin_mesh_load::ShaderCompatible(rigid), "rigid part keeps its existing handling");
        rigid.influences = 1;
        check(!skin_mesh_load::ShaderCompatible(rigid), "weighted part without bones rejected");
    }

    // A23-04: animation indices and the skeleton-49 tick trim.
    {
        check(skin_animation::ValidSkeleton(0, 100) && skin_animation::ValidSkeleton(99, 100) &&
            !skin_animation::ValidSkeleton(100, 100) && !skin_animation::ValidSkeleton(-1, 100),
            "skeleton index excludes the capacity");
        check(skin_animation::PlayableTicks(49, 0) == 0 && skin_animation::PlayableTicks(49, 1) == 0 &&
            skin_animation::PlayableTicks(49, 2) == 0 && skin_animation::PlayableTicks(49, 5) == 3,
            "skeleton 49 short cuts never wrap");
        check(skin_animation::PlayableTicks(10, 1) == 1, "other skeletons keep every tick");
        check(skin_animation::ValidCut(4, 5, 186) && !skin_animation::ValidCut(5, 5, 186) &&
            !skin_animation::ValidCut(-1, 5, 186) && !skin_animation::ValidCut(186, 200, 186),
            "cut index bounded by loaded cuts and table capacity");
        unsigned int tick = 0;
        check(skin_animation::PoseSample{1, 3, 4, 3}.TryTick(10, tick) && tick == 6,
            "CS-086 last sampled tick is addressed within its own cut");
        check(!skin_animation::PoseSample{2, 7, 1, 3}.TryTick(10, tick) &&
            !skin_animation::PoseSample{3, 8, 3, 0}.TryTick(10, tick),
            "CS-086 reject an offset outside its cut and a cut outside storage");
    }

    // A23-06: one restore pass advances the part cycle; each restore restarts it.
    {
        const auto& costume = fallback_costume::kCostumes[0];
        const auto pass = [&](int& part) {
            std::string meshes;
            char texture[64]{};
            char mesh[64]{};
            for (int i = 0; i < 8; ++i) {
                fallback_costume::Apply(costume, part, texture, mesh);
                meshes += mesh;
                meshes += ';';
            }
            return meshes;
        };
        int part = 1;
        const std::string first = pass(part);
        check(part != 1, "a full restore leaves the cycle away from part 1");
        int restarted = 1;
        check(pass(restarted) == first, "restarting the cycle reproduces the first pairing");
        check(pass(part) != first, "continuing the cycle re-pairs parts (defect trigger)");
    }

    // A23-08: failure paths restore the skinning pipeline exactly once.
    {
        int restores = 0;
        const auto draw = [&](bool fail) {
            scope_restore::Guard guard([&] { ++restores; });
            if (fail) return false;
            ++restores; // normal path restores inline
            guard.Dismiss();
            return true;
        };
        check(!draw(true) && restores == 1, "early return restores state");
        check(draw(false) && restores == 2, "normal path restores once");
    }

    // Whole shipped corpus satisfies the new loader limits.
    {
        const auto runtime = FindRuntime();
        check(!runtime.empty(), "shipped client runtime located");
        if (!runtime.empty()) {
            const auto platform = runtime.parent_path() / "TMProject748/internal/platform/windows";
            const auto directShowBytes = ReadAll(platform / "DirShow.cpp");
            const std::string directShow(directShowBytes.begin(), directShowBytes.end());
            const auto music = source_contract::Method(directShow,
                "int DS_SOUND_MANAGER::PlaySoundA(const char* path, const bool BGM_flag)");
            check(source_contract::Before(music, "if (!MultiByteToWideChar(", "if (!playback.CleanGraph())") &&
                source_contract::Before(music, "dirshow_graph::ReleaseAll(pPin, temp_filter)", "playback.RunLoop(") &&
                source_contract::Before(music, "playback.RunLoop(", "playback.CleanGraph();"),
                "music validates the path before teardown and cleans a failed start");

            const auto directSoundBytes = ReadAll(platform / "dsutil.cpp");
            const std::string directSound(directSoundBytes.begin(), directSoundBytes.end());
            const auto initialize = source_contract::Method(directSound,
                "HRESULT CSoundManager::Initialize(HWND hWnd, DWORD dwCoopLevel, DWORD dwPrimaryChannels, DWORD dwPrimaryFreq, DWORD dwPrimaryBitRate)");
            const auto setup = source_contract::From(initialize, "GetAllParameters(");
            check(source_contract::Before(setup, "SAFE_RELEASE(m_pDSListener)", "g_pSoundManager = this") &&
                source_contract::Before(setup, "SAFE_RELEASE(m_pDS)", "g_pSoundManager = this"),
                "DirectSound releases a partial device and publishes after listener setup");
            const auto stop = source_contract::Method(directSound, "HRESULT CSound::Stop()");
            const auto reset = source_contract::Method(directSound, "HRESULT CSound::Reset()");
            constexpr char firstError[] = "if (SUCCEEDED(hr) && FAILED(result)) hr = result";
            check(source_contract::Before(stop, "buffer->Stop()", firstError) &&
                source_contract::Before(reset, "buffer->SetCurrentPosition(0)", firstError),
                "stop and reset preserve the first failing HRESULT across buffers");

            const auto meshManagerBytes = ReadAll(runtime.parent_path() /
                "TMProject748/internal/render/mesh/MeshManager.cpp");
            const std::string meshManager(meshManagerBytes.begin(), meshManagerBytes.end());
            const auto masks = source_contract::Method(meshManager, "int MeshManager::ReadObjectMask()");
            const auto publishMasks = "std::memcpy(m_aObjectMask, masks.get(), sizeof(m_aObjectMask))";
            check(source_contract::Before(masks, "fread(masks.get(), sizeof(m_aObjectMask), 1, input.get()) != 1", publishMasks) &&
                source_contract::Before(masks, "fread(&fileChecksum, sizeof(fileChecksum), 1, input.get()) != 1", publishMasks) &&
                source_contract::Before(masks, "if (checksum != fileChecksum)", publishMasks),
                "B13#10 only a complete, verified object mask replaces the active table");
            const auto animation = source_contract::Method(meshManager, "int MeshManager::InitBoneAnimation()");
            check(source_contract::Before(animation, "if (!fpValidAni)", "fread(m_stValidAniList") &&
                source_contract::Before(animation, "if (!complete)", "m_stValidAniList[nCount][nFI]"),
                "B13#10 the animation table must open and read completely before selecting clips");
            const auto commonMesh = source_contract::Method(meshManager, "int MeshManager::LoadCommonMesh(int nIndex, int bEffect)");
            check(source_contract::Before(commonMesh, "if (nIndex < 0 || nIndex >= MAX_COMMON_MESH)", "m_stCommonMesh[nIndex]"),
                "B13#10 direct common mesh loading checks both index bounds before slot access");

            std::ifstream list(runtime / "Mesh" / "MeshList.txt");
            std::string line;
            int checked = 0;
            int rejected = 0;
            while (std::getline(list, line)) {
                std::istringstream fields(line);
                int index = 0;
                std::string name;
                if (!(fields >> index >> name)) continue;
                std::string relative;
                for (std::size_t i = 0; i < name.size(); ++i) {
                    if (name[i] == '\\') {
                        relative += '/';
                        while (i + 1 < name.size() && name[i + 1] == '\\') ++i;
                    } else {
                        relative += name[i];
                    }
                }
                const auto path = runtime / relative;
                if (!std::filesystem::is_regular_file(path)) continue; // missing entries stay retained-empty
                ++checked;
                if (!ShippedMsaPasses(ReadAll(path))) {
                    ++rejected;
                    std::fprintf(stderr, "rejected shipped mesh: %s\n", relative.c_str());
                }
            }
            check(checked > 1800 && rejected == 0, "every shipped .msa passes the hardened loader limits");

            int skins = 0;
            int skinRejected = 0;
            for (const auto& entry : std::filesystem::directory_iterator(runtime / "mesh")) {
                const auto extension = entry.path().extension().string();
                if (extension != ".msh" && extension != ".MSH") continue;
                const auto data = ReadAll(entry.path());
                skin_mesh_load::Header header{};
                skin_mesh_load::Payload payload;
                ++skins;
                if (data.size() < sizeof(header)) { ++skinRejected; continue; }
                std::memcpy(&header, data.data(), sizeof(header));
                if (!skin_mesh_load::Plan(header, data.size(), 40, payload) ||
                    !skin_mesh_load::ShaderCompatible(header)) {
                    ++skinRejected;
                    std::fprintf(stderr, "rejected shipped skin: %s\n", entry.path().filename().string().c_str());
                }
            }
            check(skins > 1500 && skinRejected == 0, "every shipped .msh passes the shader limits");
        }
    }
    return failures;
}
