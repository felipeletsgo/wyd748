package game

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// economySimulated lists the packets that the simulation sends.
var economySimulated = []string{
	"OpAutoTrade", "OpCelestialDecision", "OpCombineAgatha", "OpCombineAlquimia", "OpCombineAylin", "OpCombineCompositor",
	"OpCombineEhre", "OpCombineLindy", "OpCombineOdin", "OpCombineTiny", "OpDeleteItem", "OpDeposit", "OpDoJackpotBet", "OpDropItem",
	"OpGetItem", "OpHellStoreBuy", "OpGuildInvitation", "OpKibitaConfirm", "OpMerchantBuyV1", "OpMerchantRequestV1", "OpMessageWhisper", "OpPremiumBuy", "OpQuizAnswer",
	"OpQuotedSellItem", "OpReqBuyAutoTrade", "OpReqTeleport", "OpReqTradeList", "OpSealExtractV1", "OpSealSelectionV1", "OpSplitItem", "OpSwapItem", "OpTradeDecision", "OpUseItem", "OpUseNPC", "OpUsePremiumFirework", "OpWithdraw",
}

// economyExcluded gives the reason why the simulation does not send a packet.
// OpMessageWhisper sends the clear command; the guild commands move no value.
var economyExcluded = map[string]string{
	"OpAttackOne":   "the hunt action enters at killMobState, after the damage",
	"OpAttackMulti": "the hunt action enters at killMobState, after the damage",
	"OpAttackTwo":   "the hunt action enters at killMobState, after the damage",

	"OpCharacterTransfer": "the server answers that the transfer is unavailable",
	"OpCreateCharacter":   "gives fixed equipment; TestNewCharacterResaleDoesNotGrow records its value",
	"OpDeclareServerWar":  "the server answers that the letter is unavailable and keeps it",
	"OpDeleteCharacter":   "only removes value; focused tests in character_name_test.go",

	"OpAction": "movement", "OpActionStop": "movement", "OpAirMove": "movement", "OpIllusion": "movement",
	"OpMoveStop": "movement", "OpMotion": "movement", "OpRestart": "revival", "OpChangeCity": "home city",
	"OpApplyBonus": "status and skill points", "OpFormBarV1": "skill bar", "OpUpdateItem": "gate and door state",
	"OpCapsuleInfo": "read only", "OpDropListQuery": "read only", "OpREQMobByID": "read only",
	"OpReqShopList": "alias of OpUseNPC", "OpShopControl": "opens the personal shop grid",
	"OpChallenge": "city war registration", "OpChallengeConfirm": "city war registration",
	"OpChallengeDecision": "duel", "OpPlayerChallenge": "duel", "OpPKMode": "combat mode",
	"OpGuildBoardRequest": "guild membership",
	"OpGuildAlly":         "guild relation", "OpGuildDeprivate": "guild membership", "OpGuildWar": "guild relation",
	"OpRecruitFee": "guild membership setting", "OpInviteGuild": "guild membership setting", "OpRefuseServerWar": "guild relation",
	"OpPartyAccept": "party", "OpPartyManagerRequest": "party", "OpPartyRemove": "party", "OpPartyRequest": "party",
	"OpCharacterLogin": "session; the simulation enters the world directly", "OpCharacterLogout": "session",
	"OpConnectAccount": "session", "OpSysQuit": "session", "OpPing": "session", "OpClientIntegrityResponse": "session",
	"OpMessageChat": "chat", "OpStoreGoldRequest": "read only", "OpUpdateScore": "discarded",
	"OpClientUnknown2BC": "discarded", "OpCombineExtracao": "discarded",
	"OpBuyLotteryTicket": "answers that the lottery is not available",
}

// TestEconomyCoverageNamesEveryPacket makes a new packet name its simulation
// action or the reason for its absence.
func TestEconomyCoverageNamesEveryPacket(t *testing.T) {
	source, err := os.ReadFile("world.go")
	if err != nil {
		t.Fatal(err)
	}
	labels := regexp.MustCompile(`(?m)^\s*case (wire\.Op[^:]+):`).FindAllStringSubmatch(string(source), -1)
	seen := map[string]bool{}
	for _, label := range labels {
		for _, name := range strings.Split(label[1], ",") {
			seen[strings.TrimPrefix(strings.TrimSpace(name), "wire.")] = true
		}
	}
	if len(seen) < 60 {
		t.Fatalf("read %d packets from world.go", len(seen))
	}
	for name := range seen {
		simulated, reason := slices.Contains(economySimulated, name), economyExcluded[name]
		if simulated == (reason != "") {
			t.Errorf("packet %s needs one simulation action or one reason for exclusion", name)
		}
	}
	for _, name := range economySimulated {
		if !seen[name] {
			t.Errorf("packet %s is simulated but world.go does not handle it", name)
		}
	}
	for name := range economyExcluded {
		if !seen[name] {
			t.Errorf("packet %s is excluded but world.go does not handle it", name)
		}
	}
}

// The nightly job runs one profile in each matrix entry. A profile that is
// absent from the matrix would never receive new seeds.
func TestEconomyNightlyRunsEveryProfile(t *testing.T) {
	workflow, err := os.ReadFile("../../../../.github/workflows/economy-simulation.yml")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?m)^\s+profile: \[(.*)\]\r?$`).FindSubmatch(workflow)
	if list == nil {
		t.Fatal("the nightly job has no profile matrix")
	}
	var nightly []string
	for _, name := range strings.Split(string(list[1]), ",") {
		nightly = append(nightly, strings.Trim(name, ` "`))
	}
	files, err := filepath.Glob("economy_*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var profiles []string
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range regexp.MustCompile(`(?m)^func TestEconomy(\w*)Simulation\(`).FindAllSubmatch(source, -1) {
			profiles = append(profiles, string(match[1]))
		}
	}
	slices.Sort(nightly)
	slices.Sort(profiles)
	if len(profiles) == 0 || !slices.Equal(nightly, profiles) {
		t.Fatalf("nightly profiles %q, test profiles %q", nightly, profiles)
	}
}
