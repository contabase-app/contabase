package handlers

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

func TestB11BCancelledDetailDoesNotComposeActivePatrimony(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	h.Templates = template.Must(template.New("b11b-detail").Funcs(withAppShellTestFuncs(template.FuncMap{
		"assetPath": func(path string) string { return path + "?v=test" },
		"upper":     strings.ToUpper,
	})).ParseFiles(
		resolveTemplatePath(t, "templates/pages/investimento_detalhe.html"),
		resolveTemplatePath(t, "templates/components/investimento_form.html"),
		resolveTemplatePath(t, "templates/components/investimento_valuation_form.html"),
		resolveTemplatePath(t, "templates/components/investimento_retirada_form.html"),
		resolveTemplatePath(t, "templates/components/investimento_cancelamento.html"),
		resolveTemplatePath(t, "templates/components/investimento_estorno.html"),
		resolveTemplatePath(t, "templates/components/investment_b11_patrimony.html"),
		resolveTemplatePath(t, "templates/components/app_shell.html"),
	))
	inv := mustHandlerCreate(t, h, investmentFormValues())
	requestID := uuid.NewString()
	reason := "cancelamento sintético"
	preview, err := services.PreviewInvestmentRecordCancellation(context.Background(), h.DB, services.InvestmentRecordCancellationPreviewInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: inv.ID, ActingUserID: h.UserID, RequestID: requestID, Reason: reason, Location: time.Local,
	})
	if err != nil || !preview.Eligible {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := services.CancelInvestmentRecord(context.Background(), h.WriterDB, services.CancelInvestmentRecordInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: inv.ID, CreatedBy: h.UserID, RequestID: requestID,
		Reason: reason, PreviewToken: preview.PreviewToken, ExpectedInvestmentVersion: preview.InvestmentBalanceVersion,
	}); err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	h.HandleDetalheInvestimento(rr, httptest.NewRequest(http.MethodGet, "/investimentos/"+inv.ID, nil), inv.ID)
	if rr.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "Cancelada") || !strings.Contains(body, "Valor atual") || !strings.Contains(body, "Indisponível") || strings.Contains(body, "Posição inicial estimada") {
		t.Fatalf("cancelled detail contaminated active patrimony: %s", body)
	}
}

func TestB11BPatrimonyPercentRoundsSymmetrically(t *testing.T) {
	cases := []struct {
		nominal, principal int64
		want               int64
		ok                 bool
	}{
		{8000, 100000, 800, true},
		{-8000, 100000, -800, true},
		{0, 100000, 0, true},
		{1, 3, 3333, true},
		{-1, 3, -3333, true},
		{2, 3, 6667, true},
		{-2, 3, -6667, true},
		{1, 0, 0, false},
		{9223372036854775807, 1, 0, false},
	}
	for _, tc := range cases {
		got, ok := patrimonyBasisPoints(tc.nominal, tc.principal)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("nominal=%d principal=%d got=%d ok=%v want=%d/%v", tc.nominal, tc.principal, got, ok, tc.want, tc.ok)
		}
	}
}

func TestB11BNegativePatrimonyPercentPresentation(t *testing.T) {
	view := applicationView(services.InvestmentPositionEvaluation{
		InvestmentID: "inv", Available: true, ValueCents: 92000, PrincipalCents: 100000,
	}, true)
	if view.Percent != "-8,00%" || !view.VariationComparable || view.Variation != "- R$ 80,00" {
		t.Fatalf("negative presentation=%+v", view)
	}
}

func TestInvestmentCoverageAndSourceHandlers(t *testing.T) {
	h, foreign := seedInvestmentHandlerDB(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	candidate, err := services.CandidateAccountCoverage(context.Background(), h.DB, h.WorkspaceID, "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// A divergent token is refused by the writer.
	bad := formRequest("/", map[string][]string{
		"request_id":     {uuid.NewString()},
		"coverage_token": {"deadbeef"},
		"confirm":        {"1"},
	})
	rr := httptest.NewRecorder()
	h.HandleInvestmentCoverage(rr, bad, inv.ID)
	if rr.Code != http.StatusConflict {
		t.Fatalf("divergent token status=%d body=%s", rr.Code, rr.Body.String())
	}
	good := formRequest("/", map[string][]string{
		"request_id":     {uuid.NewString()},
		"coverage_token": {candidate.Token},
		"confirm":        {"1"},
	})
	rr = httptest.NewRecorder()
	h.HandleInvestmentCoverage(rr, good, inv.ID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("coverage status=%d body=%s", rr.Code, rr.Body.String())
	}
	var count int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM investment_account_coverage_confirmations WHERE workspace_id=? AND account_id=?`, h.WorkspaceID, "acc-inv-a").Scan(&count); err != nil || count != 1 {
		t.Fatalf("coverage rows=%d err=%v", count, err)
	}
	revoke := formRequest("/", map[string][]string{
		"request_id":     {uuid.NewString()},
		"coverage_token": {candidate.Token},
		"confirm":        {"1"},
		"statement":      {"REVOKED"},
	})
	rr = httptest.NewRecorder()
	h.HandleInvestmentCoverage(rr, revoke, inv.ID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("revoke status=%d body=%s", rr.Code, rr.Body.String())
	}
	var statement string
	if err := h.DB.QueryRow(`SELECT statement FROM investment_account_coverage_confirmations WHERE workspace_id=? AND account_id=? ORDER BY version DESC LIMIT 1`, h.WorkspaceID, "acc-inv-a").Scan(&statement); err != nil || statement != "REVOKED" {
		t.Fatalf("revoke statement=%q err=%v", statement, err)
	}

	rr = httptest.NewRecorder()
	h.HandleInvestmentValuationSource(rr, formRequest("/", map[string][]string{"source": {"FINANCIAL"}}), inv.ID)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("source status=%d body=%s", rr.Code, rr.Body.String())
	}
	var source string
	if err := h.DB.QueryRow(`SELECT COALESCE(investment_valuation_source,'') FROM accounts WHERE workspace_id=? AND id=?`, h.WorkspaceID, "acc-inv-a").Scan(&source); err != nil || source != services.InvestmentValuationSourceFinancial {
		t.Fatalf("source=%q err=%v", source, err)
	}

	// A foreign investment never resolves to another workspace account.
	rr = httptest.NewRecorder()
	foreign.HandleInvestmentValuationSource(rr, formRequest("/", map[string][]string{"source": {"FINANCIAL"}}), inv.ID)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("foreign source status=%d", rr.Code)
	}
	rr = httptest.NewRecorder()
	foreign.HandleInvestmentCoverage(rr, good, inv.ID)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("foreign coverage status=%d", rr.Code)
	}
}
