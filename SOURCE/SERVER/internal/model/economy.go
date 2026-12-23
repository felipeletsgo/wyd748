package model

// EconomyOperation is the context of one write for the economy history
// (DOCS/server/staff-operations.md, WP8). The accounts of the write cannot show
// it. A producer attaches it only to detached account copies.
type EconomyOperation struct {
	Reason  EconomyReason
	Detail  string // short label of the operation: recipe, NPC service, room
	Channel byte
	// Actors maps a lowercase account name to the UID of its active character.
	Actors map[string]string
	// Picked and Dropped are the ground objects that this write takes or leaves.
	Picked, Dropped []EconomyGroundItem
}

// EconomyGroundItem links a ground object to the account that moves it.
type EconomyGroundItem struct {
	Account string
	Item    Item
}

// EconomyReason states why an operation changed items or gold. The set is
// closed: an unknown reason is recorded as EconomyReasonUnknown.
type EconomyReason string

const (
	EconomyReasonUnknown         EconomyReason = "unknown"
	EconomyReasonOpening         EconomyReason = "opening"
	EconomyReasonRegistration    EconomyReason = "registration"
	EconomyReasonCharacterCreate EconomyReason = "character_create"
	EconomyReasonCharacterDelete EconomyReason = "character_delete"
	EconomyReasonSession         EconomyReason = "session"
	EconomyReasonKill            EconomyReason = "kill"
	EconomyReasonPvP             EconomyReason = "pvp"
	EconomyReasonQuest           EconomyReason = "quest"
	EconomyReasonInstanceEntry   EconomyReason = "instance_entry"
	EconomyReasonInstanceReward  EconomyReason = "instance_reward"
	EconomyReasonWorldEvent      EconomyReason = "world_event"
	EconomyReasonShopPurchase    EconomyReason = "shop_purchase"
	EconomyReasonShopSale        EconomyReason = "shop_sale"
	EconomyReasonNPCService      EconomyReason = "npc_service"
	EconomyReasonPremium         EconomyReason = "premium"
	EconomyReasonTrade           EconomyReason = "trade"
	EconomyReasonPlayerShop      EconomyReason = "player_shop"
	EconomyReasonCraft           EconomyReason = "craft"
	EconomyReasonConsumable      EconomyReason = "consumable"
	EconomyReasonSkill           EconomyReason = "skill"
	EconomyReasonMount           EconomyReason = "mount"
	EconomyReasonSeal            EconomyReason = "seal"
	EconomyReasonStack           EconomyReason = "stack"
	EconomyReasonGround          EconomyReason = "ground"
	EconomyReasonDiscard         EconomyReason = "discard"
	EconomyReasonItemExpiry      EconomyReason = "item_expiry"
	EconomyReasonGuild           EconomyReason = "guild"
	EconomyReasonTreasury        EconomyReason = "treasury"
	EconomyReasonGamble          EconomyReason = "gamble"
	EconomyReasonColosseum       EconomyReason = "colosseum"
	EconomyReasonStaff           EconomyReason = "staff"
	EconomyReasonMaintenance     EconomyReason = "maintenance"
)

var economyReasons = map[EconomyReason]bool{
	EconomyReasonOpening: true, EconomyReasonRegistration: true,
	EconomyReasonCharacterCreate: true, EconomyReasonCharacterDelete: true, EconomyReasonSession: true,
	EconomyReasonKill: true, EconomyReasonPvP: true, EconomyReasonQuest: true,
	EconomyReasonInstanceEntry: true, EconomyReasonInstanceReward: true, EconomyReasonWorldEvent: true,
	EconomyReasonShopPurchase: true, EconomyReasonShopSale: true, EconomyReasonNPCService: true,
	EconomyReasonPremium: true, EconomyReasonTrade: true, EconomyReasonPlayerShop: true,
	EconomyReasonCraft: true, EconomyReasonConsumable: true, EconomyReasonSkill: true,
	EconomyReasonMount: true, EconomyReasonSeal: true, EconomyReasonStack: true,
	EconomyReasonGround: true, EconomyReasonDiscard: true, EconomyReasonItemExpiry: true,
	EconomyReasonGuild: true, EconomyReasonTreasury: true, EconomyReasonGamble: true,
	EconomyReasonColosseum: true, EconomyReasonStaff: true, EconomyReasonMaintenance: true,
}

// Known returns the reason, or EconomyReasonUnknown for a missing or
// unknown one. The event is never dropped.
func (r EconomyReason) Known() EconomyReason {
	if economyReasons[r] {
		return r
	}
	return EconomyReasonUnknown
}
