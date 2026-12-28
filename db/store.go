// Package db owns a single SQLCipher handle. Callers serialize all access.
package db

/*
#cgo pkg-config: sqlcipher
#define SQLITE_HAS_CODEC 1
#include <stdlib.h>
#include <sqlcipher/sqlite3.h>
*/
import "C"

import (
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unsafe"
)

//go:embed migrations/*.sql
var schema embed.FS

type Store struct{ handle *C.sqlite3 }

func (s *Store) Close() {
	if s.handle != nil {
		C.sqlite3_close_v2(s.handle)
		s.handle = nil
	}
}

func (s *Store) exec(sql string) error {
	c := C.CString(sql)
	defer C.free(unsafe.Pointer(c))
	if rc := C.sqlite3_exec(s.handle, c, nil, nil, nil); rc != C.SQLITE_OK {
		return fmt.Errorf("sqlcipher error %d", int(rc))
	}
	return nil
}

// scalar expects exactly one non-null value, or no rows for an empty check.
func (s *Store) scalar(sql string) (string, error) {
	c := C.CString(sql)
	defer C.free(unsafe.Pointer(c))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.handle, c, -1, &stmt, nil) != C.SQLITE_OK {
		return "", errors.New("prepare failed")
	}
	defer C.sqlite3_finalize(stmt)
	switch C.sqlite3_step(stmt) {
	case C.SQLITE_DONE:
		return "", nil
	case C.SQLITE_ROW:
		p := C.sqlite3_column_text(stmt, 0)
		if p != nil {
			value := C.GoString((*C.char)(unsafe.Pointer(p)))
			if C.sqlite3_step(stmt) == C.SQLITE_DONE {
				return value, nil
			}
		}
	}
	return "", errors.New("unexpected query result")
}

func (s *Store) expect(sql, want string) error {
	got, err := s.scalar(sql)
	if err != nil || got != want {
		return errors.New("database check failed: " + sql)
	}
	return nil
}

// Open never creates a missing database. Init requires an explicit empty path.
func Open(path string, key []byte) (*Store, error) { return connect(path, key, false) }
func Init(path string, key []byte) (*Store, error) { return connect(path, key, true) }

func connect(path string, key []byte, init bool) (*Store, error) {
	if len(key) != 32 || path == "" || strings.ContainsRune(path, 0) {
		return nil, errors.New("invalid parameters")
	}
	if init {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (!init && info.Size() == 0) {
		return nil, errors.New("expected regular database file")
	}
	s := new(Store)
	success := false
	defer func() {
		if !success {
			s.Close()
		}
	}()
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	if C.sqlite3_open_v2(p, &s.handle, C.SQLITE_OPEN_READWRITE|C.SQLITE_OPEN_NOFOLLOW, nil) != C.SQLITE_OK {
		return nil, errors.New("open failed")
	}
	if C.sqlite3_key(s.handle, unsafe.Pointer(&key[0]), C.int(len(key))) != C.SQLITE_OK {
		return nil, errors.New("key rejected")
	}
	version, err := s.scalar("PRAGMA cipher_version")
	if err != nil || !strings.HasPrefix(version, "4.") || C.sqlite3_libversion_number() < 3038000 {
		return nil, errors.New("unsupported database engine")
	}
	if _, err = s.scalar("SELECT count(*) FROM sqlite_master"); err != nil {
		return nil, errors.New("unreadable database")
	}
	for _, pair := range [][2]string{{"foreign_keys", "1"}, {"recursive_triggers", "1"}, {"busy_timeout", "5000"}, {"synchronous", "2"}, {"temp_store", "2"}} {
		pragma := "PRAGMA " + pair[0]
		if err = s.exec(pragma + "=" + pair[1]); err != nil {
			return nil, err
		}
		if err = s.expect(pragma, pair[1]); err != nil {
			return nil, err
		}
	}
	if err = s.migrate(init); err != nil {
		return nil, err
	}
	for _, pair := range [][2]string{{"integrity_check", "ok"}, {"foreign_key_check", ""}, {"cipher_integrity_check", ""}} {
		if err = s.expect("PRAGMA "+pair[0], pair[1]); err != nil {
			return nil, err
		}
	}
	success = true
	return s, nil
}

func (s *Store) migrate(init bool) error {
	files, err := schema.ReadDir("migrations")
	if err != nil {
		return err
	}
	v, err := s.scalar("PRAGMA user_version")
	if err != nil {
		return err
	}
	current, err := strconv.Atoi(v)
	if err != nil || current < 0 || current > len(files) || (current == 0 && !init) {
		return errors.New("invalid schema version")
	}
	for i, f := range files {
		if !strings.HasPrefix(f.Name(), fmt.Sprintf("%03d_", i+1)) {
			return errors.New("migration gap")
		}
	}
	for i, f := range files {
		if i < current {
			continue
		}
		sql, err := schema.ReadFile("migrations/" + f.Name())
		if err != nil {
			return err
		}
		if err = s.exec(string(sql)); err != nil {
			_ = s.exec("ROLLBACK")
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if err = s.expect("PRAGMA user_version", strconv.Itoa(i+1)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SiteCount() (int, error) {
	n, err := s.scalar("SELECT count(*) FROM sites")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(n)
}
