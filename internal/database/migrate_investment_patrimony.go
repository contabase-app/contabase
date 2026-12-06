package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Schema 84 introduces the patrimony display preference and the two append-only
// evidence families approved for B11-B. It performs no backfill: existing
// accounts keep a NULL preference (type default) and no confirmation or
// closure is fabricated for historical rows.
func migrateInvestmentPatrimony84(tx *sql.Tx) error {
	if err := preflightInvestmentPatrimony84(tx); err != nil {
		return err
	}
	if err := addColumnIfMissing(tx, "accounts", "investment_valuation_source",
		`TEXT CHECK (investment_valuation_source IS NULL OR investment_valuation_source IN ('FINANCIAL','PATRIMONY'))`); err != nil {
		return fmt.Errorf("add accounts.investment_valuation_source: %w", err)
	}
	for _, object := range investmentPatrimony84Objects() {
		if _, err := tx.Exec(object.ddl); err != nil {
			return fmt.Errorf("create %s: %w", object.name, err)
		}
	}
	if err := validateInvestmentPatrimony84Structure(tx); err != nil {
		return err
	}
	return nil
}

const (
	coverageCivilDateCheck = `CHECK(COALESCE(typeof(effective_date)='text' AND length(CAST(effective_date AS BLOB))=10 AND
	 effective_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND
	 CAST(substr(effective_date,1,4) AS INTEGER) BETWEEN 1 AND 9999 AND
	 CAST(substr(effective_date,6,2) AS INTEGER) BETWEEN 1 AND 12 AND
	 CAST(substr(effective_date,9,2) AS INTEGER) BETWEEN 1 AND CASE CAST(substr(effective_date,6,2) AS INTEGER)
	 WHEN 2 THEN 28+(CAST(substr(effective_date,1,4) AS INTEGER)%4=0 AND (CAST(substr(effective_date,1,4) AS INTEGER)%100!=0 OR CAST(substr(effective_date,1,4) AS INTEGER)%400=0))
	 WHEN 4 THEN 30 WHEN 6 THEN 30 WHEN 9 THEN 30 WHEN 11 THEN 30 ELSE 31 END,0)=1)`
	hexTokenCheck = `length(%s)=64 AND %s NOT GLOB '*[^0-9a-f]*'`
)

func investmentPatrimony84Objects() []cancellationSchemaObject {
	coverageTable := `CREATE TABLE IF NOT EXISTS investment_account_coverage_confirmations (
 workspace_id TEXT NOT NULL,
 account_id TEXT NOT NULL,
 id TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
 effective_date TEXT NOT NULL ` + coverageCivilDateCheck + `,
 confirmed_by TEXT NOT NULL,
 confirmed_at INTEGER NOT NULL CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 statement TEXT NOT NULL CHECK(statement IN ('ALL_RESOURCES_REPRESENTED','REVOKED')),
 evidence_version INTEGER NOT NULL CHECK(evidence_version=1),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json) AND json_type(evidence_json)='object'),
 coverage_token TEXT NOT NULL CHECK(` + fmt.Sprintf(hexTokenCheck, "coverage_token", "coverage_token") + `),
 PRIMARY KEY(workspace_id,account_id,version),
 UNIQUE(workspace_id,id),
 UNIQUE(workspace_id,request_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(account_id,workspace_id) REFERENCES accounts(id,workspace_id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(confirmed_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT
) WITHOUT ROWID`

	closureTable := `CREATE TABLE IF NOT EXISTS investment_valuation_closures (
 workspace_id TEXT NOT NULL,
 investment_id TEXT NOT NULL,
 valuation_id TEXT NOT NULL,
 version INTEGER NOT NULL CHECK(typeof(version)='integer' AND version>0),
 id TEXT NOT NULL,
 position_amount_cents INTEGER NOT NULL CHECK(typeof(position_amount_cents)='integer' AND position_amount_cents>=0),
 prior_operations_token TEXT NOT NULL CHECK(` + fmt.Sprintf(hexTokenCheck, "prior_operations_token", "prior_operations_token") + `),
 operation_decisions_json TEXT NOT NULL CHECK(json_valid(operation_decisions_json) AND json_type(operation_decisions_json)='array'),
 operations_fingerprint TEXT NOT NULL CHECK(` + fmt.Sprintf(hexTokenCheck, "operations_fingerprint", "operations_fingerprint") + `),
 evidence_json TEXT NOT NULL CHECK(json_valid(evidence_json) AND json_type(evidence_json)='object'),
 confirmed_by TEXT NOT NULL,
 confirmed_at INTEGER NOT NULL CHECK(typeof(confirmed_at)='integer' AND confirmed_at>0),
 request_id TEXT NOT NULL CHECK(length(request_id)=36),
 PRIMARY KEY(workspace_id,investment_id,valuation_id,version),
 UNIQUE(workspace_id,id),
 UNIQUE(workspace_id,request_id),
 FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(workspace_id,investment_id,valuation_id) REFERENCES investment_valuations(workspace_id,investment_id,id) ON DELETE RESTRICT ON UPDATE RESTRICT,
 FOREIGN KEY(confirmed_by) REFERENCES users(id) ON DELETE RESTRICT ON UPDATE RESTRICT
) WITHOUT ROWID`

	objects := []cancellationSchemaObject{
		{"table", "investment_account_coverage_confirmations", "investment_account_coverage_confirmations", coverageTable},
		{"table", "investment_valuation_closures", "investment_valuation_closures", closureTable},
		{"index", "idx_coverage84_account_date", "investment_account_coverage_confirmations", `CREATE INDEX idx_coverage84_account_date ON investment_account_coverage_confirmations(workspace_id,account_id,effective_date,version)`},
		{"index", "idx_closure84_valuation", "investment_valuation_closures", `CREATE INDEX idx_closure84_valuation ON investment_valuation_closures(workspace_id,investment_id,valuation_id,version)`},
		{"trigger", "trg_accounts_investment_type_guard", "accounts", `CREATE TRIGGER trg_accounts_investment_type_guard BEFORE UPDATE OF type ON accounts
 WHEN OLD.type='INVESTMENT' AND NEW.type<>'INVESTMENT'
  AND (EXISTS(SELECT 1 FROM investments i WHERE i.workspace_id=OLD.workspace_id AND i.account_id=OLD.id)
   OR EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c WHERE c.workspace_id=OLD.workspace_id AND c.account_id=OLD.id))
 BEGIN SELECT RAISE(ABORT,'investment account history prevents type change'); END`},
		{"trigger", "trg_accounts_investment_source_guard", "accounts", `CREATE TRIGGER trg_accounts_investment_source_guard BEFORE UPDATE OF type,investment_valuation_source ON accounts
 WHEN NEW.type<>'INVESTMENT' AND NEW.investment_valuation_source IS NOT NULL
 BEGIN SELECT RAISE(ABORT,'investment valuation source requires investment account'); END`},
		{"trigger", "trg_accounts_investment_source_insert", "accounts", `CREATE TRIGGER trg_accounts_investment_source_insert BEFORE INSERT ON accounts
 WHEN NEW.type<>'INVESTMENT' AND NEW.investment_valuation_source IS NOT NULL
 BEGIN SELECT RAISE(ABORT,'investment valuation source requires investment account'); END`},
		{"trigger", "trg_coverage84_collision", "investment_account_coverage_confirmations", `CREATE TRIGGER trg_coverage84_collision BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c
  WHERE c.workspace_id=NEW.workspace_id AND (c.id=NEW.id OR c.request_id=NEW.request_id))
  OR EXISTS(SELECT 1 FROM investment_account_coverage_confirmations c
  WHERE c.workspace_id=NEW.workspace_id AND c.account_id=NEW.account_id AND c.version=NEW.version)
 BEGIN SELECT RAISE(ABORT,'coverage confirmation already exists'); END`},
		{"trigger", "trg_coverage84_version", "investment_account_coverage_confirmations", `CREATE TRIGGER trg_coverage84_version BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN NEW.version != (SELECT COALESCE(MAX(version),0)+1 FROM investment_account_coverage_confirmations
  WHERE workspace_id=NEW.workspace_id AND account_id=NEW.account_id)
 BEGIN SELECT RAISE(ABORT,'invalid coverage version'); END`},
		{"trigger", "trg_coverage84_account", "investment_account_coverage_confirmations", `CREATE TRIGGER trg_coverage84_account BEFORE INSERT ON investment_account_coverage_confirmations
 WHEN NOT EXISTS(SELECT 1 FROM accounts a WHERE a.workspace_id=NEW.workspace_id AND a.id=NEW.account_id AND a.type='INVESTMENT')
  OR NOT EXISTS(SELECT 1 FROM workspace_members wm WHERE wm.workspace_id=NEW.workspace_id AND wm.user_id=NEW.confirmed_by)
 BEGIN SELECT RAISE(ABORT,'invalid coverage account or author'); END`},
		{"trigger", "trg_coverage84_no_update", "investment_account_coverage_confirmations", `CREATE TRIGGER trg_coverage84_no_update BEFORE UPDATE ON investment_account_coverage_confirmations
 BEGIN SELECT RAISE(ABORT,'immutable coverage confirmation'); END`},
		{"trigger", "trg_coverage84_no_delete", "investment_account_coverage_confirmations", `CREATE TRIGGER trg_coverage84_no_delete BEFORE DELETE ON investment_account_coverage_confirmations
 BEGIN SELECT RAISE(ABORT,'immutable coverage confirmation'); END`},
		{"trigger", "trg_closure84_collision", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_collision BEFORE INSERT ON investment_valuation_closures
 WHEN EXISTS(SELECT 1 FROM investment_valuation_closures c
  WHERE c.workspace_id=NEW.workspace_id AND (c.id=NEW.id OR c.request_id=NEW.request_id))
  OR EXISTS(SELECT 1 FROM investment_valuation_closures c
  WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id AND c.valuation_id=NEW.valuation_id AND c.version=NEW.version)
 BEGIN SELECT RAISE(ABORT,'valuation closure already exists'); END`},
		{"trigger", "trg_closure84_version", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_version BEFORE INSERT ON investment_valuation_closures
 WHEN NEW.version != (SELECT COALESCE(MAX(version),0)+1 FROM investment_valuation_closures
  WHERE workspace_id=NEW.workspace_id AND investment_id=NEW.investment_id AND valuation_id=NEW.valuation_id)
 BEGIN SELECT RAISE(ABORT,'invalid valuation closure version'); END`},
		{"trigger", "trg_closure84_relation", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_relation BEFORE INSERT ON investment_valuation_closures
 WHEN NOT EXISTS(SELECT 1 FROM investment_valuations v
   WHERE v.workspace_id=NEW.workspace_id AND v.investment_id=NEW.investment_id AND v.id=NEW.valuation_id
    AND v.amount_cents=NEW.position_amount_cents)
  OR NOT EXISTS(SELECT 1 FROM workspace_members wm WHERE wm.workspace_id=NEW.workspace_id AND wm.user_id=NEW.confirmed_by)
 BEGIN SELECT RAISE(ABORT,'invalid valuation closure relation'); END`},
		{"trigger", "trg_closure84_cancelled", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_cancelled BEFORE INSERT ON investment_valuation_closures
 WHEN EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id)
  OR EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=NEW.workspace_id AND c.investment_id=NEW.investment_id)
 BEGIN SELECT RAISE(ABORT,'cancelled investment cannot receive closures'); END`},
		{"trigger", "trg_closure84_no_update", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_no_update BEFORE UPDATE ON investment_valuation_closures
 BEGIN SELECT RAISE(ABORT,'immutable valuation closure'); END`},
		{"trigger", "trg_closure84_no_delete", "investment_valuation_closures", `CREATE TRIGGER trg_closure84_no_delete BEFORE DELETE ON investment_valuation_closures
 BEGIN SELECT RAISE(ABORT,'immutable valuation closure'); END`},
	}
	return objects
}

func preflightInvestmentPatrimony84(tx *sql.Tx) error {
	version, err := sqlite79Inspect(tx)
	if err != nil {
		return err
	}
	if version != 83 {
		return fmt.Errorf("migration 84 requires intact schema 83")
	}
	return nil
}

func validateInvestmentPatrimony84Structure(q sqlite79Reader) error {
	objects, err := sqlite79Schema(q)
	if err != nil {
		return err
	}
	normalize := func(ddl string) string {
		return strings.ReplaceAll(sqlite79NormalizeDDL(ddl), "ifnotexists", "")
	}
	expected := map[string]bool{}
	for _, want := range investmentPatrimony84Objects() {
		expected[want.name] = true
		got, ok := objects[want.name]
		if !ok || got.kind != want.kind || got.table != want.table || normalize(got.ddl) != normalize(want.ddl) {
			return fmt.Errorf("SQLite investment patrimony schema diverges at %s", want.name)
		}
	}
	for name, o := range objects {
		if (strings.Contains(name, "coverage84") || strings.Contains(name, "closure84") ||
			o.table == "investment_account_coverage_confirmations" || o.table == "investment_valuation_closures") && !expected[name] {
			return fmt.Errorf("unexpected investment patrimony schema object: %s", name)
		}
	}
	var accountSQL string
	if err := q.QueryRowContext(context.Background(), `SELECT COALESCE(sql,'') FROM sqlite_schema WHERE type='table' AND name='accounts'`).Scan(&accountSQL); err != nil {
		return err
	}
	normalized := strings.ToLower(sqlite79NormalizeDDL(accountSQL))
	if !strings.Contains(normalized, "investment_valuation_source") || !strings.Contains(normalized, "financial") || !strings.Contains(normalized, "patrimony") {
		return fmt.Errorf("SQLite accounts investment valuation source column diverges")
	}
	return nil
}
