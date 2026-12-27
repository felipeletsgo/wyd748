#pragma once

#include "MessageHeader.h"
#include <cstddef>
#include <cstdint>
#include <cstring>
#include <unordered_map>

// Merchant pricing policy v1 (0xE78), server-to-client snapshot binding a
// visible merchant ID to its pricing policy and city tax rate independently of
// the merchant's display label.
namespace merchant_price_policy
{
    constexpr unsigned short Opcode = 0xE78;
    constexpr unsigned short FieldSceneID = 0x7530;
    constexpr std::uint16_t Version = 1;

    constexpr std::uint8_t PolicyStandard = 0;
    constexpr std::uint8_t PolicyHellGateDionys = 1;
    // The price words of the shop list hold honor. Sales to the merchant pay gold.
    constexpr std::uint8_t PolicyHonor = 2;
    constexpr std::uint8_t MaxPolicy = PolicyHonor;
    constexpr std::uint8_t MaxTaxRate = 100;
    constexpr std::uint16_t MinMerchantID = 1000;

    struct Packet
    {
        MSG_STANDARD Header;
        std::uint16_t ContractVersion;
        std::uint16_t MerchantID;
        std::uint8_t Policy;
        std::uint8_t TaxRate;
        std::uint16_t Reserved;
    };
    static_assert(sizeof(Packet) == 20 &&
        offsetof(Packet, ContractVersion) == 12 &&
        offsetof(Packet, MerchantID) == 14 &&
        offsetof(Packet, Policy) == 16 &&
        offsetof(Packet, TaxRate) == 17 &&
        offsetof(Packet, Reserved) == 18,
        "Merchant price policy v1 ABI");

    struct Entry
    {
        std::uint8_t Policy = PolicyStandard;
        std::uint8_t TaxRate = 0;
    };

    inline bool Parse(const void* bytes, std::size_t size, Packet& out)
    {
        if (!bytes || size != sizeof(Packet))
            return false;
        Packet packet{};
        std::memcpy(&packet, bytes, sizeof(packet));
        if (packet.Header.Size != sizeof(Packet) ||
            packet.Header.Type != Opcode ||
            packet.Header.ID != FieldSceneID ||
            packet.ContractVersion != Version ||
            packet.MerchantID < MinMerchantID ||
            packet.Policy > MaxPolicy ||
            packet.TaxRate > MaxTaxRate ||
            packet.Reserved != 0)
            return false;
        out = packet;
        return true;
    }

    class ClientRegistry
    {
    public:
        void Clear() { entries_.clear(); }

        void Erase(unsigned int merchantID)
        {
            if (merchantID <= 0xFFFFu)
                entries_.erase(static_cast<std::uint16_t>(merchantID));
        }

        bool Apply(const void* bytes, std::size_t size)
        {
            Packet packet{};
            if (!Parse(bytes, size, packet))
                return false;
            entries_[packet.MerchantID] = Entry{packet.Policy, packet.TaxRate};
            return true;
        }

        bool Find(unsigned int merchantID, Entry& out) const
        {
            if (merchantID < MinMerchantID || merchantID > 0xFFFFu)
                return false;
            const auto it = entries_.find(static_cast<std::uint16_t>(merchantID));
            if (it == entries_.end())
                return false;
            out = it->second;
            return true;
        }

        bool Has(unsigned int merchantID) const
        {
            Entry ignored{};
            return Find(merchantID, ignored);
        }

        bool IsDionys(unsigned int merchantID) const
        {
            Entry entry{};
            return Find(merchantID, entry) && entry.Policy == PolicyHellGateDionys;
        }

        bool IsHonor(unsigned int merchantID) const
        {
            Entry entry{};
            return Find(merchantID, entry) && entry.Policy == PolicyHonor;
        }

    private:
        std::unordered_map<std::uint16_t, Entry> entries_{};
    };
}
