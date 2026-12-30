package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wp-fleet/db"
	"wp-fleet/internal/backup"
	"wp-fleet/internal/inventory"
)

type fixtureTransport struct{}

func (fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Authorization") != "Bearer synthetic-only" {
		return nil, errors.New("bad test auth")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"fixture":{"software":[{"type":"plugin","slug":"fleet-fixture","patched":true,"patched_versions":["1.1.0"]}],"cvss":{"score":9.2}}}`))}, nil
}

func TestQueueWordPress(t *testing.T) {
	if os.Getenv("WP_FLEET_LAB") != "1" {
		t.Skip("requires disposable lab")
	}
	s, err := db.Init(filepath.Join(t.TempDir(), "lab.db"), bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cert := &x509.Certificate{Raw: []byte("lab")}
	a := api{store: s, session: context.Background(), expires: time.Now().Add(time.Hour), pin: sha256.Sum256(cert.Raw)}
	call := func(method, path string, data []byte) []byte {
		r := httptest.NewRequest(method, "/v1/"+path, bytes.NewReader(data))
		r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}, VerifiedChains: [][]*x509.Certificate{{cert}}}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatal(path, w.Code)
		}
		return w.Body.Bytes()
	}
	call("PUT", "wordfence", []byte("synthetic-only"))
	a.feedTransport = fixtureTransport{}
	call("POST", "wordfence/sync", nil)
	for range 200 {
		if !bytes.Contains(call("GET", "wordfence", nil), []byte(`"running":true`)) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if bytes.Contains(call("GET", "wordfence", nil), []byte("synthetic-only")) || !bytes.Contains(call("GET", "wordfence", nil), []byte(`"count":1`)) {
		t.Fatal("feed")
	}
	sitesRaw, e := os.ReadFile("/tmp/lab-inventory.json")
	var sites []inventory.Site
	if e != nil || json.Unmarshal(sitesRaw, &sites) != nil || len(sites) != 1 {
		t.Fatal("inventory fixture")
	}
	raw, _ := os.ReadFile("/tmp/client")
	ref, e := s.SaveIdentity(raw, sha256.Sum256(raw), false)
	if e != nil {
		t.Fatal(e)
	}
	id, e := s.AddMonitor(db.Monitor{Address: "source", Port: 22, Login: "fleet", Client: "demo", HostKey: "fixture", Identity: ref, Roots: []string{"/var/www"}, Argv: []string{"wp"}, Metadata: true})
	if e != nil {
		t.Fatal(e)
	}
	// Another directory on this account failed. The verified site must still run.
	if e = s.FinishScan(db.Monitor{ID: id}, sites, "partial", []db.ScanIssue{{Path: "/other", Reason: "cd"}}); e != nil {
		t.Fatal(e)
	}
	a.releases, a.feedAt, e = s.LoadIndex()
	if e != nil || len(a.releases) != 1 {
		t.Fatal("restore feed", e)
	}
	recipient, _ := os.ReadFile("/tmp/recipient")
	payload, _ := json.Marshal(map[string]any{"site_id": 1, "version": 1, "backup": true, "update": true, "profile": "uploads", "recipient": strings.TrimSpace(string(recipient)), "selection": "exclude", "excluded": []string{"plugin:another-plugin"}, "health": "https://fleet.test/", "marker": "FleetLab"})
	if os.Getenv("WP_FLEET_MANUAL") == "1" {
		call("DELETE", "wordfence", nil)
		for i, action := range []string{"backup", "update"} {
			var m db.ManualRequest
			if err := json.Unmarshal(payload, &m); err != nil {
				t.Fatal(err)
			}
			m.Action = action
			m.Request = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
			data, _ := json.Marshal(m)
			if !bytes.Equal(call("POST", "manual", data), call("POST", "manual", data)) {
				t.Fatal("duplicate")
			}
		}
	} else {
		call("PUT", "automation", payload)
	}
	checks := 0
	health := func(ctx context.Context, address, marker string) error {
		checks++
		b, e := exec.CommandContext(ctx, "curl", "-fsS", "--noproxy", "*", "--connect-to", "fleet.test:80:source-www:80", "http://fleet.test/").Output()
		if e != nil || !bytes.Contains(b, []byte(marker)) {
			return errors.New("HTTP")
		}
		return nil
	}
	connect := func(ctx context.Context, h db.Monitor, key []byte) (remoteCommand, func(), error) {
		if !bytes.Equal(raw, key) {
			return nil, nil, errors.New("ssh identity")
		}
		return func(c context.Context, cmd string) *exec.Cmd {
			p := exec.CommandContext(c, "ssh", "-F", "/tmp/config", "source", cmd)
			p.Stderr = os.Stderr
			return p
		}, func() {}, nil
	}
	if os.Getenv("WP_FLEET_MANUAL") == "1" {
		call("POST", "manual", []byte(`{"site_id":1,"version":1,"action":"inventory","request_id":"10000000-0000-4000-8000-000000000003"}`))
	}
	for i := range 4 {
		a.workOnce(connect, health, backup.Volume{Dir: "/backups", ID: "test", Reserve: 64 << 20})
		if i == 1 {
			var result []struct {
				Runtime struct {
					Components []struct {
						Slug, Version string
						Available     *string
					}
				}
			}
			if json.Unmarshal(call("GET", "sites", nil), &result) != nil || len(result) != 1 {
				t.Fatal("sites")
			}
			ok := false
			for _, c := range result[0].Runtime.Components {
				if c.Slug == "fleet-fixture" && c.Version == "1.1.0" && c.Available == nil {
					ok = true
				}
			}
			if !ok {
				t.Fatal("stale metadata after update")
			}
			t.Log("PASS refreshed immediately before next queue job")
		}
	}
	history := call("GET", "history?before=0", nil)
	if !bytes.Contains(history, []byte("wp plugin update fleet-fixture --version=1.1.0")) || !bytes.Contains(history, []byte("HTTP 200")) || !bytes.Contains(history, []byte("plugin:fleet-fixture")) {
		t.Fatal("history")
	}
	var archives struct {
		Rows []struct {
			Object, SHA256 string
			ID             int64
		}
	}
	if err = json.Unmarshal(call("GET", "backups?before=0&site=1", nil), &archives); err != nil || len(archives.Rows) != 2 {
		t.Fatal("archives", err)
	}
	for _, b := range archives.Rows {
		if !strings.HasPrefix(b.Object, "backup-") || strings.HasPrefix(b.Object, "backup-site-1-") || len(b.SHA256) != 64 {
			t.Fatal(b)
		}
	}
	if !bytes.Contains(call("GET", "backups?before=2&site=0", nil), []byte(archives.Rows[1].Object)) {
		t.Fatal("pagination")
	}
	q := call("GET", "queue", nil)
	if os.Getenv("WP_FLEET_MANUAL") == "1" {
		var all []json.RawMessage
		if json.Unmarshal(q, &all) != nil || len(all) != 3 || !bytes.Contains(all[0], []byte("inventory_refreshed")) || !bytes.Contains(call("GET", "sites", nil), []byte("fleet-fixture")) {
			t.Fatal(string(q))
		}
		q, _ = json.Marshal(all[1:])
		t.Log("PASS manual inventory refresh over SSH")
	}
	expectedChecks := 2
	if os.Getenv("WP_FLEET_MANUAL") == "1" {
		expectedChecks++
		if !bytes.Contains(history, []byte("wp core update-db")) || !bytes.Contains(history, []byte("db_current")) {
			t.Fatal("missing verified schema upgrade")
		}
	}
	var rows []struct{ Status, Code, Object string }
	if json.Unmarshal(q, &rows) != nil || len(rows) != 2 || rows[0].Code != "updated_1" || rows[1].Code != "verified" || checks != expectedChecks {
		t.Fatal(string(q), checks)
	}
	for _, r := range rows {
		if r.Status != "ok" || r.Object == "" {
			t.Fatal(r)
		}
	}
	if err = os.WriteFile("/tmp/queue-results", q, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("PASS SQLCipher queue, uploads backup, full pre-update backup, real WP-CLI update and HTTP")
}
