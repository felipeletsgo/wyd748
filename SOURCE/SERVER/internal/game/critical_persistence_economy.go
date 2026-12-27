package game

import (
	"log"
	"strings"

	"wydgo/internal/model"
)

// Context of the economy history (DOCS/server/staff-operations.md, WP8). The
// store compares the accounts of a write. It cannot see why the write happens,
// who plays, or which ground object it moves. A producer supplies that here.

// economyHistoryStore is a store that records the history. Other stores never
// receive the context.
type economyHistoryStore interface {
	RecordGroundExpiry(channel byte, uids []string) error
}

func economy(reason model.EconomyReason, detail string) *model.EconomyOperation {
	return &model.EconomyOperation{Reason: reason, Detail: detail}
}

// economyReasonByOperation maps the operation label of a shared write helper to
// its reason. TestEconomyReasonCoversEveryWrite fails for a missing label.
var economyReasonByOperation = map[string]model.EconomyReason{
	"character creation": model.EconomyReasonCharacterCreate,
	"character deletion": model.EconomyReasonCharacterDelete,
	"character logout":   model.EconomyReasonSession,
	"DelayStart":         model.EconomyReasonSession,
	"cargo item move":    model.EconomyReasonSession,
	"arena exit":         model.EconomyReasonSession,
	"player teleport":    model.EconomyReasonSession,
	"staff teleport":     model.EconomyReasonSession,

	"PvP death": model.EconomyReasonPvP,
	"quest":     model.EconomyReasonQuest,

	"instance room move":                  model.EconomyReasonInstanceEntry,
	"instance exit":                       model.EconomyReasonInstanceEntry,
	"Hell Gate timed portal":              model.EconomyReasonInstanceEntry,
	"instance quiz answer":                model.EconomyReasonInstanceReward,
	"Hell Gate EXP reward":                model.EconomyReasonInstanceReward,
	"deferred Hell Gate EXP":              model.EconomyReasonInstanceReward,
	"Uxmal reward":                        model.EconomyReasonInstanceReward,
	"Big Cube answer":                     model.EconomyReasonWorldEvent,
	"quiz reward":                         model.EconomyReasonWorldEvent,
	"OX round":                            model.EconomyReasonWorldEvent,
	"Rune Track registration":             model.EconomyReasonWorldEvent,
	"Rune Track entry":                    model.EconomyReasonWorldEvent,
	"Rune Track party move":               model.EconomyReasonWorldEvent,
	"Rune Track donation":                 model.EconomyReasonWorldEvent,
	"Rune Track boss boundary":            model.EconomyReasonWorldEvent,
	"Mystic Land start":                   model.EconomyReasonWorldEvent,
	"Mystic Land reward":                  model.EconomyReasonWorldEvent,
	"Hell Gate store purchase":            model.EconomyReasonShopPurchase,
	"shop sale":                           model.EconomyReasonShopSale,
	"honor merchant purchase":             model.EconomyReasonShopPurchase,
	"Bargain sale":                        model.EconomyReasonShopSale,
	"ghost_shop_honor":                    model.EconomyReasonPlayerShop,
	"apprentice cape":                     model.EconomyReasonNPCService,
	"beginner blessing":                   model.EconomyReasonNPCService,
	"kibita-soul":                         model.EconomyReasonNPCService,
	"kingdom cape":                        model.EconomyReasonNPCService,
	"hometown binding":                    model.EconomyReasonNPCService,
	"paid portal":                         model.EconomyReasonNPCService,
	"Kefra hall entry":                    model.EconomyReasonNPCService,
	"attribute reset":                     model.EconomyReasonNPCService,
	"Jeffi circle creation":               model.EconomyReasonNPCService,
	"Jeffi ingredient conversion":         model.EconomyReasonNPCService,
	"Shaman skill reset":                  model.EconomyReasonNPCService,
	"Perzen sphere exchange":              model.EconomyReasonNPCService,
	"Ideal Stone composition":             model.EconomyReasonCraft,
	"exchange stones":                     model.EconomyReasonCraft,
	"Sefirot":                             model.EconomyReasonCraft,
	"Eternal Stone":                       model.EconomyReasonCraft,
	"Arch ascension":                      model.EconomyReasonCraft,
	"Celestial sealing":                   model.EconomyReasonSeal,
	"Celestial extraction":                model.EconomyReasonSeal,
	"equipment item use":                  model.EconomyReasonConsumable,
	"fairy upgrade":                       model.EconomyReasonConsumable,
	"premium firework":                    model.EconomyReasonConsumable,
	"shout":                               model.EconomyReasonConsumable,
	"gate key":                            model.EconomyReasonConsumable,
	"contract summon":                     model.EconomyReasonConsumable,
	"teleport item":                       model.EconomyReasonConsumable,
	"mount consumable":                    model.EconomyReasonMount,
	"Mount_Master revival":                model.EconomyReasonMount,
	"Coin Armor":                          model.EconomyReasonSkill,
	"stack merge":                         model.EconomyReasonStack,
	"split":                               model.EconomyReasonStack,
	"delete":                              model.EconomyReasonDiscard,
	"clear inventory":                     model.EconomyReasonDiscard,
	"colosseum_elixir":                    model.EconomyReasonColosseum,
	"colosseum_credit_settlement":         model.EconomyReasonColosseum,
	"colosseum_credit_finalization":       model.EconomyReasonColosseum,
	"colosseum_credit_refund":             model.EconomyReasonColosseum,
	"Silver Dragon Grewpain creation":     model.EconomyReasonNPCService,
	"Native treasure fragment conversion": model.EconomyReasonNPCService,
	"Native crystal weapon conversion":    model.EconomyReasonNPCService,
}

// economyOf returns the context of a labelled operation. An unlisted label has
// no reason; the store records it as unknown.
func economyOf(operation string) *model.EconomyOperation {
	reason := economyReasonByOperation[operation]
	if strings.HasPrefix(operation, "recall ") {
		reason = model.EconomyReasonSession
	}
	return economy(reason, operation)
}

// bindEconomy adds the channel and the active characters.
func (w *World) bindEconomy(operation *model.EconomyOperation, bindings []criticalPlayerBinding) *model.EconomyOperation {
	var bound model.EconomyOperation
	if operation != nil {
		bound = *operation
	}
	bound.Channel = w.instanceRowChannel()
	bound.Actors = make(map[string]string, len(bindings))
	for _, binding := range bindings {
		bound.Actors[binding.accountKey] = binding.uid
	}
	return &bound
}

// stampEconomy attaches the context to the detached copies of the worker.
func (q *criticalPersistence) stampEconomy(accounts []*model.Account, operation *model.EconomyOperation) {
	if _, records := q.store.(economyHistoryStore); !records || operation == nil {
		return
	}
	for _, account := range accounts {
		account.Economy = operation
	}
}

// stampDirectEconomy is for the synchronous writes that remain, such as the
// final save of a shutdown. They do not pass the coordinator.
func (w *World) stampDirectEconomy(snapshot *model.Account, uid string, operation *model.EconomyOperation) {
	if _, records := w.store.(economyHistoryStore); !records {
		return
	}
	operation.Channel = w.instanceRowChannel()
	operation.Actors = map[string]string{accountSessionKey(snapshot.Name): uid}
	snapshot.Economy = operation
}

func economyGround(p *Player, item model.Item) []model.EconomyGroundItem {
	return []model.EconomyGroundItem{{Account: accountSessionKey(p.Account.Name), Item: item}}
}

// noteGroundDrop remembers an object that a player put on the ground. Loot of
// a mob has no owner before its pickup, so its expiry is not recorded.
func (w *World) noteGroundDrop(uid string) {
	if w.criticalWrites == nil || uid == "" {
		return
	}
	if w.criticalWrites.groundDrops == nil {
		w.criticalWrites.groundDrops = make(map[string]struct{})
	}
	w.criticalWrites.groundDrops[uid] = struct{}{}
}

func (w *World) forgetGroundDrop(uid string) bool {
	if w.criticalWrites == nil {
		return false
	}
	_, dropped := w.criticalWrites.groundDrops[uid]
	delete(w.criticalWrites.groundDrops, uid)
	return dropped
}

func (w *World) recordGroundExpiry(uids []string) {
	history, records := w.store.(economyHistoryStore)
	if !records || len(uids) == 0 {
		return
	}
	if err := history.RecordGroundExpiry(w.instanceRowChannel(), uids); err != nil {
		// The next start records these objects as lost.
		log.Printf("ERROR: economy history: ground expiry of %d item(s): %v", len(uids), err)
	}
}
