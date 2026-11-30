package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// probeEngine lists a fixed snapshot and restores what it is asked for with
// the listed sizes, or with sizeOff bytes more to fake a damaged file.
type probeEngine struct {
	ResticEngine
	entries  []restic.FileEntry
	sizeOff  int64
	restores [][]string
	dumped   []string
	dumpErr  error
	target   string
	calls    []string
	// dumps are whole files DumpRaw hands back instead of an endless stream.
	dumps map[string][]byte
	// lsErr fails the listing, and snaps is what the repository lists then.
	lsErr error
	snaps []restic.Snapshot
	// listed counts the snapshot listings, and read holds the snapshots ls ran on.
	listed int
	read   []string
	// locksLeft counts the dumps cut short while they held a lock. restic
	// dies on the closed pipe without removing its lock.
	locksLeft int
}

func (e *probeEngine) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	e.listed++
	return e.snaps, nil
}

func (e *probeEngine) Unlock(_ context.Context, _ string, removeAll bool, _ restic.Mode) error {
	e.calls = append(e.calls, fmt.Sprintf("Unlock(removeAll=%v)", removeAll))
	return nil
}

func (e *probeEngine) LsStream(_ context.Context, _, snapshotID string, _ restic.Mode, onEntry func(restic.FileEntry)) error {
	e.read = append(e.read, snapshotID)
	if e.lsErr != nil {
		return e.lsErr
	}
	for _, en := range e.entries {
		onEntry(en)
	}
	return nil
}

func (e *probeEngine) RestoreVerify(_ context.Context, _, _ string, files []string, target string, _ restic.Mode) error {
	e.restores = append(e.restores, files)
	e.calls = append(e.calls, "RestoreVerify")
	e.target = target
	sizes := map[string]int64{}
	for _, en := range e.entries {
		sizes[en.Path] = en.Size
	}
	for _, f := range files {
		dst := filepath.Join(target, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(dst, make([]byte, sizes[f]+e.sizeOff), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (e *probeEngine) DumpRaw(_ context.Context, _, _, path string, w io.Writer, m restic.Mode) error {
	e.dumped = append(e.dumped, path)
	if e.dumpErr != nil {
		return e.dumpErr
	}
	if body, ok := e.dumps[path]; ok {
		_, err := w.Write(body)
		return err
	}
	buf := make([]byte, 1<<20)
	for {
		if _, err := w.Write(buf); err != nil {
			if !m.NoLock {
				e.locksLeft++
			}
			return fmt.Errorf("restic dump: %w", err)
		}
	}
}

func newProbeService(t *testing.T, eng *probeEngine) (*Service, store.Target) {
	s, tg, _ := newProbeServiceDB(t, eng)
	return s, tg
}

func newProbeServiceDB(t *testing.T, eng *probeEngine) (*Service, store.Target, *sql.DB) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	st := store.New(db)
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "backups/containers"
	settings.RestoreFolder = "restore"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	// The own folder was set up long before any backup the test makes.
	if _, err := db.Exec(`UPDATE former_own_folders SET left_at = left_at - 3600`); err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "nextcloud"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{store: st, engine: eng, cfg: config.Config{HostMountRoot: t.TempDir()}}
	return s, tg, db
}

func recordBackup(t *testing.T, st *store.Repo, targetID, snapshotID string) {
	t.Helper()
	id, err := st.StartRun(targetID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(id, "success", snapshotID, 10, ""); err != nil {
		t.Fatal(err)
	}
}

func fileEntry(p string, size int64) restic.FileEntry {
	return restic.FileEntry{Path: p, Type: "file", Size: size}
}

func TestProbeSamplerStaysWithinItsLimits(t *testing.T) {
	sampler := newProbeSampler(rand.New(rand.NewPCG(1, 2))) //nolint:gosec // G404: a fixed seed keeps the sample reproducible
	for i := range 5000 {
		sampler.add(fileEntry(fmt.Sprintf("/data/f%05d", i), int64(i)*4096))
	}
	sampler.add(fileEntry("/data/disk.img", 900<<30))
	sampler.add(fileEntry("/data/odd[1].txt", 10))
	sampler.add(restic.FileEntry{Path: "/data", Type: "dir"})

	files, total, big := sampler.pick()
	if len(files) == 0 || len(files) > probeMaxFiles {
		t.Fatalf("sample has %d files, want 1..%d", len(files), probeMaxFiles)
	}
	var sum int64
	for _, f := range files {
		sum += f.Size
		if strings.ContainsAny(f.Path, "[]") {
			t.Fatalf("a path with a glob character was sampled: %s", f.Path)
		}
	}
	if sum != total || total > probeMaxBytes {
		t.Fatalf("sample bytes = %d (reported %d), budget %d", sum, total, probeMaxBytes)
	}
	if big == nil || big.Path != "/data/disk.img" {
		t.Fatalf("the file too big for the sample must be kept for the head read, got %+v", big)
	}
}

func TestItemProbePassesWhenTheSampleComesBackWhole(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{
		fileEntry("/host/user/appdata/nextcloud/config.php", 1200),
		fileEntry("/host/user/appdata/nextcloud/data/db.sqlite", 64<<10),
		{Path: "/host/user/appdata/nextcloud", Type: "dir"},
	}}
	s, tg := newProbeService(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Files != 2 || rec.Trigger != "manual" || rec.SnapshotID != "abcd1234" {
		t.Fatalf("probe = %+v, want a passed manual probe of both files", rec)
	}
	if _, err := os.Stat(eng.target); !os.IsNotExist(err) {
		t.Fatalf("the sandbox must be gone after the probe, stat=%v", err)
	}
	latest, found, err := s.store.LatestItemProbe(tg.ID)
	if err != nil || !found || !latest.OK {
		t.Fatalf("recorded probe = %+v found=%v err=%v", latest, found, err)
	}
}

func TestItemProbeFailsOnAFileThatCameBackWrong(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/data/a.bin", 100)}, sizeOff: 3}
	s, tg := newProbeService(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "came back with 103 bytes") {
		t.Fatalf("probe = %+v, want a failure naming the size that came back", rec)
	}
}

func TestItemProbeReadsTheHeadOfAFileTooBigToRestore(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/domains/win11/vdisk1.img", 80<<30)}}
	s, tg := newProbeService(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Bytes != probeDumpBytes || len(eng.restores) != 0 {
		t.Fatalf("probe = %+v restores=%v, want only the head read", rec, eng.restores)
	}

	eng.dumpErr = errors.New("ciphertext verification failed")
	rec, err = s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK {
		t.Fatal("a head read restic refused must fail the probe")
	}
}

func TestItemProbeLeavesNoLockAfterReadingTheHeadOfABigFile(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/data/big.img", 512<<20)}}
	s, tg := newProbeService(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Bytes != probeDumpBytes {
		t.Fatalf("probe = %+v, want a passed head read", rec)
	}
	if eng.locksLeft != 0 {
		t.Fatalf("the head read left %d lock(s) in the repository", eng.locksLeft)
	}
}

func TestFirstProbeRunsOnceAndOnlyForNewItems(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/data/a.bin", 100)}}
	s, tg := newProbeService(t, eng)
	ctx := context.Background()

	s.firstProbe(ctx, tg.ID)
	if len(eng.restores) != 0 {
		t.Fatal("an item without a backup has nothing to probe")
	}

	recordBackup(t, s.store, tg.ID, "abcd1234")
	s.firstProbe(ctx, tg.ID)
	recordBackup(t, s.store, tg.ID, "ef567890")
	s.firstProbe(ctx, tg.ID)
	if len(eng.restores) != 1 {
		t.Fatalf("probes run = %d, want exactly one after the first backup", len(eng.restores))
	}
	rec, _, _ := s.store.LatestItemProbe(tg.ID)
	if rec.Trigger != "first" || rec.SnapshotID != "abcd1234" {
		t.Fatalf("first probe = %+v", rec)
	}
}

func TestFirstProbeSkipsItemsBackedUpBeforeProbesExisted(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/data/a.bin", 100)}}
	s, tg, db := newProbeServiceDB(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")
	if _, err := db.Exec(`UPDATE runs SET finished_at = 1000 WHERE target_id = ?`, tg.ID); err != nil {
		t.Fatal(err)
	}
	s.firstProbe(context.Background(), tg.ID)
	if len(eng.restores) != 0 {
		t.Fatal("an item first backed up before the update must not be probed on its next backup")
	}
}

func TestQueueFirstProbeIsOffUntilEnabled(t *testing.T) {
	s := &Service{}
	s.queueFirstProbe("abc")
	if len(s.probeQueue) != 0 || s.probeWorking {
		t.Fatal("a Service nobody enabled probes on must not queue any")
	}
}

func TestItemProbeClearsStaleLocksBeforeItReads(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/data/a.bin", 100)}}
	s, tg := newProbeService(t, eng)
	recordBackup(t, s.store, tg.ID, "abcd1234")
	if _, err := s.ProbeItem(context.Background(), tg.ID); err != nil {
		t.Fatal(err)
	}
	if len(eng.calls) < 2 || eng.calls[0] != "Unlock(removeAll=false)" || eng.calls[1] != "RestoreVerify" {
		t.Fatalf("calls = %v, want only stale locks cleared before the restore", eng.calls)
	}
}

// vmProbeService is a probe of VM win11 whose newest backup is a changed-block
// snapshot of one 25-byte disk in 10-byte segments.
func vmProbeService(t *testing.T, segments ...restic.FileEntry) (*Service, *probeEngine, string) {
	t.Helper()
	manifest := `{"version":1,"checkpoint":"bombvault-1","disks":[{"dev":"vda","path":"/domains/win11/vdisk1.img","format":"qcow2","size":25,"segment":10}]}`
	eng := &probeEngine{
		entries: append([]restic.FileEntry{fileEntry("/bombvault-vm.json", int64(len(manifest)))}, segments...),
		dumps:   map[string][]byte{"/bombvault-vm.json": []byte(manifest)},
	}
	s, _ := newProbeService(t, eng)
	vm, err := s.store.UpsertVMTarget(store.VMTarget{Name: "win11", Method: "graceful"})
	if err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, vm.ID, "abcd1234")
	return s, eng, vm.ID
}

func TestItemProbePassesAChangedBlockSnapshotWithEverySegment(t *testing.T) {
	s, eng, id := vmProbeService(t,
		fileEntry("/vda/00000000", 10), fileEntry("/vda/00000001", 10), fileEntry("/vda/00000002", 5))
	rec, err := s.ProbeItem(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !rec.OK || rec.Files != 4 || len(eng.restores) != 1 {
		t.Fatalf("probe = %+v restores=%v, want the segments and the manifest read back", rec, eng.restores)
	}
}

func TestItemProbeFailsAChangedBlockSnapshotMissingASegment(t *testing.T) {
	s, eng, id := vmProbeService(t, fileEntry("/vda/00000000", 10), fileEntry("/vda/00000002", 5))
	rec, err := s.ProbeItem(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "2 of 3 segments") {
		t.Fatalf("probe = %+v, want a failure naming the missing segment", rec)
	}
	if len(eng.restores) != 0 {
		t.Fatalf("a disk that cannot be put back together needs no sample: %v", eng.restores)
	}
}

func TestItemProbeFailsAChangedBlockSnapshotWithAShortSegment(t *testing.T) {
	s, _, id := vmProbeService(t,
		fileEntry("/vda/00000000", 10), fileEntry("/vda/00000001", 4), fileEntry("/vda/00000002", 5))
	rec, err := s.ProbeItem(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "holds 4 bytes, want 10") {
		t.Fatalf("probe = %+v, want a failure naming the short segment", rec)
	}
}

func TestItemProbeOfARemoteRepositoryUnlocksNothingWithoutALock(t *testing.T) {
	eng := &probeEngine{
		entries: []restic.FileEntry{fileEntry("/host/user/appdata/nextcloud/config.php", 1200)},
		snaps:   []restic.Snapshot{{ID: "abcd1234ffffffff"}},
	}
	s, tg := newProbeService(t, eng)
	settings, err := s.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "s3:https://s3.example.com/bucket/containers"
	if err := s.store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, tg.ID, "abcd1234")

	if _, err := s.ProbeItem(context.Background(), tg.ID); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(eng.calls, func(c string) bool { return strings.HasPrefix(c, "Unlock") }) {
		t.Fatalf("calls = %v, want no unlock without a lock in the way", eng.calls)
	}
	if !slices.Contains(eng.calls, "RestoreVerify") {
		t.Fatalf("calls = %v, the probe never read anything back", eng.calls)
	}
}

// movedProbeService is a probe of nextcloud whose own folder moved to a remote
// place without its backups: the last run's snapshot is not listed there.
func movedProbeService(t *testing.T, listed ...restic.Snapshot) (*Service, store.Target) {
	t.Helper()
	eng := &probeEngine{lsErr: errors.New(`restic ls: Fatal: no matching ID found for prefix "abcd1234"`), snaps: listed}
	s, tg := newProbeService(t, eng)
	// The folder moves after the backup, so the move is never stamped in an
	// earlier second than the run.
	recordBackup(t, s.store, tg.ID, "abcd1234")
	settings, err := s.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "s3:https://s3.example.com/bucket/moved"
	if err := s.store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	return s, tg
}

func TestTheFirstProbeOfABackupLeftInTheOldOwnFolderWaitsForTheNextBackup(t *testing.T) {
	s, tg := movedProbeService(t, restic.Snapshot{ID: "ef567890ef567890"})

	out := captureLog(t, func() { s.firstProbe(context.Background(), tg.ID) })

	if _, found, err := s.store.LatestItemProbe(tg.ID); err != nil || found {
		t.Fatalf("probe recorded = %v, %v, want none so the next backup is probed", found, err)
	}
	if !strings.Contains(out, "waits for the next backup") || strings.Contains(out, "no matching ID") {
		t.Fatalf("log = %q, want the wait said plainly without restic's error", out)
	}
}

func TestACheckOfABackupLeftInTheOldOwnFolderSaysToWaitForTheNextBackup(t *testing.T) {
	s, tg := movedProbeService(t)

	if _, err := s.ProbeItem(context.Background(), tg.ID); !errors.Is(err, errProbeSnapshotElsewhere) {
		t.Fatalf("err = %v, want errProbeSnapshotElsewhere", err)
	}
	if _, found, _ := s.store.LatestItemProbe(tg.ID); found {
		t.Fatal("a backup that is not there must not record a failed probe")
	}
}

func TestAProbeThatCannotListABackupTheRepositoryHoldsStillFails(t *testing.T) {
	s, tg := movedProbeService(t, restic.Snapshot{ID: "abcd1234abcd1234"})

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.OK || !strings.Contains(rec.Detail, "list the backup") {
		t.Fatalf("probe = %+v, want the failed listing recorded", rec)
	}
}

// remoteProbeService is a probe of nextcloud backed up once to a remote own
// folder, the run made a minute ago.
func remoteProbeService(t *testing.T, eng *probeEngine) (*Service, store.Target, *sql.DB) {
	t.Helper()
	s, tg, db := newProbeServiceDB(t, eng)
	settings, err := s.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "s3:https://s3.example.com/bucket/containers"
	if err := s.store.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE former_own_folders SET left_at = left_at - 120`); err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, tg.ID, "abcd1234")
	if _, err := db.Exec(`UPDATE runs SET started_at = started_at - 60`); err != nil {
		t.Fatal(err)
	}
	return s, tg, db
}

func moveOwnFolderTo(t *testing.T, s *Service, path string) {
	t.Helper()
	if _, err := s.store.MutateSettings(func(st *store.Settings) error {
		st.ContainersPath = path
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAProbeOfAnUnmovedRemoteFolderReadsTheBackupWithoutListingFirst(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/host/user/appdata/nextcloud/config.php", 1200)}}
	s, tg, _ := remoteProbeService(t, eng)

	if rec, err := s.ProbeItem(context.Background(), tg.ID); err != nil || !rec.OK {
		t.Fatalf("probe = %+v, %v", rec, err)
	}
	if eng.listed != 0 {
		t.Fatalf("listed the repository %d times, want the backup read straight away", eng.listed)
	}
}

func TestAProbeAfterAnOwnFolderMovedWithoutItsBackupsNeverRunsLs(t *testing.T) {
	eng := &probeEngine{lsErr: errors.New("restic ls: Load(<snapshot/abcd1234>, 0, 0) failed: The specified key does not exist.")}
	s, tg, _ := remoteProbeService(t, eng)
	moveOwnFolderTo(t, s, "s3:https://s3.example.com/other/containers")

	out := captureLog(t, func() { s.firstProbe(context.Background(), tg.ID) })

	if len(eng.read) != 0 {
		t.Fatalf("ls ran on %v, want the listing to settle it", eng.read)
	}
	if !strings.Contains(out, "waits for the next backup") {
		t.Fatalf("log = %q, want the wait said plainly", out)
	}
	if _, found, _ := s.store.LatestItemProbe(tg.ID); found {
		t.Fatal("a backup that is not there must not record a probe")
	}
}

func TestAProbeOfABackupMadeInTheSecondTheOwnFolderMovedNeverRunsLs(t *testing.T) {
	eng := &probeEngine{lsErr: errors.New("restic ls: Load(<snapshot/abcd1234>, 0, 0) failed: The specified key does not exist.")}
	s, tg, db := remoteProbeService(t, eng)
	moveOwnFolderTo(t, s, "s3:https://s3.example.com/other/containers")
	if _, err := db.Exec(`UPDATE runs SET started_at = (SELECT MAX(left_at) FROM former_own_folders)`); err != nil {
		t.Fatal(err)
	}

	if _, err := s.ProbeItem(context.Background(), tg.ID); !errors.Is(err, errProbeSnapshotElsewhere) {
		t.Fatalf("err = %v, want the probe to wait for the next backup", err)
	}
	if len(eng.read) != 0 {
		t.Fatalf("ls ran on %v, want the listing to settle it", eng.read)
	}
}

func TestAProbeAfterAnOwnFolderMovedWithItsBackupsReadsTheCopy(t *testing.T) {
	eng := &probeEngine{
		entries: []restic.FileEntry{fileEntry("/host/user/appdata/nextcloud/config.php", 1200)},
		snaps:   []restic.Snapshot{{ID: "c0ffee99c0ffee99", Original: "abcd1234ffffffff"}},
	}
	s, tg, _ := remoteProbeService(t, eng)
	moveOwnFolderTo(t, s, "s3:https://s3.example.com/other/containers")

	rec, err := s.ProbeItem(context.Background(), tg.ID)
	if err != nil || !rec.OK || rec.SnapshotID != "abcd1234" {
		t.Fatalf("probe = %+v, %v, want the backup checked through its copy", rec, err)
	}
	if !slices.Equal(eng.read, []string{"c0ffee99c0ffee99"}) {
		t.Fatalf("ls ran on %v, want the copy", eng.read)
	}
}

func TestTheFirstProbeOfABackupPrunedSinceDoesNotBlameAnOldFolder(t *testing.T) {
	s, tg := newProbeService(t, &probeEngine{})
	snapshots := filepath.Join(s.cfg.HostMountRoot, "backups", "containers", "snapshots")
	if err := os.MkdirAll(snapshots, 0o700); err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, tg.ID, "abcd1234")

	out := captureLog(t, func() { s.firstProbe(context.Background(), tg.ID) })

	if strings.Contains(out, "old own folder") || !strings.Contains(out, "waits for the next backup: the one it was to read has been pruned or deleted since") {
		t.Fatalf("log = %q, want the backup said to be gone, with no old folder in it", out)
	}
	if _, found, err := s.store.LatestItemProbe(tg.ID); err != nil || found {
		t.Fatalf("probe recorded = %v, %v, want none so the next backup is probed", found, err)
	}
}

func TestAProbeOfAFolderOnThisHostAsksItsSnapshotFilesFirst(t *testing.T) {
	eng := &probeEngine{entries: []restic.FileEntry{fileEntry("/host/user/appdata/nextcloud/config.php", 1200)}}
	s, tg := newProbeService(t, eng)
	snapshots := filepath.Join(s.cfg.HostMountRoot, "backups", "containers", "snapshots")
	if err := os.MkdirAll(snapshots, 0o700); err != nil {
		t.Fatal(err)
	}
	recordBackup(t, s.store, tg.ID, "abcd1234")
	if err := os.WriteFile(filepath.Join(snapshots, "abcd1234ffffffff"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if rec, err := s.ProbeItem(context.Background(), tg.ID); err != nil || !rec.OK || eng.listed != 0 {
		t.Fatalf("probe = %+v, %v after %d listings, want the backup read straight away", rec, err, eng.listed)
	}

	recordBackup(t, s.store, tg.ID, "ee11ee11")
	if _, err := s.ProbeItem(context.Background(), tg.ID); !errors.Is(err, errProbeSnapshotGone) {
		t.Fatalf("err = %v, want a backup the folder has no file of to wait", err)
	}
	if slices.Contains(eng.read, "ee11ee11") {
		t.Fatalf("ls ran on %v, want the missing backup left alone", eng.read)
	}
}

func TestAProbeAskedForDuringABackupNamesTheSectionAndTheBackup(t *testing.T) {
	s, tg := newProbeService(t, &probeEngine{})
	recordBackup(t, s.store, tg.ID, "abcd1234")
	s.repoMu = map[string]*sync.Mutex{"containers": {}}
	unlock, ok := s.takeDomainLock("containers", "backup")
	if !ok {
		t.Fatal("the section could not be held for the backup")
	}
	defer unlock()

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/checks/probe/"+tg.ID, nil)
	r.SetPathValue("id", tg.ID)
	(&Handler{svc: s, store: s.store}).handleProbeItem(w, r)
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["ok"] != false || out["code"] != codeDomainBusy || out["domain"] != "containers" || out["busyWith"] != "backup" {
		t.Fatalf("the probe during a backup answered %v", out)
	}
}
