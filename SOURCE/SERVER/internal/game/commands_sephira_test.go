package game

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/control"
	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func chatPacket(message string) []byte {
	pkt := make([]byte, 12+len(message)+1)
	copy(pkt[12:], message)
	return pkt
}

func whisperPacket(target, message string) []byte {
	pkt := make([]byte, 128)
	copy(pkt[12:28], target)
	copy(pkt[28:124], message)
	return pkt
}

func TestChatAndStaffProducersKeepTheGameplayQueueReserve(t *testing.T) {
	for _, route := range []struct {
		name, prefix, remote string
		op                   uint16
	}{
		{name: "local", op: wire.OpMessageChat},
		{name: "slash-whisper", op: wire.OpMessageWhisper},
		{name: "direct-whisper", op: wire.OpMessageWhisper},
		{name: "letter", op: wire.OpMessageWhisper},
		{name: "party", prefix: "=", op: wire.OpMessageWhisper},
		{name: "guild", prefix: "-", op: wire.OpMessageWhisper},
		{name: "channel", prefix: "@", op: wire.OpMessageWhisper},
		{name: "citizenship", prefix: "@@", op: wire.OpMessageWhisper},
		{name: "global", prefix: "--", op: wire.OpMessageWhisper},
		{name: "remote-global", remote: outboxGlobalChat, op: wire.OpMessageWhisper},
		{name: "remote-citizenship", remote: outboxCitizenshipChat, op: wire.OpMessageWhisper},
		{name: "remote-guild", remote: outboxGuildChat, op: wire.OpMessageWhisper},
		{name: "remote-whisper", remote: outboxWhisper, op: wire.OpMessageWhisper},
		{name: "local-staff-notice", op: wire.OpMessagePanel},
		{name: "remote-staff-notice", remote: outboxStaffNotice, op: wire.OpMessagePanel},
		{name: "local-staff-message", op: wire.OpMessagePanel},
		{name: "remote-staff-message", remote: outboxStaffMessage, op: wire.OpMessagePanel},
	} {
		t.Run(route.name, func(t *testing.T) {
			for _, blocked := range []bool{false, true} {
				sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
				target, _ := networkedTestPlayer(2, "Recipient", 2101, 2100)
				w := worldWithNetworkedPlayers(sender, target)
				w.channel = 1
				w.outbox = &ChannelOutbox{process: "chat-reserve-test", channel: 1, queue: make(chan store.ChannelMessage, 4)}
				party := &Party{Members: []*Player{sender, target}}
				sender.Party, target.Party = party, party
				sender.Char.Citizenship, target.Char.Citizenship = 1, 1
				sender.Char.GuildID, target.Char.GuildID = 1, 1
				w.guilds.Guilds = []model.Guild{{ID: 1, Members: []model.GuildMember{{Character: sender.Char.Name}, {Character: target.Char.Name}}}}
				want := []uint16{route.op}
				if route.op == wire.OpMessagePanel {
					want = append(want, wire.OpMessageWhisper)
				}
				if blocked {
					for target.Session.QueueFree() >= target.creationReserve()+len(want) {
						target.Session.Send(wire.RemoveItem(3))
					}
				}
				queued := target.Session.QueuedPacketsForTest()
				skips := metricChatSkipped.Value()
				cmd := control.PlayerMessageCommand{Version: 1, OperationID: "operation-reserve-0001", Epoch: w.moderationEpoch(),
					UID: "11111111111111111111111111111111", Account: accountSessionKey(target.Account.Name), ExpectedSessionID: target.Session.ID, Message: "test message"}
				target.Char.UID = cmd.UID
				claimPlayers(w)
				switch route.name {
				case "local":
					w.onMessageChat(sender.Session, chatPacket("test message"))
				case "slash-whisper":
					w.onMessageChat(sender.Session, chatPacket("/Recipient test message"))
				case "direct-whisper":
					w.onMessageWhisper(sender.Session, whisperPacket(target.Char.Name, "test message"))
				case "letter":
					w.onMessageWhisper(sender.Session, whisperPacket(target.Char.Name, "!test message"))
				case "local-staff-notice":
					w.staffBroadcast("test message")
				case "local-staff-message":
					result := w.deliverPlayerMessage("operator", cmd, false, func() bool { return true })
					if (blocked && result.Code != "recipient_busy") || (!blocked && result.Code != "ok") {
						t.Fatalf("wrong staff receipt while blocked=%t: %s", blocked, result.Code)
					}
				default:
					if route.remote == "" {
						w.onMessageWhisper(sender.Session, whisperPacket("", route.prefix+"test message"))
						break
					}
					payload := outboxPayload{Sender: "Remote", Target: target.Char.Name, Message: "test message",
						Citizenship: target.Char.Citizenship, GuildID: 1, Request: "reserve-test", ReplyTo: 2}
					if route.remote == outboxStaffMessage {
						target.Account.Name, cmd.Account = "recipient", "recipient"
						claimPlayers(w)
						if err := cmd.Validate(); err != nil {
							t.Fatal(err)
						}
						body, err := json.Marshal(remoteStaffCommand{Actor: "operator", Message: cmd})
						if err != nil {
							t.Fatal(err)
						}
						payload.Body = body
					}
					deliverChannelMessageForTest(t, w, route.remote, payload)
					if route.remote == outboxStaffMessage {
						select {
						case reply := <-w.outbox.queue:
							var payload outboxPayload
							var result control.PlayerMessageResult
							if reply.Kind != outboxReply || json.Unmarshal(reply.Payload, &payload) != nil || json.Unmarshal(payload.Body, &result) != nil ||
								(blocked && result.Code != "recipient_busy") || (!blocked && result.Code != "ok") {
								t.Fatalf("wrong remote staff receipt while blocked=%t: %s", blocked, result.Code)
							}
						default:
							t.Fatal("missing remote staff receipt")
						}
					}
				}
				if blocked {
					if metricChatSkipped.Value()-skips != 1 || target.Session.QueuedPacketsForTest() != queued {
						t.Fatal("refused message did not leave the queue intact with one skip")
					}
					want = nil
				} else if metricChatSkipped.Value() != skips {
					t.Fatal("healthy delivery incremented the omission counter")
				}
				target.Session.Send(wire.RemoveItem(4))
				packets := readPvPTestPackets(t, target)
				if target.Session.IsClosed() || len(packets) != queued+len(want)+1 || !bytes.Equal(packets[len(packets)-1][12:], wire.RemoveItem(4)[12:]) {
					t.Fatalf("blocked=%t: required update did not follow the expected %d message frames", blocked, len(want))
				}
				for i, op := range want {
					if wire.ParseHeader(packets[queued+i]).Type != op {
						t.Fatalf("expected opcode %#x in message frame %d", op, i)
					}
				}
			}
		})
	}
}

func TestChatHandlersRouteLocalWhisperAndChannels(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	recipient, _ := networkedTestPlayer(2, "Recipient", 2101, 2100)
	third, _ := networkedTestPlayer(3, "Third", 2102, 2100)
	w := worldWithNetworkedPlayers(sender, recipient, third)
	w.store = &craftStore{}
	sender.show(recipient.ID)
	// Chat local is spatial/gameplay-space publication. Visible is only the
	// entity-materialization cache and may still be empty during a visibility
	// refresh; it must not silently drop a valid nearby message.
	w.itemInstances = make(map[string]*ItemInstance)
	w.itemInstances["chat-isolated-runtime"] = &ItemInstance{
		RuntimeID: "chat-isolated-runtime",
		MemberIDs: []uint16{third.ID},
	}
	w.setPlayerInstanceIndex(third.ID, "chat-isolated-runtime")

	beforeRecipient := recipient.Session.QueuedPacketsForTest()
	beforeThird := third.Session.QueuedPacketsForTest()
	w.onMessageChat(sender.Session, chatPacket("hello local"))
	settleWrites(w)
	if recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 {
		t.Fatal("local chat incorrectly depended on the Visible cache")
	}
	if third.Session.QueuedPacketsForTest() != beforeThird {
		t.Fatal("local chat leaked into another gameplay space")
	}

	beforeRecipient = recipient.Session.QueuedPacketsForTest()
	w.onMessageChat(sender.Session, chatPacket(`/Recipient private`))
	settleWrites(w)
	if recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 {
		t.Fatal("whisper typed in normal chat was not routed")
	}

	beforeRecipient = recipient.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("Recipient", "direct"))
	settleWrites(w)
	if recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 {
		t.Fatal("0x334 whisper did not reach its recipient")
	}

	party := &Party{Members: []*Player{sender, recipient}}
	sender.Party, recipient.Party = party, party
	beforeRecipient = recipient.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("", "=party"))
	settleWrites(w)
	if recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 {
		t.Fatal("party chat did not reach the member")
	}

	beforeRecipient = recipient.Session.QueuedPacketsForTest()
	beforeThird = third.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("", "--global"))
	settleWrites(w)
	if recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 ||
		third.Session.QueuedPacketsForTest() != beforeThird+1 {
		t.Fatal("global chat was not broadcast")
	}
}

func TestChatHandlersRouteCitizenshipAndChannelChat(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	citizen, _ := networkedTestPlayer(2, "Citizen", 2101, 2100)
	outsider, _ := networkedTestPlayer(3, "Outsider", 2102, 2100)
	w := worldWithNetworkedPlayers(sender, citizen, outsider)
	sender.Char.Citizenship = 1
	citizen.Char.Citizenship = 1
	outsider.Char.Citizenship = 2

	beforeCitizen := citizen.Session.QueuedPacketsForTest()
	beforeOutsider := outsider.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("", "@@citizen"))
	settleWrites(w)
	if citizen.Session.QueuedPacketsForTest() != beforeCitizen+1 ||
		outsider.Session.QueuedPacketsForTest() != beforeOutsider {
		t.Fatal("citizenship chat ignored the character's channel")
	}

	// '@' is the channel chat: every character in this world receives it,
	// regardless of citizenship or kingdom cape.
	sender.Char.Equip[model.CapeSlot].Index = 545
	outsider.Char.Equip[model.CapeSlot].Index = 548
	beforeCitizen = citizen.Session.QueuedPacketsForTest()
	beforeOutsider = outsider.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("", "@channel"))
	settleWrites(w)
	if citizen.Session.QueuedPacketsForTest() != beforeCitizen+1 ||
		outsider.Session.QueuedPacketsForTest() != beforeOutsider+1 {
		t.Fatal("channel chat did not reach every character on the channel")
	}

	// Neutral citizenship is an independent audience. The client echoes the
	// sender locally, so the server must deliver only to the other recipients.
	sender.Char.Citizenship = 0
	outsider.Char.Citizenship = 0
	beforeSender := sender.Session.QueuedPacketsForTest()
	beforeCitizen = citizen.Session.QueuedPacketsForTest()
	beforeOutsider = outsider.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("", "@@neutral"))
	settleWrites(w)
	if sender.Session.QueuedPacketsForTest() != beforeSender ||
		outsider.Session.QueuedPacketsForTest() != beforeOutsider+1 ||
		citizen.Session.QueuedPacketsForTest() != beforeCitizen {
		t.Fatal("neutral citizenship chat did not stay within its audience")
	}
}

func TestChatCommandsClearInventoryAndShout(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	recipient, _ := networkedTestPlayer(2, "Recipient", 2101, 2100)
	w := worldWithNetworkedPlayers(sender, recipient)
	st := &craftStore{}
	w.store = st
	sender.Char.Inv[0] = model.Item{Index: 100}

	for _, text := range []string{"/limparinv", "/limparinv", " /clearinv ", "/limparinv sim"} {
		w.onMessageChat(sender.Session, chatPacket(text))
		w.onMessageWhisper(sender.Session, whisperPacket("limparinv", ""))
		settleWrites(w)
		if sender.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatalf("%q destroyed the bag without the confirmation of the window", text)
		}
	}
	w.onMessageWhisper(sender.Session, whisperPacket("clearinv", "confirm"))
	settleWrites(w)
	if sender.Char.Inv[0].Index != 0 || st.saves != 1 {
		t.Fatalf("/limparinv was not dispatched: item=%d saves=%d", sender.Char.Inv[0].Index, st.saves)
	}

	sender.Char.Inv[1] = model.Item{Index: magicTrumpet}
	beforeRecipient := recipient.Session.QueuedPacketsForTest()
	w.onMessageChat(sender.Session, chatPacket("/spk server announcement"))
	settleWrites(w)
	if sender.Char.Inv[1].Index != 0 || st.saves != 2 ||
		recipient.Session.QueuedPacketsForTest() != beforeRecipient+1 {
		t.Fatalf("/spk failed: item=%d saves=%d recipient=%d/%d",
			sender.Char.Inv[1].Index, st.saves, recipient.Session.QueuedPacketsForTest(), beforeRecipient)
	}

	beforeSender := sender.Session.QueuedPacketsForTest()
	w.onMessageChat(sender.Session, chatPacket("/spk no item"))
	settleWrites(w)
	if sender.Session.QueuedPacketsForTest() != beforeSender+1 {
		t.Fatal("/spk did not notify the player when the item was missing")
	}
}

func TestWhisperHandlerReportsOfflineAndCharacterInfo(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	recipient, _ := networkedTestPlayer(2, "Recipient", 2101, 2100)
	w := worldWithNetworkedPlayers(sender, recipient)

	before := sender.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("Offline", "hello"))
	settleWrites(w)
	if sender.Session.QueuedPacketsForTest() != before+1 {
		t.Fatal("offline whisper did not return a notice")
	}

	before = sender.Session.QueuedPacketsForTest()
	w.onMessageWhisper(sender.Session, whisperPacket("Recipient", ""))
	settleWrites(w)
	if sender.Session.QueuedPacketsForTest() != before+1 {
		t.Fatal("/nick without text did not return character information")
	}
}

func TestWhisperDayRequestReturnsHiddenCalendarSync(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	w := worldWithNetworkedPlayers(sender)
	before := sender.Session.QueuedPacketsForTest()

	w.onMessageWhisper(sender.Session, whisperPacket("day", ""))

	if got := sender.Session.QueuedPacketsForTest(); got != before+1 {
		t.Fatalf("day did not produce sync: queue %d -> %d", before, got)
	}
}

func TestServerSwitchRejectsUnavailableDestinationWithoutMigration(t *testing.T) {
	sender, _ := networkedTestPlayer(1, "Sender", 2100, 2100)
	w := worldWithNetworkedPlayers(sender)
	oldX, oldY := sender.X, sender.Y

	for _, channel := range []string{"1", "0", "not-a-channel"} {
		w.onMessageWhisper(sender.Session, whisperPacket("srv", channel))
		if sender.Session.QueuedPacketsForTest() != 1 {
			t.Fatalf("srv request %q did not receive exactly one rejection", channel)
		}
		pkt, ok := sender.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel ||
			!bytes.Contains(pkt[12:107], []byte("Use srv 1 or srv 2")) {
			t.Fatalf("srv request %q did not return a destination rejection", channel)
		}
		if sender.X != oldX || sender.Y != oldY || !sender.InWorld || w.players[sender.Session] != sender {
			t.Fatalf("srv request %q changed state without migration", channel)
		}
	}
}

func TestSephiraCannonAndThornWallLifecycle(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Sephira", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.setGroundItemsForTest(
		&GroundItem{ID: 15001, Item: model.Item{Index: 746}, X: 2100, Y: 2100},
		&GroundItem{ID: 10001, Item: model.Item{Index: 746}, X: 2100, Y: 2100},
	)
	w.ghostShops = make(map[uint16]*GhostShop)
	if cannon := w.groundCannonAt(2100, 2100); cannon == nil || cannon.ID != 15001 {
		t.Fatalf("native cannon not found: %+v", cannon)
	}
	if w.groundCannonAt(2101, 2100) != nil {
		t.Fatal("cannon found at the wrong coordinates")
	}

	vine := model.NPCDef{
		Name: "WallFixture", Tipo: model.TipoNPC,
		Score: &model.Score{
			Version: model.ScoreVersion, MaxHP: 500, CurHP: 100,
		},
	}
	w.npcRoles.ThornWall = vine.Name
	w.npcs = []model.NPCDef{vine}
	w.nextMobID = firstMobID
	skill := model.SkillDef{Index: 98, Range: 6}
	req := skillCastRequest{TargetX: 2102, TargetY: 2100}
	if !w.canCastThornWall(p, req, skill) {
		t.Fatal("free position within range was rejected")
	}
	preparedWall := w.prepareThornWall(p, req, skill)
	if preparedWall == nil {
		t.Fatal("Thorn Wall vine was not summoned")
	}
	w.publishThornWall(p, preparedWall, skill, 40, 1)
	if len(w.sephiraObjects) != 1 || len(w.mobsByID) != 1 {
		t.Fatalf("Thorn Wall vine was not registered: sephira=%d mobs=%d", len(w.sephiraObjects), len(w.mobsByID))
	}

	var wall *Mob
	for _, mob := range w.sephiraObjects {
		wall = mob
	}
	if wall.HP != 500 || wall.Def.Score.CurHP != 500 || wall.SummonerID != p.ID {
		t.Fatalf("Thorn Wall vine has incorrect state: %+v", wall)
	}
	if w.canCastThornWall(p, req, skill) {
		t.Fatal("second Thorn Wall vine accepted an occupied coordinate")
	}

	w.tickSephiraObjects(time.Now().Add(thornWallLifetime + time.Second))
	if len(w.sephiraObjects) != 0 || len(w.mobsByID) != 0 || !wall.Dead {
		t.Fatalf("expired Thorn Wall vine remained: sephira=%d mobs=%d dead=%v",
			len(w.sephiraObjects), len(w.mobsByID), wall.Dead)
	}
}

func TestThornWallRejectsInvalidConfiguration(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Sephira", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.ghostShops = make(map[uint16]*GhostShop)
	skill := model.SkillDef{Index: 98, Range: 2}
	if w.canCastThornWall(p, skillCastRequest{TargetX: 2110, TargetY: 2100}, skill) {
		t.Fatal("out-of-range Thorn Wall vine was accepted")
	}
	if w.prepareThornWall(p, skillCastRequest{TargetX: 2101, TargetY: 2100}, skill) != nil {
		t.Fatal("Thorn Wall vine was created without a template")
	}
}

func thornWallTestWorld(t *testing.T) (*World, *Player, *Mob) {
	t.Helper()
	p, _ := networkedTestPlayer(1, "Sephira", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.terrain = loadedFlatTerrain()
	w.ghostShops = make(map[uint16]*GhostShop)
	w.npcs = []model.NPCDef{{
		Name: "Vinha", Tipo: model.TipoMonstro,
		Score: &model.Score{Version: model.ScoreVersion, MaxHP: 500, CurHP: 500},
	}}
	w.nextMobID = firstMobID
	skill := model.SkillDef{Index: 98, Range: 6}
	wall := w.prepareThornWall(p, skillCastRequest{TargetX: 2102, TargetY: 2100}, skill)
	settleWrites(w)
	if wall == nil {
		t.Fatal("Thorn Wall vine was not summoned")
	}
	w.publishThornWall(p, wall, skill, 40, 1)
	settleWrites(w)
	for _, mob := range w.sephiraObjects {
		return w, p, mob
	}
	t.Fatal("Thorn Wall vine was not registered")
	return nil, nil, nil
}

// Native Vinha is an ordinary mob: players damage and destroy it, it grants no
// reward, and it never targets players.
func TestThornWallIsAttackableWithoutReward(t *testing.T) {
	w, p, wall := thornWallTestWorld(t)
	if !w.playerCanInteractWithMob(p, wall) {
		t.Fatal("player cannot attack the Thorn Wall vine")
	}
	if w.mobCanTargetPlayer(wall, p) {
		t.Fatal("Thorn Wall vine can target a player")
	}
	if w.hostileMob(wall) {
		t.Fatal("Thorn Wall vine became a hostile mob for guards and summons")
	}
	exp, gold := p.Char.Exp, p.Char.Gold
	wall.HP = 0
	if plan := w.planMobKill(p, wall, 500, 500); plan != nil {
		t.Fatalf("Thorn Wall kill produced a reward plan: %+v", plan)
	}
	if !wall.Dead || len(w.sephiraObjects) != 0 || len(w.mobsByID) != 0 || len(w.summons) != 0 {
		t.Fatalf("destroyed Thorn Wall vine remained: dead=%v sephira=%d mobs=%d summons=%d",
			wall.Dead, len(w.sephiraObjects), len(w.mobsByID), len(w.summons))
	}
	if p.Char.Exp != exp || p.Char.Gold != gold {
		t.Fatalf("Thorn Wall kill granted a reward: exp %d->%d gold %d->%d", exp, p.Char.Exp, gold, p.Char.Gold)
	}
}

// The native countdown runs only in peace mode: damage holds the lifetime.
func TestThornWallLifetimePausesWhileDamaged(t *testing.T) {
	w, _, wall := thornWallTestWorld(t)
	start := wall.ExpiresAt.Add(-thornWallLifetime)
	w.tickSephiraObjects(start)
	wall.HP -= 10
	w.tickSephiraObjects(start.Add(5 * time.Second))
	w.tickSephiraObjects(start.Add(10 * time.Second))
	if want := start.Add(thornWallLifetime + 10*time.Second); !wall.ExpiresAt.Equal(want) {
		t.Fatalf("damaged wall expires at %v, want %v", wall.ExpiresAt, want)
	}
	w.tickSephiraObjects(start.Add(thornWallLifetime + 5*time.Second))
	if wall.Dead {
		t.Fatal("damaged wall expired before its held lifetime")
	}
	w.tickSephiraObjects(start.Add(thornWallLifetime + 10*time.Second))
	if !wall.Dead || len(w.sephiraObjects) != 0 {
		t.Fatal("wall did not expire after combat ended")
	}
}

// Player routes may cross occupied tiles, but a thorn wall stops them.
func TestThornWallBlocksPlayerRoute(t *testing.T) {
	w, p, wall := thornWallTestWorld(t)
	now := w.now()
	w.beginPlayerMovement(p, 2100, 2100, 2103, 2100, []byte("666"), []byte("666"), 0, now)
	w.advancePlayerMovement(p, now.Add(10*time.Second))
	if p.X != 2101 || p.Y != 2100 {
		t.Fatalf("player crossed the Thorn Wall vine: position=(%d,%d)", p.X, p.Y)
	}

	w.destroyPlayerSummon(wall, p.ID)
	now = w.now()
	w.beginPlayerMovement(p, 2101, 2100, 2103, 2100, []byte("66"), []byte("66"), 0, now)
	w.advancePlayerMovement(p, now.Add(10*time.Second))
	if p.X != 2103 {
		t.Fatalf("route stayed blocked after the wall was destroyed: x=%d", p.X)
	}
}
