package backup

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type Volume struct {
	Dir, ID string
	Reserve uint64
}

func (v Volume) Free() (uint64, error) {
	if !filepath.IsAbs(v.Dir) || v.ID == "" {
		return 0, errors.New("storage disabled")
	}
	marker := filepath.Join(v.Dir, ".wp-fleet-volume")
	info, err := os.Lstat(marker)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 256 {
		return 0, errors.New("storage marker missing")
	}
	data, err := os.ReadFile(marker)
	if err != nil || strings.TrimSpace(string(data)) != v.ID {
		return 0, errors.New("wrong storage")
	}
	var stat syscall.Statfs_t
	if err = syscall.Statfs(v.Dir, &stat); err != nil {
		return 0, err
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}

type Object struct {
	Ref, SHA256 string
	Bytes       int64
}

var safeHost = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{0,159}$")

func archiveStem(home string, site, job int64, at time.Time) string {
	domain := fmt.Sprintf("site-%d", site)
	if u, e := url.Parse(home); e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil {
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if safeHost.MatchString(host) && !strings.Contains(host, "..") {
			domain = host
		}
	}
	return fmt.Sprintf("backup-%s-%s-z%d", domain, at.UTC().Format("2006-01-02_15-04Z"), job)
}

func (v Volume) SaveSite(home string, site, job int64, estimate uint64, produce func(io.Writer) error) (Object, error) {
	return v.save(archiveStem(home, site, job, time.Now()), estimate, produce)
}

// Save accepts ciphertext only. The producer must report failure of SSH,
// archiving and encryption, including errors from finalization.
func (v Volume) Save(estimate uint64, produce func(io.Writer) error) (Object, error) {
	return v.save("", estimate, produce)
}

func (v Volume) save(stem string, estimate uint64, produce func(io.Writer) error) (Object, error) {
	var zero Object
	free, err := v.Free()
	if err != nil {
		return zero, err
	}
	if estimate == 0 || free <= v.Reserve || estimate > free-v.Reserve {
		return zero, errors.New("insufficient backup capacity")
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return zero, err
	}
	nonce := hex.EncodeToString(id[:])
	if stem == "" {
		stem = nonce
	}
	ref := stem + ".tar.gz.age"
	tmp := filepath.Join(v.Dir, nonce+".partial")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return zero, err
	}
	defer os.Remove(tmp)
	defer f.Close()
	h := sha256.New()
	w := &bounded{volume: v, file: io.MultiWriter(f, h)}
	if err = produce(w); err != nil {
		return zero, err
	}
	if w.failed || w.n == 0 {
		return zero, errors.New("incomplete stream")
	}
	if err = f.Sync(); err != nil {
		return zero, err
	}
	if err = f.Close(); err != nil {
		return zero, err
	}
	r, err := os.Open(tmp)
	if err != nil {
		return zero, err
	}
	check := sha256.New()
	n, err := io.Copy(check, r)
	closeErr := r.Close()
	if err != nil || closeErr != nil || n != w.n || !equalHash(check.Sum(nil), h.Sum(nil)) {
		return zero, errors.New("readback verification failed")
	}
	if _, err = v.Free(); err != nil {
		return zero, err
	}
	// Publish the verified inode without replacing an earlier backup. On
	// mounts without hard links, retain the random suffix for uniqueness.
	if err = os.Link(tmp, filepath.Join(v.Dir, ref)); err != nil {
		if !os.IsExist(err) && !errors.Is(err, syscall.EOPNOTSUPP) && !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.ENOSYS) {
			return zero, err
		}
		ref = stem + "-" + nonce + ".tar.gz.age"
		if err = os.Rename(tmp, filepath.Join(v.Dir, ref)); err != nil {
			return zero, err
		}
	}
	return Object{ref, hex.EncodeToString(h.Sum(nil)), n}, nil
}

func equalHash(a, b []byte) bool { return string(a) == string(b) }

type bounded struct {
	volume    Volume
	file      io.Writer
	n         int64
	remaining uint64
	failed    bool
}

func (w *bounded) Write(p []byte) (int, error) {
	if w.failed {
		return 0, io.ErrClosedPipe
	}
	if uint64(len(p)) > w.remaining {
		free, err := w.volume.Free()
		if err != nil || free <= w.volume.Reserve || uint64(len(p)) > free-w.volume.Reserve {
			w.failed = true
			return 0, errors.New("storage unavailable or full")
		}
		w.remaining = min(free-w.volume.Reserve, 64<<20)
	}
	n, err := w.file.Write(p)
	w.n += int64(n)
	w.remaining -= min(uint64(n), w.remaining)
	w.failed = err != nil || n != len(p)
	return n, err
}
