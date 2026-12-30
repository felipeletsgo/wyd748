package game

import (
	"fmt"

	"wydgo/internal/model"
	"wydgo/internal/npccontent"
)

// seedShopItemAmount uses the same blueprint preparation as live content edits.
func seedShopItemAmount(item *model.Item, def model.ItemDef) error {
	return npccontent.SeedShopItemAmount(item, def)
}

// initShopItemDefaults prepara os blueprints enviados no ShopList e copiados
// na compra. O item comprado recebe um UID novo em addToInv; o blueprint do NPC
// permanece reutilizavel e sem UID.
func (w *World) initShopItemDefaults() error {
	for i := range w.npcs {
		for j := range w.npcs[i].Vende {
			item := &w.npcs[i].Vende[j]
			if item.Index == 0 {
				continue
			}
			def, ok := w.items[item.Index]
			if !ok {
				// Mestres convertidos preservam entradas sinteticas que o fluxo
				// de skills resolve sem consultar o catalogo de itens. Elas nao
				// possuem defaults de instancia para materializar aqui.
				continue
			}
			if err := seedShopItemAmount(item, def); err != nil {
				return fmt.Errorf("NPC %q: %w", w.npcs[i].Name, err)
			}
		}
	}
	return nil
}
