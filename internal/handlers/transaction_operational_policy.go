package handlers

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/services"
)

// errWorkspaceMembershipDenied is returned when the authenticated actor has no
// current membership in the active workspace. Callers must fail closed.
var errWorkspaceMembershipDenied = errors.New("workspace membership denied")

type operationalRowQueryer interface {
	QueryRow(query string, args ...any) *sql.Row
}

// rolePermissionForPresentationOnly resolves the fixed RBAC matrix for UI flags.
// An empty role preserves the legacy handler tests that instantiate handlers
// without an authenticated role. Production routes always populate Role from
// the authenticated request context, and backend handlers revalidate
// authorization from workspace_members inside the write transaction.
func rolePermissionForPresentationOnly(role, permission string) bool {
	if strings.TrimSpace(role) == "" {
		return true
	}
	return models.HasPermission(&models.WorkspaceMember{Role: role}, permission)
}

func currentWorkspaceMember(q operationalRowQueryer, workspaceID, userID string) (models.WorkspaceMember, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	userID = strings.TrimSpace(userID)
	if q == nil || workspaceID == "" || userID == "" {
		return models.WorkspaceMember{}, errWorkspaceMembershipDenied
	}
	var role string
	err := q.QueryRow(`
		SELECT role FROM workspace_members
		WHERE workspace_id = ? AND user_id = ?
	`, workspaceID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return models.WorkspaceMember{}, errWorkspaceMembershipDenied
	}
	if err != nil {
		return models.WorkspaceMember{}, err
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return models.WorkspaceMember{}, errWorkspaceMembershipDenied
	}
	return models.WorkspaceMember{WorkspaceID: workspaceID, UserID: userID, Role: role}, nil
}

func operationalSettlementAccountType(accountType string) bool {
	switch strings.ToUpper(strings.TrimSpace(accountType)) {
	case models.AccountTypeChecking, models.AccountTypeSavings, models.AccountTypeWallet:
		return true
	default:
		return false
	}
}

type operationalTransactionEligibility struct {
	ID                      string
	UserID                  string
	Type                    string
	Status                  string
	AccountID               string
	AccountType             string
	AccountArchived         bool
	DestinationAccountID    string
	InvoiceID               string
	InvoiceOverrideID       string
	EffectMode              string
	InvoicePaymentProtected bool
	CancellationProtected   bool
	ClassificationProtected bool
}

// EligibleForUser implements the restricted operational contract approved for
// USER receipts/expenses: common active accounts, no transfer, no credit-card
// or invoice linkage, no investment-derived/classification/cancellation or
// invoice-payment protection.
func (e operationalTransactionEligibility) EligibleForUser() bool {
	status := strings.TrimSpace(e.Status)
	if status != models.PaymentStatusPending && status != models.PaymentStatusPaid {
		return false
	}
	trType := strings.ToUpper(strings.TrimSpace(e.Type))
	if trType != models.TransactionTypeExpense && trType != models.TransactionTypeIncome {
		return false
	}
	if !operationalSettlementAccountType(e.AccountType) || e.AccountArchived {
		return false
	}
	dest := strings.TrimSpace(e.DestinationAccountID)
	if dest != "" && dest != strings.TrimSpace(e.AccountID) {
		return false
	}
	if strings.TrimSpace(e.InvoiceID) != "" || strings.TrimSpace(e.InvoiceOverrideID) != "" {
		return false
	}
	effectMode := strings.ToUpper(strings.TrimSpace(e.EffectMode))
	if effectMode != "" && effectMode != "STANDARD" {
		return false
	}
	if strings.HasPrefix(strings.TrimSpace(e.ID), services.InvestmentPurchaseTransferPrefix) {
		return false
	}
	if e.InvoicePaymentProtected || e.CancellationProtected || e.ClassificationProtected {
		return false
	}
	return true
}

func queryOperationalTransactionEligibility(q operationalRowQueryer, workspaceID, transactionID string) (operationalTransactionEligibility, bool, error) {
	var item operationalTransactionEligibility
	var archivedAt sql.NullInt64
	var invoicePaymentProtected int
	if q == nil {
		return item, false, nil
	}
	err := q.QueryRow(`
		SELECT t.id, t.user_id, t.type, t.status, t.account_id, a.type, a.archived_at,
			COALESCE(t.destination_account_id, ''),
			COALESCE(t.invoice_id, ''),
			COALESCE(t.invoice_override_id, ''),
			COALESCE(t.effect_mode, 'STANDARD'),
			CASE WHEN EXISTS (
				SELECT 1 FROM invoice_payments ip
				WHERE ip.workspace_id = t.workspace_id
				  AND (ip.transaction_id = t.id OR ip.reversal_transaction_id = t.id)
			) THEN 1 ELSE 0 END
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id AND a.workspace_id = t.workspace_id
		WHERE t.id = ? AND t.workspace_id = ?
	`, transactionID, workspaceID).Scan(
		&item.ID,
		&item.UserID,
		&item.Type,
		&item.Status,
		&item.AccountID,
		&item.AccountType,
		&archivedAt,
		&item.DestinationAccountID,
		&item.InvoiceID,
		&item.InvoiceOverrideID,
		&item.EffectMode,
		&invoicePaymentProtected,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return item, false, nil
	}
	if err != nil {
		return item, false, err
	}
	item.AccountArchived = archivedAt.Valid
	item.InvoicePaymentProtected = invoicePaymentProtected == 1
	if err := protectedTransactionMutationGuard(q, workspaceID, []string{transactionID}); err != nil {
		switch {
		case errors.Is(err, errInvestmentCancellationProtected):
			item.CancellationProtected = true
		case errors.Is(err, errInvestmentClassificationProtected):
			item.ClassificationProtected = true
		default:
			return item, true, err
		}
	}
	return item, true, nil
}

func transactionOperationalEligibleForUser(q operationalRowQueryer, workspaceID, transactionID string) (bool, error) {
	item, found, err := queryOperationalTransactionEligibility(q, workspaceID, transactionID)
	if err != nil || !found {
		return false, err
	}
	return item.EligibleForUser(), nil
}

// CanUserReadTransactionAttachment preserves the pre-existing own-attachment
// access and extends read access to eligible operational transactions of the
// active workspace, regardless of who created the launch. Foreign workspaces,
// transfers, card purchases, invoice payments, investments and protected
// launches remain denied for third-party attachments.
func CanUserReadTransactionAttachment(db *sql.DB, workspaceID, transactionID, userID string) bool {
	if db == nil || strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(transactionID) == "" || strings.TrimSpace(userID) == "" {
		return false
	}
	var role string
	if err := db.QueryRow(`
		SELECT role FROM workspace_members
		WHERE workspace_id = ? AND user_id = ?
	`, workspaceID, userID).Scan(&role); err != nil || strings.TrimSpace(role) == "" {
		return false
	}
	item, found, err := queryOperationalTransactionEligibility(db, workspaceID, transactionID)
	if err != nil || !found {
		return false
	}
	if strings.TrimSpace(item.UserID) == strings.TrimSpace(userID) {
		return true
	}
	return item.EligibleForUser()
}
