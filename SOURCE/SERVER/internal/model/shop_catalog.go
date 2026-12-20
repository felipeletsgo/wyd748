package model

import "strings"

const (
	NativeShopMerchant  = 1
	SkillMasterMerchant = 19
	PremiumMerchantFace = 57
	ShopDisplaySlots    = 27
)

type StockService string

const (
	AuthoredStock StockService = "authored"
	NormalStock   StockService = "shop"
	SkillStock    StockService = "skill"
)

func MerchantStock(merchant uint32) StockService {
	switch {
	case merchant == SkillMasterMerchant:
		return SkillStock
	case merchant == NativeShopMerchant || merchant&0xf == 3:
		return NormalStock
	default:
		return AuthoredStock
	}
}

// StockService excludes services that handle clicks before ordinary shops.
func (n *NPCDef) StockService() StockService {
	if n.Score == nil || n.IsMonster() || n.IsCarbMaster() || n.Equip.Rosto.Index == PremiumMerchantFace {
		return AuthoredStock
	}
	return MerchantStock(n.Score.Merchant)
}

// CompactShopStock keeps display order. Skill masters retain the original grid.
func CompactShopStock(stock []Item) []Item {
	out := make([]Item, 0, ShopDisplaySlots)
	for _, item := range stock {
		if item.Index == 0 {
			continue
		}
		out = append(out, item)
		if len(out) == ShopDisplaySlots {
			break
		}
	}
	return out
}

func (def *NPCDef) IsCarbMaster() bool {
	if def == nil || def.Tipo != TipoNPC {
		return false
	}
	name := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(def.InteractionName()), " ", "_"))
	const prefix = "carb_mstr"
	if len(name) != len(prefix)+1 || !strings.HasPrefix(name, prefix) {
		return false
	}
	return name[len(prefix)] >= '1' && name[len(prefix)] <= '6'
}
