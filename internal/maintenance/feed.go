package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// Index only vendor-confirmed fixed releases. Do not send customer inventory.
type Fix struct {
	CVE   string
	Score *float64
}
type Releases map[string]Fix

var Version = regexp.MustCompile("^[0-9]+([.][0-9]+){1,4}$")
var Component = regexp.MustCompile("^(plugin|theme):[a-z0-9][a-z0-9_-]{0,99}$")

type RateLimit struct{ RetryAt int64 }

func (*RateLimit) Error() string { return "http_429" }

func retryTime(value string, now time.Time) int64 {
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil && seconds >= 0 {
		return now.Unix() + seconds
	}
	if until, err := http.ParseTime(value); err == nil {
		return until.Unix()
	}
	return 0
}

func Fetch(ctx context.Context, key []byte, transport http.RoundTripper) (Releases, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.wordfence.com/api/intelligence/v3/vulnerabilities/production", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+string(key))
	client := http.Client{Timeout: 120 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Do(req)
	if err != nil {
		return nil, errors.New("network")
	}
	defer r.Body.Close()
	if r.StatusCode == 429 {
		return nil, &RateLimit{RetryAt: retryTime(r.Header.Get("Retry-After"), time.Now())}
	}
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("http_%d", r.StatusCode)
	}
	rd := &io.LimitedReader{R: r.Body, N: 384 << 20}
	d := json.NewDecoder(rd)
	if start, e := d.Token(); e != nil || start != json.Delim('{') {
		return nil, errors.New("invalid_feed")
	}
	idx := Releases{}
	for d.More() {
		if _, e := d.Token(); e != nil {
			return nil, errors.New("invalid_feed")
		}
		var record struct {
			CVE           string
			CVSS          *struct{ Score *float64 }
			Informational bool
			Software      []struct {
				Type, Slug string
				Patched    bool
				Versions   []string `json:"patched_versions"`
			}
		}
		if d.Decode(&record) != nil {
			return nil, errors.New("invalid_feed")
		}
		if record.Informational {
			continue
		}
		for _, p := range record.Software {
			if !p.Patched {
				continue
			}
			name := p.Type + ":" + p.Slug
			if p.Type == "core" {
				name = "core"
			} else if !Component.MatchString(name) {
				continue
			}
			for _, v := range p.Versions {
				if !Version.MatchString(v) {
					continue
				}
				f := Fix{CVE: record.CVE}
				if record.CVSS != nil {
					f.Score = record.CVSS.Score
				}
				k := name + "@" + v
				if old, ok := idx[k]; !ok || old.Score == nil || (f.Score != nil && *f.Score > *old.Score) {
					idx[k] = f
				}
			}
		}
	}
	if end, e := d.Token(); e != nil || end != json.Delim('}') || d.Decode(new(any)) != io.EOF || rd.N <= 0 || len(idx) == 0 {
		return nil, errors.New("invalid_feed")
	}
	return idx, nil
}
