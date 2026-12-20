#pragma once
#include <windows.h>
#include <string>

// Localized resources and the existing wire carry Windows-1252 bytes. Decode
// at the GDI boundary so drawing and geometry do not depend on the system ACP.
namespace resource_text {
inline bool Decode(const char* text, int length, std::wstring& result) {
    result.clear();
    if (!text || length < 0) return false;
    if (!length) return true;
    const int count = MultiByteToWideChar(1252, 0, text, length, nullptr, 0);
    if (!count) return false;
    result.resize(static_cast<std::size_t>(count));
    return MultiByteToWideChar(1252, 0, text, length, &result[0], count) == count;
}
inline BOOL Draw(HDC dc, int x, int y, const char* text, int length) {
    std::wstring decoded;
    return Decode(text, length, decoded) &&
        TextOutW(dc, x, y, decoded.c_str(), static_cast<int>(decoded.size()));
}
inline BOOL Measure(HDC dc, const char* text, int length, SIZE* size) {
    if (!size) return FALSE;
    *size = {};
    std::wstring decoded;
    return Decode(text, length, decoded) &&
        GetTextExtentPoint32W(dc, decoded.c_str(), static_cast<int>(decoded.size()), size);
}

// Use the same Windows-1252 bytes and 42-glyph GDI runs as TMFont2.
inline int PromptWidth(HDC dc, const char* text, int length) {
    int width = 0;
    for (int offset = 0; offset < length; offset += 42) {
        SIZE size{};
        const int count = length - offset > 42 ? 42 : length - offset;
        if (!Measure(dc, text + offset, count, &size))
            return length * 6;
        width += size.cx;
    }
    return width;
}

inline int PromptBreak(HDC dc, const char* text, int length, int width) {
    // Each SText can render two runs. Leave enough space for the second row.
    int low = 0, high = length < 84 ? length : 84;
    while (low < high) {
        const int end = (low + high + 1) / 2;
        if (PromptWidth(dc, text, end) <= width)
            low = end;
        else
            high = end - 1;
    }
    if (low == length) return length;
    const int minimum = length > 84 ? length - 84 : 1;
    for (int end = low; end >= minimum; --end)
        if (text[end] == ' ' || text[end - 1] == ' ') return end;
    return low < minimum ? minimum : low;
}
}
