package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func site(name string) io.Reader {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	if err := tw.WriteHeader(&tar.Header{Name: name, Size: 3, Mode: 0600}); err != nil {
		panic(err)
	}
	tw.Write([]byte("php"))
	tw.Close()
	return &b
}

func TestStream(t *testing.T) {
	for _, size := range []int{20, block, block*2 + 9} {
		var b bytes.Buffer
		sql := strings.Repeat("X", size)
		if err := Archive(&b, strings.NewReader(sql), site("./wp-config.php")); err != nil {
			t.Fatal(err)
		}
		gz, err := gzip.NewReader(&b)
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		var dump, files bytes.Buffer
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(h.Name, "database/dump.sql") {
				_, err = io.Copy(&dump, tr)
			} else if h.Name == "files/wp-config.php" {
				_, err = io.Copy(&files, tr)
			} else {
				t.Fatal(h.Name)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if _, err = io.Copy(io.Discard, gz); err != nil {
			t.Fatal(err)
		}
		if dump.String() != sql || files.String() != "php" {
			t.Fatal("restore mismatch")
		}
	}
	if Archive(io.Discard, strings.NewReader("sql"), site("../escape")) == nil {
		t.Fatal("unsafe path")
	}
	if Archive(io.Discard, strings.NewReader(""), site("file")) == nil {
		t.Fatal("empty dump")
	}
}

func TestStorage(t *testing.T) {
	v := Volume{Dir: t.TempDir(), ID: "volume", Reserve: 1}
	if _, err := v.Free(); err == nil {
		t.Fatal("missing marker")
	}
	marker := filepath.Join(v.Dir, ".wp-fleet-volume")
	if err := os.WriteFile(marker, []byte("volume\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Save(^uint64(0), nil); err == nil {
		t.Fatal("no capacity")
	}
	if _, err := v.Save(5, func(w io.Writer) error { w.Write([]byte("part")); return errors.New("ssh interrupted") }); err == nil {
		t.Fatal("partial accepted")
	}
	files, _ := os.ReadDir(v.Dir)
	if len(files) != 1 {
		t.Fatal("partial left behind")
	}
	o, err := v.Save(5, func(w io.Writer) error { _, e := w.Write([]byte("dummy")); return e })
	if err != nil || o.Bytes != 5 || len(o.SHA256) != 64 || filepath.Base(o.Ref) != o.Ref {
		t.Fatal(err, o)
	}
	v.ID = "wrong"
	if _, err = v.Free(); err == nil {
		t.Fatal("wrong marker")
	}
}

func TestSiteNames(t *testing.T) {
	at := time.Date(2026, 12, 29, 2, 8, 45, 0, time.FixedZone("local", 3600))
	stem := archiveStem("https://SITE.Example:443/blog?hello", 3, 49, at)
	if stem != "backup-site.example-2026-12-29_01-08Z-z49" {
		t.Fatal(stem)
	}
	for _, u := range []string{"", "https://../bad", "https://user:pw@example.org", "https://a;bad", "file:///etc"} {
		if !strings.HasPrefix(archiveStem(u, 3, 49, at), "backup-site-3-") {
			t.Fatal(u)
		}
	}
	v := Volume{Dir: t.TempDir(), ID: "test"}
	if err := os.WriteFile(filepath.Join(v.Dir, ".wp-fleet-volume"), []byte(v.ID), 0600); err != nil {
		t.Fatal(err)
	}
	write := func(text string) Object {
		o, e := v.save(stem, 8, func(w io.Writer) error { _, e := io.WriteString(w, text); return e })
		if e != nil {
			t.Fatal(e)
		}
		return o
	}
	first, second := write("one"), write("two")
	b, e := os.ReadFile(filepath.Join(v.Dir, first.Ref))
	if e != nil || first.Ref != stem+".tar.gz.age" || first.Ref == second.Ref || string(b) != "one" {
		t.Fatal(first, second, e)
	}
}
