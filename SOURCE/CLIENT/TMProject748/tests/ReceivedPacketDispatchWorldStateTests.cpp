#include "ReceivedPacketDispatchTestSupport.h"
#include "../internal/application/DropSearchText.h"

// ReceivedPacketDispatch tests: WorldState. Split from ReceivedPacketDispatchTests.cpp.
int RunReceivedPacketDispatchWorldStateTests(int& checks)
{
    int failures = 0;
    const auto check = [&](bool ok, const char* name) {
        ++checks;
        if (!ok) {
            ++failures;
            std::fprintf(stderr, "FAIL: %s\n", name);
        }
    };

    check(drop_search::Key("Po\xe7\xe3o_M\xc1GICA")=="pocao magica",
        "localized item matching folds accents and underscores");
    check(drop_search::Key(nullptr).empty(),"missing item caption is safe");
    check(drop_search::Key("  Po\xe7\xe3o_\t_M\xc1GICA \r\n")=="pocao magica",
        "localized searches trim and collapse whitespace like the server");
    check(drop_search::Key(" \t\r\n").empty(),"whitespace-only search is an empty search");
    // Drop search is a coordinated, bounded result; reject it before scene delivery.
    drop_list::Result drop{};
    drop.Header.Size=sizeof(drop);drop.Header.Type=drop_list::ResultOpcode;drop.Header.ID=0x7530;
    drop.Version=1;drop.ID=42;drop.Total=1;drop.Count=1;
    drop.Rows[0].Item=412;drop.Rows[0].Flags=1;
    drop.Rows[0].Base=31250;drop.Rows[0].Current=62500;
    std::memcpy(drop.Rows[0].Monster,"Skeleton",9);
    drop_list::Result parsed{};
    check(drop_list::Parse(&drop,sizeof(drop),parsed),"drop result parses its complete v1 ABI");
    check(received_packet::CanDispatch({drop_list::ResultOpcode,reinterpret_cast<const char*>(&drop),sizeof(drop)}),
        "drop result reaches scene dispatch");
    for(std::size_t n=0;n<sizeof(drop);++n)
        check(!drop_list::Parse(&drop,n,parsed),"drop result rejects truncated frames");
    drop_list::PendingQuery pending;
    pending.Begin(drop.ID,drop.Mode);
    auto stale=drop;stale.ID--;
    check(!pending.Consume(stale) && pending.IsPending(),"old search reply preserves the pending request");
    stale=drop;stale.Mode=1;
    check(!pending.Consume(stale),"another search mode cannot consume a pending request");
    check(pending.Consume(drop) && !pending.IsPending(),"matching search reply is consumed once");
    check(!pending.Consume(drop),"search reply replay is ignored");
    pending.Begin(drop.ID,drop.Mode);pending.Reset();
    check(!pending.Consume(drop),"closed or expired search ignores late replies");
    const auto first=pending.Start(drop.Mode);
    pending.Reset();
    const auto reopened=pending.Start(drop.Mode);
    stale=drop;stale.ID=first;
    check(first && reopened && first!=reopened && !pending.Consume(stale) && pending.IsPending(),
        "closing and reopening in one clock tick cannot reuse a search identity");
    stale.ID=reopened;
    check(pending.Consume(stale),"a reopened search accepts only its own reply");
    auto invalid=drop;invalid.Count=11;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"drop row limit enforced");
    invalid=drop;invalid.Rows[0].Item=6500;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"drop item bound enforced");
    invalid=drop;invalid.Rows[0].Base=drop_list::ChanceScale+1;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"drop chance bound enforced");
    invalid=drop;invalid.Rows[1].Item=412;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"unused drop rows must be zero");
    invalid=drop;invalid.Offset=10;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"drop page cannot exceed total");
    invalid=drop;std::memset(invalid.Rows[0].Monster,'x',48);
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"drop names need a terminator");
    invalid=drop;invalid.Version=3;
    check(!drop_list::Parse(&invalid,sizeof(invalid),parsed),"unknown drop version rejected");

    auto catalog = drop;
    catalog.Version = drop_list::CatalogVersion;
    catalog.Rows[0] = {};
    catalog.Rows[0].SelectionLow = 0xABCDEF01u;
    catalog.Rows[0].SelectionHigh = 0x12345678u;
    std::memcpy(catalog.Rows[0].Monster, "Skeleton", 9);
    check(drop_list::Parse(&catalog, sizeof(catalog), parsed) &&
        parsed.Rows[0].MonsterSelection() == 0x12345678ABCDEF01ull &&
        received_packet::CanDispatch({drop_list::ResultOpcode, reinterpret_cast<const char*>(&catalog), sizeof(catalog)}),
        "monster catalog carries a complete selection but no relationship");
    invalid = catalog; invalid.Rows[0].SelectionHigh = 0;
    check(!drop_list::Parse(&invalid, sizeof(invalid), parsed), "a monster selection needs a generation");
    invalid = catalog; invalid.Rows[0].Item = 412;
    check(!drop_list::Parse(&invalid, sizeof(invalid), parsed), "a monster catalog cannot include an item");
    pending.Begin(catalog.ID, catalog.Mode, catalog.Version);
    check(!pending.Consume(drop) && pending.Consume(catalog), "a legacy reply cannot consume a catalog request");

    auto items = catalog;
    items.Mode = drop_list::Items;
    items.Rows[0] = {};
    items.Rows[0].Item = 412;
    check(drop_list::Parse(&items, sizeof(items), parsed), "the item catalog carries only the exact item ID");
    invalid = items; invalid.Rows[0].Current = 1;
    check(!drop_list::Parse(&invalid, sizeof(invalid), parsed), "the item catalog rejects detail fields");
    auto detail = drop;
    detail.Version = drop_list::CatalogVersion;
    detail.Mode = drop_list::ItemSources;
    check(drop_list::Parse(&detail, sizeof(detail), parsed), "item sources keep the original chance fields");
    pending.Begin(detail.ID, detail.Mode, detail.Version);
    check(!pending.Consume(items) && pending.Consume(detail), "a catalog reply cannot replace its detail view");

    drop_list::Query selected{};
    selected.SetSelection(0x12345678ABCDEF01ull);
    const unsigned char selectionBytes[] = {0x01, 0xEF, 0xCD, 0xAB, 0x78, 0x56, 0x34, 0x12};
    check(std::memcmp(selected.Text, selectionBytes, sizeof(selectionBytes)) == 0 && selected.Text[8] == 0 &&
        selected.Items[0] == 0, "detail queries encode an exact little-endian selection with zero padding");

    // The guard timers follow the sixteen affects of the base frame.
    std::array<char, kUpdateAffectPacketSize> updateAffect{};
    updateAffect[0] = static_cast<char>(kUpdateAffectPacketSize);
    updateAffect[4] = static_cast<char>(MSG_UpdateAffect_Opcode & 0xFF);
    updateAffect[5] = static_cast<char>((MSG_UpdateAffect_Opcode >> 8) & 0xFF);
    std::array<char, kGuardAffectPacketSize> guardAffect{};
    std::copy_n(updateAffect.data(), kUpdateAffectPacketSize, guardAffect.data());
    guardAffect[0] = static_cast<char>(kGuardAffectPacketSize);
    guardAffect[kUpdateAffectPacketSize] = 0x10;
    guardAffect[kUpdateAffectPacketSize + 1] = 0x0e;
    guardAffect[kUpdateAffectPacketSize + 4] = 1;
    const auto guardView = PacketView{MSG_UpdateAffect_Opcode, guardAffect.data(), guardAffect.size()};
    GuardTimers timers{};
    check(received_packet::CanDispatch(guardView) &&
        ReadGuardTimers(guardAffect.data(), guardAffect.size(), timers) &&
        timers == GuardTimers{3600, 1}, "UpdateAffect parses the two guard timers");
    ++guardAffect[kUpdateAffectPacketSize];
    check(!received_packet::CanDispatch(guardView), "UpdateAffect rejects timers over one hour");
    check(ReadGuardTimers(updateAffect.data(), kUpdateAffectPacketSize, timers) &&
        timers == GuardTimers{}, "legacy UpdateAffect clears both guard timers");

    return failures;
}
