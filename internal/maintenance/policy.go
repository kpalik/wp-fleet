// Package maintenance schedules confirmed vendor fixes. It does not infer a
// vulnerability from version numbers, execute shell commands or query scanners.
package maintenance

import (
	"errors"
	"math"
)

type Advice struct {
	Security           bool
	Confirmed          bool
	ActiveExploitation bool
	Score              *float64
	FixedRelease       string
	TrustedPackage     bool
	Compatible         bool
	Fresh              bool
	Bedrock            bool
}

type Priority string

const (
	Review Priority = "review"
	Notify Priority = "notify_deployment_owner"
	Urgent Priority = "urgent"
	Hourly Priority = "hourly"
	Night  Priority = "night"
)

func Decide(a Advice) Priority {
	if a.Bedrock {
		return Notify
	}
	if !a.Confirmed || !a.Fresh || !a.TrustedPackage || !a.Compatible || a.FixedRelease == "" {
		return Review
	}
	if a.ActiveExploitation {
		return Urgent
	}
	if !a.Security {
		return Night
	}
	if a.Score == nil {
		return Hourly
	}
	score := *a.Score
	if math.IsNaN(score) || score < 0 || score > 10 {
		return Review
	}
	if score >= 9 {
		return Urgent
	}
	return Hourly
}

type Step string

const (
	Check           Step = "health"
	Backup          Step = "backup_full"
	Verify          Step = "verify_backup"
	Core            Step = "core"
	Plugins         Step = "plugins"
	Themes          Step = "themes"
	CoreLanguages   Step = "core_languages"
	PluginLanguages Step = "plugin_languages"
	ThemeLanguages  Step = "theme_languages"
)

// Run applies a pre-approved subset and stops at the first failed gate.
// Execute must constrain each update to exact approved packages/versions.
// Allowed must re-read the operator's policy before every mutation.
func Run(layout string, chosen map[Step]bool, allowed func() bool, execute func(Step) error) error {
	if layout != "classic" || !allowed() {
		return errors.New("updates disabled")
	}
	order := []Step{Core, Plugins, Themes, CoreLanguages, PluginLanguages, ThemeLanguages}
	var steps []Step
	for _, s := range order {
		if chosen[s] {
			steps = append(steps, s)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	for _, s := range []Step{Check, Backup, Verify} {
		if !allowed() {
			return errors.New("policy changed")
		}
		if err := execute(s); err != nil {
			return err
		}
	}
	for _, s := range steps {
		if !allowed() {
			return errors.New("policy changed")
		}
		if err := execute(s); err != nil {
			return err
		}
		if err := execute(Check); err != nil {
			return err
		}
	}
	return nil
}
