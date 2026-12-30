package db

/*
#cgo pkg-config: sqlcipher
#include <stdlib.h>
#include <sqlcipher/sqlite3.h>
static int bind_secret(sqlite3_stmt *st, void *b, int n) {
 return sqlite3_bind_blob(st,1,b,n,SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"
	"wp-fleet/internal/maintenance"
)

func (s *Store) identityBytes(id int64) ([]byte, error) {
	return s.blob(fmt.Sprintf("SELECT private_key FROM ssh_identities i JOIN host_identity h ON h.identity_ref=i.ref WHERE h.host_id=%d", id))
}
func (s *Store) FeedKey() ([]byte, error) {
	return s.blob("SELECT token FROM wordfence")
}
func (s *Store) SetFeed(secret []byte) error {
	if len(secret) == 0 {
		return s.transaction(func() error { return s.exec("DELETE FROM wordfence; DELETE FROM wordfence_index") })
	}
	q := C.CString("INSERT INTO wordfence(id,token) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET token=excluded.token,checked_at=NULL,result='pending',releases=0,interval_minutes=0,next_check=0 WHERE token<>excluded.token")
	defer C.free(unsafe.Pointer(q))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.handle, q, -1, &stmt, nil) != C.SQLITE_OK {
		return ErrPolicy
	}
	defer C.sqlite3_finalize(stmt)
	if C.bind_secret(stmt, unsafe.Pointer(&secret[0]), C.int(len(secret))) != C.SQLITE_OK || C.sqlite3_step(stmt) != C.SQLITE_DONE {
		return ErrPolicy
	}
	return nil
}
func (s *Store) ScheduleFeed(minutes int) error {
	if minutes < 0 || minutes > 525600 {
		return ErrPolicy
	}
	return s.transaction(func() error {
		if s.expect("SELECT count(*) FROM wordfence", "1") != nil {
			return ErrPolicy
		}
		return s.exec(fmt.Sprintf(`UPDATE wordfence SET interval_minutes=%d,next_check=CASE WHEN %d=0 THEN 0 ELSE max(retry_at,unixepoch()+%d*60) END;
 INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'operator','feed_schedule','ok','minutes_%d')`, minutes, minutes, minutes, minutes))
	})
}

// Reserve the next slot before starting HTTP so a restart cannot replay missed jobs.
func (s *Store) BeginFeed(now int64, auto bool) ([]byte, error) {
	actor, condition := "operator", ""
	if auto {
		actor = "scheduler"
		condition = fmt.Sprintf(" AND interval_minutes>0 AND next_check<=%d", now)
	}
	ok, e := s.scalar(fmt.Sprintf("SELECT count(*) FROM wordfence WHERE retry_at<=%d", now) + condition)
	if e != nil || ok != "1" {
		return nil, e
	}
	key, e := s.FeedKey()
	if e != nil || len(key) == 0 {
		return nil, e
	}
	e = s.transaction(func() error {
		return s.exec(fmt.Sprintf(`UPDATE wordfence SET source='%s',next_check=CASE WHEN interval_minutes>0 THEN %d+interval_minutes*60 ELSE 0 END;
 INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'%s','wordfence','start','fetch')`, actor, now, actor))
	})
	if e != nil {
		clear(key)
		return nil, e
	}
	return key, nil
}

func (s *Store) FeedFailure(result string, retry int64) error {
	return s.transaction(func() error { return s.feedResult(result, 0, retry) })
}

func (s *Store) feedResult(result string, count int, retry int64) error {
	outcome := "failed"
	if result == "ok" {
		outcome = "ok"
	}
	return s.exec(fmt.Sprintf(`UPDATE wordfence SET checked_at=unixepoch(),result=%s,releases=%d,
 retry_at=CASE WHEN %s='http_429' THEN max(%d,unixepoch()+min(86400,3600*(1<<min(5,strikes)))) ELSE 0 END,
 strikes=CASE WHEN %s='http_429' THEN min(strikes+1,5) ELSE 0 END;
 UPDATE wordfence SET next_check=CASE WHEN interval_minutes>0 THEN max(retry_at,unixepoch()+interval_minutes*60) ELSE 0 END;
 INSERT INTO events(at,actor,step,outcome,code) SELECT unixepoch(),source,'wordfence','%s',result FROM wordfence`, lit(result), count, lit(result), retry, lit(result), outcome))
}
func (s *Store) SaveIndex(fixes maintenance.Releases, at int64) error {
	if len(fixes) == 0 {
		return ErrPolicy
	}
	data, err := json.Marshal(fixes)
	if err != nil {
		return err
	}
	return s.transaction(func() error {
		q := C.CString(fmt.Sprintf("INSERT OR REPLACE INTO wordfence_index(id,fetched_at,releases,data) VALUES(1,%d,%d,?)", at, len(fixes)))
		defer C.free(unsafe.Pointer(q))
		var stmt *C.sqlite3_stmt
		if C.sqlite3_prepare_v2(s.handle, q, -1, &stmt, nil) != C.SQLITE_OK {
			return ErrPolicy
		}
		defer C.sqlite3_finalize(stmt)
		if C.bind_secret(stmt, unsafe.Pointer(&data[0]), C.int(len(data))) != C.SQLITE_OK || C.sqlite3_step(stmt) != C.SQLITE_DONE {
			return ErrPolicy
		}
		return s.feedResult("ok", len(fixes), 0)
	})
}
func (s *Store) LoadIndex() (maintenance.Releases, int64, error) {
	raw, e := s.scalar("SELECT json_object('at',fetched_at,'count',releases,'fixes',json(CAST(data AS TEXT))) FROM wordfence_index")
	if e != nil || raw == "" {
		return nil, 0, e
	}
	var v struct {
		At    int64
		Count int
		Fixes maintenance.Releases
	}
	if json.Unmarshal([]byte(raw), &v) != nil || len(v.Fixes) != v.Count || v.At <= 0 {
		return nil, 0, ErrPolicy
	}
	return v.Fixes, v.At, nil
}
func (s *Store) FeedStatus() (string, error) {
	return s.scalar(`SELECT coalesce((SELECT json_object('result',result,'checked',checked_at,'count',releases,'interval_minutes',interval_minutes,'retry_at',retry_at,'next_check',next_check) FROM wordfence),'{"interval_minutes":0,"retry_at":0,"next_check":0}')`)
}
func (s *Store) blob(query string) ([]byte, error) {
	q := C.CString(query)
	defer C.free(unsafe.Pointer(q))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.handle, q, -1, &stmt, nil) != C.SQLITE_OK {
		return nil, ErrPolicy
	}
	defer C.sqlite3_finalize(stmt)
	if C.sqlite3_step(stmt) != C.SQLITE_ROW {
		return nil, nil
	}
	return C.GoBytes(C.sqlite3_column_blob(stmt, 0), C.sqlite3_column_bytes(stmt, 0)), nil
}

// SaveIdentity stores the private material as a bound BLOB, never in SQL text.
func (s *Store) SaveIdentity(secret []byte, hash [32]byte, makeDefault bool) (string, error) {
	if len(secret) == 0 || len(secret) > 65536 {
		return "", errors.New("invalid key size")
	}
	ref := "key-" + hex.EncodeToString(hash[:])
	fp := "SHA256:" + base64.RawStdEncoding.EncodeToString(hash[:])
	if err := s.exec("BEGIN IMMEDIATE"); err != nil {
		return "", err
	}
	defer func() {
		if C.sqlite3_get_autocommit(s.handle) == 0 {
			_ = s.exec("ROLLBACK")
		}
	}()
	query := C.CString(fmt.Sprintf("INSERT INTO ssh_identities(ref,private_key,fingerprint,created_at) VALUES('%s',?,'%s',unixepoch()) ON CONFLICT(fingerprint) DO NOTHING", ref, fp))
	defer C.free(unsafe.Pointer(query))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.handle, query, -1, &stmt, nil) != C.SQLITE_OK {
		return "", errors.New("prepare key")
	}
	defer C.sqlite3_finalize(stmt)
	if C.bind_secret(stmt, unsafe.Pointer(&secret[0]), C.int(len(secret))) != C.SQLITE_OK || C.sqlite3_step(stmt) != C.SQLITE_DONE {
		return "", errors.New("store key")
	}
	if err := s.expect("SELECT ref FROM ssh_identities WHERE fingerprint='"+fp+"'", ref); err != nil {
		return "", err
	}
	code := "KEY_ADDED"
	if makeDefault {
		if err := s.exec("INSERT INTO ssh_defaults VALUES(1,'" + ref + "') ON CONFLICT(id) DO UPDATE SET identity_ref=excluded.identity_ref"); err != nil {
			return "", err
		}
		code = "DEFAULT_SELECTED"
	}
	err := s.exec("INSERT INTO events(at,actor,step,outcome,code) VALUES(unixepoch(),'operator','ssh_identity','ok','" + code + "_" + ref + "'); COMMIT")
	return ref, err
}
