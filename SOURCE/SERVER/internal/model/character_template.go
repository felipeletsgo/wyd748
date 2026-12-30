package model

type CharacterSpawn struct {
	X uint16 `json:"x"`
	Y uint16 `json:"y"`
}

// CharacterTemplate contem somente o estado autoritativo concedido na criacao.
// Campos efetivos como RuntimeScore nao pertencem ao arquivo.
type CharacterTemplate struct {
	Name         string `json:"name"`
	Class        byte   `json:"class"`
	Score        Score  `json:"score"`
	Gold         uint32 `json:"gold"`
	CP           int16  `json:"cp"`
	Exp          uint32 `json:"exp"`
	LearnedSkill uint32 `json:"learnedSkill"`
	Equip        Equip  `json:"equip"`
	Inventory    []Item `json:"inventory,omitempty"`
}

type CharacterTemplateFile struct {
	Spawn   CharacterSpawn      `json:"spawn"`
	Classes []CharacterTemplate `json:"classes"`
}

// NewCharacter materializa uma copia independente do template. Atalhos vazios
// usam 0xFF, convencao do client para "nenhuma habilidade neste slot".
func (t CharacterTemplate) NewCharacter(name string, spawn CharacterSpawn) Char {
	extended := t.Score
	ch := Char{
		Name:         name,
		Class:        t.Class,
		X:            spawn.X,
		Y:            spawn.Y,
		Score:        &extended,
		Equip:        t.Equip.Items(),
		CP:           clampCP(t.CP),
		ChaosVersion: ChaosFormatVersion,
		Gold:         t.Gold,
		Exp:          t.Exp,
		LearnedSkill: t.LearnedSkill,
	}
	for i := range ch.ShortSkill {
		ch.ShortSkill[i] = 0xFF
	}
	for i := 0; i < len(t.Inventory) && i < PlayerCarrySlots; i++ {
		ch.Inv[i] = t.Inventory[i]
	}
	return ch
}
