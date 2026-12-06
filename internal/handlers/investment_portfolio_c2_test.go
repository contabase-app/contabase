package handlers

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
)

// C2: the group, type-performance and ring accumulators feed values that are a
// subset of the checked Capital/ConfirmedValue totals validated by
// evaluations.Portfolio before portfolioView returns. At the int64 boundary the
// partial sums must stay exact, preserve negative variations, known zero and
// unknown positions.
func TestB11BC2GroupAndRingAggregatesStayExactAtInt64Boundary(t *testing.T) {
	confirmedValue := int64(math.MaxInt64 - 100)
	e := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{{
			AccountID: "acct-a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment,
			ValueCents: confirmedValue,
		}},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"cdb":       {Available: true, Kind: "CDB", PrincipalCents: 1000, ValueCents: math.MaxInt64 - 100},
			"lci":       {Available: true, Kind: "LCI", PrincipalCents: math.MaxInt64 - 2000, ValueCents: 0},
			"fii":       {Available: true, Kind: "FII", PrincipalCents: 100, ValueCents: 0},
			"estimated": {Available: true, UsesEstimate: true, Kind: "CDB", PrincipalCents: 50, ValueCents: 50},
			"unknown":   {Available: false, Kind: "CDB"},
		},
	}

	view, err := portfolioView(e)
	if err != nil {
		t.Fatalf("boundary portfolio must fit in int64: %v", err)
	}
	if view.PatrimonyCents != confirmedValue || view.KnownValue != formatCurrencyLabel(confirmedValue) {
		t.Fatalf("confirmed value changed at the boundary: %+v", view)
	}

	// Ring accumulation uses the checked denominators; every arc must stay
	// inside the 10000 basis points and close the ring.
	coverRing := func(name string, d investmentDistribution) {
		t.Helper()
		var covered int64
		for _, row := range d.Rows {
			if row.Arc < 0 || row.Offset > 0 {
				t.Fatalf("%s ring wrapped: %+v", name, row)
			}
			covered += row.Arc
		}
		if !d.HasRing || covered != 10000 {
			t.Fatalf("%s ring coverage=%d: %+v", name, covered, d)
		}
	}
	coverRing("accounts", view.Accounts)
	coverRing("types", view.Types)

	byType := map[string]investmentDistributionRow{}
	for _, row := range view.Types.Rows {
		byType[row.Name] = row
	}
	if row := byType["FII"]; row.cents != 0 || row.Value != "R$ 0,00" || row.Percent != "0,00%" {
		t.Fatalf("known zero position lost its identity: %+v", row)
	}

	rows := make([]investmentRow, 0, len(e.Investments))
	for id, position := range e.Investments {
		rows = append(rows, investmentRow{
			Investment:                models.Investment{ID: id, Kind: position.Kind},
			TypeLabel:                 investmentTypeLabel(position.Kind),
			investmentApplicationView: applicationView(position, true),
		})
	}
	groups := groupInvestmentRows(rows, investmentListFilters{Group: "tipo"})
	byName := map[string]investmentListGroup{}
	for _, group := range groups {
		if group.PatrimonyCents < 0 {
			t.Fatalf("group patrimony wrapped negative: %+v", group)
		}
		byName[group.Label] = group
	}

	cdb := byName["CDB"]
	if cdb.Count != 3 || !cdb.PatrimonyAvailable || !cdb.PatrimonyPartial ||
		cdb.PatrimonyCents != math.MaxInt64-100 || cdb.CapitalCents != 1000 || cdb.VariationCents != math.MaxInt64-1100 ||
		cdb.VariationTone != "is-positive" || cdb.VariationPercent != "" {
		t.Fatalf("CDB boundary group=%+v", cdb)
	}
	if lci := byName["LCI"]; lci.PatrimonyCents != 0 || lci.CapitalCents != math.MaxInt64-2000 ||
		lci.VariationCents != -(math.MaxInt64-2000) || lci.VariationPercent != "-100,00%" || lci.VariationTone != "is-negative" {
		t.Fatalf("LCI extreme loss group=%+v", lci)
	}
	if fii := byName["FII"]; fii.PatrimonyCents != 0 || fii.Patrimony != "R$ 0,00" || fii.VariationCents != -100 ||
		fii.Variation != "- R$ 1,00" || fii.VariationPercent != "-100,00%" {
		t.Fatalf("FII zero-patrimony group=%+v", fii)
	}

	applyInvestmentGroupShares(groups, confirmedValue)
	for _, group := range groups {
		if group.PatrimonyAvailable && group.SharePercent == "" {
			t.Fatalf("group share missing at the boundary: %+v", group)
		}
	}

	for _, performance := range view.Performance {
		if performance.Name == "FII" {
			if !performance.Available || !performance.Negative || performance.Variation != "- R$ 1,00" {
				t.Fatalf("FII performance=%+v", performance)
			}
		}
	}
}

// C2: the actual read path must abort before any grouped value is rendered once
// a checked total (account patrimony, Capital or ConfirmedValue) overflows.
func TestB11BC2OverflowFailsClosedBeforeRenderingGroups(t *testing.T) {
	h, _ := seedInvestmentHandlerDB(t)
	first := mustHandlerCreate(t, h, investmentFormValues())
	secondValues := investmentFormValues()
	secondValues["name"] = []string{"CDB Banco Y"}
	second := mustHandlerCreate(t, h, secondValues)
	for i, id := range []string{first.ID, second.ID} {
		execTestSQL(t, h.DB, `INSERT INTO investment_valuations
			(id, workspace_id, investment_id, valuation_date, amount_cents, created_by, created_at)
			VALUES (?, 'ws-a', ?, '2026-12-01', ?, 'user-a', 100)`,
			fmt.Sprintf("c2-overflow-%d", i), id, int64(math.MaxInt64-10))
	}
	if _, err := services.ReadWorkspaceInvestmentEvaluations(t.Context(), h.DB, h.WorkspaceID, time.Now()); !errors.Is(err, services.ErrBalanceAggregateOutOfRange) {
		t.Fatalf("seeded DB must overflow the checked account patrimony: %v", err)
	}

	rr := httptest.NewRecorder()
	h.HandleInvestimentos(rr, httptest.NewRequest(http.MethodGet, "/investimentos", nil))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("aggregate overflow must fail closed: status=%d body=%q", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "R$") {
		t.Fatalf("overflow rendered a wrapped financial value: %q", rr.Body.String())
	}

	overflow := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{{AccountID: "acct", AccountType: models.AccountTypeInvestment, ValueCents: math.MaxInt64}},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"estimated-a": {Available: true, UsesEstimate: true, PrincipalCents: math.MaxInt64/2 + 1, ValueCents: 1},
			"estimated-b": {Available: true, UsesEstimate: true, PrincipalCents: math.MaxInt64/2 + 1, ValueCents: 1},
		},
	}
	if _, err := portfolioView(overflow); !errors.Is(err, services.ErrBalanceAggregateOutOfRange) {
		t.Fatalf("capital overflow must fail closed: %v", err)
	}
	overflow.Investments = map[string]services.InvestmentPositionEvaluation{
		"a": {Available: true, Kind: "CDB", PrincipalCents: 1, ValueCents: math.MaxInt64 - 10},
		"b": {Available: true, Kind: "CDB", PrincipalCents: 1, ValueCents: 11},
	}
	if _, err := portfolioView(overflow); !errors.Is(err, services.ErrBalanceAggregateOutOfRange) {
		t.Fatalf("confirmed value overflow must fail closed: %v", err)
	}
	overflow.Investments = map[string]services.InvestmentPositionEvaluation{}
	overflow.Accounts = []services.AccountValuation{
		{AccountID: "acct-a", AccountType: models.AccountTypeInvestment, ValueCents: math.MaxInt64},
		{AccountID: "acct-b", AccountType: models.AccountTypeInvestment, ValueCents: 1},
	}
	if _, err := portfolioView(overflow); !errors.Is(err, services.ErrBalanceAggregateOutOfRange) {
		t.Fatalf("account total overflow must fail closed: %v", err)
	}
}
