package main

import (
	"context"
	"encoding/json"
	"net"
	"os/exec"
	"strings"
	"testing"
	"wp-fleet/db"
)

func TestScopeAndLanguagePacks(t *testing.T) {
	x := db.Execution{Selection: "exclude", Excluded: []string{"plugin:private", "core"}}
	if !validSelection(x) || selected(x, "plugin:private") || !selected(x, "theme:new") || !selected(x, "plugin:new") || selected(x, "core") {
		t.Fatal("scope")
	}
	if validSelection(db.Execution{Selection: "exclude"}) || selected(db.Execution{Approved: []string{"core"}}, "theme:new") {
		t.Fatal("implicit consent")
	}
	var p pendingMaintenance
	if json.Unmarshal([]byte(`{"packs":[{"type":"plugin","slug":"private"},{"type":"core"},{"type":"theme","slug":"new"},{"type":"theme","slug":"new"},{"type":"plugin","slug":"--all"}]}`), &p) != nil {
		t.Fatal("fixture")
	}
	if got := p.languages(x); len(got) != 1 || got[0] != "language theme update new" {
		t.Fatal(got)
	}
	x.Excluded = append(x.Excluded, "translations")
	if len(p.languages(x)) != 0 {
		t.Fatal("translations blocked")
	}
}
func TestPrecheckDiagnostics(t *testing.T) {
	for status, part := range map[int]string{301: "Przekierowanie", 403: "blokadę", 500: "HTTP 500", 200: "tekstu kontrolnego"} {
		err := responseReason(status, []byte("private-html"), "private-marker")
		if err == nil || !strings.Contains(err.Error(), part) || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
	if responseReason(200, []byte("found"), "found") != nil || !strings.Contains(networkReason(&net.DNSError{}).Error(), "DNS") {
		t.Fatal("http")
	}
	j := job{ctx: context.Background(), a: &api{}, w: db.Work{Actor: "operator", Action: "update", Layout: "classic", Execution: db.Execution{Approved: []string{"plugin:fixture"}, Recipient: "age1" + strings.Repeat("a", 58), Health: "https://example.test/?private", Marker: "private"}}}
	j.remote = func(ctx context.Context, s string) *exec.Cmd {
		if !strings.Contains(s, "plugin list") {
			t.Fatal("unexpected mutation")
		}
		return exec.CommandContext(ctx, "sh", "-c", `echo "Permission denied private" >&2; echo '[{"name":"fixture","version":"1.0","update_version":"1.1"}]'`)
	}
	j.health = func(context.Context, string, string) error { return responseReason(301, nil, "private") }
	status, code := j.execute()
	if status != "blocked" || code != "precheck_failed" || j.touched || !strings.Contains(j.log, "HTTP 301") || !strings.Contains(j.log, "Permission denied") || strings.Contains(j.log, "private") {
		t.Fatal(status, code, j.log)
	}
	for range 600 {
		j.note("sprawdzenie działania i ograniczenia długości")
	}
	if len(j.log) > 12000 || !strings.Contains(j.log, "pominięto") {
		t.Fatal("log cap")
	}
}
