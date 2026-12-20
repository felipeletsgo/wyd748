package game

import "testing"

func TestRemL2UnsentTokens(t *testing.T) {
	newQueue := func() *criticalPersistence {
		return &criticalPersistence{
			pending: map[uint64]*criticalPersistencePending{
				2: {
					waited:       true,
					keys:         []string{"acc"},
					uids:         []string{"char-1"},
					instances:    true,
					instanceKeys: []string{"inst-1"},
					guilds:       true,
				},
			},
			accounts:     map[string]uint64{"acc": 2},
			characters:   map[string]uint64{"char-1": 2},
			instanceKeys: map[string]uint64{"inst-1": 2},
			guilds:       2,
		}
	}

	if q := newQueue(); !q.holdsUnsentParkedTokens(2) {
		t.Fatalf("expected all held tokens for parked job to validate")
	}
	if q := newQueue(); q.holdsUnsentParkedTokens(0) || q.holdsUnsentParkedTokens(99) {
		t.Fatalf("expected missing or zero job id to fail validation")
	}

	cases := []struct {
		name   string
		mutate func(*criticalPersistence)
	}{
		{"not_waited", func(q *criticalPersistence) { q.pending[2].waited = false }},
		{"quarantined", func(q *criticalPersistence) { q.pending[2].quarantined = true }},
		{"account_changed", func(q *criticalPersistence) { q.accounts["acc"] = 3 }},
		{"character_changed", func(q *criticalPersistence) { q.characters["char-1"] = 3 }},
		{"instance_key_changed", func(q *criticalPersistence) { q.instanceKeys["inst-1"] = 3 }},
		{"whole_guild_changed", func(q *criticalPersistence) { q.guilds = 3 }},
		{"whole_instance_changed", func(q *criticalPersistence) {
			q.pending[2].instanceKeys = nil
			q.instances = 3
		}},
		{"guild_key_changed", func(q *criticalPersistence) {
			q.pending[2].guildKeys = []string{"guild-1"}
			q.guildKeys = map[string]uint64{"guild-1": 3}
		}},
	}
	for _, tc := range cases {
		q := newQueue()
		tc.mutate(q)
		if q.holdsUnsentParkedTokens(2) {
			t.Fatalf("%s: expected token mismatch to fail validation", tc.name)
		}
	}

	qWhole := newQueue()
	qWhole.pending[2].instanceKeys = nil
	qWhole.instances = 2
	qWhole.pending[2].guildKeys = []string{"guild-1"}
	qWhole.guilds = 0
	qWhole.guildKeys = map[string]uint64{"guild-1": 2}
	if !qWhole.holdsUnsentParkedTokens(2) {
		t.Fatalf("expected whole instance and keyed guild tokens to validate")
	}
}
