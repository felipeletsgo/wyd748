#include "ReceivedPacketDispatchTestSupport.h"
#include <cstddef>
#include <type_traits>

// ReceivedPacketDispatch tests: SessionAndParty. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchSessionAndPartyTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    party_manager::State manager{};
    manager.Header.Size = sizeof(manager);
    manager.Header.Type = party_manager::StateOpcode;
    manager.Header.ID = 0x7530;
    manager.Protocol = 1;
    manager.ID = 7;
    manager.Group = 23;
    manager.View = 6;
    manager.Mode = party_manager::Locked;
    manager.DirectoryCount = manager.RosterCount = 1;
    manager.Total = 1;
    manager.Directory[0] = {23, 6, 1, party_manager::Locked, "Leader", 0};
    manager.Roster[0] = {500, "Leader", 0};
    const auto* managerBytes = reinterpret_cast<const char*>(&manager);
    const auto managerView = PacketView{party_manager::StateOpcode, managerBytes, sizeof(manager)};
    party_manager::State decodedManager{};
    check(received_packet::CanDispatch(managerView) && party_manager::Parse(managerBytes, sizeof(manager), decodedManager) &&
        decodedManager.Roster[0].ID == 500 && decodedManager.Directory[0].Group == 23,
        "party manager state delivers the roster and locked listing");
    check(!received_packet::CanDispatch({party_manager::StateOpcode, managerBytes, sizeof(manager) - 1}) &&
        !received_packet::CanDispatch({0x37D, managerBytes, sizeof(manager)}),
        "party manager state rejects incorrect framing");
    manager.Directory[1].View = 1;
    check(!received_packet::CanDispatch(managerView), "unused directory rows must be zero");
    manager.Directory[1].View = 0;
    manager.Roster[0].Name[16] = 'x';
    check(!received_packet::CanDispatch(managerView), "party member name must terminate");

    guild_board::State board{};
    board.Header.Size = sizeof(board);
    board.Header.Type = guild_board::StateOpcode;
    board.Header.ID = 0x7530;
    board.Protocol = guild_board::Version;
    board.ID = 9;
    board.Guild = 4;
    board.Rank = guild_board::LeaderRank;
    board.Total = board.Count = 1;
    std::memcpy(board.Name, "Alpha", 6);
    std::memcpy(board.Rows[0].Name, "Leader", 7);
    board.Rows[0].Rank = guild_board::LeaderRank;
    board.Rows[0].LoginAge = guild_board::LoginUnknown;
    const auto* boardBytes = reinterpret_cast<const char*>(&board);
    const PacketView boardView{guild_board::StateOpcode, boardBytes, sizeof(board)};
    guild_board::State decodedBoard{};
    check(received_packet::CanDispatch(boardView) && guild_board::Parse(boardBytes, sizeof(board), decodedBoard) &&
        decodedBoard.Rows[0].LoginAge == guild_board::LoginUnknown && !std::strcmp(decodedBoard.Name, "Alpha"),
        "guild board state delivers the roster");
    check(!received_packet::CanDispatch({guild_board::StateOpcode, boardBytes, sizeof(board) - 1}) &&
        !received_packet::CanDispatch({0x37D, boardBytes, sizeof(board)}), "guild board state rejects incorrect framing");
    const auto rejected = [&](auto edit) {
        const auto saved = board;
        edit(board);
        const bool refused = !received_packet::CanDispatch(boardView);
        board = saved;
        return refused;
    };
    check(rejected([](auto& s) { s.Rows[1].Rank = 6; }) && rejected([](auto& s) { s.Rows[0].Name[16] = 'x'; }) &&
        rejected([](auto& s) { s.Rows[0].Rank = 3; }) && rejected([](auto& s) { s.Rows[0].Online = 2; }) &&
        rejected([](auto& s) { s.Name[12] = 'x'; }) && rejected([](auto& s) { s.Guild = 0; }) &&
        rejected([](auto& s) { s.Offset = 12; }) && rejected([](auto& s) { s.Count = 13; }),
        "guild board state rejects unbounded names, ranks and pages");
    check(received_packet::CanDispatch(boardView), "guild board fixture stays valid");

    guild_invitation::Prompt invitation{};
    invitation.Identity.Header.Size = sizeof(invitation);
    invitation.Identity.Header.Type = guild_invitation::Opcode;
    invitation.Identity.Header.ID = 0x7530;
    invitation.Identity.Protocol = guild_invitation::Version;
    invitation.Identity.Recruiter = 77;
    invitation.Identity.ID = 0x1122334455667788ull;
    std::memcpy(invitation.Guild, "Alpha", 6);
    std::memcpy(invitation.Name, "Leader", 7);
    const auto* invitationBytes = reinterpret_cast<const char*>(&invitation);
    guild_invitation::Prompt decodedInvitation{};
    const auto parsesInvitation = [&] {
        return guild_invitation::Parse(invitationBytes, sizeof(invitation), decodedInvitation);
    };
    check(received_packet::CanDispatch({guild_invitation::Opcode, invitationBytes, sizeof(invitation)}) &&
        parsesInvitation() && !std::strcmp(decodedInvitation.Guild, "Alpha") && !std::strcmp(decodedInvitation.Name, "Leader"),
        "guild invitation delivers the guild and recruiter names");
    check(!received_packet::CanDispatch({guild_invitation::Opcode, invitationBytes, sizeof(invitation) - 1}),
        "guild invitation rejects incorrect framing");
    const auto refusesInvitation = [&](auto edit) {
        const auto saved = invitation;
        edit(invitation);
        const bool refused = !parsesInvitation();
        invitation = saved;
        return refused;
    };
    check(refusesInvitation([](auto& p) { p.Identity.ID = 0; }) && refusesInvitation([](auto& p) { p.Identity.Recruiter = 0; }) &&
        refusesInvitation([](auto& p) { p.Identity.Protocol = 2; }) && refusesInvitation([](auto& p) { p.Identity.Action = 1; }) &&
        refusesInvitation([](auto& p) { p.Guild[15] = 'x'; }) && refusesInvitation([](auto& p) { p.Name[0] = 0; }),
        "guild invitation rejects an incomplete identity and unbounded names");
    check(parsesInvitation(), "guild invitation fixture stays valid");
    const auto invitationReply = guild_invitation::Answer(decodedInvitation, guild_invitation::Accept, 41);
    check(invitationReply.Header.ID == 41 && invitationReply.Header.Type == guild_invitation::Opcode &&
        invitationReply.Protocol == guild_invitation::Version && invitationReply.Action == guild_invitation::Accept &&
        invitationReply.Recruiter == 77 && invitationReply.ID == invitation.Identity.ID,
        "guild invitation answer repeats the recruiter and invitation");
    auto nextInvitation = decodedInvitation;
    ++nextInvitation.Identity.ID;
    check(guild_invitation::Repeats(decodedInvitation, nextInvitation), "a repeated guild invitation replaces its window");
    nextInvitation.Guild[0] ^= 1;
    check(!guild_invitation::Repeats(decodedInvitation, nextInvitation), "another guild does not replace an open invitation");
    nextInvitation = decodedInvitation;
    ++nextInvitation.Identity.Recruiter;
    check(!guild_invitation::Repeats(decodedInvitation, nextInvitation) && !guild_invitation::Repeats({}, {}),
        "another recruiter does not replace an open invitation");

    std::array<char, 129> whisper{};
    whisper[0] = static_cast<char>(128);
    whisper[4] = 0x34; whisper[5] = 3;
    std::memcpy(whisper.data() + 12, "Remetente", 10);
    std::memcpy(whisper.data() + 28, "--Canal", 8);
    whisper[124] = 3;
    MSG_MessageWhisper decodedWhisper{};
    std::memcpy(&decodedWhisper, whisper.data(), 128);
    check(std::strcmp(decodedWhisper.MobName, "Remetente") == 0 &&
        std::strcmp(decodedWhisper.String, "--Canal") == 0 && decodedWhisper.Color == 3,
        "The whisper fixture preserves the name, text, and color offsets");
    MSG_CharacterLogout request{};
    request.ID = 0x1234;
    request.Type = MSG_CharacterLogout_Opcode;
    request.Size = sizeof(request);
    check(sizeof(request) == 12 && MSG_CharacterLogout_Opcode == 0x215 && request.Size == 12,
        "C-S logout request keeps the 12-byte ABI and opcode 0x215");
    std::array<char, 25> arrayProbe{};
    arrayProbe[0] = 24;
    arrayProbe[4] = static_cast<char>(0xC1);
    arrayProbe[5] = 1;
    arrayProbe[12] = 99;
    arrayProbe[16] = static_cast<char>(0xFC);
    arrayProbe[17] = static_cast<char>(0xFF);
    arrayProbe[18] = static_cast<char>(0xFF);
    arrayProbe[19] = static_cast<char>(0xFF);
    MSG_REQArray decodedArray{};
    std::memcpy(&decodedArray, arrayProbe.data(), sizeof(decodedArray));
    check(decodedArray.Category == 99 && decodedArray.ByteOffset == -4,
        "array probe preserves the category and the signed offset");
    MSG_REQArray response = decodedArray;
    response.Header.Type = MSG_CNFArray_Opcode;
    response.Value = -128;
    check(MSG_CNFArray_Opcode == 0x2C2 && std::is_signed_v<decltype(response.Value)> &&
        sizeof(response) == 24,
        "array response keeps opcode 0x2C2, a signed value and the 24-byte ABI");
    std::array<char, 17> delayStart{};
    delayStart[0] = 16;
    delayStart[4] = static_cast<char>(0xAE);
    delayStart[5] = 0x03;
    delayStart[6] = 0x34;
    delayStart[7] = 0x12;
    delayStart[12] = 1;
    MSG_DelayStart decodedDelay{};
    std::memcpy(&decodedDelay, delayStart.data(), sizeof(decodedDelay));
    check(decodedDelay.Header.ID == 0x1234 && decodedDelay.Parm == 1,
        "DelayStart preserves the ID and the transition parameter");
    MSG_SysQuit sysQuit{};
    sysQuit.Header.Type = MSG_SysQuit_Opcode;
    sysQuit.Header.Size = sizeof(sysQuit);
    sysQuit.Header.ID = 0x1234;
    check(sizeof(sysQuit) == 16 && MSG_SysQuit_Opcode == 0x3AE && offsetof(MSG_SysQuit, Parm) == 12,
        "SysQuit shares the 16-byte ABI with Parm at offset 12");
    std::array<char, 21> motion{};
    motion[0] = 20;
    motion[4] = 0x6A;
    motion[5] = 0x03;
    motion[6] = 0x34;
    motion[7] = 0x12;
    motion[12] = 100;
    motion[14] = 5;
    motion[18] = static_cast<char>(0x80);
    motion[19] = 0x3F;
    MSG_Motion decodedMotion{};
    std::memcpy(&decodedMotion, motion.data(), sizeof(decodedMotion));
    check(decodedMotion.Header.ID == 0x1234 && decodedMotion.Motion == 100 &&
        decodedMotion.Parm == 5 && decodedMotion.Direction == 1.0f,
        "Motion preserves ID, motion, parameter and direction");

    std::array<char, 41> partyAdd{};
    partyAdd[0] = 40;
    partyAdd[4] = static_cast<char>(0x7D);
    partyAdd[5] = 0x03;
    partyAdd[6] = 0x34;
    partyAdd[7] = 0x12;
    partyAdd[12] = 2;
    partyAdd[13] = 1;
    partyAdd[14] = 55;
    partyAdd[16] = 0x20;
    partyAdd[18] = 0x10;
    partyAdd[20] = 0x34;
    partyAdd[21] = 0x12;
    std::memcpy(partyAdd.data() + 22, "Membro", 7);
    MSG_AddParty decodedParty{};
    std::memcpy(&decodedParty, partyAdd.data(), sizeof(decodedParty));
    check(decodedParty.Header.ID == 0x1234 && decodedParty.Party.ID == 0x1234 &&
        decodedParty.Party.Level == 55 && std::strcmp(decodedParty.Party.Name, "Membro") == 0,
        "PartyAdd preserves the member's ID, level and name");
    std::array<char, 17> partyRemove{};
    partyRemove[0] = 16;
    partyRemove[4] = static_cast<char>(0x7E);
    partyRemove[5] = 0x03;
    partyRemove[6] = 0x34;
    partyRemove[7] = 0x12;
    partyRemove[12] = 0x78;
    partyRemove[13] = 0x56;
    MSG_RemoveParty decodedRemove{};
    std::memcpy(&decodedRemove, partyRemove.data(), sizeof(decodedRemove));
    check(decodedRemove.Header.ID == 0x1234 && decodedRemove.Parm == 0x5678,
        "PartyRemove preserves the sender and the removed member");
    std::array<char, 45> partyRequest{};
    partyRequest[0] = 44;
    partyRequest[4] = static_cast<char>(0x7F);
    partyRequest[5] = 0x03;
    partyRequest[6] = 0x34;
    partyRequest[7] = 0x12;
    partyRequest[12] = 3;
    partyRequest[14] = 80;
    partyRequest[16] = static_cast<char>(0xE8);
    partyRequest[17] = 0x03;
    partyRequest[18] = static_cast<char>(0xBC);
    partyRequest[19] = 0x02;
    partyRequest[20] = 0x34;
    partyRequest[21] = 0x12;
    std::memcpy(partyRequest.data() + 22, "Lider", 6);
    partyRequest[40] = 0x78;
    partyRequest[41] = 0x56;
    MSG_REQParty decodedRequest{};
    std::memcpy(&decodedRequest, partyRequest.data(), sizeof(decodedRequest));
    check(decodedRequest.Header.ID == 0x1234 && decodedRequest.Leader.ID == 0x1234 &&
        decodedRequest.Leader.Level == 80 && decodedRequest.Leader.MaxHp == 1000 &&
        decodedRequest.Leader.Hp == 700 && std::strcmp(decodedRequest.Leader.Name, "Lider") == 0 &&
        decodedRequest.TargetID == 0x5678,
        "PartyRequest preserves leader, HP and destination");
    return failures;
}
