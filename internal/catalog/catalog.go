// Package catalog contains discovery hints, not commands from untrusted hosts.
package catalog

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

//go:embed defaults.json
var defaults []byte

type Host struct {
	Name    string   `json:"name"`
	Pattern string   `json:"pattern"`
	Port    int      `json:"port"`
	Argv    []string `json:"argv"`
	Scan    []string `json:"scan,omitempty"`
}
type Profile struct {
	Name   string   `json:"name"`
	Layout string   `json:"layout"`
	Paths  []string `json:"paths"`
}
type Rule struct{ Host, Pattern string }
type Catalog struct {
	PHP       string
	Hosts     []Host
	Discovery []Rule
	Profiles  []Profile
}

var builtins Catalog
var label = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")
var hostname = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{0,252}$")

func init() {
	if err := json.Unmarshal(defaults, &builtins); err != nil {
		panic(err)
	}
	seen := map[string]bool{}
	for _, p := range builtins.Profiles {
		if !label.MatchString(p.Name) || seen[p.Name] || p.Name == "auto" || len(p.Paths) == 0 || (p.Layout != "classic" && p.Layout != "bedrock") {
			panic("invalid backup profile")
		}
		seen[p.Name] = true
		for _, s := range p.Paths {
			if !fs.ValidPath(s) || strings.ContainsAny(s, "\\\n\r\x00*?[]") || strings.HasPrefix(s, "-") || (s == "." && p.Name != "full") {
				panic("invalid relative path")
			}
		}
	}
}
func Profiles() []Profile { return builtins.Profiles }
func Lookup(fqdn string) (Host, error) {
	fqdn = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(fqdn), "."))
	if !hostname.MatchString(fqdn) || strings.Contains(fqdn, "..") {
		return Host{}, errors.New("invalid hostname")
	}
	h := Host{Port: 22}
	for _, candidate := range builtins.Hosts {
		if yes, _ := path.Match(candidate.Pattern, fqdn); yes {
			h = candidate
			break
		}
	}
	for _, r := range builtins.Discovery {
		if yes, _ := path.Match(r.Host, fqdn); yes {
			h.Scan = append(h.Scan, r.Pattern)
		}
	}
	return h, nil
}

func Resolve(name, layout string) (Profile, bool) {
	if name == "auto" {
		switch layout {
		case "classic":
			name = "full"
		case "bedrock":
			name = "bedrock"
		}
	}
	for _, p := range builtins.Profiles {
		if p.Name == name && p.Layout == layout {
			return p, true
		}
	}
	return Profile{}, false
}

// Detect checks a read-only view of one approved project root. It never evaluates PHP.
func Detect(root fs.FS) string {
	has := func(file string) bool { info, err := fs.Stat(root, file); return err == nil && info.Mode().IsRegular() }
	return Classify(has)
}
func Classify(has func(string) bool) string {
	core := func(dir string) bool {
		return has(dir+"wp-load.php") && has(dir+"wp-includes/version.php") && has(dir+"wp-admin/index.php")
	}
	if has("config/application.php") && has("composer.json") && core("web/wp/") {
		return "bedrock"
	}
	if core("") && has("wp-config.php") && !has("composer.json") {
		return "classic"
	}
	return "unknown"
}
