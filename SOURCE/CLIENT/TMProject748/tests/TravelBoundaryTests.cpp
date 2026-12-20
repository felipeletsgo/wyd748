#include "../internal/application/SceneCountdown.h"
#include "../internal/application/TravelSelection.h"
#include <cassert>
#include <fstream>
#include <string>

struct List
{
    struct Row
    {
        unsigned m_dwID{};
        const char* text{};
        const char* GetText() const { return text; }
    } row;
    int m_nNumItem{10};
    int index{};
    int GetSelectedIndex() const { return index; }
    Row* GetItem(int) { return &row; }
};

int main(int argc, char** argv)
{
    assert(argc == 5);
    for (unsigned start : {0u, 0xfffffff0u})
    {
        channel_timing::Pending pending{start, 3, 5, 10};
        assert(!pending.Accept(start, 11, 3) && !pending.Accept(start, 10, 2));
        assert(!pending.ClosedSource(start, 11));
        auto late = pending;
        assert(!late.Accept(start + 15001, 10, 3));
        assert(pending.Accept(start + 15000, 10, 3));
        assert(!pending.Accept(start + 16000, 10, 3));
        assert(pending.Active(start + 16500));
        assert(!pending.ClosedSource(start + 16500, 10));
        assert(!pending.ClosedSource(start + 16500, 12));
        assert(pending.ClosedSource(start + 20000, 11));
        assert(!pending.Active(start + 20001));
        assert(!pending.ClosedSource(start + 20001, 11));
    }
    assert(!channel_timing::AdmissionExpired(30099, 100));
    assert(channel_timing::AdmissionExpired(30100, 100));

    using namespace travel_selection;
    PortalPage rows{};
    for (int locale = 1; locale <= 3; ++locale)
    {
        std::ifstream input(argv[locale], std::ios::binary);
        std::string data, line;
        for (int page = 0; page < 6; ++page)
        {
            assert(ReadPortalPage(argv[locale], page, rows));
            for (int index = 0; index < 10; ++index)
            {
                assert(std::getline(input, line));
                assert(line.substr(7).starts_with(rows[index].text));
                List list{{static_cast<unsigned>(index), rows[index].text}, 10, index};
                assert(Current(&list, false) == index);
                ++list.row.m_dwID;
                assert(Current(&list, false) == -1);
                --list.row.m_dwID;
                --list.m_nNumItem;
                assert(Current(&list, false) == -1);
                const auto reject = [&](const std::string& bytes) {
                    std::ofstream file(argv[4], std::ios::binary);
                    file << bytes;
                    file.close();
                    assert(file && !ReadPortalPage(argv[4], page, rows));
                };
                reject(data);
                const auto rest = std::string(std::istreambuf_iterator<char>(input), {});
                input.clear();
                input.seekg(data.size() + line.size() + 1);
                reject(data + line.substr(0, 6) + "|" + line.substr(7) + "\n" + rest);
                reject(data + rest);
                if (!index)
                {
                    reject(data + "GGGGGG" + line.substr(6) + "\n" + rest);
                    reject(data + std::string(300, 'x') + "\n" + rest);
                    reject(data + line + '\0' + "\n" + rest);
                }
                data += line + "\n";
            }
            assert(ReadPortalPage(argv[locale], page, rows));
        }
    }
    assert(!ReadPortalPage("", 0, rows));
    assert(!ReadPortalPage(argv[1], -1, rows) && !ReadPortalPage(argv[1], 6, rows));
    puts("Travel boundaries passed: two timer origins, 180 choices, 594 rejected pages.");
}
