package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	backupCompatBinaryOnce sync.Once
	backupCompatBinaryDir  string
	backupCompatBinaryPath string
	backupCompatBinaryErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if backupCompatBinaryDir != "" {
		_ = os.RemoveAll(backupCompatBinaryDir)
	}
	os.Exit(code)
}

func backupCompatTestServerBinary(t *testing.T) string {
	t.Helper()
	backupCompatBinaryOnce.Do(func() {
		dir, err := os.MkdirTemp("", "contabase-backup-compat-server-*")
		if err != nil {
			backupCompatBinaryErr = err
			return
		}
		backupCompatBinaryDir = dir
		bin := filepath.Join(dir, "contabase-server")
		cmd := exec.Command("go", "build", "-o", bin, ".")
		output, err := cmd.CombinedOutput()
		if err != nil {
			backupCompatBinaryErr = fmt.Errorf("build current server: %w: %s", err, strings.TrimSpace(string(output)))
			return
		}
		backupCompatBinaryPath = bin
	})
	if backupCompatBinaryErr != nil {
		t.Fatal(backupCompatBinaryErr)
	}
	return backupCompatBinaryPath
}

type backupCompatServerProcess struct {
	t       *testing.T
	cmd     *exec.Cmd
	baseURL string
	dataDir string
	logPath string
	logFile *os.File
	stopped bool
}

func freeTCPPortForBackupTest(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve local port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release local port: %v", err)
	}
	return port
}

func startBackupCompatServer(t *testing.T, dataDir string) *backupCompatServerProcess {
	t.Helper()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("create test data dir: %v", err)
	}
	logFile, err := os.CreateTemp(t.TempDir(), "server-*.log")
	if err != nil {
		t.Fatalf("create server log: %v", err)
	}
	port := freeTCPPortForBackupTest(t)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	env := append(os.Environ(),
		"PORT="+fmt.Sprintf("%d", port),
		"DATA_DIR="+dataDir,
		"DATABASE_URL=file:"+filepath.Join(dataDir, "contabase.db"),
		"DB_FILE="+filepath.Join(dataDir, "contabase.db"),
		"UPLOADS_DIR="+filepath.Join(dataDir, "uploads"),
		"APP_BASE_URL="+baseURL,
		"APP_ENV=development",
		"CONTABASE_SETUP_TOKEN="+backupCompatTestSetupToken,
		"AUTH_ENCRYPTION_KEY="+base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{'A'}, 32)),
		"SECURITY_MASTER_KEY=0123456789abcdef0123456789abcdef",
		"CONTABASE_FEATURE_INVESTMENTS=true",
		"CONTABASE_TIMEZONE=UTC",
		"TZ=UTC",
	)
	cmd := exec.Command(backupCompatTestServerBinary(t))
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		logFile.Close()
		t.Fatalf("start test server: %v", err)
	}
	process := &backupCompatServerProcess{t: t, cmd: cmd, baseURL: baseURL, dataDir: dataDir, logPath: logFile.Name(), logFile: logFile}
	t.Cleanup(process.Stop)
	process.waitHealthy()
	return process
}

func (p *backupCompatServerProcess) waitHealthy() {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(p.baseURL + "/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	logs := p.Logs()
	p.Stop()
	p.t.Fatalf("test server did not become healthy; log tail:\n%s", logs)
}

func (p *backupCompatServerProcess) Stop() {
	if p == nil || p.stopped {
		return
	}
	p.stopped = true
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() {
			_ = p.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			_ = p.cmd.Process.Kill()
			<-done
		}
	}
	if p.logFile != nil {
		_ = p.logFile.Close()
		p.logFile = nil
	}
}

func (p *backupCompatServerProcess) Logs() string {
	if p == nil || p.logPath == "" {
		return ""
	}
	data, err := os.ReadFile(p.logPath)
	if err != nil {
		return ""
	}
	return string(data)
}

func (p *backupCompatServerProcess) LogTail(maxLines int) string {
	lines := strings.Split(strings.TrimRight(p.Logs(), "\n"), "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}

type backupCompatHTTPClient struct {
	client  *http.Client
	baseURL string
	jar     *cookiejar.Jar
}

func newBackupCompatHTTPClient(t *testing.T, baseURL string) *backupCompatHTTPClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	return &backupCompatHTTPClient{
		baseURL: baseURL,
		jar:     jar,
		client: &http.Client{
			Jar:     jar,
			Timeout: 60 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *backupCompatHTTPClient) cookie(name string) string {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return ""
	}
	for _, cookie := range c.jar.Cookies(u) {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	return ""
}

func (c *backupCompatHTTPClient) request(t *testing.T, method, path string, body io.Reader, contentType string, headers map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		t.Fatalf("build request %s %s: %v", method, path, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response %s %s: %v", method, path, err)
	}
	return resp.StatusCode, resp.Header, data
}

func (c *backupCompatHTTPClient) setupInstance(t *testing.T) {
	t.Helper()
	status, _, body := c.request(t, http.MethodGet, "/setup", nil, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /setup status=%d body=%q", status, string(body))
	}
	csrf := c.cookie(csrfCookieName)
	if csrf == "" {
		t.Fatal("setup did not issue CSRF cookie")
	}
	form := url.Values{
		"csrf_token":     {csrf},
		"setup_token":    {backupCompatTestSetupToken},
		"name":           {"Synthetic Admin"},
		"email":          {backupCompatTestEmail},
		"password":       {backupCompatTestPassword},
		"workspace_type": {"personal"},
	}
	status, header, body := c.request(t, http.MethodPost, "/setup", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil)
	if status != http.StatusSeeOther || header.Get("Location") != "/" {
		t.Fatalf("POST /setup status=%d location=%q body=%q", status, header.Get("Location"), string(body))
	}
	if c.cookie(sessionCookieName) == "" {
		t.Fatal("setup did not issue session cookie")
	}
}

func (c *backupCompatHTTPClient) login(t *testing.T, email, password string) {
	t.Helper()
	status, _, body := c.request(t, http.MethodGet, "/login", nil, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /login status=%d body=%q", status, string(body))
	}
	csrf := c.cookie(csrfCookieName)
	if csrf == "" {
		t.Fatal("login did not issue CSRF cookie")
	}
	form := url.Values{
		"csrf_token":  {csrf},
		"email":       {email},
		"password":    {password},
		"remember_me": {"on"},
	}
	status, header, body := c.request(t, http.MethodPost, "/login", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil)
	if status != http.StatusSeeOther {
		t.Fatalf("POST /login status=%d body=%q", status, string(body))
	}
	if location := header.Get("Location"); location != "/" && location != "/login/2fa" {
		t.Fatalf("POST /login unexpected location=%q", location)
	}
	if c.cookie(sessionCookieName) == "" {
		t.Fatal("login did not issue session cookie")
	}
}

type backupCompatMultipartFile struct {
	FieldName string
	FileName  string
	Path      string
	Content   []byte
}

func buildBackupCompatMultipart(t *testing.T, fields map[string]string, files []backupCompatMultipartFile) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write multipart field %s: %v", key, err)
		}
	}
	for _, file := range files {
		content := file.Content
		if file.Path != "" {
			var err error
			content, err = os.ReadFile(file.Path)
			if err != nil {
				t.Fatalf("read multipart file %s: %v", file.Path, err)
			}
		}
		part, err := writer.CreateFormFile(file.FieldName, file.FileName)
		if err != nil {
			t.Fatalf("create multipart file part %s: %v", file.FieldName, err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatalf("write multipart file part %s: %v", file.FieldName, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func (c *backupCompatHTTPClient) uploadAdminBackup(t *testing.T, fields map[string]string, files []backupCompatMultipartFile) (int, http.Header, []byte) {
	t.Helper()
	if c.cookie(csrfCookieName) == "" {
		status, _, _ := c.request(t, http.MethodGet, "/admin/backups", nil, "", nil)
		if status == http.StatusSeeOther {
			c.login(t, backupCompatTestEmail, backupCompatTestPassword)
		}
	}
	allFields := map[string]string{"csrf_token": c.cookie(csrfCookieName)}
	for key, value := range fields {
		allFields[key] = value
	}
	body, contentType := buildBackupCompatMultipart(t, allFields, files)
	headers := map[string]string{
		"X-CSRF-Token": c.cookie(csrfCookieName),
		"HX-Request":   "true",
	}
	return c.request(t, http.MethodPost, "/admin/backups/importar", bytes.NewReader(body), contentType, headers)
}

func (c *backupCompatHTTPClient) uploadBootstrapBackup(t *testing.T, fields map[string]string, files []backupCompatMultipartFile) (int, http.Header, []byte) {
	t.Helper()
	if c.cookie(csrfCookieName) == "" {
		status, _, body := c.request(t, http.MethodGet, "/setup", nil, "", nil)
		if status != http.StatusOK {
			t.Fatalf("GET /setup status=%d body=%q", status, string(body))
		}
	}
	allFields := map[string]string{
		"csrf_token":  c.cookie(csrfCookieName),
		"setup_token": backupCompatTestSetupToken,
	}
	for key, value := range fields {
		allFields[key] = value
	}
	body, contentType := buildBackupCompatMultipart(t, allFields, files)
	headers := map[string]string{
		"X-CSRF-Token":            c.cookie(csrfCookieName),
		"X-ContaBase-Setup-Token": backupCompatTestSetupToken,
	}
	return c.request(t, http.MethodPost, "/setup/restaurar", bytes.NewReader(body), contentType, headers)
}

func backupCompatFilePart(field, fileName, path string) backupCompatMultipartFile {
	return backupCompatMultipartFile{FieldName: field, FileName: fileName, Path: path}
}

func assertBackupCompatSuccessHTTP(t *testing.T, status int, header http.Header, body []byte) {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("import status=%d body=%q hx-trigger=%q", status, string(body), header.Get("HX-Trigger"))
	}
	if header.Get("HX-Redirect") != "/login" {
		t.Fatalf("HX-Redirect=%q body=%q", header.Get("HX-Redirect"), string(body))
	}
	if !strings.Contains(string(body), "Backup importado com sucesso") {
		t.Fatalf("success body missing confirmation: %q", string(body))
	}
}

func assertBackupCompatFailureHTTP(t *testing.T, status int, body []byte, wantStatus int, wantText string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("rejection status=%d want=%d body=%q", status, wantStatus, string(body))
	}
	if !strings.Contains(string(body), wantText) {
		t.Fatalf("rejection body=%q missing %q", string(body), wantText)
	}
}

func verifyBackupCompatPostRestoreHTTP(t *testing.T, server *backupCompatServerProcess, oldClient *backupCompatHTTPClient, fixture backupCompatFixture) {
	t.Helper()
	status, header, body := oldClient.request(t, http.MethodGet, "/admin/backups", nil, "", nil)
	if status == http.StatusOK {
		t.Fatalf("old session still has admin access after restore: body=%q", string(body))
	}
	if header.Get("Location") != "/login" && header.Get("HX-Redirect") != "/login" && status != http.StatusUnauthorized && status != http.StatusForbidden {
		t.Fatalf("old session after restore status=%d location=%q hx=%q", status, header.Get("Location"), header.Get("HX-Redirect"))
	}
	client := newBackupCompatHTTPClient(t, server.baseURL)
	client.login(t, backupCompatTestEmail, backupCompatTestPassword)
	for _, path := range []string{"/", "/investimentos", "/configuracoes", "/contas", "/faturas", "/lancamentos"} {
		status, _, body := client.request(t, http.MethodGet, path, nil, "", nil)
		if status != http.StatusOK {
			t.Fatalf("post-restore GET %s status=%d body=%q", path, status, string(body))
		}
	}
	server.Stop()
	assertRestoredDatabase(t, filepath.Join(server.dataDir, "contabase.db"), fixture)
}

func TestBackupCompatibilityHTTPMatrix(t *testing.T) {
	_ = backupCompatTestServerBinary(t)
	fixtures := loadAllBackupCompatFixtures(t)
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			fixtureDB := buildBackupCompatFixtureDB(t, fixture, filepath.Join(t.TempDir(), "source.db"))
			originalManifestName := "contabase-pre-migration-20260101-000000.db"
			manifestPath := filepath.Join(t.TempDir(), originalManifestName+".manifest.json")
			writeBackupCompatV1Manifest(t, fixtureDB, manifestPath, originalManifestName)

			t.Run("raw export with consent", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				client.setupInstance(t)
				preserveUpload(t, dataDir)
				status, header, body := client.uploadAdminBackup(t,
					map[string]string{"legacy_restore": "1"},
					[]backupCompatMultipartFile{backupCompatFilePart("backup_file", "contabase-backup-20260101-000000.db", fixtureDB)},
				)
				assertBackupCompatSuccessHTTP(t, status, header, body)
				assertPreservedUpload(t, dataDir)
				verifyBackupCompatPostRestoreHTTP(t, server, client, fixture)
				if logs := server.Logs(); !strings.Contains(logs, "action=backup_import_attachments_missing") {
					t.Fatalf("missing attachment audit log: %s", logs)
				}
			})

			t.Run("raw export without consent rejected", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				client.setupInstance(t)
				preserveUpload(t, dataDir)
				baselinePreRestore := countBackupCompatFiles(t, filepath.Join(dataDir, "backups", "pre-restore"))
				status, _, body := client.uploadAdminBackup(t, nil,
					[]backupCompatMultipartFile{backupCompatFilePart("backup_file", "contabase-backup-raw.db", fixtureDB)},
				)
				assertBackupCompatFailureHTTP(t, status, body, http.StatusBadRequest, "backup sem manifesto")
				server.Stop()
				assertHostTargetState(t, dataDir, 1, 1, 0, 0)
				assertNoBackupValidationArtifacts(t, dataDir, baselinePreRestore)
				assertPreservedUpload(t, dataDir)
				if logs := server.Logs(); !strings.Contains(logs, "reason="+backupReasonRawConsentRequired) {
					t.Fatalf("server log missing raw consent reason: %s", logs)
				}
			})

			t.Run("manifest v1 original filename", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				client.setupInstance(t)
				status, header, body := client.uploadAdminBackup(t, nil, []backupCompatMultipartFile{
					backupCompatFilePart("backup_file", originalManifestName, fixtureDB),
					backupCompatFilePart("manifest_file", originalManifestName+".manifest.json", manifestPath),
				})
				assertBackupCompatSuccessHTTP(t, status, header, body)
				verifyBackupCompatPostRestoreHTTP(t, server, client, fixture)
			})

			t.Run("manifest v1 renamed backup", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				client.setupInstance(t)
				status, header, body := client.uploadAdminBackup(t, nil, []backupCompatMultipartFile{
					backupCompatFilePart("backup_file", "renamed-synthetic-backup.db", fixtureDB),
					backupCompatFilePart("manifest_file", originalManifestName+".manifest.json", manifestPath),
				})
				assertBackupCompatSuccessHTTP(t, status, header, body)
				verifyBackupCompatPostRestoreHTTP(t, server, client, fixture)
			})

			t.Run("bootstrap raw export with consent", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				preserveUpload(t, dataDir)
				status, header, body := client.uploadBootstrapBackup(t,
					map[string]string{"legacy_restore": "1"},
					[]backupCompatMultipartFile{backupCompatFilePart("backup_file", "contabase-backup-20260101-000000.db", fixtureDB)},
				)
				if status != http.StatusSeeOther || header.Get("Location") != "/login" {
					t.Fatalf("bootstrap restore status=%d location=%q body=%q", status, header.Get("Location"), string(body))
				}
				assertPreservedUpload(t, dataDir)
				server.Stop()
				assertRestoredDatabase(t, filepath.Join(dataDir, "contabase.db"), fixture)
			})

			t.Run("bootstrap manifest v1 renamed backup", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				status, header, body := client.uploadBootstrapBackup(t, nil, []backupCompatMultipartFile{
					backupCompatFilePart("backup_file", "renamed-bootstrap-backup.db", fixtureDB),
					backupCompatFilePart("manifest_file", originalManifestName+".manifest.json", manifestPath),
				})
				if status != http.StatusSeeOther || header.Get("Location") != "/login" {
					t.Fatalf("bootstrap restore status=%d location=%q body=%q", status, header.Get("Location"), string(body))
				}
				server.Stop()
				assertRestoredDatabase(t, filepath.Join(dataDir, "contabase.db"), fixture)
			})

			t.Run("bootstrap raw export without consent rejected", func(t *testing.T) {
				dataDir := t.TempDir()
				server := startBackupCompatServer(t, dataDir)
				client := newBackupCompatHTTPClient(t, server.baseURL)
				baselinePreRestore := countBackupCompatFiles(t, filepath.Join(dataDir, "backups", "pre-restore"))
				status, _, body := client.uploadBootstrapBackup(t, nil, []backupCompatMultipartFile{
					backupCompatFilePart("backup_file", "raw-bootstrap.db", fixtureDB),
				})
				assertBackupCompatFailureHTTP(t, status, body, http.StatusBadRequest, "backup sem manifesto")
				server.Stop()
				assertHostTargetState(t, dataDir, 0, 0, 0, 0)
				assertNoBackupValidationArtifacts(t, dataDir, baselinePreRestore)
				if logs := server.Logs(); !strings.Contains(logs, "reason="+backupReasonRawConsentRequired) {
					t.Fatalf("bootstrap log missing raw consent reason: %s", logs)
				}
			})
		})
	}
}

func TestBackupCompatibilityCurrentSelfBackup(t *testing.T) {
	fixture := loadBackupCompatFixture(t, "v1.0.0-beta.12")
	dataDir := t.TempDir()
	buildBackupCompatFixtureDB(t, fixture, filepath.Join(dataDir, "contabase.db"))
	server := startBackupCompatServer(t, dataDir)
	client := newBackupCompatHTTPClient(t, server.baseURL)
	client.login(t, backupCompatTestEmail, backupCompatTestPassword)
	status, _, body := client.request(t, http.MethodGet, "/admin/backups/exportar", nil, "", nil)
	if status != http.StatusOK || !bytes.HasPrefix(body, []byte("SQLite format 3\x00")) {
		t.Fatalf("current export status=%d prefix=%q", status, string(body[:min(len(body), 32)]))
	}
	exportPath := filepath.Join(t.TempDir(), "current-export.db")
	if err := os.WriteFile(exportPath, body, 0o600); err != nil {
		t.Fatalf("write current export: %v", err)
	}
	preFiles, err := filepath.Glob(filepath.Join(dataDir, "backups", "pre-migration", "*.db"))
	if err != nil || len(preFiles) == 0 {
		t.Fatalf("current pre-migration backup missing: files=%v err=%v", preFiles, err)
	}
	preBackup := preFiles[len(preFiles)-1]
	manifestPath := preBackup + ".manifest.json"
	originalPreName := filepath.Base(preBackup)
	preCopyDir := t.TempDir()
	preCopy := filepath.Join(preCopyDir, originalPreName)
	preData, err := os.ReadFile(preBackup)
	if err != nil {
		t.Fatalf("read current pre-migration backup: %v", err)
	}
	if err := os.WriteFile(preCopy, preData, 0o600); err != nil {
		t.Fatalf("copy current pre-migration backup: %v", err)
	}
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read current pre-migration manifest: %v", err)
	}
	preManifestCopy := filepath.Join(preCopyDir, originalPreName+".manifest.json")
	if err := os.WriteFile(preManifestCopy, manifestData, 0o600); err != nil {
		t.Fatalf("copy current pre-migration manifest: %v", err)
	}
	server.Stop()

	for _, tc := range []struct {
		name       string
		backup     string
		fileName   string
		manifest   string
		rawConsent bool
	}{
		{name: "current admin export raw", backup: exportPath, fileName: "contabase-backup-current.db", rawConsent: true},
		{name: "current pre-migration manifest original", backup: preCopy, fileName: originalPreName, manifest: preManifestCopy},
		{name: "current pre-migration manifest renamed", backup: preCopy, fileName: "current-renamed.db", manifest: preManifestCopy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targetDir := t.TempDir()
			target := startBackupCompatServer(t, targetDir)
			targetClient := newBackupCompatHTTPClient(t, target.baseURL)
			targetClient.setupInstance(t)
			fields := map[string]string{}
			if tc.rawConsent {
				fields["legacy_restore"] = "1"
			}
			files := []backupCompatMultipartFile{backupCompatFilePart("backup_file", tc.fileName, tc.backup)}
			if tc.manifest != "" {
				files = append(files, backupCompatFilePart("manifest_file", filepath.Base(tc.manifest), tc.manifest))
			}
			status, header, body := targetClient.uploadAdminBackup(t, fields, files)
			assertBackupCompatSuccessHTTP(t, status, header, body)
			verifyBackupCompatPostRestoreHTTP(t, target, targetClient, fixture)
		})
	}
}

func TestBackupCompatibilityUpgradeDirect(t *testing.T) {
	fixtures := loadAllBackupCompatFixtures(t)
	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			dataDir := t.TempDir()
			buildBackupCompatFixtureDB(t, fixture, filepath.Join(dataDir, "contabase.db"))
			server := startBackupCompatServer(t, dataDir)
			server.Stop()
			assertRestoredDatabase(t, filepath.Join(dataDir, "contabase.db"), fixture)
			preFiles, err := filepath.Glob(filepath.Join(dataDir, "backups", "pre-migration", "*.db"))
			if err != nil || len(preFiles) == 0 {
				t.Fatalf("upgrade pre-migration backup missing: files=%v err=%v", preFiles, err)
			}
			manifestPath := preFiles[len(preFiles)-1] + ".manifest.json"
			if data, err := os.ReadFile(manifestPath); err != nil || len(data) == 0 {
				t.Fatalf("upgrade pre-migration manifest missing: err=%v", err)
			}
		})
	}
}

func preserveUpload(t *testing.T, dataDir string) {
	t.Helper()
	path := filepath.Join(dataDir, "uploads", "preserved-synthetic.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create uploads dir: %v", err)
	}
	if err := os.WriteFile(path, []byte("synthetic-upload-must-be-preserved"), 0o600); err != nil {
		t.Fatalf("write preserved upload: %v", err)
	}
}

func assertPreservedUpload(t *testing.T, dataDir string) {
	t.Helper()
	path := filepath.Join(dataDir, "uploads", "preserved-synthetic.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("preserved upload missing: %v", err)
	}
	if string(data) != "synthetic-upload-must-be-preserved" {
		t.Fatalf("preserved upload changed: %q", string(data))
	}
}
