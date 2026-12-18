package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestB12UserPaysExpenseWithEligibleAccountAndIdempotentReplay(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	dueDate := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-expense", f.admin, f.checking, "", "EXPENSE", 12345, "pending", txDate, "Despesa operacional", f.expenseCategory, "", "")
	execTestSQL(t, db, `UPDATE transactions SET due_date = ?, notes = 'nota preservada' WHERE id = 'b12-expense'`, dueDate)
	execTestSQL(t, db, `UPDATE transactions SET updated_at = 100 WHERE id = 'b12-expense'`)

	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	run := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		form := url.Values{
			"payment_action":     {"paid"},
			"payment_date":       {"2026-07-14"},
			"payment_account_id": {f.savings},
			"valor":              {"1,00"},
			"descricao":          {"tentativa de manipulação"},
		}
		h.HandleTogglePagamento(rr, formPost("/transacoes/b12-expense/status-pagamento", form), "b12-expense")
		return rr
	}
	if rr := run(); rr.Code != http.StatusOK {
		t.Fatalf("USER pay status=%d body=%q", rr.Code, rr.Body.String())
	}

	var status, description, accountID, notes string
	var amount, dueAfter int64
	if err := db.QueryRow(`SELECT status, description, account_id, amount, due_date, notes FROM transactions WHERE id='b12-expense'`).Scan(&status, &description, &accountID, &amount, &dueAfter, &notes); err != nil {
		t.Fatal(err)
	}
	wantPaidAt := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC).Unix()
	if status != "paid" || description != "Despesa operacional" || accountID != f.savings || amount != 12345 || dueAfter != dueDate || notes != "nota preservada" {
		t.Fatalf("settled fields = status %q desc %q account %q amount %d due %d notes %q", status, description, accountID, amount, dueAfter, notes)
	}
	if got := b12Scalar(t, db, `SELECT paid_at FROM transactions WHERE id='b12-expense'`); got != wantPaidAt {
		t.Fatalf("paid_at = %d, want %d", got, wantPaidAt)
	}
	if got := b12AccountBalance(t, db, f.savings); got != 50000-12345 {
		t.Fatalf("savings balance = %d, want %d", got, 50000-12345)
	}
	if got := b12AccountBalance(t, db, f.checking); got != 100000 {
		t.Fatalf("checking balance changed: %d", got)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id='b12-expense'`); got != 1 {
		t.Fatalf("history count = %d, want 1", got)
	}

	balanceAfter := b12AccountBalance(t, db, f.savings)
	if rr := run(); rr.Code != http.StatusOK {
		t.Fatalf("USER replay status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12AccountBalance(t, db, f.savings); got != balanceAfter {
		t.Fatalf("replay duplicated balance effect: %d -> %d", balanceAfter, got)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id='b12-expense'`); got != 1 {
		t.Fatalf("replay duplicated history: %d", got)
	}
}

func TestB12UserConfirmsIncomeOnWallet(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-income", f.admin, f.wallet, "", "INCOME", 4500, "pending", txDate, "Receita operacional", f.incomeCategory, "", "")

	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	rr := httptest.NewRecorder()
	h.HandleTogglePagamento(rr, formPost("/transacoes/b12-income/status-pagamento", url.Values{"payment_date": {"2026-07-15"}}), "b12-income")
	if rr.Code != http.StatusOK {
		t.Fatalf("USER income status=%d body=%q", rr.Code, rr.Body.String())
	}
	var status string
	var amount int64
	if err := db.QueryRow(`SELECT status, amount FROM transactions WHERE id='b12-income'`).Scan(&status, &amount); err != nil {
		t.Fatal(err)
	}
	if status != "paid" || amount != 4500 {
		t.Fatalf("income = %q/%d", status, amount)
	}
	if got := b12AccountBalance(t, db, f.wallet); got != 20000+4500 {
		t.Fatalf("wallet balance = %d, want %d", got, 20000+4500)
	}
}

func TestB12UserSettlementConcurrencyDoesNotDuplicateEffect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b12-settle-concurrent.db")
	dbs := openLockingRuntimeDBsAt(t, path, "")
	f := seedB12Fixture(t, dbs.DB)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-concurrent", f.admin, f.checking, "", "EXPENSE", 2500, "pending", txDate, "Concorrente", f.expenseCategory, "", "")
	h := TransactionHandler{DB: dbs.DB, WriterDB: dbs.Immediate, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}

	var wg sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := httptest.NewRecorder()
			h.HandleTogglePagamento(rr, formPost("/transacoes/b12-concurrent/status-pagamento", url.Values{
				"payment_action": {"paid"},
				"payment_date":   {"2026-07-14"},
			}), "b12-concurrent")
			results <- rr.Code
		}()
	}
	wg.Wait()
	close(results)
	for code := range results {
		if code != http.StatusOK {
			t.Fatalf("concurrent USER settlement status=%d", code)
		}
	}
	if got := b12AccountBalance(t, dbs.DB, f.checking); got != 100000-2500 {
		t.Fatalf("balance after concurrent settlement = %d, want %d", got, 100000-2500)
	}
	if got := b12Scalar(t, dbs.DB, `SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id='b12-concurrent'`); got != 1 {
		t.Fatalf("history after concurrent settlement = %d, want 1", got)
	}
}

func TestB12UserSettlementBlocksOperationalAndProtectionBypasses(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-paid", f.admin, f.checking, "", "EXPENSE", 1000, "paid", txDate, "Pago", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-transfer", f.admin, f.checking, f.savings, "TRANSFER", 2000, "pending", txDate, "Transferência", "", "", "")
	insertB12Transaction(t, f, "b12-card-tx", f.admin, f.card, "", "EXPENSE", 3000, "pending", txDate, "Cartão", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-invest-tx", f.admin, f.investment, "", "EXPENSE", 4000, "pending", txDate, "Investimento", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-dest-invest", f.admin, f.checking, f.investment, "EXPENSE", 5000, "pending", txDate, "Destino investimento", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-normal", f.admin, f.checking, "", "EXPENSE", 6000, "pending", txDate, "Normal", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-scheduled", f.admin, f.checking, "", "EXPENSE", 7000, "pending", txDate, "Agendado", f.expenseCategory, "", "")
	execTestSQL(t, db, `UPDATE transactions SET scheduled_payment_at = ?, scheduled_payment_date_civil = '2026-07-25' WHERE id='b12-scheduled'`, txDate+86400)

	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	beforeBalances := map[string]int64{
		f.checking:   b12AccountBalance(t, db, f.checking),
		f.savings:    b12AccountBalance(t, db, f.savings),
		f.card:       b12AccountBalance(t, db, f.card),
		f.investment: b12AccountBalance(t, db, f.investment),
	}
	post := func(id string, values url.Values) int {
		rr := httptest.NewRecorder()
		h.HandleTogglePagamento(rr, formPost("/transacoes/"+id+"/status-pagamento", values), id)
		return rr.Code
	}

	cases := []struct {
		name   string
		id     string
		values url.Values
		want   int
	}{
		{"undo payment", "b12-paid", url.Values{"payment_action": {"pending"}}, http.StatusForbidden},
		{"schedule", "b12-normal", url.Values{"payment_action": {"scheduled"}, "scheduled_payment_date": {"2026-07-25"}}, http.StatusForbidden},
		{"clear schedule", "b12-scheduled", url.Values{"payment_action": {"clear_schedule"}}, http.StatusForbidden},
		{"transfer", "b12-transfer", url.Values{"payment_action": {"paid"}}, http.StatusForbidden},
		{"credit card transaction", "b12-card-tx", url.Values{"payment_action": {"paid"}}, http.StatusForbidden},
		{"investment transaction", "b12-invest-tx", url.Values{"payment_action": {"paid"}}, http.StatusForbidden},
		{"investment destination", "b12-dest-invest", url.Values{"payment_action": {"paid"}}, http.StatusForbidden},
		{"investment payment account", "b12-normal", url.Values{"payment_action": {"paid"}, "payment_account_id": {f.investment}}, http.StatusForbidden},
		{"foreign payment account", "b12-normal", url.Values{"payment_action": {"paid"}, "payment_account_id": {f.foreignAccount}}, http.StatusBadRequest},
		{"archived payment account", "b12-normal", url.Values{"payment_action": {"paid"}, "payment_account_id": {f.archived}}, http.StatusBadRequest},
		{"card payment account", "b12-normal", url.Values{"payment_action": {"paid"}, "payment_account_id": {f.card}}, http.StatusBadRequest},
		{"unknown action", "b12-normal", url.Values{"payment_action": {"hack"}}, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if code := post(tc.id, tc.values); code != tc.want {
				t.Fatalf("status=%d want=%d", code, tc.want)
			}
			var status string
			if err := db.QueryRow(`SELECT status FROM transactions WHERE id=?`, tc.id).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if tc.id == "b12-paid" && status != "paid" {
				t.Fatalf("undo mutated status to %q", status)
			}
			if tc.id != "b12-paid" && status != "pending" {
				t.Fatalf("denied action mutated status to %q", status)
			}
		})
	}
	for accountID, before := range beforeBalances {
		if got := b12AccountBalance(t, db, accountID); got != before {
			t.Fatalf("account %s balance mutated: %d -> %d", accountID, before, got)
		}
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transaction_status_history WHERE workspace_id = ?`, f.ws); got != 0 {
		t.Fatalf("denied actions created history: %d", got)
	}

	// Foreign workspace target is never found/mutated.
	if code := post("b12-foreign-tx", url.Values{"payment_action": {"paid"}}); code != http.StatusNotFound {
		t.Fatalf("foreign transaction status=%d want 404", code)
	}

	// Stale presentation role and removed membership cannot bypass DB revalidation.
	insertB12Transaction(t, f, "b12-membership", f.admin, f.checking, "", "EXPENSE", 800, "pending", txDate, "Membership", f.expenseCategory, "", "")
	execTestSQL(t, db, `DELETE FROM workspace_members WHERE workspace_id=? AND user_id=?`, f.ws, f.user2)
	h2 := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user2, Role: "ADMIN"}
	rr := httptest.NewRecorder()
	h2.HandleTogglePagamento(rr, formPost("/transacoes/b12-membership/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-membership")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("removed membership status=%d want 403 body=%q", rr.Code, rr.Body.String())
	}
	execTestSQL(t, db, `INSERT INTO workspace_members (workspace_id, user_id, role, joined_at) VALUES (?, ?, 'USER', ?)`, f.ws, f.user2, time.Now().Unix())
	// Stale handler Role ADMIN still revalidates as USER and cannot settle a card transaction.
	rr = httptest.NewRecorder()
	h2.HandleTogglePagamento(rr, formPost("/transacoes/b12-card-tx/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-card-tx")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("stale ADMIN role on USER membership status=%d want 403 body=%q", rr.Code, rr.Body.String())
	}

	// Concurrent conversion to INVESTMENT is covered by transactional reads;
	// converting before the write must deny the mutation.
	insertB12Transaction(t, f, "b12-converted", f.admin, f.savings, "", "EXPENSE", 900, "pending", txDate, "Convertida", f.expenseCategory, "", "")
	execTestSQL(t, db, `UPDATE accounts SET type='INVESTMENT' WHERE id=?`, f.savings)
	rr = httptest.NewRecorder()
	h.HandleTogglePagamento(rr, formPost("/transacoes/b12-converted/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-converted")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("converted investment account status=%d want 403 body=%q", rr.Code, rr.Body.String())
	}
	var convertedStatus string
	if err := db.QueryRow(`SELECT status FROM transactions WHERE id='b12-converted'`).Scan(&convertedStatus); err != nil {
		t.Fatal(err)
	}
	if convertedStatus != "pending" {
		t.Fatalf("converted account denial mutated status=%q", convertedStatus)
	}
}

func TestB12InvestmentGuardWorksWithFeatureFlagStates(t *testing.T) {
	for _, flag := range []string{"true", "false", ""} {
		t.Run("flag="+flag, func(t *testing.T) {
			t.Setenv("CONTABASE_FEATURE_INVESTMENTS", flag)
			db := openTestDB(t)
			defer db.Close()
			f := seedB12Fixture(t, db)
			txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
			insertB12Transaction(t, f, "b12-invest-flag", f.admin, f.investment, "", "EXPENSE", 100, "pending", txDate, "Flag", f.expenseCategory, "", "")
			h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
			rr := httptest.NewRecorder()
			h.HandleTogglePagamento(rr, formPost("/transacoes/b12-invest-flag/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-invest-flag")
			if rr.Code != http.StatusForbidden {
				t.Fatalf("status=%d want 403 body=%q", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestB12UserSettlementRollbackOnHistoryFailure(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-rollback", f.admin, f.checking, "", "EXPENSE", 1500, "pending", txDate, "Rollback", f.expenseCategory, "", "")
	execTestSQL(t, db, `CREATE TRIGGER b12_fail_history BEFORE INSERT ON transaction_status_history BEGIN SELECT RAISE(ABORT, 'forced history failure'); END`)
	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	rr := httptest.NewRecorder()
	h.HandleTogglePagamento(rr, formPost("/transacoes/b12-rollback/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-rollback")
	if rr.Code == http.StatusOK {
		t.Fatalf("forced failure unexpectedly succeeded")
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM transactions WHERE id='b12-rollback'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("status after rollback = %q, want pending", status)
	}
	if got := b12AccountBalance(t, db, f.checking); got != 100000 {
		t.Fatalf("balance after rollback = %d, want 100000", got)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id='b12-rollback'`); got != 0 {
		t.Fatalf("history after rollback = %d", got)
	}
}

func TestB12UserCannotSettleArchivedSourceAccount(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-archived-source", f.admin, f.archived, "", "EXPENSE", 1000, "pending", txDate, "Conta arquivada", f.expenseCategory, "", "")
	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	rr := httptest.NewRecorder()
	h.HandleTogglePagamento(rr, formPost("/transacoes/b12-archived-source/status-pagamento", url.Values{"payment_action": {"paid"}, "payment_date": {"2026-07-14"}}), "b12-archived-source")
	if rr.Code != http.StatusForbidden {
		t.Fatalf("USER archived source status=%d want 403 body=%q", rr.Code, rr.Body.String())
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM transactions WHERE id='b12-archived-source'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" {
		t.Fatalf("archived source denial mutated status=%q", status)
	}
	if got := b12AccountBalance(t, db, f.archived); got != 0 {
		t.Fatalf("archived source denial mutated balance=%d", got)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transaction_status_history WHERE transaction_id='b12-archived-source'`); got != 0 {
		t.Fatalf("archived source denial created history=%d", got)
	}

	// ADMIN/MANAGER keep the pre-existing capability.
	insertB12Transaction(t, f, "b12-archived-source-manager", f.admin, f.archived, "", "EXPENSE", 1000, "pending", txDate, "Conta arquivada gestor", f.expenseCategory, "", "")
	mh := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.manager, Role: "MANAGER"}
	mrr := httptest.NewRecorder()
	mh.HandleTogglePagamento(mrr, formPost("/transacoes/b12-archived-source-manager/status-pagamento", url.Values{"payment_action": {"paid"}, "payment_date": {"2026-07-14"}}), "b12-archived-source-manager")
	if mrr.Code != http.StatusOK {
		t.Fatalf("MANAGER archived source status=%d body=%q", mrr.Code, mrr.Body.String())
	}
	if err := db.QueryRow(`SELECT status FROM transactions WHERE id='b12-archived-source-manager'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "paid" {
		t.Fatalf("MANAGER archived source status=%q want paid", status)
	}
}

func TestB12SettlementFailsClosedWhenAuthorizationLookupFails(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-auth-fail", f.admin, f.checking, "", "EXPENSE", 1200, "pending", txDate, "Auth fail", f.expenseCategory, "", "")
	h := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	h.testHooks = &recurringEditTestHooks{membershipLookupError: errors.New("simulated membership lookup failure")}
	rr := httptest.NewRecorder()
	h.HandleTogglePagamento(rr, formPost("/transacoes/b12-auth-fail/status-pagamento", url.Values{"payment_action": {"paid"}}), "b12-auth-fail")
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("auth lookup failure status=%d want 500 body=%q", rr.Code, rr.Body.String())
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM transactions WHERE id='b12-auth-fail'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || b12AccountBalance(t, db, f.checking) != 100000 {
		t.Fatalf("auth lookup failure mutated financial state: status=%q balance=%d", status, b12AccountBalance(t, db, f.checking))
	}
}
