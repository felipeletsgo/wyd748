#include "../internal/render/resources/RuntimeAssetLimits.h"
#include "../internal/application/AssetLoadValidation.h"
#include "../internal/application/SkinFrameValidation.h"
#include "../internal/application/WrappedTexture.h"
#include "../internal/render/resources/ModelTextureDirectory.h"
#include "../internal/render/mesh/CostumeSelection.h"
#include "../internal/core/WYD748Assets.h"
#include "../internal/wire/CorruptedCrystalAppearance.h"
#include "../internal/render/resources/TextureManager.h"

#include <cstdio>
#include <filesystem>
#include <fstream>
#include <sstream>
#include <string>
#include <windows.h>
#pragma warning(push)
#pragma warning(disable: 4201)
#include "../internal/core/BasedefStructs.h"
#include "../internal/core/Structures.h"
#pragma warning(pop)
#include <vector>
#include <memory>
#include <fcntl.h>
#include <share.h>

namespace {
static_assert(corrupted_crystal::CrackStage(10000000, 10000000) == 0);
static_assert(corrupted_crystal::CrackStage(7500001, 10000000) == 0);
static_assert(corrupted_crystal::CrackStage(7500000, 10000000) == 1);
static_assert(corrupted_crystal::CrackStage(5000001, 10000000) == 1);
static_assert(corrupted_crystal::CrackStage(5000000, 10000000) == 2);
static_assert(corrupted_crystal::CrackStage(2500001, 10000000) == 2);
static_assert(corrupted_crystal::CrackStage(2500000, 10000000) == 3);
static_assert(corrupted_crystal::CrackStage(0, 10000000) == 3);
static_assert(corrupted_crystal::CrackStage(UINT32_MAX, UINT32_MAX) == 0);
static_assert(corrupted_crystal::CrackStage(0, 0) == 0);
static_assert(corrupted_crystal::IsFace(1000, 4095) && corrupted_crystal::Scale(4095) == 1.0f);
static_assert(corrupted_crystal::IsFace(1000, 4094) && corrupted_crystal::Scale(4094) == 0.65f);
static_assert(corrupted_crystal::IsFace(1000, 4093) && corrupted_crystal::Scale(4093) == 0.4f);
static_assert(!corrupted_crystal::IsFace(999, 4093));
static_assert(!corrupted_crystal::IsFace(1000, 4092));
static_assert(!corrupted_crystal::IsFace(1000, 4096));

std::filesystem::path FindRuntimeFile(const char* relativePath)
{
    wchar_t executable[MAX_PATH]{};
    const DWORD length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (length == 0 || length == MAX_PATH)
        return {};
    auto current = std::filesystem::path(executable).parent_path();
    for (int depth = 0; depth < 8 && !current.empty(); ++depth) {
        const auto candidate = current / "SOURCE/CLIENT/client748" / relativePath;
        if (std::filesystem::is_regular_file(candidate))
            return candidate;
        current = current.parent_path();
    }
    return {};
}

std::uintmax_t FileSize(const std::filesystem::path& path)
{
    std::error_code error;
    const auto size = std::filesystem::file_size(path, error);
    return error ? 0 : size;
}
}

// Every shipped runtime table must fit the capacity its loader enforces; a
// table that does not fit makes the loader reject the whole file at startup.
int RunRuntimeAssetLimitsTests(int& checks)
{
    int failures = 0;
    auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) { ++failures; std::printf("FAIL runtime asset limits: %s\n", name); }
    };

    check(costume748::RenderSkeleton(0, 4157, costume748::Select(4157, 0)) == 1,
        "a fixed female costume uses the female visual skeleton");
    check(costume748::RenderSkeleton(1, 4158, costume748::Select(4158, 1)) == 0,
        "a fixed male costume uses the male visual skeleton");
    check(costume748::RenderSkeleton(0, 4152, costume748::Select(4152, 0)) == 0 &&
        costume748::RenderSkeleton(3, 4157, costume748::Select(4157, 3)) == 3,
        "legacy costume and monster form keep their original skeleton");

    const auto meshList = FindRuntimeFile("Mesh/MeshList.txt");
    check(!meshList.empty(), "Mesh/MeshList.txt is available");
    if (!meshList.empty()) {
        std::ifstream input(meshList);
        std::string line;
        int entries = 0;
        bool allValid = true;
        while (std::getline(input, line)) {
            if (!line.empty() && line.back() == '\r')
                line.pop_back();
            if (line.find_first_not_of(" \t") == std::string::npos)
                continue;
            int index = 0, count = 0, parts = 0;
            std::string path;
            if (!asset_load::ParseList(line.c_str(), index, path, count, parts, false, false,
                    MAX_COMMON_MESH, 64)) {
                std::printf("rejected MeshList line: %s\n", line.c_str());
                allValid = false;
            }
            ++entries;
        }
        check(allValid && entries > 0, "every MeshList entry fits MAX_COMMON_MESH");
    }

    const auto skills = FindRuntimeFile("SkillData.bin");
    std::array<STRUCT_SPELL, MAX_SPELL_LIST> baseline{}, decoded{};
    const bool skillsLoaded = WYD748_LoadSkillData(skills.string().c_str(), baseline.data(), baseline.size());
    check(skillsLoaded && baseline[0].SkillPoint == 24 && baseline[1].SkillPoint == 48,
        "the shipped skill table loads with native 96-byte records");
    if (skillsLoaded) {
        std::ifstream input(skills, std::ios::binary);
        const std::string payload((std::istreambuf_iterator<char>(input)), {});
        wchar_t temporaryPath[MAX_PATH]{};
        const auto directory = std::filesystem::temp_directory_path();
        const bool created = GetTempFileNameW(directory.c_str(), L"wyd", 0, temporaryPath) != 0;
        check(created, "create a skill table fixture file");
        if (created) {
            const auto file = std::filesystem::path(temporaryPath);
            const auto writeFixture = [&](const std::string& data) {
                std::ofstream output(file, std::ios::binary | std::ios::trunc);
                output.write(data.data(), data.size());
                output.close();
                return static_cast<bool>(output);
            };
            const auto loadFixture = [&](const std::string& data) {
                return writeFixture(data) && WYD748_LoadSkillData(file.string().c_str(), decoded.data(), decoded.size());
            };
            const std::string stamp("\x29\0\0\0", 4);
            check(loadFixture(payload + stamp) &&
                std::memcmp(baseline.data(), decoded.data(), sizeof(baseline)) == 0,
                "the 7.48 stamp does not change any decoded skills");
            check(!loadFixture(payload.substr(0, payload.size() - 1)) &&
                std::memcmp(baseline.data(), decoded.data(), sizeof(baseline)) == 0,
                "a partial skill row leaves the previous skill table intact");
            auto smallSkillTable = baseline[1];
            check(!WYD748_LoadSkillData(skills.string().c_str(), &smallSkillTable, 1) &&
                smallSkillTable.SkillPoint == baseline[1].SkillPoint,
                "an undersized destination leaves the previous skill row intact");
            if (payload.size() == 104 * 96) {
                std::string modern;
                for (std::size_t row = 0; row < 96; ++row) {
                    modern.append(payload, 96 * row, 96);
                    modern += "\x5BZZZZZZZ";
                }
                check(loadFixture(modern + stamp) && decoded[1].SkillPoint == baseline[1].SkillPoint &&
                    decoded[1].UNK_01 == 1 && decoded[96].SkillPoint == 0,
                    "a modern table with the same file size keeps its 104-byte records");
            }
            std::vector<stTextureListInfo> effectRows(MAX_EFFECT_TEXTURE);
            std::string effectTable(512 * 264, '\0');
            effectTable.replace(264, 15, "Effect\\demo.wys");
            effectTable[264 + 255] = 'N';
            std::ofstream output(file, std::ios::binary | std::ios::trunc);
            output.write(effectTable.data(), effectTable.size());
            output.close();
            check(output && WYD748_LoadTextureList(file.string().c_str(), nullptr, effectRows.data(), effectRows.size()) &&
                std::strcmp(effectRows[1].szFileName, "Effect\\demo.wys") == 0 && effectRows[1].cAlpha == 'N',
                "an empty first row preserves compact effect texture indices");
            auto smallTextureTable = effectRows[1];
            check(!WYD748_LoadTextureList(file.string().c_str(), nullptr, &smallTextureTable, 1) &&
                std::strcmp(smallTextureTable.szFileName, "Effect\\demo.wys") == 0 &&
                smallTextureTable.cAlpha == 'N',
                "a compact table wider than its destination leaves the previous row intact");
            std::string wideEffects(600 * 528, '\0');
            wideEffects.replace(528, 15, "Effect\\demo.wys");
            wideEffects.replace(599 * 528, 15, "Effect\\last.wys");
            wideEffects[528 + 510] = 'N';
            wideEffects[599 * 528 + 510] = 'C';
            output.open(file, std::ios::binary | std::ios::trunc);
            output.write(wideEffects.data(), wideEffects.size());
            output.close();
            check(output && WYD748_LoadTextureList(file.string().c_str(), nullptr, effectRows.data(), effectRows.size()) &&
                std::strcmp(effectRows[1].szFileName, "Effect\\demo.wys") == 0 && effectRows[1].cAlpha == 'N' &&
                std::strcmp(effectRows[599].szFileName, "Effect\\last.wys") == 0 && effectRows[599].cAlpha == 'C',
                "the 600-row table retains old and expanded effect IDs");

            const ResourceDef record{"test control", 402};
            const std::string row(reinterpret_cast<const char*>(&record), sizeof(record));
            ResourceDef controls[2]{{"old control", 12}, {"unused control", 16}};
            const auto loadResources = [&](const std::string& data) {
                return writeFixture(data) && WYD748_LoadResourceList(file.string().c_str(), controls, std::size(controls));
            };
            check(!loadResources(row + row.substr(0, 10)) && controls[0].nNumber == 12 && controls[1].nNumber == 16,
                "a partial resource row leaves the previous table intact");
            check(!loadResources(row + row + row) && controls[0].nNumber == 12 && controls[1].nNumber == 16,
                "too many resource rows leave the previous table intact");
            const auto unterminated = std::string(sizeof(record.szString), 'n') + row.substr(sizeof(record.szString));
            check(!loadResources(row + unterminated) && controls[0].nNumber == 12 && controls[1].nNumber == 16,
                "an unterminated resource name prevents publication of every row");
            check(loadResources(row) && std::strcmp(controls[0].szString, record.szString) == 0 &&
                controls[0].nNumber == record.nNumber && !controls[1].szString[0] && !controls[1].nNumber,
                "a complete resource table preserves names and IDs and clears its unused rows");
            std::filesystem::remove(file);
        }
    }

    const auto resourceFile = FindRuntimeFile("UI/RC.bin");
    std::ifstream resourceInput(resourceFile, std::ios::binary);
    const std::string resourceBytes((std::istreambuf_iterator<char>(resourceInput)), {});
    std::vector<ResourceDef> resources(2560);
    check(resourceBytes.size() == 2048 * sizeof(ResourceDef) &&
        WYD748_LoadResourceList(resourceFile.string().c_str(), resources.data(), resources.size()) &&
        std::memcmp(resources.data(), resourceBytes.data(), resourceBytes.size()) == 0 &&
        !resources[2048].szString[0] && !resources[2048].nNumber,
        "the shipped resource table preserves its 2048 rows in the 2560-row destination");

    const auto objectMask = FindRuntimeFile("object.bin");
    check(FileSize(objectMask) ==
            static_cast<std::uintmax_t>(MAX_OBJECT_MASK) * MAX_MASK_X * MAX_MASK_Y + 4,
        "object.bin holds MAX_OBJECT_MASK masks and a checksum");

    const auto modelTextures = FindRuntimeFile("Mesh/MeshTextureList.bin");
    const auto modelSize = FileSize(modelTextures);
    check(modelSize > 0 && modelSize % 528 == 0 && modelSize / 528 <= MAX_MODEL_TEXTURE,
        "MeshTextureList.bin fits MAX_MODEL_TEXTURE");

    std::vector<stTextureListInfo> textures(MAX_MODEL_TEXTURE);
    const bool loadedTextures = WYD748_LoadTextureList(modelTextures.string().c_str(), nullptr,
        textures.data(), textures.size());
    check(loadedTextures, "real model texture table loads through the production decoder");
    if (loadedTextures) {
        const auto before = textures;
        const auto runtime = modelTextures.parent_path().parent_path();
        auto assetPath = [&](const char* name) { return runtime / name; };
        const bool registered = model_texture_748::RegisterCitizenMantles(textures.data(), textures.size(),
            [&](const char* name) { return std::filesystem::is_regular_file(assetPath(name)); });
        check(registered, "all citizen textures register without changing existing IDs");
        for (std::size_t index = 0; index < before.size(); ++index)
            if (before[index].szFileName[0])
                check(!std::memcmp(&before[index], &textures[index], sizeof(stTextureListInfo)),
                    "every original model texture row is preserved byte for byte");
        const auto once = textures;
        check(model_texture_748::RegisterCitizenMantles(textures.data(), textures.size(),
                [&](const char* name) { return std::filesystem::is_regular_file(assetPath(name)); })
            && !std::memcmp(once.data(), textures.data(), once.size() * sizeof(stTextureListInfo)),
            "registration is idempotent");
        // Eleven imported costume renderers (e.g. ch0101282) were never added
        // to the shipped table and drew untextured until registered at load.
        check(model_texture_748::Find("mesh\\ch0101282.wys", textures.data(), textures.size()) < 0,
            "the shipped table still omits the late costume textures");
        const auto beforeCostumes = textures;
        check(model_texture_748::RegisterTextures(textures.data(), textures.size(),
                costume748::Textures, std::size(costume748::Textures),
                [&](const char* name) { return std::filesystem::is_regular_file(assetPath(name)); }),
            "every costume renderer texture registers");
        bool costumesResolve = true;
        for (const auto& texture : costume748::Textures)
            if (model_texture_748::Find(texture.name, textures.data(), textures.size()) < 0)
                costumesResolve = false;
        check(costumesResolve, "every costume renderer texture resolves after registration");
        for (std::size_t index = 0; index < beforeCostumes.size(); ++index)
            if (beforeCostumes[index].szFileName[0])
                check(!std::memcmp(&beforeCostumes[index], &textures[index], sizeof(stTextureListInfo)),
                    "costume registration preserves existing texture IDs");
        const auto costumesOnce = textures;
        check(model_texture_748::RegisterTextures(textures.data(), textures.size(),
                costume748::Textures, std::size(costume748::Textures), [](const char*) { return false; })
            && !std::memcmp(costumesOnce.data(), textures.data(), costumesOnce.size() * sizeof(stTextureListInfo)),
            "costume registration is idempotent");
        for (int file = 41; file <= 200; ++file) {
            char logical[32]{};
            std::snprintf(logical, sizeof(logical), "mesh\\mt0101%d.wyt", file);
            const std::string original = logical;
            const int index = model_texture_748::Find(logical, textures.data(), textures.size());
            check(index >= 0 && original == logical, "every native citizen skin resolves without mutating its name");
            if (index < 0) continue;
            const auto path = assetPath(textures[index].szFileName).string();
            int descriptor = -1;
            const auto openError = _sopen_s(&descriptor, path.c_str(), _O_RDONLY | _O_BINARY, _SH_DENYNO, 0);
            check(openError == 0 && descriptor >= 0, "registered cape texture file opens");
            if (descriptor < 0) continue;
            int length = 0;
            std::unique_ptr<char[]> payload(wrapped_texture::Read(descriptor, true, nullptr, length));
            check(payload && length >= 128, "production wrapper decoder loads each cape texture");
            if (!payload || length < 128) continue;
            unsigned int headerSize = 0, width = 0, height = 0;
            std::memcpy(&headerSize, payload.get() + 4, 4);
            std::memcpy(&height, payload.get() + 12, 4);
            std::memcpy(&width, payload.get() + 16, 4);
            const bool dxt1 = !std::memcmp(payload.get() + 84, "DXT1", 4);
            const bool dxt3 = !std::memcmp(payload.get() + 84, "DXT3", 4);
            const auto required = 128ull + ((width + 3ull) / 4) * ((height + 3ull) / 4) * (dxt1 ? 8ull : 16ull);
            check(!std::memcmp(payload.get(), "DDS ", 4) && headerSize == 124 && width > 0 && height > 0
                && width <= 4096 && height <= 4096 && (dxt1 || dxt3)
                && required <= static_cast<unsigned long long>(length),
                "decoded cape has a bounded DDS header and complete base-level compressed pixels");
        }
    }
    std::vector<stTextureListInfo> rejected(200);
    strcpy_s(rejected[5].szFileName, "mesh\\preserved.wys");
    const auto unchanged = rejected;
    check(!model_texture_748::RegisterCitizenMantles(rejected.data(), rejected.size(),
            [](const char* name) { return std::strcmp(name, "mesh\\mt0101194.wys") != 0; })
        && !std::memcmp(unchanged.data(), rejected.data(), unchanged.size() * sizeof(stTextureListInfo)),
        "missing cape asset rejects registration before any mutation");
    check(!model_texture_748::RegisterCitizenMantles(rejected.data(), 165, [](const char*) { return true; })
        && !std::memcmp(unchanged.data(), rejected.data(), unchanged.size() * sizeof(stTextureListInfo)),
        "insufficient append capacity rejects registration without reusing reserved holes");
    check(model_texture_748::Find(nullptr, rejected.data(), rejected.size()) == -1
        && model_texture_748::Find("", rejected.data(), rejected.size()) == -1
        && model_texture_748::Find("x", rejected.data(), rejected.size()) == -1
        && model_texture_748::Find("mesh\\missing.wyt", rejected.data(), rejected.size()) == -1,
        "null, short and missing names safely skip empty rows");
    std::memset(rejected[0].szFileName, 'x', sizeof(rejected[0].szFileName));
    check(model_texture_748::Find("mesh\\preserved.wyt", rejected.data(), rejected.size()) == 5,
        "unterminated rows are skipped without an out-of-bounds string read");

    const auto envTextures = FindRuntimeFile("Env/EnvTextureList3.bin");
    const auto envSize = FileSize(envTextures);
    check(envSize > 0 && envSize % 528 == 0 && envSize / 528 <= MAX_ENV_TEXTURE,
        "EnvTextureList3.bin fits MAX_ENV_TEXTURE");

    const auto soundList = FindRuntimeFile("sound/soundlist.txt");
    check(!soundList.empty(), "sound/soundlist.txt is available");
    if (!soundList.empty()) {
        const auto runtime = soundList.parent_path().parent_path();
        std::ifstream input(soundList);
        std::string line;
        int entries = 0;
        while (std::getline(input, line)) {
            if (line.find_first_not_of(" \t\r") == std::string::npos)
                continue;
            std::istringstream fields(line);
            int identifier = -1, channel = -1;
            std::string relativePath, extra;
            const bool parsed = static_cast<bool>(fields >> identifier >> relativePath >> channel);
            check(parsed && !(fields >> extra), "sound entry has exactly three fields");
            if (!parsed)
                continue;
            // Preserve the shipped table's repeated ID 220; this gate checks
            // dependencies, not a reinterpretation of legacy loader ordering.
            check(identifier >= 0, "sound identifiers are nonnegative");
            for (char& character : relativePath)
                if (character == '\\')
                    character = '/';
            const auto relative = std::filesystem::path(relativePath).lexically_normal();
            const bool insideSound = !relative.is_absolute() &&
                relative.begin() != relative.end() && *relative.begin() == "sound";
            check(insideSound, "sound dependencies stay inside the runtime sound directory");
            check(insideSound && std::filesystem::is_regular_file(runtime / relative),
                relativePath.c_str());
            ++entries;
        }
        check(entries > 0 && input.eof(), "the complete shipped sound table was checked");
    }
    const auto animationSounds = FindRuntimeFile("AniSound4.txt");
    check(!animationSounds.empty(), "active animation sound table is available");
    if (!animationSounds.empty()) {
        FILE* file = nullptr;
        fopen_s(&file, animationSounds.string().c_str(), "rt");
        check(file != nullptr, "animation sound table opens");
        if (file) {
            char line[512]{};
            auto record = [&]() {
                asset_load::LineResult result;
                do { result = asset_load::ReadLine(file, line); } while (result == asset_load::LineResult::Blank);
                return result;
            };
            bool seen[60]{}, valid = true;
            int sections = 0;
            for (;;) {
                const auto result = record();
                if (result == asset_load::LineResult::End) break;
                std::string label;
                int header[1]{};
                valid = result == asset_load::LineResult::Record &&
                    asset_load::ParseNamedIntegers(line, label, header, 128) &&
                    header[0] >= 0 && header[0] < 60 && !seen[header[0]];
                check(valid, "animation sound headers fit the table and are unique");
                if (!valid) break;
                seen[header[0]] = true;
                for (int motion = 0; motion < 56 && valid; ++motion) {
                    int extended[9]{}, ordinary[3]{};
                    valid = record() == asset_load::LineResult::Record &&
                        (header[0] < 2 ? asset_load::ParseNamedIntegers(line, label, extended, 128) :
                            asset_load::ParseNamedIntegers(line, label, ordinary, 128));
                    check(valid, "active animation sound motion fits its production parser");
                }
                if (!valid) break;
                ++sections;
            }
            check(valid && sections > 0 && sections <= 60 && std::feof(file),
                "complete shipped animation sound table accepted, including sparse section IDs");
            std::fclose(file);
        }
    }
    const auto minimap = FindRuntimeFile("minimap.dat");
    check(!minimap.empty(), "active minimap table is available");
    if (!minimap.empty()) {
        std::ifstream input(minimap);
        std::string line, name;
        int rows = 0;
        while (std::getline(input, line)) {
            if (line.find_first_not_of(" \t\r") == std::string::npos) continue;
            int values[5]{};
            check(asset_load::ParseMinimap(line.c_str(), values, name),
                "active minimap row fits its production parser");
            ++rows;
        }
        check(rows > 0 && rows <= 256 && input.eof(), "complete active minimap fits its capacity");
    }
    const auto boneList = FindRuntimeFile("Mesh/BoneAni4.txt");
    check(!boneList.empty(), "active bone hierarchy table is available");
    if (!boneList.empty()) {
        const auto runtime = boneList.parent_path().parent_path();
        std::ifstream input(boneList);
        std::string line;
        int entries = 0;
        while (std::getline(input, line)) {
            if (line.find_first_not_of(" \t\r") == std::string::npos) continue;
            int index = -1, animations = 0, parts = 0;
            std::string prefix;
            const bool parsed = asset_load::ParseList(line.c_str(), index, prefix, animations, parts,
                false, true, 100, 116);
            check(parsed, "active bone entry has valid bounded fields");
            if (!parsed) continue;
            auto relative = prefix + ".bon";
            for (char& character : relative) if (character == '\\') character = '/';
            const auto path = runtime / relative;
            const auto size = FileSize(path);
            check(size > 0 && size <= 80 * 8 && size % 8 == 0, "active hierarchy fits frame capacity");
            if (!size || size > 80 * 8 || size % 8) continue;
            std::vector<std::uint32_t> pairs(static_cast<std::size_t>(size / 4));
            std::ifstream bone(path, std::ios::binary);
            const bool read = static_cast<bool>(bone.read(reinterpret_cast<char*>(pairs.data()),
                static_cast<std::streamsize>(size)));
            check(read && skin_frames::Valid(pairs.data(), static_cast<std::size_t>(size),
                static_cast<std::size_t>(size / 8), static_cast<std::size_t>(parts), prefix.c_str(), 116),
                relative.c_str());
            ++entries;
        }
        check(entries > 0 && input.eof(), "all active hierarchies checked, including duplicate-ID wings");
    }
    return failures;
}
