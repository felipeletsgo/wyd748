#pragma once

#include "D3D11Offscreen.h"
#include "../internal/core/ResourceControl.h"
#include "../internal/render/d3d11/TexturedDraw11.h"
#include "../internal/render/mesh/SkinMeshLoad.h"
#include "../internal/render/resources/UITextureSetList.h"
#include "../internal/render/world/terrain/TerrainTextureCoordinates.h"
#include "../internal/render/world/terrain/TerrainTileMapReader.h"
#include "../internal/ui/UIBinary.h"

#include <algorithm>
#include <filesystem>
#include <fstream>
#include <map>
#include <memory>

namespace field_scene_test {
using namespace DirectX;
using render_test::Check;
using textured_draw11::SkinPalette;
using textured_draw11::Vertex;
namespace fs = std::filesystem;
inline constexpr UINT Width = 800;
inline constexpr UINT Height = 600;
inline constexpr float ClearColor[] = {19 / 255.f, 39 / 255.f, 49 / 255.f, 1};

inline std::ifstream Open(const fs::path& path)
{
    std::ifstream file(path, std::ios::binary);
    if (!file) throw std::runtime_error("Open " + path.string());
    return file;
}

template<class T>
void Read(std::istream& file, T* data, size_t count)
{
    Check(static_cast<bool>(file.read(reinterpret_cast<char*>(data), count * sizeof(T))),
        "Truncated 7.48 resource");
}

template<class T>
T ReadAt(const std::uint8_t* bytes)
{
    T value;
    std::memcpy(&value, bytes, sizeof(value));
    return value;
}

inline fs::path TexturePath(std::ifstream& list, size_t stride, int index)
{
    Check(index >= 0, "Negative texture ID");
    list.seekg(static_cast<std::streamoff>(stride) * index);
    char path[256]{};
    Read(list, path, sizeof(path) - 1);
    Check(path[0] != 0, "Empty texture slot");
    return path;
}

struct Geometry {
    std::vector<Vertex> vertices;
    std::vector<std::uint16_t> indices;

    void Quad(const std::array<Vertex, 4>& quad)
    {
        const auto start = static_cast<unsigned>(vertices.size());
        Check(start + quad.size() <= UINT16_MAX + 1U, "Field batch exceeds index range");
        vertices.insert(vertices.end(), quad.begin(), quad.end());
        for (const unsigned corner : {0, 1, 2, 2, 1, 3})
            indices.push_back(static_cast<std::uint16_t>(start + corner));
    }
};

struct Terrain : Geometry {
    fs::path base, overlay;
};

inline std::vector<Terrain> LoadTerrain(const fs::path& root)
{
    FILE* raw = nullptr;
    Check(_wfopen_s(&raw, (root / "Env/Field0101.trn").c_str(), L"rb") == 0, "Open Field0101.trn");
    std::unique_ptr<FILE, decltype(&std::fclose)> file(raw, std::fclose);
    FileTileInfo tiles[4096]{};
    char name[256]{};
    int mapX = 0, mapY = 0;
    Check(ReadTerrainTileMapRecord(file.get(), name, mapX, mapY, tiles) &&
        TerrainTileCoordinatesInRange(tiles), "Read Field0101 terrain");

    auto list = Open(root / "Env/EnvTextureList3.bin");
    std::map<std::pair<int, int>, Terrain> batches;
    constexpr int Center = 28;
    constexpr int Radius = 12;
    for (int z = Center - Radius; z < Center + Radius; ++z) {
        for (int x = Center - Radius; x < Center + Radius; ++x) {
            const auto& tile = tiles[x + z * 64];
            const auto front = TerrainFrontTextureBase + tile.wTileIndex;
            const auto back = TerrainBackTextureBase + tile.wBackTileIndex;
            Check(front < TerrainBackTextureBase && back < 2048, "Field terrain texture index");
            auto& batch = batches[{front, back}];
            if (batch.vertices.empty()) {
                batch.base = TexturePath(list, 528, front);
                batch.overlay = TexturePath(list, 528, back);
            }
            const auto& uv = terrain_texture_coordinates::Front[static_cast<unsigned char>(tile.byTileCoord)];
            const auto& overlayUv = terrain_texture_coordinates::Back[static_cast<unsigned char>(tile.byBackTileCoord)];
            std::array<Vertex, 4> quad{};
            for (int i = 0; i < 4; ++i) {
                const int vx = x + i / 2;
                const int vz = z + i % 2;
                const auto& corner = tiles[vx + vz * 64];
                quad[i].position = {2.f * (vx - Center), .1f * corner.cHeight, 2.f * (vz - Center)};
                quad[i].uv = XMFLOAT2(uv[i]);
                quad[i].overlayUv = XMFLOAT2(overlayUv[i]);
                quad[i].color = corner.dwColor | 0xff000000u;
            }
            batch.Quad(quad);
        }
    }
    Check(batches.size() > 1, "Expected multiple terrain textures");
    std::vector<Terrain> terrain;
    for (auto& entry : batches) terrain.push_back(std::move(entry.second));
    return terrain;
}

struct Animation {
    struct Bone { std::uint32_t parent, id; };
    std::vector<Bone> bones;
    std::vector<XMFLOAT4X4> locals;
    std::uint32_t ticks = 0;

    explicit Animation(const fs::path& root)
    {
        auto clip = Open(root / "mesh/ch010126.ani");
        std::uint32_t count = 0;
        Read(clip, &ticks, 1);
        Read(clip, &count, 1);
        Check(ticks == 16 && count == 47, "Unexpected ch010126.ani dimensions");
        locals.resize(ticks * count);
        Read(clip, locals.data(), locals.size());
        auto hierarchy = Open(root / "mesh/ch01.bon");
        bones.resize(count);
        Read(hierarchy, bones.data(), bones.size());
        std::vector<bool> visited(count);
        for (const auto bone : bones) {
            Check(bone.id < count && !visited[bone.id] &&
                (bone.parent == UINT32_MAX || (bone.parent < count && visited[bone.parent])),
                "Invalid ch01.bon hierarchy");
            visited[bone.id] = true;
        }
    }

    std::vector<XMFLOAT4X4> Pose(unsigned tick) const
    {
        Check(tick < ticks, "Animation tick out of range");
        std::vector<XMFLOAT4X4> global(bones.size());
        for (const auto bone : bones) {
            const auto local = XMLoadFloat4x4(&locals[tick * bones.size() + bone.id]);
            const auto parent = bone.parent == UINT32_MAX ? XMMatrixIdentity()
                : XMLoadFloat4x4(&global[bone.parent]);
            XMStoreFloat4x4(&global[bone.id], local * parent);
        }
        return global;
    }
};

struct Part : Geometry {
    skin_mesh_load::Header header{};
    fs::path texture;
    SkinPalette inverseBind{};
    std::array<std::uint32_t, SkinPalette{}.size()> boneIds{};

    Part(const fs::path& root, unsigned number) : Part(root, "mesh/ch010" + std::to_string(number) + "01") {}

    Part(const fs::path& root, const std::string& stem)
    {
        texture = stem + ".wys";
        const auto path = root / (stem + ".msh");
        auto file = Open(path);
        Read(file, &header, 1);
        skin_mesh_load::Payload payload;
        Check(header.palette && skin_mesh_load::ShaderCompatible(header) &&
            skin_mesh_load::Plan(header, fs::file_size(path), inverseBind.size(), payload),
            "Invalid character mesh");
        Read(file, inverseBind.data(), header.palette);
        Read(file, boneIds.data(), header.palette);
        std::vector<std::uint8_t> packedVertices(payload.vertices);
        indices.resize(header.indices);
        Read(file, packedVertices.data(), packedVertices.size());
        Read(file, indices.data(), indices.size());
        Check(skin_mesh_load::Indices(indices.data(), header), "Invalid character indices");

        vertices.resize(header.vertices);
        for (size_t i = 0; i < vertices.size(); ++i) {
            auto& vertex = vertices[i];
            const auto* bytes = packedVertices.data() + i * header.stride;
            std::array<float, 12> source{};
            std::memcpy(source.data(), bytes, header.stride);
            skin_mesh_load::Vertex decoded;
            Check(skin_mesh_load::DecodeVertex(source.data(), header.influences, header.palette, decoded),
                "Decode the shipped skin vertex through the candidate loader");
            vertex.position = XMFLOAT3(decoded.position);
            vertex.normal = XMFLOAT3(decoded.normal);
            vertex.uv = XMFLOAT2(decoded.uv);
            vertex.bones = decoded.bones;
            vertex.weights = XMFLOAT4(decoded.weights);
        }
    }

    SkinPalette Palette(const std::vector<XMFLOAT4X4>& pose) const
    {
        SkinPalette result{};
        for (unsigned i = 0; i < header.palette; ++i) {
            Check(boneIds[i] < pose.size(), "Mesh bone ID outside its skeleton");
            XMStoreFloat4x4(&result[i], XMLoadFloat4x4(&inverseBind[i]) * XMLoadFloat4x4(&pose[boneIds[i]]));
        }
        return result;
    }
};

struct Sprite {
    fs::path texture;
    RECT source{};
    float x, y, width, height;
};

inline std::vector<Sprite> LoadHud(const fs::path& root)
{
    auto atlas = Open(root / "UI/UITextureList.bin");
    auto settings = Open(root / "UI/UITextureSetList.txt");
    const std::string text{std::istreambuf_iterator<char>(settings), {}};
    ui_texture_set::Report report;
    const auto sets = ui_texture_set::Parse(text, 600, report);
    auto layout = Open(root / "UI/FieldScene2.bin");
    std::map<int, BinPanel> panels;
    std::map<int, BinProgress> bars;
    for (int type = 0; layout.read(reinterpret_cast<char*>(&type), sizeof(type));) {
        const auto size = RCRecordSize(type, false);
        Check(size, "Unknown FieldScene2 control");
        if (type == 1) {
            BinPanel panel{};
            Read(layout, &panel, 1);
            panels.emplace(panel.nID, panel);
        } else if (type == 10) {
            BinProgress bar{};
            Read(layout, &bar, 1);
            bars.emplace(bar.nID, bar);
        } else {
            layout.ignore(size);
        }
    }
    const auto frame = [&](int set, size_t index) -> const ControlTextureCoord& {
        const auto record = std::find_if(sets.begin(), sets.end(), [=](const auto& item) { return item.setIndex == set; });
        Check(record != sets.end() && index < record->coords.size(), "Missing HUD atlas entry");
        return record->coords[index];
    };
    const auto sprite = [&](const ControlTextureCoord& coord, float x, float y, float w, float h) -> Sprite {
        return {TexturePath(atlas, 264, coord.nTextureIndex),
            {coord.nStartX, coord.nStartY, coord.nStartX + coord.nWidth, coord.nStartY + coord.nHeight},
            x, y, w, h};
    };
    const auto panelSprite = [&](int id) {
        const auto& panel = panels.at(id);
        const auto& parent = panels.at(panel.nParentID);
        return sprite(frame(panel.nTextureSetIndex, 0), static_cast<float>(parent.nStartX + panel.nStartX),
            static_cast<float>(parent.nStartY + panel.nStartY), static_cast<float>(panel.nWidth), static_cast<float>(panel.nHeight));
    };
    std::vector<Sprite> hud;
    hud.push_back(panelSprite(TMP_MAIN_INFO2_BG));
    hud.push_back(panelSprite(TMP_MAIN_INFO2_XY));
    hud.push_back(panelSprite(TMP_MAIN_INFO1_BG));
    for (const int id : {TMP_HP_PROGRESS, TMP_MP_PROGRESS}) {
        const auto& bar = bars.at(id);
        const auto& parent = panels.at(bar.nParentID);
        const auto x = static_cast<float>(parent.nStartX + bar.nStartX);
        const auto y = static_cast<float>(parent.nStartY + bar.nStartY);
        const auto width = static_cast<float>(bar.nWidth);
        const auto height = static_cast<float>(bar.nHeight);
        const float fill = static_cast<float>(bar.nCurrent) / bar.nMaxValue;
        Check(fill > 0 && fill <= 1 && (bar.nStyle == 0 || bar.nStyle == 2), "Unexpected HUD progress layout");
        hud.push_back(sprite(frame(bar.nTextureSetIndex, 1), x, y, width, height));
        const auto& source = frame(bar.nTextureSetIndex, 0);
        if (bar.nStyle == 0) {
            auto gauge = sprite(source, x, y + height * (1 - fill), width, height * fill);
            gauge.source.top += static_cast<LONG>(source.nHeight * (1 - fill));
            hud.push_back(gauge);
        } else {
            auto gauge = sprite(source, x + 2, y + 2, width * fill, height - 4);
            gauge.source.right = gauge.source.left + static_cast<LONG>(source.nWidth * fill);
            hud.push_back(gauge);
        }
    }
    return hud;
}
}
