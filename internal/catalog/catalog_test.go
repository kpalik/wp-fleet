package catalog

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestHostHints(t *testing.T) {
	for _, c := range []struct {
		fqdn, cmd, scan string
		port            int
	}{
		{"a.dhosting.pl", "php83 /usr/local/bin/wp-cli.phar", "", 22},
		{"a.civ.pl", "/usr/local/bin/php83 /usr/local/bin/wp", "", 22},
		{"A.LH.PL.", "wp", "~/public_html/*", 40022},
		{"a.zenbox.pl", "php83 /usr/local/bin/wp", "", 22},
		{"a.mydevil.net", "wp", "~/domains/*/public_html", 22},
		{"a.lh.pl.invalid", "", "", 22}} {
		h, e := Lookup(c.fqdn)
		if e != nil || h.Port != c.port || strings.Join(h.Argv, " ") != c.cmd || strings.Join(h.Scan, " ") != c.scan {
			t.Fatal(h, e)
		}
	}
}
func TestDetect(t *testing.T) {
	files := func(paths ...string) fstest.MapFS {
		m := fstest.MapFS{}
		for _, p := range paths {
			m[p] = &fstest.MapFile{}
		}
		return m
	}
	if Detect(files("wp-config.php")) != "unknown" {
		t.Fatal("false positive")
	}
	if Detect(files("wp-load.php", "wp-includes/version.php", "wp-admin/index.php", "wp-config.php")) != "classic" {
		t.Fatal("classic")
	}
	if Detect(files("composer.json", "config/application.php", "web/wp/wp-load.php", "web/wp/wp-admin/index.php", "web/wp/wp-includes/version.php")) != "bedrock" {
		t.Fatal("bedrock")
	}
	if _, ok := Resolve("full", "bedrock"); ok {
		t.Fatal("wrong layout")
	}
}
