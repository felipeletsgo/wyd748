#pragma once

#include "AdapterQuirks.h"
#include <d3d11.h>
#include <dxgi1_4.h>
#include <wrl/client.h>
#include <cstdint>
#include <vector>

// Keep the window and immediate context on the render thread. Release the
// caller's device resources before closing and reopening after device loss.
class WindowDevice11 {
public:
    WindowDevice11() = default;
    ~WindowDevice11();
    WindowDevice11(const WindowDevice11&) = delete;
    WindowDevice11& operator=(const WindowDevice11&) = delete;

    HRESULT Open(HWND window, D3D_DRIVER_TYPE driver);
    void Close();
    const adapter_quirks::Detected& AdapterQuirks() const { return quirks_; }

    // S_FALSE skips the frame while the window is hidden or minimized.
    HRESULT BeginFrame(const float (&clearColor)[4]);
    void CancelFrame() { frameOpen_ = false; }
    void ClearDepth() { context_->ClearDepthStencilView(depth_.Get(), D3D11_CLEAR_DEPTH, 1.0f, 0); }
    HRESULT Present();
    // Capture before Present. Pixels use BGRA byte order, top row first.
    HRESULT ReadFrame(std::vector<std::uint32_t>& pixels);

    ID3D11Device* Device() const { return device_.Get(); }
    ID3D11DeviceContext* Context() const { return context_.Get(); }
    UINT Width() const { return width_; }
    UINT Height() const { return height_; }

private:
    HRESULT CreateTargets();
    void ReleaseTargets();

    adapter_quirks::Detected quirks_{};
    HWND window_ = nullptr;
    UINT width_ = 0;
    UINT height_ = 0;
    bool frameOpen_ = false;
    Microsoft::WRL::ComPtr<ID3D11Device> device_;
    Microsoft::WRL::ComPtr<ID3D11DeviceContext> context_;
    Microsoft::WRL::ComPtr<IDXGISwapChain1> swapChain_;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> color_;
    Microsoft::WRL::ComPtr<ID3D11RenderTargetView> target_;
    Microsoft::WRL::ComPtr<ID3D11DepthStencilView> depth_;
    Microsoft::WRL::ComPtr<ID3D11Texture2D> staging_;
};
