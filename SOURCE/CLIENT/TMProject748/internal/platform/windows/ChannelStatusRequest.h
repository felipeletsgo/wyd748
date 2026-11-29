#pragma once
#include <windows.h>
#include <wininet.h>
#include <cstring>

namespace channel_status {
template<class Read>
bool ReadBody(char* output, int capacity, Read read)
{
    if (!output || capacity <= 0)
        return false;
    const auto limit = static_cast<DWORD>(capacity - 1);
    DWORD size = 0;
    for (;;) {
        char extra;
        const bool atLimit = size == limit;
        char* destination = atLimit ? &extra : output + size;
        const DWORD room = atLimit ? 1 : limit - size;
        DWORD received = 0;
        if (!read(destination, room, received) || received > room ||
            (received && (atLimit || std::memchr(destination, 0, received)))) {
            output[0] = 0;
            return false;
        }
        if (!received) {
            output[size] = 0;
            return true;
        }
        size += received;
    }
}

// Blocking transport for status workers and the isolated diagnostic probe.
inline int Fetch(const char* url, char* output, int capacity, DWORD timeoutMs = 1500)
{
    if (!url || !output || capacity <= 0) return 0;
    output[0] = 0;
    const auto session = InternetOpenA("WYD-status", INTERNET_OPEN_TYPE_PRECONFIG, nullptr, nullptr, 0);
    if (!session) return 0;
    if (!InternetSetOptionA(session, INTERNET_OPTION_CONNECT_TIMEOUT, &timeoutMs, sizeof timeoutMs) ||
        !InternetSetOptionA(session, INTERNET_OPTION_RECEIVE_TIMEOUT, &timeoutMs, sizeof timeoutMs) ||
        !InternetSetOptionA(session, INTERNET_OPTION_SEND_TIMEOUT, &timeoutMs, sizeof timeoutMs)) {
        InternetCloseHandle(session);
        return 0;
    }
    const auto request = InternetOpenUrlA(session, url, nullptr, 0,
        INTERNET_FLAG_RELOAD | INTERNET_FLAG_NO_CACHE_WRITE, 0);
    const bool success = request && ReadBody(output, capacity,
        [request](char* destination, DWORD room, DWORD& received) {
            return InternetReadFile(request, destination, room, &received) != FALSE;
        });
    if (request) InternetCloseHandle(request);
    InternetCloseHandle(session);
    return success ? 1 : 0;
}
}
