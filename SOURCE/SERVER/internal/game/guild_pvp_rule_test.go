package game

import (
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Members of one guild cannot attack each other while both show the guild.
// Hiding the guild on either side allows the attack. The server repeats the
// client rule, because a modified client can skip it.
var guildPvPCases = []struct {
	name                         string
	attackerGuild, targetGuild   uint16
	attackerHidden, targetHidden bool
	want                         bool
}{
	{"same guild, both visible", 1, 1, false, false, false},
	{"same guild, attacker hidden", 1, 1, true, false, true},
	{"same guild, target hidden", 1, 1, false, true, true},
	{"same guild, both hidden", 1, 1, true, true, true},
	{"different guilds", 1, 2, false, false, true},
	{"no guild", 0, 0, false, false, true},
	{"only the attacker has a guild", 1, 0, false, false, true},
	{"allied guild, both visible", 1, 3, false, false, false},
	{"allied guild, attacker hidden", 1, 3, true, false, true},
	{"allied guild, target hidden", 1, 3, false, true, true},
}

func guildPvPRegistry() *model.GuildRegistry {
	return &model.GuildRegistry{Version: model.GuildRegistryVersion,
		Guilds: []model.Guild{{ID: 1, Ally: 3}, {ID: 2}, {ID: 3}}}
}

func TestGuildMembersCannotAttackEachOtherWhileTheGuildIsVisible(t *testing.T) {
	skill := model.SkillDef{Index: 33, InstanceType: 5, TargetType: 1, Range: 6, MaxTarget: 1}
	for _, tc := range guildPvPCases {
		t.Run(tc.name, func(t *testing.T) {
			w, attacker, target := pvpZoneWorld(t, 2090, 2091)
			w.guilds = guildPvPRegistry()
			attacker.Char.GuildID, target.Char.GuildID = tc.attackerGuild, tc.targetGuild
			attacker.GuildDisable, target.GuildDisable = tc.attackerHidden, tc.targetHidden

			if got := w.canInitiatePvP(attacker, target); got != tc.want {
				t.Fatalf("canInitiatePvP=%v, want %v", got, tc.want)
			}
			if got := len(w.skillPlayerTargets(attacker, skillCastRequest{TargetID: target.ID}, skill)) != 0; got != tc.want {
				t.Fatalf("skill target accepted=%v, want %v", got, tc.want)
			}
			if got := w.summonTarget(attacker, target.ID).user == target; got != tc.want {
				t.Fatalf("summon target accepted=%v, want %v", got, tc.want)
			}
			summon := &Mob{ID: 1500, SummonerID: target.ID, SummonKind: summonKindBM, X: target.X, Y: target.Y, HP: 10}
			if got := w.playerCanAttackSummon(attacker, summon); got != tc.want {
				t.Fatalf("summon attack accepted=%v, want %v", got, tc.want)
			}
			hp := playerCurHP(target.Char)
			w.onAttack(attacker.Session, physicalAttackPacket(1000, target.ID, target.X, target.Y))
			if got := playerCurHP(target.Char) < hp; got != tc.want {
				t.Fatalf("basic attack damaged=%v, want %v", got, tc.want)
			}
		})
	}
}

// An area skill on an enemy must not hurt friends that stand near the target.
func TestAreaSkillOnAnEnemySparesTheVisibleGuildAndItsAlly(t *testing.T) {
	caster, _ := networkedTestPlayer(1, "Caster", 2090, 2000)
	enemy, _ := networkedTestPlayer(2, "Enemy", 2092, 2000)
	near, _ := networkedTestPlayer(3, "NearEnemy", 2092, 2001)
	mate, _ := networkedTestPlayer(4, "GuildMate", 2093, 2000)
	ally, _ := networkedTestPlayer(5, "GuildAlly", 2093, 2001)
	hidden, _ := networkedTestPlayer(6, "HiddenMate", 2091, 2001)
	members := []*Player{caster, enemy, near, mate, ally, hidden}
	w := worldWithNetworkedPlayers(members...)
	w.terrain, w.rng, w.guilds = pvpTestTerrain(), fixedRNG{}, guildPvPRegistry()
	w.skills = map[int]model.SkillDef{0: {Index: 0, InstanceType: 2, InstanceValue: 500, TargetType: 4,
		ManaSpent: 10, Delay: 1, Range: 6, MaxTarget: 13, Aggressive: 1}}
	caster.PKMode, caster.Char.Class, caster.Char.LearnedSkill = true, 0, 1
	for p, guild := range map[*Player]uint16{caster: 1, enemy: 2, near: 2, mate: 1, ally: 3, hidden: 1} {
		p.Char.GuildID = guild
		p.Char.Score.MaxHP, p.Char.Score.CurHP = 100_000, 100_000
		p.Char.Score.MaxMP, p.Char.Score.CurMP = 10_000, 10_000
		applyScore(p.Char)
		caster.show(p.ID)
	}
	hidden.GuildDisable = true

	w.onSkillAttack(caster, skillCastRequest{Skill: 0, TargetID: enemy.ID, Motion: 5})
	for p, want := range map[*Player]bool{enemy: true, near: true, hidden: true, mate: false, ally: false, caster: false} {
		if got := playerCurHP(p.Char) < 100_000; got != want {
			t.Errorf("%s damaged=%v, want %v", p.Char.Name, got, want)
		}
	}
}

// The passive aura uses the same rule as the other attacks.
func TestAuraFollowsTheVisibleGuildRule(t *testing.T) {
	catalog := reportTestCatalog(t)
	for _, tc := range guildPvPCases {
		t.Run(tc.name, func(t *testing.T) {
			w, caster, target := pvpZoneWorld(t, 2090, 2091)
			w.guilds = guildPvPRegistry()
			w.items, w.skills = catalog.Items, catalog.Skills
			caster.Char.GuildID, target.Char.GuildID = tc.attackerGuild, tc.targetGuild
			caster.GuildDisable, target.GuildDisable = tc.attackerHidden, tc.targetHidden
			target.Char.Score.MaxHP, target.Char.Score.CurHP = 100_000, 100_000
			applyScore(target.Char)
			w.tickPlayerAreaSkill(caster, 37, 5)
			if got := playerCurHP(target.Char) < 100_000; got != tc.want {
				t.Fatalf("aura damaged=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestGuildRuleAppliesInsideAPlayerChallenge(t *testing.T) {
	for _, tc := range guildPvPCases {
		t.Run(tc.name, func(t *testing.T) {
			w, challenger, target := pvpZoneWorld(t, 2090, 2091)
			w.guilds = guildPvPRegistry()
			challenger.show(target.ID)
			w.onPlayerChallenge(challenger.Session,
				wire.StandardParm2(wire.OpPlayerChallenge, challenger.ID, uint32(target.ID), 0))
			w.onChallengeDecision(target.Session,
				challengeFrame(target.ID, challenger.ID, target.ChallengeMode, target.ChallengeID))
			if w.playerChallenge == nil {
				t.Fatal("the duel did not start")
			}
			challenger.Char.GuildID, target.Char.GuildID = tc.attackerGuild, tc.targetGuild
			challenger.GuildDisable, target.GuildDisable = tc.attackerHidden, tc.targetHidden
			if got := w.canInitiatePvP(challenger, target); got != tc.want {
				t.Fatalf("canInitiatePvP=%v, want %v", got, tc.want)
			}
		})
	}
}
