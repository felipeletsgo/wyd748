#include "ReceivedPacketDispatchTestSupport.h"
#include "../internal/core/GroundItemCollision.h"

// ReceivedPacketDispatch tests: GroundItems. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchGroundItemsTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    // Native mask 9, rotation 1: the open Kefra gate at (2351, 3867).
    int gateMask[6][6]{};
    constexpr unsigned long long gateBits = 0x004104104ULL;
    for (int cell = 0; cell < 36; ++cell)
        gateMask[cell / 6][cell % 6] = (gateBits >> cell) & 1;
    std::array<char, 16 * 16> baseHeights;
    baseHeights.fill(static_cast<char>(-83));
    constexpr int passage = (3868 - 3860) * 16 + 2351 - 2344;
    baseHeights[passage - 16] = static_cast<char>(-82);
    baseHeights[passage + 1] = 127; // Adjacent terrain wall is not part of the gate.
    auto heights = baseHeights;
    const auto applyGate = [&](int height, const char* base) {
        return ground_item_collision::ApplyMask(gateMask, 2351, 3867, heights.data(),
            base, 2344, 3860, 16, 16, height);
    };
    check(applyGate(16, baseHeights.data()) == 1 && heights[passage] == 16,
        "closed Kefra gate retains its blocking height");
    check(applyGate(0, baseHeights.data()) == 1 && heights == baseHeights,
        "opening restores each negative terrain sample without removing adjacent walls");
    check(applyGate(0, baseHeights.data()) == 1 && heights == baseHeights,
        "an already-open gate does not create a sea-level step on creation or window refresh");
    check(applyGate(126, baseHeights.data()) == 1 && heights[passage] == 126,
        "unauthenticated fixtures retain their explicit temporary barrier");
    check(applyGate(0, baseHeights.data()) == 1 && heights == baseHeights,
        "server authentication restores terrain after the temporary barrier");
    check(applyGate(0, nullptr) == 1 && heights[passage] == 0,
        "callers without a base window retain the legacy absolute-height contract");
    heights = baseHeights;
    check(ground_item_collision::ApplyMask(gateMask, 2000, 3000, heights.data(),
        baseHeights.data(), 2344, 3860, 16, 16, 16) == 1 && heights == baseHeights,
        "out-of-window fixtures cannot write outside the local terrain");
    check(ground_item_collision::ApplyMask(gateMask, 2351, 3867, nullptr,
        baseHeights.data(), 2344, 3860, 16, 16, 0) == 0,
        "a missing terrain buffer rejects the mask");

    constexpr int clippedPassage = (3868 - 3860) * 16 + 1;
    auto clippedExpected = baseHeights;
    for (int cell = 0; cell < 36; ++cell)
    {
        if ((gateBits >> cell) & 1)
            clippedExpected[clippedPassage + (cell / 6 - 3) * 16] = 16;
    }
    check(ground_item_collision::ApplyMask(gateMask, 2351, 3867, heights.data(),
        baseHeights.data(), 2350, 3860, 16, 16, 16) == 1 && heights == clippedExpected,
        "left-clipped Kefra mask stamps every interior cell and preserves the border");
    check(ground_item_collision::ApplyMask(gateMask, 2351, 3867, heights.data(),
        baseHeights.data(), 2350, 3860, 16, 16, 0) == 1 && heights == baseHeights,
        "left-clipped Kefra mask restores the immutable base");

    auto sendItem = LoadHexFixture("testdata/protocol/send_item_0x182_24.hex");
    check(sendItem.size() == 24, "shared SendItem fixture has 24 bytes");
    if (sendItem.size() != 24)
        return failures;
    sendItem.push_back(0); // sentinel to test an oversized frame without reading outside the buffer.
    int itemDelivered = 0;
    const auto receiveItem = [&](const PacketView& frame) {
        ++itemDelivered;
        check(frame.data == sendItem.data() && frame.size == 24 && frame.opcode == 0x182,
            "valid SendItem keeps the frame and is delivered once");
    };
    for (std::size_t size = 0; size < 24; ++size)
        check(!received_packet::Dispatch({0x182, sendItem.data(), size}, receiveItem),
            "truncated SendItem rejected before the copy");
    check(!received_packet::Dispatch({0x182, sendItem.data(), 25}, receiveItem),
        "oversized SendItem rejected");
    check(!received_packet::Dispatch({0xFAA, sendItem.data(), 24}, receiveItem),
        "known contracts cannot swap metadata");
    check(!received_packet::Dispatch({0x119, sendItem.data(), 24}, receiveItem),
        "unknown metadata does not bypass the SendItem Type");
    sendItem[0] = 23;
    check(!received_packet::Dispatch({0x182, sendItem.data(), 24}, receiveItem),
        "SendItem rejects a mismatched declared Size");
    sendItem[0] = 24;
    check(itemDelivered == 0, "invalid SendItem does not call the consumer");
    check(received_packet::Dispatch({0x182, sendItem.data(), 24}, receiveItem) && itemDelivered == 1,
        "exact SendItem delivered without retry");
    check(!IsPickupCarrySlot(-1), "CNFGetItem rejects a negative slot");
    for (int slot = 0; slot < kPickupVisibleCarrySlotCount; ++slot)
        check(IsPickupCarrySlot(slot), "CNFGetItem accepts every visible slot of the 9x7 Carry");
    check(!IsPickupCarrySlot(kPickupVisibleCarrySlotCount),
        "CNFGetItem rejects structural slot 63 without a visual cell");
    check(!IsDropCarrySlot(-1), "CNFDropItem rejects a negative Carry slot");
    for (int slot = 0; slot < kDropVisibleCarrySlotCount; ++slot)
        check(IsDropCarrySlot(slot), "CNFDropItem accepts every visible Carry slot");
    check(!IsDropCarrySlot(kDropVisibleCarrySlotCount),
        "CNFDropItem rejects structural Carry slot 63");
    check(!IsDropCargoSlot(-1), "CNFDropItem rejects a negative Cargo slot");
    for (int slot = 0; slot < kDropUsableCargoSlotCount; ++slot)
        check(IsDropCargoSlot(slot), "CNFDropItem accepts every usable Cargo slot");
    check(!IsDropCargoSlot(kDropUsableCargoSlotCount),
        "CNFDropItem rejects the first reserved Cargo slot");
    check(!IsGroundItemDefinitionIndex(-1) && !IsGroundItemDefinitionIndex(0),
        "CreateItem rejects missing indices");
    check(IsGroundItemDefinitionIndex(1) &&
        IsGroundItemDefinitionIndex(kGroundItemDefinitionCount - 1),
        "CreateItem accepts the loaded ItemList bounds");
    check(!IsGroundItemDefinitionIndex(kGroundItemDefinitionCount),
        "CreateItem rejects an index past the ItemList");

    return failures;
}
