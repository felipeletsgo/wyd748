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
    assert(ReelBoxTexture(0) == 350 && ReelBoxTexture(499) == 350 && ReelBoxTexture(500) == 351 &&
        ReelBoxTexture(999) == 351 && ReelBoxTexture(1000) == 350);
    ReelCounter counter;
    assert(counter.Shown() == 0 && !counter.Step());
    counter.Set(1200);
    assert(counter.Shown() == 0 && counter.Step() && counter.Shown() == 5);
    std::uint32_t previous = counter.Shown();
    int steps = 1;
    while (counter.Step())
    {
        assert(counter.Shown() > previous && counter.Shown() <= 1200);
        previous = counter.Shown();
        ++steps;
    }
    assert(counter.Shown() == 1200 && steps > 500 && steps < 1200);
    counter.Set(700);
    assert(counter.Shown() == 700 && !counter.Step());
    counter.Set(UINT32_MAX);
    assert(counter.Step() && counter.Shown() == UINT32_MAX && !counter.Step());
    ReelPrize panels[2];
    char text[48]{};
    for (int index : {0, 1})
    for (const char* format : {"Pr\xEAmio: %d", "Prize: %d"})
    for (int amount : {0, 1000, 500931000, 2147483647})
    {
        auto& current = panels[index];
        assert(!current.Won());
        current.Receive(amount, 17);
        assert(current.Won() == (amount > 0) && !panels[1-index].Won());
        assert(!panels[1-index].Finish(17, true, false, format, text));
        assert(!current.Finish(17, true, true, format, text));
        assert(current.Finish(17, true, false, format, text));
        assert(std::string(text) == std::string(format, std::strlen(format) - 2) + std::to_string(amount));
        assert(!current.Finish(17, true, false, format, text));
        current.Receive(amount, 17);
        assert(!current.Finish(17, false, true, format, text));
        assert(!current.Finish(17, true, false, format, text));
        current.Receive(amount, 17);
        assert(!current.Finish(18, true, false, format, text));
        current.Receive(-1, 18);
        assert(!current.Finish(18, true, false, format, text));
    }
}
