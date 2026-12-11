#include "pch.h"

#include "WYD748Assets.h"
#include "ClientLanguage.h"
#include "LegacyDWeaponVisuals.h"

#include "TextureManager.h"
#include "Basedef.h"
#include "Structures.h"
#include "../application/NativeCostumeSlot.h"

#include <algorithm>
#include <array>
#include <climits>
#include <cstdint>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include <unordered_map>

bool WYD748_ReadAttributeMap(
    std::FILE* file,
    char* destination,
    const std::size_t destinationSize)
{
    constexpr std::size_t mapSize = 1024 * 1024;
    if (file == nullptr || destination == nullptr || destinationSize != mapSize)
        return false;

    std::vector<unsigned char> bytes(mapSize);
    if (std::fread(bytes.data(), 1, bytes.size(), file) != bytes.size())
        return false;

    std::memcpy(destination, bytes.data(), bytes.size());
    return true;
}

namespace
{
    constexpr std::size_t LegacyTextureRecordSize = 264;
    constexpr std::size_t ModernTextureRecordSize = 528;
    constexpr std::size_t LegacySpellRecordSize = 96;
    constexpr std::size_t ModernSpellRecordSize = 104;
    constexpr std::size_t LegacyItemRecordSize = 140;
    constexpr std::size_t WYD748SpellCount = 104;
    constexpr std::size_t WYD748ServerNameCount = 11;
    constexpr std::size_t WYD748ServerNameWidth = 9;
    constexpr std::size_t WYD748ServerNameFileSize =
        WYD748ServerNameCount * WYD748ServerNameWidth +
        WYD748ServerNameCount * sizeof(std::int32_t);

    struct LegacySpellRecord
    {
        std::int32_t SkillPoint;
        std::int32_t TargetType;
        std::int32_t ManaSpent;
        std::int32_t Delay;
        std::int32_t Range;
        std::int32_t InstanceType;
        std::int32_t InstanceValue;
        std::int32_t TickType;
        std::int32_t TickValue;
        std::int32_t AffectType;
        std::int32_t AffectValue;
        std::int32_t AffectTime;
        char Act1[8];
        char Act2[8];
        std::int32_t InstanceAttribute;
        std::int32_t TickAttribute;
        std::int32_t Aggressive;
        std::int32_t MaxTarget;
        std::int32_t bParty;
        std::int32_t AffectResist;
        std::int32_t Passive;
        std::int32_t ForceDamage;
    };

    static_assert(sizeof(LegacySpellRecord) == LegacySpellRecordSize);

    struct LegacyStaticEffect
    {
        std::int16_t Effect;
        std::int16_t Value;
    };

    struct LegacyItemRecord
    {
        char Name[64];
        std::int16_t IndexMesh;
        std::int16_t IndexTexture;
        std::int16_t IndexVisualEffect;
        std::int16_t RequiredLevel;
        std::int16_t RequiredStrength;
        std::int16_t RequiredIntelligence;
        std::int16_t RequiredDexterity;
        std::int16_t RequiredConstitution;
        LegacyStaticEffect Effects[12];
        std::int32_t Price;
        std::int16_t Unique;
        std::uint16_t Position;
        std::int16_t Extra;
        std::int16_t Grade;
    };

    // These offsets are the on-disk 7.48 ABI proved from the historical client
    // and implemented here so project.exe consumes the legacy table directly.
    // In particular, Position is a WORD at 0x86; TMProject 7.59 inserted a
    // field there and widened Position, so raw fread would corrupt every row.
    static_assert(sizeof(LegacyItemRecord) == LegacyItemRecordSize);
    static_assert(offsetof(LegacyItemRecord, Effects) == 0x50);
    static_assert(offsetof(LegacyItemRecord, Price) == 0x80);
    static_assert(offsetof(LegacyItemRecord, Position) == 0x86);
    static_assert(offsetof(LegacyItemRecord, Grade) == 0x8A);
    static_assert(sizeof(LegacyStaticEffect) == 4);
    static_assert(sizeof(STRUCT_STATICEFFECT) == 8);
    static_assert(sizeof(STRUCT_ITEMLIST) == 204);

    bool IsTextureMode(const unsigned char value)
    {
        return value == 'N' || value == 'A' || value == 'a' || value == 'C';
    }

    bool ReadWholeFile(const char* path, std::vector<unsigned char>& bytes)
    {
        FILE* file = nullptr;
        if (fopen_s(&file, path, "rb") != 0 || file == nullptr)
            return false;

        if (fseek(file, 0, SEEK_END) != 0)
        {
            fclose(file);
            return false;
        }

        const long length = ftell(file);
        if (length < 0 || fseek(file, 0, SEEK_SET) != 0)
        {
            fclose(file);
            return false;
        }

        bytes.resize(static_cast<std::size_t>(length));
        const std::size_t read = bytes.empty() ? 0 : fread(bytes.data(), 1, bytes.size(), file);
        fclose(file);
        return read == bytes.size();
    }

    bool LooksLikeLegacyTextureTable(const std::vector<unsigned char>& bytes)
    {
        if (bytes.size() < LegacyTextureRecordSize || bytes.size() % LegacyTextureRecordSize != 0)
            return false;

        // In 7.48 alpha is byte 255. In the modern record it is byte 510.
        // Checking both offsets avoids confusing 512 legacy rows with 256
        // modern rows because both files are exactly 135168 bytes.
        const bool legacyMode = IsTextureMode(bytes[255]);
        const bool modernMode = bytes.size() > 510 && IsTextureMode(bytes[510]);
        if (legacyMode && !modernMode)
            return true;
        if (modernMode && !legacyMode)
            return false;
        if (bytes.size() % ModernTextureRecordSize != 0)
            return true;

        // An empty first row is legal. Check the first named row with
        // an explicit alpha mode in each format before picking a stride.
        const auto hasNamedRow = [&bytes](std::size_t stride, std::size_t alphaOffset)
        {
            for (std::size_t row = 0; row < bytes.size(); row += stride)
            {
                const auto* name = reinterpret_cast<const char*>(bytes.data() + row);
                const auto* end = static_cast<const char*>(std::memchr(name, '\0', 255));
                if (!end || end - name < 5 || !IsTextureMode(bytes[row + alphaOffset]))
                    continue;
                if (!_stricmp(end - 4, ".wys") || !_stricmp(end - 4, ".wyt"))
                    return true;
            }
            return false;
        };
        return hasNamedRow(LegacyTextureRecordSize, 255) &&
            !hasNamedRow(ModernTextureRecordSize, 510);
    }

    void ResetTextureRecord(stTextureListInfo& record)
    {
        memset(&record, 0, sizeof(record));
        record.cAlpha = 'N';
    }

    bool DecodeLegacyTextureTable(
        const std::vector<unsigned char>& bytes,
        stTextureListInfo* destination,
        const std::size_t destinationCount)
    {
        // Expand each compact 7.48 row instead of copying raw bytes into the
        // wider TMProject struct, whose second path field did not exist yet.
        const std::size_t sourceCount = bytes.size() / LegacyTextureRecordSize;
        if (sourceCount > destinationCount)
            return false;

        for (std::size_t index = 0; index < destinationCount; ++index)
            ResetTextureRecord(destination[index]);

        for (std::size_t index = 0; index < sourceCount; ++index)
        {
            const unsigned char* source = bytes.data() + index * LegacyTextureRecordSize;
            memcpy(destination[index].szFileName, source, sizeof(destination[index].szFileName));
            destination[index].szFileName[sizeof(destination[index].szFileName) - 1] = '\0';
            destination[index].cAlpha = static_cast<char>(source[255]);
        }

        return true;
    }

    bool DecodeModernTextureTable(
        const std::vector<unsigned char>& bytes,
        stTextureListInfo* destination,
        const std::size_t destinationCount)
    {
        // Decode named fields so compiler padding never becomes part of the
        // on-disk contract, even when the source is built with another toolset.
        if (bytes.empty() || bytes.size() % ModernTextureRecordSize != 0)
            return false;

        const std::size_t sourceCount = bytes.size() / ModernTextureRecordSize;
        if (sourceCount > destinationCount)
            return false;

        for (std::size_t index = 0; index < destinationCount; ++index)
            ResetTextureRecord(destination[index]);

        for (std::size_t index = 0; index < sourceCount; ++index)
        {
            const unsigned char* source = bytes.data() + index * ModernTextureRecordSize;
            memcpy(destination[index].szFileName, source, sizeof(destination[index].szFileName));
            memcpy(destination[index].szFilePart, source + 255, sizeof(destination[index].szFilePart));
            destination[index].szFileName[sizeof(destination[index].szFileName) - 1] = '\0';
            destination[index].szFilePart[sizeof(destination[index].szFilePart) - 1] = '\0';
            destination[index].cAlpha = static_cast<char>(source[510]);
            memcpy(&destination[index].dwLastUsedTime, source + 512, sizeof(unsigned int));
            memcpy(&destination[index].dwShowTime, source + 516, sizeof(unsigned int));
            memcpy(&destination[index].dwLastUsedTimeOld, source + 520, sizeof(unsigned int));
            memcpy(&destination[index].dwShowTimeOld, source + 524, sizeof(unsigned int));
        }

        return true;
    }

    void CopyLegacySpell(const LegacySpellRecord& source, STRUCT_SPELL& destination)
    {
        // The two trailing TMProject fields are intentionally zero: they do
        // not exist in SkillData 7.48 and must never inherit uninitialized data.
        destination = {};
        destination.SkillPoint = source.SkillPoint;
        destination.TargetType = source.TargetType;
        destination.ManaSpent = source.ManaSpent;
        destination.Delay = source.Delay;
        destination.Range = source.Range;
        destination.InstanceType = source.InstanceType;
        destination.InstanceValue = source.InstanceValue;
        destination.TickType = source.TickType;
        destination.TickValue = source.TickValue;
        destination.AffectType = source.AffectType;
        destination.AffectValue = source.AffectValue;
        destination.AffectTime = source.AffectTime;
        memcpy(destination.Act1, source.Act1, sizeof(destination.Act1));
        memcpy(destination.Act2, source.Act2, sizeof(destination.Act2));
        destination.InstanceAttribute = source.InstanceAttribute;
        destination.TickAttribute = source.TickAttribute;
        destination.Aggressive = source.Aggressive;
        destination.MaxTarget = source.MaxTarget;
        destination.bParty = source.bParty;
        destination.AffectResist = source.AffectResist;
        destination.Passive = source.Passive;
        destination.ForceDamage = source.ForceDamage;
    }

    void CopyLegacyItem(const LegacyItemRecord& source, STRUCT_ITEMLIST& destination)
    {
        // Fields introduced after 7.48 stay zero. Copying named members keeps
        // the richer runtime struct while preserving the compact file's ABI.
        destination = {};
        memcpy(destination.Name, source.Name, sizeof(source.Name));
        destination.Name[sizeof(destination.Name) - 1] = '\0';
        destination.nIndexMesh = source.IndexMesh;
        destination.nIndexTexture = source.IndexTexture;
        destination.nIndexVisualEffect = source.IndexVisualEffect;
        destination.nReqLvl = source.RequiredLevel;
        destination.nReqStr = source.RequiredStrength;
        destination.nReqInt = source.RequiredIntelligence;
        destination.nReqDex = source.RequiredDexterity;
        destination.nReqCon = source.RequiredConstitution;
        for (std::size_t i = 0; i < std::size(source.Effects); ++i)
        {
            destination.stEffect[i].sEffect = source.Effects[i].Effect;
            destination.stEffect[i].sValue = source.Effects[i].Value;
        }
        destination.nPrice = source.Price;
        destination.nUnique = source.Unique;
        // WYD-Go costume-slot extension: costumes equip in slot 12, not 13.
        destination.nPos = costume_slot::RemapPosition(source.IndexMesh, source.Position);
        destination.nExtra = source.Extra;
        destination.nGrade = source.Grade;
    }

    bool WalkRCRecords(const std::vector<unsigned char>& bytes, const bool legacyCaptions)
    {
        // Only controls understood by TMScene::ReadRCBin are accepted here.
        // Exact walking prevents a malformed modern RC from being mistaken for
        // the larger 7.48 inline-caption layout.
        std::size_t offset = 0;
        while (offset < bytes.size())
        {
            if (bytes.size() - offset < sizeof(std::int32_t))
                return false;

            std::int32_t controlType = 0;
            memcpy(&controlType, bytes.data() + offset, sizeof(controlType));
            offset += sizeof(controlType);

            std::size_t payloadSize = 0;
            switch (controlType)
            {
            case 1:  payloadSize = 40; break; // panel
            case 2:  payloadSize = legacyCaptions ? 164 : 40; break; // button
            case 3:  payloadSize = 32; break; // checkbox
            case 6:  payloadSize = 52; break; // list box
            case 10: payloadSize = 48; break; // progress bar
            case 12: payloadSize = legacyCaptions ? 176 : 52; break; // text
            case 13: payloadSize = 184; break; // editable text
            case 15: payloadSize = 28; break; // 3D object
            case 16: payloadSize = 40; break; // grid
            default: return false;
            }

            if (payloadSize > bytes.size() - offset)
                return false;
            offset += payloadSize;
        }

        return offset == bytes.size();
    }

}

std::string WYD748_TextPath(const char* path)
{
    static const auto language = client_language::Read(L"lang.txt");
    return client_language::Resolve(path, language);
}

void WYD748_LocalizeCaption(const char* scene, int type, int id, int parent, int texture,
    char* destination, std::size_t capacity)
{
    static const auto captions = [] {
        std::unordered_map<std::string, std::string> result;
        std::ifstream input(WYD748_TextPath("UI/captions.txt"), std::ios::binary);
        std::string line;
        while (std::getline(input, line)) {
            if (!line.empty() && line.back() == '\r') line.pop_back();
            const auto separator = line.find('\t');
            if (separator == std::string::npos || separator == 0 || separator > 180 ||
                line.size() - separator - 1 >= 128 || result.size() >= 10000 ||
                !result.emplace(line.substr(0, separator), line.substr(separator + 1)).second) {
                result.clear();
                break;
            }
        }
        return result;
    }();
    if (!scene || !destination || !capacity) return;
    std::string name = client_language::Normalize(scene);
    const auto separator = name.find_last_of('/');
    if (separator != std::string::npos) name.erase(0, separator + 1);
    const auto key = name + ':' + std::to_string(type) + ':' + std::to_string(id) + ':' +
        std::to_string(parent) + ':' + std::to_string(texture);
    const auto found = captions.find(key);
    if (found != captions.end() && found->second.size() < capacity) {
        std::memcpy(destination, found->second.c_str(), found->second.size() + 1);
    }
}

bool WYD748_LoadLocalizedItemListNames(const char* path, const char* canonicalPath,
    char* destination, std::size_t count, std::size_t stride, const char* itemNamesPath)
{
    std::vector<unsigned char> localized, canonical;
    if (!destination || !count || count > static_cast<std::size_t>(INT_MAX) / LegacyItemRecordSize ||
        stride < 64 || !ReadWholeFile(path, localized) ||
        !ReadWholeFile(canonicalPath, canonical) || localized.size() != canonical.size() ||
        localized.size() != count * LegacyItemRecordSize + 4)
        return false;
    std::int32_t storedChecksum = 0;
    const auto payloadSize = localized.size() - 4;
    std::memcpy(&storedChecksum, localized.data() + payloadSize, sizeof(storedChecksum));
    if (storedChecksum != BASE_GetSum(reinterpret_cast<char*>(localized.data()), static_cast<int>(payloadSize)))
        return false;
    for (std::size_t index = 0; index < count; ++index) {
        const std::size_t offset = index * LegacyItemRecordSize;
        if (std::memcmp(localized.data() + offset + 64, canonical.data() + offset + 64, LegacyItemRecordSize - 64))
            return false;
        bool terminated = false;
        for (std::size_t column = 0; column < 64; ++column)
            terminated = terminated || localized[offset + column] == 0x5A;
        if (!terminated) return false;
    }
    // A separately selected Itemname file must describe the very same catalog.
    // This also rejects a leftover PT name table when its PT catalog is missing.
    if (itemNamesPath) {
        std::vector<char> names(count * 64);
        if (!WYD748_LoadItemNames(itemNamesPath, names.data(), count, 64, 64))
            return false;
        for (std::size_t index = 0; index < count; ++index)
            for (std::size_t column = 0; column < 64; ++column)
                if (names[index * 64 + column] != static_cast<char>(localized[index * LegacyItemRecordSize + column] ^ 0x5A))
                    return false;
    }
    for (std::size_t index = 0; index < count; ++index)
        for (std::size_t column = 0; column < 64; ++column)
            destination[index * stride + column] = static_cast<char>(localized[index * LegacyItemRecordSize + column] ^ 0x5A);
    return true;
}

bool WYD748_InitializeAssetRoot()
{
    // An explicit root lets the freshly compiled executable consume client748
    // directly without copying or modifying the distributed WYD.exe.
    std::array<char, MAX_PATH> root{};
    const DWORD configuredLength = GetEnvironmentVariableA(
        "WYD_ASSET_ROOT", root.data(), static_cast<DWORD>(root.size()));

    if (configuredLength > 0 && configuredLength < root.size())
        return SetCurrentDirectoryA(root.data()) != FALSE;

    const DWORD moduleLength = GetModuleFileNameA(nullptr, root.data(), static_cast<DWORD>(root.size()));
    if (moduleLength == 0 || moduleLength >= root.size())
        return false;

    char* separator = strrchr(root.data(), '\\');
    if (separator == nullptr)
        return false;

    *separator = '\0';
    return SetCurrentDirectoryA(root.data()) != FALSE;
}

bool WYD748_LoadTextureList(
    const char* path,
    const char* legacyFallbackPath,
    stTextureListInfo* destination,
    const std::size_t destinationCount)
{
    // UITextureListN.bin is a newer name; the 7.48 package uses
    // UITextureList.bin and reaches it through the supplied fallback.
    if (path == nullptr || destination == nullptr || destinationCount == 0)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes))
    {
        if (legacyFallbackPath == nullptr || !ReadWholeFile(legacyFallbackPath, bytes))
            return false;
    }

    if (LooksLikeLegacyTextureTable(bytes))
        return DecodeLegacyTextureTable(bytes, destination, destinationCount);

    return DecodeModernTextureTable(bytes, destination, destinationCount);
}

bool WYD748_LoadSkillData(
    const char* path,
    STRUCT_SPELL* destination,
    const std::size_t destinationCount)
{
    // Reject unknown lengths rather than accepting a partial fread: shifted
    // skill rows would corrupt targeting, delays and visual effects together.
    if (path == nullptr || destination == nullptr || destinationCount == 0)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes))
        return false;

    static constexpr auto legacyPayloadSize = WYD748SpellCount * LegacySpellRecordSize;
    bool legacy = bytes.size() == legacyPayloadSize;
    if (bytes.size() == legacyPayloadSize + sizeof(std::uint32_t))
    {
        // This size also fits 96 modern rows and a stamp. Prefer the legacy
        // layout only when its two action records have stronger alignment.
        const auto alignedRows = [&bytes](std::size_t recordSize)
        {
            constexpr std::size_t unusedActionOffsets[]{49, 50, 52, 53, 54, 55, 57, 58, 60, 61, 62, 63};
            std::size_t aligned = 0;
            for (std::size_t row = 0; row < legacyPayloadSize; row += recordSize)
            {
                const auto zero = [&](std::size_t offset) { return bytes[row + offset] == 0x5A; };
                if (std::all_of(std::begin(unusedActionOffsets), std::end(unusedActionOffsets), zero))
                    ++aligned;
            }
            return aligned;
        };
        const auto legacyRows = alignedRows(LegacySpellRecordSize);
        const auto modernRows = alignedRows(ModernSpellRecordSize);
        const auto modernRowCount = legacyPayloadSize / ModernSpellRecordSize;
        legacy = legacyRows * 4 >= WYD748SpellCount * 3 && modernRows * 4 < modernRowCount * 3;
    }
    if (legacy)
    {
        if (destinationCount < WYD748SpellCount)
            return false;

        memset(destination, 0, sizeof(STRUCT_SPELL) * destinationCount);
        for (std::size_t index = 0; index < legacyPayloadSize; ++index)
            bytes[index] ^= 0x5A;

        for (std::size_t index = 0; index < WYD748SpellCount; ++index)
        {
            LegacySpellRecord source{};
            memcpy(&source, bytes.data() + index * LegacySpellRecordSize, sizeof(source));
            CopyLegacySpell(source, destination[index]);
        }
        return true;
    }

    // TMProject tables may include a four-byte checksum after 104-byte rows.
    std::size_t payloadSize = bytes.size();
    if (payloadSize >= 4 && (payloadSize - 4) % ModernSpellRecordSize == 0)
        payloadSize -= 4;

    if (payloadSize == 0 || payloadSize % ModernSpellRecordSize != 0)
        return false;

    const std::size_t sourceCount = payloadSize / ModernSpellRecordSize;
    if (sourceCount > destinationCount)
        return false;

    memset(destination, 0, sizeof(STRUCT_SPELL) * destinationCount);
    for (std::size_t index = 0; index < payloadSize; ++index)
        bytes[index] ^= 0x5A;

    // C-28: each modern row is copied whole into one runtime record.
    static_assert(sizeof(STRUCT_SPELL) == ModernSpellRecordSize,
        "Modern SkillData rows must match STRUCT_SPELL");
    for (std::size_t index = 0; index < sourceCount; ++index)
        memcpy(&destination[index], bytes.data() + index * ModernSpellRecordSize, sizeof(STRUCT_SPELL));

    return true;
}

bool WYD748_LoadResourceList(const char* path, ResourceDef* destination, std::size_t destinationCount)
{
    static_assert(sizeof(ResourceDef) == 52 && offsetof(ResourceDef, nNumber) == 48);
    if (path == nullptr || destination == nullptr || destinationCount == 0)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes) || bytes.empty() || bytes.size() % sizeof(ResourceDef) != 0)
        return false;

    const std::size_t sourceCount = bytes.size() / sizeof(ResourceDef);
    if (sourceCount > destinationCount)
        return false;

    for (std::size_t offset = 0; offset < bytes.size(); offset += sizeof(ResourceDef))
    {
        if (!std::memchr(bytes.data() + offset, '\0', sizeof(ResourceDef::szString)))
            return false;
    }

    std::memcpy(destination, bytes.data(), bytes.size());
    std::fill(destination + sourceCount, destination + destinationCount, ResourceDef{});
    return true;
}

bool WYD748_LoadItemList(
    const char* path,
    STRUCT_ITEMLIST* destination,
    const std::size_t destinationCount)
{
    // The shipped file is exactly 6500 compact rows plus a four-byte stamp.
    // The native 7.48 reader excludes the stamp from XOR decoding and does not
    // use it as a record, so accepting any other shape would reintroduce drift.
    if (path == nullptr || destination == nullptr || destinationCount == 0)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes))
        return false;

    const std::size_t payloadSize = destinationCount * LegacyItemRecordSize;
    if (bytes.size() != payloadSize + sizeof(std::uint32_t))
        return false;

    memset(destination, 0, sizeof(STRUCT_ITEMLIST) * destinationCount);
    for (std::size_t index = 0; index < payloadSize; ++index)
        bytes[index] ^= 0x5A;

    for (std::size_t index = 0; index < destinationCount; ++index)
    {
        LegacyItemRecord source{};
        memcpy(&source, bytes.data() + index * LegacyItemRecordSize, sizeof(source));
        CopyLegacyItem(source, destination[index]);
        // The distributed grade-E Repliction row reuses grade D's mesh.
        // Its permanent grade-E counterpart already uses the distinct mesh.
        if (index == 4020 && source.IndexMesh == 2837)
            destination[index].nIndexMesh = 2860;
    }

    legacy_d_weapon_visuals::Apply(destination, destinationCount);

    return true;
}

namespace
{
    STRUCT_STATICEFFECT* WideEffectSlot(STRUCT_ITEMLIST& item, const short effect)
    {
        for (auto& entry : item.stEffect)
            if (entry.sEffect == effect)
                return &entry;
        for (auto& entry : item.stEffect)
            if (entry.sEffect == 0)
                return &entry;
        return nullptr;
    }
}

bool WYD748_ApplyItemListWide(
    const char* text,
    const std::size_t size,
    STRUCT_ITEMLIST* destination,
    const std::size_t destinationCount)
{
    if (text == nullptr || destination == nullptr || destinationCount == 0)
        return false;

    struct Row { std::size_t index; short effect; int value; };
    std::vector<Row> rows;
    std::istringstream input(std::string(text, size));
    std::string line;
    while (std::getline(input, line))
    {
        if (!line.empty() && line.back() == '\r')
            line.pop_back();
        const auto first = line.find_first_not_of(" \t");
        if (first == std::string::npos || line[first] == '#')
            continue;
        long long index = 0, effect = 0, value = 0;
        char tail = 0;
        if (sscanf_s(line.c_str(), " %lld , %lld , %lld %c", &index, &effect, &value, &tail, 1u) != 3 ||
            index <= 0 || static_cast<unsigned long long>(index) >= destinationCount ||
            effect <= 0 || effect > SHRT_MAX || value < INT_MIN || value > INT_MAX)
            return false;
        rows.push_back({ static_cast<std::size_t>(index), static_cast<short>(effect), static_cast<int>(value) });
    }

    // Check every row before changing the catalog so a bad file is atomic.
    // Rows apply in order, so a later row may fill a slot an earlier one took.
    std::vector<STRUCT_ITEMLIST> preview;
    preview.reserve(rows.size());
    for (const Row& row : rows)
    {
        STRUCT_ITEMLIST* item = nullptr;
        for (std::size_t i = 0; i < preview.size(); ++i)
            if (rows[i].index == row.index)
                item = &preview[i];
        preview.push_back(item ? *item : destination[row.index]);
        STRUCT_STATICEFFECT* slot = WideEffectSlot(preview.back(), row.effect);
        if (slot == nullptr)
            return false;
        slot->sEffect = row.effect;
        slot->sValue = row.value;
    }
    for (std::size_t i = 0; i < rows.size(); ++i)
        destination[rows[i].index] = preview[i];
    return true;
}

bool WYD748_LoadItemListWide(
    const char* path,
    STRUCT_ITEMLIST* destination,
    const std::size_t destinationCount)
{
    if (path == nullptr)
        return false;
    std::ifstream file(path, std::ios::binary);
    if (!file)
        return false;
    const std::string text((std::istreambuf_iterator<char>(file)), std::istreambuf_iterator<char>());
    return WYD748_ApplyItemListWide(text.data(), text.size(), destination, destinationCount);
}

bool WYD748_LoadMessageStrings(
    const char* path,
    char* destination,
    const std::size_t destinationCount,
    const std::size_t stringWidth)
{
    // 7.48 stores only the rows it knows (440 in the current corpus), while
    // TMProject reserves 2000. Preserve indices and leave newer rows empty.
    if (path == nullptr || destination == nullptr || destinationCount == 0 || stringWidth == 0)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes) || bytes.size() < sizeof(std::int32_t))
        return false;

    const std::size_t payloadSize = bytes.size() - sizeof(std::int32_t);
    if (payloadSize == 0 || payloadSize % stringWidth != 0)
        return false;

    const std::size_t sourceCount = payloadSize / stringWidth;
    if (sourceCount > destinationCount)
        return false;

    std::int32_t storedChecksum = 0;
    memcpy(&storedChecksum, bytes.data() + payloadSize, sizeof(storedChecksum));
    if (storedChecksum != BASE_GetSum(reinterpret_cast<char*>(bytes.data()), static_cast<int>(payloadSize)))
        return false;

    memset(destination, 0, destinationCount * stringWidth);
    for (std::size_t index = 0; index < payloadSize; ++index)
        destination[index] = static_cast<char>(bytes[index] ^ 0x5A);

    return true;
}

bool WYD748_LoadCharacterSamples(
    const char* path,
    WYD748CharacterSample* destination,
    const std::size_t destinationCount)
{
    if (path == nullptr || destination == nullptr || destinationCount < 4)
        return false;

    std::ifstream input(path);
    if (!input)
        return false;

    std::array<WYD748CharacterSample, 4> samples{};
    std::string line;
    for (auto& sample : samples)
    {
        if (!std::getline(input, line))
            return false;

        std::istringstream row(line);
        int* fields[] = { &sample.face, &sample.helm, &sample.body,
            &sample.mantle, &sample.right, &sample.left, &sample.refinement };
        for (std::size_t index = 0; index < std::size(fields); ++index)
        {
            if (!(row >> *fields[index]))
                return false;
            if (index + 1 < std::size(fields))
            {
                row >> std::ws;
                if (row.get() != ',')
                    return false;
            }
        }
        row >> std::ws;
        if (!row.eof())
            return false;

        for (std::size_t index = 0; index + 1 < std::size(fields); ++index)
        {
            if (*fields[index] < 0 || *fields[index] >= MAX_ITEMLIST)
                return false;
        }
        if (sample.refinement < 0 || sample.refinement > 255)
            return false;
    }

    while (std::getline(input, line))
    {
        if (line.find_first_not_of(" \t\r\n") != std::string::npos)
            return false;
    }
    if (input.bad())
        return false;

    std::copy(samples.begin(), samples.end(), destination);
    return true;
}

bool WYD748_LoadEffectStrings(
    const char* path,
    char* destination,
    const std::size_t destinationCount,
    const std::size_t stringWidth,
    const std::size_t firstIndex)
{
    if (path == nullptr || destination == nullptr || stringWidth < 2 ||
        firstIndex >= destinationCount)
        return false;

    std::ifstream input(path);
    if (!input)
        return false;

    std::vector<std::string> names;
    std::string name;
    while (input >> name)
    {
        if (name.size() >= stringWidth || names.size() >= destinationCount - firstIndex)
            return false;
        names.push_back(name);
    }
    if (input.bad() || names.empty())
        return false;

    memset(destination, 0, destinationCount * stringWidth);
    for (std::size_t index = 0; index < names.size(); ++index)
        memcpy(destination + (firstIndex + index) * stringWidth,
            names[index].c_str(), names[index].size());
    return true;
}

bool WYD748_LoadUIStrings(
    const char* path,
    char* destination,
    const std::size_t destinationCount,
    const std::size_t stringWidth)
{
    if (path == nullptr || destination == nullptr || destinationCount < 2 ||
        stringWidth < 2 || destinationCount > SIZE_MAX / stringWidth)
        return false;

    std::ifstream input(path);
    if (!input)
        return false;

    std::vector<std::pair<std::size_t, std::string>> rows;
    std::vector<bool> seen(destinationCount, false);
    std::string line;
    while (std::getline(input, line))
    {
        if (line.find_first_not_of(" \t\r") == std::string::npos)
            continue;

        std::istringstream row(line);
        std::size_t index = 0;
        if (!(row >> index) || index == 0 || index >= destinationCount || seen[index])
            return false;

        std::string value;
        std::getline(row >> std::ws, value);
        const auto last = value.find_last_not_of(" \t\r");
        if (last == std::string::npos)
            return false;
        value.erase(last + 1);
        if (value.size() >= stringWidth)
            return false;

        seen[index] = true;
        rows.emplace_back(index, value);
    }
    if (input.bad() || rows.empty())
        return false;

    memset(destination, 0, destinationCount * stringWidth);
    for (const auto& [index, value] : rows)
        memcpy(destination + index * stringWidth, value.data(), value.size());
    return true;
}

bool WYD748_LoadItemNames(
    const char* path,
    char* destination,
    const std::size_t destinationCount,
    const std::size_t destinationStride,
    const std::size_t nameWidth)
{
    constexpr std::size_t diskNameWidth = 64;
    constexpr std::size_t diskRecordWidth = sizeof(std::int32_t) + diskNameWidth;
    if (path == nullptr || destination == nullptr || destinationCount == 0 ||
        nameWidth != diskNameWidth || destinationStride < nameWidth ||
        destinationCount > SIZE_MAX / destinationStride)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes) || bytes.empty() ||
        bytes.size() % diskRecordWidth != 0 ||
        bytes.size() / diskRecordWidth > destinationCount)
        return false;

    std::vector<std::pair<std::size_t, std::string>> names;
    std::vector<bool> seen(destinationCount, false);
    for (std::size_t offset = 0; offset < bytes.size(); offset += diskRecordWidth)
    {
        std::int32_t index = -1;
        memcpy(&index, bytes.data() + offset, sizeof(index));
        if (index == -1)
            continue;
        if (index < 0 || static_cast<std::size_t>(index) >= destinationCount || seen[index])
            return false;

        char name[diskNameWidth]{};
        for (std::size_t position = 0; position < diskNameWidth; ++position)
        {
            const auto encoded = bytes[offset + sizeof(index) + position];
            name[position] = static_cast<char>(position < 62
                ? static_cast<unsigned char>(encoded - position) : encoded);
        }
        const auto end = std::find(name, name + 62, '\0');
        names.emplace_back(static_cast<std::size_t>(index),
            std::string(name, static_cast<std::size_t>(end - name)));
        seen[index] = true;
    }

    for (const auto& [index, name] : names)
    {
        char* target = destination + index * destinationStride;
        memset(target, 0, nameWidth);
        memcpy(target, name.data(), name.size());
    }
    return true;
}

bool WYD748_LoadServerNameList(
    const char* path,
    char (*names)[16],
    const std::size_t nameCount,
    int* groupOrder,
    const std::size_t groupOrderCount)
{
    // sn.bin is 11 compact nine-byte names followed by 11 little-endian
    // group-order values. Rejecting every other size avoids treating the file
    // as the line-oriented format used by newer TMProject clients.
    if (path == nullptr || names == nullptr || groupOrder == nullptr ||
        nameCount < WYD748ServerNameCount || groupOrderCount < WYD748ServerNameCount)
    {
        return false;
    }

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes) || bytes.size() != WYD748ServerNameFileSize)
        return false;

    const std::size_t orderOffset = WYD748ServerNameCount * WYD748ServerNameWidth;
    std::array<std::int32_t, WYD748ServerNameCount> decodedOrder{};
    for (std::size_t index = 0; index < WYD748ServerNameCount; ++index)
    {
        memcpy(&decodedOrder[index], bytes.data() + orderOffset + index * sizeof(std::int32_t), sizeof(std::int32_t));
        if (decodedOrder[index] < 0 || decodedOrder[index] >= static_cast<std::int32_t>(WYD748ServerNameCount))
            return false;
    }

    memset(names, 0, nameCount * 16);
    memset(groupOrder, 0, groupOrderCount * sizeof(int));
    for (std::size_t index = 0; index < WYD748ServerNameCount; ++index)
    {
        memcpy(names[index], bytes.data() + index * WYD748ServerNameWidth, WYD748ServerNameWidth);
        names[index][15] = '\0';
        groupOrder[index] = decodedOrder[index];
    }

    return true;
}

bool WYD748_LoadClientConfig(
    const char* path,
    int* version,
    short* values,
    const std::size_t valueCount)
{
    // The original 7.48 launcher writes one named value per line. Requiring
    // every key exactly once prevents a partial or foreign config variant from
    // silently selecting a different resolution, UI mode or input contract.
    static constexpr const char* keys[] = {
        "VERSION",
        "RES",
        "ANIMATION",
        "SOUND",
        "MUSIC",
        "SERVER",
        "BRIGHT",
        "CURSOR",
        "DEMO",
        "WINDOW",
        "CLASSIC",
        "CAMERAROTATE",
        "DXT",
        "KEYTYPE",
        "CAMERAVIEW",
    };

    if (path == nullptr || version == nullptr || values == nullptr ||
        valueCount < _countof(keys) - 1)
    {
        return false;
    }

    FILE* file = nullptr;
    if (fopen_s(&file, path, "rt") != 0 || file == nullptr)
        return false;

    std::array<int, _countof(keys)> parsedValues{};
    std::array<bool, _countof(keys)> seen{};
    char line[128]{};
    bool valid = true;
    while (fgets(line, static_cast<int>(sizeof(line)), file) != nullptr)
    {
        char key[32]{};
        int value = 0;
        if (sscanf_s(line, " [%31[^]]] %d", key, static_cast<unsigned int>(_countof(key)), &value) != 2)
        {
            // Blank lines are harmless, but any other syntax means this is
            // not the 7.48 config schema and must fall back as a whole.
            if (strspn(line, " \t\r\n") != strlen(line))
                valid = false;
            continue;
        }

        std::size_t keyIndex = _countof(keys);
        for (std::size_t index = 0; index < _countof(keys); ++index)
        {
            if (strcmp(key, keys[index]) == 0)
            {
                keyIndex = index;
                break;
            }
        }

        // The launcher stores VERSION as an int (release line 7.48 starts at
        // 48001); every other key keeps the native short range.
        const bool inRange = keyIndex == 0 ? value > 0 : value >= SHRT_MIN && value <= SHRT_MAX;
        if (keyIndex == _countof(keys) || seen[keyIndex] || !inRange)
        {
            valid = false;
            continue;
        }

        parsedValues[keyIndex] = value;
        seen[keyIndex] = true;
    }
    fclose(file);

    // The native 7.47/7.48 launcher (WYDLauncher.exe, FUN_00402160) rewrites
    // config.txt with every key except CAMERAVIEW. A missing CAMERAVIEW keeps
    // the caller's default; any other missing key still rejects the file.
    constexpr std::size_t optionalKey = _countof(keys) - 1;
    for (std::size_t index = 0; index < _countof(keys); ++index)
        valid = valid && (seen[index] || index == optionalKey);
    if (!valid)
        return false;

    *version = parsedValues[0];
    for (std::size_t index = 0; index < valueCount && index + 1 < _countof(keys); ++index)
    {
        if (seen[index + 1])
            values[index] = static_cast<short>(parsedValues[index + 1]);
    }
    return true;
}

bool WYD748_IsLegacyRCFile(const char* path)
{
    // A legacy file must walk exactly with inline caption sizes and must not
    // also be a valid modern walk. This keeps all newer scene files on their
    // original parser while enabling the exclusive 7.48 server-selection UI.
    if (path == nullptr)
        return false;

    std::vector<unsigned char> bytes;
    if (!ReadWholeFile(path, bytes) || bytes.empty())
        return false;

    return WalkRCRecords(bytes, true) && !WalkRCRecords(bytes, false);
}

unsigned int WYD748_TranslateControlID(const unsigned int controlID)
{
    // The 7.48 server-selection RC files keep their original IDs, while the
    // imported TMProject scene addresses the same controls through newer IDs. The
    // explicit table preserves event and parent relationships without editing
    // the user's UI binary or guessing from record order at runtime.
    struct ControlIDTranslation
    {
        unsigned int legacy;
        unsigned int modern;
    };

    static constexpr ControlIDTranslation translations[] = {
        { 4622, 65537 }, // server selection panel
        { 4620, 65538 }, // confirm server
        { 5637, 65539 }, // leave server selection
        { 5635, 65540 }, // server title
        { 5636, 65541 }, // channel title
        { 4618, 65542 }, // server group list
        { 4619, 65543 }, // channel list
        { 4608, 65870 }, // login panel
        { 5121, 65871 }, // account edit
        { 5122, 65872 }, // password edit
        { 4609, 65873 }, // login button
        { 4611, 65874 }, // quit button
        { 4610, 65875 }, // create-account button
        { 5632, 65876 }, // login caption
        { 5633, 65877 }, // account caption
        { 5634, 65878 }, // password caption

        // WYD 7.48 FieldScene2.bin keeps the original Main Menu and panel
        // button IDs. Translate the whole gameplay family at this single ABI
        // boundary so the newer source handlers remain the only place that
        // builds packets or changes UI state.
        { 293, 65790 }, // Character
        { 294, 65791 }, // Inventory/equipment
        { 295, 65792 }, // Skills
        { 297, 65799 }, // Party
        { 304, 65796 }, // System
        { 313, 65794 }, // Auto trade
        { 314, 65795 }, // Helper
        { 315, 65793 }, // Quest log
        { 368, 65562 }, // Inventory close

		// The native text prompt is shared by auto-trade and coin operations.
		// Ghidra FUN_004110f5/FUN_00447594 prove the panel and child controls
		// are the 7.48 equivalents used to select an AutoTrade item and its price.
		{ 626, 65885 }, // Input panel
		{ 627, 65889 }, // Input edit
		{ 628, 65886 }, // Input confirm
		{ 629, 65887 }, // Input cancel
		{ 630, 65888 }, // Input caption
        { 533, 65769 }, // Character close
        { 1913, 65568 }, // Skill close

        // Legacy score '+' buttons use different IDs. Mapping the complete
        // family here routes them through the existing MSG_ApplyBonus handlers
        // and keeps the server authoritative for every allocated point.
        { 1073, 65716 }, // STR
        { 1076, 65719 }, // INT
        { 1079, 65722 }, // DEX
        { 1088, 65725 }, // CON
        { 1139, 65754 }, // weapon mastery
        { 1142, 65757 }, // class mastery 1
        { 1145, 65760 }, // class mastery 2
        { 1154, 65763 }, // class mastery 3
    };

    for (const ControlIDTranslation& translation : translations)
    {
        if (controlID == translation.legacy)
            return translation.modern;
    }

    return controlID;
}
