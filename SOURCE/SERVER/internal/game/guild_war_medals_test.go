package game

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
)

func prepareWarMedalPlayer(w *World, p *Player) {
	p.Char.UID = fmt.Sprintf("%032x", p.ID)
	w.indexPlayerCharacter(p)
	p.X, p.Y, p.Char.X, p.Char.Y = 2500, 1870, 2500, 1870
	w.updatePlayerSpatial(p)
}

func TestWarMedalEqualChoiceEligibilityAndPendingReplay(t *testing.T) {
	for roll, expected := range []uint16{model.WarMedalGreen, model.WarMedalGold, model.WarMedalRed} {
		t.Run(fmt.Sprint(roll), func(t *testing.T) {
			w, _, a, b, _ := scheduledWarWorld(t, "2026-10-19 21:15")
			w.guilds.FindByID(1).Kingdom, w.guilds.FindByID(2).Kingdom = 7, 8
			prepareWarMedalPlayer(w, a)
			prepareWarMedalPlayer(w, b)
			w.rng = fixedRNG{value: roll}
			w.guilds.Wars.Tower = model.TowerWarState{Day: "2026-10-19", Kingdom: 7, Owner: 1, Captures: 1}
			w.addTowerMedals(w.guilds, "capture")
			w.addTowerMedals(w.guilds, "capture")
			if len(w.guilds.Wars.Medals) != 1 || w.guilds.Wars.Medals[0].Item != expected || w.guilds.Wars.Medals[0].CharacterUID != a.Char.UID {
				t.Fatal("equal roll mapping, realm eligibility or pending replay failed")
			}
			// A separate finish event is a second native reward, not a replay.
			w.addTowerMedals(w.guilds, "finish")
			if len(w.guilds.Wars.Medals) != 2 {
				t.Fatal("finish reward lost")
			}
		})
	}
}

func TestWarMedalDeliverySurvivesOfflineFullInventoryAndSaveFailure(t *testing.T) {
	w, store, a, _, clock := scheduledWarWorld(t, "2026-10-19 22:00")
	prepareWarMedalPlayer(w, a)
	claim := model.WarMedalClaim{Event: "tower/2026-10-19/finish/1", Account: a.Account.Name, CharacterUID: a.Char.UID, Item: model.WarMedalGreen}
	w.guilds.Wars.Medals = []model.WarMedalClaim{claim}
	a.InWorld = false
	if err := w.deliverWarMedal(); err != nil || store.gameSaves != 0 || len(w.guilds.Wars.Medals) != 1 {
		t.Fatal("offline claim was consumed", err)
	}
	a.InWorld = true
	for i := 0; i < model.PlayerCarrySlots; i++ {
		a.Char.Inv[i] = model.Item{Index: 400}
	}
	if err := w.deliverWarMedal(); err != nil || store.gameSaves != 0 || len(w.guilds.Wars.Medals) != 1 {
		t.Fatal("full inventory consumed claim", err)
	}
	a.Char.Inv[5] = model.Item{}
	before := accountStateSnapshot(a.Account)
	store.err = errors.New("save failed")
	if err := w.deliverWarMedal(); err == nil || !reflect.DeepEqual(before, accountStateSnapshot(a.Account)) || len(w.guilds.Wars.Medals) != 1 || a.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("failed delivery changed inventory, consumed claim or published success")
	}
	// Reload the durable pending queue; the rolled color does not change.
	w.guilds.Wars = model.GuildWarState{Medals: []model.WarMedalClaim{claim}}.Clone()
	store.err = nil
	clock.Advance(time.Second)
	if err := w.deliverWarMedal(); err != nil || len(w.guilds.Wars.Medals) != 0 || a.Char.Inv[5].Index != claim.Item || a.Char.Inv[5].UID == "" {
		t.Fatal("pending reward was not delivered with a unique item identity", err)
	}
	saves := store.gameSaves
	if err := w.deliverWarMedal(); err != nil || store.gameSaves != saves || len(store.durable.Wars.Medals) != 0 {
		t.Fatal("delivered reward replayed", err)
	}
}

func TestCriticalWarMedalAccountAndClaimCommitTogether(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		t.Run(fmt.Sprint(rejected), func(t *testing.T) {
			w, p, _, fallback, backend, queue, release := criticalTreasuryFixture(t, 0)
			prepareWarMedalPlayer(w, p)
			if rejected {
				backend.failure = criticalCertifiedRejection(t)
			}
			w.guilds.Wars.Medals = []model.WarMedalClaim{{Event: "tower/2026-10-19/capture/1", Account: p.Account.Name, CharacterUID: p.Char.UID, Item: model.WarMedalRed}}
			before, wars := accountStateSnapshot(p.Account), w.guilds.Wars.Clone()
			if err := w.deliverWarMedal(); err != nil {
				t.Fatal(err)
			}
			proposal := awaitCriticalWrite(t, backend.entered)
			if proposal.guilds == nil || len(proposal.guilds.Wars.Medals) != 0 || len(proposal.accounts) != 1 || proposal.accounts[0].Chars[p.CharSlot].Inv[0].Index != model.WarMedalRed {
				t.Fatal("claim removal and inventory addition were not one transaction")
			}
			for _, phase := range []string{"held", "completed-unacknowledged"} {
				if phase == "completed-unacknowledged" {
					release()
					awaitReadyCriticalResults(t, queue, 1)
				}
				_ = w.deliverWarMedal()
				if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || !reflect.DeepEqual(wars, w.guilds.Wars) || p.Session.QueuedPacketsForTest() != 0 || len(queue.pending) != 1 {
					t.Fatal("delivery published before actor acknowledgement or was duplicated")
				}
			}
			w.processCriticalCompletions(1)
			if fallback.gameSaves != 0 || fallback.saves != 0 {
				t.Fatal("critical delivery used synchronous fallback")
			}
			if rejected {
				if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || !reflect.DeepEqual(wars, w.guilds.Wars) || w.criticalGuildReserved() {
					t.Fatal("rejected delivery lost pending reward")
				}
			} else if p.Char.Inv[0].Index != model.WarMedalRed || len(w.guilds.Wars.Medals) != 0 || w.criticalGuildReserved() {
				t.Fatal("acknowledgement did not apply delivered reward")
			}
		})
	}
}

func TestCriticalWeeklyFameResetRetainsBidsUntilAcknowledgement(t *testing.T) {
	w, p, _, fallback, backend, queue, release := criticalTreasuryFixture(t, 0)
	w.guilds.Guilds[0].Fame = 321
	w.guilds.Wars.FameResetDay = "2026-10-18"
	w.guilds.Wars.Cities = model.CityWarState{FameBids: true, Phase: "registration", Day: "2026-10-25", Entries: []model.CityWarEntry{{Guild: 1, City: 1, Bid: 42}}}
	w.guilds.Wars.Cities.Territories[1] = model.CityTerritory{Challenger: 1, Bid: 42}
	before := w.criticalGuildSnapshot()
	local := time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC)
	if pending, err := w.tickGuildWarEconomy(local); !pending || err != nil {
		t.Fatal("reset was not queued", err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.accounts) != 0 || proposal.guilds.Guilds[0].Fame != 0 || proposal.guilds.Wars.Cities.Phase != "waiting" || proposal.guilds.Wars.Cities.Territories[1].Bid != 42 {
		t.Fatal("reset lost accepted bid or did not close registration")
	}
	if !reflect.DeepEqual(before, w.criticalGuildSnapshot()) || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("reset changed live balances before commit")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if w.guilds.Guilds[0].Fame != 0 || w.guilds.Wars.FameResetDay != "2026-10-25" || fallback.gameSaves != 0 {
		t.Fatal("reset acknowledgement failed")
	}
	w.guilds.Guilds[0].Fame = 5
	if pending, err := w.tickGuildWarEconomy(local.Add(time.Hour)); pending || err != nil || w.guilds.Guilds[0].Fame != 5 {
		t.Fatal("reset replayed in same week", err)
	}
}

func TestFameWarGoldEconomyDisabledBeforeFirstTick(t *testing.T) {
	w, _, a, _, _ := scheduledWarWorld(t, "2026-10-19 12:00")
	w.guilds.Wars.FameResetDay = ""
	w.guilds.Wars.Cities.Territories[0] = model.CityTerritory{Owner: 1, Treasury: 100}
	shop := &Mob{X: 2100, Y: 2100, Def: &model.NPCDef{Score: &model.Score{Merchant: 1}}}
	if _, _, taxed := w.cityShopTax(shop); taxed {
		t.Fatal("first-tick gap enabled gold taxation")
	}
	if w.creditCityTreasury(0, 1) == nil || w.withdrawCityTreasury(a, 0) == nil || w.guilds.Wars.Cities.Territories[0].Treasury != 100 {
		t.Fatal("fame wars still allow gold funding or collection")
	}
}

func TestCriticalTowerRoundUsesCastleRealmAfterAcknowledgement(t *testing.T) {
	w, _, _, fallback, backend, queue, release := criticalTreasuryFixture(t, 0)
	w.warConfig = model.DefaultGuildWarConfig()
	w.language = lang.Portuguese
	w.terrain = loadedFlatTerrain()
	w.npcs = []model.NPCDef{{Name: "Torre", Score: &model.Score{MaxHP: 9000}}}
	w.guilds.Guilds[0].Kingdom = 7
	w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: 2, Kingdom: 8})
	w.guilds.Wars.Castle.Owner = 1
	w.guilds.Wars.Tower = model.TowerWarState{Day: "2026-10-18", Owner: 2, Kingdom: 8, Finished: true, DefenderCaptures: 3}
	before := w.guilds.Wars.Clone()
	warning := time.Date(2026, 10, 19, 21, 0, 0, 0, time.UTC)
	if err := w.tickCriticalTowerWar(warning); err != nil {
		t.Fatal(err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	s := proposal.guilds.Wars.Tower
	if s.Owner != 0 || s.Kingdom != 7 || s.InitialKingdom != 7 || s.DefenderCaptures != 3 ||
		!s.StartsAt.Equal(warning.Add(5*time.Minute)) || !s.EndsAt.Equal(warning.Add(35*time.Minute)) {
		t.Fatal("critical start used previous tower winner or lost native divisor", s)
	}
	if !reflect.DeepEqual(before, w.guilds.Wars) {
		t.Fatal("critical calendar changed live state before acknowledgement")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !reflect.DeepEqual(s, w.guilds.Wars.Tower) || fallback.gameSaves != 0 {
		t.Fatal("critical calendar did not publish committed proposal")
	}
	for _, step := range []struct {
		at      time.Time
		notice  string
		active  bool
		started bool
		done    bool
	}{
		{at: warning, notice: w.msg("_WG_Tower_War_Starts_Within_Minutes_Enter")},
		{at: s.StartsAt, notice: w.msg("_WG_Tower_War_Started_Use_Tower_Erion", 30), active: true, started: true},
		{at: s.EndsAt, notice: w.msg("_WG_Tower_War_Over_Kingdom_Defended_No", 7), started: true, done: true},
	} {
		priorNotices := len(w.warNotices)
		if err := w.tickCriticalTowerWar(step.at); err != nil {
			t.Fatal(err)
		}
		awaitCriticalWrite(t, backend.entered)
		if len(w.warNotices) != priorNotices {
			t.Fatal("notice published before acknowledgement")
		}
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		state := w.guilds.Wars.Tower
		if (w.warTower() != nil) != step.active || state.Started != step.started || state.Finished != step.done {
			t.Fatalf("%s: wrong tower lifecycle state: %+v", step.at.Format("15:04"), state)
		}
		if len(w.warNotices) != priorNotices+1 || w.warNotices[priorNotices].text != step.notice {
			t.Fatalf("%s: missing localized notice %q, got %v", step.at.Format("15:04"), step.notice, w.warNotices[priorNotices:])
		}
	}
}

func TestCriticalTowerFinishCommitsMedalsAndFameOnce(t *testing.T) {
	w, p, _, fallback, backend, queue, release := criticalTreasuryFixture(t, 0)
	prepareWarMedalPlayer(w, p)
	w.guilds.Guilds[0].Kingdom = 8
	w.guilds.Wars.Tower = model.TowerWarState{Day: "2026-10-19", Owner: 1, Kingdom: 8, InitialKingdom: 7, Captures: 1, DefenderCaptures: 1}
	w.rng = fixedRNG{value: 1}
	before := w.criticalGuildSnapshot()
	if err := w.queueTowerWarFinish(1); err != nil {
		t.Fatal(err)
	}
	proposal := awaitCriticalWrite(t, backend.entered)
	if !proposal.guilds.Wars.Tower.Finished || proposal.guilds.Guilds[0].Fame != 100 || len(proposal.guilds.Wars.Medals) != 1 || proposal.guilds.Wars.Medals[0].Item != model.WarMedalGold {
		t.Fatal("finish marker, guild fame and medal claim were not one proposal")
	}
	if !reflect.DeepEqual(before, w.criticalGuildSnapshot()) || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("finish published unacknowledged rewards")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if !w.guilds.Wars.Tower.Finished || w.guilds.Guilds[0].Fame != 100 || len(w.guilds.Wars.Medals) != 1 || fallback.gameSaves != 0 {
		t.Fatal("finish acknowledgement failed")
	}
	// Even after delivery consumed the pending claim, finish cannot create it again.
	w.guilds.Wars.Medals = nil
	if err := w.queueTowerWarFinish(1); err != nil || len(queue.pending) != 0 || len(w.guilds.Wars.Medals) != 0 || w.guilds.Guilds[0].Fame != 100 {
		t.Fatal("settled tower replayed a consumed medal or fame", err)
	}
}

func TestTowerMedalsKeepCutoffWhenCaptureCrossesDeadline(t *testing.T) {
	w, p, _, _, backend, queue, release := criticalTreasuryFixture(t, 0)
	clock := newFakeClock(w.now())
	w.clock = clock
	w.warConfig.Enabled = true
	prepareWarMedalPlayer(w, p)
	guild := w.guilds.FindByID(1)
	guild.Kingdom = 7
	late, _ := networkedTestPlayer(2, "LateAlly", 2453, 2000)
	late.Char.GuildID, late.Char.Citizenship = guild.ID, w.channel
	guild.Members = append(guild.Members, member(late.Char.Name, late.Account.Name, model.GuildRankMember))
	w.players[late.Session], w.playersByID[late.ID] = late, late
	w.updatePlayerSpatial(late)
	p.Char.Citizenship = w.channel
	w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: 2, Name: "Defenders", Kingdom: 8})
	deadline := clock.Now().Add(time.Second)
	w.guilds.Wars.Tower = model.TowerWarState{
		Day: clock.Now().Format("2006-01-02"), StartsAt: clock.Now().Add(-time.Minute), EndsAt: deadline,
		Owner: 2, Kingdom: 8, InitialKingdom: 8, DefenderCaptures: 1, Started: true,
	}
	tower := &Mob{ID: 990, X: towerWarSpawnX, Y: towerWarSpawnY, GuildWarTower: true, GenerIndex: -1,
		Def: testNPCDef(model.Score{MaxHP: 9000})}
	w.appendMobInstance(tower)
	w.registerMobSpatial(tower)
	w.rng = fixedRNG{value: 0}
	w.killMobState(p, tower, 9000, 9000)
	capture := awaitCriticalWrite(t, backend.entered)
	if len(capture.guilds.Wars.Medals) != 1 || capture.guilds.Wars.Medals[0].Item != model.WarMedalGreen {
		t.Fatal("the pending capture lacks its separate medal")
	}
	captureClaim := capture.guilds.Wars.Medals[0]
	clock.Advance(time.Second)
	if err := w.tickTowerWar(clock.Now()); err == nil || len(w.towerDeadline.participants) != 1 ||
		w.guilds.Wars.Tower.Owner != 2 || len(w.guilds.Wars.Medals) != 0 {
		t.Fatal("the deadline did not freeze participants while capture was pending")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if w.guilds.Wars.Tower.Owner != 1 || w.guilds.Wars.Tower.Finished || w.shutdownErr != nil {
		t.Fatal("the pending capture failed to become authoritative before finish")
	}
	late.X, late.Y, p.X, p.Y = p.X, p.Y, late.X, late.Y
	w.updatePlayerSpatial(late)
	w.updatePlayerSpatial(p)
	w.rng = fixedRNG{value: 1}
	backend.failure = criticalCertifiedRejection(t)
	if err := w.tickTowerWar(clock.Now()); err != nil {
		t.Fatal(err)
	}
	firstFinish := awaitCriticalWrite(t, backend.entered)
	if len(firstFinish.guilds.Wars.Medals) != 2 || firstFinish.guilds.Wars.Medals[0] != captureClaim {
		t.Fatal("finish replaced or duplicated the capture claim")
	}
	finishClaim := firstFinish.guilds.Wars.Medals[1]
	if finishClaim.CharacterUID != p.Char.UID || finishClaim.Item != model.WarMedalGold || finishClaim.Event == captureClaim.Event {
		t.Fatalf("finish used the wrong participant, color, or event: %+v", finishClaim)
	}
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if w.guilds.Wars.Tower.Finished || len(w.guilds.Wars.Medals) != 1 || w.guilds.FindByID(1).Fame != 0 {
		t.Fatal("rejected finish published its proposal")
	}
	backend.failure = nil
	w.rng = fixedRNG{value: 2}
	if err := w.tickTowerWar(clock.Now()); err != nil {
		t.Fatal(err)
	}
	retry := awaitCriticalWrite(t, backend.entered)
	if !reflect.DeepEqual(retry.guilds.Wars.Medals, firstFinish.guilds.Wars.Medals) {
		t.Fatal("finish retry changed the frozen recipients, colors, or claim identities")
	}
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if !w.guilds.Wars.Tower.Finished || len(w.guilds.Wars.Medals) != 2 || w.guilds.FindByID(1).Fame != 100 || w.shutdownErr != nil {
		t.Fatal("finish did not settle the two claims and fame exactly once")
	}
}
