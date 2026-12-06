package jobimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// vortaProfile is the part of a profile export the import reads, as Vorta's
// ProfileExport writes it. The repository password an export can carry is
// never read.
type vortaProfile struct {
	Name string `json:"name"`
	Repo *struct {
		URL            string `json:"url"`
		Encryption     string `json:"encryption"`
		ExtraArguments string `json:"extra_borg_arguments"`
		CreateCommand  string `json:"create_backup_cmd"`
	} `json:"repo"`
	ExcludePatterns  string `json:"exclude_patterns"`
	ExcludeIfPresent string `json:"exclude_if_present"`
	ScheduleMode     string `json:"schedule_mode"`
	IntervalCount    int    `json:"schedule_interval_count"`
	IntervalUnit     string `json:"schedule_interval_unit"`
	FixedHour        int    `json:"schedule_fixed_hour"`
	FixedMinute      int    `json:"schedule_fixed_minute"`
	PruneOn          bool   `json:"prune_on"`
	PreBackupCmd     string `json:"pre_backup_cmd"`
	PostBackupCmd    string `json:"post_backup_cmd"`
	Sources          []struct {
		Dir string `json:"dir"`
	} `json:"SourceFileModel"`
	Exclusions []struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
		Source  string `json:"source"`
	} `json:"ExclusionModel"`
	SchemaVersion *struct {
		Version int `json:"version"`
	} `json:"SchemaVersion"`
}

// Vorta reads one profile written by Vorta's Export profile.
func Vorta(export []byte) (Job, error) {
	var p vortaProfile
	if err := json.Unmarshal(export, &p); err != nil {
		return Job{}, fmt.Errorf("not a Vorta profile export: %w", err)
	}
	if p.SchemaVersion == nil {
		return Job{}, errors.New("not a Vorta profile export: it has no schema version")
	}
	job := Job{Tool: ToolVorta, Name: strings.TrimSpace(p.Name), Enabled: true}
	for _, s := range p.Sources {
		job.Sources = append(job.Sources, slashPath(s.Dir))
	}

	// Vorta hands borg its own exclusions first, then the typed lines, then
	// the presets, whose patterns ship with Vorta and are not in the export.
	var custom []string
	for _, e := range p.Exclusions {
		if e.Enabled && e.Source == "custom" {
			custom = append(custom, e.Name)
		}
	}
	job.borgExcludes(custom)
	job.borgExcludes(strings.Split(p.ExcludePatterns, "\n"))
	for _, e := range p.Exclusions {
		if e.Enabled && e.Source == "preset" {
			job.note(NoteFilter, "preset "+e.Name)
		}
	}

	var left []string
	if names := vortaPresentFiles(p.ExcludeIfPresent); len(names) > 0 {
		left = append(left, "exclude_if_present "+strings.Join(names, " "))
	}
	if p.PreBackupCmd != "" {
		left = append(left, "pre_backup_cmd")
	}
	if p.PostBackupCmd != "" {
		left = append(left, "post_backup_cmd")
	}
	if p.Repo != nil && p.Repo.ExtraArguments != "" {
		left = append(left, "extra_borg_arguments")
	}
	if p.Repo != nil && p.Repo.CreateCommand != "" {
		left = append(left, "create_backup_cmd")
	}
	if len(left) > 0 {
		job.note(NoteOptions, strings.Join(left, ", "))
	}
	if p.PruneOn {
		job.note(NoteRetention, "")
	}

	switch cadence, ok := vortaCadence(p); {
	case p.ScheduleMode == "" || p.ScheduleMode == "off":
		job.note(NoteNoSchedule, "")
	case ok:
		job.Schedule = cadence
	case p.ScheduleMode == "fixed":
		job.note(NoteSchedule, fmt.Sprintf("%02d:%02d", p.FixedHour, p.FixedMinute))
	default:
		job.note(NoteSchedule, fmt.Sprintf("%d %s", p.IntervalCount, p.IntervalUnit))
	}

	if p.Repo == nil || strings.TrimSpace(p.Repo.URL) == "" {
		job.note(NoteDestination, "")
		return job, nil
	}
	if p.Repo.Encryption != "none" {
		job.note(NoteEncryptionKey, "")
	}
	var notes []Note
	job.Dest, notes = borgDestination(p.Repo.URL)
	job.Notes = append(job.Notes, notes...)
	return job, nil
}

// vortaPresentFiles are the switched on names of exclude_if_present. Vorta
// marks each line [x] or [], and an unmarked line, as older versions wrote
// it, counts as switched on.
func vortaPresentFiles(lines string) []string {
	var names []string
	for _, line := range strings.Split(lines, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[]") {
			continue
		}
		if name := strings.TrimSpace(strings.TrimPrefix(line, "[x]")); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// vortaCadence turns a Vorta schedule into a BombVault cadence. Vorta counts
// an interval from the end of the last backup, so the cadence keeps its
// length and starts on the hour.
func vortaCadence(p vortaProfile) (string, bool) {
	n := p.IntervalCount
	switch {
	case p.ScheduleMode == "fixed" && p.FixedHour >= 0 && p.FixedHour < 24 && p.FixedMinute >= 0 && p.FixedMinute < 60:
		return fmt.Sprintf("daily %02d:%02d", p.FixedHour, p.FixedMinute), true
	case p.ScheduleMode != "interval":
	case p.IntervalUnit == "hours" && n > 0 && n < 24 && 24%n == 0:
		return everyHours(0, 0, n, "*"), true
	case p.IntervalUnit == "minutes" && n > 0 && n < 60 && 60%n == 0:
		return everyMinutes(0, n, "*"), true
	}
	return "", false
}
