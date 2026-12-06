package handlers

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/contabase-app/contabase/internal/database"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
)

type investmentPortfolioView struct {
	Total, Capital, Patrimony, KnownValue, Unclassified, Coverage, VariationNote string
	Variation, Percent, VariationTone                                            string
	TotalIncludesEstimate                                                        bool
	PatrimonyDashboardEqual                                                      bool
	DashboardNote, ReferenceLabel                                                string
	ApplicationCount                                                             int
	PatrimonyCents                                                               int64
	Comparison                                                                   *investmentComparison
	Composition                                                                  investmentCompositionView
	Performance                                                                  []investmentTypePerformanceView
	Types, Accounts                                                              investmentDistribution
}

type investmentCompositionView struct {
	Available bool
	Mode      string
	Note      string
	AriaLabel string
	Segments  []investmentCompositionSegment
	Legend    []investmentCompositionLegend
}

type investmentCompositionSegment struct {
	Tone, Width, Offset string
}

type investmentCompositionLegend struct {
	Tone, Label, Value, Detail string
}

type investmentTypePerformanceView struct {
	Name, Variation, Percent, Tone, BarWidth, BarX string
	Available, Partial, Negative                   bool
	basis                                          int64
}

type investmentDistribution struct {
	Total, Note string
	Rows        []investmentDistributionRow
	HasRing     bool
}

type investmentDistributionRow struct {
	Name, Source, Value, Percent string
	BasisPoints, Arc, Offset     int64
	Color                        int
	cents                        int64
}

type investmentComparison struct {
	Capital, Variation int64
}

func portfolioView(evaluations services.WorkspaceInvestmentEvaluations) (investmentPortfolioView, error) {
	p, err := evaluations.Portfolio()
	if err != nil {
		return investmentPortfolioView{}, err
	}
	view := investmentPortfolioView{
		Total: formatCurrencyLabel(p.AccountTotal), Capital: formatCurrencyLabel(p.Capital),
		Patrimony: "Indisponível", Variation: "Indisponível", ApplicationCount: p.ApplicationCount,
		PatrimonyCents: p.ConfirmedValue,
		Accounts:       investmentDistribution{Total: formatCurrencyLabel(p.AccountTotal)},
		Types:          investmentDistribution{Total: formatCurrencyLabel(p.ConfirmedValue)},
	}
	view.ReferenceLabel = portfolioReferenceLabel(evaluations.Investments)
	view.Composition = buildInvestmentComposition(p)
	view.Performance = buildInvestmentTypePerformance(evaluations.Investments)
	switch {
	case p.ApplicationCount == 0:
		view.Coverage = "Sem aplicações ativas em contas ativas."
	case p.ConfirmedCount == p.ApplicationCount:
		view.Patrimony = formatCurrencyLabel(p.ConfirmedValue)
	default:
		if p.ApplicationCount == 1 {
			view.Coverage = "Ainda sem posição apurada"
		} else {
			view.Coverage = fmt.Sprintf("%d de %d aplicações com posição apurada", p.ConfirmedCount, p.ApplicationCount)
		}
		if p.EstimatedCount > 0 {
			view.Coverage += fmt.Sprintf(" · %d com estimativa inicial", p.EstimatedCount)
		}
		if p.ConfirmedCount > 0 {
			view.KnownValue = formatCurrencyLabel(p.ConfirmedValue)
		}
	}
	if p.VariationAvailable {
		view.Variation, view.Percent, view.VariationTone = investmentVariationLabel(p.NominalVariation, p.Capital)
		// Independent lengths on a common scale, including for a loss.
		magnitude := p.NominalVariation
		if magnitude < 0 {
			magnitude = -magnitude
		}
		base := max(p.Capital, magnitude)
		capital, _ := patrimonyBasisPoints(p.Capital, base)
		variation, _ := patrimonyBasisPoints(magnitude, base)
		view.Comparison = &investmentComparison{Capital: capital, Variation: variation}
	} else if p.ApplicationCount > 0 {
		view.VariationNote = "Requer posição e capital comparáveis em todas as aplicações."
	}
	if p.UnclassifiedBalance > 0 {
		view.Unclassified = formatCurrencyLabel(p.UnclassifiedBalance)
	}

	signedAccounts := slices.ContainsFunc(evaluations.Accounts, func(a services.AccountValuation) bool {
		return a.AccountType == models.AccountTypeInvestment && a.ValueCents < 0
	})
	if signedAccounts {
		view.Accounts.Note = "A carteira inclui saldos negativos. A distribuição apresenta os valores por conta."
	}
	accountDenominator := p.AccountTotal
	if signedAccounts {
		accountDenominator = 0
	}
	allRegularized := p.ApplicationCount > 0
	for _, account := range evaluations.Accounts {
		if account.AccountType == models.AccountTypeInvestment && account.ActiveInvestments > 0 {
			if account.EffectiveSource != services.InvestmentValuationSourcePatrimony || account.Coverage != services.InvestmentCoverageIntegral {
				allRegularized = false
			}
		}
		if account.AccountType == models.AccountTypeInvestment {
			source := account.SourceLabel
			if account.EffectiveSource == services.InvestmentValuationSourcePatrimony && account.PositionStatus == services.InvestmentPositionEstimated {
				view.TotalIncludesEstimate = true
				source = "Valor atualizado com estimativa"
			}
			view.Accounts.Rows = append(view.Accounts.Rows, distributionRow(account.AccountName, source, account.ValueCents, accountDenominator))
		}
	}
	view.PatrimonyDashboardEqual = allRegularized && p.ConfirmedCount == p.ApplicationCount &&
		p.ConfirmedValue == p.AccountTotal
	view.DashboardNote = "Soma do valor exibido em cada conta de investimento no Dashboard."
	if !view.PatrimonyDashboardEqual && p.ApplicationCount > 0 {
		view.DashboardNote += " A diferença em relação ao patrimônio investido não representa perda, receita ou dinheiro disponível."
	}
	if !allRegularized && p.ApplicationCount > 0 {
		view.Accounts.Note = "Contas em revisão usam o saldo registrado na conta; a distribuição pode não representar o patrimônio investido completo."
	}
	for kind, value := range p.Types {
		view.Types.Rows = append(view.Types.Rows, distributionRow(investmentTypeLabel(kind), "", value, p.ConfirmedValue))
	}
	slices.SortFunc(view.Types.Rows, func(a, b investmentDistributionRow) int { return cmp.Compare(a.Name, b.Name) })
	view.Accounts.prepareRing(accountDenominator)
	view.Types.prepareRing(p.ConfirmedValue)
	return view, nil
}

func (d *investmentDistribution) prepareRing(denominator int64) {
	d.HasRing = denominator > 0
	var cumulative, previousEdge int64
	for i := range d.Rows {
		row := &d.Rows[i]
		row.Color = i % 8
		if !d.HasRing {
			continue
		}
		cumulative += row.cents
		edge, _ := patrimonyBasisPoints(cumulative, denominator)
		row.Arc, row.Offset = edge-previousEdge, -previousEdge
		previousEdge = edge
	}
}

func distributionRow(name, source string, value, denominator int64) investmentDistributionRow {
	row := investmentDistributionRow{Name: name, Source: source, Value: formatCurrencyLabel(value), cents: value}
	if basis, ok := patrimonyBasisPoints(value, denominator); ok {
		row.BasisPoints = basis
		row.Percent = strings.TrimPrefix(formatInvestmentBasisPoints(basis), "+")
	}
	return row
}

func investmentTypeLabel(kind string) string {
	if label := services.InvestmentTypeLabel(kind); label != "" {
		return label
	}
	return "Tipo não informado"
}

type investmentApplicationView struct {
	Capital, Position, State, Reason, Variation, Percent, VariationTone string
	PositionCents, VariationCents, CapitalCents                         int64
	PositionComparable, VariationComparable                             bool
}

func applicationView(position services.InvestmentPositionEvaluation, available bool) investmentApplicationView {
	view := investmentApplicationView{Capital: "Indisponível", Position: "Indisponível", Variation: "Indisponível"}
	if !available {
		return view
	}
	view.Capital = formatCurrencyLabel(position.PrincipalCents)
	view.CapitalCents = position.PrincipalCents
	if !position.Available {
		view.Reason = investmentPositionReason(position.Reason)
		return view
	}
	view.Position = formatCurrencyLabel(position.ValueCents)
	view.PositionCents = position.ValueCents
	view.PositionComparable = !position.UsesEstimate
	switch {
	case position.UsesEstimate:
		view.State = "Estimativa inicial pelo principal"
	case position.ValueCents != position.RegisteredCents:
		view.State = "Valor ajustado pelas operações registradas"
	default:
		view.State = "Valor informado"
	}
	if nominal, ok := position.NominalVariation(); ok {
		view.VariationComparable = true
		view.VariationCents = nominal
		view.Variation, view.Percent, view.VariationTone = investmentVariationLabel(nominal, position.PrincipalCents)
	} else if position.HasWithdrawals {
		view.Reason = "O capital registrado inclui aportes que podem ter sido resgatados."
	}
	return view
}

func investmentPositionReason(reason string) string {
	switch {
	case strings.Contains(reason, "C2A"):
		return "Há um resgate cujo efeito na posição ainda precisa ser confirmado."
	case strings.Contains(reason, "fechamento"), strings.Contains(reason, "mesma data"),
		strings.Contains(reason, "retroativ"), strings.Contains(reason, "registrada depois"):
		return "Atualize o valor e revise as operações consideradas."
	case reason != "":
		return reason
	default:
		return "Ainda não foi possível apurar a posição desta aplicação."
	}
}

func investmentCoverageReason(reason string) string {
	return strings.NewReplacer(
		"record-only", "sem nova transferência",
		"redução patrimonial C2A", "redução na posição",
		"encerramento C2A", "encerramento patrimonial",
		"cobertura", "conferência",
		"Cobertura", "Conferência",
		"posição patrimonial", "valor atualizado dos investimentos",
		"Posição patrimonial", "Valor atualizado dos investimentos",
	).Replace(reason)
}

func investmentSharePercent(part, total int64) string {
	if total <= 0 || part < 0 {
		return "Indisponível"
	}
	basis, ok := patrimonyBasisPoints(part, total)
	if !ok {
		return "Indisponível"
	}
	return strings.TrimPrefix(formatInvestmentBasisPoints(basis), "+")
}

func investmentWidthPercent(part, total int64) string {
	if total <= 0 || part < 0 {
		return "0"
	}
	basis, ok := patrimonyBasisPoints(part, total)
	if !ok {
		return "0"
	}
	return fmt.Sprintf("%d.%02d", basis/100, basis%100)
}

func investmentSignedCurrency(value int64) string {
	label, _, _ := investmentVariationLabel(value, 0)
	return label
}

func portfolioReferenceLabel(positions map[string]services.InvestmentPositionEvaluation) string {
	var dates []string
	missing := 0
	for _, position := range positions {
		if strings.TrimSpace(position.PositionDate) == "" {
			missing++
			continue
		}
		dates = append(dates, position.PositionDate)
	}
	if len(dates) == 0 {
		return "Sem data de referência dos valores."
	}
	slices.Sort(dates)
	label := "Data de referência dos valores: " + investmentDateLabel(dates[0])
	if dates[0] != dates[len(dates)-1] {
		label = "Datas de referência dos valores: " + investmentDateLabel(dates[0]) + " a " + investmentDateLabel(dates[len(dates)-1])
	}
	if missing > 0 {
		label += fmt.Sprintf(" · %d sem data", missing)
	}
	return label
}

func buildInvestmentComposition(p services.InvestmentPortfolio) investmentCompositionView {
	view := investmentCompositionView{Note: "Composição indisponível: requer patrimônio e capital comparáveis."}
	if p.ApplicationCount == 0 || p.ConfirmedCount != p.ApplicationCount || !p.VariationAvailable || p.Capital <= 0 || p.ConfirmedValue <= 0 {
		return view
	}
	view.Available = true
	switch {
	case p.NominalVariation > 0:
		view.Mode = "gain"
		capitalWidth := investmentWidthPercent(p.Capital, p.ConfirmedValue)
		view.Segments = []investmentCompositionSegment{
			{Tone: "capital", Width: capitalWidth, Offset: "0"},
			{Tone: "gain", Width: investmentWidthPercent(p.NominalVariation, p.ConfirmedValue), Offset: capitalWidth},
		}
		view.Legend = []investmentCompositionLegend{
			{Tone: "capital", Label: "Capital aplicado", Value: formatCurrencyLabel(p.Capital), Detail: "Participação no patrimônio: " + investmentSharePercent(p.Capital, p.ConfirmedValue)},
			{Tone: "gain", Label: "Valorização", Value: investmentSignedCurrency(p.NominalVariation), Detail: "Participação no patrimônio: " + investmentSharePercent(p.NominalVariation, p.ConfirmedValue)},
			{Tone: "total", Label: "Patrimônio investido", Value: formatCurrencyLabel(p.ConfirmedValue)},
		}
		view.Note = "Capital aplicado + valorização = patrimônio investido."
		view.AriaLabel = fmt.Sprintf("Composição do patrimônio: capital aplicado %s e valorização %s.", formatCurrencyLabel(p.Capital), investmentSignedCurrency(p.NominalVariation))
	case p.NominalVariation < 0:
		loss := -p.NominalVariation
		view.Mode = "loss"
		netWidth := investmentWidthPercent(p.ConfirmedValue, p.Capital)
		view.Segments = []investmentCompositionSegment{
			{Tone: "net", Width: netWidth, Offset: "0"},
			{Tone: "loss", Width: investmentWidthPercent(loss, p.Capital), Offset: netWidth},
		}
		view.Legend = []investmentCompositionLegend{
			{Tone: "net", Label: "Valor atual", Value: formatCurrencyLabel(p.ConfirmedValue), Detail: "Participação no capital: " + investmentSharePercent(p.ConfirmedValue, p.Capital)},
			{Tone: "loss", Label: "Perda nominal", Value: investmentSignedCurrency(p.NominalVariation), Detail: "Perda sobre o capital: " + investmentSharePercent(loss, p.Capital)},
			{Tone: "total", Label: "Capital aplicado", Value: formatCurrencyLabel(p.Capital)},
		}
		view.Note = "Valor atual + perda nominal = capital aplicado."
		view.AriaLabel = fmt.Sprintf("Composição do patrimônio: valor atual %s e perda nominal %s.", formatCurrencyLabel(p.ConfirmedValue), investmentSignedCurrency(p.NominalVariation))
	default:
		view.Mode = "flat"
		view.Segments = []investmentCompositionSegment{{Tone: "capital", Width: "100.00", Offset: "0"}}
		view.Legend = []investmentCompositionLegend{
			{Tone: "capital", Label: "Capital aplicado", Value: formatCurrencyLabel(p.Capital), Detail: "Sem valorização nominal."},
			{Tone: "total", Label: "Patrimônio investido", Value: formatCurrencyLabel(p.ConfirmedValue)},
		}
		view.Note = "Sem valorização nominal: o patrimônio acompanha o capital aplicado."
		view.AriaLabel = fmt.Sprintf("Composição do patrimônio sem valorização nominal: capital aplicado %s.", formatCurrencyLabel(p.Capital))
	}
	return view
}

func buildInvestmentTypePerformance(positions map[string]services.InvestmentPositionEvaluation) []investmentTypePerformanceView {
	type aggregate struct {
		name               string
		capital, variation int64
		total, comparable  int
	}
	byName := map[string]aggregate{}
	for _, position := range positions {
		name := investmentTypeLabel(position.Kind)
		entry := byName[name]
		entry.name = name
		entry.total++
		if variation, ok := position.NominalVariation(); ok {
			entry.capital += position.PrincipalCents
			entry.variation += variation
			entry.comparable++
		}
		byName[name] = entry
	}
	if len(byName) == 0 {
		return nil
	}
	var maxBasis int64
	for _, entry := range byName {
		if entry.capital <= 0 {
			continue
		}
		magnitude := entry.variation
		if magnitude < 0 {
			magnitude = -magnitude
		}
		if basis, ok := patrimonyBasisPoints(magnitude, entry.capital); ok && basis > maxBasis {
			maxBasis = basis
		}
	}
	var performance []investmentTypePerformanceView
	for _, entry := range byName {
		view := investmentTypePerformanceView{Name: entry.name, Variation: "Indisponível", Percent: "Indisponível", Partial: entry.comparable < entry.total}
		if entry.capital > 0 {
			view.Available = true
			view.Variation, view.Percent, view.Tone = investmentVariationLabel(entry.variation, entry.capital)
			view.Negative = entry.variation < 0
			view.BarX = "50.00"
			magnitude := entry.variation
			if magnitude < 0 {
				magnitude = -magnitude
			}
			if basis, ok := patrimonyBasisPoints(magnitude, entry.capital); ok {
				view.basis = basis
				if maxBasis > 0 {
					width := float64(basis) / float64(maxBasis) * 50
					view.BarWidth = fmt.Sprintf("%.2f", width)
					if view.Negative {
						view.BarX = fmt.Sprintf("%.2f", 50-width)
					}
				}
			}
		}
		performance = append(performance, view)
	}
	slices.SortFunc(performance, func(a, b investmentTypePerformanceView) int {
		if a.Available != b.Available {
			if a.Available {
				return -1
			}
			return 1
		}
		if a.Available && a.basis != b.basis {
			return cmp.Compare(b.basis, a.basis)
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return performance
}

func investmentVariationLabel(value, capital int64) (string, string, string) {
	label, tone := formatCurrencyLabel(value), ""
	if value > 0 {
		label, tone = "+ "+label, "is-positive"
	} else if value < 0 {
		label, tone = "- "+strings.TrimPrefix(label, "-"), "is-negative"
	}
	percent := ""
	if basis, ok := patrimonyBasisPoints(value, capital); ok {
		percent = formatInvestmentBasisPoints(basis)
	}
	return label, percent, tone
}

type investmentListFilters struct {
	Search, Kind, Group, Sort string
	searchKey                 string
	Types                     []string
}

type investmentListGroup struct {
	Label, Patrimony, Variation, VariationPercent, VariationTone, SharePercent string
	Rows                                                                       []investmentRow
	Count                                                                      int
	PatrimonyCents, VariationCents, CapitalCents                               int64
	PatrimonyAvailable, PatrimonyPartial                                       bool
	VariationAvailable, VariationPartial                                       bool
}

func readInvestmentListFilters(query url.Values) investmentListFilters {
	f := investmentListFilters{Search: strings.TrimSpace(query.Get("q")), Kind: services.InvestmentTypeLabel(query.Get("tipo"))}
	f.searchKey = strings.ToLower(database.RemoveAccents(f.Search))
	switch query.Get("grupo") {
	case "tipo", "conta", "nenhum":
		f.Group = query.Get("grupo")
	}
	switch query.Get("ordem") {
	case "patrimonio", "valorizacao", "vencimento":
		f.Sort = query.Get("ordem")
	}
	return f
}

func (f investmentListFilters) Query(status, account string) string {
	values := url.Values{}
	for key, value := range map[string]string{"status": status, "conta": account, "q": f.Search, "tipo": f.Kind, "grupo": f.Group, "ordem": f.Sort} {
		if value != "" && !(key == "status" && value == "ATIVAS") {
			values.Set(key, value)
		}
	}
	if len(values) == 0 {
		return ""
	}
	return "?" + values.Encode()
}

func (f investmentListFilters) ActiveCount(status, account string) int {
	count := 0
	for _, active := range []bool{account != "", f.Kind != "", status != "ATIVAS", f.Group == "conta" || f.Group == "nenhum", f.Sort != ""} {
		if active {
			count++
		}
	}
	return count
}

func (f investmentListFilters) matches(row investmentRow) bool {
	if f.Kind != "" && f.Kind != services.InvestmentTypeLabel(row.Kind) {
		return false
	}
	return f.searchKey == "" || slices.ContainsFunc([]string{row.Name, row.Institution, row.AccountName, row.TypeLabel}, func(value string) bool {
		return strings.Contains(strings.ToLower(database.RemoveAccents(value)), f.searchKey)
	})
}

func groupInvestmentRows(rows []investmentRow, f investmentListFilters) []investmentListGroup {
	slices.SortFunc(rows, func(a, b investmentRow) int {
		var order int
		switch f.Sort {
		case "patrimonio":
			order = compareInvestmentMetric(a.PositionComparable, b.PositionComparable, a.PositionCents, b.PositionCents)
		case "valorizacao":
			order = compareInvestmentMetric(a.VariationComparable, b.VariationComparable, a.VariationCents, b.VariationCents)
		case "vencimento":
			switch {
			case a.MaturityDateISO == "" && b.MaturityDateISO != "":
				order = 1
			case a.MaturityDateISO != "" && b.MaturityDateISO == "":
				order = -1
			default:
				order = cmp.Compare(a.MaturityDateISO, b.MaturityDateISO)
			}
		}
		return cmp.Or(order, cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	var groups []investmentListGroup
	byKey := map[string]int{}
	for _, row := range rows {
		key, label := "", ""
		switch f.Group {
		case "", "tipo":
			key, label = services.InvestmentTypeLabel(row.Kind), row.TypeLabel
		case "conta":
			key, label = row.AccountID, row.AccountName
			if row.AccountArchived {
				label += " · arquivada"
			}
		}
		index, exists := byKey[key]
		if !exists {
			index = len(groups)
			byKey[key] = index
			groups = append(groups, investmentListGroup{Label: label})
		}
		groups[index].Rows = append(groups[index].Rows, row)
	}
	slices.SortStableFunc(groups, func(a, b investmentListGroup) int { return cmp.Compare(a.Label, b.Label) })
	for i := range groups {
		group := &groups[i]
		group.Count = len(group.Rows)
		var positionCount, variationCount int
		for _, row := range group.Rows {
			if row.PositionComparable {
				positionCount++
				group.PatrimonyCents += row.PositionCents
			}
			if row.VariationComparable && row.CapitalCents > 0 {
				variationCount++
				group.CapitalCents += row.CapitalCents
				group.VariationCents += row.VariationCents
			}
		}
		group.PatrimonyAvailable = positionCount > 0
		group.PatrimonyPartial = positionCount < group.Count
		if group.PatrimonyAvailable {
			group.Patrimony = formatCurrencyLabel(group.PatrimonyCents)
		} else {
			group.Patrimony = "Indisponível"
		}
		group.VariationAvailable = variationCount > 0 && group.CapitalCents > 0
		group.VariationPartial = variationCount < group.Count
		if group.VariationAvailable {
			group.Variation, group.VariationPercent, group.VariationTone = investmentVariationLabel(group.VariationCents, group.CapitalCents)
		} else {
			group.Variation = "Indisponível"
		}
	}
	return groups
}

func applyInvestmentGroupShares(groups []investmentListGroup, denominator int64) {
	for i := range groups {
		if groups[i].PatrimonyAvailable && denominator > 0 {
			groups[i].SharePercent = investmentSharePercent(groups[i].PatrimonyCents, denominator)
		}
	}
}

func compareInvestmentMetric(aAvailable, bAvailable bool, a, b int64) int {
	switch {
	case aAvailable && !bAvailable:
		return -1
	case !aAvailable && bAvailable:
		return 1
	case aAvailable:
		return cmp.Compare(b, a)
	default:
		return 0
	}
}
