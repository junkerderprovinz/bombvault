package store

import (
	"fmt"
	"path"
	"strings"
)

// ServerSectionRoot is the folder, relative to the host mount, that a fresh
// server install keeps the sections' own repositories in, and
// ServerRestoreFolder the one it restores into. They match the column
// defaults in the schema.
const (
	ServerSectionRoot   = "user/bombvault"
	ServerRestoreFolder = "user/bombvault/restore"
)

// sectionFolders name each section's own repository inside the section root.
var sectionFolders = map[string]string{
	"containers": "container",
	"vms":        "vms",
	"flash":      "flash",
	"config":     "config",
	"files":      "files",
	"zfs":        "zfs",
}

// DefaultSectionPath returns the folder a section writes its own repository
// to on a server unless somebody chose another place, "" for an unknown
// section.
func DefaultSectionPath(domain string) string {
	return SectionPathIn(ServerSectionRoot, domain)
}

// SectionPathIn is a section's own repository inside root, "" for an unknown
// section.
func SectionPathIn(root, domain string) string {
	folder, ok := sectionFolders[domain]
	if !ok {
		return ""
	}
	return path.Join(root, folder)
}

// FillSectionPaths gives every switched-on section without a location its
// folder inside root, as a fresh install would. A section that is off keeps
// what it has, and a location that is set is never touched. It returns the
// sections it filled.
func (s *Settings) FillSectionPaths(root string) []string {
	sections := []struct {
		domain string
		on     bool
		path   *string
	}{
		{"containers", s.ContainersEnabled, &s.ContainersPath},
		{"vms", s.VMsEnabled, &s.VMsPath},
		{"flash", s.FlashEnabled, &s.FlashPath},
		{"config", s.ConfigEnabled, &s.ConfigPath},
		{"files", s.FilesEnabled, &s.FilesPath},
		{"zfs", s.ZFSEnabled, &s.ZFSPath},
	}
	var filled []string
	for _, sec := range sections {
		if sec.on && strings.TrimSpace(*sec.path) == "" {
			*sec.path = SectionPathIn(root, sec.domain)
			filled = append(filled, sec.domain)
		}
	}
	return filled
}

// RepairSectionPaths fills the location of every switched-on section that has
// none with its folder inside root, so an install that switched a section on
// while its location was empty backs up like a fresh one. It returns the
// sections it filled.
func (r *Repo) RepairSectionPaths(root string) ([]string, error) {
	var filled []string
	if _, err := r.MutateSettings(func(cur *Settings) error {
		filled = cur.FillSectionPaths(root)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("RepairSectionPaths: %w", err)
	}
	return filled, nil
}
