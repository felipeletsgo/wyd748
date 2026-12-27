package game

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"wydgo/internal/model"
)

// economyCover names what tests one path that creates, removes or moves value.
// Exactly one of action and test is set.
type economyCover struct {
	function string // the product function that starts the write
	action   string // the simulation action that must settle
	test     string // the focused test, when no action exists
}

// economyOperations lists the label of every account write, every action of
// volatiles.json ("use"), every kind of quest reward and every kill batch.
var economyOperations = map[string]economyCover{
	"character creation":                  {"onCreateCharacter", "", "TestCriticalCreatedCharactersRewardsAndDisconnect"},
	"character deletion":                  {"onCharacterDeleteVerified", "", "TestDeleteCharacterCriticalPersistenceSettlement"},
	"character logout":                    {"onCharacterLogout", "", "TestCriticalActivatedWorldPostgresEndToEnd"},
	"DelayStart":                          {"onSysQuit", "", "TestCriticalSysQuitPublishesOnlyAfterPositionCommit"},
	"cargo item move":                     {"queueCargoItemSwap", "move", ""},
	"arena exit":                          {"moveOutOfArenaWithAck", "", "TestColosseumCriticalExitRevivesThroughTheCoordinator"},
	"player teleport":                     {"requestPlayerTeleport", "", "TestCriticalPlayerTeleportSettlement"},
	"staff teleport":                      {"handleTeleport", "", "TestRemoteStaffRequestHandlesOverviewPresenceKickAndTeleport"},
	"PvP death":                           {"commitPvPKillMutation", "", "TestPvPKillDoesNotTransferExperienceOrGold"},
	"quest":                               {"executeQuest", "quest", ""},
	"instance room move":                  {"moveInstanceMembersAtomic", "", "TestCriticalInstanceConsumersRestoreBeforeAdmission"},
	"instance exit":                       {"commitInstanceExit", "room reward", ""},
	"Hell Gate timed portal":              {"handleHellGatePortal", "", "TestHellGatePortalCriticalRejectionRestoresPositionAndMembership"},
	"instance quiz answer":                {"resolveItemInstanceQuiz", "", "TestInstanceQuizRetainsCutoffAnswerAfterFailedWrite"},
	"Hell Gate EXP reward":                {"grantHellGateExperience", "", "TestGrantHellGateExperienceIsAtomicAndExactlyOnce"},
	"deferred Hell Gate EXP":              {"deliverDeferredHellGateExperience", "", "TestHellGateRewardSurvivesReplacementAndSettlesOncePostgres"},
	"Uxmal reward":                        {"grantRuneRewards", "rune room", ""},
	"Big Cube answer":                     {"resolveBigCubeQuestion", "", "TestBigCubeRejectedClosureDoesNotRepeatTheAnswer"},
	"quiz reward":                         {"admitQuizReward", "quiz", ""},
	"OX round":                            {"settleOXRound", "", "TestOXCriticalRoundAtomicRewardsAndDepartures"},
	"Rune Track registration":             {"registerRuneTrack", "", "TestRuneTrackRegistrationEntryAndRollback"},
	"Rune Track entry":                    {"beginRuneTrack", "", "TestRuneTrackRegistrationEntryAndRollback"},
	"Rune Track party move":               {"moveRuneParty", "", "TestRuneTrackMazePassageMovesPartyOnInstalledTerrain"},
	"Rune Track donation":                 {"donateRuneTrackGold", "", "TestRuneTrackDonationAndRewardRollback"},
	"Rune Track boss boundary":            {"moveRuneIntruder", "", "TestRestrictRuneBossAccessMovesIntruderButKeepsLeader"},
	"Rune Track reward":                   {"deliverRuneTrackReward", "rune reward", ""},
	"Mystic Land start":                   {"handleMysticLandNPC", "mystic land", ""},
	"Mystic Land reward":                  {"claimMysticLandReward", "mystic land", ""},
	"Hell Gate store purchase":            {"queueHellStorePurchase", "hell store", ""},
	"shop sale":                           {"submitCriticalShopItem", "npc sell", ""},
	"merchant purchase":                   {"submitCriticalShopItem", "npc buy", ""},
	"honor merchant purchase":             {"commitHonorPurchase", "", "TestHonorShopChargesHonorForTheInstalledStock"},
	"Bargain sale":                        {"commitBargainSale", "", "TestBargainSaleSettlesItemGoldAndManaTogether"},
	"ghost_shop_honor":                    {"tickGhostShopHonor", "", "TestGhostShopHonorCriticalCommitAndRetry"},
	"apprentice cape":                     {"handleApprenticeCape", "", "TestApprenticeCapeExchangeSettlement"},
	"beginner blessing":                   {"handleCarbMasterNPC", "", "TestCarbMasterRollsBackWholePackageWhenSaveFails"},
	"kibita-soul":                         {"kibitaDecision", "soul", ""},
	"kingdom cape":                        {"queueKingdomCape", "", "TestKingdomCapeIdentityAcrossPaymentsPostgres"},
	"hometown binding":                    {"bindPlayerHomeCityIndex", "", "TestCriticalHomeCityPostgresMovementAndRecall"},
	"paid portal":                         {"onReqTeleport", "portal", ""},
	"Kefra hall entry":                    {"enterKefraHall", "", "TestCriticalKefraHallEntryWaitsForAtomicAcknowledgement"},
	"attribute reset":                     {"queueAbilityResetProposal", "", "TestCriticalAccountEconomySettlement"},
	"Jeffi circle creation":               {"useJeffi", "jeffi", ""},
	"Jeffi ingredient conversion":         {"useJeffi", "jeffi", ""},
	"Shaman skill reset":                  {"useShamanCircle", "", "TestOfficialCircleServicesFenceUnknownCommitOutcome"},
	"Perzen sphere exchange":              {"usePerzen", "horse normal", ""},
	"Ideal Stone composition":             {"admitIdealStoneCraft", "", "TestCriticalKingIdealStoneCraftCommitsCompleteRecipe"},
	"exchange stones":                     {"sendLoginCharacterList", "", "TestSendLoginCharacterListHandlesSwitchStoneOutcomes"},
	"Sefirot":                             {"craftSefirot", "sefirot", ""},
	"Eternal Stone":                       {"craftEternalStone", "", "TestEternalStoneConsumesEverything"},
	"Arch ascension":                      {"createArch", "", "TestCriticalArchCreationStartsNakedAfterCommitOnly"},
	"Celestial sealing":                   {"useCelestialCapsule", "seal", ""},
	"Celestial extraction":                {"extractSelectedSeal", "extract", ""},
	"equipment item use":                  {"queueCriticalIndexedUse", "", "TestCriticalAccountEconomySettlement"},
	"fairy upgrade":                       {"useFairyFlash", "", "TestFairyFlashUsesEquippedFairyAndCommitsBothSlots"},
	"premium firework":                    {"onUsePremiumFirework", "firework", ""},
	"shout":                               {"executeShout", "", "TestShoutPublishesNativeNamedChatOnlyAfterPayment"},
	"gate key":                            {"queueGateKey", "", "TestCriticalGateKeyCommitsGateAndKeyTogether"},
	"contract summon":                     {"queueContractSummon", "", "TestCriticalContractSummonCommitsOnlyAfterAcknowledgement"},
	"teleport item":                       {"admitTeleportConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"mount consumable":                    {"queueMountConsumable", "", "TestCriticalMountConsumersWaitForOwnerAcknowledgement"},
	"Mount_Master revival":                {"handleMountMasterNPC", "", "TestMountMasterRevivesDeadEquippedMountThroughNPCClick"},
	"egg incubation":                      {"submitEggIncubationHours", "", "TestCriticalEggHoursApplyOnlyAfterAcknowledgement"},
	"Coin Armor":                          {"castCoinArmor", "", "TestCriticalCoinArmorPublishesAfterAtomicCommit"},
	"stack merge":                         {"tryStackMerge", "move", ""},
	"split":                               {"onSplitItem", "split", ""},
	"delete":                              {"onDeleteItem", "delete", ""},
	"clear inventory":                     {"executeClearInventory", "clear", ""},
	"colosseum_elixir":                    {"consumeColosseumElixir", "", "TestColosseumCriticalElixirRejectionMarksUnpaid"},
	"colosseum_credit_settlement":         {"startColosseumCreditSettlement", "", "TestL5PublicColosseumLateSettlement"},
	"colosseum_credit_finalization":       {"retryColosseumFinalization", "", "TestColosseumDepartureDuringDecisionPostgres"},
	"colosseum_credit_refund":             {"retryColosseumRefund", "", "TestColosseumLateRosterReceiptRefundsCreditPostgres"},
	"credit delivery":                     {"reconcileColosseumPendingCreditsOnAdmission", "", "TestFinal3CreditPublishedRecovery"},
	"decision":                            {"decideColosseumCombat", "", "TestColosseumDepartureDuringDecisionPostgres"},
	"settlement":                          {"settleColosseumGroup", "", "TestColosseumLateRosterReceiptRefundsCreditPostgres"},
	"Silver Dragon Grewpain creation":     {"useSilverDragon", "grewpain", ""},
	"Native treasure fragment conversion": {"useOfficialCrystalService", "treasure map", ""},
	"Native crystal weapon conversion":    {"useOfficialCrystalService", "", "TestOfficialCrystalCommitsWeaponAndAffectTogetherPostgres"},
	"CP recovery":                         {"submitChaosRecovery", "", "TestCriticalChaosRecoveryRejectionDoesNotMutateOrFallback"},
	"Lindy composition":                   {"queueLindyCraft", "lindy", ""},
	"advanced composition":                {"queueAdvancedComposition", "odin", ""},
	"account save":                        {"prepareAccountSave", "", "TestCriticalEntryDisconnectAndShutdownPreserveCommittedPreparation"},
	"autosave":                            {"queueAccountAutoSave", "", "TestAutosaveRotationPersistsEveryBucketPostgres"},
	"cargo gold move":                     {"queueCargoGoldTransfer", "cargo gold", ""},
	"channel transfer":                    {"commitChannelTransfer", "", "TestChannelTransferWaitsForCommitAndReloadsDestination"},
	"character entry":                     {"continueCriticalCharacterEntry", "", "TestCriticalEntryDetachedPreparationAndFullPublication"},
	"city treasury":                       {"queueCityTreasury", "", "TestCriticalCityTreasuryDetachedCommitAndSharedFence"},
	"disconnect":                          {"finishDisconnectAfterInstances", "disconnect", ""},
	"drop":                                {"queueGroundDrop", "drop", ""},
	"pickup":                              {"queueGroundPickup", "pick up", ""},
	"equipment move":                      {"queueEquipmentSwap", "", "TestCriticalEquipmentSwapDetachedDeadlineAndMountPublication"},
	"final save":                          {"prepareAccountAndCharStateSave", "", "TestCriticalDisconnectShutdownDrainsAcceptedFinalWrite"},
	"gamble":                              {"queueValidatedGamble", "bet", ""},
	"ghost shop purchase":                 {"queueGhostShopPurchase", "shop buy", ""},
	"guild change":                        {"queueGuildAccountChange", "", "TestCriticalGuildMembershipSettlement"},
	"guild creation":                      {"queueGuildCreate", "", "TestCriticalGuildCreateDetachedCommit"},
	"guild recruitment":                   {"queueGuildJoin", "guild invite", ""},
	"instance entry":                      {"queueCriticalInstanceAccountsScoped", "room reward", ""},
	"instance reward":                     {"queueCriticalInstanceAccountsScoped", "room reward", ""},
	"player trade":                        {"queueTrade", "trade", ""},
	"premium coin":                        {"admitDonateCoin", "use", ""},
	"premium credit":                      {"applyDonateCredits", "credit", ""},
	"premium purchase":                    {"queuePremiumPurchase", "premium buy", ""},
	"skill learning":                      {"queueSkillLearning", "", "TestCriticalSkillDetachedCommitAndRepeatedRequests"},
	"timed item":                          {"queueTimedItemExpiry", "", "TestCriticalTimedItemsRetainAllAccountLocationsUntilAcknowledgement"},
	"war medal":                           {"deliverWarMedal", "", "TestCriticalWarMedalAccountAndClaimCommitTogether"},
	"kill mob death":                      {"killMobStateAt", "boss", ""},
	"kill affect kills":                   {"tickMobAffects", "", "TestCombatSummonPoisonMassDeathAcrossShards"},
	"quest reward Gold":                   {"executeQuest", "quest once", ""},
	"quest reward Exp":                    {"executeQuest", "", "TestExecuteQuestCapsGoldAndPublishesCelestialCytheraMilestone"},
	"quest reward Items":                  {"executeQuest", "training seat", ""},
	"quest reward Teleport":               {"executeQuest", "quest travel", ""},
	"quest reward Citizenship":            {"executeQuest", "citizenship", ""},
	"quest reward Refine":                 {"executeQuest", "training weapon", ""},
	"quest reward WeaponExchange":         {"executeQuest", "weapon exchange", ""},
	"quest reward Counters":               {"applyQuestRecharge", "", "TestQuestPersistsAccountAndCountersAtomicallyBeforeTeleport"},
	"use arch_crystal":                    {"queueNativeConsumable", "", "TestCriticalAccountEconomySettlement"},
	"use buff":                            {"queueSidecarConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use celestial_capsule":               {"useCelestialCapsule", "seal", ""},
	"use celestial_fury":                  {"queueCelestialConsumable", "", "TestCriticalFuryUnlockRollSettlesOnlyAfterCommit"},
	"use celestial_ideal":                 {"queueCelestialConsumable", "", "TestCriticalCelestialCreationReturnsToSelectionAfterCommit"},
	"use celestial_switch":                {"queueCelestialConsumable", "stone", ""},
	"use chaos_remission":                 {"queueBasicConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use equipment_gem":                   {"useEquipmentGem", "", "TestEquipmentGemMigratesWeaponFamilyAndPreservesUID"},
	"use face_restore":                    {"queueSidecarConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use face_transform":                  {"queueSidecarConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use firework":                        {"queueBasicConsumable", "firework", ""},
	"use gate_key":                        {"queueGateKey", "", "TestCriticalGateKeyCommitsGateAndKeyTogether"},
	"use gold":                            {"queueBasicConsumable", "use", ""},
	"use grant_counter":                   {"queueSidecarConsumable", "use", ""},
	"use grant_counter_once":              {"queueSidecarConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use grant_next_level":                {"queueItemExperience", "", "TestCriticalAccountEconomySettlement"},
	"use ground_gold":                     {"queueGroundPickup", "", "TestCriticalGroundPickupDetachedCommitAndSharedReservation"},
	"use hunting_teleport":                {"admitTeleportConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use instance_ticket":                 {"queueCriticalInstanceTicket", "", "TestCriticalInstanceEntryDetachedBatchAndSettlement"},
	"use learn_special_skill":             {"queueBasicConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use loot_box":                        {"queueItemReward", "box", ""},
	"use magical_pill":                    {"queueBasicConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use mastery_reset":                   {"queueNativeConsumable", "", "TestCriticalNativeConsumableDetachedCommit"},
	"use mount":                           {"queueMountConsumable", "", "TestCriticalMountConsumersWaitForOwnerAcknowledgement"},
	"use mount_revive":                    {"queueItemReward", "", "TestCriticalConsumableSettlementMatrix"},
	"use nightmare_ticket":                {"queueNativeConsumable", "", "TestCriticalNativeConsumableDetachedCommit"},
	"use ore_upgrade":                     {"useOreUpgrade", "", "TestAdamantiteSuccessFailureAndValidation"},
	"use quest_reward":                    {"queueItemExperience", "quest box", ""},
	"use recall":                          {"admitTeleportConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use refine":                          {"queueEquipmentConsumable", "refine", ""},
	"use refine_equipped":                 {"queueNativeConsumable", "", "TestCriticalNativeConsumableDetachedCommit"},
	"use refine_set":                      {"queueEquipmentConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use repliction":                      {"queueEquipmentConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use restore":                         {"queueBasicConsumable", "use", ""},
	"use save_position":                   {"queueBasicConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use summon_contract":                 {"queueContractSummon", "", "TestCriticalContractSummonCommitsOnlyAfterAcknowledgement"},
	"use territory_pass":                  {"admitTeleportConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use timed_access":                    {"queueSidecarConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use tint":                            {"queueEquipmentConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use untint":                          {"queueEquipmentConsumable", "", "TestCriticalConsumableSettlementMatrix"},
	"use warp_saved":                      {"admitTeleportConsumable", "", "TestCriticalConsumableSettlementMatrix"},
}

// These item actions do not change an account.
var economyInertUses = []string{"generic", "no_direct_use"}

// These actions have an activity check outside the action lists.
var economyOtherActions = []string{"move", "split", "cargo gold", "drop", "pick up", "trade", "shop buy", "guild invite",
	"quest once", "seal", "disconnect"}

func TestEconomyCoverageNamesEveryOperation(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var product, tests strings.Builder
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(file, "_test.go") {
			tests.Write(source)
		} else {
			product.Write(source)
		}
	}
	names := func(source, pattern string) map[string]bool {
		found := map[string]bool{}
		for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(source, -1) {
			found[match[1]] = true
		}
		return found
	}
	want := names(product.String(), `economy\(model\.EconomyReason\w+, "([^"]+)"\)`)
	for label := range economyReasonByOperation {
		want[label] = true
	}
	for operation := range names(product.String(), `commitKillRewardBatch\([^\n]*"([^"]+)"\)`) {
		want["kill "+operation] = true
	}
	for field := range reflect.TypeOf(model.QuestRewards{}).NumField() {
		want["quest reward "+reflect.TypeOf(model.QuestRewards{}).Field(field).Name] = true
	}
	fixtures, err := eventFixtures()
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range slices.Concat(slices.Collect(maps.Values(fixtures.volatiles.Rules)), slices.Collect(maps.Values(fixtures.volatiles.Items))) {
		if !slices.Contains(economyInertUses, rule.Action) {
			want["use "+rule.Action] = true
		}
	}
	if len(want) < 150 {
		t.Fatalf("found %d operations", len(want))
	}
	functions := names(product.String(), `(?m)^func (?:\([^)]*\) )?(\w+)\(`)
	focused := names(tests.String(), `(?m)^func (Test\w+)\(`)
	for label := range want {
		if _, listed := economyOperations[label]; !listed {
			t.Errorf("operation %q needs one simulation action or one focused test", label)
		}
	}
	for label, cover := range economyOperations {
		switch {
		case !want[label]:
			t.Errorf("operation %q is listed but the product does not have it", label)
		case !functions[cover.function]:
			t.Errorf("operation %q names the unknown function %q", label, cover.function)
		case (cover.action == "") == (cover.test == ""):
			t.Errorf("operation %q needs exactly one of an action and a test", label)
		case cover.test != "" && !focused[cover.test]:
			t.Errorf("operation %q names the unknown test %q", label, cover.test)
		case cover.action != "" && !economyRequires(cover.action):
			t.Errorf("operation %q names the action %q, which no profile requires", label, cover.action)
		}
	}
}

// economyRequires reports whether a run fails when the action does nothing.
func economyRequires(action string) bool {
	for _, actions := range []map[string]int{economyBaseActions, economyServiceActions, economyRewardActions, economyInstanceActions, economyEvolutionActions} {
		if _, required := actions[action]; required {
			return true
		}
	}
	return slices.Contains(economyOtherActions, action)
}
