package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

func b11bTypeFinancialSnapshot(t *testing.T, h *InvestimentosHandler, investmentID string) string {
	t.Helper()
	var snapshot string
	err := h.DB.QueryRow(`
		SELECT
			(SELECT id || '|' || account_id || '|' || principal_cents || '|' || applied_date || '|' ||
				status || '|' || COALESCE(redeemed_date,'') || '|' || COALESCE(archived_at,0)
			 FROM investments WHERE workspace_id=? AND id=?) || '#' ||
			COALESCE((SELECT group_concat(id || '|' || purchase_date || '|' || principal_cents || '|' || COALESCE(kind,''), ';')
			 FROM (SELECT * FROM investment_purchases WHERE workspace_id=? AND investment_id=? ORDER BY id)), '') || '#' ||
			COALESCE((SELECT group_concat(id || '|' || withdrawal_date || '|' || mode || '|' || received_cents, ';')
			 FROM (SELECT * FROM investment_withdrawals WHERE workspace_id=? AND investment_id=? ORDER BY id)), '') || '#' ||
			COALESCE((SELECT group_concat(purchase_id || '|' || received_cents || '|' || COALESCE(principal_cents,-1), ';')
			 FROM (SELECT * FROM investment_withdrawal_allocations WHERE workspace_id=? AND investment_id=? ORDER BY purchase_id)), '') || '#' ||
			COALESCE((SELECT group_concat(id || '|' || valuation_date || '|' || amount_cents, ';')
			 FROM (SELECT * FROM investment_valuations WHERE workspace_id=? AND investment_id=? ORDER BY id)), '') || '#' ||
			(SELECT group_concat(id || '|' || current_balance, ';')
			 FROM (SELECT * FROM accounts WHERE workspace_id=? ORDER BY id)) || '#' ||
			(SELECT COUNT(*) || '|' || COALESCE(SUM(amount),0) FROM transactions WHERE workspace_id=?)`,
		h.WorkspaceID, investmentID,
		h.WorkspaceID, investmentID,
		h.WorkspaceID, investmentID,
		h.WorkspaceID, investmentID,
		h.WorkspaceID, investmentID,
		h.WorkspaceID,
		h.WorkspaceID,
	).Scan(&snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func b11bTypeValuation(t *testing.T, h *InvestimentosHandler, inv models.Investment, date string, cents int64) {
	t.Helper()
	if _, err := services.UpsertInvestmentValuation(context.Background(), h.WriterDB, services.UpsertInvestmentValuationInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: inv.ID, ActingUserID: h.UserID,
		ValuationDate: date, AmountCents: cents,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestB11BLegacyTypesSurviveEditAndDriveListings(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "legacy-types-csrf"
	h.Templates = newInvestmentB3B4Templates(t)

	type fixture struct {
		name, kind string
		cents      int64
	}
	fixtures := []fixture{
		{"CDB predefinido", "CDB", 11000},
		{"Tesouro personalizado", "Tesouro", 22000},
		{"Outros legado", "Outros", 33000},
		{"Fundo personalizado", "Fundo Imobiliário XPTO", 44000},
		{"CDB minúsculo legado", "cdb", 55000},
	}
	created := make(map[string]models.Investment, len(fixtures))
	for i, item := range fixtures {
		values := investmentFormValues()
		values["name"] = []string{item.name}
		values["kind"] = []string{item.kind}
		values["principal_amount"] = []string{fmt.Sprintf("%d,00", (i+1)*100)}
		inv := mustHandlerCreate(t, h, values)
		created[item.name] = inv
		b11bTypeValuation(t, h, inv, "2026-02-01", item.cents)
	}

	for name, want := range map[string]string{
		"CDB predefinido":       "CDB",
		"Tesouro personalizado": "Tesouro",
		"Outros legado":         "Outros",
		"Fundo personalizado":   "Fundo Imobiliário XPTO",
		"CDB minúsculo legado":  "CDB",
	} {
		code, body := investmentB3B4Detail(t, h, "/investimentos/"+created[name].ID, created[name].ID)
		if code != http.StatusOK {
			t.Fatalf("detail %s: %d %s", name, code, body)
		}
		if !strings.Contains(body, "<dt>Tipo</dt><dd>"+want+"</dd>") {
			t.Fatalf("detail %s missing normalized type %q: %s", name, want, body)
		}
	}
	for name, raw := range map[string]string{
		"Tesouro personalizado": "Tesouro",
		"Outros legado":         "Outros",
		"Fundo personalizado":   "Fundo Imobiliário XPTO",
		"CDB minúsculo legado":  "cdb",
	} {
		_, body := investmentB3B4Detail(t, h, "/investimentos/"+created[name].ID, created[name].ID)
		if !strings.Contains(body, `name="kind" value="`+raw+`"`) {
			t.Fatalf("edit form %s lost raw type %q: %s", name, raw, body)
		}
	}

	// The canonical label drives the type filter, including legacy case
	// variants. The chart keeps every confirmed legacy/custom type.
	grouped := investmentB3B4Get(t, h, "/investimentos?grupo=tipo")
	for _, want := range []string{
		`<span class="investment-group-name">Tesouro</span>`,
		`<span class="investment-group-name">Outros</span>`,
		`<span class="investment-group-name">Fundo Imobiliário XPTO</span>`,
		`<span class="investment-group-name">CDB</span>`,
		`data-investment-group-toggle`,
		`2 aplicações`,
	} {
		if !strings.Contains(grouped, want) {
			t.Fatalf("type grouping missing %q: %s", want, grouped)
		}
	}
	list := investmentB3B4Get(t, h, "/investimentos?grupo=tipo&tipo=Tesouro")
	if !strings.Contains(list, "Tesouro personalizado") {
		t.Fatalf("type filter lost the custom type: %s", list)
	}
	if strings.Contains(list, "Outros legado") {
		t.Fatalf("type filter leaked a different legacy type: %s", list)
	}
	chart := investmentB3B4Get(t, h, "/investimentos")
	if !strings.Contains(chart, `aria-label="Distribuição por tipo"`) {
		t.Fatalf("type distribution missing: %s", chart)
	}
	for _, want := range []string{">Tesouro<", ">Outros<", ">Fundo Imobiliário XPTO<", ">CDB<"} {
		if !strings.Contains(chart, want) {
			t.Fatalf("type distribution missing %q: %s", want, chart)
		}
	}

	// Editing another field must keep the classification and every financial
	// row untouched. The lot below also has a purchase and a partial withdrawal.
	lot := created["Tesouro personalizado"]
	purchase, err := services.CreateInvestmentPurchase(context.Background(), h.WriterDB, services.CreateInvestmentPurchaseInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: lot.ID, CreatedBy: h.UserID, RequestID: uuid.NewString(),
		PurchaseDate: "2026-02-10", PrincipalCents: 50000, NoteReference: "legacy-type",
		Kind: "Tesouro", Institution: "Banco X", TaxRegime: models.InvestmentTaxRegimeIRRegressivo, ConditionsNote: "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.CreateInvestmentWithdrawal(context.Background(), h.WriterDB, services.CreateInvestmentWithdrawalInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: lot.ID, CreatedBy: h.UserID, RequestID: uuid.NewString(),
		WithdrawalDate: "2026-03-15", Mode: services.InvestmentWithdrawalPartial, ReceivedCents: 10000,
		Allocations: []models.InvestmentWithdrawalAllocation{{PurchaseID: purchase.ID, ReceivedCents: 10000}},
	}); err != nil {
		t.Fatal(err)
	}
	before := b11bTypeFinancialSnapshot(t, h, lot.ID)

	edit := map[string][]string{
		"name":        {"Tesouro personalizado editado"},
		"institution": {"Banco Y"},
		"kind":        {"Tesouro"},
		"tax_regime":  {"ISENTO_PF"},
		"yield_note":  {"Outro campo alterado"},
	}
	if err := h.updateInvestment(formRequest("/investimentos/"+lot.ID, edit), lot.ID); err != nil {
		t.Fatal(err)
	}
	if got := b11bTypeFinancialSnapshot(t, h, lot.ID); got != before {
		t.Fatalf("editing a non-type field changed financial data\nbefore: %s\nafter:  %s", before, got)
	}
	var kind, name string
	if err := h.DB.QueryRow(`SELECT kind,name FROM investments WHERE workspace_id=? AND id=?`, h.WorkspaceID, lot.ID).Scan(&kind, &name); err != nil {
		t.Fatal(err)
	}
	if kind != "Tesouro" || name != "Tesouro personalizado editado" {
		t.Fatalf("edit did not preserve/customize fields: kind=%q name=%q", kind, name)
	}

	// Manual reclassification is allowed and remains metadata-only.
	reclassify := map[string][]string{
		"name":        {"Tesouro personalizado editado"},
		"institution": {"Banco Y"},
		"kind":        {"LCI Reclassificada"},
		"tax_regime":  {"ISENTO_PF"},
		"yield_note":  {"Outro campo alterado"},
	}
	if err := h.updateInvestment(formRequest("/investimentos/"+lot.ID, reclassify), lot.ID); err != nil {
		t.Fatal(err)
	}
	if got := b11bTypeFinancialSnapshot(t, h, lot.ID); got != before {
		t.Fatalf("manual reclassification changed financial data\nbefore: %s\nafter:  %s", before, got)
	}
	if err := h.DB.QueryRow(`SELECT kind FROM investments WHERE workspace_id=? AND id=?`, h.WorkspaceID, lot.ID).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if kind != "LCI Reclassificada" {
		t.Fatalf("manual reclassification not persisted: %q", kind)
	}
	reclassified := investmentB3B4Get(t, h, "/investimentos?tipo=LCI%20Reclassificada")
	if !strings.Contains(reclassified, "Tesouro personalizado editado") {
		t.Fatalf("reclassified type is not filterable: %s", reclassified)
	}

	// A stale/partial edit that omits the type must fail validation instead of
	// clearing the classification.
	if err := h.updateInvestment(formRequest("/investimentos/"+lot.ID, map[string][]string{
		"name": {"Sem tipo"}, "tax_regime": {"ISENTO_PF"},
	}), lot.ID); err == nil {
		t.Fatal("edit without kind silently accepted")
	}
	if err := h.DB.QueryRow(`SELECT kind FROM investments WHERE workspace_id=? AND id=?`, h.WorkspaceID, lot.ID).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if kind != "LCI Reclassificada" {
		t.Fatalf("failed edit changed the classification: %q", kind)
	}
}

func TestB11BEditTypeSelectorPreservesLegacyAndReclassifies(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	h.CSRFToken = "legacy-type-selector-csrf"
	h.Templates = newInvestmentB3B4Templates(t)

	values := investmentFormValues()
	values["name"] = []string{"CDB minúsculo"}
	values["kind"] = []string{"cdb"}
	inv := mustHandlerCreate(t, h, values)
	b11bTypeValuation(t, h, inv, "2026-02-01", 120000)

	_, body := investmentB3B4Detail(t, h, "/investimentos/"+inv.ID, inv.ID)
	if !strings.Contains(body, `<option value="CDB" selected>CDB</option>`) {
		t.Fatalf("legacy case variant did not select the canonical option: %s", body)
	}
	if !strings.Contains(body, `name="kind" value="cdb"`) {
		t.Fatalf("edit form lost the raw legacy type: %s", body)
	}

	before := b11bTypeFinancialSnapshot(t, h, inv.ID)
	// Saving another field with the already-selected option preserves the exact
	// stored spelling and never rewrites the historical rows.
	if err := h.updateInvestment(formRequest("/investimentos/"+inv.ID, map[string][]string{
		"name":        {"CDB minúsculo editado"},
		"institution": {"Banco Y"},
		"kind_choice": {"CDB"},
		"kind":        {"cdb"},
		"tax_regime":  {"IR_REGRESSIVO"},
		"yield_note":  {"Outro campo"},
	}), inv.ID); err != nil {
		t.Fatal(err)
	}
	if got := queryScalarInvestments(t, h, `SELECT kind FROM investments WHERE id='`+inv.ID+`'`); got != "cdb" {
		t.Fatalf("edit rewrote the legacy spelling: %q", got)
	}
	if got := b11bTypeFinancialSnapshot(t, h, inv.ID); got != before {
		t.Fatalf("preserving the type changed financial rows\nbefore: %s\nafter:  %s", before, got)
	}

	// A genuinely different predefined option reclassifies only the label.
	if err := h.updateInvestment(formRequest("/investimentos/"+inv.ID, map[string][]string{
		"name":        {"CDB minúsculo editado"},
		"institution": {"Banco Y"},
		"kind_choice": {"LCI"},
		"kind":        {"cdb"},
		"tax_regime":  {"IR_REGRESSIVO"},
		"yield_note":  {"Outro campo"},
	}), inv.ID); err != nil {
		t.Fatal(err)
	}
	if got := queryScalarInvestments(t, h, `SELECT kind FROM investments WHERE id='`+inv.ID+`'`); got != "LCI" {
		t.Fatalf("predefined reclassification got %q", got)
	}
	if got := b11bTypeFinancialSnapshot(t, h, inv.ID); got != before {
		t.Fatalf("predefined reclassification changed financial rows\nbefore: %s\nafter:  %s", before, got)
	}

	// The custom path keeps the free-text label and updates filters and charts.
	if err := h.updateInvestment(formRequest("/investimentos/"+inv.ID, map[string][]string{
		"name":        {"CDB minúsculo editado"},
		"institution": {"Banco Y"},
		"kind_choice": {"custom"},
		"kind":        {"Fundo XPTO"},
		"tax_regime":  {"IR_REGRESSIVO"},
		"yield_note":  {"Outro campo"},
	}), inv.ID); err != nil {
		t.Fatal(err)
	}
	if got := queryScalarInvestments(t, h, `SELECT kind FROM investments WHERE id='`+inv.ID+`'`); got != "Fundo XPTO" {
		t.Fatalf("custom reclassification got %q", got)
	}
	if got := b11bTypeFinancialSnapshot(t, h, inv.ID); got != before {
		t.Fatalf("custom reclassification changed financial rows\nbefore: %s\nafter:  %s", before, got)
	}
	filtered := investmentB3B4Get(t, h, "/investimentos?tipo=Fundo%20XPTO")
	if !strings.Contains(filtered, "CDB minúsculo editado") {
		t.Fatalf("reclassified type is not filterable: %s", filtered)
	}
	chart := investmentB3B4Get(t, h, "/investimentos")
	if !strings.Contains(chart, ">Fundo XPTO<") {
		t.Fatalf("reclassified type missing from distribution: %s", chart)
	}
}

func TestB11BTypePortfolioDistributionAcceptsLegacyLabels(t *testing.T) {
	e := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{
			{AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: 100000},
		},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"predef": {Available: true, Kind: "cdb", PrincipalCents: 10000, ValueCents: 20000},
			"custom": {Available: true, Kind: "Tesouro", PrincipalCents: 10000, ValueCents: 30000},
			"legacy": {Available: true, Kind: "Outros", PrincipalCents: 10000, ValueCents: 50000},
		},
	}
	view, err := portfolioView(e)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range view.Types.Rows {
		got[row.Name] = row.Percent
	}
	for _, want := range []string{"CDB", "Tesouro", "Outros"} {
		if got[want] == "" {
			t.Fatalf("legacy type %q missing from distribution: %+v", want, view.Types.Rows)
		}
	}
	if got["CDB"] != "20,00%" || got["Tesouro"] != "30,00%" || got["Outros"] != "50,00%" {
		t.Fatalf("unexpected type distribution: %+v", got)
	}
}
