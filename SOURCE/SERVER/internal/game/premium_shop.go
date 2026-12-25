package game

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// Premium shop and donate balance, EXTENSAO_COORDENADA v1/v3/v4
// (DOCS/protocol/premium-shop.md).

const (
	// premiumMerchantFace is the face item of Premium_Trader_Nell, the NPC the
	// native 7.48 client classifies as the premium merchant.
	premiumMerchantFace = model.PremiumMerchantFace
	// donateCounter is the volatile counter name that credits the account-wide
	// donate balance instead of a per-character counter (Wyden coins).
	donateCounter        = "donate"
	premiumPollInterval  = 10 * time.Second
	premiumPollTimeout   = 3 * time.Second
	premiumCreditBatch   = 200
	premiumUnavailable   = "The premium shop is not available on this server."
	premiumShopChanged   = "The shop changed. Please open it again."
	premiumNotEnough     = "You do not have enough donate."
	premiumPurchaseError = "The purchase could not be completed."
)

// premiumStore is implemented by the PostgreSQL store.
type premiumStore interface {
	LoadPremiumCatalog(context.Context) (store.PremiumCatalog, error)
	SavePremiumCatalog(context.Context, uint32, []store.PremiumCatalogEntry, string) (store.PremiumCatalog, error)
	AddDonateCredit(context.Context, store.DonateCredit) (store.DonateCredit, bool, error)
	PollDonateCredits(context.Context, []string, int, store.DonateCreditCursor) ([]store.DonateCredit, store.DonateCreditCursor, error)
	DonateSummaryPage(context.Context, string, int, int64) (store.DonateSummary, error)
	criticalDonateStore
}

// premiumEvent carries a poll result or staff notification to the World.
type premiumEvent struct {
	catalog      *store.PremiumCatalog
	credits      []store.DonateCredit
	poll         bool
	creditCursor *store.DonateCreditCursor
}

// premiumBackend reports whether this server can run the premium shop: the
// store must provide the donate adapters and writes must go through the
// critical coordinator, which commits balance and items together.
func (w *World) premiumBackend() (premiumStore, bool) {
	backend, ok := w.store.(premiumStore)
	return backend, ok && w.criticalWrites != nil
}

func isPremiumMerchant(def *model.NPCDef) bool {
	return def != nil && !def.IsMonster() && def.Equip.Rosto.Index == premiumMerchantFace
}

// isDonateCoinRule marks the Wyden coins: a grant_counter whose only counter
// is the account donate balance.
func isDonateCoinRule(rule model.VolatileRule) bool {
	if rule.Action != "grant_counter" || len(rule.Counters) != 1 {
		return false
	}
	_, ok := rule.Counters[donateCounter]
	return ok
}

// premiumEntry resolves a shop cell against the current catalog.
func (w *World) premiumEntry(slot int) (store.PremiumCatalogEntry, bool) {
	for _, entry := range w.premiumCatalog.Entries {
		if entry.Slot == slot {
			return entry, true
		}
	}
	return store.PremiumCatalogEntry{}, false
}

func (w *World) openPremiumShop(s *net.Session, p *Player, m *Mob) {
	if _, ok := w.premiumBackend(); !ok {
		s.Send(wire.MessagePanel(w.tr(premiumUnavailable)))
		return
	}
	// An empty catalog still opens the (empty) window and shows the balance.
	var items [wire.PremiumShopSlots]model.Item
	var prices [wire.PremiumShopSlots]uint32
	var categories [wire.PremiumShopSlots]uint8
	for _, entry := range w.premiumCatalog.Entries {
		items[entry.Slot] = model.Item{Index: entry.Item.Index, Eff: entry.Item.Eff}
		prices[entry.Slot] = entry.Price
		categories[entry.Slot] = entry.Category
	}
	p.PremiumNPC, p.PremiumVersion = m.ID, w.premiumCatalog.Version
	w.offerShop(p, m, items[:], 0, wire.ShopPremium)
	s.Send(wire.PremiumCategorizedShopState(p.ID, w.premiumCatalog.Version, p.Account.Donate, prices, categories))
	log.Printf("[#%d] premium shop opened: %q catalog v%d balance=%d", s.ID, m.Def.Name, w.premiumCatalog.Version, p.Account.Donate)
}

// The high-water mark survives shop reopenings for this player connection.
// Lower IDs never execute; an equal ID can only replay its original result.
type premiumPurchaseReceipt struct {
	request wire.PremiumBuyRequest
	code    uint16
	settled bool
}

func completePremiumPurchase(p *Player, req wire.PremiumBuyRequest, code uint16) {
	if req.Version != wire.PremiumWebVersion {
		return
	}
	p.premiumReceipt.code, p.premiumReceipt.settled = code, true
	if !p.Session.IsClosed() {
		p.Session.Send(wire.PremiumBuyResult(p.ID, code, p.Account.Donate, req.RequestID))
	}
}

// onPremiumBuy: 0x7F21. Valid requests receive a v1 message or v3 completion;
// success commits item, balance and ledger in one transaction.
func (w *World) onPremiumBuy(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Char == nil || p.Account == nil || !p.InWorld || w.shuttingDown ||
		p.PersistencePoisoned || s.IsClosed() {
		return
	}
	req, err := wire.ParsePremiumBuy(pkt)
	if err != nil || req.ID != p.ID {
		w.recordSecurityViolation(s, wire.OpPremiumBuy, "malformed premium purchase")
		return
	}
	if req.Version == wire.PremiumWebVersion {
		previous := p.premiumReceipt
		if req.RequestID <= previous.request.RequestID {
			if req == previous.request {
				if previous.settled {
					s.Send(wire.PremiumBuyResult(p.ID, previous.code, p.Account.Donate, req.RequestID))
				}
			} else {
				// Do not overwrite a newer receipt with a stale or conflicting request.
				s.Send(wire.PremiumBuyResult(p.ID, wire.PremiumResultFailed, p.Account.Donate, req.RequestID))
			}
			return
		}
		if previous.request.RequestID != 0 && !previous.settled {
			s.Send(wire.PremiumBuyResult(p.ID, wire.PremiumResultBusy, p.Account.Donate, req.RequestID))
			return
		}
		p.premiumReceipt = premiumPurchaseReceipt{request: req}
	}
	reject := func(code uint16, message string) {
		if req.Version == wire.PremiumWebVersion {
			completePremiumPurchase(p, req, code)
		} else {
			s.Send(wire.MessagePanel(w.tr(message)))
		}
	}
	if playerCurHP(p.Char) == 0 {
		reject(wire.PremiumResultExpired, "The merchant is no longer available.")
		return
	}
	if _, ok := w.premiumBackend(); !ok {
		reject(wire.PremiumResultUnavailable, premiumUnavailable)
		return
	}
	if w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
		reject(wire.PremiumResultBusy, "Please wait for your last action to finish.")
		return
	}
	if p.PremiumNPC == 0 || req.NPC != p.PremiumNPC {
		reject(wire.PremiumResultExpired, "Open the premium shop before buying.")
		return
	}
	m, interactionErr := w.resolveNPCInteraction(p, p.PremiumNPC)
	if interactionErr != nil || !isPremiumMerchant(m.Def) {
		p.PremiumNPC, p.PremiumVersion = 0, 0
		reject(wire.PremiumResultExpired, "The merchant is no longer available.")
		return
	}
	entry, found := w.premiumEntry(int(req.ShopSlot))
	if !found || req.CatalogVersion != w.premiumCatalog.Version || p.PremiumVersion != w.premiumCatalog.Version ||
		req.Price != entry.Price {
		reject(wire.PremiumResultCatalogChanged, premiumShopChanged)
		return
	}
	if p.Account.Donate < entry.Price {
		reject(wire.PremiumResultInsufficient, premiumNotEnough)
		return
	}
	if _, exists := w.items[entry.Item.Index]; !exists {
		reject(wire.PremiumResultItemUnavailable, "That item is unavailable on this server.")
		return
	}
	w.cancelTrade(p, "premium purchase")
	if err := w.queuePremiumPurchase(p, entry, req); err != nil {
		if errors.Is(err, errShopInventoryFull) {
			reject(wire.PremiumResultInventoryFull, "Your inventory is full.")
			return
		}
		log.Printf("[#%d] premium purchase not submitted slot=%d: %v", s.ID, req.ShopSlot, err)
		reject(wire.PremiumResultFailed, premiumPurchaseError)
	}
}

func (w *World) queuePremiumPurchase(p *Player, entry store.PremiumCatalogEntry, req wire.PremiumBuyRequest) error {
	proposed, err := criticalShopProposal(p)
	if err != nil {
		return err
	}
	if proposed.Donate < entry.Price {
		return fmt.Errorf("balance %d below price %d", proposed.Donate, entry.Price)
	}
	ch := &proposed.Chars[p.CharSlot]
	dst := addToInv(ch, model.Item{Index: entry.Item.Index, Eff: entry.Item.Eff})
	if dst < 0 {
		return errShopInventoryFull
	}
	proposed.Donate -= entry.Price
	bought, balance := ch.Inv[dst], proposed.Donate
	ledger := []store.DonateLedgerEntry{{
		Account: proposed.Name, Delta: -int64(entry.Price), BalanceAfter: balance,
		Kind: store.DonateKindPurchase, ItemIndex: bought.Index, ItemUID: bought.UID, Character: ch.Name,
	}}
	_, err = w.submitCriticalWriteWithRejection(criticalWrite{
		accounts: []*model.Account{proposed}, donate: &criticalDonateWrite{ledger: ledger, catalogVersion: req.CatalogVersion},
		economy: economy(model.EconomyReasonPremium, "premium purchase"),
	}, []*Player{p}, false, func(criticalPersistenceResult) error {
		p.Char.Inv[dst], p.Account.Donate = bought, balance
		if !p.Session.IsClosed() {
			if req.Version != wire.PremiumWebVersion {
				// The request has a compact catalog slot. The native receipt has a grid cell.
				shopCell := req.ShopSlot%9 + (req.ShopSlot/9)*27
				p.Session.Send(wire.BuyItem(p.ID, req.NPC, shopCell, uint16(dst), p.Char.Gold))
			}
			p.Session.Send(wire.SendItem(p.ID, placeInv, byte(dst), bought))
			p.Session.Send(wire.PremiumBalance(p.ID, balance))
		}
		completePremiumPurchase(p, req, wire.PremiumResultSuccess)
		log.Printf("[#%d] premium purchase item=%d price=%d -> inv[%d] balance=%d",
			p.Session.ID, bought.Index, entry.Price, dst, balance)
		return nil
	}, nil, func(result criticalPersistenceResult) error {
		if errors.Is(result.err, store.ErrDonateReversalPending) {
			w.premiumNextPoll = time.Time{} // take the reversal from the balance now
		}
		if errors.Is(result.err, store.ErrPremiumCatalogStale) {
			if w.premiumCatalog.Version == req.CatalogVersion {
				w.premiumNextPoll = time.Time{}
			}
			if req.Version == wire.PremiumWebVersion {
				completePremiumPurchase(p, req, wire.PremiumResultCatalogChanged)
			} else if !p.Session.IsClosed() {
				p.Session.Send(wire.MessagePanel(w.trFor(p, premiumShopChanged)))
			}
			return nil
		}
		if req.Version == wire.PremiumWebVersion {
			completePremiumPurchase(p, req, wire.PremiumResultFailed)
		} else if !p.Session.IsClosed() {
			p.Session.Send(wire.MessagePanel(w.trFor(p, premiumPurchaseError)))
		}
		return nil
	})
	return err
}

// admitDonateCoin uses a Wyden coin: the item is consumed and its value is
// credited to the account balance in one transaction.
func (w *World) admitDonateCoin(p *Player, slot byte, rule model.VolatileRule) {
	s := p.Session
	reject := func(message string) {
		if p.Char != nil && int(slot) < model.PlayerCarrySlots {
			resyncUsedItem(s, p, slot)
		}
		if message != "" {
			s.Send(wire.MessagePanel(w.tr(message)))
		}
	}
	if _, ok := w.premiumBackend(); !ok {
		reject("Donate is not available on this server.")
		return
	}
	if !bindCriticalPlayer(p).current(w) || int(slot) >= model.PlayerCarrySlots || p.Char.Inv[slot].Index == 0 {
		reject("")
		return
	}
	if w.criticalPlayerReserved(p) || w.criticalTradeReserved(p) {
		reject("Please wait for your last action to finish.")
		return
	}
	value := rule.Counters[donateCounter]
	proposed := accountStateSnapshot(p.Account)
	ch := &proposed.Chars[p.CharSlot]
	used := ch.Inv[slot]
	consumeOne(&ch.Inv[slot])
	ledger, ok := store.ApplyDonate(proposed, int64(value), store.DonateLedgerEntry{
		Kind: store.DonateKindCoinUse, ItemIndex: used.Index, ItemUID: used.UID, Character: ch.Name})
	if !ok {
		reject("Your donate balance is full.")
		return
	}
	remaining, balance, debt := ch.Inv[slot], proposed.Donate, proposed.DonateDebt
	paid := p.Account.DonateDebt - debt
	_, err := w.submitCriticalWriteWithRejection(criticalWrite{
		accounts: []*model.Account{proposed}, donate: &criticalDonateWrite{ledger: ledger},
		economy: economy(model.EconomyReasonPremium, "premium coin"),
	}, []*Player{p}, false, func(criticalPersistenceResult) error {
		p.Char.Inv[slot], p.Account.Donate, p.Account.DonateDebt = remaining, balance, debt
		if !s.IsClosed() {
			s.Send(wire.SendItem(p.ID, placeInv, slot, remaining))
			s.Send(wire.PremiumBalance(p.ID, balance))
			s.Send(wire.MessagePanel(w.msg("_WG_Received_D_Donate_Balance_D", value, balance)))
			w.sendDonateReversal(p, int64(paid))
		}
		log.Printf("[#%d] donate coin item=%d +%d balance=%d", s.ID, used.Index, value, balance)
		return nil
	}, nil, func(criticalPersistenceResult) error {
		if !s.IsClosed() {
			resyncUsedItem(s, p, slot)
			s.Send(wire.MessagePanel(w.msg("_WG_Item_Use_Unavailable_Please_Try_Again")))
		}
		return nil
	})
	if err != nil {
		log.Printf("[#%d] donate coin not submitted: %v", s.ID, err)
		reject("Item use is unavailable. Please try again later.")
	}
}

// sendDonateReversal explains why a refund or dispute reduced the balance.
func (w *World) sendDonateReversal(p *Player, amount int64) {
	if amount > 0 || p.Account.DonateDebt > 0 {
		p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Donate_Reversed_D_Debt_D", amount, p.Account.DonateDebt)))
	}
}

// refreshReversalBan applies the ban that the payment database wrote with a
// refund or dispute (payment-privileges.sql). Login reads the same record, so
// a failed refresh only delays the disconnection. The other channels also get
// the change, because a login there can already be past its ban check.
func (w *World) refreshReversalBan(account string) {
	backend, ok := w.sanctionBackend()
	if !ok {
		return
	}
	w.outbox.publish(outboxSanction, outboxPayload{Account: account, Notify: control.SanctionBan})
	go func() {
		for wait := time.Second; wait < 10*time.Minute; wait *= 2 {
			ctx, cancel := context.WithTimeout(context.Background(), premiumPollTimeout)
			live := w.pushSanctionState(ctx, backend, account, control.SanctionBan)
			cancel()
			if live != "pending" {
				return
			}
			time.Sleep(wait)
		}
		log.Printf("donate reversal for %q: the ban was not refreshed; it applies at the next login", account)
	}()
}

// tickPremium starts a background poll of the catalog and of pending credits
// for accounts in the world. Database I/O never runs on the World goroutine.
func (w *World) tickPremium(now time.Time) {
	backend, ok := w.premiumBackend()
	if !ok || now.Before(w.premiumNextPoll) || w.premiumPolling.Load() {
		return
	}
	w.premiumNextPoll = now.Add(premiumPollInterval)
	var accounts []string
	for _, p := range w.players {
		if p.InWorld && p.Account != nil {
			accounts = append(accounts, p.Account.Name)
		}
	}
	cursor := w.premiumCreditCursor
	w.premiumPolling.Store(true)
	go func() {
		event := &premiumEvent{poll: true}
		catalogCtx, cancelCatalog := context.WithTimeout(context.Background(), premiumPollTimeout)
		catalog, err := backend.LoadPremiumCatalog(catalogCtx)
		cancelCatalog()
		if err != nil {
			log.Printf("premium catalog poll failed: %v", err)
		} else {
			event.catalog = &catalog
		}
		creditCtx, cancelCredits := context.WithTimeout(context.Background(), premiumPollTimeout)
		var next store.DonateCreditCursor
		credits, next, err := backend.PollDonateCredits(creditCtx, accounts, premiumCreditBatch, cursor)
		cancelCredits()
		if err != nil {
			log.Printf("premium credit poll failed: %v", err)
		} else {
			event.credits = credits
			event.creditCursor = &next
		}
		select {
		case w.commands <- command{premium: event, queuedAt: time.Now()}:
		default:
			w.premiumPolling.Store(false)
		}
	}()
}

func (w *World) handlePremiumEvent(event *premiumEvent) {
	if event.poll {
		w.premiumPolling.Store(false)
		if event.creditCursor != nil {
			w.premiumCreditCursor = *event.creditCursor
		}
	}
	if event.catalog != nil && event.catalog.Version > w.premiumCatalog.Version {
		w.installPremiumCatalog(*event.catalog)
	}
	if len(event.credits) > 0 {
		w.applyDonateCredits(event.credits)
	}
}

// installPremiumCatalog keeps only entries whose item exists on this server.
func (w *World) installPremiumCatalog(catalog store.PremiumCatalog) {
	entries := make([]store.PremiumCatalogEntry, 0, len(catalog.Entries))
	for _, entry := range catalog.Entries {
		if _, exists := w.items[entry.Item.Index]; !exists {
			log.Printf("premium catalog v%d: slot %d item %d is not in the item list; skipped",
				catalog.Version, entry.Slot, entry.Item.Index)
			continue
		}
		entries = append(entries, entry)
	}
	catalog.Entries = entries
	w.premiumCatalog = catalog
	log.Printf("premium catalog v%d installed: %d item(s)", catalog.Version, len(entries))
}

// applyDonateCredits credits pending inbox rows to accounts in the world. A
// credit already in flight is skipped; the store applies each credit once.
func (w *World) applyDonateCredits(credits []store.DonateCredit) {
	if w.premiumInFlight == nil {
		w.premiumInFlight = make(map[int64]bool)
	}
	byAccount := make(map[string][]store.DonateCredit)
	for _, credit := range credits {
		if !w.premiumInFlight[credit.ID] {
			key := accountSessionKey(credit.Account)
			byAccount[key] = append(byAccount[key], credit)
		}
	}
	for key, pending := range byAccount {
		session := w.accountSessions[key]
		p := w.players[session]
		if p == nil || !p.InWorld || p.Account == nil || p.Char == nil || p.Session == nil || p.Session.IsClosed() ||
			w.criticalPlayerReserved(p) || !bindCriticalPlayer(p).current(w) {
			continue
		}
		proposed := accountStateSnapshot(p.Account)
		var ids []int64
		var ledger []store.DonateLedgerEntry
		var received, reversed int64
		var refresh bool
		for _, credit := range pending {
			rows, ok := store.ApplyDonate(proposed, credit.Amount, store.DonateLedgerEntry{
				Kind: store.DonateKindCredit, CreditID: credit.ID, Character: p.Char.Name})
			if !ok {
				log.Printf("donate credit %d for %q exceeds the balance cap; left pending", credit.ID, key)
				refresh = refresh || credit.Amount < 0
				continue
			}
			received += max(credit.Amount, 0)
			refresh = refresh || credit.Amount < 0
			for _, row := range rows {
				if row.Kind == store.DonateKindReversal {
					reversed -= row.Delta
				}
			}
			ids = append(ids, credit.ID)
			ledger = append(ledger, rows...)
		}
		if len(ids) == 0 {
			if refresh {
				w.refreshReversalBan(key)
			}
			continue
		}
		balance, debt := proposed.Donate, proposed.DonateDebt
		released := false
		release := func() {
			if released {
				return
			}
			released = true
			for _, id := range ids {
				delete(w.premiumInFlight, id)
			}
		}
		for _, id := range ids {
			w.premiumInFlight[id] = true
		}
		writeID, err := w.submitCriticalWriteWithRejection(criticalWrite{
			accounts: []*model.Account{proposed}, donate: &criticalDonateWrite{credits: ids, ledger: ledger},
			economy: economy(model.EconomyReasonPremium, "premium credit"),
		}, []*Player{p}, false, func(criticalPersistenceResult) error {
			release()
			p.Account.Donate, p.Account.DonateDebt = balance, debt
			if !p.Session.IsClosed() {
				p.Session.Send(wire.PremiumBalance(p.ID, balance))
				if received > 0 {
					p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Received_D_Donate_Balance_D", received, balance)))
				}
				w.sendDonateReversal(p, reversed)
			}
			log.Printf("[#%d] donate credits %v applied to %q: +%d reversed=%d balance=%d debt=%d",
				p.Session.ID, ids, key, received, reversed, balance, debt)
			if refresh {
				w.refreshReversalBan(key)
			}
			return nil
		}, nil, func(criticalPersistenceResult) error {
			release()
			return nil
		})
		if err != nil {
			release()
			log.Printf("donate credits for %q not submitted: %v", key, err)
		} else if w.criticalWrites != nil {
			if continuation := w.criticalWrites.continuations[writeID]; continuation != nil {
				continuation.releaseQuarantine = func(string) { release() }
			}
		}
	}
}
