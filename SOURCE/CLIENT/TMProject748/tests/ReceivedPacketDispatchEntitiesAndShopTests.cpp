#include "ReceivedPacketDispatchTestSupport.h"
#include "../internal/game/entities/EntityReentryPolicy.h"

// ReceivedPacketDispatch tests: EntitiesAndShop. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchEntitiesAndShopTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    check(!entity_reentry::Replace(false, -1, 0, false),
        "live duplicate CreateMob preserves movement");
    for (int removedState : {0, 1, 2, 3, 4})
    {
        check(entity_reentry::Replace(false, removedState, 0, false),
            "reentry replaces removed or dying actor before deferred deletion");
        check(!entity_reentry::Replace(true, removedState, 123, true),
            "CreateMob never replaces the local player");
    }
    check(entity_reentry::Replace(false, -1, 123, false),
        "reentry replaces a delayed actor even with a reset removal state");
    check(entity_reentry::Replace(false, -1, 0, true),
        "reentry replaces a marked deleted actor");

    return failures;
}
