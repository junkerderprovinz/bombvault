package api

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// heldBackup is the newest backup a storage location holds of an entry this
// computer never backed up. Place names a second location and is empty for a
// repository on this computer, which a timeline reads by itself.
type heldBackup struct {
	At    int64  `json:"at"`
	Place string `json:"place,omitempty"`
}

// heldBackups finds the held backups by set name, in the desktop app alone. A
// second location counts with what its last listing found, so none is read for
// a list of entries.
func (s *Service) heldBackups(ctx context.Context, sets []store.FileSet, stamps map[string]store.BackupStamp) (map[string]heldBackup, error) {
	if !s.onDesktop() || !slices.ContainsFunc(sets, func(set store.FileSet) bool { return stamps[set.ID].LastSuccessAt == 0 }) {
		return nil, nil
	}
	own, _, err := s.LatestFileSetBackupTimes(ctx)
	if err != nil {
		return nil, err
	}
	held := make(map[string]heldBackup, len(own))
	for name, at := range own {
		held[name] = heldBackup{At: at}
	}
	targets, err := s.enabledOffsiteTargets("files")
	if err != nil {
		return nil, fmt.Errorf("list the storage locations: %w", err)
	}
	copies, err := s.store.ItemCopiesForDomain("files")
	if err != nil {
		return nil, err
	}
	for _, c := range copies {
		name := strings.TrimPrefix(c.Identity, "fileset:")
		on := slices.ContainsFunc(targets, func(t store.OffsiteTarget) bool { return t.ID == c.TargetID })
		if on && c.LatestSnapshotAt > held[name].At {
			held[name] = heldBackup{At: c.LatestSnapshotAt, Place: offsiteSourcePrefix + c.TargetID}
		}
	}
	return held, nil
}
