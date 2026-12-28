package inventory

import (
	"strings"
	"testing"
)

func TestManualRoot(t *testing.T) {
	run := func(command string) ([]byte, error) {
		if !strings.Contains(command, "/srv/site") {
			t.Fatal("root")
		}
		return []byte("./test/web/wp/wp-load.php\x00./test/web/wp/wp-admin/index.php\x00./test/web/wp/wp-includes/version.php\x00./test/config/application.php\x00./test/composer.json\x00"), nil
	}
	rows, e := Find(run, "/srv/site")
	if e != nil || len(rows) != 1 || rows[0].Layout != "bedrock" || rows[0].Uploads != "/srv/site/test/web/app/uploads" {
		t.Fatal(rows, e)
	}
	for _, bad := range []string{"/", "/srv/../etc", "/srv/*", "relative"} {
		if _, e = Find(run, bad); e == nil {
			t.Fatal("bad path accepted")
		}
	}
}
