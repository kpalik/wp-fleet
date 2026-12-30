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
	if s.RequestScan(id, "/../bad") == nil || s.RequestScan(id, "/custom/wp") != nil || s.RequestScan(id, "/custom/wp") != nil {
		t.Fatal("request")
	}
	got, secret, e := s.NextMonitor()
	if e != nil || got.ID != id || !bytes.Equal(secret, k) || len(got.Roots) != 2 || !got.Manual || !got.Metadata {
		t.Fatal(got, e)
	}
	if again, _, _ := s.NextMonitor(); again.ID != 0 {
		t.Fatal("too soon")
	}
	if e = s.FinishScan(got, nil, "partial", []ScanIssue{{Path: "/custom/wp", Reason: "cd"}}); e != nil {
		t.Fatal(e)
	}
	for _, get := range []func() (json.RawMessage, error){func() (json.RawMessage, error) { return s.Hosts(id) }, func() (json.RawMessage, error) { return s.History(0) }} {
		raw, err := get()
		if err != nil || !bytes.Contains(raw, []byte(`"reason":"cd"`)) || bytes.Contains(raw, k) {
			t.Fatal(string(raw), err)
		}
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
	if e = s.RecordScan(id, []inventory.Site{site}, "partial"); e != nil {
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

func TestManualHistory(t *testing.T) {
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

	other := site
	other.Path = "/var/www/b"
	if e = s.RecordScan(id, []inventory.Site{site, other}, "ok"); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordScan(id, []inventory.Site{site}, "partial"); e != nil {
		t.Fatal(e)
	}
	for _, action := range []string{"inventory", "update"} {
		req := ManualRequest{Site: 2, Version: 1, Request: "omit-" + action, Action: action, Profile: "auto"}
		if _, err := s.Manual(req); err != ErrPolicy || s.ManualConflict(req) != "unconfirmed" {
			t.Fatal("old data allowed", action, err)
		}
		req.Site = 1
		if _, err := s.Manual(req); err != nil {
			t.Fatal("good site blocked", action, err)
		}
		req.Request += "duplicate"
		if _, err := s.Manual(req); err != ErrPolicy || s.ManualConflict(req) != "duplicate" {
			t.Fatal("duplicate diagnostic", err)
		}
		job, _, err := s.Claim()
		if err != nil || job.Action != action || job.Site != 1 {
			t.Fatal("partial host", job, err)
		}
		if e = s.Finish(job, "ok", "test"); e != nil {
			t.Fatal(e)
		}
	}
	m1 := ManualRequest{Site: 1, Version: 1, Request: "one", Action: "backup", Profile: "auto", Execution: Execution{Recipient: "demo"}}
	first, e := s.Manual(m1)
	if e != nil || first == 0 {
		t.Fatal(first, e)
	}
	if again, e := s.Manual(m1); again != first || e != nil {
		t.Fatal("retry", e)
	}
	m1.Request = "two"
	if _, e = s.Manual(m1); e != ErrPolicy {
		t.Fatal("duplicate", e)
	}
	if e = s.exec("UPDATE jobs SET due_at=unixepoch()-901"); e != nil {
		t.Fatal(e)
	}
	if e = s.Enqueue(); e != nil {
		t.Fatal(e)
	}
	if e = s.expect("SELECT status FROM jobs WHERE action='backup'", "cancelled"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Manual(m1); e != nil {
		t.Fatal(e)
	}
	w, _, e := s.Claim()
	if e != nil || w.Actor != "operator" || w.Profile != "auto" || w.Recipient != "demo" {
		t.Fatal(w, e)
	}
	if e = s.Finish(w, "unknown", "lost"); e != nil {
		t.Fatal(e)
	}
	m1.Request = "three"
	if _, e = s.Manual(m1); e != ErrPolicy {
		t.Fatal("unknown", e)
	}
	if e = s.expect("SELECT count(*) FROM execution", "0"); e != nil {
		t.Fatal(e)
	}
	page, e := s.History(0)
	var rows []struct{ ID int64 }
	if e != nil || json.Unmarshal(page, &rows) != nil || len(rows) < 3 || !bytes.Contains(page, []byte("manual_timeout")) || !bytes.Contains(page, []byte("demo.invalid")) {
		t.Fatal(string(page), e)
	}
	filter := HistoryFilter{Host: id, Site: 1, Kind: "backup", Step: "finish"}
	result, e := s.FilterHistory(filter)
	if e != nil || len(result.Rows) != 1 || !bytes.Contains(result.Rows[0], []byte("lost")) {
		t.Fatal("combined filters", e)
	}
	filter.Site = 12345
	if result, e = s.FilterHistory(filter); e != nil || len(result.Rows) != 0 {
		t.Fatal("wrong site", e)
	}
	if e = s.exec(`WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<65)
  INSERT INTO events(at,actor,step,outcome,code) SELECT n,'operator','monitor','ok','HOST_1' FROM seq`); e != nil {
		t.Fatal(e)
	}
	filter = HistoryFilter{Host: 1, From: 5, Until: 36, Kind: "monitor"}
	result, e = s.FilterHistory(filter)
	var last struct{ ID, At int64 }
	if e != nil || !result.More || len(result.Rows) != 30 || json.Unmarshal(result.Rows[29], &last) != nil || last.At != 6 {
		t.Fatal("first page", e)
	}
	filter.Before = last.ID
	result, e = s.FilterHistory(filter)
	if e != nil || result.More || len(result.Rows) != 1 || json.Unmarshal(result.Rows[0], &last) != nil || last.At != 5 {
		t.Fatal("second page", e)
	}
	older, e := s.History(rows[0].ID)
	if e != nil || bytes.Contains(older, []byte("lost")) {
		t.Fatal(string(older), e)
	}
}

func TestEditMonitor(t *testing.T) {
	s, e := Init(filepath.Join(t.TempDir(), "fleet.db"), make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ref, e := s.SaveIdentity([]byte("fixture-key"), [32]byte{42}, false)
	if e != nil {
		t.Fatal(e)
	}
	m := Monitor{Address: "test.invalid", Login: "operator", Client: "Shared", Port: 22, HostKey: "fake", Identity: ref, Roots: []string{"/obsolete", "/keep"}, Argv: []string{"wp"}, Metadata: true}
	id, e := s.AddMonitor(m)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.AddMonitor(m); e == nil {
		t.Fatal("duplicate account overwrote config")
	}
	m.Login = "other"
	if _, e = s.AddMonitor(m); e != nil {
		t.Fatal(e)
	}
	if e = s.RequestScan(id, "/new"); e != nil {
		t.Fatal(e)
	}
	if e = s.RequestScan(id, "/new"); e != nil {
		t.Fatal(e)
	}
	read := false
	edit := MonitorEdit{ID: id, Version: 1, Client: "New label", Roots: []string{"/correct", "/keep"}, Argv: []string{"php83", "/bin/wp"}, Metadata: &read}
	if s.EditMonitor(edit) == nil {
		t.Fatal("accepted out of date form")
	}
	edit.Version = 2
	for _, bad := range [][]string{nil, {"/a", "/a"}, {"/"}, {"/foo/../x"}, {"relative"}} {
		x := edit
		x.Roots = bad
		if s.EditMonitor(x) == nil {
			t.Fatal("invalid paths", bad)
		}
	}
	if e = s.RecordScan(id, []inventory.Site{{Path: "/obsolete/site", Layout: "classic"}}, "ok"); e != nil {
		t.Fatal(e)
	}
	if e = s.EditMonitor(edit); e != nil {
		t.Fatal(e)
	}
	if s.EditMonitor(edit) == nil {
		t.Fatal("version replay")
	}
	got, key, e := s.NextMonitor()
	if e != nil || got.ID != id || !got.Manual || got.Metadata || len(got.Roots) != 2 || got.Roots[0] != "/correct" || got.Roots[1] != "/keep" || got.Argv[0] != "php83" || got.Login != "operator" || got.HostKey != "fake" || string(key) != "fixture-key" {
		t.Fatal(got, e)
	}
	if e = s.FinishScan(got, nil, "ok", nil); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{"SELECT count(*) FROM sites WHERE state='missing'", "SELECT count(*) FROM events WHERE step='edit_host'", "SELECT count(*) FROM clients c JOIN hosts h ON c.id=h.client_id WHERE h.login='other' AND c.label='Shared'"} {
		if e = s.expect(q, "1"); e != nil {
			t.Fatal(q, e)
		}
	}
}
