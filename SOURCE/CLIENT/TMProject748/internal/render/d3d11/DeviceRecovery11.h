#pragma once

#include <dxgi.h>

inline bool IsDeviceLoss11(HRESULT result)
{
    return result == DXGI_ERROR_DEVICE_REMOVED || result == DXGI_ERROR_DEVICE_RESET;
}

inline HRESULT RecordUploadResult11(HRESULT result, HRESULT& frameResult)
{
    if (SUCCEEDED(frameResult) && IsDeviceLoss11(result))
        frameResult = result;
    return result;
}

template<class Draw>
void DrawIfFrameReady11(HRESULT& frameResult, Draw draw)
{
    if (SUCCEEDED(frameResult))
        frameResult = draw();
}

// Count failed generations until a frame presents. Space reopen attempts
// across game-loop iterations so window messages and input keep flowing.
class DeviceRecovery11 {
public:
    bool Pending() const { return failures_ != 0; }
    bool Ready(DWORD now) const { return !Pending() || now - lastFailure_ >= failures_ * 250u; }
    void Presented() { failures_ = 0; }

    HRESULT Failure(HRESULT result, HRESULT reason, DWORD now, bool reopening)
    {
        if (SUCCEEDED(result)) return result;
        if (!(reopening && Pending()) && !IsDeviceLoss11(result) && SUCCEEDED(reason)) return result;
        if (failures_ >= MaxRetries) return result;
        ++failures_;
        lastFailure_ = now;
        return S_FALSE;
    }
    static constexpr unsigned MaxRetries = 3;

private:
    unsigned failures_ = 0;
    DWORD lastFailure_ = 0;
};
