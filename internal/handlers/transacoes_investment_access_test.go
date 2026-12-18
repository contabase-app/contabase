package handlers

import (
	"bytes"
	"database/sql"
	"html/template"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type investmentAccessStubTemplates struct{}

func (investmentAccessStubTemplates) ExecuteTemplate(w io.Writer, _ string, _ any) error { return nil }
func (investmentAccessStubTemplates) Lookup(string) *template.Template                   { return nil }

func seedInvestmentTransactionAccessFixture(t *testing.T) *sql.DB {
	t.Helper()
	db := openTestDB(t)
	return seedInvestmentTransactionAccessFixtureOnDB(t, db)
}

func seedInvestmentTransactionAccessFixtureOnDB(t *testing.T, db *sql.DB) *sql.DB {
	t.Helper()
	now := time.Now().Unix()
	execTestSQL(t, db, `INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES
		('u01-admin', 'Admin', 'u01-admin@example.test', 'hash', ?, ?),
		('u01-manager', 'Manager', 'u01-manager@example.test', 'hash', ?, ?),
		('u01-user', 'User', 'u01-user@example.test', 'hash', ?, ?)`, now, now, now, now, now, now)
	execTestSQL(t, db, `INSERT INTO workspaces (id, name, type, created_at, updated_at) VALUES ('ws-u01', 'U01', 'personal', ?, ?)`, now, now)
	execTestSQL(t, db, `INSERT INTO workspace_members (workspace_id, user_id, role, joined_at) VALUES
		('ws-u01', 'u01-admin', 'ADMIN', ?),
		('ws-u01', 'u01-manager', 'MANAGER', ?),
		('ws-u01', 'u01-user', 'USER', ?)`, now, now, now)
	execTestSQL(t, db, `INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance, created_at, updated_at) VALUES
		('u01-checking', 'ws-u01', 'Conta', 'CHECKING', 100000, 100000, ?, ?),
		('u01-investment', 'ws-u01', 'Investimento', 'INVESTMENT', 0, 0, ?, ?)`, now, now, now, now)
	execTestSQL(t, db, `INSERT INTO categories (id, workspace_id, name, type, macro_group, created_at) VALUES
		('u01-expense', 'ws-u01', 'Despesa', 'EXPENSE', 'Essencial', ?),
		('u01-income', 'ws-u01', 'Receita', 'INCOME', 'Receitas', ?)`, now, now)
	return db
}

func TestQueryFormAccountsHidesInvestmentAccountsForReadOnlyRoles(t *testing.T) {
	db := openTestDB(t)
	now := time.Now().Unix()
	execTestSQL(t, db, `INSERT INTO users (id, name, email, password_hash, created_at, updated_at) VALUES
		('u01-admin', 'Admin', 'u01-admin@example.test', 'hash', ?, ?),
		('u01-manager', 'Manager', 'u01-manager@example.test', 'hash', ?, ?),
		('u01-user', 'User', 'u01-user@example.test', 'hash', ?, ?)`, now, now, now, now, now, now)
	execTestSQL(t, db, `INSERT INTO workspaces (id, name, type, created_at, updated_at) VALUES ('ws-u01', 'U01', 'personal', ?, ?)`, now, now)
	execTestSQL(t, db, `INSERT INTO workspace_members (workspace_id, user_id, role, custom_permissions, joined_at) VALUES
		('ws-u01', 'u01-admin', 'ADMIN', '[]', ?),
		('ws-u01', 'u01-manager', 'MANAGER', '[]', ?),
		('ws-u01', 'u01-user', 'USER', '["investments:write"]', ?)`, now, now, now)
	execTestSQL(t, db, `INSERT INTO accounts (id, workspace_id, name, type, created_at, updated_at) VALUES
		('u01-checking', 'ws-u01', 'Conta', 'CHECKING', ?, ?),
		('u01-investment', 'ws-u01', 'Investimento', 'INVESTMENT', ?, ?)`, now, now, now, now)

	for _, tc := range []struct {
		name string
		user string
		want bool
	}{
		{"admin", "u01-admin", true},
		{"manager", "u01-manager", true},
		{"user with inert custom permission", "u01-user", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := TransactionHandler{DB: db, WorkspaceID: "ws-u01", UserID: tc.user}
			accounts, err := h.queryFormAccounts()
			if err != nil {
				t.Fatalf("queryFormAccounts: %v", err)
			}
			found := false
			for _, account := range accounts {
				if account.ID == "u01-checking" {
					found = true
				}
				if account.ID == "u01-investment" && !tc.want {
					t.Fatal("investment account exposed to role without investments:write")
				}
			}
			if !found {
				t.Fatal("checking account missing from form accounts")
			}
			hasInvestment := false
			for _, account := range accounts {
				if account.ID == "u01-investment" {
					hasInvestment = true
				}
			}
			if hasInvestment != tc.want {
				t.Fatalf("investment account visible = %v, want %v", hasInvestment, tc.want)
			}
		})
	}
}

func TestGuardInvestmentAccountMutationByRole(t *testing.T) {
	db := seedInvestmentTransactionAccessFixture(t)
	for _, tc := range []struct {
		name string
		user string
		want bool
	}{
		{"admin", "u01-admin", true},
		{"manager", "u01-manager", true},
		{"user", "u01-user", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := TransactionHandler{DB: db, WorkspaceID: "ws-u01", UserID: tc.user}
			rec := httptest.NewRecorder()
			if !h.guardInvestmentAccountMutation(rec, "u01-checking") {
				t.Fatalf("checking account denied: %d %q", rec.Code, rec.Body.String())
			}
			rec = httptest.NewRecorder()
			allowed := h.guardInvestmentAccountMutation(rec, "u01-investment")
			if allowed != tc.want {
				t.Fatalf("investment guard allowed=%v want=%v status=%d", allowed, tc.want, rec.Code)
			}
			if !tc.want && rec.Code != http.StatusForbidden {
				t.Fatalf("user guard status=%d want=403", rec.Code)
			}
		})
	}
}

func TestGenericTransactionCreationCannotBypassInvestmentWriteGuard(t *testing.T) {
	db := seedInvestmentTransactionAccessFixture(t)
	baseForm := func() url.Values {
		return url.Values{
			"tipo":             {"despesa"},
			"valor":            {"10,00"},
			"descricao":        {"Tentativa genérica"},
			"data":             {"2026-12-01"},
			"origem_conta_id":  {"u01-investment"},
			"categoria_id":     {"u01-expense"},
			"status_pagamento": {"paid"},
		}
	}
	cases := []struct {
		name   string
		mutate func(url.Values)
	}{
		{"expense", func(url.Values) {}},
		{"income", func(v url.Values) {
			v.Set("tipo", "receita")
			v.Set("categoria_id", "u01-income")
		}},
		{"installment", func(v url.Values) {
			v.Set("parcelada", "on")
			v.Set("parcelas", "2")
		}},
		{"recurring", func(v url.Values) {
			v.Set("lancamento_fixo", "on")
			v.Set("recorrencia", "mensal")
		}},
		{"transfer into investment", func(v url.Values) {
			v.Set("tipo", "transferencia")
			v.Set("origem_conta_id", "u01-checking")
			v.Set("destino_conta_id", "u01-investment")
			v.Del("categoria_id")
		}},
		{"transfer out of investment", func(v url.Values) {
			v.Set("tipo", "transferencia")
			v.Set("origem_conta_id", "u01-investment")
			v.Set("destino_conta_id", "u01-checking")
			v.Del("categoria_id")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			form := baseForm()
			tc.mutate(form)
			before := scalarCount(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`)
			h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/transacoes", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h.HandleSalvarTransacao(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("USER create status=%d want=403 body=%q", rr.Code, rr.Body.String())
			}
			if after := scalarCount(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`); after != before {
				t.Fatalf("USER denied create mutated transactions: before=%d after=%d", before, after)
			}
		})
	}

	form := baseForm()
	var multipartBody bytes.Buffer
	writer := multipart.NewWriter(&multipartBody)
	for key, values := range form {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	manager := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-manager"}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/transacoes", &multipartBody)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	manager.HandleSalvarTransacao(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("MANAGER create status=%d want=200 body=%q", rr.Code, rr.Body.String())
	}
	if got := scalarCount(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01' AND account_id='u01-investment'`); got != 1 {
		t.Fatalf("MANAGER create count=%d want=1 body=%q total=%d", got, rr.Body.String(), scalarCount(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`))
	}
}

func TestGenericTransactionUpdateCannotBypassInvestmentWriteGuard(t *testing.T) {
	db := seedInvestmentTransactionAccessFixture(t)
	now := time.Now().Unix()
	execTestSQL(t, db, `INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, installment_number, total_installments, created_at, updated_at) VALUES
		('u01-tx-investment', 'ws-u01', 'u01-admin', 'u01-investment', 'EXPENSE', 1000, ?, 'Investimento original', 'paid', 1, 1, ?, ?),
		('u01-tx-checking', 'ws-u01', 'u01-admin', 'u01-checking', 'EXPENSE', 1000, ?, 'Conta original', 'paid', 1, 1, ?, ?)`,
		now, now, now, now, now, now)
	updateForm := func(origin string) url.Values {
		return url.Values{
			"tipo":             {"despesa"},
			"valor":            {"20,00"},
			"descricao":        {"Tentativa de edição"},
			"data":             {"2026-12-02"},
			"origem_conta_id":  {origin},
			"categoria_id":     {"u01-expense"},
			"status_pagamento": {"paid"},
		}
	}
	for _, tc := range []struct {
		name, txID, origin, original string
	}{
		{"editing investment transaction to checking", "u01-tx-investment", "u01-checking", "u01-investment"},
		{"moving checking transaction into investment", "u01-tx-checking", "u01-investment", "u01-checking"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPut, "/transacoes/"+tc.txID, strings.NewReader(updateForm(tc.origin).Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h.HandleAtualizarTransacao(rr, req, tc.txID)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("USER update status=%d want=403 body=%q", rr.Code, rr.Body.String())
			}
			var accountID string
			var description string
			if err := db.QueryRow(`SELECT account_id, description FROM transactions WHERE id=? AND workspace_id='ws-u01'`, tc.txID).Scan(&accountID, &description); err != nil {
				t.Fatal(err)
			}
			if accountID != tc.original || strings.Contains(description, "Tentativa") {
				t.Fatalf("denied update mutated transaction: account=%s description=%q", accountID, description)
			}
		})
	}
}

func scalarCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var count int
	if err := db.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func u01MultipartFormRequest(t *testing.T, path string, form url.Values) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, values := range form {
		for _, value := range values {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func u01InvestmentExpenseForm() url.Values {
	return url.Values{
		"tipo":             {"despesa"},
		"valor":            {"10,00"},
		"descricao":        {"Tentativa U01H"},
		"data":             {"2026-12-01"},
		"origem_conta_id":  {"u01-investment"},
		"categoria_id":     {"u01-expense"},
		"status_pagamento": {"paid"},
	}
}

func u01CommonExpenseForm() url.Values {
	return url.Values{
		"tipo":             {"despesa"},
		"valor":            {"10,00"},
		"descricao":        {"Despesa comum U01H"},
		"data":             {"2026-12-01"},
		"origem_conta_id":  {"u01-checking"},
		"categoria_id":     {"u01-expense"},
		"status_pagamento": {"paid"},
	}
}

func u01UpdateExpenseForm(origin, description string) url.Values {
	return url.Values{
		"tipo":             {"despesa"},
		"valor":            {"20,00"},
		"descricao":        {description},
		"data":             {"2026-12-02"},
		"origem_conta_id":  {origin},
		"categoria_id":     {"u01-expense"},
		"status_pagamento": {"paid"},
	}
}

func u01QueryInt64(t *testing.T, db *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestInvestmentAuthorizationRevalidatedInsideWriteTransaction(t *testing.T) {
	t.Run("create role downgraded after precheck", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		beforeCount := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`)
		beforeChecking := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		beforeInvestment := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-investment'`)
		var hookErr error
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-manager"}
		h.testHooks = &recurringEditTestHooks{afterInvestmentAccountPrecheck: func() {
			_, hookErr = db.Exec(`UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-u01' AND user_id='u01-manager'`)
		}}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", u01InvestmentExpenseForm()))
		if hookErr != nil {
			t.Fatal(hookErr)
		}
		if rr.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%q", rr.Code, rr.Body.String())
		}
		if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`); got != beforeCount {
			t.Fatalf("transactions=%d want=%d", got, beforeCount)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != beforeChecking {
			t.Fatalf("checking balance=%d want=%d", got, beforeChecking)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-investment'`); got != beforeInvestment {
			t.Fatalf("investment balance=%d want=%d", got, beforeInvestment)
		}
	})

	t.Run("create account converted to investment after precheck", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		form := u01CommonExpenseForm()
		beforeCount := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`)
		beforeChecking := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		var hookErr error
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
		h.testHooks = &recurringEditTestHooks{afterInvestmentAccountPrecheck: func() {
			_, hookErr = db.Exec(`UPDATE accounts SET type='INVESTMENT' WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		}}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", form))
		if hookErr != nil {
			t.Fatal(hookErr)
		}
		if rr.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%q", rr.Code, rr.Body.String())
		}
		if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`); got != beforeCount {
			t.Fatalf("transactions=%d want=%d", got, beforeCount)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != beforeChecking {
			t.Fatalf("balance=%d want=%d", got, beforeChecking)
		}
	})

	t.Run("update role downgraded after precheck", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		now := time.Now().Unix()
		execTestSQL(t, db, `INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, installment_number, total_installments, created_at, updated_at) VALUES ('u01-tx-inv', 'ws-u01', 'u01-admin', 'u01-investment', 'EXPENSE', 1000, ?, 'Investimento original', 'paid', 1, 1, ?, ?)`, now, now, now)
		beforeChecking := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		beforeInvestment := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-investment'`)
		var hookErr error
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-manager"}
		h.testHooks = &recurringEditTestHooks{afterInvestmentAccountPrecheck: func() {
			_, hookErr = db.Exec(`UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-u01' AND user_id='u01-manager'`)
		}}
		req := httptest.NewRequest(http.MethodPut, "/transacoes/u01-tx-inv", strings.NewReader(u01UpdateExpenseForm("u01-investment", "Tentativa U01H").Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rr := httptest.NewRecorder()
		h.HandleAtualizarTransacao(rr, req, "u01-tx-inv")
		if hookErr != nil {
			t.Fatal(hookErr)
		}
		if rr.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%q", rr.Code, rr.Body.String())
		}
		var accountID, description string
		var amount int64
		if err := db.QueryRow(`SELECT account_id, description, amount FROM transactions WHERE id='u01-tx-inv' AND workspace_id='ws-u01'`).Scan(&accountID, &description, &amount); err != nil {
			t.Fatal(err)
		}
		if accountID != "u01-investment" || description != "Investimento original" || amount != 1000 {
			t.Fatalf("denied update mutated transaction: account=%s description=%q amount=%d", accountID, description, amount)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != beforeChecking {
			t.Fatalf("checking balance=%d want=%d", got, beforeChecking)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-investment'`); got != beforeInvestment {
			t.Fatalf("investment balance=%d want=%d", got, beforeInvestment)
		}
	})

	t.Run("update account converted to investment after precheck", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		now := time.Now().Unix()
		execTestSQL(t, db, `INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, installment_number, total_installments, created_at, updated_at) VALUES ('u01-tx-checking', 'ws-u01', 'u01-admin', 'u01-checking', 'EXPENSE', 1000, ?, 'Conta original', 'paid', 1, 1, ?, ?)`, now, now, now)
		beforeChecking := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		var hookErr error
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
		h.testHooks = &recurringEditTestHooks{afterInvestmentAccountPrecheck: func() {
			_, hookErr = db.Exec(`UPDATE accounts SET type='INVESTMENT' WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		}}
		req := httptest.NewRequest(http.MethodPut, "/transacoes/u01-tx-checking", strings.NewReader(u01UpdateExpenseForm("u01-checking", "Tentativa U01H").Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rr := httptest.NewRecorder()
		h.HandleAtualizarTransacao(rr, req, "u01-tx-checking")
		if hookErr != nil {
			t.Fatal(hookErr)
		}
		if rr.Code != http.StatusForbidden {
			t.Fatalf("status=%d want=403 body=%q", rr.Code, rr.Body.String())
		}
		var accountID, description string
		if err := db.QueryRow(`SELECT account_id, description FROM transactions WHERE id='u01-tx-checking' AND workspace_id='ws-u01'`).Scan(&accountID, &description); err != nil {
			t.Fatal(err)
		}
		if accountID != "u01-checking" || description != "Conta original" {
			t.Fatalf("denied update mutated transaction: account=%s description=%q", accountID, description)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != beforeChecking {
			t.Fatalf("balance=%d want=%d", got, beforeChecking)
		}
	})
}

func TestInvestmentAuthorizationGuardFailsClosedOnQueryError(t *testing.T) {
	t.Run("precheck", func(t *testing.T) {
		db := openTestDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		h := TransactionHandler{DB: db, WorkspaceID: "ws-u01", UserID: "u01-admin"}
		rr := httptest.NewRecorder()
		if h.guardInvestmentAccountMutation(rr, "u01-investment") {
			t.Fatal("guard allowed with unavailable database")
		}
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d want=500 body=%q", rr.Code, rr.Body.String())
		}
	})

	t.Run("transactional revalidation", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		beforeCount := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`)
		beforeChecking := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`)
		var hookErr error
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-manager"}
		h.testHooks = &recurringEditTestHooks{afterInvestmentAccountPrecheck: func() {
			_, hookErr = fixtureHandlerExec(t, db, `DROP TABLE workspace_members`)
		}}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", u01InvestmentExpenseForm()))
		if hookErr != nil {
			t.Fatal(hookErr)
		}
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d want=500 body=%q", rr.Code, rr.Body.String())
		}
		if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`); got != beforeCount {
			t.Fatalf("transactions=%d want=%d", got, beforeCount)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != beforeChecking {
			t.Fatalf("balance=%d want=%d", got, beforeChecking)
		}
	})
}

func TestInvestmentAuthorizationIndependentOfInvestmentFeatureFlag(t *testing.T) {
	for _, flag := range []string{"false", "0", ""} {
		t.Run("flag_"+flag, func(t *testing.T) {
			t.Setenv("CONTABASE_FEATURE_INVESTMENTS", flag)
			db := seedInvestmentTransactionAccessFixture(t)
			h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
			rr := httptest.NewRecorder()
			h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", u01InvestmentExpenseForm()))
			if rr.Code != http.StatusForbidden {
				t.Fatalf("status=%d want=403 body=%q", rr.Code, rr.Body.String())
			}
			if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01'`); got != 0 {
				t.Fatalf("transactions=%d want=0", got)
			}
		})
	}
}

func TestGenericTransactionsOnCommonAccountsRemainAllowedForUser(t *testing.T) {
	t.Run("expense", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", u01CommonExpenseForm()))
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d want=200 body=%q", rr.Code, rr.Body.String())
		}
		if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01' AND account_id='u01-checking'`); got != 1 {
			t.Fatalf("transactions=%d want=1", got)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != 99000 {
			t.Fatalf("checking balance=%d want=99000", got)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-investment'`); got != 0 {
			t.Fatalf("investment balance=%d want=0", got)
		}
	})

	t.Run("transfer", func(t *testing.T) {
		db := seedInvestmentTransactionAccessFixture(t)
		now := time.Now().Unix()
		execTestSQL(t, db, `INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance, created_at, updated_at) VALUES ('u01-savings', 'ws-u01', 'Poupança', 'SAVINGS', 0, 0, ?, ?)`, now, now)
		form := url.Values{
			"tipo":             {"transferencia"},
			"valor":            {"10,00"},
			"descricao":        {"Transferência comum U01H"},
			"data":             {"2026-12-01"},
			"origem_conta_id":  {"u01-checking"},
			"destino_conta_id": {"u01-savings"},
			"status_pagamento": {"paid"},
		}
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, u01MultipartFormRequest(t, "/transacoes", form))
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d want=200 body=%q", rr.Code, rr.Body.String())
		}
		if got := u01QueryInt64(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-u01' AND type='TRANSFER'`); got != 1 {
			t.Fatalf("transfers=%d want=1", got)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-checking'`); got != 99000 {
			t.Fatalf("checking balance=%d want=99000", got)
		}
		if got := u01QueryInt64(t, db, `SELECT current_balance FROM accounts WHERE workspace_id='ws-u01' AND id='u01-savings'`); got != 1000 {
			t.Fatalf("savings balance=%d want=1000", got)
		}
	})
}

func TestInvestmentAccountGuardNoDeadlockWithSingleSQLiteConnection(t *testing.T) {
	db := openTestDB(t)
	db.SetMaxOpenConns(1)
	seedInvestmentTransactionAccessFixtureOnDB(t, db)
	type result struct {
		accountCount int
		err          error
		status       int
		body         string
	}
	req := u01MultipartFormRequest(t, "/transacoes", u01CommonExpenseForm())
	done := make(chan result, 1)
	go func() {
		h := TransactionHandler{DB: db, Templates: investmentAccessStubTemplates{}, WorkspaceID: "ws-u01", UserID: "u01-user"}
		accounts, err := h.queryFormAccounts()
		if err != nil {
			done <- result{err: err}
			return
		}
		rr := httptest.NewRecorder()
		h.HandleSalvarTransacao(rr, req)
		done <- result{accountCount: len(accounts), status: rr.Code, body: rr.Body.String()}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("queryFormAccounts: %v", got.err)
		}
		if got.accountCount != 1 {
			t.Fatalf("USER form accounts=%d want=1 (investment hidden)", got.accountCount)
		}
		if got.status != http.StatusOK {
			t.Fatalf("USER common create status=%d want=200 body=%q", got.status, got.body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("possible deadlock with single-connection SQLite pool")
	}
}
