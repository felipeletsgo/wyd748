package playerportal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"wydgo/internal/account"
	"wydgo/internal/authlimit"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

// This gate intentionally refuses the production database. It exercises the
// real registration role and the same privilege script used in deployment.
func playerDatabaseFixture(t *testing.T) (*store.PostgresStore, *pgxpool.Pool, *Database, string) {
	t.Helper()
	ownerURL, playerURL := os.Getenv("WYD_TEST_PLAYER_OWNER_URL"), os.Getenv("WYD_TEST_PLAYER_DATABASE_URL")
	if ownerURL == "" || playerURL == "" {
		t.Skip("dedicated player database fixture is not configured")
	}
	for _, raw := range []string{ownerURL, playerURL} {
		cfg, err := pgxpool.ParseConfig(raw)
		if err != nil || cfg.ConnConfig.Database != "wyd_portal_validation" {
			t.Fatal("integration requires the dedicated wyd_portal_validation database")
		}
	}
	ctx := context.Background()
	writer, err := store.NewPostgresStore(ctx, store.PostgresConfig{
		URL: ownerURL, MaxConns: 2, GuildsTxtPath: filepath.Join(t.TempDir(), "Guilds.txt"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writer.Close)
	owner, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	privileges, err := os.ReadFile(os.Getenv("WYD_TEST_PLAYER_PRIVILEGES"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, string(privileges)); err != nil {
		t.Fatal(err)
	}
	db, err := OpenDatabase(ctx, playerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	return writer, owner, db, ownerURL
}

func TestL24PlayerRegistrationIntegration(t *testing.T) {
	writer, _, db, _ := playerDatabaseFixture(t)
	ctx := context.Background()
	var role string
	var insert, update, remove bool
	if err := db.pool.QueryRow(ctx, "SELECT current_user,has_table_privilege('accounts','INSERT'),has_table_privilege('accounts','UPDATE'),has_table_privilege('accounts','DELETE')").Scan(&role, &insert, &update, &remove); err != nil || role != "wyd_player" || !insert || update || remove {
		t.Fatalf("registration role %s insert=%t update=%t delete=%t err=%v", role, insert, update, remove, err)
	}
	seed, err := account.Create(db, "BatchSeed", "Safe1234", "Safe1234")
	if err != nil {
		t.Fatal(err)
	}
	verifyConcurrentRegistration(t, db, *seed, "BatchRace")
	winner, err := writer.LoadAccount("BatchRace")
	if err != nil || winner == nil || !account.ValidStarterCargo(&winner.Cargo) || winner.Cargo == seed.Cargo {
		t.Fatalf("starter cargo not independently issued: %v", err)
	}
}

func TestPlayerDatabaseIntegration(t *testing.T) {
	writer, owner, db, ownerURL := playerDatabaseFixture(t)
	ctx := context.Background()
	// The restricted role can update security counters, but no game-state table.
	quota := []authlimit.Limit{{Key: "validation:player-role", Window: time.Hour, Maximum: 1}}
	if wait, err := db.AuthenticationLimiter().Admit(ctx, quota); err != nil || wait != 0 {
		t.Fatalf("restricted security counter reservation: %v %v", wait, err)
	}
	if wait, err := db.AuthenticationLimiter().Admit(ctx, quota); err != nil || wait <= 0 {
		t.Fatalf("restricted security counter rejection: %v %v", wait, err)
	}

	a, err := account.Create(db, "WebPlayer", "Safe1234", "Safe1234")
	if err != nil {
		t.Fatal(err)
	}
	registered, err := account.Authenticate(writer, "webplayer", "Safe1234")
	if err != nil {
		t.Fatalf("native game authentication rejected web registration: %v", err)
	}
	if !account.ValidStarterCargo(&registered.Cargo) || a.Cargo != registered.Cargo {
		t.Fatal("web registration did not persist and return the three bound rewards")
	}
	for _, name := range []string{"WebPlayer", "WEBPLAYER"} {
		if _, err := account.Create(db, name, "Safe1234", "Safe1234"); !errors.Is(err, account.ErrUsernameUnavailable) {
			t.Fatalf("duplicate was not rejected: %v", err)
		}
	}
	if _, err := account.Authenticate(db, "WebPlayer", "Bad1234"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatal("wrong password accepted")
	}
	p, err := db.Profile(ctx, "WebPlayer")
	if err != nil || len(p.Characters) != 0 || p.Donate != 0 {
		t.Fatalf("new account is not empty: %+v %v", p, err)
	}
	if p.CreatedAt.IsZero() || p.AsOf.Before(p.CreatedAt) || p.Username != "WebPlayer" {
		t.Fatalf("invalid profile timestamps or name: %+v", p)
	}
	createdAt := p.CreatedAt
	// The role cannot give an account an earlier time, and with it older orders.
	if _, err := db.pool.Exec(ctx, `INSERT INTO accounts(name_key,payload,created_at)
		SELECT 'backdated', payload || '{"name":"Backdated","cargo":[]}' || jsonb_build_object('cargo',
			(SELECT jsonb_agg(jsonb_build_object('index',0)) FROM generate_series(1,128))), now()-interval '1 year'
		FROM accounts WHERE name_key='webplayer'`); err != nil {
		t.Fatal(err)
	}
	var recent bool
	if err := owner.QueryRow(ctx, `SELECT created_at > now()-interval '1 hour' FROM accounts WHERE name_key='backdated'`).Scan(&recent); err != nil || !recent {
		t.Fatalf("backdated account recent=%t err=%v", recent, err)
	}
	if _, err := owner.Exec(ctx, `DELETE FROM accounts WHERE name_key='backdated'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Profile(ctx, "MissingPlayer"); err == nil {
		t.Fatal("missing account produced a profile")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := db.Profile(cancelled, "WebPlayer"); err == nil {
		t.Fatal("cancelled profile query succeeded")
	}

	// A compromised web database credential cannot modify the economy or schema.
	for _, query := range []string{
		`UPDATE accounts SET payload=payload WHERE name_key='webplayer'`,
		`DELETE FROM accounts WHERE name_key='webplayer'`,
		`SELECT * FROM characters`,
		`SELECT * FROM character_states`,
		`UPDATE public.player_character_progression SET fame=100`,
		`DELETE FROM public.player_character_progression`,
		`CREATE TABLE public.player_escape(id int)`,
		`SET ROLE wyd_game`,
	} {
		if _, err := db.pool.Exec(ctx, query); err == nil {
			t.Fatalf("registration role accepted forbidden operation: %s", query)
		}
	}
	for _, mutation := range []string{
		`jsonb_set($1::jsonb,'{donate}','1'::jsonb)`,
		`jsonb_set($1::jsonb,'{cargoGold}','1'::jsonb)`,
		`jsonb_set($1::jsonb,'{chars}','[{}]'::jsonb)`,
		`jsonb_set($1::jsonb,'{cargo,0,index}','4011'::jsonb)`,
		`jsonb_set($1::jsonb,'{cargo,0,uid}','"forged"'::jsonb)`,
		`jsonb_set($1::jsonb,'{staff}','true'::jsonb)`,
	} {
		invalid := *a
		invalid.Name = "BadPlayer"
		invalid.Cargo = [model.MaxCargo]model.Item{}
		payload, _ := json.Marshal(&invalid)
		_, err := db.pool.Exec(ctx, "INSERT INTO accounts(name_key,payload) VALUES('badplayer',"+mutation+")", string(payload))
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
			t.Fatalf("database did not reject forged registration: %s %v", mutation, err)
		}
	}

	testRegistrationColumns(t, ctx, db, *a)
	testRestrictedPrivileges(t, ctx, owner)

	verifyConcurrentRegistration(t, db, *a, "RacePlayer")

	uid, err := model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	a.Chars = []model.Char{{UID: uid, Name: "Knight", Class: 0, Score: &model.Score{Version: model.ScoreVersion, Level: 49, MaxHP: 100, CurHP: 100}, Exp: 120}}
	a.Chars[0].Gold, a.Chars[0].CP = 4000000000, -15
	itemUID, err := model.NewItemUID()
	if err != nil {
		t.Fatal(err)
	}
	a.Chars[0].Equip[1] = model.Item{Index: 100, UID: itemUID, Eff: [6]byte{43, 9}}
	a.Chars[0].Equip[15] = model.Item{Index: 101}
	a.Chars[0].Inv[0] = model.Item{Index: 412, Eff: [6]byte{61, 255}}
	a.Chars[0].Inv[62] = model.Item{Index: 2330, Eff: [6]byte{61, 200}}
	a.Cargo[125] = model.Item{Index: 413, Eff: [6]byte{43, 9, 61, 10}}
	a.CargoGold = 4000000000
	if err := writer.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	testProgressionSchemaReopen(t, owner, ownerURL)
	testRestrictedPasswordChange(t, ctx, writer, owner, db, a)
	testRestrictedRecovery(t, ctx, writer, owner, db)
	testRestrictedOrders(t, ctx, owner, db)
	testSavedPublicGuildsDatabase(t, ctx, writer, owner, db)
	if _, err := account.Authenticate(db, "WebPlayer", "Safe1234"); err != nil {
		t.Fatal(err)
	}
	p, err = db.Profile(ctx, "WebPlayer")
	if err != nil || len(p.Characters) != 1 || p.Characters[0].Level != 49 || p.Characters[0].Evolution != "mortal" {
		t.Fatalf("game snapshot projection: %+v %v", p, err)
	}
	var savedAt time.Time
	if err := owner.QueryRow(ctx, `SELECT updated_at FROM accounts WHERE name_key='webplayer'`).Scan(&savedAt); err != nil {
		t.Fatal(err)
	}
	if !p.AsOf.Equal(savedAt) || !p.CreatedAt.Equal(createdAt) || p.Characters[0].Slot != 0 {
		t.Fatalf("profile is not the persisted snapshot: %+v", p)
	}
	detail, err := db.CharacterDetail(ctx, "WEBPLAYER", 0)
	if err != nil || detail.Name != "Knight" || detail.Exp != 120 || detail.Gold != 4000000000 || detail.CP != -15 || detail.Level != 49 || !detail.AsOf.Equal(savedAt) || len(detail.Equipment) != 2 || detail.Equipment[0].Slot != 1 || detail.Equipment[0].Effects != [6]byte{43, 9} || detail.Equipment[1].Slot != 15 {
		t.Fatalf("character snapshot: %+v %v", detail, err)
	}
	encodedDetail, _ := json.Marshal(detail)
	for _, private := range []string{uid, itemUID, "uid", "password", "attack", "cargo", "rawEvolution"} {
		if strings.Contains(string(encodedDetail), private) {
			t.Fatalf("character projection leaked %s", private)
		}
	}
	if !detail.Ascension.Applicable || detail.Ascension.RequirementsMet || detail.Ascension.RequiredLevel != 371 || len(detail.Ascension.Checks) != 5 || !detail.Ascension.Checks[4].Met {
		t.Fatalf("saved low-level Mortal advisor: %+v", detail.Ascension)
	}
	// Use a separate fixture so economy/ranking tests keep their original state.
	advisor, err := account.Create(writer, "ArchAdvisor", "Safe1234", "Safe1234")
	if err != nil {
		t.Fatal(err)
	}
	advisorAccount := *advisor
	advisorAccount.Chars = make([]model.Char, 4)
	for slot, name := range []string{"MortalOne", "SlotTwo", "SlotThree", "SlotFour"} {
		uid, err := model.NewCharacterUID()
		if err != nil {
			t.Fatal(err)
		}
		advisorAccount.Chars[slot] = model.Char{UID: uid, Name: name, Score: &model.Score{Version: model.ScoreVersion, Level: 370}}
	}
	advisorAccount.Chars[0].Equip[10] = model.Item{Index: 1742}
	advisorAccount.Chars[0].Equip[11] = model.Item{Index: 1763}
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	readAdvice := func() ArchAscension {
		t.Helper()
		result, err := db.CharacterDetail(ctx, "ARCHADVISOR", 0)
		if err != nil {
			t.Fatal(err)
		}
		return result.Ascension
	}
	if advice := readAdvice(); advice.RequirementsMet || advice.Checks[4].Met {
		t.Fatalf("full account bypassed slot gate: %+v", advice)
	}
	advisorAccount.Chars[3] = model.Char{}
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if advice := readAdvice(); !advice.RequirementsMet {
		t.Fatalf("available fourth slot rejected: %+v", advice)
	}
	advisorAccount.Chars[0].Inv[0] = advisorAccount.Chars[0].Equip[10]
	advisorAccount.Chars[0].Equip[10] = model.Item{}
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if advice := readAdvice(); advice.RequirementsMet || advice.Checks[2].Met {
		t.Fatalf("inventory stone satisfied equipment gate: %+v", advice)
	}
	advisorAccount.Chars[0].Evolution = "arch"
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if advice := readAdvice(); advice.Applicable || advice.RequirementsMet {
		t.Fatalf("Arch offered Mortal ascension: %+v", advice)
	}
	readCelestial := func() CelestialAscension {
		t.Helper()
		result, err := db.CharacterDetail(ctx, "ARCHADVISOR", 0)
		if err != nil {
			t.Fatal(err)
		}
		return result.CelestialAscension
	}
	advisorAccount.Chars[0].Score.Level = 355
	advisorAccount.Chars[0].ArchMortalLevel = 399
	advisorAccount.Chars[0].Inv[62] = model.Item{Index: 5338}
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if r := readCelestial(); !r.Applicable || !r.RequirementsMet || r.RequiredLevel != 356 || r.RequiredMortalLevel != 400 {
		t.Fatalf("saved Celestial gates rejected: %+v", r)
	}
	// Corrupt only this disposable fixture to prove the read projection excludes
	// ABI-reserved inventory even when historical data bypassed store validation.
	if _, err := owner.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(jsonb_set(payload,'{chars,0,inv,62}','{"index":0}'),'{chars,0,inv,63}','{"index":5338}') WHERE name_key='archadvisor'`); err != nil {
		t.Fatal(err)
	}
	if r := readCelestial(); r.RequirementsMet || r.Checks[3].Met {
		t.Fatal("SQL counted reserved Ideal Stone")
	}
	advisorAccount.Chars[0].ArchMortalLevel = 398
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if r := readCelestial(); r.RequirementsMet || r.Checks[2].Met {
		t.Fatal("SQL bypassed saved origin level")
	}
	advisorAccount.Chars[0].ArchMortalLevel = 399
	advisorAccount.Chars[0].Score.Level = 354
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if r := readCelestial(); r.RequirementsMet || r.Checks[1].Met {
		t.Fatal("SQL bypassed Arch level")
	}
	advisorAccount.Chars[0].Score.Level = 355
	advisorAccount.Chars[0].Evolution = "celestial"
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	if r := readCelestial(); r.Applicable || r.RequirementsMet {
		t.Fatal("SQL offered Arch advice to Celestial")
	}
	if _, err := db.CharacterDetail(ctx, "OtherAccount", 0); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("advisor crossed account ownership")
	}
	testSavedSubCelestialDatabase(t, ctx, writer, owner, db, &advisorAccount)
	// Remove only this fixture's ranking entries before the original assertions.
	advisorAccount.Chars = nil
	if err := writer.SaveAccount(&advisorAccount); err != nil {
		t.Fatal(err)
	}
	emptyProfile, err := db.Profile(ctx, "ArchAdvisor")
	if err != nil || emptyProfile.Characters == nil || len(emptyProfile.Characters) != 0 {
		t.Fatalf("null character list is not an empty profile: %+v %v", emptyProfile, err)
	}
	for _, slot := range []int{-1, 1, 4} {
		if _, err := db.CharacterDetail(ctx, "WebPlayer", slot); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid/missing slot %d: %v", slot, err)
		}
	}
	if _, err := db.CharacterDetail(ctx, "OtherAccount", 0); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("other account was not isolated")
	}
	if _, err := db.CharacterDetail(cancelled, "WebPlayer", 0); err == nil {
		t.Fatal("cancelled character query succeeded")
	}
	inventory, err := db.Inventory(ctx, "WEBPLAYER", 0)
	if err != nil || inventory.Capacity != 63 || inventory.CharacterSlot == nil || *inventory.CharacterSlot != 0 || inventory.Gold != nil || len(inventory.Items) != 2 || inventory.Items[0].Slot != 0 || inventory.Items[1].Slot != 62 || !inventory.AsOf.Equal(savedAt) || inventory.Items[0].Effects != [6]byte{61, 255} {
		t.Fatalf("inventory snapshot: %+v %v", inventory, err)
	}
	cargo, err := db.Cargo(ctx, "WEBPLAYER")
	if err != nil || cargo.Capacity != 126 || cargo.Gold == nil || *cargo.Gold != 4000000000 || cargo.CharacterSlot != nil ||
		len(cargo.Items) != 4 || cargo.Items[0].Slot != 0 || cargo.Items[1].Slot != 1 ||
		cargo.Items[2].Slot != 2 || cargo.Items[3].Slot != 125 || !cargo.AsOf.Equal(savedAt) {
		t.Fatalf("Cargo snapshot: %+v %v", cargo, err)
	}
	for _, slot := range []int{-1, 1, 4} {
		if _, err := db.Inventory(ctx, "WebPlayer", slot); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing inventory selector %d: %v", slot, err)
		}
	}
	if _, err := db.Cargo(ctx, "MissingPlayer"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing Cargo account accepted")
	}
	if _, err := db.Inventory(cancelled, "WebPlayer", 0); err == nil {
		t.Fatal("cancelled inventory query succeeded")
	}
	if _, err := db.Cargo(cancelled, "WebPlayer"); err == nil {
		t.Fatal("cancelled Cargo query succeeded")
	}
	raceCargo, err := db.Cargo(ctx, "RacePlayer")
	if err != nil || len(raceCargo.Items) != 3 || raceCargo.Gold == nil || *raceCargo.Gold != 0 {
		t.Fatalf("concurrent registrations did not leave exactly one package: %+v %v", raceCargo, err)
	}
	// Deliberately corrupt only this disposable fixture to prove SQL excludes
	// reserved ABI cells even when persisted data bypasses model validation.
	if _, err := owner.Exec(ctx, `UPDATE accounts SET payload=jsonb_set(jsonb_set(payload,'{chars,0,inv,63}','{"index":999,"uid":"reserved-secret"}'),'{cargo,126}','{"index":999,"uid":"reserved-secret"}') WHERE name_key='webplayer'`); err != nil {
		t.Fatal(err)
	}
	for _, read := range []func() (StorageSnapshot, error){
		func() (StorageSnapshot, error) { return db.Inventory(ctx, "WebPlayer", 0) },
		func() (StorageSnapshot, error) { return db.Cargo(ctx, "WebPlayer") },
	} {
		result, err := read()
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(result)
		if strings.Contains(string(encoded), "999") || strings.Contains(string(encoded), "uid") || strings.Contains(string(encoded), "secret") {
			t.Fatal("SQL storage projection leaked reserved cells or identity")
		}
	}
	if err := writer.SaveAccount(a); err != nil {
		t.Fatal(err)
	}
	upper, err := db.Profile(ctx, "WEBPLAYER")
	if err != nil || upper.AsOf.Before(p.AsOf) || upper.Username != p.Username {
		t.Fatalf("case-insensitive profile lookup: %+v %v", upper, err)
	}
	profileJSON, _ := json.Marshal(p)
	for _, private := range []string{"password", "cargo", "inventory", "uid", "Safe1234"} {
		if strings.Contains(strings.ToLower(string(profileJSON)), strings.ToLower(private)) {
			t.Fatalf("profile leaked private field %s", private)
		}
	}
	second := *a
	second.Name = "OtherPlayer"
	second.Chars = append([]model.Char(nil), a.Chars...)
	second.Chars[0].UID, err = model.NewCharacterUID()
	if err != nil {
		t.Fatal(err)
	}
	second.Chars[0].Name = "Ascended"
	second.Chars[0].Evolution = "arch"
	// This account owns no equipment; copying item identities would violate
	// the store's cross-account item ownership constraint.
	second.Chars[0].Equip = [16]model.Item{}
	second.Chars[0].Inv = [64]model.Item{}
	second.Cargo = [128]model.Item{}
	second.Chars[0].Score = &model.Score{Version: model.ScoreVersion, Level: 0, MaxHP: 100, CurHP: 100}
	if err := writer.CreateAccount(&second); err != nil {
		t.Fatal(err)
	}
	ranking, err := db.Ranking(ctx)
	if err != nil || len(ranking) != 2 || ranking[0].Name != "Ascended" || ranking[1].Name != "Knight" {
		t.Fatalf("ranking order: %+v %v", ranking, err)
	}
	encoded, _ := json.Marshal(ranking)
	if strings.Contains(string(encoded), "passwordHash") || strings.Contains(string(encoded), "WebPlayer") {
		t.Fatal("ranking leaked private account data")
	}
}

// Each request owns the cargo that CreateAccount replaces after the INSERT.
func verifyConcurrentRegistration(t *testing.T, db *Database, seed model.Account, name string) {
	t.Helper()
	seed.Name = name
	seed.Cargo = [model.MaxCargo]model.Item{}
	var successes, duplicates atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func(candidate model.Account) {
			defer wg.Done()
			<-start
			err := db.CreateAccount(&candidate)
			switch {
			case err == nil:
				successes.Add(1)
				if !account.ValidStarterCargo(&candidate.Cargo) {
					t.Error("winner did not receive starter cargo")
				}
			case errors.Is(err, store.ErrAccountExists):
				duplicates.Add(1)
				if candidate.Cargo != seed.Cargo {
					t.Error("duplicate received cargo")
				}
			default:
				t.Error(err)
			}
		}(seed)
	}
	close(start)
	wg.Wait()
	if successes.Load() != 1 || duplicates.Load() != 7 {
		t.Fatalf("duplicate race: successes=%d duplicates=%d", successes.Load(), duplicates.Load())
	}
	t.Logf("concurrent insert: successes=%d duplicates=%d", successes.Load(), duplicates.Load())
}

// Each column of accounts needs a rule in the registration trigger or a reason
// to have none. The two timestamps have no effect on the game or its history.
func testRegistrationColumns(t *testing.T, ctx context.Context, db *Database, a model.Account) {
	t.Helper()
	a.Name, a.Cargo = "BadPlayer", [model.MaxCargo]model.Item{}
	payload, err := json.Marshal(&a)
	if err != nil {
		t.Fatal(err)
	}
	for column, value := range map[string]string{"version": "2", "history_gold": "1000"} {
		_, err := db.pool.Exec(ctx, "INSERT INTO accounts(name_key,payload,"+column+") VALUES('badplayer',$1::jsonb,"+value+")", string(payload))
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
			t.Errorf("the registration role selected %s: %v", column, err)
		}
	}
	rows, err := db.pool.Query(ctx, `SELECT attname::text FROM pg_attribute WHERE attrelid='accounts'::regclass AND attnum>0 AND NOT attisdropped ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	slices.Sort(columns)
	if want := []string{"created_at", "history_gold", "name_key", "payload", "updated_at", "version"}; err != nil || !slices.Equal(columns, want) {
		t.Errorf("columns of accounts=%v, the registration rules cover %v: %v", columns, want, err)
	}
}

// testRestrictedPrivileges compares every right of the role with the
// documented set, so a new table or definer function cannot open by accident.
func testRestrictedPrivileges(t *testing.T, ctx context.Context, owner *pgxpool.Pool) {
	t.Helper()
	rows, err := owner.Query(ctx, `
		SELECT c.relname || ' ' || p.name FROM pg_class c
			CROSS JOIN unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE','TRUNCATE','REFERENCES','TRIGGER']) p(name)
			WHERE c.relnamespace='public'::regnamespace AND c.relkind IN ('r','p','v','m','f')
				AND CASE WHEN p.name IN ('SELECT','INSERT','UPDATE','REFERENCES')
					THEN has_any_column_privilege('wyd_player',c.oid,p.name) ELSE has_table_privilege('wyd_player',c.oid,p.name) END
		UNION ALL SELECT c.relname || ' SEQUENCE' FROM pg_class c
			WHERE c.relnamespace='public'::regnamespace
				AND CASE WHEN c.relkind='S' THEN has_sequence_privilege('wyd_player',c.oid,'USAGE,SELECT,UPDATE') END
		UNION ALL SELECT f.proname || ' DEFINER' FROM pg_proc f
			WHERE f.pronamespace='public'::regnamespace AND f.prosecdef AND has_function_privilege('wyd_player',f.oid,'EXECUTE')`)
	if err != nil {
		t.Fatal(err)
	}
	granted, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(granted)
	want := []string{
		"accounts INSERT", "accounts SELECT", "payment_orders SELECT",
		"player_character_progression SELECT", "player_guild_mark_targets SELECT", "player_public_guilds SELECT",
		"web_auth_limits DELETE", "web_auth_limits INSERT", "web_auth_limits SELECT", "web_auth_limits UPDATE",
		"wyd_change_account_password DEFINER", "wyd_complete_password_reset DEFINER", "wyd_password_reset_account DEFINER",
		"wyd_request_password_reset DEFINER", "wyd_request_payment_order DEFINER", "wyd_set_registration_email DEFINER",
	}
	if !slices.Equal(granted, want) {
		t.Errorf("rights of wyd_player=%v, want %v", granted, want)
	}
}
