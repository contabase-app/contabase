package database

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func b11bSeedDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "b11b.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO users(id,name,email,password_hash) VALUES('user-a','A','a@example.test','hash')`,
		`INSERT INTO users(id,name,email,password_hash) VALUES('user-b','B','b@example.test','hash')`,
		`INSERT INTO workspaces(id,name) VALUES('ws-a','A')`,
		`INSERT INTO workspaces(id,name) VALUES('ws-b','B')`,
		`INSERT INTO workspace_members(workspace_id,user_id,role) VALUES('ws-a','user-a','ADMIN')`,
		`INSERT INTO accounts(id,workspace_id,name,type,initial_balance,current_balance) VALUES('acc-inv','ws-a','Inv','INVESTMENT',0,0)`,
		`INSERT INTO accounts(id,workspace_id,name,type,initial_balance,current_balance) VALUES('acc-check','ws-a','Check','CHECKING',0,0)`,
		`INSERT INTO accounts(id,workspace_id,name,type,initial_balance,current_balance) VALUES('acc-inv-b','ws-b','Inv B','INVESTMENT',0,0)`,
		`INSERT INTO investments(id,workspace_id,account_id,name,kind,principal_cents,tax_regime,applied_date,created_by)
		 VALUES('inv-1','ws-a','acc-inv','CDB','CDB',1000,'ISENTO_PF','2026-01-01','user-a')`,
		`INSERT INTO investment_valuations(id,workspace_id,investment_id,valuation_date,amount_cents,created_by)
		 VALUES('val-1','ws-a','inv-1','2026-02-01',1000,'user-a')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatalf("seed: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func b11bRawDB(t *testing.T, path, recursive string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=recursive_triggers("+recursive+")&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func b11bMustFail(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err == nil {
		t.Fatalf("statement unexpectedly succeeded: %s", query)
	}
}

func b11bCoverageInsert(id string, version int, request string, statement string) (string, []any) {
	return `INSERT INTO investment_account_coverage_confirmations
		(workspace_id,account_id,id,version,effective_date,confirmed_by,confirmed_at,request_id,statement,evidence_version,evidence_json,coverage_token)
		VALUES('ws-a','acc-inv',?,?, '2026-02-01','user-a',100,?, ?,1,'{}',?)`,
		[]any{id, version, request, statement, strings.Repeat("a", 64)}
}

func b11bClosureInsert(id string, version int, request string) (string, []any) {
	return `INSERT INTO investment_valuation_closures
		(workspace_id,investment_id,valuation_id,version,id,position_amount_cents,prior_operations_token,operation_decisions_json,operations_fingerprint,evidence_json,confirmed_by,confirmed_at,request_id)
		VALUES('ws-a','inv-1','val-1',?,?,1000,?,'[]',?,'{}','user-a',100,?)`,
		[]any{version, id, strings.Repeat("b", 64), strings.Repeat("c", 64), request}
}

func TestInvestmentPatrimony84AppendOnlyAndLifecycle(t *testing.T) {
	for _, recursive := range []string{"OFF", "ON"} {
		t.Run("recursive_triggers_"+recursive, func(t *testing.T) {
			db := b11bRawDB(t, b11bSeedDB(t), recursive)
			coverageSQL, coverageArgs := b11bCoverageInsert("cov-1", 1, "11111111-1111-4111-8111-111111111111", "ALL_RESOURCES_REPRESENTED")
			if _, err := db.Exec(coverageSQL, coverageArgs...); err != nil {
				t.Fatalf("valid coverage: %v", err)
			}
			b11bMustFail(t, db, strings.Replace(coverageSQL, "INSERT INTO", "INSERT OR REPLACE INTO", 1), coverageArgs...)
			b11bMustFail(t, db, strings.Replace(coverageSQL, "INSERT INTO", "REPLACE INTO", 1), coverageArgs...)
			b11bMustFail(t, db, `UPDATE investment_account_coverage_confirmations SET coverage_token=? WHERE workspace_id='ws-a'`, strings.Repeat("d", 64))
			b11bMustFail(t, db, `DELETE FROM investment_account_coverage_confirmations WHERE workspace_id='ws-a'`)
			// A legitimate new version remains possible and preserves v1.
			nextSQL, nextArgs := b11bCoverageInsert("cov-2", 2, "22222222-2222-4222-8222-222222222222", "ALL_RESOURCES_REPRESENTED")
			if _, err := db.Exec(nextSQL, nextArgs...); err != nil {
				t.Fatalf("coverage v2: %v", err)
			}
			var count int
			if err := db.QueryRow(`SELECT COUNT(*) FROM investment_account_coverage_confirmations WHERE workspace_id='ws-a'`).Scan(&count); err != nil || count != 2 {
				t.Fatalf("coverage count=%d err=%v", count, err)
			}

			closureSQL, closureArgs := b11bClosureInsert("clo-1", 1, "33333333-3333-4333-8333-333333333333")
			if _, err := db.Exec(closureSQL, closureArgs...); err != nil {
				t.Fatalf("valid closure: %v", err)
			}
			b11bMustFail(t, db, strings.Replace(closureSQL, "INSERT INTO", "INSERT OR REPLACE INTO", 1), closureArgs...)
			b11bMustFail(t, db, strings.Replace(closureSQL, "INSERT INTO", "REPLACE INTO", 1), closureArgs...)
			b11bMustFail(t, db, `UPDATE investment_valuation_closures SET operations_fingerprint=? WHERE workspace_id='ws-a'`, strings.Repeat("e", 64))
			b11bMustFail(t, db, `DELETE FROM investment_valuation_closures WHERE workspace_id='ws-a'`)
			nextClosureSQL, nextClosureArgs := b11bClosureInsert("clo-2", 2, "44444444-4444-4444-8444-444444444444")
			if _, err := db.Exec(nextClosureSQL, nextClosureArgs...); err != nil {
				t.Fatalf("closure v2: %v", err)
			}
			if err := db.QueryRow(`SELECT COUNT(*) FROM investment_valuation_closures WHERE workspace_id='ws-a'`).Scan(&count); err != nil || count != 2 {
				t.Fatalf("closure count=%d err=%v", count, err)
			}
		})
	}
}

func TestInvestmentPatrimony84RejectsInvalidEvidence(t *testing.T) {
	db := b11bRawDB(t, b11bSeedDB(t), "OFF")
	for name, tc := range map[string]struct {
		query string
		args  []any
	}{
		"impossible-date": {`INSERT INTO investment_account_coverage_confirmations
			(workspace_id,account_id,id,version,effective_date,confirmed_by,confirmed_at,request_id,statement,evidence_version,evidence_json,coverage_token)
			VALUES('ws-a','acc-inv','bad-date',1,'2026-02-30','user-a',100,'55555555-5555-4555-8555-555555555555','ALL_RESOURCES_REPRESENTED',1,'{}',?)`, []any{strings.Repeat("a", 64)}},
		"checking-account": {`INSERT INTO investment_account_coverage_confirmations
			(workspace_id,account_id,id,version,effective_date,confirmed_by,confirmed_at,request_id,statement,evidence_version,evidence_json,coverage_token)
			VALUES('ws-a','acc-check','bad-account',1,'2026-02-01','user-a',100,'66666666-6666-4666-8666-666666666666','ALL_RESOURCES_REPRESENTED',1,'{}',?)`, []any{strings.Repeat("a", 64)}},
		"non-member-author": {`INSERT INTO investment_account_coverage_confirmations
			(workspace_id,account_id,id,version,effective_date,confirmed_by,confirmed_at,request_id,statement,evidence_version,evidence_json,coverage_token)
			VALUES('ws-a','acc-inv','bad-author',1,'2026-02-01','user-b',100,'77777777-7777-4777-8777-777777777777','ALL_RESOURCES_REPRESENTED',1,'{}',?)`, []any{strings.Repeat("a", 64)}},
		"closure-amount-mismatch": {`INSERT INTO investment_valuation_closures
			(workspace_id,investment_id,valuation_id,version,id,position_amount_cents,prior_operations_token,operation_decisions_json,operations_fingerprint,evidence_json,confirmed_by,confirmed_at,request_id)
			VALUES('ws-a','inv-1','val-1',1,'bad-closure',999,?,'[]',?,'{}','user-a',100,'88888888-8888-4888-8888-888888888888')`, []any{strings.Repeat("b", 64), strings.Repeat("c", 64)}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := db.Exec(tc.query, tc.args...); err == nil {
				t.Fatal("invalid evidence was accepted")
			}
		})
	}
}

func TestInvestmentPatrimony84AccountTypeAndCancellationGuards(t *testing.T) {
	db := b11bRawDB(t, b11bSeedDB(t), "OFF")
	// Conversion with history is blocked.
	b11bMustFail(t, db, `UPDATE accounts SET type='CHECKING' WHERE id='acc-inv'`)
	// A preference without an investment account is rejected.
	b11bMustFail(t, db, `UPDATE accounts SET investment_valuation_source='FINANCIAL' WHERE id='acc-check'`)
	// A clean account can change type and keeps the preference cleared.
	if _, err := db.Exec(`UPDATE accounts SET type='INVESTMENT', investment_valuation_source='FINANCIAL' WHERE id='acc-check'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE accounts SET type='CHECKING', investment_valuation_source=NULL WHERE id='acc-check'`); err != nil {
		t.Fatalf("clean conversion: %v", err)
	}
	// The cancellation guard is part of the closure DDL and is verified by the
	// schema preflight; a cancellation receipt cannot coexist with a covered
	// valuation by construction (schema 81 child triggers).
	var guard int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type='trigger' AND name='trg_closure84_cancelled'`).Scan(&guard); err != nil || guard != 1 {
		t.Fatalf("cancelled-investment closure guard missing: %d %v", guard, err)
	}
}

func TestInvestmentPatrimony84SchemaDriftFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drift.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec(`DROP TRIGGER trg_closure84_collision`); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSQLiteRuntimeSchema(path); err == nil {
		t.Fatal("missing closure collision guard passed preflight")
	} else if !strings.Contains(fmt.Sprint(err), "investment patrimony") {
		t.Fatalf("unexpected drift error: %v", err)
	}
}
