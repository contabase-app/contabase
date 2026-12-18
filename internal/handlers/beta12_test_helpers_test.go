package handlers

import (
	"database/sql"
	"testing"
	"time"
)

type b12Fixture struct {
	db                                                      *sql.DB
	admin, manager, user, user2, foreignUser, ws, foreignWS string
	checking, savings, wallet, card, investment, archived   string
	foreignAccount, expenseCategory, incomeCategory         string
}

func seedB12Fixture(t *testing.T, db *sql.DB) *b12Fixture {
	t.Helper()
	f := &b12Fixture{
		db:              db,
		admin:           "b12-admin",
		manager:         "b12-manager",
		user:            "b12-user",
		user2:           "b12-user2",
		foreignUser:     "b12-foreign-user",
		ws:              "b12-ws",
		foreignWS:       "b12-foreign-ws",
		checking:        "b12-checking",
		savings:         "b12-savings",
		wallet:          "b12-wallet",
		card:            "b12-card",
		investment:      "b12-investment",
		archived:        "b12-archived",
		foreignAccount:  "b12-foreign-account",
		expenseCategory: "b12-cat-expense",
		incomeCategory:  "b12-cat-income",
	}
	now := time.Now().Unix()
	execTestSQL(t, db, `
		INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES
		('b12-admin', 'Admin B12', 'b12-admin@example.test', 'hash', ?, ?),
		('b12-manager', 'Manager B12', 'b12-manager@example.test', 'hash', ?, ?),
		('b12-user', 'User B12', 'b12-user@example.test', 'hash', ?, ?),
		('b12-user2', 'User2 B12', 'b12-user2@example.test', 'hash', ?, ?),
		('b12-foreign-user', 'Foreign B12', 'b12-foreign@example.test', 'hash', ?, ?)
	`, now, now, now, now, now, now, now, now, now, now)
	execTestSQL(t, db, `
		INSERT INTO workspaces (id, name, description, type, created_at, updated_at) VALUES
		('b12-ws', 'B12', '', 'personal', ?, ?),
		('b12-foreign-ws', 'B12 Foreign', '', 'personal', ?, ?)
	`, now, now, now, now)
	execTestSQL(t, db, `
		INSERT INTO workspace_members (workspace_id, user_id, role, joined_at) VALUES
		('b12-ws', 'b12-admin', 'ADMIN', ?),
		('b12-ws', 'b12-manager', 'MANAGER', ?),
		('b12-ws', 'b12-user', 'USER', ?),
		('b12-ws', 'b12-user2', 'USER', ?),
		('b12-foreign-ws', 'b12-foreign-user', 'ADMIN', ?),
		('b12-foreign-ws', 'b12-admin', 'ADMIN', ?)
	`, now, now, now, now, now, now)
	execTestSQL(t, db, `
		INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance, archived_at, created_at, updated_at) VALUES
		('b12-checking', 'b12-ws', 'Conta Corrente B12', 'CHECKING', 100000, 100000, NULL, ?, ?),
		('b12-savings', 'b12-ws', 'Poupança B12', 'SAVINGS', 50000, 50000, NULL, ?, ?),
		('b12-wallet', 'b12-ws', 'Carteira B12', 'WALLET', 20000, 20000, NULL, ?, ?),
		('b12-card', 'b12-ws', 'Cartão B12', 'CREDIT_CARD', 0, 0, NULL, ?, ?),
		('b12-investment', 'b12-ws', 'Investimento B12', 'INVESTMENT', 0, 0, NULL, ?, ?),
		('b12-archived', 'b12-ws', 'Arquivada B12', 'CHECKING', 0, 0, ?, ?, ?),
		('b12-foreign-account', 'b12-foreign-ws', 'Foreign B12', 'CHECKING', 100000, 100000, NULL, ?, ?)
	`, now, now, now, now, now, now, now, now, now, now, now, now, now, now, now, now)
	execTestSQL(t, db, `
		INSERT INTO credit_cards (id, account_id, closing_day, due_day, credit_limit)
		VALUES ('b12-credit-card', 'b12-card', 20, 10, 500000)
	`)
	execTestSQL(t, db, `
		INSERT INTO categories (id, workspace_id, name, icon, color, type, macro_group, created_at) VALUES
		('b12-cat-expense', 'b12-ws', 'Despesa B12', 'tag', '#ef4444', 'EXPENSE', 'Essencial', ?),
		('b12-cat-income', 'b12-ws', 'Receita B12', 'tag', '#22c55e', 'INCOME', 'Receitas', ?)
	`, now, now)
	return f
}

func insertB12Transaction(t *testing.T, f *b12Fixture, id, user, account, dest, txType string, amount int64, status string, dateUnix int64, description, category, invoice, attachment string) {
	t.Helper()
	now := time.Now().Unix()
	var destArg, catArg, invoiceArg interface{}
	if dest != "" {
		destArg = dest
	}
	if category != "" {
		catArg = category
	}
	if invoice != "" {
		invoiceArg = invoice
	}
	attachArg := attachment
	execTestSQL(t, f.db, `
		INSERT INTO transactions (
			id, workspace_id, user_id, account_id, destination_account_id, category_id, invoice_id,
			type, amount, date, description, status, attachment_path,
			installment_number, total_installments, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 1, ?, ?)
	`, id, f.ws, user, account, destArg, catArg, invoiceArg, txType, amount, dateUnix, description, status, attachArg, now, now)
}

func b12AccountBalance(t *testing.T, db *sql.DB, accountID string) int64 {
	t.Helper()
	var balance int64
	if err := db.QueryRow(`SELECT current_balance FROM accounts WHERE id = ?`, accountID).Scan(&balance); err != nil {
		t.Fatalf("query balance %s: %v", accountID, err)
	}
	return balance
}

func b12Scalar(t *testing.T, db *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("scalar query: %v", err)
	}
	return value
}
