package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type restoreDeadlineRecorder struct {
	readCalls, writeCalls int
	readDeadline          time.Time
	writeDeadline         time.Time
}

func (d *restoreDeadlineRecorder) Header() http.Header { return http.Header{} }
func (d *restoreDeadlineRecorder) Write(body []byte) (int, error) {
	return len(body), nil
}
func (d *restoreDeadlineRecorder) WriteHeader(int) {}

func (d *restoreDeadlineRecorder) SetReadDeadline(deadline time.Time) error {
	d.readCalls++
	d.readDeadline = deadline
	return nil
}

func (d *restoreDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	d.writeCalls++
	d.writeDeadline = deadline
	return nil
}

func TestAdminBackupImportDeadlineContract(t *testing.T) {
	if adminBackupImportReadTimeout <= httpReadTimeout {
		t.Fatalf("import read timeout %s must exceed global %s", adminBackupImportReadTimeout, httpReadTimeout)
	}
	if adminBackupImportWriteTimeout <= httpWriteTimeout {
		t.Fatalf("import write timeout %s must exceed global %s", adminBackupImportWriteTimeout, httpWriteTimeout)
	}
	if adminBackupImportReadTimeout < 15*time.Minute || adminBackupImportWriteTimeout < 15*time.Minute {
		t.Fatalf("import deadlines must allow a representative slow upload")
	}

	now := time.Now()
	recorder := &restoreDeadlineRecorder{}
	setAdminBackupImportReadDeadline(recorder, now)
	setAdminBackupImportWriteDeadline(recorder, now)
	if recorder.readCalls != 1 || !recorder.readDeadline.Equal(now.Add(adminBackupImportReadTimeout)) {
		t.Fatalf("read deadline = %v after %d calls", recorder.readDeadline, recorder.readCalls)
	}
	if recorder.writeCalls != 1 || !recorder.writeDeadline.Equal(now.Add(adminBackupImportWriteTimeout)) {
		t.Fatalf("write deadline = %v after %d calls", recorder.writeDeadline, recorder.writeCalls)
	}
}

func TestAdminBackupImportDeadlineReachesThroughAuditRecorder(t *testing.T) {
	now := time.Now()
	recorder := &restoreDeadlineRecorder{}
	setAdminBackupImportReadDeadline(&statusRecorder{ResponseWriter: recorder}, now)
	setAdminBackupImportWriteDeadline(&statusRecorder{ResponseWriter: recorder}, now)
	if recorder.readCalls != 1 || !recorder.readDeadline.Equal(now.Add(adminBackupImportReadTimeout)) {
		t.Fatalf("audit recorder hid read deadline: calls=%d deadline=%v", recorder.readCalls, recorder.readDeadline)
	}
	if recorder.writeCalls != 1 || !recorder.writeDeadline.Equal(now.Add(adminBackupImportWriteTimeout)) {
		t.Fatalf("audit recorder hid write deadline: calls=%d deadline=%v", recorder.writeCalls, recorder.writeDeadline)
	}
}

func TestAdminBackupImportReadDeadlineOverridesShortServerTimeout(t *testing.T) {
	const shortTimeout = 100 * time.Millisecond
	slowBody := func() io.Reader {
		reader, writer := io.Pipe()
		go func() {
			defer writer.Close()
			for i := 0; i < 12; i++ {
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
				setAdminBackupImportReadDeadline(recorder, time.Now())
				setAdminBackupImportWriteDeadline(recorder, time.Now())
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
		t.Fatalf("extended deadline request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("extended deadline status = %d, want %d", resp.StatusCode, http.StatusNoContent)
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
			t.Fatal("control request unexpectedly succeeded without the import deadline")
		}
	}
}
