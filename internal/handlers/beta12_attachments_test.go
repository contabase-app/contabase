package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func b12SeedAttachmentEnv(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("DATA_DIR", filepath.Join(root, "state"))
	t.Setenv("UPLOADS_DIR", filepath.Join(root, "uploads"))
	return root
}

func b12UploadDir(root, workspaceID string) string {
	return filepath.Join(root, "uploads", workspaceID)
}

func b12ListUploadFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read upload dir: %v", err)
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			out = append(out, entry.Name())
		}
	}
	return out
}

func TestB12AdminCreatesUserPaysUserUploadsAndAuthorizedUsersRead(t *testing.T) {
	root := b12SeedAttachmentEnv(t)
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-attach-expense", f.admin, f.checking, "", "EXPENSE", 2500, "pending", txDate, "Despesa com comprovante", f.expenseCategory, "", "")
	execTestSQL(t, db, `UPDATE transactions SET notes='observação original', updated_at=100 WHERE id='b12-attach-expense'`)

	paymentHandler := TransactionHandler{DB: db, WriterDB: db, Templates: testPaidInvoiceMutationTemplates(), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	payRR := httptest.NewRecorder()
	paymentHandler.HandleTogglePagamento(payRR, formPost("/transacoes/b12-attach-expense/status-pagamento", url.Values{
		"payment_action": {"paid"},
		"payment_date":   {"2026-07-14"},
	}), "b12-attach-expense")
	if payRR.Code != http.StatusOK {
		t.Fatalf("USER pay status=%d body=%q", payRR.Code, payRR.Body.String())
	}

	type snapshot struct {
		status, accountID, description, notes, attachment string
		amount, date, dueDate                             int64
		paidAt                                            int64
		categoryID                                        string
		updatedAt                                         int64
	}
	read := func() snapshot {
		var s snapshot
		if err := db.QueryRow(`
			SELECT status, account_id, COALESCE(description,''), COALESCE(notes,''), COALESCE(attachment_path,''),
				amount, date, COALESCE(due_date,0), COALESCE(paid_at,0), COALESCE(category_id,''), updated_at
			FROM transactions WHERE id='b12-attach-expense'
		`).Scan(&s.status, &s.accountID, &s.description, &s.notes, &s.attachment, &s.amount, &s.date, &s.dueDate, &s.paidAt, &s.categoryID, &s.updatedAt); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := read()
	payload := []byte("%PDF-1.4\ncomprovante sintético")
	req := newUploadRequest(t, "anexo", "recibo.pdf", payload)
	rr := httptest.NewRecorder()
	uploadHandler := TransactionHandler{DB: db, WriterDB: db, Templates: manualInvoiceTemplateForTest(t), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	uploadHandler.HandleUploadAnexo(rr, req, "b12-attach-expense")
	if rr.Code != http.StatusOK {
		t.Fatalf("USER upload status=%d body=%q", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Detalhes do lançamento") {
		t.Fatalf("upload response did not render read-only details: %q", rr.Body.String())
	}
	after := read()
	if after.attachment == "" || !strings.HasPrefix(after.attachment, "uploads/"+f.ws+"/") || !strings.HasSuffix(after.attachment, ".pdf") {
		t.Fatalf("attachment_path = %q", after.attachment)
	}
	if after.status != before.status || after.accountID != before.accountID || after.description != before.description ||
		after.notes != before.notes || after.amount != before.amount || after.date != before.date ||
		after.dueDate != before.dueDate || after.paidAt != before.paidAt || after.categoryID != before.categoryID {
		t.Fatalf("upload changed financial fields: before=%+v after=%+v", before, after)
	}
	if after.updatedAt < 100 {
		t.Fatalf("updated_at = %d", after.updatedAt)
	}
	fullPath, err := safeAttachmentFullPath(f.ws, after.attachment)
	if err != nil {
		t.Fatalf("resolved attachment path: %v", err)
	}
	stored, err := os.ReadFile(fullPath)
	if err != nil {
		t.Fatalf("stored attachment missing: %v", err)
	}
	if !bytes.Equal(stored, payload) {
		t.Fatalf("stored attachment content mismatch")
	}

	// USER and other authorized members can consult the operational receipt.
	for name, userID := range map[string]string{"user": f.user, "user2": f.user2, "manager": f.manager, "admin": f.admin} {
		if !CanUserReadTransactionAttachment(db, f.ws, "b12-attach-expense", userID) {
			t.Fatalf("%s cannot read eligible receipt", name)
		}
	}
	if CanUserReadTransactionAttachment(db, f.ws, "b12-attach-expense", f.foreignUser) {
		t.Fatal("foreign user read receipt")
	}
	downloadRR := httptest.NewRecorder()
	downloadHandler := TransactionHandler{DB: db, WorkspaceID: f.ws}
	downloadHandler.HandleDownloadAnexo(downloadRR, httptest.NewRequest(http.MethodGet, "/transacoes/b12-attach-expense/anexo", nil), "b12-attach-expense")
	if downloadRR.Code != http.StatusOK || !bytes.Equal(downloadRR.Body.Bytes(), payload) {
		t.Fatalf("download status=%d body=%q", downloadRR.Code, downloadRR.Body.String())
	}
	if !strings.HasPrefix(downloadRR.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("Content-Disposition = %q", downloadRR.Header().Get("Content-Disposition"))
	}

	// USER cannot replace an existing receipt; original path and file remain.
	filesBefore := b12ListUploadFiles(t, b12UploadDir(root, f.ws))
	replaceReq := newUploadRequest(t, "anexo", "outro.pdf", []byte("%PDF-1.4\noutro"))
	replaceRR := httptest.NewRecorder()
	uploadHandler.HandleUploadAnexo(replaceRR, replaceReq, "b12-attach-expense")
	if replaceRR.Code != http.StatusConflict {
		t.Fatalf("replace status=%d want 409 body=%q", replaceRR.Code, replaceRR.Body.String())
	}
	if got := read().attachment; got != after.attachment {
		t.Fatalf("replace changed attachment_path: %q -> %q", after.attachment, got)
	}
	if filesAfter := b12ListUploadFiles(t, b12UploadDir(root, f.ws)); len(filesAfter) != len(filesBefore) {
		t.Fatalf("replace left orphan files: before=%v after=%v", filesBefore, filesAfter)
	}
}

func TestB12UserAttachmentEligibilityConcurrencyAndValidation(t *testing.T) {
	root := b12SeedAttachmentEnv(t)
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()

	insertB12Transaction(t, f, "b12-attach-own", f.user, f.checking, "", "EXPENSE", 1000, "paid", txDate, "Própria", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-attach-other", f.admin, f.checking, "", "EXPENSE", 1000, "pending", txDate, "Terceiro elegível", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-attach-transfer", f.admin, f.checking, f.savings, "TRANSFER", 1000, "paid", txDate, "Transferência", "", "", "")
	insertB12Transaction(t, f, "b12-attach-card", f.admin, f.card, "", "EXPENSE", 1000, "paid", txDate, "Cartão", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-attach-invest", f.admin, f.investment, "", "EXPENSE", 1000, "paid", txDate, "Investimento", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-attach-archived", f.admin, f.archived, "", "EXPENSE", 1000, "paid", txDate, "Arquivada", f.expenseCategory, "", "")
	insertB12Transaction(t, f, "b12-attach-invoice-paid", f.admin, f.card, "", "EXPENSE", 1000, "paid", txDate, "Fatura protegida", f.expenseCategory, "", "")
	execTestSQL(t, db, `INSERT INTO invoices (id, account_id, reference, closing_date, due_date, status, created_at) VALUES ('b12-inv-paid', ?, '2026-07', ?, ?, 'PAID', ?)`, f.card, txDate, txDate, txDate)
	execTestSQL(t, db, `UPDATE transactions SET invoice_id='b12-inv-paid' WHERE id='b12-attach-invoice-paid'`)

	h := TransactionHandler{DB: db, WriterDB: db, Templates: manualInvoiceTemplateForTest(t), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	upload := func(id string, content []byte, name string) *httptest.ResponseRecorder {
		req := newUploadRequest(t, "anexo", name, content)
		rr := httptest.NewRecorder()
		h.HandleUploadAnexo(rr, req, id)
		return rr
	}

	// Own paid operational launch remains uploadable.
	if rr := upload("b12-attach-own", []byte("%PDF-1.4\npróprio"), "proprio.pdf"); rr.Code != http.StatusOK {
		t.Fatalf("own upload status=%d body=%q", rr.Code, rr.Body.String())
	}
	// Eligible third-party launch is uploadable as well.
	if rr := upload("b12-attach-other", []byte("%PDF-1.4\nterceiro"), "terceiro.pdf"); rr.Code != http.StatusOK {
		t.Fatalf("third-party eligible upload status=%d body=%q", rr.Code, rr.Body.String())
	}
	// Non-eligible third-party launches cannot receive receipts or be read.
	for _, id := range []string{"b12-attach-transfer", "b12-attach-card", "b12-attach-invest", "b12-attach-archived"} {
		if CanUserReadTransactionAttachment(db, f.ws, id, f.user) {
			t.Fatalf("USER read non-eligible third-party %s", id)
		}
		if rr := upload(id, []byte("%PDF-1.4\nnegado"), "negado.pdf"); rr.Code != http.StatusForbidden {
			t.Fatalf("non-eligible upload %s status=%d want 403 body=%q", id, rr.Code, rr.Body.String())
		}
	}
	if CanUserReadTransactionAttachment(db, f.ws, "b12-attach-invoice-paid", f.user) {
		t.Fatal("USER read paid-invoice third-party attachment")
	}
	if rr := upload("b12-attach-invoice-paid", []byte("%PDF-1.4\nnegado"), "negado.pdf"); rr.Code != http.StatusConflict {
		t.Fatalf("protected invoice upload status=%d want 409 body=%q", rr.Code, rr.Body.String())
	}

	// Own attachments keep pre-existing read access even for non-eligible types.
	insertB12Transaction(t, f, "b12-attach-own-transfer", f.user, f.checking, f.savings, "TRANSFER", 1000, "paid", txDate, "Transferência própria", "", "", "")
	if !CanUserReadTransactionAttachment(db, f.ws, "b12-attach-own-transfer", f.user) {
		t.Fatal("own attachment access was not preserved")
	}
	if CanUserReadTransactionAttachment(db, f.ws, "b12-attach-own-transfer", f.user2) {
		t.Fatal("USER2 read non-operational transfer attachment")
	}

	// Invalid content and oversize are rejected without leaving files.
	beforeFiles := b12ListUploadFiles(t, b12UploadDir(root, f.ws))
	if rr := upload("b12-attach-other", []byte("<script>alert(1)</script>"), "malicioso.pdf"); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid content status=%d want 422 body=%q", rr.Code, rr.Body.String())
	}
	// Existing attachment yields 409 before content? Our handler persists/validates first,
	// then checks conflict; use a fresh eligible transaction to isolate file validation.
	insertB12Transaction(t, f, "b12-attach-validation", f.admin, f.checking, "", "EXPENSE", 1000, "pending", txDate, "Validação", f.expenseCategory, "", "")
	oversize := bytes.Repeat([]byte{'a'}, (10<<20)+1)
	if rr := upload("b12-attach-validation", oversize, "grande.pdf"); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("oversize content status=%d want 422 body=%q", rr.Code, rr.Body.String())
	}
	if got := b12ListUploadFiles(t, b12UploadDir(root, f.ws)); len(got) != len(beforeFiles) {
		t.Fatalf("invalid uploads left files: before=%v after=%v", beforeFiles, got)
	}

	// User-controlled filename cannot traverse out of the workspace directory.
	req := newUploadRequest(t, "anexo", "../../evil.pdf", []byte("%PDF-1.4\ntraversal"))
	rr := httptest.NewRecorder()
	h.HandleUploadAnexo(rr, req, "b12-attach-validation")
	if rr.Code != http.StatusOK {
		t.Fatalf("traversal filename upload status=%d body=%q", rr.Code, rr.Body.String())
	}
	var traversalPath string
	if err := db.QueryRow(`SELECT attachment_path FROM transactions WHERE id='b12-attach-validation'`).Scan(&traversalPath); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(traversalPath, "..") || !strings.HasPrefix(traversalPath, "uploads/"+f.ws+"/") {
		t.Fatalf("stored traversal path = %q", traversalPath)
	}

	// Unsafe persisted path does not leak on download.
	execTestSQL(t, db, `UPDATE transactions SET attachment_path='uploads/../evil.pdf' WHERE id='b12-attach-validation'`)
	badDownload := httptest.NewRecorder()
	(&TransactionHandler{DB: db, WorkspaceID: f.ws}).HandleDownloadAnexo(badDownload, httptest.NewRequest(http.MethodGet, "/transacoes/b12-attach-validation/anexo", nil), "b12-attach-validation")
	if badDownload.Code != http.StatusNotFound {
		t.Fatalf("unsafe path download status=%d want 404", badDownload.Code)
	}
}

func TestB12AttachmentPersistenceFailureRollsBackWithoutOrphanFile(t *testing.T) {
	root := b12SeedAttachmentEnv(t)
	db := openTestDB(t)
	defer db.Close()
	f := seedB12Fixture(t, db)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-attach-fail", f.admin, f.checking, "", "EXPENSE", 1000, "pending", txDate, "Falha", f.expenseCategory, "", "")
	execTestSQL(t, db, `CREATE TRIGGER b12_fail_attachment BEFORE UPDATE OF attachment_path ON transactions WHEN NEW.attachment_path != '' BEGIN SELECT RAISE(ABORT, 'forced attachment failure'); END`)
	h := TransactionHandler{DB: db, WriterDB: db, Templates: manualInvoiceTemplateForTest(t), WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	rr := httptest.NewRecorder()
	h.HandleUploadAnexo(rr, newUploadRequest(t, "anexo", "falha.pdf", []byte("%PDF-1.4\nfalha")), "b12-attach-fail")
	if rr.Code == http.StatusOK {
		t.Fatal("forced persistence failure succeeded")
	}
	var attachment string
	if err := db.QueryRow(`SELECT COALESCE(attachment_path,'') FROM transactions WHERE id='b12-attach-fail'`).Scan(&attachment); err != nil {
		t.Fatal(err)
	}
	if attachment != "" {
		t.Fatalf("attachment_path after rollback = %q", attachment)
	}
	if files := b12ListUploadFiles(t, b12UploadDir(root, f.ws)); len(files) != 0 {
		t.Fatalf("rollback left orphan files: %v", files)
	}
}

func TestB12ConcurrentUploadsPreserveWinnerFile(t *testing.T) {
	root := b12SeedAttachmentEnv(t)
	path := filepath.Join(t.TempDir(), "b12-upload-concurrent.db")
	dbs := openLockingRuntimeDBsAt(t, path, "")
	f := seedB12Fixture(t, dbs.DB)
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()
	insertB12Transaction(t, f, "b12-attach-race", f.admin, f.checking, "", "EXPENSE", 1000, "pending", txDate, "Concorrência", f.expenseCategory, "", "")
	tpl := manualInvoiceTemplateForTest(t)
	h := TransactionHandler{DB: dbs.DB, WriterDB: dbs.Immediate, Templates: tpl, WorkspaceID: f.ws, UserID: f.user, Role: "USER"}
	requests := []*http.Request{
		newUploadRequest(t, "anexo", "um.pdf", []byte("%PDF-1.4\nconcorrente um")),
		newUploadRequest(t, "anexo", "dois.pdf", []byte("%PDF-1.4\nconcorrente dois")),
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, req := range requests {
		wg.Add(1)
		go func(r *http.Request) {
			defer wg.Done()
			rr := httptest.NewRecorder()
			h.HandleUploadAnexo(rr, r, "b12-attach-race")
			codes <- rr.Code
		}(req)
	}
	wg.Wait()
	close(codes)
	success, conflict := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			success++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected concurrent upload status=%d", code)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("concurrent upload results success=%d conflict=%d", success, conflict)
	}
	var storedPath string
	if err := dbs.DB.QueryRow(`SELECT attachment_path FROM transactions WHERE id='b12-attach-race'`).Scan(&storedPath); err != nil {
		t.Fatal(err)
	}
	if storedPath == "" {
		t.Fatal("missing winner attachment_path")
	}
	files := b12ListUploadFiles(t, b12UploadDir(root, f.ws))
	full, err := safeAttachmentFullPath(f.ws, storedPath)
	if err != nil {
		t.Fatalf("winner path: %v", err)
	}
	if len(files) != 1 || files[0] != filepath.Base(full) {
		t.Fatalf("winner/loser file cleanup mismatch: path=%q full=%q files=%v", storedPath, full, files)
	}
}
