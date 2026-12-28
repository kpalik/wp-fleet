package maintenance

import (
	"errors"
	"slices"
	"testing"
)

func TestPolicy(t *testing.T) {
	a := Advice{Confirmed: true, Security: true, FixedRelease: "test", TrustedPackage: true, Compatible: true, Fresh: true}
	if Decide(a) != Hourly {
		t.Fatal("missing score")
	}
	score := 9.1
	a.Score = &score
	if Decide(a) != Urgent {
		t.Fatal("critical")
	}
	a.FixedRelease = ""
	if Decide(a) != Review {
		t.Fatal("absent fix")
	}
	a.Bedrock = true
	if Decide(a) != Notify {
		t.Fatal("external deployment")
	}
}

func TestAbort(t *testing.T) {
	for _, fail := range []Step{Backup, Verify, Plugins, Check, ""} {
		var got []Step
		err := Run("classic", map[Step]bool{Plugins: true, PluginLanguages: true}, func() bool { return true }, func(s Step) error {
			got = append(got, s)
			if s == fail {
				return errors.New("failure")
			}
			return nil
		})
		if fail != "" && (err == nil || got[len(got)-1] != fail) {
			t.Fatal(got)
		}
		if fail == "" && !slices.Equal(got, []Step{Check, Backup, Verify, Plugins, Check, PluginLanguages, Check}) {
			t.Fatal(got)
		}
	}
}
func TestHealthFailureStopsBatch(t *testing.T) {
	n := 0
	err := Run("classic", map[Step]bool{Core: true, Themes: true}, func() bool { return true }, func(s Step) error {
		if s == Check {
			n++
			if n == 2 {
				return errors.New("site unhealthy")
			}
		}
		if s == Themes {
			t.Fatal("operation after failure")
		}
		return nil
	})
	if err == nil {
		t.Fatal("failure ignored")
	}
}
