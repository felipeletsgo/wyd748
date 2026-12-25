#pragma once

#include <cstddef>
#include "SceneCountdown.h"

namespace field_interaction
{
struct AutoRunTarget { int x; int y; };

// FUN_004776c3: camera X/Z, maximum speed * 1.5, optionally reversed.
constexpr AutoRunTarget AutoRunDestination(float x, float y, float cameraX,
    float cameraZ, float speed, bool reverse)
{
    const float distance = speed * (reverse ? -1.5f : 1.5f);
    return {static_cast<int>(x + cameraX * distance),
        static_cast<int>(y + cameraZ * distance)};
}

constexpr bool CanAutoRun(bool enabled, bool alive, bool transitioning,
    bool cannotMove, bool busy, float progress)
{
    return enabled && alive && !transitioning && !cannotMove && !busy &&
        (progress >= 0.89999998f || progress == 0.0f);
}

constexpr bool AutoRunCellAllowed(int x, int y, unsigned char attribute)
{
    return x >= 0 && y >= 0 && x < 4096 && y < 4096 && !(attribute & 0x80);
}

enum class PhysicalAttackAction { Cancel, Wait, Retry };

// Retrying an intention does not bypass the existing attack packet cooldown.
constexpr PhysicalAttackAction PhysicalAttackTick(bool alive, bool targetAlive,
    bool transitioning, bool combatControl, bool busy,
    unsigned int now, unsigned int lastRetry)
{
    return !alive || !targetAlive || transitioning || combatControl
        ? PhysicalAttackAction::Cancel
        : busy || !scene_countdown::IsPast(now, lastRetry, 200u)
            ? PhysicalAttackAction::Wait : PhysicalAttackAction::Retry;
}

constexpr unsigned int AutoTradeFirstListingControl = 653;
constexpr unsigned int AutoTradePurchaseMessage = 646;

// EF_AMOUNT is a byte. Splitting must leave both stacks nonempty.
constexpr bool IsValidStackSplitQuantity(long long amount, int total)
{
    return total > 1 && total <= 255 && amount > 0 && amount < total;
}

// Validate a non-owning selection without dereferencing it: asynchronous
// inventory updates may have removed it from the live grid.
template <typename Item, std::size_t Count>
Item* FindOwnedItem(Item* const (&items)[Count], int activeCount, Item* selection)
{
    if (!selection || activeCount < 0 || static_cast<std::size_t>(activeCount) > Count)
        return nullptr;
    for (int i = 0; i < activeCount; ++i)
        if (items[i] == selection)
            return items[i];
    return nullptr;
}

// The gold limit of a character and of a Cargo. It equals the server limit.
// Gold is unsigned on the wire: the 32-bit maximum is 4,294,967,295.
constexpr long long kGoldLimit = 4000000000LL;

// The server accepts a price up to the limit. An occupied offer must have a positive price.
constexpr bool IsValidAutoTradePrice(long long price)
{
    return price > 0 && price <= kGoldLimit;
}

// Inspect the complete wire array, including the last two native listings.
template <typename Item, std::size_t Count>
constexpr bool HasAutoTradeOffers(const Item (&items)[Count])
{
    for (const auto& item : items)
        if (item.sIndex > 0)
            return true;
    return false;
}

// Apply the sold-slot delta without relying on optional UI controls.
template <typename Item, typename Position, typename Price, std::size_t Count>
constexpr bool ClearAutoTradeOffer(Item (&items)[Count], Position (&positions)[Count],
    Price (&prices)[Count], int slot)
{
    if (slot < 0 || static_cast<std::size_t>(slot) >= Count)
        return false;
    items[slot] = {};
    positions[slot] = static_cast<Position>(-1);
    prices[slot] = 0;
    return true;
}

// The 7.48 auto-trade window has twelve listing grids (653..664).
constexpr int AutoTradeSlotIndex(unsigned int controlID)
{
    return controlID >= AutoTradeFirstListingControl &&
        controlID - AutoTradeFirstListingControl < 12u
        ? static_cast<int>(controlID - AutoTradeFirstListingControl) : -1;
}

// A confirmation belongs to the snapshot shown when the player selected it.
// -1 invalidates every purchase on replacement/close; a sale affects one slot.
constexpr bool ShouldCancelAutoTradePurchase(unsigned int message,
    unsigned int controlID, int invalidatedSlot)
{
    return message == AutoTradePurchaseMessage &&
        (invalidatedSlot == -1 || (invalidatedSlot >= 0 && invalidatedSlot < 12 &&
            AutoTradeSlotIndex(controlID) == invalidatedSlot));
}

// 0x3AE also acknowledges recall, logout and server selection. An ack alone
// is not permission to close the application: a local quit must be pending.
constexpr bool ShouldCloseOnDelayAck(unsigned int quitStartedAt)
{
    return quitStartedAt != 0;
}
}
