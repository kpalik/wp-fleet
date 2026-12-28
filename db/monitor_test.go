package db

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"wp-fleet/internal/inventory"
)

func TestMonitorRoundtrip(t *testing.T) {
	s, e := Init(filepath.Join(t.TempDir(), "fleet.db"), make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	k := []byte("synthetic-key-for-test")
	ref, e := s.SaveIdentity(k, [32]byte{42}, false)
	if e != nil {
		t.Fatal(e)
	}
	m := Monitor{Address: "demo.invalid", Login: "operator", Client: "Test O'Brian", Port: 22, HostKey: "fake", Identity: ref, Roots: []string{"/var/www"}, Argv: []string{"wp"}, Metadata: true}
	id, e := s.AddMonitor(m)
	if e != nil {
		t.Fatal(e)
	}
	got, secret, e := s.NextMonitor()
	if e != nil || got.ID != id || !bytes.Equal(secret, k) || len(got.Roots) != 1 || !got.Metadata {
		t.Fatal(got, e)
	}
	if again, _, _ := s.NextMonitor(); again.ID != 0 {
		t.Fatal("too soon")
	}
	site := inventory.Site{Layout: "classic", Path: "/var/www/a", WP: "/bin/wp", PHP: "/bin/php", Launcher: "direct", Version: "test", Uploads: "/var/www/a/wp-content/uploads", Details: &inventory.Details{Title: "O'Brian", Home: "https://demo.invalid", Runtime: json.RawMessage(`{"php_cli":"8.3"}`), Admins: []inventory.Admin{{ID: "1", Login: "test"}}}}
	if e = s.RecordScan(id, []inventory.Site{site}, "ok"); e != nil {
		t.Fatal(e)
	}
	if e = s.Configure(1, 1, true, true, "content", 48); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordScan(id, []inventory.Site{site}, "ok"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT count(*) FROM sites WHERE policy_version=2 AND auto_update=1", "1"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT interval_hours FROM schedules WHERE action='backup'", "48"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT interval_hours FROM schedules WHERE action='update'", "4"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT scope FROM due_automation WHERE action='update'", "full"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT scope FROM due_automation WHERE action='backup'", "selected_db"); e != nil {
		t.Fatal(e)
	}
	if rows, e := s.Sites(); e != nil || !bytes.Contains(rows, []byte("php_cli")) || bytes.Contains(rows, k) {
		t.Fatal(e)
	}
	if rows, e := s.Details(1); e != nil || !bytes.Contains(rows, []byte("user_login")) {
		t.Fatal(e)
	}
	if e = s.Enable(1, 2, true, true, "content", 48, Execution{Recipient: "test", Approved: []string{"core"}}); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if e = s.Enqueue(); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.expect("SELECT count(*) FROM jobs WHERE status='queued'", "2"); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordScan(id, nil, "partial"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT state FROM sites", "active"); e != nil {
		t.Fatal(e)
	}
	if w, _, err := s.Claim(); err != nil || w.ID != 0 {
		t.Fatal("partial inventory", err)
	}
	if e = s.RecordScan(id, []inventory.Site{site}, "ok"); e != nil {
		t.Fatal(e)
	}
	w, _, err := s.Claim()
	if err != nil || w.ID == 0 {
		t.Fatal("claim", err)
	}
	if e = s.Recover(); e != nil {
		t.Fatal(e)
	}
	if w, _, err := s.Claim(); err != nil || w.ID != 0 {
		t.Fatal("unknown must block host", err)
	}
	if e = s.RecordScan(id, nil, "ok"); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT state FROM sites", "missing"); e != nil {
		t.Fatal(e)
	}
}
