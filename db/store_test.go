package db

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptedDatabase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fleet.db")
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file, key); err == nil {
		t.Fatal("missing DB opened")
	}
	s, err := Init(file, key)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.exec("INSERT INTO clients VALUES(1,'private-demo-label')"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	data, err := os.ReadFile(file)
	if err != nil || len(data) == 0 || bytes.Contains(data, []byte("private-demo-label")) || bytes.HasPrefix(data, []byte("SQLite format 3")) {
		t.Fatal("unexpected file contents")
	}
	if _, err = Init(file, key); err == nil {
		t.Fatal("overwritten database")
	}
	if _, err = Open(file, nil); err == nil {
		t.Fatal("missing key accepted")
	}
	if _, err = Open(file, make([]byte, 32)); err == nil {
		t.Fatal("wrong key accepted")
	}
	s, err = Open(file, key)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.expect("SELECT label FROM clients", "private-demo-label"); err != nil {
		t.Fatal(err)
	}
	if err = s.expect("PRAGMA user_version", "16"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.SiteCount(); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}
