package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestB12UserPaysInvoiceFullAndPartialWithIdempotency(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	execTestSQL(t, db, `DELETE FROM invoice_payments WHERE workspace_id='ws-test'`)

	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}

	// Partial payment with the durable operation key.
	key := uuid.NewString()
	partialForm := func(amount, requestKey string) url.Values {
		form := url.Values{
			"invoice_id":         {"invoice-2026-08"},
			"payment_account_id": {"checking-test"},
			"payment_mode":       {"partial"},
			"payment_amount":     {amount},
			"payment_date":       {"2026-08-10"},
		}
		if requestKey != "" {
			form.Set("request_id", requestKey)
		}
		return form
	}
	post := func(form url.Values) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}

	rr := post(partialForm("100,00", key))
	if rr.Code != http.StatusOK {
		t.Fatalf("USER partial status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("payment count after partial = %d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 90000 {
		t.Fatalf("balance after partial = %d, want 90000", got)
	}
	var paidAmount int64
	if err := db.QueryRow(`SELECT paid_amount FROM invoices WHERE id='invoice-2026-08'`).Scan(&paidAmount); err != nil || paidAmount != 10000 {
		t.Fatalf("invoice paid_amount = %d err=%v", paidAmount, err)
	}

	// Replay of the same intent is idempotent and produces no new debit.
	if rr := post(partialForm("100,00", key)); rr.Code != http.StatusOK {
		t.Fatalf("USER partial replay status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("replay duplicated payment count = %d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 90000 {
		t.Fatalf("replay duplicated debit: %d", got)
	}

	// Same operation identity with a different payload is rejected.
	if rr := post(partialForm("150,00", key)); rr.Code != http.StatusConflict {
		t.Fatalf("mismatched replay status=%d want 409 body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("mismatch created payment count = %d", got)
	}

	// A second legitimate payment of the same value with a fresh key is accepted.
	if rr := post(partialForm("100,00", uuid.NewString())); rr.Code != http.StatusOK {
		t.Fatalf("second legitimate partial status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 2 {
		t.Fatalf("legitimate second payment count = %d, want 2", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 80000 {
		t.Fatalf("balance after second payment = %d, want 80000", got)
	}

	// User without an operation key cannot register a keyless partial intent.
	if rr := post(partialForm("10,00", "")); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing operation key status=%d want 422 body=%q", rr.Code, rr.Body.String())
	}

	// Remaining balance is settled fully.
	settle := url.Values{
		"invoice_id":         {"invoice-2026-08"},
		"payment_account_id": {"checking-test"},
		"payment_mode":       {"settle"},
		"confirm_settle":     {"1"},
		"payment_date":       {"2026-08-11"},
	}
	if rr := post(settle); rr.Code != http.StatusOK {
		t.Fatalf("USER settle status=%d body=%q", rr.Code, rr.Body.String())
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM invoices WHERE id='invoice-2026-08'`).Scan(&status); err != nil || status != "PAID" {
		t.Fatalf("invoice status=%q err=%v", status, err)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 75000 {
		t.Fatalf("balance after settle = %d, want 75000", got)
	}
}

func TestB12UserPartialPaymentConcurrencyAndOverpayProtection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b12-invoice-concurrent.db")
	dbs := openLockingRuntimeDBsAt(t, path, "")
	seedInvoicePaymentScenario(t, dbs.DB)
	execTestSQL(t, dbs.DB, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, dbs.DB, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	h := FaturasHandler{DB: dbs.DB, WriterDB: dbs.Immediate, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}

	post := func(key, amount string) int {
		form := url.Values{
			"invoice_id":         {"invoice-2026-08"},
			"payment_account_id": {"checking-test"},
			"payment_mode":       {"partial"},
			"payment_amount":     {amount},
			"payment_date":       {"2026-08-10"},
			"request_id":         {key},
		}
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr.Code
	}

	key := uuid.NewString()
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- post(key, "100,00")
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Fatalf("concurrent replay status=%d want 200", code)
		}
	}
	if got := b12Scalar(t, dbs.DB, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("concurrent replay payment count=%d want 1", got)
	}
	if got := b12AccountBalance(t, dbs.DB, "checking-test"); got != 90000 {
		t.Fatalf("concurrent replay balance=%d want 90000", got)
	}

	// Two distinct concurrent intents totaling over the pending balance cannot overpay.
	keyA, keyB := uuid.NewString(), uuid.NewString()
	results := make(chan int, 2)
	wg.Add(2)
	for _, k := range []string{keyA, keyB} {
		go func(requestKey string) {
			defer wg.Done()
			results <- post(requestKey, "150,00")
		}(k)
	}
	wg.Wait()
	close(results)
	success, conflictOrUnprocessable := 0, 0
	for code := range results {
		switch code {
		case http.StatusOK:
			success++
		case http.StatusUnprocessableEntity, http.StatusConflict:
			conflictOrUnprocessable++
		default:
			t.Fatalf("unexpected overpay status=%d", code)
		}
	}
	if success != 1 || conflictOrUnprocessable != 1 {
		t.Fatalf("overpay concurrency results success=%d rejected=%d", success, conflictOrUnprocessable)
	}
	if got := b12Scalar(t, dbs.DB, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 2 {
		t.Fatalf("overpay payment count=%d want 2", got)
	}
	var paidAmount int64
	if err := dbs.DB.QueryRow(`SELECT paid_amount FROM invoices WHERE id='invoice-2026-08'`).Scan(&paidAmount); err != nil {
		t.Fatal(err)
	}
	if paidAmount != 25000 {
		t.Fatalf("paid_amount overpay = %d, want 25000", paidAmount)
	}
}

func TestB12UserInvoiceRejectionsAndPreservedManagerBehavior(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	now := time.Now().Unix()
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `INSERT INTO workspaces (id, name) VALUES ('ws-foreign-invoice', 'Foreign')`)
	execTestSQL(t, db, `INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance, created_at, updated_at) VALUES
		('checking-archived-invoice', 'ws-test', 'Arquivada', 'CHECKING', 100000, 100000, ?, ?),
		('checking-investment-invoice', 'ws-test', 'Investimento', 'INVESTMENT', 100000, 100000, ?, ?),
		('checking-foreign-invoice', 'ws-foreign-invoice', 'Estrangeira', 'CHECKING', 100000, 100000, ?, ?)`, now, now, now, now, now, now)
	execTestSQL(t, db, `UPDATE accounts SET archived_at = ? WHERE id='checking-archived-invoice'`, now)

	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	post := func(values url.Values) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}
	base := func(mode string) url.Values {
		form := url.Values{
			"invoice_id":         {"invoice-2026-08"},
			"payment_account_id": {"checking-test"},
			"payment_mode":       {mode},
			"payment_date":       {"2026-08-10"},
		}
		if mode == "settle" {
			form.Set("confirm_settle", "1")
		}
		if mode == "partial" {
			form.Set("payment_amount", "100,00")
			form.Set("request_id", uuid.NewString())
		}
		return form
	}

	for _, accountID := range []string{"checking-archived-invoice", "checking-investment-invoice", "checking-foreign-invoice", "card-test"} {
		form := base("settle")
		form.Set("payment_account_id", accountID)
		if rr := post(form); rr.Code != http.StatusBadRequest {
			t.Fatalf("payment account %s status=%d want 400 body=%q", accountID, rr.Code, rr.Body.String())
		}
	}
	// Invalid partial amounts are rejected before any write.
	for _, amount := range []string{"300,00", "0", "-10,00"} {
		form := base("partial")
		form.Set("payment_amount", amount)
		if rr := post(form); rr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("partial amount %q status=%d want 422 body=%q", amount, rr.Code, rr.Body.String())
		}
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08'`); got != 0 {
		t.Fatalf("rejected requests created payments: %d", got)
	}

	// Paid invoice is rejected even for a fresh key.
	execTestSQL(t, db, `UPDATE invoices SET status='PAID', paid_at=? WHERE id='invoice-2026-08'`, now)
	if rr := post(base("settle")); rr.Code != http.StatusConflict {
		t.Fatalf("paid invoice settle status=%d want 409 body=%q", rr.Code, rr.Body.String())
	}
	if rr := post(base("partial")); rr.Code != http.StatusConflict {
		t.Fatalf("paid invoice partial status=%d want 409 body=%q", rr.Code, rr.Body.String())
	}
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_at=NULL WHERE id='invoice-2026-08'`)

	// Removing membership is revalidated inside the transaction.
	execTestSQL(t, db, `DELETE FROM workspace_members WHERE workspace_id='ws-test' AND user_id='user-test'`)
	form := base("settle")
	form.Set("payment_account_id", "checking-test")
	if rr := post(form); rr.Code != http.StatusForbidden {
		t.Fatalf("removed membership status=%d want 403 body=%q", rr.Code, rr.Body.String())
	}
	execTestSQL(t, db, `INSERT INTO workspace_members (workspace_id, user_id, role, joined_at) VALUES ('ws-test', 'user-test', 'MANAGER', ?)`, now)
	// Stale USER presentation role does not block preserved MANAGER behavior.
	partial := base("partial")
	partial.Del("request_id")
	if rr := post(partial); rr.Code != http.StatusOK {
		t.Fatalf("manager partial without key status=%d want 200 body=%q", rr.Code, rr.Body.String())
	}
}

func TestB12UserInvoiceIdempotencySurvivesHandlerRecreation(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	key := uuid.NewString()
	form := url.Values{
		"invoice_id":         {"invoice-2026-08"},
		"payment_account_id": {"checking-test"},
		"payment_mode":       {"partial"},
		"payment_amount":     {"100,00"},
		"payment_date":       {"2026-08-10"},
		"request_id":         {key},
	}
	for i := 0; i < 2; i++ {
		// A new handler after a hypothetical process restart has no memory of
		// the first request; the deterministic primary identity still replays.
		h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("restart replay %d status=%d body=%q", i, rr.Code, rr.Body.String())
		}
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("restart replay duplicated payments: %d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 90000 {
		t.Fatalf("restart replay balance=%d want 90000", got)
	}
}

func TestB12UserSettleModeCannotCreateKeylessPartialPayment(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	execTestSQL(t, db, `DELETE FROM invoice_payments WHERE workspace_id='ws-test'`)

	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	base := func(amount, requestID string) url.Values {
		form := url.Values{
			"invoice_id":         {"invoice-2026-08"},
			"payment_account_id": {"checking-test"},
			"payment_mode":       {"settle"},
			"confirm_settle":     {"1"},
			"payment_date":       {"2026-08-10"},
		}
		if amount != "" {
			form.Set("payment_amount", amount)
		}
		if requestID != "" {
			form.Set("request_id", requestID)
		}
		return form
	}
	post := func(form url.Values) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}
	paymentDescription := invoicePaymentDescription("Cartao Teste")
	assertNoMutation := func(t *testing.T) {
		t.Helper()
		if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE workspace_id='ws-test'`); got != 0 {
			t.Fatalf("rejected settle created invoice_payments: %d", got)
		}
		if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-test' AND description=?`, paymentDescription); got != 0 {
			t.Fatalf("rejected settle created payment transaction: %d", got)
		}
		if got := b12AccountBalance(t, db, "checking-test"); got != 100000 {
			t.Fatalf("rejected settle mutated balance: %d", got)
		}
		var status string
		var paidAmount int64
		if err := db.QueryRow(`SELECT status, paid_amount FROM invoices WHERE id='invoice-2026-08'`).Scan(&status, &paidAmount); err != nil {
			t.Fatal(err)
		}
		if status != "OPEN" || paidAmount != 0 {
			t.Fatalf("rejected settle mutated invoice: status=%q paid=%d", status, paidAmount)
		}
	}
	partialLowerNoKey := func() url.Values {
		f := base("100,00", "")
		f.Set("payment_mode", "partial")
		return f
	}
	invalidUpperMode := func() url.Values {
		f := base("100,00", "")
		f.Set("payment_mode", "SETTLE")
		return f
	}
	for name, form := range map[string]url.Values{
		"settle lower without key":    base("100,00", ""),
		"settle lower invalid key":    base("100,00", "not-a-uuid"),
		"settle lower valid key":      base("100,00", uuid.NewString()),
		"default settle lower no key": func() url.Values { f := base("100,00", ""); f.Del("payment_mode"); return f }(),
		"settle higher than pending":  base("300,00", ""),
		"partial mode without key":    partialLowerNoKey(),
		"unsupported mode":            invalidUpperMode(),
	} {
		t.Run(name, func(t *testing.T) {
			rr := post(form)
			if rr.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d want 422 body=%q", rr.Code, rr.Body.String())
			}
			if got := rr.Header().Get("X-Contabase-Payment-Result"); got != "rejected" {
				t.Fatalf("result header=%q want rejected", got)
			}
			assertNoMutation(t)
		})
	}

	// Explicit full amount in settle mode remains compatible.
	rr := post(base("250,00", ""))
	if rr.Code != http.StatusOK {
		t.Fatalf("legitimate settle status=%d body=%q", rr.Code, rr.Body.String())
	}
	var status string
	var paidAmount int64
	if err := db.QueryRow(`SELECT status, paid_amount FROM invoices WHERE id='invoice-2026-08'`).Scan(&status, &paidAmount); err != nil {
		t.Fatal(err)
	}
	if status != "PAID" || paidAmount != 25000 {
		t.Fatalf("legitimate settle invoice=%q paid=%d", status, paidAmount)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE workspace_id='ws-test' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("legitimate settle payment count=%d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 75000 {
		t.Fatalf("legitimate settle balance=%d", got)
	}
}

func TestB12PartialPaymentReplayAfterInvoiceBalanceChanged(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	execTestSQL(t, db, `DELETE FROM invoice_payments WHERE workspace_id='ws-test'`)
	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	form := func(amount, key string) url.Values {
		return url.Values{
			"invoice_id":         {"invoice-2026-08"},
			"payment_account_id": {"checking-test"},
			"payment_mode":       {"partial"},
			"payment_amount":     {amount},
			"payment_date":       {"2026-08-10"},
			"request_id":         {key},
		}
	}
	post := func(values url.Values) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}
	keyA, keyB := uuid.NewString(), uuid.NewString()
	if rr := post(form("100,00", keyA)); rr.Code != http.StatusOK {
		t.Fatalf("first partial status=%d body=%q", rr.Code, rr.Body.String())
	}
	if rr := post(form("150,00", keyB)); rr.Code != http.StatusOK {
		t.Fatalf("second partial status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 2 {
		t.Fatalf("payment count after settlement=%d want 2", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 75000 {
		t.Fatalf("balance after settlement=%d want 75000", got)
	}
	// Replaying an already committed partial operation remains a safe replay
	// even after the invoice reached PAID through another operation.
	for _, replay := range []url.Values{form("100,00", keyA), form("150,00", keyB)} {
		rr := post(replay)
		if rr.Code != http.StatusOK {
			t.Fatalf("post-settlement replay status=%d body=%q", rr.Code, rr.Body.String())
		}
		if got := rr.Header().Get("X-Contabase-Payment-Result"); got != "confirmed" {
			t.Fatalf("replay result header=%q", got)
		}
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 2 {
		t.Fatalf("replay duplicated payment count=%d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 75000 {
		t.Fatalf("replay duplicated debit: %d", got)
	}
	// A fresh operation after PAID is rejected without effects.
	before := b12Scalar(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-test'`)
	fresh := form("1,00", uuid.NewString())
	if rr := post(fresh); rr.Code != http.StatusConflict {
		t.Fatalf("fresh payment on paid invoice status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM transactions WHERE workspace_id='ws-test'`); got != before {
		t.Fatalf("rejected fresh payment created transaction: %d -> %d", before, got)
	}
}

func TestB12PartialPaymentReversedOperationRejected(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	execTestSQL(t, db, `DELETE FROM invoice_payments WHERE workspace_id='ws-test'`)
	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	key := uuid.NewString()
	values := url.Values{
		"invoice_id":         {"invoice-2026-08"},
		"payment_account_id": {"checking-test"},
		"payment_mode":       {"partial"},
		"payment_amount":     {"100,00"},
		"payment_date":       {"2026-08-10"},
		"request_id":         {key},
	}
	post := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}
	if rr := post(); rr.Code != http.StatusOK {
		t.Fatalf("initial partial status=%d body=%q", rr.Code, rr.Body.String())
	}
	execTestSQL(t, db, `UPDATE invoice_payments SET reversed_at=?, reversed_by='user-test' WHERE id=?`, time.Now().Unix(), invoicePaymentOperationID("ws-test", "row", key))
	rr := post()
	if rr.Code != http.StatusConflict {
		t.Fatalf("reversed replay status=%d want 409 body=%q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("X-Contabase-Payment-Result"); got != "conflict_reversed" {
		t.Fatalf("reversed replay result=%q want conflict_reversed", got)
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08'`); got != 1 {
		t.Fatalf("reversed replay created payment rows: %d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 90000 {
		t.Fatalf("reversed replay mutated balance: %d", got)
	}
}

func TestB12PartialPaymentCommitFailureReturnsIndeterminate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b12-partial-commit-fail.db")
	dbs := openLockingRuntimeDBsAt(t, path, "")
	seedInvoicePaymentScenario(t, dbs.DB)
	execTestSQL(t, dbs.DB, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, dbs.DB, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	h := FaturasHandler{DB: dbs.DB, WriterDB: openCommitFailWriterDB(t, path), Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	form := url.Values{
		"invoice_id":         {"invoice-2026-08"},
		"payment_account_id": {"checking-test"},
		"payment_mode":       {"partial"},
		"payment_amount":     {"100,00"},
		"payment_date":       {"2026-08-10"},
		"request_id":         {uuid.NewString()},
	}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.HandlePagarFatura(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("commit failure status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("X-Contabase-Payment-Result"); got != "indeterminate" {
		t.Fatalf("commit failure result=%q want indeterminate", got)
	}
}

func TestB12UserPartialPaymentRollbackAllowsSafeRetryWithSameKey(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()
	seedInvoicePaymentScenario(t, db)
	execTestSQL(t, db, `UPDATE workspace_members SET role='USER' WHERE workspace_id='ws-test' AND user_id='user-test'`)
	execTestSQL(t, db, `UPDATE invoices SET status='OPEN', paid_amount=0, paid_at=NULL WHERE id='invoice-2026-08'`)
	key := uuid.NewString()
	form := url.Values{
		"invoice_id":         {"invoice-2026-08"},
		"payment_account_id": {"checking-test"},
		"payment_mode":       {"partial"},
		"payment_amount":     {"100,00"},
		"payment_date":       {"2026-08-10"},
		"request_id":         {key},
	}
	h := FaturasHandler{DB: db, WriterDB: db, Templates: testInvoicePaymentTemplates(t), WorkspaceID: "ws-test", UserID: "user-test", Role: "USER"}
	post := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/cartoes/faturas/pagar", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h.HandlePagarFatura(rr, req)
		return rr
	}
	execTestSQL(t, db, `CREATE TRIGGER b12_fail_invoice_payment BEFORE INSERT ON invoice_payments BEGIN SELECT RAISE(ABORT, 'forced payment failure'); END`)
	if rr := post(); rr.Code == http.StatusOK {
		t.Fatal("forced payment failure unexpectedly succeeded")
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08'`); got != 0 {
		t.Fatalf("failed payment left rows: %d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 100000 {
		t.Fatalf("failed payment mutated balance: %d", got)
	}
	execTestSQL(t, db, `DROP TRIGGER b12_fail_invoice_payment`)
	if rr := post(); rr.Code != http.StatusOK {
		t.Fatalf("retry with same key status=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := b12Scalar(t, db, `SELECT COUNT(*) FROM invoice_payments WHERE invoice_id='invoice-2026-08' AND reversed_at IS NULL`); got != 1 {
		t.Fatalf("retry payment count=%d", got)
	}
	if got := b12AccountBalance(t, db, "checking-test"); got != 90000 {
		t.Fatalf("retry balance=%d want 90000", got)
	}
}
