#pragma once
#include "MessageHeader.h"
#include <charconv>
#include <cstddef>
#include <cstdlib>
#include <cerrno>
#include <cstring>
#include <string_view>

// Server migration retains the complete inline image until disconnect.
// TID preserves the server's opaque 52-byte ticket field.
constexpr auto MSG_CNFRemoveServer_Opcode = 0x52A;

// Chat sends a decimal channel number in a legacy single-byte text field.
// Match the server's decimal uint8 parsing and the client's address table.
inline int ParseChannelTransferDestination(std::string_view argument, int capacity)
{
    constexpr std::string_view spaces = " \t\n\r\f\v";
    const auto start = argument.find_first_not_of(spaces);
    if (start == std::string_view::npos)
        return 0;

    const auto* first = argument.data() + start;
    const auto* last = argument.data() + argument.find_last_not_of(spaces) + 1;
    int channel = 0;
    const auto parsed = std::from_chars(first, last, channel);
    return parsed.ec == std::errc{} && parsed.ptr == last && channel > 0 &&
        channel <= 255 && channel < capacity ? channel : 0;
}

// Read the legacy *%d prefix within the received field. The suffix remains
// opaque; failure preserves the caller's output index.
inline bool ParseMigrationServer(const char (&ticket)[52], int capacity, int& result)
{
    if (capacity <= 0 || ticket[0] != '*') return false;
    char bounded[53]{};
    std::memcpy(bounded, ticket, sizeof(ticket));
    char* end = nullptr;
    errno = 0;
    const long value = std::strtol(bounded + 1, &end, 10);
    if (end == bounded + 1 || errno == ERANGE || value < 1 || value >= capacity)
        return false;
    result = static_cast<int>(value);
    return true;
}
struct MSG_CNFRemoveServer
{
	MSG_STANDARD Header;
	char AccountName[16];
	char TID[52];
};
static_assert(sizeof(MSG_CNFRemoveServer) == 0x50, "WYD 7.48 remove-server packet size mismatch");
static_assert(offsetof(MSG_CNFRemoveServer, AccountName) == 0x0C, "WYD 7.48 remove-server AccountName offset mismatch");
static_assert(offsetof(MSG_CNFRemoveServer, TID) == 0x1C, "WYD 7.48 remove-server TID offset mismatch");
