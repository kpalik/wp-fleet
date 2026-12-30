package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"os"
	"wp-fleet/db"
	"wp-fleet/internal/backup"
	"wp-fleet/internal/maintenance"
)

var requestRE = regexp.MustCompile("^[0-9a-f-]{36}$")
var recipientRE = regexp.MustCompile("^age1[0-9a-z]{58}$")

func validSelection(x db.Execution) bool {
	list := x.Approved
	switch x.Selection {
	case "", "include":
		if len(x.Excluded) != 0 {
			return false
		}
	case "exclude":
		if x.Excluded == nil || len(x.Approved) != 0 {
			return false
		}
		list = x.Excluded
	default:
		return false
	}
	if len(list) > 100 {
		return false
	}
	for _, n := range list {
		if n != "core" && n != "translations" && !maintenance.Component.MatchString(n) {
			return false
		}
	}
	return true
}

func validExecution(x db.Execution, update bool) bool {
	if !validSelection(x) {
		return false
	}
	if !recipientRE.MatchString(x.Recipient) {
		return false
	}
	if !update {
		return true
	}
	u, e := url.Parse(x.Health)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" || strings.TrimSpace(x.Marker) == "" || (x.Selection != "exclude" && len(x.Approved) == 0) {
		return false
	}
	return true
}
func (a *api) engineAPI(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		w.WriteHeader(423)
		return
	}
	var raw json.RawMessage
	var err error
	switch r.URL.Path {
	case "/v1/backups":
		before, e1 := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		site, e2 := strconv.ParseInt(r.URL.Query().Get("site"), 10, 64)
		if e1 != nil || e2 != nil || before < 0 || site < 0 {
			w.WriteHeader(400)
			return
		}
		rows, e := a.store.Archives(before, site)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"folder": os.Getenv("FLEET_BACKUP_DIR"), "rows": rows})
		return
	case "/v1/history-page":
		q := r.URL.Query()
		f := db.HistoryFilter{Kind: q.Get("kind"), Step: q.Get("step")}
		for name, p := range map[string]*int64{"before": &f.Before, "from": &f.From, "until": &f.Until, "host": &f.Host, "site": &f.Site} {
			if q.Get(name) == "" {
				continue
			}
			n, e := strconv.ParseInt(q.Get(name), 10, 64)
			if e != nil || n < 0 {
				w.WriteHeader(400)
				return
			}
			*p = n
		}
		if (f.Until > 0 && f.From >= f.Until) || len(f.Kind) > 40 || len(f.Step) > 40 {
			w.WriteHeader(400)
			return
		}
		page, e := a.store.FilterHistory(f)
		if e != nil {
			w.WriteHeader(500)
			return
		}
		json.NewEncoder(w).Encode(page)
		return
	case "/v1/history":
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		raw, err = a.store.History(before)
	case "/v1/manual":
		var m db.ManualRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&m) != nil || decoder.Decode(new(any)) != io.EOF || (m.Action != "inventory" && !validExecution(m.Execution, m.Action == "update")) || !requestRE.MatchString(m.Request) || len(m.Approved) > 100 || (m.Action != "backup" && m.Action != "update" && m.Action != "inventory") {
			w.WriteHeader(400)
			return
		}
		if m.Action == "inventory" {
			m.Execution = db.Execution{}
			m.Profile = "auto"
		}
		id, e := a.store.Manual(m)
		if errors.Is(e, db.ErrPolicy) {
			w.WriteHeader(409)
			json.NewEncoder(w).Encode(map[string]string{"reason": a.store.ManualConflict(m)})
			return
		}
		if e != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(202)
		json.NewEncoder(w).Encode(map[string]int64{"id": id})
		return
	case "/v1/queue":
		raw, err = a.store.Queue()
	case "/v1/execution":
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		raw, err = a.store.Execution(id)
	case "/v1/wordfence/schedule":
		var req struct {
			Minutes *int `json:"minutes"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Minutes == nil || *req.Minutes < 0 || *req.Minutes > 525600 {
			w.WriteHeader(400)
			return
		}
		err = a.store.ScheduleFeed(*req.Minutes)
		if errors.Is(err, db.ErrPolicy) {
			w.WriteHeader(409)
			return
		}
		if err == nil {
			w.WriteHeader(204)
			return
		}
	case "/v1/wordfence/sync":
		started, e := a.beginFeed(time.Now().Unix(), false)
		if e != nil {
			w.WriteHeader(500)
		} else if !started {
			w.WriteHeader(409)
		} else {
			w.WriteHeader(202)
		}
		return
	case "/v1/wordfence":
		if r.Method == "GET" {
			v, e := a.store.FeedStatus()
			var status map[string]any
			if e != nil || json.Unmarshal([]byte(v), &status) != nil {
				w.WriteHeader(500)
				return
			}
			status["manual_only"] = status["interval_minutes"] == float64(0)
			status["running"] = a.feedCancel != nil
			status["index_at"] = a.feedAt
			status["index_count"] = len(a.releases)
			json.NewEncoder(w).Encode(status)
			return
		} else {
			var body []byte
			if r.Method == "PUT" {
				body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
				defer clear(body)
				if err != nil || len(body) < 8 {
					w.WriteHeader(400)
					return
				}
				for _, b := range body {
					if b < 33 || b > 126 {
						w.WriteHeader(400)
						return
					}
				}
			}
			if err = a.store.SetFeed(body); err == nil {
				a.cancelFeed()
				if r.Method == "DELETE" {
					a.releases = nil
					a.feedAt = 0
				}
				w.WriteHeader(204)
				return
			}
		}
	}
	if err != nil {
		w.WriteHeader(500)
		return
	}
	json.NewEncoder(w).Encode(raw)
}
func (a *api) cancelFeed() {
	a.feedVersion++
	if a.feedCancel != nil {
		a.feedCancel()
		a.feedCancel = nil
	}
}

func (a *api) feedLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		a.feedOnce(time.Now().Unix())
	}
}
func (a *api) feedOnce(now int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil && time.Now().Before(a.expires) {
		_, _ = a.beginFeed(now, true)
	}
}

// The timer and manual button share the session lock, quota and running request.
func (a *api) beginFeed(now int64, auto bool) (bool, error) {
	if a.feedCancel != nil {
		return false, nil
	}
	key, err := a.store.BeginFeed(now, auto)
	if err != nil || len(key) == 0 {
		return false, err
	}
	ctx, cancel := context.WithCancel(a.session)
	a.feedCancel = cancel
	go a.syncFeed(ctx, a.store, a.feedVersion, key, a.feedTransport)
	return true, nil
}
func (a *api) syncFeed(ctx context.Context, s *db.Store, rev int, key []byte, transport http.RoundTripper) {
	defer clear(key)
	fixes, err := maintenance.Fetch(ctx, key, transport)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != s || rev != a.feedVersion {
		return
	}
	a.cancelFeed()
	if err != nil {
		var retry int64
		var limit *maintenance.RateLimit
		if errors.As(err, &limit) {
			retry = limit.RetryAt
		}
		_ = s.FeedFailure(err.Error(), retry)
		return
	}
	at := time.Now().Unix()
	if s.SaveIndex(fixes, at) != nil {
		_ = s.FeedFailure("storage", 0)
		return
	}
	a.releases = fixes
	a.feedAt = at
}
func (a *api) engineLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		a.workOnce(openSSH, checkHTTPS, backup.Volume{Dir: "/backups", ID: os.Getenv("FLEET_STORAGE_ID"), Reserve: 256 << 20})
	}
}

type connection func(context.Context, db.Monitor, []byte) (remoteCommand, func(), error)
type checkFunc func(context.Context, string, string) error
type job struct {
	log       string
	a         *api
	s         *db.Store
	w         db.Work
	ctx       context.Context
	remote    remoteCommand
	health    checkFunc
	volume    backup.Volume
	uncertain bool
	touched   bool
}

func (j *job) guard(f func(*db.Store) error) error {
	j.a.mu.Lock()
	defer j.a.mu.Unlock()
	if j.ctx.Err() != nil || j.a.store != j.s || !time.Now().Before(j.a.expires) || !j.s.StillAllowed(j.w) {
		return errors.New("policy_changed")
	}
	return f(j.s)
}
func (j *job) event(step, outcome, code string) error {
	return j.guard(func(s *db.Store) error { return s.Event(j.w, step, outcome, code) })
}
func (a *api) workOnce(connect connection, health checkFunc, volume backup.Volume) {
	a.operations.Lock()
	defer a.operations.Unlock()
	a.mu.Lock()
	s := a.store
	if s == nil || time.Until(a.expires) < time.Minute || s.Enqueue() != nil {
		a.mu.Unlock()
		return
	}
	w, key, err := s.Claim()
	defer clear(key)
	if err != nil || w.ID == 0 {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithDeadline(a.session, minTime(a.expires, time.Now().Add(115*time.Minute)))
	defer cancel()
	a.mu.Unlock()
	j := job{a: a, s: s, w: w, ctx: ctx, volume: volume, health: health}
	status, code := "failed", "ssh_error"
	j.note("SSH · przygotowanie połączenia")
	if j.event("connect", "start", "ssh") == nil {
		command, cleanup, e := connect(ctx, w.Host, key)
		if e == nil {
			defer cleanup()
			j.remote = command
			j.note("SSH · przygotowano klucz i adres hosta")
			status, code = j.execute()
			if w.Action == "update" && (j.touched || code == "no_approved_changes" && w.Actor == "operator") {
				if j.refreshInventory() != nil {
					_ = j.guard(func(s *db.Store) error { return s.StaleInventory(w) })
					_ = j.event("inventory", "failed", "refresh_failed")
					if status == "ok" {
						code += "_refresh_failed"
					}
				} else {
					_ = j.event("inventory", "ok", "inventory_refreshed")
				}
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s != a.store {
		return
	}
	if j.uncertain {
		status = "unknown"
	}
	j.note("Wynik · " + status + " · " + code)
	_ = s.FinishLogged(w, status, code, j.log)
}
