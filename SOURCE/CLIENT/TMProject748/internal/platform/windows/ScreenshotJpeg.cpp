// Isolated from the precompiled header: the project's legacy macros break the
// DXGI types that wincodec.h includes.
#include <windows.h>
#include <wincodec.h>
#include <climits>
#include <cwchar>
#include "ScreenshotJpeg.h"

#pragma comment(lib, "windowscodecs.lib")

namespace {
template<class Interface>
struct Owned {
	Interface* value = nullptr;
	Owned() = default;
	Owned(const Owned&) = delete;
	Owned& operator=(const Owned&) = delete;
	~Owned() { if (value) value->Release(); }
};

HRESULT EncodeBgr24Jpeg(IWICImagingFactory* factory, const wchar_t* path, UINT width, UINT height,
	const std::vector<std::uint8_t>& pixels)
{
	Owned<IWICStream> stream;
	HRESULT hr = factory->CreateStream(&stream.value);
	if (SUCCEEDED(hr)) hr = stream.value->InitializeFromFilename(path, GENERIC_WRITE);
	Owned<IWICBitmapEncoder> encoder;
	if (SUCCEEDED(hr)) hr = factory->CreateEncoder(GUID_ContainerFormatJpeg, nullptr, &encoder.value);
	if (SUCCEEDED(hr)) hr = encoder.value->Initialize(stream.value, WICBitmapEncoderNoCache);
	Owned<IWICBitmapFrameEncode> frame;
	Owned<IPropertyBag2> options;
	if (SUCCEEDED(hr)) hr = encoder.value->CreateNewFrame(&frame.value, &options.value);
	if (SUCCEEDED(hr)) hr = frame.value->Initialize(options.value);
	if (SUCCEEDED(hr)) hr = frame.value->SetSize(width, height);
	WICPixelFormatGUID format = GUID_WICPixelFormat24bppBGR;
	if (SUCCEEDED(hr)) hr = frame.value->SetPixelFormat(&format);
	if (SUCCEEDED(hr) && format != GUID_WICPixelFormat24bppBGR) hr = WINCODEC_ERR_UNSUPPORTEDPIXELFORMAT;
	if (SUCCEEDED(hr)) hr = frame.value->WritePixels(height, width * 3, static_cast<UINT>(pixels.size()),
		const_cast<BYTE*>(pixels.data()));
	if (SUCCEEDED(hr)) hr = frame.value->Commit();
	if (SUCCEEDED(hr)) hr = encoder.value->Commit();
	return hr;
}
}

HRESULT SaveNextBgr24Jpeg(const wchar_t* directory, UINT width, UINT height, const std::vector<std::uint8_t>& pixels)
{
	if (!directory || !*directory || !width || !height || width > UINT_MAX / 3 || pixels.size() > UINT_MAX ||
		pixels.size() != static_cast<std::uint64_t>(width * 3) * height)
		return E_INVALIDARG;
	if (std::wcslen(directory) > MAX_PATH - _countof(L"\\Capture0000.jpg"))
		return HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE);
	if (!CreateDirectoryW(directory, nullptr))
	{
		const DWORD error = GetLastError();
		if (error != ERROR_ALREADY_EXISTS)
			return HRESULT_FROM_WIN32(error);
	}

	const HRESULT com = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
	if (FAILED(com) && com != RPC_E_CHANGED_MODE) return com;
	wchar_t temporary[MAX_PATH]{};
	if (!GetTempFileNameW(directory, L"wyd", 0, temporary))
	{
		const HRESULT result = HRESULT_FROM_WIN32(GetLastError());
		if (SUCCEEDED(com)) CoUninitialize();
		return result;
	}
	HRESULT hr;
	{
		Owned<IWICImagingFactory> factory;
		hr = CoCreateInstance(CLSID_WICImagingFactory, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&factory.value));
		if (SUCCEEDED(hr)) hr = EncodeBgr24Jpeg(factory.value, temporary, width, height, pixels);
	}
	if (SUCCEEDED(com)) CoUninitialize();
	if (SUCCEEDED(hr))
	{
		for (int index = 0; index <= 9999; ++index)
		{
			wchar_t path[MAX_PATH]{};
			swprintf_s(path, L"%ls\\Capture%04d.jpg", directory, index);
			if (MoveFileW(temporary, path))
				return S_OK;

			// Another client can publish the same number while WIC is writing.
			const DWORD error = GetLastError();
			hr = HRESULT_FROM_WIN32(error);
			if (error != ERROR_ALREADY_EXISTS && error != ERROR_FILE_EXISTS)
				break;
		}
	}
	DeleteFileW(temporary);
	return hr;
}
