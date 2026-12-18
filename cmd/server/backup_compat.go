package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/contabase-app/contabase/internal/database"
	"github.com/contabase-app/contabase/internal/paths"
)

const (
	backupReasonRawConsentRequired         = "raw_backup_consent_required"
	backupReasonManifestConflict           = "manifest_raw_conflict"
	backupReasonManifestMissing            = "manifest_missing"
	backupReasonManifestInvalid            = "manifest_invalid"
	backupReasonManifestVersionUnsupported = "manifest_version_unsupported"
	backupReasonManifestFilenameInvalid    = "manifest_filename_invalid"
	backupReasonChecksumMismatch           = "checksum_mismatch"
	backupReasonSizeMismatch               = "size_mismatch"
	backupReasonSchemaMismatch             = "manifest_schema_mismatch"
	backupReasonNotSQLite                  = "not_sqlite"
	backupReasonCorrupt                    = "sqlite_corrupt"
	backupReasonSchemaFuture               = "schema_future"
	backupReasonSchemaIncompatible         = "schema_incompatible"
	backupReasonForeignKey                 = "foreign_key_failed"
	backupReasonMissingTable               = "missing_required_table"
	backupReasonTimeout                    = "timeout"
	backupReasonMalformedUpload            = "malformed_upload"
	backupReasonManifestReadFailed         = "manifest_read_failed"
	backupReasonManifestSaveFailed         = "manifest_save_failed"
	backupReasonUploadSaveFailed           = "upload_save_failed"
	backupReasonInvalidExtension           = "invalid_extension"
	backupReasonMissingFile                = "missing_file"
	backupReasonTooLarge                   = "too_large"
	backupReasonValidationFailed           = "validation_failed"
)

var errRestoreManifestInvalidUpload = errors.New("invalid restore manifest upload")

type backupRejection struct {
	reason  string
	message string
	cause   error
}

func (e *backupRejection) Error() string {
	if e == nil {
		return ""
	}
	if e.cause != nil {
		return e.reason + ": " + e.cause.Error()
	}
	return e.reason
}

func (e *backupRejection) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func backupRejectionMessage(reason string) string {
	switch reason {
	case backupReasonRawConsentRequired:
		return "Este backup SQLite não possui manifesto de integridade. Para restaurar um backup sem manifesto, marque a confirmação explícita de backup sem manifesto."
	case backupReasonManifestConflict:
		return "Envie o manifesto ou confirme a restauração de um backup sem manifesto, não ambos."
	case backupReasonManifestMissing:
		return "O manifesto SHA-256 selecionado não foi encontrado ou não pôde ser lido."
	case backupReasonManifestInvalid:
		return "O manifesto de backup enviado é inválido ou está malformado."
	case backupReasonManifestVersionUnsupported:
		return "A versão do manifesto de backup não é suportada por esta instalação."
	case backupReasonManifestFilenameInvalid:
		return "O manifesto de backup contém um nome de arquivo inválido."
	case backupReasonChecksumMismatch:
		return "O checksum SHA-256 do arquivo não corresponde ao informado no manifesto."
	case backupReasonSizeMismatch:
		return "O tamanho do arquivo não corresponde ao informado no manifesto."
	case backupReasonSchemaMismatch:
		return "O schema do banco não corresponde ao declarado no manifesto."
	case backupReasonNotSQLite:
		return "O arquivo enviado não é um backup SQLite válido."
	case backupReasonCorrupt:
		return "O backup SQLite está corrompido ou falhou na verificação de integridade."
	case backupReasonSchemaFuture:
		return "O backup foi criado por uma versão mais recente com schema não suportado por esta instalação."
	case backupReasonSchemaIncompatible:
		return "O schema ou o histórico de migrations do backup não é compatível com esta versão."
	case backupReasonForeignKey:
		return "O backup não passou na verificação de integridade referencial (foreign keys)."
	case backupReasonMissingTable:
		return "O arquivo não contém as tabelas obrigatórias de um backup do ContaBase."
	case backupReasonTimeout:
		return "O envio do backup excedeu o tempo limite. O banco atual não foi alterado; verifique o estado e tente novamente."
	case backupReasonMalformedUpload:
		return "Não foi possível ler o backup enviado."
	case backupReasonManifestReadFailed:
		return "Não foi possível ler o manifesto enviado."
	case backupReasonManifestSaveFailed:
		return "O manifesto enviado é inválido ou excede o limite de 64 KiB."
	case backupReasonUploadSaveFailed:
		return "Não foi possível preparar o arquivo de backup."
	case backupReasonInvalidExtension:
		return "Arquivo de backup inválido. Envie um arquivo com extensão .db."
	case backupReasonMissingFile:
		return "Selecione um arquivo de backup."
	case backupReasonTooLarge:
		return "O backup excede o limite de tamanho configurado para esta rota."
	default:
		return "Backup inválido ou incompatível."
	}
}

func rejectBackup(reason string, cause error) error {
	return &backupRejection{reason: reason, message: backupRejectionMessage(reason), cause: cause}
}

func backupErrorDetails(err error) (reason, message string) {
	var rejection *backupRejection
	if errors.As(err, &rejection) {
		return rejection.reason, rejection.message
	}
	return backupReasonValidationFailed, backupRejectionMessage(backupReasonValidationFailed)
}

func classifyManifestValidationError(err error) error {
	switch {
	case errors.Is(err, database.ErrBackupManifestMissing):
		return rejectBackup(backupReasonManifestMissing, err)
	case errors.Is(err, database.ErrBackupManifestUnsupportedVersion):
		return rejectBackup(backupReasonManifestVersionUnsupported, err)
	case errors.Is(err, database.ErrBackupManifestInvalidFilename):
		return rejectBackup(backupReasonManifestFilenameInvalid, err)
	case errors.Is(err, database.ErrBackupManifestSizeMismatch):
		return rejectBackup(backupReasonSizeMismatch, err)
	case errors.Is(err, database.ErrBackupManifestChecksumMismatch):
		return rejectBackup(backupReasonChecksumMismatch, err)
	case errors.Is(err, database.ErrBackupManifestSchemaMismatch):
		return rejectBackup(backupReasonSchemaMismatch, err)
	case errors.Is(err, database.ErrBackupManifestIntegrity):
		return rejectBackup(backupReasonCorrupt, err)
	default:
		return rejectBackup(backupReasonManifestInvalid, err)
	}
}

func validateRestoreCandidate(path string, hasManifest, rawBackupConsent bool) error {
	if hasManifest && rawBackupConsent {
		return rejectBackup(backupReasonManifestConflict, nil)
	}
	if hasManifest {
		if err := database.ValidatePreMigrationBackup(path); err != nil {
			return classifyManifestValidationError(err)
		}
	} else if !rawBackupConsent {
		return rejectBackup(backupReasonRawConsentRequired, nil)
	}
	return validateContaBaseBackupCandidate(path)
}

func validateSQLiteBackupCandidate(path string) error {
	return validateContaBaseBackupCandidate(path)
}

func validateBootstrapRestoreCandidate(path string) error {
	return validateContaBaseBackupCandidate(path)
}

func validateContaBaseBackupCandidate(path string) error {
	if !isSQLiteFile(path) {
		return rejectBackup(backupReasonNotSQLite, nil)
	}
	db, err := openSQLiteCandidateForValidation(path)
	if err != nil {
		return rejectBackup(backupReasonCorrupt, err)
	}
	defer db.Close()
	if err := validateSQLiteIntegrity(db); err != nil {
		return rejectBackup(backupReasonCorrupt, err)
	}
	if err := validateSQLiteForeignKeys(db); err != nil {
		return rejectBackup(backupReasonForeignKey, err)
	}
	if err := database.ValidateSQLiteRuntimeSchema(path); err != nil {
		if errors.Is(err, database.ErrSQLiteSchemaFuture) || candidateSchemaVersionExceedsSupported(db) {
			return rejectBackup(backupReasonSchemaFuture, err)
		}
		return rejectBackup(backupReasonSchemaIncompatible, err)
	}
	for _, table := range []string{"users", "workspaces"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
			return rejectBackup(backupReasonSchemaIncompatible, err)
		}
		if count != 1 {
			return rejectBackup(backupReasonMissingTable, nil)
		}
	}
	return nil
}

func candidateSchemaVersionExceedsSupported(db *sql.DB) bool {
	if db == nil {
		return false
	}
	var exists int
	if err := db.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type='table' AND name='schema_migrations'`).Scan(&exists); err != nil || exists != 1 {
		return false
	}
	var version int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&version); err != nil {
		return false
	}
	return version > database.CurrentSchemaVersion()
}

func openSQLiteCandidateForValidation(path string) (*sql.DB, error) {
	if !isSQLiteFile(path) {
		return nil, fmt.Errorf("invalid sqlite header")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func isBackupRequestTimeout(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

type backupAttachmentAudit struct {
	Referenced int
	Missing    int
	Invalid    int
}

// auditCandidateAttachmentReferences performs a read-only inventory of
// transaction attachment references. The administrative restore replaces only
// the SQLite database and preserves data/uploads; it never fabricates or
// removes physical attachments.
func auditCandidateAttachmentReferences(path string) (backupAttachmentAudit, error) {
	var audit backupAttachmentAudit
	db, err := openSQLiteCandidateForValidation(path)
	if err != nil {
		return audit, err
	}
	defer db.Close()
	var hasTable int
	if err := db.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type='table' AND name='transactions'`).Scan(&hasTable); err != nil {
		return audit, err
	}
	if hasTable != 1 {
		return audit, nil
	}
	rows, err := db.Query(`
		SELECT workspace_id, attachment_path
		FROM transactions
		WHERE TRIM(COALESCE(attachment_path, '')) <> ''
	`)
	if err != nil {
		return audit, err
	}
	defer rows.Close()
	for rows.Next() {
		var workspaceID, relPath string
		if err := rows.Scan(&workspaceID, &relPath); err != nil {
			return audit, err
		}
		audit.Referenced++
		switch attachmentReferenceStatus(workspaceID, relPath) {
		case attachmentReferenceMissing:
			audit.Missing++
		case attachmentReferenceInvalid:
			audit.Invalid++
		}
	}
	return audit, rows.Err()
}

type attachmentReferenceState int

const (
	attachmentReferencePresent attachmentReferenceState = iota
	attachmentReferenceMissing
	attachmentReferenceInvalid
)

func attachmentReferenceStatus(workspaceID, relPath string) attachmentReferenceState {
	workspaceID = strings.TrimSpace(workspaceID)
	if !safePathSegment(workspaceID) {
		return attachmentReferenceInvalid
	}
	cleanRel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relPath)))
	expectedPrefix := filepath.Join("uploads", workspaceID)
	if cleanRel == "." || filepath.IsAbs(cleanRel) || (cleanRel != expectedPrefix && !strings.HasPrefix(cleanRel, expectedPrefix+string(os.PathSeparator))) {
		return attachmentReferenceInvalid
	}
	fileName := strings.TrimPrefix(cleanRel, expectedPrefix+string(os.PathSeparator))
	if fileName == "" || fileName == "." || fileName == ".." || filepath.IsAbs(fileName) || strings.ContainsAny(fileName, `/\`) {
		return attachmentReferenceInvalid
	}
	// Anchor both lookups in the configured directory. Root.Lstat confines
	// resolution even if a workspace directory changes between the checks.
	uploadsDir := paths.UploadsDir()
	dir, err := os.Lstat(uploadsDir)
	if err != nil {
		return attachmentReferenceMissing
	}
	if !dir.IsDir() {
		return attachmentReferenceInvalid
	}
	root, err := os.OpenRoot(uploadsDir)
	if err != nil {
		return attachmentReferenceMissing
	}
	defer root.Close()
	workspace, err := root.Lstat(workspaceID)
	if err != nil {
		return attachmentReferenceMissing
	}
	if !workspace.IsDir() {
		return attachmentReferenceInvalid
	}
	info, err := root.Lstat(filepath.Join(workspaceID, fileName))
	if err != nil {
		return attachmentReferenceMissing
	}
	if !info.Mode().IsRegular() {
		return attachmentReferenceInvalid
	}
	return attachmentReferencePresent
}

func safePathSegment(value string) bool {
	if value == "" || value == "." || value == ".." || filepath.Base(value) != value {
		return false
	}
	if strings.ContainsAny(value, `/\`) {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func restoreFailureReason(result adminRestoreResult, err error) string {
	switch {
	case errors.Is(err, errRecentAdminAuthenticationRequired):
		return "recent_auth_required"
	case errors.Is(err, errRestoreRevalidationDenied):
		return "revalidation_denied"
	case result.RollbackState == adminRollbackFailed:
		return "rollback_failed"
	case result.RuntimeState == adminRuntimeUnknown:
		return "indeterminate_result"
	case result.RolledBack && result.RollbackState == adminRollbackCompleted:
		return "restore_rolled_back"
	case result.RuntimeState == adminRuntimeOriginal:
		return "restore_preserved"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, errServerRuntimeBusy), errors.Is(err, context.DeadlineExceeded):
		return "busy_or_timeout"
	default:
		return "restore_failed"
	}
}

func logCandidateAttachmentAudit(action, candidatePath string) {
	audit, err := auditCandidateAttachmentReferences(candidatePath)
	if err != nil {
		slog.Warn("admin_action", "action", action+"_audit_failed")
		return
	}
	if audit.Missing == 0 && audit.Invalid == 0 {
		return
	}
	slog.Warn("admin_action", "action", action, "attachment_references", audit.Referenced, "missing_files", audit.Missing, "invalid_references", audit.Invalid)
}
