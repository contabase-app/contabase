package services

import (
	"strings"

	"github.com/contabase-app/contabase/internal/models"
)

// InvestmentTypeLabel standardizes case for recognized abbreviations. A
// custom label keeps its spelling and is never inferred from the asset name.
func InvestmentTypeLabel(kind string) string {
	kind = strings.TrimSpace(kind)
	switch canonical := strings.ToUpper(kind); canonical {
	case "CDB", "LCI", "LCA", "LC", "RDB", "CRI", "CRA", "ETF", "FII":
		return canonical
	}
	return kind
}

// NominalVariation uses the same capital and cutoff as the resolved position.
// The current read model returns recorded capital, which is not a comparable
// basis once a withdrawal has taken place.
func (p InvestmentPositionEvaluation) NominalVariation() (int64, bool) {
	if !p.Available || p.UsesEstimate || p.HasWithdrawals || p.PrincipalCents <= 0 {
		return 0, false
	}
	return p.ValueCents - p.PrincipalCents, true
}

type InvestmentPortfolio struct {
	AccountTotal, UnclassifiedBalance, Capital, ConfirmedValue int64
	ApplicationCount, ConfirmedCount, EstimatedCount           int
	NominalVariation                                           int64
	VariationAvailable                                         bool
	Types                                                      map[string]int64
}

func (e WorkspaceInvestmentEvaluations) Portfolio() (InvestmentPortfolio, error) {
	portfolio := InvestmentPortfolio{
		ApplicationCount: len(e.Investments), VariationAvailable: len(e.Investments) > 0,
		Types: map[string]int64{},
	}
	var err error
	for _, account := range e.Accounts {
		if account.AccountType != models.AccountTypeInvestment {
			continue
		}
		portfolio.AccountTotal, err = clampAdd(portfolio.AccountTotal, account.ValueCents)
		if err != nil {
			return InvestmentPortfolio{}, err
		}
		if e.Unclassified[account.AccountID] {
			portfolio.UnclassifiedBalance, err = clampAdd(portfolio.UnclassifiedBalance, account.FinancialCents)
			if err != nil {
				return InvestmentPortfolio{}, err
			}
		}
	}
	for _, position := range e.Investments {
		portfolio.Capital, err = clampAdd(portfolio.Capital, position.PrincipalCents)
		if err != nil {
			return InvestmentPortfolio{}, err
		}
		_, comparable := position.NominalVariation()
		portfolio.VariationAvailable = portfolio.VariationAvailable && comparable
		if position.UsesEstimate && position.Available {
			portfolio.EstimatedCount++
		}
		if !position.Available || position.UsesEstimate {
			continue
		}
		portfolio.ConfirmedCount++
		portfolio.ConfirmedValue, err = clampAdd(portfolio.ConfirmedValue, position.ValueCents)
		if err != nil {
			return InvestmentPortfolio{}, err
		}
		kind := InvestmentTypeLabel(position.Kind)
		portfolio.Types[kind], err = clampAdd(portfolio.Types[kind], position.ValueCents)
		if err != nil {
			return InvestmentPortfolio{}, err
		}
	}
	if portfolio.VariationAvailable {
		portfolio.NominalVariation = portfolio.ConfirmedValue - portfolio.Capital
	}
	return portfolio, nil
}
