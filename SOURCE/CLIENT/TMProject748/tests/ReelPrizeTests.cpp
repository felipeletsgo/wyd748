#include "../internal/core/ClientLanguage.h"
#include "../internal/application/ReelPrize.h"
#include <cassert>
#include <cstring>
#include <string>

int main()
{
    using namespace client_language;
    // Run only from an empty disposable directory.
    if (GetFileAttributesW(L"lang.txt") != INVALID_FILE_ATTRIBUTES) return 2;
    assert(Read(L"lang.txt") == Language::English);
    assert(Save(L"lang.txt", Language::Portuguese));
    assert(Session() == Language::Portuguese);
    assert(Save(L"lang.txt", Language::English));
    assert(Session() == Language::Portuguese && Read(L"lang.txt") == Language::English);
    assert(DeleteFileW(L"lang.txt"));
    assert(Session() == Language::Portuguese);
    ReelPrize panels[2];
    char text[48]{};
    for (int index : {0, 1})
    for (bool pt : {true, false})
    for (int amount : {0, 1000, 500931000, 2147483647})
    {
        auto& current = panels[index];
        current.Receive(amount, 17);
        assert(!panels[1-index].Finish(17, true, false, pt, text));
        assert(!current.Finish(17, true, true, pt, text));
        assert(current.Finish(17, true, false, pt, text));
        assert(std::string(text) == std::string(pt ? "Pr\xEAmio: " : "Prize: ") + std::to_string(amount));
        assert(!current.Finish(17, true, false, pt, text));
        current.Receive(amount, 17);
        assert(!current.Finish(17, false, true, pt, text));
        assert(!current.Finish(17, true, false, pt, text));
        current.Receive(amount, 17);
        assert(!current.Finish(18, true, false, pt, text));
        current.Receive(-1, 18);
        assert(!current.Finish(18, true, false, pt, text));
    }
}
