#pragma once

#include <algorithm>

// Keep rendering, hit tests and camera picking in the configured resolution.
struct ViewportLayout11 {
    float x;
    float y;
    float scale;

    static ViewportLayout11 Fit(unsigned width, unsigned height, unsigned clientWidth, unsigned clientHeight)
    {
        if (!width || !height || !clientWidth || !clientHeight) return {};
        const float scale = (std::min)(static_cast<float>(clientWidth) / width,
            static_cast<float>(clientHeight) / height);
        return {(clientWidth - width * scale) / 2, (clientHeight - height * scale) / 2, scale};
    }

    bool MapPoint(int clientX, int clientY, unsigned width, unsigned height, int& logicalX, int& logicalY) const
    {
        if (scale > 0) {
            const float xInCanvas = (clientX - x) / scale;
            const float yInCanvas = (clientY - y) / scale;
            if (xInCanvas >= 0 && xInCanvas < width && yInCanvas >= 0 && yInCanvas < height) {
                logicalX = static_cast<int>(xInCanvas);
                logicalY = static_cast<int>(yInCanvas);
                return true;
            }
        }
        logicalX = -1;
        logicalY = -1;
        return false;
    }
};
