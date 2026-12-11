package api_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// countRelax counts the readable passes over each repository for the rest of
// the test.
func countRelax(t *testing.T) func(repo string) int {
	t.Helper()
	passes, restore := api.CountRepoRelaxForTest()
	t.Cleanup(restore)
	return passes
}

func TestARoundOfThreeContainersRelaxesTheRepositoryOnce(t *testing.T) {
	rig := newFirstBackupRig(t)
	names := []string{"nginx", "redis", "adminer"}
	rig.dock.inspects = map[string]model.Inspect{}
	for _, n := range names {
		src := rig.root + "/appdata/" + n
		if err := os.MkdirAll(src, 0o750); err != nil {
			t.Fatal(err)
		}
		rig.dock.inspects[n] = model.Inspect{
			Name: "/" + n, Image: n + ":latest",
			Mounts: []model.Mount{{Type: "bind", Source: src, Destination: "/config"}},
		}
	}
	passes := countRelax(t)

	if started, err := rig.svc.StartBackupAll(context.Background(), names); !started || err != nil {
		t.Fatalf("batch did not start: %v, %v", started, err)
	}
	waitForBackupDone(t, rig.svc)

	if len(rig.eng.backedUp) != len(names) {
		t.Fatalf("backed up %v, want all three containers", rig.eng.backedUp)
	}
	if got := passes(rig.root + "/backups/containers"); got != 1 {
		t.Fatalf("the repository was made readable %d times in one round, want once at its end", got)
	}
}

func TestARoundOfThreeFileSetsRelaxesTheRepositoryOnce(t *testing.T) {
	rig := newFirstBackupRig(t)
	var ids []string
	for _, n := range []string{"docs", "pics", "music"} {
		if err := os.MkdirAll(rig.root+"/"+n, 0o750); err != nil {
			t.Fatal(err)
		}
		set, err := rig.st.CreateFileSet(store.FileSet{Name: n, Path: n, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, set.ID)
	}
	passes := countRelax(t)

	if started, err := rig.svc.StartBackupFilesAll(context.Background(), ids); !started || err != nil {
		t.Fatalf("batch did not start: %v, %v", started, err)
	}
	waitForBackupDone(t, rig.svc)

	if len(rig.eng.backedUp) != len(ids) {
		t.Fatalf("backed up %v, want all three file sets", rig.eng.backedUp)
	}
	if got := passes(rig.root + "/backups/files"); got != 1 {
		t.Fatalf("the repository was made readable %d times in one round, want once at its end", got)
	}
}

func TestARoundOfThreeVMsRelaxesTheRepositoryAtItsEnd(t *testing.T) {
	svc, eng, st, root := vmZvolTestService(t, fileOnlyVMDomainXML, &zvolTPMSSH{})
	// Without retention no prune runs, so only the round's own pass can relax.
	settings := mustSettings(t, st)
	settings.RetentionKeepLast = 0
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, "backups", "vms")
	passes := countRelax(t)

	round := api.WithBulkReplicateSuppressed(context.Background())
	for _, n := range []string{"plainvm", "win11", "debian"} {
		if _, err := svc.BackupVM(round, n); err != nil {
			t.Fatalf("BackupVM %s: %v", n, err)
		}
	}
	if len(eng.backedUp) != 3 {
		t.Fatalf("backed up %v, want all three VMs", eng.backedUp)
	}
	if got := passes(repo); got != 0 {
		t.Fatalf("the repository was made readable %d times while the round ran, want none before its end", got)
	}
	svc.PruneAfterBulk(context.Background(), "vms")
	if got := passes(repo); got != 1 {
		t.Fatalf("the end of the round made the repository readable %d times, want once", got)
	}
}

func TestASingleBackupRelaxesItsRepositoryAtOnce(t *testing.T) {
	rig := newFirstBackupRig(t)
	passes := countRelax(t)

	if _, err := rig.svc.Backup(context.Background(), "nginx"); err != nil {
		t.Fatal(err)
	}
	if got := passes(rig.root + "/backups/containers"); got != 1 {
		t.Fatalf("a backup by hand made its repository readable %d times, want once", got)
	}
}

// The backup before a restore carries the round's flag to skip its off-site
// copy, but no round end follows it.
func TestABackupBeforeARestoreRelaxesItsRepositoryAtOnce(t *testing.T) {
	rig := newFirstBackupRig(t)
	passes := countRelax(t)

	ctx := api.WithBeforeRestoreForTest(api.WithBulkReplicateSuppressed(context.Background()))
	if _, err := rig.svc.Backup(ctx, "nginx"); err != nil {
		t.Fatal(err)
	}
	if got := passes(rig.root + "/backups/containers"); got != 1 {
		t.Fatalf("the backup before a restore made its repository readable %d times, want once", got)
	}
}
