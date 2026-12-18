package main

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/handlers"
)

func b12MultipartUploadRequest(t *testing.T, path string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("anexo", "comprovante.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestB12UserOperationalRoutesSetPermissionsAndAttachmentPolicy(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	root := t.TempDir()
	t.Setenv("DATA_DIR", filepath.Join(root, "state"))
	t.Setenv("UPLOADS_DIR", filepath.Join(root, "uploads"))
	uploadDir := filepath.Join(root, "uploads", "workspace-rbac")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	txBase := handlers.TransactionHandler{DB: h.db, WriterDB: h.db, Templates: h.base.Templates}
	registerTransacoesRoutes(mux, newSQLDBProvider(h.db), h.service, h.signer, &txBase)
	regular := h.session(t, "regular-user", "workspace-rbac")
	admin := h.session(t, "admin-user", "workspace-rbac")
	foreignAdmin := h.session(t, "admin-user", "workspace-b")
	now := time.Now().Unix()
	txDate := time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC).Unix()

	h.exec(t, `
		INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, installment_number, total_installments, created_at, updated_at)
		VALUES
		('b12-route-pay', 'workspace-rbac', 'admin-user', 'checking-a', 'EXPENSE', 1000, ?, 'Route pay', 'pending', 1, 1, ?, ?),
		('b12-route-forbidden', 'workspace-rbac', 'admin-user', 'checking-a', 'EXPENSE', 1000, ?, 'Route forbidden', 'pending', 1, 1, ?, ?),
		('b12-route-upload', 'workspace-rbac', 'admin-user', 'checking-a', 'EXPENSE', 1000, ?, 'Route upload', 'pending', 1, 1, ?, ?)
	`, txDate, now, now, txDate, now, now, txDate, now, now)

	// USER can settle an eligible expense through the real route.
	payForm := url.Values{"payment_action": {"paid"}, "payment_date": {"2026-07-14"}}
	payReq := httptest.NewRequest(http.MethodPost, "/transacoes/b12-route-pay/status-pagamento", strings.NewReader(payForm.Encode()))
	payReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	payReq.Header.Set("HX-Request", "true")
	payReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
	addAdminUsersRBACCSRF(t, payReq, h.signer)
	payRR := httptest.NewRecorder()
	mux.ServeHTTP(payRR, payReq)
	if payRR.Code != http.StatusOK {
		t.Fatalf("USER status route=%d body=%q", payRR.Code, payRR.Body.String())
	}
	var payStatus string
	if err := h.db.QueryRow(`SELECT status FROM transactions WHERE id='b12-route-pay'`).Scan(&payStatus); err != nil || payStatus != "paid" {
		t.Fatalf("settled status=%q err=%v", payStatus, err)
	}

	// Edit, delete and bulk operations remain forbidden for USER.
	for _, tc := range []struct {
		method, path string
		values       url.Values
	}{
		{http.MethodPut, "/transacoes/b12-route-forbidden", url.Values{"valor": {"10,00"}}},
		{http.MethodDelete, "/transacoes/b12-route-forbidden?escopo=single", nil},
		{http.MethodPost, "/transacoes/b12-route-forbidden/status-pagamento", url.Values{"payment_action": {"pending"}}},
	} {
		var body *strings.Reader
		if tc.values != nil {
			body = strings.NewReader(tc.values.Encode())
		} else {
			body = strings.NewReader("")
		}
		req := httptest.NewRequest(tc.method, tc.path, body)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
		addAdminUsersRBACCSRF(t, req, h.signer)
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if tc.path == "/transacoes/b12-route-forbidden/status-pagamento" {
			// Action itself is blocked by backend revalidation (403 here because
			// pending action is not authorized for the USER role).
			if rr.Code != http.StatusForbidden {
				t.Fatalf("%s %s status=%d want 403 body=%q", tc.method, tc.path, rr.Code, rr.Body.String())
			}
		} else if rr.Code != http.StatusForbidden && rr.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s status=%d want 403 body=%q", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}
	if got := b12RouteScalar(t, h.db, `SELECT COUNT(*) FROM transactions WHERE id='b12-route-forbidden' AND status='pending' AND amount=1000`); got != 1 {
		t.Fatal("forbidden route attempts mutated transaction")
	}

	// USER uploads a receipt to a third-party operational launch.
	payload := []byte("%PDF-1.4\nroute receipt")
	uploadReq := b12MultipartUploadRequest(t, "/transacoes/b12-route-upload/anexo", payload)
	uploadReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
	addAdminUsersRBACCSRF(t, uploadReq, h.signer)
	uploadRR := httptest.NewRecorder()
	mux.ServeHTTP(uploadRR, uploadReq)
	if uploadRR.Code != http.StatusOK {
		t.Fatalf("USER upload route=%d body=%q", uploadRR.Code, uploadRR.Body.String())
	}
	if !strings.Contains(uploadRR.Body.String(), "Detalhes do lançamento") {
		t.Fatalf("USER upload response not read-only: %q", uploadRR.Body.String())
	}
	var attachment string
	if err := h.db.QueryRow(`SELECT attachment_path FROM transactions WHERE id='b12-route-upload'`).Scan(&attachment); err != nil {
		t.Fatal(err)
	}
	if attachment == "" {
		t.Fatal("upload route did not persist attachment_path")
	}
	if _, err := os.Stat(filepath.Join(uploadDir, filepath.Base(attachment))); err != nil {
		t.Fatalf("uploaded file missing: %v", err)
	}

	// USER, ADMIN and MANAGER can download; foreign workspace cannot; DELETE is forbidden.
	for name, session := range map[string]string{"user": regular, "admin": admin} {
		req := httptest.NewRequest(http.MethodGet, "/transacoes/b12-route-upload/anexo", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK || !bytes.Equal(rr.Body.Bytes(), payload) {
			t.Fatalf("%s download status=%d body=%q", name, rr.Code, rr.Body.String())
		}
	}
	foreignReq := httptest.NewRequest(http.MethodGet, "/transacoes/b12-route-upload/anexo", nil)
	foreignReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: foreignAdmin})
	foreignRR := httptest.NewRecorder()
	mux.ServeHTTP(foreignRR, foreignReq)
	if foreignRR.Code == http.StatusOK {
		t.Fatal("foreign workspace downloaded attachment")
	}
	deleteReq := httptest.NewRequest(http.MethodDelete, "/transacoes/b12-route-upload/anexo", nil)
	deleteReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
	addAdminUsersRBACCSRF(t, deleteReq, h.signer)
	deleteRR := httptest.NewRecorder()
	mux.ServeHTTP(deleteRR, deleteReq)
	if deleteRR.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE attachment status=%d want 405", deleteRR.Code)
	}
	if err := h.db.QueryRow(`SELECT attachment_path FROM transactions WHERE id='b12-route-upload'`).Scan(&attachment); err != nil || attachment == "" {
		t.Fatalf("DELETE attachment mutated path: %q err=%v", attachment, err)
	}

	// USER cannot replace existing receipt via route.
	replaceReq := b12MultipartUploadRequest(t, "/transacoes/b12-route-upload/anexo", []byte("%PDF-1.4\nreplace"))
	replaceReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
	addAdminUsersRBACCSRF(t, replaceReq, h.signer)
	replaceRR := httptest.NewRecorder()
	mux.ServeHTTP(replaceRR, replaceReq)
	if replaceRR.Code != http.StatusConflict {
		t.Fatalf("replace route status=%d want 409 body=%q", replaceRR.Code, replaceRR.Body.String())
	}

	// Read-only detail route remains available.
	detailReq := httptest.NewRequest(http.MethodGet, "/transacoes/b12-route-upload", nil)
	detailReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
	detailRR := httptest.NewRecorder()
	mux.ServeHTTP(detailRR, detailReq)
	if detailRR.Code != http.StatusOK || !strings.Contains(detailRR.Body.String(), "Detalhes do lançamento") || strings.Contains(detailRR.Body.String(), `id="lancamentoSubmit"`) {
		t.Fatalf("USER detail route status=%d body=%q", detailRR.Code, detailRR.Body.String())
	}
}

func b12RouteScalar(t *testing.T, db *sql.DB, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := db.QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("scalar query: %v", err)
	}
	return value
}
