// Package backup builds a tar.gz stream without staging a full archive.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

const block = 4 << 20

// Archive accepts the stdout of a SQL dump and a tar stream of the site.
// Both readers must surface remote exit errors before EOF. The caller must
// discard all output on error and encrypt it before writing to storage.
func Archive(out io.Writer, sql, files io.Reader) error {
	return archive(out, sql, files, "files")
}

// ArchiveUploads takes a tar rooted at the approved uploads directory only.
// The caller must not pass the project tree, .env, releases or a Composer vendor directory.
func ArchiveUploads(out io.Writer, sql, uploads io.Reader) error {
	return archive(out, sql, uploads, "uploads")
}

func archive(out io.Writer, sql, files io.Reader, prefix string) error {
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	buf := make([]byte, block)
	readBlock := func() (int, error) {
		n := 0
		for n < len(buf) {
			k, e := sql.Read(buf[n:])
			n += k
			if e != nil {
				return n, e
			}
			if k == 0 {
				return n, io.ErrNoProgress
			}
		}
		return n, nil
	}
	n, err := readBlock()
	if n == 0 {
		return errors.New("empty or failed SQL export")
	}
	for part := 0; ; part++ {
		if err != nil && err != io.EOF {
			return err
		}
		name := fmt.Sprintf("database/dump.sql.part-%012d", part)
		if part == 0 && err == io.EOF {
			name = "database/dump.sql"
		}
		if e := tw.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(n)}); e != nil {
			return e
		}
		if _, e := tw.Write(buf[:n]); e != nil {
			return e
		}
		if err == io.EOF {
			break
		}
		n, err = readBlock()
		if n == 0 && err == io.EOF {
			break
		}
	}
	tr := tar.NewReader(files)
	count := 0
	rootSeen := false
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		name := strings.TrimPrefix(strings.TrimSuffix(h.Name, "/"), "./")
		if h.Typeflag == tar.TypeDir && name == "." {
			rootSeen = true
			continue
		}
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\\x00\r\n") {
			return errors.New("unsafe path")
		}
		mode := int64(0600)
		switch h.Typeflag {
		case tar.TypeReg:
			count++
		case tar.TypeDir:
			mode = 0700
		default:
			return errors.New("links or special files require explicit backup profile")
		}
		header := &tar.Header{Name: path.Join(prefix, name), Typeflag: h.Typeflag, Size: h.Size, Mode: mode, ModTime: h.ModTime}
		if e = tw.WriteHeader(header); e != nil {
			return e
		}
		if _, e = io.Copy(tw, tr); e != nil {
			return e
		}
	}
	if count == 0 && !(prefix == "uploads" && rootSeen) {
		return errors.New("no regular files")
	}
	// Drain tar padding and propagate late SSH errors.
	if _, err = io.Copy(io.Discard, files); err != nil {
		return err
	}
	if err = tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
