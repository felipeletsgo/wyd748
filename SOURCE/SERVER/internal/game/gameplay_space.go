package game

import (
	"strings"
	"time"

	"wydgo/internal/model"
)

// mobGameplaySpace is the authoritative interaction space of a mob. The
// empty string is the public world; a non-empty value is a runtime instance.
// It deliberately does not infer ownership from coordinates: two event rooms
// may occupy the same physical map area.
func mobGameplaySpace(m *Mob) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m.InstanceID)
}

func (w *World) hostileMob(m *Mob) bool {
	return m != nil && m.Def != nil && m.Def.IsMonster() && m.SummonerID == 0
}

// playerCanInteractWithMob is the single combat/skill boundary for hostile
// mobs. A public monster is targetable only from the public world; an event
// monster is targetable only by a member of that exact runtime. NPCs are
// excluded; another player's combat summon follows playerCanAttackSummon.
func (w *World) playerCanInteractWithMob(p *Player, m *Mob) bool {
	return w.playerCanInteractWithMobAt(p, m, w.now())
}

func (w *World) playerCanInteractWithMobAt(p *Player, m *Mob, now time.Time) bool {
	if w.criticalGuildMobReserved(m) || !w.mobCombatOpenAt(m, now) {
		return false
	}
	if !w.towerTargetAllowed(p, m) || !w.noatumTargetAllowed(p, m) {
		return false
	}
	// The thorn wall is a player summon, but native Vinha is an ordinary mob
	// that any player can damage and destroy.
	if p == nil || !w.hostileMob(m) && !isThornWall(m) && !w.playerCanAttackSummon(p, m) {
		return false
	}
	// A few pure targeting helpers intentionally use a zero-value Player in
	// unit tests. Production sessions always have InWorld/Char populated; keep
	// that fixture compatibility without weakening any real session path.
	if p.Char == nil {
		if p.ID != 0 || p.InWorld {
			return false
		}
	} else if !validPlayerMobParticipant(p) {
		return false
	}
	if w.gameplaySpaceForPlayer(p) != mobGameplaySpace(m) {
		return false
	}
	if m.InstanceID != "" && m.InstanceID != challengeSpace {
		// The attacker may still be hidden at this point. Aggressive attack
		// paths break Hide only after target validation; requiring the AI's
		// hidden-target rule here would reject the attack before that break.
		return instanceMemberInStage(w.instanceForMob(m), p)
	}
	// A public mob is a valid target wherever it walks. Its AI leash limits
	// only the mob's own pursuit, and many generators patrol long routes.
	return true
}

// mobCanTargetPlayer mirrors playerCanInteractWithMob for AI and boss action
// execution. Keeping both directions in one helper prevents a mob from being
// visible/targetable in one path while still attacking across a runtime wall
// in another path.
func (w *World) mobCanTargetPlayer(m *Mob, p *Player) bool {
	return w.mobCanTargetPlayerAt(m, p, w.now())
}

func (w *World) mobCanTargetPlayerAt(m *Mob, p *Player, now time.Time) bool {
	return m != nil && !isThornWall(m) && m.SummonerID == 0 && !w.criticalPlayerReserved(p) &&
		w.playerCanInteractWithMobAt(p, m, now) && (p.Char == nil || !hasActiveAffectAt(p.Char, 28, now))
}

// mobKingdom derives a mob's kingdom from its cape, as players' kingdom is
// (W2PP Clan 7 Hekalotia / 8 Akelonia). Neutral mobs have no kingdom.
func mobKingdom(m *Mob) byte {
	if m == nil || m.Def == nil {
		return model.KingdomNeutral
	}
	return model.KingdomFromCape(m.Def.Equip.Capa.Index)
}

// sameKingdomGuard reports a kingdom guard facing a player of its own kingdom.
// Like W2PP GetEnemyFromView (g_pClanTable), it only blocks aggro: a blue
// (Hekalotia) guard never picks a blue-cape player as a new target, nor a red
// (Akelonia) guard a red one. A guard that is attacked still retaliates.
func sameKingdomGuard(m *Mob, p *Player) bool {
	kingdom := mobKingdom(m)
	return kingdom != model.KingdomNeutral && p != nil && p.Char != nil && characterKingdom(p.Char) == kingdom
}

func validPlayerMobParticipant(p *Player) bool {
	return p != nil && p.InWorld && p.Char != nil && playerCurHP(p.Char) > 0
}

// playerByCharacterUID resolves the stable persisted identity. Session IDs
// are intentionally not used here because they are recycled after logout.
func (w *World) playerByCharacterUID(uid string) *Player {
	uid = strings.TrimSpace(uid)
	if w == nil || uid == "" {
		return nil
	}
	if p := w.indexedPlayerByCharacterUID(uid); p != nil {
		return p
	}
	for _, p := range w.playersByID {
		if p != nil && p.InWorld && p.Char != nil && strings.TrimSpace(p.Char.UID) == uid {
			if w.playersByCharacterUID == nil {
				w.playersByCharacterUID = make(map[string]*Player)
			}
			w.playersByCharacterUID[uid] = p
			return p
		}
	}
	return nil
}

// indexedPlayerByCharacterUID discards stale entries. The caller supplies a
// normalized, nonempty UID.
func (w *World) indexedPlayerByCharacterUID(uid string) *Player {
	p := w.playersByCharacterUID[uid]
	if p != nil && p.Char != nil && strings.TrimSpace(p.Char.UID) == uid &&
		p.InWorld && w.playersByID[p.ID] == p {
		return p
	}
	delete(w.playersByCharacterUID, uid)
	return nil
}

// playerLookupForBatch resolves an actor-local batch with stable world
// membership. Build the repair map if more than one lookup misses the index.
func (w *World) playerLookupForBatch(count int) func(string) *Player {
	if count < 4 || len(w.playersByID) < 32 {
		return w.playerByCharacterUID
	}
	var unindexed map[string]*Player
	firstMiss := true
	return func(uid string) *Player {
		uid = strings.TrimSpace(uid)
		if uid == "" {
			return nil
		}
		if p := w.indexedPlayerByCharacterUID(uid); p != nil {
			return p
		}
		if firstMiss {
			firstMiss = false
			return w.playerByCharacterUID(uid)
		}
		if unindexed == nil {
			unindexed = make(map[string]*Player)
			for _, p := range w.playersByID {
				if p == nil || !p.InWorld || p.Char == nil {
					continue
				}
				key := strings.TrimSpace(p.Char.UID)
				if key != "" && w.playersByCharacterUID[key] != p {
					unindexed[key] = p
				}
			}
		}
		if p := unindexed[uid]; p != nil {
			if w.playersByCharacterUID == nil {
				w.playersByCharacterUID = make(map[string]*Player)
			}
			w.playersByCharacterUID[uid] = p
			return p
		}
		return nil
	}
}

func (w *World) indexPlayerCharacter(p *Player) {
	if w == nil || p == nil || p.Char == nil || !p.InWorld {
		return
	}
	w.trackTimedMount(p)
	uid := strings.TrimSpace(p.Char.UID)
	if uid == "" {
		return
	}
	if w.playersByCharacterUID == nil {
		w.playersByCharacterUID = make(map[string]*Player)
	}
	w.playersByCharacterUID[uid] = p
	if w.playersByName == nil {
		w.playersByName = make(map[string]*Player)
	}
	w.playersByName[strings.ToLower(strings.TrimSpace(p.Char.Name))] = p
}

func (w *World) unindexPlayerCharacter(p *Player) {
	if w == nil || p == nil || p.Char == nil {
		return
	}
	delete(w.mountDeadlines, p)
	p.expiredMountDeadline, p.expiredMountScore = 0, nil
	uid := strings.TrimSpace(p.Char.UID)
	if uid != "" && w.playersByCharacterUID != nil && w.playersByCharacterUID[uid] == p {
		delete(w.playersByCharacterUID, uid)
	}
	name := strings.ToLower(strings.TrimSpace(p.Char.Name))
	if name != "" && w.playersByName != nil && w.playersByName[name] == p {
		delete(w.playersByName, name)
	}
}

// resolveMobAffectSource resolves ownership without trusting a recycled
// session ID. A non-empty OwnerCharacterUID is always a player source; an
// OwnerID without that UID is reserved for a live mob source. Ownerless server
// affects are valid and simply have no kill-credit recipient.
func (w *World) resolveMobAffectSource(target *Mob, affect *model.Affect) (*Player, *Mob, bool) {
	if target == nil || affect == nil {
		return nil, nil, false
	}
	if uid := strings.TrimSpace(affect.OwnerCharacterUID); uid != "" {
		owner := w.playerByCharacterUID(uid)
		if !w.towerTargetAllowed(owner, target) || !w.noatumTargetAllowed(owner, target) {
			return nil, nil, false
		}
		if !validPlayerMobParticipant(owner) || w.gameplaySpaceForPlayer(owner) != mobGameplaySpace(target) {
			return nil, nil, false
		}
		if target.InstanceID != "" && !instanceMemberInStage(w.instanceForMob(target), owner) {
			return nil, nil, false
		}
		return owner, nil, true
	}
	if affect.OwnerID == 0 {
		if target.GuildWarTower || target.noatumActor != 0 {
			return nil, nil, false
		}
		return nil, nil, true
	}
	owner := w.mobByID(affect.OwnerID)
	if target.GuildWarTower || target.noatumActor != 0 {
		return nil, nil, false
	}
	if owner == nil || owner.Dead || owner.HP == 0 ||
		mobGameplaySpace(owner) != mobGameplaySpace(target) {
		return nil, nil, false
	}
	return nil, owner, true
}

func (w *World) affectOwnerPlayer(a *model.Affect) *Player {
	if a == nil {
		return nil
	}
	if uid := strings.TrimSpace(a.OwnerCharacterUID); uid != "" {
		return w.playerByCharacterUID(uid)
	}
	// OwnerID alone is never enough to resolve a player source. It is an
	// ephemeral session/wire hint and may already belong to another character
	// after reconnect; callers treat this as a stale affect and remove it.
	return nil
}

func affectHasPlayerOwner(a *model.Affect) bool {
	return a != nil && (strings.TrimSpace(a.OwnerCharacterUID) != "" || a.OwnerID != 0)
}

// isCombatSummon reports a BM or contract summon that fights for its owner.
func isCombatSummon(m *Mob) bool {
	return m != nil && m.SummonerID != 0 && !m.Dead && !m.waitingForTile &&
		(m.SummonKind == summonKindBM || m.SummonKind == summonKindContract)
}

// playerCanAttackSummon follows W2PP GetFunc: damage between a player and a
// summon is PvP. The attacker needs PvP permission against the owner (which
// checks both players' cells), and the summon must stand in a PK cell.
// Owners and party members cannot hit it.
func (w *World) playerCanAttackSummon(p *Player, m *Mob) bool {
	if p == nil || p.Char == nil || !isCombatSummon(m) {
		return false
	}
	owner := w.playerByID(m.SummonerID)
	if owner == nil || owner == p || owner.Party != nil && owner.Party == p.Party ||
		(m.guardKind == guardSophia && playerCurHP(owner.Char) > 0) {
		return false
	}
	return w.canInitiatePvP(p, owner) && w.terrain.PvPZone(m.X, m.Y)
}
