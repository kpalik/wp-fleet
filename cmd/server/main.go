package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"wp-fleet/db"
	"wp-fleet/internal/backup"
	"wp-fleet/internal/catalog"
	"wp-fleet/internal/maintenance"
)

const database = "/data/fleet.db"

type api struct {
	operations    sync.Mutex
	scanning      int64
	releases      maintenance.Releases
	feedAt        int64
	feedVersion   int
	feedCancel    context.CancelFunc
	feedTransport http.RoundTripper
	session       context.Context
	cancel        context.CancelFunc
	mu            sync.Mutex
	path          string
	pin           [32]byte
	store         *db.Store
	challenge     string
	deadline      time.Time
	expires       time.Time
	timer         *time.Timer
	ttl           time.Duration
}

func (a *api) lock() {
	a.cancelFeed()
	a.releases = nil
	a.feedAt = 0
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	if a.store != nil {
		a.store.Close()
		a.store = nil
	}
	a.challenge = ""
	a.expires = time.Time{}
}

func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 || sha256.Sum256(r.TLS.PeerCertificates[0].Raw) != a.pin {
		w.WriteHeader(403)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.store != nil && !time.Now().Before(a.expires) {
		a.lock()
	}
	out := json.NewEncoder(w)
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/history-page", "GET /v1/backups", "PUT /v1/wordfence/schedule", "POST /v1/wordfence/sync", "GET /v1/history", "POST /v1/manual", "GET /v1/queue", "GET /v1/execution", "GET /v1/wordfence", "PUT /v1/wordfence", "DELETE /v1/wordfence":
		a.engineAPI(w, r)
	case "PUT /v1/hosts", "POST /v1/scan", "GET /v1/hosts", "POST /v1/hosts", "GET /v1/details":
		a.monitors(w, r)
	case "POST /v1/keys":
		a.keys(w, r)
	case "GET /v1/hosting":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		h, err := catalog.Lookup(r.URL.Query().Get("hostname"))
		if err != nil {
			w.WriteHeader(400)
			return
		}
		out.Encode(h)
	case "GET /v1/profiles":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		out.Encode(catalog.Profiles())
	case "GET /v1/sites":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		rows, err := a.store.Sites()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		out.Encode(siteVersions(rows, a.releases))
	case "PUT /v1/automation":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		var req struct {
			SiteID  int64  `json:"site_id"`
			Version int64  `json:"version"`
			Backup  *bool  `json:"backup"`
			Update  *bool  `json:"update"`
			Profile string `json:"profile"`
			Hours   int    `json:"backup_hours"`
			db.Execution
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || !validSelection(req.Execution) || req.SiteID < 1 || req.Version < 1 || req.Backup == nil || req.Update == nil {
			w.WriteHeader(400)
			return
		}
		if (*req.Backup || *req.Update) && !validExecution(req.Execution, *req.Update) {
			w.WriteHeader(400)
			return
		}
		err := a.store.Enable(req.SiteID, req.Version, *req.Backup, *req.Update, req.Profile, req.Hours, req.Execution)
		if errors.Is(err, db.ErrPolicy) {
			w.WriteHeader(409)
			return
		}
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	case "GET /v1/storage":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		v := backup.Volume{Dir: "/backups", ID: os.Getenv("FLEET_STORAGE_ID")}
		free, err := v.Free()
		if err != nil {
			w.WriteHeader(503)
			return
		}
		out.Encode(map[string]uint64{"available_bytes": free})
	case "GET /v1/session":
		out.Encode(map[string]any{"locked": a.store == nil, "expires": a.expires})
	case "POST /v1/challenge":
		if a.store != nil {
			w.WriteHeader(409)
			return
		}
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			w.WriteHeader(500)
			return
		}
		a.challenge = hex.EncodeToString(b[:])
		a.deadline = time.Now().Add(time.Minute)
		out.Encode(map[string]string{"challenge": a.challenge})
	case "POST /v1/unlock":
		if a.store != nil {
			w.WriteHeader(409)
			return
		}
		token := a.challenge
		a.challenge = ""
		if token == "" || r.Header.Get("X-Challenge") != token || !time.Now().Before(a.deadline) {
			w.WriteHeader(403)
			return
		}
		key := make([]byte, 33)
		defer clear(key)
		n, err := io.ReadFull(r.Body, key)
		if n != 32 || err != io.ErrUnexpectedEOF || !time.Now().Before(a.deadline) {
			w.WriteHeader(400)
			return
		}
		s, err := db.Open(a.path, key[:32])
		if err != nil {
			w.WriteHeader(403)
			return
		}
		if s.Recover() != nil {
			s.Close()
			w.WriteHeader(500)
			return
		}
		a.releases, a.feedAt, err = s.LoadIndex()
		if err != nil {
			s.Close()
			w.WriteHeader(500)
			return
		}
		a.store = s
		a.session, a.cancel = context.WithCancel(context.Background())
		a.expires = time.Now().Add(a.ttl)
		a.timer = time.AfterFunc(a.ttl, func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.store == s {
				a.lock()
			}
		})
		w.WriteHeader(204)
	case "POST /v1/lock-idle":
		// Workers take operations before mu. Never wait here while holding mu.
		if a.feedCancel != nil || !a.operations.TryLock() {
			w.WriteHeader(409)
			return
		}
		defer a.operations.Unlock()
		a.lock()
		w.WriteHeader(204)
	case "POST /v1/lock":
		a.lock()
		w.WriteHeader(204)
	case "GET /v1/summary":
		if a.store == nil {
			w.WriteHeader(423)
			return
		}
		n, err := a.store.SiteCount()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		out.Encode(map[string]int{"sites": n})
	default:
		w.WriteHeader(404)
	}
}

func config(dir string) (*tls.Config, [32]byte, error) {
	var empty [32]byte
	ca, err := os.ReadFile(dir + "/ca.crt")
	if err != nil {
		return nil, empty, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, empty, errors.New("invalid CA")
	}
	data, err := os.ReadFile(dir + "/device.crt")
	if err != nil {
		return nil, empty, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, empty, errors.New("invalid device certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, empty, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, SessionTicketsDisabled: true}, sha256.Sum256(cert.Raw), nil
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "init" {
		key, err := io.ReadAll(io.LimitReader(os.Stdin, 33))
		defer clear(key)
		if err != nil || len(key) != 32 {
			return errors.New("expected exactly 32 raw bytes on stdin")
		}
		s, err := db.Init(database, key)
		if err != nil {
			return err
		}
		s.Close()
		fmt.Println("initialized")
		return nil
	}
	if len(os.Args) != 1 {
		return errors.New("usage: wp-fleet [init]")
	}
	cfg, pin, err := config("/tls")
	if err != nil {
		return err
	}
	hours := 8
	if raw := os.Getenv("FLEET_SESSION_HOURS"); raw != "" {
		hours, err = strconv.Atoi(raw)
		if err != nil || hours < 1 || hours > 720 {
			return errors.New("invalid FLEET_SESSION_HOURS (1..720)")
		}
	}
	handler := &api{path: database, pin: pin, ttl: time.Duration(hours) * time.Hour}
	srv := http.Server{Addr: ":8443", TLSConfig: cfg, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go handler.monitorLoop()
	go handler.engineLoop()
	go handler.feedLoop()
	return srv.ListenAndServeTLS("/tls/server.crt", "/tls/server.key")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
