#pragma once

#include <d3d11.h>
#include <wrl/client.h>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <stdexcept>
#include <vector>

namespace render_test {
using Microsoft::WRL::ComPtr;
inline void Require(HRESULT status, const char* operation)
{
    if (SUCCEEDED(status)) return;
    std::fprintf(stderr, "%s: HRESULT 0x%08lX\n", operation, static_cast<unsigned long>(status));
    throw std::runtime_error(operation);
}

inline void Check(bool passed, const char* description)
{
    if (!passed) throw std::runtime_error(description);
}

template<UINT Width, UINT Height>
struct Offscreen {
    ComPtr<ID3D11Device> device;
    ComPtr<ID3D11DeviceContext> context;
    ComPtr<ID3D11Texture2D> color, readback;
    ComPtr<ID3D11DepthStencilView> depth;
    ComPtr<ID3D11RenderTargetView> target;

    explicit Offscreen(D3D_DRIVER_TYPE driver)
    {
        const D3D_FEATURE_LEVEL requested = D3D_FEATURE_LEVEL_11_0;
        D3D_FEATURE_LEVEL selected{};
        Require(D3D11CreateDevice(nullptr, driver, nullptr, D3D11_CREATE_DEVICE_BGRA_SUPPORT,
            &requested, 1, D3D11_SDK_VERSION, device.GetAddressOf(), &selected, context.GetAddressOf()),
            "Create native Direct3D 11 device");
        Check(selected == requested, "Expected feature level 11_0");
        ComPtr<IDXGIDevice> graphicsDevice;
        ComPtr<IDXGIAdapter> adapter;
        DXGI_ADAPTER_DESC description{};
        Require(device.As(&graphicsDevice), "Query DXGI device");
        Require(graphicsDevice->GetAdapter(adapter.GetAddressOf()), "Get DXGI adapter");
        Require(adapter->GetDesc(&description), "Identify adapter");
        std::printf("Feature level 11_0, %s, adapter: %ls\n",
            driver == D3D_DRIVER_TYPE_WARP ? "WARP" : "hardware", description.Description);

        D3D11_TEXTURE2D_DESC texture{};
        texture.Width = Width;
        texture.Height = Height;
        texture.MipLevels = texture.ArraySize = 1;
        texture.SampleDesc.Count = 1;
        texture.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
        texture.BindFlags = D3D11_BIND_RENDER_TARGET;
        Require(device->CreateTexture2D(&texture, nullptr, color.GetAddressOf()), "Create color target");
        Require(device->CreateRenderTargetView(color.Get(), nullptr, target.GetAddressOf()), "Create target view");

        texture.Usage = D3D11_USAGE_STAGING;
        texture.BindFlags = 0;
        texture.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        Require(device->CreateTexture2D(&texture, nullptr, readback.GetAddressOf()), "Create staging texture");

        texture.Format = DXGI_FORMAT_D16_UNORM;
        texture.Usage = D3D11_USAGE_DEFAULT;
        texture.CPUAccessFlags = 0;
        texture.BindFlags = D3D11_BIND_DEPTH_STENCIL;
        ComPtr<ID3D11Texture2D> depthTexture;
        Require(device->CreateTexture2D(&texture, nullptr, depthTexture.GetAddressOf()), "Create depth texture");
        Require(device->CreateDepthStencilView(depthTexture.Get(), nullptr, depth.GetAddressOf()), "Create depth view");
        const D3D11_VIEWPORT viewport{0, 0, Width, Height, 0, 1};
        context->RSSetViewports(1, &viewport);
    }

    void Begin(const float (&clearColor)[4])
    {
        context->OMSetRenderTargets(1, target.GetAddressOf(), depth.Get());
        context->ClearRenderTargetView(target.Get(), clearColor);
        context->ClearDepthStencilView(depth.Get(), D3D11_CLEAR_DEPTH, 1, 0);
    }

    std::vector<std::uint32_t> Read()
    {
        std::vector<std::uint32_t> pixels(Width * Height);
        context->OMSetRenderTargets(0, nullptr, nullptr);
        context->CopyResource(readback.Get(), color.Get());
        D3D11_MAPPED_SUBRESOURCE mapped{};
        Require(context->Map(readback.Get(), 0, D3D11_MAP_READ, 0, &mapped), "Read rendered image");
        for (UINT y = 0; y < Height; ++y)
            std::memcpy(pixels.data() + y * Width, static_cast<const char*>(mapped.pData) + y * mapped.RowPitch,
                Width * sizeof(pixels[0]));
        context->Unmap(readback.Get(), 0);
        return pixels;
    }
};

}
