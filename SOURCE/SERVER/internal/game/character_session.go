package game

import (
	"encoding/binary"
	"log"
	"strings"
	"time"

	"wydgo/internal/account"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

// removePlayerFromWorld clears only ephemeral character state. The account
// and session stay authenticated so 0x215 can return to character selection
// without opening another TCP connection.
func (w *World) removePlayerFromWorld(p *Player, reason string) {
	if p == nil {
		return
	}
	w.detachPlayerFromItemInstances(p.ID, w.now())
	if d := w.waitingChallenge; d != nil {
		if _, seated := d.seats[p]; seated {
			w.waitingChallenge = nil
		}
	}
	w.leavePlayerChallenge(p, false)
	delete(w.noatumSeals, p)
	delete(w.noatumEvictions, p)
	// A round invitation belongs to this character lifecycle, not the TCP
	// connection: relogging into the same slot cannot revive an old token.
	if w.quiz != nil {
		delete(w.quiz.participants, p.Session)
	}
	w.unregisterPlayerSpatial(p)
	w.unindexPlayerCharacter(p)
	delete(w.playersByID, p.ID)
	w.closeGhostShop(p, reason)
	w.cancelTrade(p, reason)
	w.removePartyPlayer(p)
	// Summons belong to their owner: despawn them when the owner leaves the world
	// so they cannot follow the next player to reuse this ID.
	w.removePlayerSummons(p.ID)
	if p.InWorld {
		for _, other := range w.players {
			if other == p || !other.InWorld {
				continue
			}
			if other.InviteFrom == p.ID {
				other.cancelPartyInvite()
			}
			if other.ChallengeFrom == p.ID && other.ChallengeSession == p.Session {
				other.clearPlayerChallenge()
			}
			if other.hasVisible(p.ID) {
				other.Session.SendTransition(wire.RemoveMob(p.ID, 0))
				other.hide(p.ID)
			}
		}
	}
	p.InWorld = false
	pauseOfflineLifetimes(p.Char, w.now())
	resetCharacterRuntime(p)
}

// returnToCharacterSelectionAfterCommittedChange ends only the character
// session after a logout save or structural mutation commits. Publish the
// committed slots and Cargo before the legacy logout confirmation.
//
// This function deliberately does not save again: a later failure must not
// turn a committed evolution into a RAM-only rollback.
func (w *World) returnToCharacterSelectionAfterCommittedChange(p *Player, reason string) {
	if p == nil || p.Session == nil || p.Account == nil || !p.InWorld || p.ID == 0 {
		return
	}
	s := p.Session
	charID := p.ID
	w.removePlayerFromWorld(p, reason)
	w.flushInstanceStateIfDirty()
	if s.TrySend(wire.CharacterSelectionReturn(charID, p.Account)) {
		s.Send(wire.CNFCharacterLogout(charID))
	}
}

// resetCharacterRuntime clears all character-owned Player state while keeping
// session-owned state (Session and Account).
//
// The Player is reused across character selection: the account stays
// authenticated and the same object receives the next character. Any omitted
// field leaks to that character. This previously leaked special coins (which
// autosave then duplicated), skill cooldowns, and guild invitations.
//
// Clear new character-owned Player fields here.
// TestCharacterRuntimeIsFullyReset catches omissions.
func resetCharacterRuntime(p *Player) {
	if p == nil {
		return
	}
	p.criticalLifecycle = nil
	p.Char = nil
	p.CharSlot = -1
	p.guardTimers = [2]time.Time{}
	p.ID = 0
	p.TabText, p.StatusMessage, p.TabColor = "", "", 0
	p.X, p.Y = 0, 0
	p.AirMoveActive = false
	p.AirMoveRoute = 0
	p.AirMoveStartedAt = time.Time{}
	p.AirMoveSourceX, p.AirMoveSourceY = 0, 0
	p.Visible = nil
	p.sceneRepairs = nil
	p.sceneIncomplete, p.sceneFollowups = false, 0
	p.groundSceneSpace = ""
	// The next EnterWorld sends the current weather again.
	p.SentWeather = 0
	p.PremiumNPC, p.PremiumVersion = 0, 0

	// Open NPC/window context.
	p.ShopNPC = 0
	p.shopGeneration, p.shopQuote, p.sealSelection = 0, nil, sealSelection{}
	p.ShopTax = 0
	p.CraftNPC = 0
	p.CargoNPC = 0
	clearCityWarContext(p)
	p.BrowsingGhostShopID, p.browseSerial = 0, 0
	p.GhostShop = nil
	p.Trade = nil

	// Party and guild invitations belong to the character, not the account.
	p.Party = nil
	p.InviteFrom = 0
	p.InviteUntil = time.Time{}
	p.clearPlayerChallenge()
	p.clearGuildInvitation()
	p.NextGuildInvite = time.Time{}

	// Combat.
	p.CombatTargetID = 0
	p.LastAttackerID = 0
	p.LastAttackAt = time.Time{}
	p.LastAttackTick = 0
	p.LastSkillAt = time.Time{}
	p.LastSkillTicks = nil
	p.AttackProgress = 0
	p.DeadAt = time.Time{}
	p.PKMode = false
	p.GuildDisable = false

	// Cooldowns and timers.
	p.SkillReady = nil
	p.PotionReadyAt = time.Time{}
	p.LastPremiumFirework = time.Time{}
	p.LastCraft = time.Time{}
	p.LastDropList = time.Time{}
	p.lastPartyManagerID = 0
	p.lastGuildBoardID, p.nextGuildBoard, p.guildBoardRead = 0, time.Time{}, nil
	p.nextPartyManager = time.Time{}
	p.nextPartyPassword = time.Time{}
	p.NextRegen = time.Time{}
	p.NextCPRecovery = time.Time{}
	p.NextMountTick = time.Time{}
	p.EggIncubationUID = ""
	p.NextEggIncubationTick = time.Time{}
	p.NextKingdomTeleport = time.Time{}
	p.QuestZoneEntry, p.QuestZoneTimer, p.AreaTimerDeadline = "", false, time.Time{}
	p.questZoneResetArea, p.questZoneRecallAfter = nil, time.Time{}

	// Movement published to observers.
	p.MovePublished = false
	p.MovePublishedStartX = 0
	p.MovePublishedStartY = 0
	p.MovePublishedTargetX = 0
	p.MovePublishedTargetY = 0
	p.MovePublishedRoute = [maxMovementRouteBytes]byte{}
	p.MoveAuthorityRoute = nil
	p.MoveAuthorityStep = 0
	p.MoveAuthorityCatchupSteps = 0
	p.MoveAuthorityX = 0
	p.MoveAuthorityY = 0
	p.MoveAuthorityStartedAt = time.Time{}
	p.MoveAuthorityStepInterval = 0

	// Special coins live in character-owned charstate.
	p.SpecialCoins = nil
	p.clientIntegrityPending = nil
}

// onCharacterLogout handles 0x215. The current client installs 0x10A before
// returning to selection. Legacy clients can still return on 0x116.
func (w *World) onCharacterLogout(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || !p.InWorld || p.Char == nil || p.Account == nil || p.ID == 0 || len(pkt) != 12 || w.remoteTransfers[s] != nil {
		return
	}
	name := p.Char.Name
	notifySaveFailure := func() {
		if !s.IsClosed() {
			s.Send(wire.MessagePanel(w.msg("_WG_Character_Could_Not_Saved_Try_Again")))
		}
	}
	finishLogout := func() {
		if w.players[s] != p || !p.InWorld {
			return
		}
		w.returnToCharacterSelectionAfterCommittedChange(p, "return to character selection")
		log.Printf("[#%d] CHARACTER-LOGOUT %q -> selection", s.ID, name)
	}
	if w.criticalWrites != nil {
		// The account and character state commit before the session leaves
		// the world; packets arriving meanwhile wait behind the reservation.
		err := w.queueCriticalLiveMutation("character logout", criticalPreimages(p), finishLogout,
			criticalLiveMutationOptions{sidecar: true, leavesWorld: true, reject: notifySaveFailure})
		if err != nil {
			log.Printf("[#%d] character logout admission rejected for %q: %v", s.ID, name, err)
			notifySaveFailure()
		}
		return
	}
	// Publish selection only after account and charstate commit
	// together. Continuing after a failed save would lose buffs/counters on
	// relog and falsely tell the client that the transition completed.
	if err := w.saveAccountAndCharStateResult(p); err != nil {
		log.Printf("[#%d] failed to save %q during character logout: %v", s.ID, name, err)
		notifySaveFailure()
		return
	}
	finishLogout()
}

// onCharacterTransferUnavailable ends the 7.48 client's wait without changing
// the account, names, or slots. This World has no coordinator/persistence for
// the "Integrated server" destination; claiming local success would lose data.
// Result=4 only shows "Unknown error.", so a message panel follows it to tell
// the player the service is unavailable (the panel shows the last message).
func (w *World) onCharacterTransferUnavailable(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Account == nil || p.InWorld || len(pkt) != 52 ||
		binary.LittleEndian.Uint32(pkt[12:16]) != 0 {
		return
	}
	slot := int32(binary.LittleEndian.Uint32(pkt[16:20]))
	if slot < 0 || slot >= 4 {
		return
	}
	s.Send(wire.CharacterTransferUnavailable(slot))
	s.Send(wire.MessagePanel(w.tr(characterTransferUnavailableMessage)))
}

const characterTransferUnavailableMessage = "Character transfer is not available on this server."

type characterDeleteRequest struct {
	account *model.Account
	slot    int
	name    string
	uid     string
	hash    string
}

// onDeleteCharacter revalidates the password because 0x211 is destructive.
// The client sends Slot@12, MobName@16, and Password@32 (44 bytes).
func (w *World) onDeleteCharacter(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || p.Account == nil || p.InWorld || p.entryRead != nil || s.IsClosed() ||
		p.PersistencePoisoned || w.shuttingDown || len(pkt) != 44 {
		return
	}
	slot := int(int32(binary.LittleEndian.Uint32(pkt[12:16])))
	name, password := cstr(pkt[16:32]), cstr(pkt[32:44])
	if slot < 0 || slot >= len(p.Account.Chars) || slot >= maxCharactersPerAccount || p.Account.Chars[slot].Name == "" ||
		!strings.EqualFold(name, p.Account.Chars[slot].Name) || p.Account.PasswordHash == "" {
		s.Send(wire.MessagePanel(w.msg("_WG_Character_Could_Not_Deleted")))
		return
	}
	if w.accountSessions[accountSessionKey(p.Account.Name)] != s {
		return
	}
	if p.deleteRequest != nil || w.criticalPlayerReserved(p) {
		s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
		return
	}
	slots := w.authSlots
	select {
	case slots <- struct{}{}:
	default:
		s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
		return
	}
	ch := &p.Account.Chars[slot]
	request := &characterDeleteRequest{
		account: p.Account, slot: slot, name: ch.Name, uid: ch.UID, hash: p.Account.PasswordHash,
	}
	p.deleteRequest = request
	gate := &authHashGate{slots: w.hashSlots, session: s}
	go func() {
		defer func() { <-slots }()
		if s.IsClosed() {
			return
		}
		busy := !gate.Acquire()
		verified := false
		if !busy {
			ok, err := account.VerifyPassword(request.hash, password)
			verified = err == nil && ok
			gate.Release()
		}
		result := command{s: s, queuedAt: time.Now(), apply: func() {
			w.onCharacterDeleteVerified(s, p, request, verified, busy)
		}}
		select {
		case w.commands <- result:
		case <-s.Done():
		}
	}()
}

func (w *World) onCharacterDeleteVerified(s *net.Session, p *Player, request *characterDeleteRequest, verified, busy bool) {
	if w.players[s] != p || p.deleteRequest != request {
		return
	}
	p.deleteRequest = nil
	if s.IsClosed() || p.InWorld || p.entryRead != nil || p.PersistencePoisoned || w.shuttingDown ||
		p.Account != request.account || w.accountSessions[accountSessionKey(p.Account.Name)] != s {
		return
	}
	slot, name := request.slot, request.name
	if busy || w.criticalPlayerReserved(p) || p.Account.PasswordHash != request.hash ||
		slot >= len(p.Account.Chars) || p.Account.Chars[slot].UID != request.uid || p.Account.Chars[slot].Name != name {
		s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
		return
	}
	if !verified {
		log.Printf("[#%d] deletion denied for %q: invalid password", s.ID, name)
		s.Send(wire.MessagePanel(w.msg("_NN_Wrong_Password")))
		return
	}
	previous := p.Account.Chars[slot]
	if w.characterHoldsGuildMembership(p.Account, slot, &previous) {
		s.Send(wire.MessagePanel(w.msg("_WG_Leave_Guild_Before_Deleting")))
		return
	}
	retirement, err := w.planHellGateClaimRetirement(previous.UID)
	if err != nil {
		log.Printf("[#%d] character deletion %q Hell Gate retirement deferred: %v", s.ID, name, err)
		s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
		return
	}
	releasesName := !accountUsesNameExcludingSlot(p.Account, slot, previous.Name)
	if w.criticalWrites != nil {
		var nameClaim *criticalNameClaim
		if releasesName {
			claim, claimed := w.claimCharacterName(previous.Name)
			if !claimed {
				s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
				return
			}
			nameClaim = &criticalNameClaim{claim: claim, release: true}
		}
		images := criticalPreimages(p)
		p.Account.Chars[slot] = model.Char{}
		options := criticalLiveMutationOptions{
			instances: retirement,
			nameClaim: nameClaim,
			reject: func() {
				if !s.IsClosed() {
					s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
				}
			},
		}
		if previous.UID != "" {
			// Delete the sidecar in the same transaction as the cleared slot.
			options.character = &criticalCharacterState{uid: previous.UID}
		}
		err := w.queueCriticalLiveMutation("character deletion", images, func() {
			if !s.IsClosed() {
				s.Send(selectionUpdatePacket(s, wire.OpCNFDeleteCharacter, uint16(s.ID), p))
			}
			log.Printf("[#%d] character deleted: %q slot=%d", s.ID, name, slot)
		}, options)
		if err != nil {
			log.Printf("[#%d] character deletion %q admission rejected: %v", s.ID, name, err)
			s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
		}
		return
	}
	p.Account.Chars[slot] = model.Char{}
	if retirement != nil {
		if err := w.commitSyncCharacterDeletionWithInstances(p.Account, previous.UID, retirement); err != nil {
			p.Account.Chars[slot] = previous
			log.Printf("[#%d] failed to delete character %q and Hell Gate claims: %v", s.ID, name, err)
			s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
			return
		}
	} else {
		if err := w.saveAccount(p.Account); err != nil {
			p.Account.Chars[slot] = previous
			log.Printf("[#%d] failed to delete character %q: %v", s.ID, name, err)
			s.Send(wire.MessagePanel(w.msg("_WG_Deletion_Could_Not_Saved")))
			return
		}
		// PostgreSQL removes this through ON DELETE CASCADE; the JSON adapter needs
		// explicit cleanup. Failure here cannot undo the committed deletion: the
		// sidecar is derived and another character will never reuse the UID.
		if stateStore, ok := w.store.(charStateStore); ok && previous.UID != "" {
			if err := stateStore.SaveCharState(previous.UID, nil); err != nil {
				log.Printf("[#%d] failed to clear deleted character %q charstate: %v",
					s.ID, name, err)
			}
		}
	}
	// Release the name only when no character still uses it. The slot was
	// cleared above, so accountUsesName sees only the remaining characters.
	if !w.transactionalCharacterNames() && w.charNames != nil && !accountUsesName(p.Account, previous.Name) {
		delete(w.charNames, normalizeCharacterNameKey(previous.Name))
	}
	// Deletion replaces all four selection slots because source and stock
	// clients keep different STRUCT_SELCHAR sizes.
	s.Send(selectionUpdatePacket(s, wire.OpCNFDeleteCharacter, uint16(s.ID), p))
	log.Printf("[#%d] character deleted: %q slot=%d", s.ID, name, slot)
}

// accountUsesName reports whether this account still has a character named so.
//
// Arch inherits the Mortal's name (as in the native client), so one name can
// belong to two characters. This is the only permitted duplicate: normal
// creation (0x20F) requires a globally unique name.
//
// Without this check, deleting either twin would release the shared name
// while the other remained, allowing another account to violate uniqueness.
func accountUsesName(acc *model.Account, name string) bool {
	return accountUsesNameExcludingSlot(acc, -1, name)
}

func accountUsesNameExcludingSlot(acc *model.Account, excludedSlot int, name string) bool {
	if acc == nil || name == "" {
		return false
	}
	for i := range acc.Chars {
		if i != excludedSlot && strings.EqualFold(acc.Chars[i].Name, name) {
			return true
		}
	}
	return false
}

// onREQMobByID recovers an entity referenced by Action but not yet created
// locally. Only entities in view are returned, preventing a global map query.
func (w *World) onREQMobByID(s *net.Session, pkt []byte) {
	p := w.players[s]
	if p == nil || !p.InWorld || len(pkt) != 16 {
		return
	}
	id := binary.LittleEndian.Uint16(pkt[12:14])
	if id == 0 || id == p.ID {
		return
	}
	if m := w.mobByID(id); m != nil && w.mobVisibleToPlayer(p, m) &&
		inView(p.X, p.Y, m.X, m.Y) {
		p.requestSceneRepair(id)
		w.showMob(p, m)
		return
	}
	if target := w.playerByID(id); target != nil && target.InWorld && target.Char != nil &&
		w.playersShareGameplaySpace(p, target) && inView(p.X, p.Y, target.X, target.Y) {
		p.requestSceneRepair(id)
		w.showPlayerTo(p, target)
		return
	}
	if shop := w.ghostShops[id]; shop != nil && inView(p.X, p.Y, shop.X, shop.Y) {
		p.requestSceneRepair(id)
		w.publishGhostShop(p, shop, true)
	}
}

// isPlayerEmoteMotion limits C->S intent to the 7.48 keyboard/click values.
// Effect motions remain server-owned.
func isPlayerEmoteMotion(motion uint16) bool {
	return motion == 13 || (motion >= 15 && motion <= 25) || motion == 27
}

// onMotion echoes the authoritative player ID to release the sender's pending
// emote and publishes it to observers. A dead character cannot request one.
// Client Parm and Direction cannot forge fireworks, level-ups, death, or
// other server-owned effects.
func (w *World) onMotion(s *net.Session, pkt []byte) {
	if len(pkt) != 20 {
		w.noticeProtocol(s, wire.OpMotion, "unexpected size")
		return
	}
	p := w.players[s]
	if p == nil || p.Char == nil || !p.InWorld || playerCurHP(p.Char) == 0 {
		return
	}
	motion := binary.LittleEndian.Uint16(pkt[12:14])
	parm := binary.LittleEndian.Uint16(pkt[14:16])
	if parm != 0 || !isPlayerEmoteMotion(motion) {
		return
	}
	w.sendToPlayerView(p, func() []byte { return wire.Motion(p.ID, motion, 0) })
}

// 0x2BC is opaque telemetry: recognize its size without inventing
// authoritative state that the protocol has not yet defined.
func (w *World) onClientUnknown2BC(s *net.Session, pkt []byte) {
	if len(pkt) != 108 {
		w.noticeProtocol(s, wire.OpClientUnknown2BC, "unexpected size")
	}
}

func (w *World) noticeProtocol(s *net.Session, opcode uint16, detail string) {
	if s == nil {
		return
	}
	key := uint16(s.ID)<<4 ^ opcode
	now := w.now()
	if last := w.lastProtocolNotice[key]; !last.IsZero() && now.Sub(last) < time.Minute {
		return
	}
	w.lastProtocolNotice[key] = now
	log.Printf("[#%d] protocol 0x%X ignored: %s", s.ID, opcode, detail)
}
