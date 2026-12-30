package game

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"

	"wydgo/internal/wire"
)

// TestWorldDispatchRoutesEveryGameplayOpcode e um contrato do roteador, nao um
// substituto para os testes dos handlers. Cada opcode conhecido atravessa
// framing, fase e switch usando um mundo isolado; qualquer panic, rota removida
// ou tamanho autoritativo divergente quebra indicando o opcode exato.
func TestWorldDispatchRoutesEveryGameplayOpcode(t *testing.T) {
	tests := []struct {
		opcode uint16
		size   int
	}{
		{wire.OpConnectAccount, wire.AccountLoginSize}, {wire.OpClientIntegrityResponse, wire.ClientIntegrityPacketSize},
		{wire.OpCreateCharacter, 36}, {wire.OpDeleteCharacter, 44}, {wire.OpCharacterLogin, 36}, {wire.OpCharacterTransfer, 52},
		{wire.OpQuizAnswer, wire.QuizAnswerSize}, {wire.OpPremiumBuy, wire.PremiumBuySize}, {wire.OpShopControl, 24},
		{wire.OpDeclareServerWar, serverWarLetterPacketSize}, {wire.OpRefuseServerWar, serverWarLetterPacketSize},
		{wire.OpBuyLotteryTicket, lotteryTicketPacketSize}, {wire.OpHellStoreBuy, hellStorePacketSize}, {wire.OpStoreGoldRequest, storeGoldRequestPacketSize},
		{wire.OpCelestialDecision, wire.CelestialDecisionSize}, {wire.OpCapsuleInfo, 16}, {wire.OpKibitaConfirm, wire.KibitaConfirmSize}, {wire.OpRecruitFee, 24},
		{wire.OpGuildInvitation, 24}, {wire.OpChallengeDecision, 32},
		{wire.OpCharacterLogout, 12},
		{wire.OpDropListQuery, wire.DropListQuerySize},
		{wire.OpPartyManagerRequest, wire.PartyManagerReqSize},
		{wire.OpGuildBoardRequest, wire.GuildBoardReqSize},
		{wire.OpSwapItem, 20},
		{wire.OpDeposit, 16},
		{wire.OpWithdraw, 16},
		{wire.OpUseItem, 36},
		{wire.OpUsePremiumFirework, premiumFireworkUsePacketSize},
		{wire.OpUseNPC, 20},
		{wire.OpReqShopList, 16},
		{wire.OpMerchantBuyV1, 40}, {wire.OpMerchantRequestV1, 20}, {wire.OpSealSelectionV1, 28}, {wire.OpSealExtractV1, 60},
		{wire.OpDoJackpotBet, 20},
		{wire.OpQuotedSellItem, 32},
		{wire.OpApplyBonus, applyBonusPacketSize},
		{wire.OpPartyRequest, 44},
		{wire.OpPartyAccept, 32},
		{wire.OpPartyRemove, 16},
		{wire.OpTradeDecision, 172},
		{wire.OpAutoTrade, 196},
		{wire.OpReqTradeList, 16},
		{wire.OpReqBuyAutoTrade, 36},
		{wire.OpDropItem, 32},
		{wire.OpGetItem, 28},
		{wire.OpDeleteItem, deleteItemPacketSize},
		{wire.OpSplitItem, splitItemPacketSize},
		{wire.OpUpdateItem, 20},
		{wire.OpMessageChat, 108},
		{wire.OpMessageWhisper, 128},
		{wire.OpFormBarV1, wire.FormBarSize},
		{wire.OpChangeCity, 16},
		{wire.OpReqTeleport, 16},
		{wire.OpAirMove, 20},
		{wire.OpPKMode, 16},
		{wire.OpGuildDeprivate, 16},
		{wire.OpInviteGuild, 20},
		{wire.OpGuildAlly, 20},
		{wire.OpGuildWar, 20},
		{wire.OpChallenge, 16},
		{wire.OpChallengeConfirm, 20},
		{wire.OpMoveStop, 36},
		{wire.OpRestart, 12},
		{wire.OpPing, 12},
		{wire.OpUpdateScore, wire.HeaderSize},
		{wire.OpSysQuit, 16},
		{wire.OpAction, 52},
		{wire.OpActionStop, 52},
		{wire.OpIllusion, 52},
		{wire.OpREQMobByID, 16},
		{wire.OpMotion, 20},
		{wire.OpClientUnknown2BC, 108},
		{wire.OpAttackOne, 48},
		{wire.OpAttackTwo, 52},
		{wire.OpAttackMulti, 96},
		{wire.OpPlayerChallenge, 20},
		{wire.OpCombineTiny, combinePacketSize},
		{wire.OpCombineLindy, combinePacketSize},
		{wire.OpCombineCompositor, combinePacketSize},
		{wire.OpCombineAgatha, combinePacketSize},
		{wire.OpCombineAylin, combinePacketSize},
		{wire.OpCombineEhre, combinePacketSize},
		{wire.OpCombineOdin, combinePacketSize},
		{wire.OpCombineExtracao, 20},
		{wire.OpCombineAlquimia, combinePacketSize},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(fmt.Sprintf("opcode_0x%X", tc.opcode), func(t *testing.T) {
			if size, exact := exactInboundPacketSize(tc.opcode); !exact || size != tc.size {
				t.Fatalf("handler sem framing exato: size=%d exact=%v, esperado=%d",
					size, exact, tc.size)
			}
			w, p, _ := handlerTestWorld(t)
			w.handle(command{s: p.Session, pkt: inboundPacket(tc.opcode, tc.size)})
			settleWrites(w)
		})
	}
}

// TestDispatchListMatchesTheRouter compares the sizes, the router and the list
// above by name. A packet that loses its route or its test stops here.
func TestDispatchListMatchesTheRouter(t *testing.T) {
	names := func(file, from, to, pattern string) map[string]bool {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, body, ok := strings.Cut(string(raw), from)
		if !ok {
			t.Fatalf("%s does not contain %q", file, from)
		}
		body, _, _ = strings.Cut(body, to)
		found := map[string]bool{}
		for _, line := range regexp.MustCompile(pattern).FindAllString(body, -1) {
			for _, name := range regexp.MustCompile(`wire\.Op\w+`).FindAllString(line, -1) {
				found[name] = true
			}
		}
		return found
	}
	const label = `(?m)^\s*case wire\.Op[^:]+:`
	routed := names("world.go", "switch int(h.Type) {", "\n}", label)
	sized := names("security.go", "func exactInboundPacketSize(", "\n}", label)
	tested := names("dispatch_test.go", "tests := []struct", "for _, tc", `\{wire\.Op\w+`)
	// Retired packets keep their size, so that the entry check refuses them.
	for _, retired := range []string{"wire.OpSellItem", "wire.OpTrade", "wire.OpCloseTrade"} {
		if !sized[retired] || routed[retired] {
			t.Errorf("%s must have a size and no route", retired)
		}
		delete(sized, retired)
	}
	if len(routed) < 60 || !maps.Equal(routed, sized) || !maps.Equal(routed, tested) {
		for name := range sized {
			if !routed[name] {
				t.Errorf("%s has a size and no route", name)
			}
		}
		for name := range routed {
			if !sized[name] || !tested[name] {
				t.Errorf("%s: size=%t tested=%t", name, sized[name], tested[name])
			}
		}
		t.Fatalf("routed=%d sized=%d tested=%d", len(routed), len(sized), len(tested))
	}
}

func TestUnknownWorldOpcodeRejectedBeforeDispatch(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.handle(command{s: p.Session, pkt: inboundPacket(0xFFFF, wire.HeaderSize)})
	state := w.security[p.Session]
	if state == nil || state.violations != 1 {
		t.Fatalf("opcode desconhecido nao foi registrado na borda: %#v", state)
	}
	if got := commandLabel(command{pkt: inboundPacket(0xFFFF, wire.HeaderSize)}); got != "unknown" {
		t.Fatalf("label de opcode desconhecido=%q", got)
	}
}
