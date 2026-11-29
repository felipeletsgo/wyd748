#pragma once

#include <memory>
#include <utility>

// Meshes and controls retain CPU assets across recovery. Release their GPU
// objects with the frame's device, even if they are not visible at the time.
class DeviceResources11 {
public:
    DeviceResources11() = default;
    DeviceResources11(const DeviceResources11&) = delete;
    DeviceResources11& operator=(const DeviceResources11&) = delete;
    ~DeviceResources11() { Release(); }

    class Entry {
    public:
        Entry(void* storage, void (*release)(void*)) : storage_(storage), release_(release) {}
        Entry(const Entry&) = delete;
        Entry& operator=(const Entry&) = delete;
        ~Entry() { Detach(); }

        void Attach(DeviceResources11& resources)
        {
            Detach();
            next_ = resources.first_;
            if (next_)
                next_->link_ = &next_;
            resources.first_ = this;
            link_ = &resources.first_;
        }

        void Detach()
        {
            if (!link_)
                return;
            *link_ = next_;
            if (next_)
                next_->link_ = link_;
            link_ = nullptr;
            next_ = nullptr;
        }

    private:
        friend class DeviceResources11;
        void* storage_;
        void (*release_)(void*);
        Entry** link_ = nullptr; // The list slot that points to this entry.
        Entry* next_ = nullptr;
    };

    void Release()
    {
        while (first_) {
            auto* entry = first_;
            entry->Detach();
            entry->release_(entry->storage_);
        }
    }

private:
    Entry* first_ = nullptr;
};

template<class Resource>
class CachedDeviceResource11 {
public:
    Resource* Get() const { return resource_.get(); }

    void Store(DeviceResources11& resources, std::unique_ptr<Resource> resource)
    {
        entry_.Attach(resources);
        resource_ = std::move(resource);
    }

    void Reset()
    {
        entry_.Detach();
        resource_.reset();
    }

private:
    std::unique_ptr<Resource> resource_;
    DeviceResources11::Entry entry_{&resource_, [](void* storage) {
        static_cast<std::unique_ptr<Resource>*>(storage)->reset();
    }};
};
