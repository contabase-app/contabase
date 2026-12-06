package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/contabase-app/contabase/internal/database"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/google/uuid"
)

func b11bFundedDB(t *testing.T) (*database.RuntimeDBs, models.Investment) {
	t.Helper()
	pools, err := database.OpenRuntimeDBs(databaseFilePath(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pools.Close() })
	seedInvestmentServiceFixtures(t, pools.DB)
	exec(t, pools.Immediate, `UPDATE accounts SET initial_balance=10000000,current_balance=10000000 WHERE id='acc-checking-a'`)
	inv, err := CreateInvestment(context.Background(), pools.Immediate, CreateInvestmentInput{
		WorkspaceID: "ws-a", AccountID: "acc-inv-a", SourceAccountID: "acc-checking-a", CreatedBy: "user-a",
		RequestID: uuid.NewString(), Name: "CDB Financiado", Institution: "Banco X", Kind: "CDB",
		PrincipalCents: 100000, TaxRegime: models.InvestmentTaxRegimeIRRegressivo, AppliedDate: "2026-01-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	return pools, inv
}

func b11bValuation(t *testing.T, db *sql.DB, inv models.Investment, date string, amount int64, decisions []InvestmentOperationDecisionInput) models.InvestmentValuation {
	t.Helper()
	token, err := OperationsTokenForDecision(context.Background(), db, inv.WorkspaceID, inv.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	row, err := UpsertInvestmentValuationWithClosure(context.Background(), db, UpsertInvestmentValuationInput{
		WorkspaceID: inv.WorkspaceID, InvestmentID: inv.ID, ActingUserID: inv.CreatedBy,
		ValuationDate: date, AmountCents: amount,
	}, decisions, uuid.NewString(), token)
	if err != nil {
		t.Fatalf("valuation %s: %v", date, err)
	}
	return row
}

func b11bPurchase(t *testing.T, db *sql.DB, inv models.Investment, date string, amount int64) models.InvestmentPurchase {
	t.Helper()
	purchase, err := CreateInvestmentPurchase(context.Background(), db, CreateInvestmentPurchaseInput{
		WorkspaceID: inv.WorkspaceID, InvestmentID: inv.ID, CreatedBy: inv.CreatedBy,
		RequestID: uuid.NewString(), PurchaseDate: date, PrincipalCents: amount,
		NoteReference: "B11-B", Kind: "CDB", TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
	})
	if err != nil {
		t.Fatalf("purchase %s: %v", date, err)
	}
	return purchase
}

func b11bDecisions(t *testing.T, db *sql.DB, inv models.Investment, asOf string, overrides map[string]bool) []InvestmentOperationDecisionInput {
	t.Helper()
	asOfTime, err := time.ParseInLocation("2006-01-02", asOf, AppLocation())
	if err != nil {
		t.Fatal(err)
	}
	operations, err := ListInvestmentOperationsForDecision(context.Background(), db, inv.WorkspaceID, inv.ID, asOfTime)
	if err != nil {
		t.Fatal(err)
	}
	decisions := make([]InvestmentOperationDecisionInput, 0, len(operations))
	for _, op := range operations {
		included := true
		if value, ok := overrides[op.Kind+"|"+op.ID]; ok {
			included = value
		}
		decisions = append(decisions, InvestmentOperationDecisionInput{Kind: op.Kind, ID: op.ID, Included: included})
	}
	return decisions
}

func b11bEvaluate(t *testing.T, db *sql.DB, workspaceID, accountID string, asOf string) InvestmentPositionEvaluation {
	t.Helper()
	positions := b11bPositions(t, db, workspaceID, accountID, asOf)
	if len(positions) != 1 {
		t.Fatalf("positions=%d, want 1", len(positions))
	}
	return positions[0]
}

func b11bEvaluateInvestment(t *testing.T, db *sql.DB, workspaceID, accountID, investmentID, asOf string) InvestmentPositionEvaluation {
	t.Helper()
	for _, position := range b11bPositions(t, db, workspaceID, accountID, asOf) {
		if position.InvestmentID == investmentID {
			return position
		}
	}
	t.Fatalf("investment %s missing from evaluation", investmentID)
	return InvestmentPositionEvaluation{}
}

func b11bPositions(t *testing.T, db *sql.DB, workspaceID, accountID, asOf string) []InvestmentPositionEvaluation {
	t.Helper()
	date, err := time.ParseInLocation("2006-01-02", asOf, AppLocation())
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	positions, err := EvaluateAccountPatrimonyTx(context.Background(), tx, workspaceID, accountID, date)
	if err != nil {
		t.Fatal(err)
	}
	return positions
}

func b11bConfirmCoverage(t *testing.T, db *sql.DB, workspaceID, accountID, userID string) {
	t.Helper()
	now := time.Now()
	candidate, err := CandidateAccountCoverage(context.Background(), db, workspaceID, accountID, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConfirmAccountCoverage(context.Background(), db, workspaceID, accountID, userID, uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatalf("confirm coverage: %v (candidate status %s)", err, candidate.Status)
	}
}

func b11bDisplay(t *testing.T, db *sql.DB, workspaceID string) WorkspaceDisplayPositions {
	t.Helper()
	display, err := ResolveWorkspaceDisplayPositions(context.Background(), db, workspaceID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return display
}

func TestB11BScenarioPostContributionAdjustsPatrimony(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	ctx := context.Background()
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bPurchase(t, pools.Immediate, inv, "2026-03-01", 15000)

	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-03-02")
	if !evaluation.Available || evaluation.ValueCents != 123400 || evaluation.RegisteredCents != 108400 {
		t.Fatalf("scenario A evaluation=%+v", evaluation)
	}
	if evaluation.PrincipalCents != 115000 {
		t.Fatalf("principal=%d want 115000", evaluation.PrincipalCents)
	}
	var transactions, adjustments int
	if err := pools.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions`).Scan(&transactions); err != nil {
		t.Fatal(err)
	}
	if err := pools.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_balance_adjustments`).Scan(&adjustments); err != nil {
		t.Fatal(err)
	}
	if transactions != 0 || adjustments != 0 {
		t.Fatalf("patrimony created financial movements: transactions=%d adjustments=%d", transactions, adjustments)
	}
}

func TestB11BLegacyPositionWithoutClosureIsRecognized(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	exec(t, pools.Immediate, `UPDATE accounts SET initial_balance=200000,current_balance=200000 WHERE id='acc-inv-a'`)
	insertValuationRow(t, pools.Immediate, "legacy-position", "ws-a", inv.ID, "2026-02-01", 108400)

	// The initial purchase predates the manual observation. A legacy row without
	// the Beta 11 closure must still be usable as the user's declared snapshot.
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if !evaluation.Available || evaluation.ValueCents != 108400 || evaluation.RegisteredCents != 108400 {
		t.Fatalf("legacy position evaluation=%+v", evaluation)
	}
	if evaluation.Status != InvestmentPositionRegistered {
		t.Fatalf("legacy position status=%s", evaluation.Status)
	}
	if evaluation.PrincipalCents != 100000 {
		t.Fatalf("legacy principal=%d", evaluation.PrincipalCents)
	}
	if closures := countRows(t, pools.DB, `SELECT COUNT(*) FROM investment_valuation_closures`); closures != 0 {
		t.Fatalf("legacy read fabricated %d closure(s)", closures)
	}

	// A contribution after the observation is added exactly once, without
	// rewriting the manual row.
	b11bPurchase(t, pools.Immediate, inv, "2026-03-01", 15000)
	evaluation = b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-03-02")
	if !evaluation.Available || evaluation.ValueCents != 123400 || evaluation.RegisteredCents != 108400 {
		t.Fatalf("legacy adjusted evaluation=%+v", evaluation)
	}
	if evaluation.Status != InvestmentPositionAdjusted {
		t.Fatalf("legacy adjusted status=%s", evaluation.Status)
	}
	if closures := countRows(t, pools.DB, `SELECT COUNT(*) FROM investment_valuation_closures`); closures != 0 {
		t.Fatalf("legacy adjustment fabricated %d closure(s)", closures)
	}

	// The portfolio and type distribution use the recognized positions even
	// before the account coverage is confirmed; the account itself keeps the
	// financial source and must not add both bases.
	evaluations, err := ReadWorkspaceInvestmentEvaluations(context.Background(), pools.DB, "ws-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	portfolio, err := evaluations.Portfolio()
	if err != nil {
		t.Fatal(err)
	}
	if portfolio.ConfirmedCount != 1 || portfolio.ConfirmedValue != 123400 || portfolio.Types["CDB"] != 123400 {
		t.Fatalf("legacy portfolio=%+v", portfolio)
	}
	account := evaluations.ByAccount[inv.AccountID]
	if account.EffectiveSource != InvestmentValuationSourceFinancial || account.ValueCents != account.FinancialCents {
		t.Fatalf("unconfirmed coverage must stay financial: %+v", account)
	}
	other, err := ReadWorkspaceInvestmentEvaluations(context.Background(), pools.DB, "ws-b", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Investments) != 0 {
		t.Fatalf("workspace isolation leaked %d investment(s)", len(other.Investments))
	}
	counters := queryScalar(t, pools.DB, `SELECT (SELECT COUNT(*) FROM transactions)||':'||(SELECT COUNT(*) FROM account_balance_adjustments)||':'||(SELECT current_balance FROM accounts WHERE id='acc-inv-a')`)
	if counters != "0:0:200000" {
		t.Fatalf("legacy evaluation changed financial state: %s", counters)
	}
}

func TestB11BLegacyPositionSameDayOperationRequiresDecision(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	insertValuationRow(t, pools.Immediate, "legacy-same-day", "ws-a", inv.ID, inv.AppliedDate, 100000)
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if evaluation.Available || !strings.Contains(evaluation.Reason, "mesma data") {
		t.Fatalf("same-day legacy evaluation=%+v", evaluation)
	}
	if closures := countRows(t, pools.DB, `SELECT COUNT(*) FROM investment_valuation_closures`); closures != 0 {
		t.Fatalf("ambiguous legacy read fabricated %d closure(s)", closures)
	}
}

func TestB11BLegacyPositionWithUnsettledWithdrawalIsUnavailable(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	insertValuationRow(t, pools.Immediate, "legacy-withdrawal", "ws-a", inv.ID, "2026-02-01", 120000)
	if _, err := CreateInvestmentWithdrawal(context.Background(), pools.Immediate, CreateInvestmentWithdrawalInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		WithdrawalDate: "2026-03-01", Mode: InvestmentWithdrawalPartial, Note: "Resgate sem C2A", ReceivedCents: 20000,
		Allocations: []models.InvestmentWithdrawalAllocation{{PurchaseID: "initial:" + inv.ID, ReceivedCents: 20000, PrincipalCents: withdrawalPrincipal(20000)}},
	}); err != nil {
		t.Fatal(err)
	}
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-03-02")
	if evaluation.Available || !strings.Contains(evaluation.Reason, "C2A") {
		t.Fatalf("legacy withdrawal evaluation=%+v", evaluation)
	}
}

func TestB11BScenarioNewPositionDoesNotReaddContribution(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bPurchase(t, pools.Immediate, inv, "2026-03-01", 15000)
	b11bValuation(t, pools.Immediate, inv, "2026-04-01", 125100, b11bDecisions(t, pools.DB, inv, "2026-04-01", nil))

	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-04-02")
	if !evaluation.Available || evaluation.ValueCents != 125100 {
		t.Fatalf("scenario B evaluation=%+v", evaluation)
	}
}

func TestB11BPriorInitialApplicationNeedsNoDecision(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if !evaluation.Available || evaluation.ValueCents != 108400 {
		t.Fatalf("prior initial application evaluation=%+v", evaluation)
	}
}

func TestB11BPriorRecordedContributionIsIncludedAutomatically(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	recordedAt := time.Date(2026, 1, 25, 12, 0, 0, 0, time.UTC).Unix()
	exec(t, pools.Immediate, `INSERT INTO investment_purchases (
		id,workspace_id,investment_id,purchase_date,principal_cents,note_reference,kind,institution,
		tax_regime,conditions_note,conditions_source,is_initial,created_by,created_at
	) VALUES ('prior-recorded','ws-a',?,'2026-01-20',15000,'','CDB','Banco X','IR_REGRESSIVO','','RECORDED',0,'user-a',?)`, inv.ID, recordedAt)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)

	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if !evaluation.Available || evaluation.ValueCents != 100000 || evaluation.PrincipalCents != 115000 {
		t.Fatalf("prior recorded contribution evaluation=%+v", evaluation)
	}
	var decisionsJSON string
	if err := pools.DB.QueryRow(`SELECT operation_decisions_json FROM investment_valuation_closures
		WHERE workspace_id='ws-a' AND investment_id=? ORDER BY version DESC LIMIT 1`, inv.ID).Scan(&decisionsJSON); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(decisionsJSON, `"evidence":"UNDECIDED"`) {
		t.Fatalf("prior recorded contribution was treated as ambiguous: %s", decisionsJSON)
	}
}

func TestB11BRetroactivePriorOperationRequiresExplicitDecision(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bPurchase(t, pools.Immediate, inv, "2026-01-20", 15000)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)

	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if evaluation.Available {
		t.Fatalf("retroactive prior contribution was silently included: %+v", evaluation)
	}
	var decisionsJSON string
	if err := pools.DB.QueryRow(`SELECT operation_decisions_json FROM investment_valuation_closures
		WHERE workspace_id='ws-a' AND investment_id=? ORDER BY version DESC LIMIT 1`, inv.ID).Scan(&decisionsJSON); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(decisionsJSON, `"evidence":"UNDECIDED"`) {
		t.Fatalf("retroactive prior contribution was not recorded as undecided: %s", decisionsJSON)
	}

	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, b11bDecisions(t, pools.DB, inv, "2026-02-01", nil))
	evaluation = b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if !evaluation.Available || evaluation.ValueCents != 100000 {
		t.Fatalf("explicit retroactive decision evaluation=%+v", evaluation)
	}
}

func TestB11BSameDayAndRetroactiveDecisions(t *testing.T) {
	t.Run("same-day-included", func(t *testing.T) {
		pools, _, inv := newInvestmentLifecycleDB(t)
		purchase := b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
		decisions := b11bDecisions(t, pools.DB, inv, "2026-02-01", map[string]bool{"PURCHASE|" + purchase.ID: true})
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 115300, decisions)
		evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if !evaluation.Available || evaluation.ValueCents != 115300 {
			t.Fatalf("scenario C evaluation=%+v", evaluation)
		}
	})
	t.Run("same-day-excluded", func(t *testing.T) {
		pools, _, inv := newInvestmentLifecycleDB(t)
		purchase := b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
		decisions := b11bDecisions(t, pools.DB, inv, "2026-02-01", map[string]bool{"PURCHASE|" + purchase.ID: false})
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, decisions)
		evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if !evaluation.Available || evaluation.ValueCents != 115000 {
			t.Fatalf("scenario D evaluation=%+v", evaluation)
		}
	})
	t.Run("same-day-undecided-is-unavailable", func(t *testing.T) {
		pools, _, inv := newInvestmentLifecycleDB(t)
		b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)
		evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if evaluation.Available || evaluation.Status != InvestmentPositionUnavailable {
			t.Fatalf("scenario G evaluation=%+v", evaluation)
		}
	})
	t.Run("retroactive-excluded-after-regularization", func(t *testing.T) {
		pools, _, inv := newInvestmentLifecycleDB(t)
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)
		purchase := b11bPurchase(t, pools.Immediate, inv, "2026-01-20", 15000)
		evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if evaluation.Available {
			t.Fatalf("retroactive operation did not invalidate closure: %+v", evaluation)
		}
		decisions := b11bDecisions(t, pools.DB, inv, "2026-02-01", map[string]bool{"PURCHASE|" + purchase.ID: false})
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, decisions)
		evaluation = b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if !evaluation.Available || evaluation.ValueCents != 115000 {
			t.Fatalf("scenario E evaluation=%+v", evaluation)
		}
	})
	t.Run("retroactive-included", func(t *testing.T) {
		pools, _, inv := newInvestmentLifecycleDB(t)
		purchase := b11bPurchase(t, pools.Immediate, inv, "2026-01-20", 15000)
		decisions := b11bDecisions(t, pools.DB, inv, "2026-02-01", map[string]bool{"PURCHASE|" + purchase.ID: true})
		b11bValuation(t, pools.Immediate, inv, "2026-02-01", 115000, decisions)
		evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
		if !evaluation.Available || evaluation.ValueCents != 115000 {
			t.Fatalf("scenario F evaluation=%+v", evaluation)
		}
	})
}

func TestB11BReversalAfterPositionHasNetZeroEffect(t *testing.T) {
	for _, funded := range []bool{false, true} {
		name := "record-only"
		if funded {
			name = "funded"
		}
		t.Run(name, func(t *testing.T) {
			var pools *database.RuntimeDBs
			var inv models.Investment
			if funded {
				pools, inv = b11bFundedDB(t)
			} else {
				pools, _, inv = newInvestmentLifecycleDB(t)
			}
			b11bValuation(t, pools.Immediate, inv, "2026-01-20", 100000, nil)
			var purchase models.InvestmentPurchase
			if funded {
				var err error
				purchase, err = CreateInvestmentPurchase(context.Background(), pools.Immediate, CreateInvestmentPurchaseInput{
					WorkspaceID: inv.WorkspaceID, InvestmentID: inv.ID, CreatedBy: inv.CreatedBy, RequestID: uuid.NewString(),
					SourceAccountID: "acc-checking-a", PurchaseDate: "2026-02-01", PrincipalCents: 15000,
					Kind: "CDB", TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
				})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				purchase = b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
			}
			today := civilToday()
			before := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, today)
			if !before.Available || before.ValueCents != 115000 {
				t.Fatalf("before reversal=%+v", before)
			}
			requestID := uuid.NewString()
			reason := "estorno de compra posterior à posição"
			preview, err := PreviewInvestmentPurchaseReversal(context.Background(), pools.DB, InvestmentReversalPreviewInput{
				WorkspaceID: "ws-a", InvestmentID: inv.ID, PurchaseID: purchase.ID,
				ActingUserID: "user-a", RequestID: requestID, Reason: reason, Location: AppLocation(),
			})
			if err != nil {
				t.Fatal(err)
			}
			if !preview.Eligible {
				t.Fatalf("reversal preview blockers=%v", preview.Blockers)
			}
			if _, err := ReverseInvestmentPurchase(context.Background(), pools.Immediate, ReverseInvestmentPurchaseInput{
				WorkspaceID: "ws-a", InvestmentID: inv.ID, PurchaseID: purchase.ID,
				CreatedBy: "user-a", RequestID: requestID, Reason: reason, PreviewToken: preview.PreviewToken,
				ExpectedSourceVersion: preview.OriginBalanceVersion, ExpectedInvestmentVersion: preview.InvestmentBalanceVersion,
			}); err != nil {
				t.Fatal(err)
			}
			beforeReversalDate := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-15")
			if !beforeReversalDate.Available || beforeReversalDate.ValueCents != 115000 || beforeReversalDate.PrincipalCents != 115000 {
				t.Fatalf("reversal leaked into an earlier cutoff: %+v", beforeReversalDate)
			}
			for i := 0; i < 3; i++ {
				after := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, civilToday())
				if !after.Available || after.ValueCents != 100000 || after.PrincipalCents != 100000 {
					t.Fatalf("after reversal #%d=%+v", i, after)
				}
			}
		})
	}
}

func TestB11BNoPositionEstimatesEligiblePrincipal(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-01")
	if !evaluation.Available || !evaluation.UsesEstimate || evaluation.ValueCents != 100000 {
		t.Fatalf("scenario I evaluation=%+v", evaluation)
	}
}

func TestB11BNoPositionUsesRemainingEligiblePrincipal(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	if _, err := CreateInvestmentWithdrawal(context.Background(), pools.Immediate, CreateInvestmentWithdrawalInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		WithdrawalDate: "2026-02-01", Mode: InvestmentWithdrawalPartial, Note: "Retirada sintética", ReceivedCents: 20000,
		Allocations: []models.InvestmentWithdrawalAllocation{{PurchaseID: "initial:" + inv.ID, ReceivedCents: 20000, PrincipalCents: withdrawalPrincipal(20000)}},
	}); err != nil {
		t.Fatal(err)
	}
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-02")
	if !evaluation.Available || !evaluation.UsesEstimate || evaluation.ValueCents != 80000 {
		t.Fatalf("estimate with withdrawal=%+v", evaluation)
	}
}

func TestB11BCancelledApplicationIsExcludedFromActivePatrimony(t *testing.T) {
	pools, _, first := newInvestmentLifecycleDB(t)
	second, err := CreateInvestment(context.Background(), pools.Immediate, CreateInvestmentInput{
		WorkspaceID: "ws-a", AccountID: first.AccountID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		Name: "LCI ativa", Kind: "LCI", PrincipalCents: 50000,
		TaxRegime: models.InvestmentTaxRegimeIsentoPF, AppliedDate: "2026-01-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	requestID := uuid.NewString()
	reason := "cancelamento sintético"
	preview, err := PreviewInvestmentRecordCancellation(context.Background(), pools.DB, InvestmentRecordCancellationPreviewInput{
		WorkspaceID: "ws-a", InvestmentID: first.ID, ActingUserID: "user-a", RequestID: requestID, Reason: reason, Location: AppLocation(),
	})
	if err != nil || !preview.Eligible {
		t.Fatalf("cancel preview=%+v err=%v", preview, err)
	}
	if _, err := CancelInvestmentRecord(context.Background(), pools.Immediate, CancelInvestmentRecordInput{
		WorkspaceID: "ws-a", InvestmentID: first.ID, CreatedBy: "user-a", RequestID: requestID,
		Reason: reason, PreviewToken: preview.PreviewToken, ExpectedInvestmentVersion: preview.InvestmentBalanceVersion,
	}); err != nil {
		t.Fatal(err)
	}
	positions, err := EvaluateAccountPatrimonyTx(context.Background(), mustReadTx(t, pools.DB), "ws-a", first.AccountID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].InvestmentID != second.ID {
		t.Fatalf("cancelled application remained active: %+v", positions)
	}
}

func mustReadTx(t *testing.T, db *sql.DB) *sql.Tx {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func TestB11BHistoricalReversalAllowsNewCoverageAndActiveReversalInvalidates(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	purchase := b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	requestID := uuid.NewString()
	reason := "estorno histórico"
	preview, err := PreviewInvestmentPurchaseReversal(context.Background(), pools.DB, InvestmentReversalPreviewInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, PurchaseID: purchase.ID,
		ActingUserID: "user-a", RequestID: requestID, Reason: reason, Location: AppLocation(),
	})
	if err != nil || !preview.Eligible {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := ReverseInvestmentPurchase(context.Background(), pools.Immediate, ReverseInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, PurchaseID: purchase.ID, CreatedBy: "user-a",
		RequestID: requestID, Reason: reason, PreviewToken: preview.PreviewToken,
		ExpectedSourceVersion: preview.OriginBalanceVersion, ExpectedInvestmentVersion: preview.InvestmentBalanceVersion,
	}); err != nil {
		t.Fatal(err)
	}
	tx := mustReadTx(t, pools.DB)
	stale, err := ReadAccountCoverageTx(context.Background(), tx, "ws-a", inv.AccountID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback()
	if stale.Status == InvestmentCoverageIntegral {
		t.Fatalf("reversal after confirmation did not invalidate: %+v", stale)
	}
	candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", inv.AccountID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status != InvestmentCoverageIntegral || len(candidate.Evidence.Breaks) != 0 {
		t.Fatalf("historical reversal still blocks a new declaration: %+v", candidate.Evidence.Breaks)
	}
	if _, err := ConfirmAccountCoverage(context.Background(), pools.Immediate, "ws-a", inv.AccountID, "user-a", uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatal(err)
	}
	tx = mustReadTx(t, pools.DB)
	recovered, err := ReadAccountCoverageTx(context.Background(), tx, "ws-a", inv.AccountID, time.Now())
	if err != nil || recovered.Status != InvestmentCoverageIntegral {
		t.Fatalf("coverage recovery=%+v err=%v", recovered, err)
	}
	_ = tx.Rollback()
}

func TestB11BHistoricalCancellationAllowsNewCoverage(t *testing.T) {
	pools, _, cancelled := newInvestmentLifecycleDB(t)
	active, err := CreateInvestment(context.Background(), pools.Immediate, CreateInvestmentInput{
		WorkspaceID: "ws-a", AccountID: cancelled.AccountID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		Name: "LCI ativa", Kind: "LCI", PrincipalCents: 50000,
		TaxRegime: models.InvestmentTaxRegimeIsentoPF, AppliedDate: "2026-01-10",
	})
	if err != nil {
		t.Fatal(err)
	}
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", cancelled.AccountID, "user-a")
	requestID := uuid.NewString()
	reason := "cancelamento histórico"
	preview, err := PreviewInvestmentRecordCancellation(context.Background(), pools.DB, InvestmentRecordCancellationPreviewInput{
		WorkspaceID: "ws-a", InvestmentID: cancelled.ID, ActingUserID: "user-a", RequestID: requestID, Reason: reason, Location: AppLocation(),
	})
	if err != nil || !preview.Eligible {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := CancelInvestmentRecord(context.Background(), pools.Immediate, CancelInvestmentRecordInput{
		WorkspaceID: "ws-a", InvestmentID: cancelled.ID, CreatedBy: "user-a", RequestID: requestID,
		Reason: reason, PreviewToken: preview.PreviewToken, ExpectedInvestmentVersion: preview.InvestmentBalanceVersion,
	}); err != nil {
		t.Fatal(err)
	}
	tx := mustReadTx(t, pools.DB)
	stale, err := ReadAccountCoverageTx(context.Background(), tx, "ws-a", cancelled.AccountID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback()
	if stale.Status == InvestmentCoverageIntegral {
		t.Fatalf("cancellation after confirmation did not invalidate: %+v", stale)
	}
	candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", cancelled.AccountID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status != InvestmentCoverageIntegral || len(candidate.Evidence.Breaks) != 0 {
		t.Fatalf("historical cancellation blocks new coverage: %+v", candidate.Evidence.Breaks)
	}
	if _, err := ConfirmAccountCoverage(context.Background(), pools.Immediate, "ws-a", cancelled.AccountID, "user-a", uuid.NewString(), "ALL_RESOURCES_REPRESENTED", candidate.Token); err != nil {
		t.Fatal(err)
	}
	tx = mustReadTx(t, pools.DB)
	recovered, err := ReadAccountCoverageTx(context.Background(), tx, "ws-a", cancelled.AccountID, time.Now())
	if err != nil || recovered.Status != InvestmentCoverageIntegral {
		t.Fatalf("coverage recovery=%+v err=%v", recovered, err)
	}
	_ = tx.Rollback()
	positions := b11bPositions(t, pools.DB, "ws-a", cancelled.AccountID, civilToday())
	if len(positions) != 1 || positions[0].InvestmentID != active.ID {
		t.Fatalf("cancelled lot in active positions: %+v", positions)
	}
}

// legacyClosedCoverageDB reproduces the Beta 10 shape: an application closed
// with a final manual position and a registered withdrawal, before Beta 11
// closures existed. The caller chooses the evidence that should remain.
func legacyClosedCoverageDB(t *testing.T, finalCents *int64, withdrawnCents int64, archived bool) *database.RuntimeDBs {
	t.Helper()
	pools, err := database.OpenRuntimeDBs(databaseFilePath(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pools.Close() })
	seedInvestmentServiceFixtures(t, pools.DB)
	inv := mustCreateInvestment(t, pools.Immediate, CreateInvestmentInput{
		WorkspaceID: "ws-a", AccountID: "acc-inv-a", CreatedBy: "user-a", RequestID: uuid.NewString(),
		Name: "Trend Investback", Institution: "XP", Kind: "CDB", PrincipalCents: 20588,
		TaxRegime: models.InvestmentTaxRegimeManual, AppliedDate: "2026-08-03",
	})
	if finalCents != nil {
		insertValuationRow(t, pools.Immediate, "legacy-final", "ws-a", inv.ID, "2026-11-19", *finalCents)
	}
	if withdrawnCents > 0 {
		withdrawalID := uuid.NewString()
		exec(t, pools.Immediate, `INSERT INTO investment_withdrawals (
			id,workspace_id,investment_id,withdrawal_date,received_cents,mode,created_by,request_id,note,created_at
		) VALUES (?, 'ws-a', ?, '2026-11-19', ?, 'PARTIAL', 'user-a', ?, '', 400)`,
			withdrawalID, inv.ID, withdrawnCents, uuid.NewString())
		exec(t, pools.Immediate, `INSERT INTO investment_withdrawal_allocations (
			workspace_id,investment_id,withdrawal_id,purchase_id,received_cents,principal_cents,closes_purchase
		) VALUES ('ws-a', ?, ?, ?, ?, 0, 0)`,
			inv.ID, withdrawalID, "initial:"+inv.ID, withdrawnCents)
	}
	archivedAt := any(nil)
	if archived {
		archivedAt = int64(400)
	}
	exec(t, pools.Immediate, `UPDATE investments
		SET status='RESGATADA', redeemed_date='2026-11-19', redeemed_by='user-a', archived_at=?
		WHERE workspace_id='ws-a' AND id=?`, archivedAt, inv.ID)
	return pools
}

func TestB11BLegacyClosedApplicationCoverageEvidence(t *testing.T) {
	final := func(value int64) *int64 { return &value }
	cases := []struct {
		name           string
		final          *int64
		withdrawn      int64
		archived       bool
		archivedActive bool
		wantStatus     string
	}{
		{name: "integralmente resgatada com posição final recebida", final: final(21424), withdrawn: 21424, wantStatus: InvestmentCoverageIntegral},
		{name: "posição final remanescente", final: final(21424), withdrawn: 1000, wantStatus: InvestmentCoveragePartial},
		{name: "resgate legado sem posição final informada", withdrawn: 21424, wantStatus: InvestmentCoveragePartial},
		{name: "arquivada sem patrimônio remanescente", final: final(0), archived: true, wantStatus: InvestmentCoverageIntegral},
		{name: "arquivada com patrimônio remanescente", final: final(5000), archived: true, wantStatus: InvestmentCoveragePartial},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pools := legacyClosedCoverageDB(t, tc.final, tc.withdrawn, tc.archived)
			candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", "acc-inv-a", time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if candidate.Status != tc.wantStatus {
				t.Fatalf("status=%s breaks=%+v missing=%+v, want %s", candidate.Status, candidate.Evidence.Breaks, candidate.Evidence.MissingLinks, tc.wantStatus)
			}
			if tc.wantStatus == InvestmentCoverageIntegral && (len(candidate.Evidence.Breaks) != 0 || len(candidate.Evidence.MissingLinks) != 0) {
				t.Fatalf("closed application still blocks coverage: breaks=%+v missing=%+v", candidate.Evidence.Breaks, candidate.Evidence.MissingLinks)
			}
			if tc.wantStatus == InvestmentCoveragePartial && len(candidate.Evidence.Breaks) == 0 {
				t.Fatal("remaining patrimonio or missing evidence did not produce a coverage break")
			}
			if closures := countRows(t, pools.DB, `SELECT COUNT(*) FROM investment_valuation_closures`); closures != 0 {
				t.Fatalf("legacy coverage fabricated %d closure(s)", closures)
			}
		})
	}
}

func TestB11BLegacyClosedEqualityAloneDoesNotRepresent(t *testing.T) {
	pools := legacyClosedCoverageDB(t, func() *int64 { v := int64(21424); return &v }(), 21424, false)
	var investmentID string
	if err := pools.DB.QueryRow(`SELECT id FROM investments WHERE workspace_id='ws-a'`).Scan(&investmentID); err != nil {
		t.Fatal(err)
	}
	exec(t, pools.Immediate, `UPDATE investments SET status='ATIVA', redeemed_date=NULL, redeemed_by=NULL WHERE workspace_id='ws-a' AND id=?`, investmentID)
	exec(t, pools.Immediate, `DELETE FROM investment_valuations WHERE workspace_id='ws-a' AND investment_id=?`, investmentID)
	insertValuationRow(t, pools.Immediate, "legacy-final", "ws-a", investmentID, "2026-11-18", 21424)
	exec(t, pools.Immediate, `UPDATE investments SET status='RESGATADA', redeemed_date='2026-11-19', redeemed_by='user-a' WHERE workspace_id='ws-a' AND id=?`, investmentID)
	candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status == InvestmentCoverageIntegral {
		t.Fatalf("equality without closure date was treated as represented: %+v", candidate.Evidence)
	}
}

func TestB11BLegacyClosedLaterPurchaseDoesNotRepresent(t *testing.T) {
	final := int64(21424)
	pools := legacyClosedCoverageDB(t, &final, 21424, false)
	var investmentID string
	if err := pools.DB.QueryRow(`SELECT id FROM investments WHERE workspace_id='ws-a'`).Scan(&investmentID); err != nil {
		t.Fatal(err)
	}
	exec(t, pools.Immediate, `UPDATE investments SET status='ATIVA', redeemed_date=NULL, redeemed_by=NULL WHERE workspace_id='ws-a' AND id=?`, investmentID)
	if _, err := CreateInvestmentPurchase(context.Background(), pools.Immediate, CreateInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: investmentID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		PurchaseDate: "2026-12-01", PrincipalCents: 5000, Kind: "CDB", Institution: "XP",
		TaxRegime: models.InvestmentTaxRegimeManual,
	}); err != nil {
		t.Fatal(err)
	}
	exec(t, pools.Immediate, `UPDATE investments SET status='RESGATADA', redeemed_date='2026-11-19', redeemed_by='user-a' WHERE workspace_id='ws-a' AND id=?`, investmentID)
	candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status == InvestmentCoverageIntegral {
		t.Fatalf("purchase after the last position was ignored: %+v", candidate.Evidence)
	}
}

func TestB11BLegacyClosedMissingAllocationDoesNotRepresent(t *testing.T) {
	final := int64(21424)
	pools := legacyClosedCoverageDB(t, &final, 21424, false)
	exec(t, pools.Immediate, `DELETE FROM investment_withdrawal_allocations WHERE workspace_id='ws-a'`)
	candidate, err := CandidateAccountCoverage(context.Background(), pools.DB, "ws-a", "acc-inv-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if candidate.Status == InvestmentCoverageIntegral {
		t.Fatalf("withdrawal without allocation was treated as represented: %+v", candidate.Evidence)
	}
}

func TestB11BClosureTokenRejectsConcurrentRetroactiveOperation(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	token, err := OperationsTokenForDecision(context.Background(), pools.DB, "ws-a", inv.ID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
	_, err = UpsertInvestmentValuationWithClosure(context.Background(), pools.Immediate, UpsertInvestmentValuationInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, ActingUserID: "user-a", ValuationDate: "2026-03-01", AmountCents: 115000,
	}, nil, uuid.NewString(), token)
	if !errors.Is(err, ErrInvestmentClosureChanged) {
		t.Fatalf("stale operations token err=%v", err)
	}
}

func TestB11BClosureCutoffExcludesPurchaseAfterAsOf(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)
	b11bPurchase(t, pools.Immediate, inv, "2026-03-01", 15000)
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-02-15")
	if !evaluation.Available || evaluation.ValueCents != 100000 || evaluation.PrincipalCents != 100000 {
		t.Fatalf("purchase after cutoff entered evaluation: %+v", evaluation)
	}
}

func TestB11BImplicitSameDayRedeemClosure(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bPurchase(t, pools.Immediate, inv, "2026-02-01", 15000)
	if err := RedeemInvestment(context.Background(), pools.Immediate, RedeemInvestmentInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, ActingUserID: "user-b",
		RedeemedDate: "2026-02-01", FinalAmountCents: 115000,
	}); err != nil {
		t.Fatal(err)
	}
	var decisionsJSON string
	if err := pools.DB.QueryRow(`SELECT c.operation_decisions_json FROM investment_valuation_closures c
		JOIN investment_valuations v ON v.workspace_id=c.workspace_id AND v.investment_id=c.investment_id AND v.id=c.valuation_id
		WHERE c.workspace_id='ws-a' AND c.investment_id=? ORDER BY c.version DESC LIMIT 1`, inv.ID).Scan(&decisionsJSON); err != nil {
		t.Fatal(err)
	}
	var decisions []investmentOperationDecision
	if err := json.Unmarshal([]byte(decisionsJSON), &decisions); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, decision := range decisions {
		if decision.Kind == "PURCHASE" && decision.EconomicDate == "2026-02-01" {
			found = decision.Decided && decision.Included && decision.Evidence == "REDEEM_FINAL_POSITION"
		}
	}
	if !found {
		t.Fatalf("same-day redemption closure not explicit: %s", decisionsJSON)
	}
}

func TestB11BCoverageInvalidationAndFallback(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	exec(t, pools.Immediate, `UPDATE accounts SET initial_balance=108400,current_balance=108400 WHERE id='acc-inv-a'`)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	display := b11bDisplay(t, pools.DB, "ws-a")
	account := display.ByAccount[inv.AccountID]
	if account.Coverage != InvestmentCoverageIntegral || account.EffectiveSource != InvestmentValuationSourcePatrimony || account.ValueCents != 108400 {
		t.Fatalf("integral coverage display=%+v", account)
	}

	// An independent paid income on the investment account changes the
	// financial balance without a represented application.
	tx, err := pools.Immediate.Begin()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC).Unix()
	if _, err := tx.Exec(`INSERT INTO transactions(id,workspace_id,user_id,account_id,type,amount,date,date_civil,paid_at,paid_date_civil,status,effect_mode)
		VALUES('b11b-income','ws-a','user-a',?,'INCOME',10000,?,?,?,?,'paid','STANDARD')`,
		inv.AccountID, at, "2026-02-02", at, "2026-02-02"); err != nil {
		t.Fatal(err)
	}
	if err := ApplyBalanceEffect(tx, "ws-a", "INCOME", "INVESTMENT", "paid", 10000, inv.AccountID, "", at); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	display = b11bDisplay(t, pools.DB, "ws-a")
	account = display.ByAccount[inv.AccountID]
	if account.Coverage == InvestmentCoverageIntegral || account.EffectiveSource != InvestmentValuationSourceFinancial {
		t.Fatalf("independent income kept patrimony: %+v", account)
	}
	if account.ValueCents != 118400 {
		t.Fatalf("financial fallback=%d want 118400", account.ValueCents)
	}
}

func TestB11BFundedPurchaseKeepsCoverageIntegral(t *testing.T) {
	pools, inv := b11bFundedDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	if _, err := CreateInvestmentPurchase(context.Background(), pools.Immediate, CreateInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		SourceAccountID: "acc-checking-a", PurchaseDate: "2026-02-02", PrincipalCents: 15000,
		Kind: "CDB", TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
	}); err != nil {
		t.Fatal(err)
	}
	display := b11bDisplay(t, pools.DB, "ws-a")
	account := display.ByAccount[inv.AccountID]
	if account.Coverage != InvestmentCoverageIntegral || account.EffectiveSource != InvestmentValuationSourcePatrimony {
		t.Fatalf("funded purchase invalidated coverage: %+v", account)
	}
	if account.ValueCents != 123400 {
		t.Fatalf("funded purchase value=%d want 123400", account.ValueCents)
	}
}

func TestB11BRecordOnlyPurchaseAfterConfirmationInvalidates(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	b11bPurchase(t, pools.Immediate, inv, "2026-02-02", 15000)
	display := b11bDisplay(t, pools.DB, "ws-a")
	account := display.ByAccount[inv.AccountID]
	if account.Coverage == InvestmentCoverageIntegral || account.EffectiveSource != InvestmentValuationSourceFinancial {
		t.Fatalf("record-only purchase kept coverage: %+v", account)
	}
}

func TestB11BTransferAndPurchaseDoNotCreateArtificialPatrimony(t *testing.T) {
	pools, inv := b11bFundedDB(t)
	exec(t, pools.Immediate, `UPDATE accounts SET initial_balance=20000,current_balance=20000 WHERE id='acc-checking-a'`)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 100000, nil)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	if _, err := CreateInvestmentPurchase(context.Background(), pools.Immediate, CreateInvestmentPurchaseInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		SourceAccountID: "acc-checking-a", PurchaseDate: "2026-02-02", PrincipalCents: 10000,
		Kind: "CDB", TaxRegime: models.InvestmentTaxRegimeIRRegressivo,
	}); err != nil {
		t.Fatal(err)
	}
	display := b11bDisplay(t, pools.DB, "ws-a")
	if !display.Available || display.TotalCents != 120000 {
		t.Fatalf("scenario J total=%d available=%v accounts=%+v", display.TotalCents, display.Available, display.Accounts)
	}
	if display.ByAccount["acc-checking-a"].ValueCents != 10000 || display.ByAccount[inv.AccountID].ValueCents != 110000 {
		t.Fatalf("scenario J split=%+v", display.ByAccount)
	}
}

func TestB11BExplicitFinancialPreference(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 108400, nil)
	b11bConfirmCoverage(t, pools.Immediate, "ws-a", inv.AccountID, "user-a")
	if err := SetInvestmentAccountValuationSource(context.Background(), pools.Immediate, "ws-a", inv.ID, "user-a", InvestmentValuationSourceFinancial); err != nil {
		t.Fatal(err)
	}
	display := b11bDisplay(t, pools.DB, "ws-a")
	account := display.ByAccount[inv.AccountID]
	if account.PreferredSource != InvestmentValuationSourceFinancial || account.EffectiveSource != InvestmentValuationSourceFinancial {
		t.Fatalf("explicit financial preference=%+v", account)
	}
	if account.ValueCents != account.FinancialCents {
		t.Fatalf("financial value=%d balance=%d", account.ValueCents, account.FinancialCents)
	}
}

func TestB11BFuturePositionRejected(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	tomorrow := time.Now().In(AppLocation()).AddDate(0, 0, 1).Format("2006-01-02")
	_, err := UpsertInvestmentValuation(context.Background(), pools.Immediate, UpsertInvestmentValuationInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, ActingUserID: "user-a", ValuationDate: tomorrow, AmountCents: 1,
	})
	if !errors.Is(err, ErrInvestmentValidation) {
		t.Fatalf("future position err=%v", err)
	}
}

func TestB11BWithdrawalWithoutSettlementIsUnavailable(t *testing.T) {
	pools, _, inv := newInvestmentLifecycleDB(t)
	b11bValuation(t, pools.Immediate, inv, "2026-02-01", 120000, nil)
	if _, err := CreateInvestmentWithdrawal(context.Background(), pools.Immediate, CreateInvestmentWithdrawalInput{
		WorkspaceID: "ws-a", InvestmentID: inv.ID, CreatedBy: "user-a", RequestID: uuid.NewString(),
		WithdrawalDate: "2026-03-01", Mode: InvestmentWithdrawalPartial, Note: "Resgate sem C2A", ReceivedCents: 20000,
		Allocations: []models.InvestmentWithdrawalAllocation{{PurchaseID: "initial:" + inv.ID, ReceivedCents: 20000, PrincipalCents: withdrawalPrincipal(20000)}},
	}); err != nil {
		t.Fatal(err)
	}
	evaluation := b11bEvaluate(t, pools.DB, "ws-a", inv.AccountID, "2026-03-02")
	if evaluation.Available {
		t.Fatalf("unsettled withdrawal remained available: %+v", evaluation)
	}
}

func TestB11BC2AReceiptDoesNotBreakCoverage(t *testing.T) {
	for _, partial := range []bool{true, false} {
		name := "total"
		if partial {
			name = "partial"
		}
		t.Run(name, func(t *testing.T) {
			net, patrimony := int64(19500), int64(20000)
			if !partial {
				net, patrimony = 525000, 530000
			}
			p, inv, _, input := c2aFixtureWithReceipt(t, net, patrimony, partial, false, "TRANSFER")
			c2aApply(t, p, input)
			candidate, err := CandidateAccountCoverage(context.Background(), p.DB, "ws-a", inv.AccountID, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if candidate.Status != InvestmentCoverageIntegral || len(candidate.Evidence.Breaks) != 0 {
				t.Fatalf("C2A coverage=%s breaks=%+v residual=%+v", candidate.Status, candidate.Evidence.Breaks, candidate.Evidence.ResidualEvents)
			}
		})
	}
}

func TestB11BPartialC2ARefreshesSealedClosureAppendOnly(t *testing.T) {
	p, inv, _, input := c2aFixtureWithReceipt(t, 19500, 20000, true, false, "TRANSFER")
	var withdrawalDate string
	if err := p.DB.QueryRow(`SELECT withdrawal_date FROM investment_withdrawals WHERE workspace_id='ws-a' AND investment_id=? AND id=?`, inv.ID, input.WithdrawalID).Scan(&withdrawalDate); err != nil {
		t.Fatal(err)
	}
	// The C2A fixture already created the remaining position before applying.
	asOf, _ := time.ParseInLocation("2006-01-02", withdrawalDate, AppLocation())
	ops, err := ListInvestmentOperationsForDecision(context.Background(), p.DB, "ws-a", inv.ID, asOf)
	if err != nil {
		t.Fatal(err)
	}
	decisions := make([]InvestmentOperationDecisionInput, 0, len(ops))
	for _, op := range ops {
		decisions = append(decisions, InvestmentOperationDecisionInput{Kind: op.Kind, ID: op.ID, Included: true})
	}
	tx, err := p.Immediate.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeValuationClosureTx(context.Background(), tx, "ws-a", inv.ID, "c2a-remaining", withdrawalDate, 510000, "user-a", uuid.NewString(), decisions, false, ""); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	before := b11bEvaluateInvestment(t, p.DB, "ws-a", inv.AccountID, inv.ID, withdrawalDate)
	if !before.Available || before.ValueCents != 510000 {
		t.Fatalf("before C2A=%+v", before)
	}
	c2aApply(t, p, input)
	after := b11bEvaluateInvestment(t, p.DB, "ws-a", inv.AccountID, inv.ID, withdrawalDate)
	if !after.Available || after.ValueCents != 510000 {
		t.Fatalf("after C2A=%+v", after)
	}
	var versions int
	if err := p.DB.QueryRow(`SELECT COUNT(*) FROM investment_valuation_closures WHERE workspace_id='ws-a' AND investment_id=? AND valuation_id='c2a-remaining'`, inv.ID).Scan(&versions); err != nil || versions != 2 {
		t.Fatalf("closure versions=%d err=%v", versions, err)
	}
	// The sealed manual position was not updated.
	var amount int64
	if err := p.DB.QueryRow(`SELECT amount_cents FROM investment_valuations WHERE workspace_id='ws-a' AND investment_id=? AND id='c2a-remaining'`, inv.ID).Scan(&amount); err != nil || amount != 510000 {
		t.Fatalf("sealed position amount=%d err=%v", amount, err)
	}
}

func TestB11BTotalC2AZeroPositionClosureRefreshes(t *testing.T) {
	p, inv, _, input := c2aFixtureWithReceipt(t, 525000, 530000, false, false, "TRANSFER")
	var withdrawalDate string
	if err := p.DB.QueryRow(`SELECT withdrawal_date FROM investment_withdrawals WHERE workspace_id='ws-a' AND investment_id=? AND id=?`, inv.ID, input.WithdrawalID).Scan(&withdrawalDate); err != nil {
		t.Fatal(err)
	}
	insertValuationRow(t, p.Immediate, "total-zero", "ws-a", inv.ID, withdrawalDate, 0)
	asOf, _ := time.ParseInLocation("2006-01-02", withdrawalDate, AppLocation())
	ops, err := ListInvestmentOperationsForDecision(context.Background(), p.DB, "ws-a", inv.ID, asOf)
	if err != nil {
		t.Fatal(err)
	}
	decisions := make([]InvestmentOperationDecisionInput, 0, len(ops))
	for _, op := range ops {
		decisions = append(decisions, InvestmentOperationDecisionInput{Kind: op.Kind, ID: op.ID, Included: true})
	}
	tx, err := p.Immediate.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeValuationClosureTx(context.Background(), tx, "ws-a", inv.ID, "total-zero", withdrawalDate, 0, "user-a", uuid.NewString(), decisions, false, ""); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	c2aApply(t, p, input)
	evaluation := b11bEvaluateInvestment(t, p.DB, "ws-a", inv.AccountID, inv.ID, civilToday())
	if !evaluation.Available || evaluation.ValueCents != 0 {
		t.Fatalf("total zero C2A evaluation=%+v", evaluation)
	}
	var versions int
	if err := p.DB.QueryRow(`SELECT COUNT(*) FROM investment_valuation_closures WHERE workspace_id='ws-a' AND investment_id=? AND valuation_id='total-zero'`, inv.ID).Scan(&versions); err != nil || versions != 2 {
		t.Fatalf("total closure versions=%d err=%v", versions, err)
	}
}

func TestB11BAdjustmentFormulaWithdrawalsAndReversals(t *testing.T) {
	patrimony := int64(20000)
	cases := []struct {
		name       string
		position   int64
		decisions  []investmentOperationDecision
		operations []investmentOperation
		want       int64
		reason     string
	}{
		{name: "post-position-purchase", position: 108400, operations: []investmentOperation{{Kind: "PURCHASE", EconomicDate: "2026-03-01", AmountCents: 15000}}, want: 123400},
		{name: "post-position-purchase-and-reversal", position: 100000, operations: []investmentOperation{{Kind: "PURCHASE", EconomicDate: "2026-02-02", AmountCents: 15000}, {Kind: "REVERSAL", EconomicDate: "2026-02-03", AmountCents: 15000}}, want: 100000},
		{name: "post-position-c2a-withdrawal", position: 120000, operations: []investmentOperation{{Kind: "WITHDRAWAL", EconomicDate: "2026-03-15", PatrimonyCents: &patrimony}}, want: 100000},
		{name: "excluded-same-day-purchase", position: 100000, decisions: []investmentOperationDecision{{Kind: "PURCHASE", EconomicDate: "2026-02-01", AmountCents: 15000, Included: false, Decided: true}}, want: 115000},
		{name: "excluded-c2a-withdrawal", position: 120000, decisions: []investmentOperationDecision{{Kind: "WITHDRAWAL", EconomicDate: "2026-02-01", AmountCents: 20000, Included: false, Decided: true, StateVersion: "C2A:20000"}}, want: 100000},
		{name: "included-c2a-withdrawal", position: 100000, decisions: []investmentOperationDecision{{Kind: "WITHDRAWAL", EconomicDate: "2026-02-01", AmountCents: 20000, Included: true, Decided: true, StateVersion: "C2A:20000"}}, want: 100000},
		{name: "excluded-unsettled-withdrawal", position: 120000, decisions: []investmentOperationDecision{{Kind: "WITHDRAWAL", EconomicDate: "2026-02-01", AmountCents: 20000, Included: false, Decided: true, StateVersion: "WDR:x"}}, reason: "Resgate excluído do valor sem redução patrimonial C2A confirmada."},
		{name: "legitimate-zero", position: 20000, decisions: []investmentOperationDecision{{Kind: "WITHDRAWAL", EconomicDate: "2026-02-01", AmountCents: 20000, Included: false, Decided: true, StateVersion: "C2A:20000"}}, want: 0},
		{name: "reversal-after-position", position: 100000, operations: []investmentOperation{{Kind: "REVERSAL", EconomicDate: "2026-03-01", AmountCents: 5000}}, want: 95000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason := applyPositionAdjustments(tc.position, tc.decisions, tc.operations, "2026-02-01", "2026-03-20")
			if tc.reason != "" {
				if reason != tc.reason || got != 0 {
					t.Fatalf("got=%d reason=%q want reason %q", got, reason, tc.reason)
				}
				return
			}
			if reason != "" || got != tc.want {
				t.Fatalf("got=%d reason=%q want=%d", got, reason, tc.want)
			}
		})
	}
}

func TestB11BOnlyAppliedC2ASettlementCarriesPatrimonyReduction(t *testing.T) {
	// investment_settlement_applications is the C2A-only table; C1 revisions
	// never enter the evaluator. The query below is the exact source used by
	// loadInvestmentOperationsTx.
	raw, err := os.ReadFile("investment_account_valuation.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if !strings.Contains(body, "FROM investment_settlement_applications a") {
		t.Fatal("evaluator does not read the C2A application table")
	}
	if strings.Contains(body, "FROM investment_settlement_revisions") {
		t.Fatal("evaluator must not treat C1 revisions as applied reductions")
	}
}
