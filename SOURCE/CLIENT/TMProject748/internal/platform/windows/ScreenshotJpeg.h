#pragma once
#include <windows.h>
#include <cstdint>
#include <vector>

// Publish a complete, numbered JPEG without replacing another capture.
HRESULT SaveNextBgr24Jpeg(const wchar_t* directory, UINT width, UINT height, const std::vector<std::uint8_t>& pixels);
