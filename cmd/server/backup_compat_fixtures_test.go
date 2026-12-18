package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/services"
)

const backupCompatTestPassword = "SyntheticPass!2026"
const backupCompatTestEmail = "admin@synthetic.test"
const backupCompatTestSetupToken = "synthetic-setup-token-0123456789abcdefghijklmnopqrstuvwxyz"

type backupCompatProvenance struct {
	FixtureID                   string                 `json:"fixture_id"`
	ApplicationVersion          string                 `json:"application_version"`
	SourceCommit                string                 `json:"source_commit"`
	SchemaVersion               int                    `json:"schema_version"`
	BackupFormat                string                 `json:"backup_format"`
	FixtureFormat               string                 `json:"fixture_format"`
	FixtureSQL                  string                 `json:"fixture_sql"`
	FixtureSQLSHA256            string                 `json:"fixture_sql_sha256"`
	SourceSyntheticBackupSHA256 string                 `json:"source_synthetic_backup_sha256"`
	SyntheticOnly               bool                   `json:"synthetic_only"`
	GenerationProcedure         string                 `json:"generation_procedure"`
	ExpectedSchemaVersionAfter  int                    `json:"expected_schema_version_after_import"`
	ExpectedCounts              map[string]int         `json:"expected_counts"`
	ExpectedInvariants          backupCompatInvariants `json:"expected_invariants"`
}

type backupCompatInvariants struct {
	SumAccountBalancesCents         int64  `json:"sum_account_balances_cents"`
	SumTransactionsCents            int64  `json:"sum_transactions_cents"`
	IntegrityCheck                  string `json:"integrity_check"`
	ForeignKeyViolations            int    `json:"foreign_key_violations"`
	FabricatedClosures              int    `json:"fabricated_closures"`
	FabricatedCoverageConfirmations int    `json:"fabricated_coverage_confirmations"`
}

type backupCompatFixture struct {
	Name       string
	Dir        string
	SQLPath    string
	Provenance backupCompatProvenance
}

var backupCompatFixtureNames = []string{
	"v1.0.0-beta.9",
	"v1.0.0-beta.10",
	"v1.0.0-beta.11",
	"v1.0.0-beta.12",
}

func loadBackupCompatFixture(t *testing.T, name string) backupCompatFixture {
	t.Helper()
	dir := filepath.Join("testdata", "backup-compat", name)
	provenancePath := filepath.Join(dir, "provenance.json")
	data, err := os.ReadFile(provenancePath)
	if err != nil {
		t.Fatalf("read fixture provenance %s: %v", name, err)
	}
	var p backupCompatProvenance
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("parse fixture provenance %s: %v", name, err)
	}
	if !p.SyntheticOnly {
		t.Fatalf("fixture %s is not marked synthetic_only", name)
	}
	if p.SchemaVersion <= 0 || p.ExpectedSchemaVersionAfter <= 0 {
		t.Fatalf("fixture %s has invalid schema provenance", name)
	}
	if len(p.SourceCommit) != 40 {
		t.Fatalf("fixture %s has invalid source commit %q", name, p.SourceCommit)
	}
	if p.FixtureSQL == "" || filepath.Base(p.FixtureSQL) != p.FixtureSQL {
		t.Fatalf("fixture %s has unsafe SQL fixture path %q", name, p.FixtureSQL)
	}
	sqlPath := filepath.Join(dir, p.FixtureSQL)
	sqlBytes, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatalf("read fixture SQL %s: %v", name, err)
	}
	sum := sha256.Sum256(sqlBytes)
	if got := hex.EncodeToString(sum[:]); got != p.FixtureSQLSHA256 {
		t.Fatalf("fixture %s SQL checksum = %s, want %s", name, got, p.FixtureSQLSHA256)
	}
	return backupCompatFixture{Name: name, Dir: dir, SQLPath: sqlPath, Provenance: p}
}

func loadAllBackupCompatFixtures(t *testing.T) []backupCompatFixture {
	t.Helper()
	fixtures := make([]backupCompatFixture, 0, len(backupCompatFixtureNames))
	for _, name := range backupCompatFixtureNames {
		fixtures = append(fixtures, loadBackupCompatFixture(t, name))
	}
	return fixtures
}

func buildBackupCompatFixtureDB(t *testing.T, fixture backupCompatFixture, destPath string) string {
	t.Helper()
	sqlBytes, err := os.ReadFile(fixture.SQLPath)
	if err != nil {
		t.Fatalf("read fixture SQL %s: %v", fixture.Name, err)
	}
	_ = os.Remove(destPath)
	_ = os.Remove(destPath + "-wal")
	_ = os.Remove(destPath + "-shm")
	db, err := sql.Open("sqlite", "file:"+destPath)
	if err != nil {
		t.Fatalf("open fixture destination %s: %v", fixture.Name, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		db.Close()
		t.Fatalf("apply fixture SQL %s: %v", fixture.Name, err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture DB %s: %v", fixture.Name, err)
	}
	assertFixtureInputState(t, destPath, fixture)
	return destPath
}

func assertFixtureInputState(t *testing.T, dbPath string, fixture backupCompatFixture) {
	t.Helper()
	db := openBackupCompatTestDB(t, dbPath)
	defer db.Close()
	var schemaVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil {
		t.Fatalf("fixture %s schema version: %v", fixture.Name, err)
	}
	if schemaVersion != fixture.Provenance.SchemaVersion {
		t.Fatalf("fixture %s schema = %d, want %d", fixture.Name, schemaVersion, fixture.Provenance.SchemaVersion)
	}
	assertIntegrityAndForeignKeys(t, db, fixture.Name+" input")
	assertExpectedCounts(t, db, fixture.Provenance.ExpectedCounts, fixture.Name+" input")
}

func openBackupCompatTestDB(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatalf("open test DB %s: %v", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		t.Fatalf("ping test DB %s: %v", dbPath, err)
	}
	return db
}

func assertIntegrityAndForeignKeys(t *testing.T, db *sql.DB, label string) {
	t.Helper()
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("%s integrity_check = %q err=%v", label, integrity, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("%s foreign_key_check: %v", label, err)
	}
	defer rows.Close()
	if rows.Next() {
		t.Fatalf("%s foreign_key_check reported violations", label)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s foreign_key_check rows: %v", label, err)
	}
}

func assertExpectedCounts(t *testing.T, db *sql.DB, expected map[string]int, label string) {
	t.Helper()
	for table, want := range expected {
		if !safeTableNameForTest(table) {
			t.Fatalf("%s invalid expected table name %q", label, table)
		}
		var exists int
		if err := db.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			t.Fatalf("%s inspect table %s: %v", label, table, err)
		}
		if exists != 1 {
			if want == 0 {
				continue
			}
			t.Fatalf("%s table %s missing; want count %d", label, table, want)
		}
		var got int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&got); err != nil {
			t.Fatalf("%s count %s: %v", label, table, err)
		}
		if got != want {
			t.Fatalf("%s count %s = %d, want %d", label, table, got, want)
		}
	}
}

func safeTableNameForTest(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && r != '_' {
			return false
		}
	}
	return true
}

func assertRestoredDatabase(t *testing.T, dbPath string, fixture backupCompatFixture) {
	t.Helper()
	db := openBackupCompatTestDB(t, dbPath)
	defer db.Close()
	var schemaVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil {
		t.Fatalf("restored %s schema version: %v", fixture.Name, err)
	}
	if schemaVersion != fixture.Provenance.ExpectedSchemaVersionAfter {
		t.Fatalf("restored %s schema = %d, want %d", fixture.Name, schemaVersion, fixture.Provenance.ExpectedSchemaVersionAfter)
	}
	assertIntegrityAndForeignKeys(t, db, "restored "+fixture.Name)
	assertExpectedCounts(t, db, fixture.Provenance.ExpectedCounts, "restored "+fixture.Name)

	inv := fixture.Provenance.ExpectedInvariants
	var sumBalances, sumTransactions int64
	if err := db.QueryRow(`SELECT COALESCE(SUM(current_balance),0) FROM accounts`).Scan(&sumBalances); err != nil {
		t.Fatalf("restored %s sum balances: %v", fixture.Name, err)
	}
	if sumBalances != inv.SumAccountBalancesCents {
		t.Fatalf("restored %s sum balances = %d, want %d", fixture.Name, sumBalances, inv.SumAccountBalancesCents)
	}
	if err := db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM transactions`).Scan(&sumTransactions); err != nil {
		t.Fatalf("restored %s sum transactions: %v", fixture.Name, err)
	}
	if sumTransactions != inv.SumTransactionsCents {
		t.Fatalf("restored %s sum transactions = %d, want %d", fixture.Name, sumTransactions, inv.SumTransactionsCents)
	}

	// Verify representative records, workspace isolation and preserved settings.
	for _, query := range []string{
		`SELECT COUNT(*) FROM workspaces WHERE id='synth-ws-biz' AND type='business' AND theme_token='azul'`,
		`SELECT (COUNT(*)=2) FROM users WHERE email IN ('admin@synthetic.test','manager@synthetic.test') AND status='active'`,
		`SELECT (COUNT(*)=2) FROM workspace_members WHERE role='ADMIN'`,
		`SELECT (COUNT(*)=1) FROM workspace_members WHERE workspace_id='synth-ws-biz' AND role='MANAGER'`,
		`SELECT (COUNT(*)=1) FROM workspace_members WHERE role='USER' AND user_id='synth-user-2'`,
		`SELECT COUNT(*) FROM accounts WHERE id='synth-acc-check' AND current_balance=123456`,
		`SELECT COUNT(*) FROM credit_cards WHERE id='synth-card' AND credit_limit=500000 AND default_payment_account_id='synth-acc-check'`,
		`SELECT COUNT(*) FROM invoices WHERE id='synth-invoice' AND status='PAID' AND paid_amount=30000`,
		`SELECT COUNT(*) FROM invoice_payments WHERE id='synth-invpay' AND amount_cents=30000`,
		`SELECT COUNT(*) FROM recurring_rules WHERE id='synth-rule' AND total_occurrences=12`,
		`SELECT COUNT(*) FROM cost_limits WHERE id='synth-limit' AND max_amount_monthly=100000`,
		`SELECT COUNT(*) FROM user_notifications WHERE id='synth-notif'`,
		`SELECT COUNT(*) FROM transactions WHERE id='synth-tx-transfer' AND destination_account_id='synth-acc-sav' AND type='TRANSFER'`,
		`SELECT COUNT(*) FROM transactions WHERE id='synth-tx-installment' AND installment_number=1 AND total_installments=3`,
		`SELECT COUNT(*) FROM investments WHERE id='synth-biz-inv' AND workspace_id='synth-ws-biz'`,
		`SELECT COUNT(*) FROM investments WHERE id='synth-cdb' AND workspace_id<>'synth-ws-biz'`,
	} {
		var count int
		if err := db.QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("restored %s query %q: %v", fixture.Name, query, err)
		}
		if count != 1 {
			t.Fatalf("restored %s query %q = %d, want 1", fixture.Name, query, count)
		}
	}

	// Preserve legacy investment evaluation without fabricating closures.
	ctx := context.Background()
	var personalWorkspaceID string
	if err := db.QueryRow(`SELECT id FROM workspaces WHERE name='Espaço Synthetic' AND type='personal'`).Scan(&personalWorkspaceID); err != nil {
		t.Fatalf("restored %s find personal workspace: %v", fixture.Name, err)
	}
	if personalWorkspaceID == "" || personalWorkspaceID == "synth-ws-biz" {
		t.Fatalf("restored %s invalid personal workspace %q", fixture.Name, personalWorkspaceID)
	}
	evals, err := services.ReadWorkspaceInvestmentEvaluations(ctx, db, personalWorkspaceID, timeNowForBackupTest())
	if err != nil {
		t.Fatalf("restored %s investment evaluation: %v", fixture.Name, err)
	}
	cdb := evals.Investments["synth-cdb"]
	if fixture.Provenance.SchemaVersion == 83 {
		if !cdb.Available || cdb.ValueCents != 123400 || cdb.PrincipalCents != 115000 {
			t.Fatalf("restored %s legacy CDB position = %+v", fixture.Name, cdb)
		}
	} else if cdb.RegisteredCents != 108400 || cdb.PrincipalCents != 115000 {
		// Schema 84 fixtures preserve the recorded closure and all values;
		// availability remains governed by the existing conservative rules.
		t.Fatalf("restored %s schema84 CDB position = %+v", fixture.Name, cdb)
	}
	tesouro := evals.Investments["synth-tesouro"]
	if !tesouro.Available || tesouro.ValueCents != 205000 {
		t.Fatalf("restored %s legacy Tesouro position = %+v", fixture.Name, tesouro)
	}
	if withdraw := evals.Investments["synth-withdraw"]; withdraw.Available {
		t.Fatalf("restored %s unsettled withdrawal became available: %+v", fixture.Name, withdraw)
	}
	biz, err := services.ReadWorkspaceInvestmentEvaluations(ctx, db, "synth-ws-biz", timeNowForBackupTest())
	if err != nil {
		t.Fatalf("restored %s business evaluation: %v", fixture.Name, err)
	}
	if len(biz.Investments) != 1 || biz.Investments["synth-biz-inv"].ValueCents != 91000 {
		t.Fatalf("restored %s business isolation = %+v", fixture.Name, biz.Investments)
	}
	if _, leaked := evals.Investments["synth-biz-inv"]; leaked {
		t.Fatalf("restored %s business investment leaked into personal workspace", fixture.Name)
	}
}

func timeNowForBackupTest() (t time.Time) {
	return time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
}

func writeBackupCompatV1Manifest(t *testing.T, dbPath, manifestPath, declaredFile string) {
	t.Helper()
	data, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read manifest candidate: %v", err)
	}
	db := openBackupCompatTestDB(t, dbPath)
	var schemaVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil {
		db.Close()
		t.Fatalf("read manifest candidate schema: %v", err)
	}
	db.Close()
	sum := sha256.Sum256(data)
	manifest := map[string]any{
		"version":        1,
		"file":           declaredFile,
		"size":           len(data),
		"sha256":         hex.EncodeToString(sum[:]),
		"schema_version": schemaVersion,
		"created_at":     1770000000,
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(manifestPath, encoded, 0o600); err != nil {
		t.Fatalf("write manifest %s: %v", manifestPath, err)
	}
}

func assertNoBackupValidationArtifacts(t *testing.T, dataDir string, baselinePreRestore int) {
	t.Helper()
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".contabase-import-") || strings.HasPrefix(name, ".contabase-bootstrap-restore-") {
			t.Fatalf("orphan upload staging left behind: %s", name)
		}
		if strings.HasSuffix(name, ".restore-journal") || strings.Contains(name, ".restore-current-") {
			t.Fatalf("restore journal/staging left behind: %s", name)
		}
	}
	currentPreRestore := countBackupCompatFiles(t, filepath.Join(dataDir, "backups", "pre-restore"))
	if currentPreRestore != baselinePreRestore {
		t.Fatalf("pre-restore backup count changed on rejected upload: before=%d after=%d", baselinePreRestore, currentPreRestore)
	}
}

func countBackupCompatFiles(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("read directory %s: %v", dir, err)
	}
	return len(entries)
}

func assertHostTargetState(t *testing.T, dataDir string, users, workspaces, accounts, transactions int) {
	t.Helper()
	db := openBackupCompatTestDB(t, filepath.Join(dataDir, "contabase.db"))
	defer db.Close()
	var gotUsers, gotWorkspaces, gotAccounts, gotTransactions int
	if err := db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM users),
		(SELECT COUNT(*) FROM workspaces),
		(SELECT COUNT(*) FROM accounts),
		(SELECT COUNT(*) FROM transactions)`).Scan(&gotUsers, &gotWorkspaces, &gotAccounts, &gotTransactions); err != nil {
		t.Fatalf("query target state: %v", err)
	}
	if gotUsers != users || gotWorkspaces != workspaces || gotAccounts != accounts || gotTransactions != transactions {
		t.Fatalf("target state changed: got users=%d workspaces=%d accounts=%d transactions=%d; want %d/%d/%d/%d",
			gotUsers, gotWorkspaces, gotAccounts, gotTransactions, users, workspaces, accounts, transactions)
	}
}

func TestBackupCompatibilityFixturesPresent(t *testing.T) {
	fixtures := loadAllBackupCompatFixtures(t)
	if len(fixtures) != len(backupCompatFixtureNames) {
		t.Fatalf("loaded %d fixtures, want %d", len(fixtures), len(backupCompatFixtureNames))
	}
	// Raw SQLite artifacts are deliberately forbidden in the public snapshot.
	if err := filepath.Walk("testdata/backup-compat", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".db" || ext == ".sqlite" || ext == ".sqlite3" || ext == ".b64" || ext == ".gz" || ext == ".zip" {
			t.Errorf("forbidden or opaque fixture artifact in backup-compat: %s", path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk backup fixtures: %v", err)
	}
	for _, fixture := range fixtures {
		dbPath := filepath.Join(t.TempDir(), "fixture-input.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
	}
}
