package game

import (
	"encoding/binary"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func ultimateSkillGold(ch *model.Char) uint32 {
	if isCelestialEvolution(ch) {
		return 50_000_000
	}
	if isArch(ch) {
		return 10_000_000
	}
	return 5_000_000
}

func (w *World) onLearnSkill(s *net.Session, p *Player, itemIndex int) {
	w.onLearnSkillAtMaster(s, p, itemIndex, 0)
}

// onLearnSkillAtMaster validates legacy shop (0x379) and 7.48 ApplyBonus type 2
// learning requests. TargetID confirms the server-selected master; it cannot
// select a different master or bypass the current interaction boundary.
func (w *World) onLearnSkillAtMaster(s *net.Session, p *Player, itemIndex int, requestedMasterID uint16) {
	reject := func(message string) {
		if s != nil {
			s.Send(wire.MessagePanel(w.tr(message)))
		}
	}
	if p == nil || p.Char == nil || !p.InWorld || playerCurHP(p.Char) == 0 {
		reject("The character could not be validated to learn this skill.")
		return
	}
	ch := p.Char
	var proposed *model.Account
	if w.criticalWrites != nil {
		if w.shuttingDown || p.PersistencePoisoned || s == nil || s != p.Session || s.IsClosed() ||
			w.criticalPlayerReserved(p) {
			return
		}
		if p.Account == nil || p.CharSlot < 0 || p.CharSlot >= len(p.Account.Chars) ||
			p.Char != &p.Account.Chars[p.CharSlot] {
			reject("The character could not be validated to learn this skill.")
			return
		}
		// Recalculation also changes persisted point balances and base vitals.
		// Validate and plan on a private character, never on a reserved/live one.
		proposed = accountStateSnapshot(p.Account)
		ch = &proposed.Chars[p.CharSlot]
	}
	if requestedMasterID != 0 && requestedMasterID != p.ShopNPC {
		log.Printf("[#%d] invalid skill master requested=%d open=%d", s.ID, requestedMasterID, p.ShopNPC)
		reject("Invalid skill master.")
		return
	}
	master, interactionErr := w.resolveNPCInteraction(p, p.ShopNPC)
	if interactionErr != nil || master.Def.Score == nil || master.Def.Score.Merchant != skillMasterMerchant {
		log.Printf("[#%d] skill learning without a valid open master", s.ID)
		reject("Open a valid skill master first.")
		return
	}
	found := false
	for _, item := range master.Def.Vende {
		if int(item.Index) == itemIndex {
			found = true
			break
		}
	}
	if !found || itemIndex < 5000 || itemIndex > 5095 {
		log.Printf("[#%d] skill item=%d not sold by the open master", s.ID, itemIndex)
		reject("This skill is not available from this master.")
		return
	}
	globalSkill := itemIndex - 5000
	skillClass, localSkill := globalSkill/24, globalSkill%24
	if skillClass != int(ch.Class) {
		log.Printf("[#%d] attempted to learn another class's skill: item=%d", s.ID, itemIndex)
		reject("This skill belongs to another class.")
		return
	}
	skill, ok := w.skills[globalSkill]
	itemDef, itemOK := w.items[uint16(itemIndex)]
	if !ok || !itemOK {
		log.Printf("[#%d] skill %d missing from catalog", s.ID, globalSkill)
		reject("This skill's data is unavailable.")
		return
	}
	bit := uint32(1) << localSkill
	if ch.LearnedSkill&bit != 0 {
		reject("This skill has already been learned.")
		return
	}
	w.recalcPlayer(ch)
	// Native Celestial forms skip book level and mastery requirements.
	celestial := isCelestialEvolution(ch)
	if int(playerSkillPoints(ch)) < skill.SkillPoint {
		log.Printf("[#%d] insufficient points for skill=%d points=%d/%d", s.ID,
			globalSkill, playerSkillPoints(ch), skill.SkillPoint)
		reject("Insufficient Skill Points to learn this skill.")
		return
	}
	if !celestial && int(playerLevel(ch)) < itemDef.ReqLevel {
		log.Printf("[#%d] insufficient level for skill=%d level=%d/%d", s.ID,
			globalSkill, playerLevel(ch), itemDef.ReqLevel)
		reject("Insufficient level to learn this skill.")
		return
	}
	if !celestial && (int(playerMastery(ch, 1)) < itemDef.ReqInt ||
		int(playerMastery(ch, 2)) < itemDef.ReqDex ||
		int(playerMastery(ch, 3)) < itemDef.ReqCon) {
		log.Printf("[#%d] insufficient mastery for skill=%d mastery=%v", s.ID,
			globalSkill, effectiveScore(ch).Mastery)
		reject("Insufficient mastery to learn this skill.")
		return
	}
	oldGold, oldLearned := ch.Gold, ch.LearnedSkill
	if localSkill == 7 || localSkill == 15 || localSkill == 23 {
		if ch.LearnedSkill&((1<<7)|(1<<15)|(1<<23)) != 0 {
			reject("You have already learned the ultimate skill from another branch.")
			return
		}
		branchStart := localSkill - 7
		for i := branchStart; i < localSkill; i++ {
			if ch.LearnedSkill&(uint32(1)<<i) == 0 {
				reject("Learn all previous skills in this branch first.")
				return
			}
		}
		cost := ultimateSkillGold(ch)
		if ch.Gold < cost {
			reject("Insufficient gold to learn the ultimate skill.")
			return
		}
		ch.Gold = goldAfterCost(ch.Gold, cost)
	}
	ch.LearnedSkill |= bit
	w.recalcPlayer(ch)
	filterShortSkills(ch)
	if proposed != nil {
		if err := w.queueSkillLearning(p, proposed, globalSkill, skill); err != nil {
			log.Printf("[#%d] submit learned skill: %v", s.ID, err)
			reject("The skill could not be saved. Please try again.")
		}
		return
	}
	// Persist before confirmation: learning changes the skill mask and may
	// deduct gold. Restore both on failure, as with refinement, trade and quests.
	if err := w.saveAccount(p.Account); err != nil {
		p.Char.Gold, p.Char.LearnedSkill = oldGold, oldLearned
		w.recalcPlayer(p.Char)
		filterShortSkills(p.Char)
		log.Printf("[#%d] save learned skill: %v", s.ID, err)
		reject("The skill could not be saved. Please try again.")
		return
	}
	s.Send(playerScorePacket(p))
	s.Send(wire.UpdateEtc(p.ID, *p.Char))
	s.Send(w.formBar(p))
	log.Printf("[#%d] learned skill=%d %q cost=%d remaining points=%d", s.ID,
		globalSkill, skill.Name, skill.SkillPoint, playerSkillPoints(p.Char))
}

type skillCastRequest struct {
	Skill             int
	Motion            byte
	TargetID          uint16
	SecondaryTargetID uint16
	TargetX           uint16
	TargetY           uint16
}

func parseAttackSkill(pkt []byte) skillCastRequest {
	// Unlike p39D_754/p36C in PacketProtocolV754, 7.48 always sends SkillId@24
	// and Motion@28, including multi-target 0x36C packets after offset 44.
	if len(pkt) >= 30 {
		req := skillCastRequest{
			Skill:   int(int16(binary.LittleEndian.Uint16(pkt[24:26]))),
			Motion:  pkt[28],
			TargetX: binary.LittleEndian.Uint16(pkt[20:22]),
			TargetY: binary.LittleEndian.Uint16(pkt[22:24]),
		}
		// The p39D/p39E/p367 family carries its first target at offset 44.
		// Validate that ID; ignore client-provided damage and other state fields.
		if len(pkt) >= 46 {
			req.TargetID = binary.LittleEndian.Uint16(pkt[44:46])
		}
		if len(pkt) >= 50 {
			req.SecondaryTargetID = binary.LittleEndian.Uint16(pkt[48:50])
		}
		return req
	}
	return skillCastRequest{Skill: -1, Motion: 5}
}

func skillManaCost(skill model.SkillDef, mastery, saveMana int) int {
	cost := skill.ManaSpent * (100 + mastery/2) / 100
	if saveMana < 0 {
		saveMana = 0
	}
	if saveMana > 99 {
		saveMana = 99
	}
	return cost * (100 - saveMana) / 100
}

// skillVisualLevel is sent to the client as SkillParm. A zero value makes the
// 7.48 client suppress several target particles even though the server has
// already accepted and applied the skill.
func skillVisualLevel(mastery int) byte {
	return byte(clampInt(mastery, 1, 255))
}

func explosionBashBaseDamage(baseDamage, intelligence, currentMP int) int {
	return baseDamage + intelligence + currentMP
}

func explosionBashRetainedMP(ch *model.Char, currentMP uint32) uint32 {
	if ch != nil && celestialEvolution(ch.Evolution) && ch.LearnedSkill&0x100 != 0 {
		return currentMP / 2
	}
	return currentMP / 5
}

func immobileStructureFace(face uint16, include53 bool) bool {
	switch face {
	case 219, 220, 357, 358, 362:
		return true
	case 53:
		return include53
	default:
		return false
	}
}

func (w *World) mobImmuneToDivineFuryPull(m *Mob) bool {
	if m == nil || m.Dead || m.HP == 0 || m.Def == nil {
		return true
	}
	if m.GuildWarTower || m.noatumActor != 0 || m.crystalRole != crystalNone || isThornWall(m) {
		return true
	}
	if m.Def.Score != nil && m.Def.Score.Merchant != 0 {
		return true
	}
	if !m.Def.IsMonster() || strings.EqualFold(m.Def.CombatRole, "boss") ||
		immobileStructureFace(m.Def.Equip.Elmo.Index, false) {
		return true
	}
	return isKefraBoss(m) || w.bossFor(m.ID) != nil || w.bossSpawnStateForMob(m.ID) != nil
}

func (w *World) forcedPlayerStepAllowed(p *Player, x, y uint16, now time.Time) bool {
	if p == nil {
		return false
	}
	return w.guildCityAreaStepAllowed(p, x, y) && w.challengeStepAllowed(p, x, y) &&
		w.oxStepAllowed(p, x, y) && !w.oxMovementFrozenAt(p, now) &&
		w.newbieZoneDestinationAllowed(p, x, y) &&
		hiddenValleyDestinationAllowed(p, x, y, now)
}

func (w *World) forcedPlayerDestinationFree(p *Player, x, y uint16, now time.Time) bool {
	return w.forcedPlayerStepAllowed(p, x, y, now) &&
		!w.positionOccupiedInGameplaySpace(x, y, w.gameplaySpaceForPlayer(p), nil, p, nil)
}

func (w *World) findForcedPlayerPosition(p *Player, x, y, radius uint16, now time.Time) (uint16, uint16, bool) {
	if w.playerRuntimeInstanceID(p.ID) == "" {
		if !w.guildCityAreaAllowed(p.Char, x, y) {
			return 0, 0, false
		}
		return w.searchLanding(x, y, max(int(radius), 2)+4, func(px, py uint16) bool {
			return (p.X != px || p.Y != py) && w.guildCityAreaAllowed(p.Char, px, py) && w.forcedPlayerDestinationFree(p, px, py, now)
		})
	}
	// The placement search can return its occupied anchor when no tile fits.
	x, y = w.findFreeGameplayPosition(p, p, x, y, radius)
	if (x == p.X && y == p.Y) || !w.forcedPlayerDestinationFree(p, x, y, now) {
		return 0, 0, false
	}
	return x, y, true
}

func skillCooldownDuration(skill model.SkillDef) time.Duration {
	if skill.Index == cancellationSkill || skill.Index == 102 { // Cancellation/Soul Limit: W2PP forces skilldelay=1.
		return time.Second
	}
	return time.Duration(skill.Delay) * time.Second
}

// TK has two magical families (Trust and Magic Sword) and one physical family
// (Trans). Classification uses the class-local skill index.
func tkTransformationSkill(skillIndex int) bool {
	return skillIndex >= 0 && skillIndex < 24 && (skillIndex%24)/8 == 1
}

// The official TMSRVIN loads TMSRV2 SkillData.csv, whose Huntress order
// differs from the 7.48 client. This maps each 7.48 skill to the server skill
// with the same name. Hard_Sale (81), Discount (83) and Backpack (85) have no
// server entry.
var huntressServerSkill = map[int]int{
	72: 72, 73: 73, 74: 75, 75: 95, 76: 76, 77: 77, 78: 78, 79: 81,
	80: 80, 82: 74, 84: 84, 86: 85, 87: 87, 88: 88, 89: 89, 90: 82,
	91: 90, 92: 91, 93: 93, 94: 86, 95: 79,
}

// The official server swaps these TransKnight skills relative to 7.48.
// Speed Up (9) has no server entry; server skill 9 is Two-Hand Master,
// which 7.48 does not have.
var transKnightServerSkill = map[int]int{2: 16, 3: 13, 13: 3, 16: 2}

const transKnightTwoHandMaster = 9

func serverSkillIndex(ch *model.Char, skillIndex int) int {
	if ch != nil && ch.Class == 0 {
		if mapped, ok := transKnightServerSkill[skillIndex]; ok {
			return mapped
		}
	}
	if ch != nil && ch.Class == 3 {
		if mapped, ok := huntressServerSkill[skillIndex]; ok {
			return mapped
		}
	}
	return skillIndex
}

// serverSkillLearned tests an official TMSRVIN learned bit (class-local
// server skill) against the 7.48 skill with the same name.
func serverSkillLearned(ch *model.Char, serverLocal int) bool {
	if ch == nil {
		return false
	}
	switch ch.Class {
	case 0:
		if serverLocal == transKnightTwoHandMaster {
			return false
		}
		for skill, mapped := range transKnightServerSkill {
			if mapped == serverLocal {
				return learnedLocal(ch, skill)
			}
		}
	case 3:
		for skill, mapped := range huntressServerSkill {
			if mapped == serverLocal+72 {
				return learnedLocal(ch, skill-72)
			}
		}
		return false
	}
	return learnedLocal(ch, serverLocal)
}

// baseSkillDamage adapts the historical 7.59 BASE_GetSkillDamage algorithm,
// including its weather modifiers for the caster's position (weather.go).
// TransKnight uses server name mapping. Huntress retains the 7.48 books.
func (w *World) baseSkillDamage(ch *model.Char, skill model.SkillDef) int {
	serverIndex := serverSkillIndex(ch, skill.Index)
	// The active 7.48 books define Huntress mastery and finisher ownership.
	// Name mapping to the 7.59 catalog must not move a skill to another tree.
	if ch.Class == 3 {
		serverIndex = skill.Index
	}
	local := serverIndex % 24
	kind := local/8 + 1
	special := int(playerMastery(ch, kind))
	level, base := clampInt(int(playerLevel(ch)), 0, 400), skill.InstanceValue
	weapon := w.equipmentDamage(ch)
	damage := 0
	if skill.InstanceType == 0 {
		switch serverIndex {
		case 11:
			damage = special/10 + skill.AffectValue
		case 13:
			damage = 3*special + skill.AffectValue
		case 41:
			damage = special/25 + 2
		case 43:
			damage = skill.AffectValue + special/3 + 15
		case 44:
			damage = 5 * (special/3 + 15)
		case 45:
			damage = special/10 + skill.AffectValue
		}
		return maxInt(1, damage)
	}
	if skill.InstanceType < 1 || skill.InstanceType > 5 {
		switch skill.InstanceType {
		case 6:
			damage = 3*special/2 + base
			if skill.Index == 29 && ch.LearnedSkill&0x80 != 0 {
				damage = 120 * damage / 100
			}
		case 11:
			damage = base
		default:
			damage = 2 * int(effectiveScore(ch).MagicAmp)
		}
		return maxInt(1, damage)
	}

	adc := ch.Equip[0].Index%10 > 5
	levelPart := level / 2
	if adc {
		levelPart = level
	}
	// Include base MagicAttack just as the displayed equipment.go calculation
	// does. Omitting it made a high persisted value affect the display but not
	// the skill, which then used only its INT component.
	magicAttackBase := 0
	if ch.Score != nil {
		magicAttackBase = int(ch.Score.MagicAttack)
	}
	if skill.Index == 97 {
		damage = 15*level + base
	} else {
		switch ch.Class {
		case 0:
			if tkTransformationSkill(serverIndex) {
				damage = 3*weapon + 3*playerStr(ch) + levelPart + special + base
			} else {
				damage = levelPart + special + base + weapon +
					playerInt(ch)/4 + playerInt(ch)/40 + magicAttackBase
			}
		case 1, 2:
			damage = playerInt(ch)/30 + playerInt(ch)/3 + levelPart + special + base + magicAttackBase
			if adc {
				damage += special
			}
		case 3:
			if skill.Index == 95 { // Rapid Hit uses the attack score in 7.48.
				return maxInt(1, playerAttack(ch))
			}
			damage = 3*weapon + 3*playerStr(ch) + level/2 + special + base
		}
	}
	scaledDamage := int64(applyWeatherDamage(damage, skillWeatherAt(w.weather, ch.X, ch.Y), skill))
	if skill.Index != 97 {
		if ch.Class != 3 && (ch.Class != 0 || !tkTransformationSkill(serverIndex)) {
			scaledDamage = scaleCombatValue(scaledDamage, 100+4*int64(effectiveScore(ch).MagicAmp), 100)
		}
		scaledDamage = scaleCombatValue(scaledDamage, 5, 4)
		if skillUsesMagic(ch, skill) {
			// Timed mounts keep their exact percentage contract, also used by
			// the displayed score. Adult mounts already contribute to MagicAmp.
			premium := w.premiumMountBonus(ch, w.now())
			scaledDamage = scaleCombatValue(scaledDamage, 100+int64(premium.magicPercent), 100)
		}
	}
	branch := local / 8
	finisher := branch*8 + 7
	if int(ch.Class) < 4 && ch.LearnedSkill&(uint32(1)<<finisher) != 0 {
		multipliers := [4][3]int{{115, 120, 115}, {110, 115, 115}, {110, 100, 100}, {110, 110, 120}}
		scaledDamage = scaleCombatValue(scaledDamage, int64(multipliers[ch.Class][branch]), 100)
	}
	// Even after maximum elemental defense and the lowest roll, this base
	// reaches the final damage cap. Leave headroom for skill-specific additions.
	const maxSkillBaseDamage = min(4*int64(maxScoreValue), int64(math.MaxInt))
	return int(max(1, min(scaledDamage, maxSkillBaseDamage)))
}

func skillUsesMagic(ch *model.Char, skill model.SkillDef) bool {
	if ch == nil || skill.InstanceType < 1 || skill.InstanceType > 5 {
		return false
	}
	return ch.Class != 3 && (ch.Class != 0 || !tkTransformationSkill(serverSkillIndex(ch, skill.Index)))
}

func resistanceForInstance(instance int, resist model.ElementalResists) int {
	switch instance {
	case 1, 2:
		return int(resist.Fire)
	case 3:
		return int(resist.Ice)
	case 4:
		return int(resist.Sacred)
	case 5:
		return int(resist.Thunder)
	default:
		return 0
	}
}

// applySkillResistance follows the historical 7.59 _MSG_Attack algorithm:
// mobs use half resistance before the (150-resist)% multiplier.
func applySkillResistance(damage, instance int, resist model.ElementalResists, targetIsMob bool) int {
	if instance < 1 || instance > 5 {
		return damage
	}
	value := clampInt(resistanceForInstance(instance, resist), 0, 100)
	if targetIsMob {
		value /= 2
	}
	return damage * (150 - value) / 100
}

func skillFinalDamageWithRNG(damage, defense, mastery int, intn func(int) int) int {
	defended := int64(damage) - int64(defense)/2
	if mastery > 15 {
		mastery = 15
	}
	rangeSize := 21 - mastery
	if rangeSize < 1 {
		rangeSize = 1
	}
	result := scaleCombatValue(defended, int64(intn(rangeSize)+mastery+90), 100)
	if result < -50 {
		result = 0
	} else if result < 0 {
		result = (result + 50) / 10
	} else if result <= 45 {
		result = result*5/4 + 5
	}
	return int(max(1, min(result, int64(maxScoreValue))))
}

func skillFinalDamage(damage, defense, mastery int) int {
	return skillFinalDamageWithRNG(damage, defense, mastery, realRNG{}.Intn)
}

func (w *World) skillFinalDamage(damage, defense, mastery int) int {
	return skillFinalDamageWithRNG(damage, defense, mastery, w.intn)
}

func skillDamageMastery(ch *model.Char) int {
	if ch != nil && ch.Class == 0 && learnedLocal(ch, 14) { // Combat Awareness
		return clampInt(int(playerMastery(ch, 2))/20, 0, 15)
	}
	return 0
}

func offensiveSkillAreaRadius(ch *model.Char, skill model.SkillDef) int {
	switch skill.TargetType {
	case 3:
		return 1
	case 4:
		return 2
	case 6:
		return 3
	case 5:
		// WYD 7.48 client: Special[3]/75, capped at 3, plus a base radius of 3.
		return 3 + clampInt(int(playerMastery(ch, 3))/75, 0, 3)
	default:
		return 0
	}
}

func offensiveSkillTargetLimit(ch *model.Char, skill model.SkillDef) int {
	if skill.Index == 95 { // preserve the existing native multi-hit special case
		return 1
	}
	if offensiveSkillAreaRadius(ch, skill) > 0 {
		return 13
	}
	return clampInt(skill.MaxTarget, 1, 2)
}

func offensiveSkillWireMaxTargets(ch *model.Char, skill model.SkillDef) int {
	if skill.Index == 95 {
		return clampInt(skill.MaxTarget, 1, 13)
	}
	if offensiveSkillAreaRadius(ch, skill) > 0 {
		return 13
	}
	return clampInt(skill.MaxTarget, 1, 13)
}

func skillAreaContains(casterX, casterY, primaryX, primaryY, candidateX, candidateY uint16,
	skill model.SkillDef, radius int) bool {
	if radius <= 0 {
		return false
	}
	if skill.TargetType != 5 {
		return chebyshev(primaryX, primaryY, candidateX, candidateY) <= radius
	}
	// TargetType 5 is the WYD 7.48 directional 90-degree cone. Use integer vector
	// math so target selection is deterministic on every platform.
	ax, ay := int(primaryX)-int(casterX), int(primaryY)-int(casterY)
	bx, by := int(candidateX)-int(casterX), int(candidateY)-int(casterY)
	if maxInt(absInt(bx), absInt(by)) > radius {
		return false
	}
	dot := ax*bx + ay*by
	cross := ax*by - ay*bx
	return dot > 0 && absInt(cross) <= dot
}

func (w *World) skillMonsterTargets(p *Player, req skillCastRequest, skill model.SkillDef) []*Mob {
	return w.skillMonsterTargetsAt(p, req, skill, w.now())
}

func skillCastRange(ch *model.Char, skill model.SkillDef) int {
	bonusRange := 0
	if specialSkillLearned(ch, 101) {
		bonusRange = 1
	}
	return skill.Range + bonusRange
}

func (w *World) skillMonsterTargetsAt(p *Player, req skillCastRequest, skill model.SkillDef, now time.Time) []*Mob {
	castRange := skillCastRange(p.Char, skill)
	primary := w.mobByID(req.TargetID)
	if primary == nil || primary.Dead || primary.HP == 0 || !w.playerCanInteractWithMobAt(p, primary, now) {
		return nil
	}
	primaryX, primaryY, ok := w.skillMobTile(p, primary, req, maxInt(attackRange, castRange), now)
	if !ok {
		return nil
	}
	limit := offensiveSkillTargetLimit(p.Char, skill)
	targets := []*Mob{primary}
	if limit == 1 {
		return targets
	}
	area := offensiveSkillAreaRadius(p.Char, skill)
	if area == 0 {
		secondary := w.mobByID(req.SecondaryTargetID)
		if secondary != nil && secondary != primary && !secondary.Dead && secondary.HP > 0 &&
			w.playerCanInteractWithMobAt(p, secondary, now) {
			if _, _, ok := w.skillMobTile(p, secondary, skillCastRequest{}, maxInt(1, castRange), now); ok {
				targets = append(targets, secondary)
			}
		}
		return targets
	}
	centerX, centerY := primaryX, primaryY
	if skill.TargetType == 5 {
		centerX, centerY = p.X, p.Y
	}
	type areaTarget struct {
		mob      *Mob
		distance int
	}
	var eligible []areaTarget
	for _, candidate := range w.nearbyMobs(centerX, centerY, area+mobTrailReach) {
		if candidate == primary || candidate.Dead {
			continue
		}
		// Area damage propagates from the cone origin or the primary impact.
		x, y, ok := candidate.attackTile(now, func(x, y uint16) bool {
			return skillAreaContains(p.X, p.Y, primaryX, primaryY, x, y, skill, area) &&
				w.combatLineOfSight(centerX, centerY, x, y)
		})
		if ok {
			eligible = append(eligible, areaTarget{candidate, chebyshev(centerX, centerY, x, y)})
		}
	}
	slices.SortFunc(eligible, func(a, b areaTarget) int {
		if a.distance != b.distance {
			return a.distance - b.distance
		}
		return int(a.mob.ID) - int(b.mob.ID)
	})
	for _, candidate := range eligible {
		if len(targets) >= limit {
			break
		}
		if w.playerCanInteractWithMobAt(p, candidate.mob, now) {
			targets = append(targets, candidate.mob)
		}
	}
	return targets
}

func (p *Player) setSkillReady(index int, readyAt time.Time) {
	if p.SkillReady == nil {
		p.SkillReady = make(map[int]time.Time)
	}
	p.SkillReady[index] = readyAt
}

func (w *World) castCoinArmor(caster, target *Player, skill model.SkillDef, mastery, mana int, motion byte, now time.Time) {
	w.cancelTrade(caster, "used Coin Armor")
	affectType, value, ok := skillAffect(skill)
	if !ok || !canSetAffectAt(target.Char, affectType, value, mastery, nativeSkillAffectUnits(skill, mastery), now) {
		return
	}
	// The 7.48 skill cost is 100 gold per Trade mastery point.
	cost := uint32(100 * mastery)
	if caster.Char.Gold < cost {
		caster.Session.Send(wire.MessagePanel(w.msgFor(caster, "_WG_Coin_Armor_Requires_D_Gold", cost)))
		return
	}

	// The batch store requires the sidecar owner first. Include the caster's
	// gold and MP in the same proposal even when the recipient is another account.
	images := criticalPreimages(target, caster)
	if !spendPlayerMP(caster.Char, uint32(mana)) {
		return
	}
	caster.Char.Gold = goldAfterCost(caster.Char.Gold, cost)
	affected := w.applySupportSkillToTargets(caster, []*Player{target}, skill, mastery)
	if len(affected) == 0 {
		w.restoreCriticalPreimages(images)
		return
	}

	publish := func() {
		delay := skillCooldownDuration(skill)
		caster.setSkillReady(skill.Index, w.now().Add(delay))
		if w.isLoadtestPlayer(caster) {
			loadtestAdmittedSkills.Add(skill.Name, 1)
		}
		if !caster.Session.IsClosed() {
			caster.Session.Send(wire.UpdateEtc(caster.ID, *caster.Char))
		}
		w.publishSupportCast(caster, skill, affected, mastery, mana, motion, delay)
	}
	if w.criticalWrites != nil {
		if err := w.queueCriticalLiveMutation("Coin Armor", images, publish,
			criticalLiveMutationOptions{sidecar: true}); err != nil {
			log.Printf("[#%d] Coin Armor admission rejected: %v", caster.Session.ID, err)
		}
		return
	}
	if err := w.saveCoinArmor(caster, target); err != nil {
		w.restoreCriticalPreimages(images)
		log.Printf("[#%d] save Coin Armor: %v", caster.Session.ID, err)
		return
	}
	publish()
}

func (w *World) saveCoinArmor(caster, target *Player) error {
	if caster == target {
		return w.saveAccountAndCharStateResult(caster)
	}
	switch backend := w.store.(type) {
	case playerStateBatchStore:
		return backend.SavePlayerStateBatch(nil, target.Char.UID, buildCharState(target, w.now()),
			w.durableAccounts(target.Account, caster.Account)...)
	case charStateStore, playerStateStore:
		return errCriticalPersistenceUnsupported
	default:
		return w.saveAccount(caster.Account)
	}
}

func (w *World) publishSupportCast(p *Player, skill model.SkillDef, affected []supportSkillResult,
	mastery, mana int, motion byte, delay time.Duration) {
	if skill.Index == 42 && len(affected) == 0 {
		if !p.Session.IsClosed() {
			p.Session.Send(wire.MessagePanel(w.msgFor(p, "_WG_Teleport_Could_Not_Completed")))
		}
		return
	}
	primary := p
	wireTargets := []wire.SkillTarget{{ID: p.ID}}
	if len(affected) > 0 {
		primary = affected[0].player
		wireTargets = make([]wire.SkillTarget, 0, len(affected))
		for _, result := range affected {
			// Healing is negative short Damage; the builder applies the same
			// scaling as damage before converting.
			wireTargets = append(wireTargets, wire.SkillTarget{
				ID: result.player.ID, Heal: result.hpDelta,
				MaxHP: playerMaxHP(result.player.Char)})
		}
	}
	if !p.Session.IsClosed() {
		w.sendToPlayerView(p, func() []byte {
			return playerAttackPacket(p.Char, wire.SkillHits(p.ID, p.X, p.Y, primary.X, primary.Y,
				p.Char.Exp, playerCombatMP(p.Char), int16(skill.Index), motion, skillVisualLevel(mastery),
				skill.MaxTarget, wireTargets))
		})
	}
	var delivered map[*Player]struct{}
	var casterScore []byte
	for _, result := range affected {
		target := result.player
		// A warp or recreation can replace a visible actor during this cast.
		if result.recall || result.revived {
			delivered = nil
		}
		if result.recall {
			// W2PP DoRecall: the Resurrection caster revives in the bound city.
			w.recallPlayer(target, "resurrection")
			continue
		}
		if target.Session.IsClosed() {
			continue
		}
		// The owner needs both 0x181 and 0x336 to populate the HUD's wide
		// sidecar. With only 0x336 the bars used a scaled WORD against wide
		// MaxHP (29,322 / 1,202,183, about 2.4%). The extra update may flicker
		// but avoids displaying an almost empty bar for a healthy character.
		if target == p && !result.revived {
			delivered = make(map[*Player]struct{})
			casterScore = observedPlayerScorePacket(p, p)
			w.sendToPlayerViewProtocol(p, func(observer *Player) []byte {
				delivered[observer] = struct{}{}
				return slices.Clone(casterScore)
			})
			p.Session.Send(playerAffectsPacketAt(p, w.now()))
		} else {
			w.publishPlayerAffects(target)
		}
		w.syncPlayerVitals(target)
		if !result.revived {
			w.updatePartyMember(target)
		}
		if result.revived {
			// Resurrection intentionally removes type 3 then materializes a
			// new entity: ordinary updates do not revive the client's dead
			// TMHuman. Normal updates must never use this path.
			w.rematerializePlayerAfterRevive(target)
		} else if result.appearanceChanged {
			// UpdateEquip rebuilds the client mesh and resets the active gesture.
			w.sendToPlayerView(target, func() []byte { return playerAppearancePacket(target) })
		}
	}
	if !p.Session.IsClosed() {
		if len(delivered) == 0 || !slices.Equal(casterScore, observedPlayerScorePacket(p, p)) {
			w.syncPlayerScoreAndVitals(p)
		} else {
			space := w.gameplaySpaceForPlayer(p)
			for _, observer := range w.nearbyWorldPlayers(p.X, p.Y, viewHalfX) {
				if _, sent := delivered[observer]; sent {
					continue
				}
				if observer == p || observer.hasVisible(p.ID) && w.gameplaySpaceForPlayer(observer) == space {
					observer.Session.Send(observedPlayerScorePacket(observer, p))
				}
			}
		}
	}
	if len(affected) > 0 {
		log.Printf("[#%d] support %q affected=%d mastery=%d", p.Session.ID, skill.Name, len(affected), mastery)
	}
	w.gameplayLogf("skill", "[#%d] used skill=%d %q mp=-%d cooldown=%s", p.Session.ID,
		skill.Index, skill.Name, mana, delay)
}

// admitted tracks synchronous cooldown commitment, including misses and failed placement.
// Coin Armor settles asynchronously and does not use the tagged player cast route.
func (w *World) onSkillAttack(p *Player, req skillCastRequest) (admitted bool) {
	if p == nil || p.Char == nil || w.criticalPlayerReserved(p) {
		return
	}
	skillIndex, motion := req.Skill, req.Motion
	local := skillIndex - int(p.Char.Class)*24
	special := specialSkillLearned(p.Char, skillIndex)
	if !special && (local < 0 || local >= 24 || p.Char.LearnedSkill&(uint32(1)<<local) == 0) {
		return
	}
	skill, ok := w.skills[skillIndex]
	if !ok || skill.Passive != 0 { // 7.48 Concentration (47) is passive.
		return
	}
	now := w.now()
	if now.Before(p.SkillReady[skillIndex]) {
		return
	}
	if !w.skillWeaponAllowed(p.Char, skillIndex) {
		return
	}
	if skillIndex == backpackSkill || skillIndex == bargainSkill {
		// These skills act through Cargo and the quoted sale, respectively.
		return
	}
	kind := local/8 + 1
	if special {
		kind = 4
	}
	mastery := int(playerMastery(p.Char, kind))
	if special {
		mastery = int(playerLevel(p.Char))
	}
	var targets []*Mob
	var playerTargets []*Player
	var supportTargets []*Player
	if skill.Aggressive != 0 && skillIndex != 98 {
		playerTargets = w.skillPlayerTargets(p, req, skill)
		if len(playerTargets) == 0 {
			targets = w.skillMonsterTargetsAt(p, req, skill, now)
		} else if skillIndex == 23 {
			// Freeze Spiral includes enemy summons around a player impact.
			// Player and mob lookups previously made the cast exclusive.
			primary := playerTargets[0]
			area := offensiveSkillAreaRadius(p.Char, skill)
			centerX, centerY := primary.X, primary.Y
			if skill.TargetType == 5 {
				centerX, centerY = p.X, p.Y
			}
			candidates := w.nearbyMobs(centerX, centerY, area+mobTrailReach)
			sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
			for _, candidate := range candidates {
				if len(targets)+len(playerTargets) >= offensiveSkillTargetLimit(p.Char, skill) {
					break
				}
				if !isCombatSummon(candidate) || candidate.Dead || candidate.HP == 0 ||
					!w.playerCanInteractWithMobAt(p, candidate, now) {
					continue
				}
				if _, _, ok := candidate.attackTile(now, func(x, y uint16) bool {
					return skillAreaContains(p.X, p.Y, primary.X, primary.Y, x, y, skill, area) &&
						w.combatLineOfSight(centerX, centerY, x, y)
				}); ok {
					targets = append(targets, candidate)
				}
			}
		}
		if len(targets) == 0 && len(playerTargets) == 0 {
			return
		}
	}
	if skill.Aggressive == 0 {
		// Validate the intent before spending MP or starting cooldown, just as
		// offensive skills do. Reuse this list when applying the support skill.
		supportTargets = w.supportTargets(p, req, skill)
		if len(supportTargets) == 0 {
			return
		}

	}
	if skillIndex == 97 {
		x, y := req.TargetX, req.TargetY
		if len(targets) > 0 {
			// The cast already reached this mob, so the tile exists.
			x, y, _ = w.skillMobTile(p, targets[0], req, maxInt(attackRange, skillCastRange(p.Char, skill)), now)
		} else if len(playerTargets) > 0 {
			x, y = playerTargets[0].X, playerTargets[0].Y
		}
		if w.groundCannonAt(p.X, p.Y) == nil || len(targets)+len(playerTargets) == 0 || chebyshev(p.X, p.Y, x, y) < 4 {
			return
		}
	}
	if len(targets) > 0 && w.criticalKillParticipantsReserved(p, targets...) {
		return
	}
	mana := skillManaCost(skill, mastery, int(effectiveScore(p.Char).SaveMana))
	if playerCurMP(p.Char) < uint32(mana) {
		return
	}
	if motion == 0 {
		motion = 5
	}
	if skillIndex == coinArmorSkill {
		// The 7.48 catalog selects one recipient: the caster or a party member.
		if len(supportTargets) == 1 {
			w.castCoinArmor(p, supportTargets[0], skill, mastery, mana, motion, now)
		}
		return
	}
	var wall *Mob
	if skillIndex == 98 {
		wall = w.prepareThornWall(p, req, skill)
		if wall == nil {
			return
		}
	}
	var placements []supportPlacement
	if skill.Aggressive == 0 && wall == nil {
		var accepted bool
		placements, accepted = w.planTimedSupport(p, supportTargets, skill, mastery, now)
		if !accepted {
			return
		}
	}
	if !spendPlayerMP(p.Char, uint32(mana)) {
		return
	}
	if skill.Aggressive != 0 {
		w.breakHideOnAttack(p)
	}
	// SkillData.Delay is in seconds in both client and TMSrv. Using 250 ms
	// instead allowed four casts in the intended interval for one.
	delay := skillCooldownDuration(skill)
	p.setSkillReady(skillIndex, now.Add(delay))
	admitted = true
	testCaster := w.isLoadtestPlayer(p)
	if testCaster {
		loadtestAdmittedSkills.Add(skill.Name, 1)
	}
	if wall != nil {
		w.publishThornWall(p, wall, skill, mastery, motion)
		w.syncPlayerScoreAndVitals(p)
		w.gameplayLogf("skill", "[#%d] created Thorn Wall skill=98 @(%d,%d)", p.Session.ID, req.TargetX, req.TargetY)
		return
	}

	if skill.Aggressive == 0 {
		affected := w.applyPlannedSupport(p, supportTargets, skill, mastery, placements)
		if skillIndex >= 56 && skillIndex <= 63 && len(affected) == 0 {
			// Restore MP when no learned summon type could be added.
			restorePlayerMP(p.Char, uint32(mana))
		}
		w.publishSupportCast(p, skill, affected, mastery, mana, motion, delay)
		return
	}
	var pvpKills *pvpKillMutation
	if len(playerTargets) > 0 {
		p.CombatTargetID = playerTargets[0].ID
		if len(targets) == 0 {
			w.executePlayerSkill(p, playerTargets, skill, mastery, motion)
			return
		}
		pvpKills = w.planPlayerSkill(p, playerTargets, skill, mastery, motion)
	}
	if len(playerTargets) == 0 {
		p.CombatTargetID = targets[0].ID
	}
	type skillResult struct {
		mob        *Mob
		calculated uint32
		applied    uint32
	}
	results := make([]skillResult, 0, len(targets))
	wireTargets := make([]wire.SkillTarget, 0, len(targets))
	baseDamage := w.baseSkillDamage(p.Char, skill)
	if skillIndex == 30 { // Holy Judgement adds the caster's HP and keeps two thirds.
		baseDamage += holyJudgementSacrifice(p.Char)
	}
	if skillIndex == 22 { // Explosion Bash converts current MP and INT into damage.
		curMP := playerCurMP(p.Char)
		baseDamage = explosionBashBaseDamage(baseDamage, playerInt(p.Char), int(curMP))
		setPlayerCurMP(p.Char, explosionBashRetainedMP(p.Char, curMP))
		if len(targets) > 0 && targets[0].Def != nil && !immobileStructureFace(targets[0].Def.Equip.Elmo.Index, true) {
			// Land at the tile that the cast reached, not at the end of the walk.
			x, y, _ := w.skillMobTile(p, targets[0], req, maxInt(attackRange, skillCastRange(p.Char, skill)), now)
			if nx, ny, ok := w.findForcedPlayerPosition(p, x, y, 2, now); ok {
				clearPublishedPlayerMove(p)
				p.X, p.Y = nx, ny
				w.syncPublicPosition(p)
				w.refreshPlayerWarpVisibility(p)
				w.publishPlayerWarp(p)
			}
		}
	}
	magicDamage := skillUsesMagic(p.Char, skill)
	directDamage := skill.InstanceType >= 1 && skill.InstanceType <= 5
	var reactions combatReactions
	hitCount := skillHitCount(skill)
	for _, target := range targets {
		if !combatRollHits(playerVersusMobAccuracy(p.Char, target.Def), w.intn) {
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID, Miss: true,
				MaxHP: target.Def.Score.MaxHP})
			results = append(results, skillResult{mob: target})
			continue
		}
		w.setMobRetaliationTarget(target, p.ID)
		appliedTotal := uint32(0)
		calculatedTotal := uint32(0)
		if directDamage {
			damageValue := w.skillFinalDamage(baseDamage, effectiveMobElementalDefenseAt(target, now), skillDamageMastery(p.Char))
			damageValue = damageValue * 70 / 100 // Historical 7.59 _MSG_Attack Mortal PvE reduction.
			damageValue = applySkillResistance(damageValue, skill.InstanceType, effectiveMobResistancesAt(target, now), true)
			if couragePvEMobTarget(target) {
				// A successful minimum hit can round to zero during the 70% reduction.
				damageValue = applyCouragePvEDamageAt(p.Char, max(1, damageValue), magicDamage, now)
			}
			hitDamage := playerDamageToMob(target, uint32(clampInt(damageValue, 1, int(maxScoreValue))), 0, skillIndex)
			damageValue = int(addFlatDamage(hitDamage, w.equipmentGemBonuses(p.Char).forceDamage))
			perHitCalculated := uint32(clampInt(damageValue, 1, int(maxScoreValue)))
			calculatedWide := uint64(perHitCalculated) * uint64(hitCount)
			if calculatedWide > uint64(maxScoreValue) {
				calculatedWide = uint64(maxScoreValue)
			}
			calculatedTotal = uint32(calculatedWide)
			hpBeforeSkill := target.HP
			// The boss shield absorbs each skill hit.
			perHitCalculated = w.bossMitigateDamage(target, perHitCalculated)
			for hit := 0; hit < hitCount && target.HP > 0; hit++ {
				applied := minU32(perHitCalculated, target.HP)
				target.HP -= applied
				appliedTotal += applied
				// HP loses at most its remaining value, while floating text shows
				// calculated damage including overkill. This packet carries both
				// the projected bar WORD and the rebuilt client's uint32 DMGX tail.
				wireTargets = append(wireTargets, wire.SkillTarget{
					ID: target.ID, Damage: perHitCalculated, MaxHP: target.Def.Score.MaxHP,
				})
			}
			// Notify once with total skill damage, not once per hit, so each HP
			// threshold is crossed only once.
			if damage := hpBeforeSkill - target.HP; damage > 0 {
				if testCaster {
					loadtestMetrics.Add("skill_damage_applied", int64(damage))
				}
				w.stageMobDamage(&reactions, target, hpBeforeSkill, p.ID, damage)
			}
		} else {
			wireTargets = append(wireTargets, wire.SkillTarget{ID: target.ID})
		}
		if skillIndex == 6 && !w.mobImmuneToDivineFuryPull(target) { // Divine Fury pulls eligible targets toward the caster.
			oldX, oldY := target.X, target.Y
			space := mobGameplaySpace(target)
			nx, ny := w.findFreeMobPosition(space, p.X, p.Y, 2)
			if (nx != oldX || ny != oldY) && !w.positionOccupiedInGameplaySpace(nx, ny, space, target, nil, nil) &&
				(target.InstanceID == "" || w.instanceMobStepAllowed(target, nx, ny)) {
				target.X, target.Y = nx, ny
				w.publishMobMove(target, oldX, oldY, uint32(target.Def.Score.AttackRun&0x0f))
			}
		}
		if skillIndex == 26 { // Flash ends the target's combat and aggro.
			target.TargetID = 0
		}
		results = append(results, skillResult{mob: target, calculated: calculatedTotal, applied: appliedTotal})
		w.applySkillMobEffects(p, target, skill, mastery)
	}
	primary := targets[0]
	w.sendToMobView(primary, func() []byte {
		return playerAttackPacket(p.Char, wire.SkillHits(p.ID, p.X, p.Y, primary.X, primary.Y,
			p.Char.Exp, playerCombatMP(p.Char), int16(skillIndex), motion, skillVisualLevel(mastery),
			offensiveSkillWireMaxTargets(p.Char, skill), wireTargets))
	})
	reactions.publish()
	w.syncPlayerScoreAndVitals(p)
	w.gameplayLogf("skill", "[#%d] executed skill=%d %q targets=%d base=%d magic=%t amp=%d mastery=%d mp=-%d",
		p.Session.ID, skillIndex, skill.Name, len(results), baseDamage, magicDamage,
		effectiveScore(p.Char).MagicAmp, mastery, mana)
	// Capture recipients before the first death. A member can reach the level
	// cap during this batch; recomputing eligibility afterward would omit that
	// member and lose persistence of their final EXP award.
	batchAccounts := uniqueKillAccounts(p, w.partyExpShares(p, 1, w.gameplay.PartyEXPBonusPercent))
	batchPlans := make([]*killRewardPlan, 0, len(results))
	for _, result := range results {
		if result.mob.HP == 0 {
			if plan := w.planMobKillAt(p, result.mob, result.calculated, result.applied, now); plan != nil {
				batchPlans = append(batchPlans, plan)
			}
		} else {
			mob := result.mob
			w.sendToMobViewProtocol(mob, func(observer *Player) []byte {
				// Keep mixed client views valid after every non-fatal skill hit.
				return wire.MobHpMp(mob.ID, mob.HP, mob.Def.Score.MaxHP,
					mob.Def.Score.MaxMP, mob.Def.Score.MaxMP)
			})
			w.gameplayLogf("skill", "[#%d] skill=%d %q mob=%d dmg=%d base=%d magic=%t amp=%d mastery=%d hp=%d/%d mp=-%d", p.Session.ID,
				skillIndex, skill.Name, mob.ID, result.applied, baseDamage, magicDamage,
				effectiveScore(p.Char).MagicAmp, mastery, mob.HP, mob.Def.Score.MaxHP, mana)
		}
	}
	w.commitCombatKillBatch(p, batchPlans, batchAccounts, "multi-target kills", pvpKills)
	return admitted
}

func skillHitCount(skill model.SkillDef) int {
	if skill.Index == 95 {
		return clampInt(skill.MaxTarget, 1, 6)
	}
	return 1
}

// uniqueKillAccounts includes the loot owner even at the level cap, then
// appends each distinct EXP recipient in share order.
func uniqueKillAccounts(killer *Player, shares []partyExpShare) []*model.Account {
	accounts := make([]*model.Account, 0, len(shares)+1)
	if killer != nil && killer.Account != nil {
		accounts = append(accounts, killer.Account)
	}
	for _, share := range shares {
		account := share.player.Account
		if account != nil && !slices.Contains(accounts, account) {
			accounts = append(accounts, account)
		}
	}
	return accounts
}

// WYD 7.48 Huntress skills (skill help 5074/5085/5086).
const (
	enchantFrostSkill = 74
	backpackSkill     = 85 // Opens Cargo from anywhere; the client opens it locally.
	coinArmorSkill    = 86
	clawWeaponType    = 41
	// The official server swaps these by name: 7.48 Concentration (47) is
	// server 100 and 7.48 Cancellation (100) is server 47.
	concentrationSkill = 47
	cancellationSkill  = 100
	// Cancellation's affect blocks EF_VOLATILE 1 potions (official TMSRVIN).
	affectCancellation = 32
)

// skillWeaponAllowed mirrors the client gate (owner rule): Enchant Frost
// cannot be cast with a claw in weapon slot 6. Hide in Shadow (75) and
// Another Soul (79) carry no weapon restriction.
func (w *World) skillWeaponAllowed(ch *model.Char, skillIndex int) bool {
	if skillIndex != enchantFrostSkill {
		return true
	}
	weapon := ch.Equip[6]
	def, ok := w.items[weapon.Index]
	return weapon.Index == 0 || !ok || itemAbility(weapon, def, "EF_WTYPE") != clawWeaponType
}
