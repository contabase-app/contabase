package handlers

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	"github.com/contabase-app/contabase/internal/features"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

// investmentAccountEvaluationView is the account-level read model shared by
// the account editor and the investments evaluation drawer. It never writes.
type investmentAccountEvaluationView struct {
	AccountID, AccountName                         string
	RepresentativeInvestmentID                     string
	Applications, Positions                        int
	Financial, Patrimony, DashboardValue           string
	PatrimonyAvailable                             bool
	PreferredSource, PreferredLabel                string
	EffectiveSource, EffectiveLabel                string
	Coverage, CoverageLabel                        string
	CoverageReason, CandidateReason                string
	PositionReason, FallbackReason                 string
	ActionNote                                     string
	Pending                                        []string
	NeedsAttention, ExplicitFinancial, Regularized bool
	CanConfirm, CanRevoke, CanConfigure            bool
	CoverageToken, CoverageRequestID, CSRFToken    string
	ReturnTo, ResolveURL                           string
}

type accountInvestmentInfo struct {
	firstID string
	count   int
}

func activeInvestmentsByAccount(ctx context.Context, db *sql.DB, workspaceID string) (map[string]accountInvestmentInfo, error) {
	rows, err := db.QueryContext(ctx, `SELECT i.account_id,i.id FROM investments i
		WHERE i.workspace_id=? AND i.status='ATIVA' AND i.archived_at IS NULL
		  AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		  AND NOT EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		ORDER BY i.account_id,i.id`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	info := map[string]accountInvestmentInfo{}
	for rows.Next() {
		var accountID, investmentID string
		if err := rows.Scan(&accountID, &investmentID); err != nil {
			return nil, err
		}
		entry := info[accountID]
		entry.count++
		if entry.firstID == "" {
			entry.firstID = investmentID
		}
		info[accountID] = entry
	}
	return info, rows.Err()
}

func investmentCoverageLabel(status string) string {
	switch status {
	case services.InvestmentCoverageIntegral:
		return "Investimentos conferidos"
	case services.InvestmentCoveragePartial:
		return "Revisão necessária"
	case services.InvestmentCoverageStale:
		return "Revisão necessária"
	case services.InvestmentCoverageRevoked:
		return "Revisão necessária"
	default:
		return "Revisão necessária"
	}
}

func investmentSourceLabel(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), services.InvestmentValuationSourceFinancial) {
		return "Saldo registrado na conta"
	}
	return "Valor atualizado dos investimentos"
}

func investmentPreferredSourceLabel(source string) string {
	if strings.EqualFold(strings.TrimSpace(source), services.InvestmentValuationSourceFinancial) {
		return "Saldo registrado na conta"
	}
	return "Valor atualizado dos investimentos (padrão)"
}

func investmentCoveragePendingLabel(kind, reason string) string {
	switch kind {
	case "NEW_RECORD_ONLY_PURCHASE", "NEW_RECORD_ONLY_APPLICATION":
		return "Há uma compra ou aplicação registrada sem transferência que ainda não está representada."
	case "WITHDRAWAL_UNSETTLED":
		return "Há um resgate sem redução do valor atualizado confirmada."
	case "PURCHASE_REVERSAL":
		return "Uma compra conferida foi estornada; a conferência precisa ser revista."
	case "REVERSAL_OR_CANCELLATION":
		return "Uma transferência de compra ou estorno diverge do registro financeiro."
	case "RETROACTIVE_UNREPRESENTED":
		return "Há um lançamento retroativo ainda não representado."
	case "BASE_APPLICATION_MISSING":
		return "Uma aplicação conferida não está mais ativa ou não possui encerramento confirmado."
	case "INVESTMENT_CANCELLATION":
		return "Uma aplicação conferida foi cancelada depois da conferência."
	case "PURCHASE_TRANSFER":
		return "A transferência de uma compra não foi localizada ou diverge do registro."
	default:
		return investmentCoverageReason(reason)
	}
}

func appendUniquePending(pending []string, value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return pending
	}
	for _, existing := range pending {
		if existing == value {
			return pending
		}
	}
	return append(pending, value)
}

func investmentDetailURL(investmentID, accountID string) string {
	return "/investimentos/" + url.PathEscape(investmentID) + "?conta=" + url.QueryEscape(accountID) + "&status=TODAS"
}

// coverageBreakInvestmentID locates the application behind a coverage break.
// Some breaks reference purchases or withdrawals; the direct detail link needs
// the application, including when it is already closed or archived.
func coverageBreakInvestmentID(db *sql.DB, workspaceID, kind, id string) string {
	switch kind {
	case "NEW_RECORD_ONLY_APPLICATION", "BASE_APPLICATION_MISSING", "INVESTMENT_CANCELLATION":
		return id
	case "NEW_RECORD_ONLY_PURCHASE", "PURCHASE_REVERSAL", "PURCHASE_TRANSFER":
		var investmentID string
		if err := db.QueryRow(`SELECT investment_id FROM investment_purchases WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(&investmentID); err == nil {
			return investmentID
		}
	case "WITHDRAWAL_UNSETTLED":
		var investmentID string
		if err := db.QueryRow(`SELECT investment_id FROM investment_withdrawals WHERE workspace_id=? AND id=?`, workspaceID, id).Scan(&investmentID); err == nil {
			return investmentID
		}
	}
	return ""
}

// buildInvestmentAccountEvaluationViews returns one entry per active
// investment account. The caller supplies the already-resolved evaluations so
// the investments page does not repeat the display-position read.
func buildInvestmentAccountEvaluationViews(ctx context.Context, db *sql.DB, workspaceID, csrfToken, returnTo string, canWrite bool, evaluations services.WorkspaceInvestmentEvaluations, now time.Time) ([]investmentAccountEvaluationView, error) {
	info, err := activeInvestmentsByAccount(ctx, db, workspaceID)
	if err != nil {
		return nil, err
	}
	var views []investmentAccountEvaluationView
	for _, account := range evaluations.Accounts {
		if !strings.EqualFold(account.AccountType, models.AccountTypeInvestment) {
			continue
		}
		app := info[account.AccountID]
		view := investmentAccountEvaluationView{
			AccountID: account.AccountID, AccountName: account.AccountName,
			RepresentativeInvestmentID: app.firstID, Applications: app.count, Positions: account.ActiveInvestments,
			Financial: formatCurrencyLabel(account.FinancialCents), DashboardValue: formatCurrencyLabel(account.ValueCents),
			Patrimony: "Indisponível", PatrimonyAvailable: account.PatrimonyAvailable,
			PreferredSource: account.PreferredSource, PreferredLabel: investmentPreferredSourceLabel(account.PreferredSource),
			EffectiveSource: account.EffectiveSource, EffectiveLabel: investmentSourceLabel(account.EffectiveSource),
			Coverage: account.Coverage, CoverageLabel: investmentCoverageLabel(account.Coverage),
			CoverageReason:    investmentCoverageReason(account.CoverageReason),
			PositionReason:    investmentPositionReason(account.PositionReason),
			FallbackReason:    investmentCoverageReason(account.FallbackReason),
			ExplicitFinancial: strings.EqualFold(strings.TrimSpace(account.PreferredSource), services.InvestmentValuationSourceFinancial),
			CSRFToken:         csrfToken,
			CoverageRequestID: uuid.NewString(),
			ReturnTo:          returnTo,
		}
		view.Regularized = account.EffectiveSource == services.InvestmentValuationSourcePatrimony && account.Coverage == services.InvestmentCoverageIntegral
		if account.PatrimonyAvailable {
			view.Patrimony = formatCurrencyLabel(account.PatrimonyCents)
		}
		candidate, err := services.CandidateAccountCoverage(ctx, db, workspaceID, account.AccountID, now)
		if err != nil {
			candidate = services.AccountCoverage{Status: services.InvestmentCoverageUnknown, Reason: "Não foi possível calcular a conferência agora."}
		}
		view.CandidateReason = investmentCoverageReason(candidate.Reason)
		issues := account.CoverageIssues
		if len(issues) == 0 {
			for _, br := range candidate.Evidence.Breaks {
				issues = append(issues, services.CoverageIssue{Kind: br.Kind, ID: br.ID, Reason: br.Reason})
			}
			for _, link := range candidate.Evidence.MissingLinks {
				issues = append(issues, services.CoverageIssue{
					Kind: link.Kind, ID: link.PurchaseID, InvestmentID: link.InvestmentID,
					PurchaseID: link.PurchaseID, WithdrawalID: link.WithdrawalID, Reason: link.Reason,
				})
			}
		}
		for _, issue := range issues {
			view.Pending = appendUniquePending(view.Pending, investmentCoveragePendingLabel(issue.Kind, issue.Reason))
			if view.ResolveURL != "" {
				continue
			}
			investmentID := issue.InvestmentID
			if investmentID == "" {
				investmentID = coverageBreakInvestmentID(db, workspaceID, issue.Kind, issue.ID)
			}
			if investmentID != "" {
				view.ResolveURL = investmentDetailURL(investmentID, account.AccountID)
			}
		}
		if view.ResolveURL == "" && app.firstID != "" && (len(view.Pending) > 0 || !view.Regularized) {
			view.ResolveURL = investmentDetailURL(app.firstID, account.AccountID)
		}
		view.CoverageToken = candidate.Token
		view.CanConfigure = canWrite && app.firstID != ""
		view.CanConfirm = view.CanConfigure && !view.ExplicitFinancial && account.PatrimonyAvailable &&
			len(view.Pending) == 0 &&
			candidate.Status == services.InvestmentCoverageIntegral && account.Coverage != services.InvestmentCoverageIntegral
		view.CanRevoke = view.CanConfigure && account.Coverage == services.InvestmentCoverageIntegral
		view.NeedsAttention = !view.ExplicitFinancial && (len(view.Pending) > 0 || (app.count > 0 && account.EffectiveSource == services.InvestmentValuationSourceFinancial))

		switch {
		case view.ExplicitFinancial:
			view.ActionNote = "O saldo registrado na conta foi escolhido explicitamente para o Dashboard."
		case len(view.Pending) > 0:
			view.ActionNote = "Há pendências que impedem a conferência dos investimentos desta conta."
		case app.count == 0:
			view.ActionNote = "Sem aplicações ativas vinculadas a esta conta."
		case account.EffectiveSource == services.InvestmentValuationSourcePatrimony:
			view.ActionNote = "O Dashboard usa o valor atualizado dos investimentos desta conta."
		case !account.PatrimonyAvailable:
			if view.PositionReason != "" {
				view.ActionNote = view.PositionReason
			} else {
				view.ActionNote = "Registre ou atualize as posições das aplicações para usar o valor atualizado no Dashboard."
			}
		case view.CandidateReason != "":
			view.ActionNote = view.CandidateReason
		case account.Coverage == services.InvestmentCoverageUnknown:
			view.ActionNote = "Confira os investimentos para usar o valor atualizado no Dashboard."
		case account.Coverage == services.InvestmentCoverageStale:
			view.ActionNote = "As evidências mudaram; revise e confira os investimentos novamente."
		case account.Coverage == services.InvestmentCoverageRevoked:
			view.ActionNote = "A conferência foi desfeita; confira novamente se os investimentos representam todos os recursos."
		case view.FallbackReason != "":
			view.ActionNote = view.FallbackReason
		default:
			view.ActionNote = "Valor atualizado dos investimentos indisponível para esta conta."
		}
		views = append(views, view)
	}
	return views, nil
}

// attachConfigAccountEvaluations adds the same compact evaluation read model
// used by Investments to the account list. The account editor still loads its
// full evaluation through HandleContasInlineForm.
func (h *ConfiguracoesHandler) attachConfigAccountEvaluations(ctx context.Context, data *ConfiguracoesData) {
	if h == nil || h.DB == nil || h.WorkspaceID == "" || !h.CanInvestmentsRead || !features.FromEnv().Investments {
		return
	}
	now := appTime(time.Now())
	evaluations, err := services.ReadWorkspaceInvestmentEvaluations(ctx, h.DB, h.WorkspaceID, now)
	if err != nil {
		return
	}
	views, err := buildInvestmentAccountEvaluationViews(ctx, h.DB, h.WorkspaceID, h.CSRFToken, "configuracoes", h.CanInvestmentsWrite, evaluations, now)
	if err != nil {
		return
	}
	byID := make(map[string]investmentAccountEvaluationView, len(views))
	for _, view := range views {
		byID[view.AccountID] = view
	}
	for _, rows := range [][]ConfigAccountRow{data.Contas, data.ContasArquivadas} {
		for i := range rows {
			if rows[i].Type != models.AccountTypeInvestment {
				continue
			}
			if view, ok := byID[rows[i].ID]; ok {
				rows[i].InvestmentEvaluation = &view
			}
		}
	}
}
