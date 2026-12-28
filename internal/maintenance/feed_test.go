package maintenance

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rt func(*http.Request) (*http.Response, error)

func (f rt) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestFeed(t *testing.T) {
	for _, code := range []int{200, 401, 429, 302} {
		res, err := Fetch(context.Background(), []byte("lab"), rt(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer lab" || r.URL.Host != "www.wordfence.com" || r.URL.RawQuery != "" {
				t.Fatal("request")
			}
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"test":{"software":[{"type":"plugin","slug":"lab","patched":true,"patched_versions":["1.1","bad"]}],"cvss":{"score":9.2}}}`))}, nil
		}))
		if code == 200 {
			if err != nil || len(res) != 1 || *res["plugin:lab@1.1"].Score != 9.2 {
				t.Fatal(err, res)
			}
		} else if err == nil {
			t.Fatal(code)
		}
	}
}
