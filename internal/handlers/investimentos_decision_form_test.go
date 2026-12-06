package handlers

import (
	"net/http"
	"strings"
	"testing"
)

func TestB11BValuationFormHidesAutomaticOperationsAndUsesFriendlyQuestion(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "decision-form-csrf"
	h.Templates = newInvestmentB3B4Templates(t)
	values := investmentFormValues()
	inv := mustHandlerCreate(t, h, values)

	code, body := investmentB3B4Detail(t, h, "/investimentos/"+inv.ID, inv.ID)
	if code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", code, body)
	}
	for _, want := range []string{
		`data-valuation-decisions hidden`,
		`data-operation-initial="true"`,
		`O valor informado já inclui este aporte?`,
		`Sim, já está incluído`,
		`Não, ainda não está incluído`,
		`<option value="" selected>Selecione</option>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("valuation form missing %q", want)
		}
	}
	for _, unwanted := range []string{
		`>Incluída<`,
		`>Não incluída<`,
		`Operações representadas nesta posição`,
	} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("valuation form kept technical/preselected markup %q", unwanted)
		}
	}
}

func TestB11BLegacyValuationFormReusesOriginalDateAndValue(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "legacy-prepare-csrf"
	h.Templates = newInvestmentB3B4Templates(t)
	inv := mustHandlerCreate(t, h, investmentFormValues())
	execTestSQL(t, h.DB, `INSERT INTO investment_valuations (
		id,workspace_id,investment_id,valuation_date,amount_cents,created_by,created_at
	) VALUES ('legacy-prepare','ws-a','`+inv.ID+`','2026-01-15',100000,'user-a',1)`)

	code, body := investmentB3B4Detail(t, h, "/investimentos/"+inv.ID, inv.ID)
	if code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", code, body)
	}
	for _, want := range []string{
		`name="valuation_date" min="2026-01-15" value="2026-01-15"`,
		`name="amount" data-investment-money="zero" data-investment-money-dial placeholder="R$ 1.234,56" value="R$ 1.000,00"`,
		`O valor informado já inclui este aporte?`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("legacy regularization form missing %q", want)
		}
	}
}
