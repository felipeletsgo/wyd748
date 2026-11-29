#pragma once

namespace device_frame {
// Local ownership keeps early returns from abandoning a successfully opened scene.
template<class Renderer>
class Scene {
public:
    explicit Scene(Renderer& renderer) : renderer_(renderer) {}
    Scene(const Scene&) = delete;
    Scene& operator=(const Scene&) = delete;
    ~Scene() { if (open_) renderer_.Unlock(0); }
    bool Begin(int clear) {
        if (open_) return false;
        open_ = renderer_.Lock(clear) == 1;
        return open_;
    }
    bool End(int present) {
        if (!open_) return false;
        open_ = false;
        return renderer_.Unlock(present) == 1;
    }
private:
    Renderer& renderer_;
    bool open_ = false;
};
}
