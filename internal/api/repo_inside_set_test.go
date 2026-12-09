package api_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestABackupLeavesOutTheRepositoryInsideItsFolderAndSaysSo(t *testing.T) {
	rig := newFirstBackupRig(t)
	set, err := rig.st.CreateFileSet(store.FileSet{Name: "everything", Path: "backups", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rig.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("BackupFileSet = %v", err)
	}

	repo := restic.EscapeGlob(rig.root + "/backups/files")
	if !slices.Contains(rig.eng.lastExcludes, repo) {
		t.Fatalf("excludes = %q, want the repository %s left out", rig.eng.lastExcludes, repo)
	}
	runs, err := rig.st.ListRuns(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "success" || !strings.Contains(runs[0].Error, store.NoteRepoLeftOut+": ") {
		t.Fatalf("runs = %+v, want a successful run that names the folder it left out", runs)
	}
}

func TestABackupOfAFolderInsideItsOwnRepositoryIsRefused(t *testing.T) {
	rig := newFirstBackupRig(t)
	if err := os.MkdirAll(rig.root+"/backups/files/inner", 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rig.root+"/backups/files/inner/a.txt", []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := rig.st.CreateFileSet(store.FileSet{Name: "inner", Path: "backups/files/inner", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rig.svc.BackupFileSet(context.Background(), set.ID); err == nil || !strings.Contains(err.Error(), "inside") {
		t.Fatalf("BackupFileSet = %v, want the folder refused as lying inside its repository", err)
	}
	if len(rig.eng.backedUp) != 0 {
		t.Fatalf("backed up %q from inside the repository", rig.eng.backedUp)
	}
}

func TestABackupLeavesOutTheRepositoryOfAnotherSetInsideItsFolder(t *testing.T) {
	rig := newFirstBackupRig(t)
	markRepo(t, rig.root+"/docs/other")
	if _, err := rig.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "Other", Repo: "docs/other", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	set, err := rig.st.CreateFileSet(store.FileSet{Name: "docs", Path: "docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rig.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("BackupFileSet = %v", err)
	}

	other := restic.EscapeGlob(rig.root + "/docs/other")
	if !slices.Contains(rig.eng.lastExcludes, other) {
		t.Fatalf("excludes = %q, want the other repository %s left out", rig.eng.lastExcludes, other)
	}
	runs, err := rig.st.ListRuns(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "success" || !strings.Contains(runs[0].Error, store.NoteRepoLeftOut+": ") {
		t.Fatalf("runs = %+v, want a successful run that names the folder it left out", runs)
	}
}

// A drive letter that points at another folder than the one the repository
// was made on leaves the repository's path empty there.
func TestABackupNamesNoRepositoryThatIsNotInItsFolder(t *testing.T) {
	rig := newFirstBackupRig(t)
	if _, err := rig.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "Stick", Repo: "docs/repo", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	set, err := rig.st.CreateFileSet(store.FileSet{Name: "docs", Path: "docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := rig.svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("BackupFileSet = %v", err)
	}

	if absent := restic.EscapeGlob(rig.root + "/docs/repo"); slices.Contains(rig.eng.lastExcludes, absent) {
		t.Errorf("excludes = %q, which leave out %s although nothing is there", rig.eng.lastExcludes, absent)
	}
	runs, err := rig.st.ListRuns(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "success" || runs[0].Error != "" {
		t.Fatalf("runs = %+v, want a successful run without a note", runs)
	}
}
