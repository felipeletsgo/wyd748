package game

import (
	"wydgo/internal/model"
)

const maxScoreValue uint32 = model.MaxScoreValue

// maxCriticalPerMille caps Critical, kept in tenths of a percent, at 100%.
const maxCriticalPerMille = 1000

const maxRegenIndex uint32 = 1000

// addCritical adds a Critical bonus in tenths of a percent, capped at 100%.
func addCritical(current uint32, perMille int) uint32 {
	return uint32(clampInt(int(current)+perMille, 0, maxCriticalPerMille))
}

func clampScoreValue(value uint32) uint32 {
	if value > maxScoreValue {
		return maxScoreValue
	}
	return value
}

// ensureScore enforces the player's sole authoritative score representation.
func ensureScore(ch *model.Char) {
	if ch == nil {
		return
	}
	if ch.Score == nil {
		panic("game: character has no score")
	}
	if ch.Score.Version != model.ScoreVersion {
		panic("game: invalid score version")
	}
}

func clampRuntime(e *model.Score) {
	if e == nil {
		return
	}
	e.Version = model.ScoreVersion
	e.Level = clampScoreValue(e.Level)
	e.Attack = clampScoreValue(e.Attack)
	e.MagicAttack = clampScoreValue(e.MagicAttack)
	e.Defense = clampScoreValue(e.Defense)
	e.MaxHP = clampScoreValue(e.MaxHP)
	e.MaxMP = clampScoreValue(e.MaxMP)
	e.CurHP = minU32(clampScoreValue(e.CurHP), e.MaxHP)
	e.CurMP = minU32(clampScoreValue(e.CurMP), e.MaxMP)
	e.Str = clampScoreValue(e.Str)
	e.Int = clampScoreValue(e.Int)
	e.Dex = clampScoreValue(e.Dex)
	e.Con = clampScoreValue(e.Con)
	e.Accuracy = clampScoreValue(e.Accuracy)
	e.Evasion = clampScoreValue(e.Evasion)
	e.Parry = clampScoreValue(e.Parry)
	e.Critical = minU32(clampScoreValue(e.Critical), maxCriticalPerMille)
	e.Range = clampScoreValue(e.Range)
	e.ResistFire = minU32(clampScoreValue(e.ResistFire), 100)
	e.ResistIce = minU32(clampScoreValue(e.ResistIce), 100)
	e.ResistHoly = minU32(clampScoreValue(e.ResistHoly), 100)
	e.ResistThunder = minU32(clampScoreValue(e.ResistThunder), 100)
	e.SaveMana = minU32(clampScoreValue(e.SaveMana), 99)
	e.MagicAmp = clampScoreValue(e.MagicAmp)
	e.RegenHP = minU32(e.RegenHP, maxRegenIndex)
	e.RegenMP = minU32(e.RegenMP, maxRegenIndex)
	e.StatusPts = clampScoreValue(e.StatusPts)
	e.MasterPts = clampScoreValue(e.MasterPts)
	e.SkillPts = clampScoreValue(e.SkillPts)
	for i := range e.Mastery {
		e.Mastery[i] = clampScoreValue(e.Mastery[i])
	}
}

func applyScore(ch *model.Char) {
	if ch == nil {
		return
	}
	ensureScore(ch)
	effective := *ch.Score
	clampRuntime(&effective)
	ch.RuntimeScore = &effective
	ch.RuntimeAttackSpeedPercent = 0
}

// normalizeRuntimeScore is the validation point for existing recalculations.
// No narrow score representation is stored here.
func normalizeRuntimeScore(ch *model.Char) {
	if ch == nil || ch.RuntimeScore == nil {
		return
	}
	clampRuntime(ch.RuntimeScore)
}

func effectiveScore(ch *model.Char) *model.Score {
	if ch == nil {
		return nil
	}
	ensureScore(ch)
	if ch.RuntimeScore != nil {
		return ch.RuntimeScore
	}
	return ch.Score
}

func playerLevel(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.Level
	}
	return 0
}

func playerMastery(ch *model.Char, branch int) uint32 {
	if branch < 0 || branch >= 4 {
		return 0
	}
	if e := effectiveScore(ch); e != nil {
		return e.Mastery[branch]
	}
	return 0
}

func playerSkillPoints(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.SkillPts
	}
	return 0
}

func playerAttackRun(ch *model.Char) byte {
	if e := effectiveScore(ch); e != nil {
		return byte(e.AttackRun & 0xff)
	}
	return 0
}

func playerCurHP(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.CurHP
	}
	return 0
}

func playerMaxHP(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.MaxHP
	}
	return 0
}

func playerCurMP(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.CurMP
	}
	return 0
}

func playerMaxMP(ch *model.Char) uint32 {
	if e := effectiveScore(ch); e != nil {
		return e.MaxMP
	}
	return 0
}

func setPlayerCurHP(ch *model.Char, value uint32) {
	if ch == nil {
		return
	}
	ensureScore(ch)
	value = minU32(value, playerMaxHP(ch))
	// Keep the live value within the effective runtime cap. Limit the persisted
	// base to its own cap so autosave never writes a current value above max.
	ch.Score.CurHP = minU32(value, ch.Score.MaxHP)
	if ch.RuntimeScore != nil {
		ch.RuntimeScore.CurHP = value
	} else {
		applyScore(ch)
	}
}

func setPlayerCurMP(ch *model.Char, value uint32) {
	if ch == nil {
		return
	}
	ensureScore(ch)
	value = minU32(value, playerMaxMP(ch))
	// Keep the live value within the effective runtime cap. Limit the persisted
	// base to its own cap so autosave never writes a current value above max.
	ch.Score.CurMP = minU32(value, ch.Score.MaxMP)
	if ch.RuntimeScore != nil {
		ch.RuntimeScore.CurMP = value
	} else {
		applyScore(ch)
	}
}

func playerAttack(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Attack)
	}
	return 0
}

func playerMagicAttack(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.MagicAttack)
	}
	return 0
}

func playerDefense(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Defense)
	}
	return 0
}

func playerStr(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Str)
	}
	return 0
}

func playerInt(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Int)
	}
	return 0
}

func playerDex(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Dex)
	}
	return 0
}

func playerCon(ch *model.Char) int {
	if e := effectiveScore(ch); e != nil {
		return int(e.Con)
	}
	return 0
}

func restorePlayerHP(ch *model.Char, amount uint32) uint32 {
	old := playerCurHP(ch)
	maxHP := playerMaxHP(ch)
	sum := uint64(old) + uint64(amount)
	if sum > uint64(maxHP) {
		sum = uint64(maxHP)
	}
	setPlayerCurHP(ch, uint32(sum))
	return playerCurHP(ch) - old
}

func restorePlayerMP(ch *model.Char, amount uint32) uint32 {
	old := playerCurMP(ch)
	maxMP := playerMaxMP(ch)
	sum := uint64(old) + uint64(amount)
	if sum > uint64(maxMP) {
		sum = uint64(maxMP)
	}
	setPlayerCurMP(ch, uint32(sum))
	return playerCurMP(ch) - old
}

func spendPlayerMP(ch *model.Char, amount uint32) bool {
	current := playerCurMP(ch)
	if current < amount {
		return false
	}
	setPlayerCurMP(ch, current-amount)
	return true
}

func wireScoreState(ch *model.Char) *model.Score {
	return effectiveScore(ch)
}

// playerCombatMP returns the authoritative MP; packet builders own any field-width encoding.
func playerCombatMP(ch *model.Char) uint32 {
	return playerCurMP(ch)
}

func minU32(a, b uint32) uint32 {
	if a < b {
		return a
	}
	return b
}
