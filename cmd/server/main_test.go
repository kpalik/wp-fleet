package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
	"wp-fleet/db"
)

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
	token := challenge()
	call("POST", "unlock", token, make([]byte, 32), 403)
	call("POST", "unlock", token, key, 403)
	call("POST", "unlock", challenge(), key[:31], 400)
	call("POST", "unlock", challenge(), key, 204)
	call("GET", "summary", "", nil, 200)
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
