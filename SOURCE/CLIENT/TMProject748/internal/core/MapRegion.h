#pragma once

// Named regions of the world map. A cell is a square of 128 positions.
namespace map_region
{
struct Cell
{
    int x = 0;
    int y = 0;
};

template <class Position>
Cell CellOf(const Position& position)
{
    return { static_cast<int>(position.x) >> 7, static_cast<int>(position.y) >> 7 };
}

// The snow field of Nippleheim.
constexpr bool IsSnowField(Cell cell)
{
    return cell.x >= 27 && cell.x <= 30 && cell.y >= 21 && cell.y <= 24;
}

// The Kefra castle and its halls.
constexpr bool IsKefraCastle(Cell cell)
{
    return cell.x >= 17 && cell.x <= 19 && cell.y >= 30;
}

// The hall where Kefra stands.
constexpr bool IsKefraHall(Cell cell)
{
    return cell.x == 18 && cell.y == 30;
}

// The castle war field that lets members of one cape fight.
constexpr bool IsWarField(Cell cell)
{
    return (cell.x == 8 || cell.x == 9) && (cell.y == 15 || cell.y == 16);
}
}
