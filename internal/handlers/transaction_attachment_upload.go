package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/contabase-app/contabase/internal/models"
)

// HandleUploadAnexo adds an operational receipt without touching any financial
// field. Revalidation of membership, permission, workspace, eligibility and
// add-only state happens inside the same immediate SQLite transaction that
// performs the conditional attachment_path update.
func (h *TransactionHandler) HandleUploadAnexo(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := parseMultipartOrForm(w, r); err != nil {
		if transactionRequestTooLarge(err) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "formulário inválido", http.StatusBadRequest)
		return
	}
	attachmentPath, err := h.persistTransactionUpload(r)
	if err != nil {
		http.Error(w, "O anexo enviado é inválido ou não é permitido. Envie PDF, JPG, PNG ou WEBP de até 10MB.", http.StatusUnprocessableEntity)
		return
	}
	if strings.TrimSpace(attachmentPath) == "" {
		http.Error(w, "selecione um comprovante válido", http.StatusUnprocessableEntity)
		return
	}
	keepNewUpload := false
	defer func() {
		if !keepNewUpload {
			h.removeNewTransactionUpload(attachmentPath)
		}
	}()

	if h.WriterDB == nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	tx, err := h.WriterDB.BeginTx(r.Context(), nil)
	if err != nil {
		if h.respondTogglePagamentoPreCommitError(w, r, err) {
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	member, membershipErr := currentWorkspaceMember(tx, h.WorkspaceID, h.UserID)
	if membershipErr != nil {
		if errors.Is(membershipErr, errWorkspaceMembershipDenied) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if h.respondTogglePagamentoPreCommitError(w, r, membershipErr) {
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !models.HasPermission(&member, models.PermissionTransactionsSettle) ||
		!models.HasPermission(&member, "attachment:read") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	canUpdate := models.HasPermission(&member, "transactions:update")

	var (
		itemType, status, accountID, accountType, existingPath string
		accountArchived                                        sql.NullInt64
		destinationAccountID, invoiceID, invoiceOverrideID     sql.NullString
		effectMode                                             sql.NullString
	)
	err = tx.QueryRow(`
		SELECT t.type, t.status, t.account_id, a.type, a.archived_at,
			t.destination_account_id, t.invoice_id, t.invoice_override_id,
			t.effect_mode, COALESCE(t.attachment_path, '')
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id AND a.workspace_id = t.workspace_id
		WHERE t.id = ? AND t.workspace_id = ?
	`, id, h.WorkspaceID).Scan(
		&itemType, &status, &accountID, &accountType, &accountArchived,
		&destinationAccountID, &invoiceID, &invoiceOverrideID, &effectMode, &existingPath,
	)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "transação não encontrada", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if err := h.ensureTransactionsMutableByInvoiceStatusTx(tx, []string{id}); err != nil {
		switch {
		case errors.Is(err, errInvoicePaymentTransactionProtected):
			respondInvoicePaymentTransactionProtected(w)
		case errors.Is(err, errInvestmentClassificationProtected):
			http.Error(w, err.Error(), http.StatusConflict)
		case invoiceStatusMutationBlocked(err):
			http.Error(w, "não é possível alterar lançamento de fatura paga", http.StatusConflict)
		case errors.Is(err, errTransactionMutationTargetInvalid):
			http.Error(w, "transação não encontrada", http.StatusNotFound)
		default:
			if h.respondTogglePagamentoPreCommitError(w, r, err) {
				return
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
		return
	}
	guardAccounts := []string{accountID}
	if destinationAccountID.Valid {
		guardAccounts = append(guardAccounts, destinationAccountID.String)
	}
	if err := h.guardInvestmentAccountMutationTx(tx, guardAccounts...); err != nil {
		if errors.Is(err, errInvestmentAccountForbidden) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if !canUpdate {
		eligibility := operationalTransactionEligibility{
			ID:                   id,
			Type:                 itemType,
			Status:               status,
			AccountID:            accountID,
			AccountType:          accountType,
			AccountArchived:      accountArchived.Valid,
			DestinationAccountID: destinationAccountID.String,
			InvoiceID:            invoiceID.String,
			InvoiceOverrideID:    invoiceOverrideID.String,
			EffectMode:           effectMode.String,
		}
		if !eligibility.EligibleForUser() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	if strings.TrimSpace(existingPath) != "" {
		http.Error(w, "este lançamento já possui comprovante", http.StatusConflict)
		return
	}

	now := time.Now().Unix()
	result, err := tx.Exec(`
		UPDATE transactions
		SET attachment_path = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND COALESCE(TRIM(attachment_path), '') = ''
	`, attachmentPath, now, id, h.WorkspaceID)
	if err != nil {
		if h.respondTogglePagamentoPreCommitError(w, r, err) {
			return
		}
		http.Error(w, "erro ao salvar comprovante", http.StatusInternalServerError)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "erro ao salvar comprovante", http.StatusInternalServerError)
		return
	}
	if affected != 1 {
		http.Error(w, "este lançamento já possui comprovante", http.StatusConflict)
		return
	}
	if err := tx.Commit(); err != nil {
		persisted, checkErr := h.transactionAttachmentPersisted(id, attachmentPath)
		if checkErr == nil && persisted {
			keepNewUpload = true
		} else if checkErr != nil {
			// Indeterminate outcome: keep the unique file to avoid a dangling
			// reference if the transaction actually committed.
			keepNewUpload = true
		}
		if respondTogglePagamentoCommitErrorIndeterminate(w, r, err) {
			return
		}
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	keepNewUpload = true
	w.Header().Set("HX-Trigger", "refreshFinancials")
	h.HandleDetalheTransacao(w, r, id)
}

func respondTogglePagamentoCommitErrorIndeterminate(w http.ResponseWriter, r *http.Request, err error) bool {
	if requestContextError(err) || (errors.Is(err, sql.ErrTxDone) && requestContextError(r.Context().Err())) {
		http.Error(w, "request timeout", http.StatusRequestTimeout)
		return true
	}
	respondTogglePagamentoIndeterminateOutcome(w, r)
	return true
}

func (h *TransactionHandler) transactionAttachmentPersisted(id, relPath string) (bool, error) {
	if h == nil || h.DB == nil {
		return false, errors.New("database unavailable")
	}
	var current string
	err := h.DB.QueryRow(`
		SELECT COALESCE(attachment_path, '')
		FROM transactions
		WHERE id = ? AND workspace_id = ?
	`, id, h.WorkspaceID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(current) != strings.TrimSpace(relPath) {
		return false, nil
	}
	log.Printf("attachment upload commit indeterminate but persisted reference confirmed")
	return true, nil
}
