package main

import (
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

func u01InvestmentWriteMarkers(body string) []string {
	markers := []string{
		`data-investment-operation`,
		`hx-post="/investimentos`,
		`action="/investimentos/`,
		`data-investment-open="investment-create-panel"`,
		`id="investment-create-panel"`,
		`id="investment-edit-panel"`,
		`id="investment-position-panel"`,
		`id="investment-purchase-panel"`,
		`id="investment-withdrawal-panel"`,
		`id="investment-cancel-panel"`,
		`id="investment-cancel-record-panel"`,
		`id="investment-reversal-panel"`,
		`id="investment-redeem-panel"`,
		`data-investment-reversal-open`,
	}
	var found []string
	for _, marker := range markers {
		if strings.Contains(body, marker) {
			found = append(found, marker)
		}
	}
	return found
}

func TestInvestimentosU01ReadNavigationAndRoleMatrix(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	id := h.create(t, "U01 leitura")
	requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+id+"/valuations", h.admin, investimentosValuationForm(), true, false), http.StatusSeeOther)

	for _, user := range []string{"admin-user", "manager-user", "regular-user"} {
		session := h.session(t, user, "workspace-rbac")
		for _, tc := range []struct {
			path string
			want string
		}{
			{"/investimentos", "Minhas aplicações"},
			{"/investimentos/" + id, "Evolução do investimento"},
		} {
			rr := h.request(t, "GET", tc.path, session, nil, false, false)
			requireInvestimentosStatus(t, rr, http.StatusOK)
			body := rr.Body.String()
			if !strings.Contains(body, tc.want) {
				t.Fatalf("%s GET %s missing %q", user, tc.path, tc.want)
			}
			if strings.Count(body, `data-v2-nav-section="investments"`) != 2 {
				t.Fatalf("%s GET %s: expected desktop and mobile Investments nav links", user, tc.path)
			}
		}
	}

	// USER reads the module, but receives no write controls.
	user := h.session(t, "regular-user", "workspace-rbac")
	for _, path := range []string{"/investimentos", "/investimentos/" + id} {
		body := h.request(t, "GET", path, user, nil, false, false).Body.String()
		if found := u01InvestmentWriteMarkers(body); len(found) > 0 {
			t.Fatalf("USER GET %s exposed write UI markers: %v", path, found)
		}
	}
	userDetail := h.request(t, "GET", "/investimentos/"+id, user, nil, false, false).Body.String()
	if !strings.Contains(userDetail, "Avaliação da conta em modo somente leitura para o seu perfil.") {
		t.Fatal("USER investment detail missing read-only evaluation message")
	}
	for _, user := range []string{"admin-user", "manager-user"} {
		session := h.session(t, user, "workspace-rbac")
		list := h.request(t, "GET", "/investimentos", session, nil, false, false).Body.String()
		for _, want := range []string{`data-investment-open="investment-create-panel"`, `id="investment-create-panel"`, `data-investment-operation`} {
			if !strings.Contains(list, want) {
				t.Fatalf("%s investment list missing write UI %q", user, want)
			}
		}
		detail := h.request(t, "GET", "/investimentos/"+id, session, nil, false, false).Body.String()
		for _, want := range []string{`data-investment-operation`, `action="/investimentos/` + id + `/editar"`, `data-investment-open="investment-edit-panel"`} {
			if !strings.Contains(detail, want) {
				t.Fatalf("%s investment detail missing write UI %q", user, want)
			}
		}
	}
}

func TestInvestimentosU01UserWriteRoutesAllForbidden(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	id := h.create(t, "U01 escrita")
	regular := h.session(t, "regular-user", "workspace-rbac")
	blocked := http.NewServeMux()
	registerInvestimentosRoutes(blocked, h.service, h.signer, nil)
	routes := []string{
		"/investimentos",
		"/investimentos/" + id + "/editar",
		"/investimentos/" + id + "/valuations",
		"/investimentos/" + id + "/resgatar",
		"/investimentos/" + id + "/arquivar",
		"/investimentos/" + id + "/compras",
		"/investimentos/" + id + "/retiradas",
		"/investimentos/" + id + "/cobertura",
		"/investimentos/" + id + "/fonte",
		"/investimentos/" + id + "/cancelamento/previa",
		"/investimentos/" + id + "/cancelamento",
		"/investimentos/" + id + "/cancelamento-registro/previa",
		"/investimentos/" + id + "/cancelamento-registro",
		"/investimentos/" + id + "/compras/estorno/previa",
		"/investimentos/" + id + "/compras/estorno",
	}
	before := investmentI11FinancialState(t, h)
	for _, path := range routes {
		for _, hx := range []bool{false, true} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(investimentosRouteForm().Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
			addAdminUsersRBACCSRF(t, req, h.signer)
			if hx {
				req.Header.Set("HX-Request", "true")
			}
			rr := httptest.NewRecorder()
			blocked.ServeHTTP(rr, req)
			requireInvestimentosStatus(t, rr, http.StatusForbidden)
			if hx && rr.Header().Get("HX-Retarget") != "#main-content" {
				t.Fatalf("POST %s bypassed respondForbidden", path)
			}
		}
	}
	if before != investmentI11FinancialState(t, h) {
		t.Fatal("USER denied investment writes mutated state")
	}

	for _, user := range []string{"admin-user", "manager-user"} {
		t.Run(user, func(t *testing.T) {
			roleHarness := newInvestimentosRoutesHarness(t)
			session := roleHarness.session(t, user, "workspace-rbac")
			form := investimentosRouteForm()
			form.Set("name", "U01 escrita "+user)
			rr := roleHarness.request(t, "POST", "/investimentos", session, form, true, false)
			requireInvestimentosStatus(t, rr, http.StatusSeeOther)
			var createdID string
			if err := roleHarness.db.QueryRow(`SELECT id FROM investments WHERE workspace_id='workspace-rbac' AND name=?`, "U01 escrita "+user).Scan(&createdID); err != nil {
				t.Fatal(err)
			}
			requireInvestimentosStatus(t, roleHarness.request(t, "POST", "/investimentos/"+createdID+"/valuations", session, investimentosValuationForm(), true, false), http.StatusSeeOther)
			edit := investimentosRouteForm()
			edit.Set("name", "U01 editado "+user)
			edit.Set("institution", "Banco Editado")
			edit.Set("kind", "CDB")
			edit.Set("tax_regime", "MANUAL")
			requireInvestimentosStatus(t, roleHarness.request(t, "POST", "/investimentos/"+createdID+"/editar", session, edit, true, false), http.StatusSeeOther)
		})
	}
}

func TestInvestimentosU01ReceiptReadOnlyAndTenantScoped(t *testing.T) {
	h := b7GateHarness(t)
	id := b7GateCreateFunded(t, h, "U01 recibo", "1.000,00")
	previewForm := b7GateCancellationPreviewForm("U01 motivo do recibo")
	preview := b7GateCancellationPreview(t, h, id, h.admin, previewForm)
	confirm := b7GateCancellationConfirmForm(t, preview)
	rr := h.request(t, "POST", "/investimentos/"+id+"/cancelamento", h.admin, confirm, true, true)
	requireInvestimentosStatus(t, rr, http.StatusOK)

	for _, user := range []string{"regular-user", "manager-user", "admin-user"} {
		session := h.session(t, user, "workspace-rbac")
		receipt := h.request(t, "GET", "/investimentos/"+id+"/cancelamento", session, nil, false, false)
		requireInvestimentosStatus(t, receipt, http.StatusOK)
		body := receipt.Body.String()
		if !strings.Contains(body, "Cancelamento confirmado") || !strings.Contains(body, "U01 motivo do recibo") {
			t.Fatalf("%s receipt missing persisted content", user)
		}
		if user == "regular-user" {
			if found := u01InvestmentWriteMarkers(body); len(found) > 0 {
				t.Fatalf("USER receipt exposed write UI markers: %v", found)
			}
		}
	}
	foreign := h.session(t, "admin-user", "workspace-b")
	requireInvestimentosStatus(t, h.request(t, "GET", "/investimentos/"+id+"/cancelamento", foreign, nil, false, false), http.StatusNotFound)
	requireInvestimentosStatus(t, h.request(t, "GET", "/investimentos/missing/cancelamento", h.session(t, "regular-user", "workspace-rbac"), nil, false, false), http.StatusNotFound)
}

func TestInvestimentosU01TransactionAttachmentOwnershipAndReceipts(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	root := t.TempDir()
	t.Setenv("DATA_DIR", root)
	t.Setenv("UPLOADS_DIR", filepath.Join(root, "uploads"))
	uploadDir := filepath.Join(root, "uploads", "workspace-rbac")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadDir, "owned.pdf"), []byte("owned attachment"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadDir, "other.pdf"), []byte("other attachment"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	h.exec(t, `INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, attachment_path, installment_number, total_installments, created_at, updated_at) VALUES
		('u01-owned', 'workspace-rbac', 'regular-user', 'checking-a', 'EXPENSE', 100, ?, 'U01 própria', 'paid', 'uploads/workspace-rbac/owned.pdf', 1, 1, ?, ?),
		('u01-other', 'workspace-rbac', 'admin-user', 'checking-a', 'EXPENSE', 100, ?, 'U01 de outro', 'paid', 'uploads/workspace-rbac/other.pdf', 1, 1, ?, ?),
		('u01-other-transfer', 'workspace-rbac', 'admin-user', 'checking-a', 'TRANSFER', 100, ?, 'U01 transferência de outro', 'paid', 'uploads/workspace-rbac/other.pdf', 1, 1, ?, ?)`,
		now, now, now, now, now, now, now, now, now)
	h.exec(t, `INSERT INTO accounts (id, workspace_id, name, type, created_at, updated_at) VALUES ('checking-b', 'workspace-b', 'Corrente B', 'CHECKING', ?, ?)`, now, now)
	h.exec(t, `INSERT INTO transactions (id, workspace_id, user_id, account_id, type, amount, date, description, status, installment_number, total_installments, created_at, updated_at) VALUES
		('u01-foreign', 'workspace-b', 'admin-user', 'checking-b', 'EXPENSE', 100, ?, 'U01 estrangeira', 'paid', 1, 1, ?, ?)`, now, now, now)

	mux := http.NewServeMux()
	txBase := handlers.TransactionHandler{DB: h.db, Templates: h.base.Templates}
	registerTransacoesRoutes(mux, newSQLDBProvider(h.db), h.service, h.signer, &txBase)
	get := func(path, session string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: session})
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		return rr
	}
	regular := h.session(t, "regular-user", "workspace-rbac")
	if rr := get("/transacoes/u01-owned/anexo", regular); rr.Code != http.StatusOK || rr.Body.String() != "owned attachment" {
		t.Fatalf("USER own attachment = %d body=%q", rr.Code, rr.Body.String())
	}
	if rr := get("/transacoes/u01-other/anexo", regular); rr.Code != http.StatusOK || rr.Body.String() != "other attachment" {
		t.Fatalf("USER eligible third-party attachment = %d body=%q", rr.Code, rr.Body.String())
	}
	if rr := get("/transacoes/u01-other-transfer/anexo", regular); rr.Code != http.StatusForbidden {
		t.Fatalf("USER non-eligible third-party attachment = %d want 403", rr.Code)
	}
	if rr := get("/transacoes/u01-foreign/anexo", regular); rr.Code != http.StatusForbidden {
		t.Fatalf("USER foreign attachment = %d want 403", rr.Code)
	}
	admin := h.session(t, "admin-user", "workspace-rbac")
	if rr := get("/transacoes/u01-other/anexo", admin); rr.Code != http.StatusOK || rr.Body.String() != "other attachment" {
		t.Fatalf("ADMIN attachment = %d body=%q", rr.Code, rr.Body.String())
	}

	// Transaction receipt access remains workspace-scoped and follows the
	// existing business-only rule; personal workspaces must not leak it.
	if rr := get("/transacoes/u01-owned/recibo", regular); rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("personal workspace receipt = %d want 422", rr.Code)
	}
	h.exec(t, `UPDATE workspaces SET type='business' WHERE id='workspace-rbac'`)
	if rr := get("/transacoes/u01-owned/recibo", regular); rr.Code != http.StatusOK {
		t.Fatalf("USER business receipt = %d body=%q", rr.Code, rr.Body.String())
	}
	h.exec(t, `UPDATE workspaces SET type='business' WHERE id='workspace-b'`)
	foreign := h.session(t, "admin-user", "workspace-b")
	if rr := get("/transacoes/u01-owned/recibo", foreign); rr.Code != http.StatusNotFound {
		t.Fatalf("foreign receipt = %d want 404", rr.Code)
	}
}

func TestInvestimentosU01CustomPermissionsRemainInert(t *testing.T) {
	h := newInvestimentosRoutesHarness(t)
	id := h.create(t, "U01 custom inerte")
	regular := h.session(t, "regular-user", "workspace-rbac")
	for _, raw := range []string{`["investments:write"]`, `["investments:read","investments:write"]`} {
		h.exec(t, `UPDATE workspace_members SET custom_permissions=? WHERE workspace_id='workspace-rbac' AND user_id='regular-user'`, raw)
		body := h.request(t, "GET", "/investimentos/"+id, regular, nil, false, false).Body.String()
		if found := u01InvestmentWriteMarkers(body); len(found) > 0 {
			t.Fatalf("custom permissions %s exposed write UI: %v", raw, found)
		}
		requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos", regular, investimentosRouteForm(), true, false), http.StatusForbidden)
		requireInvestimentosStatus(t, h.request(t, "POST", "/investimentos/"+id+"/editar", regular, investimentosRouteForm(), true, false), http.StatusForbidden)
	}
}

func TestInvestimentosU01ConfigNavigationUsesReadPermission(t *testing.T) {
	h := seedInvestimentosI32A(t)
	for _, user := range []string{"admin-user", "manager-user"} {
		session := h.session(t, user, "workspace-rbac")
		rr := h.request(t, "GET", "/configuracoes/contas", session, nil, false, false)
		requireInvestimentosStatus(t, rr, http.StatusOK)
		if strings.Count(rr.Body.String(), `data-v2-nav-section="investments"`) != 2 {
			t.Fatalf("%s config page missing Investments navigation links", user)
		}
	}
}

func u01PostTransacoesMux(h *investimentosRoutesHarness) *http.ServeMux {
	mux := http.NewServeMux()
	txBase := handlers.TransactionHandler{DB: h.db, Templates: h.base.Templates}
	mux.HandleFunc("/transacoes", withAuth(h.service, h.signer, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		tx := txBase
		tx.WorkspaceID = ctx.ActiveWorkspaceID
		tx.UserID = ctx.UserID
		tx.HandleSalvarTransacao(w, r)
	}))
	return mux
}

func TestInvestimentosU01HHTTPPostTransacoesUserInvestmentDenied(t *testing.T) {
	for _, flag := range []string{"true", "false"} {
		t.Run("feature_"+flag, func(t *testing.T) {
			h := newInvestimentosRoutesHarnessWithFlag(t, flag)
			now := time.Now().Unix()
			h.exec(t, `INSERT INTO categories (id, workspace_id, name, type, macro_group, created_at) VALUES ('u01-http-cat', 'workspace-rbac', 'U01 HTTP', 'EXPENSE', 'Essencial', ?)`, now)
			mux := u01PostTransacoesMux(h)
			regular := h.session(t, "regular-user", "workspace-rbac")
			var beforeTx, beforeAccounts int
			if err := h.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE workspace_id='workspace-rbac'`).Scan(&beforeTx); err != nil {
				t.Fatal(err)
			}
			if err := h.db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE workspace_id='workspace-rbac'`).Scan(&beforeAccounts); err != nil {
				t.Fatal(err)
			}
			var beforeBalance int64
			if err := h.db.QueryRow(`SELECT COALESCE(SUM(current_balance), 0) FROM accounts WHERE workspace_id='workspace-rbac'`).Scan(&beforeBalance); err != nil {
				t.Fatal(err)
			}
			form := url.Values{
				"tipo":             {"despesa"},
				"valor":            {"10,00"},
				"descricao":        {"HTTP U01H"},
				"data":             {"2026-12-01"},
				"origem_conta_id":  {"inv-a"},
				"categoria_id":     {"u01-http-cat"},
				"status_pagamento": {"paid"},
			}
			req := httptest.NewRequest(http.MethodPost, "/transacoes", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: regular})
			addAdminUsersRBACCSRF(t, req, h.signer)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, req)
			requireInvestimentosStatus(t, rr, http.StatusForbidden)
			var afterTx, afterAccounts int
			if err := h.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE workspace_id='workspace-rbac'`).Scan(&afterTx); err != nil {
				t.Fatal(err)
			}
			if err := h.db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE workspace_id='workspace-rbac'`).Scan(&afterAccounts); err != nil {
				t.Fatal(err)
			}
			var afterBalance int64
			if err := h.db.QueryRow(`SELECT COALESCE(SUM(current_balance), 0) FROM accounts WHERE workspace_id='workspace-rbac'`).Scan(&afterBalance); err != nil {
				t.Fatal(err)
			}
			if afterTx != beforeTx || afterAccounts != beforeAccounts || afterBalance != beforeBalance {
				t.Fatalf("denied HTTP request changed state: tx %d->%d accounts %d->%d balance %d->%d", beforeTx, afterTx, beforeAccounts, afterAccounts, beforeBalance, afterBalance)
			}
		})
	}
}
