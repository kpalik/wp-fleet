package main

import (
	"encoding/json"
	"wp-fleet/internal/maintenance"
)

// Match the proposed release, without sending site data to Wordfence.
func siteVersions(raw json.RawMessage, index maintenance.Releases) any {
	var sites []map[string]any
	if json.Unmarshal(raw, &sites) != nil {
		return raw
	}
	for _, site := range sites {
		runtime, _ := site["runtime"].(map[string]any)
		components, _ := runtime["components"].([]any)
		for _, item := range components {
			c, ok := item.(map[string]any)
			if !ok {
				continue
			}
			delete(c, "cvss")
			delete(c, "cve")
			kind, _ := c["type"].(string)
			slug, _ := c["slug"].(string)
			target, _ := c["available"].(string)
			name := kind + ":" + slug
			if kind == "core" {
				name = "core"
			}
			if target == "" || target == c["version"] {
				continue
			}
			if fix, ok := index[name+"@"+target]; ok && fix.Score != nil && *fix.Score >= 0 && *fix.Score <= 10 {
				c["cvss"] = *fix.Score
				c["cve"] = fix.CVE
			}
		}
	}
	return sites
}
