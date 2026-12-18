package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/contabase-app/contabase/internal/assets"
	"github.com/contabase-app/contabase/internal/auth"
	"github.com/contabase-app/contabase/internal/categorycontract"
	"github.com/contabase-app/contabase/internal/civildate"
	"github.com/contabase-app/contabase/internal/database"
	"github.com/contabase-app/contabase/internal/features"
	"github.com/contabase-app/contabase/internal/handlers"
	"github.com/contabase-app/contabase/internal/httpcookies"
	"github.com/contabase-app/contabase/internal/models"
	"github.com/contabase-app/contabase/internal/paths"
	"github.com/contabase-app/contabase/internal/runtimelease"
	"github.com/contabase-app/contabase/internal/support"
	"github.com/contabase-app/contabase/internal/updates"
	"github.com/contabase-app/contabase/internal/version"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	seedWorkspaceID               = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	sessionCookieName             = httpcookies.Session
	adminBackupImportMaxBodyBytes = 50 << 20
	// The global HTTP read/write timeouts are intentionally short. Restore
	// uploads are authenticated/rate-limited (admin) or bootstrap-token gated
	// (setup), so these routes get a bounded per-request extension large
	// enough for a representative backup on a slow link.
	backupRestoreReadTimeout      = 15 * time.Minute
	backupRestoreWriteTimeout     = 15 * time.Minute
	adminBackupImportReadTimeout  = backupRestoreReadTimeout
	adminBackupImportWriteTimeout = backupRestoreWriteTimeout
	bootstrapRestoreMaxBodyBytes  = 32 << 20
	bootstrapSetupTokenEnv        = "CONTABASE_SETUP_TOKEN"
	bootstrapSetupTokenMinLength  = 32

	adminBackupImportBusyMessage = "O sistema está concluindo outra operação. Tente novamente em instantes."
)

var adminBackupImportTooLargeMessage = fmt.Sprintf("O backup excede o limite de %d MiB para importação.", adminBackupImportMaxBodyBytes>>20)

func bindTransactionHandlerRuntimeDBs(h *handlers.TransactionHandler, dbs *database.RuntimeDBs) {
	if h == nil || dbs == nil {
		return
	}
	h.DB = dbs.DB
	h.WriterDB = dbs.Immediate
}

func main() {
	loadDotEnv(".env")
	configureLogger()

	mime.AddExtensionType(".css", "text/css; charset=utf-8")
	mime.AddExtensionType(".js", "application/javascript; charset=utf-8")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = paths.DefaultDatabaseURL()
	}
	dbFilePath := sqlitePathFromURL(dbURL)

	runtimeDBs, err := openRuntimeDBsAfterRestoreRecovery(dbURL)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		log.Fatalf("failed to open database: %v", err)
	}
	db := runtimeDBs.DB
	dbProvider := newSQLDBProvider(db)

	slog.Info("database initialized successfully")

	seedIfEmpty(db)

	debugMode := strings.EqualFold(strings.TrimSpace(os.Getenv("APP_DEBUG")), "true")
	assets.SetDebugMode(debugMode)
	tpl, err := newAppTemplateEngine(debugMode, buildFuncMap())
	if err != nil {
		_ = runtimeDBs.Close()
		slog.Error("failed to parse templates", "error", err)
		log.Fatalf("failed to parse templates: %v", err)
	}

	authService := auth.NewService(db)
	csrfSigner, err := newCSRFSigner()
	if err != nil {
		_ = runtimeDBs.Close()
		slog.Error("failed to initialize csrf signer", "error", err)
		log.Fatalf("failed to initialize csrf signer: %v", err)
	}
	rateLimiter := newMemoryRateLimiter()
	loginRateLimitPolicy := rateLimitPolicy{Limit: 5, Window: 10 * time.Minute}
	activationRateLimitPolicy := rateLimitPolicy{Limit: 8, Window: 15 * time.Minute}
	activationTokenRateLimitPolicy := rateLimitPolicy{Limit: 5, Window: 30 * time.Minute}
	auth2FAIPRateLimitPolicy := rateLimitPolicy{Limit: 10, Window: 10 * time.Minute}
	auth2FASessionRateLimitPolicy := rateLimitPolicy{Limit: 5, Window: 10 * time.Minute}
	bootstrapSetupRateLimitPolicy := rateLimitPolicy{Limit: 3, Window: 30 * time.Minute}
	adminBackupExportRateLimitPolicy := rateLimitPolicy{Limit: 6, Window: 5 * time.Minute}
	adminBackupImportRateLimitPolicy := rateLimitPolicy{Limit: 3, Window: 10 * time.Minute}
	adminIdentityMutationRateLimitPolicy := rateLimitPolicy{Limit: 20, Window: 10 * time.Minute}
	adminDebugMutationRateLimitPolicy := rateLimitPolicy{Limit: 3, Window: 30 * time.Minute}
	securitySettingsRateLimitPolicy := rateLimitPolicy{Limit: 5, Window: 10 * time.Minute}
	financialBulkRateLimitPolicy := rateLimitPolicy{Limit: 12, Window: 5 * time.Minute}
	bootstrapSetupGuard := newBootstrapSetupGuard(os.Getenv(bootstrapSetupTokenEnv))
	allowRateLimit := func(w http.ResponseWriter, r *http.Request, key string, policy rateLimitPolicy) bool {
		return allowRateLimitedRequest(w, r, rateLimiter, key, policy, time.Now())
	}
	publicIPRateLimitKey := func(scope string, r *http.Request) string {
		return scope + ":ip:" + clientIP(r)
	}
	tokenRateLimitKey := func(scope, token string) string {
		return scope + ":token:" + rateLimitKeyHash(token)
	}
	userIPRateLimitKey := func(scope string, ctx authContext, r *http.Request) string {
		return scope + ":user:" + ctx.UserID + ":ip:" + clientIP(r)
	}
	workspaceUserRouteRateLimitKey := func(scope string, ctx authContext, route string) string {
		return scope + ":workspace:" + ctx.ActiveWorkspaceID + ":user:" + ctx.UserID + ":route:" + route
	}
	baseURL := appBaseURL()
	txBase := handlers.TransactionHandler{Templates: tpl}
	bindTransactionHandlerRuntimeDBs(&txBase, runtimeDBs)
	contatosBase := handlers.ContatosHandler{DB: db, Templates: tpl}
	contasBase := handlers.ContasHandler{DB: db, Templates: tpl}
	metasBase := handlers.MetasHandler{DB: db, Templates: tpl}
	investimentosBase := handlers.InvestimentosHandler{DB: db, WriterDB: runtimeDBs.Immediate, Templates: tpl}
	relBase := handlers.RelatoriosHandler{DB: db, Templates: tpl}
	faturasBase := handlers.FaturasHandler{DB: db, WriterDB: runtimeDBs.Immediate, Templates: tpl}
	notificacoesBase := handlers.NotificacoesHandler{DB: db, Templates: tpl}
	bindNotificacoesHandler := func(ctx authContext) handlers.NotificacoesHandler {
		h := notificacoesBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.CanReadTransactions = models.HasPermission(&ctx.Member, string(permTransactionsRead))
		h.CanViewDashboard = models.HasPermission(&ctx.Member, string(permDashboardRead))
		h.CanUpdatePaymentStatus = models.HasPermission(&ctx.Member, string(permInvoicesStatusUpdate))
		h.CanSettleTransactions = models.HasPermission(&ctx.Member, string(permTransactionsSettle))
		return h
	}
	configBase := handlers.ConfiguracoesHandler{DB: db, Templates: tpl, AuthService: authService, BaseURL: baseURL, Updates: updates.New(version.Version, os.Getenv("CONTABASE_STATE_FILE"))}
	newConfigHandler := func(ctx authContext) handlers.ConfiguracoesHandler {
		h := configBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.SessionToken = ctx.SessionToken
		h.SecureCookie = ctx.SecureCookie
		h.CanConfigRead = models.HasPermission(&ctx.Member, string(permConfigRead))
		h.CanConfigWrite = models.HasPermission(&ctx.Member, string(permConfigWrite))
		h.CanInvestmentsRead = models.HasPermission(&ctx.Member, models.PermissionInvestmentsRead)
		h.CanInvestmentsWrite = models.HasPermission(&ctx.Member, models.PermissionInvestmentsWrite)
		h.CSRFToken = ctx.CSRFToken
		return h
	}
	refreshDeps := func(newRuntimeDBs *database.RuntimeDBs) {
		runtimeDBs = newRuntimeDBs
		db = newRuntimeDBs.DB
		dbProvider.Store(newRuntimeDBs.DB)
		authService.DB = newRuntimeDBs.DB
		bindTransactionHandlerRuntimeDBs(&txBase, newRuntimeDBs)
		contatosBase.DB = newRuntimeDBs.DB
		contasBase.DB = newRuntimeDBs.DB
		metasBase.DB = newRuntimeDBs.DB
		investimentosBase.DB = newRuntimeDBs.DB
		investimentosBase.WriterDB = newRuntimeDBs.Immediate
		relBase.DB = newRuntimeDBs.DB
		faturasBase.DB = newRuntimeDBs.DB
		faturasBase.WriterDB = newRuntimeDBs.Immediate
		notificacoesBase.DB = newRuntimeDBs.DB
		configBase.DB = newRuntimeDBs.DB
		configBase.AuthService = authService
	}
	startRuntime := func(dbs *database.RuntimeDBs) (*serverRuntime, error) {
		return startServerRuntime(dbs, serverRuntimeOptions{})
	}
	runtimeOwner, err := startRuntime(runtimeDBs)
	if err != nil {
		_ = runtimeDBs.Close()
		log.Fatalf("failed to start server runtime: %v", err)
	}
	coordinator := newServerRuntimeCoordinator(runtimeOwner, func(runtime *serverRuntime) {
		refreshDeps(runtime.DBs)
	})
	defer func() {
		if err := coordinator.Close(); err != nil {
			slog.Error("server runtime close failed", "error", err)
		}
	}()
	securityAudit := newSecurityAuditService(func() *sql.DB { return db })
	logAdminAuditTampering := func(r *http.Request, ctx authContext) {
		logSecurityEvent(db, r, ctx.ActiveWorkspaceID, ctx.UserID, "security.tampering", "CRITICAL", map[string]any{
			"path":        r.URL.Path,
			"method":      r.Method,
			"reason":      "forbidden_admin_audit_access",
			"actor_role":  ctx.Role,
			"workspaceID": ctx.ActiveWorkspaceID,
		})
	}

	mux := http.NewServeMux()

	// Servir arquivos estáticos da pasta assets
	mux.Handle("/assets/", http.StripPrefix("/assets/", newAssetHandler("assets")))
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("assets", "favicon.ico"))
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("assets", "manifest.json"))
	})
	// Minimal pass-through service worker. It exists so browsers can consider
	// the app installable; it never caches authenticated or financial data.
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		http.ServeFile(w, r, filepath.Join("assets", "js", "sw.js"))
	})

	setupHandler := func(w http.ResponseWriter, r *http.Request) {
		csrfToken := csrfSigner.ensureCookie(w, r)
		bootstrapMode, err := isDatabaseBootstrapMode(db)
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if !bootstrapMode {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if r.Method == http.MethodGet {
			handleSetupPage(w, tpl, csrfToken, "")
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !csrfRequestValid(csrfSigner, r) {
			handleSetupCSRFError(w, tpl, csrfToken)
			return
		}
		if !allowRateLimit(w, r, publicIPRateLimitKey("auth:bootstrap:setup", r), bootstrapSetupRateLimitPolicy) {
			return
		}
		if !requireBootstrapSetupToken(w, r, tpl, csrfToken, bootstrapSetupGuard) {
			return
		}
		name := strings.TrimSpace(r.FormValue("name"))
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		password := r.FormValue("password")
		workspaceType := normalizeWorkspaceType(r.FormValue("workspace_type"))
		if name == "" || email == "" || len(password) < 8 {
			handleSetupPage(w, tpl, csrfToken, "Preencha nome, e-mail e senha (mínimo 8 caracteres).")
			return
		}
		userID, err := runInitialSetup(db, name, email, password, workspaceType)
		if err != nil {
			handleSetupPage(w, tpl, csrfToken, "Não foi possível concluir o setup inicial.")
			return
		}
		if err := issueFinalSession(w, r, authService, userID, false); err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		bootstrapSetupGuard.Consume()
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/")
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
	mux.HandleFunc("/setup", setupHandler)
	mux.HandleFunc("/signup", setupHandler)
	mux.HandleFunc("/setup/restaurar", func(w http.ResponseWriter, r *http.Request) {
		csrfToken := csrfSigner.ensureCookie(w, r)
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var bootstrapMode bool
		if err := coordinator.Read(func(runtime *serverRuntime) error {
			var err error
			bootstrapMode, err = isDatabaseBootstrapMode(runtime.DBs.DB)
			return err
		}); err != nil {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		if !bootstrapMode {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !admitBootstrapRestore(w, r, tpl, csrfToken, csrfSigner, bootstrapSetupGuard, rateLimiter) {
			return
		}
		file, header, err := r.FormFile("backup_file")
		if err != nil {
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonMissingFile, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, "Selecione um arquivo .db para restaurar.", http.StatusBadRequest)
			return
		}
		defer file.Close()
		if strings.ToLower(filepath.Ext(header.Filename)) != ".db" {
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonInvalidExtension, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonInvalidExtension), http.StatusBadRequest)
			return
		}
		manifestFile, _, manifestErr := r.FormFile("manifest_file")
		hasManifest := manifestErr == nil
		if manifestErr != nil && !errors.Is(manifestErr, http.ErrMissingFile) {
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonManifestReadFailed, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonManifestReadFailed), http.StatusBadRequest)
			return
		}
		if hasManifest {
			defer manifestFile.Close()
		}
		rawBackupConsent := r.FormValue("legacy_restore") == "1" || r.FormValue("raw_backup_consent") == "1"
		if hasManifest && rawBackupConsent {
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonManifestConflict, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonManifestConflict), http.StatusBadRequest)
			return
		}
		if !hasManifest && !rawBackupConsent {
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonRawConsentRequired, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonRawConsentRequired), http.StatusBadRequest)
			return
		}
		tmpRestorePath, cleanup, err := saveBootstrapBackupRestoreUpload(dbFilePath, header.Filename, file)
		if err != nil {
			log.Printf("bootstrap restore upload save failed: %v", err)
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonUploadSaveFailed, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, "Não foi possível salvar o backup enviado.", http.StatusInternalServerError)
			return
		}
		defer cleanup()
		if hasManifest {
			if err := saveRestoreManifestUpload(tmpRestorePath, manifestFile); err != nil {
				log.Printf("bootstrap restore manifest save failed: %v", err)
				if errors.Is(err, errRestoreManifestInvalidUpload) {
					slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonManifestInvalid, "client_ip", clientIP(r))
					handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonManifestInvalid), http.StatusBadRequest)
				} else {
					slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonManifestSaveFailed, "client_ip", clientIP(r))
					handleSetupPageWithStatus(w, tpl, csrfToken, "Não foi possível salvar o manifesto enviado.", http.StatusInternalServerError)
				}
				return
			}
		}
		if err := validateRestoreCandidate(tmpRestorePath, hasManifest, rawBackupConsent); err != nil {
			reason, message := backupErrorDetails(err)
			slog.Warn("bootstrap_restore_validation_failed", "reason", reason, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, message, http.StatusBadRequest)
			return
		}
		if rawBackupConsent {
			slog.Warn("bootstrap_restore_without_manifest", "client_ip", clientIP(r))
		}
		logCandidateAttachmentAudit("bootstrap_restore_attachments_missing", tmpRestorePath)

		setBackupRestoreWriteDeadline(w, time.Now())
		var result adminRestoreResult
		err = coordinator.ReplaceContext(r.Context(), func(current *serverRuntime) error {
			mode, err := isDatabaseBootstrapMode(current.DBs.DB)
			if err != nil {
				return err
			}
			if !mode || !csrfRequestValid(csrfSigner, r) || !bootstrapSetupGuard.Allow(r) {
				return errRestoreRevalidationDenied
			}
			return nil
		}, func(old *serverRuntime) (*serverRuntime, error) {
			var next *serverRuntime
			var restoreErr error
			validator := func(candidate string) error {
				return validateRestoreCandidate(candidate, hasManifest, rawBackupConsent)
			}
			result, next, restoreErr = restoreSQLiteBackupFromFile(r.Context(), old, dbURL, dbFilePath, tmpRestorePath, database.OpenRuntimeDBs, startRuntime, validator)
			if restoreErr == nil {
				bootstrapSetupGuard.Consume()
			}
			return next, restoreErr
		})
		if err != nil {
			log.Printf("bootstrap restore failed: %v", err)
			slog.Warn("admin_action", "action", "bootstrap_restore_failed", "reason", restoreFailureReason(result, err), "rolled_back", result.RolledBack, "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState, "commitment_reached", result.CommitmentReached)
			if result.RuntimeState == adminRuntimeUnknown {
				slog.Error("admin_backup_restore_stage", "stage", "bootstrap_runtime_recovery_failed", "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState)
			}
			if errors.Is(err, context.Canceled) && result.RuntimeState != adminRuntimeUnknown {
				return
			}
			if !result.CommitmentReached && result.RuntimeState != adminRuntimeUnknown && (errors.Is(err, errServerRuntimeBusy) || errors.Is(err, context.DeadlineExceeded)) {
				handleSetupPageWithStatus(w, tpl, csrfToken, adminBackupImportBusyMessage, http.StatusServiceUnavailable)
				return
			}
			if errors.Is(err, errRestoreRevalidationDenied) {
				handleSetupPageWithStatus(w, tpl, csrfToken, "Autorização do restore expirou. Recarregue /setup e tente novamente.", http.StatusForbidden)
				return
			}
			handleSetupPageWithStatus(w, tpl, csrfToken, adminRestoreFailureMessage(result), http.StatusInternalServerError)
			return
		}
		log.Printf("bootstrap restore completed successfully")
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", "/login")
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})

	mux.HandleFunc("/uploads/profile/", profileUploadRoute(authService, csrfSigner))

	// Secure workspace logo serve — validates that the requesting user is a member of the workspace.
	mux.HandleFunc("/uploads/workspaces/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		tail := strings.TrimPrefix(r.URL.Path, "/uploads/workspaces/")
		parts := strings.SplitN(tail, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			http.NotFound(w, r)
			return
		}
		workspaceID := parts[0]
		fileName := parts[1]
		if !safeUploadPathSegment(workspaceID) || !safeUploadFileName(fileName) {
			http.NotFound(w, r)
			return
		}
		contentType, ok := uploadedImageContentType(fileName)
		if !ok {
			http.NotFound(w, r)
			return
		}
		// Validate that the authenticated user is a member of this workspace.
		var count int
		if err := db.QueryRow(`SELECT COUNT(1) FROM workspace_members WHERE user_id = ? AND workspace_id = ?`, ctx.UserID, workspaceID).Scan(&count); err != nil || count == 0 {
			http.NotFound(w, r)
			return
		}
		fullPath, err := safeServedUploadPath(paths.WorkspaceUploadsDir(workspaceID), fileName)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		serveUploadedImage(w, r, fullPath, contentType)
	}))

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		bootstrapMode, err := isDatabaseBootstrapMode(db)
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if bootstrapMode {
			redirectToSetup(w, r)
			return
		}
		csrfToken := csrfSigner.ensureCookie(w, r)
		if r.Method == http.MethodGet {
			if isAuthenticated(w, r, authService) {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			handleLoginPage(w, tpl, csrfToken, "")
			return
		}
		if r.Method == http.MethodPost {
			if !csrfRequestValid(csrfSigner, r) {
				http.Error(w, "csrf token inválido", http.StatusForbidden)
				return
			}
			now := time.Now()
			if decision := rateLimiter.Allow(publicIPRateLimitKey("auth:login", r), loginRateLimitPolicy, now); !decision.Allowed {
				writeAuthAuditEvent(db, r, "", "", "LOGIN_RATE_LIMITED", map[string]string{"scope": "ip"})
				writeRateLimitExceeded(w, r, decision)
				return
			}
			if err := r.ParseForm(); err == nil {
				email := normalizeEmail(r.FormValue("email"))
				if email != "" {
					if decision := rateLimiter.Allow("auth:login:email:"+email, loginRateLimitPolicy, now); !decision.Allowed {
						writeAuthAuditEvent(db, r, "", "", "LOGIN_RATE_LIMITED", map[string]string{"scope": "email"})
						writeRateLimitExceeded(w, r, decision)
						return
					}
				}
			}
			handleLoginSubmit(w, r, tpl, authService, db, csrfToken)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/login/2fa", func(w http.ResponseWriter, r *http.Request) {
		csrfToken := csrfSigner.ensureCookie(w, r)
		if r.Method == http.MethodGet {
			handleLogin2FAPage(w, tpl, csrfToken, "")
			return
		}
		if r.Method == http.MethodPost {
			if !csrfRequestValid(csrfSigner, r) {
				http.Error(w, "csrf token inválido", http.StatusForbidden)
				return
			}
			if !allowRateLimit(w, r, publicIPRateLimitKey("auth:2fa", r), auth2FAIPRateLimitPolicy) {
				return
			}
			if preAuthCookie, err := r.Cookie(preAuthCookieName); err == nil && strings.TrimSpace(preAuthCookie.Value) != "" {
				if !allowRateLimit(w, r, tokenRateLimitKey("auth:2fa", preAuthCookie.Value), auth2FASessionRateLimitPolicy) {
					return
				}
			}
			handleLogin2FASubmit(w, r, tpl, authService, db, csrfToken)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/ativar-conta", func(w http.ResponseWriter, r *http.Request) {
		csrfToken := csrfSigner.ensureCookie(w, r)
		if r.Method == http.MethodGet {
			handleActivationPage(w, tpl, csrfToken, strings.TrimSpace(r.URL.Query().Get("token")), "")
			return
		}
		if r.Method == http.MethodPost {
			if !csrfRequestValid(csrfSigner, r) {
				http.Error(w, "csrf token inválido", http.StatusForbidden)
				return
			}
			now := time.Now()
			if decision := rateLimiter.Allow(publicIPRateLimitKey("auth:activation", r), activationRateLimitPolicy, now); !decision.Allowed {
				writeRateLimitExceeded(w, r, decision)
				return
			}
			token := strings.TrimSpace(r.FormValue("token"))
			if token != "" {
				if decision := rateLimiter.Allow(tokenRateLimitKey("auth:activation", token), activationTokenRateLimitPolicy, now); !decision.Allowed {
					writeRateLimitExceeded(w, r, decision)
					return
				}
			}
			password := r.FormValue("password")
			confirm := r.FormValue("password_confirm")
			if token == "" || password == "" || confirm == "" {
				handleActivationPage(w, tpl, csrfToken, token, "Preencha todos os campos.")
				return
			}
			if password != confirm {
				handleActivationPage(w, tpl, csrfToken, token, "As senhas não conferem.")
				return
			}
			if len(password) < 8 {
				handleActivationPage(w, tpl, csrfToken, token, "Use no mínimo 8 caracteres.")
				return
			}
			if err := authService.ActivateAccount(token, password); err != nil {
				handleActivationPage(w, tpl, csrfToken, token, "Token inválido ou expirado.")
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/logout", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handleLogout(w, r, authService)
	}))
	mux.HandleFunc("/session/check", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("/trocar-senha", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		switch r.Method {
		case http.MethodGet:
			handleRequiredPasswordChangePage(w, tpl, csrfTokenFromRequestCookie(r), "")
		case http.MethodPost:
			if !allowPasswordChangeRateLimit(w, r, rateLimiter, ctx.UserID, time.Now()) {
				return
			}
			handleRequiredPasswordChangeSubmit(w, r, tpl, authService, db, ctx, csrfTokenFromRequestCookie(r))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/workspace/switch", workspaceSwitchRoute(authService, csrfSigner))
	mux.HandleFunc("/ajuda", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permDashboardRead) {
			respondForbidden(w, r)
			return
		}

		var activeWorkspaceName string
		_ = db.QueryRow(`SELECT name FROM workspaces WHERE id = ?`, ctx.ActiveWorkspaceID).Scan(&activeWorkspaceName)
		wsType := rawWorkspaceType(db, ctx.ActiveWorkspaceID)
		isBusiness := wsType == models.WorkspaceTypeBusiness

		var userName, profilePhotoURL string
		var updatedAt int64
		_ = db.QueryRow(`SELECT name, COALESCE(profile_photo_path, ''), COALESCE(updated_at, unixepoch()) FROM users WHERE id = ?`, ctx.UserID).Scan(&userName, &profilePhotoURL, &updatedAt)

		userInitials := "US"
		if userName != "" {
			parts := strings.Fields(userName)
			if len(parts) == 1 {
				r := []rune(parts[0])
				if len(r) > 0 {
					userInitials = strings.ToUpper(string(r[0]))
				}
			} else if len(parts) > 1 {
				r1 := []rune(parts[0])
				rn := []rune(parts[len(parts)-1])
				if len(r1) > 0 && len(rn) > 0 {
					userInitials = strings.ToUpper(string(r1[0])) + strings.ToUpper(string(rn[0]))
				}
			}
		}

		userFirstName := "Usuário"
		if userName != "" {
			parts := strings.Fields(userName)
			if len(parts) > 0 {
				userFirstName = parts[0]
			}
		}

		fullPhotoURL := ""
		if profilePhotoURL != "" {
			fileName := strings.TrimPrefix(profilePhotoURL, "/uploads/profile/")
			if fileName != profilePhotoURL && fileName != "" {
				fullPath := filepath.Join(paths.ProfileUploadsDir(), fileName)
				if _, err := os.Stat(fullPath); err == nil {
					fullPhotoURL = fmt.Sprintf("%s?v=%d", profilePhotoURL, updatedAt)
				}
			}
		}

		data := struct {
			handlers.AppShellAccess
			Title               string
			UserName            string
			UserInitials        string
			UserFirstName       string
			NotificationCount   int
			ActiveWorkspaceName string
			ProfilePhotoURL     string
			IsBusiness          bool
		}{
			Title:               "Ajuda",
			UserName:            userName,
			UserInitials:        userInitials,
			UserFirstName:       userFirstName,
			NotificationCount:   handlers.QueryDashboardNotificationCount(db, ctx.UserID, ctx.ActiveWorkspaceID),
			ActiveWorkspaceName: activeWorkspaceName,
			ProfilePhotoURL:     fullPhotoURL,
			IsBusiness:          isBusiness,
			AppShellAccess:      handlers.QueryAppShellAccess(db, ctx.ActiveWorkspaceID, ctx.UserID, isBusiness),
		}

		if err := tpl.ExecuteTemplate(w, "ajuda-page", data); err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
	}))
	mux.HandleFunc("/workspace/context", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var wsType, themeToken string
		if err := db.QueryRow(`SELECT COALESCE(type, 'personal'), COALESCE(theme_token, '') FROM workspaces WHERE id = ?`, ctx.ActiveWorkspaceID).Scan(&wsType, &themeToken); err != nil {
			http.Error(w, "workspace not found", http.StatusNotFound)
			return
		}
		theme := handlers.ResolveWorkspaceTheme(themeToken, wsType)
		payload := struct {
			Type          string `json:"type"`
			ThemeToken    string `json:"theme_token"`
			ThemeName     string `json:"theme_name"`
			AccentRGB     string `json:"accent_rgb"`
			AccentSoftRGB string `json:"accent_soft_rgb"`
			AccentTextRGB string `json:"accent_text_rgb"`
		}{
			Type:          wsType,
			ThemeToken:    theme.Token,
			ThemeName:     theme.Nome,
			AccentRGB:     theme.AccentRGB,
			AccentSoftRGB: theme.AccentSoftRGB,
			AccentTextRGB: theme.AccentTextRGB,
		}
		if wsType != "business" {
			wsType = "personal"
		}
		payload.Type = wsType
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	mux.HandleFunc("/workspace/colors.css", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		serveWorkspaceColorStyles(w, r, db, ctx.ActiveWorkspaceID)
	}))
	mux.HandleFunc("/admin/reautenticar", adminReauthRoute(authService, csrfSigner, tpl, rateLimiter, securitySettingsRateLimitPolicy))
	mux.HandleFunc("/admin/seed-demo-b2b", seedDemoB2BRoute(db, authService, csrfSigner, rateLimiter, adminDebugMutationRateLimitPolicy))
	mux.HandleFunc("/admin/backups/exportar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/backups/exportar") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:backup:export", ctx, r), adminBackupExportRateLimitPolicy) {
			return
		}

		handleAdminBackupExport(w, r, db, dbFilePath, ctx.UserID)
	}))

	mux.HandleFunc("/dashboard/balance-series", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if !hasPermission(ctx.Role, permDashboardRead) {
			respondForbidden(w, r)
			return
		}
		h := &handlers.DashboardBalanceSeriesHandler{
			DB:          db,
			WorkspaceID: ctx.ActiveWorkspaceID,
		}
		h.ServeHTTP(w, r)
	}))

	registerDashboardRoute(mux, dbProvider, tpl, authService, csrfSigner, handlers.ScheduleRecurringMaterializationFallback)

	mux.HandleFunc("/transacoes/nova", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.CanCreateContact = hasPermission(ctx.Role, permTransactionsCreate)
		h.HandleNovaTransacao(w, r)
	}))
	mux.HandleFunc("/transacoes/preditiva", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleTransacaoPreditiva(w, r)
	}))
	mux.HandleFunc("/api/categorias/seletor", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleCategorySelector(w, r)
	}))
	mux.HandleFunc("/api/categorias/novo", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permConfigWrite) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleCategoryCreateForm(w, r)
	}))
	mux.HandleFunc("/api/categorias", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permConfigWrite) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleCategoryCreateAPI(w, r)
	}))
	mux.HandleFunc("/lancamentos", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		handlers.ScheduleRecurringMaterializationFallback(ctx.ActiveWorkspaceID)
		h.HandleListarTransacoes(w, r)
	}))

	mux.HandleFunc("/contatos", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		switch r.Method {
		case http.MethodGet:
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleContatosConceito(w, r)
		case http.MethodPost:
			if !hasPermission(ctx.Role, permTransactionsCreate) {
				respondForbidden(w, r)
				return
			}
			h.HandleCriarContato(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/contatos/novo", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleNovoContatoSheet(w, r)
	}))

	mux.HandleFunc("/contatos/options", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.HandleOptionsContato(w, r)
	}))

	mux.HandleFunc("/api/contatos/novo", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.HandleContatoInlineForm(w, r)
	}))
	mux.HandleFunc("/api/contatos/inline", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsCreate) {
			respondForbidden(w, r)
			return
		}
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.HandleContatoInlineCreate(w, r)
	}))
	mux.HandleFunc("/contatos/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := contatosBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		rest := strings.TrimPrefix(r.URL.Path, "/contatos/")
		if rest == "" {
			http.NotFound(w, r)
			return
		}
		parts := strings.Split(rest, "/")
		id := strings.TrimSpace(parts[0])
		if id == "" {
			http.NotFound(w, r)
			return
		}

		if len(parts) == 2 && parts[1] == "salvar" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !hasPermission(ctx.Role, permTransactionsUpdate) {
				respondForbidden(w, r)
				return
			}
			h.HandleAtualizarContato(w, r, id)
			return
		}
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet:
			if !hasPermission(ctx.Role, permTransactionsUpdate) {
				respondForbidden(w, r)
				return
			}
			h.HandleDetalheContato(w, r, id)
		case http.MethodDelete:
			if !models.HasPermission(&ctx.Member, models.PermissionContactsDelete) {
				respondForbidden(w, r)
				return
			}
			h.HandleExcluirContato(w, r, id)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	mux.HandleFunc("/transacoes", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		switch r.Method {
		case http.MethodGet:
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleListarTransacoes(w, r)
		case http.MethodPost:
			if !hasPermission(ctx.Role, permTransactionsCreate) {
				respondForbidden(w, r)
				return
			}
			h.HandleSalvarTransacao(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	mux.HandleFunc("/transacoes/bulk/delete", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsDelete) {
			respondForbidden(w, r)
			return
		}
		if !allowRateLimit(w, r, workspaceUserRouteRateLimitKey("financial:bulk", ctx, r.URL.Path), financialBulkRateLimitPolicy) {
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleBulkDelete(w, r)
	}))
	mux.HandleFunc("/transacoes/bulk/update", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsUpdate) {
			respondForbidden(w, r)
			return
		}
		if !allowRateLimit(w, r, workspaceUserRouteRateLimitKey("financial:bulk", ctx, r.URL.Path), financialBulkRateLimitPolicy) {
			return
		}
		h := txBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleBulkUpdate(w, r)
	}))
	mux.HandleFunc("/faturas", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleFaturasIndex(w, r)
	}))
	mux.HandleFunc("/faturas/conteudo", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleFaturasIndexContent(w, r)
	}))

	mux.HandleFunc("/cartoes/faturas/pagar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsSettle) {
			respondForbidden(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandlePagarFatura(w, r)
	}))
	mux.HandleFunc("/cartoes/faturas/reembolso", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		switch r.Method {
		case http.MethodGet:
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleFormReembolsoGeral(w, r)
		case http.MethodPost:
			if !hasPermission(ctx.Role, permInvoicesStatusUpdate) {
				respondForbidden(w, r)
				return
			}
			h.HandleRegistrarReembolsoGeral(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	mux.HandleFunc("/cartoes/faturas/reembolsos/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		rest := strings.TrimPrefix(r.URL.Path, "/cartoes/faturas/reembolsos/")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 || parts[0] == "" {
			http.NotFound(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		switch parts[1] {
		case "editar":
			if r.Method == http.MethodGet {
				if !hasPermission(ctx.Role, permTransactionsRead) {
					respondForbidden(w, r)
					return
				}
				h.HandleFormEditarReembolsoGeral(w, r, parts[0])
				return
			}
			if r.Method == http.MethodPost {
				if !hasPermission(ctx.Role, permInvoicesStatusUpdate) {
					respondForbidden(w, r)
					return
				}
				h.HandleAtualizarReembolsoGeral(w, r, parts[0])
				return
			}
		case "remover":
			if r.Method == http.MethodPost {
				if !hasPermission(ctx.Role, permInvoicesStatusUpdate) {
					respondForbidden(w, r)
					return
				}
				h.HandleRemoverReembolsoGeral(w, r, parts[0])
				return
			}
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc(invoicePaymentReversalPath, invoicePaymentReversalRoute(authService, csrfSigner, &faturasBase))

	mux.HandleFunc("/cartoes/faturas/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		invoiceID := strings.TrimPrefix(r.URL.Path, "/cartoes/faturas/")
		if invoiceID == "" || strings.Contains(invoiceID, "/") {
			http.NotFound(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleFaturaConceitoPorID(w, r, invoiceID)
	}))
	mux.HandleFunc("/cartoes/faturas-disponiveis/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		accountID := strings.TrimPrefix(r.URL.Path, "/cartoes/faturas-disponiveis/")
		if accountID == "" || strings.Contains(accountID, "/") {
			http.NotFound(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleListarFaturasDisponiveis(w, r, accountID)
	}))
	mux.HandleFunc("/cartoes/fatura-destino/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		accountID := strings.TrimPrefix(r.URL.Path, "/cartoes/fatura-destino/")
		if accountID == "" || strings.Contains(accountID, "/") {
			http.NotFound(w, r)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleResolverDestinoFatura(w, r, accountID)
	}))
	mux.HandleFunc("/cartoes/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		rest := strings.TrimPrefix(r.URL.Path, "/cartoes/")
		parts := strings.Split(rest, "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] != "faturas" {
			http.NotFound(w, r)
			return
		}
		mesStr := r.URL.Query().Get("mes")
		anoStr := r.URL.Query().Get("ano")
		mes, mesErr := strconv.Atoi(mesStr)
		ano, anoErr := strconv.Atoi(anoStr)
		if mesErr != nil || anoErr != nil {
			http.Error(w, "competência inválida", http.StatusBadRequest)
			return
		}
		h := faturasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		if len(parts) == 2 && r.Method == http.MethodGet {
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleExibirFaturaPorCartaoMes(w, r, parts[0], mes, ano)
			return
		}
		if len(parts) == 3 && parts[2] == "abrir" && r.Method == http.MethodPost {
			if !hasPermission(ctx.Role, permInvoicesStatusUpdate) {
				respondForbidden(w, r)
				return
			}
			h.HandleAbrirFaturaPorCartaoMes(w, r, parts[0], mes, ano)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))

	registerTransacoesRoutes(mux, dbProvider, authService, csrfSigner, &txBase)

	registerInvestimentosRoutes(mux, authService, csrfSigner, &investimentosBase)

	mux.HandleFunc("/metas", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := metasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		switch r.Method {
		case http.MethodGet:
			if !hasPermission(ctx.Role, permDashboardRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleMetasConceito(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))

	registerReservasRemovalTombstones(mux)

	mux.HandleFunc("/metas/novo", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permGoalsWrite) {
			respondForbidden(w, r)
			return
		}
		h := metasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleNovaMeta(w, r)
	}))
	mux.HandleFunc("/metas/limite", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permGoalsWrite) {
			respondForbidden(w, r)
			return
		}
		h := metasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleCriarLimite(w, r)
	}))
	mux.HandleFunc("/metas/limite/historico", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permDashboardRead) {
			respondForbidden(w, r)
			return
		}
		h := metasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleHistoricoLimite(w, r)
	}))
	mux.HandleFunc("/metas/limite/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method == http.MethodDelete {
			if !hasPermission(ctx.Role, permGoalsWrite) {
				respondForbidden(w, r)
				return
			}
			h := metasBase
			h.WorkspaceID = ctx.ActiveWorkspaceID
			h.UserID = ctx.UserID
			h.HandleDeleteLimite(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))

	mux.HandleFunc("/relatorios", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		switch r.Method {
		case http.MethodGet:
			if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
				respondForbidden(w, r)
				return
			}
			h.HandleRelatoriosConceito(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	mux.HandleFunc("/relatorios/export.csv", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarCSV(w, r)
	}))
	mux.HandleFunc("/relatorios/dre.pdf", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarDREPDF(w, r)
	}))
	mux.HandleFunc("/relatorios/caixa.pdf", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarCaixaPDF(w, r)
	}))
	mux.HandleFunc("/relatorios/contabil.pdf", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarContabilPDF(w, r)
	}))
	mux.HandleFunc("/relatorios/contabil-resumo.csv", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarContabilResumoCSV(w, r)
	}))
	mux.HandleFunc("/relatorios/contabil-macros.csv", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarContabilMacrosCSV(w, r)
	}))
	mux.HandleFunc("/relatorios/contabil-saldos.csv", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarContabilSaldosCSV(w, r)
	}))
	mux.HandleFunc("/relatorios/contabil.zip", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarContabilZIP(w, r)
	}))
	mux.HandleFunc("/relatorios/export.pdf", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, models.PermissionReportsView) {
			respondForbidden(w, r)
			return
		}
		h := relBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.ActorRole = ctx.Role
		h.HandleExportarExtratoPDF(w, r)
	}))

	mux.HandleFunc("/contas", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := contasBase
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		h.HandleContasConceito(w, r)
	}))

	mux.HandleFunc("/notificacoes", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := bindNotificacoesHandler(ctx)
		h.HandleExibirNotificacoes(w, r)
	}))
	mux.HandleFunc("/notificacoes/limpar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permTransactionsRead) {
			respondForbidden(w, r)
			return
		}
		h := bindNotificacoesHandler(ctx)
		h.HandleLimparTudo(w, r)
	}))
	mux.HandleFunc("/notificacoes/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		rest := strings.TrimPrefix(r.URL.Path, "/notificacoes/")
		parts := strings.Split(rest, "/")

		// Case 1: DELETE /notificacoes/{key}
		if len(parts) == 1 && r.Method == http.MethodDelete {
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h := notificacoesBase
			h.WorkspaceID = ctx.ActiveWorkspaceID
			h.UserID = ctx.UserID
			h.HandleApagarNotificacao(w, r, parts[0])
			return
		}

		// Case 2: POST /notificacoes/{key}/apagar
		if len(parts) == 2 && parts[1] == "apagar" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h := notificacoesBase
			h.WorkspaceID = ctx.ActiveWorkspaceID
			h.UserID = ctx.UserID
			h.HandleApagarNotificacao(w, r, parts[0])
			return
		}

		http.NotFound(w, r)
	}))

	mux.HandleFunc("/configuracoes", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := newConfigHandler(ctx)
		h.HandleConfiguracoesConceito(w, r)
	}))

	mux.HandleFunc("/configuracoes/categorias", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := newConfigHandler(ctx)
		if r.Method == http.MethodGet {
			if !models.HasPermission(&ctx.Member, string(permConfigRead)) {
				respondForbidden(w, r)
				return
			}
			h.HandleConfiguracoesSection(w, r, "categorias")
			return
		}
		if r.Method == http.MethodPost {
			if !hasPermission(ctx.Role, permConfigWrite) {
				respondForbidden(w, r)
				return
			}
			h.HandleCategoriasCreate(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc("/configuracoes/contas", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := newConfigHandler(ctx)
		if r.Method == http.MethodGet {
			if !models.HasPermission(&ctx.Member, string(permConfigRead)) {
				respondForbidden(w, r)
				return
			}
			h.HandleConfiguracoesSection(w, r, "contas")
			return
		}
		if r.Method == http.MethodPost {
			if !hasPermission(ctx.Role, permConfigWrite) {
				respondForbidden(w, r)
				return
			}
			h.HandleContasCreate(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc("/configuracoes/cartoes", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := newConfigHandler(ctx)
		if r.Method == http.MethodGet {
			if !models.HasPermission(&ctx.Member, string(permConfigRead)) {
				respondForbidden(w, r)
				return
			}
			h.HandleConfiguracoesSection(w, r, "cartoes")
			return
		}
		if r.Method == http.MethodPost {
			if !hasPermission(ctx.Role, permConfigWrite) {
				respondForbidden(w, r)
				return
			}
			h.HandleCartoesCreate(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc("/configuracoes/contas/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if !models.HasPermission(&ctx.Member, string(permConfigWrite)) {
			respondForbidden(w, r)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/configuracoes/contas/")
		parts := strings.Split(rest, "/")
		if len(parts) < 1 || strings.TrimSpace(parts[0]) == "" {
			http.NotFound(w, r)
			return
		}
		id := parts[0]
		h := newConfigHandler(ctx)

		if len(parts) == 1 {
			if r.Method == http.MethodGet {
				h.HandleContasView(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "formulario" {
			if r.Method == http.MethodGet {
				h.HandleContasInlineForm(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "salvar" {
			if r.Method == http.MethodPost {
				h.HandleContasInlineSave(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "conciliar" {
			switch r.Method {
			case http.MethodGet:
				h.HandleContaBalanceAdjustmentForm(w, r, id)
			case http.MethodPost:
				h.HandleContaBalanceAdjustment(w, r, id)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if len(parts) == 2 && parts[1] == "arquivar" {
			if r.Method == http.MethodPost {
				h.HandleContaArchive(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "reativar" {
			if r.Method == http.MethodPost {
				h.HandleContaUnarchive(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && (parts[1] == "subir" || parts[1] == "descer") {
			if r.Method == http.MethodPost {
				h.HandleContasReorder(w, r, id, map[string]string{"subir": "up", "descer": "down"}[parts[1]])
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, r)
	}))
	mux.HandleFunc("/configuracoes/cartoes/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if !models.HasPermission(&ctx.Member, string(permConfigWrite)) {
			respondForbidden(w, r)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/configuracoes/cartoes/")
		parts := strings.Split(rest, "/")
		if len(parts) < 1 || strings.TrimSpace(parts[0]) == "" {
			http.NotFound(w, r)
			return
		}
		id := parts[0]
		h := newConfigHandler(ctx)

		if len(parts) == 1 {
			if r.Method == http.MethodGet {
				h.HandleCartoesView(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "formulario" {
			if r.Method == http.MethodGet {
				h.HandleCartoesInlineForm(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "salvar" {
			if r.Method == http.MethodPost {
				h.HandleCartoesInlineSave(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "arquivar" {
			if r.Method == http.MethodPost {
				h.HandleCartaoArchive(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "reativar" {
			if r.Method == http.MethodPost {
				h.HandleCartaoUnarchive(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && (parts[1] == "subir" || parts[1] == "descer") {
			if r.Method == http.MethodPost {
				h.HandleCartoesReorder(w, r, id, map[string]string{"subir": "up", "descer": "down"}[parts[1]])
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, r)
	}))
	mux.HandleFunc("/configuracoes/workspace", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := newConfigHandler(ctx)
		if r.Method == http.MethodGet {
			if !models.HasPermission(&ctx.Member, string(permConfigRead)) {
				respondForbidden(w, r)
				return
			}
			if rawWorkspaceType(db, ctx.ActiveWorkspaceID) != models.WorkspaceTypeBusiness {
				h.RenderConfigSectionWithFlashStatus(w, "workspace", "Perfil corporativo disponível apenas para workspaces Business.", "", http.StatusForbidden)
				return
			}
			h.HandleConfiguracoesSection(w, r, "workspace")
			return
		}
		if r.Method == http.MethodPost {
			if !models.HasPermission(&ctx.Member, string(permConfigWrite)) {
				respondForbidden(w, r)
				return
			}
			if rawWorkspaceType(db, ctx.ActiveWorkspaceID) != models.WorkspaceTypeBusiness {
				h.RenderConfigSectionWithFlashStatus(w, "workspace", "Perfil corporativo disponível apenas para workspaces Business.", "", http.StatusForbidden)
				return
			}
			h.HandleWorkspaceCorporateProfileUpdate(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc("/configuracoes/perfil", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := newConfigHandler(ctx)
		if r.Method == http.MethodGet {
			if !hasPermission(ctx.Role, permProfileRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleConfiguracoesSection(w, r, "perfil")
			return
		}
		if r.Method == http.MethodPost {
			if !hasPermission(ctx.Role, permProfileWrite) {
				respondForbidden(w, r)
				return
			}
			h.HandlePerfilUpdate(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	mux.HandleFunc("/configuracoes/perfil/padrao", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permProfileWrite) {
			respondForbidden(w, r)
			return
		}
		h := newConfigHandler(ctx)
		h.HandlePerfilDefaultWorkspaceUpdate(w, r)
	}))
	mux.HandleFunc("/configuracoes/perfil/senha", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permProfileWrite) {
			respondForbidden(w, r)
			return
		}
		if !allowPasswordChangeRateLimit(w, r, rateLimiter, ctx.UserID, time.Now()) {
			return
		}
		h := newConfigHandler(ctx)
		h.HandlePasswordChange(w, r)
	}))
	mux.HandleFunc("/configuracoes/perfil/sessoes/revogar-outras", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !hasPermission(ctx.Role, permProfileWrite) {
			respondForbidden(w, r)
			return
		}
		h := newConfigHandler(ctx)
		h.HandleRevokeOtherSessions(w, r)
	}))
	mux.HandleFunc("/configuracoes/seguranca", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handleSecuritySettingsPage(w, r, tpl, authService, ctx.UserID)
	}))
	mux.HandleFunc("/configuracoes/seguranca/totp/setup", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("security:totp:setup", ctx, r), securitySettingsRateLimitPolicy) {
			return
		}
		handleTOTPSetupStart(w, r, tpl, authService, ctx.UserID)
	}))
	mux.HandleFunc("/configuracoes/seguranca/totp/confirmar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("security:totp:confirm", ctx, r), securitySettingsRateLimitPolicy) {
			return
		}
		handleTOTPSetupConfirm(w, r, tpl, authService, db, ctx.UserID, ctx.SessionToken)
	}))
	mux.HandleFunc("/configuracoes/seguranca/totp/cancelar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("security:totp:cancel", ctx, r), securitySettingsRateLimitPolicy) {
			return
		}
		handleTOTPCancel(w, r, tpl)
	}))
	mux.HandleFunc("/configuracoes/seguranca/totp/desativar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("security:totp:disable", ctx, r), securitySettingsRateLimitPolicy) {
			return
		}
		handleTOTPDisable(w, r, tpl, authService, db, ctx.UserID, ctx.SessionToken)
	}))
	mux.HandleFunc("/configuracoes/seguranca/backup-codes/regenerar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("security:backup-codes:regenerate", ctx, r), securitySettingsRateLimitPolicy) {
			return
		}
		handleBackupCodesRegenerate(w, r, tpl, authService, db, ctx.UserID)
	}))
	mux.HandleFunc("/configuracoes/membros", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		respondForbidden(w, r)
	}))
	mux.HandleFunc("/configuracoes/categorias/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if !models.HasPermission(&ctx.Member, string(permConfigWrite)) {
			respondForbidden(w, r)
			return
		}
		h := newConfigHandler(ctx)
		rest := strings.TrimPrefix(r.URL.Path, "/configuracoes/categorias/")
		parts := strings.Split(rest, "/")
		if len(parts) < 1 || parts[0] == "" {
			http.NotFound(w, r)
			return
		}
		id := parts[0]
		if len(parts) == 1 {
			if r.Method == http.MethodGet {
				h.HandleCategoriasView(w, r, id)
				return
			}
			if r.Method == http.MethodDelete {
				h.HandleCategoriasDelete(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "formulario" {
			if r.Method == http.MethodGet {
				h.HandleCategoriasInlineForm(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "salvar" {
			if r.Method == http.MethodPost {
				h.HandleCategoriasInlineSave(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.NotFound(w, r)
	}))
	registerAdminUpdateRoutes(mux, authService, csrfSigner, newConfigHandler)
	mux.HandleFunc("/admin/usuarios", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		h := newConfigHandler(ctx)
		h.HandleConfiguracoesSection(w, r, "admin-users")
	}))
	mux.HandleFunc("/admin/usuarios/salvar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/usuarios") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:users-save", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Info("admin_action", "action", "admin_users_save", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminUsersSave(w, r)
	}))
	mux.HandleFunc("/admin/usuarios/reset-senha", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/usuarios") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:reset-password", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Warn("admin_action", "action", "admin_users_reset_password", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminUsersResetPassword(w, r)
	}))
	mux.HandleFunc("/admin/usuarios/desativar-2fa", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/usuarios") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:disable-2fa", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Warn("admin_action", "action", "admin_users_disable_2fa", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminUsersDisable2FA(w, r)
	}))
	mux.HandleFunc("/admin/usuarios/revogar-sessoes", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/usuarios") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:revoke-sessions", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Warn("admin_action", "action", "admin_users_revoke_sessions", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminUsersRevokeSessions(w, r)
	}))
	mux.HandleFunc("/admin/workspaces", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:workspaces-save", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		h.HandleConfiguracoesSection(w, r, "admin-workspaces")
	}))
	mux.HandleFunc("/admin/workspaces/salvar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/workspaces") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:workspaces-edit", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Info("admin_action", "action", "admin_workspace_create", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminWorkspacesCreate(w, r)
	}))
	mux.HandleFunc("/admin/workspaces/editar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/workspaces") {
			return
		}
		h := newConfigHandler(ctx)
		workspaceID := strings.TrimSpace(r.FormValue("workspace_id"))
		slog.Info("admin_action", "action", "admin_workspace_edit", "actor_user_id", ctx.UserID, "target_workspace_id", workspaceID, "client_ip", clientIP(r))
		h.HandleAdminWorkspaceEdit(w, r, workspaceID)
	}))
	mux.HandleFunc("/workspaces/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/workspaces") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:workspace-delete", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		workspaceID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/workspaces/"))
		if workspaceID == "" || strings.Contains(workspaceID, "/") {
			http.NotFound(w, r)
			return
		}
		h := newConfigHandler(ctx)
		slog.Warn("admin_action", "action", "admin_workspace_delete", "actor_user_id", ctx.UserID, "target_workspace_id", workspaceID, "client_ip", clientIP(r))
		h.HandleAdminWorkspaceDelete(w, r, workspaceID)
	}))
	mux.HandleFunc("/users/", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/usuarios") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:user-delete", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		userID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/users/"))
		if userID == "" || strings.Contains(userID, "/") {
			http.NotFound(w, r)
			return
		}
		h := newConfigHandler(ctx)
		slog.Warn("admin_action", "action", "admin_user_delete", "actor_user_id", ctx.UserID, "target_user_id", userID, "client_ip", clientIP(r))
		h.HandleAdminUserDelete(w, r, userID)
	}))
	mux.HandleFunc("/workspace/list", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		type wsItem struct {
			ID         string
			Name       string
			Type       string
			ThemeToken string
		}
		var workspaces []wsItem
		rows, err := db.Query(`
			SELECT w.id, w.name, COALESCE(w.type, 'personal'), COALESCE(w.theme_token, '')
			FROM workspaces w
			JOIN workspace_members wm ON w.id = wm.workspace_id
			WHERE wm.user_id = ?
			ORDER BY wm.joined_at ASC
		`, ctx.UserID)
		if err != nil {
			slog.Error("workspace list query failed", "user_id", ctx.UserID, "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var ws wsItem
			if err := rows.Scan(&ws.ID, &ws.Name, &ws.Type, &ws.ThemeToken); err != nil {
				slog.Error("workspace list scan failed", "user_id", ctx.UserID, "error", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			workspaces = append(workspaces, ws)
		}
		if err := rows.Err(); err != nil {
			slog.Error("workspace list iteration failed", "user_id", ctx.UserID, "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		slog.Debug("workspace list loaded", "user_id", ctx.UserID, "workspace_count", len(workspaces))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		for _, ws := range workspaces {
			theme := handlers.ResolveWorkspaceTheme(ws.ThemeToken, ws.Type)
			active := "false"
			if ws.ID == ctx.ActiveWorkspaceID {
				active = "true"
			}
			typeLabel := "Pessoal"
			if ws.Type == "business" {
				typeLabel = "Empresarial"
			}
			fmt.Fprintf(w,
				`<button type="button"`+
					` hx-post="/workspace/switch"`+
					` hx-vals="{&quot;workspace_id&quot;:&quot;%s&quot;}"`+
					` hx-target="body"`+
					` hx-swap="none"`+
					` data-onclick="closeWorkspaceDrawer"`+
					` class="cb-v2-workspace-choice w-full flex items-center gap-3 rounded-xl border border-zinc-200/60 dark:border-white/[0.08] bg-zinc-50/60 dark:bg-white/[0.04] px-4 py-3 text-left text-sm font-medium text-zinc-700 dark:text-white/70 hover:bg-zinc-100/80 dark:hover:bg-white/[0.08] active:scale-95 transition-all"`+
					` data-workspace-theme="%s" data-workspace-active="%s">`+
					`<i data-lucide="layout-grid" class="cb-v2-workspace-choice-icon w-4 h-4 shrink-0"></i><span class="min-w-0 flex-1">`+
					`<span class="block truncate">%s</span>`+
					`<span class="cb-v2-workspace-choice-meta block text-[11px] text-[var(--cb-text-muted)]">%s · tema %s</span></span>`+
					`</button>`,
				template.HTMLEscapeString(ws.ID), template.HTMLEscapeString(theme.Token), active, template.HTMLEscapeString(ws.Name), typeLabel, strings.ToLower(template.HTMLEscapeString(theme.Nome)),
			)
		}
		if len(workspaces) == 0 {
			fmt.Fprintf(w, `<p class="text-xs text-[var(--cb-text-muted)] px-2">Nenhum workspace disponível</p>`)
		}
	}))
	mux.HandleFunc("/admin/backups", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !requireGlobalAdmin(w, r, ctx) {
			return
		}
		h := newConfigHandler(ctx)
		h.HandleConfiguracoesSection(w, r, "admin-backups")
	}))
	mux.HandleFunc("/admin/backups/importar", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		started := time.Now()
		var preliminaryCtx authContext
		readCtx, cancelRead := context.WithTimeout(r.Context(), serverRuntimeImportReadWait)
		defer cancelRead()
		if err := coordinator.ReadContext(readCtx, func(current *serverRuntime) error {
			var authErr error
			preliminaryCtx, authErr = resolveAdminRestoreIdentity(w, r, current.DBs.DB)
			if authErr != nil {
				return authErr
			}
			recent, authErr := auth.NewService(current.DBs.DB).SessionRecentlyAuthenticated(preliminaryCtx.SessionToken, time.Now(), recentAdminAuthenticationWindow)
			if authErr != nil {
				return authErr
			}
			if !recent {
				return errRecentAdminAuthenticationRequired
			}
			return nil
		}); err != nil {
			switch {
			case errors.Is(err, errRecentAdminAuthenticationRequired):
				redirectToAdminReauthentication(w, r, "/admin/backups")
			case errors.Is(err, errRestoreRevalidationDenied):
				writeAdminBackupImportForbidden(w, r)
			case errors.Is(err, context.Canceled):
				slog.Info("admin_action", "action", "backup_import_canceled", "stage", "preliminary_read", "client_ip", clientIP(r))
			case errors.Is(err, context.DeadlineExceeded), errors.Is(err, errServerRuntimeBusy):
				slog.Warn("admin_action", "action", "backup_import_busy", "stage", "preliminary_read", "client_ip", clientIP(r), "wait_ms", time.Since(started).Milliseconds())
				writeAdminBackupImportFailure(w, adminBackupImportBusyMessage, http.StatusConflict)
			default:
				http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			}
			return
		}
		backupImportRateLimitKey := userIPRateLimitKey("admin_backup_import", preliminaryCtx, r)
		if decision := rateLimiter.Allow(backupImportRateLimitKey, adminBackupImportRateLimitPolicy, time.Now()); !decision.Allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(decision.RetryAfter)))
			writeAdminBackupImportFailure(w, adminBackupImportRateLimitMessage(retryAfterSeconds(decision.RetryAfter)), http.StatusTooManyRequests)
			slog.Warn("rate_limit_blocked",
				"family", "admin_backup_import",
				"key_hash", rateLimitKeyHash(backupImportRateLimitKey),
				"client_ip", clientIP(r),
				"method", r.Method,
				"path", r.URL.Path,
				"actor_user_id", preliminaryCtx.UserID,
				"retry_after", retryAfterSeconds(decision.RetryAfter),
			)
			return
		}
		slog.Info("admin_action", "action", "backup_import_attempt", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r))
		setAdminBackupImportReadDeadline(w, time.Now())
		setAdminBackupImportWriteDeadline(w, time.Now())
		r.Body = http.MaxBytesReader(w, r.Body, adminBackupImportMaxBodyBytes)
		if err := r.ParseMultipartForm(adminBackupImportMaxBodyBytes); err != nil {
			var maxBytesErr *http.MaxBytesError
			switch {
			case errors.As(err, &maxBytesErr):
				slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", "multipart_too_large")
				writeAdminBackupImportFailure(w, adminBackupImportTooLargeMessage, http.StatusRequestEntityTooLarge)
			case isBackupRequestTimeout(err):
				slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonTimeout)
				writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonTimeout), http.StatusRequestTimeout)
			case errors.Is(err, context.Canceled):
				slog.Info("admin_action", "action", "backup_import_canceled", "stage", "multipart_read", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r))
			default:
				slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonMalformedUpload)
				writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonMalformedUpload), http.StatusBadRequest)
			}
			return
		}
		if !csrfRequestValid(csrfSigner, r) {
			writeAdminBackupImportForbidden(w, r)
			return
		}
		file, header, err := r.FormFile("backup_file")
		if err != nil {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonMissingFile)
			writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonMissingFile), http.StatusBadRequest)
			return
		}
		defer file.Close()
		slog.Info("admin_action", "action", "backup_import_received", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "bytes", header.Size)
		if strings.ToLower(filepath.Ext(header.Filename)) != ".db" {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonInvalidExtension)
			writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonInvalidExtension), http.StatusBadRequest)
			return
		}
		manifestFile, _, manifestErr := r.FormFile("manifest_file")
		hasManifest := manifestErr == nil
		if manifestErr != nil && !errors.Is(manifestErr, http.ErrMissingFile) {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonManifestReadFailed)
			writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonManifestReadFailed), http.StatusBadRequest)
			return
		}
		if hasManifest {
			defer manifestFile.Close()
		}
		rawBackupConsent := r.FormValue("legacy_restore") == "1" || r.FormValue("raw_backup_consent") == "1"
		if hasManifest && rawBackupConsent {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonManifestConflict)
			writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonManifestConflict), http.StatusBadRequest)
			return
		}
		if !hasManifest && !rawBackupConsent {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonRawConsentRequired)
			writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonRawConsentRequired), http.StatusBadRequest)
			return
		}

		tmpPath, cleanup, err := saveAdminBackupImportUpload(dbFilePath, header.Filename, file)
		if err != nil {
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonUploadSaveFailed)
			writeAdminBackupImportFailure(w, "Não foi possível preparar o backup.", http.StatusInternalServerError)
			return
		}
		defer cleanup()
		if hasManifest {
			if err := saveRestoreManifestUpload(tmpPath, manifestFile); err != nil {
				if errors.Is(err, errRestoreManifestInvalidUpload) {
					slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonManifestInvalid)
					writeAdminBackupImportFailure(w, backupRejectionMessage(backupReasonManifestInvalid), http.StatusBadRequest)
				} else {
					slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", backupReasonManifestSaveFailed)
					writeAdminBackupImportFailure(w, "Não foi possível preparar o manifesto.", http.StatusInternalServerError)
				}
				return
			}
		}

		if err := validateRestoreCandidate(tmpPath, hasManifest, rawBackupConsent); err != nil {
			reason, message := backupErrorDetails(err)
			slog.Warn("admin_action", "action", "backup_import_validation_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", reason)
			writeAdminBackupImportFailure(w, message, http.StatusBadRequest)
			return
		}
		if rawBackupConsent {
			slog.Warn("admin_action", "action", "backup_import_without_manifest", "classification", "raw_sqlite_no_manifest", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r))
		}
		logCandidateAttachmentAudit("backup_import_attachments_missing", tmpPath)

		setAdminBackupImportWriteDeadline(w, time.Now())
		var result adminRestoreResult
		err = coordinator.ReplaceContext(r.Context(), func(current *serverRuntime) error {
			_, authErr := revalidateAdminRestoreRequest(w, r, current.DBs.DB, csrfSigner)
			if authErr != nil {
				logSecurityEvent(current.DBs.DB, r, preliminaryCtx.ActiveWorkspaceID, preliminaryCtx.UserID, "security.tampering", "CRITICAL", map[string]any{"reason": "restore_revalidation_denied"})
			}
			return authErr
		}, func(old *serverRuntime) (*serverRuntime, error) {
			var next *serverRuntime
			var restoreErr error
			validator := func(candidate string) error {
				return validateRestoreCandidate(candidate, hasManifest, rawBackupConsent)
			}
			result, next, restoreErr = restoreSQLiteBackupFromFile(r.Context(), old, dbURL, dbFilePath, tmpPath, database.OpenRuntimeDBs, startRuntime, validator)
			return next, restoreErr
		})
		if err != nil {
			if result.RuntimeState == adminRuntimeUnknown {
				slog.Error("admin_backup_restore_stage", "stage", "import_runtime_recovery_failed", "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState)
			}
			if !result.CommitmentReached && result.RuntimeState != adminRuntimeUnknown && (errors.Is(err, errServerRuntimeBusy) || errors.Is(err, context.DeadlineExceeded)) {
				slog.Warn("admin_action", "action", "backup_import_busy", "stage", "replace_lock", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "wait_ms", time.Since(started).Milliseconds())
				writeAdminBackupImportFailure(w, adminBackupImportBusyMessage, http.StatusConflict)
				return
			}
			if errors.Is(err, context.Canceled) && !result.CommitmentReached && result.RuntimeState != adminRuntimeUnknown {
				slog.Info("admin_action", "action", "backup_import_canceled", "stage", "replace_lock", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "elapsed_ms", time.Since(started).Milliseconds())
				return
			}
			reason := restoreFailureReason(result, err)
			slog.Warn("admin_action", "action", "backup_import_failed", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "reason", reason, "rolled_back", result.RolledBack, "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState, "commitment_reached", result.CommitmentReached)
			if errors.Is(err, errRecentAdminAuthenticationRequired) {
				redirectToAdminReauthentication(w, r, "/admin/backups")
				return
			}
			if errors.Is(err, errRestoreRevalidationDenied) {
				writeAdminBackupImportForbidden(w, r)
				return
			}
			writeAdminBackupImportFailure(w, adminRestoreFailureMessage(result), http.StatusInternalServerError)
			return
		}
		slog.Warn("admin_action", "action", "backup_import", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "duration_ms", time.Since(started).Milliseconds(), "rolled_back", result.RolledBack)
		if r.Context().Err() != nil {
			slog.Info("admin_action", "action", "backup_import_client_canceled_after_commit", "actor_user_id", preliminaryCtx.UserID, "client_ip", clientIP(r), "duration_ms", time.Since(started).Milliseconds())
		}
		writeAdminBackupImportSuccess(w, r)
	})
	mux.HandleFunc("/admin/auditoria", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !isGlobalAdmin(ctx) {
			logAdminAuditTampering(r, ctx)
			respondForbidden(w, r)
			return
		}
		h := newConfigHandler(ctx)
		h.AuditEventFilter = strings.TrimSpace(r.URL.Query().Get("event_type"))
		h.AuditSeverityFilter = strings.TrimSpace(r.URL.Query().Get("severity"))
		if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "auditoria-table-body" {
			h.HandleAdminAuditoriaRows(w, r)
			return
		}
		h.HandleConfiguracoesSection(w, r, "admin-auditoria")
	}))
	mux.HandleFunc("/admin/auditoria/salvar", withAuth(authService, csrfSigner, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !isGlobalAdmin(ctx) {
			logAdminAuditTampering(r, ctx)
			respondForbidden(w, r)
			return
		}
		if !requireRecentAuthentication(w, r, authService, ctx, "/admin/auditoria") {
			return
		}
		if !allowRateLimit(w, r, userIPRateLimitKey("admin:identity:auditoria-save", ctx, r), adminIdentityMutationRateLimitPolicy) {
			return
		}
		h := newConfigHandler(ctx)
		slog.Info("admin_action", "action", "admin_auditoria_save", "actor_user_id", ctx.UserID, "client_ip", clientIP(r))
		h.HandleAdminAuditoriaSave(w, r)
	}))

	registerHealthRoute(mux, coordinator)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	slog.Info("ContaBase rodando", "url", fmt.Sprintf("http://localhost:%s", port))
	serverHandler := coordinator.Middleware(
		securityAudit.Middleware(securityHeaders(enforceRemoteHTTPS(limitTransactionMutationBodies(mux)))),
		isRuntimeLeaseBypassRequest,
	)
	server := newHTTPServer(":"+port, serverHandler)
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()
	shutdownSignal, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	select {
	case <-shutdownSignal.Done():
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
		}
	}
	if err := server.Shutdown(context.Background()); err != nil {
		slog.Error("server graceful shutdown failed", "error", err)
	}
	if err := coordinator.Close(); err != nil {
		slog.Error("server runtime shutdown failed", "error", err)
	}
}

type authContext struct {
	UserID            string
	ActiveWorkspaceID string
	Role              string
	Member            models.WorkspaceMember
	SessionToken      string
	CSRFToken         string
	SecureCookie      bool
}

func withAuth(authService *auth.Service, csrfSigner *csrfSigner, next func(http.ResponseWriter, *http.Request, authContext)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSpace(r.URL.Path)
		if isBootstrapPublicPath(path) {
			next(w, r, authContext{})
			return
		}
		bootstrapMode, err := isDatabaseBootstrapMode(authService.DB)
		if err != nil {
			slog.Error("bootstrap mode check failed", "error", err, "path", r.URL.Path)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if bootstrapMode {
			redirectToSetup(w, r)
			return
		}
		if isAuthenticationPipelinePath(r.URL.Path) {
			next(w, r, authContext{})
			return
		}
		slog.Debug("withAuth request start", "method", r.Method, "path", r.URL.Path, "hx", r.Header.Get("HX-Request") == "true")
		csrfToken := csrfSigner.ensureCookie(w, r)
		if isMutationMethod(r.Method) && !csrfRequestValid(csrfSigner, r) {
			slog.Error("csrf validation failed", "method", r.Method, "path", r.URL.Path)
			http.Error(w, "csrf token invalido", http.StatusForbidden)
			return
		}
		ctx, ok := resolveAuthContext(w, r, authService)
		if !ok {
			slog.Debug("withAuth unauthorized request", "method", r.Method, "path", r.URL.Path)
			respondUnauthorized(w, r)
			return
		}
		ctx.CSRFToken = csrfToken
		ctx.SecureCookie = shouldUseSecureCookie(r)
		slog.Debug("withAuth context resolved", "user_id", ctx.UserID, "workspace_id", ctx.ActiveWorkspaceID, "role", ctx.Role)
		recordAuthenticatedAuditContext(r, ctx)

		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")

		r = r.WithContext(context.WithValue(r.Context(), authContextKey, ctx))
		if !temporaryPasswordPathAllowed(r.URL.Path) {
			state, err := authService.TemporaryPasswordState(ctx.UserID, time.Now())
			if err != nil {
				slog.Error("temporary password state check failed", "error", err, "user_id", ctx.UserID)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			if state.Required {
				if r.Header.Get("HX-Request") == "true" {
					w.Header().Set("HX-Redirect", "/trocar-senha")
					w.WriteHeader(http.StatusOK)
					return
				}
				http.Redirect(w, r, "/trocar-senha", http.StatusSeeOther)
				return
			}
		}
		next(w, r, ctx)
	}
}

func resolveAdminRestoreIdentity(w http.ResponseWriter, r *http.Request, db *sql.DB) (authContext, error) {
	if db == nil || r == nil {
		return authContext{}, errRestoreRevalidationDenied
	}
	bootstrapMode, err := isDatabaseBootstrapMode(db)
	if err != nil {
		return authContext{}, err
	}
	if bootstrapMode {
		return authContext{}, errRestoreRevalidationDenied
	}
	service := auth.NewService(db)
	ctx, ok := resolveAuthContext(w, r, service)
	if !ok || !isGlobalAdmin(ctx) {
		return authContext{}, errRestoreRevalidationDenied
	}
	state, err := service.TemporaryPasswordState(ctx.UserID, time.Now())
	if err != nil {
		return authContext{}, err
	}
	if state.Required {
		return authContext{}, errRestoreRevalidationDenied
	}
	return ctx, nil
}

func revalidateAdminRestoreRequest(w http.ResponseWriter, r *http.Request, db *sql.DB, csrfSigner *csrfSigner) (authContext, error) {
	if csrfSigner == nil || !csrfRequestValid(csrfSigner, r) {
		return authContext{}, errRestoreRevalidationDenied
	}
	ctx, err := resolveAdminRestoreIdentity(w, r, db)
	if err != nil {
		return authContext{}, err
	}
	recent, err := auth.NewService(db).SessionRecentlyAuthenticated(ctx.SessionToken, time.Now(), recentAdminAuthenticationWindow)
	if err != nil {
		return authContext{}, err
	}
	if !recent {
		return authContext{}, errRecentAdminAuthenticationRequired
	}
	return ctx, nil
}

func temporaryPasswordPathAllowed(path string) bool {
	switch strings.TrimSpace(path) {
	case "/trocar-senha", "/logout":
		return true
	default:
		return false
	}
}

func resolveAuthContext(w http.ResponseWriter, r *http.Request, authService *auth.Service) (authContext, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return authContext{}, false
	}
	userID, activeWorkspaceID, newMaxAge, refreshed, err := authService.ResolveAndRefreshSession(cookie.Value)
	if err != nil {
		return authContext{}, false
	}
	if refreshed {
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    cookie.Value,
			Path:     "/",
			MaxAge:   newMaxAge,
			HttpOnly: true,
			Secure:   shouldUseSecureCookie(r),
			SameSite: http.SameSiteLaxMode,
		})
	}
	member, err := authService.ResolveWorkspaceMember(userID, activeWorkspaceID)
	if err != nil {
		return authContext{}, false
	}
	if member.CustomPermissions == nil {
		member.CustomPermissions = make([]string, 0)
	}
	return authContext{
		UserID:            userID,
		ActiveWorkspaceID: activeWorkspaceID,
		Role:              member.Role,
		Member:            member,
		SessionToken:      cookie.Value,
	}, true
}

func isGlobalAdmin(ctx authContext) bool {
	return ctx.Role == models.RoleAdmin
}

func requireGlobalAdmin(w http.ResponseWriter, r *http.Request, ctx authContext) bool {
	if !isGlobalAdmin(ctx) {
		respondForbidden(w, r)
		return false
	}
	return true
}

// registerReservasRemovalTombstones keeps old Reservas URLs predictable and
// mutation-free. The Metas page remains available and renders only Limites.
func registerReservasRemovalTombstones(mux *http.ServeMux) {
	mux.HandleFunc("/metas/caixinha", http.NotFound)
	mux.HandleFunc("/metas/caixinha/", http.NotFound)
}

func isAuthenticated(w http.ResponseWriter, r *http.Request, authService *auth.Service) bool {
	_, ok := resolveAuthContext(w, r, authService)
	return ok
}

func respondUnauthorized(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w, r)
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func respondForbidden(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("HX-Retarget", "#main-content")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`
<section id="main-content" class="mx-auto max-w-md px-4 pt-8 pb-28">
  <div class="rounded-3xl border border-rose-500/25 bg-rose-500/10 p-5">
    <p class="text-xs font-semibold uppercase tracking-wide text-rose-200/85">Permissão</p>
    <h2 class="mt-2 text-lg font-bold text-white">Acesso negado</h2>
    <p class="mt-2 text-sm text-rose-100/85">Seu perfil não tem permissão para executar esta ação.</p>
  </div>
</section>`))
		return
	}
	http.Error(w, "forbidden", http.StatusForbidden)
}

func isMutationMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func csrfRequestValid(csrfSigner *csrfSigner, r *http.Request) bool {
	cookie, err := r.Cookie(csrfCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return false
	}
	token := csrfSigner.tokenFromRequest(r)
	if strings.TrimSpace(token) == "" || token != cookie.Value {
		return false
	}
	return csrfSigner.validate(token, time.Now())
}

func handleLoginPage(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken, errMsg string) {
	handleLoginPageWithStatus(w, tpl, csrfToken, errMsg, http.StatusOK)
}

func handleLoginPageWithStatus(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken, errMsg string, status int) {
	data := struct {
		Error     string
		CSRFToken string
	}{
		Error:     errMsg,
		CSRFToken: csrfToken,
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	if err := tpl.ExecuteTemplate(w, "login-page", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func handleLogout(w http.ResponseWriter, r *http.Request, authService *auth.Service) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		_ = authService.RevokeSession(cookie.Value)
	}
	if preAuthCookie, err := r.Cookie(preAuthCookieName); err == nil {
		_ = authService.RevokePreAuthSession(preAuthCookie.Value)
	}
	clearAuthCookies(w, r)
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Trigger", "contabase:logout")
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func clearAuthCookies(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w, r)
	clearPreAuthCookie(w, r)
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	httpcookies.ClearSession(w, shouldUseSecureCookie(r))
}

func isAuthenticationPipelinePath(path string) bool {
	switch strings.TrimSpace(path) {
	case "/login", "/login/2fa", "/ativar-conta":
		return true
	default:
		return false
	}
}

func handleActivationPage(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken, token, errMsg string) {
	data := struct {
		Error     string
		Token     string
		CSRFToken string
	}{
		Error:     errMsg,
		Token:     token,
		CSRFToken: csrfToken,
	}
	if err := tpl.ExecuteTemplate(w, "activation-page", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func handleSetupPage(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken, errMsg string) {
	handleSetupPageWithStatus(w, tpl, csrfToken, errMsg, http.StatusOK)
}

func handleSetupCSRFError(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken string) {
	handleSetupPageWithStatus(w, tpl, csrfToken, "Sessão de segurança expirada. Recarregue /setup e tente novamente.", http.StatusForbidden)
}

func handleSetupPageWithStatus(w http.ResponseWriter, tpl handlers.TemplateEngine, csrfToken, errMsg string, status int) {
	data := struct {
		Error     string
		CSRFToken string
	}{
		Error:     errMsg,
		CSRFToken: csrfToken,
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	if err := tpl.ExecuteTemplate(w, "setup-page", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

// The native setup form puts both credentials before the file. Inspect only
// that bounded prefix under the global deadlines, then replay every byte
// (including multipart read-ahead) through the normal body limit. Clients
// providing both headers do not need any body read for authentication.
func bootstrapRestoreCredentials(r *http.Request) (*http.Request, error) {
	const setupHeader = "X-ContaBase-Setup-Token"
	const prefixLimit = 16 << 10
	auth := r.WithContext(r.Context())
	auth.Header = r.Header.Clone()
	auth.Body = http.NoBody
	if strings.TrimSpace(auth.Header.Get(csrfHeaderName)) != "" && strings.TrimSpace(auth.Header.Get(setupHeader)) != "" {
		return auth, nil
	}
	var prefix bytes.Buffer
	probe := r.WithContext(r.Context())
	probe.Body = io.NopCloser(io.TeeReader(io.LimitReader(r.Body, prefixLimit), &prefix))
	reader, err := probe.MultipartReader()
	if err != nil {
		return nil, err
	}
	for range 2 {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if part.FileName() != "" {
			break
		}
		name := part.FormName()
		if name != "csrf_token" && name != "setup_token" {
			break
		}
		value, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		key := csrfHeaderName
		if name == "setup_token" {
			key = setupHeader
		}
		if strings.TrimSpace(auth.Header.Get(key)) == "" {
			auth.Header.Set(key, strings.TrimSpace(string(value)))
		}
		if auth.Header.Get(csrfHeaderName) != "" && auth.Header.Get(setupHeader) != "" {
			break
		}
	}
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(&prefix, r.Body), r.Body}
	return auth, nil
}

func admitBootstrapRestore(w http.ResponseWriter, r *http.Request, tpl handlers.TemplateEngine, csrfToken string, signer *csrfSigner, guard *bootstrapSetupGuard, limiter *memoryRateLimiter) bool {
	policy := rateLimitPolicy{Limit: 2, Window: time.Hour}
	if !allowRateLimitedRequest(w, r, limiter, "auth:bootstrap:restore:ip:"+clientIP(r), policy, time.Now()) {
		return false
	}
	if r.ContentLength > bootstrapRestoreMaxBodyBytes {
		handleSetupPageWithStatus(w, tpl, csrfToken, "O backup excede o limite de 32 MiB para restauração no setup.", http.StatusRequestEntityTooLarge)
		return false
	}
	auth, err := bootstrapRestoreCredentials(r)
	if err == nil {
		// Neither validator may fall back to a query string or read the upload.
		if strings.TrimSpace(auth.Header.Get(csrfHeaderName)) == "" || !csrfRequestValid(signer, auth) {
			handleSetupCSRFError(w, tpl, csrfToken)
			return false
		}
		if strings.TrimSpace(auth.Header.Get("X-ContaBase-Setup-Token")) == "" || !guard.Allow(auth) {
			handleSetupPageWithStatus(w, tpl, csrfToken, "Token local de setup inválido ou ausente.", http.StatusForbidden)
			return false
		}
		setBackupRestoreReadDeadline(w, time.Now())
		setBackupRestoreWriteDeadline(w, time.Now())
		err = prepareBootstrapRestoreForm(w, r, bootstrapRestoreMaxBodyBytes)
	}
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxBytesErr):
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonTooLarge, "client_ip", clientIP(r), "limit_bytes", bootstrapRestoreMaxBodyBytes)
			handleSetupPageWithStatus(w, tpl, csrfToken, fmt.Sprintf("O backup excede o limite de %d MiB para restauração no setup.", bootstrapRestoreMaxBodyBytes>>20), http.StatusRequestEntityTooLarge)
		case isBackupRequestTimeout(err):
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonTimeout, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonTimeout), http.StatusRequestTimeout)
		default:
			slog.Warn("bootstrap_restore_validation_failed", "reason", backupReasonMalformedUpload, "client_ip", clientIP(r))
			handleSetupPageWithStatus(w, tpl, csrfToken, backupRejectionMessage(backupReasonMalformedUpload), http.StatusBadRequest)
		}
		return false
	}
	return true
}

func prepareBootstrapRestoreForm(w http.ResponseWriter, r *http.Request, maxBodyBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		return r.ParseMultipartForm(maxBodyBytes)
	}
	return r.ParseForm()
}

type bootstrapSetupGuard struct {
	mu       sync.Mutex
	token    string
	consumed bool
}

func newBootstrapSetupGuard(token string) *bootstrapSetupGuard {
	return &bootstrapSetupGuard{token: strings.TrimSpace(token)}
}

func (g *bootstrapSetupGuard) Allow(r *http.Request) bool {
	if g == nil {
		return false
	}
	candidate := bootstrapSetupTokenFromRequest(r)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.consumed || !bootstrapSetupTokenUsable(g.token) || candidate == "" {
		return false
	}
	return constantTimeStringEqual(candidate, g.token)
}

func (g *bootstrapSetupGuard) Consume() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.consumed = true
}

func requireBootstrapSetupToken(w http.ResponseWriter, r *http.Request, tpl handlers.TemplateEngine, csrfToken string, guard *bootstrapSetupGuard) bool {
	if guard.Allow(r) {
		return true
	}
	handleSetupPageWithStatus(w, tpl, csrfToken, "Token local de setup inválido ou ausente.", http.StatusForbidden)
	return false
}

func bootstrapSetupTokenFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	if headerToken := strings.TrimSpace(r.Header.Get("X-ContaBase-Setup-Token")); headerToken != "" {
		return headerToken
	}
	return strings.TrimSpace(r.FormValue("setup_token"))
}

func bootstrapSetupTokenUsable(token string) bool {
	return len(strings.TrimSpace(token)) >= bootstrapSetupTokenMinLength
}

func constantTimeStringEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func setupAllowed(db *sql.DB) (bool, error) {
	bootstrapMode, err := isDatabaseBootstrapMode(db)
	if err != nil {
		return false, err
	}
	return bootstrapMode, nil
}

func redirectToSetup(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/setup")
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, "/setup", http.StatusSeeOther)
}

func serveProfileUpload(w http.ResponseWriter, r *http.Request) {
	fileName := strings.TrimPrefix(r.URL.Path, "/uploads/profile/")
	contentType, ok := uploadedImageContentType(fileName)
	if !ok {
		http.NotFound(w, r)
		return
	}
	fullPath, err := safeServedUploadPath(paths.ProfileUploadsDir(), fileName)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	serveUploadedImage(w, r, fullPath, contentType)
}

func uploadedImageContentType(fileName string) (string, bool) {
	if !safeUploadFileName(fileName) {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".png":
		return "image/png", true
	case ".webp":
		return "image/webp", true
	default:
		return "", false
	}
}

func safeUploadPathSegment(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" &&
		value != "." &&
		value != ".." &&
		!strings.Contains(value, "/") &&
		!strings.Contains(value, "\\") &&
		!strings.Contains(value, "..")
}

func safeUploadFileName(fileName string) bool {
	fileName = strings.TrimSpace(fileName)
	return safeUploadPathSegment(fileName) && filepath.Base(fileName) == fileName
}

func safeServedUploadPath(baseDir, fileName string) (string, error) {
	if !safeUploadFileName(fileName) {
		return "", fmt.Errorf("invalid upload filename")
	}
	baseAbs, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	fullAbs, err := filepath.Abs(filepath.Join(baseDir, fileName))
	if err != nil {
		return "", err
	}
	if fullAbs != baseAbs && !strings.HasPrefix(fullAbs, baseAbs+string(os.PathSeparator)) {
		return "", fmt.Errorf("upload path outside base")
	}
	return fullAbs, nil
}

func serveUploadedImage(w http.ResponseWriter, r *http.Request, fullPath, contentType string) {
	file, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	runtimelease.Release(r.Context())
	http.ServeContent(w, r, filepath.Base(fullPath), info.ModTime(), file)
}

func handleAdminBackupExport(w http.ResponseWriter, r *http.Request, db *sql.DB, dbPath, actorUserID string) {
	audit, err := beginBackupExportAudit(r, db, actorUserID)
	if err != nil {
		slog.Error("backup_export_audit_start_failed", "reason", "authorization_not_persisted")
		http.Error(w, "auditoria de exportação indisponível", http.StatusInternalServerError)
		return
	}
	outcome := "preparation_failed"
	var bytesWritten int64
	defer func() {
		if err := audit.finish(outcome, bytesWritten); err != nil {
			slog.Error("backup_export_audit_finish_failed", "operation_id", audit.start.OperationID, "generation_id", audit.start.GenerationID, "outcome", "indeterminate")
		}
	}()
	backupPath, cleanup, err := createAdminExportBackupContext(r.Context(), db, dbPath)
	if err != nil {
		log.Printf("backup export prepare error: %v", err)
		http.Error(w, "backup indisponivel", http.StatusInternalServerError)
		return
	}
	defer cleanup()

	f, err := os.Open(backupPath)
	if err != nil {
		log.Printf("backup export open error: %v", err)
		http.Error(w, "backup indisponivel", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	setAdminBackupDownloadHeaders(w, time.Now())
	// The snapshot is complete and standalone. Release the runtime read lease
	// before the potentially slow client download so a restore can proceed.
	runtimelease.Release(r.Context())
	bytesWritten, err = io.Copy(w, f)
	if err != nil {
		outcome = "server_write_failed"
		log.Printf("backup export error: %v", err)
	} else {
		outcome = "server_write_completed"
	}
	if r.Context().Err() != nil {
		outcome = "request_canceled"
	}
	slog.Info("admin_action", "action", "backup_export_stream", "operation_id", audit.start.OperationID, "generation_id", audit.start.GenerationID, "outcome", outcome, "client_receipt_confirmed", false)
}

func createAdminExportBackup(db *sql.DB, dbPath string) (string, func(), error) {
	return createAdminExportBackupContext(context.Background(), db, dbPath)
}

func createAdminExportBackupContext(ctx context.Context, db *sql.DB, dbPath string) (string, func(), error) {
	stageDir, err := os.MkdirTemp("", "contabase-export-*")
	if err != nil {
		return "", nil, err
	}
	tmpPath := filepath.Join(stageDir, "snapshot.db")

	if err := database.CreateSQLiteBackupFileContext(ctx, db, dbPath, tmpPath); err != nil {
		_ = os.RemoveAll(stageDir)
		return "", nil, err
	}

	cleanup := func() {
		if err := os.RemoveAll(stageDir); err != nil {
			log.Printf("backup export temp cleanup failed: %v", err)
		}
	}
	return tmpPath, cleanup, nil
}

func setAdminBackupDownloadHeaders(w http.ResponseWriter, now time.Time) {
	filename := fmt.Sprintf("contabase-backup-%s.db", now.Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

type openRuntimeDBsFunc func(string) (*database.RuntimeDBs, error)
type startServerRuntimeFunc func(*database.RuntimeDBs) (*serverRuntime, error)

type adminRestoreResult struct {
	PreRestoreBackupPath string
	RolledBack           bool
	RollbackState        string
	RuntimeState         string
	CommitmentReached    bool
}

const (
	adminRollbackNotStarted = "not_started"
	adminRollbackStarted    = "started"
	adminRollbackCompleted  = "completed"
	adminRollbackFailed     = "failed"
	adminRuntimeOriginal    = "original"
	adminRuntimeRestored    = "restored"
	adminRuntimeUnknown     = "indeterminate"
)

func adminRestoreFailureMessage(result adminRestoreResult) string {
	if result.RollbackState == adminRollbackFailed || result.RuntimeState == adminRuntimeUnknown {
		return "Não foi possível restaurar o backup. A recuperação do runtime não foi concluída; o estado do banco precisa de verificação manual."
	}
	if result.RolledBack && result.RollbackState == adminRollbackCompleted {
		return "Não foi possível restaurar o backup. A restauração foi revertida e o runtime original foi recuperado."
	}
	if result.RuntimeState == adminRuntimeOriginal {
		return "Não foi possível restaurar o backup. O banco atual foi preservado."
	}
	return "Não foi possível restaurar o backup. Verifique a disponibilidade do runtime."
}

// Per-call operations keep fault injection isolated from concurrent restores.
type adminRestoreFileOps struct {
	rename     func(string, string) error
	remove     func(string) error
	copy       func(string, string) error
	checkpoint func(string)
}

func (ops *adminRestoreFileOps) renameFile(from, to string) error {
	if ops != nil && ops.rename != nil {
		return ops.rename(from, to)
	}
	return os.Rename(from, to)
}

func (ops *adminRestoreFileOps) removeFile(path string) error {
	if ops != nil && ops.remove != nil {
		return ops.remove(path)
	}
	return os.Remove(path)
}

func (ops *adminRestoreFileOps) copyFile(from, to string) error {
	if ops != nil && ops.copy != nil {
		return ops.copy(from, to)
	}
	return copyFile(from, to)
}

func (ops *adminRestoreFileOps) at(stage string) {
	if ops != nil && ops.checkpoint != nil {
		ops.checkpoint(stage)
	}
}

func saveAdminBackupImportUpload(dbPath, originalName string, src io.Reader) (string, func(), error) {
	return saveSQLiteRestoreUpload(dbPath, ".contabase-import-*", originalName, src)
}

func saveBootstrapBackupRestoreUpload(dbPath, originalName string, src io.Reader) (string, func(), error) {
	return saveSQLiteRestoreUpload(dbPath, ".contabase-bootstrap-restore-*", originalName, src)
}

func saveSQLiteRestoreUpload(dbPath, pattern, originalName string, src io.Reader) (string, func(), error) {
	if !isSQLiteDiskDatabasePath(dbPath) {
		return "", nil, fmt.Errorf("restore requires disk-backed sqlite database")
	}
	base := sanitizeRestoreUploadName(originalName)
	if base == "" {
		return "", nil, fmt.Errorf("invalid restore upload filename")
	}
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	tmpDir, err := os.MkdirTemp(dir, pattern)
	if err != nil {
		return "", nil, err
	}
	tmpPath := filepath.Join(tmpDir, base)
	cleanup := func() {
		if err := os.RemoveAll(tmpDir); err != nil && !os.IsNotExist(err) {
			log.Printf("admin backup import temp cleanup failed: %v", err)
		}
	}
	tmp, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmpPath, cleanup, nil
}

func sanitizeRestoreUploadName(name string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if base == "" || base == "." || base == ".." || strings.ContainsRune(base, 0) {
		return ""
	}
	if strings.EqualFold(filepath.Ext(base), ".db") {
		return base
	}
	return ""
}

func saveRestoreManifestUpload(candidatePath string, src io.Reader) error {
	manifestPath := candidatePath + ".manifest.json"
	tmp, err := os.OpenFile(manifestPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(manifestPath)
	}
	written, err := io.Copy(tmp, io.LimitReader(src, 64*1024+1))
	if err != nil {
		cleanup()
		return err
	}
	if written <= 0 || written > 64*1024 {
		cleanup()
		return fmt.Errorf("%w: invalid restore manifest size", errRestoreManifestInvalidUpload)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(manifestPath)
		return err
	}
	return nil
}

// restoreAdminBackupFromFile is the structural restore helper used by tests
// and internal flows that already validated a manifest. The HTTP restore path
// uses restoreSQLiteBackupFromFile with a manifest-aware validator.
func restoreAdminBackupFromFile(current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc) (adminRestoreResult, *serverRuntime, error) {
	return restoreAdminBackupFromFileContext(context.Background(), current, dbURL, dbPath, candidatePath, openFn, startFn)
}

func restoreAdminBackupFromFileContext(ctx context.Context, current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc) (adminRestoreResult, *serverRuntime, error) {
	return restoreSQLiteBackupFromFile(ctx, current, dbURL, dbPath, candidatePath, openFn, startFn, validateSQLiteBackupCandidate)
}

// restoreBootstrapBackupFromFile is the structural restore helper used by
// tests and internal flows that already validated a manifest. The HTTP setup
// path uses restoreSQLiteBackupFromFile with a manifest-aware validator.
func restoreBootstrapBackupFromFile(current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc) (adminRestoreResult, *serverRuntime, error) {
	return restoreBootstrapBackupFromFileContext(context.Background(), current, dbURL, dbPath, candidatePath, openFn, startFn)
}

func restoreBootstrapBackupFromFileContext(ctx context.Context, current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc) (adminRestoreResult, *serverRuntime, error) {
	return restoreSQLiteBackupFromFile(ctx, current, dbURL, dbPath, candidatePath, openFn, startFn, validateBootstrapRestoreCandidate)
}

func restoreSQLiteBackupFromFile(ctx context.Context, current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc, validateCandidate func(string) error) (adminRestoreResult, *serverRuntime, error) {
	return restoreSQLiteBackupFromFileWithOps(ctx, current, dbURL, dbPath, candidatePath, openFn, startFn, validateCandidate, nil)
}

func restoreSQLiteBackupFromFileWithOps(ctx context.Context, current *serverRuntime, dbURL, dbPath, candidatePath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc, validateCandidate func(string) error, ops *adminRestoreFileOps) (adminRestoreResult, *serverRuntime, error) {
	result := adminRestoreResult{RollbackState: adminRollbackNotStarted, RuntimeState: adminRuntimeUnknown}
	if ctx == nil {
		ctx = context.Background()
	}
	if current == nil || current.DBs == nil || current.DBs.DB == nil || current.DBs.Immediate == nil {
		return result, nil, fmt.Errorf("nil current server runtime")
	}
	result.RuntimeState = adminRuntimeOriginal
	if openFn == nil {
		return result, current, fmt.Errorf("nil database opener")
	}
	if startFn == nil {
		return result, current, fmt.Errorf("nil server runtime starter")
	}
	if validateCandidate == nil {
		return result, current, fmt.Errorf("nil backup candidate validator")
	}
	if !isSQLiteDiskDatabasePath(dbPath) {
		return result, current, fmt.Errorf("restore requires disk-backed sqlite database")
	}
	journalPath := restoreJournalPath(dbPath)
	if _, err := os.Lstat(journalPath); err == nil {
		return result, current, fmt.Errorf("restore journal already exists; restart to recover the interrupted restore")
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, current, fmt.Errorf("inspect restore journal: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return result, current, err
	}
	if err := validateCandidate(candidatePath); err != nil {
		return result, current, fmt.Errorf("invalid backup candidate: %w", err)
	}
	if err := ctx.Err(); err != nil {
		slog.Info("admin_backup_restore_stage", "stage", "restore_canceled_before_commit", "reason", "candidate_validation")
		return result, current, err
	}
	slog.Info("admin_backup_restore_stage", "stage", "candidate_validated")

	result.RuntimeState = adminRuntimeUnknown
	if err := current.Close(); err != nil {
		return result, nil, fmt.Errorf("failed to close current server runtime: %w", err)
	}
	slog.Info("admin_backup_restore_stage", "stage", "current_server_runtime_closed")
	ops.at("current_server_runtime_closed")

	reopenUnchanged := func(cause error) (adminRestoreResult, *serverRuntime, error) {
		reopened, reopenErr := reopenAdminRestoreRuntime(dbURL, openFn, startFn, false)
		if reopenErr != nil {
			slog.Error("admin_backup_restore_stage", "stage", "unchanged_runtime_recovery_failed", "runtime_state", result.RuntimeState)
			return result, nil, fmt.Errorf("%w; failed to rebuild unchanged runtime: %v", cause, reopenErr)
		}
		result.RuntimeState = adminRuntimeOriginal
		return result, reopened, cause
	}
	if err := ctx.Err(); err != nil {
		slog.Info("admin_backup_restore_stage", "stage", "restore_canceled_before_commit", "reason", "runtime_closed")
		return reopenUnchanged(err)
	}

	backupPath, err := nextAdminPreRestoreBackupPath(dbPath, time.Now())
	if err != nil {
		return reopenUnchanged(err)
	}
	maintenanceDB, canonicalPath, err := database.OpenExistingForMaintenanceReadWrite(dbURL)
	if err != nil {
		return reopenUnchanged(fmt.Errorf("failed to open maintenance database for pre-restore backup: %w", err))
	}
	backupErr := database.CreateSQLiteBackupFile(maintenanceDB, canonicalPath, backupPath)
	closeErr := maintenanceDB.Close()
	if backupErr != nil {
		return reopenUnchanged(fmt.Errorf("failed to create pre-restore backup: %w", backupErr))
	}
	if closeErr != nil {
		return reopenUnchanged(fmt.Errorf("failed to close maintenance database: %w", closeErr))
	}
	result.PreRestoreBackupPath = backupPath
	slog.Info("admin_backup_restore_stage", "stage", "pre_restore_backup_created")
	ops.at("pre_restore_backup_created")
	if err := ctx.Err(); err != nil {
		slog.Info("admin_backup_restore_stage", "stage", "restore_canceled_before_commit", "reason", "pre_restore_backup")
		return reopenUnchanged(err)
	}

	oldPath, err := nextAdminRestoreWorkingPath(dbPath, time.Now())
	if err != nil {
		return reopenUnchanged(err)
	}
	ops.at("before_commit")
	if err := ctx.Err(); err != nil {
		slog.Info("admin_backup_restore_stage", "stage", "restore_canceled_before_commit", "reason", "before_commit")
		return reopenUnchanged(err)
	}

	journal := restoreJournal{
		Version:              restoreJournalVersion,
		Phase:                restoreJournalPhasePrepared,
		DatabasePath:         dbPath,
		OriginalPath:         oldPath,
		CandidatePath:        candidatePath,
		PreRestoreBackupPath: backupPath,
	}
	removeJournalAfterUnchanged := func() {
		if err := removeRestoreJournal(journalPath); err != nil {
			log.Printf("admin backup import journal cleanup failed: %v", err)
		}
	}
	if err := writeRestoreJournal(journalPath, journal); err != nil {
		removeJournalAfterUnchanged()
		return reopenUnchanged(fmt.Errorf("failed to write restore journal: %w", err))
	}
	ops.at("restore_journal_prepared")
	if err := ctx.Err(); err != nil {
		slog.Info("admin_backup_restore_stage", "stage", "restore_canceled_before_commit", "reason", "restore_journal")
		removeJournalAfterUnchanged()
		return reopenUnchanged(err)
	}

	// Commitment point: after this rename the live pathname no longer contains
	// the original database. From here the restore must finish or roll back
	// even if the client connection is gone.
	currentMoved := false
	if err := ops.renameFile(dbPath, oldPath); err != nil {
		removeJournalAfterUnchanged()
		return reopenUnchanged(fmt.Errorf("failed to stage current database for restore: %w", err))
	}
	currentMoved = true
	result.CommitmentReached = true
	slog.Info("admin_backup_restore_stage", "stage", "commitment_point")
	ops.at("commitment_point")

	rollback := func(cause error) (adminRestoreResult, *serverRuntime, error) {
		result.RollbackState = adminRollbackStarted
		slog.Warn("admin_backup_restore_stage", "stage", "rollback_started", "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState)
		rollbackRuntime, rollbackErr := rollbackAdminRestore(dbURL, dbPath, oldPath, backupPath, openFn, startFn, currentMoved, ops)
		if rollbackErr != nil {
			result.RollbackState = adminRollbackFailed
			slog.Error("admin_backup_restore_stage", "stage", "rollback_failed", "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState)
			return result, nil, fmt.Errorf("%w; rollback failed: %v", cause, rollbackErr)
		}
		if err := removeRestoreJournal(journalPath); err != nil {
			log.Printf("admin backup import rollback journal cleanup failed: %v", err)
		}
		result.RolledBack = true
		result.RollbackState = adminRollbackCompleted
		result.RuntimeState = adminRuntimeOriginal
		slog.Warn("admin_backup_restore_stage", "stage", "rollback_completed", "rollback_state", result.RollbackState, "runtime_state", result.RuntimeState)
		return result, rollbackRuntime, cause
	}

	if err := removeSQLiteSidecarsWithOps(dbPath, ops); err != nil {
		return rollback(fmt.Errorf("failed to clean sqlite sidecars before restore: %w", err))
	}
	if err := removeSQLiteSidecarsWithOps(candidatePath, ops); err != nil {
		return rollback(fmt.Errorf("failed to clean backup candidate sidecars: %w", err))
	}
	if err := ops.renameFile(candidatePath, dbPath); err != nil {
		return rollback(fmt.Errorf("failed to install backup candidate: %w", err))
	}
	slog.Info("admin_backup_restore_stage", "stage", "candidate_installed")
	ops.at("candidate_installed")
	if err := ensureRestoredDatabasePermissions(dbPath); err != nil {
		return rollback(fmt.Errorf("failed to set restored database permissions: %w", err))
	}

	newRuntime, err := reopenAdminRestoreRuntime(dbURL, openFn, startFn, true)
	if err != nil {
		return rollback(fmt.Errorf("failed to build restored server runtime: %w", err))
	}
	journal.Phase = restoreJournalPhaseValidated
	if err := writeRestoreJournal(journalPath, journal); err != nil {
		if closeErr := newRuntime.Close(); closeErr != nil {
			slog.Warn("admin_backup_restore_stage", "stage", "restored_runtime_close_failed", "error", closeErr)
		}
		return rollback(fmt.Errorf("failed to record restored database validation: %w", err))
	}
	ops.at("restore_journal_validated")
	if err := ops.removeFile(oldPath); err != nil && !os.IsNotExist(err) {
		log.Printf("admin backup import staged database cleanup failed: %v", err)
	}
	if err := removeRestoreJournal(journalPath); err != nil {
		log.Printf("admin backup import restore journal cleanup failed: %v", err)
	}
	slog.Info("admin_backup_restore_stage", "stage", "restore_completed")
	result.RuntimeState = adminRuntimeRestored
	return result, newRuntime, nil
}

func rollbackAdminRestore(dbURL, dbPath, oldPath, backupPath string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc, currentMoved bool, ops *adminRestoreFileOps) (*serverRuntime, error) {
	if err := removeSQLiteSidecarsWithOps(dbPath, ops); err != nil {
		return nil, fmt.Errorf("failed to clean rollback sidecars: %w", err)
	}
	if err := ops.removeFile(dbPath); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to remove candidate during rollback: %w", err)
	}

	var restoreErr error
	if currentMoved {
		if err := ops.renameFile(oldPath, dbPath); err != nil {
			restoreErr = err
		}
	}
	if restoreErr != nil {
		if err := ops.copyFile(backupPath, dbPath); err != nil {
			return nil, fmt.Errorf("failed to restore pre-restore backup: %w", err)
		}
	}
	if err := removeSQLiteSidecarsWithOps(dbPath, ops); err != nil {
		return nil, err
	}
	runtime, err := reopenAdminRestoreRuntime(dbURL, openFn, startFn, false)
	if err != nil {
		return nil, err
	}
	return runtime, nil
}

func reopenAdminRestoreRuntime(dbURL string, openFn openRuntimeDBsFunc, startFn startServerRuntimeFunc, invalidateAuth bool) (*serverRuntime, error) {
	dbs, err := openFn(dbURL)
	if err != nil {
		return nil, err
	}
	closeDBs := true
	defer func() {
		if closeDBs {
			_ = dbs.Close()
		}
	}()
	if err := validateRestoredDatabase(dbs.DB); err != nil {
		return nil, err
	}
	if invalidateAuth {
		if err := invalidateRestoredAuthState(dbs.DB); err != nil {
			return nil, err
		}
	}
	runtime, err := startFn(dbs)
	if err != nil {
		return nil, err
	}
	closeDBs = false
	return runtime, nil
}

func nextAdminPreRestoreBackupPath(dbPath string, now time.Time) (string, error) {
	backupDir := filepath.Join(paths.BackupsDir(), "pre-restore")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	return nextTimestampedPath(backupDir, "contabase-pre-restore", now)
}

func nextAdminRestoreWorkingPath(dbPath string, now time.Time) (string, error) {
	return nextTimestampedPath(filepath.Dir(dbPath), filepath.Base(dbPath)+".restore-current", now)
}

func nextTimestampedPath(dir, prefix string, now time.Time) (string, error) {
	timestamp := now.Format("20060102-150405")
	for i := 0; ; i++ {
		name := fmt.Sprintf("%s-%s.db", prefix, timestamp)
		if i > 0 {
			name = fmt.Sprintf("%s-%s-%02d.db", prefix, timestamp, i)
		}
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", err
		}
	}
}

func removeSQLiteSidecars(dbPath string) error {
	return removeSQLiteSidecarsWithOps(dbPath, nil)
}

func removeSQLiteSidecarsWithOps(dbPath string, ops *adminRestoreFileOps) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := ops.removeFile(dbPath + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func ensureRestoredDatabasePermissions(dbPath string) error {
	if !isSQLiteDiskDatabasePath(dbPath) {
		return nil
	}
	return os.Chmod(dbPath, 0o600)
}

func invalidateRestoredAuthState(db *sql.DB) error {
	if _, err := db.Exec(`UPDATE sessions SET revoked_at = unixepoch() WHERE revoked_at IS NULL`); err != nil {
		return fmt.Errorf("revoke restored sessions: %w", err)
	}
	if _, err := db.Exec(`UPDATE pre_auth_sessions SET consumed_at = unixepoch() WHERE consumed_at IS NULL`); err != nil {
		return fmt.Errorf("consume restored pre-auth sessions: %w", err)
	}
	return nil
}

func isSQLiteDiskDatabasePath(dbPath string) bool {
	dbPath = strings.TrimSpace(dbPath)
	return dbPath != "" && dbPath != ":memory:"
}

func sqlitePathFromURL(dbURL string) string {
	if strings.HasPrefix(dbURL, "file:") {
		path := strings.TrimPrefix(dbURL, "file:")
		if idx := strings.Index(path, "?"); idx >= 0 {
			path = path[:idx]
		}
		return path
	}
	return dbURL
}

func normalizeWorkspaceType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case models.WorkspaceTypeBusiness:
		return models.WorkspaceTypeBusiness
	default:
		return models.WorkspaceTypePersonal
	}
}

func rawWorkspaceType(db *sql.DB, workspaceID string) string {
	var wsType string
	if err := db.QueryRow(`SELECT COALESCE(type, 'personal') FROM workspaces WHERE id = ?`, workspaceID).Scan(&wsType); err != nil {
		return models.WorkspaceTypePersonal
	}
	return strings.ToLower(strings.TrimSpace(wsType))
}

func isBootstrapPublicPath(path string) bool {
	if path == "/setup" || path == "/signup" || path == "/login" || strings.HasPrefix(path, "/setup/") || strings.HasPrefix(path, "/signup/") {
		return true
	}
	return strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/assets/")
}

func isDatabaseBootstrapMode(db *sql.DB) (bool, error) {
	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM users`).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

func runInitialSetup(db *sql.DB, name, email, password, workspaceType string) (string, error) {
	now := time.Now().Unix()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	userID := uuid.NewString()
	workspaceID := uuid.NewString()
	if _, err := tx.Exec(`
		INSERT INTO users (id, name, email, password_hash, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'active', ?, ?)
	`, userID, name, email, string(hash), now, now); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`
		INSERT INTO workspaces (id, name, description, type, created_at, updated_at)
		VALUES (?, ?, 'Workspace inicial', ?, ?, ?)
	`, workspaceID, personalWorkspaceName(name), normalizeWorkspaceType(workspaceType), now, now); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`
		INSERT INTO workspace_members (workspace_id, user_id, role, joined_at)
		VALUES (?, ?, 'ADMIN', ?)
	`, workspaceID, userID, now); err != nil {
		return "", err
	}
	if err := seedWorkspaceFactoryDefaultsTx(tx, workspaceID, normalizeWorkspaceType(workspaceType), now); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return userID, nil
}

func seedWorkspaceFactoryDefaultsTx(tx *sql.Tx, workspaceID, workspaceType string, now int64) error {
	// Categorias: delegadas ao seeder centralizado (internal/database/seeder.go)
	if err := database.SeedWorkspaceCategoriesTx(tx, workspaceID, workspaceType); err != nil {
		return err
	}

	// Contas e cartões reais não são criados automaticamente.
	// O seeder centralizado mantém a chamada como no-op idempotente para
	// proteger instalações novas e bancos existentes.
	if err := database.SeedWorkspaceAccountsTx(tx, workspaceID, workspaceType); err != nil {
		return err
	}

	return nil
}

func userOwnsTransaction(db *sql.DB, transactionID, userID, workspaceID string) bool {
	if db == nil {
		return false
	}
	var count int
	if err := db.QueryRow(`
		SELECT COUNT(1)
		FROM transactions
		WHERE id = ? AND workspace_id = ? AND user_id = ?
	`, transactionID, workspaceID, userID).Scan(&count); err != nil {
		return false
	}
	return count > 0
}

func isSQLiteFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	header := make([]byte, 16)
	if _, err := io.ReadFull(f, header); err != nil {
		return false
	}
	return string(header) == "SQLite format 3\x00"
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func validateRestoredDatabase(db *sql.DB) error {
	if err := validateSQLiteIntegrity(db); err != nil {
		return err
	}
	if err := validateSQLiteForeignKeys(db); err != nil {
		return err
	}
	for _, table := range []string{"users", "workspaces", "workspace_members", "schema_migrations"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(1) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return fmt.Errorf("missing required table: %s", table)
		}
	}
	return nil
}

func validateSQLiteForeignKeys(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var table string
		var rowID sql.NullInt64
		var parent string
		var fkID int
		if err := rows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			return err
		}
		if rowID.Valid {
			return fmt.Errorf("foreign_key_check failed: table=%s rowid=%d parent=%s fk=%d", table, rowID.Int64, parent, fkID)
		}
		return fmt.Errorf("foreign_key_check failed: table=%s rowid=NULL parent=%s fk=%d", table, parent, fkID)
	}
	return rows.Err()
}

func validateSQLiteIntegrity(db *sql.DB) error {
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(integrity)) != "ok" {
		return fmt.Errorf("integrity_check failed: %s", integrity)
	}
	return nil
}

// appBaseURL devolve a origem pública configurada para o ContaBase.
func appBaseURL() string {
	baseURL := strings.TrimSpace(os.Getenv("APP_BASE_URL"))
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	return baseURL
}

// shouldScheduleDashboardMaterialization keeps the recurring materialization
// fallback on real dashboard loads only. HTMX refreshes reuse the same route
// after promotion and must not schedule another materialization pass.
func shouldScheduleDashboardMaterialization(r *http.Request) bool {
	return r == nil || (r.Method == http.MethodGet && r.Header.Get("HX-Request") != "true")
}

// registerDashboardRoute keeps its DB behind the runtime provider because the
// route outlives coordinator.Replace and must never query a closed handle.
func registerDashboardRoute(mux *http.ServeMux, dbProvider *sqlDBProvider, tpl handlers.TemplateEngine, authService *auth.Service, signer *csrfSigner, scheduleMaterialization func(string)) {
	mux.HandleFunc("/", withAuth(authService, signer, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		currentDB := dbProvider.Load()
		if currentDB == nil {
			slog.Error("dashboard database unavailable", "workspace_id", ctx.ActiveWorkspaceID)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		hasUsers, err := database.HasAnyUser(currentDB)
		if err != nil {
			slog.Error("dashboard user check failed", "error", err, "workspace_id", ctx.ActiveWorkspaceID)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		if !hasUsers {
			redirectToSetup(w, r)
			return
		}
		if !hasPermission(ctx.Role, permDashboardRead) {
			respondForbidden(w, r)
			return
		}
		if shouldScheduleDashboardMaterialization(r) {
			scheduleMaterialization(ctx.ActiveWorkspaceID)
		}

		t0 := time.Now()
		reqID := handlers.PerfReqID()
		dbB := handlers.DbSnap(currentDB)

		h := &handlers.DashboardV2Handler{
			DB:          currentDB,
			Templates:   tpl,
			UserID:      ctx.UserID,
			WorkspaceID: ctx.ActiveWorkspaceID,
		}
		h.ServeHTTP(w, r)

		handlers.PerfStep(reqID, "Dashboard", "render", time.Since(t0))
		handlers.PerfDBDelta(reqID, "Dashboard", "total", dbB, handlers.DbSnap(currentDB))
		handlers.PerfRequest(reqID, r, time.Since(t0), 0)
	}))
}

func buildFuncMap() template.FuncMap {
	fieldValue := func(data any, name string) (reflect.Value, bool) {
		v := reflect.ValueOf(data)
		for v.IsValid() && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		if !v.IsValid() || v.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}
		f := v.FieldByName(name)
		if !f.IsValid() {
			return reflect.Value{}, false
		}
		return f, true
	}

	funcMap := template.FuncMap{
		"appVersion": func() string {
			return version.Version
		},
		"appCurrentTime": func() handlers.AppTimeDisplay {
			return handlers.FormatAppTime(time.Now())
		},
		// Public "Apoiar o Projeto" destination. The footer link defaults to
		// the published support page; CONTABASE_SUPPORT_URL replaces it only
		// when it holds a valid /apoiar/ URL.
		"supportLink": func() support.Link {
			return support.FromEnv()
		},
		"assetPath": func(path string) string {
			fullPath := filepath.Join("assets", strings.TrimPrefix(path, "/assets/"))
			return "/" + assets.VersionedPath(fullPath)
		},
		// Metadados sociais exigem URL absoluta. A origem vem de APP_BASE_URL,
		// a mesma configuração já usada para montar links externos e cookies.
		"publicURL": func(path string) string {
			return strings.TrimRight(appBaseURL(), "/") + path
		},
		"intRange": func(start, end int) []int {
			var result []int
			for i := start; i <= end; i++ {
				result = append(result, i)
			}
			return result
		},
		"list": func(items ...string) []string {
			return items
		},
		"add": func(a, b int) int {
			return a + b
		},
		"sub": func(a, b int) int {
			return a - b
		},
		"slice": func(s string, start, end int) string {
			if start < 0 || end > len(s) || start > end {
				return ""
			}
			return s[start:end]
		},
		"upper": func(s string) string {
			return strings.ToUpper(s)
		},
		"index": func(items []string, i int) string {
			if i >= 0 && i < len(items) {
				return items[i]
			}
			return ""
		},
		"hasString": func(items []string, target string) bool {
			for _, item := range items {
				if item == target {
					return true
				}
			}
			return false
		},
		"mapGet": func(m map[string]string, key string) string {
			return m[key]
		},
		"filterCategories": func(cats []handlers.ConfigCategoryRow, typ string) []handlers.ConfigCategoryRow {
			var result []handlers.ConfigCategoryRow
			for _, c := range cats {
				if c.Type == typ {
					result = append(result, c)
				}
			}
			return result
		},
		"dreMacroValue": func(groups []handlers.DREMacroGroupAmount, macroGroup string) handlers.MoneyDisplay {
			for _, item := range groups {
				if item.MacroGroup == macroGroup {
					return item.Amount
				}
			}
			return handlers.MoneyMinor(0)
		},
		"dreMacroClass": func(groups []handlers.DREMacroGroupAmount, macroGroup string) string {
			for _, item := range groups {
				if item.MacroGroup == macroGroup {
					if item.RawAmount < 0 {
						return "text-[var(--ui-danger)]"
					}
					return "text-[var(--ui-success)]"
				}
			}
			return "text-[var(--ui-success)]"
		},
		"caixaMacroValue": func(groups []handlers.CaixaMacroGroupAmount, macroGroup string) handlers.MoneyDisplay {
			for _, item := range groups {
				if item.MacroGroup == macroGroup {
					return item.Amount
				}
			}
			return handlers.MoneyMinor(0)
		},
		"caixaMacroClass": func(groups []handlers.CaixaMacroGroupAmount, macroGroup string) string {
			for _, item := range groups {
				if item.MacroGroup == macroGroup {
					if item.RawAmount < 0 {
						return "text-[var(--ui-danger)]"
					}
					return "text-[var(--ui-success)]"
				}
			}
			return "text-[var(--ui-success)]"
		},
		"fieldString": func(data any, name string) string {
			f, ok := fieldValue(data, name)
			if !ok || f.Kind() != reflect.String {
				return ""
			}
			return f.String()
		},
		"userDisplayName": func(data any) string {
			if f, ok := fieldValue(data, "UserFirstName"); ok && f.Kind() == reflect.String {
				if s := f.String(); s != "" {
					return s
				}
			}
			if f, ok := fieldValue(data, "UserName"); ok && f.Kind() == reflect.String {
				if s := f.String(); s != "" {
					parts := strings.Fields(s)
					if len(parts) > 0 {
						return parts[0]
					}
				}
			}
			if f, ok := fieldValue(data, "UserInitials"); ok && f.Kind() == reflect.String {
				if s := f.String(); s != "" {
					return s
				}
			}
			return "Usuário"
		},
		"fieldBool": func(data any, name string) bool {
			f, ok := fieldValue(data, name)
			if !ok || f.Kind() != reflect.Bool {
				return false
			}
			return f.Bool()
		},
		"fieldInt": func(data any, name string) int {
			f, ok := fieldValue(data, name)
			if !ok {
				return 0
			}
			switch f.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				return int(f.Int())
			default:
				return 0
			}
		},
		"SetupTokenStillConfigured": func(data any) bool {
			return shouldShowSetupTokenNotice(os.Getenv(bootstrapSetupTokenEnv), data)
		},
	}

	// O catálogo de ícones é exposto aos templates por um helper compartilhado
	// com os testes, garantindo que o seletor de ícones use uma única definição.
	for name, fn := range handlers.IconTemplateFuncs() {
		funcMap[name] = fn
	}

	return funcMap
}

func setBackupRestoreReadDeadline(w http.ResponseWriter, now time.Time) {
	if err := http.NewResponseController(w).SetReadDeadline(now.Add(backupRestoreReadTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("backup_restore_deadline", "kind", "read", "error", err)
	}
}

func setBackupRestoreWriteDeadline(w http.ResponseWriter, now time.Time) {
	if err := http.NewResponseController(w).SetWriteDeadline(now.Add(backupRestoreWriteTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("backup_restore_deadline", "kind", "write", "error", err)
	}
}

func setAdminBackupImportReadDeadline(w http.ResponseWriter, now time.Time) {
	setBackupRestoreReadDeadline(w, now)
}

func setAdminBackupImportWriteDeadline(w http.ResponseWriter, now time.Time) {
	setBackupRestoreWriteDeadline(w, now)
}

func writeAdminBackupImportRateLimitExceeded(w http.ResponseWriter, _ *http.Request, h handlers.ConfiguracoesHandler, decision rateLimitDecision) {
	retryAfter := retryAfterSeconds(decision.RetryAfter)
	message := adminBackupImportRateLimitMessage(retryAfter)
	w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("HX-Trigger", fmt.Sprintf(`{"mostrarAlerta":{"value":%q}}`, message))
	h.RenderConfigSectionWithFlashStatus(w, "admin-backups", message, "", http.StatusTooManyRequests)
}

func writeAdminBackupImportSuccess(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.Header().Set("HX-Trigger", `{"mostrarSucesso":{"value":"Backup importado com sucesso. Faça login novamente para continuar."}}`)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "Backup importado com sucesso. Faça login novamente para continuar.")
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func writeAdminBackupImportFailure(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("HX-Trigger", fmt.Sprintf(`{"mostrarAlerta":{"value":%q}}`, message))
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<div id="settings-dynamic-payload" class="w-full"><div role="alert" class="ui-panel p-4 text-sm">`+template.HTMLEscapeString(message)+`</div></div>`)
}

func writeAdminBackupImportForbidden(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("HX-Trigger", `{"mostrarAlerta":{"value":"Sua sessão expirou ou não tem permissão para importar backups."}}`)
	respondForbidden(w, r)
}

func adminBackupImportRateLimitMessage(retryAfterSeconds int) string {
	if retryAfterSeconds <= 60 {
		return "Muitas tentativas de importação. Aguarde 1 minuto e tente novamente."
	}
	minutes := (retryAfterSeconds + 59) / 60
	return fmt.Sprintf("Muitas tentativas de importação. Aguarde %d minutos e tente novamente.", minutes)
}

func shouldShowSetupTokenNotice(token string, data any) bool {
	return bootstrapSetupTokenConfigured(token) && templateActorIsAdmin(data)
}

func bootstrapSetupTokenConfigured(token string) bool {
	return strings.TrimSpace(token) != ""
}

func templateActorIsAdmin(data any) bool {
	for _, field := range []string{"ActorRole", "UserRole"} {
		role := templateStringField(data, field)
		if setupNoticeRoleIsAdmin(role) {
			return true
		}
	}
	return false
}

func templateStringField(data any, name string) string {
	v := reflect.ValueOf(data)
	for v.IsValid() && v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return ""
	}
	f := v.FieldByName(name)
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}
	return f.String()
}

func setupNoticeRoleIsAdmin(role string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(role))
	switch normalized {
	case models.RoleAdmin, "ADMINISTRADOR", "ADMINISTRATOR", "OWNER", "DONO", "PROPRIETARIO", "PROPRIETÁRIO":
		return true
	default:
		return false
	}
}

func seedIfEmpty(db *sql.DB) {
	var userCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		slog.Error("seed skipped: failed to count users", "error", err)
		return
	}
	if userCount != 0 {
		slog.Info("seed skipped: users table is not empty", "user_count", userCount)
		return
	}
	slog.Info("seed skipped: bootstrap mode enabled with empty database")
}

func seedDemoB2B(db *sql.DB, workspaceID, userID string) error {
	var wsType string
	if err := db.QueryRow(`SELECT COALESCE(type, 'personal') FROM workspaces WHERE id = ?`, workspaceID).Scan(&wsType); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("workspace ativo não encontrado")
		}
		return err
	}
	if wsType != "business" {
		return fmt.Errorf("a seed demo B2B só pode ser executada em workspace empresarial")
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var accountID string
	if err := tx.QueryRow(`
		SELECT id
		FROM accounts
		WHERE workspace_id = ? AND type IN ('CHECKING', 'SAVINGS', 'INVESTMENT')
		ORDER BY created_at ASC
		LIMIT 1
	`, workspaceID).Scan(&accountID); err != nil {
		if err != sql.ErrNoRows {
			return err
		}
		accountID = seedStableID(workspaceID, "demo-b2b-account-main")
		now := time.Now().Unix()
		result, err := tx.Exec(`
			INSERT INTO accounts (id, workspace_id, name, type, color, provider_slug, initial_balance, current_balance, created_at, updated_at)
			VALUES (?, ?, ?, 'CHECKING', '#EC7000', 'itau', 0, 0, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				updated_at = excluded.updated_at
			WHERE accounts.workspace_id = excluded.workspace_id
		`, accountID, workspaceID, "Conta Operacional B2B", now, now)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return fmt.Errorf("seed demo B2B: cardinalidade inválida em accounts")
		}
	}

	type demoCategory struct {
		Key   string
		Name  string
		Type  string
		Macro string
	}
	categories := []demoCategory{
		{Key: "cat-operating-revenue", Name: "Receita de Prestação de Serviços", Type: "INCOME", Macro: categorycontract.MacroReceitasOperacionais},
		{Key: "cat-tax-deductions", Name: "Tributos sobre Receita", Type: "EXPENSE", Macro: categorycontract.MacroDeducoesImpostos},
		{Key: "cat-operating-costs", Name: "Custos de Produção", Type: "EXPENSE", Macro: categorycontract.MacroCustosOperacionais},
		{Key: "cat-admin-expenses", Name: "Despesas Administrativas", Type: "EXPENSE", Macro: categorycontract.MacroDespesasAdministrativas},
		{Key: "cat-sales-expenses", Name: "Despesas Comerciais", Type: "EXPENSE", Macro: categorycontract.MacroDespesasComerciais},
		{Key: "cat-investments-other", Name: "Investimentos e Patrimonial", Type: "EXPENSE", Macro: categorycontract.MacroInvestimentosPatrimonial},
	}
	categoryIDs := make(map[string]string, len(categories))
	now := time.Now().Unix()
	for _, item := range categories {
		id := seedStableID(workspaceID, item.Key)
		categoryIDs[item.Key] = id
		result, err := tx.Exec(`
			INSERT INTO categories (id, workspace_id, name, icon, color, type, macro_group, parent_id, created_at)
			VALUES (?, ?, ?, 'tag', '#6b7280', ?, ?, NULL, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				type = excluded.type,
				macro_group = excluded.macro_group
			WHERE categories.workspace_id = excluded.workspace_id
		`, id, workspaceID, item.Name, item.Type, item.Macro, now)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return fmt.Errorf("seed demo B2B: cardinalidade inválida em categories")
		}
	}

	type demoContact struct {
		Key      string
		Name     string
		Document string
		Type     string
		Email    string
		Phone    string
	}
	contacts := []demoContact{
		{Key: "client-alvorada", Name: "Alvorada Construções Ltda", Document: "12.345.678/0001-90", Type: "client", Email: "financeiro@alvorada.com.br", Phone: "(11) 98888-1101"},
		{Key: "client-orion", Name: "Orion Logística S/A", Document: "23.456.789/0001-01", Type: "client", Email: "contas@orionlog.com.br", Phone: "(11) 97777-2202"},
		{Key: "client-solare", Name: "Solare Tecnologia Ltda", Document: "34.567.890/0001-12", Type: "client", Email: "pagamentos@solaretech.com.br", Phone: "(11) 96666-3303"},
		{Key: "vendor-fenix", Name: "Fênix Insumos Industriais", Document: "45.678.901/0001-23", Type: "vendor", Email: "vendas@fenixinsumos.com.br", Phone: "(11) 95555-4404"},
		{Key: "vendor-norte", Name: "Norte Serviços Administrativos", Document: "56.789.012/0001-34", Type: "vendor", Email: "comercial@norteserv.com.br", Phone: "(11) 94444-5505"},
		{Key: "vendor-metro", Name: "Metro Marketing Digital", Document: "67.890.123/0001-45", Type: "vendor", Email: "atendimento@metromkt.com.br", Phone: "(11) 93333-6606"},
	}
	contactIDs := make(map[string]string, len(contacts))
	for _, item := range contacts {
		id := seedStableID(workspaceID, item.Key)
		contactIDs[item.Key] = id
		result, err := tx.Exec(`
			INSERT INTO contacts (id, workspace_id, name, document, type, email, phone, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				document = excluded.document,
				type = excluded.type,
				email = excluded.email,
				phone = excluded.phone
			WHERE contacts.workspace_id = excluded.workspace_id
		`, id, workspaceID, item.Name, item.Document, item.Type, item.Email, item.Phone, now)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return fmt.Errorf("seed demo B2B: cardinalidade inválida em contacts")
		}
	}

	type demoTransaction struct {
		Key         string
		CategoryKey string
		ContactKey  string
		Type        string
		Amount      int64
		Date        string
		DueDate     string
		Status      string
		Payment     string
		Description string
	}
	transactions := []demoTransaction{
		{Key: "tx-2026-04-income-paid-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-alvorada", Type: "INCOME", Amount: 1850000, Date: "2026-04-05", Status: "paid", Payment: "PAID", Description: "NF 2001 - Projeto de consultoria mensal"},
		{Key: "tx-2026-04-income-overdue-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-orion", Type: "INCOME", Amount: 1320000, Date: "2026-04-12", DueDate: "2026-04-20", Status: "pending", Payment: "PENDING", Description: "NF 2004 - Implantação de módulo logístico"},
		{Key: "tx-2026-04-expense-admin", CategoryKey: "cat-admin-expenses", ContactKey: "vendor-norte", Type: "EXPENSE", Amount: 420000, Date: "2026-04-10", Status: "paid", Payment: "PAID", Description: "Serviços administrativos terceirizados"},
		{Key: "tx-2026-04-expense-cost", CategoryKey: "cat-operating-costs", ContactKey: "vendor-fenix", Type: "EXPENSE", Amount: 690000, Date: "2026-04-15", Status: "paid", Payment: "PAID", Description: "Compra de insumos para operação"},
		{Key: "tx-2026-05-income-paid-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-solare", Type: "INCOME", Amount: 2140000, Date: "2026-05-07", Status: "paid", Payment: "PAID", Description: "NF 2044 - Sprint de desenvolvimento"},
		{Key: "tx-2026-05-income-pending-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-alvorada", Type: "INCOME", Amount: 980000, Date: "2026-05-21", DueDate: "2026-05-30", Status: "pending", Payment: "PENDING", Description: "NF 2051 - Ajustes de integração"},
		{Key: "tx-2026-05-expense-sales", CategoryKey: "cat-sales-expenses", ContactKey: "vendor-metro", Type: "EXPENSE", Amount: 310000, Date: "2026-05-11", Status: "paid", Payment: "PAID", Description: "Campanha de geração de leads B2B"},
		{Key: "tx-2026-05-expense-tax", CategoryKey: "cat-tax-deductions", ContactKey: "vendor-norte", Type: "EXPENSE", Amount: 275000, Date: "2026-05-27", Status: "paid", Payment: "PAID", Description: "Recolhimento de impostos sobre faturamento"},
		{Key: "tx-2026-06-income-paid-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-orion", Type: "INCOME", Amount: 2390000, Date: "2026-06-06", Status: "paid", Payment: "PAID", Description: "NF 2103 - Renovação de contrato anual"},
		{Key: "tx-2026-06-income-overdue-1", CategoryKey: "cat-operating-revenue", ContactKey: "client-solare", Type: "INCOME", Amount: 1210000, Date: "2026-06-18", DueDate: "2026-06-25", Status: "pending", Payment: "PENDING", Description: "NF 2112 - Treinamento especializado"},
		{Key: "tx-2026-06-expense-cost", CategoryKey: "cat-operating-costs", ContactKey: "vendor-fenix", Type: "EXPENSE", Amount: 760000, Date: "2026-06-09", Status: "paid", Payment: "PAID", Description: "Aquisição de materiais de produção"},
		{Key: "tx-2026-06-expense-invest", CategoryKey: "cat-investments-other", ContactKey: "vendor-metro", Type: "EXPENSE", Amount: 490000, Date: "2026-06-22", Status: "pending", Payment: "PENDING", Description: "Investimento em infraestrutura de automação"},
	}

	for _, item := range transactions {
		txID := seedStableID(workspaceID, item.Key)
		dateUnix, dateCivil, err := parseSeedDateStrict(item.Date)
		if err != nil {
			return err
		}
		var dueDate any
		var dueDateCivil any
		if strings.TrimSpace(item.DueDate) != "" {
			dueUnix, dueCiv, err := parseSeedDateStrict(item.DueDate)
			if err != nil {
				return err
			}
			dueDate = dueUnix
			dueDateCivil = dueCiv
		}
		result, err := tx.Exec(`
			INSERT INTO transactions (
				id, workspace_id, user_id, account_id, destination_account_id, category_id, invoice_id, invoice_override_id,
				type, amount, date, date_civil, description, notes, attachment_path, installment_number, total_installments, parent_id,
				recurring_rule_id, recurrence_sequence, payment_status, status, due_date, due_date_civil, contact_id, created_at, updated_at
			)
			VALUES (?, ?, ?, ?, NULL, ?, NULL, NULL, ?, ?, ?, ?, ?, '', '', 1, 1, NULL, NULL, NULL, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				category_id = excluded.category_id,
				type = excluded.type,
				amount = excluded.amount,
				date = excluded.date,
				date_civil = excluded.date_civil,
				description = excluded.description,
				payment_status = excluded.payment_status,
				status = excluded.status,
				due_date = excluded.due_date,
				due_date_civil = excluded.due_date_civil,
				contact_id = excluded.contact_id,
				updated_at = excluded.updated_at
			WHERE transactions.workspace_id = excluded.workspace_id
		`, txID, workspaceID, userID, accountID, categoryIDs[item.CategoryKey], item.Type, item.Amount, dateUnix, dateCivil, item.Description, item.Payment, item.Status, dueDate, dueDateCivil, contactIDs[item.ContactKey], now, now)
		if err != nil {
			return err
		}
		rows, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if rows != 1 {
			return fmt.Errorf("seed demo B2B: cardinalidade inválida em transactions")
		}
	}

	return tx.Commit()
}

func parseSeedDateStrict(value string) (int64, string, error) {
	cd, err := civildate.ParseCivilDateInput(strings.TrimSpace(value))
	if err != nil {
		return 0, "", fmt.Errorf("data inválida na seed demo B2B: %s", value)
	}
	return civildate.CivilDateToLegacyUnixNoonUTC(cd), civildate.FormatCivilDate(cd), nil
}

func seedStableID(workspaceID, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("financeiro:"+workspaceID+":"+key)).String()
}

func configureLogger() {
	level := slog.LevelInfo
	debugEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("APP_DEBUG")), "true")
	if debugEnabled {
		level = slog.LevelDebug
	}
	handler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(handler))
	slog.Info("logger initialized", "app_debug", debugEnabled, "level", level.String())
}

func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

func personalWorkspaceName(userName string) string {
	firstName := strings.TrimSpace(userName)
	if fields := strings.Fields(firstName); len(fields) > 0 {
		firstName = fields[0]
	}
	if firstName == "" {
		firstName = "Usuário"
	}
	return "Espaço " + firstName
}

type seedCategoryTreeNode struct {
	Name     string
	Type     string
	Macro    string
	Children []string
}

func seedWorkspaceDefaultCategoryTree(db *sql.DB, workspaceID, workspaceType string, now int64) error {
	personal := []seedCategoryTreeNode{
		{Name: "Moradia", Type: models.CategoryTypeExpense, Macro: "Moradia", Children: []string{"Aluguel/Financiamento", "Condomínio", "Energia Elétrica", "Internet/TV"}},
		{Name: "Alimentação", Type: models.CategoryTypeExpense, Macro: "Alimentação", Children: []string{"Supermercado", "Restaurantes/Delivery", "Feira/Padaria"}},
		{Name: "Transporte", Type: models.CategoryTypeExpense, Macro: "Transporte", Children: []string{"Combustível", "Uber/99", "Manutenção/Seguro"}},
		{Name: "Lazer & Estilo de Vida", Type: models.CategoryTypeExpense, Macro: "Lazer & Estilo de Vida", Children: []string{"Cinema/Streaming", "Viagens", "Academias/Esportes"}},
	}
	business := []seedCategoryTreeNode{
		{Name: "Receitas Operacionais", Type: models.CategoryTypeIncome, Macro: categorycontract.MacroReceitasOperacionais, Children: []string{"Venda de Produtos", "Prestação de Serviços", "Receita de Licenças/SaaS"}},
		{Name: "Custos Operacionais (CMV/CPV)", Type: models.CategoryTypeExpense, Macro: categorycontract.MacroCustosOperacionais, Children: []string{"Matéria-Prima/Insumos", "Fretes e Logística", "Ferramentas de Produção"}},
		{Name: "Despesas Administrativas", Type: models.CategoryTypeExpense, Macro: categorycontract.MacroDespesasAdministrativas, Children: []string{"Aluguel do Escritório", "Softwares e Assinaturas (SaaS)", "Material de Escritório/Copa"}},
		{Name: "Pessoal & Recursos Humanos", Type: models.CategoryTypeExpense, Macro: categorycontract.MacroEquipePrestadores, Children: []string{"Salários/Folha", "Pró-labore dos Sócios", "Benefícios (VR/VA)", "Encargos Sociais"}},
	}

	tree := personal
	if workspaceType == models.WorkspaceTypeBusiness {
		tree = business
	}

	for _, parent := range tree {
		parentID := uuid.NewString()
		if _, err := db.Exec(`
			INSERT INTO categories (id, workspace_id, name, icon, color, type, macro_group, parent_id, created_at)
			VALUES (?, ?, ?, 'tag', '#6b7280', ?, ?, NULL, ?)
		`, parentID, workspaceID, parent.Name, parent.Type, parent.Macro, now); err != nil {
			return err
		}
		for _, child := range parent.Children {
			if _, err := db.Exec(`
				INSERT INTO categories (id, workspace_id, name, icon, color, type, macro_group, parent_id, created_at)
				VALUES (?, ?, ?, 'tag', '#6b7280', ?, ?, ?, ?)
			`, uuid.NewString(), workspaceID, child, parent.Type, parent.Macro, parentID, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedCostLimits(db *sql.DB, workspaceID string, catIDs map[string]string, now int64) {
	type limit struct {
		catName string
		amount  int64
	}
	for _, l := range []limit{
		{"Mercado", 150000},
		{"iFood", 80000},
	} {
		id := uuid.NewString()
		db.Exec(`INSERT INTO cost_limits (id, workspace_id, category_id, max_amount_monthly) VALUES (?, ?, ?, ?)`,
			id, workspaceID, catIDs[l.catName], l.amount)
	}
}

func seedCreditCardScenarios(db *sql.DB, workspaceID, userID string, accountIDs, catIDs map[string]string, now int64) {
	seedInvoice(db, "Cartão Nubank", accountIDs["Cartão Nubank"], "2026-05", "OPEN", "2026-05-28", "2026-06-05", 0, 0, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Nubank"], catIDs["iFood"], "2026-05", "2026-05-03", "iFood - Almoço de domingo", 12000, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Nubank"], catIDs["Transporte"], "2026-05", "2026-05-08", "Posto Shell - Gasolina", 25000, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Nubank"], catIDs["Assinaturas"], "2026-05", "2026-05-16", "Streaming e aplicativos", 8990, now)

	seedInvoice(db, "Cartão Itaú", accountIDs["Cartão Itaú"], "2026-04", "CLOSED", "2026-04-05", "2026-04-12", 0, 0, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Itaú"], catIDs["Lazer"], "2026-04", "2026-04-01", "Hotel fim de semana", 180000, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Itaú"], catIDs["Mercado"], "2026-04", "2026-04-03", "Mercado mensal", 95000, now)
	seedInvoiceTransaction(db, workspaceID, userID, accountIDs["Cartão Itaú"], catIDs["Educação"], "2026-04", "2026-04-04", "Curso online", 70000, now)
}

func seedInvoice(db *sql.DB, cardName, accountID, reference, status, closingDate, dueDate string, paidAt, paidAmount, now int64) {
	if accountID == "" {
		log.Printf("seed invoice skipped: missing account for %s", cardName)
		return
	}

	var paidAtValue interface{}
	var paidAmountValue interface{}
	if status == "PAID" {
		paidAtValue = paidAt
		paidAmountValue = paidAmount
	}

	db.Exec(`INSERT INTO invoices (id, account_id, reference, closing_date, due_date, status, paid_at, paid_amount, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), accountID, reference, parseSeedDate(closingDate), parseSeedDate(dueDate), status, paidAtValue, paidAmountValue, now)
}

func seedInvoiceTransaction(db *sql.DB, workspaceID, userID, accountID, categoryID, reference, dateStr, description string, amount, now int64) {
	if accountID == "" {
		log.Printf("seed invoice transaction skipped: missing account for %s", description)
		return
	}

	var invoiceID string
	if err := db.QueryRow(`SELECT id FROM invoices WHERE account_id = ? AND reference = ?`, accountID, reference).Scan(&invoiceID); err != nil {
		log.Printf("seed invoice transaction skipped: invoice %s not found for %s: %v", reference, description, err)
		return
	}

	dateUnix, dateCivil, _ := parseSeedDateStrict(dateStr)
	db.Exec(`INSERT INTO transactions (id, workspace_id, user_id, account_id, category_id, invoice_id, type, amount, date, date_civil, description, status, installment_number, total_installments, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'EXPENSE', ?, ?, ?, ?, 'paid', 1, 1, ?, ?)`,
		uuid.NewString(), workspaceID, userID, accountID, categoryID, invoiceID, amount, dateUnix, dateCivil, description, now, now)
}

func seedTestTransactions(db *sql.DB, workspaceID, userID string, accountIDs, catIDs map[string]string, now int64) {
	acctID := accountIDs["Conta Corrente Principal"]
	if acctID == "" {
		for _, v := range accountIDs {
			acctID = v
			break
		}
	}

	type testTx struct {
		catName string
		amount  int64
		dateStr string
		txType  string
	}
	for _, tx := range []testTx{
		{"Salário", 850000, "2026-04-05", "INCOME"},
		{"Aluguel", 220000, "2026-04-07", "EXPENSE"},
		{"Mercado", 86000, "2026-04-12", "EXPENSE"},
		{"Mercado", 63000, "2026-04-26", "EXPENSE"},
		{"Lazer", 78000, "2026-04-19", "EXPENSE"},
		{"Salário", 850000, "2026-05-05", "INCOME"},
		{"Aluguel", 220000, "2026-05-07", "EXPENSE"},
		{"Mercado", 91000, "2026-05-12", "EXPENSE"},
		{"Mercado", 54000, "2026-05-26", "EXPENSE"},
		{"Lazer", 69000, "2026-05-18", "EXPENSE"},
		{"Salário", 850000, "2026-06-05", "INCOME"},
		{"Aluguel", 220000, "2026-06-07", "EXPENSE"},
		{"Mercado", 93000, "2026-06-11", "EXPENSE"},
		{"Mercado", 58000, "2026-06-24", "EXPENSE"},
		{"Lazer", 74000, "2026-06-21", "EXPENSE"},
	} {
		id := uuid.NewString()
		txDate, txDateCivil, _ := parseSeedDateStrict(tx.dateStr)
		catID := catIDs[tx.catName]
		var catIDVal interface{}
		if tx.catName != "" && catID != "" {
			catIDVal = catID
		}
		db.Exec(`INSERT INTO transactions (id, workspace_id, user_id, account_id, category_id, type, amount, date, date_civil, description, installment_number, total_installments, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, workspaceID, userID, acctID, catIDVal, tx.txType, tx.amount, txDate, txDateCivil, fmt.Sprintf("%s: %s", tx.txType, tx.catName), 1, 1, now, now)
	}
}

func parseSeedDate(s string) int64 {
	t, _ := time.Parse("2006-01-02", s)
	return t.Unix()
}

// registerTransacoesRoutes registers the /transacoes/ subtree with the
// production guards. Extracted from main so RBAC behavior can be exercised
// against the real route table. The DB provider and the base handler are
// rebound by restore's refreshDeps, so ownership checks follow the current
// runtime instead of the connection captured at registration.
func registerTransacoesRoutes(mux *http.ServeMux, dbProvider *sqlDBProvider, authService *auth.Service, signer *csrfSigner, base *handlers.TransactionHandler) {
	mux.HandleFunc("/transacoes/", withAuth(authService, signer, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		h := *base
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.Role = ctx.Role
		rest := strings.TrimPrefix(r.URL.Path, "/transacoes/")
		if rest == "" {
			http.NotFound(w, r)
			return
		}
		parts := strings.Split(rest, "/")
		id := parts[0]

		if len(parts) == 2 && parts[1] == "status-pagamento" {
			if r.Method == http.MethodPost {
				if !hasPermission(ctx.Role, permTransactionsSettle) {
					respondForbidden(w, r)
					return
				}
				h.HandleTogglePagamento(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "mover-fatura" {
			if r.Method == http.MethodPost {
				if !hasPermission(ctx.Role, permInvoicesStatusUpdate) {
					respondForbidden(w, r)
					return
				}
				h.HandleMoverFatura(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "reembolso" {
			switch r.Method {
			case http.MethodGet:
				if !hasPermission(ctx.Role, permTransactionsRead) {
					respondForbidden(w, r)
					return
				}
				h.HandleFormReembolso(w, r, id)
			case http.MethodPost:
				if !hasPermission(ctx.Role, permTransactionsUpdate) {
					respondForbidden(w, r)
					return
				}
				h.HandleRegistrarReembolso(w, r, id)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if len(parts) == 2 && parts[1] == "reembolsos" {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.HandleGerenciarReembolsos(w, r, id)
			return
		}
		if len(parts) == 4 && parts[1] == "reembolsos" && parts[2] != "" {
			refundID, action := parts[2], parts[3]
			switch action {
			case "editar":
				if r.Method == http.MethodGet {
					if !hasPermission(ctx.Role, permTransactionsRead) {
						respondForbidden(w, r)
						return
					}
					h.HandleFormEditarReembolso(w, r, id, refundID)
					return
				}
				if r.Method == http.MethodPost {
					if !hasPermission(ctx.Role, permTransactionsUpdate) {
						respondForbidden(w, r)
						return
					}
					h.HandleAtualizarReembolso(w, r, id, refundID)
					return
				}
			case "remover":
				if r.Method == http.MethodPost {
					if !hasPermission(ctx.Role, permTransactionsUpdate) {
						respondForbidden(w, r)
						return
					}
					h.HandleRemoverReembolso(w, r, id, refundID)
					return
				}
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "editar" {
			if r.Method == http.MethodGet {
				// Alias of GET /transacoes/{id}: mirror the canonical route's
				// explicit read permission (defense in depth for the edit form).
				if !hasPermission(ctx.Role, permTransactionsRead) {
					respondForbidden(w, r)
					return
				}
				h.CanCreateContact = hasPermission(ctx.Role, permTransactionsCreate)
				h.HandleDetalheTransacao(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "salvar" {
			if r.Method == http.MethodPost || r.Method == http.MethodPut {
				if !hasPermission(ctx.Role, permTransactionsUpdate) {
					respondForbidden(w, r)
					return
				}
				h.HandleAtualizarTransacao(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "recibo" {
			if r.Method == http.MethodGet {
				if !hasPermission(ctx.Role, permTransactionsRead) {
					respondForbidden(w, r)
					return
				}
				h.HandleGerarRecibo(w, r, id)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if len(parts) == 2 && parts[1] == "anexo" {
			if !hasPermission(ctx.Role, permAttachmentRead) {
				respondForbidden(w, r)
				return
			}
			switch r.Method {
			case http.MethodGet:
				if ctx.Role == models.RoleUser && !handlers.CanUserReadTransactionAttachment(dbProvider.Load(), ctx.ActiveWorkspaceID, id, ctx.UserID) {
					respondForbidden(w, r)
					return
				}
				h.HandleDownloadAnexo(w, r, id)
			case http.MethodPost:
				if !hasPermission(ctx.Role, permTransactionsSettle) {
					respondForbidden(w, r)
					return
				}
				h.HandleUploadAnexo(w, r, id)
			default:
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}

		switch r.Method {
		case http.MethodDelete:
			if !hasPermission(ctx.Role, permTransactionsDelete) {
				respondForbidden(w, r)
				return
			}
			h.HandleDeletarTransacao(w, r, id)
		case http.MethodGet:
			if !hasPermission(ctx.Role, permTransactionsRead) {
				respondForbidden(w, r)
				return
			}
			h.CanCreateContact = hasPermission(ctx.Role, permTransactionsCreate)
			h.HandleDetalheTransacao(w, r, id)
		case http.MethodPut:
			if !hasPermission(ctx.Role, permTransactionsUpdate) {
				respondForbidden(w, r)
				return
			}
			h.HandleAtualizarTransacao(w, r, id)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
}

// registerInvestimentosRoutes shares the production guards with HTTP tests.
// Keep the base by reference so restore's refreshDeps also rebinds these routes.
func registerInvestimentosRoutes(mux *http.ServeMux, authService *auth.Service, signer *csrfSigner, base *handlers.InvestimentosHandler) {
	if !features.FromEnv().Investments {
		// The root route is a catch-all withAuth handler. Explicit tombstones
		// guarantee a 404 even for unauthenticated direct URLs and POSTs.
		mux.HandleFunc("/investimentos", http.NotFound)
		mux.HandleFunc("/investimentos/", http.NotFound)
		return
	}
	bind := func(ctx authContext) handlers.InvestimentosHandler {
		h := *base
		h.WorkspaceID = ctx.ActiveWorkspaceID
		h.UserID = ctx.UserID
		h.CSRFToken = ctx.CSRFToken
		h.CanWrite = models.HasPermission(&ctx.Member, models.PermissionInvestmentsWrite)
		return h
	}
	registerInvestmentSettlementRoutes(mux, authService, signer, base)
	mux.HandleFunc("/investimentos", limitInvestmentMutationBodies(withAuth(authService, signer, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		permission := models.PermissionInvestmentsRead
		switch r.Method {
		case http.MethodGet:
		case http.MethodPost:
			permission = models.PermissionInvestmentsWrite
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, permission) {
			respondForbidden(w, r)
			return
		}
		h := bind(ctx)
		if r.Method == http.MethodGet {
			h.HandleInvestimentos(w, r)
		} else {
			h.HandleCriarInvestimento(w, r)
		}
	})))
	mux.HandleFunc("/investimentos/", limitInvestmentMutationBodies(withAuth(authService, signer, func(w http.ResponseWriter, r *http.Request, ctx authContext) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/investimentos/"), "/")
		if len(parts) == 3 && parts[0] != "" && parts[1] == "cancelamento" && parts[2] == "previa" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !models.HasPermission(&ctx.Member, models.PermissionInvestmentsWrite) {
				respondForbidden(w, r)
				return
			}
			h := bind(ctx)
			h.HandlePreviewInvestmentCancellation(w, r, parts[0])
			return
		}
		// Record-only registration cancellation (schema 81): the same drawer
		// family with its own endpoints and no financial write at all.
		if len(parts) == 3 && parts[0] != "" && parts[1] == "cancelamento-registro" && parts[2] == "previa" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !models.HasPermission(&ctx.Member, models.PermissionInvestmentsWrite) {
				respondForbidden(w, r)
				return
			}
			h := bind(ctx)
			h.HandlePreviewInvestmentRecordCancellation(w, r, parts[0])
			return
		}
		if len(parts) == 3 && parts[0] != "" && parts[1] == "financeiro" {
			if !features.FromEnv().InvestmentOperations {
				http.NotFound(w, r)
				return
			}
			method, permission := http.MethodPost, models.PermissionInvestmentsWrite
			switch parts[2] {
			case "estado":
				method, permission = http.MethodGet, models.PermissionInvestmentsRead
			case "referencia", "posicao":
			default:
				http.NotFound(w, r)
				return
			}
			if r.Method != method {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !models.HasPermission(&ctx.Member, permission) {
				respondForbidden(w, r)
				return
			}
			h := bind(ctx)
			h.HandleInvestmentOperation(w, r, parts[0], parts[2])
			return
		}
		// Individual purchase reversal (schema 80): preview and confirmation
		// are both authenticated writes gated by the investments permission.
		// The purchase identity travels in the POST body: the drawer form is
		// shared by every purchase of the page.
		if parts[0] != "" && len(parts) == 3 && parts[1] == "compras" && parts[2] == "estorno" ||
			parts[0] != "" && len(parts) == 4 && parts[1] == "compras" && parts[2] == "estorno" && parts[3] == "previa" {
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if !models.HasPermission(&ctx.Member, models.PermissionInvestmentsWrite) {
				respondForbidden(w, r)
				return
			}
			h := bind(ctx)
			if len(parts) == 4 {
				h.HandlePreviewInvestmentPurchaseReversal(w, r, parts[0])
			} else {
				h.HandleConfirmInvestmentPurchaseReversal(w, r, parts[0])
			}
			return
		}
		if parts[0] == "" || (len(parts) != 1 && !(len(parts) == 2 && (parts[1] == "editar" || parts[1] == "valuations" || parts[1] == "resgatar" || parts[1] == "arquivar" || parts[1] == "compras" || parts[1] == "retiradas" || parts[1] == "cancelamento" || parts[1] == "cancelamento-registro" || parts[1] == "cobertura" || parts[1] == "fonte"))) {
			http.NotFound(w, r)
			return
		}
		method, permission := http.MethodGet, models.PermissionInvestmentsRead
		if len(parts) == 2 {
			method, permission = http.MethodPost, models.PermissionInvestmentsWrite
			if parts[1] == "cancelamento" && r.Method == http.MethodGet {
				method, permission = http.MethodGet, models.PermissionInvestmentsRead
			}
		}
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !models.HasPermission(&ctx.Member, permission) {
			respondForbidden(w, r)
			return
		}
		h := bind(ctx)
		if method == http.MethodGet && len(parts) == 2 && parts[1] == "cancelamento" {
			h.HandleInvestmentCancellationReceipt(w, r, parts[0])
		} else if method == http.MethodGet {
			h.HandleDetalheInvestimento(w, r, parts[0])
		} else if parts[1] == "cancelamento" {
			h.HandleConfirmInvestmentCancellation(w, r, parts[0])
		} else if parts[1] == "cancelamento-registro" {
			h.HandleConfirmInvestmentRecordCancellation(w, r, parts[0])
		} else if parts[1] == "valuations" {
			h.HandleValuation(w, r, parts[0])
		} else if parts[1] == "cobertura" {
			h.HandleInvestmentCoverage(w, r, parts[0])
		} else if parts[1] == "fonte" {
			h.HandleInvestmentValuationSource(w, r, parts[0])
		} else if parts[1] == "retiradas" {
			h.HandleRetiradaInvestimento(w, r, parts[0])
		} else if parts[1] == "compras" {
			h.HandleCompraInvestimento(w, r, parts[0])
		} else if parts[1] == "resgatar" {
			h.HandleRedeemInvestment(w, r, parts[0])
		} else if parts[1] == "arquivar" {
			h.HandleArchiveInvestment(w, r, parts[0])
		} else {
			h.HandleEditarInvestimento(w, r, parts[0])
		}
	})))
}
