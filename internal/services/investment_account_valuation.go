package services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/contabase-app/contabase/internal/civildate"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/google/uuid"
)

// B11-B patrimony integration. This file is the single domain authority for the
// account source preference, the coverage envelope/token, the append-only
// valuation closure and the derived adjusted position. It never writes the
// financial ledger and never changes accounts.current_balance.
const (
	InvestmentValuationSourceFinancial = "FINANCIAL"
	InvestmentValuationSourcePatrimony = "PATRIMONY"

	InvestmentCoverageIntegral    = "INTEGRAL"
	InvestmentCoveragePartial     = "PARTIAL"
	InvestmentCoverageUnknown     = "UNKNOWN"
	InvestmentCoverageRevoked     = "REVOKED"
	InvestmentCoverageStale       = "STALE"
	InvestmentPositionRegistered  = "REGISTERED"
	InvestmentPositionAdjusted    = "ADJUSTED"
	InvestmentPositionEstimated   = "ESTIMATED"
	InvestmentPositionUnavailable = "UNAVAILABLE"
)

var (
	ErrInvestmentCoverageNotReady = errors.New("os investimentos ainda não podem ser conferidos")
	ErrInvestmentCoverageChanged  = errors.New("as evidências da conferência mudaram; revise e confirme novamente")
	ErrInvestmentClosureRequired  = errors.New("o valor possui operações no mesmo dia ou retroativas que exigem decisão explícita")
	ErrInvestmentClosureChanged   = errors.New("as operações mudaram desde o carregamento; recarregue e confirme novamente")
)

// InvestmentOperationDecisionInput is the caller's explicit decision about one
// operation represented (or not) by a manual position.
type InvestmentOperationDecisionInput struct {
	Kind     string
	ID       string
	Included bool
}

// AccountValuation is the single effective display evaluation of one account.
// CoverageIssue is the stable, UI-facing form of a coverage break. It carries
// the application when the evidence links one, so the review surface can open
// the exact historical record instead of a generic active list.
type CoverageIssue struct {
	Kind         string
	ID           string
	InvestmentID string
	PurchaseID   string
	WithdrawalID string
	Reason       string
}

type AccountValuation struct {
	AccountID             string
	WorkspaceID           string
	AccountName           string
	AccountType           string
	PreferredSource       string
	EffectiveSource       string
	Coverage              string
	CoverageReason        string
	CoverageIssues        []CoverageIssue
	FinancialCents        int64
	PatrimonyCents        int64
	PrincipalCents        int64
	ValuationCents        int64
	ValueCents            int64
	PositionDate          string
	PositionStatus        string
	PositionReason        string
	SourceLabel           string
	FallbackReason        string
	HasInvestments        bool
	ActiveInvestments     int
	PatrimonyAvailable    bool
	CoverageToken         string
	CoverageConfirmedAt   int64
	CoverageEffectiveDate string
	AsOf                  string
}

// WorkspaceDisplayPositions is the batch result used by the Dashboard so the
// total, composition and account lines share exactly one evaluation per account.
type WorkspaceDisplayPositions struct {
	Accounts     []AccountValuation
	ByAccount    map[string]AccountValuation
	TotalCents   int64
	HasPatrimony bool
	Available    bool
}

// InvestmentPositionEvaluation is the per-application derived position.
type InvestmentPositionEvaluation struct {
	InvestmentID    string
	InvestmentName  string
	Kind            string
	HasWithdrawals  bool
	Status          string
	Reason          string
	PositionDate    string
	RegisteredCents int64
	AdjustedCents   int64
	EstimatedCents  int64
	PrincipalCents  int64
	ValueCents      int64
	Available       bool
	UsesEstimate    bool
	CoverageNotes   []string
}

type investmentOperation struct {
	Kind             string
	ID               string
	EconomicDate     string
	AmountCents      int64
	StateVersion     string
	PatrimonyCents   *int64
	PrincipalCents   *int64
	PrincipalUnknown bool
	WithdrawalMode   string
	CreatedAt        int64
	Initial          bool
}

type investmentOperationDecision struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	EconomicDate string `json:"economic_date"`
	AmountCents  int64  `json:"amount_cents"`
	StateVersion string `json:"state_version"`
	Included     bool   `json:"included"`
	Decided      bool   `json:"decided"`
	Evidence     string `json:"evidence"`
}

type valuationClosureEvidence struct {
	Version              int                           `json:"version"`
	WorkspaceID          string                        `json:"workspace_id"`
	InvestmentID         string                        `json:"investment_id"`
	ValuationID          string                        `json:"valuation_id"`
	ValuationDate        string                        `json:"valuation_date"`
	PositionAmountCents  int64                         `json:"position_amount_cents"`
	PriorOperationsToken string                        `json:"prior_operations_token"`
	Operations           []investmentOperationDecision `json:"operations"`
}

type operationFingerprintRow struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	EconomicDate string `json:"economic_date"`
	AmountCents  int64  `json:"amount_cents"`
	StateVersion string `json:"state_version"`
	Included     bool   `json:"included"`
	Decided      bool   `json:"decided"`
}

type valuationClosureFingerprint struct {
	Version              int                       `json:"version"`
	WorkspaceID          string                    `json:"workspace_id"`
	InvestmentID         string                    `json:"investment_id"`
	ValuationID          string                    `json:"valuation_id"`
	ValuationDate        string                    `json:"valuation_date"`
	PositionAmountCents  int64                     `json:"position_amount_cents"`
	PriorOperationsToken string                    `json:"prior_operations_token"`
	Operations           []operationFingerprintRow `json:"operations"`
}

func closureFingerprint(evidence valuationClosureEvidence) (string, error) {
	rows := make([]operationFingerprintRow, 0, len(evidence.Operations))
	for _, decision := range evidence.Operations {
		rows = append(rows, operationFingerprintRow{
			Kind: decision.Kind, ID: decision.ID, EconomicDate: decision.EconomicDate,
			AmountCents: decision.AmountCents, StateVersion: decision.StateVersion,
			Included: decision.Included, Decided: decision.Decided,
		})
	}
	return sha256Hex(valuationClosureFingerprint{
		Version: evidence.Version, WorkspaceID: evidence.WorkspaceID, InvestmentID: evidence.InvestmentID,
		ValuationID: evidence.ValuationID, ValuationDate: evidence.ValuationDate,
		PositionAmountCents: evidence.PositionAmountCents, PriorOperationsToken: evidence.PriorOperationsToken,
		Operations: rows,
	})
}

type coverageBaseApplication struct {
	InvestmentID          string   `json:"investment_id"`
	PurchaseIDs           []string `json:"purchase_ids"`
	InitialPrincipalCents int64    `json:"initial_principal_cents"`
	AppliedDate           string   `json:"applied_date"`
}

type coverageEvent struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	EconomicDate string `json:"economic_date"`
	AmountCents  int64  `json:"amount_cents"`
	Direction    string `json:"direction"`
	Status       string `json:"status"`
	Source       string `json:"source"`
	CreatedAt    int64  `json:"created_at"`
}

type coverageBreak struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	EconomicDate string `json:"economic_date"`
	Reason       string `json:"reason"`
}

type coverageMissingLink struct {
	Kind         string `json:"kind"`
	InvestmentID string `json:"investment_id"`
	PurchaseID   string `json:"purchase_id,omitempty"`
	WithdrawalID string `json:"withdrawal_id,omitempty"`
	ExpectedID   string `json:"expected_id"`
	Reason       string `json:"reason"`
}

type coverageEvidence struct {
	Version             int                       `json:"version"`
	WorkspaceID         string                    `json:"workspace_id"`
	AccountID           string                    `json:"account_id"`
	EffectiveDate       string                    `json:"effective_date"`
	InitialBalanceCents int64                     `json:"initial_balance_cents"`
	BaseApplications    []coverageBaseApplication `json:"base_applications"`
	ResidualEvents      []coverageEvent           `json:"residual_events"`
	Breaks              []coverageBreak           `json:"breaks"`
	MissingLinks        []coverageMissingLink     `json:"missing_links"`
}

// AppLocation is the financial timezone used by services for civil cutoffs.
// It mirrors the handler contract (CONTABASE_TIMEZONE, then TZ) and never falls
// back to time.Local silently unless the default zone is unavailable.
func AppLocation() *time.Location {
	for _, key := range []string{"CONTABASE_TIMEZONE", "TZ"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			if loc, err := time.LoadLocation(value); err == nil {
				return loc
			}
		}
	}
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return time.UTC
	}
	return loc
}

func civilToday() string {
	return civildate.CivilDateToday(AppLocation()).String()
}

// validatePositionNotFuture is shared by every position-writing path. Legacy
// future rows are preserved and ignored by cutoff reads; new rows are refused.
func validatePositionNotFuture(date civildate.CivilDate, label string) error {
	today, err := civildate.ParseCivilDateInput(civilToday())
	if err != nil {
		return err
	}
	if civildate.CivilDateDaysBetween(today, date) > 0 {
		return fmt.Errorf("%w: %s não pode ser futura", ErrInvestmentValidation, label)
	}
	return nil
}

func endOfDayUnix(date string) (int64, error) {
	parsed, err := civildate.ParseCivilDateInput(date)
	if err != nil {
		return 0, err
	}
	loc := AppLocation()
	parsedTime, err := time.ParseInLocation("2006-01-02", parsed.String(), loc)
	if err != nil {
		return 0, err
	}
	return time.Date(parsedTime.Year(), parsedTime.Month(), parsedTime.Day(), 23, 59, 59, 0, loc).Unix(), nil
}

func civilDateFromUnix(unix int64) string {
	if unix <= 0 {
		return "1970-01-01"
	}
	return civildate.CivilDateAt(time.Unix(unix, 0), AppLocation()).String()
}

func canonicalJSON(value any) ([]byte, error) {
	return json.Marshal(value)
}

func sha256Hex(value any) (string, error) {
	raw, err := canonicalJSON(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func clampAdd(left, right int64) (int64, error) {
	if right > 0 && left > math.MaxInt64-right || right < 0 && left < math.MinInt64-right {
		return 0, ErrBalanceAggregateOutOfRange
	}
	return left + right, nil
}

// ResolveWorkspaceDisplayPositions reads one snapshot and returns one effective
// value per active non-card account. A failure in the investment projection is
// fail-closed per account: that account keeps its financial balance.
func ResolveWorkspaceDisplayPositions(ctx context.Context, db *sql.DB, workspaceID string, asOf time.Time) (WorkspaceDisplayPositions, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return WorkspaceDisplayPositions{}, err
	}
	defer tx.Rollback()
	result, err := ResolveWorkspaceDisplayPositionsTx(ctx, tx, workspaceID, asOf)
	if err != nil {
		return WorkspaceDisplayPositions{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkspaceDisplayPositions{}, err
	}
	return result, nil
}

func ResolveWorkspaceDisplayPositionsTx(ctx context.Context, tx *sql.Tx, workspaceID string, asOf time.Time) (WorkspaceDisplayPositions, error) {
	return resolveWorkspaceDisplayPositionsTx(ctx, tx, workspaceID, asOf, nil)
}

func resolveWorkspaceDisplayPositionsTx(ctx context.Context, tx *sql.Tx, workspaceID string, asOf time.Time, applicationPositions map[string]InvestmentPositionEvaluation) (WorkspaceDisplayPositions, error) {
	result := WorkspaceDisplayPositions{ByAccount: map[string]AccountValuation{}, Available: true}
	asOfDate := civildate.CivilDateAt(asOf, AppLocation()).String()
	rows, err := tx.QueryContext(ctx, `SELECT id, name, type, current_balance, initial_balance, COALESCE(investment_valuation_source,'')
		FROM accounts WHERE workspace_id = ? AND type != 'CREDIT_CARD' AND archived_at IS NULL ORDER BY sort_order, name, id`, workspaceID)
	if err != nil {
		if isMissingInvestmentPatrimonyTable(err) {
			return result, nil
		}
		return result, err
	}
	type rawAccount struct {
		id, name, kind, preferred string
		balance, initial          int64
	}
	var accounts []rawAccount
	for rows.Next() {
		var a rawAccount
		if err := rows.Scan(&a.id, &a.name, &a.kind, &a.balance, &a.initial, &a.preferred); err != nil {
			rows.Close()
			return result, err
		}
		accounts = append(accounts, a)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return result, err
	}
	rows.Close()

	for _, account := range accounts {
		valuation := AccountValuation{
			AccountID: account.id, WorkspaceID: workspaceID, AccountName: account.name,
			AccountType: account.kind, FinancialCents: account.balance, PreferredSource: account.preferred,
			EffectiveSource: InvestmentValuationSourceFinancial, ValueCents: account.balance,
			SourceLabel: "Saldo registrado na conta", AsOf: asOfDate,
		}
		if strings.ToUpper(account.kind) != models.AccountTypeInvestment {
			valuation.PreferredSource = InvestmentValuationSourceFinancial
			result.Accounts = append(result.Accounts, valuation)
			result.ByAccount[account.id] = valuation
			next, err := clampAdd(result.TotalCents, valuation.ValueCents)
			if err != nil {
				return WorkspaceDisplayPositions{}, err
			}
			result.TotalCents = next
			continue
		}
		if valuation.PreferredSource == "" {
			valuation.PreferredSource = InvestmentValuationSourcePatrimony
		}
		coverage, err := ReadAccountCoverageTx(ctx, tx, workspaceID, account.id, asOf)
		if err != nil {
			if isMissingInvestmentPatrimonyTable(err) {
				coverage = AccountCoverage{Status: InvestmentCoverageUnknown, Reason: "Integração patrimonial ainda não migrada"}
			} else {
				return WorkspaceDisplayPositions{}, err
			}
		}
		valuation.Coverage = coverage.Status
		valuation.CoverageReason = coverage.Reason
		for _, br := range coverage.Evidence.Breaks {
			valuation.CoverageIssues = append(valuation.CoverageIssues, CoverageIssue{Kind: br.Kind, ID: br.ID, Reason: br.Reason})
		}
		for _, link := range coverage.Evidence.MissingLinks {
			valuation.CoverageIssues = append(valuation.CoverageIssues, CoverageIssue{
				Kind: link.Kind, ID: link.PurchaseID, InvestmentID: link.InvestmentID,
				PurchaseID: link.PurchaseID, WithdrawalID: link.WithdrawalID, Reason: link.Reason,
			})
		}
		valuation.CoverageToken = coverage.Token
		valuation.CoverageConfirmedAt = coverage.ConfirmedAt
		valuation.CoverageEffectiveDate = coverage.EffectiveDate
		positions, err := EvaluateAccountPatrimonyTx(ctx, tx, workspaceID, account.id, asOf)
		if err != nil && !isMissingInvestmentPatrimonyTable(err) {
			return WorkspaceDisplayPositions{}, err
		}
		var totalPrincipal, totalPatrimony int64
		var positionDate string
		for _, position := range positions {
			if applicationPositions != nil {
				applicationPositions[position.InvestmentID] = position
			}
			totalPrincipal, err = clampAdd(totalPrincipal, position.PrincipalCents)
			if err != nil {
				return WorkspaceDisplayPositions{}, err
			}
			totalPatrimony, err = clampAdd(totalPatrimony, position.ValueCents)
			if err != nil {
				return WorkspaceDisplayPositions{}, err
			}
			if position.PositionDate > positionDate {
				positionDate = position.PositionDate
			}
		}
		valuation.PrincipalCents = totalPrincipal
		valuation.PatrimonyCents = totalPatrimony
		valuation.HasInvestments = len(positions) > 0
		valuation.ActiveInvestments = len(positions)
		valuation.PositionDate = positionDate
		valuation.PatrimonyAvailable = len(positions) > 0
		for _, position := range positions {
			if !position.Available {
				valuation.PatrimonyAvailable = false
				if valuation.PositionReason == "" {
					valuation.PositionReason = position.Reason
				}
			}
			if position.UsesEstimate {
				valuation.PositionStatus = InvestmentPositionEstimated
			}
		}
		if valuation.PatrimonyAvailable && valuation.PositionStatus == "" {
			valuation.PositionStatus = InvestmentPositionAdjusted
		}
		valuation.ValuationCents = totalPatrimony - totalPrincipal

		effective := InvestmentValuationSourceFinancial
		reason := ""
		switch {
		case valuation.PreferredSource == InvestmentValuationSourceFinancial:
			reason = "Fonte financeira escolhida para esta conta."
		case len(positions) == 0:
			reason = "Sem aplicações cadastradas; o saldo financeiro é mantido."
		case coverage.Status != InvestmentCoverageIntegral:
			reason = coverage.Reason
			if reason == "" {
				reason = "Investimentos ainda não conferidos."
			}
		case !valuation.PatrimonyAvailable:
			reason = valuation.PositionReason
			if reason == "" {
				reason = "Valor atualizado dos investimentos indisponível."
			}
		default:
			effective = InvestmentValuationSourcePatrimony
		}
		valuation.EffectiveSource = effective
		valuation.FallbackReason = reason
		if effective == InvestmentValuationSourcePatrimony {
			valuation.ValueCents = validationPatrimonyTotal(positions)
			valuation.SourceLabel = "Valor atualizado dos investimentos"
			if valuation.PositionStatus == "" {
				valuation.PositionStatus = InvestmentPositionAdjusted
			}
			result.HasPatrimony = true
		} else {
			valuation.ValueCents = account.balance
			valuation.SourceLabel = "Saldo registrado na conta"
		}
		result.Accounts = append(result.Accounts, valuation)
		result.ByAccount[account.id] = valuation
		next, err := clampAdd(result.TotalCents, valuation.ValueCents)
		if err != nil {
			return WorkspaceDisplayPositions{}, err
		}
		result.TotalCents = next
	}
	return result, nil
}

// WorkspaceInvestmentEvaluations is the investments-module read model: the
// same account valuation used by the Dashboard plus each application's derived
// position. It never writes.
type WorkspaceInvestmentEvaluations struct {
	Accounts     []AccountValuation
	ByAccount    map[string]AccountValuation
	Investments  map[string]InvestmentPositionEvaluation
	Unclassified map[string]bool
}

func ReadWorkspaceInvestmentEvaluations(ctx context.Context, db *sql.DB, workspaceID string, asOf time.Time) (WorkspaceInvestmentEvaluations, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return WorkspaceInvestmentEvaluations{}, err
	}
	defer tx.Rollback()

	positions := map[string]InvestmentPositionEvaluation{}
	display, err := resolveWorkspaceDisplayPositionsTx(ctx, tx, workspaceID, asOf, positions)
	if err != nil {
		return WorkspaceInvestmentEvaluations{}, err
	}
	result := WorkspaceInvestmentEvaluations{
		Accounts: display.Accounts, ByAccount: display.ByAccount, Investments: positions,
		Unclassified: map[string]bool{},
	}
	// Even inactive or cancelled registrations prevent us from calling this
	// an account with no applications. Positive balances here still require
	// the user's classification. Coverage does not reconcile spendable cash.
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a
		WHERE a.workspace_id=? AND a.type='INVESTMENT' AND a.archived_at IS NULL AND a.current_balance>0
		AND NOT EXISTS (SELECT 1 FROM investments i WHERE i.workspace_id=a.workspace_id AND i.account_id=a.id)`, workspaceID)
	if err != nil {
		return WorkspaceInvestmentEvaluations{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return WorkspaceInvestmentEvaluations{}, err
		}
		result.Unclassified[id] = true
	}
	if err := rows.Err(); err != nil {
		return WorkspaceInvestmentEvaluations{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkspaceInvestmentEvaluations{}, err
	}
	return result, nil
}

// SetInvestmentAccountValuationSource persists the explicit preference. NULL
// or PATRIMONY both mean the type default; FINANCIAL is the only way to force
// the financial balance.
func SetInvestmentAccountValuationSource(ctx context.Context, db *sql.DB, workspaceID, investmentID, actingUserID, source string) error {
	source = strings.ToUpper(strings.TrimSpace(source))
	switch source {
	case "", InvestmentValuationSourcePatrimony:
		source = ""
	case InvestmentValuationSourceFinancial:
	default:
		return fmt.Errorf("%w: fonte de avaliação inválida", ErrInvestmentValidation)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var accountID, accountType string
	err = tx.QueryRowContext(ctx, `SELECT i.account_id,a.type FROM investments i JOIN accounts a ON a.workspace_id=i.workspace_id AND a.id=i.account_id
		WHERE i.workspace_id=? AND i.id=?`, workspaceID, investmentID).Scan(&accountID, &accountType)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvestmentNotFound
	}
	if err != nil {
		return err
	}
	if strings.ToUpper(accountType) != models.AccountTypeInvestment {
		return fmt.Errorf("%w: conta não é de investimento", ErrInvestmentValidation)
	}
	var actor int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id=? AND user_id=?)`, workspaceID, actingUserID).Scan(&actor); err != nil {
		return err
	}
	if actor == 0 {
		return fmt.Errorf("%w: autor não pertence ao workspace", ErrInvestmentValidation)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET investment_valuation_source=NULLIF(?,''), updated_at=unixepoch() WHERE workspace_id=? AND id=? AND type='INVESTMENT'`, source, workspaceID, accountID); err != nil {
		return err
	}
	return tx.Commit()
}

// valuationCutoffFor keeps future rows preserved but prevents them from
// becoming the current value after a lot is closed on an earlier date.
func valuationCutoffFor(inv models.Investment) string {
	today := civilToday()
	if inv.Status == models.InvestmentStatusResgatada && inv.RedeemedDate != nil && *inv.RedeemedDate != "" && *inv.RedeemedDate < today {
		return *inv.RedeemedDate
	}
	return today
}

func serviceDateLabel(date string) string {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return parsed.Format("02/01/2006")
}

func validationPatrimonyTotal(positions []InvestmentPositionEvaluation) int64 {
	var total int64
	for _, position := range positions {
		if position.Available {
			total, _ = clampAdd(total, position.ValueCents)
		}
	}
	return total
}

// AccountCoverage is the effective coverage declaration at a cutoff.
type AccountCoverage struct {
	Status        string
	Reason        string
	Token         string
	EffectiveDate string
	ConfirmedAt   int64
	Statement     string
	Evidence      coverageEvidence
}

// ReadAccountCoverageTx resolves the latest confirmation effective at asOf and
// rebuilds the evidence. A changed token is STALE: the caller must fall back to
// FINANCIAL and show the reason.
func ReadAccountCoverageTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID string, asOf time.Time) (AccountCoverage, error) {
	asOfDate := civildate.CivilDateAt(asOf, AppLocation()).String()
	var accountType string
	if err := tx.QueryRowContext(ctx, `SELECT type FROM accounts WHERE workspace_id=? AND id=?`, workspaceID, accountID).Scan(&accountType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AccountCoverage{Status: InvestmentCoverageUnknown, Reason: "Conta não encontrada."}, nil
		}
		return AccountCoverage{}, err
	}
	if strings.ToUpper(accountType) != models.AccountTypeInvestment {
		return AccountCoverage{Status: InvestmentCoverageUnknown, Reason: "Conta não é de investimento."}, nil
	}
	end, err := endOfDayUnix(asOfDate)
	if err != nil {
		return AccountCoverage{}, err
	}
	var (
		id, effectiveDate, statement, evidenceJSON, token, confirmedBy string
		version, confirmedAt                                           int64
	)
	err = tx.QueryRowContext(ctx, `SELECT id,version,effective_date,confirmed_at,confirmed_by,statement,evidence_json,coverage_token
		FROM investment_account_coverage_confirmations
		WHERE workspace_id=? AND account_id=? AND effective_date<=? AND confirmed_at<=?
		ORDER BY effective_date DESC, version DESC LIMIT 1`,
		workspaceID, accountID, asOfDate, end).Scan(&id, &version, &effectiveDate, &confirmedAt, &confirmedBy, &statement, &evidenceJSON, &token)
	if errors.Is(err, sql.ErrNoRows) {
		return AccountCoverage{Status: InvestmentCoverageUnknown, Reason: "Investimentos ainda não conferidos."}, nil
	}
	if err != nil {
		return AccountCoverage{}, err
	}
	if statement == "REVOKED" {
		return AccountCoverage{Status: InvestmentCoverageRevoked, Reason: "Conferência dos investimentos desfeita.", Token: token, EffectiveDate: effectiveDate, ConfirmedAt: confirmedAt, Statement: statement}, nil
	}
	var stored coverageEvidence
	if err := json.Unmarshal([]byte(evidenceJSON), &stored); err != nil {
		return AccountCoverage{Status: InvestmentCoverageStale, Reason: "Evidência da conferência inválida.", Token: token, EffectiveDate: effectiveDate, ConfirmedAt: confirmedAt}, nil
	}
	rebuilt, err := buildCoverageEvidenceTx(ctx, tx, workspaceID, accountID, effectiveDate, asOfDate, confirmedAt, stored.BaseApplications, true)
	if err != nil {
		return AccountCoverage{}, err
	}
	rebuiltToken, err := sha256Hex(rebuilt)
	if err != nil {
		return AccountCoverage{}, err
	}
	if rebuiltToken != token {
		reason := "As evidências financeiras mudaram desde a confirmação."
		if len(rebuilt.Breaks) > 0 {
			reason = rebuilt.Breaks[0].Reason
		}
		return AccountCoverage{Status: InvestmentCoverageStale, Reason: reason, Token: token, EffectiveDate: effectiveDate, ConfirmedAt: confirmedAt, Statement: statement, Evidence: rebuilt}, nil
	}
	return AccountCoverage{Status: InvestmentCoverageIntegral, Token: token, EffectiveDate: effectiveDate, ConfirmedAt: confirmedAt, Statement: statement, Evidence: rebuilt}, nil
}

// CandidateAccountCoverage builds the token of what a confirmation would declare
// right now. It is read-only and lets the writer revalidate the client token.
func CandidateAccountCoverage(ctx context.Context, db *sql.DB, workspaceID, accountID string, asOf time.Time) (AccountCoverage, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return AccountCoverage{}, err
	}
	defer tx.Rollback()
	today := civildate.CivilDateAt(asOf, AppLocation()).String()
	base, err := currentCoverageBaseTx(ctx, tx, workspaceID, accountID)
	if err != nil {
		return AccountCoverage{}, err
	}
	evidence, err := buildCoverageEvidenceTx(ctx, tx, workspaceID, accountID, today, today, time.Now().Unix(), base, false)
	if err != nil {
		return AccountCoverage{}, err
	}
	token, err := sha256Hex(evidence)
	if err != nil {
		return AccountCoverage{}, err
	}
	status := InvestmentCoverageIntegral
	reason := ""
	if len(evidence.Breaks) > 0 {
		status = InvestmentCoveragePartial
		reason = evidence.Breaks[0].Reason
	}
	if err := tx.Commit(); err != nil {
		return AccountCoverage{}, err
	}
	return AccountCoverage{Status: status, Reason: reason, Token: token, EffectiveDate: today, Evidence: evidence}, nil
}

// ConfirmAccountCoverage writes a new append-only declaration. The token sent by
// the client is recomputed inside the Immediate transaction and must match.
func ConfirmAccountCoverage(ctx context.Context, db *sql.DB, workspaceID, accountID, actingUserID, requestID, statement, sentToken string) (int64, error) {
	if workspaceID == "" || accountID == "" || actingUserID == "" {
		return 0, ErrInvestmentValidation
	}
	if statement != "ALL_RESOURCES_REPRESENTED" && statement != "REVOKED" {
		return 0, fmt.Errorf("%w: declaração de cobertura inválida", ErrInvestmentValidation)
	}
	if _, err := uuid.Parse(requestID); err != nil {
		return 0, fmt.Errorf("%w: formulário expirado; recarregue a página", ErrInvestmentValidation)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	today := civilToday()
	base := []coverageBaseApplication(nil)
	if statement == "ALL_RESOURCES_REPRESENTED" {
		base, err = currentCoverageBaseTx(ctx, tx, workspaceID, accountID)
		if err != nil {
			return 0, err
		}
	}
	evidence, err := buildCoverageEvidenceTx(ctx, tx, workspaceID, accountID, today, today, time.Now().Unix(), base, false)
	if err != nil {
		return 0, err
	}
	if evidence.Version == 0 {
		return 0, ErrInvestmentCoverageNotReady
	}
	token, err := sha256Hex(evidence)
	if err != nil {
		return 0, err
	}
	if statement == "ALL_RESOURCES_REPRESENTED" {
		if strings.TrimSpace(sentToken) == "" {
			return 0, ErrInvestmentCoverageChanged
		}
		if sentToken != token {
			return 0, ErrInvestmentCoverageChanged
		}
		if len(evidence.Breaks) > 0 {
			return 0, fmt.Errorf("%w: %s", ErrInvestmentCoverageNotReady, evidence.Breaks[0].Reason)
		}
	}
	raw, err := json.Marshal(evidence)
	if err != nil {
		return 0, err
	}
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM investment_account_coverage_confirmations WHERE workspace_id=? AND account_id=?`, workspaceID, accountID).Scan(&version); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO investment_account_coverage_confirmations
		(workspace_id,account_id,id,version,effective_date,confirmed_by,confirmed_at,request_id,statement,evidence_version,evidence_json,coverage_token)
		VALUES(?,?,?,?,?,?,unixepoch(),?,?,1,?,?)`,
		workspaceID, accountID, uuid.NewString(), version, today, actingUserID, requestID, statement, string(raw), token)
	if err != nil {
		if isSQLiteConstraintLike(err) {
			return 0, fmt.Errorf("%w: conflito ao registrar a confirmação", ErrInvestmentConflict)
		}
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return version, nil
}

func currentCoverageBaseTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID string) ([]coverageBaseApplication, error) {
	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.principal_cents,i.applied_date
		FROM investments i WHERE i.workspace_id=? AND i.account_id=? AND i.status='ATIVA' AND i.archived_at IS NULL
		  AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		  AND NOT EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		ORDER BY i.id`, workspaceID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var base []coverageBaseApplication
	for rows.Next() {
		var app coverageBaseApplication
		if err := rows.Scan(&app.InvestmentID, &app.InitialPrincipalCents, &app.AppliedDate); err != nil {
			return nil, err
		}
		purchaseRows, err := tx.QueryContext(ctx, `SELECT id FROM investment_purchases
			WHERE workspace_id=? AND investment_id=?
			  AND NOT EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=investment_purchases.workspace_id AND r.purchase_id=investment_purchases.id)
			ORDER BY id`, workspaceID, app.InvestmentID)
		if err != nil {
			return nil, err
		}
		for purchaseRows.Next() {
			var purchaseID string
			if err := purchaseRows.Scan(&purchaseID); err != nil {
				purchaseRows.Close()
				return nil, err
			}
			app.PurchaseIDs = append(app.PurchaseIDs, purchaseID)
		}
		if err := purchaseRows.Err(); err != nil {
			purchaseRows.Close()
			return nil, err
		}
		purchaseRows.Close()
		sort.Strings(app.PurchaseIDs)
		base = append(base, app)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(base, func(i, j int) bool { return base[i].InvestmentID < base[j].InvestmentID })
	return base, nil
}

func buildCoverageEvidenceTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID, effectiveDate, asOfDate string, confirmedAt int64, base []coverageBaseApplication, validating bool) (coverageEvidence, error) {
	evidence := coverageEvidence{
		Version: 1, WorkspaceID: workspaceID, AccountID: accountID, EffectiveDate: effectiveDate,
		BaseApplications: append([]coverageBaseApplication(nil), base...),
	}
	if err := tx.QueryRowContext(ctx, `SELECT initial_balance FROM accounts WHERE workspace_id=? AND id=? AND type='INVESTMENT'`, workspaceID, accountID).Scan(&evidence.InitialBalanceCents); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return coverageEvidence{}, ErrInvestmentNotFound
		}
		return coverageEvidence{}, err
	}
	residual, breaks, missing, err := coverageMovementsTx(ctx, tx, workspaceID, accountID, effectiveDate, asOfDate, confirmedAt, base)
	if err != nil {
		return coverageEvidence{}, err
	}
	evidence.ResidualEvents, evidence.Breaks, evidence.MissingLinks = residual, breaks, missing
	if validating {
		// Validation reads must not invent a different base set.
		evidence.Version = 1
	}
	return evidence, nil
}

// legacyClosedInvestmentRepresentedTx recognizes a Beta 10 application that
// was fully closed before the Beta 11 settlement/closures existed. Equality
// between the last position and one withdrawal is not sufficient evidence:
// the lot must also be RESGATADA with a closure date, the last position must
// be the closing observation, and the closing withdrawal must have allocations
// that account for the received amount. Purchases after the last position keep
// the application unresolved. A zero final position represents a closed lot
// without remaining patrimonio; a positive final position still needs the
// closing-date withdrawal evidence.
func legacyClosedInvestmentRepresentedTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, asOfDate string) (bool, error) {
	var status string
	var redeemed sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT status,redeemed_date FROM investments WHERE workspace_id=? AND id=?`,
		workspaceID, investmentID).Scan(&status, &redeemed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != models.InvestmentStatusResgatada || !redeemed.Valid || redeemed.String == "" {
		return false, nil
	}
	cutoff := asOfDate
	if redeemed.String < cutoff {
		cutoff = redeemed.String
	}
	var finalDate string
	var final int64
	err = tx.QueryRowContext(ctx, `SELECT valuation_date,amount_cents FROM investment_valuations
		WHERE workspace_id=? AND investment_id=? AND valuation_date<=?
		ORDER BY valuation_date DESC,id DESC LIMIT 1`, workspaceID, investmentID, cutoff).Scan(&finalDate, &final)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A positive closing position must be the observation made on the closure
	// date. An older position followed by a later purchase is not a closure.
	if final > 0 && finalDate != redeemed.String {
		return false, nil
	}
	var laterPurchases int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM investment_purchases
		WHERE workspace_id=? AND investment_id=? AND purchase_date>?
	)`, workspaceID, investmentID, finalDate).Scan(&laterPurchases); err != nil {
		return false, err
	}
	if laterPurchases != 0 {
		return false, nil
	}
	if final <= 0 {
		return true, nil
	}
	var withdrawn int64
	var withdrawalCount, closingDateCount int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(received_cents),0), COUNT(*),
		COALESCE(SUM(CASE WHEN withdrawal_date=? THEN 1 ELSE 0 END),0)
		FROM investment_withdrawals
		WHERE workspace_id=? AND investment_id=? AND withdrawal_date<=?`,
		redeemed.String, workspaceID, investmentID, cutoff).Scan(&withdrawn, &withdrawalCount, &closingDateCount); err != nil {
		return false, err
	}
	if withdrawalCount == 0 || closingDateCount == 0 || withdrawn < final {
		return false, nil
	}
	// Every counted withdrawal must carry a complete allocation to the lot.
	// This prevents a bare receipt row from being treated as represented.
	var incompleteAllocations int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (
		SELECT w.id, w.received_cents, COALESCE(SUM(a.received_cents),0) AS allocated
		FROM investment_withdrawals w
		LEFT JOIN investment_withdrawal_allocations a
		  ON a.workspace_id=w.workspace_id AND a.investment_id=w.investment_id AND a.withdrawal_id=w.id
		WHERE w.workspace_id=? AND w.investment_id=? AND w.withdrawal_date<=?
		GROUP BY w.id, w.received_cents
		HAVING allocated <> w.received_cents
	)`, workspaceID, investmentID, cutoff).Scan(&incompleteAllocations); err != nil {
		return false, err
	}
	return incompleteAllocations == 0, nil
}

func coverageMovementsTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID, effectiveDate, asOfDate string, confirmedAt int64, base []coverageBaseApplication) ([]coverageEvent, []coverageBreak, []coverageMissingLink, error) {
	var residual []coverageEvent
	var breaks []coverageBreak
	var missing []coverageMissingLink

	// Transactions that moved the account balance while paid.
	rows, err := tx.QueryContext(ctx, `SELECT t.id,t.type,t.amount,
		COALESCE(NULLIF(t.paid_date_civil,''),NULLIF(t.date_civil,''),strftime('%Y-%m-%d',COALESCE(t.paid_at,t.date),'unixepoch')),
		COALESCE(t.destination_account_id,''),COALESCE(t.effect_mode,'STANDARD'),t.created_at
		FROM transactions t
		WHERE t.workspace_id=? AND t.status='paid'
		  AND (t.account_id=? OR t.destination_account_id=?)
		  AND COALESCE(t.effect_mode,'STANDARD')='STANDARD'
		  AND COALESCE(NULLIF(t.paid_date_civil,''),NULLIF(t.date_civil,''),strftime('%Y-%m-%d',COALESCE(t.paid_at,t.date),'unixepoch'))<=?
		ORDER BY t.id`, workspaceID, accountID, accountID, asOfDate)
	if err != nil {
		return nil, nil, nil, err
	}
	type rawTransaction struct {
		id, kind, date, destination, effect string
		amount, createdAt                   int64
	}
	var transactions []rawTransaction
	for rows.Next() {
		var t rawTransaction
		if err := rows.Scan(&t.id, &t.kind, &t.amount, &t.date, &t.destination, &t.effect, &t.createdAt); err != nil {
			rows.Close()
			return nil, nil, nil, err
		}
		transactions = append(transactions, t)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, nil, err
	}
	rows.Close()

	for _, t := range transactions {
		represented, linked, linkReason, err := transactionRepresentedTx(ctx, tx, workspaceID, accountID, t.id, t.kind, t.amount, t.date, t.destination)
		if err != nil {
			return nil, nil, nil, err
		}
		if represented {
			continue
		}
		if linked {
			breaks = append(breaks, coverageBreak{Kind: "REVERSAL_OR_CANCELLATION", ID: t.id, EconomicDate: t.date, Reason: linkReason})
			continue
		}
		direction := "OUT"
		if t.destination == accountID {
			direction = "IN"
		}
		residual = append(residual, coverageEvent{Kind: "TRANSACTION_" + t.kind, ID: t.id, EconomicDate: t.date, AmountCents: t.amount, Direction: direction, Status: "paid", Source: "transactions", CreatedAt: t.createdAt})
		if confirmedAt > 0 && t.createdAt > confirmedAt && t.date <= effectiveDate {
			breaks = append(breaks, coverageBreak{Kind: "RETROACTIVE_UNREPRESENTED", ID: t.id, EconomicDate: t.date, Reason: "Entrada ou saída financeira registrada depois da confirmação com data retroativa."})
		}
	}

	// Balance adjustments change current_balance outside transactions.
	adjRows, err := tx.QueryContext(ctx, `SELECT a.id,a.delta_cents,a.created_at
		FROM account_balance_adjustments a
		WHERE a.workspace_id=? AND a.account_id=?
		  AND strftime('%Y-%m-%d',a.created_at,'unixepoch')<=?
		ORDER BY a.id`, workspaceID, accountID, asOfDate)
	if err != nil {
		return nil, nil, nil, err
	}
	for adjRows.Next() {
		var id string
		var amount, createdAt int64
		if err := adjRows.Scan(&id, &amount, &createdAt); err != nil {
			adjRows.Close()
			return nil, nil, nil, err
		}
		var linked int
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM investment_financial_adjustments WHERE workspace_id=? AND adjustment_id=?
			UNION ALL SELECT 1 FROM investment_settlement_applications WHERE workspace_id=? AND adjustment_id=?
			UNION ALL SELECT 1 FROM investment_settlement_prior_effects WHERE workspace_id=? AND adjustment_id=?
		)`, workspaceID, id, workspaceID, id, workspaceID, id).Scan(&linked); err != nil {
			adjRows.Close()
			return nil, nil, nil, err
		}
		if linked != 0 {
			continue
		}
		date := civilDateFromUnix(createdAt)
		residual = append(residual, coverageEvent{Kind: "BALANCE_ADJUSTMENT", ID: id, EconomicDate: date, AmountCents: amount, Direction: "ADJUSTMENT", Status: "applied", Source: "account_balance_adjustments", CreatedAt: createdAt})
		if confirmedAt > 0 && createdAt > confirmedAt && date <= effectiveDate {
			breaks = append(breaks, coverageBreak{Kind: "RETROACTIVE_UNREPRESENTED", ID: id, EconomicDate: date, Reason: "Ajuste de saldo registrado depois da confirmação com data retroativa."})
		}
	}
	if err := adjRows.Err(); err != nil {
		adjRows.Close()
		return nil, nil, nil, err
	}
	adjRows.Close()

	// Active refunds on transactions touching the account also change the balance.
	refundRows, err := tx.QueryContext(ctx, `SELECT r.id,r.amount_cents,r.created_at,t.id
		FROM transaction_refunds r JOIN transactions t ON t.id=r.transaction_id AND t.workspace_id=r.workspace_id
		WHERE r.workspace_id=? AND r.reversed_at IS NULL AND (t.account_id=? OR t.destination_account_id=?)
		  AND strftime('%Y-%m-%d',r.created_at,'unixepoch')<=?
		ORDER BY r.id`, workspaceID, accountID, accountID, asOfDate)
	if err != nil {
		return nil, nil, nil, err
	}
	for refundRows.Next() {
		var id, transactionID string
		var amount, createdAt int64
		if err := refundRows.Scan(&id, &amount, &createdAt, &transactionID); err != nil {
			refundRows.Close()
			return nil, nil, nil, err
		}
		date := civilDateFromUnix(createdAt)
		residual = append(residual, coverageEvent{Kind: "REFUND", ID: id, EconomicDate: date, AmountCents: amount, Direction: "IN", Status: "active", Source: "transaction_refunds", CreatedAt: createdAt})
		if confirmedAt > 0 && createdAt > confirmedAt && date <= effectiveDate {
			breaks = append(breaks, coverageBreak{Kind: "RETROACTIVE_UNREPRESENTED", ID: id, EconomicDate: date, Reason: "Estorno registrado depois da confirmação com data retroativa."})
		}
	}
	if err := refundRows.Err(); err != nil {
		refundRows.Close()
		return nil, nil, nil, err
	}
	refundRows.Close()

	// Applications and their evidence, including funded ones created after the
	// original confirmation.
	type rawInvestment struct {
		id, status, applied string
		archived            sql.NullInt64
	}
	invRows, err := tx.QueryContext(ctx, `SELECT id,status,applied_date,archived_at FROM investments WHERE workspace_id=? AND account_id=? ORDER BY id`, workspaceID, accountID)
	if err != nil {
		return nil, nil, nil, err
	}
	var investments []rawInvestment
	for invRows.Next() {
		var inv rawInvestment
		if err := invRows.Scan(&inv.id, &inv.status, &inv.applied, &inv.archived); err != nil {
			invRows.Close()
			return nil, nil, nil, err
		}
		investments = append(investments, inv)
	}
	if err := invRows.Err(); err != nil {
		invRows.Close()
		return nil, nil, nil, err
	}
	invRows.Close()

	baseSet := map[string]coverageBaseApplication{}
	for _, app := range base {
		baseSet[app.InvestmentID] = app
	}
	for _, inv := range investments {
		var cancelledLot int
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM investment_cancellations WHERE workspace_id=? AND investment_id=?)
			OR EXISTS(SELECT 1 FROM investment_record_cancellations WHERE workspace_id=? AND investment_id=?)`,
			workspaceID, inv.id, workspaceID, inv.id).Scan(&cancelledLot); err != nil {
			return nil, nil, nil, err
		}
		active := inv.status == models.InvestmentStatusAtiva && !inv.archived.Valid && cancelledLot == 0
		closedRepresented := false
		if !active && cancelledLot == 0 && inv.status == models.InvestmentStatusResgatada {
			closedRepresented, err = legacyClosedInvestmentRepresentedTx(ctx, tx, workspaceID, inv.id, asOfDate)
			if err != nil {
				return nil, nil, nil, err
			}
		}
		if _, ok := baseSet[inv.id]; !ok && cancelledLot != 0 {
			// Historical cancellations are already reflected in the live base.
			// A cancellation that happened after the stored declaration is a
			// real new event and invalidates that declaration.
			var cancelledAt sql.NullInt64
			if err := tx.QueryRowContext(ctx, `SELECT MAX(confirmed_at) FROM (
				SELECT confirmed_at FROM investment_cancellations WHERE workspace_id=? AND investment_id=?
				UNION ALL SELECT confirmed_at FROM investment_record_cancellations WHERE workspace_id=? AND investment_id=?
			)`, workspaceID, inv.id, workspaceID, inv.id).Scan(&cancelledAt); err != nil {
				return nil, nil, nil, err
			}
			if confirmedAt > 0 && cancelledAt.Valid && cancelledAt.Int64 > confirmedAt {
				breaks = append(breaks, coverageBreak{Kind: "INVESTMENT_CANCELLATION", ID: inv.id, EconomicDate: inv.applied, Reason: "Cancelamento registrado após a conferência dos investimentos."})
			}
			continue
		}
		if _, ok := baseSet[inv.id]; ok && !active && !closedRepresented {
			closedByC2A, err := investmentClosedBySettlementTx(ctx, tx, workspaceID, inv.id)
			if err != nil {
				return nil, nil, nil, err
			}
			if !closedByC2A {
				breaks = append(breaks, coverageBreak{Kind: "BASE_APPLICATION_MISSING", ID: inv.id, EconomicDate: inv.applied, Reason: "Aplicação coberta não está mais ativa e não possui encerramento C2A confirmado."})
			}
		}
		baseApp, inBase := baseSet[inv.id]
		basePurchases := map[string]bool{}
		for _, purchaseID := range baseApp.PurchaseIDs {
			basePurchases[purchaseID] = true
		}
		if !inBase && active {
			_, recordOnly, fundedValid, err := investmentInitialFundingStateTx(ctx, tx, workspaceID, inv.id)
			if err != nil {
				return nil, nil, nil, err
			}
			if recordOnly && !fundedValid {
				breaks = append(breaks, coverageBreak{Kind: "NEW_RECORD_ONLY_APPLICATION", ID: inv.id, EconomicDate: inv.applied, Reason: "Nova aplicação record-only após a conferência exige nova conferência dos investimentos."})
			}
		}

		// Purchases: represented funded additions do not break the token; new
		// record-only purchases do. Base membership — not timestamps — decides
		// what is new, so operations in the same second are handled correctly.
		pRows, err := tx.QueryContext(ctx, `SELECT id,purchase_date,principal_cents,created_at FROM investment_purchases WHERE workspace_id=? AND investment_id=? ORDER BY id`, workspaceID, inv.id)
		if err != nil {
			return nil, nil, nil, err
		}
		type rawPurchase struct {
			id, date          string
			amount, createdAt int64
		}
		var purchases []rawPurchase
		for pRows.Next() {
			var p rawPurchase
			if err := pRows.Scan(&p.id, &p.date, &p.amount, &p.createdAt); err != nil {
				pRows.Close()
				return nil, nil, nil, err
			}
			purchases = append(purchases, p)
		}
		if err := pRows.Err(); err != nil {
			pRows.Close()
			return nil, nil, nil, err
		}
		pRows.Close()
		for _, p := range purchases {
			validTransfer, transferExists := purchaseTransferStateTx(ctx, tx, workspaceID, accountID, p.id, p.amount, p.date)
			if transferExists && !validTransfer {
				missing = append(missing, coverageMissingLink{Kind: "PURCHASE_TRANSFER", InvestmentID: inv.id, PurchaseID: p.id, ExpectedID: "investment-purchase:" + p.id, Reason: "Transferência de compra existe, mas diverge em valor, data, status ou conta."})
			}
			if closedRepresented {
				continue
			}
			var reversed int
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM investment_purchase_reversals WHERE workspace_id=? AND purchase_id=?)`, workspaceID, p.id).Scan(&reversed); err != nil {
				return nil, nil, nil, err
			}
			if reversed != 0 {
				if basePurchases[p.id] {
					breaks = append(breaks, coverageBreak{Kind: "PURCHASE_REVERSAL", ID: p.id, EconomicDate: p.date, Reason: "Compra conferida foi estornada; os investimentos exigem nova conferência."})
				} else if confirmedAt > 0 && p.createdAt > confirmedAt && !validTransfer {
					breaks = append(breaks, coverageBreak{Kind: "NEW_RECORD_ONLY_PURCHASE", ID: p.id, EconomicDate: p.date, Reason: "Compra record-only registrada após a conferência foi estornada; os investimentos exigem nova conferência."})
				}
				continue
			}
			if !basePurchases[p.id] && !validTransfer {
				breaks = append(breaks, coverageBreak{Kind: "NEW_RECORD_ONLY_PURCHASE", ID: p.id, EconomicDate: p.date, Reason: "Nova compra record-only após a conferência exige nova conferência dos investimentos."})
			}
		}

		// Withdrawals: a C2A patrimony reduction is represented; anything else
		// is an unresolved break.
		wRows, err := tx.QueryContext(ctx, `SELECT w.id,w.withdrawal_date,w.received_cents,w.mode,w.created_at,
			(SELECT a.patrimony_cents FROM investment_settlement_applications a WHERE a.workspace_id=w.workspace_id AND a.investment_id=w.investment_id AND a.withdrawal_id=w.id LIMIT 1)
			FROM investment_withdrawals w WHERE w.workspace_id=? AND w.investment_id=? AND w.withdrawal_date<=? ORDER BY w.id`, workspaceID, inv.id, asOfDate)
		if err != nil {
			return nil, nil, nil, err
		}
		for wRows.Next() {
			var id, date, mode string
			var received, createdAt int64
			var patrimony sql.NullInt64
			if err := wRows.Scan(&id, &date, &received, &mode, &createdAt, &patrimony); err != nil {
				wRows.Close()
				return nil, nil, nil, err
			}
			if closedRepresented || patrimony.Valid {
				continue
			}
			breaks = append(breaks, coverageBreak{Kind: "WITHDRAWAL_UNSETTLED", ID: id, EconomicDate: date, Reason: "Resgate sem redução patrimonial C2A confirmada."})
		}
		if err := wRows.Err(); err != nil {
			wRows.Close()
			return nil, nil, nil, err
		}
		wRows.Close()

	}

	// A covered purchase that disappeared (deleted/replaced) is a base break.
	for _, app := range base {
		for _, purchaseID := range app.PurchaseIDs {
			var exists int
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM investment_purchases WHERE workspace_id=? AND investment_id=? AND id=?)`, workspaceID, app.InvestmentID, purchaseID).Scan(&exists); err != nil {
				return nil, nil, nil, err
			}
			if exists == 0 {
				breaks = append(breaks, coverageBreak{Kind: "BASE_APPLICATION_MISSING", ID: app.InvestmentID, EconomicDate: app.AppliedDate, Reason: "Compra coberta não existe mais."})
			}
		}
	}
	sort.Slice(residual, func(i, j int) bool {
		if residual[i].Kind != residual[j].Kind {
			return residual[i].Kind < residual[j].Kind
		}
		if residual[i].ID != residual[j].ID {
			return residual[i].ID < residual[j].ID
		}
		return residual[i].EconomicDate < residual[j].EconomicDate
	})
	sort.Slice(breaks, func(i, j int) bool {
		if breaks[i].Kind != breaks[j].Kind {
			return breaks[i].Kind < breaks[j].Kind
		}
		if breaks[i].ID != breaks[j].ID {
			return breaks[i].ID < breaks[j].ID
		}
		return breaks[i].EconomicDate < breaks[j].EconomicDate
	})
	sort.Slice(missing, func(i, j int) bool {
		if missing[i].Kind != missing[j].Kind {
			return missing[i].Kind < missing[j].Kind
		}
		if missing[i].InvestmentID != missing[j].InvestmentID {
			return missing[i].InvestmentID < missing[j].InvestmentID
		}
		if missing[i].PurchaseID != missing[j].PurchaseID {
			return missing[i].PurchaseID < missing[j].PurchaseID
		}
		return missing[i].ExpectedID < missing[j].ExpectedID
	})
	return residual, breaks, missing, nil
}

func transactionRepresentedTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID, transactionID, kind string, amount int64, date, destination string) (bool, bool, string, error) {
	if strings.HasPrefix(transactionID, InvestmentPurchaseTransferPrefix) {
		purchaseID := strings.TrimPrefix(transactionID, InvestmentPurchaseTransferPrefix)
		var principal int64
		var purchaseDate string
		err := tx.QueryRowContext(ctx, `SELECT p.principal_cents,p.purchase_date
			FROM investment_purchases p JOIN investments i ON i.workspace_id=p.workspace_id AND i.id=p.investment_id
			WHERE p.workspace_id=? AND p.id=? AND i.account_id=?`, workspaceID, purchaseID, accountID).Scan(&principal, &purchaseDate)
		if err == nil {
			// A reversal/cancellation receipt makes the purchase historical, not
			// an independent financial movement. The purchase loop invalidates an
			// existing confirmation when the covered base actually changes.
			if kind == "TRANSFER" && destination == accountID && amount == principal && date == purchaseDate {
				return true, false, "", nil
			}
			return false, true, "Transferência de compra diverge do valor, data ou destino registrados.", nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, false, "", err
		}
	}
	// Applied C2A receipts are represented by the settlement itself. Validate
	// the exact transfer instead of treating every linked transfer as a break.
	var receiptAmount int64
	var receiptSource, receiptDestination string
	var txAmount int64
	var txSource, txDestination, txKind, txStatus, txEffect string
	err := tx.QueryRowContext(ctx, `SELECT r.amount_cents,COALESCE(r.source_account_id,''),r.destination_account_id,
		t.amount,t.account_id,COALESCE(t.destination_account_id,''),t.type,t.status,COALESCE(t.effect_mode,'')
		FROM investment_settlement_receipts r
		JOIN investment_settlement_applications a ON a.workspace_id=r.workspace_id AND a.investment_id=r.investment_id AND a.withdrawal_id=r.withdrawal_id
		JOIN transactions t ON t.workspace_id=r.workspace_id AND t.id=r.transaction_id
		WHERE r.workspace_id=? AND r.transaction_id=? AND a.patrimony_cents IS NOT NULL
		ORDER BY r.revision_id LIMIT 1`, workspaceID, transactionID).
		Scan(&receiptAmount, &receiptSource, &receiptDestination, &txAmount, &txSource, &txDestination, &txKind, &txStatus, &txEffect)
	if err == nil {
		valid := txKind == "TRANSFER" && txStatus == "paid" && txEffect == "STANDARD" &&
			txAmount == receiptAmount && txAmount == amount && txSource == accountID &&
			txDestination == receiptDestination && (receiptSource == "" || receiptSource == accountID) &&
			(kind == "" || kind == "TRANSFER")
		if valid {
			return true, false, "", nil
		}
		return false, true, "Recibo C2A diverge da transferência registrada.", nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, false, "", err
	}
	var priorEffect int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM investment_settlement_prior_effects e
		JOIN investment_settlement_applications a ON a.workspace_id=e.workspace_id AND a.id=e.application_id
		WHERE e.workspace_id=? AND e.transaction_id=? AND a.patrimony_cents IS NOT NULL
	)`, workspaceID, transactionID).Scan(&priorEffect); err != nil {
		return false, false, "", err
	}
	if priorEffect != 0 {
		return true, false, "", nil
	}
	var linked int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM investment_purchase_reversals WHERE workspace_id=? AND ? IN(original_transaction_id,compensation_transaction_id)
		UNION ALL SELECT 1 FROM investment_cancellations WHERE workspace_id=? AND ? IN(original_transaction_id,compensation_transaction_id)
	)`, workspaceID, transactionID, workspaceID, transactionID).Scan(&linked); err != nil {
		return false, false, "", err
	}
	if linked != 0 {
		// Historical reversal/cancellation compensation is already represented
		// by the purchase/lot state; active coverage changes are caught by the
		// base-application and purchase checks.
		return true, false, "", nil
	}
	return false, false, "", nil
}

func purchaseTransferStateTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID, purchaseID string, principal int64, purchaseDate string) (valid bool, exists bool) {
	var typ, status, effect, date, destination string
	var amount int64
	err := tx.QueryRowContext(ctx, `SELECT type,status,COALESCE(effect_mode,''),COALESCE(date_civil,''),COALESCE(destination_account_id,''),amount
		FROM transactions WHERE workspace_id=? AND id=?`, workspaceID, InvestmentPurchaseTransferPrefix+purchaseID).Scan(&typ, &status, &effect, &date, &destination, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false
	}
	if err != nil {
		return false, true
	}
	return typ == "TRANSFER" && status == "paid" && effect == "STANDARD" && date == purchaseDate && destination == accountID && amount == principal, true
}

func investmentInitialFundingStateTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID string) (struct{ createdAt int64 }, bool, bool, error) {
	var createdAt int64
	var principal int64
	var date string
	err := tx.QueryRowContext(ctx, `SELECT p.created_at,p.principal_cents,p.purchase_date FROM investment_purchases p
		WHERE p.workspace_id=? AND p.investment_id=? AND p.is_initial=1 ORDER BY p.id LIMIT 1`, workspaceID, investmentID).Scan(&createdAt, &principal, &date)
	if err != nil {
		return struct{ createdAt int64 }{}, false, false, err
	}
	var accountID string
	if err := tx.QueryRowContext(ctx, `SELECT account_id FROM investments WHERE workspace_id=? AND id=?`, workspaceID, investmentID).Scan(&accountID); err != nil {
		return struct{ createdAt int64 }{}, false, false, err
	}
	valid, exists := purchaseTransferStateTx(ctx, tx, workspaceID, accountID, "initial:"+investmentID, principal, date)
	if exists && !valid {
		return struct{ createdAt int64 }{createdAt}, false, false, nil
	}
	return struct{ createdAt int64 }{createdAt}, !valid, valid, nil
}

func investmentClosedBySettlementTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID string) (bool, error) {
	var total int
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM investment_settlement_applications a
		WHERE a.workspace_id=? AND a.investment_id=? AND a.patrimony_cents IS NOT NULL
		  AND NOT EXISTS(
			SELECT 1 FROM investment_purchases p
			WHERE p.workspace_id=a.workspace_id AND p.investment_id=a.investment_id
			  AND NOT EXISTS(SELECT 1 FROM investment_purchase_reversals r WHERE r.workspace_id=p.workspace_id AND r.purchase_id=p.id)
			  AND NOT EXISTS(
				SELECT 1 FROM investment_withdrawal_allocations w
				JOIN investment_withdrawals x ON x.workspace_id=w.workspace_id AND x.investment_id=w.investment_id AND x.id=w.withdrawal_id
				WHERE w.workspace_id=p.workspace_id AND w.investment_id=p.investment_id AND w.purchase_id=p.id
				  AND w.closes_purchase=1 AND x.withdrawal_date<=a.economic_date
			  )
		  )
	)`, workspaceID, investmentID).Scan(&total)
	return total != 0, err
}

func isMissingInvestmentPatrimonyTable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table: investment_account_coverage_confirmations") ||
		strings.Contains(msg, "no such table: investment_valuation_closures") ||
		strings.Contains(msg, "no such column: investment_valuation_source")
}

func isSQLiteConstraintLike(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "constraint") || strings.Contains(msg, "unique") || strings.Contains(msg, "abort")
}

// EvaluateAccountPatrimonyTx derives each application value from the latest
// valid manual position plus eligible operations that are not represented.
func EvaluateAccountPatrimonyTx(ctx context.Context, tx *sql.Tx, workspaceID, accountID string, asOf time.Time) ([]InvestmentPositionEvaluation, error) {
	asOfDate := civildate.CivilDateAt(asOf, AppLocation()).String()
	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.name,i.status,i.archived_at,i.kind FROM investments i
		WHERE i.workspace_id=? AND i.account_id=?
		  AND NOT EXISTS(SELECT 1 FROM investment_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		  AND NOT EXISTS(SELECT 1 FROM investment_record_cancellations c WHERE c.workspace_id=i.workspace_id AND c.investment_id=i.id)
		ORDER BY i.id`, workspaceID, accountID)
	if err != nil {
		return nil, err
	}
	type rawInvestment struct {
		id, name, status, kind string
		archived               sql.NullInt64
	}
	var investments []rawInvestment
	for rows.Next() {
		var inv rawInvestment
		if err := rows.Scan(&inv.id, &inv.name, &inv.status, &inv.archived, &inv.kind); err != nil {
			rows.Close()
			return nil, err
		}
		investments = append(investments, inv)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var result []InvestmentPositionEvaluation
	for _, inv := range investments {
		if inv.status != models.InvestmentStatusAtiva || inv.archived.Valid {
			continue
		}
		evaluation, err := evaluateInvestmentPositionTx(ctx, tx, workspaceID, inv.id, inv.name, asOfDate)
		if err != nil {
			return nil, err
		}
		evaluation.Kind = inv.kind
		result = append(result, evaluation)
	}
	return result, nil
}

func evaluateInvestmentPositionTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, name, asOfDate string) (InvestmentPositionEvaluation, error) {
	evaluation := InvestmentPositionEvaluation{InvestmentID: investmentID, InvestmentName: name, Status: InvestmentPositionUnavailable, Available: false}
	operations, err := loadInvestmentOperationsTx(ctx, tx, workspaceID, investmentID, asOfDate)
	if err != nil {
		return evaluation, err
	}
	var principal int64
	for _, op := range operations {
		switch op.Kind {
		case "PURCHASE":
			principal, err = clampAdd(principal, op.AmountCents)
		case "REVERSAL", "CANCELLATION":
			principal, err = clampAdd(principal, -op.AmountCents)
		case "WITHDRAWAL":
			evaluation.HasWithdrawals = true
		}
		if err != nil {
			return evaluation, err
		}
	}
	if principal < 0 {
		principal = 0
	}
	evaluation.PrincipalCents = principal

	var valuation models.InvestmentValuation
	err = tx.QueryRowContext(ctx, `SELECT id,workspace_id,investment_id,valuation_date,amount_cents,created_by,created_at,updated_by,updated_at
		FROM investment_valuations WHERE workspace_id=? AND investment_id=? AND valuation_date<=?
		ORDER BY valuation_date DESC,id DESC LIMIT 1`, workspaceID, investmentID, asOfDate).
		Scan(&valuation.ID, &valuation.WorkspaceID, &valuation.InvestmentID, &valuation.ValuationDate, &valuation.AmountCents, &valuation.CreatedBy, &valuation.CreatedAt, &valuation.UpdatedBy, &valuation.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return estimateInvestmentPosition(operations, evaluation)
	}
	if err != nil {
		return evaluation, err
	}
	evaluation.PositionDate = valuation.ValuationDate
	evaluation.RegisteredCents = valuation.AmountCents

	var closureID, decisionsJSON, fingerprint, priorToken string
	var closureAmount, closureVersion int64
	err = tx.QueryRowContext(ctx, `SELECT id,version,position_amount_cents,prior_operations_token,operation_decisions_json,operations_fingerprint
		FROM investment_valuation_closures WHERE workspace_id=? AND investment_id=? AND valuation_id=?
		ORDER BY version DESC LIMIT 1`, workspaceID, investmentID, valuation.ID).
		Scan(&closureID, &closureVersion, &closureAmount, &priorToken, &decisionsJSON, &fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		// Beta 10 positions predate the append-only closure. A manual position is
		// a whole-lot observation: operations before its date are already
		// represented, while operations after it are adjusted once. Only an
		// operation on the position date is genuinely ambiguous, because the
		// observation may have happened before or after it. This read-only
		// compatibility path never fabricates a closure.
		for _, op := range operations {
			if op.EconomicDate == valuation.ValuationDate {
				evaluation.Reason = "Valor histórico com operação na mesma data; registre o valor novamente para confirmar a inclusão."
				return evaluation, nil
			}
			if op.EconomicDate < valuation.ValuationDate && operationRecordedAfterPosition(op, valuation.ValuationDate) {
				evaluation.Reason = "Valor histórico com operação registrada depois da data; registre o valor novamente para confirmar a inclusão."
				return evaluation, nil
			}
		}
		value, reason := applyPositionAdjustments(valuation.AmountCents, nil, operations, valuation.ValuationDate, asOfDate)
		if reason != "" {
			evaluation.Reason = reason
			return evaluation, nil
		}
		evaluation.AdjustedCents = value
		evaluation.ValueCents = value
		evaluation.Available = true
		evaluation.Status = InvestmentPositionRegistered
		evaluation.Reason = "Valor histórico reconhecido; operações anteriores já representadas."
		if value != valuation.AmountCents {
			evaluation.Status = InvestmentPositionAdjusted
			evaluation.Reason = "Valor histórico reconhecido; operações posteriores ajustadas."
		}
		return evaluation, nil
	}
	if err != nil {
		return evaluation, err
	}
	_ = closureID
	_ = closureVersion
	if closureAmount != valuation.AmountCents {
		evaluation.Reason = "Valor corrigido depois do fechamento; registre o valor novamente."
		return evaluation, nil
	}
	decisions := []investmentOperationDecision{}
	if err := json.Unmarshal([]byte(decisionsJSON), &decisions); err != nil {
		evaluation.Reason = "Fechamento do valor inválido."
		return evaluation, nil
	}
	for _, decision := range decisions {
		if !decision.Decided {
			if decision.EconomicDate == valuation.ValuationDate {
				evaluation.Reason = "Há operação na mesma data do valor sem decisão de inclusão; registre o valor novamente."
			} else {
				evaluation.Reason = "Há operação retroativa sem decisão de inclusão; registre o valor novamente."
			}
			return evaluation, nil
		}
	}
	relevant := operationsUpTo(operations, valuation.ValuationDate)
	expected, expectedPrior, err := buildOperationDecisions(relevant, valuation.ValuationDate, decisionsFromRecords(decisions))
	if err != nil {
		return evaluation, err
	}
	if expectedPrior != priorToken {
		evaluation.Reason = "Operação retroativa registrada após o fechamento do valor."
		return evaluation, nil
	}
	currentFingerprint, err := closureFingerprint(valuationClosureEvidence{Version: 1, WorkspaceID: workspaceID, InvestmentID: investmentID, ValuationID: valuation.ID, ValuationDate: valuation.ValuationDate, PositionAmountCents: valuation.AmountCents, PriorOperationsToken: expectedPrior, Operations: expected})
	if err != nil {
		return evaluation, err
	}
	if currentFingerprint != fingerprint || len(expected) != len(decisions) {
		evaluation.Reason = "Operações ou decisões mudaram desde o fechamento do valor."
		return evaluation, nil
	}
	value, reason := applyPositionAdjustments(valuation.AmountCents, expected, operations, valuation.ValuationDate, asOfDate)
	if reason != "" {
		evaluation.Reason = reason
		return evaluation, nil
	}
	evaluation.AdjustedCents = value
	evaluation.ValueCents = value
	evaluation.Available = true
	evaluation.Status = InvestmentPositionAdjusted
	return evaluation, nil
}

// applyPositionAdjustments is the pure monetary rule: decisions on operations
// already bounded by the position, then operations after the position up to
// asOf. It never invents a reduction for a withdrawal without C2A evidence.
func applyPositionAdjustments(position int64, decisions []investmentOperationDecision, operations []investmentOperation, positionDate, asOfDate string) (int64, string) {
	value := position
	var err error
	for _, decision := range decisions {
		if decision.Included {
			continue
		}
		switch decision.Kind {
		case "PURCHASE":
			value, err = clampAdd(value, decision.AmountCents)
		case "WITHDRAWAL":
			if strings.HasPrefix(decision.StateVersion, "C2A:") {
				value, err = clampAdd(value, -decision.AmountCents)
			} else {
				return 0, "Resgate excluído do valor sem redução patrimonial C2A confirmada."
			}
		case "REVERSAL", "CANCELLATION":
			value, err = clampAdd(value, -decision.AmountCents)
		}
		if err != nil {
			return 0, ErrBalanceAggregateOutOfRange.Error()
		}
	}
	for _, op := range operations {
		if op.EconomicDate <= positionDate || op.EconomicDate > asOfDate {
			continue
		}
		switch op.Kind {
		case "PURCHASE":
			value, err = clampAdd(value, op.AmountCents)
		case "WITHDRAWAL":
			if op.PatrimonyCents == nil {
				return 0, "Resgate posterior ao valor sem redução patrimonial C2A confirmada."
			}
			value, err = clampAdd(value, -*op.PatrimonyCents)
		case "REVERSAL", "CANCELLATION":
			value, err = clampAdd(value, -op.AmountCents)
		}
		if err != nil {
			return 0, ErrBalanceAggregateOutOfRange.Error()
		}
	}
	if value < 0 {
		return 0, "O valor ajustado resultaria negativo; regularize as operações."
	}
	return value, ""
}

func estimateInvestmentPosition(operations []investmentOperation, evaluation InvestmentPositionEvaluation) (InvestmentPositionEvaluation, error) {
	evaluation.Status = InvestmentPositionEstimated
	var principal int64
	withdrawals := 0
	for _, op := range operations {
		switch op.Kind {
		case "PURCHASE":
			principal, _ = clampAdd(principal, op.AmountCents)
		case "REVERSAL", "CANCELLATION":
			principal, _ = clampAdd(principal, -op.AmountCents)
		case "WITHDRAWAL":
			withdrawals++
		}
	}
	if principal < 0 {
		principal = 0
	}
	if withdrawals > 0 {
		// Remaining principal is only determinable when every withdrawal carries
		// an explicit principal allocation.
		allocated := int64(0)
		for _, op := range operations {
			if op.Kind != "WITHDRAWAL" {
				continue
			}
			if op.PrincipalUnknown || op.PrincipalCents == nil {
				evaluation.Reason = "Sem valor manual e com resgates sem alocação de principal determinável."
				evaluation.EstimatedCents = principal
				return evaluation, nil
			}
			allocated, _ = clampAdd(allocated, *op.PrincipalCents)
		}
		principal, _ = clampAdd(principal, -allocated)
	}
	if principal < 0 {
		evaluation.Reason = "Principal remanescente não determinável."
		evaluation.EstimatedCents = principal
		return evaluation, nil
	}
	evaluation.EstimatedCents = principal
	evaluation.ValueCents = principal
	evaluation.Available = true
	evaluation.UsesEstimate = true
	evaluation.Reason = "Sem valor manual; principal elegível usado como estimativa inicial."
	return evaluation, nil
}

func operationsUpTo(operations []investmentOperation, date string) []investmentOperation {
	var result []investmentOperation
	for _, op := range operations {
		if op.EconomicDate <= date {
			result = append(result, op)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].EconomicDate != result[j].EconomicDate {
			return result[i].EconomicDate < result[j].EconomicDate
		}
		if result[i].Kind != result[j].Kind {
			return result[i].Kind < result[j].Kind
		}
		return result[i].ID < result[j].ID
	})
	return result
}

func decisionsFromRecords(records []investmentOperationDecision) map[string]bool {
	decisions := map[string]bool{}
	for _, record := range records {
		if record.Decided {
			decisions[record.Kind+"|"+record.ID] = record.Included
		}
	}
	return decisions
}

// operationRecordedAfterPosition distinguishes a historical contribution that
// already existed when the observation was entered from a retroactive entry.
// The initial application is the investment's own origin and is never treated
// as a retroactive ambiguity; a same-day initial application is still handled by
// the same-day rule below.
func operationRecordedAfterPosition(op investmentOperation, positionDate string) bool {
	if op.Initial || op.CreatedAt <= 0 {
		return false
	}
	return civilDateFromUnix(op.CreatedAt) > positionDate
}

func buildOperationDecisions(operations []investmentOperation, positionDate string, provided map[string]bool) ([]investmentOperationDecision, string, error) {
	decisions := make([]investmentOperationDecision, 0, len(operations))
	prior := make([]investmentOperation, 0, len(operations))
	for _, op := range operations {
		decision := investmentOperationDecision{Kind: op.Kind, ID: op.ID, EconomicDate: op.EconomicDate, AmountCents: op.AmountCents, StateVersion: op.StateVersion, Included: true, Decided: true, Evidence: "DEFAULT_PRIOR"}
		if included, ok := provided[op.Kind+"|"+op.ID]; ok {
			decision.Included = included
			decision.Decided = true
			decision.Evidence = "DECLARED"
		} else if op.EconomicDate == positionDate || operationRecordedAfterPosition(op, positionDate) {
			decision.Included = false
			decision.Decided = false
			decision.Evidence = "UNDECIDED"
		}
		decisions = append(decisions, decision)
		if op.EconomicDate < positionDate {
			prior = append(prior, op)
		}
	}
	sort.Slice(prior, func(i, j int) bool {
		if prior[i].EconomicDate != prior[j].EconomicDate {
			return prior[i].EconomicDate < prior[j].EconomicDate
		}
		if prior[i].Kind != prior[j].Kind {
			return prior[i].Kind < prior[j].Kind
		}
		return prior[i].ID < prior[j].ID
	})
	priorRows := make([]operationTokenRow, 0, len(prior))
	for _, op := range prior {
		priorRows = append(priorRows, operationTokenRow{Kind: op.Kind, ID: op.ID, EconomicDate: op.EconomicDate, AmountCents: op.AmountCents, StateVersion: op.StateVersion})
	}
	priorToken, err := sha256Hex(priorRows)
	if err != nil {
		return nil, "", err
	}
	sort.Slice(decisions, func(i, j int) bool {
		if decisions[i].EconomicDate != decisions[j].EconomicDate {
			return decisions[i].EconomicDate < decisions[j].EconomicDate
		}
		if decisions[i].Kind != decisions[j].Kind {
			return decisions[i].Kind < decisions[j].Kind
		}
		return decisions[i].ID < decisions[j].ID
	})
	return decisions, priorToken, nil
}

type operationTokenRow struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	EconomicDate string `json:"economic_date"`
	AmountCents  int64  `json:"amount_cents"`
	StateVersion string `json:"state_version"`
}

func operationRowsForToken(operations []investmentOperation) []operationTokenRow {
	rows := make([]operationTokenRow, 0, len(operations))
	for _, op := range operations {
		rows = append(rows, operationTokenRow{Kind: op.Kind, ID: op.ID, EconomicDate: op.EconomicDate, AmountCents: op.AmountCents, StateVersion: op.StateVersion})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].EconomicDate != rows[j].EconomicDate {
			return rows[i].EconomicDate < rows[j].EconomicDate
		}
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

// OperationsTokenForDecision is the client-facing snapshot token for the
// operations list rendered on the position form. The writer recomputes it
// inside its transaction and rejects concurrent retroactive changes.
func OperationsTokenForDecision(ctx context.Context, db *sql.DB, workspaceID, investmentID string, asOf time.Time) (string, error) {
	asOfDate := civildate.CivilDateAt(asOf, AppLocation()).String()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	token, err := operationsTokenTx(ctx, tx, workspaceID, investmentID, asOfDate)
	if err != nil {
		if isMissingInvestmentPatrimonyTable(err) {
			return "", nil
		}
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return token, nil
}

func operationsTokenTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, asOfDate string) (string, error) {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM investments WHERE workspace_id=? AND id=?`, workspaceID, investmentID).Scan(&exists); err != nil {
		return "", err
	}
	if exists == 0 {
		return "", ErrInvestmentNotFound
	}
	operations, err := loadInvestmentOperationsTx(ctx, tx, workspaceID, investmentID, asOfDate)
	if err != nil {
		return "", err
	}
	return sha256Hex(operationRowsForToken(operations))
}

func operationsForToken(decisions []investmentOperationDecision) []operationTokenRow {
	rows := make([]operationTokenRow, 0, len(decisions))
	for _, decision := range decisions {
		rows = append(rows, operationTokenRow{Kind: decision.Kind, ID: decision.ID, EconomicDate: decision.EconomicDate, AmountCents: decision.AmountCents, StateVersion: decision.StateVersion})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].EconomicDate != rows[j].EconomicDate {
			return rows[i].EconomicDate < rows[j].EconomicDate
		}
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

func loadInvestmentOperationsTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, asOfDate string) ([]investmentOperation, error) {
	var operations []investmentOperation
	var cancelled int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM investment_cancellations WHERE workspace_id=? AND investment_id=?)
		OR EXISTS(SELECT 1 FROM investment_record_cancellations WHERE workspace_id=? AND investment_id=?)`,
		workspaceID, investmentID, workspaceID, investmentID).Scan(&cancelled); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.purchase_date,p.principal_cents,p.created_at,p.is_initial,
		(SELECT r.id FROM investment_purchase_reversals r WHERE r.workspace_id=p.workspace_id AND r.purchase_id=p.id),
		(SELECT r.economic_date FROM investment_purchase_reversals r WHERE r.workspace_id=p.workspace_id AND r.purchase_id=p.id),
		(SELECT r.confirmed_at FROM investment_purchase_reversals r WHERE r.workspace_id=p.workspace_id AND r.purchase_id=p.id)
		FROM investment_purchases p WHERE p.workspace_id=? AND p.investment_id=? AND p.purchase_date<=? ORDER BY p.purchase_date,p.id`, workspaceID, investmentID, asOfDate)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, date string
		var amount, createdAt, initial int64
		var reversalID, reversalDate sql.NullString
		var reversalAt sql.NullInt64
		if err := rows.Scan(&id, &date, &amount, &createdAt, &initial, &reversalID, &reversalDate, &reversalAt); err != nil {
			rows.Close()
			return nil, err
		}
		// Keep the purchase and its reversal as two net-zero operations. A
		// purchase after the position must not become a subtraction when it is
		// reversed before ever being added. The reversal's recorded time is the
		// confirmation time, not the original purchase time.
		operations = append(operations, investmentOperation{Kind: "PURCHASE", ID: id, EconomicDate: date, AmountCents: amount, StateVersion: fmt.Sprintf("PUR:%s:%d:%d", id, amount, createdAt), CreatedAt: createdAt, Initial: initial == 1})
		if reversalID.Valid && reversalDate.Valid && reversalDate.String <= asOfDate {
			operations = append(operations, investmentOperation{Kind: "REVERSAL", ID: reversalID.String, EconomicDate: reversalDate.String, AmountCents: amount, StateVersion: fmt.Sprintf("REV:%s:%d", reversalID.String, reversalAt.Int64), CreatedAt: reversalAt.Int64})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if cancelled != 0 {
		var id, date string
		var at int64
		err := tx.QueryRowContext(ctx, `SELECT id,economic_date,confirmed_at FROM investment_cancellations WHERE workspace_id=? AND investment_id=?
			UNION ALL SELECT id,economic_date,confirmed_at FROM investment_record_cancellations WHERE workspace_id=? AND investment_id=? ORDER BY 1 LIMIT 1`,
			workspaceID, investmentID, workspaceID, investmentID).Scan(&id, &date, &at)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			var amount int64
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(principal_cents),0) FROM investment_purchases WHERE workspace_id=? AND investment_id=?`, workspaceID, investmentID).Scan(&amount); err != nil {
				return nil, err
			}
			operations = append(operations, investmentOperation{Kind: "CANCELLATION", ID: id, EconomicDate: date, AmountCents: amount, StateVersion: fmt.Sprintf("CAN:%s:%d", id, at), CreatedAt: at})
		}
	}

	wRows, err := tx.QueryContext(ctx, `SELECT w.id,w.withdrawal_date,w.received_cents,w.mode,w.created_at,
		(SELECT a.patrimony_cents FROM investment_settlement_applications a WHERE a.workspace_id=w.workspace_id AND a.investment_id=w.investment_id AND a.withdrawal_id=w.id LIMIT 1),
		(SELECT SUM(principal_cents) FROM investment_withdrawal_allocations x WHERE x.workspace_id=w.workspace_id AND x.investment_id=w.investment_id AND x.withdrawal_id=w.id),
		(SELECT COUNT(*) FROM investment_withdrawal_allocations x WHERE x.workspace_id=w.workspace_id AND x.investment_id=w.investment_id AND x.withdrawal_id=w.id AND x.principal_cents IS NULL)
		FROM investment_withdrawals w WHERE w.workspace_id=? AND w.investment_id=? AND w.withdrawal_date<=? ORDER BY w.withdrawal_date,w.id`, workspaceID, investmentID, asOfDate)
	if err != nil {
		return nil, err
	}
	for wRows.Next() {
		var id, date, mode string
		var received, createdAt int64
		var patrimony, allocated sql.NullInt64
		var unknown int
		if err := wRows.Scan(&id, &date, &received, &mode, &createdAt, &patrimony, &allocated, &unknown); err != nil {
			wRows.Close()
			return nil, err
		}
		version := fmt.Sprintf("WDR:%s:%d:%s", id, received, mode)
		if patrimony.Valid {
			version = fmt.Sprintf("C2A:%d", patrimony.Int64)
		}
		op := investmentOperation{Kind: "WITHDRAWAL", ID: id, EconomicDate: date, AmountCents: received, StateVersion: version, WithdrawalMode: mode, CreatedAt: createdAt, PrincipalUnknown: unknown > 0}
		if patrimony.Valid {
			value := patrimony.Int64
			op.PatrimonyCents = &value
			op.AmountCents = value
		}
		if allocated.Valid {
			value := allocated.Int64
			op.PrincipalCents = &value
		}
		operations = append(operations, op)
	}
	if err := wRows.Err(); err != nil {
		wRows.Close()
		return nil, err
	}
	wRows.Close()
	return operations, nil
}

// InvestmentOperationView is the minimal form representation of an operation
// that can be included or excluded from a manual position.
type InvestmentOperationView struct {
	Kind         string
	ID           string
	EconomicDate string
	RecordedDate string
	AmountCents  int64
	Label        string
	Included     bool
	Initial      bool
}

func ListInvestmentOperationsForDecision(ctx context.Context, db *sql.DB, workspaceID, investmentID string, asOf time.Time) ([]InvestmentOperationView, error) {
	asOfDate := civildate.CivilDateAt(asOf, AppLocation()).String()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	operations, err := loadInvestmentOperationsTx(ctx, tx, workspaceID, investmentID, asOfDate)
	if err != nil {
		if isMissingInvestmentPatrimonyTable(err) {
			return nil, nil
		}
		return nil, err
	}
	result := make([]InvestmentOperationView, 0, len(operations))
	for _, op := range operations {
		date := serviceDateLabel(op.EconomicDate)
		label := op.Kind + " de " + date
		switch op.Kind {
		case "PURCHASE":
			label = "Compra de " + date
		case "WITHDRAWAL":
			label = "Retirada de " + date
		case "REVERSAL":
			label = "Estorno de compra de " + date
		case "CANCELLATION":
			label = "Cancelamento de " + date
		}
		result = append(result, InvestmentOperationView{
			Kind: op.Kind, ID: op.ID, EconomicDate: op.EconomicDate,
			RecordedDate: civilDateFromUnix(op.CreatedAt), AmountCents: op.AmountCents,
			Label: label, Included: true, Initial: op.Initial,
		})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// ErrInvestmentOperationDecisionMissing is returned when a same-day operation
// has no explicit inclusion decision.
var ErrInvestmentOperationDecisionMissing = errors.New("operação na mesma data do valor exige decisão de inclusão")

// refreshValuationClosureTx appends a new closure version when a settlement
// changes the evidence of an operation already represented by a sealed
// position. The manual position and the schema-75 seal are never touched.
func refreshValuationClosureTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, valuationID, actingUserID string) error {
	var valuationDate string
	var amountCents int64
	err := tx.QueryRowContext(ctx, `SELECT valuation_date,amount_cents FROM investment_valuations
		WHERE workspace_id=? AND investment_id=? AND id=?`, workspaceID, investmentID, valuationID).Scan(&valuationDate, &amountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var decisionsJSON, storedPrior string
	err = tx.QueryRowContext(ctx, `SELECT operation_decisions_json,prior_operations_token FROM investment_valuation_closures
		WHERE workspace_id=? AND investment_id=? AND valuation_id=? ORDER BY version DESC LIMIT 1`, workspaceID, investmentID, valuationID).
		Scan(&decisionsJSON, &storedPrior)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var stored []investmentOperationDecision
	if err := json.Unmarshal([]byte(decisionsJSON), &stored); err != nil {
		return err
	}
	operations, err := loadInvestmentOperationsTx(ctx, tx, workspaceID, investmentID, valuationDate)
	if err != nil {
		return err
	}
	current := operationsUpTo(operations, valuationDate)
	if len(current) != len(stored) {
		return ErrInvestmentClosureChanged
	}
	currentByKey := map[string]investmentOperation{}
	for _, op := range current {
		currentByKey[op.Kind+"|"+op.ID] = op
	}
	provided := make([]InvestmentOperationDecisionInput, 0, len(stored))
	for _, decision := range stored {
		op, ok := currentByKey[decision.Kind+"|"+decision.ID]
		if !ok {
			return ErrInvestmentClosureChanged
		}
		if decision.StateVersion != op.StateVersion || decision.AmountCents != op.AmountCents {
			// The only automatic transition is the C2A evidence replacing the
			// provisional withdrawal receipt for an already represented event.
			if decision.Kind != "WITHDRAWAL" || !strings.HasPrefix(decision.StateVersion, "WDR:") || !strings.HasPrefix(op.StateVersion, "C2A:") {
				return ErrInvestmentClosureChanged
			}
		}
		if decision.Decided {
			provided = append(provided, InvestmentOperationDecisionInput{Kind: decision.Kind, ID: decision.ID, Included: decision.Included})
		}
	}
	return writeValuationClosureTx(ctx, tx, workspaceID, investmentID, valuationID, valuationDate, amountCents, actingUserID, uuid.NewString(), provided, false, storedPrior)
}

// writeValuationClosureTx persists the mandatory append-only closure for a new
// or corrected manual position. A repeated save with the same evidence is
// idempotent and does not create a new version.
func writeValuationClosureTx(ctx context.Context, tx *sql.Tx, workspaceID, investmentID, valuationID, valuationDate string, amountCents int64, actingUserID, requestID string, provided []InvestmentOperationDecisionInput, implicitSameDay bool, expectedPriorToken string) error {
	operations, err := loadInvestmentOperationsTx(ctx, tx, workspaceID, investmentID, valuationDate)
	if err != nil {
		return err
	}
	relevant := operationsUpTo(operations, valuationDate)
	providedMap := map[string]bool{}
	for _, decision := range provided {
		providedMap[decision.Kind+"|"+decision.ID] = decision.Included
	}
	decisions, priorToken, err := buildOperationDecisions(relevant, valuationDate, providedMap)
	if err != nil {
		return err
	}
	if expectedPriorToken != "" && expectedPriorToken != priorToken {
		return ErrInvestmentClosureChanged
	}
	if implicitSameDay {
		// The final redemption amount is a whole-lot observation: same-day
		// operations are represented by it by construction, not by timestamp.
		for i := range decisions {
			if !decisions[i].Decided {
				decisions[i].Included = true
				decisions[i].Decided = true
				decisions[i].Evidence = "REDEEM_FINAL_POSITION"
			}
		}
	}
	evidence := valuationClosureEvidence{Version: 1, WorkspaceID: workspaceID, InvestmentID: investmentID, ValuationID: valuationID, ValuationDate: valuationDate, PositionAmountCents: amountCents, PriorOperationsToken: priorToken, Operations: decisions}
	fingerprint, err := closureFingerprint(evidence)
	if err != nil {
		return err
	}
	var existingFingerprint string
	var existingVersion int64
	err = tx.QueryRowContext(ctx, `SELECT operations_fingerprint,version FROM investment_valuation_closures WHERE workspace_id=? AND investment_id=? AND valuation_id=? ORDER BY version DESC LIMIT 1`, workspaceID, investmentID, valuationID).Scan(&existingFingerprint, &existingVersion)
	if err == nil && existingFingerprint == fingerprint {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if requestID == "" {
		requestID = uuid.NewString()
	}
	if _, err := uuid.Parse(requestID); err != nil {
		requestID = uuid.NewString()
	}
	rawEvidence, err := json.Marshal(evidence)
	if err != nil {
		return err
	}
	rawDecisions, err := json.Marshal(decisions)
	if err != nil {
		return err
	}
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM investment_valuation_closures WHERE workspace_id=? AND investment_id=? AND valuation_id=?`, workspaceID, investmentID, valuationID).Scan(&version); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO investment_valuation_closures
		(workspace_id,investment_id,valuation_id,version,id,position_amount_cents,prior_operations_token,operation_decisions_json,operations_fingerprint,evidence_json,confirmed_by,confirmed_at,request_id)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,unixepoch(),?)`,
		workspaceID, investmentID, valuationID, version, uuid.NewString(), amountCents, priorToken, string(rawDecisions), fingerprint, string(rawEvidence), actingUserID, requestID)
	return err
}
