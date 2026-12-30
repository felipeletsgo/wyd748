#include "ReceivedPacketDispatchTestSupport.h"

// ReceivedPacketDispatch tests: Selection. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchSelectionTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    check(IsRouteCorrectionAction(MSG_Action_Opcode, kActionRouteCorrectionEffect),
          "paired route correction is recognized on the action opcode");
    check(!IsRouteCorrectionAction(MSG_Action_Stop_Opcode, kActionRouteCorrectionEffect) &&
          !IsRouteCorrectionAction(MSG_Action_Opcode, 1),
          "route correction cannot alias native stop or teleport effects");

    check(IsCharacterSelectionReturn(23, 23), "the field recognizes its committed selection snapshot");
    check(!IsCharacterSelectionReturn(23, 24) && !IsCharacterSelectionReturn(23, 0) &&
          !IsCharacterSelectionReturn(0, 0) && !IsCharacterSelectionReturn(0x7532, 0x7532),
          "a return snapshot must identify the active character, not a peer or account login");

    struct SelectionEnvelope { unsigned int opcode; std::size_t size; };

    // Inventory of the fixed envelopes actually produced by WYD-Go. The
    // numeric sizes deliberately mirror the Go builders: using sizeof of the
    // C++ structs here would hide a mismatch between the two peers.
    // CheckFixedFrame runs every framing case for each one.
    const SelectionEnvelope activeServerEnvelopes[] = {
        {MSG_MessagePanel_Opcode, 108},
        {MSG_MessageShout_Opcode, 108},
        {MSG_MessageIndexed_Opcode, 108},
        {MSG_MessageParameterized_Opcode, 108},
        {MSG_REQArray_Opcode, 24},
        {MSG_CNFAccountLogin_Opcode, 2360},
        {MSG_CNFNewCharacter_Opcode, 1288},
        {MSG_CNFDeleteCharacter_Opcode, 1288},
        {MSG_CNFCharacterLogin_Opcode, 2104},
        {MSG_CNFCharacterLoginFail_Opcode, 12},
        {MSG_CNFNewCharacterFail_Opcode, 12},
        {MSG_AlreadyPlaying_Opcode, 12},
        {MSG_CNFCharacterLogout_Opcode, 12},
        {MSG_CreateMobTrade_Opcode, 352},
        {MSG_CreateMob_Opcode, 328},
        {MSG_SetHpMp_Opcode, 28},
        {MSG_UpdateScore_Opcode, 232},
        {MSG_UpdateAffect_Opcode, 140},
        {MSG_UpdateEtc_Opcode, 36},
        {MSG_CNFMobKill_Opcode, 24},
        {MSG_UpdateCarry_Opcode, 528},
        {MSG_UpdateCargoGold_Opcode, 16},
        {MSG_UpdateEquip_Opcode, 60},
        {MSG_Action_Opcode, 52},
        {MSG_Action_Stop_Opcode, 52},
        {MSG_Action2_Opcode, 52},
        {MSG_Motion_Opcode, 20},
        {MSG_InstanceTime_Opcode, 16},
        {MSG_InstanceMobs_Opcode, 16},
        {MSG_SwapItem_Opcode, 20},
        {MSG_Withdraw_Opcode, 16},
        {MSG_Deposit_Opcode, 16},
        {MSG_PremiumFirework_Opcode, 36},
        {MSG_ResultGamble_Opcode, 36},
        {MSG_CapsuleInfo_Opcode, 52},
        {MSG_SendItem_Opcode, 24},
        {MSG_WarInfo_Opcode, 24},
        {MSG_CNFDropItem_Opcode, 28},
        {MSG_CreateItem_Opcode, 32},
        {MSG_CNFGetItem_Opcode, 28},
        {MSG_RemoveItem_Opcode, 16},
        {MSG_UpdateItem_Opcode, 20},
        {MSG_MessageChat_Opcode, 108},
        {MSG_MessageWhisper_Opcode, 128},
        {MSG_SetShortSkill_Opcode, 32},
        {MSG_DelayStart_Opcode, 16},
        {MSG_ReqChallenge_Opcode, 12},
        {MSG_ShopList_Opcode, 236},
        {MSG_Buy_Opcode, 24},
        {MSG_AddParty_Opcode, 40},
        {MSG_RemoveParty_Opcode, 16},
        {MSG_REQParty_Opcode, 44},
        {MSG_Trade_Opcode, 156},
        {MSG_CloseTrade_Opcode, 12},
        {MSG_CNFTradeCheck_Opcode, 12},
        {MSG_AutoTrade_Opcode, 196},
        {MSG_ItemSold_Opcode, 20},
        {MSG_PlayerChallenge_Opcode, 20},
        {MSG_CombineComplete_Opcode, 16},
        {MSG_RemoveMob_Opcode, 16},
        {quiz_event::ChallengeOpcode, 148},
    };
    for (const auto& contract : activeServerEnvelopes)
    {
        char description[96]{};
        std::snprintf(description, sizeof(description),
            "active emitter 0x%X has an S->C gate of %zu bytes",
            contract.opcode, contract.size);
        check(received_packet::ExpectedSize(contract.opcode) == contract.size,
            description);
        // The quiz gate also reads the question, so its own test sends the frame.
        if (contract.opcode != quiz_event::ChallengeOpcode)
            CheckFixedFrame(check, contract.opcode, contract.size);
    }

    // Both selection emitters use this copy before sending 0xFAA.
    char oldTransferName[16] = "OldCharacter";
    char newTransferName[16] = "NewCharacter";
    MSG_ReqTransper outgoing{};
    check(character_transfer::CopyRequestNames(outgoing, oldTransferName,
        newTransferName, sizeof(newTransferName)),
        "valid transfer names are accepted");
    check(std::memcmp(outgoing.OldName, oldTransferName, sizeof(oldTransferName)) == 0 &&
        std::memcmp(outgoing.NewName, newTransferName, sizeof(newTransferName)) == 0,
        "transfer names preserve wire bytes and padding");
    const MSG_ReqTransper validOutgoing = outgoing;
    char unterminatedTransferName[16];
    std::memset(unterminatedTransferName, 'X', sizeof(unterminatedTransferName));
    check(!character_transfer::CopyRequestNames(outgoing, unterminatedTransferName,
        newTransferName, sizeof(newTransferName)) &&
        std::memcmp(&outgoing, &validOutgoing, sizeof(outgoing)) == 0,
        "old name without NUL is not read past its cell and does not change the packet");
    check(!character_transfer::CopyRequestNames(outgoing, oldTransferName,
        unterminatedTransferName, sizeof(unterminatedTransferName)) &&
        std::memcmp(&outgoing, &validOutgoing, sizeof(outgoing)) == 0,
        "new name without NUL does not change the packet");
    check(!character_transfer::CopyRequestNames(outgoing, oldTransferName,
        newTransferName, 4) &&
        std::memcmp(&outgoing, &validOutgoing, sizeof(outgoing)) == 0,
        "truncated declared capacity rejected before the copy");

    // The leading byte deliberately shifts the frame to an unaligned address.
    alignas(MSG_STANDARD) std::array<char, 54> storage{};
    char* bytes = storage.data() + 1;
    bytes[0] = 52;
    bytes[4] = static_cast<char>(0xAA);
    bytes[5] = 0x0F;
    for (int i = 12; i < 16; ++i) bytes[i] = static_cast<char>(0xFF);
    bytes[16] = 3;
    std::memcpy(bytes + 20, "OldCharacter", 12);
    std::memcpy(bytes + 36, "NewCharacter", 12);
    const auto original = storage;

    MSG_ReqTransper decoded{};
    std::memcpy(&decoded, bytes, 52);
    check(decoded.Header.Type == 0xFAA && decoded.Header.Size == 52,
        "known bytes preserve the transfer envelope");
    check(decoded.Result == -1 && decoded.Slot == 3,
        "known bytes preserve offsets and signedness");
    check(std::memcmp(decoded.OldName, "OldCharacter", 12) == 0 &&
        std::memcmp(decoded.NewName, "NewCharacter", 12) == 0,
        "known bytes preserve both names");

    int delivered = 0;
    const auto receive = [&](const PacketView& frame) {
        ++delivered;
        check(frame.data == bytes && frame.size == 52 && frame.opcode == 0xFAA,
            "dispatch preserves address, size and opcode without copying");
    };
    for (std::size_t size = 0; size < 52; ++size)
        check(!received_packet::Dispatch({0xFAA, bytes, size}, receive),
            "every truncated prefix is rejected before the consumer");
    check(!received_packet::Dispatch({0xFAA, nullptr, 52}, receive),
        "null frame rejected");
    check(!received_packet::Dispatch({0xFAA, bytes, 53}, receive),
        "oversized transfer frame rejected");
    check(delivered == 0, "rejections do not change scene state through the callback");
    check(received_packet::Dispatch({0xFAA, bytes, 52}, receive) && delivered == 1,
        "exact frame delivered once");
    check(storage == original, "validation does not modify transport bytes");

    bytes[0] = 51;
    check(!received_packet::Dispatch({0xFAA, bytes, 52}, receive),
        "mismatched declared size rejected");
    bytes[0] = 52;
    check(!received_packet::Dispatch({0x119, bytes, 52}, receive),
        "metadata cannot hide the transfer Type");
    bytes[4] = 0x19;
    bytes[5] = 0x01;
    check(!received_packet::Dispatch({0xFAA, bytes, 52}, receive),
        "transfer metadata requires the matching Type");
    check(delivered == 1, "mismatches run neither the callback nor a retry");

    int otherDelivered = 0;
    bytes[0] = 12;
    check(received_packet::Dispatch({MSG_CNFCharacterLoginFail_Opcode, bytes, 12}, [&](const PacketView& frame) {
        ++otherDelivered;
        check(frame.data == bytes && frame.size == 12 && frame.opcode == MSG_CNFCharacterLoginFail_Opcode,
            "character entry rejection preserves its packet view");
    }) && otherDelivered == 1, "character entry rejection delivers a coherent frame");
    bytes[0] = 13;
    check(!received_packet::CanDispatch({MSG_CNFCharacterLoginFail_Opcode, bytes, 13}),
        "character entry rejection requires exactly the header");

    // Consumer lower bounds protect existing casts without imposing an
    // unproven exact native size or rejecting future trailing fields.
    const SelectionEnvelope consumerMinimums[] = {
        {0x3A2, 24}, {0x18A, 18}, {0x3AC, 16}, {0x3A4, 16}, {0x3AD, 16}
    };
    for (const auto& contract : consumerMinimums)
    {
        check(received_packet::ConsumerMinimumSize(contract.opcode) == contract.size, "audited consumer extent is protected");
        std::vector<char> packet(contract.size + 10, static_cast<char>(0xCD));
        char* data = packet.data() + 1; // deliberately unaligned, with adjacent-frame guards
        MSG_STANDARD header{};
        header.Type = static_cast<unsigned short>(contract.opcode);
        const auto writeSize = [&](std::size_t size) {
            header.Size = static_cast<unsigned short>(size);
            std::memcpy(data, &header, sizeof(header));
        };
        int deliveredCount = 0;
        const auto receiveMinimum = [&](const PacketView&) { ++deliveredCount; };
        for (std::size_t size = 0; size < contract.size; ++size)
        {
            writeSize(size);
            const auto before = packet;
            check(!received_packet::Dispatch({contract.opcode, data, size}, receiveMinimum), "every short consumer frame is rejected before callback");
            check(packet == before, "rejection preserves frame and adjacent bytes");
        }
        writeSize(contract.size);
        check(!received_packet::Dispatch({contract.opcode, nullptr, contract.size}, receiveMinimum), "null consumer frame rejected");
        check(!received_packet::Dispatch({0x119, data, contract.size}, receiveMinimum), "consumer Type cannot be hidden by metadata");
        check(!received_packet::Dispatch({contract.opcode, data, contract.size + 1}, receiveMinimum), "consumer declared extent must match the view");
        header.Type = 0x119;
        writeSize(contract.size);
        check(!received_packet::Dispatch({contract.opcode, data, contract.size}, receiveMinimum), "consumer metadata cannot hide a different Type");
        check(deliveredCount == 0, "rejected consumer frames never reach payload mutation");
        header.Type = static_cast<unsigned short>(contract.opcode);
        writeSize(contract.size);
        check(received_packet::Dispatch({contract.opcode, data, contract.size}, receiveMinimum), "complete consumer prefix accepted");
        writeSize(contract.size + 8);
        const bool hasExactContract = received_packet::ExpectedSize(contract.opcode) != 0;
        check(received_packet::Dispatch({contract.opcode, data, contract.size + 8}, receiveMinimum) == !hasExactContract, "lower bounds preserve extensions while exact contracts stay exact");
        check(packet.front() == static_cast<char>(0xCD) && packet.back() == static_cast<char>(0xCD), "consumer gate preserves adjacent-frame sentinels");
    }

    const SelectionEnvelope unsupportedEnvelopes[] = {
        {0x301, 12}, {0x457, 112}, {0x2132, 32}, {0x5000, 144}, {0x1D0, 236}, {0x755, 24},
        {0x1CF, 16}, {0x7DB, 16}, {0xADA, 16}, {0xBFF, 180}, {0xBBF, 180},
        {0x7BE, 12}, {0xFBC, 12}, {0x13BD, 12},
        {0x7BE, 180}, {0xFBC, 180}, {0x13BD, 180},
        // The server never sends these legacy packets.
        {0x102, 116}, {0x104, 152}, {0x11B, 12}, {0x11D, 12}, {0x193, 16}, {0x194, 16}, {0x196, 12},
        {0x19C, 12}, {0x1C2, 20}, {0x1D6, 28}, {0x292, 16}, {0x3A3, 16}, {0x3AF, 16}, {0x3B2, 32},
        {0x3B3, 12}, {0x3B4, 20}, {0x3BB, 16}, {0x3CF, 16}, {0x3D0, 20}, {0x7A9, 12}, {0x7B1, 400},
    };
    for (const auto& contract : unsupportedEnvelopes)
    {
        for (const auto size : {contract.size, contract.size + 8})
        {
            std::vector<char> frame(size, 'X');
            MSG_STANDARD header{};
            header.Type = static_cast<unsigned short>(contract.opcode);
            header.Size = static_cast<unsigned short>(size);
            std::memcpy(frame.data(), &header, sizeof(header));
            bool retiredDelivered = false;
            const auto snapshot = frame;
            check(!received_packet::Dispatch({contract.opcode, frame.data(), size},
                [&](const PacketView&) { retiredDelivered = true; }),
                "unsupported opcode is rejected at the receive boundary");
            check(!retiredDelivered && frame == snapshot, "unsupported frame causes no delivery or mutation");
        }
    }

    return failures;
}
