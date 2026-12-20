package game

import (
	"strings"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// The native WYD 7.48 grid uses a half-window of 16. This emulator expands it
// to 32 so PvP and war maps retain entities up to the camera's visual limit.
// The window remains local (65x65); it does not send the entire world.
const viewHalfX = 32
const viewHalfY = 32

func inView(ax, ay, bx, by uint16) bool {
	return absDiff(ax, bx) <= viewHalfX && absDiff(ay, by) <= viewHalfY
}

func (p *Player) hasVisible(id uint16) bool {
	if p == nil || p.Visible == nil {
		return false
	}
	_, ok := p.Visible[id]
	return ok
}

func (p *Player) show(id uint16) {
	if p.Visible == nil {
		p.Visible = make(map[uint16]struct{})
	}
	delete(p.sceneRepairs, id)
	p.Visible[id] = struct{}{}
}

func (p *Player) hide(id uint16) {
	delete(p.sceneRepairs, id)
	delete(p.Visible, id)
}

func (w *World) showMob(p *Player, m *Mob) {
	w.showMobInBatch(p, m, nil)
}

func (w *World) showMobInBatch(p *Player, m *Mob, ids *roomMembers) {
	if p == nil || !p.InWorld || m == nil || m.Dead ||
		!w.mobVisibleInBatch(p, m, ids) || (p.hasVisible(m.ID) && !p.sceneRepairs[m.ID]) {
		return
	}
	if m.SummonerID != 0 && m.SummonerID != p.ID && m.SummonKind != summonKindThornWall && !p.hasVisible(m.SummonerID) {
		owner := w.playerByID(m.SummonerID)
		if owner != nil && owner.InWorld && owner.Char != nil && inView(p.X, p.Y, owner.X, owner.Y) && w.playersVisibleTogether(p, owner) {
			markSceneIncomplete(p)
			return
		}
	}
	policyPkt := w.merchantPricePolicyPacket(m)
	count := 1
	if policyPkt != nil {
		count = 2
	}
	if !w.sceneRoom(p, count) {
		return
	}
	createPkt := w.mobCreationPacket(m, w.now())
	if out := w.reactionOutput; out != nil && policyPkt == nil {
		session := p.Session
		*out = append(*out, reactionFrame{scene: func() {
			if p.Session == session && p.InWorld && !m.Dead && w.mobsByID[m.ID] == m && !p.hasVisible(m.ID) && w.mobVisibleToPlayer(p, m) && inView(p.X, p.Y, m.X, m.Y) && w.queueSceneCreation(p, createPkt) {
				p.show(m.ID)
			}
		}})
		return
	}
	var queued bool
	if policyPkt != nil {
		queued = w.queueSceneCreation(p, createPkt, policyPkt)
	} else {
		queued = w.queueSceneCreation(p, createPkt)
	}
	if queued {
		p.show(m.ID)
	}
}

// mobVisibleToPlayer is the visibility boundary for private instance mobs.
// They share the physical map with the rest of the world, but their packets
// must only reach members currently registered in the same stage.  Keeping
// this check in the publication layer prevents a caller that forgets the
// instance context from leaking CreateMob, movement, damage or death packets.
func (w *World) mobVisibleToPlayer(p *Player, m *Mob) bool {
	return w.mobVisibleInBatch(p, m, nil)
}

func (w *World) mobVisibleInBatch(p *Player, m *Mob, ids *roomMembers) bool {
	if p == nil || m == nil {
		return true
	}
	if m.waitingForTile {
		return false
	}
	if isThornWall(m) && m.InstanceID == "" {
		return w.batchSpace(p, ids) == ""
	}
	if m.InstanceID != "" {
		if m.InstanceID == challengeSpace {
			return w.batchSpace(p, ids) == challengeSpace
		}
		return instanceMemberInStage(w.instanceForMob(m), p) && w.batchSpace(p, ids) == m.InstanceID
	}
	// Global NPCs/merchants remain public. Hostile public monsters, however,
	// belong to the public gameplay space and must not leak into an event
	// runtime that happens to overlap the same physical coordinates.
	if m.Def != nil && m.Def.IsMonster() && m.SummonerID == 0 {
		return w.batchSpace(p, ids) == ""
	}
	if m.SummonerID != 0 {
		owner := w.playerByID(m.SummonerID)
		if owner != nil {
			return w.batchSpace(p, ids) == w.batchSpace(owner, ids)
		}
	}
	return true
}

// gameplaySpaceForPlayer returns the authoritative runtime that owns a player,
// or the empty public-world space. A shared event still has a private
// interaction space: its RuntimeID is shared by all admitted participants,
// not by unrelated players who happen to occupy the same physical map tile.
// This distinction is shared by publication, combat, support, summons, trade
// and party admission.
func (w *World) gameplaySpaceForPlayer(p *Player) string {
	if w == nil || p == nil {
		return ""
	}
	runtimeID := w.playerRuntimeInstanceID(p.ID)
	if runtimeID == "" {
		return ""
	}
	return runtimeID
}

// Limit membership hints to one read-only operation on this channel.
// Resolve challenges and private rooms through the live ownership rules.
type roomMembers [1 << 10]uint64

func (w *World) collectRoomMembers(ids *roomMembers) {
	for _, inst := range w.itemInstances {
		if inst == nil {
			continue
		}
		for _, id := range inst.MemberIDs {
			ids[id>>6] |= 1 << (id & 63)
		}
	}
}

func (w *World) batchSpace(p *Player, ids *roomMembers) string {
	if ids != nil && p != nil && ids[p.ID>>6]&(1<<(p.ID&63)) == 0 {
		if w.playerChallenge != nil {
			if _, ok := w.challengeSeat(w.playersByID[p.ID]); ok {
				return challengeSpace
			}
		}
		return ""
	}
	return w.gameplaySpaceForPlayer(p)
}

func (w *World) playersShareGameplaySpace(a, b *Player) bool {
	if a == nil || b == nil {
		return false
	}
	aSpace := w.gameplaySpaceForPlayer(a)
	bSpace := w.gameplaySpaceForPlayer(b)
	if aSpace == "" && bSpace == "" {
		return true
	}
	return aSpace != "" && aSpace == bSpace
}

// privateWaterRuntimeIDForPlayer remains as a compatibility-named wrapper for
// ground-item and legacy visibility code. The underlying lookup is O(1) and
// now uses the same authoritative gameplay-space index as combat.
func (w *World) privateWaterRuntimeIDForPlayer(playerID uint16) string {
	if w == nil || playerID == 0 {
		return ""
	}
	p := w.playersByID[playerID]
	if p == nil {
		// Tests and restore paths may not have a live Player object yet. The
		// runtime index still gives a safe answer for a water-owned ID.
		runtimeID := w.playerRuntimeInstanceID(playerID)
		if runtimeID != "" && isDurablePrivateWaterInstance(w.itemInstances[runtimeID]) {
			return runtimeID
		}
		return ""
	}
	runtimeID := w.gameplaySpaceForPlayer(p)
	if runtimeID != "" && isDurablePrivateWaterInstance(w.itemInstances[runtimeID]) {
		return runtimeID
	}
	return ""
}

// playersVisibleTogether applies the interaction-space boundary
// symmetrically. Public players continue to see one another normally; members
// of the same event runtime can see one another; a runtime member never sees
// or leaks to another runtime/public player merely because coordinates match.
func (w *World) playersVisibleTogether(a, b *Player) bool {
	if a == nil || b == nil || a == b {
		return a != nil && b != nil && a == b
	}
	return w.playersShareGameplaySpace(a, b)
}

func (w *World) groundItemVisibleToPlayer(p *Player, g *GroundItem) bool {
	return p != nil && groundVisibleInSpace(g, w.gameplaySpaceForPlayer(p), w.now())
}

func groundVisibleInSpace(g *GroundItem, space string, now time.Time) bool {
	return g != nil && g.criticalDrop == 0 && (g.Permanent || (!groundItemExpired(g, now) && space == strings.TrimSpace(g.InstanceID)))
}

func (w *World) hideMob(p *Player, m *Mob, removeType uint32) {
	if p == nil || m == nil || !p.hasVisible(m.ID) {
		return
	}
	p.Session.SendTransition(wire.RemoveMob(m.ID, removeType))
	p.hide(m.ID)
}

func (w *World) showGhostShop(p *Player, shop *GhostShop) {
	w.publishGhostShop(p, shop, false)
}

func (w *World) publishGhostShop(p *Player, shop *GhostShop, repair bool) {
	if p == nil || !p.InWorld || p.Session == nil || !w.ghostShopVisibleToPlayer(p, shop) {
		return
	}
	visible := p.hasVisible(shop.ID)
	if visible && !repair && !p.sceneRepairs[shop.ID] {
		return
	}
	if !w.sceneRoom(p, 1) {
		return
	}
	packet := wire.CreateMobTrade(shop.ID, shop.Name, shop.X, shop.Y,
		shop.Mesh[:], &shop.Score, shop.Title)
	if w.queueSceneCreation(p, packet) {
		p.show(shop.ID)
	}
}

func (w *World) hideGhostShop(p *Player, shop *GhostShop) {
	if p == nil || shop == nil || !p.hasVisible(shop.ID) {
		return
	}
	w.endShopBrowse(p, shop.ID)
	p.Session.SendTransition(wire.RemoveMob(shop.ID, 0))
	p.hide(shop.ID)
}

// playerCreatePacket includes session labels in every player snapshot.
func playerCreatePacket(subject *Player) []byte {
	clientChar := clientGuildProjection(subject, *subject.Char)
	mesh, ancient := playerVisualEquipment(subject)
	score := subject.expiredMountScore
	if score == nil {
		score = wireScoreState(subject.Char)
	}
	packet := wire.CreateMobWithGuildRank(subject.ID, subject.Char.Name, subject.X, subject.Y,
		mesh, ancient, score,
		subject.Char.Affects[:], 2, clientChar.GuildID, clientChar.GuildRank, subject.Char.CP, model.AppearanceCapeEmblem(*subject.Char))
	wire.PutCreateMobTab(packet, subject.TabText, subject.TabColor)
	return packet
}

// CreateMob already positions the actor. ActionStop would play a teleport.
// Follow with HP/MP so a reused ID cannot retain a stale dead-state cache.
func playerEnterViewPackets(subject *Player) [][]byte {
	if subject == nil || subject.Char == nil {
		return nil
	}
	packets := make([][]byte, 0, 3)
	return append(packets, playerCreatePacket(subject), wire.HpMp(subject.ID, wireScoreState(subject.Char)))
}

func playerViewPacketsFor(observer, subject *Player) [][]byte {
	packets := playerEnterViewPackets(subject)
	if movement := remainingPlayerMovePacket(observer, subject); movement != nil {
		packets = append(packets, movement)
	}
	return packets
}

// refreshAppearance publishes a real avatar appearance change (equipment,
// face transformation, color, refinement, cape, or mount) via MSG_UpdateEquip
// 0x36B. This is the native SendEquip/GridMulticast: it has no coordinates and
// therefore does not interrupt or snap an ongoing walk. CreateMob is reserved
// for entering/re-entering view and the existing in-place CP/tab metadata path.
func (w *World) refreshAppearance(subject *Player) {
	if subject == nil || !subject.InWorld || subject.Char == nil {
		return
	}
	w.sendToPlayerView(subject, func() []byte {
		return playerAppearancePacket(subject)
	})
}

// restoreTransformationView re-sends the owner's visual equipment after a
// slot-0 face update. That update rebuilds the client body from the real
// face, which dropped an active BM transformation while its buff remained.
func (w *World) restoreTransformationView(p *Player) {
	if p == nil || p.Char == nil || p.Session == nil || !hasActiveAffectAt(p.Char, 16, w.now()) {
		return
	}
	p.Session.Send(playerAppearancePacket(p))
}

func playerAppearancePacket(subject *Player) []byte {
	if subject == nil || subject.Char == nil {
		return nil
	}
	mesh, ancient := playerVisualEquipment(subject)
	return wire.VisualEquip(subject.ID, mesh, ancient)
}

func playerVisualEquipment(subject *Player) ([]uint16, []byte) {
	mesh, ancient := bodyMesh(subject.Char), bodyAncient(subject.Char)
	if subject.expiredMountDeadline != 0 && subject.expiredMountDeadline == timedMountDeadline(subject.Char) {
		mesh[mountSlot], ancient[mountSlot] = 0, 0
	}
	return mesh, ancient
}

func (w *World) showPlayerPair(a, b *Player) {
	w.showPlayerTo(a, b)
	w.showPlayerTo(b, a)
}

// showPlayerTo creates subject on observer's client once. Each direction of a
// pair is independent, so one side may wait for scene room (scene.go).
func (w *World) showPlayerTo(observer, subject *Player) bool {
	if observer == nil || subject == nil || observer == subject || !observer.InWorld || !subject.InWorld ||
		observer.Char == nil || subject.Char == nil || !w.playersVisibleTogether(observer, subject) ||
		(observer.hasVisible(subject.ID) && !observer.sceneRepairs[subject.ID]) {
		return false
	}
	count := 2
	if hasRemainingPlayerMove(observer, subject) {
		count++
	}
	if !w.sceneRoom(observer, count) {
		return false
	}
	// A delayed arena return must not publish the corpse again.
	if w.playerChallenge != nil && w.playerChallenge.terminal && playerCurHP(subject.Char) == 0 {
		if _, seated := w.challengeSeat(subject); seated {
			return false
		}
	}
	if w.queueSceneCreation(observer, playerViewPacketsFor(observer, subject)...) {
		observer.show(subject.ID)
		return true
	}
	return false
}

func (w *World) hidePlayerPair(a, b *Player) {
	if a == nil || b == nil || a == b {
		return
	}
	if a.hasVisible(b.ID) {
		a.Session.SendTransition(wire.RemoveMob(b.ID, 0))
		a.hide(b.ID)
	}
	if b.hasVisible(a.ID) {
		b.Session.SendTransition(wire.RemoveMob(a.ID, 0))
		b.hide(a.ID)
	}
}

// rematerializePlayerAfterRevive removes the dead representation from other
// clients before applying the new living position and state. RemoveType 0
// does not remove a TMHuman already in ECMOTION_DEAD in the 7.48 client;
// type 3 removes it immediately. refreshPlayerVisibility recreates the player
// only for observers still within the new view window.
func (w *World) rematerializePlayerAfterRevive(subject *Player) {
	if subject == nil || !subject.InWorld || subject.Char == nil || playerCurHP(subject.Char) == 0 {
		return
	}
	for _, observer := range w.nearbyWorldPlayers(subject.X, subject.Y, viewHalfX) {
		if observer == subject || !observer.hasVisible(subject.ID) {
			continue
		}
		observer.Session.SendTransition(wire.RemoveMob(subject.ID, 3))
		observer.hide(subject.ID)
	}
	w.refreshPlayerVisibility(subject)
	// All observers were retired. Successful creations already include vitals.
	w.combatFrame(subject, wire.HpMp(subject.ID, wireScoreState(subject.Char)))
	w.sendToPlayerView(subject, func() []byte {
		return wire.ActionStop(subject.ID, subject.X, subject.Y)
	})
	w.updatePartyMember(subject)
}

// refreshPlayerVisibility applies deltas as a player crosses a view boundary:
// CreateMob on entry and RemoveMob type 0 on exit.
func (w *World) refreshPlayerVisibility(p *Player) {
	if p == nil || !p.InWorld {
		return
	}
	w.removeStalePlayerObservers(p)
	w.updatePlayerSpatial(p)
	w.reserveSceneActions(p)
	defer func() { p.sceneFollowups = 0 }()
	w.hideStaleSceneMobs(p)
	w.refreshSceneMobsAndShops(p)
	w.refreshScenePeers(p)
	w.refreshSceneGroundItems(p)
}

// Index the arrival and retire stale actors before the warp. Introduce the
// traveler to observers before movement and follower updates reach them.
func (w *World) refreshPlayerWarpVisibility(p *Player) {
	w.prepareWarpVisibility(p, nil)
}

func (w *World) prepareWarpVisibility(p *Player, retained *[]*Player) {
	w.removeStalePlayerObservers(p)
	w.updatePlayerSpatial(p)
	w.retireStaleWarpActors(p)
	w.refreshWarpObservers(p, nil, retained)
}

// New observers receive vitals with creation. Preserve the explicit update
// for the owner and observers who already had the actor before movement.
func (w *World) publishWarpVitals(p *Player, retained []*Player) {
	w.combatFrame(p, wire.HpMp(p.ID, wireScoreState(p.Char)))
	for _, viewer := range retained {
		if viewer.hasVisible(p.ID) && w.playersVisibleTogether(viewer, p) {
			w.combatFrame(viewer, wire.HpMp(p.ID, wireScoreState(p.Char)))
		}
	}
}

func (w *World) retireStaleWarpActors(p *Player) {
	// A group member can leave another member's old follower view at the
	// same time. Retire those actors before moving any follower.
	w.hideStaleSceneMobs(p)
	w.hideStaleScenePeers(p)
	// Ground items and ghost shops must retire before the first warp too.
	for id := range p.Visible {
		if item := w.groundItems[id]; item != nil &&
			(!inView(p.X, p.Y, item.X, item.Y) || !w.groundItemVisibleToPlayer(p, item)) {
			p.Session.SendTransition(wire.RemoveItem(uint32(id)))
			p.hide(id)
		}
		if shop := w.ghostShops[id]; shop != nil &&
			(!inView(p.X, p.Y, shop.X, shop.Y) || !w.ghostShopVisibleToPlayer(p, shop)) {
			w.hideGhostShop(p, shop)
		}
	}
}

func (w *World) refreshWarpObservers(p *Player, arriving map[*Player]struct{}, retained *[]*Player) {
	for _, observer := range w.nearbyWorldPlayers(p.X, p.Y, viewHalfX) {
		// Co-arrivals load new peers after their own warp and followers.
		if _, isArriving := arriving[observer]; !isArriving {
			created := w.showPlayerTo(observer, p)
			if retained != nil && !created && observer != p && observer.hasVisible(p.ID) {
				*retained = append(*retained, observer)
			}
		}
	}
}

func (w *World) refreshPlayerWarpObjects(p *Player) {
	w.reserveSceneActions(p)
	defer func() { p.sceneFollowups = 0 }()
	// New peers can use several queue slots each. Load them after the warp
	// and followers on the traveler's session.
	for _, subject := range w.nearbyWorldPlayers(p.X, p.Y, viewHalfX) {
		w.showPlayerTo(p, subject)
	}
	w.refreshSceneMobsAndShops(p)
	w.refreshSceneGroundItems(p)
}

func (w *World) hideStaleSceneMobs(p *Player) {
	for id := range p.Visible {
		m := w.mobsByID[id]
		if m != nil && ((m.Dead && !m.pendingDefeat) || !inView(p.X, p.Y, m.X, m.Y) || !w.mobVisibleToPlayer(p, m)) {
			w.hideMob(p, m, 0)
		}
	}
}

func (w *World) refreshSceneMobsAndShops(p *Player) {
	mobs := w.nearbyMobs(p.X, p.Y, viewHalfX)
	otherMobs := mobs[:0]
	for _, m := range mobs {
		// Keep the warp's follower priority when scene creation needs a retry.
		if m.SummonerID != 0 && m.SummonerID == p.ID && m.SummonKind != summonKindThornWall {
			w.showMob(p, m)
		} else {
			otherMobs = append(otherMobs, m)
		}
	}
	for _, m := range otherMobs {
		w.showMob(p, m)
	}
	nearShops := w.nearbyGhostShops(p.X, p.Y, viewHalfX)
	nearShopIDs := make(map[uint16]struct{}, len(nearShops))
	for _, shop := range nearShops {
		if !w.ghostShopVisibleToPlayer(p, shop) {
			continue
		}
		nearShopIDs[shop.ID] = struct{}{}
		w.showGhostShop(p, shop)
	}
	for id := range p.Visible {
		shop := w.ghostShops[id]
		if shop == nil {
			continue
		}
		if _, nearby := nearShopIDs[id]; !nearby {
			w.hideGhostShop(p, shop)
		}
	}
}

func (w *World) refreshScenePeers(p *Player) {
	for _, other := range w.nearbyWorldPlayers(p.X, p.Y, viewHalfX) {
		if other == p || !w.playersVisibleTogether(p, other) {
			continue
		}
		w.showPlayerTo(other, p)
		w.showPlayerTo(p, other)
	}
	w.hideStaleScenePeers(p)
}

func (w *World) hideStaleScenePeers(p *Player) {
	for id := range p.Visible {
		other := w.playersByID[id]
		if other == nil || other == p {
			continue
		}
		if !other.InWorld || other.Char == nil || !inView(p.X, p.Y, other.X, other.Y) ||
			!w.playersVisibleTogether(p, other) {
			w.hidePlayerPair(p, other)
		}
	}
}

func (w *World) refreshSceneGroundItems(p *Player) {
	nearGround := w.nearbyGroundItems(p.X, p.Y, viewHalfX)
	nearGroundIDs := make(map[uint16]struct{}, len(nearGround))
	var space string
	if len(nearGround) > 0 {
		space = w.gameplaySpaceForPlayer(p)
	}
	now := w.now()
	for _, g := range nearGround {
		if !groundVisibleInSpace(g, space, now) {
			continue
		}
		nearGroundIDs[g.ID] = struct{}{}
		if p.groundSceneSpace != space && p.hasVisible(g.ID) && g.Permanent && g.Item.Index > runeSlateBase && g.Item.Index <= runeSlateLast {
			if _, ok := runeSlateCell(g.X, g.Y); ok {
				p.Session.SendTransition(wire.RemoveItem(uint32(g.ID)))
				p.hide(g.ID)
			}
		}
		w.queueVisibleGroundItem(p, g, space, false)
	}
	p.groundSceneSpace = space
	for id := range p.Visible {
		g := w.groundItems[id]
		if g == nil {
			continue
		}
		if _, nearby := nearGroundIDs[id]; !nearby {
			p.Session.SendTransition(wire.RemoveItem(uint32(g.ID)))
			p.hide(g.ID)
		}
	}
}

func (w *World) publishGhostShopSpawn(shop *GhostShop) {
	if shop == nil {
		return
	}
	for _, p := range w.nearbyWorldPlayers(shop.X, shop.Y, viewHalfX) {
		w.showGhostShop(p, shop)
	}
}

func (w *World) publishGhostShopRemove(shop *GhostShop) {
	if shop == nil {
		return
	}
	for _, p := range w.nearbyWorldPlayers(shop.X, shop.Y, viewHalfX) {
		if p.hasVisible(shop.ID) {
			p.Session.SendTransition(wire.RemoveMob(shop.ID, 0))
			p.hide(shop.ID)
		}
	}
}

func (w *World) shouldReceiveGhostShopItemSold(p *Player, shop *GhostShop) bool {
	return p != nil && shop != nil && p.BrowsingGhostShopID == shop.ID &&
		p.hasVisible(shop.ID) && w.ghostShopVisibleToPlayer(p, shop)
}

func (w *World) publishGhostShopItemSold(shop *GhostShop, pos uint32) {
	if shop == nil {
		return
	}
	for _, p := range w.nearbyWorldPlayers(shop.X, shop.Y, viewHalfX) {
		if w.shouldReceiveGhostShopItemSold(p, shop) {
			// The auto-shop window was opened for the clone's virtual ID.
			p.Session.Send(wire.ItemSold(shop.ID, pos))
		}
	}
}

// publishMobSpawn materializes a new instance only for nearby players.
func (w *World) publishMobSpawn(m *Mob) {
	w.registerMobSpatial(m)
	w.publishRegisteredMobSpawn(m)
}

// publishRegisteredMobSpawn publishes an entity that has already crossed all
// fallible registration steps. Boss spawn uses this to avoid exposing an
// orphan when RegisterBoss rejects its profile.
func (w *World) publishRegisteredMobSpawn(m *Mob) {
	for _, p := range w.nearbyWorldPlayers(m.X, m.Y, viewHalfX) {
		if w.mobVisibleToPlayer(p, m) {
			w.showMob(p, m)
		}
	}
}

// publishMobMove sends movement only to players already seeing the mob and
// updates clients whose view changed because the mob moved.
func (w *World) publishMobMove(m *Mob, oldX, oldY uint16, speed uint32) {
	w.moveMobSpatial(m, oldX, oldY)
	var ids roomMembers
	ready := false
	w.visitMoveObservers(oldX, oldY, m.X, m.Y, func(p *Player) {
		if !ready {
			w.collectRoomMembers(&ids)
			ready = true
		}
		if !w.mobVisibleInBatch(p, m, &ids) {
			if p.hasVisible(m.ID) {
				w.hideMob(p, m, 0)
			}
			return
		}
		wasVisible := p.hasVisible(m.ID)
		nowVisible := inView(p.X, p.Y, m.X, m.Y)
		switch {
		case wasVisible && nowVisible:
			// A retry can expose more active routes than half a queue.
			// Preserve all required follow-ups in the bounded scene FIFO.
			p.Session.SendTransition(wire.MobMove(m.ID, oldX, oldY, m.X, m.Y, speed))
		case wasVisible && !nowVisible:
			w.hideMob(p, m, 0)
		case !wasVisible && nowVisible && !p.sceneIncomplete:
			// The pending refresh owns optional creation. Keep its follow-up
			// slots available to patrols already visible to this receiver.
			w.showMobInBatch(p, m, &ids)
		}
	})
}

// publishPlayerMove replicates only a real destination change. Native TMSrv
// preserves Route[24] and publishes it with the segment's reported origin.
// Dropping that route made each observer recalculate the path, causing small
// corrections on turns, slopes, and destination changes.
func (w *World) publishPlayerMove(player *Player, fromX, fromY, targetX, targetY uint16, route []byte) {
	if player == nil || !player.InWorld || player.Char == nil {
		return
	}
	if fromX == targetX && fromY == targetY {
		return
	}
	// BASE_GetSpeed 7.48: low nibble of AttackRun, clamped to 1..7. Using the
	// score prevents speed hacks and preserves the appearance of run buffs.
	speed := uint32(playerAttackRun(player.Char) & 0x0F)
	// The player is still indexed in the previous cell. Query the union of
	// both windows so existing observers receive the segment; new observers
	// are materialized by the subsequent refresh.
	observers := make(map[uint16]*Player)
	if player.MovePublished {
		for _, observer := range w.nearbyWorldPlayers(
			player.MovePublishedTargetX, player.MovePublishedTargetY, viewHalfX) {
			observers[observer.ID] = observer
		}
	}
	for _, observer := range w.nearbyWorldPlayers(fromX, fromY, viewHalfX) {
		observers[observer.ID] = observer
	}
	for _, observer := range w.nearbyWorldPlayers(targetX, targetY, viewHalfX) {
		observers[observer.ID] = observer
	}
	var ids roomMembers
	w.collectRoomMembers(&ids)
	space := w.batchSpace(player, &ids)
	for _, observer := range observers {
		if observer != player && w.batchSpace(observer, &ids) != space {
			w.hidePlayerPair(observer, player)
			continue
		}
		if observer != player && observer.hasVisible(player.ID) {
			observer.Session.Send(wire.PlayerMove(player.ID, fromX, fromY, targetX, targetY, speed, route))
		}
	}
	player.MovePublished = true
	player.MovePublishedStartX, player.MovePublishedStartY = fromX, fromY
	player.MovePublishedTargetX, player.MovePublishedTargetY = targetX, targetY
	player.MovePublishedRoute = [maxMovementRouteBytes]byte{}
	for index, step := range route {
		if index >= len(player.MovePublishedRoute) || step == 0 {
			break
		}
		player.MovePublishedRoute[index] = step
	}
}

func hasRemainingPlayerMove(observer, subject *Player) bool {
	return observer != nil && subject != nil && observer != subject && subject.MovePublished &&
		subject.MoveAuthorityStep >= 0 && subject.MoveAuthorityStep < len(subject.MoveAuthorityRoute)
}

func remainingPlayerMovePacket(observer, subject *Player) []byte {
	if !hasRemainingPlayerMove(observer, subject) {
		return nil
	}
	route := subject.MoveAuthorityRoute[subject.MoveAuthorityStep:]
	return wire.PlayerMove(subject.ID, subject.X, subject.Y,
		subject.MovePublishedTargetX, subject.MovePublishedTargetY,
		uint32(playerAttackRun(subject.Char)&0x0F), route)
}

// publishPlayerStop ends a route without ActionStop/Effect=1. That effect is
// for spawn, teleport, and hard correction; sending it on every stop snapped
// the remote avatar. The route ends by itself at the destination. An
// intermediate stop receives one Effect=0 reorientation.
func (w *World) publishPlayerStop(player *Player) {
	if player == nil || !player.InWorld || player.Char == nil || !player.MovePublished {
		return
	}
	startX, startY := player.MovePublishedStartX, player.MovePublishedStartY
	plannedX, plannedY := player.MovePublishedTargetX, player.MovePublishedTargetY
	if player.X != plannedX || player.Y != plannedY {
		speed := uint32(playerAttackRun(player.Char) & 0x0F)
		observers := make(map[uint16]*Player)
		for _, point := range [][2]uint16{{startX, startY}, {plannedX, plannedY}, {player.X, player.Y}} {
			for _, observer := range w.nearbyWorldPlayers(point[0], point[1], viewHalfX) {
				observers[observer.ID] = observer
			}
		}
		var ids roomMembers
		w.collectRoomMembers(&ids)
		space := w.batchSpace(player, &ids)
		for _, observer := range observers {
			if observer != player && w.batchSpace(observer, &ids) != space {
				w.hidePlayerPair(observer, player)
				continue
			}
			if observer != player && observer.hasVisible(player.ID) {
				observer.Session.Send(wire.PlayerMove(
					player.ID, startX, startY, player.X, player.Y, speed, nil))
			}
		}
	}
	clearPublishedPlayerMove(player)
}

func clearPublishedPlayerMove(player *Player) {
	if player == nil {
		return
	}
	player.MovePublished = false
	player.MovePublishedStartX = 0
	player.MovePublishedStartY = 0
	player.MovePublishedTargetX = 0
	player.MovePublishedTargetY = 0
	player.MovePublishedRoute = [maxMovementRouteBytes]byte{}
	player.MoveAuthorityRoute = nil
	player.MoveAuthorityStep = 0
	player.MoveAuthorityCatchupSteps = 0
	player.MoveAuthorityX = 0
	player.MoveAuthorityY = 0
	player.MoveAuthorityStartedAt = time.Time{}
	player.MoveAuthorityStepInterval = 0
}

func (w *World) publishMobDeath(m *Mob, killerID uint16, progressByPlayer map[*Player]clientExperienceState) {
	for _, p := range w.nearbyWorldPlayers(m.X, m.Y, viewHalfX) {
		if !w.mobVisibleToPlayer(p, m) || !p.hasVisible(m.ID) {
			continue
		}
		p.Session.Send(mobDeathPacket(p, m.ID, killerID, progressByPlayer))
		p.Session.SendTransition(wire.RemoveMob(m.ID, 1))
		p.hide(m.ID)
	}
}

func mobDeathPacket(recipient *Player, killedID, killerID uint16,
	progressByPlayer map[*Player]clientExperienceState) []byte {
	progress := clientExperienceState{}
	if recipient != nil && recipient.Char != nil {
		progress = clientExperienceState{exp: recipient.Char.Exp, hold: recipient.Char.Hold}
	}
	if personal, ok := progressByPlayer[recipient]; ok {
		progress = personal
	}
	return wire.CNFMobKill(killedID, killerID, progress.hold, progress.exp)
}

// publishPlayerDeath sends each recipient their own total experience. The
// client calls SetMyHumanExp when the killer is the recipient or a party
// member; reusing the victim's experience would display the wrong total.
// PvP death grants neither experience nor gold.
func (w *World) publishPlayerDeath(victim *Player, killerID uint16) {
	if victim == nil {
		return
	}
	// Death invalidates the server-owned route before any later client packet.
	clearAirMove(victim)
	clearPublishedPlayerMove(victim)
	if !victim.InWorld {
		return
	}
	if w.isLoadtestPlayer(victim) {
		loadtestMetrics.Add("deaths", 1)
	}
	for _, recipient := range w.nearbyWorldPlayers(victim.X, victim.Y, viewHalfX) {
		if !w.playersVisibleTogether(recipient, victim) {
			continue
		}
		if recipient != victim && !recipient.hasVisible(victim.ID) {
			continue
		}
		w.combatFrame(recipient, playerDeathPacket(recipient, victim, killerID))
	}
}

func playerDeathPacket(recipient, victim *Player, killerID uint16) []byte {
	var exp, hold uint32
	if recipient != nil && recipient.Char != nil {
		exp = recipient.Char.Exp
		hold = recipient.Char.Hold
	}
	return wire.CNFMobKill(victim.ID, killerID, hold, exp)
}

// publishMobRemoval removes a mob that did not die in combat (spawn rollback,
// reload, or administrative cleanup). Unlike publishMobDeath, it sends no
// CNFMobKill and creates no false visual hit in the client.
func (w *World) publishMobRemoval(m *Mob) {
	if m == nil {
		return
	}
	for _, p := range w.nearbyWorldPlayers(m.X, m.Y, viewHalfX) {
		if !w.mobVisibleToPlayer(p, m) || !p.hasVisible(m.ID) {
			continue
		}
		p.Session.SendTransition(wire.RemoveMob(m.ID, 0))
		p.hide(m.ID)
	}
}

func (w *World) sendToMobView(m *Mob, build func() []byte) {
	if m == nil {
		return
	}
	for _, p := range w.nearbyWorldPlayers(m.X, m.Y, viewHalfX) {
		if w.mobVisibleToPlayer(p, m) && p.hasVisible(m.ID) {
			w.combatFrame(p, build())
		}
	}
}

// sendToMobViewProtocol is the mixed-client counterpart of sendToMobView. Use
// it when a payload embeds a protocol-specific structure such as Score; the
// ordinary helper remains preferable for packets whose ABI is shared.
func (w *World) sendToMobViewProtocol(m *Mob, build func(*Player) []byte) {
	if m == nil {
		return
	}
	for _, observer := range w.nearbyWorldPlayers(m.X, m.Y, viewHalfX) {
		if w.mobVisibleToPlayer(observer, m) && observer.hasVisible(m.ID) {
			w.combatFrame(observer, build(observer))
		}
	}
}

func (w *World) sendToPlayerView(subject *Player, build func() []byte) {
	w.publishViewFrames(subject, build, false)
}

func (w *World) publishViewFrames(subject *Player, build func() []byte, transition bool) {
	if subject == nil || !subject.InWorld {
		return
	}
	subjectSpace := w.gameplaySpaceForPlayer(subject)
	for _, p := range w.nearbyWorldPlayers(subject.X, subject.Y, viewHalfX) {
		if p == subject || p.hasVisible(subject.ID) &&
			w.gameplaySpaceForPlayer(p) == subjectSpace {
			if transition {
				p.Session.SendTransition(build())
			} else {
				w.combatFrame(p, build())
			}
		}
	}
}

// sendToPlayerViewProtocol lets one authoritative mutation fan out different
// packet layouts to stock and source observers without duplicating gameplay.
func (w *World) sendToPlayerViewProtocol(subject *Player, build func(*Player) []byte) {
	if subject == nil || !subject.InWorld {
		return
	}
	subjectSpace := w.gameplaySpaceForPlayer(subject)
	for _, observer := range w.nearbyWorldPlayers(subject.X, subject.Y, viewHalfX) {
		if observer == subject || observer.hasVisible(subject.ID) &&
			w.gameplaySpaceForPlayer(observer) == subjectSpace {
			if packet := build(observer); packet != nil {
				w.combatFrame(observer, packet)
			}
		}
	}
}

// publishPlayerAffects feeds two distinct 7.48 client channels: 0x336 is
// public and calls TMHuman::CheckAffect; 0x3B9 is private and updates only
// the session owner's icons and timers.
func (w *World) publishPlayerAffects(subject *Player) {
	if subject == nil || subject.Char == nil || subject.Session == nil {
		return
	}
	w.sendToPlayerViewProtocol(subject, func(observer *Player) []byte {
		return observedPlayerScorePacket(observer, subject)
	})
	subject.Session.Send(playerAffectsPacketAt(subject, w.now()))
}

// syncPlayerVitals keeps character HP/MP identical for the owner and all
// observers. Besides the bars, SetHpMp with HP>0 makes the 7.48 client clear
// ECMOTION_DEAD/m_cDie, which is required during revival.
func (w *World) syncPlayerVitals(subject *Player) {
	if subject == nil || subject.Char == nil {
		return
	}
	w.sendToPlayerViewProtocol(subject, func(observer *Player) []byte {
		return wire.HpMp(subject.ID, wireScoreState(subject.Char))
	})
}

// syncPlayerVitalsToObservers sends 0x181 to players who SEE the subject,
// excluding the subject. It serves flows that sent a private 0x336 to the owner.
//
// This avoids bar flicker: the rebuilt client's wide handler copies the
// uint32 tail to its sidecar before calling the native handler. The 7.48
// analysis confirmed that all four branches and the fall-through converge
// on the same call. Each vitals packet redraws the native bar, so sending
// 0x336 then 0x181 to the same player redraws it twice.
//
// The private 0x336 already carries HP/MP in legacy WORDs and the wide tail,
// so the owner loses nothing. Observers still receive 0x181 because they
// never received the private 0x336.
func (w *World) syncPlayerVitalsToObservers(subject *Player) {
	if subject == nil || subject.Char == nil || !subject.InWorld {
		return
	}
	for _, p := range w.nearbyWorldPlayers(subject.X, subject.Y, viewHalfX) {
		if p != subject && w.playersVisibleTogether(p, subject) && p.hasVisible(subject.ID) {
			p.Session.Send(wire.HpMp(subject.ID, wireScoreState(subject.Char)))
		}
	}
}

// syncPlayerScoreAndVitals completes a state change that also passed through
// the attack flow. Packet 0x181 calls the legacy client handler directly and
// redraws the HP/MP WORDs for one frame; ordinary casts do not need it.
// Extended 0x336 updates the uint32 sidecar without that flicker. Flows that
// need bar or pose changes (damage, healing, death, revival) call
// syncPlayerVitals explicitly.
func (w *World) syncPlayerScoreAndVitals(subject *Player) {
	if subject == nil || subject.Char == nil {
		return
	}
	w.sendToPlayerViewProtocol(subject, func(observer *Player) []byte {
		return observedPlayerScorePacket(observer, subject)
	})
}

// syncPlayerChaos publishes the PK/chaos byte embedded in CreateMob.
// UpdateEtc has no CP field in protocol 7.54; sending only 0x337 would leave
// observers seeing the old name color. The packet keeps the same position and
// has no Action, so it does not restart walking.
func (w *World) syncPlayerChaos(subject *Player) {
	if subject == nil || !subject.InWorld || subject.Char == nil {
		return
	}
	w.sendToPlayerViewProtocol(subject, func(observer *Player) []byte {
		return playerCreatePacket(subject)
	})
}

func (w *World) publishItemSpawn(g *GroundItem) {
	if g == nil || g.criticalDrop != 0 || groundItemExpired(g, w.now()) {
		return
	}
	w.startGroundProtectionOnPublish(g, w.now())
	w.publishItemAppearance(g, true)
}

func (w *World) publishItemAppearance(g *GroundItem, playDropSound bool) {
	if g == nil || g.criticalDrop != 0 || groundItemExpired(g, w.now()) {
		return
	}
	for _, p := range w.nearbyWorldPlayers(g.X, g.Y, viewHalfX) {
		w.showGroundItem(p, g, playDropSound)
	}
}

func (w *World) showGroundItem(p *Player, g *GroundItem, playDropSound bool) {
	if p == nil {
		return
	}
	space := w.gameplaySpaceForPlayer(p)
	if groundVisibleInSpace(g, space, w.now()) {
		w.queueVisibleGroundItem(p, g, space, playDropSound)
	}
}

func (w *World) queueVisibleGroundItem(p *Player, g *GroundItem, space string, playDropSound bool) {
	if p.hasVisible(g.ID) || !w.sceneRoom(p, 1) {
		return
	}
	packet := w.groundItemCreatePacketInSpace(space, g)
	if playDropSound && !g.Permanent {
		packet[wire.GroundItemCreateFlagOffset] = 1
	}
	if w.queueSceneCreation(p, packet) {
		p.show(g.ID)
	}
}

func (w *World) publishItemRemove(g *GroundItem) {
	if g == nil || g.criticalReserved() {
		return
	}
	for _, p := range w.nearbyWorldPlayers(g.X, g.Y, viewHalfX) {
		if p.hasVisible(g.ID) {
			p.Session.SendTransition(wire.RemoveItem(uint32(g.ID)))
			p.hide(g.ID)
		}
	}
}

func (w *World) mobCreationPacket(m *Mob, now time.Time) []byte {
	anct := m.Def.Equip.AncientCodes()
	return wire.CreateMobVisual(m.ID, w.crystalMobName(m), m.X, m.Y,
		m.Def.Mesh(), anct[:], mobPublicExtendedAt(m, now), m.Affects[:], 0)
}
