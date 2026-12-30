package data

import (
	"fmt"

	"wydgo/internal/model"
)

// LoadDropRates le a tabela de taxa de drop POR SLOT (data/content/droprate.json), portada
// do g_pDropRate[64] do WYD 7.48. Semantica nativa: na morte do mob, cada slot ocupado
// rola rand()%rate==0 (rate menor = drop mais comum; <=0 = drop garantido).
func LoadDropRates(path string) ([model.MaxCarry]int, error) {
	var rates [model.MaxCarry]int
	var file struct {
		Comment string `json:"_comment"`
		Rates   []int  `json:"rates"`
	}
	if err := readStrict(path, &file); err != nil {
		return rates, err
	}
	if len(file.Rates) != model.MaxCarry {
		return rates, fmt.Errorf("data: %s precisa de %d rates, tem %d", path, model.MaxCarry, len(file.Rates))
	}
	copy(rates[:], file.Rates)
	return rates, nil
}
