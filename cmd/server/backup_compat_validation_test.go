package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func requireBackupRejectReason(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected rejection reason %q, got success", want)
	}
	reason, _ := backupErrorDetails(err)
	if reason != want {
		t.Fatalf("rejection reason = %q, want %q (err=%v)", reason, want, err)
	}
}

func writeBackupManifestFields(t *testing.T, path string, fields map[string]any) {
	t.Helper()
	data, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		t.Fatalf("marshal test manifest: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write test manifest: %v", err)
	}
}

func manifestFieldsForDB(t *testing.T, dbPath, declaredFile string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read manifest DB: %v", err)
	}
	db := openBackupCompatTestDB(t, dbPath)
	defer db.Close()
	var schemaVersion int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&schemaVersion); err != nil {
		t.Fatalf("read manifest schema: %v", err)
	}
	sum := sha256Bytes(data)
	return map[string]any{
		"version":        1,
		"file":           declaredFile,
		"size":           len(data),
		"sha256":         sum,
		"schema_version": schemaVersion,
		"created_at":     1770000000,
	}
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestBackupCompatibilityManifestV1Validation(t *testing.T) {
	fixture := loadBackupCompatFixture(t, "v1.0.0-beta.10")

	t.Run("original and renamed filenames accepted", func(t *testing.T) {
		for _, fileName := range []string{"contabase-pre-migration-original.db", "renamed-export.db"} {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, fileName)
			buildBackupCompatFixtureDB(t, fixture, dbPath)
			writeBackupManifestFields(t, dbPath+".manifest.json", manifestFieldsForDB(t, dbPath, "contabase-pre-migration-original.db"))
			if err := validateRestoreCandidate(dbPath, true, false); err != nil {
				t.Fatalf("valid manifest for %s rejected: %v", fileName, err)
			}
		}
	})

	t.Run("manifest checksum mismatch", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "backup.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		writeBackupCompatV1Manifest(t, dbPath, dbPath+".manifest.json", "backup.db")
		file, err := os.OpenFile(dbPath, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		var b [1]byte
		if _, err := file.ReadAt(b[:], 512); err != nil {
			file.Close()
			t.Fatal(err)
		}
		b[0] ^= 0xff
		if _, err := file.WriteAt(b[:], 512); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonChecksumMismatch)
	})

	t.Run("manifest size mismatch", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "backup.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		writeBackupCompatV1Manifest(t, dbPath, dbPath+".manifest.json", "backup.db")
		file, err := os.OpenFile(dbPath, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("extra")); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonSizeMismatch)
	})

	t.Run("manifest schema mismatch", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "backup.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		fields := manifestFieldsForDB(t, dbPath, "backup.db")
		fields["schema_version"] = fixture.Provenance.SchemaVersion - 1
		writeBackupManifestFields(t, dbPath+".manifest.json", fields)
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonSchemaMismatch)
	})

	t.Run("manifest malformed and future version", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "backup.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		if err := os.WriteFile(dbPath+".manifest.json", []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonManifestInvalid)

		fields := manifestFieldsForDB(t, dbPath, "backup.db")
		fields["version"] = 2
		writeBackupManifestFields(t, dbPath+".manifest.json", fields)
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonManifestVersionUnsupported)
	})

	t.Run("manifest unsafe filename", func(t *testing.T) {
		for _, name := range []string{"../escape.db", `sub\\escape.db`, "..", "bad\x00name.db"} {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "backup.db")
			buildBackupCompatFixtureDB(t, fixture, dbPath)
			fields := manifestFieldsForDB(t, dbPath, name)
			writeBackupManifestFields(t, dbPath+".manifest.json", fields)
			requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonManifestFilenameInvalid)
		}
	})

	t.Run("manifest missing and consent required", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "backup.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, false), backupReasonManifestMissing)
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, false, false), backupReasonRawConsentRequired)
		if err := validateRestoreCandidate(dbPath, false, true); err != nil {
			t.Fatalf("raw backup with explicit consent rejected: %v", err)
		}
		fields := manifestFieldsForDB(t, dbPath, "backup.db")
		writeBackupManifestFields(t, dbPath+".manifest.json", fields)
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, true, true), backupReasonManifestConflict)
	})

	t.Run("not sqlite and corrupt sqlite", func(t *testing.T) {
		dir := t.TempDir()
		notSQLite := filepath.Join(dir, "not.db")
		if err := os.WriteFile(notSQLite, []byte("not sqlite"), 0o600); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(notSQLite, false, true), backupReasonNotSQLite)

		corrupt := filepath.Join(dir, "corrupt.db")
		if err := os.WriteFile(corrupt, append([]byte("SQLite format 3\x00"), []byte("corrupt-data")...), 0o600); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(corrupt, false, true), backupReasonCorrupt)
	})

	t.Run("future schema", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "future.db")
		buildBackupCompatFixtureDB(t, fixture, dbPath)
		db, err := sql.Open("sqlite", "file:"+dbPath)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations(version, name) VALUES (85, 'future_schema')`); err != nil {
			db.Close()
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		requireBackupRejectReason(t, validateRestoreCandidate(dbPath, false, true), backupReasonSchemaFuture)
	})

	t.Run("incompatible schema and foreign key", func(t *testing.T) {
		dir := t.TempDir()
		unrelated := filepath.Join(dir, "unrelated.db")
		db, err := sql.Open("sqlite", "file:"+unrelated)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE unrelated (id TEXT)`); err != nil {
			db.Close()
			t.Fatal(err)
		}
		db.Close()
		requireBackupRejectReason(t, validateRestoreCandidate(unrelated, false, true), backupReasonSchemaIncompatible)

		fkDB := filepath.Join(dir, "fk.db")
		buildBackupCompatFixtureDB(t, fixture, fkDB)
		db, err = sql.Open("sqlite", "file:"+fkDB)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`PRAGMA foreign_keys=OFF; INSERT INTO transactions(id, workspace_id, user_id, account_id, type, amount, date, description, status, created_at, updated_at) VALUES('synthetic-bad-fk','missing-workspace','missing-user','missing-account','EXPENSE',1,1,'invalid relation','paid',1,1)`); err != nil {
			db.Close()
			t.Fatal(err)
		}
		db.Close()
		requireBackupRejectReason(t, validateRestoreCandidate(fkDB, false, true), backupReasonForeignKey)
	})
}

func TestBackupCompatibilityNegativeHTTP(t *testing.T) {
	fixture := loadBackupCompatFixture(t, "v1.0.0-beta.10")
	fixtureDB := buildBackupCompatFixtureDB(t, fixture, filepath.Join(t.TempDir(), "source.db"))
	originalName := "contabase-pre-migration-20260101-000000.db"
	manifestPath := filepath.Join(t.TempDir(), originalName+".manifest.json")
	writeBackupCompatV1Manifest(t, fixtureDB, manifestPath, originalName)

	tamperedDir := t.TempDir()
	tamperedDB := filepath.Join(tamperedDir, "tampered.db")
	buildBackupCompatFixtureDB(t, fixture, tamperedDB)
	writeBackupCompatV1Manifest(t, tamperedDB, tamperedDB+".manifest.json", "tampered.db")
	file, err := os.OpenFile(tamperedDB, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := file.ReadAt(b[:], 512); err != nil {
		file.Close()
		t.Fatal(err)
	}
	b[0] ^= 0xff
	if _, err := file.WriteAt(b[:], 512); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	unsafeManifestPath := filepath.Join(t.TempDir(), "unsafe.manifest.json")
	fields := manifestFieldsForDB(t, fixtureDB, originalName)
	fields["file"] = "../escape.db"
	writeBackupManifestFields(t, unsafeManifestPath, fields)

	futureDB := buildBackupCompatFixtureDB(t, fixture, filepath.Join(t.TempDir(), "future.db"))
	db, err := sql.Open("sqlite", "file:"+futureDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations(version, name) VALUES (85, 'future_schema')`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	notSQLitePath := filepath.Join(t.TempDir(), "not-sqlite.db")
	if err := os.WriteFile(notSQLitePath, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		fields     map[string]string
		files      []backupCompatMultipartFile
		wantText   string
		wantReason string
	}{
		{
			name:       "raw backup without consent",
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", "raw.db", fixtureDB)},
			wantText:   "backup sem manifesto",
			wantReason: backupReasonRawConsentRequired,
		},
		{
			name:       "manifest plus raw consent conflict",
			fields:     map[string]string{"legacy_restore": "1"},
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", originalName, fixtureDB), backupCompatFilePart("manifest_file", originalName+".manifest.json", manifestPath)},
			wantText:   "não ambos",
			wantReason: backupReasonManifestConflict,
		},
		{
			name:       "checksum mismatch",
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", "tampered.db", tamperedDB), backupCompatFilePart("manifest_file", "tampered.db.manifest.json", tamperedDB+".manifest.json")},
			wantText:   "checksum SHA-256",
			wantReason: backupReasonChecksumMismatch,
		},
		{
			name:       "unsafe manifest filename",
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", originalName, fixtureDB), backupCompatFilePart("manifest_file", "unsafe.manifest.json", unsafeManifestPath)},
			wantText:   "nome de arquivo inválido",
			wantReason: backupReasonManifestFilenameInvalid,
		},
		{
			name:       "future schema",
			fields:     map[string]string{"legacy_restore": "1"},
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", "future.db", futureDB)},
			wantText:   "schema não suportado",
			wantReason: backupReasonSchemaFuture,
		},
		{
			name:       "non sqlite",
			fields:     map[string]string{"legacy_restore": "1"},
			files:      []backupCompatMultipartFile{backupCompatFilePart("backup_file", "not-sqlite.db", notSQLitePath)},
			wantText:   "não é um backup SQLite válido",
			wantReason: backupReasonNotSQLite,
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			dataDir := t.TempDir()
			server := startBackupCompatServer(t, dataDir)
			client := newBackupCompatHTTPClient(t, server.baseURL)
			client.setupInstance(t)
			preserveUpload(t, dataDir)
			baselinePreRestore := countBackupCompatFiles(t, filepath.Join(dataDir, "backups", "pre-restore"))
			status, _, body := client.uploadAdminBackup(t, tc.fields, tc.files)
			assertBackupCompatFailureHTTP(t, status, body, http.StatusBadRequest, tc.wantText)
			server.Stop()
			assertHostTargetState(t, dataDir, 1, 1, 0, 0)
			assertNoBackupValidationArtifacts(t, dataDir, baselinePreRestore)
			assertPreservedUpload(t, dataDir)
			if logs := server.Logs(); !strings.Contains(logs, "reason="+tc.wantReason) {
				t.Fatalf("server log missing reason %q:\n%s", tc.wantReason, logs)
			}
		})
	}
}

func TestBackupCompatibilityDeadlines(t *testing.T) {
	if backupRestoreReadTimeout <= httpReadTimeout || backupRestoreWriteTimeout <= httpWriteTimeout {
		t.Fatalf("restore deadlines must exceed global timeouts: read=%s/%s write=%s/%s",
			backupRestoreReadTimeout, httpReadTimeout, backupRestoreWriteTimeout, httpWriteTimeout)
	}
	if backupRestoreReadTimeout < 15*time.Minute || backupRestoreWriteTimeout < 15*time.Minute {
		t.Fatalf("restore deadlines too short: read=%s write=%s", backupRestoreReadTimeout, backupRestoreWriteTimeout)
	}
	now := time.Now()
	recorder := &restoreDeadlineRecorder{}
	setBackupRestoreReadDeadline(&statusRecorder{ResponseWriter: recorder}, now)
	setBackupRestoreWriteDeadline(&statusRecorder{ResponseWriter: recorder}, now)
	if recorder.readCalls != 1 || !recorder.readDeadline.Equal(now.Add(backupRestoreReadTimeout)) {
		t.Fatalf("read deadline not propagated through audit recorder: calls=%d deadline=%v", recorder.readCalls, recorder.readDeadline)
	}
	if recorder.writeCalls != 1 || !recorder.writeDeadline.Equal(now.Add(backupRestoreWriteTimeout)) {
		t.Fatalf("write deadline not propagated through audit recorder: calls=%d deadline=%v", recorder.writeCalls, recorder.writeDeadline)
	}
}

func TestBackupCompatibilityBootstrapDeadlineOverridesShortTimeout(t *testing.T) {
	const shortTimeout = 100 * time.Millisecond
	slowBody := func() io.Reader {
		reader, writer := io.Pipe()
		go func() {
			defer writer.Close()
			for i := 0; i < 10; i++ {
				time.Sleep(20 * time.Millisecond)
				if _, err := writer.Write([]byte("x")); err != nil {
					return
				}
			}
		}()
		return reader
	}
	newServer := func(extend bool) *httptest.Server {
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recorder := &statusRecorder{ResponseWriter: w}
			if extend {
				setBackupRestoreReadDeadline(recorder, time.Now())
				setBackupRestoreWriteDeadline(recorder, time.Now())
			}
			if _, err := io.ReadAll(r.Body); err != nil {
				http.Error(recorder, "read failed", http.StatusRequestTimeout)
				return
			}
			recorder.WriteHeader(http.StatusNoContent)
		}))
		server.Config.ReadTimeout = shortTimeout
		server.Config.WriteTimeout = shortTimeout
		server.Start()
		return server
	}
	extended := newServer(true)
	defer extended.Close()
	req, err := http.NewRequest(http.MethodPost, extended.URL, slowBody())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := extended.Client().Do(req)
	if err != nil {
		t.Fatalf("bootstrap extended deadline request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("bootstrap extended deadline status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
	control := newServer(false)
	defer control.Close()
	req, err = http.NewRequest(http.MethodPost, control.URL, slowBody())
	if err != nil {
		t.Fatal(err)
	}
	resp, err = control.Client().Do(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			t.Fatal("bootstrap control request unexpectedly succeeded without deadline extension")
		}
	}
}
