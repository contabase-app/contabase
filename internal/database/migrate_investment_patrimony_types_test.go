package database

import (
	"database/sql"
	"fmt"
	"testing"
)

// b11bTypeSnapshot keeps the fields that the type-preservation contract must
// not change. The snapshot intentionally includes financial tables that are
// outside migration 84's DDL.
func b11bTypeSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	query := `
		SELECT
			(SELECT group_concat(id || '|' || workspace_id || '|' || account_id || '|' || name || '|' ||
				institution || '|' || kind || '|' || principal_cents || '|' || tax_regime || '|' ||
				applied_date || '|' || COALESCE(maturity_date,'') || '|' || yield_note || '|' ||
				status || '|' || COALESCE(redeemed_date,'') || '|' || COALESCE(redeemed_by,'') || '|' ||
				COALESCE(archived_at,0) || '|' || created_by || '|' || created_at || '|' || updated_at, ';')
			 FROM (SELECT * FROM investments ORDER BY id)) || '#' ||
			(SELECT group_concat(id || '|' || purchase_date || '|' || principal_cents || '|' || COALESCE(kind,'') || '|' ||
				COALESCE(institution,'') || '|' || conditions_source || '|' || is_initial, ';')
			 FROM (SELECT * FROM investment_purchases ORDER BY id)) || '#' ||
			(SELECT group_concat(id || '|' || valuation_date || '|' || amount_cents, ';')
			 FROM (SELECT * FROM investment_valuations ORDER BY id)) || '#' ||
			(SELECT group_concat(id || '|' || mode || '|' || received_cents, ';')
			 FROM (SELECT * FROM investment_withdrawals ORDER BY id)) || '#' ||
			(SELECT group_concat(id || '|' || COALESCE(current_balance,0) || '|' || COALESCE(updated_at,0), ';')
			 FROM (SELECT * FROM accounts ORDER BY id)) || '#' ||
			(SELECT group_concat(id || '|' || amount || '|' || type, ';')
			 FROM (SELECT * FROM transactions ORDER BY id))`
	var snapshot string
	if err := db.QueryRow(query).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// migrateTo83ForTest applies the registered migrations without inserting the
// schema-84 exclusion marker: a marker without the matching objects makes the
// fail-closed registry inspection reject the fixture. The loop mirrors the
// special cases in runMigrations (v12, v35 and v41).
func migrateTo83ForTest(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, m := range migrations {
		if m.version > 83 {
			break
		}
		if m.version == 12 {
			if err := runCategoryMigration12(db, m); err != nil {
				t.Fatalf("migration 12: %v", err)
			}
			continue
		}
		if m.version == 35 || m.version == 41 {
			if err := setForeignKeys(db, false); err != nil {
				t.Fatal(err)
			}
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := m.up(tx); err != nil {
			tx.Rollback()
			t.Fatalf("migration %d (%s): %v", m.version, m.name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, unixepoch())`, m.version, m.name); err != nil {
			tx.Rollback()
			t.Fatalf("register migration %d: %v", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if m.version == 35 || m.version == 41 {
			if err := setForeignKeys(db, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := assertDatabaseForeignKeyIntegrity(db); err != nil {
		t.Fatal(err)
	}
}

func TestMigration84PreservesInvestmentTypesAndFinancialRows(t *testing.T) {
	db := openInvestmentsTestDB(t)
	seedAppliedMigrationsBefore(t, db, 1)
	migrateTo83ForTest(t, db)
	if got := countQueryRows(t, db, `SELECT MAX(version) FROM schema_migrations`); got != 83 {
		t.Fatalf("fixture schema=%d, want 83", got)
	}

	mustExecOK(t, db, `INSERT INTO users(id,name,email,password_hash) VALUES('user-a','A','a@example.test','hash')`)
	mustExecOK(t, db, `INSERT INTO workspaces(id,name) VALUES('ws-a','A')`)
	mustExecOK(t, db, `INSERT INTO workspace_members(workspace_id,user_id,role) VALUES('ws-a','user-a','ADMIN')`)
	mustExecOK(t, db, `INSERT INTO accounts(id,workspace_id,name,type,initial_balance,current_balance)
		VALUES('acc-inv','ws-a','Corretora','INVESTMENT',900000,925000)`)
	mustExecOK(t, db, `INSERT INTO accounts(id,workspace_id,name,type,initial_balance,current_balance)
		VALUES('acc-check','ws-a','Banco','CHECKING',100000,75000)`)
	mustExecOK(t, db, `INSERT INTO transactions(id,workspace_id,user_id,account_id,type,amount,date,description,status)
		VALUES('txn-1','ws-a','user-a','acc-check','TRANSFER',25000,1767225600,'Aporte sintético','paid')`)

	// Predefined, canonicalized legacy, custom and explicitly legacy labels.
	for _, inv := range []struct {
		id, kind, status, redeemedDate, redeemedBy string
	}{
		{"inv-cdb", "CDB", "ATIVA", "", ""},
		{"inv-lower", "cdb", "ATIVA", "", ""},
		{"inv-tesouro", "Tesouro", "ATIVA", "", ""},
		{"inv-outros", "Outros", "ATIVA", "", ""},
		{"inv-fundo", "Fundo Imobiliário XPTO", "ATIVA", "", ""},
		{"inv-closed", "LCI Antiga", "RESGATADA", "2026-04-01", "user-a"},
	} {
		var redeemed, redeemedBy any
		if inv.redeemedDate != "" {
			redeemed, redeemedBy = inv.redeemedDate, inv.redeemedBy
		}
		mustExecOK(t, db, `INSERT INTO investments(id,workspace_id,account_id,name,institution,kind,principal_cents,
			tax_regime,applied_date,maturity_date,yield_note,status,redeemed_date,redeemed_by,created_by,created_at,updated_at)
			VALUES(?,'ws-a','acc-inv',?,'Banco X',?,123456,'IR_REGRESSIVO','2026-01-15',NULL,'Nota legada',?,?,?,'user-a',100,200)`,
			inv.id, "Aplicação "+inv.id, inv.kind, inv.status, redeemed, redeemedBy)
	}
	mustExecOK(t, db, `INSERT INTO investment_purchases(id,workspace_id,investment_id,purchase_date,principal_cents,
		note_reference,kind,institution,tax_regime,conditions_note,conditions_source,is_initial,created_by,created_at)
		VALUES('pur-2','ws-a','inv-tesouro','2026-02-10',50000,'','Tesouro','Banco X','IR_REGRESSIVO','','RECORDED',0,'user-a',300)`)
	mustExecOK(t, db, `INSERT INTO investment_valuations(id,workspace_id,investment_id,valuation_date,amount_cents,created_by,created_at)
		VALUES('val-1','ws-a','inv-outros','2026-03-01',130000,'user-a',400)`)
	mustExecOK(t, db, `INSERT INTO investment_withdrawals(id,workspace_id,investment_id,withdrawal_date,received_cents,mode,created_by,request_id,note,created_at)
		VALUES('wdr-1','ws-a','inv-tesouro','2026-03-15',10000,'PARTIAL','user-a','11111111-1111-4111-8111-111111111111','',500)`)
	mustExecOK(t, db, `INSERT INTO investment_withdrawal_allocations(workspace_id,investment_id,withdrawal_id,purchase_id,received_cents,principal_cents,closes_purchase)
		VALUES('ws-a','inv-tesouro','wdr-1','pur-2',10000,10000,0)`)

	before := b11bTypeSnapshot(t, db)
	applyMigrationDirectForTest(t, db, 84, "investment_patrimony_integration", migrateInvestmentPatrimony84)
	if got := countQueryRows(t, db, `SELECT MAX(version) FROM schema_migrations`); got != 84 {
		t.Fatalf("migration version=%d, want 84", got)
	}
	after := b11bTypeSnapshot(t, db)
	if before != after {
		t.Fatalf("migration 84 changed investments or financial rows\nbefore: %s\nafter:  %s", before, after)
	}

	for id, want := range map[string]string{
		"inv-cdb":     "CDB",
		"inv-lower":   "cdb",
		"inv-tesouro": "Tesouro",
		"inv-outros":  "Outros",
		"inv-fundo":   "Fundo Imobiliário XPTO",
		"inv-closed":  "LCI Antiga",
	} {
		var kind string
		if err := db.QueryRow(`SELECT kind FROM investments WHERE workspace_id='ws-a' AND id=?`, id).Scan(&kind); err != nil {
			t.Fatal(err)
		}
		if kind != want {
			t.Fatalf("investment %s kind=%q, want %q", id, kind, want)
		}
	}
	if got := countQueryRows(t, db, `SELECT COUNT(*) FROM accounts WHERE workspace_id='ws-a' AND investment_valuation_source IS NOT NULL`); got != 0 {
		t.Fatalf("migration fabricated a valuation preference for %d accounts", got)
	}
	for _, table := range []string{"investment_account_coverage_confirmations", "investment_valuation_closures"} {
		if got := countQueryRows(t, db, fmt.Sprintf(`SELECT COUNT(*) FROM %s`, table)); got != 0 {
			t.Fatalf("migration fabricated %d rows in %s", got, table)
		}
	}
}
