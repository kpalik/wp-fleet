package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"wp-fleet/db"
	"wp-fleet/internal/backup"
	"wp-fleet/internal/catalog"
	"wp-fleet/internal/inventory"
	"wp-fleet/internal/maintenance"
)

func checkHTTPS(ctx context.Context, address, marker string) error {
	bad := errors.New("health_failed")
	if !strings.HasPrefix(address, "https://") || marker == "" {
		return bad
	}
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, p, e := net.SplitHostPort(addr)
		if e != nil || p != "443" {
			return nil, bad
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
		if e != nil || len(ips) == 0 {
			return nil, bad
		}
		ip := ips[0].Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.String() == "168.63.129.16" {
			return nil, bad
		}
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), p))
	}}
	client := http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return bad
	}
	r.Header.Set("Cache-Control", "no-cache")
	resp, e := client.Do(r)
	if e != nil {
		return bad
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if e != nil || resp.StatusCode != 200 || !bytes.Contains(b, []byte(marker)) {
		return bad
	}
	return nil
}
func shArg(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\\''") + "'" }
func (j *job) cd() string {
	return "cd " + shArg(j.w.Path) + " && test \"$(pwd -P)\" = " + shArg(j.w.Path) + " && "
}
func (j *job) wp() string {
	launch := shArg(j.w.WP)
	if j.w.Launcher == "php" {
		launch = shArg(j.w.PHP) + " " + launch
	}
	core := j.w.Path
	if j.w.Layout == "bedrock" {
		core += "/web/wp"
	}
	return j.cd() + launch + " --path=" + shArg(core) + " --no-color --skip-plugins --skip-themes "
}

// Start each SSH stream on its first read; propagate a non-zero exit even after valid tar data.
type input struct {
	ctx  context.Context
	cmd  *exec.Cmd
	r    *io.PipeReader
	done chan struct{}
}

func (i *input) Read(p []byte) (int, error) {
	if i.r == nil {
		r, w := io.Pipe()
		i.r = r
		i.done = make(chan struct{})
		i.cmd.Stdout = w
		go func() { defer close(i.done); _ = w.CloseWithError(i.cmd.Run()) }()
	}
	return i.r.Read(p)
}
func (i *input) close() {
	if i.r != nil {
		i.r.Close()
		<-i.done
	}
}
func (j *job) save() (int64, error) {
	w := j.w
	profile, ok := catalog.Resolve(w.Profile, w.Layout)
	if !ok {
		return 0, db.ErrPolicy
	}
	scope := "selected_db"
	if profile.Name == "full" {
		scope = "full"
	}
	tar := j.cd() + "tar cf - --"
	for _, p := range profile.Paths {
		tar += " " + shArg(p)
	}
	pack := backup.Archive
	if profile.Name == "uploads" || profile.Name == "bedrock" {
		scope = "uploads_db"
		pack = backup.ArchiveUploads
		p := w.Path + "/" + profile.Paths[0]
		tar = j.cd() + "cd " + shArg(p) + " && test \"$(pwd -P)\" = " + shArg(p) + " && tar cf - ."
	}
	if e := j.event("backup", "start", scope); e != nil {
		return 0, e
	}
	var paths string
	for _, p := range profile.Paths {
		paths += " " + shArg(p)
	}
	probe := "set -e; " + j.cd() + "df -Pk . | awk 'END{print $4}'; du -sk" + paths + " | awk '{n+=$1} END{printf \"%.0f\\n\",n}'; " + j.wp() + "db query 'SELECT COALESCE(SUM(data_length+index_length),0) FROM information_schema.tables WHERE table_schema=DATABASE()' --skip-column-names"
	raw, e := j.remote.read(j.ctx, probe, 2*time.Minute)
	nums := strings.Fields(string(raw))
	if e != nil || len(nums) != 3 {
		return 0, errors.New("probe")
	}
	var sizes [3]uint64
	for n, f := range nums {
		v, err := strconv.ParseUint(f, 10, 50)
		if err != nil {
			return 0, err
		}
		sizes[n] = v
	}
	free, e := j.volume.Free()
	if e != nil {
		return 0, e
	}
	c := backup.Capacity{SourceFree: sizes[0] * 1024, SourceReserve: 64 << 20, DestinationFree: free, DestinationReserve: j.volume.Reserve, Estimate: sizes[1]*1152 + 3*sizes[2] + (32 << 20)}
	if e = c.Check(); e != nil {
		return 0, e
	}
	ctx, cancel := context.WithCancel(j.ctx)
	defer cancel()
	sql := &input{cmd: j.remote(ctx, j.wp()+"db export - --skip-comments --order-by-primary --single-transaction --quick --quiet")}
	tree := &input{cmd: j.remote(ctx, tar)}
	obj, e := j.volume.SaveSite(w.Home, w.Site, w.ID, c.Estimate, func(wr io.Writer) error {
		enc := exec.CommandContext(ctx, "age", "-r", w.Recipient)
		enc.Stdout = wr
		pipe, err := enc.StdinPipe()
		if err != nil {
			return err
		}
		if err = enc.Start(); err != nil {
			return err
		}
		err = pack(pipe, sql, tree)
		if err != nil {
			cancel()
		}
		return errors.Join(err, pipe.Close(), enc.Wait())
	})
	cancel()
	sql.close()
	tree.close()
	if e != nil {
		return 0, e
	}
	var id int64
	e = j.guard(func(s *db.Store) error { var err error; id, err = s.Backup(w, obj, scope, profile.Paths); return err })
	return id, e
}

type update struct {
	Name, Old, Target, Command, Version string
	Security                            bool
}

func newer(a, b string) bool {
	if !maintenance.Version.MatchString(a) || !maintenance.Version.MatchString(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(x), len(y)); i++ {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}
func (j *job) plan() (changes []update, err error) {
	j.a.mu.Lock()
	idx := j.a.releases
	j.a.mu.Unlock()
	manual := j.w.Actor == "operator"
	night := j.w.Night && time.Now().UTC().Hour() < 5
	if len(idx) == 0 && !night && !manual {
		return nil, errors.New("feed_unavailable")
	}
	approved := map[string]bool{}
	for _, name := range j.w.Approved {
		approved[name] = true
	}
	wp := j.wp()
	add := func(u update) {
		if !approved[u.Name] || !newer(u.Target, u.Old) {
			return
		}
		_, security := idx[u.Name+"@"+u.Target]
		u.Security = !manual && security
		if u.Security || night || manual {
			changes = append(changes, u)
		}
	}
	for _, kind := range []string{"plugin", "theme"} {
		need := false
		for name := range approved {
			if strings.HasPrefix(name, kind+":") {
				need = true
			}
		}
		if !need {
			continue
		}
		b, e := j.remote.read(j.ctx, wp+kind+" list --fields=name,version,update_version --format=json", 90*time.Second)
		var rows []struct {
			Name, Version string
			Target        string `json:"update_version"`
		}
		if e != nil || json.Unmarshal(b, &rows) != nil {
			return nil, errors.New("inventory")
		}
		for _, row := range rows {
			name := kind + ":" + row.Name
			if !maintenance.Component.MatchString(name) {
				continue
			}
			add(update{Name: name, Old: row.Version, Target: row.Target, Command: kind + " update " + row.Name + " --version=" + row.Target, Version: kind + " get " + row.Name + " --field=version"})
		}
	}
	if approved["core"] {
		current, e := j.remote.read(j.ctx, wp+"core version", 30*time.Second)
		if e != nil {
			return nil, e
		}
		old := strings.TrimSpace(string(current))
		b, e := j.remote.read(j.ctx, wp+"core check-update --minor --format=json", 90*time.Second)
		var rows []struct{ Version string }
		if e != nil || json.Unmarshal(b, &rows) != nil {
			return nil, errors.New("core_check")
		}
		for _, row := range rows {
			if maintenance.Version.MatchString(old) && maintenance.Version.MatchString(row.Version) && strings.Join(strings.Split(old, ".")[:2], ".") == strings.Join(strings.Split(row.Version, ".")[:2], ".") && newer(row.Version, old) {
				add(update{Name: "core", Old: old, Target: row.Version, Command: "core update --version=" + row.Version, Version: "core version"})
				break
			}
		}
	}
	return changes, nil
}
func (j *job) refreshInventory() error {
	raw, e := j.remote.read(j.ctx, j.wp()+inventory.RefreshCommand(), 180*time.Second)
	if e != nil {
		return e
	}
	return j.guard(func(s *db.Store) error { return s.RecordInventory(j.w, raw) })
}
func (j *job) execute() (string, string) {
	if j.w.Action == "inventory" {
		if j.refreshInventory() != nil {
			return "failed", "inventory_failed"
		}
		return "ok", "inventory_refreshed"
	}
	if j.w.Action == "backup" {
		if _, e := j.save(); e != nil {
			return "failed", "backup_failed"
		}
		return "ok", "verified"
	}
	if j.w.Layout != "classic" || !validExecution(j.w.Execution, true) {
		return "blocked", "policy"
	}
	list, err := j.plan()
	if err != nil {
		return "blocked", "check_failed"
	}
	if len(list) == 0 {
		return "ok", "no_approved_changes"
	}
	check := func() error { return j.health(j.ctx, j.w.Health, j.w.Marker) }
	if check() != nil {
		return "blocked", "precheck_failed"
	}
	b, err := j.save()
	if err != nil {
		return "failed", "backup_failed"
	}
	for _, u := range list {
		v, e := j.remote.read(j.ctx, j.wp()+u.Version, 30*time.Second)
		if e != nil || strings.TrimSpace(string(v)) != u.Old {
			return "blocked", "version_drift"
		}
		e = j.guard(func(s *db.Store) error {
			if u.Security {
				if _, ok := j.a.releases[u.Name+"@"+u.Target]; !ok {
					return db.ErrPolicy
				}
			}
			return s.Change(j.w, b, u.Name, u.Old, u.Target)
		})
		if e != nil {
			return "blocked", "policy_changed"
		}
		j.touched = true
		j.uncertain = true
		if _, e = j.remote.read(j.ctx, j.wp()+u.Command, 10*time.Minute); e != nil {
			return "failed", "verify_remote_state"
		}
		if u.Name == "core" {
			if _, e = j.remote.read(j.ctx, j.wp()+"core update-db", 5*time.Minute); e != nil {
				return "failed", "db_update"
			}
		}
		v, e = j.remote.read(j.ctx, j.wp()+u.Version, 30*time.Second)
		if e != nil || strings.TrimSpace(string(v)) != u.Target || check() != nil {
			return "failed", "postcheck_failed"
		}
		if e = j.guard(func(s *db.Store) error { return s.Applied(j.w, u.Name) }); e != nil {
			return "failed", "audit_failed"
		}
		j.uncertain = false
	}
	for _, name := range j.w.Approved {
		if name != "translations" {
			continue
		}
		for _, part := range []string{"core", "plugin", "theme"} {
			command := "language " + part + " update"
			if part != "core" {
				command += " --all"
			}
			if j.event("translations", "start", part) != nil {
				return "blocked", "policy_changed"
			}
			j.uncertain = true
			if _, e := j.remote.read(j.ctx, j.wp()+command, 3*time.Minute); e != nil || check() != nil {
				return "failed", "language_check"
			}
			j.uncertain = false
		}
		break
	}
	return "ok", fmt.Sprintf("updated_%d", len(list))
}
