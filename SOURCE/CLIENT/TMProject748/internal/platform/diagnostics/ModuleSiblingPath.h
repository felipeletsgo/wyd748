#pragma once

#include <Windows.h>

#include <cstddef>
#include <cstring>

namespace diagnostics_path
{
    // Writes the directory of modulePath followed by fileName to out. Returns
    // false, with out empty, when modulePath has no directory or the result
    // does not fit capacity; no CRT invalid-parameter handler is reached.
    inline bool ReplaceFileName(const char* modulePath, const char* fileName,
        char* out, std::size_t capacity)
    {
        if (!out || capacity == 0)
            return false;
        out[0] = '\0';
        if (!modulePath || !fileName)
            return false;

        const char* backSlash = std::strrchr(modulePath, '\\');
        const char* forwardSlash = std::strrchr(modulePath, '/');
        const char* slash = !backSlash || (forwardSlash && forwardSlash > backSlash)
            ? forwardSlash : backSlash;
        if (!slash)
            return false;

        const std::size_t directory = static_cast<std::size_t>(slash - modulePath) + 1;
        const std::size_t name = std::strlen(fileName);
        if (directory >= capacity || name >= capacity - directory)
            return false;

        std::memcpy(out, modulePath, directory);
        std::memcpy(out + directory, fileName, name);
        out[directory + name] = '\0';
        return true;
    }

    // Moves a log that reached maxBytes to previousPath, so that the two files
    // stay bounded. Another client that writes at this moment delays the move.
    inline bool RotateLog(const char* path, const char* previousPath, unsigned long long maxBytes)
    {
        WIN32_FILE_ATTRIBUTE_DATA data{};
        if (!GetFileAttributesExA(path, GetFileExInfoStandard, &data))
            return false;
        const unsigned long long size =
            (static_cast<unsigned long long>(data.nFileSizeHigh) << 32) | data.nFileSizeLow;
        return size >= maxBytes && MoveFileExA(path, previousPath, MOVEFILE_REPLACE_EXISTING) != FALSE;
    }
}
