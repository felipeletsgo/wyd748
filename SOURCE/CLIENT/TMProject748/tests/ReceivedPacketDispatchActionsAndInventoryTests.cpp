#include "ReceivedPacketDispatchTestSupport.h"

// ReceivedPacketDispatch tests: ActionsAndInventory. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchActionsAndInventoryTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    for (int position = 0; position <= 255; ++position)
    {
        check(IsSwapPlacePosition(kSwapPlaceEquip,
            static_cast<unsigned char>(position)) ==
            (position < kSwapEquipSlotCount),
            "SwapItem validates the active peer's Equip domain");
        check(IsSwapPlacePosition(kSwapPlaceCarry,
            static_cast<unsigned char>(position)) ==
            (position < kSwapVisibleCarrySlotCount),
            "SwapItem validates the visible Carry domain");
        check(IsSwapPlacePosition(kSwapPlaceCargo,
            static_cast<unsigned char>(position)) ==
            (position < kSwapUsableCargoSlotCount),
            "SwapItem validates the usable Cargo domain");
    }
    check(!IsSwapPlacePosition(3, 0),
        "SwapItem rejects an unknown place type");

    struct CachedItem { short index; unsigned short effect[3]; };
    CachedItem sourceItem{123, {4, 5, 6}};
    CachedItem destinationItem{456, {7, 8, 9}};
    ApplyConfirmedItemSwap(sourceItem, destinationItem);
    check(sourceItem.index == 456 && sourceItem.effect[0] == 7 &&
        sourceItem.effect[2] == 9 && destinationItem.index == 123 &&
        destinationItem.effect[0] == 4 && destinationItem.effect[2] == 6,
        "SwapItem swaps the eight logical bytes without depending on visual controls");
    ApplyConfirmedItemSwap(sourceItem, sourceItem);
    check(sourceItem.index == 456 && sourceItem.effect[1] == 8,
        "SwapItem in the same position preserves the logical item");
    CachedItem emptyItem{};
    ApplyConfirmedItemSwap(sourceItem, emptyItem);
    check(sourceItem.index == 0 && emptyItem.index == 456 && emptyItem.effect[2] == 9,
        "SwapItem moves an item to an empty slot even without a visual at the source");

    for (int position = -1; position <= kBuyShopPositionLimit; ++position)
    {
        const bool expected = position >= 0 &&
            position < kBuyShopPositionLimit &&
            position % kBuyShopBlockStride < kBuyShopBlockWidth;
        check(IsBuyShopPosition(position) == expected,
            "Buy accepts only published shop cells");
    }
    for (int position = -1; position <= kBuyVisibleCarrySlotCount; ++position)
        check(IsBuyCarryPosition(position) ==
            (position >= 0 && position < kBuyVisibleCarrySlotCount),
            "Buy accepts only the visible 9x7 Carry");

    // Attacks use three native prefixes and coordinated tails of variable
    // size. Header.Size can never authorize a read past the view.
    std::array<char, kAttackMultiWideMaxPacketSize + 1> attack{};
    attack[kAttackAttackerIdOffset] = 0x34;
    attack[kAttackAttackerIdOffset + 1] = 0x12;
    attack[kAttackProgressOffset] = 0x56;
    attack[kAttackPositionOffset] = 0x21;
    attack[kAttackTargetPositionOffset] = 0x43;
    attack[kAttackSkillIndexOffset] = 0x65;
    attack[kAttackCurrentMpOffset] = 0x76;
    attack[kAttackMotionOffset] = 0x12;
    attack[kAttackSkillParameterOffset] = 0x23;
    attack[kAttackLocalFlagOffset] = 0x34;
    attack[kAttackDoubleCriticalOffset] = 0x45;
    attack[kAttackCurrentExpOffset] = 0x56;
    attack[kAttackRequiredMpOffset] = 0x67;
    attack[kAttackReservedOffset] = 0x78;
    attack[kAttackFakeExpOffset] = static_cast<char>(0x89);
    attack[kAttackDamagesOffset] = static_cast<char>(0x9A);

    const std::array<unsigned int, 3> attackOpcodes{
        MSG_Attack_One_Opcode, MSG_Attack_Two_Opcode,
        MSG_Attack_Multi_Opcode
    };
    for (const auto opcode : attackOpcodes)
    {
        attack[4] = static_cast<char>(opcode & 0xFF);
        attack[5] = static_cast<char>((opcode >> 8) & 0xFF);
        int attackCalls = 0;
        const auto receiveAttack = [&](const PacketView& view) {
            ++attackCalls;
            check(view.data == attack.data() && view.opcode == opcode &&
                IsAttackPacketSize(view.opcode, view.size),
                "Attack family preserves view, opcode and valid size");
        };

        check(received_packet::ExpectedSize(opcode) == 0,
            "Attack family uses a variable contract outside ExpectedSize");
        int expectedCalls = 0;
        for (std::size_t n = 0; n <= kAttackMultiWideMaxPacketSize + 1; ++n)
        {
            attack[0] = static_cast<char>(n);
            const auto before = attack;
            const bool expected = IsAttackPacketSize(opcode, n);
            check(received_packet::Dispatch({opcode, attack.data(), n}, receiveAttack) ==
                expected, "Attack family accepts only published envelopes");
            check(attack == before,
                "gate preserves every Attack family byte");
            if (expected)
                ++expectedCalls;
        }
        check(attackCalls == expectedCalls,
            "Attack family delivers each valid size once");

        const std::size_t nativeSize = opcode == MSG_Attack_One_Opcode ?
            kAttackOneBasePacketSize : opcode == MSG_Attack_Two_Opcode ?
            kAttackTwoBasePacketSize : kAttackMultiBasePacketSize;
        attack[0] = static_cast<char>(nativeSize);
        check(!received_packet::Dispatch({opcode, nullptr, nativeSize}, receiveAttack),
            "Attack family rejects a null buffer");
        check(!received_packet::Dispatch({0x119, attack.data(), nativeSize}, receiveAttack),
            "an outer opcode cannot hide the Attack family");

        attack[4] = static_cast<char>(MSG_SetShortSkill_Opcode & 0xFF);
        attack[5] = static_cast<char>((MSG_SetShortSkill_Opcode >> 8) & 0xFF);
        check(!received_packet::Dispatch({opcode, attack.data(), nativeSize}, receiveAttack),
            "Attack family rejects a mismatched Header.Type");
        attack[4] = static_cast<char>(opcode & 0xFF);
        attack[5] = static_cast<char>((opcode >> 8) & 0xFF);

        const std::size_t otherValidSize = opcode == MSG_Attack_One_Opcode ?
            kAttackPhysicalWidePacketSize : opcode == MSG_Attack_Two_Opcode ?
            kAttackTwoWideMinPacketSize : kAttackMultiWideMinPacketSize;
        attack[0] = static_cast<char>(nativeSize);
        check(!received_packet::Dispatch(
            {opcode, attack.data(), otherValidSize}, receiveAttack),
            "Attack family rejects an actual size that differs from Header.Size");
        check(static_cast<unsigned char>(attack[kAttackAttackerIdOffset]) == 0x34 &&
            static_cast<unsigned char>(attack[kAttackProgressOffset]) == 0x56 &&
            static_cast<unsigned char>(attack[kAttackPositionOffset]) == 0x21 &&
            static_cast<unsigned char>(attack[kAttackTargetPositionOffset]) == 0x43 &&
            static_cast<unsigned char>(attack[kAttackSkillIndexOffset]) == 0x65 &&
            static_cast<unsigned char>(attack[kAttackDamagesOffset]) == 0x9A,
            "Attack family preserves the prefix and the first damage entry");
    }

    return failures;
}
