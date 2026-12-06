package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

func seedConfigInvestmentAccount(t *testing.T, h *ConfiguracoesHandler) models.Investment {
	t.Helper()
	execTestSQL(t, h.DB, `INSERT INTO accounts (id, workspace_id, name, type, initial_balance, current_balance, sort_order)
		VALUES ('config-inv-account', 'config-workspace', 'Corretora Config', 'INVESTMENT', 0, 0, 1)`)
	inv, err := services.CreateInvestment(context.Background(), h.DB, services.CreateInvestmentInput{
		WorkspaceID: h.WorkspaceID, AccountID: "config-inv-account", CreatedBy: h.UserID, RequestID: uuid.NewString(),
		Name: "CDB Config", Institution: "Banco Config", Kind: "CDB", PrincipalCents: 100000,
		TaxRegime: models.InvestmentTaxRegimeManual, AppliedDate: "2026-01-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	execTestSQL(t, h.DB, `INSERT INTO investment_valuations
		(id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
		VALUES ('config-inv-position', ?, ?, '2026-02-01', 110000, ?, ?)`,
		h.WorkspaceID, inv.ID, h.UserID, time.Now().Unix())
	candidate, err := services.CandidateAccountCoverage(context.Background(), h.DB, h.WorkspaceID, "config-inv-account", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status != services.InvestmentCoverageIntegral {
		t.Fatalf("seed coverage=%s breaks=%+v", candidate.Status, candidate.Evidence.Breaks)
	}
	if _, err := services.ConfirmAccountCoverage(context.Background(), h.DB, h.WorkspaceID, "config-inv-account", h.UserID, uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestConfiguracoesContasUsesCompactRowsAndDrawers(t *testing.T) {
	t.Setenv("CONTABASE_FEATURE_INVESTMENTS", "true")
	h := newConfiguracoesRenderTestHandler(t)
	h.CanInvestmentsRead = true
	h.CanInvestmentsWrite = true
	h.CSRFToken = "config-contas-csrf"
	inv := seedConfigInvestmentAccount(t, &h)

	rr := httptest.NewRecorder()
	h.HandleConfiguracoesSection(rr, httptest.NewRequest(http.MethodGet, "/configuracoes/contas", nil), "contas")
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{
		`data-account-drawer`,
		`data-account-drawer-open`,
		`data-account-edit-url="/configuracoes/contas/config-inv-account/formulario?drawer=1"`,
		"Investimentos conferidos",
		"Saldo registrado na conta",
		"Conciliar",
		"Configurar",
		`/assets/js/configuracoes-contas.js`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("contas page missing %q", want)
		}
	}
	if strings.Contains(body, `id="createAccountType"`) && !strings.Contains(body, `data-account-drawer-body`) {
		t.Fatal("create form is not inside the drawer")
	}
	if strings.Contains(body, `cb-v2-config-investment`) {
		t.Fatal("investment patrimony technical block still expanded in the compact list")
	}

	rr = httptest.NewRecorder()
	h.HandleContasInlineForm(rr, httptest.NewRequest(http.MethodGet, "/configuracoes/contas/"+inv.AccountID+"/formulario?drawer=1", nil), inv.AccountID)
	if rr.Code != http.StatusOK {
		t.Fatalf("drawer form status=%d body=%s", rr.Code, rr.Body.String())
	}
	form := rr.Body.String()
	for _, want := range []string{
		`name="surface" value="drawer"`,
		`hx-target="#settings-dynamic-payload"`,
		`data-account-drawer-close`,
		"Avaliação da conta",
		"Investimentos conferidos",
	} {
		if !strings.Contains(form, want) {
			t.Fatalf("drawer edit form missing %q", want)
		}
	}

	values := url.Values{
		"surface": {"drawer"}, "name": {"Corretora Config editada"}, "type": {"INVESTMENT"},
		"color": {"#6B7280"}, "icon": {"landmark"},
	}
	req := httptest.NewRequest(http.MethodPost, "/configuracoes/contas/"+inv.AccountID+"/salvar", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr = httptest.NewRecorder()
	h.HandleContasInlineSave(rr, req, inv.AccountID)
	if rr.Code != http.StatusOK {
		t.Fatalf("drawer save status=%d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "Conta atualizada com sucesso.") || !strings.Contains(rr.Body.String(), `id="settings-dynamic-payload"`) {
		t.Fatalf("drawer save did not re-render the section: %s", rr.Body.String())
	}
}
