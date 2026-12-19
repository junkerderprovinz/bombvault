package androidapps

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/schedule"
)

// Selector says which apps a template covers. The rules add up: an app is in
// when any one of them takes it.
type Selector struct {
	User     bool     `json:"user"`
	System   bool     `json:"system"`
	Packages []string `json:"packages,omitempty"`
	// Label takes every app whose name contains it, in any case.
	Label string `json:"label,omitempty"`
}

// Template is a named rule: which apps, which parts, where to and when.
type Template struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Builtin bool     `json:"builtin,omitempty"`
	Select  Selector `json:"select"`
	Parts   []Part   `json:"parts"`
	// Repo is the id of the storage location, empty for the default one.
	Repo string `json:"repo,omitempty"`
	// Cadence is a schedule in the words the other schedules use, empty or
	// "off" for none.
	Cadence   string `json:"cadence,omitempty"`
	LastRunAt int64  `json:"lastRunAt,omitempty"`
	// Keep is how many backups of each part stay. Zero means DefaultKeep.
	Keep int `json:"keep,omitempty"`
}

// DefaultKeep is how many backups of a part stay when a template does not say.
const DefaultKeep = 3

// KeepOrDefault is Keep, or DefaultKeep when it is not set.
func (t Template) KeepOrDefault() int {
	if t.Keep <= 0 {
		return DefaultKeep
	}
	return t.Keep
}

// Matching lists the apps in apps the template covers, sorted by label.
func (t Template) Matching(apps []App) []App {
	var out []App
	label := strings.ToLower(strings.TrimSpace(t.Select.Label))
	for _, a := range apps {
		switch {
		case t.Select.User && !a.System,
			t.Select.System && a.System,
			slices.Contains(t.Select.Packages, a.Package),
			label != "" && strings.Contains(strings.ToLower(a.Label), label):
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

// Pick is Matching against the apps installed now, plus the part of it that
// has no backup yet: apps installed since the last run.
func (t Template) Pick(apps []App, backedUp map[string]bool) (all, fresh []App) {
	all = t.Matching(apps)
	for _, a := range all {
		if !backedUp[a.Package] {
			fresh = append(fresh, a)
		}
	}
	return all, fresh
}

// Copy is an editable template of its own with the rule and parts of t.
func (t Template) Copy(name string) Template {
	c := t
	c.ID, c.Builtin, c.LastRunAt = "", false, 0
	c.Name = name
	c.Parts = slices.Clone(t.Parts)
	c.Select.Packages = slices.Clone(t.Select.Packages)
	return c
}

// Validate refuses a template that could back up nothing or never run.
func (t Template) Validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("a template needs a name")
	}
	s := t.Select
	if !s.User && !s.System && len(s.Packages) == 0 && strings.TrimSpace(s.Label) == "" {
		return errors.New("pick which apps the template covers")
	}
	names := make([]string, len(t.Parts))
	for i, p := range t.Parts {
		names[i] = string(p)
	}
	if _, err := ParseParts(names); err != nil {
		return err
	}
	if t.Keep < 0 || t.Keep > 365 {
		return errors.New("keep between 1 and 365 backups")
	}
	if _, err := schedule.ParseCadence(t.Cadence); err != nil {
		return fmt.Errorf("schedule: %w", err)
	}
	return nil
}

// ReadyTemplates are the three templates every phone starts with. They cannot
// be changed, only copied.
func ReadyTemplates() []Template {
	user := Selector{User: true}
	return []Template{
		{ID: "apps-only", Name: "Apps only", Builtin: true, Select: user, Parts: []Part{PartAPK}},
		{ID: "apps-and-data", Name: "Apps and data", Builtin: true, Select: user, Parts: []Part{PartAPK, PartData, PartDeviceData}},
		{ID: "everything", Name: "Everything", Builtin: true, Select: user, Parts: slices.Clone(AllParts)},
	}
}
