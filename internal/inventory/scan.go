package inventory

import (
	_ "embed"
	"encoding/json"
	"errors"
	"os/exec"
	"path"
	"strings"
	"wp-fleet/internal/catalog"
)

//go:embed report.php
var report string

// RefreshCommand asks WordPress to check its own sources without installing packages.
func RefreshCommand() string {
	return "eval " + quote(`
require_once ABSPATH . 'wp-includes/update.php';
$failed=false;
add_action('http_api_debug',static function($response) use (&$failed){
 if(is_wp_error($response)||wp_remote_retrieve_response_code($response)>=400){$failed=true;}
});
$force=static function($obj){
 if(is_object($obj)){$obj=clone $obj;$obj->last_checked=0;}
 return $obj;
};
wp_version_check([],true);
foreach(['plugins','themes'] as $kind){
 $hook='site_transient_update_'.$kind;
 add_filter($hook,$force,PHP_INT_MAX);
 call_user_func('wp_update_'.$kind);
 remove_filter($hook,$force,PHP_INT_MAX);
}
if($failed){WP_CLI::error('update source unavailable');}
`+report)
}

type Run func(string) ([]byte, error)
type Admin struct {
	ID    json.Number `json:"ID"`
	Login string      `json:"user_login"`
	Email string      `json:"user_email"`
}
type Site struct {
	Path     string   `json:"path"`
	Layout   string   `json:"layout"`
	Version  string   `json:"wp_version"`
	PHP      string   `json:"php"`
	WP       string   `json:"wp"`
	Launcher string   `json:"launcher"`
	Uploads  string   `json:"uploads"`
	Details  *Details `json:"details,omitempty"`
}
type Details struct {
	Home       string          `json:"home"`
	SiteURL    string          `json:"siteurl"`
	Title      string          `json:"title"`
	AdminEmail string          `json:"admin_email"`
	Admins     []Admin         `json:"admins"`
	Runtime    json.RawMessage `json:"runtime"`
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func ValidRoot(p string) bool {
	return len(p) < 1024 && strings.HasPrefix(p, "/") && p != "/" && path.Clean(p) == p && !strings.ContainsAny(p, "\n\r\x00*?[]")
}

func Find(run Run, root string) ([]Site, error) {
	if !ValidRoot(root) {
		return nil, errors.New("invalid root")
	}
	result, err := run("cd " + quote(root) + " || exit 41; test \"$(pwd -P)\" = " + quote(root) + " || exit 42; find . -maxdepth 9 \\( -name wp-content -o -name vendor -o -name node_modules -o -name .git -o -name uploads \\) -prune -o -type f \\( -name wp-load.php -o -name wp-config.php -o -name version.php -o -name index.php -o -name application.php -o -name composer.json \\) -print0")
	// A denied sibling can make find exit 1 despite returning complete site entries.
	// Do not accept truncated responses, failed SSH or inaccessible roots.
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(result) == 0 || len(result) >= 2<<20 || result[len(result)-1] != 0 {
			return nil, err
		}
	}
	files := map[string]bool{}
	var cores []string
	for _, file := range strings.Split(string(result), "\x00") {
		if file == "" {
			continue
		}
		if !strings.HasPrefix(file, "./") || strings.ContainsAny(file, "\n\r") || path.Clean(file) != file[2:] {
			return nil, errors.New("unexpected scan entry")
		}
		name := file[2:]
		files[name] = true
		if path.Base(name) == "wp-load.php" {
			cores = append(cores, path.Dir(name))
		}
	}
	out := []Site{}
	for _, dir := range cores {
		project := dir
		if path.Base(dir) == "wp" && path.Base(path.Dir(dir)) == "web" {
			project = path.Dir(path.Dir(dir))
		}
		layout := catalog.Classify(func(p string) bool { return files[path.Join(project, p)] })
		if layout == "unknown" && !files[path.Join(dir, "wp-includes/version.php")] {
			continue
		}
		base := path.Join(root, project)
		if !ValidRoot(base) {
			return nil, errors.New("invalid candidate")
		}
		item := Site{Path: base, Layout: layout}
		if layout == "bedrock" {
			item.Uploads = path.Join(base, "web/app/uploads")
		} else if layout == "classic" {
			item.Uploads = path.Join(base, "wp-content/uploads")
		}
		out = append(out, item)
	}
	return out, err
}

func ValidLauncher(argv []string) bool {
	if len(argv) < 1 || len(argv) > 2 {
		return false
	}
	for _, arg := range argv {
		if !ValidRoot(arg) && arg != "wp" && arg != "php" && arg != "php83" {
			return false
		}
	}
	return true
}

// Read uses the trusted operator's explicitly approved launcher for this account.
func Read(run Run, site *Site, argv []string) error {
	if !ValidRoot(site.Path) || (site.Layout != "classic" && site.Layout != "bedrock") || len(argv) < 1 || len(argv) > 2 {
		return errors.New("profile required")
	}
	if !ValidLauncher(argv) {
		return errors.New("bad launcher")
	}
	wp := argv[len(argv)-1]
	php := "php"
	if len(argv) == 2 {
		php = argv[0]
	}
	resolve := func(exe string) (string, error) {
		b, e := run("command -v " + quote(exe))
		p := strings.TrimSpace(string(b))
		if e != nil || !ValidRoot(p) {
			return "", errors.New("missing executable")
		}
		return p, nil
	}
	var err error
	if site.WP, err = resolve(wp); err != nil {
		return errors.New("wp_missing")
	}
	if site.PHP, err = resolve(php); err != nil {
		return errors.New("php_missing")
	}
	launcher := quote(site.WP)
	site.Launcher = "direct"
	if len(argv) == 2 {
		site.Launcher = "php"
		launcher = quote(site.PHP) + " " + launcher
	}
	core := site.Path
	if site.Layout == "bedrock" {
		core = path.Join(core, "web/wp")
	}
	prefix := "cd " + quote(site.Path) + " && " + launcher + " --path=" + quote(core) + " --skip-plugins --skip-themes --no-color "
	data := &Details{}
	for i, f := range []struct {
		cmd  string
		dest any
	}{
		{"option get home --format=json", &data.Home},
		{"option get siteurl --format=json", &data.SiteURL},
		{"option get blogname --format=json", &data.Title},
		{"option get admin_email --format=json", &data.AdminEmail},
		{"user list --role=administrator --fields=ID,user_login,user_email --format=json", &data.Admins},
	} {
		b, e := run(prefix + f.cmd)
		step := []string{"home", "siteurl", "blogname", "admin_email", "admins"}[i]
		if e != nil {
			return errors.New("wp_" + step)
		}
		if json.Unmarshal(b, f.dest) != nil {
			return errors.New("json_" + step)
		}
	}
	v, e := run(prefix + "core version")
	if e != nil || len(v) > 100 {
		return errors.New("version unavailable")
	}
	site.Version = strings.TrimSpace(string(v))
	b, err := run(prefix + "eval " + quote(report))
	if err == nil && json.Valid(b) && strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		data.Runtime = b
	} else {
		data.Runtime = json.RawMessage("{}")
	}
	site.Details = data
	return nil
}
