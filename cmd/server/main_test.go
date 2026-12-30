package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"wp-fleet/db"
	"wp-fleet/internal/maintenance"
)

type limitedFeed struct {
	calls atomic.Int32
	gate  chan struct{}
}

func (f *limitedFeed) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-f.gate:
	}
	return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"8000"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func TestSession(t *testing.T) {
	file := filepath.Join(t.TempDir(), "test.db")
	key := bytes.Repeat([]byte{7}, 32)
	s, err := db.Init(file, key)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	cert := &x509.Certificate{Raw: []byte("test")}
	a := &api{path: file, ttl: time.Minute, pin: sha256.Sum256(cert.Raw)}
	call := func(method, path, token string, body []byte, code int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/v1/"+path, bytes.NewReader(body))
		r.Header.Set("X-Challenge", token)
		if token != "anonymous" {
			r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s got %d expected %d", path, w.Code, code)
		}
		return w.Body.String()
	}
	challenge := func() string {
		var v struct{ Challenge string }
		if err := json.Unmarshal([]byte(call("POST", "challenge", "", nil, 200)), &v); err != nil || v.Challenge == "" {
			t.Fatal("invalid challenge")
		}
		return v.Challenge
	}
	call("GET", "session", "anonymous", nil, 403)
	call("GET", "summary", "", nil, 423)
	call("GET", "sites", "", nil, 423)
	call("PUT", "automation", "", nil, 423)
	call("POST", "wordfence/sync", "", nil, 423)
	token := challenge()
	call("POST", "unlock", token, make([]byte, 32), 403)
	call("POST", "unlock", token, key, 403)
	call("POST", "unlock", challenge(), key[:31], 400)
	call("POST", "unlock", challenge(), key, 204)
	call("GET", "summary", "", nil, 200)
	a.operations.Lock()
	call("POST", "lock-idle", "", nil, 409)
	a.operations.Unlock()
	call("GET", "summary", "", nil, 200)
	call("POST", "lock-idle", "", nil, 204)
	call("GET", "summary", "", nil, 423)
	call("POST", "unlock", challenge(), key, 204)
	if err := a.store.SetFeed([]byte("synthetic-only")); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveIndex(maintenance.Releases{"plugin:fixture@1.2.3": {CVE: "test"}}, 123456); err != nil {
		t.Fatal(err)
	}
	call("POST", "lock", "", nil, 204)
	call("POST", "unlock", challenge(), key, 204)
	if _, ok := a.releases["plugin:fixture@1.2.3"]; !ok || a.feedAt != 123456 {
		t.Fatal("cache missing")
	}
	f := &limitedFeed{gate: make(chan struct{})}
	a.feedTransport = f
	call("PUT", "wordfence", "", []byte("synthetic-only"), 204)
	for range 4 {
		call("GET", "wordfence", "", nil, 200)
	}
	if f.calls.Load() != 0 || a.feedCancel != nil {
		t.Fatal("automatic fetch")
	}
	call("PUT", "wordfence/schedule", "", []byte(`{"minutes":60}`), 204)
	a.feedOnce(time.Now().Unix() + 3500)
	if a.feedCancel != nil {
		t.Fatal("early fetch")
	}
	call("POST", "wordfence/sync", "", nil, 202)
	call("POST", "wordfence/sync", "", nil, 409)
	call("POST", "lock-idle", "", nil, 409)
	close(f.gate)
	for range 200 {
		if strings.Contains(call("GET", "wordfence", "", nil, 200), "http_429") {
			break
		}
		time.Sleep(time.Millisecond * 10)
	}
	if !strings.Contains(call("GET", "wordfence", "", nil, 200), "http_429") || f.calls.Load() != 1 {
		t.Fatal("expected a single request and HTTP 429")
	}
	if !strings.Contains(call("GET", "wordfence", "", nil, 200), `"index_at":123456`) {
		t.Fatal("cache lost after 429")
	}
	call("POST", "lock", "", nil, 204)
	call("POST", "unlock", challenge(), key, 204)
	if len(a.releases) != 1 || f.calls.Load() != 1 {
		t.Fatal("cache after restart")
	}
	var schedule struct {
		Next  int64 `json:"next_check"`
		Retry int64 `json:"retry_at"`
	}
	if json.Unmarshal([]byte(call("GET", "wordfence", "", nil, 200)), &schedule) != nil || schedule.Retry < time.Now().Unix()+7990 || schedule.Next != schedule.Retry {
		t.Fatal("retry not persisted", schedule)
	}
	call("POST", "wordfence/sync", "", nil, 409)
	call("PUT", "wordfence/schedule", "", []byte(`{"minutes":5}`), 204)
	a.feedOnce(schedule.Retry - 1)
	if a.feedCancel != nil || f.calls.Load() != 1 {
		t.Fatal("early retry")
	}
	a.feedTransport = fixtureTransport{}
	a.feedOnce(schedule.Retry + 1)
	for range 200 {
		if strings.Contains(call("GET", "wordfence", "", nil, 200), `"result":"ok"`) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(call("GET", "wordfence", "", nil, 200), `"retry_at":0`) || a.feedAt == 123456 {
		t.Fatal("scheduled download")
	}
	var last struct {
		Next int64 `json:"next_check"`
	}
	call("POST", "lock", "", nil, 204)
	call("POST", "unlock", challenge(), key, 204)
	if json.Unmarshal([]byte(call("GET", "wordfence", "", nil, 200)), &last) != nil || last.Next < time.Now().Unix()+290 {
		t.Fatal("schedule lost after unlock", last)
	}
	call("PUT", "wordfence/schedule", "", []byte(`{"minutes":0}`), 204)
	a.feedOnce(schedule.Retry + 9000)
	if a.feedCancel != nil {
		t.Fatal("disabled schedule")
	}
	call("DELETE", "wordfence", "", nil, 204)
	if len(a.releases) != 0 {
		t.Fatal("purge")
	}

	if call("GET", "sites", "", nil, 200) != "[]\n" {
		t.Fatal("unexpected sites")
	}
	call("PUT", "automation", "", []byte(`{"site_id":1,"version":1,"backup":true}`), 400)
	call("PUT", "automation", "", []byte(`{"site_id":1,"version":1,"backup":true,"update":false}`), 400)
	call("POST", "lock", "", nil, 204)
	call("GET", "summary", "", nil, 423)
	a.ttl = 10 * time.Millisecond
	call("POST", "unlock", challenge(), key, 204)
	time.Sleep(25 * time.Millisecond)
	call("GET", "summary", "", nil, 423)
}
func TestSiteVersions(t *testing.T) {
	raw := json.RawMessage(`[{"runtime":{"components":[{"type":"plugin","slug":"one","version":"1","available":"2.0"},{"type":"plugin","slug":"two","version":"1","available":"3.1","cvss":10},{"type":"core","slug":"wordpress","version":"6","available":"7.0"}]}}]`)
	score := 9.4
	fixes := maintenance.Releases{"plugin:one@2.0": {Score: &score}, "plugin:two@3.0": {Score: &score}, "core@7.0": {Score: &score}}
	result, _ := json.Marshal(siteVersions(raw, fixes))
	if bytes.Count(result, []byte(`"cvss":9.4`)) != 2 || bytes.Contains(result, []byte(`"cvss":10`)) {
		t.Fatal(string(result))
	}
}

func TestScanDiagnostics(t *testing.T) {
	run := func(command string) ([]byte, error) {
		if strings.Contains(command, "/missing") {
			return nil, exec.Command("sh", "-c", "exit 41").Run()
		}
		if strings.Contains(command, "find .") {
			return []byte("./wp-load.php\x00./wp-admin/index.php\x00./wp-includes/version.php\x00./wp-config.php\x00"), nil
		}
		return nil, io.ErrUnexpectedEOF
	}
	sites, status, issues := scanRoots(run, db.Monitor{Metadata: true, Roots: []string{"/missing", "/custom"}, Argv: []string{"wp"}})
	if status != "partial" || len(sites) != 1 || len(issues) != 2 || issues[0].Reason != "cd" || issues[1].Reason != "wp_missing" || issues[1].Path != "/custom" {
		t.Fatal(status, sites, issues)
	}
}

func TestPartialDirectory(t *testing.T) {
	listing := "./ok/wp-load.php\x00./ok/wp-config.php\x00./ok/wp-admin/index.php\x00./ok/wp-includes/version.php\x00"
	for _, tc := range []struct {
		data, code string
		want       int
	}{{listing, "1", 1}, {listing + "./broken", "1", 0}, {listing, "255", 0}} {
		items, status, issues := scanRoots(func(string) ([]byte, error) { return []byte(tc.data), exec.Command("sh", "-c", "exit "+tc.code).Run() }, db.Monitor{Roots: []string{"/home/test"}})
		if len(items) != tc.want || status != "partial" || len(issues) != 1 {
			t.Fatal(items, status, issues)
		}
	}
}
