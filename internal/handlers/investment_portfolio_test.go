package handlers

import (
	"strings"
	"testing"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
)

func TestB11BPortfolioVariationUsesComparableCapital(t *testing.T) {
	e := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{
			{AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: 45000, EffectiveSource: services.InvestmentValuationSourcePatrimony, PositionStatus: services.InvestmentPositionEstimated},
			{AccountID: "b", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: -10000},
		},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"one": {Available: true, Kind: "cdb", PrincipalCents: 10000, ValueCents: 11000},
			"two": {Available: true, Kind: "CDB", PrincipalCents: 30000, ValueCents: 36000},
		},
	}
	view, err := portfolioView(e)
	if err != nil {
		t.Fatal(err)
	}
	if view.Patrimony != "R$ 470,00" || view.Variation != "+ R$ 70,00" || view.Percent != "+17,50%" {
		t.Fatalf("variation must be weighted by capital: %+v", view)
	}
	if view.Comparison == nil || view.Comparison.Capital != 10000 || view.Comparison.Variation != 1750 {
		t.Fatalf("independent comparison = %+v", view.Comparison)
	}
	if rows := view.Types.Rows; len(rows) != 1 || rows[0].Name != "CDB" || rows[0].Percent != "100,00%" {
		t.Fatalf("type distribution: %+v", rows)
	}
	if rows := view.Accounts.Rows; view.Accounts.HasRing || !view.TotalIncludesEstimate || view.Total != "R$ 350,00" || len(rows) != 2 || rows[0].Source != "Valor atualizado com estimativa" || rows[0].Percent != "" || rows[1].Percent != "" {
		t.Fatalf("signed account totals and distinct identities: %+v", view.Accounts)
	}

	rows := []investmentRow{
		{Investment: models.Investment{ID: "one", AccountID: "a"}, AccountName: "Corretora"},
		{Investment: models.Investment{ID: "two", AccountID: "b"}, AccountName: "Corretora"},
	}
	groups := groupInvestmentRows(rows, investmentListFilters{Group: "conta"})
	if len(groups) != 2 || len(groups[0].Rows) != 1 || len(groups[1].Rows) != 1 {
		t.Fatalf("homonymous accounts were merged: %+v", groups)
	}
}

func TestB11BDonutRoundingClosesRing(t *testing.T) {
	d := investmentDistribution{}
	for _, value := range []int64{1, 1, 1, 0} {
		d.Rows = append(d.Rows, distributionRow("Tipo", "", value, 3))
	}
	d.prepareRing(3)
	var covered int64
	for _, row := range d.Rows {
		if row.Offset != -covered {
			t.Fatalf("arc offset %d does not follow the previous edge %d", row.Offset, covered)
		}
		covered += row.Arc
	}
	if !d.HasRing || covered != 10000 || d.Rows[3].Arc != 0 {
		t.Fatalf("unexpected donut coverage %d: %+v", covered, d)
	}
}

func TestPortfolioDashboardIndicatorUsesEffectiveValueAndHidesRedundancy(t *testing.T) {
	regularized := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{{
			AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment,
			ActiveInvestments: 1, EffectiveSource: services.InvestmentValuationSourcePatrimony,
			Coverage: services.InvestmentCoverageIntegral, ValueCents: 10000,
		}},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"one": {Available: true, Kind: "CDB", PrincipalCents: 10000, ValueCents: 10000},
		},
	}
	view, err := portfolioView(regularized)
	if err != nil {
		t.Fatal(err)
	}
	if !view.PatrimonyDashboardEqual || view.Total != "R$ 100,00" || view.DashboardNote == "" {
		t.Fatalf("regularized summary=%+v", view)
	}
	if view.Accounts.Note != "" {
		t.Fatalf("regularized account distribution note=%q", view.Accounts.Note)
	}

	review := regularized
	review.Accounts = append([]services.AccountValuation(nil), regularized.Accounts...)
	review.Accounts[0].EffectiveSource = services.InvestmentValuationSourceFinancial
	review.Accounts[0].Coverage = services.InvestmentCoveragePartial
	view, err = portfolioView(review)
	if err != nil {
		t.Fatal(err)
	}
	if view.PatrimonyDashboardEqual {
		t.Fatal("summary hid the Dashboard value while the account was still in review")
	}
	if !strings.Contains(view.DashboardNote, "não representa perda, receita ou dinheiro disponível") {
		t.Fatalf("dashboard note=%q", view.DashboardNote)
	}
	if !strings.Contains(view.Accounts.Note, "Contas em revisão usam o saldo registrado na conta") {
		t.Fatalf("account distribution warning=%q", view.Accounts.Note)
	}
}

func TestPortfolioCompositionAndTypePerformance(t *testing.T) {
	e := services.WorkspaceInvestmentEvaluations{
		Accounts: []services.AccountValuation{
			{AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: 155000},
		},
		Investments: map[string]services.InvestmentPositionEvaluation{
			"cdb": {Available: true, Kind: "CDB", PrincipalCents: 100000, ValueCents: 110000, PositionDate: "2026-12-01"},
			"lci": {Available: true, Kind: "LCI", PrincipalCents: 50000, ValueCents: 45000, PositionDate: "2026-12-02"},
		},
	}
	view, err := portfolioView(e)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Composition.Available || view.Composition.Mode != "gain" || len(view.Composition.Segments) != 2 {
		t.Fatalf("gain composition=%+v", view.Composition)
	}
	if view.ReferenceLabel != "Datas de referência dos valores: 01/12/2026 a 02/12/2026" {
		t.Fatalf("reference label=%q", view.ReferenceLabel)
	}
	if len(view.Performance) != 2 {
		t.Fatalf("performance=%+v", view.Performance)
	}
	byName := map[string]investmentTypePerformanceView{}
	for _, row := range view.Performance {
		byName[row.Name] = row
	}
	if byName["CDB"].Percent != "+10,00%" || byName["LCI"].Percent != "-10,00%" {
		t.Fatalf("performance percent=%+v", byName)
	}
	if byName["CDB"].BarWidth != "50.00" || byName["LCI"].BarWidth != "50.00" {
		t.Fatalf("performance bar width=%+v", byName)
	}

	loss := e
	loss.Investments = map[string]services.InvestmentPositionEvaluation{
		"cdb": {Available: true, Kind: "CDB", PrincipalCents: 100000, ValueCents: 90000},
		"lci": {Available: true, Kind: "LCI", PrincipalCents: 50000, ValueCents: 30000},
	}
	loss.Accounts = []services.AccountValuation{{AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: 120000}}
	view, err = portfolioView(loss)
	if err != nil {
		t.Fatal(err)
	}
	if view.Composition.Mode != "loss" || len(view.Composition.Segments) != 2 {
		t.Fatalf("loss composition=%+v", view.Composition)
	}
	lossByName := map[string]investmentTypePerformanceView{}
	for _, row := range view.Performance {
		lossByName[row.Name] = row
	}
	if lossByName["LCI"].Tone != "is-negative" || lossByName["LCI"].BarX != "0.00" || lossByName["LCI"].BarWidth != "50.00" {
		t.Fatalf("negative performance bar=%+v", lossByName["LCI"])
	}

	flat := loss
	flat.Investments = map[string]services.InvestmentPositionEvaluation{
		"cdb": {Available: true, Kind: "CDB", PrincipalCents: 100000, ValueCents: 100000},
	}
	flat.Accounts = []services.AccountValuation{{AccountID: "a", AccountName: "Corretora", AccountType: models.AccountTypeInvestment, ValueCents: 100000}}
	view, err = portfolioView(flat)
	if err != nil {
		t.Fatal(err)
	}
	if view.Composition.Mode != "flat" || len(view.Composition.Segments) != 1 {
		t.Fatalf("flat composition=%+v", view.Composition)
	}

	estimated := flat
	estimated.Investments = map[string]services.InvestmentPositionEvaluation{
		"cdb": {Available: true, UsesEstimate: true, Kind: "CDB", PrincipalCents: 100000, ValueCents: 100000},
	}
	view, err = portfolioView(estimated)
	if err != nil {
		t.Fatal(err)
	}
	if view.Composition.Available || view.Performance[0].Available || !view.Performance[0].Partial {
		t.Fatalf("estimated composition/performance=%+v/%+v", view.Composition, view.Performance)
	}
}

func TestInvestmentGroupMetricsUseComparableCapital(t *testing.T) {
	rows := []investmentRow{
		{Investment: models.Investment{ID: "a", Kind: "CDB"}, TypeLabel: "CDB", investmentApplicationView: investmentApplicationView{PositionComparable: true, PositionCents: 110000, VariationComparable: true, VariationCents: 10000, CapitalCents: 100000}},
		{Investment: models.Investment{ID: "b", Kind: "CDB"}, TypeLabel: "CDB", investmentApplicationView: investmentApplicationView{PositionComparable: true, PositionCents: 45000, VariationComparable: true, VariationCents: -5000, CapitalCents: 50000}},
		{Investment: models.Investment{ID: "c", Kind: "CDB"}, TypeLabel: "CDB", investmentApplicationView: investmentApplicationView{PositionComparable: false, PositionCents: 0}},
	}
	groups := groupInvestmentRows(rows, investmentListFilters{Group: "tipo"})
	if len(groups) != 1 {
		t.Fatalf("groups=%+v", groups)
	}
	group := groups[0]
	if group.Count != 3 || !group.PatrimonyAvailable || !group.PatrimonyPartial || group.PatrimonyCents != 155000 {
		t.Fatalf("group patrimony=%+v", group)
	}
	if !group.VariationAvailable || !group.VariationPartial || group.VariationPercent != "+3,33%" {
		t.Fatalf("group variation=%+v", group)
	}
	applyInvestmentGroupShares(groups, 200000)
	if groups[0].SharePercent != "77,50%" {
		t.Fatalf("group share=%+v", groups[0])
	}
}
