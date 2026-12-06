package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	contabaseDB "github.com/contabase-app/contabase/internal/database"
	"github.com/contabase-app/contabase/internal/services"
)

// createSyntheticBeta10Backup builds a disposable schema-83 database with the
// investment shapes that existed before the Beta 11 patrimony integration:
// manual positions without closures, purchases before and after the observed
// position, a same-day ambiguity, an unsettled withdrawal and a second
// workspace. It never uses real data.
func createSyntheticBeta10Backup(t *testing.T, dbPath string) {
	t.Helper()
	seed := createRestoreTestDB(t, dbPath, "beta10")
	if err := seed.Close(); err != nil {
		t.Fatalf("close schema 77 seed: %v", err)
	}

	// Run the current migrations first, then remove only the schema-84 objects
	// and marker so the candidate is a structurally valid Beta 10 schema.
	dbs, err := contabaseDB.OpenRuntimeDBs("file:" + dbPath)
	if err != nil {
		t.Fatalf("migrate synthetic candidate: %v", err)
	}
	if err := dbs.Close(); err != nil {
		t.Fatalf("close migrated candidate: %v", err)
	}

	db, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatalf("open synthetic candidate: %v", err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	for _, statement := range []string{
		`DROP TRIGGER IF EXISTS trg_accounts_investment_type_guard`,
		`DROP TRIGGER IF EXISTS trg_accounts_investment_source_guard`,
		`DROP TRIGGER IF EXISTS trg_accounts_investment_source_insert`,
		`DROP TABLE IF EXISTS investment_valuation_closures`,
		`DROP TABLE IF EXISTS investment_account_coverage_confirmations`,
		`ALTER TABLE accounts DROP COLUMN investment_valuation_source`,
		`DELETE FROM schema_migrations WHERE version = 84`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("downgrade synthetic candidate (%s): %v", statement, err)
		}
	}

	statements := []string{
		`INSERT INTO workspaces (id, name) VALUES ('beta10-edge-ws', 'Beta 10 Edge')`,
		`INSERT INTO workspaces (id, name) VALUES ('beta10-other-ws', 'Beta 10 Other')`,
		`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES ('beta10-edge-ws','restore-user','ADMIN'),('beta10-other-ws','restore-user','ADMIN')`,
		`INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance) VALUES ('b10-inv-a','restore-workspace','Banco A','INVESTMENT',250000,250000)`,
		`INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance) VALUES ('b10-inv-b','restore-workspace','Banco B','INVESTMENT',300000,300000)`,
		`INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance) VALUES ('b10-inv-edge','beta10-edge-ws','Banco Edge','INVESTMENT',100000,100000)`,
		`INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance) VALUES ('b10-inv-other','beta10-other-ws','Banco Other','INVESTMENT',100000,100000)`,
		`INSERT INTO investments (id, workspace_id, account_id, name, institution, kind, principal_cents, tax_regime, applied_date, yield_note, status, created_by, created_at, updated_at)
		 VALUES ('b10-cdb','restore-workspace','b10-inv-a','CDB legado','Banco A','CDB',100000,'IR_REGRESSIVO','2026-01-10','', 'ATIVA','restore-user',100,100)`,
		`INSERT INTO investments (id, workspace_id, account_id, name, institution, kind, principal_cents, tax_regime, applied_date, yield_note, status, created_by, created_at, updated_at)
		 VALUES ('b10-tesouro','restore-workspace','b10-inv-b','Tesouro legado','Banco B','Tesouro',200000,'IR_REGRESSIVO','2026-02-10','', 'ATIVA','restore-user',100,100)`,
		`INSERT INTO investments (id, workspace_id, account_id, name, institution, kind, principal_cents, tax_regime, applied_date, yield_note, status, created_by, created_at, updated_at)
		 VALUES ('b10-ambiguous','beta10-edge-ws','b10-inv-edge','CDB mesmo dia','Banco Edge','CDB',50000,'IR_REGRESSIVO','2026-03-01','', 'ATIVA','restore-user',100,100)`,
		`INSERT INTO investments (id, workspace_id, account_id, name, institution, kind, principal_cents, tax_regime, applied_date, yield_note, status, created_by, created_at, updated_at)
		 VALUES ('b10-withdrawal','beta10-edge-ws','b10-inv-edge','CDB com resgate','Banco Edge','CDB',80000,'IR_REGRESSIVO','2026-04-01','', 'ATIVA','restore-user',100,100)`,
		`INSERT INTO investments (id, workspace_id, account_id, name, institution, kind, principal_cents, tax_regime, applied_date, yield_note, status, created_by, created_at, updated_at)
		 VALUES ('b10-other','beta10-other-ws','b10-inv-other','LCI outra workspace','Banco Other','LCI',90000,'ISENTO_PF','2026-01-05','', 'ATIVA','restore-user',100,100)`,
		`INSERT INTO investment_purchases (id, workspace_id, investment_id, purchase_date, principal_cents, note_reference, kind, institution, tax_regime, conditions_note, conditions_source, is_initial, created_by, created_at)
		 VALUES ('b10-cdb-extra','restore-workspace','b10-cdb','2026-03-01',15000,'','CDB','Banco A','IR_REGRESSIVO','','RECORDED',0,'restore-user',200)`,
		`INSERT INTO investment_valuations (id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		 VALUES ('b10-cdb-pos','restore-workspace','b10-cdb','2026-02-01',108400,'restore-user',300)`,
		`INSERT INTO investment_valuations (id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		 VALUES ('b10-tesouro-pos','restore-workspace','b10-tesouro','2026-02-20',205000,'restore-user',300)`,
		`INSERT INTO investment_valuations (id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		 VALUES ('b10-ambiguous-pos','beta10-edge-ws','b10-ambiguous','2026-03-01',50500,'restore-user',300)`,
		`INSERT INTO investment_valuations (id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		 VALUES ('b10-withdrawal-pos','beta10-edge-ws','b10-withdrawal','2026-04-10',85000,'restore-user',300)`,
		`INSERT INTO investment_valuations (id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		 VALUES ('b10-other-pos','beta10-other-ws','b10-other','2026-02-01',91000,'restore-user',300)`,
		`INSERT INTO investment_withdrawals (id, workspace_id, investment_id, withdrawal_date, received_cents, mode, created_by, request_id, note, created_at)
		 VALUES ('b10-withdraw','beta10-edge-ws','b10-withdrawal','2026-05-01',20000,'PARTIAL','restore-user','11111111-1111-4111-8111-111111111111','',400)`,
		`INSERT INTO investment_withdrawal_allocations (workspace_id, investment_id, withdrawal_id, purchase_id, received_cents, principal_cents, closes_purchase)
		 VALUES ('beta10-edge-ws','b10-withdrawal','b10-withdraw','initial:b10-withdrawal',20000,20000,0)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed synthetic Beta 10 data (%s): %v", statement, err)
		}
	}
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatalf("checkpoint synthetic candidate: %v", err)
	}
}

func TestAdminImportBackupBeta10LegacyPositions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	dbPath := filepath.Join(dir, "current.db")
	current := createRestoreTestServerRuntime(t, dbPath, "current")
	candidatePath := filepath.Join(dir, "beta10-backup.db")
	createSyntheticBeta10Backup(t, candidatePath)

	result, refreshed, err := restoreAdminBackupFromFile(current, "file:"+dbPath, dbPath, candidatePath, contabaseDB.OpenRuntimeDBs, func(dbs *contabaseDB.RuntimeDBs) (*serverRuntime, error) {
		return startServerRuntime(dbs, serverRuntimeOptions{})
	})
	if err != nil {
		t.Fatalf("import synthetic Beta 10 backup: %v", err)
	}
	if result.RolledBack {
		t.Fatal("valid Beta 10 candidate reported rollback")
	}
	if refreshed == nil {
		t.Fatal("import returned no runtime")
	}
	defer refreshed.Close()

	if err := validateSQLiteIntegrity(refreshed.DBs.DB); err != nil {
		t.Fatalf("restored integrity: %v", err)
	}
	if err := validateSQLiteForeignKeys(refreshed.DBs.DB); err != nil {
		t.Fatalf("restored foreign keys: %v", err)
	}
	var schemaVersion int
	if err := refreshed.DBs.DB.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil || schemaVersion != 84 {
		t.Fatalf("schema=%d err=%v", schemaVersion, err)
	}
	var closures int
	if err := refreshed.DBs.DB.QueryRow(`SELECT COUNT(*) FROM investment_valuation_closures`).Scan(&closures); err != nil || closures != 0 {
		t.Fatalf("closures fabricated during import=%d err=%v", closures, err)
	}

	evaluations, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), refreshed.DBs.DB, "restore-workspace", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	main := map[string]services.InvestmentPositionEvaluation{}
	for id, position := range evaluations.Investments {
		main[id] = position
	}
	cdb := main["b10-cdb"]
	if !cdb.Available || cdb.ValueCents != 123400 || cdb.RegisteredCents != 108400 || cdb.PrincipalCents != 115000 {
		t.Fatalf("legacy CDB position=%+v", cdb)
	}
	if cdb.Status != services.InvestmentPositionAdjusted {
		t.Fatalf("legacy CDB status=%s", cdb.Status)
	}
	tesouro := main["b10-tesouro"]
	if !tesouro.Available || tesouro.ValueCents != 205000 || tesouro.Kind != "Tesouro" {
		t.Fatalf("legacy Tesouro position=%+v", tesouro)
	}
	portfolio, err := evaluations.Portfolio()
	if err != nil {
		t.Fatal(err)
	}
	if portfolio.ConfirmedCount != 2 || portfolio.ConfirmedValue != 328400 || portfolio.Capital != 315000 {
		t.Fatalf("imported portfolio=%+v", portfolio)
	}
	if !portfolio.VariationAvailable || portfolio.NominalVariation != 13400 {
		t.Fatalf("imported valuation=%+v", portfolio)
	}
	if portfolio.Types["CDB"] != 123400 || portfolio.Types["Tesouro"] != 205000 {
		t.Fatalf("legacy type distribution=%+v", portfolio.Types)
	}
	for _, account := range evaluations.Accounts {
		if account.AccountType != "INVESTMENT" {
			continue
		}
		if account.EffectiveSource != services.InvestmentValuationSourceFinancial || account.ValueCents != account.FinancialCents {
			t.Fatalf("unconfirmed coverage changed the account source: %+v", account)
		}
	}

	edge, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), refreshed.DBs.DB, "beta10-edge-ws", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if position := edge.Investments["b10-ambiguous"]; position.Available {
		t.Fatalf("same-day ambiguity was evaluated artificially: %+v", position)
	}
	if position := edge.Investments["b10-withdrawal"]; position.Available {
		t.Fatalf("unsettled withdrawal was evaluated artificially: %+v", position)
	}

	other, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), refreshed.DBs.DB, "beta10-other-ws", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Investments) != 1 || other.Investments["b10-other"].ValueCents != 91000 {
		t.Fatalf("workspace isolation=%+v", other.Investments)
	}
	if _, leaked := main["b10-other"]; leaked {
		t.Fatal("another workspace investment leaked into the main evaluation")
	}

	var transactions, adjustments int
	var balanceA, balanceB int64
	if err := refreshed.DBs.DB.QueryRow(`SELECT
		(SELECT COUNT(*) FROM transactions),
		(SELECT COUNT(*) FROM account_balance_adjustments),
		(SELECT current_balance FROM accounts WHERE id='b10-inv-a'),
		(SELECT current_balance FROM accounts WHERE id='b10-inv-b')`).Scan(&transactions, &adjustments, &balanceA, &balanceB); err != nil {
		t.Fatal(err)
	}
	if transactions != 0 || adjustments != 0 || balanceA != 250000 || balanceB != 300000 {
		t.Fatalf("import/evaluation changed financial state: tx=%d adj=%d a=%d b=%d", transactions, adjustments, balanceA, balanceB)
	}
}

// beta10RealFixturePath locates the private, synthetic Beta 10 backup. The
// fixture is export-ignored (*.db), so the sanitized public snapshot cannot
// contain it. The private Gitea runner keeps the approved checkout at
// GITHUB_WORKSPACE; public snapshots skip this private-only regression.
func beta10RealFixturePath() string {
	relative := filepath.Join("testdata", "beta10-synthetic", "contabase-beta10-synthetic.db")
	if _, err := os.Stat(relative); err == nil {
		return relative
	}
	if workspace := os.Getenv("GITHUB_WORKSPACE"); workspace != "" {
		candidate := filepath.Join(workspace, "cmd", "server", "testdata", "beta10-synthetic", "contabase-beta10-synthetic.db")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// TestAdminImportBackupBeta10RealFixture imports the T1-A fixture generated by
// the official v1.0.0-beta.10 binary (not by the Beta 11 schema downgrade
// helper). The fixture and its provenance live in testdata/beta10-synthetic.
func TestAdminImportBackupBeta10RealFixture(t *testing.T) {
	fixturePath := beta10RealFixturePath()
	if fixturePath == "" {
		t.Skip("Beta 10 real fixture is private and export-ignored; run from the private checkout")
	}
	fixture, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read Beta 10 fixture: %v", err)
	}
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	dbPath := filepath.Join(dir, "current.db")
	current := createRestoreTestServerRuntime(t, dbPath, "current")
	candidatePath := filepath.Join(dir, "beta10-real-fixture.db")
	if err := os.WriteFile(candidatePath, fixture, 0o600); err != nil {
		t.Fatalf("write Beta 10 fixture candidate: %v", err)
	}

	result, refreshed, err := restoreAdminBackupFromFile(current, "file:"+dbPath, dbPath, candidatePath, contabaseDB.OpenRuntimeDBs, func(dbs *contabaseDB.RuntimeDBs) (*serverRuntime, error) {
		return startServerRuntime(dbs, serverRuntimeOptions{})
	})
	if err != nil {
		t.Fatalf("import real Beta 10 fixture: %v", err)
	}
	if result.RolledBack {
		t.Fatal("valid Beta 10 fixture reported rollback")
	}
	if refreshed == nil {
		t.Fatal("import returned no runtime")
	}
	defer refreshed.Close()

	if err := validateSQLiteIntegrity(refreshed.DBs.DB); err != nil {
		t.Fatalf("restored integrity: %v", err)
	}
	if err := validateSQLiteForeignKeys(refreshed.DBs.DB); err != nil {
		t.Fatalf("restored foreign keys: %v", err)
	}
	var schemaVersion int
	if err := refreshed.DBs.DB.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil || schemaVersion != 84 {
		t.Fatalf("schema=%d err=%v", schemaVersion, err)
	}
	var closures, confirmations int
	if err := refreshed.DBs.DB.QueryRow(`SELECT
		(SELECT COUNT(*) FROM investment_valuation_closures),
		(SELECT COUNT(*) FROM investment_account_coverage_confirmations)`).Scan(&closures, &confirmations); err != nil {
		t.Fatal(err)
	}
	if closures != 0 || confirmations != 0 {
		t.Fatalf("fabricated closures=%d confirmations=%d", closures, confirmations)
	}

	const mainWS = "fe1c50cf-4b9e-45d2-b4ca-2501cedf4c7a"
	const otherWS = "beta10-other-ws"
	main, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), refreshed.DBs.DB, mainWS, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cdb := main.Investments["b10-cdb"]
	if !cdb.Available || cdb.ValueCents != 123400 || cdb.RegisteredCents != 108400 || cdb.PrincipalCents != 115000 {
		t.Fatalf("legacy CDB position=%+v", cdb)
	}
	if cdb.Status != services.InvestmentPositionAdjusted {
		t.Fatalf("legacy CDB status=%s", cdb.Status)
	}
	tesouro := main.Investments["b10-tesouro"]
	if !tesouro.Available || tesouro.ValueCents != 205000 || tesouro.Kind != "Tesouro" {
		t.Fatalf("legacy Tesouro position=%+v", tesouro)
	}
	if position := main.Investments["b10-withdrawal"]; position.Available {
		t.Fatalf("unsettled withdrawal was evaluated artificially: %+v", position)
	}
	portfolio, err := main.Portfolio()
	if err != nil {
		t.Fatal(err)
	}
	if portfolio.ConfirmedCount != 2 || portfolio.ConfirmedValue != 328400 || portfolio.Capital != 395000 || portfolio.ApplicationCount != 3 {
		t.Fatalf("imported portfolio=%+v", portfolio)
	}
	if portfolio.VariationAvailable {
		t.Fatalf("unsettled withdrawal should keep variation unavailable: %+v", portfolio)
	}
	if portfolio.Types["CDB"] != 123400 || portfolio.Types["Tesouro"] != 205000 {
		t.Fatalf("legacy type distribution=%+v", portfolio.Types)
	}
	for _, account := range main.Accounts {
		if account.AccountType != "INVESTMENT" {
			continue
		}
		if account.EffectiveSource != services.InvestmentValuationSourceFinancial || account.ValueCents != account.FinancialCents {
			t.Fatalf("unconfirmed coverage changed the account source: %+v", account)
		}
	}
	other, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), refreshed.DBs.DB, otherWS, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Investments) != 1 || other.Investments["b10-other"].ValueCents != 91000 {
		t.Fatalf("workspace isolation=%+v", other.Investments)
	}
	if _, leaked := main.Investments["b10-other"]; leaked {
		t.Fatal("another workspace investment leaked into the main evaluation")
	}

	var accounts, investments, purchases, valuations, withdrawals, allocations int
	var balanceA, balanceB, balanceOther int64
	if err := refreshed.DBs.DB.QueryRow(`SELECT
		(SELECT COUNT(*) FROM accounts),
		(SELECT COUNT(*) FROM investments),
		(SELECT COUNT(*) FROM investment_purchases),
		(SELECT COUNT(*) FROM investment_valuations),
		(SELECT COUNT(*) FROM investment_withdrawals),
		(SELECT COUNT(*) FROM investment_withdrawal_allocations),
		(SELECT current_balance FROM accounts WHERE id='b10-inv-a'),
		(SELECT current_balance FROM accounts WHERE id='b10-inv-b'),
		(SELECT current_balance FROM accounts WHERE id='b10-inv-other')`).Scan(
		&accounts, &investments, &purchases, &valuations, &withdrawals, &allocations,
		&balanceA, &balanceB, &balanceOther); err != nil {
		t.Fatal(err)
	}
	if accounts != 3 || investments != 4 || purchases != 5 || valuations != 4 || withdrawals != 1 || allocations != 1 {
		t.Fatalf("fixture counts changed: accounts=%d investments=%d purchases=%d valuations=%d withdrawals=%d allocations=%d",
			accounts, investments, purchases, valuations, withdrawals, allocations)
	}
	if balanceA != 250000 || balanceB != 300000 || balanceOther != 100000 {
		t.Fatalf("fixture balances changed: a=%d b=%d other=%d", balanceA, balanceB, balanceOther)
	}
}
