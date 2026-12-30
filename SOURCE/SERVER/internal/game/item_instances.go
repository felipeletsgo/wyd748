package game

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

const (
	instanceSignalID         = uint16(0x7530)
	instanceQuestionDuration = 10 * time.Second
)

type ItemInstance struct {
	rewardError string // last reported reward failure
	Config      model.VolatileInstance
	// RuntimeID is the effective World key: Config.ID with an optional unique
	// suffix for private executions, or shared:<SharedGroup> for shared zones.
	RuntimeID string
	LeaderID  uint16
	MemberIDs []uint16
	// Character UIDs are kept for resumable event runtimes. They are not sent
	// on the wire and are never used as live entity IDs.
	MemberCharacterUIDs []string
	LeaderCharacterUID  string
	MobIDs              map[uint16]struct{}
	Remaining           int
	CurrentStage        int
	// Each phase has its own clock; combat expiry never cancels a transition or quiz.
	CombatDeadline  time.Time
	HardDeadline    time.Time
	ScheduleEnd     time.Time
	TransitionAt    time.Time
	QuizAt          time.Time
	ExitAt          time.Time
	RewardGranted   bool
	ClearedAt       time.Time
	PrivateClock    model.PrivateInstanceClock
	clockUnrecorded bool
	BossSpawned     bool
	// Special state-machine runtime. State is never inferred from client
	// packets: each spawned mob retains its authoritative quadrant until death.
	State                   string
	HellGateVariant         int
	HellGateClearedMask     uint8
	HellGateLichSpawnedMask uint8
	HellGateValidLichMask   uint8
	HellGateWrongLich       bool
	HellGateDionysHP        uint32
	HellGatePendingRewards  []model.HellGateRewardClaim
	// Terrain-only reverse distances are shared by the defense population.
	// They are rebuilt after restoration or when the protector changes tile.
	HellGateRouteTarget    [2]uint16
	HellGateRouteDistances map[[2]uint16]uint16
	HellGateDefenseSpawns  map[uint16]model.VolatileInstanceSpawn
	HellGateReplacements   []model.VolatileInstanceSpawn
	MobQuadrants           map[uint16]uint8
	HellGateLichIDs        map[uint8]uint16
	NPCIDs                 map[uint16]struct{}
	// Rebuilt from the stage on restoration; each Nightmare death replaces
	// only its own configured spawn, never the surviving population.
	NightmareSpawns      map[uint16]nightmareSpawnPoint
	NightmareProtectors  map[uint16]uint8
	NightmareLostMask    uint8
	NightmareBossID      uint16
	NightmareBossSpawned bool
	NightmareBossKilled  bool
	// UxmalRoom identifies the Rune Track room.
	UxmalRoom int
	RuneTrack *runeTrackRuntime
}

func itemInstanceGameplaySpace(inst *ItemInstance) string {
	if inst == nil {
		return ""
	}
	if runtimeID := strings.TrimSpace(inst.RuntimeID); runtimeID != "" {
		return runtimeID
	}
	return strings.TrimSpace(inst.Config.ID)
}

const itemInstanceGeneratorReserveRadius = 8

func instanceRuntimeKey(cfg *model.VolatileInstance) string {
	if cfg == nil {
		return ""
	}
	if strings.TrimSpace(cfg.SharedGroup) != "" {
		return "shared:" + strings.TrimSpace(cfg.SharedGroup)
	}
	return cfg.ID
}

// expectedChainItem is the single server-side rule for the ticket accepted
// during exit grace. RewardItem remains the normal room-to-room reward; a
// terminal room can set ChainNextItem to accept a ticket it does not grant.
func expectedChainItem(cfg *model.VolatileInstance) uint16 {
	if cfg == nil {
		return 0
	}
	if cfg.ChainNextItem != 0 {
		return cfg.ChainNextItem
	}
	return cfg.RewardItem
}

// nextItemInstanceRuntimeID keeps the configured instance ID as the readable
// key for the first live execution and allocates a collision-free suffix for
// a new cycle while the previous room is still in exit grace. Config.ID is
// still persisted separately, so restoring a suffixed runtime uses the same
// authoritative data template.
func (w *World) nextItemInstanceRuntimeID(cfg *model.VolatileInstance) string {
	base := instanceRuntimeKey(cfg)
	if base == "" || w == nil {
		return base
	}
	candidate := base
	for suffix := 1; ; suffix++ {
		_, occupied := w.itemInstances[candidate]
		_, unclaimed := w.waterGroundRewards[candidate]
		if !occupied && !unclaimed {
			return candidate
		}
		candidate = fmt.Sprintf("%s:%d", base, suffix)
	}
}

func instanceMode(cfg model.VolatileInstance) string {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode != "" {
		return mode
	}
	if cfg.SharedEntry {
		return "private_shared_entry"
	}
	return "private_chain"
}

func sharedTimedInstance(cfg model.VolatileInstance) bool {
	return instanceMode(cfg) == "shared_timed_zone"
}

// instanceAdmissionOnlySchedule means ScheduleEnd closes admission but does
// not end the encounter. Hell Gate and Nightmare have separate combat clocks.
func instanceAdmissionOnlySchedule(inst *ItemInstance) bool {
	if inst == nil {
		return false
	}
	return scheduledNightmare(inst) || sharedTimedInstance(inst.Config) &&
		strings.EqualFold(strings.TrimSpace(inst.Config.StateMachine), "hell_gate")
}

func instanceFinishPolicy(cfg model.VolatileInstance) string {
	policy := strings.ToLower(strings.TrimSpace(cfg.FinishPolicy))
	if policy != "" {
		return policy
	}
	if sharedTimedInstance(cfg) {
		return "respawn_until_timeout"
	}
	if len(cfg.Stages) > 1 {
		return "advance_on_clear"
	}
	return "finish_on_clear"
}

// instanceCompletesOnClear keeps policy selection explicit. A template that
// says finish_on_timeout must never inherit the old "Remaining == 0" shortcut,
// while state machines are completed only by their controller.
func instanceCompletesOnClear(inst *ItemInstance) bool {
	if inst == nil {
		return false
	}
	switch instanceFinishPolicy(inst.Config) {
	case "finish_on_timeout", "respawn_until_timeout", "state_machine":
		return false
	default:
		return true
	}
}

// generatorReservedForItemInstance identifies permanent spawns belonging to a
// configured room. Some distributions place NPCGener four tiles from the
// _MSG_UseItem center; the small tolerance is intentional. Ordinary respawn
// generators remain unchanged outside these areas.
func (w *World) generatorReservedForItemInstance(g model.NPCGener) bool {
	reservedAt := func(rule model.VolatileRule, x, y uint16) bool {
		if rule.Action != "instance_ticket" || rule.Instance == nil {
			return false
		}
		cfg := rule.Instance
		for _, stage := range instanceStages(cfg) {
			radius := stage.AreaRadius
			if radius < itemInstanceGeneratorReserveRadius {
				radius = itemInstanceGeneratorReserveRadius
			}
			areaX, areaY := instanceStageAreaCenter(stage)
			if chebyshev(x, y, areaX, areaY) <= radius {
				return true
			}
		}
		return false
	}
	intersectsRoute := func(rule model.VolatileRule, x1, y1, x2, y2 uint16) bool {
		if rule.Action != "instance_ticket" || rule.Instance == nil {
			return false
		}
		for _, stage := range instanceStages(rule.Instance) {
			radius := stage.AreaRadius
			if radius < itemInstanceGeneratorReserveRadius {
				radius = itemInstanceGeneratorReserveRadius
			}
			minX, maxX := int(x1), int(x2)
			if minX > maxX {
				minX, maxX = maxX, minX
			}
			minY, maxY := int(y1), int(y2)
			if minY > maxY {
				minY, maxY = maxY, minY
			}
			// NPCGener moves monotonically between route points. The expanded
			// box conservatively reserves any segment crossing the room so
			// the generator cannot be reactivated there.
			areaX, areaY := instanceStageAreaCenter(stage)
			if int(areaX) >= minX-radius && int(areaX) <= maxX+radius &&
				int(areaY) >= minY-radius && int(areaY) <= maxY+radius {
				return true
			}
		}
		return false
	}
	// A generator can have up to five route points.  The first point is only
	// the spawn origin; later points can also cross a private room and would
	// otherwise keep repopulating it when a mob follows its route.
	for _, segment := range g.Segments {
		if segment.X == 0 || segment.Y == 0 {
			continue
		}
		for _, rule := range w.volatiles.Rules {
			if reservedAt(rule, segment.X, segment.Y) {
				return true
			}
		}
		for _, rule := range w.volatiles.Items {
			if reservedAt(rule, segment.X, segment.Y) {
				return true
			}
		}
	}
	// Reserve corridors between consecutive points too. Mobs walk between
	// endpoints; checking endpoints alone allowed them to cross private rooms.
	var previous *model.GenerSegment
	for index := range g.Segments {
		segment := &g.Segments[index]
		if segment.X == 0 || segment.Y == 0 {
			continue
		}
		if previous != nil {
			for _, rule := range w.volatiles.Rules {
				if intersectsRoute(rule, previous.X, previous.Y, segment.X, segment.Y) {
					return true
				}
			}
			for _, rule := range w.volatiles.Items {
				if intersectsRoute(rule, previous.X, previous.Y, segment.X, segment.Y) {
					return true
				}
			}
		}
		previous = segment
	}
	return false
}

// validateItemInstanceTemplates checks code rules and item overrides at boot.
// Checking only overrides allowed Cube/Big Cube/Hell Gate rule failures to
// surface after a player consumed the invitation.
func (w *World) validateItemInstanceTemplates() error {
	validated := make(map[string]struct{})
	validate := func(source string, rule model.VolatileRule) error {
		if rule.Action != "instance_ticket" || rule.Instance == nil {
			return nil
		}
		cfg := rule.Instance
		if _, done := validated[cfg.ID]; done {
			return nil
		}
		validated[cfg.ID] = struct{}{}
		spawns := cfg.Spawns
		if len(cfg.Stages) > 0 {
			spawns = nil
			for _, stage := range cfg.Stages {
				spawns = append(spawns, stage.Spawns...)
				spawns = append(spawns, stage.CompletionSpawns...)
				spawns = append(spawns, stage.RuneBonusSpawns...)
			}
		}
		if cfg.HellGate != nil {
			spawns = append(spawns, cfg.HellGate.Population759.Spawns()...)
			spawns = append(spawns, cfg.HellGate.Corridors...)
			spawns = append(spawns, cfg.HellGate.FinalSpawns...)
			for _, quadrant := range cfg.HellGate.Quadrants {
				spawns = append(spawns, quadrant.Spawns...)
				spawns = append(spawns, quadrant.Lich)
			}
			for _, spawn := range cfg.HellGate.FinalNPCs {
				def := w.npcDefByName(spawn.NPC)
				if spawn.Count <= 0 || def == nil || def.IsMonster() || def.Score == nil {
					return fmt.Errorf("volatile %s: final NPC template %q is missing or hostile", source, spawn.NPC)
				}
			}
		}
		for _, spawn := range spawns {
			def := w.npcDefByName(spawn.NPC)
			if spawn.Count <= 0 || def == nil || !def.IsMonster() ||
				def.Score == nil {
				return fmt.Errorf("volatile %s: instance template %q is missing or not a monster",
					source, spawn.NPC)
			}
		}
		return nil
	}
	for code, rule := range w.volatiles.Rules {
		if err := validate(fmt.Sprintf("code %d", code), rule); err != nil {
			return err
		}
	}
	for itemID, rule := range w.volatiles.Items {
		if err := validate(fmt.Sprintf("item %d", itemID), rule); err != nil {
			return err
		}
	}
	return nil
}

func instancePartyMembers(leader *Player, partyMode string) ([]*Player, bool) {
	if leader == nil {
		return nil, false
	}
	if partyMode == "solo" {
		return []*Player{leader}, true
	}
	if leader.Party == nil || (leader.Party.managed && len(leader.Party.Members) == 1) {
		if partyMode == "party" {
			return nil, false
		}
		return []*Player{leader}, true
	}
	if len(leader.Party.Members) == 0 || leader.Party.Members[0] != leader {
		return nil, false
	}
	members := make([]*Player, 0, len(leader.Party.Members))
	for _, member := range leader.Party.Members {
		if member != nil && member.InWorld && member.Char != nil && playerCurHP(member.Char) > 0 {
			members = append(members, member)
		}
	}
	return members, len(members) > 0
}

func instanceStages(cfg *model.VolatileInstance) []model.VolatileInstanceStage {
	if cfg == nil {
		return nil
	}
	if len(cfg.Stages) > 0 {
		return cfg.Stages
	}
	return []model.VolatileInstanceStage{{
		Name: cfg.Name, X: cfg.X, Y: cfg.Y, SpawnX: cfg.SpawnX, SpawnY: cfg.SpawnY,
		AreaRadius: cfg.AreaRadius, DurationSeconds: cfg.DurationSeconds, Spawns: cfg.Spawns,
	}}
}

func instanceSpawnCount(cfg *model.VolatileInstance) int {
	stages := instanceStages(cfg)
	if len(stages) == 0 {
		return 0
	}
	total := 0
	for _, spawn := range stages[0].Spawns {
		total += spawn.Count
	}
	return total
}

func instanceAllowsEvolution(ch *model.Char, allowed []string) bool {
	if ch == nil || len(allowed) == 0 {
		return true
	}
	actual := ch.Evolution
	if actual == "" {
		actual = "mortal"
	}
	for _, evolution := range allowed {
		if matchesEvolution(ch, evolution) ||
			(actual == "subcelestial" && evolution == "subcelestial") {
			return true
		}
	}
	return false
}

// instanceAreaOccupied applies the occupancy lock within one GameplaySpace.
// Other runtimes do not block entry; final allocation also checks terrain,
// global NPCs and ghost shops through positionOccupiedInGameplaySpace.
func (w *World) instanceAreaOccupied(cfg *model.VolatileInstance, space string,
	ignored ...*Player) bool {
	if cfg == nil {
		return true
	}
	ignoredPlayers := make(map[*Player]struct{}, len(ignored))
	for _, player := range ignored {
		if player != nil {
			ignoredPlayers[player] = struct{}{}
		}
	}
	for _, player := range w.playersByID {
		if player == nil || !player.InWorld {
			continue
		}
		if w.gameplaySpaceForPlayer(player) != strings.TrimSpace(space) {
			continue
		}
		// Ignore a member only when the config explicitly declares this tile as
		// an entry point.  For legacy/custom rooms without EntryAreas, a party
		// member already standing on the stage is a real physical occupation and
		// must keep the old anti-overlap behavior.
		if _, isEntering := ignoredPlayers[player]; isEntering &&
			len(cfg.EntryAreas) > 0 && instanceTargetAllowedAt(cfg, player.X, player.Y) {
			continue
		}
		for _, stage := range instanceStages(cfg) {
			if instanceStageContains(stage, player.X, player.Y) {
				return true
			}
		}
	}
	return false
}

func (w *World) planInstancePositionsIgnoringForInstance(members []*Player,
	x, y uint16, ignored map[*Player]struct{}, instanceID string, bounds ...model.VolatileInstanceStage) ([][2]uint16, bool) {
	result := make([][2]uint16, 0, len(members))
	reserved := make(map[uint32]struct{}, len(members))
	for _, member := range members {
		ux, uy, found := ringSearch(x, y, 0, 4, func(px, py uint16) bool {
			if len(bounds) > 0 && bounds[0].AreaRadius > 0 && !instanceStageContains(bounds[0], px, py) {
				return false
			}
			_, used := reserved[uint32(px)<<16|uint32(py)]
			return !used && !w.positionOccupiedInGameplaySpace(px, py, instanceID, nil, member, ignored)
		})
		if !found {
			return nil, false
		}
		reserved[uint32(ux)<<16|uint32(uy)] = struct{}{}
		result = append(result, [2]uint16{ux, uy})
	}
	return result, true
}

func itemInstanceHasMember(inst *ItemInstance, playerID uint16) bool {
	if inst == nil {
		return false
	}
	for _, id := range inst.MemberIDs {
		if id == playerID {
			return true
		}
	}
	return false
}

func instanceParticipantKey(p *Player) string {
	if p != nil && p.Char != nil {
		if uid := strings.TrimSpace(p.Char.UID); uid != "" {
			return "uid:" + uid
		}
		if p.ID != 0 {
			return fmt.Sprintf("id:%d", p.ID)
		}
	}
	return ""
}

// instanceReservedParticipantKeys counts both live sessions and detached
// CharacterUIDs. A pending reconnect therefore consumes a slot until it is
// explicitly abandoned or the runtime expires.
func (w *World) instanceReservedParticipantKeys(inst *ItemInstance) map[string]struct{} {
	keys := make(map[string]struct{})
	if w == nil || inst == nil {
		return keys
	}
	for _, id := range inst.MemberIDs {
		key := instanceParticipantKey(w.playersByID[id])
		if key == "" && id != 0 {
			key = fmt.Sprintf("id:%d", id)
		}
		if key != "" {
			keys[key] = struct{}{}
		}
	}
	for _, uid := range inst.MemberCharacterUIDs {
		if uid = strings.TrimSpace(uid); uid != "" {
			keys["uid:"+uid] = struct{}{}
		}
	}
	if pending := w.pendingInstanceMembers[inst.RuntimeID]; pending != nil {
		for uid := range pending {
			if uid = strings.TrimSpace(uid); uid != "" {
				keys["uid:"+uid] = struct{}{}
			}
		}
	}
	return keys
}

func (w *World) instanceReservedParticipantCountWith(inst *ItemInstance, members []*Player) int {
	keys := w.instanceReservedParticipantKeys(inst)
	for _, member := range members {
		if key := instanceParticipantKey(member); key != "" {
			keys[key] = struct{}{}
		}
	}
	return len(keys)
}

// ensureItemInstanceLeader keeps rewards deliverable when the original leader
// leaves during a quiz or is removed by a stale/disconnect cleanup.  Native
// party instances always have one live leader; retaining a departed ID would
// leave the final Water/Cube reward pending forever.
func ensureItemInstanceLeader(inst *ItemInstance) {
	if inst == nil || itemInstanceHasMember(inst, inst.LeaderID) {
		return
	}
	if len(inst.MemberIDs) == 0 {
		inst.LeaderID = 0
		return
	}
	inst.LeaderID = inst.MemberIDs[0]
}

// itemInstanceInExitGrace represents the native ten-second window between the
// last mob's death and recall. The confirmed reward permits the next Water
// scroll. Cleanup retains old membership until observing the new instance;
// it must not recall a player already transferred to the next room.
func itemInstanceInExitGraceAt(inst *ItemInstance, now time.Time) bool {
	return inst != nil && inst.Config.AllowChainDuringExitGrace && expectedChainItem(&inst.Config) != 0 &&
		inst.RewardGranted && !inst.ExitAt.IsZero() && now.Before(inst.ExitAt)
}

// itemInstanceForPlayer is the authoritative membership lookup.  A player
// must belong to at most one live instance at a time; keeping this invariant
// here prevents the cleanup of an older room from teleporting a player out of
// a newer Water/Cube room.
func (w *World) itemInstanceForPlayer(playerID uint16) *ItemInstance {
	if w == nil || playerID == 0 {
		return nil
	}
	now := w.now()
	if runtimeID := w.playerRuntimeInstanceID(playerID); runtimeID != "" {
		if inst := w.itemInstances[runtimeID]; inst != nil &&
			!itemInstanceInExitGraceAt(inst, now) && itemInstanceHasMember(inst, playerID) {
			return inst
		}
	}
	// Repair path for a legacy fixture whose direct MemberIDs mutation was not
	// accompanied by the index update. Production transitions update the map
	// before publishing and therefore do not scan here.
	for runtimeID, inst := range w.itemInstances {
		if inst != nil && !itemInstanceInExitGraceAt(inst, now) &&
			itemInstanceHasMember(inst, playerID) {
			w.setPlayerInstanceIndex(playerID, runtimeID)
			return inst
		}
	}
	return nil
}

func (w *World) itemInstanceExitGraceForPlayer(playerID uint16) *ItemInstance {
	now := w.now()
	var latest *ItemInstance
	for _, inst := range w.itemInstances {
		if inst != nil && itemInstanceInExitGraceAt(inst, now) &&
			itemInstanceHasMember(inst, playerID) {
			if latest == nil || inst.ExitAt.After(latest.ExitAt) ||
				(inst.ExitAt.Equal(latest.ExitAt) && inst.RuntimeID > latest.RuntimeID) {
				latest = inst
			}
		}
	}
	return latest
}

// itemInstanceExitGraceAllowsItem is deliberately narrower than the normal
// membership lookup: during exit grace only the configured successor is
// accepted, and with no Water membership only a data-marked chain root may
// start a new tier. Without this check a client could use a later ticket from
// a platform and bypass the completed rooms.
func (w *World) itemInstanceExitGraceAllowsItem(playerID uint16, itemID uint16) bool {
	inst := w.itemInstanceExitGraceForPlayer(playerID)
	if inst == nil {
		// A completed room remains indexed until the cleanup tick. Once ExitAt
		// passed, the player is still barred by that stale membership; otherwise
		// a ticket could be accepted from the old room during the cleanup gap.
		for _, candidate := range w.itemInstances {
			if candidate != nil && itemInstanceHasMember(candidate, playerID) {
				return false
			}
		}
		// A Water tier has exactly one entry ticket. This is data-driven through
		// ChainStart, so reaching a later platform cannot skip the completed
		// predecessor merely by using a later scroll there.
		if rule, _, ok := w.volatiles.Rule(itemID); ok && rule.Instance != nil &&
			isDurablePrivateWaterConfig(*rule.Instance) {
			return rule.Instance.ChainStart
		}
		return true
	}
	return expectedChainItem(&inst.Config) != 0 &&
		expectedChainItem(&inst.Config) == itemID
}

// detachInstanceMembersAfterCommit applies the old-room side of a committed
// chain transition. Callers take a membership snapshot first, apply this
// mutation before persistence, and restore that snapshot if the transaction
// fails. The historical name is retained for test/API compatibility.
func (w *World) detachInstanceMembersAfterCommit(inst *ItemInstance, playerIDs map[uint16]struct{}) {
	if inst == nil || len(playerIDs) == 0 {
		return
	}
	movedUIDs := make(map[string]struct{}, len(playerIDs))
	for playerID := range playerIDs {
		if p := w.playersByID[playerID]; p != nil && p.Char != nil {
			if uid := strings.TrimSpace(p.Char.UID); uid != "" {
				movedUIDs[uid] = struct{}{}
			}
		}
	}
	kept := inst.MemberIDs[:0]
	for _, id := range inst.MemberIDs {
		if _, moved := playerIDs[id]; !moved {
			kept = append(kept, id)
		}
	}
	inst.MemberIDs = kept
	for playerID := range playerIDs {
		w.clearPlayerInstanceIndex(playerID, inst.RuntimeID)
	}
	// The old room stays indexed during exit grace, but it no longer owns the
	// characters that were transferred to the next runtime. Preserve detached
	// members that were not part of this transition; otherwise a party member
	// who was temporarily offline could never reattach to the old room.
	if len(movedUIDs) > 0 && len(inst.MemberCharacterUIDs) > 0 {
		keptUIDs := inst.MemberCharacterUIDs[:0]
		for _, uid := range inst.MemberCharacterUIDs {
			if _, moved := movedUIDs[strings.TrimSpace(uid)]; !moved {
				keptUIDs = append(keptUIDs, uid)
			}
		}
		inst.MemberCharacterUIDs = keptUIDs
	}
	if _, moved := movedUIDs[strings.TrimSpace(inst.LeaderCharacterUID)]; moved {
		inst.LeaderCharacterUID = ""
	}
	if pending := w.pendingInstanceMembers[inst.RuntimeID]; pending != nil {
		for uid := range movedUIDs {
			delete(pending, uid)
		}
		if len(pending) == 0 {
			delete(w.pendingInstanceMembers, inst.RuntimeID)
		}
	}
	if _, moved := movedUIDs[strings.TrimSpace(w.pendingInstanceLeaders[inst.RuntimeID])]; moved {
		delete(w.pendingInstanceLeaders, inst.RuntimeID)
	}
	ensureItemInstanceLeader(inst)
}

func (w *World) playerInOtherItemInstance(playerID uint16, current *ItemInstance) bool {
	for _, inst := range w.itemInstances {
		// Exit grace only relaxes admission to the next Water room.  It must
		// never make cleanup blind to a membership that was already transferred
		// (or restored by a reconnect), otherwise an expired older room can
		// teleport the player out of the newer room.
		if inst != nil && inst != current && itemInstanceHasMember(inst, playerID) {
			return true
		}
	}
	return false
}

// instanceForMob returns the execution owning the mob. Although instances use
// one physical map, AI targets only registered members within the room. After
// closure, the mob sleeps until index cleanup removes stale tick references.
func (w *World) instanceForMob(m *Mob) *ItemInstance {
	if w == nil || m == nil || m.InstanceID == "" {
		return nil
	}
	return w.itemInstances[m.InstanceID]
}

func instanceStageForMob(inst *ItemInstance) (model.VolatileInstanceStage, bool) {
	if inst == nil {
		return model.VolatileInstanceStage{}, false
	}
	stages := instanceStages(&inst.Config)
	if inst.CurrentStage < 0 || inst.CurrentStage >= len(stages) {
		return model.VolatileInstanceStage{}, false
	}
	return stages[inst.CurrentStage], true
}

func instanceStageAreaCenter(stage model.VolatileInstanceStage) (uint16, uint16) {
	x, y := stage.AreaX, stage.AreaY
	if x == 0 {
		x = stage.X
	}
	if y == 0 {
		y = stage.Y
	}
	return x, y
}

func instanceStageContains(stage model.VolatileInstanceStage, x, y uint16) bool {
	areaX, areaY := instanceStageAreaCenter(stage)
	return stage.AreaRadius > 0 && chebyshev(x, y, areaX, areaY) <= stage.AreaRadius
}

// instanceMobArea returns the smallest authoritative room for a mob. Hell
// Gate keeps each quadrant inside its own seal instead of letting the generic
// entrance radius (which covers the whole event) turn into a movement leak.
func instanceMobArea(inst *ItemInstance, mob *Mob) (uint16, uint16, int, bool) {
	if inst == nil || mob == nil {
		return 0, 0, 0, false
	}
	if cfg, ok := hellGateInstance(inst); ok && inst.MobQuadrants != nil {
		if id := inst.MobQuadrants[mob.ID]; id != 0 {
			for _, quadrant := range cfg.Quadrants {
				if uint8(quadrant.ID) == id {
					return quadrant.X, quadrant.Y, quadrant.AreaRadius, quadrant.AreaRadius > 0
				}
			}
		}
	}
	stage, ok := instanceStageForMob(inst)
	if !ok || stage.AreaRadius <= 0 {
		return 0, 0, 0, false
	}
	x, y := instanceStageAreaCenter(stage)
	return x, y, stage.AreaRadius, true
}

func instanceMemberInStage(inst *ItemInstance, p *Player) bool {
	return p != nil && instanceMemberInStageAt(inst, p, p.X, p.Y)
}

func instanceMemberInStageAt(inst *ItemInstance, p *Player, x, y uint16) bool {
	if inst == nil || p == nil || !itemInstanceHasMember(inst, p.ID) {
		return false
	}
	stage, ok := instanceStageForMob(inst)
	if !ok || stage.AreaRadius <= 0 {
		return false
	}
	return instanceStageContains(stage, x, y)
}

func (w *World) instanceMobInsideArea(m *Mob) bool {
	inst := w.instanceForMob(m)
	x, y, radius, ok := instanceMobArea(inst, m)
	if !ok {
		return false
	}
	return chebyshev(m.X, m.Y, x, y) <= radius
}

func (w *World) instanceMobStepAllowed(m *Mob, x, y uint16) bool {
	inst := w.instanceForMob(m)
	areaX, areaY, radius, ok := instanceMobArea(inst, m)
	if !ok {
		return false
	}
	return chebyshev(x, y, areaX, areaY) <= radius
}

func (w *World) nearestInstanceMember(m *Mob) *Player {
	inst := w.instanceForMob(m)
	stage, ok := instanceStageForMob(inst)
	if !ok || stage.AreaRadius <= 0 {
		return nil
	}
	areaX, areaY := instanceStageAreaCenter(stage)
	var best *Player
	bestDistance := int(^uint(0) >> 1)
	// The scan already enumerates the authoritative members of this room.
	for _, id := range inst.MemberIDs {
		p := w.playersByID[id]
		if !validMobTargetAt(p, w.now()) || chebyshev(p.X, p.Y, areaX, areaY) > stage.AreaRadius {
			continue
		}
		distance := chebyshev(m.X, m.Y, p.X, p.Y)
		if distance < bestDistance {
			best, bestDistance = p, distance
		}
	}
	return best
}

func (w *World) instanceMobHasNearbyMember(m *Mob, radius int) bool {
	if m == nil || radius < 0 {
		return false
	}
	inst := w.instanceForMob(m)
	stage, ok := instanceStageForMob(inst)
	if !ok || stage.AreaRadius <= 0 {
		return false
	}
	areaX, areaY := instanceStageAreaCenter(stage)
	for _, id := range inst.MemberIDs {
		p := w.playersByID[id]
		if playerPresentInWorld(p) && chebyshev(p.X, p.Y, areaX, areaY) <= stage.AreaRadius &&
			chebyshev(m.X, m.Y, p.X, p.Y) <= radius {
			return true
		}
	}
	return false
}

func instanceScheduleEnd(cfg *model.VolatileInstance, now time.Time) (time.Time, bool) {
	if cfg == nil || len(cfg.Schedule) == 0 {
		return time.Time{}, true
	}
	// Windows repeat hourly. Minute subtraction alone fails across 59:xx
	// (for example start=59, duration=240), incorrectly closing admission
	// when the difference becomes negative after the hour boundary.
	secondOfHour := now.Minute()*60 + now.Second()
	var best time.Time
	for _, window := range cfg.Schedule {
		if window.DurationSeconds <= 0 || window.StartMinute < 0 ||
			window.StartMinute > 59 {
			continue
		}
		startSecond := window.StartMinute * 60
		elapsed := secondOfHour - startSecond
		if elapsed < 0 {
			elapsed += 60 * 60
		}
		if elapsed >= window.DurationSeconds {
			continue
		}
		// All arrivals in the same occurrence share an exact wall-clock cutoff.
		end := now.Truncate(time.Second).Add(time.Duration(window.DurationSeconds-elapsed) * time.Second)
		if best.IsZero() || end.Before(best) {
			best = end
		}
	}
	if best.IsZero() {
		return time.Time{}, false
	}
	return best, true
}

func instanceTargetAllowedAt(cfg *model.VolatileInstance, x, y uint16) bool {
	_, ok := instanceEntryAreaAt(cfg, x, y)
	return ok
}

func instanceEntryAreaAt(cfg *model.VolatileInstance, x, y uint16) (model.VolatileInstanceEntryArea, bool) {
	if cfg == nil || len(cfg.EntryAreas) == 0 {
		return model.VolatileInstanceEntryArea{}, true
	}
	if x == 0 || y == 0 {
		return model.VolatileInstanceEntryArea{}, false
	}
	for _, area := range cfg.EntryAreas {
		if x >= area.MinX && x <= area.MaxX &&
			y >= area.MinY && y <= area.MaxY {
			return area, true
		}
	}
	return model.VolatileInstanceEntryArea{}, false
}

// Clear only after departure is committed, never while staging a proposal.
func clearItemInstanceHUD(p *Player) {
	if p == nil || p.Session == nil {
		return
	}
	p.Session.Send(wire.StandardParm(wire.OpInstanceTime, instanceSignalID, 0))
	p.Session.Send(wire.StandardParm(wire.OpInstanceMobs, instanceSignalID, 0))
}

// detachPlayerFromItemInstances releases a departing player's slot. Entity IDs
// change at login; retaining them would block Cube capacity and could strand
// the reward with a disconnected leader.
func (w *World) detachPlayerFromItemInstances(playerID uint16, now time.Time) {
	w.detachPlayerFromItemInstancesMode(playerID, now, true)
}

func (w *World) detachPlayerFromItemInstancesMode(playerID uint16, now time.Time,
	preservePrivateWater bool) {
	if playerID == 0 {
		return
	}
	for _, inst := range w.itemInstances {
		if inst == nil || !itemInstanceHasMember(inst, playerID) {
			continue
		}
		resumable := resumableInstance(inst)
		member := w.playersByID[playerID]
		if !preservePrivateWater && resumable && member != nil && member.Char != nil {
			uid := strings.TrimSpace(member.Char.UID)
			if uid != "" && len(inst.MemberCharacterUIDs) > 0 {
				keptUIDs := inst.MemberCharacterUIDs[:0]
				for _, existing := range inst.MemberCharacterUIDs {
					if strings.TrimSpace(existing) != uid {
						keptUIDs = append(keptUIDs, existing)
					}
				}
				inst.MemberCharacterUIDs = keptUIDs
			}
			if pending := w.pendingInstanceMembers[inst.RuntimeID]; pending != nil {
				delete(pending, uid)
				if len(pending) == 0 {
					delete(w.pendingInstanceMembers, inst.RuntimeID)
				}
			}
			if strings.TrimSpace(w.pendingInstanceLeaders[inst.RuntimeID]) == uid {
				delete(w.pendingInstanceLeaders, inst.RuntimeID)
			}
			if inst.LeaderCharacterUID == uid {
				inst.LeaderCharacterUID = ""
			}
		}
		if preservePrivateWater && resumable && member != nil && member.Char != nil &&
			strings.TrimSpace(member.Char.UID) != "" {
			uid := strings.TrimSpace(member.Char.UID)
			if w.pendingInstanceMembers == nil {
				w.pendingInstanceMembers = make(map[string]map[string]struct{})
			}
			pending := w.pendingInstanceMembers[inst.RuntimeID]
			if pending == nil {
				pending = make(map[string]struct{})
				w.pendingInstanceMembers[inst.RuntimeID] = pending
			}
			pending[uid] = struct{}{}
			if inst.LeaderID == playerID {
				inst.LeaderCharacterUID = uid
				if w.pendingInstanceLeaders == nil {
					w.pendingInstanceLeaders = make(map[string]string)
				}
				w.pendingInstanceLeaders[inst.RuntimeID] = uid
			}
		}
		members := make([]uint16, 0, len(inst.MemberIDs)-1)
		for _, id := range inst.MemberIDs {
			if id != playerID {
				members = append(members, id)
			}
		}
		inst.MemberIDs = members
		w.clearPlayerInstanceIndex(playerID, inst.RuntimeID)
		if len(members) == 0 {
			pendingCount := 0
			if w.pendingInstanceMembers != nil {
				pendingCount = len(w.pendingInstanceMembers[inst.RuntimeID])
			}
			keepResumable := preservePrivateWater && resumable && pendingCount > 0
			if keepResumable {
				// Keep the resumable event alive while its characters are offline;
				// the durable UID map will reattach them on the next login.
				inst.LeaderID = 0
				w.markInstanceStateDirty()
				continue
			}
			// The regular tick removes mobs and closes the instance without
			// introducing a second logout/disconnect cleanup path.
			inst.TransitionAt = time.Time{}
			inst.QuizAt = time.Time{}
			inst.ExitAt = time.Time{}
			inst.CombatDeadline = now
			w.markInstanceStateDirty()
			continue
		}
		if inst.LeaderID == playerID {
			inst.LeaderID = members[0]
		}
		ensureItemInstanceLeader(inst)
		w.markInstanceStateDirty()
	}
}

func remainingInstanceSeconds(deadline, now time.Time) int {
	if deadline.IsZero() || !deadline.After(now) {
		return 0
	}
	remaining := int(deadline.Sub(now).Seconds())
	if remaining < 1 {
		return 1
	}
	return remaining
}

func cfgCopy(cfg model.VolatileInstance) model.VolatileInstance {
	if cfg.NightmareBoss != nil {
		boss := *cfg.NightmareBoss
		cfg.NightmareBoss = &boss
	}
	cfg.NightmareProtectors = append([]model.VolatileInstanceSpawn(nil), cfg.NightmareProtectors...)
	cfg.Spawns = append([]model.VolatileInstanceSpawn(nil), cfg.Spawns...)
	cfg.AllowedEvolutions = append([]string(nil), cfg.AllowedEvolutions...)
	cfg.EntryAreas = append([]model.VolatileInstanceEntryArea(nil), cfg.EntryAreas...)
	cfg.Schedule = append([]model.VolatileInstanceWindow(nil), cfg.Schedule...)
	cfg.Stages = append([]model.VolatileInstanceStage(nil), cfg.Stages...)
	if cfg.HellGate != nil {
		hell := *cfg.HellGate
		hell.Corridors = append([]model.VolatileInstanceSpawn(nil), cfg.HellGate.Corridors...)
		hell.Portals = append([]model.Teleport(nil), cfg.HellGate.Portals...)
		hell.Quadrants = append([]model.VolatileHellGateQuadrant(nil), cfg.HellGate.Quadrants...)
		hell.FinalSpawns = append([]model.VolatileInstanceSpawn(nil), cfg.HellGate.FinalSpawns...)
		hell.FinalNPCs = append([]model.VolatileInstanceSpawn(nil), cfg.HellGate.FinalNPCs...)
		if source := cfg.HellGate.Population759; source != nil {
			population := *source
			population.CorridorEscorts = append([]model.VolatileInstanceSpawn(nil), source.CorridorEscorts...)
			population.FinalSpawns = append([]model.VolatileInstanceSpawn(nil), source.FinalSpawns...)
			population.Rooms = make([][]model.VolatileInstanceSpawn, len(source.Rooms))
			population.LichEscorts = make([][]model.VolatileInstanceSpawn, len(source.LichEscorts))
			for i := range source.Rooms {
				population.Rooms[i] = append([]model.VolatileInstanceSpawn(nil), source.Rooms[i]...)
			}
			for i := range source.LichEscorts {
				population.LichEscorts[i] = append([]model.VolatileInstanceSpawn(nil), source.LichEscorts[i]...)
			}
			hell.Population759 = &population
		}
		for index := range hell.Quadrants {
			hell.Quadrants[index].Spawns = append([]model.VolatileInstanceSpawn(nil), hell.Quadrants[index].Spawns...)
		}
		cfg.HellGate = &hell
	}
	if cfg.Uxmal != nil {
		uxmal := *cfg.Uxmal
		uxmal.RoomGenerators = append([]string(nil), cfg.Uxmal.RoomGenerators...)
		uxmal.Generators = append([]model.NPCGener(nil), cfg.Uxmal.Generators...)
		uxmal.EntryAreas = append([]model.VolatileInstanceEntryArea(nil), cfg.Uxmal.EntryAreas...)
		uxmal.RoomPositions = make([][]model.VolatileDestination, len(cfg.Uxmal.RoomPositions))
		for index := range cfg.Uxmal.RoomPositions {
			uxmal.RoomPositions[index] = append([]model.VolatileDestination(nil), cfg.Uxmal.RoomPositions[index]...)
		}
		uxmal.MaxParties = append([]int(nil), cfg.Uxmal.MaxParties...)
		uxmal.Runes = make([][]uint16, len(cfg.Uxmal.Runes))
		for index := range cfg.Uxmal.Runes {
			uxmal.Runes[index] = append([]uint16(nil), cfg.Uxmal.Runes[index]...)
		}
		uxmal.TicketNextSanc = append([]int(nil), cfg.Uxmal.TicketNextSanc...)
		cfg.Uxmal = &uxmal
	}
	for index := range cfg.Stages {
		cfg.Stages[index].Spawns = append(
			[]model.VolatileInstanceSpawn(nil), cfg.Stages[index].Spawns...)
		cfg.Stages[index].CompletionSpawns = append(
			[]model.VolatileInstanceSpawn(nil), cfg.Stages[index].CompletionSpawns...)
		cfg.Stages[index].RuneBonusSpawns = append(
			[]model.VolatileInstanceSpawn(nil), cfg.Stages[index].RuneBonusSpawns...)
		if cfg.Stages[index].Quiz != nil {
			quiz := *cfg.Stages[index].Quiz
			cfg.Stages[index].Quiz = &quiz
		}
	}
	return cfg
}

func stageDuration(cfg model.VolatileInstance, stage model.VolatileInstanceStage) int {
	if cfg.NoCombatTimeout {
		return 0
	}
	if stage.DurationSeconds > 0 {
		return stage.DurationSeconds
	}
	return cfg.DurationSeconds
}

// instanceSpawnRadius keeps a generator-backed group inside its native
// StartRange around the generator start point; inline spawns use the room.
func instanceSpawnRadius(spawn model.VolatileInstanceSpawn, stageRadius int) int {
	if spawn.Range > 0 && spawn.X != 0 && spawn.Y != 0 {
		return spawn.Range
	}
	return stageRadius
}

func stageMobCount(stage model.VolatileInstanceStage) int {
	total := 0
	for _, spawn := range stage.Spawns {
		total += spawn.Count
	}
	return total
}

// moveInstanceMembersAtomic changes the group's room in one commit. Individual
// teleportPlayer calls could strand half the group on a PostgreSQL failure.
// restoreStage restores any prepared stage together with the positions.
// then runs after the move is durable; rejected runs on certified rejection.
type roomMove struct {
	members   []*Player
	positions [][2]uint16
	ignored   map[*Player]struct{}
	followers followerDestinations
	tiles     map[criticalTeleportTile]*Player
}

func (w *World) planRoomMove(inst *ItemInstance, stage model.VolatileInstanceStage) *roomMove {
	members := make([]*Player, 0, len(inst.MemberIDs))
	for _, id := range inst.MemberIDs {
		if member := w.playersByID[id]; member != nil && member.InWorld &&
			member.Char != nil && member.Account != nil {
			members = append(members, member)
		}
	}
	if len(members) == 0 {
		return nil
	}
	ignored := make(map[*Player]struct{}, len(members))
	for _, member := range members {
		ignored[member] = struct{}{}
	}
	instanceID := itemInstanceGameplaySpace(inst)
	destinations, ok := w.planInstancePositionsIgnoringForInstance(members, stage.X, stage.Y, ignored, instanceID, stage)
	if !ok {
		return nil
	}

	tiles := make(map[criticalTeleportTile]*Player)
	for i, p := range members {
		tiles[criticalTile(destinations[i][0], destinations[i][1], instanceID)] = p
	}
	followers, ok := w.planRoomFollowers(members, destinations, stage, instanceID, tiles, ignored)
	if !ok {
		return nil
	}
	return &roomMove{members, destinations, ignored, followers, tiles}
}

func (w *World) moveInstanceMembersAtomic(plan *roomMove, restoreStage, then, rejected func()) bool {
	members, destinations := plan.members, plan.positions
	release, check, ok := w.retainRoomTiles(plan.tiles, plan.ignored)
	if !ok {
		return false
	}
	type oldPosition struct {
		player       *Player
		x, y         uint16
		charX, charY uint16 // a step changes only the position of the player
	}
	oldPositions := make([]oldPosition, 0, len(members))
	accounts := make([]*model.Account, 0, len(members))
	seenAccounts := make(map[*model.Account]struct{}, len(members))
	for index, member := range members {
		oldPositions = append(oldPositions, oldPosition{member, member.X, member.Y, member.Char.X, member.Char.Y})
		member.X, member.Y = destinations[index][0], destinations[index][1]
		member.Char.X, member.Char.Y = member.X, member.Y
		if _, seen := seenAccounts[member.Account]; !seen {
			seenAccounts[member.Account] = struct{}{}
			accounts = append(accounts, member.Account)
		}
	}
	restore := func() {
		if restoreStage != nil {
			restoreStage()
		}
		for _, old := range oldPositions {
			old.player.X, old.player.Y = old.x, old.y
			old.player.Char.X, old.player.Char.Y = old.charX, old.charY
		}
	}
	accepted := w.commitInstanceMutation("instance room move", accounts, restore, func() {
		release()
		w.publishPlannedRelocation(members, plan.followers)
		if then != nil {
			then()
		}
	}, func() {
		release()
		if rejected != nil {
			rejected()
		}
	}, check)
	if !accepted {
		release()
	}
	return accepted
}

// Commit every spatial position before computing any member's view. Otherwise
// a party teleport can temporarily hide peers still indexed in the old room.
// Old movement must not be replayed when those peers enter the new view.
func (w *World) publishInstanceMemberRelocation(members []*Player) {
	w.publishPlannedRelocation(members, nil)
}
func (w *World) publishPlannedRelocation(members []*Player, followers followerDestinations) {
	for _, member := range members {
		clearAirMove(member)
		clearPublishedPlayerMove(member)
	}
	w.publishPlannedWarps(members, followers)
	parties := make(map[*Party]struct{})
	for _, member := range members {
		if member.Party != nil {
			parties[member.Party] = struct{}{}
		}
	}
	for party := range parties {
		w.syncParty(party)
	}
}

func (w *World) sendItemInstanceStageStatus(inst *ItemInstance) {
	if inst == nil {
		return
	}
	stages := instanceStages(&inst.Config)
	if inst.CurrentStage < 0 || inst.CurrentStage >= len(stages) {
		return
	}
	stage := stages[inst.CurrentStage]
	remaining := remainingInstanceSeconds(inst.CombatDeadline, w.now())
	for _, id := range inst.MemberIDs {
		if member := w.playersByID[id]; member != nil && member.InWorld {
			member.Session.Send(wire.StandardParm(
				wire.OpInstanceTime, instanceSignalID, uint32(remaining)))
			member.Session.Send(wire.StandardParm(
				wire.OpInstanceMobs, instanceSignalID, instanceDisplayedMobCount(inst)))
			name := stage.Name
			if name == "" {
				name = inst.Config.Name
			}
			member.Session.Send(w.instanceStageNamePacket(name))
		}
	}
}

func (w *World) removeUnpublishedItemInstanceMobs(inst *ItemInstance) {
	if inst == nil {
		return
	}
	for mobID := range inst.MobIDs {
		if mob := w.mobsByID[mobID]; mob != nil {
			w.removeMobInstance(mob)
		}
	}
	for npcID := range inst.NPCIDs {
		if npc := w.mobsByID[npcID]; npc != nil {
			w.removeMobInstance(npc)
		}
	}
	inst.MobIDs = make(map[uint16]struct{})
	inst.NPCIDs = make(map[uint16]struct{})
	inst.Remaining = 0
}

// rollbackItemInstanceMobs removes only mobs created by this attempt. Published
// rooms require ordinary death/removal packets; removing only the server index
// would leave ghost mobs on clients.
func (w *World) rollbackItemInstanceMobs(created []*Mob, published bool) {
	for _, mob := range created {
		if mob == nil {
			continue
		}
		if published {
			w.publishMobRemoval(mob)
		}
		w.removeMobInstance(mob)
	}
}

// spawnItemInstanceStage starts an authoritative room/wave. Opening uses
// publish=false to prepare content before entry commit without exposing it.
// The second result identifies retryable persistence/movement failures.
// Content, terrain, occupancy or ID failures close the execution rather than
// trapping the room in an endless transition.
func (w *World) spawnItemInstanceStage(inst *ItemInstance, stageIndex int, now time.Time,
	move, publish bool) (bool, bool) {
	return w.spawnItemInstanceStageThen(inst, stageIndex, now, move, publish, nil, nil)
}

// spawnItemInstanceStageThen runs after once the stage is durable and
// published. With move under the coordinator, the room transition is pending
// until acknowledgement; undo runs if the transaction is certified rejected,
// after the stage itself was rolled back.
func (w *World) spawnItemInstanceStageThen(inst *ItemInstance, stageIndex int, now time.Time,
	move, publish bool, after, undo func()) (bool, bool) {
	if inst == nil {
		return false, false
	}
	stages := instanceStages(&inst.Config)
	if stageIndex < 0 || stageIndex >= len(stages) {
		return false, false
	}
	stage := stages[stageIndex]
	for _, spawn := range stage.Spawns {
		def := w.npcDefByName(spawn.NPC)
		if spawn.Count <= 0 || def == nil || !def.IsMonster() ||
			def.Score == nil {
			return false, false
		}
	}
	// Reserve the wave before moving players. Moving first could persist the
	// group in a new room while CurrentStage still identified the old one after
	// mob allocation failed. Movement and instance state need one commit before
	// publication.
	created := make([]*Mob, 0, stageMobCount(stage))
	nightmareSpawns := make(map[uint16]nightmareSpawnPoint)
	var plan *roomMove
	if move {
		plan = w.planRoomMove(inst, stage)
		if plan == nil {
			return false, true
		}
	}
	reserved := make(map[uint32]struct{}, len(created))
	instanceID := itemInstanceGameplaySpace(inst)
	findFree := func(baseX, baseY uint16, radius int) (uint16, uint16, bool) {
		return ringSearch(baseX, baseY, 0, max(4, radius), func(x, y uint16) bool {
			// Explicit room bounds constrain placement as well as combat.
			bounded := stage.AreaX != 0 || stage.AreaY != 0 || plan != nil && stage.AreaRadius > 0
			if bounded && !instanceStageContains(stage, x, y) ||
				plan != nil && plan.tiles[criticalTile(x, y, instanceID)] != nil {
				return false
			}
			_, used := reserved[uint32(x)<<16|uint32(y)]
			return !used && !w.positionOccupiedInGameplaySpace(x, y, instanceID, nil, nil, nil)
		})
	}
	releaseWave := func() {
		for _, mob := range created {
			delete(w.criticalSummonIDs, mob.ID)
		}
	}
	for _, spawn := range stage.Spawns {
		def := w.npcDefByName(spawn.NPC)
		for n := 0; n < spawn.Count; n++ {
			spawnX, spawnY := stage.SpawnX, stage.SpawnY
			if spawn.X != 0 && spawn.Y != 0 {
				spawnX, spawnY = spawn.X, spawn.Y
			}
			x, y, ok := findFree(spawnX, spawnY, instanceSpawnRadius(spawn, stage.AreaRadius))
			// No blocked-tile fallback: invalid terrain or overlapping mobs would
			// make the wave impossible to target.
			if !ok {
				releaseWave()
				return false, false
			}
			mobID := w.allocMobID()
			if mobID == 0 {
				releaseWave()
				return false, false
			}
			runtimeID := inst.RuntimeID
			if runtimeID == "" {
				runtimeID = inst.Config.ID
			}
			mob := &Mob{ID: mobID, Def: def, X: x, Y: y,
				HP: def.Score.MaxHP, GenerIndex: -1, InstanceID: runtimeID}
			if w.criticalSummonIDs == nil {
				w.criticalSummonIDs = make(map[uint16]*Mob)
			}
			w.criticalSummonIDs[mob.ID] = mob
			reserved[uint32(x)<<16|uint32(y)] = struct{}{}
			if plan != nil {
				plan.tiles[criticalTile(x, y, instanceID)] = plan.members[0]
			}
			created = append(created, mob)
			if scheduledNightmare(inst) {
				nightmareSpawns[mob.ID] = nightmareSpawnPoint{X: spawnX, Y: spawnY,
					Radius: uint16(min(max(instanceSpawnRadius(spawn, stage.AreaRadius), 4), 65535))}
			}
		}
	}
	oldInstance := *inst
	// Prepare the stage for the position commit. The coordinator restores the
	// previous stage before admitting the detached proposal.
	restoreStage := func() { *inst = oldInstance }
	inst.CurrentStage = stageIndex
	newMobIDs := make(map[uint16]struct{}, len(created))
	for _, mob := range created {
		newMobIDs[mob.ID] = struct{}{}
	}
	inst.TransitionAt = time.Time{}
	inst.QuizAt = time.Time{}
	inst.BossSpawned = false
	inst.MobIDs = newMobIDs
	inst.NightmareSpawns = nightmareSpawns
	inst.Remaining = len(created)
	duration := stageDuration(inst.Config, stage)
	var deadline time.Time
	if _, hellGate := hellGateInstance(inst); scheduledNightmare(inst) || hellGate && inst.Config.ActiveDurationSeconds > 0 {
		deadline = inst.HardDeadline
	} else if duration > 0 {
		deadline = now.Add(time.Duration(duration) * time.Second)
	}
	if !instanceAdmissionOnlySchedule(inst) && !inst.ScheduleEnd.IsZero() && inst.ScheduleEnd.Before(deadline) {
		deadline = inst.ScheduleEnd
	}
	if !inst.HardDeadline.IsZero() && inst.HardDeadline.Before(deadline) {
		deadline = inst.HardDeadline
	}
	inst.CombatDeadline = deadline
	if move && privateCombatClock(inst) && duration > 0 {
		if err := w.preparePrivateClock(inst, duration, 0, false); err != nil {
			restoreStage()
			releaseWave()
			return false, true
		}
	}
	finish := func() {
		releaseWave()
		if move {
			w.startPrivateClock(inst, w.now())
		}
		w.rollMagicChamberRune(inst, stageIndex)
		for _, mob := range created {
			w.appendMobInstance(mob)
			w.mobsByID[mob.ID] = mob
			if publish {
				w.publishMobSpawn(mob)
			} else {
				// The first room is not publishable yet, but the post-commit refresh
				// needs its mobs in the spatial index.
				w.registerMobSpatial(mob)
			}
		}
		if publish {
			w.sendItemInstanceStageStatus(inst)
		}
		log.Printf("INSTANCE %q room=%d/%d mobs=%d",
			inst.Config.ID, stageIndex+1, len(stages), inst.Remaining)
		if after != nil {
			after()
		}
	}
	if move {
		rejected := func() {
			releaseWave()
			log.Printf("INSTANCE %q: room %d transition rejected by persistence",
				inst.Config.ID, stageIndex+1)
			if undo != nil {
				undo()
			}
		}
		if !w.moveInstanceMembersAtomic(plan, restoreStage, finish, rejected) {
			restoreStage()
			releaseWave()
			log.Printf("INSTANCE %q: atomic group movement failed for room %d",
				inst.Config.ID, stageIndex+1)
			return false, true
		}
		return true, false
	}
	finish()
	return true, false
}

// spawnItemInstanceCompletionWave creates a special wave without resetting
// CurrentStage or CombatDeadline. Magic Chamber uses it for the boss after
// the fourth room's 100 mobs.
func (w *World) spawnItemInstanceCompletionWave(inst *ItemInstance,
	stage model.VolatileInstanceStage, now time.Time) bool {
	if inst == nil || len(stage.CompletionSpawns) == 0 {
		return false
	}
	if (!inst.ScheduleEnd.IsZero() && !now.Before(inst.ScheduleEnd)) ||
		(!inst.HardDeadline.IsZero() && !now.Before(inst.HardDeadline)) {
		return false
	}
	for _, spawn := range stage.CompletionSpawns {
		def := w.npcDefByName(spawn.NPC)
		if spawn.Count <= 0 || def == nil || !def.IsMonster() || def.Score == nil {
			return false
		}
	}
	created := make([]*Mob, 0)
	reserved := make(map[uint32]struct{})
	instanceID := itemInstanceGameplaySpace(inst)
	findFree := func(baseX, baseY uint16, radius int) (uint16, uint16, bool) {
		return ringSearch(baseX, baseY, 0, max(4, radius), func(x, y uint16) bool {
			if (stage.AreaX != 0 || stage.AreaY != 0) && !instanceStageContains(stage, x, y) {
				return false
			}
			_, used := reserved[uint32(x)<<16|uint32(y)]
			return !used && !w.positionOccupiedInGameplaySpace(x, y, instanceID, nil, nil, nil)
		})
	}
	rollback := func() { w.rollbackItemInstanceMobs(created, false) }
	for _, spawn := range stage.CompletionSpawns {
		def := w.npcDefByName(spawn.NPC)
		for n := 0; n < spawn.Count; n++ {
			baseX, baseY := stage.SpawnX, stage.SpawnY
			if spawn.X != 0 && spawn.Y != 0 {
				baseX, baseY = spawn.X, spawn.Y
			}
			x, y, ok := findFree(baseX, baseY, instanceSpawnRadius(spawn, stage.AreaRadius))
			if !ok {
				rollback()
				return false
			}
			mobID := w.allocMobID()
			if mobID == 0 {
				rollback()
				return false
			}
			runtimeID := inst.RuntimeID
			if runtimeID == "" {
				runtimeID = inst.Config.ID
			}
			mob := &Mob{ID: mobID, Def: def, X: x, Y: y, HP: def.Score.MaxHP,
				GenerIndex: -1, InstanceID: runtimeID}
			w.appendMobInstance(mob)
			w.mobsByID[mob.ID] = mob
			reserved[uint32(x)<<16|uint32(y)] = struct{}{}
			created = append(created, mob)
		}
	}
	newMobIDs := make(map[uint16]struct{}, len(created))
	for _, mob := range created {
		newMobIDs[mob.ID] = struct{}{}
		w.publishMobSpawn(mob)
	}
	inst.MobIDs = newMobIDs
	inst.Remaining = len(created)
	w.sendItemInstanceStageStatus(inst)
	log.Printf("INSTANCE %q boss/completion wave mobs=%d", inst.Config.ID, inst.Remaining)
	return true
}

func firstFreeVisibleInventorySlot(ch *model.Char) int {
	if ch == nil {
		return -1
	}
	for slot := 0; slot < model.PlayerCarrySlots; slot++ {
		if ch.Inv[slot].Index == 0 {
			return slot
		}
	}
	return -1
}

func waterExitPhase(inst *ItemInstance) bool {
	return isDurablePrivateWaterInstance(inst) && inst.RewardGranted && !inst.ExitAt.IsZero()
}

func (w *World) sendWaterExitTimer(inst *ItemInstance, now time.Time) {
	if !waterExitPhase(inst) {
		return
	}
	seconds := remainingInstanceSeconds(inst.ExitAt, now)
	for _, id := range inst.MemberIDs {
		member := w.playersByID[id]
		if member != nil && member.InWorld && member.Session != nil && !member.Session.IsClosed() &&
			w.playerRuntimeInstanceID(id) == inst.RuntimeID {
			member.Session.Send(wire.StandardParm(wire.OpInstanceTime, instanceSignalID, uint32(seconds)))
		}
	}
}

func beginItemInstanceExit(inst *ItemInstance, now time.Time) {
	inst.RewardGranted = true
	inst.ClearedAt = time.Time{}
	inst.ExitAt = now.Add(10 * time.Second)
	if isBigCubeInstance(inst) && inst.Config.RewardItem == 0 {
		// Unlike Water, there is no next ticket to use during a grace window.
		inst.ExitAt = now
	}
	if waterExitPhase(inst) {
		inst.CombatDeadline = time.Time{}
	}
}

func (w *World) completeItemInstance(inst *ItemInstance, now time.Time) {
	if inst == nil || !inst.ExitAt.IsZero() {
		return
	}
	if !instanceBeforeCombatCutoff(inst, now) {
		return
	}
	now = laterInstanceTime(now, w.now())
	if err := w.queueCriticalInstanceReward(inst, now); err != nil &&
		!errors.Is(err, errCriticalPersistenceBusy) && !errors.Is(err, errCriticalPersistenceFull) &&
		err.Error() != inst.rewardError {
		// The room tries again on each tick. Report only a new cause.
		inst.rewardError = err.Error()
		log.Printf("INSTANCE %q: reward admission failed: %v", inst.Config.ID, err)
	}
}

// pendingRoomDeath is a monster death that waits for a write of its room.
type pendingRoomDeath struct {
	inst *ItemInstance
	mob  *Mob
	at   time.Time
	rune runeTrackKill
}

func (w *World) drainPendingRoomDeaths() {
	if len(w.pendingRoomDeaths) == 0 {
		return
	}
	deaths := w.pendingRoomDeaths
	w.pendingRoomDeaths = nil
	for _, death := range deaths {
		// A closed room needs no death. A reserved room queues it again.
		switch {
		case w.itemInstances[death.inst.RuntimeID] != death.inst:
		case w.criticalInstanceRuntimeReserved(death.inst.RuntimeID):
			w.pendingRoomDeaths = append(w.pendingRoomDeaths, death)
		case death.rune.room != nil:
			w.applyRuneTrackKill(death.rune, death.mob, death.at)
		default:
			w.onItemInstanceMobKilled(death.mob, death.at)
		}
	}
}

func (w *World) onItemInstanceMobKilled(m *Mob, now time.Time) {
	if m == nil || m.InstanceID == "" {
		return
	}
	inst := w.itemInstances[m.InstanceID]
	if inst == nil {
		return
	}
	if w.criticalInstanceRuntimeReserved(inst.RuntimeID) {
		// The pending write compares the whole room with its plan.
		w.pendingRoomDeaths = append(w.pendingRoomDeaths, pendingRoomDeath{inst: inst, mob: m, at: now})
		return
	}
	if w.hellGateProtectorKilled(inst, m) {
		return
	}
	if w.nightmareProtectorKilled(inst, m) {
		return
	}
	if strings.EqualFold(strings.TrimSpace(inst.Config.StateMachine), "uxmal") {
		return // The Rune Track consumes its own deaths.
	}
	w.markInstanceRuntimeDirty(inst.RuntimeID)
	if !instanceBeforeCombatCutoff(inst, now) {
		// Expire without scheduling a room or reward. The next tick removes
		// remaining mobs and recalls members.
		inst.TransitionAt = time.Time{}
		inst.QuizAt = time.Time{}
		inst.CombatDeadline = now
		return
	}
	if _, belongs := inst.MobIDs[m.ID]; !belongs {
		return
	}
	if scheduledNightmare(inst) {
		if m.ID != inst.NightmareBossID && !instanceBeforeCombatCutoff(inst, w.now()) {
			delete(inst.MobIDs, m.ID)
			delete(inst.NightmareSpawns, m.ID)
			inst.Remaining = len(inst.MobIDs)
		} else {
			w.respawnNightmareMob(inst, m, now)
		}
		return
	}
	acceptedAt := now
	if instanceHasCombatCutoff(inst) {
		now = laterInstanceTime(now, w.now())
	}
	if _, special := hellGateInstance(inst); special {
		w.onHellGateMobKilled(inst, m, now)
		for _, id := range inst.MemberIDs {
			if member := w.playersByID[id]; member != nil && member.InWorld {
				member.Session.Send(wire.StandardParm(wire.OpInstanceMobs, instanceSignalID, uint32(inst.Remaining)))
			}
		}
		return
	}
	delete(inst.MobIDs, m.ID)
	if inst.Remaining > 0 {
		inst.Remaining--
	}
	for _, id := range inst.MemberIDs {
		if member := w.playersByID[id]; member != nil && member.InWorld {
			member.Session.Send(wire.StandardParm(wire.OpInstanceMobs, instanceSignalID, instanceDisplayedMobCount(inst)))
		}
	}
	if inst.Remaining == 0 {
		policy := instanceFinishPolicy(inst.Config)
		if policy == "respawn_until_timeout" {
			if ok, _ := w.spawnItemInstanceStage(inst, inst.CurrentStage, now, false, true); !ok {
				inst.CombatDeadline = now
			}
			w.markInstanceRuntimeDirty(inst.RuntimeID)
			return
		}
		if policy == "finish_on_timeout" {
			// The event remains present until its configured deadline. There is
			// intentionally no reward/transition on clear for this policy.
			return
		}
		stages := instanceStages(&inst.Config)
		if inst.CurrentStage < 0 || inst.CurrentStage >= len(stages) {
			inst.CombatDeadline = now
			return
		}
		if stage := stages[inst.CurrentStage]; len(stage.CompletionSpawns) > 0 && !inst.BossSpawned {
			if ok := w.spawnItemInstanceCompletionWave(inst, stage, now); ok {
				inst.BossSpawned = true
				w.markInstanceRuntimeDirty(inst.RuntimeID)
				return
			}
			inst.CombatDeadline = now
			return
		}
		if w.advanceMagicChamberRuneBonus(inst, stages[inst.CurrentStage], now) {
			w.markInstanceRuntimeDirty(inst.RuntimeID)
			return
		}
		if inst.CurrentStage+1 < len(stages) {
			if quiz := stages[inst.CurrentStage].Quiz; quiz != nil {
				// A committed kill may arrive with an older tick timestamp.
				// Give every question a full answer window after publication.
				if committedAt := w.now(); now.Before(committedAt) {
					now = committedAt
				}
				deadline := now.Add(instanceQuestionDuration)
				w.openInstanceQuiz(inst, deadline)
				inst.TransitionAt = time.Time{}
				for _, id := range inst.MemberIDs {
					if member := w.playersByID[id]; member != nil && member.InWorld && member.Session != nil && !member.Session.IsClosed() {
						member.Session.Send(wire.StandardParm(
							wire.OpInstanceTime, instanceSignalID, uint32(instanceQuestionDuration/time.Second)))
						member.Session.Send(w.instanceQuestionPacket(member.ID,
							quiz, uint32(instanceQuestionDuration/time.Millisecond)))
					}
				}
				w.markInstanceRuntimeDirty(inst.RuntimeID)
				return
			}
			delay := inst.Config.TransitionSeconds
			if delay <= 0 {
				delay = 10
			}
			deadline := now.Add(time.Duration(delay) * time.Second)
			inst.TransitionAt = deadline
			for _, id := range inst.MemberIDs {
				if member := w.playersByID[id]; member != nil && member.InWorld {
					member.Session.Send(wire.StandardParm(
						wire.OpInstanceTime, instanceSignalID, uint32(delay)))
					member.Session.Send(wire.MessagePanel(w.msgFor(member, "_WG_Next_Room_Will_Open_Shortly")))
				}
			}
			w.markInstanceRuntimeDirty(inst.RuntimeID)
		} else {
			if isDurablePrivateWaterInstance(inst) || isMagicChamberInstance(inst) {
				inst.ClearedAt = acceptedAt
			}
			w.completeItemInstance(inst, acceptedAt)
		}
	}
}

func instanceQuizCorrect(p *Player, quiz *model.VolatileInstanceQuiz) bool {
	if p == nil || quiz == nil {
		return false
	}
	x, y := quiz.FalseX, quiz.FalseY
	if quiz.Answer {
		x, y = quiz.TrueX, quiz.TrueY
	}
	minX, minY := uint16(0), uint16(0)
	if x >= 3 {
		minX = x - 3
	}
	if y >= 3 {
		minY = y - 3
	}
	return p.X >= minX && p.X <= x && p.Y >= minY && p.Y <= y
}

// resolveItemInstanceQuiz commits correct-answer EXP and wrong-answer departure
// together, preventing a store failure from splitting the party or duplicating
// the reward.
func (w *World) resolveItemInstanceQuiz(inst *ItemInstance, now time.Time) bool {
	if inst == nil {
		return false
	}
	stages := instanceStages(&inst.Config)
	if inst.CurrentStage < 0 || inst.CurrentStage >= len(stages) {
		return false
	}
	quiz := stages[inst.CurrentStage].Quiz
	if quiz == nil {
		return false
	}
	type state struct {
		player         *Player
		char           model.Char
		x, y           uint16
		ok             bool
		levels         int
		exp            uint32
		cytheraChanged bool
	}
	states := make([]state, 0, len(inst.MemberIDs))
	accounts := make([]*model.Account, 0, len(inst.MemberIDs))
	seenAccounts := make(map[*model.Account]struct{}, len(inst.MemberIDs))
	answers := w.captureInstanceQuizAnswers(inst, quiz, now)
	tiles, ok := w.reserveQuizDepartures(inst, answers)
	if !ok {
		return false
	}
	for _, id := range inst.MemberIDs {
		p := w.playersByID[id]
		if p == nil || !p.InWorld || p.Char == nil || p.Account == nil {
			continue
		}
		current := state{player: p, char: cloneCharacterState(p.Char), x: p.X, y: p.Y}
		current.ok = answers.correct(p)
		if current.ok && quiz.RewardExp > 0 {
			oldHP, oldMP := playerCurHP(p.Char), playerCurMP(p.Char)
			current.levels, current.exp = grantExp(p.Char, quiz.RewardExp)
			current.cytheraChanged =
				current.levels > 0 && updateCelestialCythera(p.Char)
			w.recalcPlayer(p.Char)
			setPlayerCurHP(p.Char, minU32(oldHP, playerMaxHP(p.Char)))
			setPlayerCurMP(p.Char, minU32(oldMP, playerMaxMP(p.Char)))
		} else if !current.ok {
			p.X, p.Y = tiles.destinations[p].xy()
			p.Char.X, p.Char.Y = p.X, p.Y
		}
		states = append(states, current)
		if _, exists := seenAccounts[p.Account]; !exists {
			seenAccounts[p.Account] = struct{}{}
			accounts = append(accounts, p.Account)
		}
	}
	if len(states) == 0 {
		delete(w.instanceQuizAnswers, inst)
		inst.MemberIDs = nil
		inst.QuizAt = time.Time{}
		inst.CombatDeadline = now
		w.markInstanceRuntimeDirty(inst.RuntimeID)
		return true
	}
	// The answer changes characters and instance state together. Persist the
	// room snapshot with EXP/positions; accounts alone replayed answered
	// questions after a crash.
	oldInstance := *inst
	survivors := make([]uint16, 0, len(states))
	for _, result := range states {
		if result.ok {
			survivors = append(survivors, result.player.ID)
		}
	}
	inst.MemberIDs = survivors
	ensureItemInstanceLeader(inst)
	inst.QuizAt = time.Time{}
	if len(survivors) == 0 {
		inst.CombatDeadline = now
	} else {
		delay := inst.Config.TransitionSeconds
		if delay < 0 {
			delay = 0
		}
		inst.TransitionAt = now.Add(time.Duration(delay) * time.Second)
	}
	restore := func() {
		*inst = oldInstance
		for _, old := range states {
			*old.player.Char = old.char
			old.player.X, old.player.Y = old.x, old.y
		}
	}
	admitted := w.commitInstanceMutation("instance quiz answer", accounts, restore, func() {
		tiles.confirm()
		delete(w.instanceQuizAnswers, inst)
		// Close every member's question before result publication can send
		// party updates or EXP packets to another member.
		var departing []*Player
		for _, result := range states {
			result.player.Session.Send(wire.InstanceQuestion(result.player.ID, "", 0))
			if !result.ok {
				departing = append(departing, result.player)
			}
		}
		w.publishPlayerWarps(departing)
		for _, result := range states {
			p := result.player
			if !result.ok {
				p.Session.Send(wire.StandardParm(
					wire.OpInstanceTime, instanceSignalID, 0))
				p.Session.Send(wire.StandardParm(
					wire.OpInstanceMobs, instanceSignalID, 0))
				p.Session.Send(w.projectMessage(msgCubeWrong))
				continue
			}
			w.syncPlayerVitals(p)
			w.updatePartyMember(p)
			if result.levels > 0 {
				p.Session.Send(playerScorePacket(p))
				w.syncPlayerChaos(p)
			}
			if result.cytheraChanged {
				p.Session.Send(wire.SendItem(p.ID, placeEquip, 1, p.Char.Equip[1]))
				w.refreshAppearance(p)
			}
			p.Session.Send(wire.UpdateEtc(p.ID, *p.Char))
			p.Session.Send(w.quizCorrectPacket(result.exp))
		}
	}, tiles.release, tiles.check)
	if !admitted {
		tiles.release()
	}
	return admitted
}

func (w *World) tickItemInstances(now time.Time) {
	for inst, answers := range w.instanceQuizAnswers {
		if w.itemInstances[inst.RuntimeID] != inst || inst.QuizAt.IsZero() || !answers.matches(inst) {
			delete(w.instanceQuizAnswers, inst)
		}
	}
	// Only a whole-aggregate write stops every room (W8). A room whose own
	// write is pending waits; the other rooms keep their timers.
	if w.criticalInstanceWholeReserved() {
		return
	}
	// A fixed order lets the economy simulation repeat a seed.
	for _, id := range slices.Sorted(maps.Keys(w.itemInstances)) {
		inst := w.itemInstances[id]
		if inst == nil || w.criticalInstanceRuntimeReserved(id) {
			continue
		}
		if waterExitPhase(inst) {
			if !now.Before(inst.ExitAt) {
				w.commitInstanceExit(id, inst)
				if w.criticalInstanceWholeReserved() {
					return
				}
			}
			continue
		}
		if !inst.ClearedAt.IsZero() {
			// A recovered Water clear waits for its leader to claim the scroll.
			if inst.LeaderID == 0 && inst.Config.RewardItem != 0 && isDurablePrivateWaterInstance(inst) {
				continue
			}
			w.completeItemInstance(inst, inst.ClearedAt)
			if w.criticalInstanceWholeReserved() {
				return
			}
			continue
		}
		if w.tickRuneTrack(inst, now) {
			if w.criticalInstanceWholeReserved() {
				return
			}
			continue
		}
		if w.tickHellGate(inst, now) {
			if w.criticalInstanceWholeReserved() {
				return
			}
			continue
		}
		hardExpired := !inst.HardDeadline.IsZero() && !now.Before(inst.HardDeadline)
		scheduleExpired := !inst.ScheduleEnd.IsZero() && !now.Before(inst.ScheduleEnd)
		if instanceAdmissionOnlySchedule(inst) {
			// Admission closes before the independent event deadline.
			scheduleExpired = false
		}
		if nightmareWaiting(inst) && !hardExpired && !now.Before(inst.ScheduleEnd) {
			inst.State = "combat"
			if ok, _ := w.spawnItemInstanceStage(inst, 0, now, false, true); !ok {
				// Do not leave a paid, empty event running if content creation fails.
				inst.HardDeadline = now
				hardExpired = true
			}
			w.markInstanceRuntimeDirty(inst.RuntimeID)
		}
		if !hardExpired && !scheduleExpired && !w.spawnNightmareBoss(inst, now, true) {
			log.Printf("INSTANCE %q: Nightmare boss creation failed", inst.Config.ID)
			inst.HardDeadline = now
			inst.CombatDeadline = now
			hardExpired = true
			w.markInstanceRuntimeDirty(inst.RuntimeID)
		}
		if isBigCubeInstance(inst) && !hardExpired && !scheduleExpired {
			if inst.QuizAt.IsZero() && inst.TransitionAt.IsZero() &&
				inst.ExitAt.IsZero() && inst.Remaining == 0 && inst.State != bigCubeCompleteState {
				if w.startBigCubeQuestion(inst, now) {
					// startBigCubeQuestion published the authoritative timer and
					// question. Re-evaluate it on the next tick, not as an already
					// expired zero-value deadline in the generic path below.
					continue
				}
				inst.CombatDeadline = now
			}
			if !inst.QuizAt.IsZero() && !now.Before(inst.QuizAt) {
				if !w.resolveBigCubeQuestion(inst, now) || w.criticalInstanceRuntimeReserved(id) {
					continue
				}
			}
		}
		// A question/transition is a separate phase and survives expiration of
		// the preceding wave's combat clock in this tick.
		if !hardExpired && !scheduleExpired && !inst.QuizAt.IsZero() && !now.Before(inst.QuizAt) {
			if !w.resolveItemInstanceQuiz(inst, now) {
				continue
			}
		}
		if !hardExpired && !scheduleExpired && !inst.TransitionAt.IsZero() && !now.Before(inst.TransitionAt) {
			var afterStage func()
			if isBigCubeInstance(inst) {
				afterStage = func() {
					if !w.startBigCubeQuestion(inst, now) {
						inst.CombatDeadline = w.now()
					}
				}
			}
			if ok, retryable := w.spawnItemInstanceStageThen(inst, inst.CurrentStage+1, now, true, true, afterStage, nil); !ok {
				if retryable {
					// A movement persistence failure is retryable. Retain the
					// transition until the next tick.
					continue
				}
				// The next wave could not be prepared. Remaining=0 with a
				// future clock would incorrectly grant an
				// unearned reward. Close the execution in this tick.
				inst.TransitionAt = time.Time{}
				inst.QuizAt = time.Time{}
				inst.CombatDeadline = now
			} else if w.criticalInstanceRuntimeReserved(id) {
				continue
			}
		}
		combatExpired := !inst.CombatDeadline.IsZero() && !now.Before(inst.CombatDeadline)
		if !combatExpired && !hardExpired && !scheduleExpired && w.tickMagicChamberRuneBonus(inst, now) {
			continue
		}
		sharedTimed := sharedTimedInstance(inst.Config) &&
			instanceFinishPolicy(inst.Config) == "respawn_until_timeout"
		linearCompletion := instanceCompletesOnClear(inst)
		if linearCompletion && inst.Remaining == 0 && inst.TransitionAt.IsZero() && inst.QuizAt.IsZero() &&
			inst.ExitAt.IsZero() && !combatExpired && !hardExpired && !scheduleExpired {
			w.completeItemInstance(inst, now)
			if w.criticalInstanceWholeReserved() {
				return
			}
			if w.criticalInstanceRuntimeReserved(id) {
				continue
			}
		}
		expired := hardExpired || scheduleExpired
		if !sharedTimed && inst.TransitionAt.IsZero() && inst.QuizAt.IsZero() && combatExpired {
			expired = true
		}
		completed := !inst.ExitAt.IsZero() && !now.Before(inst.ExitAt)
		if !expired && !completed {
			continue
		}
		// Keep the room and its entities until the member exits are durable.
		w.commitInstanceExit(id, inst)
		if w.criticalInstanceWholeReserved() {
			return
		}
	}
}

// retireItemInstanceEntities publishes teardown only after the coordinated exit
// commits (or inline for legacy worlds without a coordinator).
func (w *World) retireItemInstanceEntities(inst *ItemInstance) {
	retire := func(id uint16) {
		mob := w.mobsByID[id]
		if mob == nil {
			return
		}
		mob.Dead = true
		// A committed exit has already moved members outside the room. Its
		// teardown must reach every retained viewer, regardless of their new
		// position or membership, before the canonical mob index is removed.
		// Immediate removal also clears a dead client representation without
		// fabricating a combat kill at the end of the event.
		for _, player := range w.players {
			w.hideMob(player, mob, 3)
		}
		w.removeMobInstance(mob)
	}
	for mobID := range inst.MobIDs {
		retire(mobID)
	}
	for npcID := range inst.NPCIDs {
		retire(npcID)
	}
	if inst.RuntimeID != "" {
		for _, wall := range w.sephiraObjects {
			if isThornWall(wall) && wall.InstanceID == inst.RuntimeID {
				retire(wall.ID)
			}
		}
	}
}

// closeItemInstance removes a room whose members have all left durably.
func (w *World) closeItemInstance(id string) {
	if inst := w.itemInstances[id]; inst != nil {
		// Remove derived membership before admitting another durable room.
		// A stale party index would otherwise change during admission checks.
		for _, memberID := range inst.MemberIDs {
			w.clearPlayerInstanceIndex(memberID, id)
		}
	}
	// Remove the runtime before publishing released drops. Otherwise players
	// still resolve to the closing room while the drops already belong to the
	// public world, so the visibility check hides their appearance packet.
	delete(w.itemInstances, id)
	delete(w.pendingInstanceMembers, id)
	delete(w.pendingInstanceLeaders, id)
	delete(w.magicChamberRunes, id)
	// A reward dropped on the floor is private while its Water room exists.
	// Once the room is definitively gone, release it to the public world so
	// an uncollected fallback is not stranded behind a deleted RuntimeID.
	w.releaseClosedInstanceGroundItems(id)
	w.markInstanceRuntimeDirty(id)
	log.Printf("INSTANCE %q closed", id)
}

// commitInstanceExit moves remaining members in one account/instance
// transaction. Settled Rune Track rooms can leave busy members for later.
func (w *World) commitInstanceExit(id string, inst *ItemInstance) {
	type moved struct {
		player *Player
		x, y   uint16
		image  []criticalPreimage
	}
	var players []moved
	var accounts []*model.Account
	seen := make(map[*model.Account]bool)
	tiles := w.newExitTiles()
	partial := inst.RuneTrack != nil && inst.RuneTrack.Settled
	var waitingIDs []uint16
	var waitingUIDs []string
	memberIDs, memberUIDs := inst.MemberIDs, inst.MemberCharacterUIDs
	leaderID, leaderUID := inst.LeaderID, inst.LeaderCharacterUID
	hadInst := w.itemInstances[id] == inst
	pendingMembers, hadPendingMembers := w.pendingInstanceMembers[id]
	pendingLeader, hadPendingLeader := w.pendingInstanceLeaders[id]
	restore := func() {
		inst.MemberIDs, inst.MemberCharacterUIDs = memberIDs, memberUIDs
		inst.LeaderID, inst.LeaderCharacterUID = leaderID, leaderUID
		if hadInst {
			if w.itemInstances == nil {
				w.itemInstances = make(map[string]*ItemInstance)
			}
			w.itemInstances[id] = inst
			if hadPendingMembers {
				if w.pendingInstanceMembers == nil {
					w.pendingInstanceMembers = make(map[string]map[string]struct{})
				}
				w.pendingInstanceMembers[id] = pendingMembers
			}
			if hadPendingLeader {
				if w.pendingInstanceLeaders == nil {
					w.pendingInstanceLeaders = make(map[string]string)
				}
				w.pendingInstanceLeaders[id] = pendingLeader
			}
		}
		for i := len(players) - 1; i >= 0; i-- {
			m := players[i]
			m.player.X, m.player.Y = m.x, m.y
			w.restoreCriticalPreimages(m.image)
		}
	}
	for _, playerID := range inst.MemberIDs {
		member := w.playersByID[playerID]
		if member == nil || !member.InWorld || w.playerInOtherItemInstance(playerID, inst) {
			continue
		}
		if partial && w.runeTrackPartyFor(inst, member) < 0 {
			continue
		}
		x, y, ok := tiles.reserve(member, inst)
		if !ok {
			if partial {
				waitingIDs = append(waitingIDs, playerID)
				waitingUIDs = append(waitingUIDs, member.Char.UID)
				continue
			}
			restore()
			tiles.release()
			return
		}

		players = append(players, moved{player: member, x: member.X, y: member.Y, image: criticalPreimages(member)})
		member.X, member.Y = x, y
		member.Char.X, member.Char.Y = x, y
		stagePlayerHomeCity(member)
		if !seen[member.Account] {
			seen[member.Account] = true
			accounts = append(accounts, member.Account)
		}
	}
	closing := len(waitingIDs) == 0
	if !closing {
		if len(players) == 0 {
			return
		}
		inst.MemberIDs, inst.MemberCharacterUIDs = waitingIDs, waitingUIDs
		if !itemInstanceHasMember(inst, leaderID) {
			inst.LeaderID, inst.LeaderCharacterUID = waitingIDs[0], waitingUIDs[0]
		}
	} else if hadInst {
		delete(w.itemInstances, id)
		delete(w.pendingInstanceMembers, id)
		delete(w.pendingInstanceLeaders, id)
	}
	if !w.commitInstanceMutation("instance exit", accounts, restore, func() {
		tiles.release()
		if closing {
			w.retireItemInstanceEntities(inst)
		}
		departing := make([]*Player, 0, len(players))
		for _, m := range players {
			p := m.player
			clearAirMove(p)
			clearPublishedPlayerMove(p)
			w.preparePlayerTeleport(p)
			departing = append(departing, p)
		}
		w.publishPlayerWarps(departing)
		for _, p := range departing {
			if !p.Session.IsClosed() {
				p.Session.Send(wire.StandardParm(wire.OpInstanceTime, instanceSignalID, 0))
				p.Session.Send(wire.StandardParm(wire.OpInstanceMobs, instanceSignalID, 0))
			}
		}
		if closing && hadInst && (w.itemInstances[id] == nil || w.itemInstances[id] == inst) {
			w.closeItemInstance(id)
			delete(w.instanceDirtyRuntimes, id)

			w.tryWaterAutoRestart(inst, w.now())
		}
	}, tiles.release, tiles.check) {
		tiles.release()
	}
}
