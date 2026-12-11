#pragma once

#include <filesystem>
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

inline std::filesystem::path FindFromExecutable(const char* relativePath)
{
    wchar_t executable[MAX_PATH]{};
    const auto length = GetModuleFileNameW(nullptr, executable, MAX_PATH);
    if (!length || length >= MAX_PATH)
        return {};
    return FindAncestorFile(std::filesystem::path(executable).parent_path(), relativePath);
}

inline std::filesystem::path Find(const char* relativePath)
{
    std::error_code error;
    const auto directory = std::filesystem::current_path(error);
    if (const auto path = FindAncestorFile(directory, relativePath); !path.empty())
        return path;
    return FindFromExecutable(relativePath);
}
}
