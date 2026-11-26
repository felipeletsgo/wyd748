#pragma once
#include "MessageHeader.h"
#include <cstddef>
#include <cstdint>
#include <cstring>

namespace drop_list {
constexpr unsigned short QueryOpcode=0x7F41, ResultOpcode=0x7F42;
constexpr unsigned int ChanceScale=1000000000u, PageSize=10;
constexpr std::uint16_t LegacyVersion = 1, CatalogVersion = 2;
constexpr std::uint8_t Monsters = 0, Items = 1, MonsterDrops = 2, ItemSources = 3;
struct Query {
    MSG_STANDARD Header;
    std::uint16_t Version; std::uint8_t Mode, Reserved;
    std::uint32_t ID, Offset;
    char Text[64]; unsigned char Items[816];

    void SetSelection(std::uint64_t selection) {
        for (std::size_t i = 0; i < sizeof(selection); ++i)
            Text[i] = static_cast<char>(selection >> (i * 8));
    }
};
struct Row {
    std::uint16_t Item, Flags;
    std::uint32_t SelectionLow, Base, Current, SelectionHigh;
    char Monster[48];

    std::uint64_t MonsterSelection() const {
        return (static_cast<std::uint64_t>(SelectionHigh) << 32) | SelectionLow;
    }
};
struct Result {
    MSG_STANDARD Header;
    std::uint16_t Version; std::uint8_t Mode, Status;
    std::uint32_t ID, Offset, Total;
    std::int32_t Bonus;
    std::uint16_t Count, Reserved;
    Row Rows[10];
};
static_assert(sizeof(Query)==904 && offsetof(Query,Text)==24 && offsetof(Query,Items)==88,"drop query ABI");
static_assert(sizeof(Row)==68 && offsetof(Row,SelectionLow)==4 && offsetof(Row,SelectionHigh)==16 &&
    offsetof(Row,Monster)==20,"drop row ABI");
static_assert(sizeof(Result)==716 && offsetof(Result,Rows)==36,"drop result ABI");
inline bool Parse(const void* bytes,std::size_t size,Result& out) {
    if(!bytes || size!=sizeof(Result)) return false;
    Result p{}; std::memcpy(&p,bytes,sizeof(p));
    if(p.Header.Size!=sizeof(p) || p.Header.Type!=ResultOpcode || p.Header.ID!=0x7530 ||
        (p.Version!=LegacyVersion && p.Version!=CatalogVersion) || p.Mode>ItemSources ||
        (p.Version==LegacyVersion && p.Mode>Items) || p.Status>1 || !p.ID || p.Reserved || p.Count>PageSize ||
        p.Offset%PageSize || p.Offset>p.Total || p.Count>p.Total-p.Offset || (p.Status && p.Count)) return false;
    for(unsigned int i=0;i<PageSize;++i) {
        const Row& r=p.Rows[i];
        if(i>=p.Count) { Row empty{}; if(std::memcmp(&r,&empty,sizeof(r))) return false; continue; }
        const bool validItem = r.Item > 0 && r.Item < 6500;
        if (p.Version == CatalogVersion && p.Mode == Monsters) {
            if (r.Item || r.Flags || r.Base || r.Current || !r.SelectionLow || !r.SelectionHigh ||
                !r.Monster[0] || !std::memchr(r.Monster, 0, sizeof(r.Monster))) return false;
        } else if (p.Version == CatalogVersion && p.Mode == Items) {
            const Row expected{r.Item};
            if (!validItem || std::memcmp(&r, &expected, sizeof(r))) return false;
        } else if (!validItem || !r.Flags || (r.Flags&~15u) || r.MonsterSelection() ||
            r.Base>ChanceScale || r.Current>ChanceScale || !std::memchr(r.Monster,0,sizeof(r.Monster))) return false;
    }
    out=p; return true;
}

class PendingQuery {
public:
    unsigned int Start(unsigned char mode, std::uint16_t version = LegacyVersion) {
        if (++sequence_ == 0) ++sequence_;
        Begin(sequence_, mode, version); return sequence_;
    }
    void Begin(unsigned int id, unsigned char mode, std::uint16_t version = LegacyVersion) {
        id_ = id; mode_ = mode; version_ = version;
    }
    void Reset() { id_=0; }
    bool IsPending() const { return id_!=0; }
    bool Consume(const Result& result) {
        if(!id_ || result.ID!=id_ || result.Mode!=mode_ || result.Version!=version_) return false;
        Reset();return true;
    }
private:
    unsigned int id_{};
    unsigned int sequence_{};
    unsigned char mode_{};
    std::uint16_t version_{};
};
}
