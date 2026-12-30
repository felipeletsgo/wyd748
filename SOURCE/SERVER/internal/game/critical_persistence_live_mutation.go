package game

import (
	"errors"
	"log"
	"maps"
	"reflect"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// commitPlayerMutation finishes a legacy single-player mutation whose
// pre-images were captured before any change. Without a coordinator it saves
// inline and restores the pre-images on failure; with one it queues the
// detached write and publishes only after acknowledgement. It returns false
// when nothing was committed or admitted; the failure was then reported.
func (w *World) commitPlayerMutation(p *Player, images []criticalPreimage, operation, failure string,
	sidecar bool, publish func()) bool {
	return w.commitPlayerMutationWith(p, images, operation, failure, criticalLiveMutationOptions{sidecar: sidecar}, publish)
}

func (w *World) commitPlayerMutationWith(p *Player, images []criticalPreimage, operation, failure string,
	options criticalLiveMutationOptions, publish func()) bool {
	failed := func() {
		if p.Session != nil && !p.Session.IsClosed() {
			p.Session.Send(wire.MessagePanel(w.trFor(p, failure)))
			w.resendInventory(p)
		}
	}
	options.reject = failed
	if err := w.queueCriticalLiveMutation(operation, images, publish, options); err != nil {
		log.Printf("[#%d] %s admission rejected: %v", p.ID, operation, err)
		failed()
		return false
	}
	return true
}

// criticalPreimage is the state of one participant before a legacy producer
// mutated it. Producers capture it first, run their unchanged domain code on
// live state, then hand both images to queueCriticalLiveMutation.
type criticalPreimage struct {
	player  *Player
	account *model.Account
	coins   map[string]uint32
}

func criticalPreimages(players ...*Player) []criticalPreimage {
	images := make([]criticalPreimage, 0, len(players))
	seen := make(map[*model.Account]bool, len(players))
	for _, p := range players {
		if p == nil || p.Account == nil || seen[p.Account] {
			continue
		}
		seen[p.Account] = true
		images = append(images, criticalPreimage{player: p, account: accountStateSnapshot(p.Account), coins: maps.Clone(p.SpecialCoins)})
	}
	return images
}

// installAccountInPlace copies source into live without replacing the Chars
// backing array: Player.Char points into it and must stay valid.
func installAccountInPlace(live, source *model.Account) bool {
	if live == nil || source == nil || len(live.Chars) != len(source.Chars) {
		return false
	}
	chars := live.Chars
	*live = *source
	live.Chars = chars
	for i := range source.Chars {
		live.Chars[i] = cloneCharacterState(&source.Chars[i])
	}
	live.CelestialCapsules = make([]model.CelestialCapsule, len(source.CelestialCapsules))
	for i := range source.CelestialCapsules {
		live.CelestialCapsules[i] = source.CelestialCapsules[i]
		live.CelestialCapsules[i].Character = cloneCharacterState(&source.CelestialCapsules[i].Character)
	}
	return true
}

// criticalLiveMutationOptions selects optional parts of the atomic write.
type criticalLiveMutationOptions struct {
	// sidecar persists the first participant's character state (affects and
	// special coins) in the same transaction as the accounts.
	sidecar bool
	// character overrides the sidecar with an explicit state; a nil state
	// deletes that UID's sidecar in the same transaction (character deletion).
	character *criticalCharacterState
	// instances retires exact-UID Hell Gate claims in the same transaction.
	instances *hellGateClaimRetirement
	// leavesWorld reserves the rooms of the first participant. publish removes
	// that player from them, and another write must not own a room then.
	leavesWorld bool
	// nameClaim holds a temporary in-flight character-name claim until the
	// durable outcome is conclusive, including verified quarantine recovery.
	nameClaim *characterNameClaim
	// removeActiveCharacter installs an empty selected slot after acknowledgement.
	// The retained character identity must survive both lifecycle checks.
	removeActiveCharacter bool
	// check runs at completion before installation; it validates retained
	// non-account context such as world objects the producer depends on.
	check func() error
	// reject settles non-account side effects after a certified rejection.
	reject func()
	// rejectErr receives the certified store error when a producer needs to
	// distinguish conflict reasons (e.g. a transactional name conflict).
	rejectErr func(error)
}

var errCriticalLiveMutationIdentity = errors.New("critical persistence: live mutation lost its participant identity")

func accountCarryOrGoldChanged(before, after *model.Account) bool {
	if before == nil || after == nil || len(before.Chars) != len(after.Chars) {
		return false
	}
	for i := range before.Chars {
		if before.Chars[i].Inv != after.Chars[i].Inv || before.Chars[i].Gold != after.Chars[i].Gold {
			return true
		}
	}
	return false
}

// queueCriticalLiveMutation persists a mutation that a producer already
// applied to live state. The mutated accounts become the detached proposal,
// live state is restored to the pre-images and stays reserved, and only a
// successful identity-checked commit installs the proposal and runs publish.
// Admission failure leaves live state restored and returns the error; the
// producer then reports the failure.
func (w *World) queueCriticalLiveMutation(operation string, images []criticalPreimage,
	publish func(), options criticalLiveMutationOptions) error {
	// The claim is idempotent: a second release of the same claim does nothing.
	releaseName := func() { w.releaseCharacterNameClaim(options.nameClaim) }
	admitted := false
	defer func() {
		if !admitted {
			releaseName()
		}
	}()
	if len(images) == 0 {
		return errCriticalLiveMutationIdentity
	}
	for _, image := range images {
		if conflict := w.criticalTradeConflict(image.player); conflict != noConflict {
			w.restoreCriticalPreimages(images)
			return conflict.busy()
		}
	}
	participants := make([]*Player, len(images))
	proposals := make([]*model.Account, len(images))
	proposedCoins := make([]map[string]uint32, len(images))
	cancelParticipantTrade := make([]bool, len(images))
	for i, image := range images {
		participants[i] = image.player
		proposals[i] = accountStateSnapshot(image.player.Account)
		proposedCoins[i] = maps.Clone(image.player.SpecialCoins)
		cancelParticipantTrade[i] = accountCarryOrGoldChanged(image.account, proposals[i])
	}
	sidecar := options.character
	if sidecar == nil && options.sidecar {
		owner := images[0].player
		if owner.Char == nil || owner.Char.UID == "" {
			w.restoreCriticalPreimages(images)
			return errCriticalLiveMutationIdentity
		}
		sidecar = &criticalCharacterState{uid: owner.Char.UID, state: buildCharState(owner, w.now())}
	}
	w.restoreCriticalPreimages(images)
	if options.removeActiveCharacter {
		owner := participants[0]
		slot := owner.CharSlot
		if len(participants) != 1 || owner.Char == nil || owner.Char.UID == "" ||
			options.character == nil || options.character.uid != owner.Char.UID || options.character.state != nil ||
			slot < 0 || slot >= len(proposals[0].Chars) || !reflect.DeepEqual(proposals[0].Chars[slot], model.Char{}) {
			return errCriticalLiveMutationIdentity
		}
	}
	before := make([]*model.Account, len(images))
	for i, image := range images {
		before[i] = accountStateSnapshot(image.player.Account)
	}
	check := func() error {
		for i, image := range images {
			if !reflect.DeepEqual(accountStateSnapshot(image.player.Account), before[i]) ||
				!maps.Equal(image.player.SpecialCoins, image.coins) {
				return errCriticalLiveMutationIdentity
			}
		}
		if options.instances != nil {
			if err := options.instances.check(); err != nil {
				return err
			}
		}
		if options.check != nil {
			return options.check()
		}
		return nil
	}
	install := func() error {
		for i, image := range images {
			if !installAccountInPlace(image.player.Account, proposals[i]) {
				return errCriticalLiveMutationIdentity
			}
			image.player.SpecialCoins = maps.Clone(proposedCoins[i])
		}
		if options.instances != nil {
			options.instances.install()
		}
		return nil
	}
	write := criticalWrite{accounts: proposals, character: sidecar, economy: economyOf(operation)}
	if options.instances != nil {
		write.instances = options.instances.snapshot(w)
		write.instanceKeys = options.instances.keys
	} else if options.leavesWorld {
		write.instanceKeys, write.leavesRooms = w.memberRoomKeys(participants[0].ID), true
	}
	id, err := w.submitCriticalWriteWithRejection(write, participants, false,
		func(criticalPersistenceResult) error {
			if err := check(); err != nil || options.removeActiveCharacter {
				if err == nil {
					releaseName()
				}
				return err
			}
			if err := install(); err != nil {
				return err
			}
			releaseName()
			return nil
		}, func(criticalPersistenceResult) error {
			if options.removeActiveCharacter {
				if err := install(); err != nil {
					return err
				}
			}
			for i, participant := range participants {
				if cancelParticipantTrade[i] {
					w.closeTradeContext(participant, operation)
				}
			}
			if publish != nil {
				publish()
			}
			return nil
		}, func(result criticalPersistenceResult) error {
			if err := check(); err != nil {
				return err
			}
			releaseName()
			if options.rejectErr != nil {
				options.rejectErr(result.err)
			} else if options.reject != nil {
				options.reject()
			}
			log.Printf("%s persistence rejected: %v", operation, result.err)
			return nil
		})
	if err != nil {
		return err
	}
	admitted = true
	if options.nameClaim != nil && w.criticalWrites != nil {
		if continuation := w.criticalWrites.continuations[id]; continuation != nil {
			continuation.releaseQuarantine = func(string) {
				releaseName()
			}
		}
	}
	return nil
}

func (w *World) restoreCriticalPreimages(images []criticalPreimage) {
	for i := len(images) - 1; i >= 0; i-- {
		installAccountInPlace(images[i].player.Account, images[i].account)
		images[i].player.SpecialCoins = maps.Clone(images[i].coins)
	}
}
