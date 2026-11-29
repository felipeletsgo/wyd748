#pragma once

#include <d3d11.h>
#include <wrl/client.h>
#include <optional>
#include "DeviceRecovery11.h"

// Multiple visible tiles can request the same missing texture in one frame.
class TerrainTexture11 {
public:
    template<class Load>
    ID3D11ShaderResourceView* Get(DWORD now, HRESULT& frameResult, Load load)
    {
        if (FAILED(frameResult)) return nullptr;
        if (view_ || (failedAt_ && now - *failedAt_ < RetryMs)) return view_.Get();
        Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> loaded;
        const HRESULT result = RecordUploadResult11(load(loaded.GetAddressOf()), frameResult);
        if (SUCCEEDED(result) && loaded) {
            view_.Swap(loaded);
            failedAt_.reset();
        } else if (!IsDeviceLoss11(result)) {
            failedAt_ = now;
        }
        return view_.Get();
    }

    void Expire() { view_.Reset(); }
    static constexpr DWORD RetryMs = 1000;

private:
    Microsoft::WRL::ComPtr<ID3D11ShaderResourceView> view_;
    std::optional<DWORD> failedAt_;
};
