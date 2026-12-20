#pragma once
#include <cstdio>
#include <bcrypt.h>
#include <fstream>
#include <sstream>
#pragma comment(lib, "bcrypt.lib")

namespace launcher_probe {
// Only the selected receipt can authorize the last contiguous feed entry.
inline bool SelectPatch(const std::string& feed, const std::wstring& revision, std::string& path)
{
    path.clear();
    std::istringstream lines(feed);
    std::string line, candidate;
    unsigned previous = 0;
    bool header = false;
    while (std::getline(lines, line)) {
        if (!line.empty() && line.back() == '\r') line.pop_back();
        if (line.empty()) continue;
        if (!header) {
            if (line != "[WYD]") return false;
            header = true;
            continue;
        }
        unsigned number = 0;
        std::string name, extra;
        std::istringstream row(line);
        if (!(row >> number >> name) || (row >> extra) || number < 10000 || number > 99999) return false;
        if (!previous) {
            if (name != "notice.txt") return false;
        } else {
            if (number != previous + 1 || name != "patch-" + std::to_string(number) + ".zip") return false;
            candidate = "/patch/" + name;
        }
        previous = number;
    }
    if (!previous || revision != std::to_wstring(previous)) return false;
    path = candidate;
    return true;
}

inline bool VerifyZip(const wchar_t* file, const wchar_t* expected)
{
    if (std::wcslen(expected) != 64) return false;
    std::ifstream stream(file, std::ios::binary);
    BCRYPT_ALG_HANDLE algorithm{};
    BCRYPT_HASH_HANDLE hash{};
    if (!stream || BCryptOpenAlgorithmProvider(&algorithm, BCRYPT_SHA256_ALGORITHM, nullptr, 0) < 0) return false;
    bool ok = BCryptCreateHash(algorithm, &hash, nullptr, 0, nullptr, 0, 0) >= 0;
    unsigned char buffer[8192]{}, digest[32]{};
    while (ok && stream) {
        stream.read(reinterpret_cast<char*>(buffer), sizeof(buffer));
        const auto bytes = static_cast<ULONG>(stream.gcount());
        if (bytes) ok = BCryptHashData(hash, buffer, bytes, 0) >= 0;
    }
    ok = ok && stream.eof() && BCryptFinishHash(hash, digest, sizeof(digest), 0) >= 0;
    if (hash) BCryptDestroyHash(hash);
    BCryptCloseAlgorithmProvider(algorithm, 0);
    wchar_t hex[65]{};
    for (size_t i = 0; i < sizeof(digest); ++i)
        swprintf_s(hex + i * 2, 3, L"%02x", static_cast<unsigned>(digest[i]));
    return ok && _wcsicmp(hex, expected) == 0;
}

inline bool ReadFeed(const wchar_t* file, const wchar_t* revision, std::string& path)
{
    std::ifstream stream(file, std::ios::binary);
    if (!stream) return false;
    std::ostringstream contents;
    contents << stream.rdbuf();
    return !stream.bad() && SelectPatch(contents.str(), revision, path);
}
}


// Read-only production download probe. Never extracts ZIPs or starts the game.
inline HINTERNET WINAPI ExpiredCertificateProbe(HINTERNET session, LPCSTR, LPCSTR headers,
    DWORD length, DWORD flags, DWORD_PTR context)
{
    return InternetOpenUrlA(session, "https://expired.badssl.com/", headers, length, flags, context);
}

inline void RunLiveHttpsProbe(const wchar_t* revision, const wchar_t* sha256)
{
    namespace net = native_launcher_https;
    HINTERNET session = InternetOpenA("WYD-Native-HTTPS-Probe", INTERNET_OPEN_TYPE_PRECONFIG,
        nullptr, nullptr, 0);
    Check(session != nullptr, "open live WinINet session");
    if (!session) return;
    DWORD timeout = 10000;
    InternetSetOptionA(session, INTERNET_OPTION_CONNECT_TIMEOUT, &timeout, sizeof(timeout));
    InternetSetOptionA(session, INTERNET_OPTION_RECEIVE_TIMEOUT, &timeout, sizeof(timeout));
    std::string patch;
    const char* paths[] = {"/patch/update.htm", "/patch/guilds.txt", nullptr};
    const wchar_t* outputs[] = {L"feed.bin", L"guilds.bin", L"patch.bin"};
    for (int i = 0; i < 3; ++i) {
        if (i == 2) {
            if (patch.empty()) break;
            paths[i] = patch.c_str();
        }
        HINTERNET connection = nullptr;
        HINTERNET request = nullptr;
        if (i == 0) {
            request = net::OpenUrl(session, "http://wyd.forjago.com/patch/update.htm", nullptr, 0, 0, 0);
        } else {
            connection = net::Connect(session, net::Host, 80, nullptr, nullptr, INTERNET_SERVICE_HTTP, 0, 0);
            if (connection) {
                request = net::OpenRequest(connection, "GET", paths[i], nullptr, nullptr, nullptr, 0, 0);
                if (request && !net::Send(request, nullptr, 0, nullptr, 0)) {
                    InternetCloseHandle(request); request = nullptr;
                }
            }
        }
        std::printf("HTTPS %s: %s (error %lu)\n", paths[i], request ? "connected" : "failed", GetLastError());
        Check(request != nullptr, "real TLS request succeeds through native transport");
        if (request) {
            FILE* file = nullptr;
            Check(_wfopen_s(&file, outputs[i], L"wb") == 0 && file, "create isolated probe output");
            if (file) {
                char buffer[8192]; DWORD count = 0; BOOL ok = TRUE;
                while ((ok = InternetReadFile(request, buffer, sizeof(buffer), &count)) && count)
                    Check(std::fwrite(buffer, 1, count, file) == count, "save probe bytes");
                Check(ok != FALSE, "complete real TLS download");
                Check(std::fclose(file) == 0, "flush probe output");
            }
            InternetCloseHandle(request);
        }
        if (connection) InternetCloseHandle(connection);
        if (failures) break;
        if (i == 0) {
            Check(launcher_probe::ReadFeed(outputs[0], revision, patch), "validate feed against release number");
            if (failures) break;
        }
        if (i == 2) Check(launcher_probe::VerifyZip(outputs[2], sha256), "match release ZIP SHA-256");
    }
    // Use a public expired-certificate fixture beneath the URL policy. The
    // production adapter must strip caller flags that would bypass validation.
    const auto original = net::api.openUrl;
    net::api.openUrl = ExpiredCertificateProbe;
    const auto invalid = net::OpenUrl(session, net::HttpBase, nullptr, 0,
        INTERNET_FLAG_IGNORE_CERT_DATE_INVALID | INTERNET_FLAG_IGNORE_CERT_CN_INVALID, 0);
    const DWORD error = GetLastError();
    std::printf("Expired certificate fixture: handle=%p error=%lu\n", invalid, error);
    Check(!invalid && (error == ERROR_INTERNET_SEC_CERT_DATE_INVALID ||
        error == ERROR_INTERNET_SEC_INVALID_CERT || error == ERROR_INTERNET_INVALID_CA),
        "real invalid certificate fails despite caller ignore flags");
    if (invalid) InternetCloseHandle(invalid);
    net::api.openUrl = original;
    InternetCloseHandle(session);
}
