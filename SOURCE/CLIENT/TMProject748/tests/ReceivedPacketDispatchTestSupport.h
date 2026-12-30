#pragma once

// Shared includes and fixture helpers for the ReceivedPacketDispatch*Tests.cpp units.
#include "../internal/wire/ReceivedPacketDispatch.h"
#include "../internal/wire/CharacterLogoutRequestPacket.h"
#include "../internal/wire/ApplyBonusPacket.h"
#include "../internal/wire/UseItemPacket.h"
#include "../internal/wire/PKModePacket.h"
#include "../internal/wire/PremiumFireworkPacket.h"
#include "../internal/wire/PremiumFireworkUsePacket.h"
#include "../internal/wire/GamblePacket.h"
#include "../internal/wire/MobKillConfirmPacket.h"
#include "../internal/wire/UpdateEtcPacket.h"
#include "../internal/wire/MessagePanelPacket.h"
#include "../internal/wire/DelayStartPacket.h"
#include "../internal/wire/PartyAddPacket.h"
#include "../internal/wire/PartyRemovePacket.h"
#include "../internal/wire/PartyRequestPacket.h"
#include "../internal/wire/MotionPacket.h"
#include "../internal/core/ServerEndpoint.h"
#include "TestFixturePath.h"
#include <array>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include <windows.h>

namespace received_packet_tests {
inline std::filesystem::path FindFixture(const char* relativePath)
{
    return test_fixture::FindFromExecutable(relativePath);
}

inline std::vector<char> LoadHexFixture(const char* relativePath)
{
    const auto path = FindFixture(relativePath);
    if (path.empty())
        return {};
    std::ifstream input(path);
    if (!input)
        return {};
    std::vector<char> bytes;
    std::string line;
    while (std::getline(input, line)) {
        if (const auto comment = line.find('#'); comment != std::string::npos)
            line.erase(comment);
        std::istringstream tokens(line);
        std::string token;
        while (tokens >> token) {
            try {
                const auto value = std::stoul(token, nullptr, 16);
                if (value > 0xFF)
                    return {};
                bytes.push_back(static_cast<char>(value));
            }
            catch (...) {
                return {};
            }
        }
    }
    return bytes;
}

// Runs every framing case of a fixed-size packet: short, null, long, hidden or
// wrong Type, wrong declared Size, and one delivery that keeps the bytes.
template<class Check>
void CheckFixedFrame(Check&& check, unsigned int opcode, std::size_t size)
{
    std::vector<char> packet(size + 4, 0);
    char message[96]{};
    const auto expect = [&](bool passed, const char* rule) {
        std::snprintf(message, sizeof(message), "packet 0x%X %s", opcode, rule);
        check(passed, message);
    };
    const auto writeHeader = [&](unsigned int type, std::size_t declared) {
        packet[0] = static_cast<char>(declared & 0xFF);
        packet[1] = static_cast<char>((declared >> 8) & 0xFF);
        packet[4] = static_cast<char>(type & 0xFF);
        packet[5] = static_cast<char>((type >> 8) & 0xFF);
    };
    const unsigned int other = opcode == 0x119 ? 0x118 : 0x119;
    int calls = 0;
    const auto receive = [&](const PacketView& view) {
        ++calls;
        expect(view.data == packet.data() && view.size == size && view.opcode == opcode,
            "delivers the original view");
    };
    const auto dispatch = [&](unsigned int type, const char* data, std::size_t length) {
        return received_packet::Dispatch({type, data, length}, receive);
    };
    packet[6] = 0x34;
    packet[7] = 0x12;
    for (std::size_t length = 0; length < size; ++length) {
        writeHeader(opcode, size);
        expect(!dispatch(opcode, packet.data(), length), "rejects a truncated frame");
        writeHeader(opcode, length);
        expect(!dispatch(opcode, packet.data(), length), "rejects a short frame that declares its own size");
    }
    writeHeader(opcode, size);
    expect(!dispatch(opcode, nullptr, size), "rejects a null frame");
    expect(!dispatch(opcode, packet.data(), size + 1), "rejects a long frame");
    expect(!dispatch(other, packet.data(), size), "cannot hide its Type behind the metadata");
    writeHeader(opcode, size + 4);
    expect(!dispatch(opcode, packet.data(), size + 4), "rejects an undeclared extension");
    writeHeader(opcode, size - 1);
    expect(!dispatch(opcode, packet.data(), size), "rejects a mismatched declared Size");
    writeHeader(other, size);
    expect(!dispatch(opcode, packet.data(), size), "rejects a mismatched Type");
    writeHeader(opcode, size);
    const auto before = packet;
    expect(calls == 0, "does not reach the consumer when invalid");
    expect(dispatch(opcode, packet.data(), size) && calls == 1, "is delivered once");
    expect(packet == before, "keeps every byte");
}
}

using received_packet_tests::CheckFixedFrame;
using received_packet_tests::FindFixture;
using received_packet_tests::LoadHexFixture;
