package api

import (
	"context"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Across the autumn clock change the later backup carries the smaller wall
// time: 02:10+01:00 comes after 02:30+02:00.
var (
	beforeClockChange = restic.Snapshot{ID: "old", Time: "2026-10-25T02:30:00+02:00"}
	afterClockChange  = restic.Snapshot{ID: "new", Time: "2026-10-25T02:10:00+01:00"}
)

type listedEngine struct {
	ResticEngine
	snaps  []restic.Snapshot
	listed []string
}

func (e *listedEngine) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	return e.snaps, nil
}

func (e *listedEngine) Ls(_ context.Context, _, id string, _ restic.Mode) ([]restic.FileEntry, error) {
	e.listed = append(e.listed, id)
	return nil, nil
}

func tagged(sn restic.Snapshot, tags ...string) restic.Snapshot {
	sn.Tags = tags
	return sn
}

func TestStackRestorePicksTheLaterBackupAcrossAClockChange(t *testing.T) {
	if !betterToRestore(afterClockChange, beforeClockChange) || betterToRestore(beforeClockChange, afterClockChange) {
		t.Error("the stack restore prefers the backup taken first")
	}
}

func TestNewestSnapshotGoesByTheMomentAcrossAClockChange(t *testing.T) {
	if got := newestSnapshot([]restic.Snapshot{beforeClockChange, afterClockChange}); got.ID != "new" {
		t.Errorf("newest = %s, want the one taken after the clock change", got.ID)
	}
}

func TestNewestContainerSnapshotGoesByTheMomentAcrossAClockChange(t *testing.T) {
	eng := &listedEngine{snaps: []restic.Snapshot{
		tagged(afterClockChange, "container:plex"),
		tagged(beforeClockChange, "container:plex"),
	}}
	s := serviceWithContainersRepo(t, eng)

	got, _, _, ok := s.newestSnapshotFor(context.Background(), "plex")
	if !ok || got.ID != "new" {
		t.Errorf("newest = %s (%v), want the one taken after the clock change", got.ID, ok)
	}
}

func TestFolderCheckReadsTheLaterBackupAcrossAClockChange(t *testing.T) {
	eng := &listedEngine{snaps: []restic.Snapshot{
		tagged(afterClockChange, "fileset:docs"),
		tagged(beforeClockChange, "fileset:docs"),
	}}
	s := &Service{store: newTestStore(t), engine: eng}

	s.foldersThatHeldFiles(context.Background(), "rest:http://127.0.0.1/files", restic.Mode{}, store.FileSet{ID: "fs1", Name: "docs"}, []string{"/mnt/user/docs/a"})
	if len(eng.listed) != 1 || eng.listed[0] != "new" {
		t.Errorf("listed %v, want the backup taken after the clock change", eng.listed)
	}
}
