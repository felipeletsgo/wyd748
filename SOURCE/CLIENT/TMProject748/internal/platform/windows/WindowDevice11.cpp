#include "WindowDevice11.h"

#include <cstring>

using Microsoft::WRL::ComPtr;

namespace {
HRESULT CreateSwapChain(ID3D11Device* device, HWND window, IDXGISwapChain1** swapChain,
    adapter_quirks::Detected& quirks)
{
    ComPtr<IDXGIDevice> graphicsDevice;
    HRESULT status = device->QueryInterface(IID_PPV_ARGS(graphicsDevice.GetAddressOf()));
    if (FAILED(status)) return status;

    ComPtr<IDXGIAdapter> adapter;
    status = graphicsDevice->GetAdapter(adapter.GetAddressOf());
    if (FAILED(status)) return status;

    DXGI_ADAPTER_DESC adapterInfo{};
    status = adapter->GetDesc(&adapterInfo);
    if (FAILED(status)) return status;
    quirks = adapter_quirks::Classify(adapterInfo.Description, adapterInfo.VendorId);

    ComPtr<IDXGIFactory2> factory;
    status = adapter->GetParent(IID_PPV_ARGS(factory.GetAddressOf()));
    if (FAILED(status)) return status;

    DXGI_SWAP_CHAIN_DESC1 description{};
    description.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
    description.SampleDesc.Count = 1;
    description.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
    description.BufferCount = 2;
    description.SwapEffect = DXGI_SWAP_EFFECT_FLIP_DISCARD;
    status = factory->CreateSwapChainForHwnd(device, window, &description, nullptr, nullptr, swapChain);
    if (FAILED(status)) return status;
    return factory->MakeWindowAssociation(window, DXGI_MWA_NO_ALT_ENTER);
}
}

WindowDevice11::~WindowDevice11()
{
    Close();
}

HRESULT WindowDevice11::Open(HWND window, D3D_DRIVER_TYPE driver)
{
    if (!IsWindow(window)) return HRESULT_FROM_WIN32(ERROR_INVALID_WINDOW_HANDLE);
    if (device_) return DXGI_ERROR_INVALID_CALL;

    constexpr D3D_FEATURE_LEVEL featureLevel = D3D_FEATURE_LEVEL_11_0;
    HRESULT status = D3D11CreateDevice(nullptr, driver, nullptr, D3D11_CREATE_DEVICE_BGRA_SUPPORT,
        &featureLevel, 1, D3D11_SDK_VERSION, device_.GetAddressOf(), nullptr, context_.GetAddressOf());
    if (SUCCEEDED(status)) status = CreateSwapChain(device_.Get(), window, swapChain_.GetAddressOf(), quirks_);
    if (FAILED(status)) {
        Close();
        return status;
    }
    window_ = window;
    return S_OK;
}

void WindowDevice11::ReleaseTargets()
{
    context_->OMSetRenderTargets(0, nullptr, nullptr);
    depth_.Reset();
    target_.Reset();
    color_.Reset();
    staging_.Reset();
    width_ = 0;
    height_ = 0;
}

void WindowDevice11::Close()
{
    if (context_) {
        ReleaseTargets();
        context_->ClearState();
        swapChain_.Reset();
        // Finish deferred release before creating another flip chain for this HWND.
        context_->Flush();
    }
    context_.Reset();
    device_.Reset();
    window_ = nullptr;
    frameOpen_ = false;
}

HRESULT WindowDevice11::CreateTargets()
{
    ComPtr<ID3D11Texture2D> color;
    HRESULT status = swapChain_->GetBuffer(0, IID_PPV_ARGS(color.GetAddressOf()));
    if (FAILED(status)) return status;

    ComPtr<ID3D11RenderTargetView> target;
    status = device_->CreateRenderTargetView(color.Get(), nullptr, target.GetAddressOf());
    if (FAILED(status)) return status;

    D3D11_TEXTURE2D_DESC description{};
    color->GetDesc(&description);
    description.Format = DXGI_FORMAT_D16_UNORM;
    description.BindFlags = D3D11_BIND_DEPTH_STENCIL;
    description.MiscFlags = 0;
    ComPtr<ID3D11Texture2D> depthTexture;
    status = device_->CreateTexture2D(&description, nullptr, depthTexture.GetAddressOf());
    if (FAILED(status)) return status;

    status = device_->CreateDepthStencilView(depthTexture.Get(), nullptr, depth_.GetAddressOf());
    if (FAILED(status)) return status;
    color_.Swap(color);
    target_.Swap(target);
    width_ = description.Width;
    height_ = description.Height;
    return S_OK;
}

HRESULT WindowDevice11::BeginFrame(const float (&clearColor)[4])
{
    if (!swapChain_ || frameOpen_) return DXGI_ERROR_INVALID_CALL;
    RECT client{};
    if (!GetClientRect(window_, &client)) return HRESULT_FROM_WIN32(ERROR_INVALID_WINDOW_HANDLE);
    if (IsIconic(window_) || !IsWindowVisible(window_) || IsRectEmpty(&client)) return S_FALSE;

    const auto width = static_cast<UINT>(client.right - client.left);
    const auto height = static_cast<UINT>(client.bottom - client.top);
    if (width != width_ || height != height_) {
        DXGI_SWAP_CHAIN_DESC1 buffers{};
        HRESULT status = swapChain_->GetDesc1(&buffers);
        if (FAILED(status)) return status;
        if (width != buffers.Width || height != buffers.Height) {
            ReleaseTargets();
            status = swapChain_->ResizeBuffers(0, width, height, DXGI_FORMAT_UNKNOWN, 0);
            if (FAILED(status)) return status;
        }
        status = CreateTargets();
        if (FAILED(status)) return status;
    }

    const D3D11_VIEWPORT viewport{0, 0, static_cast<float>(width_), static_cast<float>(height_), 0, 1};
    context_->RSSetViewports(1, &viewport);
    context_->OMSetRenderTargets(1, target_.GetAddressOf(), depth_.Get());
    context_->ClearRenderTargetView(target_.Get(), clearColor);
    context_->ClearDepthStencilView(depth_.Get(), D3D11_CLEAR_DEPTH, 1, 0);
    frameOpen_ = true;
    return S_OK;
}

HRESULT WindowDevice11::Present()
{
    if (!frameOpen_) return DXGI_ERROR_INVALID_CALL;
    frameOpen_ = false;
    return swapChain_->Present(1, 0);
}

HRESULT WindowDevice11::ReadFrame(std::vector<std::uint32_t>& pixels)
{
    if (!frameOpen_) return DXGI_ERROR_INVALID_CALL;
    if (!staging_) {
        D3D11_TEXTURE2D_DESC description{};
        color_->GetDesc(&description);
        description.Usage = D3D11_USAGE_STAGING;
        description.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        description.BindFlags = 0;
        description.MiscFlags = 0;
        const HRESULT status = device_->CreateTexture2D(&description, nullptr, staging_.GetAddressOf());
        if (FAILED(status)) return status;
    }

    pixels.resize(static_cast<size_t>(width_) * height_);
    context_->CopyResource(staging_.Get(), color_.Get());
    D3D11_MAPPED_SUBRESOURCE mapped{};
    const HRESULT status = context_->Map(staging_.Get(), 0, D3D11_MAP_READ, 0, &mapped);
    if (FAILED(status)) return status;
    for (UINT y = 0; y < height_; ++y) {
        const auto* row = static_cast<const char*>(mapped.pData) + static_cast<size_t>(y) * mapped.RowPitch;
        std::memcpy(pixels.data() + static_cast<size_t>(y) * width_, row, width_ * sizeof(pixels[0]));
    }
    context_->Unmap(staging_.Get(), 0);
    return S_OK;
}
