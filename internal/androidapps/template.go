package androidapps

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Selector says which apps a template covers. User, System, NameContains and
// Tags narrow each other: an app is in when it passes every one that is set,
// and a rule with none of them set selects nothing. Packages are named apps and
// join whatever the rest selects. UpdatedWithinDays and Exclude trim the result.
type Selector struct {
	User     bool     `json:"user"`
	System   bool     `json:"system"`
	Packages []string `json:"packages,omitempty"`
	// NameContains takes every app whose name contains it, in any case.
	NameContains string `json:"nameContains,omitempty"`
	// Tags takes the apps that carry any one of these labels, in any case.
	Tags []string `json:"tags,omitempty"`
	// UpdatedWithinDays keeps only apps installed or updated that recently.
	UpdatedWithinDays int `json:"updatedWithinDays,omitempty"`
	// Exclude lists packages no rule may take.
	Exclude []string `json:"exclude,omitempty"`
}

// UnmarshalJSON reads the key "label" an older template stored its name rule under.
func (s *Selector) UnmarshalJSON(b []byte) error {
	type plain Selector
	var raw struct {
		plain
		Label string `json:"label"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*s = Selector(raw.plain)
	if s.NameContains == "" {
		s.NameContains = raw.Label
	}
	return nil
}

// Empty is whether no rule says which apps to take.
func (s Selector) Empty() bool {
	return !s.User && !s.System && len(s.Packages) == 0 && strings.TrimSpace(s.NameContains) == "" && len(s.Tags) == 0
}

func hasFold(list []string, want string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), want) })
}

// Takes reports whether the rule covers a, which carries tags, at time now.
func (s Selector) Takes(a App, tags []string, now time.Time) bool {
	if slices.Contains(s.Exclude, a.Package) {
		return false
	}
	if slices.Contains(s.Packages, a.Package) {
		return true
	}
	scoped := s.User || s.System
	name := strings.ToLower(strings.TrimSpace(s.NameContains))
	if !scoped && name == "" && len(s.Tags) == 0 {
		return false
	}
	if scoped && (a.System && !s.System || !a.System && !s.User) {
		return false
	}
	if name != "" && !strings.Contains(strings.ToLower(a.Label), name) {
		return false
	}
	if len(s.Tags) > 0 && !slices.ContainsFunc(s.Tags, func(t string) bool { return hasFold(tags, t) }) {
		return false
	}
	if s.UpdatedWithinDays > 0 {
		since := now.AddDate(0, 0, -s.UpdatedWithinDays).UnixMilli()
		if a.UpdatedAt == 0 || a.UpdatedAt < since {
			return false
		}
	}
	return true
}

// Template is a named rule: which apps, which parts, where to and when.
type Template struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Builtin bool     `json:"builtin,omitempty"`
	Select  Selector `json:"select"`
	Parts   []Part   `json:"parts"`
	// WithoutPermissions lists packages whose permissions stay out of Parts.
	WithoutPermissions []string `json:"withoutPermissions,omitempty"`
	// Repo is the id of the storage location, empty for the default one.
	Repo string `json:"repo,omitempty"`
	// Cadence is a schedule in the words the other schedules use or "hours N",
	// empty or "off" for none.
	Cadence string `json:"cadence,omitempty"`
	// Conditions hold a due scheduled run back until the phone meets them.
	Conditions Conditions `json:"conditions"`
	LastRunAt  int64      `json:"lastRunAt,omitempty"`
	// ScheduledAt is when Cadence was set.
	ScheduledAt int64 `json:"scheduledAt,omitempty"`
	// Folders takes every enabled file set along, Phone the saved networks and
	// Records the messages, calls, contacts and calendars it names.
	Folders bool     `json:"folders,omitempty"`
	Phone   bool     `json:"phone,omitempty"`
	Records []string `json:"records,omitempty"`
	// Accounts names the Records that are read from accounts too.
	Accounts []string `json:"accounts,omitempty"`
	// Task is empty for a backup or TaskCleanup.
	Task string `json:"task,omitempty"`
	// OlderThanDays spares younger backups in a clean-up, zero spares none.
	OlderThanDays int `json:"olderThanDays,omitempty"`
	// Keep is how many backups of each part stay. Zero means DefaultKeep.
	Keep int `json:"keep,omitempty"`
}

// DefaultKeep is how many backups of a part stay when a template does not say.
const DefaultKeep = 3

const maxKeep = 365

// CheckKeep refuses a number of backups out of range. Zero is none chosen.
func CheckKeep(keep int) error {
	if keep < 0 || keep > maxKeep {
		return fmt.Errorf("keep between 1 and %d backups", maxKeep)
	}
	return nil
}

// Matching lists the apps in apps the template covers, sorted by label. tags
// holds the labels of each app by package.
func (t Template) Matching(apps []App, tags map[string][]string, now time.Time) []App {
	var out []App
	for _, a := range apps {
		if t.Select.Takes(a, tags[a.Package], now) {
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
func (t Template) Pick(apps []App, tags map[string][]string, now time.Time, backedUp map[string]bool) (all, fresh []App) {
	all = t.Matching(apps, tags, now)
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
	c.ID, c.Builtin, c.LastRunAt, c.ScheduledAt = "", false, 0, 0
	c.Name = name
	c.Parts = slices.Clone(t.Parts)
	c.WithoutPermissions = slices.Clone(t.WithoutPermissions)
	c.Select.Packages = slices.Clone(t.Select.Packages)
	c.Select.Tags = slices.Clone(t.Select.Tags)
	c.Select.Exclude = slices.Clone(t.Select.Exclude)
	return c
}

// Validate refuses a template that could back up nothing or never run.
func (t Template) Validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("a template needs a name")
	}
	if t.Task != "" && t.Task != TaskCleanup {
		return fmt.Errorf("unknown task %q", t.Task)
	}
	if t.OlderThanDays < 0 || t.OlderThanDays > 3650 {
		return errors.New("older than between 0 and 3650 days")
	}
	if t.Task != TaskCleanup && (len(t.Parts) > 0 || !t.Folders && !t.Phone && len(t.Records) == 0) {
		if err := t.validateApps(); err != nil {
			return err
		}
	}
	if _, err := ParseRecords(t.Records); err != nil {
		return err
	}
	if _, err := ParseAccounts(t.Accounts); err != nil {
		return err
	}
	if err := CheckKeep(t.Keep); err != nil {
		return err
	}
	if err := checkCadence(t.Cadence); err != nil {
		return fmt.Errorf("schedule: %w", err)
	}
	return t.Conditions.Validate()
}

func (t Template) validateApps() error {
	if t.Select.Empty() {
		return errors.New("pick which apps the template covers")
	}
	if t.Select.UpdatedWithinDays < 0 || t.Select.UpdatedWithinDays > 3650 {
		return errors.New("updated within between 1 and 3650 days")
	}
	names := make([]string, len(t.Parts))
	for i, p := range t.Parts {
		names[i] = string(p)
	}
	_, err := ParseParts(names)
	return err
}

// ReadyTemplates are the three templates every phone starts with. They cannot
// be changed, only copied.
func ReadyTemplates() []Template {
	user := Selector{User: true}
	return []Template{
		{ID: "apps-only", Name: "Apps only", Builtin: true, Select: user, Parts: []Part{PartAPK}},
		{ID: "apps-and-data", Name: "Apps and data", Builtin: true, Select: user, Parts: []Part{PartAPK, PartData, PartDeviceData, PartPermissions}},
		{ID: "everything", Name: "Everything", Builtin: true, Select: user, Parts: slices.Clone(AllParts)},
	}
}
