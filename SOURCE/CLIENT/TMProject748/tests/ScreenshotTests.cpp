#include "../internal/platform/windows/ScreenshotPixels.h"
#include "../internal/platform/windows/ScreenshotJpeg.h"
#include <vector>
#include <cstdio>
#include <string>
#include <thread>

int RunScreenshotTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool condition, const char* name) {
        ++checks;
        if (!condition) { ++failures; std::fprintf(stderr, "Screenshot: %s\n", name); }
    };
    const std::uint8_t xrgb[8] = { 0x10, 0x20, 0x30, 0xFF, 0x40, 0x50, 0x60, 0x00 };
    std::uint8_t bgr[6] = {};
    check(screenshot_pixels::RowToBgr24(xrgb, 2, bgr) &&
        bgr[0] == 0x10 && bgr[1] == 0x20 && bgr[2] == 0x30 && bgr[3] == 0x40 && bgr[4] == 0x50 && bgr[5] == 0x60,
        "32-bit rows keep blue, green and red order and drop the X byte");
    check(!screenshot_pixels::RowToBgr24(nullptr, 1, bgr) &&
        !screenshot_pixels::RowToBgr24(xrgb, 1, nullptr), "missing rows fail");

    // The WIC encoder must keep the landscape frame header.
    wchar_t tempRoot[MAX_PATH]{}, directory[MAX_PATH]{};
    const DWORD length = GetTempPathW(MAX_PATH, tempRoot);
    const bool ready = length && length < MAX_PATH &&
        GetTempFileNameW(tempRoot, L"wyt", 0, directory) && DeleteFileW(directory);
    std::vector<std::uint8_t> frame(1024u * 768u * 3u);
    for (size_t i = 0; i < frame.size(); ++i) frame[i] = static_cast<std::uint8_t>(i * 7);
    const HRESULT saved = ready ? SaveNextBgr24Jpeg(directory, 1024, 768, frame) : E_FAIL;
    const auto readJpeg = [directory](int index) {
        wchar_t path[MAX_PATH]{};
        swprintf_s(path, L"%ls\\Capture%04d.jpg", directory, index);
        std::vector<std::uint8_t> bytes;
        FILE* file = nullptr;
        if (_wfopen_s(&file, path, L"rb") == 0 && file) {
            std::uint8_t buffer[4096];
            for (size_t read; (read = std::fread(buffer, 1, sizeof(buffer), file)) > 0;)
                bytes.insert(bytes.end(), buffer, buffer + read);
            std::fclose(file);
        }
        return bytes;
    };
    const auto encoded = readJpeg(0);
    unsigned frameWidth = 0, frameHeight = 0;
    for (size_t i = 2; i + 9 < encoded.size() && encoded[i] == 0xFF;) {
        const std::uint8_t marker = encoded[i + 1];
        if (marker >= 0xC0 && marker <= 0xC2) {
            frameHeight = (encoded[i + 5] << 8) | encoded[i + 6];
            frameWidth = (encoded[i + 7] << 8) | encoded[i + 8];
            break;
        }
        i += 2 + ((encoded[i + 2] << 8) | encoded[i + 3]);
    }
    check(SUCCEEDED(saved) && encoded.size() > 2 && encoded[0] == 0xFF && encoded[1] == 0xD8 &&
        frameWidth == 1024 && frameHeight == 768, "screenshot JPEG keeps the 1024x768 frame size");
    check(SaveNextBgr24Jpeg(directory, 1024, 768, std::vector<std::uint8_t>(10)) == E_INVALIDARG &&
        readJpeg(0) == encoded && readJpeg(1).empty(), "short pixel data preserves completed captures");
    if (ready)
    {
        HRESULT low = E_FAIL, high = E_FAIL;
        std::thread first([&] { low = SaveNextBgr24Jpeg(directory, 32, 24, std::vector<std::uint8_t>(32 * 24 * 3, 24)); });
        std::thread second([&] { high = SaveNextBgr24Jpeg(directory, 32, 24, std::vector<std::uint8_t>(32 * 24 * 3, 224)); });
        first.join();
        second.join();
        const auto firstCapture = readJpeg(1);
        const auto secondCapture = readJpeg(2);
        check(SUCCEEDED(low) && SUCCEEDED(high) && !firstCapture.empty() && !secondCapture.empty() &&
            firstCapture != secondCapture && readJpeg(0) == encoded, "CS-005 concurrent captures get distinct files");
        WIN32_FIND_DATAW data{};
        const std::wstring otherFiles = std::wstring(directory) + L"\\*.tmp";
        const HANDLE search = FindFirstFileW(otherFiles.c_str(), &data);
        check(search == INVALID_HANDLE_VALUE && GetLastError() == ERROR_FILE_NOT_FOUND,
            "CS-005 successful captures leave no temporary files");
        if (search != INVALID_HANDLE_VALUE) FindClose(search);

        for (int index = 0; index < 3; ++index)
        {
            wchar_t path[MAX_PATH]{};
            swprintf_s(path, L"%ls\\Capture%04d.jpg", directory, index);
            DeleteFileW(path);
        }
        RemoveDirectoryW(directory);
    }
    return failures;
}
