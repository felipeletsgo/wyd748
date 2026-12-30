#pragma once

#include <algorithm>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <string>
#include <windows.h>

namespace test_fixture
{
inline std::filesystem::path FindAncestorFile(std::filesystem::path directory, const char* relativePath)
{
    while (!directory.empty()) {
        const auto candidate = directory / relativePath;
        std::error_code error;
        if (std::filesystem::is_regular_file(candidate, error))
            return candidate;
        const auto parent = directory.parent_path();
        if (parent == directory)
            break;
        directory = parent;
    }
    return {};
}

inline std::filesystem::path ExecutableDirectory()
{
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length >= MAX_PATH)
        return {};
    return std::filesystem::path(executable).parent_path();
}

inline std::filesystem::path FindFromExecutable(const char* relativePath)
{
    return FindAncestorFile(ExecutableDirectory(), relativePath);
}

inline std::filesystem::path Find(const char* relativePath)
{
    std::error_code error;
    const auto directory = std::filesystem::current_path(error);
    if (const auto path = FindAncestorFile(directory, relativePath); !path.empty())
        return path;
    return FindFromExecutable(relativePath);
}

// The text uses LF, because a Windows checkout can have CRLF.
inline std::string ReadText(const std::string& relativePath)
{
    std::ifstream input(FindFromExecutable(relativePath.c_str()), std::ios::binary);
    std::string text{std::istreambuf_iterator<char>(input), {}};
    text.erase(std::remove(text.begin(), text.end(), '\r'), text.end());
    return text;
}

inline std::string ReadClientSource(const std::string& relativePath)
{
    return ReadText("SOURCE/CLIENT/TMProject748/" + relativePath);
}
}
