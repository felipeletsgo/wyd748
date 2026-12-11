#pragma once

#include <cstddef>
#include <cstdio>
#include <string>

// Resolves only approved text resources. Missing PT text falls back to EN,
// then the shared legacy resource. Language is fixed for this game process.
std::string WYD748_TextPath(const char* path);
void WYD748_LocalizeCaption(const char* scene, int type, int id, int parent, int texture,
    char* destination, std::size_t capacity);

// Copies names only after every non-name byte matches the shared catalog.
bool WYD748_LoadLocalizedItemListNames(const char* path, const char* canonicalPath,
    char* destination, std::size_t count, std::size_t stride, const char* itemNamesPath = nullptr);

struct stTextureListInfo;
struct STRUCT_SPELL;
struct STRUCT_ITEMLIST;
struct ResourceDef;

struct WYD748CharacterSample
{
    int face;
    int helm;
    int body;
    int mantle;
    int right;
    int left;
    int refinement;
};

// Reads the complete 1024 x 1024 attribute grid before publishing it. The
// 7.48 file's trailing four bytes are intentionally outside the grid.
bool WYD748_ReadAttributeMap(
    std::FILE* file,
    char* destination,
    std::size_t destinationSize);

// Loads whitespace-delimited effect names without overflowing the legacy
// fixed-width tables. A malformed file never publishes a partial table.
bool WYD748_LoadEffectStrings(
    const char* path,
    char* destination,
    std::size_t destinationCount,
    std::size_t stringWidth,
    std::size_t firstIndex);

// Reads indexed UI labels, including embedded spaces, into the fixed-width
// table. Invalid indexes or labels leave the destination unchanged.
bool WYD748_LoadUIStrings(
    const char* path,
    char* destination,
    std::size_t destinationCount,
    std::size_t stringWidth);

// Overlays decoded 7.48 Itemname.bin labels onto item definitions. A malformed
// file leaves every name and all non-name fields unchanged.
bool WYD748_LoadItemNames(
    const char* path,
    char* destination,
    std::size_t destinationCount,
    std::size_t destinationStride,
    std::size_t nameWidth);

// Validates all four selection-preview rows before exposing any item indexes.
bool WYD748_LoadCharacterSamples(
    const char* path,
    WYD748CharacterSample* destination,
    std::size_t destinationCount);

// Selects the asset directory before any relative client file is opened.
// WYD_ASSET_ROOT takes precedence; otherwise the executable directory is used.
bool WYD748_InitializeAssetRoot();

// Loads both the legacy 7.48 texture table (264-byte records) and the newer
// TMProject table (528-byte records) into the modern in-memory representation.
bool WYD748_LoadTextureList(
    const char* path,
    const char* legacyFallbackPath,
    stTextureListInfo* destination,
    std::size_t destinationCount);

// Translates the 104 x 96-byte 7.48 SkillData table into TMProject's larger
// spell table. Modern 104-byte records remain supported as well.
bool WYD748_LoadSkillData(
    const char* path,
    STRUCT_SPELL* destination,
    std::size_t destinationCount);

// Load complete UI resource rows and clear any unused destination entries.
bool WYD748_LoadResourceList(const char* path, ResourceDef* destination, std::size_t destinationCount);

// Expands the compact 140-byte ItemList rows used by 7.48 into TMProject's
// wider in-memory item definition without allowing record boundaries to drift.
bool WYD748_LoadItemList(
    const char* path,
    STRUCT_ITEMLIST* destination,
    std::size_t destinationCount);

// WYD-Go extension: applies "index,effect,value" rows from ItemListWide.csv
// over the loaded catalog so values beyond the 16-bit 7.48 field match the
// server catalog. A matching effect is replaced, otherwise the first empty
// slot is used. A missing file applies nothing; a malformed one applies
// nothing and returns false.
bool WYD748_ApplyItemListWide(
    const char* text,
    std::size_t size,
    STRUCT_ITEMLIST* destination,
    std::size_t destinationCount);

bool WYD748_LoadItemListWide(
    const char* path,
    STRUCT_ITEMLIST* destination,
    std::size_t destinationCount);

// Loads the variable-length 7.48 string table into TMProject's 2000-row
// buffer without treating missing newer rows as a malformed partial read.
bool WYD748_LoadMessageStrings(
    const char* path,
    char* destination,
    std::size_t destinationCount,
    std::size_t stringWidth);

// Reads the fixed 143-byte server-name table used by WYD 7.48. The source
// TMProject expects a text file, so this adapter preserves the original binary
// names and their group-order integers without rewriting sn.bin.
bool WYD748_LoadServerNameList(
    const char* path,
    char (*names)[16],
    std::size_t nameCount,
    int* groupOrder,
    std::size_t groupOrderCount);

// Loads the bracketed text configuration shipped with the 7.48 client into
// TMProject's 14-value runtime contract without changing config.txt on disk.
// VERSION is the launcher's int patch counter (7.48.001 is 48001), not a short.
bool WYD748_LoadClientConfig(
    const char* path,
    int* version,
    short* values,
    std::size_t valueCount);

// Distinguishes legacy RC records with inline captions from modern records
// that contain UIString indexes. Detection is structural and never relies on
// a filename, allowing the original 7.48 UI binaries to remain untouched.
bool WYD748_IsLegacyRCFile(const char* path);

// Converts semantic control IDs from the 7.48 RC files to the IDs referenced
// by the newer scene source. IDs outside the verified mapping are unchanged.
unsigned int WYD748_TranslateControlID(unsigned int controlID);
