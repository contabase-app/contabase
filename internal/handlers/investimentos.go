package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/contabase-app/contabase/internal/civildate"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
	"github.com/google/uuid"
)

// InvestimentosHandler carries the per-request context of the investments
// surface. Reads use DB; mutations require the runtime's Immediate pool.
type InvestimentosHandler struct {
	DB          *sql.DB
	WriterDB    *sql.DB
	Templates   TemplateEngine
	CSRFToken   string
	CanWrite    bool
	WorkspaceID string
	UserID      string
	// cancellationPreview carries a native POST preview into the shared detail
	// renderer. Route binding copies the handler per request, so the pointer is
	// never shared between requests.
	cancellationPreview *investmentCancellationPreviewView
	// reversalPreview carries a native POST reversal preview the same way,
	// bound to the purchase the form targeted.
	reversalPreview    *investmentReversalPreviewView
	reversalPurchaseID string
	// recordCancellationPreview carries a native POST record-only cancellation
	// preview into the shared detail renderer, mirroring the funded flow.
	recordCancellationPreview *investmentRecordCancellationPreviewView
}

// mapInvestmentError converts domain errors into HTTP semantics. Validation
// and invalid-account errors carry constructed, user-actionable messages;
// every unmapped error (including a trigger RAISE escaping a validation
// race) fails closed as a generic internal error, never raw SQL.
func mapInvestmentError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, services.ErrInvestmentNotFound):
		http.NotFound(w, r)
	case errors.Is(err, services.ErrInvestmentInvalidStatus), errors.Is(err, services.ErrInvestmentConflict),
		errors.Is(err, services.ErrInvestmentCancellationPreview), errors.Is(err, services.ErrInvestmentReversalPreview),
		errors.Is(err, services.ErrInvestmentRecordCancellationPreview),
		errors.Is(err, services.ErrBalanceAdjustmentConflict), errors.Is(err, services.ErrBalanceOutOfRange):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, services.ErrInvestmentValidation), errors.Is(err, services.ErrInvestmentInvalidAccount),
		errors.Is(err, services.ErrInvestmentOperationDecisionMissing), errors.Is(err, services.ErrInvestmentCoverageNotReady):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, services.ErrInvestmentClosureChanged):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "requisição cancelada", http.StatusRequestTimeout)
	default:
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
	}
}

var investmentPrincipalPattern = regexp.MustCompile(`^(?:[0-9]+|[1-9][0-9]{0,2}(?:\.[0-9]{3})+)(?:,[0-9]{1,2})?$`)

// parseInvestmentAmount restricts the exact shared parser to the investment
// UI's Brazilian format. The optional currency prefix is visual only.
func parseInvestmentAmount(raw, label string, allowZero bool) (int64, error) {
	amount := strings.TrimSpace(raw)
	amount = strings.TrimSpace(strings.TrimPrefix(amount, "R$ "))
	if !investmentPrincipalPattern.MatchString(amount) {
		return 0, fmt.Errorf("%w: %s deve usar formato brasileiro, com até duas casas decimais (ex.: 300,00)", services.ErrInvestmentValidation, label)
	}
	cents, err := parseAccountBalance(amount)
	if err != nil || cents < 0 || (!allowZero && cents == 0) {
		return 0, fmt.Errorf("%w: %s fora do intervalo permitido", services.ErrInvestmentValidation, label)
	}
	return cents, nil
}

// Keep the established integer-cent HTTP contract for older callers. A visible
// reais field, even invalid or empty, always takes precedence over legacy cents.
func investmentOperationAmount(r *http.Request, reaisField, centsField, label string) (int64, error) {
	if _, present := r.PostForm[reaisField]; present {
		return parseInvestmentAmount(r.PostForm.Get(reaisField), label, true)
	}
	return strconv.ParseInt(strings.TrimSpace(r.PostForm.Get(centsField)), 10, 64)
}

var investmentTypeChoices = []string{
	"CDB", "LCI", "LCA", "Tesouro Selic", "Tesouro IPCA+", "Tesouro Prefixado", "Fundos", "Ações", "FIIs", "ETFs", "Outros",
}

func investmentCreateTypeChoice(kind, choice string) string {
	if slices.Contains(investmentTypeChoices, choice) || choice == "custom" {
		return choice
	}
	kind = strings.TrimSpace(kind)
	for _, option := range investmentTypeChoices {
		if strings.EqualFold(kind, option) {
			return option
		}
	}
	if canonical := services.InvestmentTypeLabel(kind); slices.Contains(investmentTypeChoices, canonical) {
		return canonical
	}
	if kind != "" {
		return "custom"
	}
	return ""
}

// parseInvestmentCreateForm builds the service input from the form. The
// workspace and the author come exclusively from the internal handler
// context: any workspace_id in the payload is ignored by design. The visible
// amount is in reais; parsing uses exact integers, without rounding.
func (h *InvestimentosHandler) parseInvestmentCreateForm(r *http.Request) (services.CreateInvestmentInput, error) {
	if err := r.ParseForm(); err != nil {
		return services.CreateInvestmentInput{}, fmt.Errorf("%w: formulário inválido", services.ErrInvestmentValidation)
	}
	principal, err := parseInvestmentAmount(r.PostForm.Get("principal_amount"), "valor aplicado", false)
	if err != nil {
		return services.CreateInvestmentInput{}, err
	}
	requestID := strings.TrimSpace(r.PostForm.Get("request_id"))
	if _, err := uuid.Parse(requestID); err != nil {
		return services.CreateInvestmentInput{}, fmt.Errorf("%w: formulário expirado ou inválido; reabra o cadastro", services.ErrInvestmentValidation)
	}
	kind := r.PostForm.Get("kind")
	if choice := r.PostForm.Get("kind_choice"); choice != "" && choice != "custom" {
		if !slices.Contains(investmentTypeChoices, choice) {
			return services.CreateInvestmentInput{}, fmt.Errorf("%w: selecione um tipo de investimento válido", services.ErrInvestmentValidation)
		}
		kind = choice
	}
	input := services.CreateInvestmentInput{
		WorkspaceID:     h.WorkspaceID,
		AccountID:       strings.TrimSpace(r.FormValue("account_id")),
		SourceAccountID: strings.TrimSpace(r.PostForm.Get("source_account_id")),
		CreatedBy:       h.UserID,
		RequestID:       requestID,
		Name:            r.FormValue("name"),
		Institution:     r.FormValue("institution"),
		Kind:            kind,
		PrincipalCents:  principal,
		TaxRegime:       strings.TrimSpace(r.FormValue("tax_regime")),
		AppliedDate:     strings.TrimSpace(r.FormValue("applied_date")),
		YieldNote:       r.FormValue("yield_note"),
	}
	if raw := strings.TrimSpace(r.FormValue("maturity_date")); raw != "" {
		input.MaturityDate = &raw
	}
	return input, nil
}

// parseInvestmentUpdateForm builds the update input from the form. Only the
// editable set is read; identity, account, principal, applied date, status
// and authorship cannot be expressed by the caller.
func (h *InvestimentosHandler) parseInvestmentUpdateForm(r *http.Request, investmentID string) (services.UpdateInvestmentInput, error) {
	if err := r.ParseForm(); err != nil {
		return services.UpdateInvestmentInput{}, fmt.Errorf("%w: formulário inválido", services.ErrInvestmentValidation)
	}
	kind := r.FormValue("kind")
	if choice := strings.TrimSpace(r.PostForm.Get("kind_choice")); choice != "" && choice != "custom" {
		if !slices.Contains(investmentTypeChoices, choice) {
			return services.UpdateInvestmentInput{}, fmt.Errorf("%w: selecione um tipo de investimento válido", services.ErrInvestmentValidation)
		}
		// Selecting the canonical option for a legacy case variant must not
		// rewrite the stored spelling. The raw kind is preserved when it already
		// corresponds to the chosen option; a genuinely different option still
		// reclassifies the lot.
		var current string
		if err := h.DB.QueryRowContext(r.Context(), `SELECT kind FROM investments WHERE workspace_id=? AND id=?`,
			h.WorkspaceID, investmentID).Scan(&current); err == nil && strings.EqualFold(current, choice) {
			kind = current
		} else {
			kind = choice
		}
	}
	input := services.UpdateInvestmentInput{
		WorkspaceID:  h.WorkspaceID,
		InvestmentID: investmentID,
		Name:         r.FormValue("name"),
		Institution:  r.FormValue("institution"),
		Kind:         kind,
		TaxRegime:    strings.TrimSpace(r.FormValue("tax_regime")),
		YieldNote:    r.FormValue("yield_note"),
	}
	if raw := strings.TrimSpace(r.FormValue("maturity_date")); raw != "" {
		input.MaturityDate = &raw
	}
	return input, nil
}

// applyInvestmentFundingMode translates the interface's explicit funding
// choice into the service contract, which stays the single source of truth:
// an empty SourceAccountID is the record-only representation. Mode "record"
// declares the money is already in the investment account, so any submitted
// origin is discarded and a transfer with source == destination is never
// built. Any other value (including legacy forms without the field) keeps the
// established semantics of the source field itself.
func applyInvestmentFundingMode(r *http.Request, sourceAccountID *string) {
	if r.PostForm.Get("funding_mode") == "record" {
		*sourceAccountID = ""
	}
}

// createInvestment parses the creation form and persists the lot.
func (h *InvestimentosHandler) createInvestment(r *http.Request) (models.Investment, error) {
	input, err := h.parseInvestmentCreateForm(r)
	if err != nil {
		return models.Investment{}, err
	}
	applyInvestmentFundingMode(r, &input.SourceAccountID)
	if r.PostForm.Get("funding_mode") == "transfer" && input.SourceAccountID == "" {
		return models.Investment{}, fmt.Errorf("%w: selecione a conta de origem", services.ErrInvestmentValidation)
	}
	return services.CreateInvestment(r.Context(), h.WriterDB, input)
}

// updateInvestment parses the edit form and applies it to an ATIVA lot.
func (h *InvestimentosHandler) updateInvestment(r *http.Request, investmentID string) error {
	input, err := h.parseInvestmentUpdateForm(r, investmentID)
	if err != nil {
		return err
	}
	input.UpdatedAt = time.Now().Unix()
	return services.UpdateInvestment(r.Context(), h.WriterDB, input)
}

// investmentDetail resolves the lot, its derived current value and its full
// valuation history for the read-only detail view.
func (h *InvestimentosHandler) investmentDetail(ctx context.Context, investmentID string) (services.InvestmentDetail, []models.InvestmentValuation, error) {
	detail, err := services.GetInvestmentPurchaseDetail(ctx, h.DB, h.WorkspaceID, investmentID)
	return detail, detail.Valuations, err
}

// listInvestments resolves a frozen listing view for the handler workspace.
func (h *InvestimentosHandler) listInvestments(ctx context.Context, filter services.InvestmentListFilter) ([]models.Investment, error) {
	return services.ListInvestments(ctx, h.DB, h.WorkspaceID, filter)
}

// Mutation errors are classified only on failure; a successful commit is never
// turned into a timeout merely because the request was cancelled afterwards.
func respondInvestmentWriteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case requestContextError(r.Context().Err()) || requestContextError(err):
		http.Error(w, "request timeout", http.StatusRequestTimeout)
	case sqliteContention(err):
		w.Header().Set("Retry-After", "1")
		http.Error(w, "serviço temporariamente indisponível", http.StatusServiceUnavailable)
	default:
		mapInvestmentError(w, r, err)
	}
}

func (h *InvestimentosHandler) HandleCriarInvestimento(w http.ResponseWriter, r *http.Request) {
	if h.WriterDB == nil {
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
		return
	}
	inv, err := h.createInvestment(r)
	if err != nil {
		if r.Header.Get("HX-Request") == "true" || h.Templates == nil ||
			(!errors.Is(err, services.ErrInvestmentValidation) && !errors.Is(err, services.ErrInvestmentInvalidAccount) && !errors.Is(err, services.ErrInvestmentConflict)) {
			respondInvestmentWriteError(w, r, err)
			return
		}
		form := investmentFormData{Action: "/investimentos", CSRFToken: h.CSRFToken,
			SourceAccountID: r.PostForm.Get("source_account_id"), FundingMode: r.PostForm.Get("funding_mode"), PrincipalInput: r.PostForm.Get("principal_amount"), RequestID: r.PostForm.Get("request_id"), Error: err.Error(),
			Investment: models.Investment{AccountID: r.PostForm.Get("account_id"), Name: r.PostForm.Get("name"),
				Institution: r.PostForm.Get("institution"), Kind: r.PostForm.Get("kind"), TaxRegime: r.PostForm.Get("tax_regime"),
				AppliedDate: r.PostForm.Get("applied_date"), YieldNote: r.PostForm.Get("yield_note")}}
		if maturity := r.PostForm.Get("maturity_date"); maturity != "" {
			form.Investment.MaturityDate = &maturity
		}
		status := http.StatusBadRequest
		if errors.Is(err, services.ErrInvestmentConflict) {
			status = http.StatusConflict
		}
		h.renderInvestimentos(w, r, &form, status)
		return
	}
	location := "/investimentos/" + inv.ID + "?created=1"
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", location)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func (h *InvestimentosHandler) HandleEditarInvestimento(w http.ResponseWriter, r *http.Request, id string) {
	if h.WriterDB == nil {
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
		return
	}
	if err := h.updateInvestment(r, id); err != nil {
		respondInvestmentWriteError(w, r, err)
		return
	}
	respondInvestmentSaved(w, r)
}

func (h *InvestimentosHandler) HandleValuation(w http.ResponseWriter, r *http.Request, investmentID string) {
	if h.WriterDB == nil {
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		mapInvestmentError(w, r, services.ErrInvestmentValidation)
		return
	}
	amount, err := investmentOperationAmount(r, "amount", "amount_cents", "valor da posição")
	if err != nil {
		mapInvestmentError(w, r, fmt.Errorf("%w: valor da posição deve usar formato brasileiro ou um inteiro de centavos", services.ErrInvestmentValidation))
		return
	}
	var decisions []services.InvestmentOperationDecisionInput
	for _, raw := range r.PostForm["decision"] {
		parts := strings.Split(raw, "|")
		if len(parts) != 3 {
			continue
		}
		decisions = append(decisions, services.InvestmentOperationDecisionInput{Kind: parts[0], ID: parts[1], Included: parts[2] == "true"})
	}
	_, err = services.UpsertInvestmentValuationWithClosure(r.Context(), h.WriterDB, services.UpsertInvestmentValuationInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: investmentID, ActingUserID: h.UserID,
		ValuationDate: r.PostForm.Get("valuation_date"), AmountCents: amount,
	}, decisions, r.PostForm.Get("request_id"), r.PostForm.Get("prior_operations_token"))
	if err != nil {
		var commitError *services.InvestmentValuationCommitError
		if errors.As(err, &commitError) {
			mapInvestmentError(w, r, commitError)
		} else {
			respondInvestmentWriteError(w, r, err)
		}
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/investimentos/"+investmentID+investmentDetailListQuery(r, ""), http.StatusSeeOther)
}

func (h *InvestimentosHandler) HandleInvestmentValuationSource(w http.ResponseWriter, r *http.Request, investmentID string) {
	if h.WriterDB == nil {
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		mapInvestmentError(w, r, services.ErrInvestmentValidation)
		return
	}
	if err := services.SetInvestmentAccountValuationSource(r.Context(), h.WriterDB, h.WorkspaceID, investmentID, h.UserID, r.PostForm.Get("source")); err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	if target := investmentAccountReturnTarget(r); target != "" {
		flash := "salva"
		if strings.EqualFold(strings.TrimSpace(r.PostForm.Get("source")), services.InvestmentValuationSourceFinancial) {
			flash = "financeira"
		}
		respondInvestmentAccountConfigSaved(w, r, target+"?avaliacao="+flash)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/investimentos/"+investmentID+"?fonte=1", http.StatusSeeOther)
}

// investmentAccountReturnTarget keeps the account-level configuration usable
// from both the account editor and the investments drawer without trusting an
// arbitrary redirect target.
func investmentAccountReturnTarget(r *http.Request) string {
	switch strings.TrimSpace(r.PostForm.Get("return_to")) {
	case "configuracoes":
		return "/configuracoes/contas"
	case "investimentos":
		return "/investimentos"
	default:
		return ""
	}
}

func respondInvestmentAccountConfigSaved(w http.ResponseWriter, r *http.Request, target string) bool {
	if target == "" {
		return false
	}
	if r.Header.Get("HX-Request") == "true" {
		if strings.HasPrefix(target, "/investimentos") {
			w.Header().Set("HX-Refresh", "true")
		} else {
			w.Header().Set("HX-Redirect", target)
		}
		w.WriteHeader(http.StatusOK)
		return true
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
	return true
}

func (h *InvestimentosHandler) HandleInvestmentCoverage(w http.ResponseWriter, r *http.Request, investmentID string) {
	if h.WriterDB == nil {
		http.Error(w, "erro interno ao processar investimento", http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		mapInvestmentError(w, r, services.ErrInvestmentValidation)
		return
	}
	var accountID string
	if err := h.DB.QueryRowContext(r.Context(), `SELECT account_id FROM investments WHERE workspace_id=? AND id=?`, h.WorkspaceID, investmentID).Scan(&accountID); err != nil {
		mapInvestmentError(w, r, services.ErrInvestmentNotFound)
		return
	}
	if r.PostForm.Get("confirm") != "1" {
		http.Error(w, "confirmação explícita obrigatória", http.StatusBadRequest)
		return
	}
	statement := "ALL_RESOURCES_REPRESENTED"
	if r.PostForm.Get("statement") == "REVOKED" {
		statement = "REVOKED"
	}
	if _, err := services.ConfirmAccountCoverage(r.Context(), h.WriterDB, h.WorkspaceID, accountID, h.UserID, r.PostForm.Get("request_id"), statement, r.PostForm.Get("coverage_token")); err != nil {
		if errors.Is(err, services.ErrInvestmentCoverageChanged) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		mapInvestmentError(w, r, err)
		return
	}
	if target := investmentAccountReturnTarget(r); target != "" {
		flash := "cobertura"
		if statement == "REVOKED" {
			flash = "revogada"
		}
		respondInvestmentAccountConfigSaved(w, r, target+"?avaliacao="+flash)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/investimentos/"+investmentID+"?cobertura=1", http.StatusSeeOther)
}

func (h *InvestimentosHandler) HandleRedeemInvestment(w http.ResponseWriter, r *http.Request, investmentID string) {
	if h.WriterDB == nil {
		mapInvestmentError(w, r, errors.New("investment writer unavailable"))
		return
	}
	if err := r.ParseForm(); err != nil {
		mapInvestmentError(w, r, services.ErrInvestmentValidation)
		return
	}
	amount, err := investmentOperationAmount(r, "final_amount", "final_amount_cents", "valor final")
	if err != nil {
		mapInvestmentError(w, r, fmt.Errorf("%w: valor final deve usar formato brasileiro ou um inteiro de centavos", services.ErrInvestmentValidation))
		return
	}
	err = services.RedeemInvestment(r.Context(), h.WriterDB, services.RedeemInvestmentInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: investmentID, ActingUserID: h.UserID,
		RedeemedDate: r.PostForm.Get("redeemed_date"), FinalAmountCents: amount,
	})
	if err != nil {
		respondInvestmentLifecycleError(w, r, err)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/investimentos/"+investmentID, http.StatusSeeOther)
}

func (h *InvestimentosHandler) HandleArchiveInvestment(w http.ResponseWriter, r *http.Request, investmentID string) {
	if h.WriterDB == nil {
		mapInvestmentError(w, r, errors.New("investment writer unavailable"))
		return
	}
	err := services.ArchiveInvestment(r.Context(), h.WriterDB, services.ArchiveInvestmentInput{
		WorkspaceID: h.WorkspaceID, InvestmentID: investmentID, ActingUserID: h.UserID,
	})
	if err != nil {
		respondInvestmentLifecycleError(w, r, err)
		return
	}
	respondInvestmentSaved(w, r)
}

func respondInvestmentLifecycleError(w http.ResponseWriter, r *http.Request, err error) {
	var commitError *services.InvestmentCommitError
	if errors.As(err, &commitError) {
		// Share the existing indeterminate-outcome protocol, never the
		// pre-commit retry response. I3b keeps its separate generic 500.
		respondTogglePagamentoIndeterminateOutcome(w, r)
		return
	}
	respondInvestmentWriteError(w, r, err)
}

func respondInvestmentSaved(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/investimentos", http.StatusSeeOther)
}

type investmentAccountOption struct {
	ID, Name string
	Archived bool
}

type investmentRow struct {
	models.Investment
	investmentApplicationView
	TypeLabel, ManualPosition, PositionDate, PositionDateISO string
	MaturityDateLabel, MaturityDateISO                       string
	AccountName                                              string
	AccountArchived, Cancelled, CanUpdate, CanRedeem         bool
}

type investmentOperationDecisionView struct {
	Kind, ID, Date, DateISO, RecordedDateISO, Amount, Label, Question string
	Included, Initial                                                 bool
}

func investmentDecisionQuestion(kind string) string {
	switch kind {
	case "PURCHASE":
		return "O valor informado já inclui este aporte?"
	case "WITHDRAWAL":
		return "O valor informado já inclui este resgate?"
	case "REVERSAL":
		return "O valor informado já inclui este estorno?"
	case "CANCELLATION":
		return "O valor informado já inclui este cancelamento?"
	default:
		return "O valor informado já inclui esta operação?"
	}
}

type investmentSourcePanelView struct {
	AccountID, AccountName, InvestmentID, Preference, SourceLabel, Coverage               string
	CoverageReason, CoverageDate, CoverageEffectiveDate, CoverageToken, CoverageStatement string
	CoverageRequestID, CSRFToken                                                          string
	CanWrite, CanConfirm, CanRevoke                                                       bool
}

type investmentPurchaseRow struct {
	models.InvestmentPurchase
	Date, Value, Maturity, TaxLabel string
	Closed                          bool
	RemainingPrincipal              string
	TransferID, SourceAccountName   string
	// Reversal display and action state (schema 80). A reversed purchase
	// stays in the history; only the active principal left the totals.
	ReversalDate, ReversalTime string
	ReversalCandidate          bool
	ReversalTransactionID      string
}

type investmentValuationRow struct {
	Date, DateISO, Value string
}

type investmentFormData struct {
	Investment                       models.Investment
	Accounts                         []investmentAccountOption
	SourceAccounts                   []investmentAccountOption
	SourceAccountID                  string
	FundingMode                      string
	IsEdit                           bool
	Action                           string
	CSRFToken                        string
	PrincipalInput, RequestID, Error string
	ListQuery                        string
	NoteReference, MinimumDate       string
	ValuationDecisions               []investmentOperationDecisionView
	ValuationRequestID               string
	ValuationDate                    string
	ValuationAmountInput             string
	OperationsToken                  string
	TypeChoices                      []string
	TypeChoice                       string
	TypeFieldID                      string
}

type investimentosPageData struct {
	AppShellAccess
	Title, UserName, UserInitials, ProfilePhotoURL, ActiveWorkspaceName string
	NotificationCount                                                   int
	IsBusiness                                                          bool
	Filter                                                              string
	CanWrite, CanRedeem                                                 bool
	ActiveFilterCount                                                   int
	AccountFilters                                                      []investmentAccountOption
	SelectedAccountID                                                   string
	ListQuery, BackURL                                                  string
	InvestmentAccountName                                               string
	InvestmentAccountArchived                                           bool
	ListFilters                                                         investmentListFilters
	Groups                                                              []investmentListGroup
	GroupShareLabel                                                     string
	GroupSummaryNote                                                    string
	Portfolio                                                           investmentPortfolioView
	AccountEvaluations                                                  []investmentAccountEvaluationView
	AccountPatrimonyCount                                               int
	AccountAttentionCount                                               int
	EvaluationFlash                                                     string
	Application                                                         investmentApplicationView
	Detail                                                              services.InvestmentDetail
	Principal, CurrentValue, DetailType                                 string
	PositionDateLabel, PositionDateISO                                  string
	AppliedDateLabel, MaturityDateISO                                   string
	Valuations                                                          []investmentValuationRow
	Purchases                                                           []investmentPurchaseRow
	MaturityLabel, MaturityDateLabel                                    string
	Form                                                                investmentFormData
	SourcePanel                                                         investmentSourcePanelView
	PurchaseForm                                                        investmentFormData
	WithdrawalForm                                                      investmentWithdrawalForm
	Withdrawals                                                         []investmentWithdrawalRow
	TotalWithdrawn                                                      string
	AdjustedVariationValue                                              string
	AdjustedVariationStart                                              string
	AdjustedVariationEnd                                                string
	Success                                                             string
	StatusCode                                                          int
	Funded                                                              bool
	Cancelled                                                           bool
	Cancellation                                                        investmentCancellationReceiptView
	CancellationRecord                                                  bool
	CancellationEligible                                                bool
	CancellationBlockers                                                []string
	CancellationNote                                                    string
	CancellationForm                                                    investmentCancellationFormView
	CancellationPreview                                                 *investmentCancellationPreviewView
	RecordCancellationEligible                                          bool
	RecordCancellationBlockers                                          []string
	RecordCancellationForm                                              investmentCancellationFormView
	RecordCancellationPreview                                           *investmentRecordCancellationPreviewView
	ReversalPreview                                                     *investmentReversalPreviewView
	ReversalPurchaseID                                                  string
}

// patrimonyBasisPoints rounds half away from zero, symmetric for gains and
// losses, using arbitrary precision for the intermediate product.
func patrimonyBasisPoints(nominal, principal int64) (int64, bool) {
	if principal <= 0 {
		return 0, false
	}
	value := new(big.Int).Mul(big.NewInt(nominal), big.NewInt(10000))
	half := new(big.Int).Quo(big.NewInt(principal), big.NewInt(2))
	if nominal >= 0 {
		value.Add(value, half)
	} else {
		value.Sub(value, half)
	}
	value.Quo(value, big.NewInt(principal))
	if !value.IsInt64() {
		return 0, false
	}
	return value.Int64(), true
}

func (h *InvestimentosHandler) investmentPageData() investimentosPageData {
	data := investimentosPageData{Title: "Investimentos", CanWrite: h.CanWrite}
	data.UserName, data.UserInitials = queryDashboardUser(h.DB, h.UserID)
	data.ProfilePhotoURL = queryUserProfilePhotoURL(h.DB, h.UserID)
	data.NotificationCount = queryDashboardNotificationCount(h.DB, h.UserID, h.WorkspaceID)
	data.IsBusiness = workspaceType(h.DB, h.WorkspaceID) == "business"
	data.AppShellAccess = QueryAppShellAccess(h.DB, h.WorkspaceID, h.UserID, data.IsBusiness)
	data.ActiveWorkspaceName = queryWorkspaceName(h.DB, h.WorkspaceID)
	return data
}

func (h *InvestimentosHandler) renderInvestmentPage(w http.ResponseWriter, r *http.Request, name string, data investimentosPageData) {
	var buf bytes.Buffer
	if err := h.Templates.ExecuteTemplate(&buf, name, data); err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.StatusCode != 0 {
		w.WriteHeader(data.StatusCode)
	}
	_, _ = buf.WriteTo(w)
}

func (h *InvestimentosHandler) HandleInvestimentos(w http.ResponseWriter, r *http.Request) {
	h.renderInvestimentos(w, r, nil, http.StatusOK)
}

func (h *InvestimentosHandler) renderInvestimentos(w http.ResponseWriter, r *http.Request, submitted *investmentFormData, status int) {
	label, filter := "ATIVAS", services.InvestmentListActive
	query := r.URL.Query()
	switch query.Get("status") {
	case "RESGATADAS":
		label, filter = "RESGATADAS", services.InvestmentListRedeemed
	case "ARQUIVADAS":
		label, filter = "ARQUIVADAS", services.InvestmentListArchived
	case "TODAS":
		label, filter = "TODAS", services.InvestmentListAll
	}
	ctx := r.Context()
	investments, err := h.listInvestments(ctx, filter)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	accounts, err := h.investmentAccounts(ctx)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	accountByID := make(map[string]investmentAccountOption, len(accounts))
	for _, account := range accounts {
		accountByID[account.ID] = account
	}
	selectedID := strings.TrimSpace(query.Get("conta"))
	if _, ok := accountByID[selectedID]; !ok {
		selectedID = ""
	}
	data := h.investmentPageData()
	data.EvaluationFlash = configEvaluationFlash(query.Get("avaliacao"))
	data.Filter = label
	data.AccountFilters = accounts
	data.SelectedAccountID = selectedID
	data.ListFilters = readInvestmentListFilters(query)
	data.ListQuery = data.ListFilters.Query(label, selectedID)
	data.ActiveFilterCount = data.ListFilters.ActiveCount(label, selectedID)

	now := appTime(time.Now())
	evaluations, err := services.ReadWorkspaceInvestmentEvaluations(ctx, h.DB, h.WorkspaceID, now)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data.Portfolio, err = portfolioView(evaluations)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data.AccountEvaluations, err = buildInvestmentAccountEvaluationViews(ctx, h.DB, h.WorkspaceID, h.CSRFToken, "investimentos", h.CanWrite, evaluations, now)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	for _, account := range data.AccountEvaluations {
		if account.Regularized {
			data.AccountPatrimonyCount++
		}
		if account.NeedsAttention {
			data.AccountAttentionCount++
		}
	}
	positions, err := h.latestInvestmentPositions(ctx, now)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	cancelled, err := h.cancelledInvestmentIDs(ctx)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	if filter == services.InvestmentListActive {
		investments = listedInvestmentsWithoutReceipt(investments, cancelled)
	}

	types := map[string]bool{}
	var display []investmentRow
	for _, inv := range investments {
		kind := services.InvestmentTypeLabel(inv.Kind)
		if kind != "" {
			types[kind] = true
		}
		if selectedID != "" && selectedID != inv.AccountID {
			continue
		}
		pos, evaluated := evaluations.Investments[inv.ID]
		row := investmentRow{
			Investment: inv, investmentApplicationView: applicationView(pos, evaluated),
			Cancelled: cancelled[inv.ID], TypeLabel: investmentTypeLabel(inv.Kind), AccountName: "Conta não disponível",
		}
		if account, ok := accountByID[inv.AccountID]; ok {
			row.AccountName, row.AccountArchived = account.Name, account.Archived
			row.CanUpdate = data.CanWrite && inv.Status == models.InvestmentStatusAtiva && inv.ArchivedAt == nil && !row.Cancelled
		}
		if !data.ListFilters.matches(row) {
			continue
		}
		if evaluated {
			if pos.PositionDate != "" {
				row.PositionDateISO = pos.PositionDate
				if !pos.Available || pos.ValueCents != pos.RegisteredCents {
					row.ManualPosition = formatCurrencyLabel(pos.RegisteredCents)
				}
			}
		} else if p, ok := positions[inv.ID]; ok {
			row.ManualPosition = formatCurrencyLabel(p.AmountCents)
			row.PositionDateISO = p.ValuationDate
		}
		if row.PositionDateISO != "" {
			row.PositionDate = investmentDateLabel(row.PositionDateISO)
		}
		if inv.MaturityDate != nil {
			row.MaturityDateLabel = investmentDateLabel(*inv.MaturityDate)
			row.MaturityDateISO = *inv.MaturityDate
		}
		if row.CanUpdate {
			// Reuse the same lot state as the detail form. Its write endpoint
			// still checks the state again at submission.
			detail, err := services.GetInvestmentPurchaseDetail(ctx, h.DB, h.WorkspaceID, row.ID)
			row.CanRedeem = err == nil && canOfferInvestmentWithdrawal(detail)
		}
		display = append(display, row)
	}
	if data.ListFilters.Kind != "" {
		types[data.ListFilters.Kind] = true
	}
	for kind := range types {
		data.ListFilters.Types = append(data.ListFilters.Types, kind)
	}
	slices.Sort(data.ListFilters.Types)
	data.Groups = groupInvestmentRows(display, data.ListFilters)
	filtered := strings.TrimSpace(query.Get("q")) != "" || selectedID != "" || data.ListFilters.Kind != "" || filter != services.InvestmentListActive
	visiblePatrimony := int64(0)
	for _, group := range data.Groups {
		if group.PatrimonyAvailable {
			visiblePatrimony += group.PatrimonyCents
		}
	}
	allConfirmed := data.Portfolio.Patrimony != "Indisponível" && data.Portfolio.KnownValue == ""
	shareDenominator := visiblePatrimony
	data.GroupShareLabel = "Participação no total exibido"
	data.GroupSummaryNote = "Subtotais e participações consideram apenas as aplicações exibidas."
	if !filtered && allConfirmed && data.Portfolio.PatrimonyCents > 0 {
		shareDenominator = data.Portfolio.PatrimonyCents
		data.GroupShareLabel = "Participação na carteira"
		data.GroupSummaryNote = "Subtotais representam a carteira ativa inteira."
	}
	applyInvestmentGroupShares(data.Groups, shareDenominator)
	data.Form = investmentFormData{Action: "/investimentos", CSRFToken: h.CSRFToken, RequestID: uuid.NewString()}
	if submitted != nil {
		data.Form = *submitted
	}
	data.Form.TypeChoices = investmentTypeChoices
	data.Form.TypeChoice = investmentCreateTypeChoice(data.Form.Investment.Kind, r.PostForm.Get("kind_choice"))
	data.Form.TypeFieldID = "investment-kind"
	data.StatusCode = status
	for _, account := range accounts {
		if !account.Archived {
			data.Form.Accounts = append(data.Form.Accounts, account)
		}
	}
	data.Form.SourceAccounts, err = h.investmentSourceAccounts(r.Context())
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	h.renderInvestmentPage(w, r, "investimentos-page", data)
}

func canOfferInvestmentWithdrawal(detail services.InvestmentDetail) bool {
	return detail.Investment.Status == models.InvestmentStatusAtiva && detail.Investment.ArchivedAt == nil &&
		len(detail.PurchaseTransfers) == 0 && detail.MaintainedPurchaseCount > 0
}

func (h *InvestimentosHandler) HandleDetalheInvestimento(w http.ResponseWriter, r *http.Request, id string) {
	h.renderInvestmentDetail(w, r, id, nil, http.StatusOK)
}

func (h *InvestimentosHandler) renderInvestmentDetail(w http.ResponseWriter, r *http.Request, id string, submitted *investmentFormData, status int, withdrawalSubmitted ...*investmentWithdrawalForm) {
	detail, valuations, err := h.investmentDetail(r.Context(), id)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data := h.investmentPageData()
	data.Detail = detail
	account, accountFound, err := h.investmentAccount(r.Context(), detail.Investment.AccountID)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data.InvestmentAccountName = "Conta não disponível"
	if accountFound {
		data.InvestmentAccountName = account.Name
		data.InvestmentAccountArchived = account.Archived
	}
	// Cancellation state must exist before the active/patrimony summary is
	// built; the receipt projection is the only authority for CANCELADA.
	if err := h.applyCancellationState(r.Context(), id, &data); err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	evaluations, err := services.ReadWorkspaceInvestmentEvaluations(r.Context(), h.DB, h.WorkspaceID, appTime(time.Now()))
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	if valuation, ok := evaluations.ByAccount[detail.Investment.AccountID]; ok {
		candidate, candidateErr := services.CandidateAccountCoverage(r.Context(), h.DB, h.WorkspaceID, detail.Investment.AccountID, appTime(time.Now()))
		if candidateErr != nil {
			candidate = services.AccountCoverage{Status: services.InvestmentCoverageUnknown, Reason: "Não foi possível calcular a conferência agora."}
		}
		data.SourcePanel = investmentSourcePanelView{
			AccountID: detail.Investment.AccountID, AccountName: account.Name, InvestmentID: id,
			Preference: valuation.PreferredSource, SourceLabel: valuation.SourceLabel,
			Coverage: valuation.Coverage, CoverageReason: investmentCoverageReason(valuation.CoverageReason),
			CoverageToken: candidate.Token, CoverageEffectiveDate: valuation.CoverageEffectiveDate,
			CoverageRequestID: uuid.NewString(), CSRFToken: h.CSRFToken,
			CanWrite:   data.CanWrite,
			CanConfirm: data.CanWrite && candidate.Status == services.InvestmentCoverageIntegral && valuation.Coverage != services.InvestmentCoverageIntegral && len(valuation.CoverageIssues) == 0,
			CanRevoke:  data.CanWrite && valuation.Coverage == services.InvestmentCoverageIntegral,
		}
		if !data.SourcePanel.CanConfirm && candidate.Reason != "" {
			data.SourcePanel.CoverageReason = investmentCoverageReason(candidate.Reason)
		}
		if valuation.CoverageEffectiveDate != "" {
			data.SourcePanel.CoverageDate = investmentDateLabel(valuation.CoverageEffectiveDate)
		}
	}
	position, evaluated := evaluations.Investments[id]
	data.Application = applicationView(position, evaluated && !data.Cancelled)
	data.DetailType = investmentTypeLabel(detail.Investment.Kind)
	if !data.Cancelled && detail.Investment.Status == models.InvestmentStatusResgatada && detail.DifferenceAvailable && len(detail.Withdrawals) == 0 {
		data.Application.Variation, _, data.Application.VariationTone = investmentVariationLabel(detail.YieldCents, 0)
		data.Application.VariationComparable = true
	}
	data.ListQuery = investmentDetailListQuery(r, detail.Investment.AccountID)
	data.BackURL = "/investimentos" + data.ListQuery
	if data.Cancelled && r.URL.Query().Get("cancelada") == "1" {
		if data.CancellationRecord {
			data.Success = "Cancelamento do registro confirmado. Nenhuma movimentação financeira foi realizada e o recibo está registrado abaixo."
		} else {
			data.Success = "Cancelamento confirmado. O recibo e a transferência compensatória estão registrados abaixo."
		}
	}
	data.CancellationPreview = h.cancellationPreview
	data.RecordCancellationPreview = h.recordCancellationPreview
	data.ReversalPreview, data.ReversalPurchaseID = h.reversalPreview, h.reversalPurchaseID
	if r.URL.Query().Get("created") == "1" {
		data.Success = "Investimento cadastrado com sucesso."
	}
	if r.URL.Query().Get("purchased") == "1" {
		data.Success = "Aporte registrado com sucesso."
	}
	if r.URL.Query().Get("estornada") == "1" {
		data.Success = "Estorno de compra confirmado. A compra permanece no histórico com status Estornada e o recibo está registrado."
	}
	if mode := r.URL.Query().Get("withdrawn"); mode == services.InvestmentWithdrawalPartial {
		data.Success = "Resgate parcial registrado"
	} else if mode == services.InvestmentWithdrawalTotal {
		data.Success = "Resgate total registrado"
	}
	data.TotalWithdrawn = formatCurrencyLabel(detail.TotalWithdrawnCents)
	if variation := detail.AdjustedVariation; variation.Available {
		data.AdjustedVariationValue = formatCurrencyLabel(variation.DeltaCents)
		if variation.DeltaCents > 0 {
			data.AdjustedVariationValue = "+ " + data.AdjustedVariationValue
		} else if variation.DeltaCents < 0 {
			data.AdjustedVariationValue = "- " + strings.TrimPrefix(data.AdjustedVariationValue, "-")
		}
		data.AdjustedVariationStart = investmentDateLabel(variation.PreviousDate)
		data.AdjustedVariationEnd = investmentDateLabel(variation.CurrentDate)
	}
	data.WithdrawalForm = investmentWithdrawalForm{InvestmentID: id, CSRFToken: h.CSRFToken, RequestID: uuid.NewString(), Date: civildate.CivilDateToday(appTimeLocation()).String(), Mode: services.InvestmentWithdrawalPartial}
	if len(withdrawalSubmitted) > 0 && withdrawalSubmitted[0] != nil {
		data.WithdrawalForm = *withdrawalSubmitted[0]
	}
	submittedOptions := data.WithdrawalForm.Options
	data.WithdrawalForm.Options = nil
	labels := make(map[string]string)
	data.StatusCode = status
	data.Principal = formatCurrencyLabel(detail.TotalPurchasesCents)
	data.CurrentValue = formatCurrencyLabel(detail.CurrentCents)
	data.AppliedDateLabel = investmentDateLabel(detail.Investment.AppliedDate)
	data.MaturityLabel, err = investmentMaturityLabel(detail.Investment, civildate.CivilDateToday(appTimeLocation()))
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	if detail.Investment.MaturityDate != nil {
		data.MaturityDateLabel = investmentDateLabel(*detail.Investment.MaturityDate)
		data.MaturityDateISO = *detail.Investment.MaturityDate
	}
	if detail.PositionDate != "" {
		date, err := time.Parse("2006-01-02", detail.PositionDate)
		if err != nil {
			mapInvestmentError(w, r, err)
			return
		}
		data.PositionDateLabel = date.Format("02/01/2006")
		data.PositionDateISO = detail.PositionDate
	}
	if evaluated {
		data.Principal = data.Application.Capital
		data.PositionDateISO = position.PositionDate
		data.PositionDateLabel = investmentDateLabel(position.PositionDate)
		data.CurrentValue = formatCurrencyLabel(position.RegisteredCents)
	}
	if data.PositionDateISO == "" {
		data.CurrentValue = "Sem valor registrado"
	}
	for _, v := range valuations {
		data.Valuations = append(data.Valuations, investmentValuationRow{Date: investmentDateLabel(v.ValuationDate), DateISO: v.ValuationDate, Value: formatCurrencyLabel(v.AmountCents)})
	}
	data.Form = investmentFormData{
		Investment: detail.Investment, IsEdit: true, Action: "/investimentos/" + id + "/editar",
		CSRFToken: h.CSRFToken, ValuationRequestID: uuid.NewString(), ListQuery: data.ListQuery,
		TypeChoices: investmentTypeChoices,
		TypeChoice:  investmentCreateTypeChoice(detail.Investment.Kind, r.PostForm.Get("kind_choice")),
		TypeFieldID: "investment-kind",
	}
	// A legacy position that still needs a same-day decision opens the existing
	// position form prefilled with its original date and value: the user only
	// confirms the operation decisions instead of retyping the observation.
	if evaluated && !position.Available && position.PositionDate != "" {
		data.Form.ValuationDate = position.PositionDate
		data.Form.ValuationAmountInput = formatCurrencyLabel(position.RegisteredCents)
	}
	decisions, err := services.ListInvestmentOperationsForDecision(r.Context(), h.DB, h.WorkspaceID, id, appTime(time.Now()))
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	for _, decision := range decisions {
		label := strings.Replace(decision.Label, "Compra de ", "Aporte de ", 1)
		label = strings.Replace(label, "Retirada de ", "Resgate de ", 1)
		data.Form.ValuationDecisions = append(data.Form.ValuationDecisions, investmentOperationDecisionView{
			Kind: decision.Kind, ID: decision.ID, Date: investmentDateLabel(decision.EconomicDate),
			DateISO: decision.EconomicDate, RecordedDateISO: decision.RecordedDate,
			Amount: formatCurrencyLabel(decision.AmountCents), Label: label, Included: decision.Included,
			Question: investmentDecisionQuestion(decision.Kind), Initial: decision.Initial,
		})
	}
	data.Form.OperationsToken, err = services.OperationsTokenForDecision(r.Context(), h.DB, h.WorkspaceID, id, appTime(time.Now()))
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data.PurchaseForm = investmentFormData{Investment: detail.Investment, Action: "/investimentos/" + id + "/compras", CSRFToken: h.CSRFToken, RequestID: uuid.NewString(), MinimumDate: detail.Investment.AppliedDate, TypeChoices: investmentTypeChoices, TypeChoice: investmentCreateTypeChoice(detail.Investment.Kind, ""), TypeFieldID: "purchase-kind"}
	data.PurchaseForm.Investment.AppliedDate = civildate.CivilDateToday(appTimeLocation()).String()
	if data.PurchaseForm.Investment.AppliedDate < detail.Investment.AppliedDate {
		data.PurchaseForm.Investment.AppliedDate = detail.Investment.AppliedDate
	}
	if submitted != nil {
		data.PurchaseForm = *submitted
	}
	data.PurchaseForm.Action += data.ListQuery
	data.PurchaseForm.MinimumDate = detail.Investment.AppliedDate
	data.PurchaseForm.SourceAccounts, err = h.investmentSourceAccounts(r.Context())
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	data.Funded = len(detail.PurchaseTransfers) > 0
	data.CanRedeem = data.CanWrite && !data.Cancelled && canOfferInvestmentWithdrawal(detail)

	reversals, err := services.GetInvestmentPurchaseReversals(r.Context(), h.DB, h.WorkspaceID, id)
	if err != nil {
		mapInvestmentError(w, r, err)
		return
	}
	for purchaseIndex, purchase := range detail.Purchases {
		row := investmentPurchaseRow{InvestmentPurchase: purchase, Date: investmentDateLabel(purchase.PurchaseDate), Value: formatCurrencyLabel(purchase.PrincipalCents)}
		if receipt, ok := detail.PurchaseTransfers[purchase.ID]; ok {
			row.TransferID = receipt.TransactionID
			row.SourceAccountName = receipt.SourceAccountName
		}
		if purchase.MaturityDate != nil {
			row.Maturity = investmentDateLabel(*purchase.MaturityDate)
		}
		if purchase.TaxRegime != nil {
			switch *purchase.TaxRegime {
			case models.InvestmentTaxRegimeIRRegressivo:
				row.TaxLabel = "IR regressivo"
			case models.InvestmentTaxRegimeIsentoPF:
				row.TaxLabel = "Isento para pessoa física"
			case models.InvestmentTaxRegimeManual:
				row.TaxLabel = "Manual"
			}
		}
		state := detail.PurchaseStates[purchase.ID]
		row.Closed = state.Closed
		row.RemainingPrincipal = "Desconhecido"
		if !state.PrincipalUnknown {
			row.RemainingPrincipal = formatCurrencyLabel(purchase.PrincipalCents - state.KnownPrincipalWithdrawn)
		}
		if reversal, reversed := reversals[purchase.ID]; reversed {
			row.ReversalDate = investmentDateLabel(reversal.EconomicDate)
			row.ReversalTransactionID = reversal.CompensationTransactionID
		}
		// The per-purchase reversal action follows the same lifecycle rules as
		// the other operations; the preview service stays the only eligibility
		// authority and explains any remaining blocker in the drawer.
		row.ReversalCandidate = detail.Investment.Status == models.InvestmentStatusAtiva && detail.Investment.ArchivedAt == nil &&
			!data.Cancelled && !purchase.IsInitial && !purchase.Reversed && !state.Closed
		label := "Aplicação " + strconv.Itoa(purchaseIndex+1) + " · " + row.Date + " · " + row.Value
		if purchase.NoteReference != "" {
			label += " · " + purchase.NoteReference
		}
		labels[purchase.ID] = label
		if !state.Closed && !purchase.Reversed {
			option := investmentWithdrawalOption{ID: purchase.ID, Label: label, Selected: detail.MaintainedPurchaseCount == 1 && len(withdrawalSubmitted) == 0}
			for _, previous := range submittedOptions {
				if previous.ID == purchase.ID {
					option.Selected, option.Received, option.Principal = previous.Selected, previous.Received, previous.Principal
				}
			}
			data.WithdrawalForm.Options = append(data.WithdrawalForm.Options, option)
		}
		data.Purchases = append(data.Purchases, row)
	}
	for _, withdrawal := range detail.Withdrawals {
		row := investmentWithdrawalRow{Date: investmentDateLabel(withdrawal.WithdrawalDate), DateISO: withdrawal.WithdrawalDate, Mode: "Parcial", Received: formatCurrencyLabel(withdrawal.ReceivedCents), Note: withdrawal.Note}
		if withdrawal.Mode == services.InvestmentWithdrawalTotal {
			row.Mode = "Total"
		}
		for _, a := range withdrawal.Allocations {
			allocation := investmentWithdrawalAllocationRow{Purchase: labels[a.PurchaseID], Received: formatCurrencyLabel(a.ReceivedCents), Principal: "Desconhecido", Closed: a.ClosesPurchase}
			if a.PrincipalCents != nil {
				allocation.Principal = formatCurrencyLabel(*a.PrincipalCents)
			}
			row.Allocations = append(row.Allocations, allocation)
		}
		data.Withdrawals = append(data.Withdrawals, row)
	}
	h.renderInvestmentPage(w, r, "investimento-detalhe-page", data)
}

// cancelledInvestmentIDs derives the visual CANCELADA state from the durable
// receipts only, funded (schema 79) and record-only (schema 81) alike.
// investments.status is never rewritten by either cancellation.
func (h *InvestimentosHandler) cancelledInvestmentIDs(ctx context.Context) (map[string]bool, error) {
	cancelled := make(map[string]bool)
	rows, err := h.DB.QueryContext(ctx, `SELECT investment_id FROM investment_cancellations WHERE workspace_id=?`, h.WorkspaceID)
	if err != nil {
		if !services.IsMissingInvestmentCancellationsTable(err) {
			return nil, err
		}
	} else {
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			cancelled[id] = true
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}
	recordRows, err := h.DB.QueryContext(ctx, `SELECT investment_id FROM investment_record_cancellations WHERE workspace_id=?`, h.WorkspaceID)
	if err != nil {
		if !services.IsMissingInvestmentRecordCancellationsTable(err) {
			return nil, err
		}
		return cancelled, nil
	}
	defer recordRows.Close()
	for recordRows.Next() {
		var id string
		if err := recordRows.Scan(&id); err != nil {
			return nil, err
		}
		cancelled[id] = true
	}
	return cancelled, recordRows.Err()
}

func listedInvestmentsWithoutReceipt(investments []models.Investment, cancelled map[string]bool) []models.Investment {
	if len(cancelled) == 0 {
		return investments
	}
	filtered := make([]models.Investment, 0, len(investments))
	for _, inv := range investments {
		if !cancelled[inv.ID] {
			filtered = append(filtered, inv)
		}
	}
	return filtered
}

// investmentAccounts loads every investment account of the authenticated
// workspace once. The listing uses the same slice for the filter options, the
// row names and the create form, so archived accounts linked to old
// applications stay visible without per-row queries.
func (h *InvestimentosHandler) investmentAccounts(ctx context.Context) ([]investmentAccountOption, error) {
	rows, err := h.DB.QueryContext(ctx, `SELECT id,name,archived_at FROM accounts
		WHERE workspace_id=? AND type='INVESTMENT' ORDER BY name,id`, h.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []investmentAccountOption
	for rows.Next() {
		var account investmentAccountOption
		var archived sql.NullInt64
		if err := rows.Scan(&account.ID, &account.Name, &archived); err != nil {
			return nil, err
		}
		account.Archived = archived.Valid
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

func (h *InvestimentosHandler) investmentAccount(ctx context.Context, id string) (investmentAccountOption, bool, error) {
	var account investmentAccountOption
	var archived sql.NullInt64
	err := h.DB.QueryRowContext(ctx, `SELECT id,name,archived_at FROM accounts
		WHERE workspace_id=? AND id=? AND type='INVESTMENT'`, h.WorkspaceID, id).
		Scan(&account.ID, &account.Name, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return investmentAccountOption{}, false, nil
	}
	if err != nil {
		return investmentAccountOption{}, false, err
	}
	account.Archived = archived.Valid
	return account, true, nil
}

func investmentDetailListQuery(r *http.Request, accountID string) string {
	status := r.URL.Query().Get("status")
	switch status {
	case "RESGATADAS", "ARQUIVADAS", "TODAS":
	default:
		status = ""
	}
	account := strings.TrimSpace(r.URL.Query().Get("conta"))
	if accountID != "" && account != accountID {
		account = ""
	}
	return readInvestmentListFilters(r.URL.Query()).Query(status, account)
}

func (h *InvestimentosHandler) latestInvestmentPositions(ctx context.Context, asOf time.Time) (map[string]models.InvestmentValuation, error) {
	today := civildate.CivilDateAt(asOf, appTimeLocation()).String()
	rows, err := h.DB.QueryContext(ctx, `SELECT v.investment_id, v.valuation_date, v.amount_cents
		FROM investment_valuations v
		WHERE v.workspace_id = ? AND v.valuation_date <= ? AND v.valuation_date = (
			SELECT MAX(latest.valuation_date) FROM investment_valuations latest
			WHERE latest.workspace_id = ? AND latest.investment_id = v.investment_id AND latest.valuation_date <= ?
		)`, h.WorkspaceID, today, h.WorkspaceID, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	positions := make(map[string]models.InvestmentValuation)
	for rows.Next() {
		var position models.InvestmentValuation
		if err := rows.Scan(&position.InvestmentID, &position.ValuationDate, &position.AmountCents); err != nil {
			return nil, err
		}
		positions[position.InvestmentID] = position
	}
	return positions, rows.Err()
}

func investmentMaturityLabel(inv models.Investment, today civildate.CivilDate) (string, error) {
	if inv.Status == models.InvestmentStatusResgatada || inv.ArchivedAt != nil {
		return "Encerrada", nil
	}
	if inv.MaturityDate == nil {
		return "Sem data de vencimento", nil
	}
	maturity, err := civildate.ParseCivilDateInput(*inv.MaturityDate)
	if err != nil {
		return "", err
	}
	days := civildate.CivilDateDaysBetween(today, maturity)
	switch {
	case days < 0:
		return "Vencida", nil
	case days == 0:
		return "Vencendo nos próximos 30 dias · Vence hoje", nil
	case days <= 30:
		return "Vencendo nos próximos 30 dias", nil
	default:
		return "Sem vencimento próximo", nil
	}
}

func investmentDateLabel(date string) string {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return parsed.Format("02/01/2006")
}

func formatInvestmentBasisPoints(basisPoints int64) string {
	sign := ""
	magnitude := uint64(basisPoints)
	if basisPoints < 0 {
		sign = "-"
		magnitude = uint64(-(basisPoints + 1)) + 1
	} else if basisPoints > 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s%d,%02d%%", sign, magnitude/100, magnitude%100)
}

func (h *InvestimentosHandler) investmentSourceAccounts(ctx context.Context) ([]investmentAccountOption, error) {
	rows, err := h.DB.QueryContext(ctx, `SELECT id,name FROM accounts WHERE workspace_id=? AND type IN ('CHECKING','SAVINGS','WALLET') AND archived_at IS NULL ORDER BY name,id`, h.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []investmentAccountOption
	for rows.Next() {
		var a investmentAccountOption
		if err := rows.Scan(&a.ID, &a.Name); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}
