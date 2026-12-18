package main

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type admissionRecorder struct {
	*httptest.ResponseRecorder
	deadlines restoreDeadlineRecorder
}

func (w *admissionRecorder) SetReadDeadline(t time.Time) error { return w.deadlines.SetReadDeadline(t) }
func (w *admissionRecorder) SetWriteDeadline(t time.Time) error {
	return w.deadlines.SetWriteDeadline(t)
}

func TestBootstrapRestoreAdmission(t *testing.T) {
	signer := newBootstrapRestoreTestCSRFSigner()
	token := signer.issue(time.Now())
	guard := newBootstrapSetupGuard(testBootstrapSetupToken)
	request := func(body io.Reader) *http.Request {
		r := httptest.NewRequest("POST", "/setup/restaurar", body)
		r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
		r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
		return r
	}
	admit := func(t *testing.T, r *http.Request, l *memoryRateLimiter, want int, extended bool) {
		t.Helper()
		w := &admissionRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()
		ok := admitBootstrapRestore(&statusRecorder{ResponseWriter: w}, r, setupGuardTemplateEngine{}, token, signer, guard, l)
		if ok != (want == 200) || w.Code != want {
			t.Fatalf("admitted=%t HTTP=%d want %d", ok, w.Code, want)
		}
		d := w.deadlines
		if extended {
			if d.readCalls != 1 || d.writeCalls != 1 || d.readDeadline.Before(before.Add(15*time.Minute)) || d.writeDeadline.Before(before.Add(15*time.Minute)) {
				t.Fatal("missing extended deadlines")
			}
		} else if d.readCalls != 0 || d.writeCalls != 0 {
			t.Fatal("extended unauthorised request")
		}
		if strings.Contains(w.Body.String(), testBootstrapSetupToken) {
			t.Fatal("setup credential in response")
		}
	}
	for _, tc := range []struct{ name, csrf, setup string }{
		{"no token", token, ""}, {"bad token", token, "wrong"}, {"bad csrf", "wrong", testBootstrapSetupToken}, {"missing csrf", "", testBootstrapSetupToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := bytes.NewReader([]byte("--b--\r\n"))
			r := request(body)
			r.Header.Set(csrfHeaderName, tc.csrf)
			r.Header.Set("X-ContaBase-Setup-Token", tc.setup)
			admit(t, r, newMemoryRateLimiter(), 403, false)
			if tc.csrf != "" && tc.setup != "" && int64(body.Len()) != body.Size() {
				t.Fatal("read before checking headers")
			}
		})
	}
	t.Run("prefix bounded", func(t *testing.T) {
		body := strings.NewReader("--b\r\nContent-Disposition: form-data; name=\"setup_token\"\r\n\r\n" + strings.Repeat("x", 64000))
		size := body.Len()
		admit(t, request(body), newMemoryRateLimiter(), 400, false)
		if size-body.Len() > 16<<10 {
			t.Fatal("excessive prefix read")
		}
	})
	t.Run("incomplete and malformed debit quota", func(t *testing.T) {
		l := newMemoryRateLimiter()
		admit(t, request(strings.NewReader("--b\r\nContent-Disposition: form-data; name=\"csrf_token\"\r\n\r\npartial")), l, 400, false)
		admit(t, request(strings.NewReader("malformed")), l, 400, false)
		body := strings.NewReader("unread")
		r := request(body)
		r.Header.Set(csrfHeaderName, token)
		r.Header.Set("X-ContaBase-Setup-Token", testBootstrapSetupToken)
		admit(t, r, l, 429, false)
		if body.Len() != 6 {
			t.Fatal("over quota body was read")
		}
	})
	t.Run("timeout", func(t *testing.T) {
		r := request(iotest.ErrReader(context.DeadlineExceeded))
		admit(t, r, newMemoryRateLimiter(), 408, false)
		r = request(iotest.ErrReader(context.DeadlineExceeded))
		r.Header.Set(csrfHeaderName, token)
		r.Header.Set("X-ContaBase-Setup-Token", testBootstrapSetupToken)
		admit(t, r, newMemoryRateLimiter(), 408, true)
	})
	t.Run("size", func(t *testing.T) {
		r := request(http.NoBody)
		r.ContentLength = (32 << 20) + 1
		admit(t, r, newMemoryRateLimiter(), 413, false)
		const fileStart = "--b\r\nContent-Disposition: form-data; name=\"backup_file\"; filename=\"test.db\"\r\n\r\n"
		r = request(io.MultiReader(strings.NewReader(fileStart), io.LimitReader(zeroUploadReader{}, 32<<20)))
		r.Header.Set(csrfHeaderName, token)
		r.Header.Set("X-ContaBase-Setup-Token", testBootstrapSetupToken)
		admit(t, r, newMemoryRateLimiter(), 413, true)
	})
	t.Run("native fields and replay", func(t *testing.T) {
		r := newBootstrapRestoreMultipartRequest(t, map[string]string{"csrf_token": token, "setup_token": testBootstrapSetupToken}, "", "")
		r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
		admit(t, r, newMemoryRateLimiter(), 200, true)
		if !csrfRequestValid(signer, r) || !guard.Allow(r) {
			t.Fatal("credentials lost on replay")
		}
		guard.Consume()
		if guard.Allow(r) {
			t.Fatal("consumed guard accepted on revalidation")
		}
	})
}

type zeroUploadReader struct{}

func (zeroUploadReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestBootstrapRestoreNativeHTTP(t *testing.T) {
	f := loadBackupCompatFixture(t, "v1.0.0-beta.10")
	source := buildBackupCompatFixtureDB(t, f, filepath.Join(t.TempDir(), "source.db"))
	for _, valid := range []bool{false, true} {
		dir := t.TempDir()
		s := startBackupCompatServer(t, dir)
		c := newBackupCompatHTTPClient(t, s.baseURL)
		c.request(t, "GET", "/setup", nil, "", nil)
		var b bytes.Buffer
		writer := multipart.NewWriter(&b)
		setup := backupCompatTestSetupToken
		if !valid {
			setup = "invalid"
		}
		if err := writer.WriteField("csrf_token", c.cookie(csrfCookieName)); err != nil {
			t.Fatal(err)
		}
		if err := writer.WriteField("setup_token", setup); err != nil {
			t.Fatal(err)
		}
		part, err := writer.CreateFormFile("backup_file", "backup.db")
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := writer.WriteField("legacy_restore", "1"); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		status, headers, _ := c.request(t, "POST", "/setup/restaurar", &b, writer.FormDataContentType(), nil)
		s.Stop()
		if valid {
			if status != 303 || headers.Get("Location") != "/login" {
				t.Fatalf("native status %d", status)
			}
			assertRestoredDatabase(t, filepath.Join(dir, "contabase.db"), f)
		} else {
			if status != 403 {
				t.Fatalf("invalid status %d", status)
			}
			assertHostTargetState(t, dir, 0, 0, 0, 0)
			assertNoBackupValidationArtifacts(t, dir, 0)
		}
	}
}

func TestBackupAttachmentReferenceConfinement(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	t.Setenv("UPLOADS_DIR", root)
	if err := os.Mkdir(filepath.Join(root, "ws"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{outside, filepath.Join(root, "ws")} {
		if err := os.WriteFile(filepath.Join(dir, "receipt"), []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "receipt"), filepath.Join(root, "ws", "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ws, path string
		want     attachmentReferenceState
	}{
		{"alias", "uploads/alias/receipt", attachmentReferenceInvalid},
		{"ws", "uploads/ws/link", attachmentReferenceInvalid},
		{"ws", "uploads/ws/../../receipt", attachmentReferenceInvalid},
		{"ws", "uploads/ws/receipt", attachmentReferencePresent},
		{"ws", "uploads/ws/absent", attachmentReferenceMissing},
	} {
		if got := attachmentReferenceStatus(tc.ws, tc.path); got != tc.want {
			t.Fatalf("status=%v want %v", got, tc.want)
		}
	}
}
