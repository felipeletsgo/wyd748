#include "../internal/ui/GuildMarkDownload.h"
#include <cassert>

int main()
{
    using namespace guild_mark_download;
    constexpr unsigned int start = 0xffffff00u;
    static_assert(Due(0, {}, false));
    static_assert(!Due(start + RetryMs - 1, start, false));
    static_assert(Due(start + RetryMs, start, false));
    static_assert(!Due(start + RetryMs, start, true));
    std::array<char, MaxBytes> bmp{};
    bmp[0] = 'B';
    bmp[1] = 'M';
    bmp[2] = 118;
    bmp[3] = 2;
    bmp[10] = 54;
    bmp[14] = 40;
    bmp[18] = 16;
    bmp[22] = 12;
    bmp[26] = 1;
    bmp[28] = 24;
    auto resident = bmp;
    assert(Decide(200, bmp.data(), 630, resident.data()) == Refresh::Keep);
    bmp[54] = 1;
    assert(Decide(200, bmp.data(), 630, resident.data()) == Refresh::Replace);
    assert(Decide(200, bmp.data(), 629, resident.data()) == Refresh::Keep);
    for (unsigned int code : {0u, 301u, 403u, 429u, 500u, 503u})
        assert(Decide(code, bmp.data(), 630, resident.data()) == Refresh::Keep);
    for (unsigned int code : {404u, 410u})
        assert(Decide(code, nullptr, 0, resident.data()) == Refresh::Remove);
    PendingSlots<int, 6> pending;
    for (int i = 0; i < 6; ++i) pending.Replace(i, std::make_unique<int>(i));
    for (int i = 0; i < 4; ++i) assert(*pending.Take() == i);
    assert(!pending.Take());
    pending.Replace(4, nullptr);
    pending.Replace(5, std::make_unique<int>(99));
    pending.Complete();
    assert(*pending.Take() == 99);
}
