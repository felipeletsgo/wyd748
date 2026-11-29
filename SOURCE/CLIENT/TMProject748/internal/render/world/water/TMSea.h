#pragma once

#include "TMObject.h"
#include <optional>
#include <cstdint>
#include <vector>

class TMMesh;
class TMSea : public TMObject
{
public:
    TMSea();
    ~TMSea();

    int Render() override;
    int InitObject() override;
    bool ContainsSurface(float x, float y) const;
    float GetHeight(float x, float y, unsigned int now);
    int FrameMove(unsigned int dwServerTime) override;
    int IsVisible() override;

public:
    int m_nPickX;
    int m_nPickY;
    int m_bAlpha;

private:
    struct Wave {
        float frequency{}, phase{}, amplitude{}, base{};
        float Height(int column) const;
    };
    int m_nGridNumX{}, m_nGridNumY{};
    Wave m_wave{};
    std::optional<unsigned int> m_lastUpdate{};

    bool ContainsGrid(float x, float y) const;
    bool SurfaceReady() const;
    void FillGridVertices(RDLVERTEX2* vertices) const;
    void FillGridIndices(unsigned short* indices) const;
    void UpdateGridVertices(RDLVERTEX2* vertices, unsigned int now);
    std::vector<RDLVERTEX2> vertices_;
    std::vector<std::uint16_t> indices_;
};
