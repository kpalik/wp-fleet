package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"wp-fleet/db"
	"wp-fleet/internal/catalog"
	"wp-fleet/internal/inventory"
)

var loginRE = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.@-]{0,100}$")

func valid(m *db.Monitor) bool {
	m.Address = strings.ToLower(strings.TrimSuffix(m.Address, "."))
	h, err := catalog.Lookup(m.Address)
	if err != nil || m.Client == "" || len(m.Client) > 100 || m.Identity == "" || !loginRE.MatchString(m.Login) || strings.EqualFold(m.Login, "root") {
		return false
	}
	if m.Port == 0 {
		m.Port = h.Port
	}
	if len(m.Argv) == 0 {
		m.Argv = h.Argv
	}
	if len(m.Argv) == 0 {
		m.Argv = []string{"wp"}
	}
	if len(m.Argv) > 2 || len(m.Roots) < 1 || len(m.Roots) > 12 || m.Port < 1 || m.Port > 65535 {
		return false
	}
	for _, root := range m.Roots {
		if !inventory.ValidRoot(root) {
			return false
		}
	}
	fields := strings.Fields(m.HostKey)
	if len(fields) != 2 {
		return false
	}
	switch fields[0] {
	case "ssh-ed25519", "ecdsa-sha2-nistp256", "ssh-rsa":
	default:
		return false
	}
	if _, err := base64.StdEncoding.DecodeString(fields[1]); err != nil {
		return false
	}
	m.HostKey = strings.Join(fields, " ")
	return true
}

func (a *api) monitors(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		w.WriteHeader(423)
		return
	}
	var raw json.RawMessage
	var err error
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/hosts":
		raw, err = a.store.Hosts(a.scanning)
	case "PUT /v1/hosts":
		var edit db.MonitorEdit
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		d.DisallowUnknownFields()
		if d.Decode(&edit) != nil || d.Decode(new(any)) != io.EOF || !edit.Valid() {
			w.WriteHeader(400)
			return
		}
		if a.scanning == edit.ID {
			w.WriteHeader(409)
			return
		}
		err = a.store.EditMonitor(edit)
		if err == nil {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(map[string]int64{"id": edit.ID, "config_version": edit.Version + 1})
			return
		}
	case "POST /v1/scan":
		var req struct {
			ID   int64  `json:"id"`
			Root string `json:"root"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF || req.ID <= 0 || req.Root != "" && !inventory.ValidRoot(req.Root) {
			w.WriteHeader(400)
			return
		}
		if a.scanning == req.ID {
			w.WriteHeader(409)
			return
		}
		err = a.store.RequestScan(req.ID, req.Root)
		if err == nil {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(map[string]int64{"id": req.ID})
			return
		}
	case "GET /v1/details":
		id, e := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if e != nil || id <= 0 {
			w.WriteHeader(400)
			return
		}
		raw, err = a.store.Details(id)
	case "POST /v1/hosts":
		var m db.Monitor
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || !valid(&m) {
			w.WriteHeader(400)
			return
		}
		var id int64
		id, err = a.store.AddMonitor(m)
		if err == nil {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(map[string]int64{"id": id})
			return
		}
	}
	if errors.Is(err, db.ErrPolicy) {
		w.WriteHeader(409)
		return
	}
	if err != nil {
		w.WriteHeader(500)
		return
	}
	json.NewEncoder(w).Encode(raw)
}

// The worker releases the DB lock during SSH and discards results from expired sessions.
func (a *api) monitorLoop() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for range t.C {
		a.monitorOnce()
	}
}
func (a *api) monitorOnce() {
	a.operations.Lock()
	defer a.operations.Unlock()
	a.mu.Lock()
	s := a.store
	if s == nil || !time.Now().Before(a.expires) {
		a.mu.Unlock()
		return
	}
	m, secret, err := s.NextMonitor()
	if err == nil {
		a.scanning = m.ID
	}
	expiry := a.expires
	session := a.session
	a.mu.Unlock()
	defer clear(secret)
	if err != nil || m.ID == 0 {
		return
	}
	ctx, cancel := context.WithDeadline(session, minTime(expiry, time.Now().Add(4*time.Minute)))
	defer cancel()
	items, status, issues := collect(ctx, m, secret)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.scanning = 0
	if a.store == s && time.Now().Before(expiry) {
		if err := s.FinishScan(m, items, status, issues); err != nil {
			_ = s.FinishScan(m, nil, "error", []db.ScanIssue{{Reason: "save"}})
		}
	}
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func collect(ctx context.Context, m db.Monitor, secret []byte) ([]inventory.Site, string, []db.ScanIssue) {
	command, cleanup, err := openSSH(ctx, m, secret)
	if err != nil {
		return nil, "error", []db.ScanIssue{{Reason: "connection"}}
	}
	defer cleanup()
	run := func(cmd string) ([]byte, error) { return command.read(ctx, cmd, 25*time.Second) }
	if _, err := run("true"); err != nil {
		return nil, "error", []db.ScanIssue{{Reason: "ssh"}}
	}
	return scanRoots(run, m)
}

type remoteCommand func(context.Context, string) *exec.Cmd

func openSSH(ctx context.Context, m db.Monitor, secret []byte) (remoteCommand, func(), error) {
	bad := errors.New("ssh profile unavailable")
	if len(secret) == 0 {
		return nil, nil, bad
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", m.Address)
	if err != nil || len(ips) == 0 {
		return nil, nil, bad
	}
	ip := ips[0].Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.String() == "168.63.129.16" {
		return nil, nil, bad
	}
	dir, err := os.MkdirTemp("", "monitor-")
	if err != nil {
		return nil, nil, bad
	}
	cleanup := func() { os.RemoveAll(dir) }
	key, known := filepath.Join(dir, "identity"), filepath.Join(dir, "known")
	if os.WriteFile(key, secret, 0600) != nil || os.WriteFile(known, []byte("fleet-target "+m.HostKey+"\n"), 0600) != nil {
		cleanup()
		return nil, nil, bad
	}
	return func(sub context.Context, command string) *exec.Cmd {
		return exec.CommandContext(sub, "ssh", "-F", "/dev/null", "-T", "-o", "StrictHostKeyChecking=yes", "-o", "HostKeyAlias=fleet-target", "-o", "UserKnownHostsFile="+known, "-o", "GlobalKnownHostsFile=/dev/null", "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none", "-o", "ForwardAgent=no", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", "-i", key, "-p", strconv.Itoa(m.Port), "-l", m.Login, ip.String(), command)
	}, cleanup, nil
}
func (c remoteCommand) read(ctx context.Context, command string, timeout time.Duration) ([]byte, error) {
	sub, stop := context.WithTimeout(ctx, timeout)
	defer stop()
	proc := c(sub, command)
	stdout, e := proc.StdoutPipe()
	if e != nil {
		return nil, e
	}
	if e = proc.Start(); e != nil {
		return nil, e
	}
	b, e := io.ReadAll(io.LimitReader(stdout, 2<<20))
	if len(b) >= 2<<20 {
		stop()
		e = fmt.Errorf("response limit")
	}
	wait := proc.Wait()
	return b, errors.Join(e, wait)
}
func scanRoots(run inventory.Run, m db.Monitor) ([]inventory.Site, string, []db.ScanIssue) {
	var items []inventory.Site
	var issues []db.ScanIssue
	note := func(path, reason string) {
		if len(issues) < 12 {
			issues = append(issues, db.ScanIssue{Path: path, Reason: reason})
		} else if len(issues) == 12 {
			issues = append(issues, db.ScanIssue{Reason: "more"})
		}
	}
	seen := map[string]bool{}
	status := "ok"
	for _, root := range m.Roots {
		sites, e := inventory.Find(run, root)
		if e != nil {
			reason := "find"
			var exit *exec.ExitError
			if errors.As(e, &exit) {
				switch exit.ExitCode() {
				case 41:
					reason = "cd"
				case 42:
					reason = "physical"
				case 255:
					reason = "ssh"
				}
			}
			note(root, reason)
			status = "partial"
		}
		for _, s := range sites {
			if seen[s.Path] {
				continue
			}
			if len(items) >= 250 {
				note(root, "limit")
				return items, "partial", issues
			}
			seen[s.Path] = true
			if m.Metadata && s.Layout != "unknown" {
				if e := inventory.Read(run, &s, m.Argv); e != nil {
					// Never persist remote stderr, output or arbitrary error text.
					reason := e.Error()
					if !scanReason.MatchString(reason) {
						reason = "metadata"
					}
					note(s.Path, reason)
					status = "partial"
				}
			}
			items = append(items, s)
		}
	}
	return items, status, issues
}

var scanReason = regexp.MustCompile("^(profile required|bad launcher|wp_missing|php_missing|version unavailable|(wp|json)_(home|siteurl|blogname|admin_email|admins))$")
