package game

import (
	"math"
	"math/bits"
	"time"

	"wydgo/internal/model"
)

// scaleCombatValue keeps integer truncation and saturates only the quotient.
// The divisor is positive.
func scaleCombatValue(value, multiplier int64, divisor uint64) int64 {
	negative := (value < 0) != (multiplier < 0)
	if value < 0 {
		value = -value
	}
	if multiplier < 0 {
		multiplier = -multiplier
	}
	// The unsigned conversion also represents the magnitude of MinInt64.
	high, low := bits.Mul64(uint64(value), uint64(multiplier))
	limit := uint64(math.MaxInt64)
	if negative {
		limit++
	}
	result := limit
	if high < divisor {
		quotient, _ := bits.Div64(high, low, divisor)
		result = min(quotient, limit)
	}
	if negative {
		return -int64(result)
	}
	return int64(result)
}

const (
	affectCourage        byte = 30
	couragePhysicalBonus int  = 1_000
	courageMagicBonus    int  = 2_000
)

// canInitiatePvP is the server PvP authority. Like W2PP GetFunc, both players
// must stand in a PK cell (AttributeMap 0x40 without 0x01); a modified client
// cannot attack in a safe area. Guild war arenas are PK cells. A player cannot
// attack a visible member of its own or allied guild, also in a challenge.
func (w *World) canInitiatePvP(attacker, target *Player) bool {
	if w.criticalPlayerReserved(attacker) || w.criticalPlayerReserved(target) {
		return false
	}
	if attacker == nil || target == nil ||
		!w.terrain.PvPZone(attacker.X, attacker.Y) || !w.terrain.PvPZone(target.X, target.Y) {
		return false
	}
	friendly := w.showsFriendlyGuild(attacker, target)
	if allowed, handled := w.challengePvP(attacker, target); handled {
		return allowed && !friendly
	}
	if allowed, handled := w.guildWarPvP(attacker, target); handled {
		return allowed
	}
	// Future Kingdom, Castle or Guild War exceptions must be authorized here
	// explicitly without weakening PK Mode for ordinary combat.
	return attacker.PKMode && !friendly
}

// visibleGuildID returns the guild that the other clients receive for p. It is
// zero while the player hides the guild.
func visibleGuildID(p *Player) uint16 {
	if p == nil || p.Char == nil || p.GuildDisable {
		return 0
	}
	return p.Char.GuildID
}

// showsFriendlyGuild reports that both players show guilds and the target is
// in the guild of the attacker or in its ally. Hiding the guild on either side
// permits the attack. Like 7.59, only the declared alliance of the attacker
// counts.
func (w *World) showsFriendlyGuild(attacker, target *Player) bool {
	own, other := visibleGuildID(attacker), visibleGuildID(target)
	if own == 0 || other == 0 {
		return false
	}
	if own == other {
		return true
	}
	if w.guilds == nil {
		return false
	}
	guild := w.guilds.FindByID(own)
	return guild != nil && guild.Ally == other
}

func couragePvEMobTarget(m *Mob) bool {
	return m != nil && m.SummonerID == 0 && !m.GuildWarTower && m.noatumActor == 0 && m.Def != nil && m.Def.IsMonster()
}

// applyCouragePvEDamage adds Courage's fixed bonus only to a valid monster hit.
// It does not modify Score or affect PvP; the bonus belongs to each resolved
// authoritative PvE hit.
func applyCouragePvEDamage(ch *model.Char, damage int, magical bool) int {
	return applyCouragePvEDamageAt(ch, damage, magical, time.Now())
}

func applyCouragePvEDamageAt(ch *model.Char, damage int, magical bool, now time.Time) int {
	if damage <= 0 || activePlayerAffectAt(ch, affectCourage, now) == nil {
		return damage
	}
	bonus := couragePhysicalBonus
	if magical {
		bonus = courageMagicBonus
	}
	if damage > int(maxScoreValue)-bonus {
		return int(maxScoreValue)
	}
	return damage + bonus
}

// Damage algorithms originate from WYD 7.48 SOURCE SERVER/Code/Basedef.cpp.
// The caller supplies the effective attack and defense for each combat path.
// Historical origin alone does not establish native runtime parity.

// hitDamage resolves one hit using BASE_GetDamage (Basedef.cpp:1553):
// tdam = dam - ac/2, combat-skill variance, low-end smoothing, and a minimum of 1.
// dam is attack, ac is target defense, and combat is the combat skill level:
// TK Combat Sensibility gives Special[2]/20 (native 7.48 help 5014), others 0.
func hitDamageWithRNG(dam, ac, combat int, intn func(int) int) int {
	tdam := dam - ac/2
	c := combat / 2
	if c > 7 {
		c = 7
	}
	delta := 12 - c
	rnd := intn(delta) + c + 99 // 99..110 variance
	tdam = rnd * tdam / 100
	switch {
	case tdam < -50:
		tdam = 0
	case tdam < 0:
		tdam = (tdam + 50) / 7
	case tdam <= 50:
		tdam = 5*tdam/4 + 7
	}
	if tdam <= 0 {
		tdam = 1
	}
	return tdam
}

func hitDamage(dam, ac, combat int) int {
	return hitDamageWithRNG(dam, ac, combat, realRNG{}.Intn)
}

var hitRateProgression = func() [1024]int {
	var table [1024]int
	start, quadrant := 0, 0
	for jump := 512; jump > 0; jump /= 2 {
		for i := 0; i < len(table); i += jump {
			if table[i] != 0 {
				continue
			}
			switch quadrant {
			case 0:
				table[i] = start
			case 1:
				table[i] = 512 - start
			case 2:
				table[i] = start + 512
			case 3:
				table[i] = 1024 - start
			}
			if table[i] > 999 {
				table[i] = 999
			}
			quadrant++
			if quadrant >= 4 {
				quadrant = 0
				start++
			}
		}
	}
	table[0] = 512
	return table
}()

func attackSpeedPercent(ch *model.Char) int {
	if ch == nil {
		return 100
	}
	if ch.RuntimeScore != nil && ch.RuntimeAttackSpeedPercent > 0 {
		return ch.RuntimeAttackSpeedPercent
	}
	// The high nibble stores ten-point bonuses above the implicit 100% base.
	// The character panel also includes the unquantized remainder of DEX/items.
	return 100 + int(effectiveScore(ch).AttackRun>>4&0x0F)*10
}

func packedAttackSpeed(bonusPercent int) uint32 {
	return uint32(clampInt(bonusPercent, 0, 150)/10) << 4
}

func doubleHitChance(ch *model.Char) int {
	if ch == nil {
		return 0
	}
	// Project rule: 201% and above guarantee a double; exactly 200% does not.
	if attackSpeedPercent(ch) > 200 {
		return 100
	}
	// Preserve the existing ten-point probability bands below that threshold.
	return clampInt(int(effectiveScore(ch).AttackRun>>4&0x0F)*10-50, 0, 100)
}

type physicalHitResult struct {
	Damage   uint32
	Flank    uint32
	Hit      bool
	Double   bool
	Critical bool
}

const cannonSkill = 97

// directPvPDamage applies the TMSRVIN 7.59 reduction to a direct player hit on
// another player or on a combat summon: one quarter, or one half for the
// cannon. The Air Blade bonus is not reduced. A hit that lands deals at least 1.
// Apply it before the mount, gem, equipment and Mana Control modifiers.
func directPvPDamage(damage, airBlade uint32, skillIndex int) uint32 {
	if damage == 0 {
		return 0
	}
	divisor := uint32(4)
	if skillIndex == cannonSkill {
		divisor = 2
	}
	airBlade = min(airBlade, damage)
	return max(1, (damage-airBlade)/divisor+airBlade)
}

// playerDamageToMob reduces a direct player hit when the target is a combat
// summon. Its defense is not doubled. Damage on monsters does not change.
func playerDamageToMob(m *Mob, damage, airBlade uint32, skillIndex int) uint32 {
	if !isCombatSummon(m) {
		return damage
	}
	return directPvPDamage(damage, airBlade, skillIndex)
}

// resolvePlayerPvPDamage follows the item modifier order in TMSRVIN 0x519CA0.
func (w *World) resolvePlayerPvPDamage(attacker, target *Player, damage uint32, now time.Time) uint32 {
	rider, _ := w.resolvePlayerPvPHit(attacker, target, damage, now)
	return rider
}

// resolvePlayerPvPHit also returns the MP that Mana Control spent. The MP before
// the hit cannot give it: a mount death can change the MP of the rider.
func (w *World) resolvePlayerPvPHit(attacker, target *Player, damage uint32, now time.Time) (rider, manaSpent uint32) {
	damage = uint32(w.absorbMountDamage(target, int(damage)))
	if damage == 0 {
		return 0, 0
	}
	damage = addFlatDamage(damage, w.equipmentGemBonuses(attacker.Char).forceDamage)
	damage = absorbFlatDamage(damage, w.playerFlatDamageAbsorb(target.Char))
	attack := w.equipmentPvPAbility(attacker.Char, "EF_HWORDGUILD")
	defense := w.equipmentPvPAbility(target.Char, "EF_LWORDGUILD")
	result := int64(damage) * int64(1000+attack) / 1000
	result = result * int64(1000-min(defense, 1000)) / 1000
	total := extendedValue(result)
	rider = absorbManaControlShareAt(target.Char, total, pvpManaControlPercent, now)
	return rider, total - rider
}

func (r physicalHitResult) visualFlags() byte {
	var flags byte
	if r.Double {
		flags |= 1
	}
	if r.Critical {
		flags |= 2
	}
	if r.Flank > 0 {
		flags |= 4
	}
	return flags
}

const huntressAirBladeBit uint32 = 0x200000

// applyHuntressAirBlade ports the Huntress Air Blade passive from the
// physical MSG_AttackTwo path. The native order is important: the passive
// bonus is added before Double Hit, so a double action repeats the bonus too.
func applyHuntressAirBlade(hit physicalHitResult, ch *model.Char, targetDefense int,
	eligible bool, intn func(int) int) physicalHitResult {
	if !eligible || !hit.Hit || ch == nil || ch.Class != 3 ||
		ch.LearnedSkill&huntressAirBladeBit == 0 || intn == nil {
		return hit
	}
	if intn(4) != 0 { // native 25% proc
		return hit
	}
	score := effectiveScore(ch)
	if score == nil {
		return hit
	}
	return addHuntressAirBlade(hit, huntressAirBladeBonus(score, targetDefense, intn))
}

// applyHuntressAirBladePvP uses the TMSRVIN 7.59 bonus on another player: half
// of the mean of attack and mastery, with 250 more for the finisher and 150 more
// for a Celestial. An Arch target takes two thirds and a Celestial target one third.
// directPvPDamage does not reduce this bonus.
func applyHuntressAirBladePvP(hit physicalHitResult, ch, target *model.Char, eligible bool,
	intn func(int) int) physicalHitResult {
	if !eligible || !hit.Hit || ch == nil || ch.Class != 3 ||
		ch.LearnedSkill&huntressAirBladeBit == 0 || intn == nil || intn(4) != 0 {
		return hit
	}
	bonus := (int64(playerMastery(ch, 3)) + int64(playerAttack(ch))) / 2
	if ch.LearnedSkill&(1<<23) != 0 {
		bonus += 250
	}
	if isCelestialEvolution(ch) {
		bonus += 150
	}
	switch {
	case isArch(target):
		bonus = 2 * bonus / 3
	case isCelestialEvolution(target):
		bonus /= 3
	}
	return addHuntressAirBlade(hit, int(min(bonus/2, int64(maxScoreValue))))
}

func huntressAirBladeBonus(score *model.Score, targetDefense int, intn func(int) int) int {
	source := uint64(score.Mastery[3]) + uint64(score.Str)
	if source > uint64(maxScoreValue) {
		source = uint64(maxScoreValue)
	}
	bonus := hitDamageWithRNG(int(source), targetDefense, 0, intn)
	if bonus > 0 {
		bonus /= 2
	}
	if bonus < 60 {
		bonus = 60
	}
	return clampInt(bonus, 0, int(maxScoreValue))
}

func addHuntressAirBlade(hit physicalHitResult, bonus int) physicalHitResult {
	hit.Flank = uint32(bonus)
	repeats := uint64(1)
	if hit.Double {
		repeats = 2
	}
	total := uint64(hit.Damage) + uint64(hit.Flank)*repeats
	if total > uint64(maxScoreValue) {
		total = uint64(maxScoreValue)
	}
	hit.Damage = uint32(total)
	return hit
}

// rollPhysicalHitFlags ports WYD 7.48 BASE_GetDoubleCritical. Double Hit follows
// the server-owned 1,024-step progression derived from the high AttackRun
// nibble; Critical is an independent per-mille roll. Both bits may be set by the
// same action, and the client-supplied Progress field is never authoritative.
func rollPhysicalHitFlags(ch *model.Char, progress *uint16, intn func(int) int) (double, critical bool) {
	if ch == nil || progress == nil || intn == nil {
		return false, false
	}
	index := int(*progress & 0x3FF)
	*progress = (*progress + 1) & 0x3FF
	doubleThreshold := clampInt(doubleHitChance(ch)*10, 0, 1000)
	double = hitRateProgression[index] < doubleThreshold
	// Critical is in tenths of a percent, exactly what the item tooltip and
	// the Character panel display; 1000 is a guaranteed critical.
	critical = intn(1000) < clampInt(int(effectiveScore(ch).Critical), 0, maxCriticalPerMille)
	return double, critical
}

func playerHitsMobWithRNG(atk *Player, m *Mob, intn func(int) int) uint32 {
	return playerHitsMobAt(atk, m, intn, time.Now())
}

func playerHitsMobAt(atk *Player, m *Mob, intn func(int) int, now time.Time) uint32 {
	return playerPhysicalHitMobAt(atk, m, 0, intn, now).Damage
}

func playerPhysicalHitMobAt(atk *Player, m *Mob, criticalDamage int, intn func(int) int, now time.Time) physicalHitResult {
	if atk == nil || atk.Char == nil {
		return physicalHitResult{}
	}
	ch := atk.Char
	double, critical := rollPhysicalHitFlags(ch, &atk.AttackProgress, intn)
	if m == nil || m.Def == nil || !combatRollHits(playerVersusMobAccuracy(ch, m.Def), intn) {
		return physicalHitResult{Double: double, Critical: critical}
	}
	return resolvedPlayerHitMobAt(ch, m, double, critical, criticalDamage, intn, now)
}

func resolvedPlayerHitMobAt(ch *model.Char, m *Mob, double, critical bool, criticalDamage int,
	intn func(int) int, now time.Time) physicalHitResult {
	attack := playerAttack(ch)
	if critical {
		attack = (150 + intn(2)*10 + criticalDamage) * attack / 100
	}
	dam := hitDamageWithRNG(attack, effectiveMobDefenseAt(m, now), skillDamageMastery(ch), intn)
	// The client splits the total into two numbers. Apply Courage to each hit.
	if couragePvEMobTarget(m) {
		dam = applyCouragePvEDamageAt(ch, dam, false, now)
	}
	if double {
		dam *= 2
	}
	return physicalHitResult{Damage: uint32(clampInt(dam, 0, int(maxScoreValue))),
		Hit: true, Double: double, Critical: critical}
}

// playerPhysicalFollowupHitMobAt resolves an additional physical target from
// the same native attack action. MSG_AttackTwo rolls Double/Critical only for
// Dam[0]; later Dam slots reuse those flags but still run their own miss/parry
// check and defense calculation.
func playerPhysicalFollowupHitMobAt(atk *Player, m *Mob, double, critical bool, criticalDamage int,
	intn func(int) int, now time.Time) physicalHitResult {
	if atk == nil || atk.Char == nil || m == nil || m.Def == nil ||
		!combatRollHits(playerVersusMobAccuracy(atk.Char, m.Def), intn) {
		return physicalHitResult{}
	}
	return resolvedPlayerHitMobAt(atk.Char, m, double, critical, criticalDamage, intn, now)
}

func playerHitsMob(atk *Player, m *Mob) uint32 {
	return playerHitsMobWithRNG(atk, m, realRNG{}.Intn)
}

func (w *World) playerHitsMob(atk *Player, m *Mob) uint32 {
	return playerPhysicalHitMobAt(atk, m, w.weaponCriticalDamage(atk), w.intn, w.now()).Damage
}

// playerHitsPlayer uses PvE's server-owned hit/critical progression with twice
// the target character's authoritative defense, and its evasion (TMSRVIN 7.59).
// directPvPDamage then reduces the result.
func playerHitsPlayerWithRNG(atk, target *Player, intn func(int) int) uint32 {
	return playerPhysicalHitPlayerWithRNG(atk, target, 0, intn).Damage
}

func playerPhysicalHitPlayerWithRNG(atk, target *Player, criticalDamage int, intn func(int) int) physicalHitResult {
	if atk == nil || atk.Char == nil || target == nil || target.Char == nil {
		return physicalHitResult{}
	}
	double, critical := rollPhysicalHitFlags(atk.Char, &atk.AttackProgress, intn)
	if !combatRollHits(playerVersusPlayerAccuracy(atk.Char, target.Char), intn) {
		return physicalHitResult{Double: double, Critical: critical}
	}
	attack := playerAttack(atk.Char)
	if critical {
		attack = (130 + intn(3)*10 + criticalDamage) * attack / 100
	}
	dam := hitDamageWithRNG(attack, 2*playerDefense(target.Char), skillDamageMastery(atk.Char), intn)
	if double {
		dam *= 2
	}
	return physicalHitResult{Damage: uint32(clampInt(dam, 0, int(maxScoreValue))),
		Hit: true, Double: double, Critical: critical}
}

func playerPhysicalFollowupHitPlayerWithRNG(atk, target *Player, double, critical bool, criticalDamage int,
	intn func(int) int) physicalHitResult {
	if atk == nil || atk.Char == nil || target == nil || target.Char == nil ||
		!combatRollHits(playerVersusPlayerAccuracy(atk.Char, target.Char), intn) {
		return physicalHitResult{}
	}
	attack := playerAttack(atk.Char)
	if critical {
		attack = (130 + intn(3)*10 + criticalDamage) * attack / 100
	}
	dam := hitDamageWithRNG(attack, 2*playerDefense(target.Char), skillDamageMastery(atk.Char), intn)
	if double {
		dam *= 2
	}
	return physicalHitResult{Damage: uint32(clampInt(dam, 0, int(maxScoreValue))),
		Hit: true, Double: double, Critical: critical}
}

func playerHitsPlayer(atk, target *Player) uint32 {
	return playerHitsPlayerWithRNG(atk, target, realRNG{}.Intn)
}

func (w *World) playerHitsPlayer(atk, target *Player) uint32 {
	return playerPhysicalHitPlayerWithRNG(atk, target, w.weaponCriticalDamage(atk), w.intn).Damage
}

// mobHitsPlayer resolves physical mob-to-player damage.
func mobHitsPlayerWithRNG(m *Mob, def *model.Char, intn func(int) int) uint32 {
	return mobHitsPlayerAt(m, def, intn, time.Now())
}

func mobHitsPlayerAt(m *Mob, def *model.Char, intn func(int) int, now time.Time) uint32 {
	return mobPhysicalHitPlayerAt(m, def, intn, now).Damage
}

func mobPhysicalHitPlayerAt(m *Mob, def *model.Char, intn func(int) int, now time.Time) physicalHitResult {
	if m == nil || m.Def == nil || def == nil {
		return physicalHitResult{}
	}
	if !combatRollHits(mobVersusPlayerAccuracy(m.Def, def), intn) {
		return physicalHitResult{}
	}
	damage := mobPhysicalDamageAt(m, playerDefense(def), intn, now)
	return physicalHitResult{Damage: damage, Hit: true}
}

// TMSRVIN 7.59 (0x4DECC0) passes current attack directly to the damage
// calculation. Level, STR and DEX do not add a second bonus on each hit.
func mobPhysicalDamageAt(attacker *Mob, defense int, intn func(int) int, now time.Time) uint32 {
	dam := hitDamageWithRNG(effectiveMobAttackAt(attacker, now), defense, 0, intn)
	return uint32(clampInt(dam, 0, int(maxScoreValue)))
}

// mobPhysicalHitMobAt resolves the same BASE_GetDamage path for monster and
// summon attacks against a monster. The caller performs the accuracy roll;
// this helper owns only effective attack, effective defense and damage.
func mobPhysicalHitMobAt(attacker, target *Mob, intn func(int) int, now time.Time) uint32 {
	if attacker == nil || attacker.Def == nil || attacker.Def.Score == nil ||
		target == nil || target.Def == nil || target.Def.Score == nil {
		return 0
	}
	return mobPhysicalDamageAt(attacker, effectiveMobDefenseAt(target, now), intn, now)
}

func mobHitsPlayer(m *Mob, def *model.Char) uint32 {
	return mobHitsPlayerWithRNG(m, def, realRNG{}.Intn)
}

func (w *World) mobHitsPlayer(m *Mob, def *model.Char) uint32 {
	return mobHitsPlayerAt(m, def, w.intn, w.now())
}
