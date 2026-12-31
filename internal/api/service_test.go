package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/selfrestore"
	"github.com/junkerderprovinz/bombvault/internal/spike"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

func TestServiceEnsureRepoIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)

	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	repo := filepath.Join(dir, "repo")
	mode := restic.Mode{Encrypted: false}

	// First EnsureRepo on an empty dir → Init runs.
	if err := svc.EnsureRepo(context.Background(), repo, mode); err != nil {
		t.Fatalf("ensure repo: %v", err)
	}
	if len(eng.inited) != 1 {
		t.Fatalf("expected 1 init, got %d", len(eng.inited))
	}
	// Simulate restic having created its config marker.
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Second EnsureRepo: config marker present → Init skipped.
	if err := svc.EnsureRepo(context.Background(), repo, mode); err != nil {
		t.Fatalf("ensure repo 2: %v", err)
	}
	if len(eng.inited) != 1 {
		t.Fatalf("expected init skipped second time, got %d inits", len(eng.inited))
	}
}

func TestEnsureRepoReconcilesEncryptionMode(t *testing.T) {
	newSvc := func(t *testing.T, eng *fakeResticEngine) (*api.Service, string) {
		t.Helper()
		dir := t.TempDir()
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		service := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(service.WaitForSamples)
		return service, filepath.Join(dir, "repo")
	}
	enc := restic.Mode{Encrypted: true, Password: "pw"}
	plain := restic.Mode{Encrypted: false}

	t.Run("existing unencrypted, setting now encrypted → mismatch error, no init", func(t *testing.T) {
		no := false
		eng := &fakeResticEngine{existingMode: &no}
		svc, repo := newSvc(t, eng)
		err := svc.EnsureRepo(context.Background(), repo, enc)
		if err == nil {
			t.Fatal("expected a mode-mismatch error, got nil")
		}
		if !strings.Contains(err.Error(), "Encryption") {
			t.Fatalf("error should name the Encryption setting: %v", err)
		}
		if len(eng.inited) != 0 {
			t.Fatalf("must not init on a mode mismatch, got %v", eng.inited)
		}
	})

	t.Run("existing encrypted, setting now unencrypted → mismatch error, no init", func(t *testing.T) {
		yes := true
		eng := &fakeResticEngine{existingMode: &yes}
		svc, repo := newSvc(t, eng)
		err := svc.EnsureRepo(context.Background(), repo, plain)
		if err == nil {
			t.Fatal("expected a mode-mismatch error, got nil")
		}
		if len(eng.inited) != 0 {
			t.Fatalf("must not init on a mode mismatch, got %v", eng.inited)
		}
	})

	// Regression guard: the v2.7.0 attempt broke the default unencrypted setup on
	// the 2nd+ run. A consistent repo must open cleanly and never re-init.
	t.Run("existing unencrypted, setting still unencrypted → ok, no init", func(t *testing.T) {
		no := false
		eng := &fakeResticEngine{existingMode: &no}
		svc, repo := newSvc(t, eng)
		if err := svc.EnsureRepo(context.Background(), repo, plain); err != nil {
			t.Fatalf("consistent unencrypted repo must open cleanly: %v", err)
		}
		if len(eng.inited) != 0 {
			t.Fatalf("must not re-init an existing repo, got %v", eng.inited)
		}
	})

	t.Run("existing encrypted, setting still encrypted → ok, no init", func(t *testing.T) {
		yes := true
		eng := &fakeResticEngine{existingMode: &yes}
		svc, repo := newSvc(t, eng)
		if err := svc.EnsureRepo(context.Background(), repo, enc); err != nil {
			t.Fatalf("consistent encrypted repo must open cleanly: %v", err)
		}
		if len(eng.inited) != 0 {
			t.Fatalf("must not re-init an existing repo, got %v", eng.inited)
		}
	})
}

func TestServiceModeEncryptionOn(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir()}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	mode := svc.ModeFor(s)
	if !mode.Encrypted {
		t.Fatal("expected encrypted mode when EncryptionEnabled")
	}
	if mode.Password != restickey.Derive(cfg.AppKey) {
		t.Fatal("password must be derived from APP_KEY")
	}
}

func TestServiceModeEncryptionOff(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir()}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	mode := svc.ModeFor(s)
	if mode.Encrypted {
		t.Fatal("expected non-encrypted mode when EncryptionEnabled is off")
	}
	if mode.Password != "" {
		t.Fatal("password must be empty when encryption off")
	}
}

func TestDownloadFlashZip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: dir, DataDir: dir, FlashDir: "/host/boot"}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashPath = "backups/flash"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}, {ID: "cccc3333dddd4444"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	t.Run("latest resolves to newest and streams zip bytes", func(t *testing.T) {
		var buf bytes.Buffer
		var resolved string
		if err := svc.DownloadFlashZip(context.Background(), "latest", "", func(id, _, _ string) { resolved = id }, &buf); err != nil {
			t.Fatal(err)
		}
		if resolved != "cccc3333dddd4444" {
			t.Fatalf("expected newest id resolved, got %q", resolved)
		}
		if buf.Len() == 0 {
			t.Fatal("expected zip bytes to be streamed")
		}
	})

	t.Run("unknown id is rejected before any bytes or headers", func(t *testing.T) {
		var buf bytes.Buffer
		called := false
		err := svc.DownloadFlashZip(context.Background(), "deadbeef", "", func(_, _, _ string) { called = true }, &buf)
		if err == nil {
			t.Fatal("expected an error for an unknown snapshot id")
		}
		if called {
			t.Fatal("onResolved must not fire for an unknown id (headers would be wrongly committed)")
		}
		if buf.Len() != 0 {
			t.Fatal("no bytes may be written on a validation failure")
		}
	})
}

func TestBackupFlashReplicatesOffsite(t *testing.T) {
	mk := func(offsite string) (*fakeResticEngine, error) {
		dir := t.TempDir()
		root := filepath.ToSlash(dir)
		flashDir := root + "/boot"
		if err := os.MkdirAll(flashDir, 0o750); err != nil {
			t.Fatal(err)
		}
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, FlashDir: flashDir}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FlashPath = "backups/flash"
		s.FlashOffsite = offsite
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)
		_, err := svc.BackupFlash(context.Background())
		return eng, err
	}

	t.Run("copies to off-site when configured", func(t *testing.T) {
		eng, err := mk("backups/flash-offsite")
		if err != nil {
			t.Fatal(err)
		}
		if len(eng.copied) != 1 {
			t.Fatalf("expected exactly one off-site copy, got %v", eng.copied)
		}
	})

	t.Run("no copy when off-site is blank", func(t *testing.T) {
		eng, err := mk("")
		if err != nil {
			t.Fatal(err)
		}
		if len(eng.copied) != 0 {
			t.Fatalf("expected no off-site copy, got %v", eng.copied)
		}
	})
}

// TestBackupFileSet pins the files-domain backup path (#62): backing up a file
// set drives engine.Backup against the files repo with the set's resolved
// source dir, the fileset:<Name> tag (the ONLY snapshot↔set link — files has
// no defs dir), and the set's excludes passed through verbatim — and records a
// successful run against the set's stable id (runs.target_id = file_sets.id).
func TestBackupFileSet(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"
	if err := os.MkdirAll(srcDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Excludes: []string{"*.tmp", "cache/**"}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	sum, err := svc.BackupFileSet(context.Background(), set.ID)
	if err != nil {
		t.Fatalf("BackupFileSet: %v", err)
	}
	if sum.SnapshotID != "deadbeef12345678" {
		t.Fatalf("snapshot id: %q", sum.SnapshotID)
	}
	if len(eng.backedUp) != 1 || eng.backedUp[0] != root+"/backups/files" {
		t.Fatalf("expected one backup into the files repo, got %v", eng.backedUp)
	}
	if len(eng.lastPaths) != 1 || eng.lastPaths[0] != srcDir {
		t.Fatalf("expected the set's resolved source dir, got %v", eng.lastPaths)
	}
	if len(eng.lastTags) != 1 || eng.lastTags[0] != "fileset:docs" {
		t.Fatalf("expected tag fileset:docs, got %v", eng.lastTags)
	}
	if len(eng.lastExcludes) != 2 || eng.lastExcludes[0] != "*.tmp" || eng.lastExcludes[1] != "cache/**" {
		t.Fatalf("expected the set's excludes passed through, got %v", eng.lastExcludes)
	}
	run, err := st.LastRunForTarget(set.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run == nil || run.Status != "success" {
		t.Fatalf("expected a successful run recorded against the set id, got %+v", run)
	}
}

// TestBackupFileSetSelectedPaths pins the backup-time compile of a tree-written
// selection (Phase 4, D-05): the stored flat set compiles at the single site
// (BackupFileSet) into maximal-root positionals plus derived --exclude patterns
// for the stored exclusion branches, mirroring the container line at the
// container BackupDeps literal. The selection here is seeded through the store
// setter directly — the PATCH boundary does not exist until plan 02.
func TestBackupFileSetSelectedPaths(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"

	t.Run("multi-root selection compiles to the maximal root only", func(t *testing.T) {
		if err := os.MkdirAll(srcDir, 0o750); err != nil {
			t.Fatal(err)
		}
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FilesPath = "backups/files"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		// A redundant descendant rides along in the stored list (as it would
		// through any writer that bypasses normalization) — the maximal prune
		// still happens at this compile, through the shared selection helpers;
		// there is no second pruning site.
		if err := st.SetFileSetSelectedPaths(set.ID, []string{srcDir, srcDir + "/child"}); err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)

		if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
			t.Fatalf("BackupFileSet: %v", err)
		}
		if len(eng.lastPaths) != 1 || eng.lastPaths[0] != srcDir {
			t.Fatalf("expected the maximal root only, got %v", eng.lastPaths)
		}
	})

	t.Run("disjoint branches compile to two positionals in canonical order", func(t *testing.T) {
		for _, branch := range []string{"a", "b"} {
			if err := os.MkdirAll(filepath.Join(srcDir, branch), 0o750); err != nil {
				t.Fatal(err)
			}
		}
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FilesPath = "backups/files"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		// Stored out of canonical order on purpose: the compile is deterministic
		// (same stored set → same positional list in the same order), so snapshot
		// Paths are reproducible across saves, reloads, and restarts.
		if err := st.SetFileSetSelectedPaths(set.ID, []string{srcDir + "/b", srcDir + "/a"}); err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)

		if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
			t.Fatalf("BackupFileSet: %v", err)
		}
		want := []string{srcDir + "/a", srcDir + "/b"}
		if len(eng.lastPaths) != 2 || eng.lastPaths[0] != want[0] || eng.lastPaths[1] != want[1] {
			t.Fatalf("expected canonical order %v, got %v", want, eng.lastPaths)
		}
	})

	t.Run("stored exclusion branch rides the argv as a derived exclude", func(t *testing.T) {
		if err := os.MkdirAll(srcDir, 0o750); err != nil {
			t.Fatal(err)
		}
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FilesPath = "backups/files"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Excludes: []string{"*.tmp", "cache/**"}, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		// Same shape as the container compile (service.go, BackupDeps literal):
		// user-owned exclude patterns stay first, the selection-derived tail
		// enforces the stored exclusion branch strictly below the included root.
		if err := st.SetFileSetSelectedPaths(set.ID, []string{srcDir, "!" + srcDir + "/transcoding"}); err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)

		if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
			t.Fatalf("BackupFileSet: %v", err)
		}
		if len(eng.lastPaths) != 1 || eng.lastPaths[0] != srcDir {
			t.Fatalf("expected the included root as the only positional, got %v", eng.lastPaths)
		}
		wantExcludes := []string{"*.tmp", "cache/**", srcDir + "/transcoding"}
		if len(eng.lastExcludes) != 3 || eng.lastExcludes[0] != wantExcludes[0] || eng.lastExcludes[1] != wantExcludes[1] || eng.lastExcludes[2] != wantExcludes[2] {
			t.Fatalf("expected user excludes first then the derived branch, got %v", eng.lastExcludes)
		}
		if len(eng.lastTags) != 1 || eng.lastTags[0] != "fileset:docs" {
			t.Fatalf("expected tag fileset:docs, got %v", eng.lastTags)
		}
	})

	t.Run("entries under an edited-away root are never emitted (stale-root re-anchor)", func(t *testing.T) {
		// A selection saved while the set's Path pointed at data/old, followed
		// by a Path edit to data/docs (allowed — only a rename is refused once
		// backups exist): the compile must re-anchor every entry against the
		// FRESHLY resolved root, so the stale entries are filtered and the
		// backup covers exactly the set's current root — never a positional
		// outside the set's declared scope (threat T-04-01, RESEARCH Pitfall 2
		// layer 2; the PATCH-time clear rule is plan 02 and layers on top).
		oldSrc := root + "/data/old"
		if err := os.MkdirAll(srcDir, 0o750); err != nil {
			t.Fatal(err)
		}
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FilesPath = "backups/files"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/old", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		// Seeded through the store setter directly — the PATCH boundary that
		// would clear on a path edit does not exist until plan 02, so the rows
		// stay stale in storage. This is exactly the state the compile must
		// survive defensively.
		if err := st.SetFileSetSelectedPaths(set.ID, []string{oldSrc, oldSrc + "/sub"}); err != nil {
			t.Fatal(err)
		}
		set.Path = "data/docs"
		if err := st.UpdateFileSet(set); err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)

		if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
			t.Fatalf("BackupFileSet: %v", err)
		}
		if len(eng.lastPaths) != 1 || eng.lastPaths[0] != srcDir {
			t.Fatalf("expected exactly the resolved NEW root %q, got %v (stale-root positionals must never be emitted)", srcDir, eng.lastPaths)
		}
	})
}

// TestBackupFileSetMissingSourceRecordsFailedRun pins the pre-flight guard: a
// file set whose source folder does not exist under the host mount fails with
// a clear "source path not found" error BEFORE any restic call — and records a
// failed run against the set's id so a scheduled backup of a vanished folder
// surfaces in Run History instead of failing invisibly.
func TestBackupFileSetMissingSourceRecordsFailedRun(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "gone", Path: "data/vanished", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	_, err = svc.BackupFileSet(context.Background(), set.ID)
	if err == nil {
		t.Fatal("expected an error for a missing source path")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error should say the source path was not found, got %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("no restic backup may run for a missing source, got %v", eng.backedUp)
	}
	if len(eng.inited) != 0 {
		t.Fatalf("the files repo must not be initialised for a missing source, got %v", eng.inited)
	}
	run, rErr := st.LastRunForTarget(set.ID)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if run == nil || run.Status != "failed" {
		t.Fatalf("expected a failed run recorded against the set id, got %+v", run)
	}
}

// TestBackupFileSetEmptySourceWithHistoryFailsRun: an empty source must not
// succeed for a set with history, or keep-N retention would age the real
// snapshots out. The guard fires before any restic call.
func TestBackupFileSetEmptySourceWithHistoryFailsRun(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"
	if err := os.MkdirAll(srcDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	s.RetentionKeepLast = 1 // a policy is configured, so a real run would forget something
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// initWritesConfig leaves a config marker on disk; without it the guard's
	// listing would see a missing repository and never reach eng.snaps.
	eng := &fakeResticEngine{initWritesConfig: true, snaps: []restic.Snapshot{
		{ID: "cafefeed12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{srcDir}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	_, err = svc.BackupFileSet(context.Background(), set.ID)
	if err == nil {
		t.Fatal("expected an error for an empty source with existing history")
	}
	if !strings.Contains(err.Error(), "no files") {
		t.Fatalf("error should say the source has no files, got %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("no restic backup may run for an empty source with history, got %v", eng.backedUp)
	}
	if len(eng.forgetTags) != 0 || len(eng.prunedRepos) != 0 {
		t.Fatalf("retention must not run, got forgetTags=%v prunedRepos=%v", eng.forgetTags, eng.prunedRepos)
	}
	run, rErr := st.LastRunForTarget(set.ID)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if run == nil || run.Status != "failed" {
		t.Fatalf("expected a failed run recorded against the set id, got %+v", run)
	}
}

// TestBackupFileSetEmptySourceFirstBackupAllowed: a first backup of an empty
// folder has no history to age out, so it runs.
func TestBackupFileSetEmptySourceFirstBackupAllowed(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"
	if err := os.MkdirAll(srcDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	s.RetentionKeepLast = 1 // proves retention runs here, unlike the refused case above
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{} // no pre-existing snapshots: first-ever backup
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
		t.Fatalf("a first-ever backup of an empty folder must be allowed, got %v", err)
	}
	if len(eng.backedUp) != 1 {
		t.Fatalf("expected the backup to run, got %v", eng.backedUp)
	}
	if len(eng.forgetTags) == 0 {
		t.Fatalf("expected retention to run after a successful backup, got forgetTags=%v", eng.forgetTags)
	}
}

// TestBackupFileSetUnreadableSourceWithHistoryFailsRun: an unreadable source
// (EACCES, ESTALE, a dropped share) fails like an empty one when the set has
// history, instead of letting restic record an effectively empty snapshot.
func TestBackupFileSetUnreadableSourceWithHistoryFailsRun(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"
	if err := os.MkdirAll(srcDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	s.RetentionKeepLast = 1
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{initWritesConfig: true, snaps: []restic.Snapshot{
		{ID: "cafefeed12345678", Time: "2026-07-14T00:00:00Z", Tags: []string{"fileset:docs"}, Paths: []string{srcDir}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	readErr := errors.New("read docs: input/output error")
	defer api.SetFileSetSourceWalk(func(string, fs.WalkDirFunc) error { return readErr })()

	_, err = svc.BackupFileSet(context.Background(), set.ID)
	if err == nil {
		t.Fatal("expected an error for an unreadable source with existing history")
	}
	if !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("error should say the source could not be read, got %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("no restic backup may run for an unreadable source with history, got %v", eng.backedUp)
	}
	if len(eng.forgetTags) != 0 || len(eng.prunedRepos) != 0 {
		t.Fatalf("retention must not run, got forgetTags=%v prunedRepos=%v", eng.forgetTags, eng.prunedRepos)
	}
	run, rErr := st.LastRunForTarget(set.ID)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if run == nil || run.Status != "failed" {
		t.Fatalf("expected a failed run recorded against the set id, got %+v", run)
	}
}

// TestBackupFileSetHistoryListingFailureCountsAsHistory: when the guard cannot
// list the set's snapshots it assumes history and refuses an empty source.
func TestBackupFileSetHistoryListingFailureCountsAsHistory(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	srcDir := root + "/data/docs"
	if err := os.MkdirAll(srcDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(root, "backups/files")
	if err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{initWritesConfig: true}
	eng.snapsErrFor = map[string]error{repo: errors.New("boom: repo unreadable")}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	_, err = svc.BackupFileSet(context.Background(), set.ID)
	if err == nil {
		t.Fatal("expected an error: an empty source with an unreadable history listing must refuse")
	}
	if !strings.Contains(err.Error(), "no files") {
		t.Fatalf("error should say the source has no files, got %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("no restic backup may run when history could not be checked, got %v", eng.backedUp)
	}
}

// fileSetFilesRestoreService builds a service with an initialised files repo, a
// "docs" file set (source data/docs) whose fileset:docs snapshot ("aaaa1111",
// backed-up root <root>/data/docs) sits in the fake engine, plus a foreign
// snapshot ("bbbb2222", fileset:other): the shared setup for the selective
// file-set restore tests (#65). Returns the service, store, the set id and the
// resolved host mount root.
func fileSetFilesRestoreService(t *testing.T, eng *fakeResticEngine) (*api.Service, *store.Repo, string, string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FilesPath = "backups/files"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the files repo initialised so SnapshotsFileSet reaches the engine.
	repo := filepath.Join(dir, "backups", "files")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"fileset:docs"}, Paths: []string{root + "/data/docs"}},
		{ID: "bbbb2222", Tags: []string{"fileset:other"}}, // foreign set — must be refused
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st, set.ID, root
}

// The folders above a set's own path are in the listing, and a pick among them
// is refused, so the listing names the folder a pick has to lie in.
func TestAFileSetListingNamesTheFolderAPickHasToLieIn(t *testing.T) {
	eng := &fakeResticEngine{lsEntries: []restic.FileEntry{{Path: "/data", Type: "dir"}, {Path: "/data/docs/a.txt", Type: "file"}}}
	svc, _, setID, root := fileSetFilesRestoreService(t, eng)

	_, within, err := svc.ListSnapshotFilesFileSet(context.Background(), setID, "aaaa1111", "local")
	if err != nil {
		t.Fatal(err)
	}
	if within != root+"/data/docs" {
		t.Errorf("the listing names %q as the folder to pick in, want the set's own %q", within, root+"/data/docs")
	}
	if _, _, err := svc.StartRestoreFileSetFiles(context.Background(), setID, "local", "aaaa1111", []string{root + "/data"}, "restore/out", true); err == nil || !strings.Contains(err.Error(), "outside the file set snapshot") {
		t.Errorf("a pick above that folder was not refused: %v", err)
	}
}

// TestListSnapshotFilesFileSet pins the selective-restore file listing (#65): a
// set can list the files of ITS OWN snapshot, a bad snapshot id is rejected
// before any restic call, and another set's snapshot cannot be listed through
// this set's route (tag-scoped ownership check).
func TestListSnapshotFilesFileSet(t *testing.T) {
	eng := &fakeResticEngine{lsEntries: []restic.FileEntry{{Path: "/data/docs/a.txt", Type: "file"}}}
	svc, _, setID, _ := fileSetFilesRestoreService(t, eng)
	ctx := context.Background()

	if files, _, err := svc.ListSnapshotFilesFileSet(ctx, setID, "aaaa1111", "local"); err != nil || len(files) != 1 {
		t.Fatalf("own snapshot must list files: files=%v err=%v", files, err)
	}
	if _, _, err := svc.ListSnapshotFilesFileSet(ctx, setID, "not-hex!", "local"); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
	if _, _, err := svc.ListSnapshotFilesFileSet(ctx, setID, "bbbb2222", "local"); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}
}

// TestRestoreFileSetFilesGuards pins the selective-restore validation (#65): it
// is confirm-gated, rejects a bad snapshot id and an empty selection, refuses a
// foreign snapshot, refuses a to-folder selection that escapes the snapshot
// subtree AND an in-place selection that escapes the host mount, and refuses a
// target folder that escapes the mount — all synchronously (no goroutine, no
// restic) so a bad request fails right away.
func TestRestoreFileSetFilesGuards(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, _, setID, root := fileSetFilesRestoreService(t, eng)
	ctx := context.Background()
	fileA := root + "/data/docs/reports/2024.pdf"

	// Not confirmed → refused (ErrNotConfirmed, no goroutine).
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", []string{fileA}, "user/restore/docs", false); !errors.Is(err, backup.ErrNotConfirmed) || started {
		t.Fatalf("expected ErrNotConfirmed, got err=%v started=%v", err, started)
	}
	// Bad snapshot id.
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "not-hex!", []string{fileA}, "user/restore/docs", true); !errors.Is(err, backup.ErrInvalidSnapshotID) || started {
		t.Fatalf("expected ErrInvalidSnapshotID, got err=%v started=%v", err, started)
	}
	// Empty selection.
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", nil, "user/restore/docs", true); err == nil || started {
		t.Fatalf("expected an error for an empty selection, got err=%v started=%v", err, started)
	}
	// A foreign set's snapshot must not be restorable through this set's route.
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "bbbb2222", []string{fileA}, "user/restore/docs", true); err == nil || !strings.Contains(err.Error(), "does not belong") || started {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}
	// A to-folder selection outside the snapshot's subtree is a traversal attempt.
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", []string{root + "/etc/passwd"}, "user/restore/docs", true); err == nil || !strings.Contains(err.Error(), "outside the file set snapshot") || started {
		t.Fatalf("expected a subtree-containment error, got err=%v started=%v", err, started)
	}
	// An in-place selection escaping the host mount is refused (empty target = in place).
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", []string{"/etc/passwd"}, "", true); err == nil || !strings.Contains(err.Error(), "outside the backup mount") || started {
		t.Fatalf("expected an in-place containment error, got err=%v started=%v", err, started)
	}
	// A target folder escaping the host mount (../) is refused by the guard.
	if _, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", []string{fileA}, "../escape", true); err == nil || started {
		t.Fatalf("expected a containment error for a target escaping the mount, got err=%v started=%v", err, started)
	}
	if len(eng.restored) != 0 {
		t.Fatalf("no restore must have run on a rejected request, got %v", eng.restored)
	}
}

// TestRestoreFileSetFilesRestores pins the happy path of the selective restore
// into a folder: the selections are restored from the folder they share with
// the include relative to it, so they land at <target>/<rel> and not nested
// under /host/user/..., the target dir is created, and a successful run is
// recorded against the set id.
func TestRestoreFileSetFilesRestores(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st, setID, root := fileSetFilesRestoreService(t, eng)
	ctx := context.Background()
	fileA := root + "/data/docs/reports/2024.pdf"
	dirB := root + "/data/docs/photos"
	shared := root + "/data/docs"

	target, started, err := svc.StartRestoreFileSetFiles(ctx, setID, "local", "aaaa1111", []string{fileA, dirB}, "user/restore/docs", true)
	if err != nil || !started {
		t.Fatalf("to-folder selective restore: err=%v started=%v", err, started)
	}
	wantTarget := root + "/user/restore/docs"
	if target != wantTarget {
		t.Fatalf("resolved target = %q, want %q", target, wantTarget)
	}
	if _, statErr := os.Stat(wantTarget); statErr != nil {
		t.Fatalf("target dir must be created after containment passes: %v", statErr)
	}
	waitForBackupDone(t, svc)
	if len(eng.restored) != 2 ||
		!strings.Contains(eng.restored[0], "aaaa1111:"+shared+"|/reports/2024.pdf->"+wantTarget) ||
		!strings.Contains(eng.restored[1], "aaaa1111:"+shared+"|/photos->"+wantTarget) {
		t.Fatalf("expected both selections restored below %s, got %v", shared, eng.restored)
	}
	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	var restoreRun *store.Run
	for i := range runs {
		if runs[i].TargetID == setID && runs[i].Kind == "restore" {
			restoreRun = &runs[i]
			break
		}
	}
	if restoreRun == nil || restoreRun.Status != "success" {
		t.Fatalf("expected a successful restore run recorded against the set id, got %+v", restoreRun)
	}
}

// TestSnapshotsFlashRemoteOffsiteLists pins the fix for the off-site view being
// wrongly empty: a REMOTE off-site repo must be listed directly (no local
// config-file stat, which always fails for rest:/s3:/… and returned nil before).
func TestSnapshotsFlashRemoteOffsiteLists(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir(), FlashDir: "/host/boot"}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashPath = "backups/flash"
	s.FlashOffsite = "rest:http://nas:8000/flash" // remote off-site repo
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	got, err := svc.SnapshotsFlash(context.Background(), "offsite")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("a remote off-site repo must be listed (not short-circuited to empty), got %d", len(got))
	}
}

// TestContainerMountsNoPhantomAppdata pins the fix for stateless containers
// showing a non-existent /mnt/user/appdata/<name> as a selected folder.
func TestContainerMountsNoPhantomAppdata(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, HostSourceRoot: "/mnt"}
	st := newMemStore(t)
	mustSettings(t, st)
	// A stateless container: no appdata bind mount, and no conventional appdata
	// folder exists on disk.
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/stateless", Image: "x:latest"}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	mounts, custom, _, _, err := svc.ContainerMounts(context.Background(), "stateless")
	if err != nil {
		t.Fatal(err)
	}
	if len(custom) != 0 {
		t.Fatalf("a stateless container must not show a phantom appdata folder, got custom=%v", custom)
	}
	for _, m := range mounts {
		if m.Selected {
			t.Fatalf("no mount should be auto-selected for a stateless container, got %+v", m)
		}
	}
}

func TestOffsiteScheduleDecouplesFromBackup(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	flashDir := root + "/boot"
	if err := os.MkdirAll(flashDir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, FlashDir: flashDir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashPath = "backups/flash"
	s.FlashOffsite = "backups/flash-offsite"
	s.FlashOffsiteSchedule = "weekly Sun 03:00" // separate schedule → not after every backup
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	flashRepo := filepath.Join(dir, "backups", "flash")
	if err := os.MkdirAll(flashRepo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flashRepo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.BackupFlash(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(eng.copied) != 0 {
		t.Fatalf("with a separate off-site schedule, backup must NOT replicate, got %v", eng.copied)
	}

	// The scheduled/on-demand path replicates explicitly.
	if err := svc.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatal(err)
	}
	if len(eng.copied) != 1 {
		t.Fatalf("ReplicateOffsite must copy once, got %v", eng.copied)
	}
}

// TestReplicateOffsiteAppliesOffsiteRetention pins that a replication applies the
// SEPARATE off-site retention policy to the off-site repo after copying — but only
// when that policy is set (so an off-site repo defaults to keep-everything).
func TestReplicateOffsiteAppliesOffsiteRetention(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashPath = "backups/flash"
	s.FlashOffsite = "backups/flash-offsite"

	// First: NO off-site policy → copy only, no off-site prune.
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	flashRepo := filepath.Join(dir, "backups", "flash")
	if err := os.MkdirAll(flashRepo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(flashRepo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	if err := svc.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatal(err)
	}
	if len(eng.copied) != 1 || len(eng.prunedRepos) != 0 {
		t.Fatalf("no off-site policy → copy only, got copied=%v prunedRepos=%v", eng.copied, eng.prunedRepos)
	}

	// Now set an off-site policy → replication also prunes the off-site repo.
	s.OffsiteRetentionKeepDaily = 14
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng2 := &fakeResticEngine{}
	svc2 := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng2)
	t.Cleanup(svc2.WaitForSamples)
	if err := svc2.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatal(err)
	}
	if len(eng2.copied) != 1 || len(eng2.prunedRepos) != 1 {
		t.Fatalf("off-site policy set → copy + off-site retention, got copied=%v prunedRepos=%v", eng2.copied, eng2.prunedRepos)
	}
}

// TestReplicateOffsiteImmutableSkipsRetention pins the append-only behaviour:
// with the domain's off-site immutable flag set, a replication still runs Copy
// but NEVER applies the off-site retention policy (no ForgetPolicy against the
// off-site repo) — retention is enforced far-side.
func TestReplicateOffsiteImmutableSkipsRetention(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashPath = "backups/flash"
	s.FlashOffsite = "backups/flash-offsite"
	s.OffsiteRetentionKeepDaily = 14 // an off-site policy IS set…
	s.FlashOffsiteImmutable = true   // …but the repo is append-only
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatal(err)
	}
	if len(eng.copied) != 1 {
		t.Fatalf("immutable off-site must still replicate (Copy), got %v", eng.copied)
	}
	if len(eng.prunedRepos) != 0 {
		t.Fatalf("immutable off-site must NOT be pruned (ForgetPolicy), got %v", eng.prunedRepos)
	}
}

// offsiteReplTestService builds a service with a flash LOCAL repo and a remote
// (rest:) off-site repo, ready for ReplicateOffsite. A remote off-site keeps
// localRepoMissing false so the post-copy stats sample actually runs.
func offsiteReplTestService(t *testing.T, eng *fakeResticEngine) (*api.Service, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.FlashEnabled = true
	s.FlashPath = "backups/flash"
	s.FlashOffsite = "rest:http://192.168.1.2:8000/flash"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Flash's own repo, as an earlier backup would have left it: a domain
	// whose local repo was never created has nothing to replicate off site.
	repo := filepath.Join(dir, "backups", "flash")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st
}

// TestReplicateOffsiteRecordsRunOK pins that a successful replication persists an
// off-site run with ok=true, a finish timestamp and no error text.
func TestReplicateOffsiteRecordsRunOK(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st := offsiteReplTestService(t, eng)
	if err := svc.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatalf("ReplicateOffsite: %v", err)
	}
	run, found, err := st.LatestOffsiteRun("flash")
	if err != nil || !found {
		t.Fatalf("expected a recorded off-site run, found=%v err=%v", found, err)
	}
	if !run.OK {
		t.Fatalf("a successful replication must record ok=true, got %+v", run)
	}
	if run.Error != "" {
		t.Fatalf("a successful run must record no error, got %q", run.Error)
	}
	if run.FinishedAt == 0 {
		t.Fatalf("a finished run must carry a finish timestamp, got %+v", run)
	}
}

// TestReplicateOffsiteRecordsRunFailure pins that a failed copy still records a
// run — with ok=false and the scrubbed error text.
func TestReplicateOffsiteRecordsRunFailure(t *testing.T) {
	eng := &fakeResticEngine{copyErr: errors.New("copy exploded")}
	svc, st := offsiteReplTestService(t, eng)
	if err := svc.ReplicateOffsite(context.Background(), "flash"); err == nil {
		t.Fatal("a failed copy must surface the error")
	}
	run, found, gerr := st.LatestOffsiteRun("flash")
	if gerr != nil || !found {
		t.Fatalf("a failed replication must still record a run, found=%v err=%v", found, gerr)
	}
	if run.OK {
		t.Fatalf("a failed replication must record ok=false, got %+v", run)
	}
	if !strings.Contains(run.Error, "copy exploded") {
		t.Fatalf("the recorded run must carry the scrubbed error text, got %q", run.Error)
	}
}

// TestReplicateOffsiteSamplesOffsiteStats pins that a successful replication
// samples the off-site repo size (via CollectStatsAsync) — proven by a repo_stats
// row for source="offsite" appearing after the copy.
func TestReplicateOffsiteSamplesOffsiteStats(t *testing.T) {
	// A non-empty snapshot list lets the async sampler record a repo_stats row.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc, st := offsiteReplTestService(t, eng)
	if err := svc.ReplicateOffsite(context.Background(), "flash"); err != nil {
		t.Fatalf("ReplicateOffsite: %v", err)
	}
	// The sample runs in a detached goroutine; poll briefly for it to land.
	found := false
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if _, ok, err := st.LatestRepoStat("flash", "offsite"); err == nil && ok {
			found = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		t.Fatal("a successful replication must sample the off-site repo size (CollectStatsAsync)")
	}
}

// TestDomainStatusScorecard pins the ransomware-protection scorecard fields on
// DomainStatus: a configured+immutable domain with a fresh PROTECTED tamper test
// and a successful replication is green; a domain with NO off-site is red; a
// configured+immutable domain whose tamper test FAILED is red.
func TestDomainStatusScorecard(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	// containers: enabled, immutable off-site, fresh PROTECTED tamper → green.
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	s.ContainersOffsiteImmutable = true
	// vms: enabled, NO off-site → red.
	s.VMsEnabled = true
	// flash: enabled, immutable off-site, but the tamper test FAILED → red.
	s.FlashEnabled = true
	s.FlashOffsite = "rest:http://192.168.1.2:8000/flash"
	s.FlashOffsiteImmutable = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTamperTest("containers", true, ""); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTamperTest("flash", false, "server would have deleted (404)"); err != nil {
		t.Fatal(err)
	}
	// A successful off-site replication for containers so LastReplication* is set.
	id, err := st.RecordOffsiteRun("containers", 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOffsiteRun(id, true, ""); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	byDomain := map[string]api.DomainStatusEntry{}
	for _, d := range statuses {
		byDomain[d.Domain] = d
	}

	c := byDomain["containers"]
	if !c.OffsiteConfigured || !c.OffsiteImmutable {
		t.Fatalf("containers should be configured+immutable, got %+v", c)
	}
	if !c.LastTamperOK || c.LastTamperAt == 0 {
		t.Fatalf("containers tamper should be OK + stamped, got %+v", c)
	}
	if !c.LastReplicationOK || c.LastReplicationAt != 1700000000 {
		t.Fatalf("containers replication should be OK + stamped at 1700000000, got %+v", c)
	}
	if c.Protection != "green" {
		t.Fatalf("containers should be green, got %q", c.Protection)
	}

	v := byDomain["vms"]
	if v.OffsiteConfigured {
		t.Fatalf("vms should have no off-site, got %+v", v)
	}
	if v.Protection != "red" {
		t.Fatalf("vms (no off-site) should be red, got %q", v.Protection)
	}

	f := byDomain["flash"]
	if f.LastTamperOK || f.LastTamperAt == 0 {
		t.Fatalf("flash tamper should be recorded as failed + stamped, got %+v", f)
	}
	if f.Protection != "red" {
		t.Fatalf("flash (tamper failed) should be red, got %q", f.Protection)
	}
}

// TestDomainStatusScorecardDisabled pins that a disabled domain carries no
// protection posture (Protection == "") so the dashboard shows nothing for it.
func TestDomainStatusScorecardDisabled(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	// Explicitly disable every domain (containers defaults to enabled).
	s := mustSettings(t, st)
	s.ContainersEnabled = false
	s.VMsEnabled = false
	s.FlashEnabled = false
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	for _, d := range statuses {
		if d.Protection != "" {
			t.Errorf("disabled domain %s should have empty Protection, got %q", d.Domain, d.Protection)
		}
	}
}

// TestDomainStatusReplicationCurrencyUsesLastSuccess pins H3: with a decoupled
// off-site schedule, DomainStatus's replication currency must use the last
// SUCCESSFUL replication, not the most recent attempt. A fresh FAILED run over an
// old SUCCESS reads as overdue (amber), not fresh (green).
func TestDomainStatusReplicationCurrencyUsesLastSuccess(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers" // non-immutable → no tamper red
	s.ContainersOffsiteSchedule = "daily 02:30"                     // decoupled → its own RPO expectation
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	// An OLD successful replication, then a FRESH failed one.
	idOK, err := st.RecordOffsiteRun("containers", now-30*86400)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOffsiteRun(idOK, true, ""); err != nil {
		t.Fatal(err)
	}
	idFail, err := st.RecordOffsiteRun("containers", now-60)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOffsiteRun(idFail, false, "copy failed"); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var c api.DomainStatusEntry
	for _, d := range statuses {
		if d.Domain == "containers" {
			c = d
		}
	}
	if c.LastReplicationAt != now-30*86400 {
		t.Fatalf("currency must use the last SUCCESSFUL replication (%d), got %d", now-30*86400, c.LastReplicationAt)
	}
	if c.ReplicationState != "overdue" {
		t.Fatalf("a broken replication (old success) must read overdue, got %q", c.ReplicationState)
	}
	if c.Protection != "amber" {
		t.Fatalf("an overdue replication must be amber, got %q", c.Protection)
	}
}

// TestDomainStatusCoupledReplicationOverdue pins L6: in the DEFAULT coupled
// configuration (no off-site schedule), a domain whose backups keep succeeding but
// whose last successful off-site replication is well older than the last backup
// must surface a not-ok (amber) replication check — off-site health is no longer
// invisible by default.
func TestDomainStatusCoupledReplicationOverdue(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers" // coupled: no ContainersOffsiteSchedule
	s.ContainersSchedule = "daily 02:30"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// A recent successful container backup.
	tg, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}, IncludeInSchedule: true})
	if err != nil {
		t.Fatal(err)
	}
	run, err := st.StartRun(tg.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(run, "success", "deadbeef12345678", 2048, ""); err != nil {
		t.Fatal(err)
	}
	// The last successful replication is well older than the last backup.
	now := time.Now().Unix()
	idOK, err := st.RecordOffsiteRun("containers", now-30*86400)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOffsiteRun(idOK, true, ""); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var c api.DomainStatusEntry
	for _, d := range statuses {
		if d.Domain == "containers" {
			c = d
		}
	}
	if c.ReplicationState == "ok" || c.ReplicationState == "" {
		t.Fatalf("coupled replication far behind the last backup must NOT read ok, got %q", c.ReplicationState)
	}
	if c.Protection != "amber" {
		t.Fatalf("a lagging coupled replication must be amber, got %q", c.Protection)
	}
}

// TestDomainStatusDrillCurrencyIgnoresDisabledDrills pins M5: with DrillsEnabled
// false the scheduler runs no drills, so a stale lastDRDrillAt must NOT read as
// overdue — DrillState is "" (no currency claim) and the domain is not amber for it.
func TestDomainStatusDrillCurrencyIgnoresDisabledDrills(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	s.ContainersOffsiteImmutable = true
	s.DrillsEnabled = false
	s.DrillsSchedule = "weekly Sun 03:00"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Proven delete protection leaves the drill as the only thing that could
	// colour the chip.
	if err := st.RecordTamperTest("containers", true, ""); err != nil {
		t.Fatal(err)
	}
	// A very stale DR drill (would be "overdue" if drills were enabled).
	now := time.Now().Unix()
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: now - 365*86400, OK: true, Kind: "dr"}); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var c api.DomainStatusEntry
	for _, d := range statuses {
		if d.Domain == "containers" {
			c = d
		}
	}
	if c.DrillState != "" {
		t.Fatalf("drills disabled → DrillState must be \"\" (no currency claim), got %q", c.DrillState)
	}
	if c.Protection == "amber" {
		t.Fatalf("a stale drill must not make a domain amber when drills are disabled, got %q", c.Protection)
	}
}

// TestDomainStatusOffsiteDrillOptOutNeutralNotRed pins #37: with DrillsEnabled true
// but OffsiteDrillsEnabled false the scheduler runs no OFF-SITE DR drill, so even a
// recent FAILED DR drill must NOT push the chip amber/red for DR — DrillState is ""
// (no currency claim), Protection stays green (replication/tamper OK), and the
// dashboard's OffsiteDrillScheduled flag is false (drives the muted "manual only" pill).
func TestDomainStatusOffsiteDrillOptOutNeutralNotRed(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	s.DrillsEnabled = true         // scheduled drills on in general...
	s.OffsiteDrillsEnabled = false // ...but the OFF-SITE DR drill is opted out (#37)
	s.DrillsSchedule = "weekly Sun 03:00"
	s.ContainersOffsiteImmutable = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Proven delete protection leaves the drill as the only thing that could
	// colour the chip.
	if err := st.RecordTamperTest("containers", true, ""); err != nil {
		t.Fatal(err)
	}
	// A recent FAILED DR drill: would read amber "failed" if the off-site DR drill
	// were scheduled; opting out must neutralise it, not surface it as red/amber.
	now := time.Now().Unix()
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: now - 3600, OK: false, Kind: "dr", Detail: "dr boom"}); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var c api.DomainStatusEntry
	for _, d := range statuses {
		if d.Domain == "containers" {
			c = d
		}
	}
	if c.DrillState != "" {
		t.Fatalf("off-site DR opt-out → DrillState must be \"\" (no currency claim), got %q", c.DrillState)
	}
	if c.Protection == "amber" || c.Protection == "red" {
		t.Fatalf("a failed DR drill must not colour the chip when the off-site DR drill is opted out, got %q", c.Protection)
	}
	if c.Protection != "green" {
		t.Fatalf("with replication/tamper OK and DR neutralised, Protection must be green, got %q", c.Protection)
	}
	if c.OffsiteDrillScheduled {
		t.Fatalf("OffsiteDrillScheduled must be false when OffsiteDrillsEnabled is off, got true")
	}
}

// The scheduler never DR-drills config, so its status must not claim a
// scheduled drill that could later read overdue.
func TestDomainStatusClaimsNoScheduledDRDrillForConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ConfigEnabled = true
	s.ConfigOffsite = "rest:http://192.168.1.2:8000/config"
	s.DrillsEnabled = true
	s.OffsiteDrillsEnabled = true
	s.DrillsSchedule = "weekly Sun 03:00"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	for _, d := range statuses {
		if d.Domain == "config" && (d.OffsiteDrillScheduled || d.DrillState != "") {
			t.Fatalf("config: scheduled %v, drill state %q; want no DR drill claim", d.OffsiteDrillScheduled, d.DrillState)
		}
	}
}

// TestDomainStatusCarriesDrillDetail pins #30: buildStatus must carry the scrubbed
// failure reason of the last LOCAL subset drill and the last OFF-SITE DR drill into
// the status entry (VerifiedDetail / DrillDetail) so the dashboard can show WHY +
// WHICH check failed. It also proves the Detail survives an AddRestoreDrill +
// LatestRestoreDrill / LatestRestoreDrillKind store round-trip.
func TestDomainStatusCarriesDrillDetail(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	s.ContainersSchedule = "daily 02:30"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	// A failed LOCAL subset drill carrying a scrubbed reason.
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "local", At: now - 3600, OK: false, Kind: "subset", Detail: "subset boom: pack broken"}); err != nil {
		t.Fatal(err)
	}
	// A failed OFF-SITE DR drill carrying a scrubbed reason (drives the dashboard red).
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: now - 1800, OK: false, Kind: "dr", Detail: "dr boom: file count mismatch"}); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var c api.DomainStatusEntry
	for _, d := range statuses {
		if d.Domain == "containers" {
			c = d
		}
	}
	if c.VerifiedDetail != "subset boom: pack broken" {
		t.Fatalf("VerifiedDetail must carry the local subset drill reason, got %q", c.VerifiedDetail)
	}
	if c.DrillDetail != "dr boom: file count mismatch" {
		t.Fatalf("DrillDetail must carry the off-site DR drill reason, got %q", c.DrillDetail)
	}
}

// TestDomainStatusCarriesOffsiteSubsetDrill pins #63: DomainStatus must carry the
// latest OFF-SITE SUBSET drill (LastOffsiteSubsetAt/OK) for every domain — it is
// the only off-site drill VMs can run — and it must be independent of both the
// LOCAL subset fields (LastVerified*) and the off-site DR fields (LastDRDrill*).
func TestDomainStatusCarriesOffsiteSubsetDrill(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersEnabled = true
	s.VMsEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	// vms: a PASSED off-site subset drill — the VM-only off-site proof.
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "vms", Source: "offsite", At: now - 600, OK: true, Kind: "subset"}); err != nil {
		t.Fatal(err)
	}
	// containers: a FAILED off-site subset drill AND a PASSED off-site DR drill —
	// the subset fields must not leak into (or read from) the DR fields.
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: now - 1200, OK: false, Kind: "subset", Detail: "subset boom"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", At: now - 300, OK: true, Kind: "dr"}); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	statuses, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	byDomain := map[string]api.DomainStatusEntry{}
	for _, d := range statuses {
		byDomain[d.Domain] = d
	}

	v := byDomain["vms"]
	if v.LastOffsiteSubsetAt != now-600 || !v.LastOffsiteSubsetOK {
		t.Fatalf("vms off-site subset drill should be stamped + OK, got %+v", v)
	}
	if v.LastVerified != 0 || v.LastDRDrillAt != 0 {
		t.Fatalf("vms local/DR fields must stay untouched, got %+v", v)
	}

	c := byDomain["containers"]
	if c.LastOffsiteSubsetAt != now-1200 || c.LastOffsiteSubsetOK {
		t.Fatalf("containers off-site subset drill should be stamped + failed, got %+v", c)
	}
	if c.LastDRDrillAt != now-300 || !c.LastDRDrillOK {
		t.Fatalf("containers DR drill must stay independent of the subset fields, got %+v", c)
	}
}

// newImmutableOffsiteSvc builds a service whose containers repo is initialised
// locally and whose off-site repo is a remote flagged immutable — the setup for
// the delete/prune-refusal and unlock-allowed tests.
func newImmutableOffsiteSvc(t *testing.T) (*api.Service, *fakeResticEngine) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	s.ContainersOffsiteImmutable = true
	s.VMsOffsite = "rest:http://192.168.1.2:8000/vms"
	s.VMsOffsiteImmutable = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, eng
}

// TestDeleteSnapshotOffsiteImmutableRefused pins the delete refusal: deleting a
// snapshot from an immutable OFF-SITE repo is refused with a clear append-only
// error (nothing reaches the engine), while the LOCAL repo stays deletable.
func TestDeleteSnapshotOffsiteImmutableRefused(t *testing.T) {
	svc, eng := newImmutableOffsiteSvc(t)

	err := svc.DeleteSnapshot(context.Background(), "containers", "deadbeef12345678", "offsite")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("off-site delete on an immutable repo must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused delete, got %v", eng.forgotten)
	}

	// The LOCAL repo is unaffected by the off-site immutable flag.
	if err := svc.DeleteSnapshot(context.Background(), "containers", "deadbeef12345678", ""); err != nil {
		t.Fatalf("local delete must stay allowed: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("local delete must reach the engine, got %v", eng.forgotten)
	}
}

// TestDeleteSnapshotPrimaryImmutableRefused pins issue #152's SECOND gate,
// separate from the off-site check above: pruneDomain/applyRetention already
// refuse to touch a domain whose PRIMARY repo is itself remote AND flagged
// append-only in its saved safety settings (store.OffsiteTarget.Immutable on a
// RolePrimary row) — there is no separate off-site copy in that shape, so this
// is the only thing standing between an on-box credential and deleting backup
// history. DeleteSnapshot's doc comment claimed the same "gate as PruneDomain"
// but only ever checked the offsite half, so a "local"/non-offsite source
// (which is what a remote PRIMARY with no off-site destination actually uses)
// sailed straight through to Forget.
func TestDeleteSnapshotPrimaryImmutableRefused(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	const repo = "rest:http://192.168.1.9:8000/containers"
	s.ContainersPath = repo // the PRIMARY itself is remote — no separate off-site destination
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPrimaryRemoteTarget("containers", store.OffsiteTarget{Repo: repo, Immutable: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err := svc.DeleteSnapshot(context.Background(), "containers", "deadbeef12345678", "")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("deleting from an immutable remote PRIMARY must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused delete, got %v", eng.forgotten)
	}

	// Control: the SAME remote repo, but the saved safety row is NOT flagged
	// immutable, stays deletable exactly as it always has (proves the new gate
	// doesn't over-trigger on every remote primary, only an immutable one).
	if _, err := st.UpsertPrimaryRemoteTarget("containers", store.OffsiteTarget{Repo: repo, Immutable: false, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSnapshot(context.Background(), "containers", "deadbeef12345678", ""); err != nil {
		t.Fatalf("a non-immutable remote primary must stay deletable: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("expected exactly one forget to reach the engine, got %v", eng.forgotten)
	}
}

// TestPruneDomainOffsiteImmutableRefused pins the prune refusal: pruning an
// immutable OFF-SITE repo is refused with an append-only error (neither
// ForgetPolicy nor Prune reaches the engine); the LOCAL repo stays prunable.
func TestPruneDomainOffsiteImmutableRefused(t *testing.T) {
	svc, eng := newImmutableOffsiteSvc(t)

	_, err := svc.PruneDomain(context.Background(), "containers", "offsite")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("off-site prune on an immutable repo must fail with an append-only error, got %v", err)
	}
	if len(eng.prunedRepos) != 0 || len(eng.manualPruned) != 0 {
		t.Fatalf("no prune may reach the engine for a refused prune, got prunedRepos=%v manualPruned=%v", eng.prunedRepos, eng.manualPruned)
	}

	// The LOCAL repo is unaffected by the off-site immutable flag.
	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("local prune must stay allowed: %v", err)
	}
	if len(eng.manualPruned) != 1 {
		t.Fatalf("local prune must reach the engine, got %v", eng.manualPruned)
	}
}

// TestDeleteBackupsVMOffsiteImmutableRefused pins that the bulk VM purge is
// refused on an immutable off-site repo (it runs Forget with prune=true, the
// destructive op append-only blocks) with a clear append-only error, and that
// nothing reaches the engine.
func TestDeleteBackupsVMOffsiteImmutableRefused(t *testing.T) {
	svc, eng := newImmutableOffsiteSvc(t)

	err := svc.DeleteBackupsVM(context.Background(), "win11", "offsite")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("off-site bulk VM delete on an immutable repo must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused bulk delete, got %v", eng.forgotten)
	}
}

// TestDeleteBackupsVMPrimaryImmutableRefused pins issue #152's SECOND gate for
// DeleteBackupsVM, mirroring TestDeleteSnapshotPrimaryImmutableRefused above:
// a remote PRIMARY flagged immutable must refuse the bulk purge too. This path
// is especially severe left unguarded — it runs Forget with prune=true
// (immediate, irreversible space reclaim) — and DeleteBackupsVM's own doc
// comment already claimed "same gate as DeleteSnapshot/PruneDomain" while only
// ever checking the offsite half.
func TestDeleteBackupsVMPrimaryImmutableRefused(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	const repo = "rest:http://192.168.1.9:8000/vms"
	s.VMsPath = repo // the PRIMARY itself is remote — no separate off-site destination
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPrimaryRemoteTarget("vms", store.OffsiteTarget{Repo: repo, Immutable: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Tags: []string{"vm:win11"}}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err := svc.DeleteBackupsVM(context.Background(), "win11", "")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("bulk VM delete on an immutable remote PRIMARY must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused bulk delete, got %v", eng.forgotten)
	}
	if _, err := st.GetVMTargetByName("win11"); err != nil {
		t.Fatalf("a refused delete must not drop the VM target: %v", err)
	}

	// Control: the SAME remote repo, but not flagged immutable, stays deletable
	// (proves the new gate doesn't over-trigger on every remote primary).
	if _, err := st.UpsertPrimaryRemoteTarget("vms", store.OffsiteTarget{Repo: repo, Immutable: false, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBackupsVM(context.Background(), "win11", ""); err != nil {
		t.Fatalf("a non-immutable remote primary must stay deletable: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("expected exactly one forget to reach the engine, got %v", eng.forgotten)
	}
}

// TestDeleteBackupsPrimaryImmutableRefused pins issue #152's SECOND gate for
// DeleteBackups (the containers bulk delete), mirroring
// TestDeleteSnapshotPrimaryImmutableRefused above: a remote PRIMARY flagged
// immutable must refuse the bulk purge too. This path is especially severe left
// unguarded: it runs Forget with prune=true (irreversible, immediate space
// reclaim) against a repo the operator explicitly flagged append-only.
func TestDeleteBackupsPrimaryImmutableRefused(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	const repo = "rest:http://192.168.1.9:8000/containers"
	s.ContainersPath = repo // the PRIMARY itself is remote — no separate off-site destination
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPrimaryRemoteTarget("containers", store.OffsiteTarget{Repo: repo, Immutable: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Tags: []string{"container:plex"}}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err := svc.DeleteBackups(context.Background(), "plex", "")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("bulk delete on an immutable remote PRIMARY must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused bulk delete, got %v", eng.forgotten)
	}
	if _, err := st.GetTargetByContainer("plex"); err != nil {
		t.Fatalf("a refused delete must not drop the container target: %v", err)
	}

	// Control: the SAME remote repo, but the saved safety row is NOT flagged
	// immutable, stays deletable exactly as it always has (proves the new gate
	// doesn't over-trigger on every remote primary, only an immutable one).
	if _, err := st.UpsertPrimaryRemoteTarget("containers", store.OffsiteTarget{Repo: repo, Immutable: false, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBackups(context.Background(), "plex", ""); err != nil {
		t.Fatalf("a non-immutable remote primary must stay deletable: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("expected exactly one forget to reach the engine, got %v", eng.forgotten)
	}
}

// TestDeleteBackupsFileSetPrimaryImmutableRefused pins issue #152's SECOND
// gate for DeleteBackupsFileSet, mirroring TestDeleteBackupsPrimaryImmutableRefused
// above: like DeleteBackups, this function has no source parameter (it always
// targets the primary/local repo via domainRepo's "local" default), so only the
// primary half of the gate applies. It runs Forget with prune=true, the same
// destructive shape as DeleteBackups/DeleteBackupsVM.
func TestDeleteBackupsFileSetPrimaryImmutableRefused(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	const repo = "rest:http://192.168.1.9:8000/files"
	s.FilesPath = repo // the PRIMARY itself is remote — no separate off-site destination
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	set, err := st.CreateFileSet(store.FileSet{Name: "docs", Path: "data/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPrimaryRemoteTarget("files", store.OffsiteTarget{Repo: repo, Immutable: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Tags: []string{"fileset:docs"}}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err = svc.DeleteBackupsFileSet(context.Background(), set.ID, "")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("bulk delete on an immutable remote PRIMARY must fail with an append-only error, got %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine for a refused bulk delete, got %v", eng.forgotten)
	}
	if _, err := st.GetFileSet(set.ID); err != nil {
		t.Fatalf("a refused delete must not drop the file set: %v", err)
	}

	// Control: the SAME remote repo, but the saved safety row is NOT flagged
	// immutable, stays deletable exactly as it always has (proves the new gate
	// doesn't over-trigger on every remote primary, only an immutable one).
	if _, err := st.UpsertPrimaryRemoteTarget("files", store.OffsiteTarget{Repo: repo, Immutable: false, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBackupsFileSet(context.Background(), set.ID, ""); err != nil {
		t.Fatalf("a non-immutable remote primary must stay deletable: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("expected exactly one forget to reach the engine, got %v", eng.forgotten)
	}
}

// TestUnlockDomainOffsiteImmutableAllowed pins that Unlock stays allowed on an
// immutable off-site repo: rest-server permits lock removal in append-only
// mode, and clearing a stale lock is operationally required.
func TestUnlockDomainOffsiteImmutableAllowed(t *testing.T) {
	svc, eng := newImmutableOffsiteSvc(t)

	if _, err := svc.UnlockDomain(context.Background(), "containers", "offsite"); err != nil {
		t.Fatalf("unlock on an immutable off-site repo must stay allowed: %v", err)
	}
	if len(eng.unlockedRepos) != 1 {
		t.Fatalf("expected exactly one unlock call, got %v", eng.unlockedRepos)
	}
}

// TestTestOffsiteNoRepoConfigured: with no off-site repo set for the domain,
// TestOffsite errors clearly instead of probing.
func TestTestOffsiteNoRepoConfigured(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	reachable, initialized, err := svc.TestOffsite(context.Background(), "containers")
	if err == nil || !strings.Contains(err.Error(), "no off-site repo") {
		t.Fatalf("expected a 'no off-site repo configured' error, got %v", err)
	}
	if reachable || initialized {
		t.Fatalf("an unconfigured probe must report reachable=false initialized=false, got %v/%v", reachable, initialized)
	}
}

// TestTestOffsiteReachableInitialized: a configured off-site repo the engine can
// open (restic cat config) reports reachable + initialized true.
func TestTestOffsiteReachableInitialized(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	no := false
	eng := &fakeResticEngine{existingMode: &no} // repo opens in the unencrypted mode
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	reachable, initialized, err := svc.TestOffsite(context.Background(), "containers")
	if err != nil {
		t.Fatalf("TestOffsite: %v", err)
	}
	if !reachable || !initialized {
		t.Fatalf("expected reachable+initialized true, got reachable=%v initialized=%v", reachable, initialized)
	}
}

// TestTestOffsiteUnreachableSurfacesReason: when the repo opens in NEITHER
// encryption mode, TestOffsite must return the probe's actual failure instead
// of a silent nil error — otherwise the UI can only show a bare "not
// reachable" with no way for the user to diagnose a bad remote config, wrong
// credentials, or an unreachable backend (regression: roachman off-site report).
func TestTestOffsiteUnreachableSurfacesReason(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersOffsite = "rclone:b2:ark-backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{} // no existingMode, no config marker written -> opens in neither mode
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	reachable, initialized, err := svc.TestOffsite(context.Background(), "containers")
	if reachable || initialized {
		t.Fatalf("expected reachable=false initialized=false, got %v/%v", reachable, initialized)
	}
	if err == nil {
		t.Fatal("expected a non-nil error explaining why the repo did not open, got nil")
	}
}

// TestTestOffsiteFreshRemoteRepoReportsUninitializedNotFailed: a remote off-site
// destination that is reachable but has never been replicated to yet (restic's
// "repository does not exist") must report reachable=true, initialized=false,
// err=nil — the UI's existing "uninitialized" warning state — not a fatal error.
// BombVault creates the repository on the first replication; this is the expected
// lifecycle state for a brand-new destination, not a misconfiguration (issue #130).
func TestTestOffsiteFreshRemoteRepoReportsUninitializedNotFailed(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersOffsite = "rclone:b2:ark-backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{
		repoOpensErr: errors.New("Fatal: repository does not exist: unable to open config file"),
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	reachable, initialized, err := svc.TestOffsite(context.Background(), "containers")
	if err != nil {
		t.Fatalf("TestOffsite: expected nil error for an uninitialized-but-reachable repo, got %v", err)
	}
	if !reachable {
		t.Fatal("expected reachable=true for a valid destination awaiting its first replication")
	}
	if initialized {
		t.Fatal("expected initialized=false: no repository exists there yet")
	}
}

// TestTestOffsiteServerOutOfReachIsNotReachable feeds the probe restic 0.17's own
// answers for a server it never reached. They carry "unable to open config file"
// just like a missing repository does, and must not read as a reachable, empty one.
func TestTestOffsiteServerOutOfReachIsNotReachable(t *testing.T) {
	for name, msg := range map[string]string{
		"name does not resolve":    `restic cat failed: Fatal: unable to open config file: Head "http://:***@ljsnas02.invalid:8000[path]": dial tcp: lookup ljsnas02.invalid on 127.0.0.11:53: no such host`,
		"connection refused":       `restic cat failed: Fatal: unable to open config file: Head "http://:***@192.168.20.87:8999[path]": dial tcp 192.168.20.87:8999: connect: connection refused`,
		"no route to host":         `restic cat failed: Fatal: unable to open config file: Head "http://:***@192.168.20.254:8000[path]": dial tcp 192.168.20.254:8000: connect: no route to host`,
		"s3 name does not resolve": `restic cat failed: Fatal: unable to open config file: Stat: Get "https://nosuchhost.invalid[path]": dial tcp: lookup nosuchhost.invalid on 127.0.0.11:53: no such host`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
			st := newMemStore(t)
			s := mustSettings(t, st)
			s.ContainersOffsite = "rest:http://ljsnas02.invalid:8000/containers"
			if err := st.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			eng := &fakeResticEngine{repoOpensErr: errors.New(msg)}
			svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
			t.Cleanup(svc.WaitForSamples)

			reachable, initialized, err := svc.TestOffsite(context.Background(), "containers")
			if reachable || initialized {
				t.Fatalf("got reachable=%v initialized=%v, want both false", reachable, initialized)
			}
			if err == nil {
				t.Fatal("expected restic's reason to reach the user, got nil")
			}
		})
	}
}

// TestDomainStatus drives DomainStatus through a seeded store: a disabled domain
// is "off", an enabled+scheduled domain with no successful backup is "never", and
// one with a fresh successful backup is "ok". The time-boundary cases
// (warn/overdue) are covered exhaustively by the pure rpoStatus helper test.
func TestDomainStatus(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir()}
	st := newMemStore(t)
	s := mustSettings(t, st)
	// containers: enabled + scheduled, with a fresh successful backup → ok.
	s.ContainersEnabled = true
	s.ContainersSchedule = "daily 02:30"
	// vms: enabled + scheduled, but no successful backup yet → never.
	s.VMsEnabled = true
	s.VMsSchedule = "weekly Mon 03:00"
	// flash: disabled → off (regardless of schedule).
	s.FlashEnabled = false
	s.FlashSchedule = "daily 04:00"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// Seed a successful container backup so the containers domain reads "ok".
	tg, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}, IncludeInSchedule: true})
	if err != nil {
		t.Fatal(err)
	}
	runID, err := st.StartRun(tg.ID, "backup")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishRun(runID, "success", "deadbeef12345678", 2048, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11", IncludeInSchedule: true}); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	entries, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	byDomain := map[string]api.DomainStatusEntry{}
	for _, e := range entries {
		byDomain[e.Domain] = e
	}

	cont := byDomain["containers"]
	if cont.Status != "ok" {
		t.Fatalf("containers status = %q, want ok (entry=%+v)", cont.Status, cont)
	}
	if cont.PeriodSeconds != 86400 {
		t.Fatalf("containers period = %d, want 86400", cont.PeriodSeconds)
	}
	if cont.LastSuccess == 0 {
		t.Fatal("containers lastSuccess should be set after a successful backup")
	}

	vms := byDomain["vms"]
	if vms.Status != "never" {
		t.Fatalf("vms status = %q, want never (entry=%+v)", vms.Status, vms)
	}
	if vms.PeriodSeconds != 604800 {
		t.Fatalf("vms period = %d, want 604800", vms.PeriodSeconds)
	}

	flash := byDomain["flash"]
	if flash.Status != "off" {
		t.Fatalf("flash status = %q, want off (disabled domain)", flash.Status)
	}
	if flash.Enabled {
		t.Fatal("flash should report enabled=false")
	}
}

// TestDomainStatusIncludesConfig pins that the config self-backup domain surfaces
// in DomainStatus (and therefore in the dashboard scorecard + Prometheus metrics,
// which iterate DomainStatus generically) once it is enabled in Settings.
func TestDomainStatusIncludesConfig(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir()}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ConfigEnabled = true
	s.ConfigSchedule = "daily 03:30"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	entries, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	found := false
	for _, d := range entries {
		if d.Domain == "config" {
			found = true
		}
	}
	if !found {
		t.Fatal("DomainStatus missing config entry")
	}
}

// TestDomainStatusIncludesFiles pins that the files domain surfaces in
// DomainStatus (and therefore in the dashboard scorecard + Prometheus metrics,
// which iterate DomainStatus generically): disabled it reports status "off";
// enabled with a schedule but no backup yet it reports "never".
func TestDomainStatusIncludesFiles(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), HostMountRoot: t.TempDir()}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	// Default settings: files disabled → the entry exists and reads "off".
	entries, err := svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	var files *api.DomainStatusEntry
	for i := range entries {
		if entries[i].Domain == "files" {
			files = &entries[i]
		}
	}
	if files == nil {
		t.Fatalf("DomainStatus missing files entry: %+v", entries)
	}
	if files.Enabled || files.Status != "off" {
		t.Fatalf("disabled files domain should read off, got %+v", *files)
	}

	// Enabled with a schedule but no successful backup yet → "never".
	s := mustSettings(t, st)
	s.FilesEnabled = true
	s.FilesSchedule = "daily 03:00"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateFileSet(store.FileSet{Name: "Documents", Path: "/mnt/user/documents", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	entries, err = svc.DomainStatus()
	if err != nil {
		t.Fatalf("DomainStatus: %v", err)
	}
	files = nil
	for i := range entries {
		if entries[i].Domain == "files" {
			files = &entries[i]
		}
	}
	if files == nil || !files.Enabled || files.Status != "never" {
		t.Fatalf("enabled+scheduled files domain with no backup should read never, got %+v", files)
	}
}

func TestServiceBackupResolvesAppdataFromMounts(t *testing.T) {
	dir := t.TempDir()
	// HostMountRoot must be writable so EnsureRepo can create the repo dir, and
	// slash-separated so it matches the service's slash-based path logic on every
	// OS (Go's file ops accept forward slashes on Windows too). A literal
	// "/host/..." would hit a permission-denied mkdir on CI. Mount sources below
	// are placed under it so appdata resolution matches.
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// A container whose mount source is under <root>/appdata/plex.
	appdata := root + "/appdata/plex"
	if err := os.MkdirAll(appdata, 0o750); err != nil { // must exist (backup filters missing paths)
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:    "/plex",
		Image:   "plex:latest",
		Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: appdata, Destination: "/config"},
			{Type: "bind", Source: "/etc/localtime", Destination: "/etc/localtime"}, // outside root → excluded
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	sum, err := svc.Backup(context.Background(), "plex")
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if sum.SnapshotID != "deadbeef12345678" {
		t.Fatalf("snapshot id = %q", sum.SnapshotID)
	}
	if len(eng.backedUp) != 1 {
		t.Fatalf("expected 1 backup, got %d", len(eng.backedUp))
	}
	if !contains(eng.lastPaths, appdata) {
		t.Fatalf("appdata path not backed up: %v", eng.lastPaths)
	}
	for _, p := range eng.lastPaths {
		if p == "/etc/localtime" {
			t.Fatalf("out-of-root mount must be excluded: %v", eng.lastPaths)
		}
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatalf("target not created: %v", err)
	}
	if tg.ContainerName != "plex" {
		t.Fatalf("target name = %q", tg.ContainerName)
	}
	// BytesAdded float64 → int64 bytes in the recorded run.
	runs, _ := st.ListRuns(10)
	if len(runs) == 0 || runs[0].Bytes != 2048 {
		t.Fatalf("expected recorded bytes 2048, got runs=%v", runs)
	}
	// Container must be restarted (orchestrator always-start contract).
	if !d.started {
		t.Fatal("container must be restarted after backup")
	}
}

func TestServiceBackupStopsOnlyContainersOfThatExactName(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := st.SetStopContainers("plex", []string{"mariadb", "db"}); err != nil {
		t.Fatal(err)
	}
	// "db" was removed, and Docker answers the bare name with the container
	// whose id starts with it.
	d := &fakeServiceDocker{
		inspect: model.Inspect{Name: "/plex", ID: "91e7", Running: true},
		inspects: map[string]model.Inspect{
			"mariadb": {Name: "/mariadb", ID: "5eed", Running: true},
			"db":      {Name: "/immich_postgres", ID: "db7a", Running: true},
		},
	}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.Backup(context.Background(), "plex"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	calls := strings.Join(d.calls, " ")
	if strings.Contains(calls, "stop:db") || strings.Contains(calls, "start:db") {
		t.Errorf("calls = %q, want the container another name resolves to left alone", calls)
	}
	if !strings.Contains(calls, "stop:5eed") || !strings.Contains(calls, "start:5eed") {
		t.Errorf("calls = %q, want mariadb stopped and started by its id", calls)
	}
}

// TestServiceBackupNoAppdataDefinitionOnly pins the forum fix: a stateless
// container with no existing source paths is backed up "definition-only" (its
// recreate recipe is captured) instead of failing with restic's "all source
// directories do not exist". restic is never called.
func TestServiceBackupNoAppdataDefinitionOnly(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// No mounts, and the conventional appdata dir is NOT created → nothing exists.
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/bentopdf", Image: "bentopdf:latest", Running: true}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	sum, err := svc.Backup(context.Background(), "bentopdf")
	if err != nil {
		t.Fatalf("backup should succeed (definition-only), got: %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("restic must NOT run when there are no source paths, got %d calls", len(eng.backedUp))
	}
	if sum.SnapshotID != "" {
		t.Fatalf("definition-only backup should have no snapshot, got %q", sum.SnapshotID)
	}
	tg, err := st.GetTargetByContainer("bentopdf")
	if err != nil || tg.Definition == "" {
		t.Fatalf("definition should be captured for recreate-on-restore (tg=%+v err=%v)", tg, err)
	}
	if runs, _ := st.ListRuns(10); len(runs) == 0 || runs[0].Status != "success" {
		t.Fatalf("expected a recorded success run, got %v", runs)
	}
}

// backupTestService builds a service whose container Inspect resolves to an
// existing appdata path (so restic actually runs), with a progress store wired
// up. Used by the self-protection + batch tests.
func backupTestService(t *testing.T) (*api.Service, *fakeServiceDocker, *fakeResticEngine, *progress.Store) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// With HostSourceRoot unset, mount translation is identity-less, so path
	// resolution falls back to the conventional <root>/appdata/<name> dir — which
	// must exist for restic to run. Create one per container the batch tests use.
	for _, n := range []string{"plex", "radarr"} {
		if err := os.MkdirAll(root+"/appdata/"+n, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/app", Image: "app:latest", Running: true,
	}}
	eng := &fakeResticEngine{}
	prog := progress.NewStore()
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	svc.SetProgress(prog)
	return svc, d, eng, prog
}

// waitBatchDone drains the progress store until the terminal "batch:containers"
// event (Active=false), or fails after a timeout. The channel receive of that
// event happens-after every Backup the batch goroutine ran, so callers may read
// the fakes race-free once it returns.
func waitBatchDone(t *testing.T, ch <-chan progress.Event) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Key == "batch:containers" && !ev.Active {
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for batch to finish")
		}
	}
}

// drainTwoEvents reads exactly the first two events off ch (the begin and
// terminal pair a maintenance op — prune/verify — publishes) or fails the test
// after a timeout. Used by the prune/verify progress tests, which run
// synchronously against a fake engine, so the two events are always the whole
// story (no percentage stream in between, unlike a real backup/restore).
func drainTwoEvents(t *testing.T, ch <-chan progress.Event) (begin, term progress.Event) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	select {
	case begin = <-ch:
	case <-deadline:
		t.Fatal("timed out waiting for the begin progress event")
	}
	select {
	case term = <-ch:
	case <-deadline:
		t.Fatal("timed out waiting for the terminal progress event")
	}
	return begin, term
}

// TestBackupRefusesSelf pins the forum fix: BombVault must never back up its own
// container (stopping it mid-backup is suicide). With the self-container known,
// Backup returns ErrSelfBackup and never touches Docker's lifecycle.
func TestBackupCannotBeCancelledWhileItStartsTheContainerAgain(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root+"/appdata/plex", 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/plex", Image: "plex:latest", Running: true}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	var accepted []bool
	d.onStart = func(string) { accepted = append(accepted, svc.CancelBackupRun("container:plex", "")) }

	sum, err := svc.Backup(context.Background(), "plex")
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if len(accepted) == 0 {
		t.Fatal("the container was never started again")
	}
	for _, ok := range accepted {
		if ok {
			t.Fatal("a cancel was accepted after the restore point was written")
		}
	}
	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "success" || runs[0].SnapshotID != sum.SnapshotID {
		t.Fatalf("runs = %+v, want the one backup recorded as the success it is", runs)
	}
}

func TestBackupRefusesSelf(t *testing.T) {
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "BombVault")
	svc, d, eng, _ := backupTestService(t)

	_, err := svc.Backup(context.Background(), "BombVault")
	if !errors.Is(err, api.ErrSelfBackup) {
		t.Fatalf("want ErrSelfBackup, got %v", err)
	}
	if len(eng.backedUp) != 0 {
		t.Fatalf("self-backup must not run restic, got %d", len(eng.backedUp))
	}
	for _, c := range d.calls {
		if strings.HasPrefix(c, "stop:") {
			t.Fatalf("self-backup must never stop a container, calls=%v", d.calls)
		}
	}
}

// TestStartBackupAllSkipsSelfRunsOthers verifies the server-side batch backs up
// every selected container EXCEPT BombVault itself, independent of the request.
func TestStartBackupAllSkipsSelfRunsOthers(t *testing.T) {
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "BombVault")
	svc, _, eng, store := backupTestService(t)
	ch, cancel := store.Subscribe()
	defer cancel()

	if started, err := svc.StartBackupAll(context.Background(), []string{"BombVault", "plex", "radarr"}); err != nil || !started {
		t.Fatalf("StartBackupAll should start: started=%v err=%v", started, err)
	}
	waitBatchDone(t, ch)
	waitForBackupDone(t, svc) // guard fully released → temp-dir cleanup is race-free

	if len(eng.backedUp) != 2 {
		t.Fatalf("want 2 backups (self skipped), got %d", len(eng.backedUp))
	}
}

// TestStartBackupAllRejectsConcurrent pins the single-batch (409) guard: while a
// batch is in flight, a second StartBackupAll returns false.
func TestStartBackupAllRejectsConcurrent(t *testing.T) {
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "BombVault")
	svc, _, eng, store := backupTestService(t)
	eng.block = make(chan struct{}) // hold the first batch inside restic Backup
	ch, cancel := store.Subscribe()
	defer cancel()

	if started, err := svc.StartBackupAll(context.Background(), []string{"plex"}); err != nil || !started {
		t.Fatalf("first batch should start: started=%v err=%v", started, err)
	}
	// The flag is set synchronously by StartBackupAll, so the second call sees a
	// run in flight regardless of goroutine scheduling.
	if started, _ := svc.StartBackupAll(context.Background(), []string{"radarr"}); started {
		t.Fatal("second concurrent batch must be rejected")
	}
	close(eng.block) // let the first batch finish, then wait so cleanup is safe
	waitBatchDone(t, ch)
	waitForBackupDone(t, svc) // guard fully released → temp-dir cleanup is race-free
}

// TestStartBackupSingleFlight pins the single-backup async guard: StartBackup
// fires the work in the background and returns true; while it is in flight a
// second StartBackup — and a StartBackupAll sharing the same guard — must be
// rejected (returns false), so a single backup and a batch can never overlap.
func TestStartBackupSingleFlight(t *testing.T) {
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "BombVault")
	svc, _, eng, _ := backupTestService(t)
	eng.block = make(chan struct{}) // hold the first backup inside restic Backup

	if started, err := svc.StartBackup(context.Background(), "plex"); err != nil || !started {
		t.Fatalf("first backup should start: started=%v err=%v", started, err)
	}
	// The guard is set synchronously by StartBackup, so the second call sees a run
	// in flight regardless of goroutine scheduling.
	if started, _ := svc.StartBackup(context.Background(), "radarr"); started {
		t.Fatal("second concurrent backup must be rejected")
	}
	if started, _ := svc.StartBackupAll(context.Background(), []string{"radarr"}); started {
		t.Fatal("a batch must be rejected while a single backup is in flight")
	}
	close(eng.block) // let the backup finish

	// Wait for the detached goroutine to fully release the shared guard: this
	// happens-after ALL of its temp-dir writes (def mirror + run record), not just
	// after the progress event, so t.TempDir cleanup can't race the goroutine.
	waitForBackupDone(t, svc)
	if len(eng.backedUp) != 1 {
		t.Fatalf("backup should run restic once, got %d", len(eng.backedUp))
	}
}

func TestAFolderSetOnANodeLeavesTheRepositoriesTheNodeKeepsOut(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	if err := os.MkdirAll(root+"/srv", 0o750); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []config.Mode{config.ModeFull, config.ModeNode} {
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, Mode: mode}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.FilesPath = "backups/files"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		set, err := st.CreateFileSet(store.FileSet{Name: "everything", Path: "srv", Excludes: []string{"*.tmp"}, Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		eng := &fakeResticEngine{}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
		t.Cleanup(svc.WaitForSamples)
		if _, err := svc.BackupFileSet(context.Background(), set.ID); err != nil {
			t.Fatalf("%s: BackupFileSet: %v", mode, err)
		}
		kept := slices.Contains(eng.lastExcludes, root+"/bombvault-node")
		if kept != (mode == config.ModeNode) {
			t.Errorf("%s: excludes = %v", mode, eng.lastExcludes)
		}
	}
}

// TestServiceBackupRefusesEmptyWhenPriorDataVanishes pins the silent-no-op fix: a
// container that PREVIOUSLY backed up data but now resolves to no paths (its
// appdata share went missing) must be refused, not recorded as a successful empty
// backup that overwrites the stored path list. A first backup is NOT affected.
func TestServiceBackupRefusesEmptyWhenPriorDataVanishes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	appdata := root + "/appdata/plex"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{{Type: "bind", Source: appdata, Destination: "/config"}},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// First backup captures data and records the path (so the target "expects data").
	if _, err := svc.Backup(context.Background(), "plex"); err != nil {
		t.Fatalf("first backup should succeed: %v", err)
	}
	if len(eng.backedUp) != 1 {
		t.Fatalf("first backup should run restic once, got %d", len(eng.backedUp))
	}

	// The appdata share goes missing → the next backup resolves to no paths.
	if err := os.RemoveAll(appdata); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Backup(context.Background(), "plex"); err == nil || !strings.Contains(err.Error(), "not reachable") {
		t.Fatalf("expected refusal once prior data vanished, got %v", err)
	}
	if len(eng.backedUp) != 1 {
		t.Fatalf("restic must NOT run for the empty re-backup, got %d total", len(eng.backedUp))
	}
}

// TestServiceBackupFirstTimeEmptyIsDefinitionOnly pins the false-positive guard:
// the FIRST backup of a container with no resolvable paths yet (new container,
// appdata not created) is a definition-only success, never refused.
func TestServiceBackupFirstTimeEmptyIsDefinitionOnly(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Appdata mount present, but the source dir does not exist yet (brand-new app).
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/newapp", Image: "newapp:latest", Running: true,
		Mounts: []model.Mount{{Type: "bind", Source: root + "/appdata/newapp", Destination: "/config"}},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	sum, err := svc.Backup(context.Background(), "newapp")
	if err != nil {
		t.Fatalf("first backup of a new container must not be refused: %v", err)
	}
	if sum.SnapshotID != "" || len(eng.backedUp) != 0 {
		t.Fatalf("expected a definition-only backup (no restic), got sum=%+v calls=%d", sum, len(eng.backedUp))
	}
}

// TestServiceContainerMountsAndSelection covers the backup-folder selector:
// listing a container's bind mounts (appdata default selected, others not, an
// out-of-mount bind marked unreachable), storing an explicit selection, and that
// a subsequent backup honours it. Host paths equal container paths here because
// HostSourceRoot == HostMountRoot (identity translation).
func TestServiceContainerMountsAndSelection(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt", // host /mnt mounted at <root> (mirrors box-gate)
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// HOST paths (what docker reports + what the UI shows) and their translated
	// container paths under <root>.
	appdataHost, mediaHost := "/mnt/user/appdata/plex", "/mnt/user/media"
	mediaCP := root + "/user/media"
	// Both selected dirs must exist (backup filters out missing source paths).
	for _, p := range []string{root + "/user/appdata/plex", mediaCP} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: appdataHost, Destination: "/config"},
			{Type: "bind", Source: mediaHost, Destination: "/media"},
			{Type: "bind", Source: "/etc/localtime", Destination: "/etc/localtime"}, // outside /mnt
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Default selection: appdata selected, media not, localtime unreachable.
	mounts, custom, _, _, err := svc.ContainerMounts(ctx, "plex")
	if err != nil {
		t.Fatalf("ContainerMounts: %v", err)
	}
	if len(mounts) != 3 || len(custom) != 0 {
		t.Fatalf("mounts=%d custom=%d", len(mounts), len(custom))
	}
	byDest := map[string]api.MountInfo{}
	for _, m := range mounts {
		byDest[m.Dest] = m
	}
	if !byDest["/config"].Selected || !byDest["/config"].IsAppdata || !byDest["/config"].Reachable {
		t.Fatalf("appdata mount: %+v", byDest["/config"])
	}
	if byDest["/media"].Selected || byDest["/media"].IsAppdata || !byDest["/media"].Reachable {
		t.Fatalf("media mount: %+v", byDest["/media"])
	}
	if byDest["/etc/localtime"].Reachable {
		t.Fatalf("out-of-mount bind should be unreachable: %+v", byDest["/etc/localtime"])
	}

	// Storing an explicit selection (host paths) flips media to selected.
	if err := svc.SetBackupPaths(ctx, "plex", []string{appdataHost, mediaHost}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	mounts, _, _, _, _ = svc.ContainerMounts(ctx, "plex")
	for _, m := range mounts {
		if m.Dest == "/media" && !m.Selected {
			t.Fatal("media should be selected after SetBackupPaths")
		}
	}

	// An unreachable path is rejected.
	if err := svc.SetBackupPaths(ctx, "plex", []string{"/etc/localtime"}, ""); err == nil {
		t.Fatal("SetBackupPaths must reject a path outside the host mount")
	}

	// A backup now uses the explicit selection (includes media).
	if _, err := svc.Backup(ctx, "plex"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if !contains(eng.lastPaths, mediaCP) {
		t.Fatalf("selected media not backed up: %v", eng.lastPaths)
	}
}

// TestSetBackupPathsMixedSelectionRoundTrip drives the REAL router end to end:
// PATCH a mixed host-path selection (includes + "!"-exclusions) and require the
// stored target to carry the normalized container-form list — maximal roots,
// bare includes, prefixed exclusions, canonical order (SELECT-01). The two
// legacy shapes are pinned in the same test: a prefix-free list round-trips as
// all-includes (no "!" invented, still normalized for maximality), and []
// persists as [] (the auto-detect boundary untouched — SELECT-02, zero
// migration). Run for both root configs, mirroring paths.go's
// split-root/identity-root framing.
func TestSetBackupPathsMixedSelectionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	for _, tc := range []struct {
		name       string
		sourceRoot string
	}{
		{"split-root", "/mnt"},
		{"identity-root", root},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{
				AppKey: strings.Repeat("a", 64), DataDir: dir,
				HostMountRoot: root, HostSourceRoot: tc.sourceRoot,
			}
			st := newMemStore(t)
			d := &fakeServiceDocker{}
			svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
			t.Cleanup(svc.WaitForSamples)
			sched := schedule.New(func(string) error { return nil }, st.ListTargets)
			h := api.NewHandler(cfg, st, d, svc, sched, spike.DefaultProbes()).Router()

			// Host paths: the plex appdata root, a config subfolder (redundant
			// once the root is included), and the transcoding branch the user
			// deselected (its cache subfolder redundant once the branch is).
			hostPlex := tc.sourceRoot + "/user/appdata/plex"
			body := func(paths []string) string {
				b, err := json.Marshal(map[string][]string{"backupPaths": paths})
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}

			// Mixed selection → normalized maximal-root form, exclusions prefixed.
			_, m := doJSON(t, h, http.MethodPatch, "/api/containers/plex", body([]string{
				hostPlex,
				hostPlex + "/config",
				"!" + hostPlex + "/transcoding",
				"!" + hostPlex + "/transcoding/cache",
			}))
			if m["ok"] != true {
				t.Fatalf("mixed PATCH must save, got %v", m)
			}
			tg, err := st.GetTargetByContainer("plex")
			if err != nil {
				t.Fatal(err)
			}
			want := []string{root + "/user/appdata/plex", "!" + root + "/user/appdata/plex/transcoding"}
			if !reflect.DeepEqual(tg.SelectedPaths, want) {
				t.Fatalf("stored selection = %v, want %v (container-form maximal roots + prefixed exclusions)", tg.SelectedPaths, want)
			}

			// Legacy prefix-free list: stored as all-includes, still normalized.
			_, m = doJSON(t, h, http.MethodPatch, "/api/containers/plex", body([]string{hostPlex, hostPlex + "/config"}))
			if m["ok"] != true {
				t.Fatalf("legacy PATCH must save, got %v", m)
			}
			tg, err = st.GetTargetByContainer("plex")
			if err != nil {
				t.Fatal(err)
			}
			wantLegacy := []string{root + "/user/appdata/plex"}
			if !reflect.DeepEqual(tg.SelectedPaths, wantLegacy) {
				t.Fatalf("legacy stored selection = %v, want %v (all-includes, no prefix invented)", tg.SelectedPaths, wantLegacy)
			}

			// [] persists as [] — the auto-detection boundary, byte-identical.
			_, m = doJSON(t, h, http.MethodPatch, "/api/containers/plex", body([]string{}))
			if m["ok"] != true {
				t.Fatalf("empty PATCH must save, got %v", m)
			}
			tg, err = st.GetTargetByContainer("plex")
			if err != nil {
				t.Fatal(err)
			}
			if len(tg.SelectedPaths) != 0 {
				t.Fatalf("empty PATCH must persist [] (auto-detect), got %v", tg.SelectedPaths)
			}
		})
	}
}

// TestSetBackupPathsLegacySourceKeepsPlan01Behavior pins that the widened
// SetBackupPaths signature is behavior-identical to plan 01's when
// selectionSource is empty (the legacy/absent encoding): normalization to the
// canonical maximal-root form, the exclusions-only explicit-none carrier, and
// [] clearing to auto-detection all unchanged. The empty-selection guard is
// strictly source-gated, so an empty source must never trip it.
func TestSetBackupPathsLegacySourceKeepsPlan01Behavior(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()
	hostPlex := "/mnt/user/appdata/plex"
	stored := func() []string {
		t.Helper()
		tg, err := st.GetTargetByContainer("plex")
		if err != nil {
			t.Fatal(err)
		}
		return tg.SelectedPaths
	}

	// Mixed selection stores the normalized maximal-root form (plan 01).
	if err := svc.SetBackupPaths(ctx, "plex", []string{
		hostPlex, hostPlex + "/config", "!" + hostPlex + "/transcoding", "!" + hostPlex + "/transcoding/cache",
	}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	want := []string{root + "/user/appdata/plex", "!" + root + "/user/appdata/plex/transcoding"}
	if got := stored(); !reflect.DeepEqual(got, want) {
		t.Fatalf("stored selection = %v, want %v", got, want)
	}

	// Exclusions-only stays the explicit-none carrier (never auto-detect).
	if err := svc.SetBackupPaths(ctx, "plex", []string{"!" + hostPlex}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	if want := []string{"!" + root + "/user/appdata/plex"}; !reflect.DeepEqual(stored(), want) {
		t.Fatalf("exclusions-only stored = %v, want %v", stored(), want)
	}

	// [] clears to auto-detection byte-for-byte.
	if err := svc.SetBackupPaths(ctx, "plex", []string{}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	if got := stored(); len(got) != 0 {
		t.Fatalf("empty list must persist [] (auto-detect), got %v", got)
	}
}

// TestBackupNarrowedSelectionUsesMaximalIncludes pins success criterion 2 as
// amended by the 2026-09-09 gap-closure decision (review finding WR-01, plan
// 01-05): after a narrowed tree selection (whole mount kept, one branch
// deselected), a backup hands restic EXACTLY the maximal-root container-form
// includes as positionals AND enforces the stored exclusion branch strictly
// below an included root as a restic --exclude pattern appended to the backup
// argv — the snapshot content finally matches what the stored selection
// advertises. The accepted cost: the derived pattern lands in the snapshot's
// restic Excludes metadata (the exclusions editor's user-owned surface), a
// consequence the user decision explicitly accepts. The positional half is
// unchanged, and the stored AppdataPaths stays excludes-free — restore mapping
// (mapRestorePaths) consumes it, so no "!"-prefixed entry may ever reach it.
func TestBackupNarrowedSelectionUsesMaximalIncludes(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// The excluded branch EXISTS on disk — the maximal-root include must still
	// be the only positional (narrowing is the selection's job, not the
	// existence filter's).
	for _, p := range []string{root + "/user/appdata/plex/config", root + "/user/appdata/plex/transcoding"} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Narrow: the whole appdata mount kept, the transcoding branch deselected.
	if err := svc.SetBackupPaths(ctx, "plex", []string{
		"/mnt/user/appdata/plex", "!/mnt/user/appdata/plex/transcoding",
	}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	if _, err := svc.Backup(ctx, "plex"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	wantPaths := []string{root + "/user/appdata/plex"}
	if !reflect.DeepEqual(eng.lastPaths, wantPaths) {
		t.Fatalf("restic positionals = %v, want %v (maximal-root includes only)", eng.lastPaths, wantPaths)
	}
	// The exclusion branch, in the same container-form namespace the positionals
	// walk (stored entries are already absolute container paths — no translation).
	wantExcludes := []string{root + "/user/appdata/plex/transcoding"}
	if !reflect.DeepEqual(eng.lastExcludes, wantExcludes) {
		t.Fatalf("restic excludes = %v, want %v (the stored exclusion branch enforced on the argv)", eng.lastExcludes, wantExcludes)
	}
	// Restore-safety half: AppdataPaths is what mapRestorePaths consumes — it
	// must stay exactly the positional list with no "!"-prefixed entry.
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tg.AppdataPaths, wantPaths) {
		t.Fatalf("stored AppdataPaths = %v, want %v (includes only)", tg.AppdataPaths, wantPaths)
	}
	for _, p := range tg.AppdataPaths {
		if strings.HasPrefix(p, api.ExclusionPrefix) {
			t.Fatalf("stored AppdataPaths must never carry an exclusion entry, got %q", p)
		}
	}
}

// TestBackupExcludeCachesUnion pins the RESTIC-01 compile step (D-06): Backup
// folds the stored per-root CACHEDIR.TAG toggles into the item-level boolean
// union that drives restic's --exclude-caches flag. Literal A1 reading (Phase 3
// research): the union is computed over the STORED map, independent of whether
// that root is currently included in the selection — a toggled-on root that is
// deselected while other roots back up still fires the flag. An all-false or
// cleared map leaves the union false, so argv stays byte-identical to before
// the feature existed.
func TestBackupExcludeCachesUnion(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Two roots on disk so the A1 edge can deselect one while the other still
	// carries the backup.
	for _, p := range []string{root + "/user/appdata/plex", root + "/user/media"} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
			{Type: "bind", Source: "/mnt/user/media", Destination: "/media"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	backup := func(want bool, step string) {
		t.Helper()
		if _, err := svc.Backup(ctx, "plex"); err != nil {
			t.Fatalf("%s: backup: %v", step, err)
		}
		if eng.lastMode.ExcludeCaches != want {
			t.Fatalf("%s: Mode.ExcludeCaches = %v, want %v", step, eng.lastMode.ExcludeCaches, want)
		}
	}

	// A1 edge: the toggled-on appdata root is DESELECTED (only media backs up)
	// and the union still fires — the union reads the stored map, never the
	// current selection.
	if err := svc.SetExcludeCaches(ctx, "plex", map[string]bool{"/mnt/user/appdata/plex": true}); err != nil {
		t.Fatalf("SetExcludeCaches: %v", err)
	}
	if err := svc.SetBackupPaths(ctx, "plex", []string{"/mnt/user/media"}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	backup(true, "union over the stored map fires with the toggled root deselected")

	// All-false map: union false (byte-identical argv).
	if err := svc.SetExcludeCaches(ctx, "plex", map[string]bool{"/mnt/user/appdata/plex": false, "/mnt/user/media": false}); err != nil {
		t.Fatalf("SetExcludeCaches all-false: %v", err)
	}
	backup(false, "all-false map")

	// Cleared (never-set) map: union false.
	if err := svc.SetExcludeCaches(ctx, "plex", nil); err != nil {
		t.Fatalf("SetExcludeCaches nil: %v", err)
	}
	backup(false, "cleared map")
}

// TestBackupSelectionExcludesMergeAfterUserPatterns pins the merged argv order
// (WR-01 gap closure, 2026-09-09 user decision): user-owned exclude patterns
// keep their position — resolved through the existing pattern resolver — and
// the selection-derived tail (excludedBranches) is appended AFTER them,
// additive and deterministic; both classes share the same container-form
// namespace. The merge must not disturb the positionals: they stay the
// maximal-root includes.
func TestBackupSelectionExcludesMergeAfterUserPatterns(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// The excluded branch EXISTS on disk — same fixture discipline as the
	// narrowed-selection test above (narrowing is the selection's job, not the
	// existence filter's).
	for _, p := range []string{root + "/user/appdata/plex/config", root + "/user/appdata/plex/transcoding"} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Seed user excludes through the public setter BEFORE the backup
	// ("*.tmp" has no slash, so it resolves verbatim as a basename pattern).
	if err := svc.SetExcludes(ctx, "plex", []string{"*.tmp"}); err != nil {
		t.Fatalf("SetExcludes: %v", err)
	}
	// Mixed selection: the whole appdata mount kept, the transcoding branch
	// deselected.
	if err := svc.SetBackupPaths(ctx, "plex", []string{
		"/mnt/user/appdata/plex", "!/mnt/user/appdata/plex/transcoding",
	}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	if _, err := svc.Backup(ctx, "plex"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	wantExcludes := []string{"*.tmp", root + "/user/appdata/plex/transcoding"}
	if !reflect.DeepEqual(eng.lastExcludes, wantExcludes) {
		t.Fatalf("restic excludes = %v, want %v (user patterns first, selection-derived tail appended)", eng.lastExcludes, wantExcludes)
	}
	wantPaths := []string{root + "/user/appdata/plex"}
	if !reflect.DeepEqual(eng.lastPaths, wantPaths) {
		t.Fatalf("restic positionals = %v, want %v (the merge must not disturb positionals)", eng.lastPaths, wantPaths)
	}
}

// TestBackupPathsExclusionsOnlyIsNotRefused pins the explicit-none semantics
// (01-CONTEXT.md encoding Q3): an exclusions-only stored selection is the user
// saying "back up nothing of this container on purpose" — NOT a vanished share
// — so the #181 guard must let it through and the run proceeds definition-only
// via the existing empty-AppdataPaths orchestrator path. Before the
// classification this container was refused as "not reachable" forever
// (01-RESEARCH.md Pitfall 2).
func TestBackupPathsExclusionsOnlyIsNotRefused(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name: "/plex", Image: "plex:latest", Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/plex", Destination: "/config"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Everything deselected: the stored list is non-empty (explicit) but holds
	// zero includes.
	if err := svc.SetBackupPaths(ctx, "plex", []string{"!/mnt/user/appdata/plex"}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}
	sum, err := svc.Backup(ctx, "plex")
	if err != nil {
		t.Fatalf("an explicitly deselected container must not be refused as not reachable: %v", err)
	}
	if sum.SnapshotID != "" || len(eng.backedUp) != 0 {
		t.Fatalf("expected a definition-only backup (no restic), got sum=%+v calls=%d", sum, len(eng.backedUp))
	}
}

// TestContainerMountsFlagsMissingCustomPath verifies the #115 flag: a stored
// custom selection whose folder no longer exists under the host mount is returned
// with Exists=false (so the UI can say "no data folder detected"), while an
// existing custom path is Exists=true.
func TestContainerMountsFlagsMissingCustomPath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey: strings.Repeat("a", 64), DataDir: dir,
		HostMountRoot: root, HostSourceRoot: "/mnt",
	}
	st := newMemStore(t)
	mustSettings(t, st)

	// One real folder (exists) and one that never existed on disk.
	realCP := root + "/user/present"
	if err := os.MkdirAll(realCP, 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{Name: "/app", Image: "app:latest"}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Store both as explicit custom selections (host paths, both reachable; only
	// one exists on disk). SetBackupPaths does not require existence.
	if err := svc.SetBackupPaths(ctx, "app", []string{"/mnt/user/present", "/mnt/user/gone"}, ""); err != nil {
		t.Fatalf("SetBackupPaths: %v", err)
	}

	_, custom, _, _, err := svc.ContainerMounts(ctx, "app")
	if err != nil {
		t.Fatalf("ContainerMounts: %v", err)
	}
	got := map[string]bool{}
	for _, c := range custom {
		got[c.Path] = c.Exists
	}
	if len(custom) != 2 {
		t.Fatalf("expected 2 custom paths, got %d (%+v)", len(custom), custom)
	}
	if exists, ok := got["/mnt/user/present"]; !ok || !exists {
		t.Fatalf("existing custom path must be Exists=true, got %+v", custom)
	}
	if exists, ok := got["/mnt/user/gone"]; !ok || exists {
		t.Fatalf("missing custom path must be flagged Exists=false, got %+v", custom)
	}
}

// TestServiceBackupTranslatesHostAppdataPath pins the box-gate fix: the broad
// mount is host /mnt → container /host/user, so host /mnt/user/appdata/<x> is
// reachable at /host/user/USER/appdata/<x> (note the extra "user" segment). Docker
// reports the bind source as the HOST path; BombVault translates it via
// HOST_SOURCE_ROOT (=/mnt) → HOST_MOUNT_ROOT and backs up the real, correctly
// cased dir — not a guess. Non-appdata binds (media) are excluded.
func TestServiceBackupTranslatesHostAppdataPath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{
		AppKey:           strings.Repeat("a", 64),
		DataDir:          dir,
		HostMountRoot:    root,                // container side; the whole host /mnt is mounted here
		HostSourceRoot:   "/mnt",              // the full /mnt is mounted (covers /mnt/user + cache pools)
		DataRootSegments: []string{"appdata"}, // config.Load's default; this test builds Config by hand
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// The translated appdata dirs must exist (backup filters out missing paths).
	for _, p := range []string{root + "/user/appdata/pingvin_share_x/data", root + "/user/appdata/pingvin_share_x/images"} {
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	// Exactly the box-gate container: appdata binds under /mnt/user/appdata (real
	// lowercase dir though the name is mixed-case) + a media bind that must NOT be
	// backed up. Translation must yield <root>/user/appdata/... (the extra "user").
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:  "/Pingvin-Share-X",
		Image: "smp46/pingvin-share-x:latest",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/user/appdata/pingvin_share_x/data", Destination: "/opt/app/backend/data"},
			{Type: "bind", Source: "/mnt/user/appdata/pingvin_share_x/images", Destination: "/opt/app/frontend/public/img"},
			{Type: "bind", Source: "/mnt/user/Media", Destination: "/media"}, // not appdata → excluded
			{Type: "bind", Source: "/etc/localtime", Destination: "/etc/localtime"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.Backup(context.Background(), "Pingvin-Share-X"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	for _, want := range []string{
		root + "/user/appdata/pingvin_share_x/data",
		root + "/user/appdata/pingvin_share_x/images",
	} {
		if !contains(eng.lastPaths, want) {
			t.Fatalf("expected translated container path %q, got %v", want, eng.lastPaths)
		}
	}
	for _, p := range eng.lastPaths {
		if strings.Contains(p, "Media") || p == "/etc/localtime" {
			t.Fatalf("non-appdata mount must be excluded, got %v", eng.lastPaths)
		}
	}
}

// TestServiceSetIncludeFindOrCreate verifies that SetInclude creates the target
// row when it does not exist yet, rather than returning an error.
func TestServiceSetIncludeFindOrCreate(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root, HostSourceRoot: "/mnt", DataRootSegments: []string{"appdata"}}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// Realistic appdata bind mount: host /mnt/appdata/radarr → container
	// <root>/appdata/radarr (the mount branch captures it from inspect).
	appdata := root + "/appdata/radarr"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:  "/radarr",
		Image: "radarr:latest",
		Mounts: []model.Mount{
			{Type: "bind", Source: "/mnt/appdata/radarr", Destination: "/config"},
		},
	}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	// No target exists — SetInclude must find-or-create it.
	if err := svc.SetInclude(context.Background(), "radarr", true); err != nil {
		t.Fatalf("SetInclude (find-or-create): %v", err)
	}
	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("target must have been created: %v", err)
	}
	if !tg.IncludeInSchedule {
		t.Fatal("include flag must be true after SetInclude")
	}
	if !contains(tg.AppdataPaths, appdata) {
		t.Fatalf("expected appdata path from inspect, got %v", tg.AppdataPaths)
	}

	// Calling again (target already exists) must be idempotent.
	if err := svc.SetInclude(context.Background(), "radarr", false); err != nil {
		t.Fatalf("SetInclude (already exists): %v", err)
	}
	tg2, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatal(err)
	}
	if tg2.IncludeInSchedule {
		t.Fatal("include flag must be false after second SetInclude")
	}
}

// TestServiceSetIncludeInspectFailFallback verifies that SetInclude still
// succeeds when docker inspect fails (a fallback path is used).
func TestServiceSetIncludeInspectFailFallback(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: "/host/user"}
	st := newMemStore(t)

	d := &fakeServiceDocker{inspectErr: errors.New("no such container")}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.SetInclude(context.Background(), "unknown", true); err != nil {
		t.Fatalf("SetInclude must not fail when inspect errors: %v", err)
	}
	tg, err := st.GetTargetByContainer("unknown")
	if err != nil {
		t.Fatalf("target must have been created via fallback: %v", err)
	}
	if !tg.IncludeInSchedule {
		t.Fatal("include flag must be true")
	}
	// #115: with inspect failing AND no conventional appdata folder on disk, NO
	// phantom placeholder path may be stored (it would show as a selected folder
	// that backs up nothing). The container is definition-only until pointed at a
	// real folder.
	if len(tg.AppdataPaths) != 0 {
		t.Fatalf("no phantom appdata path must be stored when the conventional folder does not exist, got %v", tg.AppdataPaths)
	}
}

// TestServiceSetIncludeInspectFailFallbackExistingDir verifies the complementary
// case: when inspect fails but the conventional <mountRoot>/appdata/<name> folder
// DOES exist on disk, it is still stored (the common, non-phantom case is
// unchanged by the #115 guard).
func TestServiceSetIncludeInspectFailFallbackExistingDir(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	appdata := root + "/appdata/known"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}

	d := &fakeServiceDocker{inspectErr: errors.New("no such container")}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.SetInclude(context.Background(), "known", true); err != nil {
		t.Fatalf("SetInclude: %v", err)
	}
	tg, err := st.GetTargetByContainer("known")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(tg.AppdataPaths, appdata) {
		t.Fatalf("an existing conventional appdata folder must still be stored, got %v", tg.AppdataPaths)
	}
}

// TestServiceSetIncludeAll verifies the one-click action toggles the
// include_in_schedule flag for EVERY installed container, find-or-creating a
// target row for any container that has not been backed up yet.
func TestServiceSetIncludeAll(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: "/host/user"}
	st := newMemStore(t)

	// Two installed containers, neither with a target row yet. Inspect fails so
	// the fallback path is exercised (the point is the loop, not appdata resolution).
	d := &fakeServiceDocker{
		listOut: []dockercli.ContainerInfo{
			{Name: "plex"},
			{Name: "sonarr"},
		},
		inspectErr: errors.New("no such container"),
	}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.SetIncludeAll(context.Background(), true); err != nil {
		t.Fatalf("SetIncludeAll(true): %v", err)
	}
	for _, name := range []string{"plex", "sonarr"} {
		tg, err := st.GetTargetByContainer(name)
		if err != nil {
			t.Fatalf("target %q must have been created: %v", name, err)
		}
		if !tg.IncludeInSchedule {
			t.Fatalf("include flag must be true for %q", name)
		}
	}

	// Excluding all flips every flag back.
	if err := svc.SetIncludeAll(context.Background(), false); err != nil {
		t.Fatalf("SetIncludeAll(false): %v", err)
	}
	for _, name := range []string{"plex", "sonarr"} {
		tg, err := st.GetTargetByContainer(name)
		if err != nil {
			t.Fatal(err)
		}
		if tg.IncludeInSchedule {
			t.Fatalf("include flag must be false for %q", name)
		}
	}
}

// TestServiceSetIncludeAllOrphans pins #232: a container that is gone from the
// host (typically a renamed one) keeps its target row, and while that row is
// scheduled every run records a skip for it. "Exclude all" has to reach it, or
// the only way off the schedule is deleting its backups. "Include all" must not,
// or one click puts every removed container back into that skip loop.
func TestServiceSetIncludeAllOrphans(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir(), HostMountRoot: "/host/user"}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{
		listOut:    []dockercli.ContainerInfo{{Name: "radarr"}},
		inspectErr: errors.New("no such container"),
	}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.SetIncludeAll(context.Background(), true); err != nil {
		t.Fatalf("SetIncludeAll(true): %v", err)
	}
	tg, err := st.GetTargetByContainer("radarr-movies")
	if err != nil {
		t.Fatal(err)
	}
	if tg.IncludeInSchedule {
		t.Fatal("include all must not schedule a container that is no longer installed")
	}

	if err := st.SetInclude("radarr-movies", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetIncludeAll(context.Background(), false); err != nil {
		t.Fatalf("SetIncludeAll(false): %v", err)
	}
	tg, err = st.GetTargetByContainer("radarr-movies")
	if err != nil {
		t.Fatal(err)
	}
	if tg.IncludeInSchedule {
		t.Fatal("exclude all must also unschedule a container that is no longer installed")
	}
}

// TestForgetTargetRemovesContainerEntry is the container half of
// TestForgetVMTargetRemovesEntry (#232): a not-installed container with no
// backups can leave the list without going through "Delete all backups", and
// removing the entry never touches a repository.
func TestForgetTargetRemovesContainerEntry(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "Nexterm"}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	if err := svc.ForgetTarget(context.Background(), "Nexterm"); err != nil {
		t.Fatalf("ForgetTarget: %v", err)
	}
	if _, err := st.GetTargetByContainer("Nexterm"); err == nil {
		t.Fatal("container target should be gone after ForgetTarget")
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("removing an entry must not forget snapshots, forgot %v", eng.forgotten)
	}
}

// TestForgetTargetRefusesInstalledContainer: removing only the entry is meant for
// a container that is gone. A card left open while the container was recreated
// under its old name must not wipe a live container's settings and history.
func TestForgetTargetRefusesInstalledContainer(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr-movies"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	if err := svc.ForgetTarget(context.Background(), "radarr-movies"); err == nil {
		t.Fatal("ForgetTarget must refuse a container that is installed")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatalf("the installed container's entry must stay: %v", err)
	}
}

// TestServiceSetVMIncludeAll verifies the VM one-click action toggles the flag
// for every live VM (find-or-creating its target). An orphan (a known VM target
// with no live domain) is only ever EXCLUDED by it, never included: while it is
// scheduled every run tries it again and logs a skip, the same trap #232 found
// on the container side.
func TestServiceSetVMIncludeAll(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: "/host/user"}
	st := newMemStore(t)

	// Pre-seed an orphan VM target (no live domain).
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "old-vm", Method: "graceful"}); err != nil {
		t.Fatal(err)
	}

	// virsh reports two live VMs; "old-vm" is NOT among them.
	v := listVMsVirsh{vms: []virshcli.VMInfo{
		{Name: "win11", State: "running"},
		{Name: "ubuntu", State: "shut off"},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.SetVMIncludeAll(context.Background(), true); err != nil {
		t.Fatalf("SetVMIncludeAll(true): %v", err)
	}
	for _, name := range []string{"win11", "ubuntu"} {
		tg, err := st.GetVMTargetByName(name)
		if err != nil {
			t.Fatalf("vm target %q must exist: %v", name, err)
		}
		if !tg.IncludeInSchedule {
			t.Fatalf("include flag must be true for vm %q", name)
		}
	}
	old, err := st.GetVMTargetByName("old-vm")
	if err != nil {
		t.Fatal(err)
	}
	if old.IncludeInSchedule {
		t.Fatal("include all must not schedule a VM that is no longer defined")
	}

	// Scheduled by hand before it went away: exclude all must still reach it.
	if err := st.SetVMInclude("old-vm", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetVMIncludeAll(context.Background(), false); err != nil {
		t.Fatalf("SetVMIncludeAll(false): %v", err)
	}
	for _, name := range []string{"win11", "ubuntu", "old-vm"} {
		tg, err := st.GetVMTargetByName(name)
		if err != nil {
			t.Fatal(err)
		}
		if tg.IncludeInSchedule {
			t.Fatalf("include flag must be false for vm %q", name)
		}
	}
}

// TestListVMsTrueNASDisplaysFriendlyName pins Task 4 of the VM
// service-layer-integration plan: on TrueNAS, ListVMs must display
// virshcli.VMInfo.FriendlyName in VMView.Name (so the UI shows a real name
// instead of the bare UUID libvirt uses on TrueNAS 26), while every internal
// lookup — the store.VMTarget match via byName[vm.Name] here, and (per
// service.go's other call sites) every virsh/backup/restore call elsewhere —
// keeps using vm.Name (the raw libvirt/UUID name). FriendlyName must never
// leak into an identifier role.
//
// It also pins the fix for the bug Task 4's own review deferred: VMView must
// carry the raw libvirt name in a SEPARATE field (LibvirtName) so the frontend
// can send that — not the display Name — back on every action call
// (backup/restore/forget/etc). Before this fix, VMView had no field but Name,
// so the UI had no choice but to POST the friendly name to
// /api/vms/{name}/..., which virsh always rejects as "domain not found" on
// TrueNAS. See internal/api/handlers.go's vmNameParam: it does zero
// resolution and passes the path segment straight to virsh.
func TestListVMsTrueNASDisplaysFriendlyName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)

	const rawName = "550e8400-e29b-41d4-a716-446655440000"
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: rawName, Method: "live"}); err != nil {
		t.Fatal(err)
	}
	settings := mustSettings(t, st)
	settings.VMsEnabled = true
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	v := listVMsVirsh{vms: []virshcli.VMInfo{
		{Name: rawName, State: "running", FriendlyName: "debian"},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	svc.SetPlatform(platform.TrueNAS{})

	views, err := svc.ListVMs(context.Background())
	if err != nil {
		t.Fatalf("ListVMs: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 view, got %d: %+v", len(views), views)
	}
	got := views[0]
	if got.Name != "debian" {
		t.Fatalf("VMView.Name = %q, want the resolved friendly name %q (raw name %q must not leak into the display value)", got.Name, "debian", rawName)
	}
	// The byName[vm.Name] target lookup must still have matched via the RAW
	// name — proven by the target's Method ("live") having been applied to
	// this view, not the target-lookup default ("graceful").
	if got.Method != "live" {
		t.Fatalf("Method = %q, want %q — byName lookup must key on the raw name (%q), not the friendly name", got.Method, "live", rawName)
	}
	// VMView.LibvirtName must carry the RAW name — never FriendlyName — so the
	// frontend has a stable identifier to send back on every action call
	// (backup/restore/snapshots/forget/method/include), distinct from the
	// display-only Name above. The two fields must differ here (that's the
	// whole point of TrueNAS's friendly-name display).
	if got.LibvirtName != rawName {
		t.Fatalf("VMView.LibvirtName = %q, want the raw libvirt name %q (the frontend needs this — not the display Name — for every backend action call)", got.LibvirtName, rawName)
	}
	if got.LibvirtName == got.Name {
		t.Fatalf("VMView.LibvirtName (%q) must differ from the display Name (%q) on TrueNAS when a friendly name was resolved", got.LibvirtName, got.Name)
	}
}

// TestListVMsUnraidUnaffectedByFriendlyName pins the other half of Task 4:
// on any non-TrueNAS platform (Unraid here), FriendlyName must never be
// consulted — VMView.Name must equal the raw virsh name exactly as before
// this task, even when a VM's List entry happens to carry a different
// FriendlyName value (proving the gate is on platform.Kind(), never on
// FriendlyName happening to differ from Name).
func TestListVMsUnraidUnaffectedByFriendlyName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)

	settings := mustSettings(t, st)
	settings.VMsEnabled = true
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	const rawName = "10_Windows"
	v := listVMsVirsh{vms: []virshcli.VMInfo{
		// A misleading FriendlyName the shape-based classifier could produce
		// (see the gotcha documented on virshcli.VMInfo.FriendlyName) — must
		// be ignored entirely off TrueNAS.
		{Name: rawName, State: "shut off", FriendlyName: "Windows"},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	svc.SetPlatform(platform.Unraid{})

	views, err := svc.ListVMs(context.Background())
	if err != nil {
		t.Fatalf("ListVMs: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 view, got %d: %+v", len(views), views)
	}
	if got := views[0].Name; got != rawName {
		t.Fatalf("VMView.Name = %q, want the raw name %q unchanged on Unraid (FriendlyName must be ignored off TrueNAS)", got, rawName)
	}
	// Off TrueNAS, LibvirtName must equal Name exactly — both are the raw
	// name, so an Unraid user's action calls (which always used vm.Name, since
	// this platform never had a display/identifier split) are byte-for-byte
	// unaffected by this fix.
	if got := views[0].LibvirtName; got != rawName {
		t.Fatalf("VMView.LibvirtName = %q, want the raw name %q on Unraid", got, rawName)
	}
	if views[0].LibvirtName != views[0].Name {
		t.Fatalf("VMView.LibvirtName (%q) must equal Name (%q) off TrueNAS — no regression for platforms with no friendly-name distinction", views[0].LibvirtName, views[0].Name)
	}
}

// TestListVMsOrphanLibvirtNameEqualsName pins the orphan branch of ListVMs
// (a VMTarget whose domain is no longer defined on the host, state
// "not-installed"): it has no live virshcli.VMInfo to resolve a friendly name
// from, so LibvirtName must equal Name there too — both the stored target's
// raw name. Without this, a TrueNAS VM that goes orphaned would get an EMPTY
// LibvirtName (the zero value), breaking "Forget" for exactly the row that
// most needs it.
func TestListVMsOrphanLibvirtNameEqualsName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)

	const rawName = "550e8400-e29b-41d4-a716-446655440000"
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: rawName, Method: "graceful"}); err != nil {
		t.Fatal(err)
	}
	settings := mustSettings(t, st)
	settings.VMsEnabled = true
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	// No live domains at all — the target above is an orphan.
	v := listVMsVirsh{vms: []virshcli.VMInfo{}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	svc.SetPlatform(platform.TrueNAS{})

	views, err := svc.ListVMs(context.Background())
	if err != nil {
		t.Fatalf("ListVMs: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 orphan view, got %d: %+v", len(views), views)
	}
	got := views[0]
	if got.State != "not-installed" {
		t.Fatalf("State = %q, want %q", got.State, "not-installed")
	}
	if got.Name != rawName || got.LibvirtName != rawName {
		t.Fatalf("orphan VMView = {Name:%q LibvirtName:%q}, want both %q", got.Name, got.LibvirtName, rawName)
	}
}

// listVMsVirsh is a fakeVirsh whose List returns a configured set of VMs, for
// the SetVMIncludeAll test (the base fakeVirsh always returns an empty list).
type listVMsVirsh struct {
	fakeVirsh
	vms []virshcli.VMInfo
}

func (v listVMsVirsh) List(_ context.Context) ([]virshcli.VMInfo, error) { return v.vms, nil }

// countingVirsh records List calls (and can make List fail), so a test can prove
// ListVMs does or does not reach libvirt.
type countingVirsh struct {
	fakeVirsh
	listCalls int
	listErr   error
}

func (c *countingVirsh) List(context.Context) ([]virshcli.VMInfo, error) {
	c.listCalls++
	return nil, c.listErr
}

// TestListVMsSkipsVirshWhenDomainDisabled pins the BJZwart fix: with the VMs
// domain disabled, ListVMs must NOT reach libvirt over SSH (which spammed the
// container log on every dashboard load); with it enabled, it must.
func TestListVMsSkipsVirshWhenDomainDisabled(t *testing.T) {
	st := newMemStore(t)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir(), HostMountRoot: t.TempDir()}
	v := &countingVirsh{listErr: errors.New("ssh: could not resolve hostname")}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	// Disabled (default): no virsh call, no error.
	s := mustSettings(t, st)
	s.VMsEnabled = false
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListVMs(context.Background()); err != nil {
		t.Fatalf("ListVMs with VMs disabled must not error: %v", err)
	}
	if v.listCalls != 0 {
		t.Fatalf("virsh.List must NOT be called when the VMs domain is disabled, got %d calls", v.listCalls)
	}

	// Enabled: virsh IS consulted (and its error surfaces).
	s.VMsEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListVMs(context.Background()); err == nil {
		t.Fatal("ListVMs with VMs enabled must surface the virsh error")
	}
	if v.listCalls != 1 {
		t.Fatalf("virsh.List must be called once when enabled, got %d", v.listCalls)
	}
}

func TestServiceSnapshotsFilteredByContainer(t *testing.T) {
	dir := t.TempDir()
	// HostMountRoot is the test temp dir so the resolved repo lives under it and
	// the initialised-repo marker can be created.
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the repo as initialised so Snapshots calls the engine (a never-backed-up
	// repo returns an empty list, exercised elsewhere).
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The single repo holds snapshots for multiple containers; the per-container
	// endpoint must only return the ones tagged container:<name>.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:sonarr", "p1"}},
		{ID: "cccc3333", Tags: []string{"container:plex", "p1"}},
		{ID: "dddd4444", Tags: nil}, // untagged → excluded
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	got, err := svc.Snapshots(context.Background(), "plex", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 plex snapshots, got %d: %+v", len(got), got)
	}
	for _, s := range got {
		if !contains(s.Tags, "container:plex") {
			t.Fatalf("returned a non-plex snapshot: %+v", s)
		}
	}
}

// TestListSnapshotFilesScopedToContainer pins the access-control fix: the
// file-listing endpoint only lists files of a snapshot that belongs to the named
// container, so one container's tree can't be browsed through another's route.
func TestListSnapshotFilesScopedToContainer(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.ToSlash(dir) + "/backups/containers"
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{
			{ID: "aaaa1111", Tags: []string{"container:plex"}},
			{ID: "bbbb2222", Tags: []string{"container:sonarr"}},
		},
		lsEntries: []restic.FileEntry{{}},
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// plex's own snapshot lists.
	if files, err := svc.ListSnapshotFiles(context.Background(), "plex", "aaaa1111", ""); err != nil || len(files) != 1 {
		t.Fatalf("own snapshot must list files: files=%v err=%v", files, err)
	}
	// sonarr's snapshot must NOT be listable via plex's route.
	if _, err := svc.ListSnapshotFiles(context.Background(), "plex", "bbbb2222", ""); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}
}

// TestRestoreContainerToPath covers the alternate-folder (non-destructive)
// restore: it rejects a bad snapshot id BEFORE touching restic, rejects a target
// that escapes the host mount (the shared paths.Resolve containment guard), and
// on the happy path restores the WHOLE snapshot tree into the resolved target dir
// via the engine's restore-to-target method (RestoreInclude with include "/").
func TestRestoreContainerToPath(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the repo initialised so Snapshots reaches the engine.
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex"}},
		{ID: "bbbb2222", Tags: []string{"container:sonarr"}}, // foreign — must be refused
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Bad snapshot id is rejected before any restic call.
	if _, err := svc.RestoreContainerToPath(ctx, "plex", "local", "not-hex!", "user/restore/plex"); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
	if len(eng.restored) != 0 {
		t.Fatalf("must not restore on a bad snapshot id, got %v", eng.restored)
	}

	// A target escaping the host mount (../) is refused by the containment guard.
	if _, err := svc.RestoreContainerToPath(ctx, "plex", "local", "aaaa1111", "../escape"); err == nil {
		t.Fatal("expected a containment error for a path escaping the host mount")
	}
	if len(eng.restored) != 0 {
		t.Fatalf("must not restore when the target escapes the mount, got %v", eng.restored)
	}

	// A foreign snapshot (sonarr's) must not be extractable through plex's route.
	if _, err := svc.RestoreContainerToPath(ctx, "plex", "local", "bbbb2222", "user/restore/plex"); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}

	// Happy path: the whole snapshot is restored into the resolved target dir.
	target, err := svc.RestoreContainerToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex")
	if err != nil {
		t.Fatalf("RestoreContainerToPath: %v", err)
	}
	wantTarget := root + "/user/restore/plex"
	if target != wantTarget {
		t.Fatalf("resolved target = %q, want %q", target, wantTarget)
	}
	if _, statErr := os.Stat(wantTarget); statErr != nil {
		t.Fatalf("target dir must be created after containment passes: %v", statErr)
	}
	// The fake records repo:snapshot:include->target; include "/" = whole snapshot.
	if len(eng.restored) != 1 || !strings.Contains(eng.restored[0], "aaaa1111:/->"+wantTarget) {
		t.Fatalf("expected a whole-snapshot restore-to-target, got %v", eng.restored)
	}
}

// TestRestoreContainerFiles covers the multi-select file restore: it is
// confirm-gated, rejects a bad snapshot id and an empty selection before touching
// restic, refuses a foreign snapshot, refuses an in-place path that escapes the
// host mount and a target folder that escapes it, and on the happy path extracts
// the selection into a resolved alternate folder (created only after containment
// passes) via the engine.
func TestRestoreContainerFiles(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the repo initialised so Snapshots reaches the engine.
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex"}},
		{ID: "bbbb2222", Tags: []string{"container:sonarr"}}, // foreign — must be refused
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()
	fileA := root + "/appdata/plex/a.conf"

	// Not confirmed → refused before any restic call.
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", []string{fileA}, "user/restore/plex", false); !errors.Is(err, backup.ErrNotConfirmed) {
		t.Fatalf("expected ErrNotConfirmed, got %v", err)
	}
	// Bad snapshot id.
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "not-hex!", []string{fileA}, "user/restore/plex", true); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
	// Empty selection.
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", nil, "user/restore/plex", true); err == nil {
		t.Fatal("expected an error for an empty selection")
	}
	// A foreign snapshot (sonarr's) must not be restorable through plex's route.
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "bbbb2222", []string{fileA}, "user/restore/plex", true); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}
	// An in-place path escaping the host mount is refused (empty target = in place).
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", []string{"/etc/passwd"}, "", true); err == nil {
		t.Fatal("expected a containment error for an in-place path outside the mount")
	}
	// A target folder escaping the host mount (../) is refused by the guard.
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", []string{fileA}, "../escape", true); err == nil {
		t.Fatal("expected a containment error for a target escaping the mount")
	}
	if len(eng.restored) != 0 {
		t.Fatalf("no restore must have run on a rejected request, got %v", eng.restored)
	}

	// Happy path, into an alternate folder: the resolved dir is created and both
	// selected paths land in it below the folder they share, in order.
	fileB := root + "/appdata/plex/sub/b.dat"
	target, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", []string{fileA, fileB}, "user/restore/plex", true)
	if err != nil {
		t.Fatalf("to-folder restore: %v", err)
	}
	wantTarget := root + "/user/restore/plex"
	if target != wantTarget {
		t.Fatalf("resolved target = %q, want %q", target, wantTarget)
	}
	if _, statErr := os.Stat(wantTarget); statErr != nil {
		t.Fatalf("target dir must be created after containment passes: %v", statErr)
	}
	shared := root + "/appdata/plex"
	if len(eng.restored) != 2 ||
		!strings.HasSuffix(eng.restored[0], "aaaa1111:"+shared+"|/a.conf->"+wantTarget) ||
		!strings.HasSuffix(eng.restored[1], "aaaa1111:"+shared+"|/sub/b.dat->"+wantTarget) {
		t.Fatalf("expected both files restored below %s into the folder, got %v", shared, eng.restored)
	}

	// Mid-batch failure: the second of three paths fails, so the error names the
	// progress (how many went through) and the remaining path is not attempted.
	eng.restored = nil
	eng.restoreErrPath = "/sub/b.dat"
	if _, err := svc.RestoreContainerFiles(ctx, "plex", "local", "aaaa1111", []string{fileA, fileB, fileA}, "user/restore/plex", true); err == nil || !strings.Contains(err.Error(), "restored 1 of 3 files") {
		t.Fatalf("expected a progress-annotated mid-batch error, got %v", err)
	}
	if len(eng.restored) != 1 {
		t.Fatalf("must stop at the failing path (only the first should have run), got %v", eng.restored)
	}
}

// restoreTestService builds a service with an initialised containers repo, a
// plex-tagged snapshot ("aaaa1111") in the fake engine, and a real temp host
// mount root — the shared setup for the async-restore (Start*) tests. It
// returns the service, store, engine and the resolved mount root.
func restoreTestService(t *testing.T, eng *fakeResticEngine) (*api.Service, *store.Repo, string) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the repo initialised so Snapshots reaches the engine.
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng.snaps = []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:plex"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st, root
}

// TestStartRestoreSingleFlight pins the shared single-flight guard for the
// async restore starters: while one restore is in flight, every other restore
// starter — and a backup, which shares the same guard — must be rejected busy
// (started=false, no error), so a restore can never overlap a backup or another
// restore (they contend on repo locks and container stop/start).
func TestStartRestoreSingleFlight(t *testing.T) {
	eng := &fakeResticEngine{blockRestore: make(chan struct{})}
	svc, _, root := restoreTestService(t, eng)
	ctx := context.Background()
	fileA := root + "/appdata/plex/a.conf"

	// First restore starts (and blocks inside the engine); the resolved target is
	// returned in the ack.
	target, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex")
	if err != nil || !started {
		t.Fatalf("first restore should start: started=%v err=%v", started, err)
	}
	if want := root + "/user/restore/plex"; target != want {
		t.Fatalf("ack target = %q, want %q", target, want)
	}

	// The guard is set synchronously by the starters, so every second call sees a
	// run in flight regardless of goroutine scheduling.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex2"); err != nil || started {
		t.Fatalf("second to-folder restore must be rejected busy: started=%v err=%v", started, err)
	}
	if _, started, err := svc.StartRestoreFiles(ctx, "plex", "local", "aaaa1111", []string{fileA}, "user/restore/plex", true, api.RestoreOptions{}); err != nil || started {
		t.Fatalf("a files restore must be rejected busy: started=%v err=%v", started, err)
	}
	if started, err := svc.StartRestore(ctx, "plex", "aaaa1111", "local", api.RestoreOptions{}); err != nil || started {
		t.Fatalf("an in-place restore must be rejected busy: started=%v err=%v", started, err)
	}
	if started, err := svc.StartRestoreVM(ctx, "win11", "aaaa1111", "local", api.RestoreOptions{}); err != nil || started {
		t.Fatalf("a VM restore must be rejected busy: started=%v err=%v", started, err)
	}
	if started, _ := svc.StartBackup(ctx, "plex"); started {
		t.Fatal("a backup must be rejected while a restore is in flight (shared guard)")
	}

	close(eng.blockRestore) // let the restore finish
	waitForBackupDone(t, svc)
	if len(eng.restored) != 1 {
		t.Fatalf("exactly the first restore should have run, got %v", eng.restored)
	}
}

// TestStartRestoreValidationFailsFast pins the sync/async split: validation
// runs SYNCHRONOUSLY in every Start* restore wrapper, so a bad request fails
// immediately with a clear error, no goroutine is started, and the shared
// guard is released right away.
func TestStartRestoreValidationFailsFast(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, _, root := restoreTestService(t, eng)
	ctx := context.Background()
	fileA := root + "/appdata/plex/a.conf"

	// Bad snapshot id → synchronous ErrInvalidSnapshotID from every wrapper.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "not-hex!", "user/restore/plex"); !errors.Is(err, backup.ErrInvalidSnapshotID) || started {
		t.Fatalf("to-folder: want ErrInvalidSnapshotID + not started, got started=%v err=%v", started, err)
	}
	if _, started, err := svc.StartRestoreFiles(ctx, "plex", "local", "not-hex!", []string{fileA}, "user/restore/plex", true, api.RestoreOptions{}); !errors.Is(err, backup.ErrInvalidSnapshotID) || started {
		t.Fatalf("files: want ErrInvalidSnapshotID + not started, got started=%v err=%v", started, err)
	}
	if started, err := svc.StartRestore(ctx, "plex", "not-hex!", "local", api.RestoreOptions{}); !errors.Is(err, backup.ErrInvalidSnapshotID) || started {
		t.Fatalf("in-place: want ErrInvalidSnapshotID + not started, got started=%v err=%v", started, err)
	}
	if started, err := svc.StartRestoreVM(ctx, "win11", "not-hex!", "local", api.RestoreOptions{}); !errors.Is(err, backup.ErrInvalidSnapshotID) || started {
		t.Fatalf("vm: want ErrInvalidSnapshotID + not started, got started=%v err=%v", started, err)
	}

	// A foreign snapshot is refused synchronously too (ownership check).
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "bbbb2222", "user/restore/plex"); err == nil || !strings.Contains(err.Error(), "does not belong") || started {
		t.Fatalf("foreign snapshot must be refused synchronously, got started=%v err=%v", started, err)
	}

	// The guard must have been released by every failed validation (no goroutine
	// holds it), so a valid start is not wrongly answered "busy"...
	if svc.BackupInProgress() {
		t.Fatal("failed validation must release the single-flight guard")
	}
	// ...and no restore ever reached the engine.
	if len(eng.restored) != 0 {
		t.Fatalf("no restore must have run for rejected requests, got %v", eng.restored)
	}
}

// TestStartRestoreFilesRecordsRun pins the run-history bookkeeping of the async
// file-level restore: the detached run records a kind "restore" run against the
// container's target row — failed WITH the real restic error text, success WITH
// the snapshot id — so the outcome survives the browser going away.
func TestStartRestoreFilesRecordsRun(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st, root := restoreTestService(t, eng)
	ctx := context.Background()
	fileA := root + "/appdata/plex/a.conf"

	// The run is recorded against the container's target row.
	tg, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{fileA}})
	if err != nil {
		t.Fatal(err)
	}

	// Failure: the engine rejects the path — the run must be failed and carry the
	// real restic error text. Into a folder the include is the file below its
	// own folder.
	eng.restoreErrPath = "/a.conf"
	if _, started, err := svc.StartRestoreFiles(ctx, "plex", "local", "aaaa1111", []string{fileA}, "user/restore/plex", true, api.RestoreOptions{}); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	waitForBackupDone(t, svc)
	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("want 1 recorded run, got %d", len(runs))
	}
	failed := runs[0]
	if failed.TargetID != tg.ID || failed.Kind != "restore" || failed.Status != "failed" {
		t.Fatalf("want a failed kind=restore run for the target, got %+v", failed)
	}
	if !strings.Contains(failed.Error, "restore boom") {
		t.Fatalf("the run must carry the real restic error text, got %q", failed.Error)
	}

	// Success: the run must be success and carry the snapshot id.
	eng.restoreErrPath = ""
	if _, started, err := svc.StartRestoreFiles(ctx, "plex", "local", "aaaa1111", []string{fileA}, "user/restore/plex", true, api.RestoreOptions{}); err != nil || !started {
		t.Fatalf("second restore should start: started=%v err=%v", started, err)
	}
	waitForBackupDone(t, svc)
	runs, err = st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("want 2 recorded runs, got %d", len(runs))
	}
	// Both runs started within the same second, so the list order can tie —
	// find the success run by content instead of position.
	found := false
	for _, run := range runs {
		if run.Status != "success" {
			continue
		}
		found = true
		if run.Kind != "restore" || run.SnapshotID != "aaaa1111" || run.Error != "" {
			t.Fatalf("want a success kind=restore run with the snapshot id, got %+v", run)
		}
	}
	if !found {
		t.Fatalf("want a success run recorded, got %+v", runs)
	}
}

// TestRestoreCancelledRecordsCancelledNotError pins cancelled ≠ failed: when a
// restore's engine call returns context.Canceled (a user cancel via
// POST /api/restore/cancel), the recorded run is "cancelled", NOT "failed".
//
// Harness adaptation: the codebase has no restore-failure notifier (a failed
// restore is only logged), so the plan's "notifier.failureCalls" assertion is
// moot — this asserts the distinct run status. It drives the real async
// to-folder restore (the issue #24 path, StartRestoreToPath → finishRestoreRun)
// and waits for terminal state so the t.TempDir cleanup can't race the goroutine.
func TestRestoreCancelledRecordsCancelledNotError(t *testing.T) {
	eng := &fakeResticEngine{restoreErr: context.Canceled}
	svc, st, _ := restoreTestService(t, eng)
	ctx := context.Background()

	tg, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}})
	if err != nil {
		t.Fatal(err)
	}

	_, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex")
	if err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	waitForBackupDone(t, svc) // terminal state → run recorded, temp-dir cleanup race-free

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	var restore *store.Run
	for i := range runs {
		if runs[i].TargetID == tg.ID && runs[i].Kind == "restore" {
			restore = &runs[i]
			break
		}
	}
	if restore == nil {
		t.Fatalf("expected a recorded restore run, got %+v", runs)
	}
	if restore.Status != "cancelled" {
		t.Fatalf("a cancelled restore must record status %q, got %q", "cancelled", restore.Status)
	}
	if restore.Error == "restore boom" {
		t.Fatalf("a cancelled restore must not record a restic failure message, got %q", restore.Error)
	}
}

// TestRestoreHoldsDomainLockAgainstScheduledBackup pins the domain-lock layer
// of the restore execute paths: the scheduler calls s.Backup DIRECTLY and
// bypasses the batchActive single-flight guard by design, so the domain repo
// lock is the only layer a scheduled backup respects. A direct Backup of the
// same domain must therefore BLOCK until a running detached restore releases
// the lock — serialization, never overlap (in either direction).
func TestRestoreHoldsDomainLockAgainstScheduledBackup(t *testing.T) {
	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Start a detached restore and wait until it is INSIDE the engine — at that
	// point the restore execute path already holds the "containers" domain lock.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	// A scheduled-style DIRECT backup (no batchActive involved) must block on
	// the domain lock instead of overlapping the in-flight restore.
	backupDone := make(chan error, 1)
	go func() {
		_, err := svc.Backup(ctx, "plex")
		backupDone <- err
	}()
	select {
	case err := <-backupDone:
		t.Fatalf("backup completed while the restore held the domain lock (err=%v)", err)
	case <-time.After(200 * time.Millisecond):
		// Still blocked — serialized behind the restore, exactly as intended.
	}

	close(eng.blockRestore) // restore finishes → releases the domain lock
	select {
	case err := <-backupDone:
		if err != nil {
			t.Fatalf("backup after the restore released the lock: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("backup never ran after the restore released the domain lock")
	}
	waitForBackupDone(t, svc)
	if len(eng.restored) != 1 {
		t.Fatalf("exactly the restore should have hit the engine's restore path, got %v", eng.restored)
	}
}

// TestDeleteBackupsRefusedWhileDomainLocked pins the fix for the finding that
// DeleteBackups (the containers bulk-delete) was the sole destructive
// repo-mutating function in this file that never serialized against the
// "containers" domain lock — every sibling (DeleteBackupsVM,
// DeleteBackupsFileSet, DeleteSnapshot, PruneDomain) does. A live container
// Backup holds that lock for its whole run (potentially hours); without the
// fix, an unlocked bulk delete could race a concurrent `restic forget --prune`
// against the same repo files, especially on the FUSE/NFS/SMB shares this app
// targets where restic's own file lock isn't fully reliable.
//
// Mirrors TestRestoreHoldsDomainLockAgainstScheduledBackup's proof style: the
// lock is held by a REAL in-flight operation reached through the exported
// StartRestoreToPath (not an internal test-only lock helper), so this proves
// the lock is genuinely acquired end-to-end, not merely that some internal
// flag is set. tryLockDomainFor is a non-blocking TryLock, so a genuinely
// checked lock must refuse DeleteBackups AT ONCE — it must not hang waiting
// for the restore, and it must not silently proceed either.
func TestDeleteBackupsRefusedWhileDomainLocked(t *testing.T) {
	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Start a detached restore and wait until it is INSIDE the engine — at that
	// point the restore execute path already holds the "containers" domain lock.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	// DeleteBackups is refused at once while the restore holds the domain lock.
	deleteErr := make(chan error, 1)
	go func() { deleteErr <- svc.DeleteBackups(ctx, "plex", "") }()
	select {
	case err := <-deleteErr:
		if err == nil || !strings.Contains(err.Error(), "is running on") {
			t.Fatalf("expected an immediate domain-busy refusal, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DeleteBackups should refuse at once (TryLock never blocks), not hang")
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("no forget may reach the engine while the domain is locked, got %v", eng.forgotten)
	}

	// Once the restore releases the domain lock, DeleteBackups must succeed
	// normally — the fix serializes, it does not permanently wedge the domain.
	close(eng.blockRestore)
	waitForBackupDone(t, svc)
	if err := svc.DeleteBackups(ctx, "plex", ""); err != nil {
		t.Fatalf("DeleteBackups after the lock was released: %v", err)
	}
	if len(eng.forgotten) != 1 {
		t.Fatalf("expected the delete to reach the engine once the lock was free, got %v", eng.forgotten)
	}
}

// diffTagTestService builds a service with an initialised containers repo and the
// given snapshots, so a diff or a tag reaches the fake engine.
func diffTagTestService(t *testing.T, eng *fakeResticEngine) *api.Service {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc
}

// TestDiffSnapshots pins the snapshot-diff access control + happy path: a bad
// snapshot id is rejected before any restic call, a foreign snapshot (another
// container's) is refused, and a valid pair diffs through the engine and returns
// the summary the engine reports.
func TestDiffSnapshots(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{
			{ID: "aaaa1111", Tags: []string{"container:plex"}},
			{ID: "cccc3333", Tags: []string{"container:plex"}},
			{ID: "bbbb2222", Tags: []string{"container:sonarr"}}, // foreign — must be refused
		},
		diffResult: restic.DiffResult{AddedFiles: 3, RemovedFiles: 1, ChangedFiles: 2, AddedBytes: 4096, RemovedBytes: 512},
	}
	svc := diffTagTestService(t, eng)
	ctx := context.Background()

	// Bad snapshot id is rejected before any restic call.
	if _, err := svc.DiffBackups(ctx, "containers", "plex", "local", "not-hex!", "cccc3333"); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
	if len(eng.diffPairs) != 0 {
		t.Fatalf("must not diff on a bad snapshot id, got %v", eng.diffPairs)
	}

	// A foreign snapshot (sonarr's) must not be diffable through plex's route.
	if _, err := svc.DiffBackups(ctx, "containers", "plex", "local", "aaaa1111", "bbbb2222"); err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("foreign snapshot must be refused, got %v", err)
	}
	if len(eng.diffPairs) != 0 {
		t.Fatalf("must not diff a foreign snapshot, got %v", eng.diffPairs)
	}

	// Happy path: both snapshots belong to plex → diff runs and the summary is returned.
	got, err := svc.DiffBackups(ctx, "containers", "plex", "local", "aaaa1111", "cccc3333")
	if err != nil {
		t.Fatalf("DiffBackups: %v", err)
	}
	if got.DiffResult != eng.diffResult {
		t.Fatalf("diff result = %+v, want %+v", got, eng.diffResult)
	}
	if len(eng.diffPairs) != 1 || eng.diffPairs[0] != "aaaa1111->cccc3333" {
		t.Fatalf("expected a single diff aaaa1111->cccc3333, got %v", eng.diffPairs)
	}
}

// TestTagSnapshot pins the tag-add access control + sanitisation: a bad snapshot
// id is rejected, a tag with a comma is refused (restic tags are
// comma-separated), a tag under one of BombVault's own prefixes is refused, tags
// are trimmed and empties dropped, and a valid call tags the snapshot through
// the engine.
func TestTagSnapshot(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex"}},
	}}
	svc := diffTagTestService(t, eng)
	ctx := context.Background()

	// Bad snapshot id is rejected before any restic call.
	if err := svc.TagBackup(ctx, "containers", "plex", "local", "not-hex!", []string{"keep"}, nil); !errors.Is(err, backup.ErrInvalidSnapshotID) {
		t.Fatalf("expected ErrInvalidSnapshotID, got %v", err)
	}
	if len(eng.taggedSnaps) != 0 {
		t.Fatalf("must not tag on a bad snapshot id, got %v", eng.taggedSnaps)
	}

	// A tag containing a comma is refused (would split into two restic tags).
	if err := svc.TagBackup(ctx, "containers", "plex", "local", "aaaa1111", []string{"a,b"}, nil); err == nil || !strings.Contains(err.Error(), "comma") {
		t.Fatalf("comma tag must be refused, got %v", err)
	}
	if len(eng.taggedSnaps) != 0 {
		t.Fatalf("must not tag with an invalid tag, got %v", eng.taggedSnaps)
	}

	// A tag under one of BombVault's own prefixes is refused: it would place the
	// snapshot in an item's retention series or in its rename history.
	for _, tag := range []string{"container:other", "dbdump:plex", "formerly:plex-old", "zfs:cache/appdata", "imported", "blocks", "bv:direct"} {
		if err := svc.TagBackup(ctx, "containers", "plex", "local", "aaaa1111", []string{tag}, nil); err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Fatalf("%q must be refused as reserved, got %v", tag, err)
		}
	}
	if len(eng.taggedSnaps) != 0 {
		t.Fatalf("must not tag with a reserved tag, got %v", eng.taggedSnaps)
	}

	// Happy path: tags are trimmed, empties dropped, the snapshot is tagged.
	if err := svc.TagBackup(ctx, "containers", "plex", "local", "aaaa1111", []string{"  keep  ", "", "milestone"}, nil); err != nil {
		t.Fatalf("TagBackup: %v", err)
	}
	if len(eng.taggedSnaps) != 1 || eng.taggedSnaps[0] != "aaaa1111:keep,milestone" {
		t.Fatalf("expected aaaa1111 tagged keep,milestone, got %v", eng.taggedSnaps)
	}
}

// A lock an interrupted off-site copy or check left behind makes `restic tag`
// fail with "repository is already locked" (#29), so a tag clears stale locks
// before it takes its own.
func TestTagSnapshotUnlocksStaleLockBeforeTag(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex"}},
	}}
	svc := diffTagTestService(t, eng)
	ctx := context.Background()

	if err := svc.TagBackup(ctx, "containers", "plex", "local", "aaaa1111", []string{"keep"}, nil); err != nil {
		t.Fatalf("TagBackup: %v", err)
	}

	unlockIdx, tagIdx := -1, -1
	for i, call := range eng.callLog {
		switch call {
		case "Unlock":
			if unlockIdx == -1 {
				unlockIdx = i
			}
		case "Tag":
			if tagIdx == -1 {
				tagIdx = i
			}
		}
	}
	if unlockIdx == -1 {
		t.Fatalf("a stale lock is not cleared before tagging; call log = %v", eng.callLog)
	}
	if tagIdx == -1 {
		t.Fatalf("the snapshot was not tagged; call log = %v", eng.callLog)
	}
	if unlockIdx > tagIdx {
		t.Fatalf("Unlock came after Tag, got call log %v", eng.callLog)
	}

	// The stale-unlock is a plain (non-remove-all) unlock on the resolved repo.
	if len(eng.unlockRemoveAll) == 0 || eng.unlockRemoveAll[0] {
		t.Fatalf("stale-unlock must be a plain unlock (removeAll=false), got %v", eng.unlockRemoveAll)
	}
}

// `restic tag` takes an exclusive lock (#96). While a restore holds the domain
// lock, a tag answers busy at once and leaves the repository alone.
func TestTagSnapshotBusyWhileDomainLocked(t *testing.T) {
	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Hold the "containers" domain lock with an in-flight (blocked) restore.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	if err := svc.TagBackup(ctx, "containers", "plex", "local", "aaaa1111", []string{"keep"}, nil); err == nil || !strings.Contains(err.Error(), "is running on") {
		t.Fatalf("a tag on a busy domain returned %v, want the busy error", err)
	}
	if len(eng.taggedSnaps) != 0 {
		t.Fatalf("a tag on a busy domain reached the engine: %v", eng.taggedSnaps)
	}

	close(eng.blockRestore)   // let the restore finish
	waitForBackupDone(t, svc) // terminal → temp-dir cleanup race-free
}

// TestDeleteBackupsForgetsSnapshotsAndTarget verifies that deleting a container's
// backups forgets only that container's snapshots (tag-filtered) and removes its
// target from the store — the path used to clean up no-longer-installed containers.
func TestDeleteBackupsForgetsSnapshotsAndTarget(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the repo initialised so Snapshots reaches the engine.
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:sonarr", "p1"}}, // other container — must be left alone
		{ID: "cccc3333", Tags: []string{"container:plex", "p1"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackups(context.Background(), "plex", ""); err != nil {
		t.Fatalf("DeleteBackups: %v", err)
	}

	// Only plex's snapshots are forgotten.
	if len(eng.forgotten) != 2 || !contains(eng.forgotten, "aaaa1111") || !contains(eng.forgotten, "cccc3333") {
		t.Fatalf("expected aaaa1111+cccc3333 forgotten, got %v", eng.forgotten)
	}
	if contains(eng.forgotten, "bbbb2222") {
		t.Fatalf("forgot another container's snapshot: %v", eng.forgotten)
	}
	// Target is gone.
	if _, err := st.GetTargetByContainer("plex"); err == nil {
		t.Fatal("expected target to be deleted")
	}
}

// TestDeleteBackupsVMForgetsOnlyThatVMAndPrunes pins the one-shot VM bulk delete:
// it forgets ONLY the target VM's tagged snapshots (not other VMs'), prunes the
// freed space once it has answered, and drops the store target on the LOCAL source.
func TestDeleteBackupsVMForgetsOnlyThatVMAndPrunes(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "vms")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"vm:win11", "p2"}},
		{ID: "bbbb2222", Tags: []string{"vm:ubuntu", "p2"}}, // other VM — must be left alone
		{ID: "cccc3333", Tags: []string{"vm:win11", "p2"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackupsVM(context.Background(), "win11", ""); err != nil {
		t.Fatalf("DeleteBackupsVM: %v", err)
	}
	if len(eng.forgotten) != 2 || !contains(eng.forgotten, "aaaa1111") || !contains(eng.forgotten, "cccc3333") {
		t.Fatalf("expected win11's aaaa1111+cccc3333 forgotten, got %v", eng.forgotten)
	}
	if contains(eng.forgotten, "bbbb2222") {
		t.Fatalf("forgot another VM's snapshot: %v", eng.forgotten)
	}
	svc.WaitForPrunesAfterDelete()
	if eng.forgetPruned || len(eng.manualPruned) != 1 || filepath.ToSlash(eng.manualPruned[0]) != filepath.ToSlash(repo) {
		t.Fatalf("bulk delete must forget first and prune %s afterwards (pruned %v)", repo, eng.manualPruned)
	}
	if _, err := st.GetVMTargetByName("win11"); err == nil {
		t.Fatal("local bulk delete must drop the VM target")
	}
}

// TestForgetVMTargetRemovesEntry pins the orphan-cleanup fix: a no-longer-installed
// VM with no backups can be cleared from the list (its target row) without needing
// a repo, answering "how do I delete this entry".
func TestForgetVMTargetRemovesEntry(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "DietPi_template"}); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	if err := svc.ForgetVMTarget(context.Background(), "DietPi_template"); err != nil {
		t.Fatalf("ForgetVMTarget: %v", err)
	}
	if _, err := st.GetVMTargetByName("DietPi_template"); err == nil {
		t.Fatal("VM target should be gone after ForgetVMTarget")
	}
}

// TestForgetVMTargetRefusesDefinedVM is the VM half of
// TestForgetTargetRefusesInstalledContainer.
func TestForgetVMTargetRefusesDefinedVM(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsEnabled = true // ListVMs only asks libvirt then, and so does the guard
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	v := listVMsVirsh{vms: []virshcli.VMInfo{{Name: "win11"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)
	if err := svc.ForgetVMTarget(context.Background(), "win11"); err == nil {
		t.Fatal("ForgetVMTarget must refuse a VM that is defined on the host")
	}
	if _, err := st.GetVMTargetByName("win11"); err != nil {
		t.Fatalf("the defined VM's entry must stay: %v", err)
	}
}

// TestDeleteBackupsVMMissingLocalRepoClearsEntry (#232): without a local
// repository there is nothing to delete, so the not-installed entry goes anyway,
// as DeleteBackups already does for a container. Refusing left the card's one
// removal button unable to ever succeed.
func TestDeleteBackupsVMMissingLocalRepoClearsEntry(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms" // never created
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackupsVM(context.Background(), "win11", ""); err != nil {
		t.Fatalf("DeleteBackupsVM without a local repository: %v", err)
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("nothing may reach the engine, got %v", eng.forgotten)
	}
	if _, err := st.GetVMTargetByName("win11"); err == nil {
		t.Fatal("the entry must be gone")
	}
}

// TestDeleteBackupsVMUnmountedRepoKeepsEntry: a local repository that was
// established before and is missing now sits on a share that is not mounted
// (#55). Its snapshots still exist, so deleting "all backups" must refuse the
// way the container path does, not report success and drop the entry.
func TestDeleteBackupsVMUnmountedRepoKeepsEntry(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Resolved exactly as the service resolves VMsPath, so the established
	// marker is keyed the same way. No `config` inside: the repo looks missing.
	repo, err := paths.Resolve(dir, s.VMsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkRepoEstablished(repo); err != nil {
		t.Fatal(err)
	}
	writeMountinfo(t, "/", slashRepo(dir)) // the share under the repo is not mounted
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	err = svc.DeleteBackupsVM(context.Background(), "win11", "")
	if !errors.Is(err, api.ErrBackupPathNotMounted) {
		t.Fatalf("an unmounted repository must refuse with ErrBackupPathNotMounted, got %v", err)
	}
	if _, err := st.GetVMTargetByName("win11"); err != nil {
		t.Fatalf("the entry must stay while its snapshots are out of reach: %v", err)
	}
}

// TestDeleteBackupsVMMissingRepoRefusesDefinedVM: without a local repository
// DeleteBackupsVM only removes the entry, so it asks what ForgetVMTarget asks
// and keeps the entry of a VM that is still defined on the host.
func TestDeleteBackupsVMMissingRepoRefusesDefinedVM(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms" // never created
	s.VMsEnabled = true
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	v := listVMsVirsh{vms: []virshcli.VMInfo{{Name: "win11"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, v, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackupsVM(context.Background(), "win11", ""); err == nil {
		t.Fatal("DeleteBackupsVM must refuse to drop the entry of a VM defined on the host")
	}
	if _, err := st.GetVMTargetByName("win11"); err != nil {
		t.Fatalf("the defined VM's entry must stay: %v", err)
	}
}

// TestDeleteBackupsVMOffsiteKeepsTarget: purging only the OFF-SITE replica must
// not delete the store target — the VM stays restorable from the local copy.
func TestDeleteBackupsVMOffsiteKeepsTarget(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms"
	s.VMsOffsite = "rest:http://offsite/vms" // a remote repo (assumed to exist)
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertVMTarget(store.VMTarget{Name: "win11"}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"vm:win11", "p2"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackupsVM(context.Background(), "win11", "offsite"); err != nil {
		t.Fatalf("DeleteBackupsVM offsite: %v", err)
	}
	if !contains(eng.forgotten, "aaaa1111") {
		t.Fatalf("off-site snapshot must be forgotten, got %v", eng.forgotten)
	}
	if _, err := st.GetVMTargetByName("win11"); err != nil {
		t.Fatalf("off-site purge must KEEP the VM target (still restorable from local): %v", err)
	}
}

// TestRestoreUsesStoredDefinitionWhenContainerDeleted verifies the core
// disaster-recovery fix: if the container no longer exists on the host,
// Restore falls back to the definition persisted at backup time and
// successfully recreates the container from it.
func TestRestoreUsesStoredDefinitionWhenContainerDeleted(t *testing.T) {
	dir := t.TempDir()
	// Container paths are Linux-absolute under the host mount root; the restore
	// uses fakes (no real FS access to these paths), so a fixed Linux root is fine.
	cfg := config.Config{
		AppKey:        strings.Repeat("a", 64),
		DataDir:       dir,
		HostMountRoot: "/host/user",
		// FlashTemplatesDir must be writable — use a temp subdir.
		FlashTemplatesDir: filepath.Join(dir, "flash"),
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	// A remote-style repo location: Restore now verifies the explicit snapshot id
	// belongs to the container BEFORE anything runs, and that listing reaches the
	// fake engine directly for a remote repo (a local one would need an on-disk
	// marker, which can't live under the fixed Linux root above).
	s.ContainersPath = "rest:http://127.0.0.1/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	// Seed a target with a stored definition containing the recreate recipe.
	storedInspect := model.Inspect{
		Name:  "/Pingvin-Share-X",
		Image: "sha256:abc123",
		Config: model.Config{
			Image: "smp46/pingvin-share-x:latest",
		},
	}
	defBytes, err := marshalDefinition(storedInspect, "<xml/>")
	if err != nil {
		t.Fatalf("marshal definition: %v", err)
	}
	tg, err := st.UpsertTarget(store.Target{
		ContainerName: "Pingvin-Share-X",
		AppdataPaths:  []string{"/host/user/user/appdata/pingvin_share_x"},
		Definition:    string(defBytes),
	})
	if err != nil {
		t.Fatalf("seed target: %v", err)
	}

	// Seed a dummy run so Start/Finish have a valid target_id reference.
	_ = tg

	// Docker fake: Inspect returns an error (container deleted); InspectName
	// returns ("", nil) meaning "container absent — fresh restore is fine".
	d := &fakeServiceDocker{
		inspectErr: errors.New("No such container: Pingvin-Share-X"),
		liveName:   "", // absent
	}
	// The snapshot must exist for the restore preflight (VerifySnapshot) to pass,
	// and carry the ownership tag every backup writes, since Restore now verifies
	// an explicit snapshot id belongs to the container BEFORE anything runs.
	// Paths mirrors a real backup's recorded positional (RESTORE-01 maps the
	// stored selection against the chosen snapshot's Paths).
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{
		ID:    "deadbeef",
		Tags:  []string{"container:Pingvin-Share-X"},
		Paths: []string{"/host/user/user/appdata/pingvin_share_x"},
	}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// Use a valid 8-hex snapshot id to pass the orchestrator's regex guard.
	restoreErr := svc.Restore(context.Background(), "Pingvin-Share-X", "deadbeef", true, "", false)
	if restoreErr != nil {
		t.Fatalf("restore must succeed with stored definition: %v", restoreErr)
	}

	// CreateAndStart must have been called.
	if d.createdIn.Config.Image == "" {
		t.Fatal("CreateAndStart was not called")
	}
	// The image must come from the STORED definition, not the live (failed) inspect.
	if d.createdIn.Config.Image != "smp46/pingvin-share-x:latest" {
		t.Fatalf("recreated with wrong image %q; want smp46/pingvin-share-x:latest", d.createdIn.Config.Image)
	}
	// The live Inspect must NOT have been called (container is deleted).
	for _, c := range d.calls {
		if c == "inspect:Pingvin-Share-X" {
			t.Fatal("live Inspect must not be called when stored definition is available")
		}
	}
	// Restic restore must have been called with the correct snapshot id.
	if len(eng.restored) == 0 {
		t.Fatal("restic restore was not called")
	}
	if !strings.Contains(eng.restored[0], "deadbeef") {
		t.Fatalf("restic restore called with wrong snapshot id: %v", eng.restored)
	}
}

// TestDiscoverRebuildsTargetsFromStorage verifies full disaster recovery: with
// an empty store (fresh install), Discover reads the encrypted definitions from
// the backup storage + the repo's container tags and rebuilds the targets.
func TestDiscoverRebuildsTargetsFromStorage(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Repo exists (config marker) so Discover reaches the engine.
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Encrypted definition mirrored to the defs dir (sibling of the repo).
	defsDir := filepath.Join(dir, "backups", "bombvault-defs")
	if err := os.MkdirAll(defsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	defJSON, err := marshalDefinition(
		model.Inspect{Name: "/plex", Config: model.Config{Image: "plex:latest"}},
		"<xml/>", "/host/user/appdata/plex",
	)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := secret.Encrypt(cfg.AppKey, defJSON)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defsDir, "plex.def"), enc, 0o600); err != nil {
		t.Fatal(err)
	}

	// The repo reports a data snapshot tagged container:plex (+ one with no def).
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:ghost", "p1"}}, // no def file → skipped
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// dryRun=true first: a readability probe must report the same count WITHOUT
	// writing any target (#44 — the Recovery readiness check must not resurrect
	// orphan entries).
	if probe, pErr := svc.Discover(context.Background(), true); pErr != nil {
		t.Fatalf("discover probe: %v", pErr)
	} else if probe.Found != 1 {
		t.Fatalf("probe discovered = %d, want 1", probe.Found)
	}
	if _, err := st.GetTargetByContainer("plex"); err == nil {
		t.Fatalf("probe (dryRun) must NOT create the plex target, but it exists")
	}

	res, err := svc.Discover(context.Background(), false)
	n := res.Found
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if n != 1 {
		t.Fatalf("discovered = %d, want 1 (ghost has no def, skipped)", n)
	}
	tg, err := st.GetTargetByContainer("plex")
	if err != nil {
		t.Fatalf("plex target not rebuilt: %v", err)
	}
	if len(tg.AppdataPaths) != 1 || tg.AppdataPaths[0] != "/host/user/appdata/plex" {
		t.Fatalf("rebuilt appdata = %v", tg.AppdataPaths)
	}
	if tg.Definition == "" {
		t.Fatal("rebuilt target has no definition")
	}
}

// marshalDefinition is a test helper that encodes a containerDefinition JSON
// blob without importing the unexported type from package api.
// The struct layout mirrors api.containerDefinition exactly.
func marshalDefinition(inspect model.Inspect, templateXML string, appdata ...string) ([]byte, error) {
	type def struct {
		Inspect      model.Inspect `json:"inspect"`
		TemplateXML  string        `json:"template_xml"`
		AppdataPaths []string      `json:"appdata_paths"`
	}
	return json.Marshal(def{Inspect: inspect, TemplateXML: templateXML, AppdataPaths: appdata})
}

// storedLink is a link record in a stored definition.
type storedLink struct {
	Name           string `json:"name"`
	LinkedAt       int64  `json:"linked_at"`
	PrevDefinition string `json:"prev_definition,omitempty"`
}

// withLinks is the definition def recording each of olds as a former name,
// linked at linkTime.
func withLinks(t *testing.T, def string, olds ...string) string {
	t.Helper()
	links := make([]storedLink, 0, len(olds))
	for _, old := range olds {
		links = append(links, storedLink{Name: old, LinkedAt: unixOf(t, linkTime)})
	}
	return withLinkRecords(t, def, links...)
}

// withLinkRecords is the definition def with links as its link records.
func withLinkRecords(t *testing.T, def string, links ...storedLink) string {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(def), &fields); err != nil {
		t.Fatal(err)
	}
	fields["aliases"] = links
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// writeStoredDef writes an encrypted definition for name into bombvault-defs
// beside repo, the legacy location readStoredDef still falls back to, so a
// Discover test can rebuild the name without a real container or backup run.
// It records each of formerNames as linked at linkTime.
func writeStoredDef(t *testing.T, svc *api.Service, repo, name string, formerNames ...string) {
	t.Helper()
	_ = svc // the key is the fixed test APP_KEY, not taken from svc
	defJSON, err := marshalDefinition(
		model.Inspect{Name: "/" + name, Config: model.Config{Image: name + ":latest"}},
		"<xml/>", "/host/appdata/"+name,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(formerNames) > 0 {
		defJSON = []byte(withLinks(t, string(defJSON), formerNames...))
	}
	enc, err := secret.Encrypt(strings.Repeat("a", 64), defJSON)
	if err != nil {
		t.Fatal(err)
	}
	defsDir := filepath.Join(filepath.Dir(repo), "bombvault-defs")
	if err := os.MkdirAll(defsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defsDir, name+".def"), enc, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestDiscoverFoldsFormerNames: after a /config loss radarr's stored definition
// records radarr-movies as its former name, so radarr-movies comes back as
// radarr's alias rather than as an entry of its own.
func TestDiscoverFoldsFormerNames(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr", "radarr-movies") // the current name records the link
	writeStoredDef(t, svc, repo, "radarr-movies")           // the old name has a definition too

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err == nil {
		t.Fatal("the former name must not come back as an entry of its own")
	}
	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("the current name must be rebuilt: %v", err)
	}
	names, _ := st.AliasNames("container", tg.ID)
	if len(names) != 1 || names[0] != "radarr-movies" {
		t.Fatalf("alias after discover = %v", names)
	}
	snaps, err := svc.Snapshots(context.Background(), "radarr", "")
	if err != nil || len(snaps) != 2 {
		t.Fatalf("both snapshots belong to the rebuilt entry: %d, %v", len(snaps), err)
	}
}

// TestDiscoverRebuildsFormerNameStandaloneWhenCurrentCannotBeRebuilt: radarr
// has no stored definition, so folding radarr-movies onto it would leave a
// dangling alias. radarr-movies has its own definition and comes back as a
// standalone entry instead.
func TestDiscoverRebuildsFormerNameStandaloneWhenCurrentCannotBeRebuilt(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr-movies")

	// A dry run writes nothing, aliases included.
	if _, err := svc.Discover(context.Background(), true); err != nil {
		t.Fatalf("Discover (dry run): %v", err)
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("dry run must not create the radarr target")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err == nil {
		t.Fatal("dry run must not create the radarr-movies target")
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("dry run must not write an alias")
	}

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("radarr has no stored definition and must not be rebuilt")
	}
	tg, err := st.GetTargetByContainer("radarr-movies")
	if err != nil {
		t.Fatalf("radarr-movies has its own definition and must still be rebuilt as its own entry: %v", err)
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must exist for radarr-movies: there is no current entry to fold it onto")
	}
	// Its own entry, not a half-alias: it sees only its own snapshot.
	snaps, err := svc.Snapshots(context.Background(), "radarr-movies", "")
	if err != nil || len(snaps) != 1 {
		t.Fatalf("radarr-movies snapshots = %d, %v, want its own 1", len(snaps), err)
	}
	if tg.ContainerName != "radarr-movies" {
		t.Fatalf("rebuilt target name = %q, want radarr-movies", tg.ContainerName)
	}
}

// TestDiscoverHalfMigratedFormerNameLeavesBothEntriesUntouched: radarr-movies
// already has its own row and is also recorded as radarr's former name.
// Discover neither aliases it nor deletes its row, and both entries keep the
// snapshots they had.
func TestDiscoverHalfMigratedFormerNameLeavesBothEntriesUntouched(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The half-migrated state: a row that was never linked to radarr.
	preExisting, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", AppdataPaths: []string{"/pre-existing/path"}})
	if err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr", "radarr-movies")
	writeStoredDef(t, svc, repo, "radarr-movies")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}

	// Same row and same appdata path: neither the rebuild nor the fold touched it.
	tgOld, err := st.GetTargetByContainer("radarr-movies")
	if err != nil {
		t.Fatalf("radarr-movies must still exist: %v", err)
	}
	if tgOld.ID != preExisting.ID {
		t.Fatalf("radarr-movies row was replaced: id = %q, want the pre-existing %q", tgOld.ID, preExisting.ID)
	}
	if len(tgOld.AppdataPaths) != 1 || tgOld.AppdataPaths[0] != "/pre-existing/path" {
		t.Fatalf("radarr-movies appdata = %v, want the untouched pre-existing path", tgOld.AppdataPaths)
	}

	tgNew, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("radarr must be rebuilt: %v", err)
	}

	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("half-migrated radarr-movies must not be aliased: that would duplicate an existing entry")
	}
	if names, _ := st.AliasNames("container", tgNew.ID); len(names) != 0 {
		t.Fatalf("radarr must have no aliases in the half-migrated case, got %v", names)
	}

	// With no alias between them, each entry sees only its own snapshot.
	oldSnaps, err := svc.Snapshots(context.Background(), "radarr-movies", "")
	if err != nil || len(oldSnaps) != 1 {
		t.Fatalf("radarr-movies snapshots = %d, %v, want its own 1", len(oldSnaps), err)
	}
	newSnaps, err := svc.Snapshots(context.Background(), "radarr", "")
	if err != nil || len(newSnaps) != 1 {
		t.Fatalf("radarr snapshots = %d, %v, want its own 1", len(newSnaps), err)
	}
}

// TestDiscoverSharedFormerNameRebuiltOnceWhenNoOwnerCanBeRebuilt: two entries
// claim radarr-movies as a former name and neither can be rebuilt.
// radarr-movies has its own definition and comes back as its own entry,
// rebuilt and counted once rather than once per claimant.
func TestDiscoverSharedFormerNameRebuiltOnceWhenNoOwnerCanBeRebuilt(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
		{ID: "cccc3333", Tags: []string{"container:radarr-legacy", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	// Only the shared former name has a stored definition.
	writeStoredDef(t, svc, repo, "radarr-movies")

	res, err := svc.Discover(context.Background(), false)
	n := res.Found
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if n != 1 {
		t.Fatalf("discovered = %d, want 1 (radarr-movies counted once, not once per failed claimant)", n)
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("radarr has no stored definition and must not be rebuilt")
	}
	if _, err := st.GetTargetByContainer("radarr-legacy"); err == nil {
		t.Fatal("radarr-legacy has no stored definition and must not be rebuilt")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatalf("radarr-movies has its own definition and must still be rebuilt as its own entry: %v", err)
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must exist: neither claimant could be rebuilt, so there is nothing to fold onto")
	}
}

// TestDiscoverSharedFormerNameFoldsOnlyWhenOneOwnerRebuilds: two entries name
// radarr-movies as a former name and only radarr can be rebuilt and records
// the link. radarr-movies ends up as radarr's alias and nothing else: no
// standalone row next to the alias, and no missing alias because a standalone
// row got there first.
func TestDiscoverSharedFormerNameFoldsOnlyWhenOneOwnerRebuilds(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
		{ID: "cccc3333", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr-legacy", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	// radarr-movies and radarr both have stored definitions; radarr-legacy does not.
	writeStoredDef(t, svc, repo, "radarr-movies")
	writeStoredDef(t, svc, repo, "radarr", "radarr-movies")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("radarr has its own definition and must be rebuilt: %v", err)
	}
	if _, err := st.GetTargetByContainer("radarr-legacy"); err == nil {
		t.Fatal("radarr-legacy has no stored definition and must not be rebuilt")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err == nil {
		t.Fatal("radarr-movies must not come back as a standalone entry: it was folded into radarr's alias")
	}
	alias, err := st.AliasByOldName("container", "radarr-movies")
	if err != nil {
		t.Fatalf("radarr-movies must be aliased to radarr: %v", err)
	}
	if alias.TargetID != tg.ID {
		t.Fatalf("radarr-movies aliased to %q, want radarr's target %q", alias.TargetID, tg.ID)
	}
}

// TestDiscoverFoldsOrdinaryPreRenameHistory: radarr-movies has two snapshots
// from before the rename, which radarr's definition records at linkTime. The
// fold yields one entry with one alias and all three snapshots.
func TestDiscoverFoldsOrdinaryPreRenameHistory(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "aaaa2222", Time: "2024-02-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb3333", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr", "radarr-movies")
	writeStoredDef(t, svc, repo, "radarr-movies")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err == nil {
		t.Fatal("the former name must not come back as an entry of its own")
	}
	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("the current name must be rebuilt: %v", err)
	}
	names, _ := st.AliasNames("container", tg.ID)
	if len(names) != 1 || names[0] != "radarr-movies" {
		t.Fatalf("alias after discover = %v", names)
	}
	snaps, err := svc.Snapshots(context.Background(), "radarr", "")
	if err != nil || len(snaps) != 3 {
		t.Fatalf("all three snapshots (both pre-rename and the one after) belong to the rebuilt entry: %d, %v", len(snaps), err)
	}
}

// TestDiscoverDoesNotFoldAFormerNameOnItsTagAlone: radarr's backups carry
// formerly:radarr-movies, but radarr's stored definition records no link, as
// after an unlink. Snapshot times cannot date a link once retention has run,
// so Discover rebuilds radarr-movies as its own entry and merges nothing.
func TestDiscoverDoesNotFoldAFormerNameOnItsTagAlone(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "aaaa2222", Time: "2024-02-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb3333", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr", "p1", "formerly:radarr-movies"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr")
	writeStoredDef(t, svc, repo, "radarr-movies")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}

	tgNew, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("radarr must still be rebuilt: %v", err)
	}
	if names, _ := st.AliasNames("container", tgNew.ID); len(names) != 0 {
		t.Fatalf("radarr-movies must not be folded in without a record, got aliases %v", names)
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatalf("radarr-movies must still be rebuilt as its own entry (its stored definition proves it can be recreated), not silently merged: %v", err)
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written without a record")
	}
	newSnaps, err := svc.Snapshots(context.Background(), "radarr", "")
	if err != nil || len(newSnaps) != 1 {
		t.Fatalf("radarr snapshots = %d, %v, want its own 1 (not merged with radarr-movies)", len(newSnaps), err)
	}
}

// TestDiscoverSkipsUnsafeFormerNameAlias: an alias name goes into the next
// backup's formerly: tag, where restic would split a comma into two tags. The
// unsafe name is recorded as radarr's former name here, so the name alone is
// why the alias is refused.
func TestDiscoverSkipsUnsafeFormerNameAlias(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr,bad", "p1"}},
		{ID: "bbbb2222", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr", "p1", "formerly:radarr,bad"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	writeStoredDef(t, svc, repo, "radarr", "radarr,bad")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}

	tg, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatalf("radarr must still be rebuilt: %v", err)
	}
	names, _ := st.AliasNames("container", tg.ID)
	for _, n := range names {
		if n == "radarr,bad" {
			t.Fatalf("an unsafe name must never reach target_aliases, got aliases %v", names)
		}
	}
	if _, err := st.AliasByOldName("container", "radarr,bad"); err == nil {
		t.Fatal("no alias must be written for a name that fails validResourceName")
	}
}

// commandBackup is one restic backup taken from a command's stdout.
type commandBackup struct {
	Repo      string
	StdinPath string
	Tags      []string
	Command   []string
}

type fakeResticEngine struct {
	// mu guards Snapshots and Stats, the two calls a size sample makes. The
	// service takes that sample in the background after a backup, so it runs
	// alongside whatever the test does next.
	mu sync.Mutex
	// stageFrom gives a settings restore a database to stage, as a self-backup
	// holds one.
	stageFrom *store.Repo
	inited    []string
	backedUp  []string
	lastPaths []string
	// maintCtxErrs is the context error each check, unlock and prune saw.
	maintCtxErrs []error
	// lastDir is the directory of the last BackupDir call, and
	// restoreAllTargets every whole-snapshot restore, in order.
	lastDir           string
	restoreAllTargets []string
	lastTags          []string
	lastExcludes      []string
	lastMode          restic.Mode
	restored          []string
	restoreErrPath    string // when set, RestoreInclude fails on this include path
	restoreErr        error  // when set, every RestoreInclude/RestorePath returns it (e.g. context.Canceled)
	restoreAfterErr   error  // when set, RestoreInclude writes its files and then returns it
	forgotten         []string
	// forgotRepos is the repository of every Forget call, parallel to the ids it
	// carried, so a test can check where a delete landed.
	forgotRepos []string
	forgotModes []restic.Mode
	prunedRepos []string
	forgetTags  []string // identity tags passed to ForgetPolicy
	// forgetPolicyPruned is the prune flag of each ForgetPolicy call, parallel
	// to forgetTags. A backup of a database container runs two passes and only
	// the second may prune, which is invisible without it.
	forgetPolicyPruned []bool
	// The read-only retention preview, kept apart from the slices above so a
	// preview can never satisfy an assertion that retention actually ran.
	previewRepos  []string
	previewModes  []restic.Mode
	previewTags   []string
	previewGroups []restic.ForgetGroup
	previewErr    error
	checked       []string
	// The mode each maintenance call was made with, parallel to the repo slices
	// above, so a test can check that every repository is addressed with its own
	// credentials, storage class and caps.
	checkedModes   []restic.Mode
	checkDataModes []restic.Mode
	unlockedModes  []restic.Mode
	prunedModes    []restic.Mode
	copied         []string
	// copiedIDs is the snapshotIDs argument of every Copy call, parallel to
	// copied. nil means "the whole repository", which is what the domain's own
	// repository gets and what a named one must never get.
	copiedIDs [][]string
	copyErr   error
	// onSnapshots, when set, runs on every Snapshots call with the call count, so
	// a test can mutate the store between two listings inside one operation.
	onSnapshots func(call int)
	// copyErrFor fails the copy of one source. The off-site gate tells "every
	// source failed" from "something landed", which a single global copyErr
	// cannot express.
	copyErrFor map[string]error
	// copiedModes is the mode of every Copy call, in call order. It is not
	// parallel to copied, which counts successful calls only and, under
	// blockCopy, grows after the wait.
	copiedModes []restic.Mode
	snaps       []restic.Snapshot
	// snapsByRepo overrides snaps for a specific repository; anything not listed
	// falls back to snaps.
	snapsByRepo map[string][]restic.Snapshot
	// backupSummaries are served to Backup in order, so a test can feed the
	// source totals of a whole history; an empty queue falls back to the fixed
	// summary above.
	backupSummaries []restic.Summary
	// The counter listing and the parent the anomaly history reads.
	snapsMetaByRepo map[string][]restic.SnapshotMeta
	snapshotParent  string
	// listedRepos is every repository Snapshots was asked about, in order, so a
	// test can tell which repositories a pass such as discovery looked in.
	listedRepos []string
	// listedModes is the mode of every Snapshots call, parallel to listedRepos.
	// It covers the restore too: prepareRestoreIn hands the listing's mode to the
	// plan, so RestoreInclude cannot run with a different one.
	listedModes []restic.Mode
	// snapsErrFor makes the listing of one repository fail permanently, so a test
	// can tell an unreadable repository from an empty one. snapshotsErr fails
	// once and then succeeds, which exercises the stale-unlock retry instead.
	snapsErrFor     map[string]error
	lsEntries       []restic.FileEntry
	lsErr           error // when set, the first Ls call fails (exercises the stale-unlock retry)
	lsCalls         int
	lsPathEntries   []restic.FileEntry // LsPath's own return value; see LsPath's doc comment
	lsPathErr       error
	lsPathCalls     []string // dirPath argument of every LsPath call, in order
	unlockedRepos   []string
	unlockRemoveAll []bool
	manualPruned    []string
	// pruneDeadlines is the time each Prune call had left, 0 for none.
	pruneDeadlines  []time.Duration
	cacheCleanups   int // CacheCleanup call count (persistent-cache trim)
	snapshotsCalls  int
	snapshotsErr    error
	initErr         error
	backupErr       error
	dumpErr         error
	forgetPolicyErr error
	pruneErr        error // when set, the manual (no-policy) Prune call fails
	// onPrune runs inside Prune, so a test can stop BombVault while one runs.
	onPrune          func()
	checkErr         error
	checkDataRepos   []string // repo of each CheckData (drill) call
	checkDataSamples []restic.Sample
	checkDataErr     error // returned by CheckData (drill outcome)
	nextSampleErr    error
	unlockErr        error
	// previewItems is what RestorePreview reports for a step, by its target;
	// previewSteps records every step it ran and previewHook replaces it.
	previewItems map[string][]restic.PreviewItem
	previewSteps []restic.PreviewStep
	previewHook  func(ctx context.Context, step restic.PreviewStep) error
	// Exclusion-assistant snapshot feeder. lsStreamEntries is what LsStream emits
	// node by node; lsStreamErr fails the first call only, like lsErr does for
	// Ls; lsStreamCalls counts calls for the cache assertions; lsStreamHook, when
	// set, replaces the default emission to simulate a listing that outruns its
	// time budget.
	lsStreamEntries []restic.FileEntry
	lsStreamErr     error
	lsStreamCalls   int
	lsStreamHook    func(ctx context.Context, onEntry func(restic.FileEntry)) error
	// The size breakdown reads its own listing and diff, so the other
	// listings' fixtures cannot leak into it.
	noLockEntries []restic.FileEntry
	diffChanges   []restic.DiffChange
	breakdownErr  error
	diffCalls     int
	statsCalls    []string // --mode value of each Stats call
	statsErr      error
	diffResult    restic.DiffResult // returned by DiffStream
	diffPairs     []string          // "snap1->snap2" of each DiffStream call
	taggedSnaps   []string          // "snapID:tag,tag" of each Tag call
	callLog       []string          // ordered method-call log (Unlock/Tag/CheckData/RestoreInclude) for ordering assertions
	forgetPruned  bool              // prune flag of the last Forget call
	// DR-drill knobs. statsRestoreSizeErr fails StatsRestoreSize; statsRestoreBytes
	// (non-zero) overrides the byte total it reports, the way restic counts a
	// hardlinked file once. Absent overrides, StatsRestoreSize derives files+bytes
	// from lsEntries. restoreShortBy leaves that many bytes out of every file
	// RestoreInclude("/") writes, a truncated restore.
	statsRestoreSizeErr error
	statsRestoreBytes   int64
	restoreShortBy      int64
	// restorePercents is what a whole-tree RestoreInclude reports to the
	// progress sink on its context, in order, and duringRestore runs after
	// that, while the restore is still under way.
	restorePercents []float64
	duringRestore   func()
	// duringCheckData runs inside every CheckData call.
	duringCheckData func()
	// rawSizeBytes, when non-zero, overrides the raw-data TotalSize that Stats
	// reports, so a test can drive the off-site growth budget over its limit.
	rawSizeBytes int64
	// copyPanic, when true, makes Copy panic, which exercises the deferred
	// FinishOffsiteRun's defence against stamping a phantom success on an unwind.
	copyPanic bool
	// block, when non-nil, makes Backup wait on it, so a test can hold a batch
	// run in flight to exercise the single-batch (409) guard deterministically.
	block chan struct{}
	// blockRestore, when non-nil, makes RestoreInclude and RestorePath wait on
	// it, so a test can hold an async restore in flight to exercise the shared
	// single-flight guard and the domain lock deterministically.
	blockRestore chan struct{}
	// blockCopy, when non-nil, makes Copy wait on it, so a test can hold an
	// off-site replication in flight instead of sleeping.
	blockCopy chan struct{}
	// restoreEntered, when non-nil, receives one (non-blocking) signal once a
	// blocked restore call is inside the engine, where the restore path already
	// holds the domain repo lock, so a test can order its next step
	// deterministically instead of sleeping.
	restoreEntered chan struct{}
	// backupEntered does the same for Backup: it is signalled before Backup
	// waits on block, when the caller already holds its domain lock.
	backupEntered chan struct{}
	// existingMode, when non-nil, simulates an already-created repo of that
	// encryption mode: RepoOpens then returns true only for a probe whose mode
	// matches. When nil, RepoOpens mirrors a local repo and "opens" once restic's
	// `config` marker exists on disk (mode-agnostic).
	existingMode *bool
	// repoOpensErr, when set, is the error RepoOpensErr returns on a failed probe
	// (e.g. restic's "repository does not exist") instead of the generic fallback.
	repoOpensErr error
	// ctx observability for the DR-drill detach/bound tests: restoreCtxErrs records
	// ctx.Err() at each RestoreInclude entry (proves the restore ran under a
	// non-cancelled, detached ctx), and snapshotsCtxDeadline records whether each
	// Snapshots call carried a deadline (proves the drill's snapshot listing is
	// bounded). They only record; the fake behaves the same either way.
	restoreCtxErrs       []error
	snapshotsCtxDeadline []bool
	// initWritesConfig, when true, makes Init drop a `config` marker so a
	// subsequent RepoOpens/localRepoMissing reflects a real, freshly-created repo.
	initWritesConfig bool
	// stdinBackups records each BackupStdin call ("path:tags") of the zvol VM
	// disk backup path.
	stdinBackups   []string
	stdinBackupErr error
	// The database dump path. commandBackups records every BackupFromCommand
	// call; onCommandBackup runs at its entry, which is how a test reads what
	// had already happened when the dump began (the container must still be
	// running).
	commandBackups     []commandBackup
	commandBackupSum   restic.Summary
	commandBackupLines []string
	commandBackupErr   error
	onCommandBackup    func()
	// dumpRawCalls records each DumpRaw call ("snapshotID:path"), the restic side
	// of a zvol VM disk restore.
	dumpRawCalls []string
	dumpRawErr   error
	dumpRawData  []byte
	// backupPanic, when true, makes Backup panic on every call, to exercise
	// recoverOperation and failStuckRun on the StartBackup goroutine:
	// backup.BackupContainer's Runs.Start and Finish are not deferred, so without
	// recovery the run would stay "running". Set it before launching the
	// goroutine under test, not concurrently with it, to avoid a data race.
	backupPanic bool
	// backupPanicTag, when non-empty, makes Backup panic only for a call whose
	// tags include this string (e.g. "container:plex"), so a batch test can make
	// one queued item panic while the others run normally.
	backupPanicTag string
	// restorePanic, when true, makes RestoreInclude and RestorePath panic on
	// every call, to exercise recoverOperation on the StartForeignRestore and
	// StartRestoreStack goroutines. Set it before launching the goroutine under
	// test, like backupPanic.
	restorePanic bool
	// restorePanicSnapshot, when non-empty, makes RestoreInclude and RestorePath
	// panic only for a call whose snapshotID matches, so a stack-restore test can
	// make one member panic while the others restore normally.
	restorePanicSnapshot string
}

func (f *fakeResticEngine) Init(_ context.Context, repo string, _ restic.Mode) error {
	f.inited = append(f.inited, repo)
	if f.initErr == nil && f.initWritesConfig {
		_ = os.MkdirAll(repo, 0o700)
		_ = os.WriteFile(filepath.Join(repo, "config"), []byte("{}"), 0o600)
	}
	return f.initErr
}

func (f *fakeResticEngine) RepoOpens(_ context.Context, repo string, m restic.Mode) bool {
	// Simulated existing repo of a pinned mode: opens only when the probe mode
	// matches (lets a test exercise the encryption-mode-mismatch path).
	if f.existingMode != nil {
		return m.Encrypted == *f.existingMode
	}
	// Otherwise mirror a real local repo: it "opens" once restic's config marker
	// exists on disk, regardless of mode. Keeps the idempotency test meaningful.
	_, err := os.Stat(filepath.Join(repo, "config"))
	return err == nil
}

func (f *fakeResticEngine) RepoOpensErr(ctx context.Context, repo string, m restic.Mode) error {
	if f.RepoOpens(ctx, repo, m) {
		return nil
	}
	if f.repoOpensErr != nil {
		return f.repoOpensErr
	}
	return errors.New("fake: repo did not open")
}

func (f *fakeResticEngine) Backup(ctx context.Context, repo string, paths, tags []string, m restic.Mode, excludes ...string) (restic.Summary, error) {
	if f.backupPanic {
		panic("boom during backup")
	}
	if f.backupPanicTag != "" {
		for _, tg := range tags {
			if tg == f.backupPanicTag {
				panic("boom during backup: " + tg)
			}
		}
	}
	if f.backupEntered != nil {
		select {
		case f.backupEntered <- struct{}{}:
		default:
		}
	}
	if f.block != nil {
		// A cancelled backup ends in restic returning the context error; that is
		// how the run bookkeeping tells a cancellation from a failure.
		select {
		case <-f.block:
		case <-ctx.Done():
			return restic.Summary{}, ctx.Err()
		}
	}
	f.backedUp = append(f.backedUp, repo)
	f.lastPaths = paths
	f.lastTags = tags
	f.lastExcludes = excludes
	f.lastMode = m
	if f.backupErr != nil {
		return restic.Summary{}, f.backupErr
	}
	if len(f.backupSummaries) > 0 {
		sum := f.backupSummaries[0]
		f.backupSummaries = f.backupSummaries[1:]
		return sum, nil
	}
	return restic.Summary{SnapshotID: "deadbeef12345678", BytesAdded: 2048}, nil
}

// BackupDir records the directory a ZFS member was read from, which is the
// one thing that tells two members of the same run apart.
func (f *fakeResticEngine) BackupDir(_ context.Context, repo, dir string, tags []string, m restic.Mode, excludes ...string) (restic.Summary, error) {
	f.backedUp = append(f.backedUp, repo)
	f.lastDir = dir
	f.lastTags = tags
	f.lastExcludes = excludes
	f.lastMode = m
	if f.backupErr != nil {
		return restic.Summary{}, f.backupErr
	}
	return restic.Summary{SnapshotID: "deadbeef12345678", BytesAdded: 2048}, nil
}

// RestoreAll records where a whole snapshot was restored to.
func (f *fakeResticEngine) RestoreAll(_ context.Context, _, snapshotID, target string, _ restic.Mode, _ ...string) error {
	f.restoreAllTargets = append(f.restoreAllTargets, snapshotID+":"+target)
	return f.restoreErr
}

func (f *fakeResticEngine) SnapshotsMeta(_ context.Context, repo string, _ restic.Mode) ([]restic.SnapshotMeta, error) {
	return f.snapsMetaByRepo[repo], nil
}

func (f *fakeResticEngine) Snapshot(_ context.Context, _, id string, _ restic.Mode) (restic.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, sn := range f.snaps {
		if sn.ID == id {
			return sn, nil
		}
	}
	return restic.Snapshot{}, fmt.Errorf("restic snapshots: snapshot %s not found", id)
}

func (f *fakeResticEngine) SnapshotParent(_ context.Context, _, _ string, _ restic.Mode) (string, error) {
	return f.snapshotParent, nil
}

// BackupStdin records each zvol disk's stdin backup. Each call gets its own
// snapshot id (zvolSnap1, zvolSnap2, ...) so a test can tell which disk's
// snapshot id ended up where.
func (f *fakeResticEngine) BackupStdin(_ context.Context, _ string, rd io.Reader, path string, tags []string, _ restic.Mode) (restic.Summary, error) {
	_, _ = io.Copy(io.Discard, rd)
	f.stdinBackups = append(f.stdinBackups, path+":"+strings.Join(tags, ","))
	if f.stdinBackupErr != nil {
		return restic.Summary{}, f.stdinBackupErr
	}
	return restic.Summary{SnapshotID: fmt.Sprintf("zvolSnap%d", len(f.stdinBackups)), BytesAdded: 1024}, nil
}

// BackupFromCommand records each database dump's restic call and answers with
// the scripted summary, forwarded command lines and error.
func (f *fakeResticEngine) BackupFromCommand(_ context.Context, repo, stdinPath string, tags, command []string, _ restic.Mode) (restic.Summary, []string, error) {
	if f.onCommandBackup != nil {
		f.onCommandBackup()
	}
	f.commandBackups = append(f.commandBackups, commandBackup{
		Repo: repo, StdinPath: stdinPath, Tags: tags, Command: command,
	})
	if f.commandBackupErr != nil {
		return restic.Summary{}, f.commandBackupLines, f.commandBackupErr
	}
	sum := f.commandBackupSum
	if sum.SnapshotID == "" {
		sum = restic.Summary{SnapshotID: "dbdump00deadbeef", TotalBytesProcessed: 4096}
	}
	return sum, f.commandBackupLines, nil
}

// DumpRaw records each zvol disk's restore-side dump call.
func (f *fakeResticEngine) DumpRaw(_ context.Context, _, snapshotID, path string, w io.Writer, _ restic.Mode) error {
	f.dumpRawCalls = append(f.dumpRawCalls, snapshotID+":"+path)
	if f.dumpRawErr != nil {
		return f.dumpRawErr
	}
	_, err := w.Write(f.dumpRawData)
	return err
}

// blockIfArmed signals restoreEntered (non-blocking) and waits on blockRestore
// when it is armed.
func (f *fakeResticEngine) blockIfArmed() {
	if f.blockRestore == nil {
		return
	}
	if f.restoreEntered != nil {
		select {
		case f.restoreEntered <- struct{}{}:
		default:
		}
	}
	<-f.blockRestore
}

func (f *fakeResticEngine) RestorePath(_ context.Context, repo, snapshotID, path string, _ restic.Mode) error {
	if f.restorePanic {
		panic("boom during restore")
	}
	if f.restorePanicSnapshot != "" && snapshotID == f.restorePanicSnapshot {
		panic("boom during restore: " + snapshotID)
	}
	f.blockIfArmed()
	if f.restoreErr != nil {
		return f.restoreErr
	}
	f.restored = append(f.restored, repo+":"+snapshotID+":"+path)
	return nil
}

func (f *fakeResticEngine) DumpZip(_ context.Context, repo, snapshotID, subfolder string, w io.Writer, _ restic.Mode) error {
	f.restored = append(f.restored, repo+":"+snapshotID+":"+subfolder)
	if f.dumpErr != nil {
		return f.dumpErr
	}
	// A real, minimal zip (not just magic bytes): DownloadFlashZip runs the
	// dump through a filter that parses it as an actual zip.
	zw := zip.NewWriter(w)
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: "f.txt", Method: zip.Store})
	if err != nil {
		return err
	}
	if _, err := fw.Write([]byte("zip")); err != nil {
		return err
	}
	return zw.Close()
}

func (f *fakeResticEngine) DumpTar(context.Context, string, string, string, io.Writer, restic.Mode) error {
	return errors.New("fakeResticEngine does not dump a tar")
}

func (f *fakeResticEngine) Snapshots(ctx context.Context, repo string, m restic.Mode) ([]restic.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, hasDeadline := ctx.Deadline()
	f.snapshotsCtxDeadline = append(f.snapshotsCtxDeadline, hasDeadline)
	f.snapshotsCalls++
	// onSnapshots lets a test change the WORLD between two listings of the same
	// call - the only way to build a race from the outside. DeleteBackups lists
	// once before the domain lock and once inside it, and an operator can turn
	// append-only on in between; nothing else in this fake can express that.
	if f.onSnapshots != nil {
		f.onSnapshots(f.snapshotsCalls)
	}
	f.listedRepos = append(f.listedRepos, repo)
	f.listedModes = append(f.listedModes, m)
	if f.snapshotsErr != nil {
		e := f.snapshotsErr
		f.snapshotsErr = nil // fail once, then succeed (exercises the stale-unlock retry)
		return nil, e
	}
	// PER REPOSITORY where the test says so. Returning one list for every
	// repository makes a destination look like it already holds the source's
	// snapshots, which silently turns "copy what is pending" into "copy
	// nothing" - a fake that cannot tell two repositories apart cannot be used
	// to test anything that distinguishes them.
	if e, ok := f.snapsErrFor[repo]; ok && e != nil {
		return nil, e
	}
	if f.snapsByRepo != nil {
		if v, ok := f.snapsByRepo[repo]; ok {
			return v, nil
		}
	}
	return f.snaps, nil
}

func (f *fakeResticEngine) SnapshotsOfEveryHost(ctx context.Context, repo string, m restic.Mode) ([]restic.Snapshot, error) {
	return f.Snapshots(ctx, repo, m)
}

func (f *fakeResticEngine) Forget(_ context.Context, repo string, snapshotIDs []string, prune bool, m restic.Mode) error {
	f.forgotten = append(f.forgotten, snapshotIDs...)
	f.forgotRepos = append(f.forgotRepos, repo)
	f.forgotModes = append(f.forgotModes, m)
	f.forgetPruned = prune
	return nil
}

func (f *fakeResticEngine) ForgetPolicy(_ context.Context, repo string, p restic.RetentionPolicy, _ restic.Mode, tags []string, prune bool) (int, error) {
	if p.Any() {
		f.prunedRepos = append(f.prunedRepos, repo)
		// One entry per call, so the tags of a folded alias count as one group.
		f.forgetTags = append(f.forgetTags, strings.Join(tags, ","))
		f.forgetPolicyPruned = append(f.forgetPolicyPruned, prune)
	}
	return 0, f.forgetPolicyErr
}

// ForgetPreview records the read-only retention preview. It keeps its own
// recorders rather than reusing forgetTags/prunedRepos: those pin that
// retention REALLY ran, and a preview must never be able to satisfy an
// assertion about the repository having been changed.
func (f *fakeResticEngine) ForgetPreview(_ context.Context, repo string, p restic.RetentionPolicy, m restic.Mode, tags ...string) ([]restic.ForgetGroup, error) {
	if !p.Any() {
		return nil, nil
	}
	f.previewRepos = append(f.previewRepos, repo)
	f.previewModes = append(f.previewModes, m)
	f.previewTags = append(f.previewTags, strings.Join(tags, ","))
	return f.previewGroups, f.previewErr
}

func (f *fakeResticEngine) Ls(_ context.Context, _, _ string, _ restic.Mode) ([]restic.FileEntry, error) {
	f.lsCalls++
	if f.lsErr != nil {
		e := f.lsErr
		f.lsErr = nil // fail once, then succeed (exercises the stale-unlock retry)
		return nil, e
	}
	return f.lsEntries, nil
}

// LsStream is the streaming listing the exclusion assistant's snapshot feeder
// uses. It has its own field for the same reason LsPath does: many tests set
// lsEntries for unrelated file-restore assertions, and those must not turn
// into phantom exclude suggestions.
func (f *fakeResticEngine) LsStream(ctx context.Context, _, _ string, _ restic.Mode, onEntry func(restic.FileEntry)) error {
	f.lsStreamCalls++
	if f.lsStreamErr != nil {
		e := f.lsStreamErr
		f.lsStreamErr = nil // fail once, then succeed (exercises the stale-unlock retry)
		return e
	}
	if f.lsStreamHook != nil {
		return f.lsStreamHook(ctx, onEntry)
	}
	for _, e := range f.lsStreamEntries {
		onEntry(e)
	}
	return nil
}

func (f *fakeResticEngine) LsStreamNoLock(_ context.Context, _, _ string, _ restic.Mode, onEntry func(restic.FileEntry)) error {
	if f.breakdownErr != nil {
		return f.breakdownErr
	}
	for _, e := range f.noLockEntries {
		onEntry(e)
	}
	return nil
}

// Find finds nothing. The file search is tested on the placement fixture.
func (f *fakeResticEngine) Find(context.Context, string, []string, string, restic.Mode, func(string, []restic.FoundFile)) error {
	return nil
}

func (f *fakeResticEngine) DiffStream(_ context.Context, _, snap1, snap2 string, _ restic.Mode, onChange func(restic.DiffChange)) (restic.DiffResult, error) {
	f.diffCalls++
	f.diffPairs = append(f.diffPairs, snap1+"->"+snap2)
	for _, c := range f.diffChanges {
		onChange(c)
	}
	return f.diffResult, nil
}

// LsPath reads lsPathEntries rather than lsEntries: many tests set lsEntries
// for unrelated file-browsing assertions, and healRestoreDirOwnership, the only
// caller of LsPath, must not attempt a spurious ownership heal from them.
func (f *fakeResticEngine) LsPath(_ context.Context, _, _, dirPath string, _ restic.Mode) ([]restic.FileEntry, error) {
	f.lsPathCalls = append(f.lsPathCalls, dirPath)
	if f.lsPathErr != nil {
		return nil, f.lsPathErr
	}
	return f.lsPathEntries, nil
}

// HoldsFile answers that every path is a folder, the shape almost every
// backup has.
func (f *fakeResticEngine) HoldsFile(context.Context, string, string, string, restic.Mode) (bool, error) {
	return false, nil
}

func (f *fakeResticEngine) RestoreExact(ctx context.Context, repo, snapshotID, includePath, target string, mode restic.Mode) error {
	return f.RestoreInclude(ctx, repo, snapshotID, includePath, target, mode)
}

func (f *fakeResticEngine) RestoreInclude(ctx context.Context, repo, snapshotID, includePath, target string, _ restic.Mode) error {
	if f.restorePanic {
		panic("boom during restore")
	}
	if f.restorePanicSnapshot != "" && snapshotID == f.restorePanicSnapshot {
		panic("boom during restore: " + snapshotID)
	}
	f.restoreCtxErrs = append(f.restoreCtxErrs, ctx.Err())
	f.callLog = append(f.callLog, "RestoreInclude")
	f.blockIfArmed()
	if f.restoreErr != nil {
		return f.restoreErr
	}
	if f.restoreErrPath != "" && includePath == f.restoreErrPath {
		return errors.New("restore boom")
	}
	if f.stageFrom != nil {
		dir := filepath.Join(target, includePath)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := f.stageFrom.CopyTo(context.Background(), filepath.Join(dir, "bombvault.sqlite"), nil); err != nil {
			return err
		}
	}
	f.restored = append(f.restored, repo+":"+snapshotID+":"+includePath+"->"+target)
	// For a whole-tree restore into a real target dir (the DR-drill sandbox path),
	// materialise the snapshot's file entries so the drill's on-disk walk has
	// something to verify. Non-drill callers pass no lsEntries, so this is inert.
	if includePath == "/" && target != "" && target != "/" {
		if sink := progress.SinkFrom(ctx); sink != nil {
			for _, pct := range f.restorePercents {
				sink(pct)
			}
		}
		if f.duringRestore != nil {
			f.duringRestore()
		}
		for _, e := range f.lsEntries {
			if e.Type != "file" {
				continue
			}
			dst := filepath.Join(target, filepath.FromSlash(e.Path))
			if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(dst, make([]byte, e.Size-f.restoreShortBy), 0o600); err != nil {
				return err
			}
		}
	}
	return f.restoreAfterErr
}

func (f *fakeResticEngine) RestoreVerify(_ context.Context, repo, snapshotID string, files []string, target string, _ restic.Mode) error {
	f.callLog = append(f.callLog, "RestoreVerify")
	f.restored = append(f.restored, repo+":"+snapshotID+":"+strings.Join(files, ",")+"->"+target)
	return f.restoreErr
}

func (f *fakeResticEngine) RestoreSubtreeTo(_ context.Context, repo, snapshotID, subtreePath, target string, _ restic.Mode) error {
	f.callLog = append(f.callLog, "RestoreSubtreeTo")
	f.blockIfArmed()
	if f.restoreErr != nil {
		return f.restoreErr
	}
	f.restored = append(f.restored, repo+":"+snapshotID+":"+subtreePath+"->"+target)
	return nil
}

func (f *fakeResticEngine) RestoreSubtreeInclude(_ context.Context, repo, snapshotID, subtreePath, includePath, target string, _ restic.Mode) error {
	f.callLog = append(f.callLog, "RestoreSubtreeInclude")
	f.blockIfArmed()
	if f.restoreErr != nil {
		return f.restoreErr
	}
	if f.restoreErrPath != "" && includePath == f.restoreErrPath {
		return errors.New("restore boom")
	}
	// Record subtree|include->target so a test can assert the subtree rooting AND
	// the subtree-relative include (proving no /host/user/… nesting).
	f.restored = append(f.restored, repo+":"+snapshotID+":"+subtreePath+"|"+includePath+"->"+target)
	return nil
}

func (f *fakeResticEngine) Check(ctx context.Context, repo string, m restic.Mode) error {
	f.maintCtxErrs = append(f.maintCtxErrs, ctx.Err())
	f.checked = append(f.checked, repo)
	f.checkedModes = append(f.checkedModes, m)
	return f.checkErr
}

func (f *fakeResticEngine) CheckData(ctx context.Context, repo string, sample restic.Sample, m restic.Mode) error {
	f.maintCtxErrs = append(f.maintCtxErrs, ctx.Err())
	f.checkDataRepos = append(f.checkDataRepos, repo)
	f.checkDataModes = append(f.checkDataModes, m)
	f.checkDataSamples = append(f.checkDataSamples, sample)
	f.callLog = append(f.callLog, "CheckData")
	if f.duringCheckData != nil {
		f.duringCheckData()
	}
	return f.checkDataErr
}

func (f *fakeResticEngine) NextSample(_ context.Context, _ string, last restic.Sample, _ restic.Mode) (restic.Sample, error) {
	if f.nextSampleErr != nil {
		return restic.Sample{}, f.nextSampleErr
	}
	return restic.Sample{Percent: last.Percent, Part: last.Part%last.Parts() + 1}, nil
}

func (f *fakeResticEngine) Unlock(ctx context.Context, repo string, removeAll bool, m restic.Mode) error {
	f.maintCtxErrs = append(f.maintCtxErrs, ctx.Err())
	f.unlockedRepos = append(f.unlockedRepos, repo)
	f.unlockedModes = append(f.unlockedModes, m)
	f.unlockRemoveAll = append(f.unlockRemoveAll, removeAll)
	f.callLog = append(f.callLog, "Unlock")
	return f.unlockErr
}

func (f *fakeResticEngine) Prune(ctx context.Context, repo string, m restic.Mode) error {
	var left time.Duration
	if d, ok := ctx.Deadline(); ok {
		left = time.Until(d)
	}
	f.pruneDeadlines = append(f.pruneDeadlines, left)
	f.maintCtxErrs = append(f.maintCtxErrs, ctx.Err())
	f.manualPruned = append(f.manualPruned, repo)
	f.prunedModes = append(f.prunedModes, m)
	if f.onPrune != nil {
		f.onPrune()
	}
	return f.pruneErr
}

func (f *fakeResticEngine) CacheCleanup(context.Context) error {
	f.cacheCleanups++
	return nil
}

func (f *fakeResticEngine) Copy(_ context.Context, destRepo, srcRepo string, snapshotIDs []string, _ restic.Limits, m restic.Mode) error {
	if f.copyPanic {
		panic("boom during copy")
	}
	f.copiedModes = append(f.copiedModes, m)
	if f.blockCopy != nil {
		<-f.blockCopy
	}
	f.copied = append(f.copied, srcRepo+"->"+destRepo)
	// The snapshot ids decide whether a copy stays within this domain's
	// snapshots or drags another domain's into the destination, so they are
	// recorded for the tests to check.
	f.copiedIDs = append(f.copiedIDs, snapshotIDs)
	if e, ok := f.copyErrFor[srcRepo]; ok && e != nil {
		return e
	}
	return f.copyErr
}

func (f *fakeResticEngine) Stats(_ context.Context, _, mode string, _ restic.Mode) (restic.StatsResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statsCalls = append(f.statsCalls, mode)
	if f.statsErr != nil {
		return restic.StatsResult{}, f.statsErr
	}
	if mode == "raw-data" {
		raw := int64(1000)
		if f.rawSizeBytes != 0 {
			raw = f.rawSizeBytes
		}
		return restic.StatsResult{TotalSize: raw, BlobCount: 10}, nil
	}
	return restic.StatsResult{TotalSize: 5000, FileCount: 50}, nil
}

func (f *fakeResticEngine) StatsOfEveryHost(ctx context.Context, repo, mode string, m restic.Mode) (restic.StatsResult, error) {
	return f.Stats(ctx, repo, mode, m)
}

func (f *fakeResticEngine) RestorePreview(ctx context.Context, _ string, step restic.PreviewStep, _ restic.Mode, onItem func(restic.PreviewItem)) error {
	f.previewSteps = append(f.previewSteps, step)
	if f.previewHook != nil {
		return f.previewHook(ctx, step)
	}
	for _, it := range f.previewItems[step.Target] {
		onItem(it)
	}
	return nil
}

func (f *fakeResticEngine) StatsRestoreSize(_ context.Context, _, _ string, _ restic.Mode) (int, int64, error) {
	if f.statsRestoreSizeErr != nil {
		return 0, 0, f.statsRestoreSizeErr
	}
	files, bytes := 0, int64(0)
	for _, e := range f.lsEntries {
		if e.Type == "file" {
			files++
			bytes += e.Size
		}
	}
	if f.statsRestoreBytes != 0 {
		bytes = f.statsRestoreBytes
	}
	return files, bytes, nil
}

func (f *fakeResticEngine) ImportDir(context.Context, string, string, []string, time.Time, restic.Mode) (restic.Summary, error) {
	return restic.Summary{}, errors.New("fakeResticEngine does not import")
}

func (f *fakeResticEngine) Tag(_ context.Context, _ string, snapIDs, add, _ []string, _ restic.Mode) error {
	f.taggedSnaps = append(f.taggedSnaps, strings.Join(snapIDs, "+")+":"+strings.Join(add, ","))
	f.callLog = append(f.callLog, "Tag")
	return nil
}

// initRepoSvc builds a service whose containers repo is marked initialised, so
// repo-management methods reach the engine instead of the "not created yet" guard.
func initRepoSvc(t *testing.T, eng *fakeResticEngine) *api.Service {
	t.Helper()
	svc, _ := initRepoSvcWithStore(t, eng)
	return svc
}

// initRepoSvcWithStore is initRepoSvc but also returns the backing store, for
// tests that need to inspect recorded runs (e.g. the prune/verify activity-log
// tests) directly instead of just calling the service.
func initRepoSvcWithStore(t *testing.T, eng *fakeResticEngine) (*api.Service, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st
}

func TestUnlockDomainRemovesAllLocks(t *testing.T) {
	eng := &fakeResticEngine{}
	svc := initRepoSvc(t, eng)
	if _, err := svc.UnlockDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("UnlockDomain: %v", err)
	}
	if len(eng.unlockedRepos) != 1 || len(eng.unlockRemoveAll) != 1 || !eng.unlockRemoveAll[0] {
		t.Fatalf("expected one unlock with removeAll=true, got repos=%v removeAll=%v", eng.unlockedRepos, eng.unlockRemoveAll)
	}
}

func TestUnlockDomainNoRepoYet(t *testing.T) {
	eng := &fakeResticEngine{}
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers" // never initialised (no config marker)
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	if _, err := svc.UnlockDomain(context.Background(), "containers", ""); err == nil {
		t.Fatal("expected a friendly error when the repo does not exist yet")
	}
	if len(eng.unlockedRepos) != 0 {
		t.Fatalf("must not call unlock on a non-existent repo: %v", eng.unlockedRepos)
	}
}

// TestRunRestoreDrillRecordsResult pins the happy path: CheckData passes, so the
// drill is recorded ok=true (with the configured subset percent) and returned.
func TestRunRestoreDrillRecordsResult(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc := initRepoSvc(t, eng)

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false)
	if err != nil {
		t.Fatalf("RunRestoreDrill: %v", err)
	}
	if !drill.OK || drill.Domain != "containers" || drill.Source != "local" {
		t.Fatalf("expected an ok drill for containers/local, got %+v", drill)
	}
	if len(eng.checkDataRepos) != 1 {
		t.Fatalf("expected exactly one CheckData call, got %v", eng.checkDataRepos)
	}
	if len(eng.checkDataSamples) != 1 || eng.checkDataSamples[0].Percent != 5 {
		t.Fatalf("expected the default 5%% subset, got %v", eng.checkDataSamples)
	}
	// The result is persisted and readable via LatestDrill.
	latest, found, err := svc.LatestDrill("containers", "local")
	if err != nil || !found {
		t.Fatalf("latest drill not recorded: found=%v err=%v", found, err)
	}
	if !latest.OK || latest.At == 0 {
		t.Fatalf("recorded drill = %+v, want ok=true with a timestamp", latest)
	}
}

func TestTheScheduledCheckReadsARemoteRepositoryOnlyWithTheOffsiteTrialRestore(t *testing.T) {
	const repo = "s3:s3.example.com/bucket/containers"
	for _, tc := range []struct {
		name           string
		scheduled, dr  bool
		looked, readIn int
	}{
		{"scheduled without the off-site trial restore", true, false, 1, 0},
		{"scheduled with it", true, true, 0, 1},
		{"started by hand", false, false, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
			svc, st := initRepoSvcWithStore(t, eng)
			s := mustSettings(t, st)
			s.ContainersPath = repo
			s.OffsiteDrillsEnabled = tc.dr
			if err := st.UpdateSettings(s); err != nil {
				t.Fatal(err)
			}
			drill, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", tc.scheduled)
			if err != nil || !drill.OK {
				t.Fatalf("drill = %+v, %v", drill, err)
			}
			if len(eng.checked) != tc.looked || len(eng.checkDataRepos) != tc.readIn {
				t.Fatalf("checked %v and read %v", eng.checked, eng.checkDataRepos)
			}
		})
	}
}

// wantSamples compares the samples the checks read, in restic's own spelling.
func wantSamples(t *testing.T, eng *fakeResticEngine, want ...string) {
	t.Helper()
	var got []string
	for _, s := range eng.checkDataSamples {
		got = append(got, s.String())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("read %v, want %v", got, want)
	}
}

func TestTheCheckMovesToTheNextPartOnlyAfterAGoodOne(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc := initRepoSvc(t, eng)
	check := func(scheduled bool) {
		t.Helper()
		_, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", scheduled)
		if (err != nil) != (eng.checkDataErr != nil) {
			t.Fatal(err)
		}
	}
	check(true)
	check(false)
	eng.checkDataErr = errors.New("pack damaged")
	check(true)
	check(false)
	eng.checkDataErr = nil
	check(true)
	check(true)
	wantSamples(t, eng, "1/20", "2/20", "3/20", "3/20", "3/20", "4/20")
}

func TestEachPercentageKeepsItsOwnTurn(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc, st := initRepoSvcWithStore(t, eng)
	for _, pct := range []int{5, 5, 10, 30, 60, 100, 5} {
		s := mustSettings(t, st)
		s.DrillsSubsetPct = pct
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false); err != nil {
			t.Fatal(err)
		}
	}
	wantSamples(t, eng, "1/20", "2/20", "1/10", "30%", "60%", "100%", "3/20")
}

func TestLookingAtACloudRepositoryKeepsItsTurn(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc, st := initRepoSvcWithStore(t, eng)
	s := mustSettings(t, st)
	s.ContainersPath = "s3:s3.example.com/bucket/containers"
	s.OffsiteDrillsEnabled = false
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, scheduled := range []bool{true, false, true, false} {
		if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", scheduled); err != nil {
			t.Fatal(err)
		}
	}
	wantSamples(t, eng, "1/20", "2/20")
}

func TestSectionsThatShareARepositoryShareItsTurn(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc, st := initRepoSvcWithStore(t, eng)
	s := mustSettings(t, st)
	s.FlashPath = s.ContainersPath
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"containers", "flash", "containers"} {
		if _, err := svc.RunRestoreDrill(context.Background(), domain, "local", "subset", true); err != nil {
			t.Fatal(err)
		}
	}
	wantSamples(t, eng, "1/20", "2/20", "3/20")
}

func TestACheckThatCannotListThePacksReadsARandomSample(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, nextSampleErr: errors.New("listing timed out")}
	svc := initRepoSvc(t, eng)
	for range 2 {
		if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", true); err != nil {
			t.Fatal(err)
		}
		eng.nextSampleErr = nil
	}
	wantSamples(t, eng, "5%", "1/20")
}

// TestRunRestoreDrillNoBackups pins that a repo with no snapshots yields a clear
// "no backups" error and records NOTHING (no misleading failure), and that
// CheckData is never run.
func TestRunRestoreDrillNoBackups(t *testing.T) {
	eng := &fakeResticEngine{} // snaps nil → empty repo
	svc := initRepoSvc(t, eng)

	_, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false)
	if err == nil {
		t.Fatal("expected an error when there are no snapshots to verify")
	}
	if len(eng.checkDataRepos) != 0 {
		t.Fatalf("CheckData must not run with no snapshots, got %v", eng.checkDataRepos)
	}
	if _, found, fErr := svc.LatestDrill("containers", "local"); fErr != nil {
		t.Fatalf("LatestDrill: %v", fErr)
	} else if found {
		t.Fatal("no drill must be recorded when there are no backups to verify")
	}
}

// TestRunRestoreDrillFailureRecorded pins that a CheckData failure is recorded as
// a drill with ok=false (so the badge shows "not restorable") AND surfaced as an
// error to the caller.
func TestRunRestoreDrillFailureRecorded(t *testing.T) {
	eng := &fakeResticEngine{
		snaps:        []restic.Snapshot{{ID: "aaaa1111bbbb2222"}},
		checkDataErr: errors.New("data corruption in pack /repo/data/ab/cd"),
	}
	svc := initRepoSvc(t, eng)

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false)
	if err == nil {
		t.Fatal("expected the drill to surface the CheckData failure")
	}
	if drill.OK {
		t.Fatalf("a failed drill must be ok=false, got %+v", drill)
	}
	latest, found, lErr := svc.LatestDrill("containers", "local")
	if lErr != nil || !found {
		t.Fatalf("a failed drill must still be recorded: found=%v err=%v", found, lErr)
	}
	if latest.OK {
		t.Fatalf("recorded drill must be ok=false, got %+v", latest)
	}
	if latest.Detail == "" {
		t.Fatal("a failed drill should record a (scrubbed) detail")
	}
	// Defense-in-depth: the recorded detail must not leak the absolute repo path.
	if strings.Contains(latest.Detail, "/repo/data") {
		t.Fatalf("drill detail must be path-scrubbed, got %q", latest.Detail)
	}
}

// TestRunSubsetDrillEmitsLiveProgress checks that a running restore-verification
// drill publishes a begin/terminal "maintenance" progress pair keyed
// "drill:<domain>". Its run row is only recorded at the end, so without the pair
// the activity log shows nothing while the drill reads back pack data.
func TestRunSubsetDrillEmitsLiveProgress(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc := initRepoSvc(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false); err != nil {
		t.Fatalf("RunRestoreDrill: %v", err)
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "drill:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=drill:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "drill:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 100 {
		t.Fatalf("terminal event = %+v, want Key=drill:containers Phase=maintenance Active=false Percent=100", term)
	}
}

// TestRunSubsetDrillFailureEndsLiveProgress checks that a failing drill still
// emits the terminal frame (Active=false, Percent=0) through the deferred
// progEnd, so a red drill cannot leave a stuck live line.
func TestRunSubsetDrillFailureEndsLiveProgress(t *testing.T) {
	eng := &fakeResticEngine{
		snaps:        []restic.Snapshot{{ID: "aaaa1111bbbb2222"}},
		checkDataErr: errors.New("data corruption in pack"),
	}
	svc := initRepoSvc(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false); err == nil {
		t.Fatal("expected the drill to surface the CheckData failure")
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "drill:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=drill:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "drill:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 0 {
		t.Fatalf("terminal event on failure = %+v, want Key=drill:containers Phase=maintenance Active=false Percent=0", term)
	}
}

// drDrillService builds a service with an off-site repo configured for domain and
// DR drills enabled, so RunRestoreDrill(..., "dr") can run against the fake engine.
// HostMountRoot is a temp dir so the drill sandbox is created + torn down under it.
// The store is returned too so tests can assert the shared runs-table rows the
// drill records (kind "drdrill").
func drDrillService(t *testing.T, eng *fakeResticEngine, domain, offsite, drillTarget string) (*api.Service, *store.Repo) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.DrillsEnabled = true
	switch domain {
	case "containers":
		s.ContainersOffsite = offsite
		s.DRDrillTarget = drillTarget
	case "flash":
		s.FlashOffsite = offsite
	case "vms":
		s.VMsOffsite = offsite
		s.DRDrillTargetVM = drillTarget
	}
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc, st
}

// sandboxTarget extracts the restore target (the drill sandbox dir) from a fake
// engine RestoreInclude record ("repo:snap:include->target").
func sandboxTarget(t *testing.T, restored string) string {
	t.Helper()
	i := strings.Index(restored, "->")
	if i < 0 {
		t.Fatalf("restore record has no target: %q", restored)
	}
	return restored[i+2:]
}

// TestRunDRDrillHappyPath pins the real off-site DR drill for containers: it
// restores the newest off-site snapshot of the drill target into a marker-guarded
// sandbox, verifies the restored files+bytes against restic's own accounting,
// removes the sandbox, and records a restore_drills(kind='dr', source='offsite').
func TestRunDRDrillHappyPath(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{
			{ID: "aaaa1111bbbb2222", Time: "2026-06-01T00:00:00Z", Tags: []string{"container:plex"}},
			{ID: "cccc3333dddd4444", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}},
		},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 100},
			{Path: "/appdata/plex/sub/b.conf", Type: "file", Size: 200},
			{Path: "/appdata/plex/sub", Type: "dir", Size: 0},
		},
	}
	svc, st := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err != nil {
		t.Fatalf("RunRestoreDrill dr: %v", err)
	}
	if !drill.OK || drill.Kind != "dr" || drill.Source != "offsite" || drill.Domain != "containers" {
		t.Fatalf("want an ok dr/offsite/containers drill, got %+v", drill)
	}
	// The DR drill publishes a live maintenance pair like the subset drill, but
	// keyed "drdrill:<domain>", so the activity log tells the off-site DR restore
	// check apart from the local subset check.
	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "drdrill:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=drdrill:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "drdrill:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 100 {
		t.Fatalf("terminal event = %+v, want Key=drdrill:containers Phase=maintenance Active=false Percent=100", term)
	}
	if len(eng.restored) != 1 {
		t.Fatalf("want exactly one whole-tree sandbox restore, got %v", eng.restored)
	}
	// The newest snapshot (by Time) must be the one drilled.
	if !strings.Contains(eng.restored[0], ":cccc3333dddd4444:/->") {
		t.Fatalf("must restore the newest off-site snapshot, got %q", eng.restored[0])
	}
	sandbox := sandboxTarget(t, eng.restored[0])
	if !strings.Contains(filepath.Base(sandbox), "bombvault-drill-containers-") {
		t.Fatalf("restore target is not a drill sandbox: %q", sandbox)
	}
	// Marker-guarded cleanup ran: the sandbox is gone after a successful drill.
	if _, statErr := os.Stat(sandbox); !os.IsNotExist(statErr) {
		t.Fatalf("drill sandbox must be removed after a successful drill, stat err=%v", statErr)
	}
	// Recorded as a dr drill and retrievable via the newest-of-any-kind accessor.
	latest, found, lErr := svc.LatestDrill("containers", "offsite")
	if lErr != nil || !found {
		t.Fatalf("dr drill not recorded: found=%v err=%v", found, lErr)
	}
	if latest.Kind != "dr" || !latest.OK || latest.At == 0 {
		t.Fatalf("recorded drill = %+v, want kind=dr ok=true with a timestamp", latest)
	}
	// The shared runs table mirrors the outcome under its own kind "drdrill"
	// (not the subset drill's "drill"), on the reserved domain target id.
	runs, rErr := st.ListRuns(10)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if len(runs) != 1 || runs[0].Kind != "drdrill" || runs[0].TargetID != "containers" || runs[0].Status != "success" {
		t.Fatalf("runs = %+v, want exactly one Kind=drdrill TargetID=containers Status=success", runs)
	}
}

// TestRunDRDrillFlashWholeSnapshot pins the flash branch: with no per-container
// tag scoping, the whole newest flash snapshot is drilled + verified + cleaned.
func TestRunDRDrillFlashWholeSnapshot(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z"}},
		lsEntries: []restic.FileEntry{
			{Path: "/config/go", Type: "file", Size: 42},
		},
	}
	svc, _ := drDrillService(t, eng, "flash", "rest:http://192.168.20.9:8000/flash", "")

	drill, err := svc.RunRestoreDrill(context.Background(), "flash", "offsite", "dr", false)
	if err != nil {
		t.Fatalf("RunRestoreDrill dr flash: %v", err)
	}
	if !drill.OK || drill.Kind != "dr" || drill.Domain != "flash" {
		t.Fatalf("want an ok dr flash drill, got %+v", drill)
	}
	if len(eng.restored) != 1 {
		t.Fatalf("want one flash sandbox restore, got %v", eng.restored)
	}
	if _, statErr := os.Stat(sandboxTarget(t, eng.restored[0])); !os.IsNotExist(statErr) {
		t.Fatalf("flash drill sandbox must be removed, stat err=%v", statErr)
	}
}

// TestRunDRDrillVMsHappyPath pins the off-site DR drill for VMs, which works
// like the one for containers (TestRunDRDrillHappyPath): a VM disk image is
// only a bigger restore.
func TestRunDRDrillVMsHappyPath(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{
			{ID: "aaaa1111bbbb2222", Time: "2026-06-01T00:00:00Z", Tags: []string{"vm:win11"}},
			{ID: "cccc3333dddd4444", Time: "2026-07-01T00:00:00Z", Tags: []string{"vm:win11"}},
		},
		lsEntries: []restic.FileEntry{
			{Path: "/vms/win11/disk.qcow2", Type: "file", Size: 5_000_000},
		},
	}
	svc, st := drDrillService(t, eng, "vms", "rest:http://192.168.20.9:8000/vms", "win11")

	drill, err := svc.RunRestoreDrill(context.Background(), "vms", "offsite", "dr", false)
	if err != nil {
		t.Fatalf("RunRestoreDrill dr: %v", err)
	}
	if !drill.OK || drill.Kind != "dr" || drill.Source != "offsite" || drill.Domain != "vms" {
		t.Fatalf("want an ok dr/offsite/vms drill, got %+v", drill)
	}
	if len(eng.restored) != 1 {
		t.Fatalf("want exactly one whole-tree sandbox restore, got %v", eng.restored)
	}
	// The newest snapshot (by Time) must be the one drilled.
	if !strings.Contains(eng.restored[0], ":cccc3333dddd4444:/->") {
		t.Fatalf("must restore the newest off-site snapshot, got %q", eng.restored[0])
	}
	sandbox := sandboxTarget(t, eng.restored[0])
	if !strings.Contains(filepath.Base(sandbox), "bombvault-drill-vms-") {
		t.Fatalf("restore target is not a drill sandbox: %q", sandbox)
	}
	if _, statErr := os.Stat(sandbox); !os.IsNotExist(statErr) {
		t.Fatalf("drill sandbox must be removed after a successful drill, stat err=%v", statErr)
	}
	latest, found, lErr := svc.LatestDrill("vms", "offsite")
	if lErr != nil || !found {
		t.Fatalf("dr drill not recorded: found=%v err=%v", found, lErr)
	}
	if latest.Kind != "dr" || !latest.OK || latest.At == 0 {
		t.Fatalf("recorded drill = %+v, want kind=dr ok=true with a timestamp", latest)
	}
	runs, rErr := st.ListRuns(10)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if len(runs) != 1 || runs[0].Kind != "drdrill" || runs[0].TargetID != "vms" || runs[0].Status != "success" {
		t.Fatalf("runs = %+v, want exactly one Kind=drdrill TargetID=vms Status=success", runs)
	}
}

// TestRunDRDrillNoOffsite pins the clear error when the domain has no off-site
// repo configured; nothing is restored or recorded.
func TestRunDRDrillNoOffsite(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Tags: []string{"container:plex"}}}}
	svc, _ := drDrillService(t, eng, "containers", "", "plex") // no off-site set

	_, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil || !strings.Contains(err.Error(), "off-site") {
		t.Fatalf("want a clear no-off-site error, got %v", err)
	}
	if len(eng.restored) != 0 {
		t.Fatalf("nothing must be restored without an off-site repo, got %v", eng.restored)
	}
}

// An off-site that cannot be listed (bucket gone, keys expired, unreachable)
// records a failed DR drill, so the badge cannot keep last week's pass.
func TestRunDRDrillRecordsAnOffsiteItCannotRead(t *testing.T) {
	const off = "rest:http://192.168.20.9:8000/containers"
	eng := &fakeResticEngine{snapsErrFor: map[string]error{off: errors.New("Fatal: unable to open config file: 403 Forbidden")}}
	svc, st := drDrillService(t, eng, "containers", off, "plex")
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", Kind: "dr", At: time.Now().Unix() - 3600, OK: true}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err == nil {
		t.Fatal("an unreadable off-site must surface an error")
	}
	latest, found, err := st.LatestRestoreDrillKind("containers", "offsite", "dr")
	if err != nil || !found || latest.OK || !strings.Contains(latest.Detail, "403") {
		t.Fatalf("latest dr drill = %+v, found %v, %v; want a failed row with the reason", latest, found, err)
	}
}

// An off-site that was never copied to holds nothing to drill, which is no
// failure.
func TestRunDRDrillRecordsNothingForAnOffsiteWithoutBackups(t *testing.T) {
	svc, st := drDrillService(t, &fakeResticEngine{}, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err == nil {
		t.Fatal("want the nothing-to-drill-yet error")
	}
	if _, found, err := st.LatestRestoreDrillKind("containers", "offsite", "dr"); err != nil || found {
		t.Fatalf("found %v, %v; an empty off-site must record no drill", found, err)
	}
}

// A bucket that was deleted lists as empty, the way one never copied to does,
// but a drill restored from it before.
func TestRunDRDrillRecordsAnOffsiteThatWasEmptied(t *testing.T) {
	svc, st := drDrillService(t, &fakeResticEngine{}, "containers", "rest:http://192.168.20.9:8000/containers", "plex")
	if err := st.AddRestoreDrill(store.RestoreDrill{Domain: "containers", Source: "offsite", Kind: "dr", At: time.Now().Unix() - 3600, OK: true, SnapshotID: "aaaa1111"}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err == nil || !strings.Contains(err.Error(), "holds no backups now") {
		t.Fatalf("err = %v, want the emptied off-site", err)
	}
	latest, found, err := st.LatestRestoreDrillKind("containers", "offsite", "dr")
	if err != nil || !found || latest.OK || !strings.Contains(latest.Detail, "holds no backups now") {
		t.Fatalf("latest dr drill = %+v, found %v, %v; want a failed row that says the off-site is empty", latest, found, err)
	}
}

// TestRunDRDrillFailureNotifiesAndRecords pins the failure path: when the restored
// sandbox does not match the snapshot's listing, the drill fails, is recorded
// kind='dr' ok=false, surfaces an error, and the sandbox is still cleaned.
func TestRunDRDrillFailureNotifiesAndRecords(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 9_000_000},
		},
		restoreShortBy: 8_999_900,
	}
	svc, st := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil {
		t.Fatal("a verification mismatch must surface an error")
	}
	if drill.OK || drill.Kind != "dr" {
		t.Fatalf("a failed dr drill must be kind=dr ok=false, got %+v", drill)
	}
	// Still recorded (kind dr, ok=false) and the sandbox still cleaned up.
	latest, found, lErr := svc.LatestDrill("containers", "offsite")
	if lErr != nil || !found || latest.Kind != "dr" || latest.OK {
		t.Fatalf("failed dr drill must be recorded kind=dr ok=false: %+v found=%v err=%v", latest, found, lErr)
	}
	// The runs-table mirror carries the failure under kind "drdrill".
	runs, rErr := st.ListRuns(10)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if len(runs) != 1 || runs[0].Kind != "drdrill" || runs[0].Status != "failed" || runs[0].Error == "" {
		t.Fatalf("runs = %+v, want exactly one Kind=drdrill Status=failed with an error text", runs)
	}
	if len(eng.restored) == 1 {
		if _, statErr := os.Stat(sandboxTarget(t, eng.restored[0])); !os.IsNotExist(statErr) {
			t.Fatalf("sandbox must be cleaned even on a failed drill, stat err=%v", statErr)
		}
	}
}

// TestRunDRDrillTruncatedFileFails checks that a restored file short by a small
// amount (5 KB of a ~125 KB snapshot, under a 5% band but over the metadata
// floor) fails the drill. restic restore is content-addressed, so the restored
// bytes must equal the listed sizes exactly; the file count is unchanged, so
// only an exact-byte check catches the hole.
func TestRunDRDrillTruncatedFileFails(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/big.db", Type: "file", Size: 125000},
		},
		// 5000 bytes missing on disk is under 5% of 125000 (6250) but over the
		// 4 KB floor.
		restoreShortBy: 5000,
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil {
		t.Fatal("a truncated restore (exact-byte mismatch) must FAIL the drill, not record ok=true")
	}
	if drill.OK {
		t.Fatalf("a truncated restore must be ok=false, got %+v", drill)
	}
	latest, found, lErr := svc.LatestDrill("containers", "offsite")
	if lErr != nil || !found || latest.OK {
		t.Fatalf("a failed drill must be recorded ok=false: %+v found=%v err=%v", latest, found, lErr)
	}
}

// A restore folder on /mnt/user refuses trusted.* xattrs, so restic ends with
// an error although every file landed. The drill still verifies the sandbox
// and passes.
func TestRunDRDrillPassesWhenOnlyMetadataCouldNotBeSet(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 100},
		},
		restoreAfterErr: fmt.Errorf("restic restore failed: xattr.LSet [path] trusted.xfs:autofsck: operation not permitted: %w", restic.ErrRestoreMetadataOnly),
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err != nil {
		t.Fatalf("a metadata-only restore error must not fail the drill: %v", err)
	}
	if !drill.OK || drill.Detail != "" {
		t.Fatalf("want an ok drill without a failure detail, got %+v", drill)
	}
}

// restic stats counts a hardlinked file once, the restore writes both names, and
// the drill still passes.
func TestRunDRDrillPassesWithHardlinkedFiles(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/cache/a.bin", Type: "file", Size: 50_000},
			{Path: "/appdata/plex/cache/b.bin", Type: "file", Size: 50_000},
		},
		statsRestoreBytes: 50_000,
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err != nil || !drill.OK {
		t.Fatalf("a snapshot with hardlinks must pass the drill, got %+v err=%v", drill, err)
	}
}

func TestRunDRDrillWithAMetadataErrorStillFailsOnMissingData(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 9_000_000},
		},
		restoreShortBy:  8_999_900,
		restoreAfterErr: restic.ErrRestoreMetadataOnly,
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil || drill.OK {
		t.Fatalf("missing data must fail the drill even after a metadata-only error, got %+v err=%v", drill, err)
	}
	if !strings.Contains(drill.Detail, "verification mismatch") {
		t.Fatalf("the failure must come from the verification, got detail %q", drill.Detail)
	}
}

// TestRunDRDrillEmptySnapshotSkips checks that a snapshot with no restorable
// file data (0 files and 0 bytes, e.g. a stateless container) records nothing,
// neither a false green nor a false red, and returns a clear "nothing to drill"
// message.
func TestRunDRDrillEmptySnapshotSkips(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		// No file entries → StatsRestoreSize reports 0 files / 0 bytes.
		lsEntries: nil,
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	drill, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "nothing to drill") {
		t.Fatalf("an empty snapshot must return a clear 'nothing to drill' message, got err=%v", err)
	}
	if drill.OK {
		t.Fatalf("an empty snapshot must not record a green drill, got %+v", drill)
	}
	// The scorecard neither greens nor reds a no-op.
	if _, found, fErr := svc.LatestDrill("containers", "offsite"); fErr != nil {
		t.Fatalf("LatestDrill: %v", fErr)
	} else if found {
		t.Fatal("an empty-snapshot drill must record no row at all")
	}
}

// TestRunDRDrillDetachedAndBounded checks that the drill completes even when the
// caller's ctx is already cancelled (a closed browser tab): the restore runs
// under a detached ctx, and the snapshot listing under a bounded one so a wedged
// `restic snapshots` cannot hold the domain lock forever.
func TestRunDRDrillDetachedAndBounded(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 100},
		},
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // parent is already cancelled before the drill starts

	drill, err := svc.RunRestoreDrill(ctx, "containers", "offsite", "dr", false)
	if err != nil {
		t.Fatalf("a cancelled parent ctx must NOT abort the drill, got %v", err)
	}
	if !drill.OK {
		t.Fatalf("the drill must complete despite the cancelled parent, got %+v", drill)
	}
	// The restore ran under a detached, non-cancelled ctx.
	if len(eng.restoreCtxErrs) == 0 {
		t.Fatal("expected the sandbox restore to run")
	}
	if eng.restoreCtxErrs[0] != nil {
		t.Fatalf("restore ctx must be detached (not cancelled), got %v", eng.restoreCtxErrs[0])
	}
	// The snapshot listing ran under a bounded (deadline-bearing) ctx.
	if len(eng.snapshotsCtxDeadline) == 0 {
		t.Fatal("expected the drill to list snapshots")
	}
	if !eng.snapshotsCtxDeadline[0] {
		t.Fatal("the drill's snapshot listing must run under a bounded ctx (a deadline)")
	}
}

// TestRunSubsetDrillManualBusyRecordsNothing checks that a manual subset drill
// (wait=false) on a domain whose lock is held fails fast with errDomainBusy and
// records nothing: no misleading row, no CheckData.
func TestRunSubsetDrillManualBusyRecordsNothing(t *testing.T) {
	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Hold the "containers" domain lock with an in-flight (blocked) restore.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	_, err := svc.RunRestoreDrill(ctx, "containers", "local", "subset", false)
	if err == nil || !strings.Contains(err.Error(), "is running on") {
		t.Fatalf("a manual drill on a busy domain must return busy, got %v", err)
	}
	if len(eng.checkDataRepos) != 0 {
		t.Fatalf("a busy manual drill must not run CheckData, got %v", eng.checkDataRepos)
	}
	if _, found, fErr := svc.LatestDrill("containers", "local"); fErr != nil {
		t.Fatalf("LatestDrill: %v", fErr)
	} else if found {
		t.Fatal("a busy manual drill must record no row")
	}

	close(eng.blockRestore)   // let the restore finish
	waitForBackupDone(t, svc) // terminal → temp-dir cleanup race-free
}

// TestRunSubsetDrillScheduledWaitsForLock checks that a scheduled subset drill
// (wait=true) blocks on a briefly held domain lock and records a row once it is
// released, so the dashboard does not read "never" just because a nightly
// backup fired at the same time.
func TestRunSubsetDrillScheduledWaitsForLock(t *testing.T) {
	// The bounded wait polls the lock every drillLockPoll; shrink it so the drill
	// re-acquires promptly once the restore releases the lock. The wait deadline
	// does not matter here, the lock frees in milliseconds.
	defer api.SetDrillLockTimingsForTest(time.Hour, 5*time.Millisecond)()

	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Hold the "containers" domain lock with an in-flight (blocked) restore.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	// The scheduled drill runs in a goroutine because it blocks on the held lock.
	type drillResult struct {
		drill store.RestoreDrill
		err   error
	}
	done := make(chan drillResult, 1)
	go func() {
		d, err := svc.RunRestoreDrill(ctx, "containers", "local", "subset", true)
		done <- drillResult{d, err}
	}()

	// While the restore holds the lock the drill must still be blocked (not recorded).
	select {
	case <-done:
		t.Fatal("scheduled drill completed while the domain lock was held")
	case <-time.After(200 * time.Millisecond):
		// Still blocked behind the restore, exactly as intended.
	}

	close(eng.blockRestore) // restore finishes → releases the domain lock
	waitForBackupDone(t, svc)

	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("scheduled drill after the lock released: %v", res.err)
		}
		if !res.drill.OK || res.drill.Domain != "containers" {
			t.Fatalf("a scheduled drill must complete + record, got %+v", res.drill)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("scheduled drill never completed after the lock released")
	}

	// A row is recorded, so the dashboard is not stuck on "never".
	if latest, found, fErr := svc.LatestDrill("containers", "local"); fErr != nil || !found {
		t.Fatalf("a scheduled drill must record a row: found=%v err=%v", found, fErr)
	} else if !latest.OK {
		t.Fatalf("scheduled drill row = %+v, want ok=true", latest)
	}
	if len(eng.checkDataRepos) != 1 {
		t.Fatalf("a scheduled drill must run exactly one CheckData, got %v", eng.checkDataRepos)
	}
}

// TestRunSubsetDrillScheduledLockWaitTimesOut checks the bounded wait: a
// scheduled drill (wait=true) whose domain lock stays held past drillLockWait
// gives up with errDomainBusy without running CheckData, and records a dated
// failed "skipped: repository busy" row so the dashboard shows why the check did
// not run. A test hook shrinks the timings to milliseconds.
func TestRunSubsetDrillScheduledLockWaitTimesOut(t *testing.T) {
	// Tiny deadline + poll so the wait times out in milliseconds, not hours.
	defer api.SetDrillLockTimingsForTest(40*time.Millisecond, 5*time.Millisecond)()

	eng := &fakeResticEngine{
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	svc, _, _ := restoreTestService(t, eng)
	ctx := context.Background()

	// Hold the "containers" domain lock with an in-flight (blocked) restore for the
	// whole wait window, so the scheduled drill can never acquire before the deadline.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	// wait=true, but the lock stays held past the (tiny) deadline → bounded skip.
	_, err := svc.RunRestoreDrill(ctx, "containers", "local", "subset", true)
	if err == nil || !strings.Contains(err.Error(), "is running on") {
		t.Fatalf("a scheduled drill that waits past the deadline must return busy, got %v", err)
	}
	if len(eng.checkDataRepos) != 0 {
		t.Fatalf("a timed-out scheduled drill must not run CheckData, got %v", eng.checkDataRepos)
	}
	// The busy-skip is recorded as a dated failed row, so the dashboard can show
	// why the scheduled check did not run.
	if latest, found, fErr := svc.LatestDrill("containers", "local"); fErr != nil {
		t.Fatalf("LatestDrill: %v", fErr)
	} else if !found {
		t.Fatal("a timed-out scheduled drill must record a dated busy-skip row")
	} else if latest.OK || !strings.Contains(latest.Detail, "skipped: repository busy") {
		t.Fatalf("busy-skip row = %+v, want ok=false + a 'skipped: repository busy' detail", latest)
	}

	close(eng.blockRestore)   // let the restore finish
	waitForBackupDone(t, svc) // terminal → temp-dir cleanup race-free
}

// TestRunSubsetDrillClearsStaleLockBeforeCheckData checks that the subset drill
// clears a stale restic lock (Unlock) before the read-data check (CheckData),
// like CheckDomain. Otherwise a lock left by an interrupted off-site op makes
// the drill fail with "repository is already locked".
func TestRunSubsetDrillClearsStaleLockBeforeCheckData(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}}
	svc := initRepoSvc(t, eng)

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "local", "subset", false); err != nil {
		t.Fatalf("RunRestoreDrill: %v", err)
	}
	unlockIdx, checkIdx := -1, -1
	for i, call := range eng.callLog {
		switch call {
		case "Unlock":
			if unlockIdx == -1 {
				unlockIdx = i
			}
		case "CheckData":
			if checkIdx == -1 {
				checkIdx = i
			}
		}
	}
	if unlockIdx == -1 {
		t.Fatalf("subset drill must clear a stale lock (Unlock) before CheckData; call log = %v", eng.callLog)
	}
	if checkIdx == -1 {
		t.Fatalf("subset drill must run CheckData; call log = %v", eng.callLog)
	}
	if unlockIdx > checkIdx {
		t.Fatalf("Unlock must precede CheckData, got call log %v", eng.callLog)
	}
	// The stale-unlock is a plain (non-remove-all) unlock on the resolved repo.
	if len(eng.unlockRemoveAll) == 0 || eng.unlockRemoveAll[0] {
		t.Fatalf("stale-unlock must be a plain unlock (removeAll=false), got %v", eng.unlockRemoveAll)
	}
}

// TestRunDRDrillClearsStaleLockBeforeRestore checks that the DR drill clears a
// stale restic lock (Unlock) before the sandbox restore (RestoreInclude), like
// CheckDomain.
func TestRunDRDrillClearsStaleLockBeforeRestore(t *testing.T) {
	eng := &fakeResticEngine{
		snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222", Time: "2026-07-01T00:00:00Z", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{
			{Path: "/appdata/plex/a.conf", Type: "file", Size: 100},
		},
	}
	svc, _ := drDrillService(t, eng, "containers", "rest:http://192.168.20.9:8000/containers", "plex")

	if _, err := svc.RunRestoreDrill(context.Background(), "containers", "offsite", "dr", false); err != nil {
		t.Fatalf("RunRestoreDrill dr: %v", err)
	}
	unlockIdx, restoreIdx := -1, -1
	for i, call := range eng.callLog {
		switch call {
		case "Unlock":
			if unlockIdx == -1 {
				unlockIdx = i
			}
		case "RestoreInclude":
			if restoreIdx == -1 {
				restoreIdx = i
			}
		}
	}
	if unlockIdx == -1 {
		t.Fatalf("dr drill must clear a stale lock (Unlock) before RestoreInclude; call log = %v", eng.callLog)
	}
	if restoreIdx == -1 {
		t.Fatalf("dr drill must run RestoreInclude; call log = %v", eng.callLog)
	}
	if unlockIdx > restoreIdx {
		t.Fatalf("Unlock must precede RestoreInclude, got call log %v", eng.callLog)
	}
}

// TestCheckDomainDoesNotForceUnlockOrRetryOnLock checks that a repo-lock error
// from `restic check` is returned as-is rather than force-unlocked
// (removeAll=true) and retried: force-removing a lock cannot fix a live holder
// and would strip protection off a running restic op. CheckDomain still clears
// a stale orphan with a plain unlock before its single check, and `restic check`
// carries --retry-lock for transient cross-process locks.
func TestCheckDomainDoesNotForceUnlockOrRetryOnLock(t *testing.T) {
	lockErr := fmt.Errorf("repository is already locked exclusively: %w", restic.ErrRepoLocked)
	eng := &fakeResticEngine{checkErr: lockErr}
	svc := initRepoSvc(t, eng)

	err := svc.CheckDomain(context.Background(), "containers", "")
	if !errors.Is(err, lockErr) {
		t.Fatalf("a lock error must surface unchanged (no more force-unlock+retry), got %v", err)
	}
	if len(eng.checked) != 1 {
		t.Fatalf("expected check to run exactly once (no retry), got %d: %v", len(eng.checked), eng.checked)
	}
	if len(eng.unlockedRepos) != 1 {
		t.Fatalf("expected exactly one routine stale-clear unlock before check, got %v", eng.unlockedRepos)
	}
	for _, all := range eng.unlockRemoveAll {
		if all {
			t.Fatalf("a lock error must not trigger a force unlock (removeAll=true), got %v", eng.unlockRemoveAll)
		}
	}
}

// TestCheckDomainDoesNotRetryNonLockError checks that a genuine check failure
// (repo corruption, not a lock) is returned as-is, without a force-unlock or a
// retry, just like a lock error.
func TestCheckDomainDoesNotRetryNonLockError(t *testing.T) {
	eng := &fakeResticEngine{checkErr: errors.New("pack 1234abcd is damaged, run rebuild-index")}
	svc := initRepoSvc(t, eng)

	if err := svc.CheckDomain(context.Background(), "containers", ""); err == nil {
		t.Fatal("CheckDomain must surface a real (non-lock) check failure, not swallow it")
	}
	if len(eng.checked) != 1 {
		t.Fatalf("a non-lock failure must NOT trigger a retry, got %d checks: %v", len(eng.checked), eng.checked)
	}
	for _, all := range eng.unlockRemoveAll {
		if all {
			t.Fatalf("a non-lock failure must not force-unlock, got %v", eng.unlockRemoveAll)
		}
	}
}

// TestCheckDomainEmitsMaintenanceProgressAndRunRecord checks that a manual
// verify publishes a begin/terminal "maintenance" progress pair keyed
// "verify:<domain>" and records a run of kind "verify" against the reserved
// domain-literal target id, so it shows up in the activity log and run history
// like a backup does.
func TestCheckDomainEmitsMaintenanceProgressAndRunRecord(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st := initRepoSvcWithStore(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if err := svc.CheckDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("CheckDomain: %v", err)
	}
	if len(eng.checked) != 1 {
		t.Fatalf("expected the check to still run, got %v", eng.checked)
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "verify:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=verify:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "verify:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 100 {
		t.Fatalf("terminal event = %+v, want Key=verify:containers Phase=maintenance Active=false Percent=100", term)
	}

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one recorded run, got %d: %+v", len(runs), runs)
	}
	if runs[0].Kind != "verify" || runs[0].TargetID != "containers" || runs[0].Status != "success" {
		t.Fatalf("run = %+v, want Kind=verify TargetID=containers Status=success", runs[0])
	}
}

// TestCheckDomainFailureRecordsFailedRunAndProgress pins the failure side of the
// same seam: a failing restic check still ends the progress bar (Active=false,
// Percent=0) and records a "failed" run carrying the (scrubbed) error.
func TestCheckDomainFailureRecordsFailedRunAndProgress(t *testing.T) {
	eng := &fakeResticEngine{checkErr: errors.New("pack 1234abcd is damaged, run rebuild-index")}
	svc, st := initRepoSvcWithStore(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if err := svc.CheckDomain(context.Background(), "containers", ""); err == nil {
		t.Fatal("expected CheckDomain to surface the engine's check error")
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "verify:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=verify:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "verify:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 0 {
		t.Fatalf("terminal event on failure = %+v, want Key=verify:containers Phase=maintenance Active=false Percent=0", term)
	}

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one recorded run, got %d: %+v", len(runs), runs)
	}
	if runs[0].Kind != "verify" || runs[0].TargetID != "containers" || runs[0].Status != "failed" {
		t.Fatalf("run = %+v, want Kind=verify TargetID=containers Status=failed", runs[0])
	}
	if !strings.Contains(runs[0].Error, "pack 1234abcd is damaged") {
		t.Fatalf("run.Error = %q, want it to contain the underlying check error", runs[0].Error)
	}
}

// TestPruneDomainCallsPrune checks that without a retention policy, Prune is a
// plain space-reclaim (restic prune) and forgets nothing.
func TestPruneDomainCallsPrune(t *testing.T) {
	eng := &fakeResticEngine{}
	svc := initRepoSvc(t, eng)
	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.manualPruned) != 1 {
		t.Fatalf("expected one prune, got %v", eng.manualPruned)
	}
	if len(eng.prunedRepos) != 0 {
		t.Fatalf("without a policy, Prune must not apply retention, got %v", eng.prunedRepos)
	}
}

// TestPruneDomainClearsStaleLockFirst checks that a manual prune clears a stale
// restic lock before pruning; otherwise a lock left by an interrupted backup or
// prune makes every manual Prune fail with "repository is already locked". The
// unlock is stale-only (removeAll=false), as for backups and DeleteSnapshot.
func TestPruneDomainClearsStaleLockFirst(t *testing.T) {
	eng := &fakeResticEngine{}
	svc := initRepoSvc(t, eng)
	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.unlockedRepos) != 1 {
		t.Fatalf("prune must clear a stale lock exactly once before pruning, got unlocks=%v", eng.unlockedRepos)
	}
	if eng.unlockRemoveAll[0] {
		t.Fatalf("stale-unlock must be removeAll=false (only stale locks), got removeAll=%v", eng.unlockRemoveAll)
	}
}

// TestPruneDomainAppliesRetentionWhenSet checks that with a retention policy
// configured, Prune applies it (forget --keep-* --prune) rather than only
// reclaiming space.
func TestPruneDomainAppliesRetentionWhenSet(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	s.RetentionKeepDaily = 14 // a policy is set
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.prunedRepos) != 1 {
		t.Fatalf("Prune with a policy must apply retention (ForgetPolicy), got prunedRepos=%v", eng.prunedRepos)
	}
	if len(eng.manualPruned) != 0 {
		t.Fatalf("Prune with a policy must NOT do a plain prune, got %v", eng.manualPruned)
	}
}

// TestPruneDomainPerSourceRetention checks that pruning the off-site repo uses
// the off-site policy and pruning the local repo the local one. Here only the
// off-site policy is set, so the off-site prune applies retention (ForgetPolicy)
// while the local prune is a plain space-reclaim.
func TestPruneDomainPerSourceRetention(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	s.ContainersOffsite = "backups/containers-offsite"
	// Local policy off, off-site policy set (archive: keep 30 daily).
	s.RetentionKeepLast, s.RetentionKeepDaily, s.RetentionKeepWeekly, s.RetentionKeepMonthly = 0, 0, 0, 0
	s.OffsiteRetentionKeepDaily = 30
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"backups/containers", "backups/containers-offsite"} {
		if err := os.MkdirAll(filepath.Join(dir, r), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, r, "config"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// Off-site prune → off-site policy is set → applies retention (ForgetPolicy).
	if _, err := svc.PruneDomain(context.Background(), "containers", "offsite"); err != nil {
		t.Fatalf("PruneDomain offsite: %v", err)
	}
	if len(eng.prunedRepos) != 1 || len(eng.manualPruned) != 0 {
		t.Fatalf("off-site prune must apply the off-site policy, got prunedRepos=%v manualPruned=%v", eng.prunedRepos, eng.manualPruned)
	}

	// Local prune → local policy is off → plain space-reclaim, not the off-site policy.
	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain local: %v", err)
	}
	if len(eng.prunedRepos) != 1 {
		t.Fatalf("local prune must NOT apply a policy when local retention is off, got prunedRepos=%v", eng.prunedRepos)
	}
	if len(eng.manualPruned) != 1 {
		t.Fatalf("local prune with no policy must plain-prune, got manualPruned=%v", eng.manualPruned)
	}
}

// TestPruneDomainEmitsMaintenanceProgressAndRunRecord checks that a manual
// prune publishes a begin/terminal "maintenance" progress pair keyed
// "prune:<domain>" and records a run of kind "prune" against the reserved
// domain-literal target id, so it shows up in the activity log and run history
// like a backup does.
func TestPruneDomainEmitsMaintenanceProgressAndRunRecord(t *testing.T) {
	eng := &fakeResticEngine{}
	svc, st := initRepoSvcWithStore(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.manualPruned) != 1 {
		t.Fatalf("expected the prune to still run, got %v", eng.manualPruned)
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "prune:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=prune:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "prune:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 100 {
		t.Fatalf("terminal event = %+v, want Key=prune:containers Phase=maintenance Active=false Percent=100", term)
	}

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one recorded run, got %d: %+v", len(runs), runs)
	}
	if runs[0].Kind != "prune" || runs[0].TargetID != "containers" || runs[0].Status != "success" {
		t.Fatalf("run = %+v, want Kind=prune TargetID=containers Status=success", runs[0])
	}
}

// TestPruneDomainFailureRecordsFailedRunAndProgress pins the failure side of the
// same seam: a failing restic prune still ends the progress bar (Active=false,
// Percent=0) and records a "failed" run carrying the (scrubbed) error, instead of
// leaving a phantom "running" row or a stuck progress bar.
func TestPruneDomainFailureRecordsFailedRunAndProgress(t *testing.T) {
	eng := &fakeResticEngine{pruneErr: errors.New("prune boom")}
	svc, st := initRepoSvcWithStore(t, eng)
	prog := progress.NewStore()
	svc.SetProgress(prog)
	ch, cancel := prog.Subscribe()
	defer cancel()

	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err == nil {
		t.Fatal("expected PruneDomain to surface the engine's prune error")
	}

	begin, term := drainTwoEvents(t, ch)
	if begin.Key != "prune:containers" || begin.Phase != "maintenance" || !begin.Active {
		t.Fatalf("begin event = %+v, want Key=prune:containers Phase=maintenance Active=true", begin)
	}
	if term.Key != "prune:containers" || term.Phase != "maintenance" || term.Active || term.Percent != 0 {
		t.Fatalf("terminal event on failure = %+v, want Key=prune:containers Phase=maintenance Active=false Percent=0", term)
	}

	runs, err := st.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one recorded run, got %d: %+v", len(runs), runs)
	}
	if runs[0].Kind != "prune" || runs[0].TargetID != "containers" || runs[0].Status != "failed" {
		t.Fatalf("run = %+v, want Kind=prune TargetID=containers Status=failed", runs[0])
	}
	if !strings.Contains(runs[0].Error, "prune boom") {
		t.Fatalf("run.Error = %q, want it to contain the underlying prune error", runs[0].Error)
	}
}

// notInstalledVirsh is a fakeVirsh whose DumpXML reports the libvirt "failed to
// get domain" error, as for a VM the host does not define.
type notInstalledVirsh struct{ fakeVirsh }

func (notInstalledVirsh) DumpXML(_ context.Context, _ string) (string, error) {
	return "", errors.New("virshcli: dumpxml: error: failed to get domain 'DietPi_template'")
}

// TestBackupVMSkipsWhenDomainNotInstalled checks that a scheduled VM whose
// domain was undefined on the host is skipped (backup.ErrVMNotInstalled), not
// failed, so the nightly vms job does not error on a leftover schedule entry.
func TestBackupVMSkipsWhenDomainNotInstalled(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.VMsPath = "backups/vms"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, notInstalledVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	_, err := svc.BackupVM(context.Background(), "DietPi_template")
	if !errors.Is(err, backup.ErrVMNotInstalled) {
		t.Fatalf("expected backup.ErrVMNotInstalled for a removed domain, got %v", err)
	}
}

// TestDiscoverVMsRebuildsTargetFromStorage pins VM disaster recovery: after a
// DB loss (no VM target), DiscoverVMs reads the snapshot tags + the mirrored
// encrypted definition and re-creates the target so the deleted VM is restorable.
func TestDiscoverVMsRebuildsTargetFromStorage(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.VMsPath = "backups/vms"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	// Mark the vms repo initialised.
	repo := filepath.Join(dir, "backups", "vms")
	if err := os.MkdirAll(repo, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Mirror an encrypted definition for a VM with no DB target.
	defsDir := filepath.Join(dir, "backups", "bombvault-vm-defs")
	if err := os.MkdirAll(defsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	enc, err := secret.Encrypt(cfg.AppKey, []byte(`{"Method":"live","DomainXML":"<domain/>"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(defsDir, "Tailscale.def"), enc, 0o600); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"vm:Tailscale", "p2"}}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// dryRun=true first: the readability probe reports the count but must not
	// recreate the VM target.
	if probe, pErr := svc.DiscoverVMs(context.Background(), true); pErr != nil {
		t.Fatalf("DiscoverVMs probe: %v", pErr)
	} else if probe.Found != 1 {
		t.Fatalf("probe discovered = %d, want 1", probe.Found)
	}
	if _, err := st.GetVMTargetByName("Tailscale"); err == nil {
		t.Fatalf("probe (dryRun) must NOT create the Tailscale VM target, but it exists")
	}

	res, err := svc.DiscoverVMs(context.Background(), false)
	n := res.Found
	if err != nil {
		t.Fatalf("DiscoverVMs: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 VM discovered, got %d", n)
	}
	tg, err := st.GetVMTargetByName("Tailscale")
	if err != nil {
		t.Fatalf("target not recreated: %v", err)
	}
	if tg.Method != "live" {
		t.Fatalf("method = %q, want live", tg.Method)
	}
}

func TestDeleteSnapshotForgetsByID(t *testing.T) {
	eng := &fakeResticEngine{}
	svc := initRepoSvc(t, eng)
	if err := svc.DeleteSnapshot(context.Background(), "containers", "deadbeef12345678", ""); err != nil {
		t.Fatalf("DeleteSnapshot: %v", err)
	}
	if len(eng.forgotten) != 1 || eng.forgotten[0] != "deadbeef12345678" {
		t.Fatalf("expected forget of the one id, got %v", eng.forgotten)
	}
}

func TestDeleteSnapshotRejectsBadID(t *testing.T) {
	eng := &fakeResticEngine{}
	svc := initRepoSvc(t, eng)
	if err := svc.DeleteSnapshot(context.Background(), "containers", "not-hex!", ""); err == nil {
		t.Fatal("expected an invalid-snapshot-id error")
	}
	if len(eng.forgotten) != 0 {
		t.Fatalf("must not forget on an invalid id: %v", eng.forgotten)
	}
}

// TestSnapshotsSelfHealsStaleLock: a stale-lock error on listing is recovered by
// a stale-unlock + retry, so "Failed to load backups" heals itself.
func TestSnapshotsSelfHealsStaleLock(t *testing.T) {
	eng := &fakeResticEngine{
		snapshotsErr: fmt.Errorf("unable to create lock in backend: repository is already locked by PID 877: %w", restic.ErrRepoLocked),
		snaps:        []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:plex", "p1"}}},
	}
	svc := initRepoSvc(t, eng)
	got, err := svc.Snapshots(context.Background(), "plex", "")
	if err != nil {
		t.Fatalf("Snapshots should self-heal a stale lock, got %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 snapshot after retry, got %d", len(got))
	}
	if len(eng.unlockedRepos) != 1 || eng.unlockRemoveAll[0] {
		t.Fatalf("expected one STALE unlock (removeAll=false), got repos=%v removeAll=%v", eng.unlockedRepos, eng.unlockRemoveAll)
	}
	if eng.snapshotsCalls != 2 {
		t.Fatalf("expected snapshots to be retried once (2 calls), got %d", eng.snapshotsCalls)
	}
}

// TestListSnapshotFilesSelfHealsStaleLock checks that ListSnapshotFiles (the
// container "Select files" listing) heals a stale-lock conflict with a
// stale-unlock and retry, like listSnapshots does for the backups list, instead
// of surfacing a bare "Failed to load files".
func TestListSnapshotFilesSelfHealsStaleLock(t *testing.T) {
	eng := &fakeResticEngine{
		snaps:     []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:plex"}}},
		lsEntries: []restic.FileEntry{{Path: "/data/a.txt", Type: "file"}},
		lsErr:     fmt.Errorf("unable to create lock in backend: repository is already locked by PID 877: %w", restic.ErrRepoLocked),
	}
	svc := initRepoSvc(t, eng)

	files, err := svc.ListSnapshotFiles(context.Background(), "plex", "aaaa1111", "")
	if err != nil {
		t.Fatalf("ListSnapshotFiles should self-heal a stale lock, got %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file after retry, got %d", len(files))
	}
	if len(eng.unlockedRepos) != 1 || eng.unlockRemoveAll[0] {
		t.Fatalf("expected one STALE unlock (removeAll=false), got repos=%v removeAll=%v", eng.unlockedRepos, eng.unlockRemoveAll)
	}
	if eng.lsCalls != 2 {
		t.Fatalf("expected ls to be retried once (2 calls), got %d", eng.lsCalls)
	}
}

// TestListSnapshotFilesFileSetSelfHealsStaleLock is the file-set counterpart
// of TestListSnapshotFilesSelfHealsStaleLock: the selective-restore file
// listing for a file set must heal the same stale-lock conflict.
func TestListSnapshotFilesFileSetSelfHealsStaleLock(t *testing.T) {
	eng := &fakeResticEngine{
		lsEntries: []restic.FileEntry{{Path: "/data/docs/a.txt", Type: "file"}},
		lsErr:     fmt.Errorf("unable to create lock in backend: repository is already locked by PID 877: %w", restic.ErrRepoLocked),
	}
	svc, _, setID, _ := fileSetFilesRestoreService(t, eng)

	files, _, err := svc.ListSnapshotFilesFileSet(context.Background(), setID, "aaaa1111", "local")
	if err != nil {
		t.Fatalf("ListSnapshotFilesFileSet should self-heal a stale lock, got %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file after retry, got %d", len(files))
	}
	if len(eng.unlockedRepos) != 1 || eng.unlockRemoveAll[0] {
		t.Fatalf("expected one STALE unlock (removeAll=false), got repos=%v removeAll=%v", eng.unlockedRepos, eng.unlockRemoveAll)
	}
	if eng.lsCalls != 2 {
		t.Fatalf("expected ls to be retried once (2 calls), got %d", eng.lsCalls)
	}
}

// TestCollectStatsNoRepoIsNoop checks that CollectStats records nothing and
// returns nil when the local repo has not been created yet, so the post-backup
// hook cannot turn a good backup into a failure on a fresh setup.
func TestCollectStatsNoRepoIsNoop(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers" // never initialised (no config marker)
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.CollectStats(context.Background(), "containers", "local"); err != nil {
		t.Fatalf("CollectStats on a missing repo must be a no-op, got %v", err)
	}
	if len(eng.statsCalls) != 0 {
		t.Fatalf("Stats must not be called for a missing repo, got %v", eng.statsCalls)
	}
	if got, err := svc.RepoStats("containers", "local", 0); err != nil || len(got) != 0 {
		t.Fatalf("no sample should be recorded, got %v err=%v", got, err)
	}
}

// TestCollectStatsEmptyRepoIsNoop pins that an initialised but empty
// (zero-snapshot) repo records nothing; Stats never runs over an empty repo.
func TestCollectStatsEmptyRepoIsNoop(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{} // no snapshots
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.CollectStats(context.Background(), "containers", "local"); err != nil {
		t.Fatalf("CollectStats on an empty repo must be a no-op, got %v", err)
	}
	if len(eng.statsCalls) != 0 {
		t.Fatalf("Stats must not run on a zero-snapshot repo, got %v", eng.statsCalls)
	}
}

// TestCollectStatsRecordsSample pins the happy path: a repo with snapshots is
// sampled with both restic modes and one row is recorded.
func TestCollectStatsRecordsSample(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111"}, {ID: "bbbb2222"}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.CollectStats(context.Background(), "containers", "local"); err != nil {
		t.Fatalf("CollectStats: %v", err)
	}
	if !contains(eng.statsCalls, "raw-data") || !contains(eng.statsCalls, "restore-size") {
		t.Fatalf("both restic stats modes must be sampled, got %v", eng.statsCalls)
	}
	got, err := svc.RepoStats("containers", "local", 0)
	if err != nil {
		t.Fatalf("RepoStats: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one recorded sample, got %d", len(got))
	}
	if got[0].RawSize != 1000 || got[0].RestoreSize != 5000 || got[0].Snapshots != 2 {
		t.Fatalf("sample = %+v, want rawSize=1000 restoreSize=5000 snapshots=2", got[0])
	}
}

func collectStatsRepo(t *testing.T, eng *fakeResticEngine) *api.Service {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	return svc
}

func TestCollectStatsSumsTheSnapshotSummariesInsteadOfWalkingTheRepo(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Summary: &restic.SnapshotSummary{TotalBytesProcessed: 3000}},
		{ID: "bbbb2222", Summary: &restic.SnapshotSummary{TotalBytesProcessed: 4000}},
	}}
	svc := collectStatsRepo(t, eng)

	if err := svc.CollectStats(context.Background(), "containers", "local"); err != nil {
		t.Fatalf("CollectStats: %v", err)
	}
	if contains(eng.statsCalls, "restore-size") {
		t.Fatalf("every snapshot carries a summary, yet the repo was walked: %v", eng.statsCalls)
	}
	got, err := svc.RepoStats("containers", "local", 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("RepoStats = %v, %v; want one sample", got, err)
	}
	if got[0].RestoreSize != 7000 || got[0].RawSize != 1000 {
		t.Fatalf("sample = %+v, want restoreSize=7000 rawSize=1000", got[0])
	}
}

func TestCollectStatsWalksTheRepoWhenASnapshotPredatesSummaries(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111"},
		{ID: "bbbb2222", Summary: &restic.SnapshotSummary{TotalBytesProcessed: 4000}},
	}}
	svc := collectStatsRepo(t, eng)

	if err := svc.CollectStats(context.Background(), "containers", "local"); err != nil {
		t.Fatalf("CollectStats: %v", err)
	}
	got, err := svc.RepoStats("containers", "local", 0)
	if err != nil || len(got) != 1 {
		t.Fatalf("RepoStats = %v, %v; want one sample", got, err)
	}
	if !contains(eng.statsCalls, "restore-size") || got[0].RestoreSize != 5000 {
		t.Fatalf("calls %v, sample %+v: want the restore-size walk and its 5000", eng.statsCalls, got[0])
	}
}

func TestRecoveryKit(t *testing.T) {
	t.Run("encryption on: contains key, password line and restore steps", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("a", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.EncryptionEnabled = true
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		if !strings.Contains(kit, appKey) {
			t.Error("kit must contain the APP_KEY when encryption is on")
		}
		// The derived restic repo password must appear, using the derivation the
		// engine uses (restickey.Derive).
		if !strings.Contains(kit, restickey.Derive(appKey)) {
			t.Error("kit must contain the APP_KEY-derived restic password")
		}
		if !strings.Contains(kit, "RESTIC_PASSWORD") {
			t.Error("kit must show the RESTIC_PASSWORD export line")
		}
		if !strings.Contains(kit, "restic restore") {
			t.Error("kit must contain the manual `restic restore` step")
		}
		if !strings.Contains(kit, "ENABLED") {
			t.Error("kit must state encryption is ENABLED")
		}
	})

	t.Run("encryption off: contains the no-password note and the key definitions are sealed with", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("b", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		// Default settings have encryption off (the migration flips the default, but
		// the test store starts from the schema default which is on); set it off.
		s := mustSettings(t, st)
		s.EncryptionEnabled = false
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		if !strings.Contains(kit, "insecure-no-password") {
			t.Error("kit must explain the no-password (--insecure-no-password) mode when encryption is off")
		}
		if !strings.Contains(kit, appKey) {
			t.Error("the kit lacks the APP_KEY that container and VM definitions are sealed with")
		}
		if strings.Contains(kit, restickey.Derive(appKey)) {
			t.Error("the kit names a restic password although the repositories have none")
		}
		if !strings.Contains(kit, "restic restore") {
			t.Error("kit must still contain the manual `restic restore` step")
		}
	})

	t.Run("config domain: kit lists the settings-backup repo location", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("f", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.ConfigEnabled = true
		s.ConfigPath = "backups/config" // resolved under HostMountRoot into the kit
		s.ConfigOffsite = "rest:https://user@host:8000/bombvault-config"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		if !strings.Contains(kit, "config domain") {
			t.Error("kit must contain the BombVault settings-backup (config domain) section")
		}
		// The resolved local config-repo path is the one bootstrap seed a rebuilt box
		// needs, so a fresh install can find where its own settings live.
		if !strings.Contains(kit, "backups/config") {
			t.Error("kit must list the resolved config repo (local) path")
		}
		if !strings.Contains(kit, s.ConfigOffsite) {
			t.Error("kit must list the config off-site location when one is set")
		}
	})

	t.Run("database dumps: the kit says where a dump is and how to feed it back", func(t *testing.T) {
		dir := t.TempDir()
		cfg := config.Config{AppKey: strings.Repeat("c", 64), DataDir: dir, HostMountRoot: dir}
		svc := api.NewService(cfg, newMemStore(t), &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		for _, want := range []string{
			"Database dumps without BombVault",
			"--tag dbdump:<container>",
			"/dbdump/<container>.sql",
			"docker exec -i <container>",
			"--one-database",
		} {
			if !strings.Contains(kit, want) {
				t.Errorf("the kit does not mention %q, so a dump cannot be read back with restic alone", want)
			}
		}
	})

	// After data loss the newest snapshot is often the emptied or encrypted
	// one, and the kit is read when BombVault's own warnings are out of reach.
	t.Run("the manual restore warns against the newest snapshot after data loss", func(t *testing.T) {
		dir := t.TempDir()
		cfg := config.Config{AppKey: strings.Repeat("c", 64), DataDir: dir, HostMountRoot: dir}
		svc := api.NewService(cfg, newMemStore(t), &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		manual := kit[strings.Index(kit, "## Manual restore without BombVault"):]
		manual = manual[:strings.Index(manual, "Notes:")]
		for _, want := range []string{"far smaller than the ones before it", "encrypted", "Anomalies page"} {
			if !strings.Contains(manual, want) {
				t.Errorf("the manual restore steps do not mention %q", want)
			}
		}
	})
}

func TestRecoveryKitCredentials(t *testing.T) {
	// rcloneConf is a small but complete rclone remote definition. It holds the
	// remote's own secrets, so the kit must reproduce it verbatim.
	const rcloneConf = "[offsite]\ntype = s3\nprovider = Wasabi\naccess_key_id = RCLONEKEY123\nsecret_access_key = RCLONESECRET456\n"

	t.Run("with cloud creds + rclone config: kit contains the secrets and env-var names", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("c", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.EncryptionEnabled = true
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		creds := api.CloudCreds{
			S3KeyID:      "AKIAEXAMPLEKEYID",
			S3Secret:     "s3-secret-value-xyz",
			S3Region:     "eu-central-1",
			RESTUser:     "restuser",
			RESTPassword: "rest-pass-word",
		}
		if err := svc.SetCloudCreds(creds); err != nil {
			t.Fatalf("SetCloudCreds: %v", err)
		}
		if err := svc.SetRcloneConf(rcloneConf); err != nil {
			t.Fatalf("SetRcloneConf: %v", err)
		}

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}

		if !strings.Contains(kit, "## Repository credentials") {
			t.Error("kit must contain the Repository credentials section")
		}
		// Each set field must appear as a restic `ENV_VAR=value` line, which proves
		// both the stored value and the env-var name restic expects. The `=` form is
		// unique to the credentials section (the generic restore notes reference the
		// bare names in prose).
		for _, want := range []string{
			"RESTIC_REST_USERNAME=" + creds.RESTUser,
			"RESTIC_REST_PASSWORD=" + creds.RESTPassword,
			"AWS_ACCESS_KEY_ID=" + creds.S3KeyID,
			"AWS_SECRET_ACCESS_KEY=" + creds.S3Secret,
			"AWS_DEFAULT_REGION=" + creds.S3Region,
		} {
			if !strings.Contains(kit, want) {
				t.Errorf("kit must contain the credential line %q", want)
			}
		}
		// The rclone config (which holds the remote's own secrets) must be verbatim.
		if !strings.Contains(kit, rcloneConf) {
			t.Error("kit must include the rclone config verbatim")
		}
		if !strings.Contains(kit, "RCLONESECRET456") {
			t.Error("kit must include the rclone remote's secret")
		}
	})

	t.Run("only S3 set: kit omits the unset rest-server env-var names", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("d", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		if err := svc.SetCloudCreds(api.CloudCreds{S3KeyID: "ONLYKEY", S3Secret: "onlysecret"}); err != nil {
			t.Fatalf("SetCloudCreds: %v", err)
		}

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		if !strings.Contains(kit, "AWS_ACCESS_KEY_ID=ONLYKEY") {
			t.Error("kit must show the S3 key that IS set")
		}
		// S3Region and the rest-server were not set, so their credential lines must
		// be absent (assert on the `NAME=` form; the bare names appear in the
		// generic notes).
		if strings.Contains(kit, "AWS_DEFAULT_REGION=") {
			t.Error("kit must NOT show an AWS_DEFAULT_REGION line when no region is set")
		}
		if strings.Contains(kit, "RESTIC_REST_USERNAME=") || strings.Contains(kit, "RESTIC_REST_PASSWORD=") {
			t.Error("kit must NOT show rest-server credential lines when no rest creds are set")
		}
	})

	t.Run("no cloud creds: credentials section says none", func(t *testing.T) {
		dir := t.TempDir()
		appKey := strings.Repeat("e", 64)
		cfg := config.Config{AppKey: appKey, DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
		t.Cleanup(svc.WaitForSamples)

		kit, err := svc.RecoveryKit()
		if err != nil {
			t.Fatalf("RecoveryKit: %v", err)
		}
		if !strings.Contains(kit, "No off-site/cloud credentials are stored") {
			t.Error("kit must state that no off-site/cloud credentials are stored")
		}
		// No stray credential lines when nothing is configured (assert on the `NAME=`
		// form; the bare names still appear in the generic restore notes).
		if strings.Contains(kit, "AWS_ACCESS_KEY_ID=") || strings.Contains(kit, "RESTIC_REST_USERNAME=") {
			t.Error("kit must not print credential lines when nothing is stored")
		}
	})
}

// TestBackupConfigEndToEnd drives a full config self-backup against a temp local
// repo with the fake restic engine: BackupConfig stages a VACUUM-INTO snapshot of
// the live DB, hands restic the STAGED snapshot dir (never the live /config),
// records a successful run against the reserved config target id, and always
// removes the staging dir afterwards. The store is opened on-disk because VACUUM
// INTO is only meaningful from a real file source.
func TestBackupConfigEndToEnd(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}

	db, err := store.Open(filepath.Join(dir, "bombvault.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() }) // close before TempDir cleanup (Windows file lock)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st := store.New(db)

	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ConfigEnabled = true
	s.ConfigPath = "backups/config" // resolved under HostMountRoot to a real local repo
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	sum, err := svc.BackupConfig(context.Background())
	if err != nil {
		t.Fatalf("BackupConfig: %v", err)
	}
	if sum.SnapshotID == "" {
		t.Fatal("no snapshot id recorded")
	}

	// restic must have been handed the staged snapshot dir, not the live /config.
	staging := filepath.Join(dir, ".snapshot")
	if len(eng.lastPaths) != 1 || eng.lastPaths[0] != staging {
		t.Fatalf("restic backed up %v, want [%s]", eng.lastPaths, staging)
	}

	// The staging dir is always removed after the backup.
	if _, statErr := os.Stat(staging); !os.IsNotExist(statErr) {
		t.Fatalf("staging dir not cleaned up: %v", statErr)
	}

	// A successful config run was recorded against the reserved config target id.
	if ts, lErr := st.LastSuccessfulConfigBackup(); lErr != nil {
		t.Fatalf("LastSuccessfulConfigBackup: %v", lErr)
	} else if ts.IsZero() {
		t.Fatal("no successful config run recorded")
	}
}

// skipStagingOnWindows skips a test that stages a settings database: the staging
// path nests the absolute data folder, which Windows refuses.
func skipStagingOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("BombVault ships for Linux, and staging its own database does not work on Windows")
	}
}

// TestRestoreConfigStagesAndWritesMarker checks that RestoreConfig stages a
// config restore rather than overwriting the live DB: it restic-restores the
// config snapshot subtree (<DataDir>/.snapshot) into the staging root and writes
// the boot-swap marker. The live DB is swapped on the next boot by
// selfrestore.ApplyPending.
func TestRestoreConfigStagesAndWritesMarker(t *testing.T) {
	skipStagingOnWindows(t)
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: filepath.ToSlash(dir)}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ConfigEnabled = true
	s.ConfigPath = "backups/config"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, stageFrom: st}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.RestoreConfig(context.Background(), "", "local"); err != nil {
		t.Fatalf("RestoreConfig: %v", err)
	}

	// The boot-swap marker must be written so the next restart applies the restore.
	if _, err := os.Stat(selfrestore.MarkerPath(dir)); err != nil {
		t.Fatalf("restore marker not written: %v", err)
	}
	// RestoreInclude must be called with the config snapshot source (<DataDir>/.snapshot)
	// as the include path and the staging root as the target, the pairing the boot
	// swap relies on to find the restored subtree.
	wantInclude := filepath.Join(dir, ".snapshot")
	wantTarget := selfrestore.StagingRoot(dir)
	found := false
	for _, r := range eng.restored {
		if strings.HasSuffix(r, ":"+wantInclude+"->"+wantTarget) {
			found = true
		}
	}
	if !found {
		t.Fatalf("RestoreInclude not called with %q -> %q; recorded=%v", wantInclude, wantTarget, eng.restored)
	}
	// The live DB must be left untouched by the staging step.
	if _, err := os.Stat(filepath.Join(dir, "bombvault.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("live DB should not be created/touched by staging; stat err=%v", err)
	}
}

// TestStartRestoreConfigSurvivesCancelledContext checks that the restic restore
// behind StartRestoreConfig runs under a context detached from the caller's. A
// closed browser tab or a proxy idle timeout would otherwise kill restic
// mid-write of the staged config restore, which the next boot swap applies
// without a re-check. StartRestoreConfig still returns the outcome
// synchronously, because Recovery.tsx needs it to decide whether to wait for
// the self-restart.
func TestStartRestoreConfigSurvivesCancelledContext(t *testing.T) {
	skipStagingOnWindows(t)
	t.Setenv("BOMBVAULT_SELF_CONTAINER", "") // force docker.Self resolution, not an ambient override
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: filepath.ToSlash(dir)}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ConfigEnabled = true
	s.ConfigPath = "backups/config"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111bbbb2222"}}, stageFrom: st}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // simulate the request already gone (tab closed / proxy timed out) before the restore even starts

	started, _, err := svc.StartRestoreConfig(ctx, "", "local")
	if err != nil {
		t.Fatalf("a cancelled request ctx must not abort the config restore, got %v", err)
	}
	if !started {
		t.Fatal("expected started=true despite the cancelled ctx")
	}
	if len(eng.restored) == 0 {
		t.Fatal("expected RestoreInclude to have been called")
	}
	if len(eng.restoreCtxErrs) == 0 || eng.restoreCtxErrs[0] != nil {
		t.Fatalf("restore ctx must be detached (not cancelled), got %v", eng.restoreCtxErrs)
	}
	// The boot-swap marker proves the restore ran to completion rather than
	// being silently aborted.
	if _, statErr := os.Stat(selfrestore.MarkerPath(dir)); statErr != nil {
		t.Fatalf("restore marker not written despite the detached ctx: %v", statErr)
	}
}

func mustSettings(t *testing.T, st *store.Repo) store.Settings {
	t.Helper()
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

// TestSnapshotsFollowAlias: after a takeover the entry's history is the union
// of both names, without any snapshot being rewritten. The old name's snapshot
// predates the link (AddAlias stamps the current time), so the alias claims it.
func TestSnapshotsFollowAlias(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-movies", tg.ID); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Tags: []string{"container:radarr", "p1"}},
		{ID: "cccc3333", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:sonarr", "p1"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	snaps, err := svc.Snapshots(context.Background(), "radarr", "")
	if err != nil {
		t.Fatalf("Snapshots: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("both names belong to this entry, got %d: %+v", len(snaps), snaps)
	}
	for _, sn := range snaps {
		if sn.ID == "cccc3333" {
			t.Fatal("another container's snapshot must never be included")
		}
	}
}

// TestLatestContainerBackupTimesFoldsAlias: snapshots keep the old
// container:<name> tag after a rename, so the last-backup map folds the old
// name onto the current one: one dashboard row with one date, not an extra
// orphan row under the old name.
func TestLatestContainerBackupTimesFoldsAlias(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-movies", tg.ID); err != nil {
		t.Fatal(err)
	}
	// The alias's snapshot is the newer one, so a fold that merely dropped the
	// old name would report radarr's older date.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Time: "2024-06-01T00:00:00Z", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr", "p1"}},
		{ID: "cccc3333", Time: "2024-03-01T00:00:00Z", Tags: []string{"container:sonarr", "p1"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	times, _, err := svc.LatestContainerBackupTimes(context.Background())
	if err != nil {
		t.Fatalf("LatestContainerBackupTimes: %v", err)
	}
	if _, ok := times["radarr-movies"]; ok {
		t.Fatalf("old name must not keep its own row, got %+v", times)
	}
	want, err := time.Parse(time.RFC3339Nano, "2024-06-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if got := times["radarr"].Newest(); got != want.Unix() {
		t.Fatalf("radarr should fold in the alias's newer snapshot, want %d got %d (%+v)", want.Unix(), got, times)
	}
	if _, ok := times["sonarr"]; !ok {
		t.Fatalf("unrelated container must be unaffected, got %+v", times)
	}
}

// TestLatestContainerBackupTimesDoesNotStealReusedAliasName: entry A was
// renamed from "radarr" to "radarr-old", and a different container B took the
// name "radarr" up again. Under that name, a snapshot from the link on is
// B's and one from before it is A's, whichever of them is newer.
func TestLatestContainerBackupTimesDoesNotStealReusedAliasName(t *testing.T) {
	latest := func(t *testing.T, snaps []restic.Snapshot) map[string]api.ContainerSnapshotTimes {
		t.Helper()
		dir := t.TempDir()
		cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
		st := newMemStore(t)
		s := mustSettings(t, st)
		s.ContainersPath = "backups/containers"
		if err := st.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		establishLocalRepo(t, dir, s.ContainersPath)
		a, err := st.UpsertTarget(store.Target{ContainerName: "radarr-old"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.AddAliasAt("container", "radarr", a.ID, unixOf(t, linkTime)); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
			t.Fatal(err)
		}
		svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{snaps: snaps})
		t.Cleanup(svc.WaitForSamples)
		times, _, err := svc.LatestContainerBackupTimes(context.Background())
		if err != nil {
			t.Fatalf("LatestContainerBackupTimes: %v", err)
		}
		return times
	}
	own := restic.Snapshot{ID: "aaaa1111", Time: "2024-02-01T00:00:00Z", Tags: []string{"container:radarr-old", "p1"}}
	pre := restic.Snapshot{ID: "bbbb2222", Time: "2024-04-01T00:00:00Z", Tags: []string{"container:radarr", "p1"}}
	post := restic.Snapshot{ID: "cccc3333", Time: "2024-08-01T00:00:00Z", Tags: []string{"container:radarr", "p1"}}

	t.Run("a snapshot after the link counts for B", func(t *testing.T) {
		times := latest(t, []restic.Snapshot{own, post})
		if got, want := times["radarr"].Newest(), unixOf(t, post.Time); got != want {
			t.Fatalf("radarr = %d, want B's own %d (%+v)", got, want, times)
		}
		if got, want := times["radarr-old"].Newest(), unixOf(t, own.Time); got != want {
			t.Fatalf("radarr-old = %d, want A's own %d (%+v)", got, want, times)
		}
	})
	t.Run("a snapshot before the link counts for A", func(t *testing.T) {
		times := latest(t, []restic.Snapshot{own, pre})
		if got := times["radarr"].Newest(); got > 0 {
			t.Fatalf("radarr = %d, want no date: its only snapshot is A's (%+v)", got, times)
		}
		if got, want := times["radarr-old"].Newest(), unixOf(t, pre.Time); got != want {
			t.Fatalf("radarr-old = %d, want its pre-link %d (%+v)", got, want, times)
		}
	})
}

// TestPruneDomainFoldsRenamedContainerAliasIntoOneRetentionGroup: retention
// finds identities in the tags the snapshots carry, so a renamed container's
// old and new tags would get separate forget passes, and the old tag, which
// never gets another snapshot, would keep its last N forever. The alias folds
// both into one group while an unrelated container keeps its own.
func TestPruneDomainFoldsRenamedContainerAliasIntoOneRetentionGroup(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	s.RetentionKeepLast = 3 // a policy is set
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr", tg.ID); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr-movies", "p1"}},
		{ID: "bbbb2222", Time: "2024-01-01T00:00:00Z", Tags: []string{"container:radarr", "p1"}}, // the entry's old name, from before the link
		{ID: "cccc3333", Tags: []string{"container:sonarr", "p1"}},                               // unrelated entry, must stay its own group
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.forgetTags) != 2 {
		t.Fatalf("expected 2 forget groups (renamed entry folded together + sonarr separate), got %d: %v", len(eng.forgetTags), eng.forgetTags)
	}
	var foldedGroup []string
	for _, g := range eng.forgetTags {
		if strings.Contains(g, "radarr") {
			foldedGroup = strings.Split(g, ",")
		}
	}
	if !contains(foldedGroup, "container:radarr-movies") || !contains(foldedGroup, "container:radarr") {
		t.Fatalf("the renamed entry's old and new tags must be one forget group, got %v (all groups: %v)", foldedGroup, eng.forgetTags)
	}
}

// TestPruneDomainDoesNotFoldAReusedAliasNameIntoTheOldEntry: a freed alias name
// is not reserved, so after entry A is renamed from "radarr" to "radarr-old", a
// different container B can take "radarr" again. B's snapshots stay out of A's
// retention group.
func TestPruneDomainDoesNotFoldAReusedAliasNameIntoTheOldEntry(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	s.RetentionKeepLast = 3
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Entry A: currently "radarr-old", with "radarr" recorded as its retired name.
	a, err := st.UpsertTarget(store.Target{ContainerName: "radarr-old"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr", a.ID); err != nil {
		t.Fatal(err)
	}
	// Entry B took the freed name; UpsertTarget never consults target_aliases.
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr-old", "p1"}}, // A's own
		{ID: "bbbb2222", Tags: []string{"container:radarr", "p1"}},     // B's own (live, reused name)
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.PruneDomain(context.Background(), "containers", ""); err != nil {
		t.Fatalf("PruneDomain: %v", err)
	}
	if len(eng.forgetTags) != 2 {
		t.Fatalf("expected 2 separate forget groups (A and B), got %d: %v", len(eng.forgetTags), eng.forgetTags)
	}
	for _, g := range eng.forgetTags {
		tags := strings.Split(g, ",")
		if len(tags) != 1 {
			t.Fatalf("B's live tag must never be folded into A's retired-name group, got group %v (all groups: %v)", tags, eng.forgetTags)
		}
	}
}

// TestServiceBackupTagsIncludeAliasFormerNames: Service.Backup looks up the
// target's aliases and passes them on as formerly: tags. The container needs
// an appdata mount, since a definition-only backup never calls restic.
func TestServiceBackupTagsIncludeAliasFormerNames(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	tg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddAlias("container", "radarr-movies", tg.ID); err != nil {
		t.Fatal(err)
	}

	appdata := root + "/appdata/radarr"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:    "/radarr",
		Image:   "radarr:latest",
		Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: appdata, Destination: "/config"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.Backup(context.Background(), "radarr"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	want := []string{"container:radarr", "p1", "formerly:radarr-movies", "bv:image:radarr:latest"}
	if len(eng.lastTags) != len(want) {
		t.Fatalf("tags = %v, want %v", eng.lastTags, want)
	}
	for i, tag := range want {
		if eng.lastTags[i] != tag {
			t.Fatalf("tags = %v, want %v", eng.lastTags, want)
		}
	}
}

// TestServiceBackupTagsUnchangedWithoutAlias: an entry that was never renamed
// reaches restic with only its usual tags.
func TestServiceBackupTagsUnchangedWithoutAlias(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	appdata := root + "/appdata/plex"
	if err := os.MkdirAll(appdata, 0o750); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{inspect: model.Inspect{
		Name:    "/plex",
		Image:   "plex:latest",
		Running: true,
		Mounts: []model.Mount{
			{Type: "bind", Source: appdata, Destination: "/config"},
		},
	}}
	eng := &fakeResticEngine{}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if _, err := svc.Backup(context.Background(), "plex"); err != nil {
		t.Fatalf("backup: %v", err)
	}
	want := []string{"container:plex", "p1", "bv:image:plex:latest"}
	if !slices.Equal(eng.lastTags, want) {
		t.Fatalf("tags = %v, want %v", eng.lastTags, want)
	}
}

// TestTakeOverContainer: the old entry takes the new name and keeps its
// settings and history, and the old name lives on as an alias.
func TestTakeOverContainer(t *testing.T) {
	dir := t.TempDir()
	// The new-name backups check fails closed when the repo cannot be
	// resolved, so HostMountRoot must be usable even though the repo is never
	// established.
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", AppdataPaths: []string{"/host/user/user/appdata/radarr"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetInclude("radarr-movies", true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil { // the new name's empty row
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr", ID: "abc"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}
	got, err := st.GetTargetByContainer("radarr")
	if err != nil || got.ID != old.ID || !got.IncludeInSchedule {
		t.Fatalf("entry after takeover = %+v, %v", got, err)
	}
	names, _ := st.AliasNames("container", old.ID)
	if len(names) != 1 || names[0] != "radarr-movies" {
		t.Fatalf("alias = %v", names)
	}
}

// TestTakeOverContainerRefusesConfiguredEmptyRow: a row at the new name without
// backups but with a schedule flag and excludes holds an operator's settings,
// so the takeover refuses rather than delete it.
func TestTakeOverContainerRefusesConfiguredEmptyRow(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	newTg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	// Configured before its first backup, so there is no container:radarr snapshot.
	if err := st.SetInclude("radarr", true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetExcludes("radarr", []string{"*.log"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	err = svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr")
	if err == nil {
		t.Fatal("a configured (even if never backed-up) row at newName must not be silently deleted")
	}
	if !strings.Contains(err.Error(), "radarr") {
		t.Fatalf("the refusal must name the entry, got: %v", err)
	}
	gotOld, err := st.GetTargetByContainer("radarr-movies")
	if err != nil || gotOld.ID != old.ID {
		t.Fatalf("old entry must be untouched: %+v, %v", gotOld, err)
	}
	gotNew, err := st.GetTargetByContainer("radarr")
	if err != nil || gotNew.ID != newTg.ID {
		t.Fatalf("new entry must be untouched: %+v, %v", gotNew, err)
	}
	if !gotNew.IncludeInSchedule || len(gotNew.Excludes) != 1 {
		t.Fatalf("new entry's configured state must survive the refusal: %+v", gotNew)
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written on refusal")
	}
}

// TestTakeOverContainerRefusesEntryWithBackups: merging two real histories into
// one row cannot be undone, so a new entry with backups of its own is never
// taken over and both entries stay as they were.
func TestTakeOverContainerRefusesEntryWithBackups(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	newTg, err := st.UpsertTarget(store.Target{ContainerName: "radarr"})
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr", ID: "abc"}}}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:radarr", "p1"}}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err = svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr")
	if err == nil {
		t.Fatal("an entry with its own backups must be refused")
	}
	if !strings.Contains(err.Error(), "its own entry") {
		t.Fatalf("a live owning entry must be named in the refusal so the operator can tell it apart from an orphaned snapshot, got: %v", err)
	}
	gotOld, err := st.GetTargetByContainer("radarr-movies")
	if err != nil || gotOld.ID != old.ID {
		t.Fatalf("old entry must be untouched: %+v, %v", gotOld, err)
	}
	gotNew, err := st.GetTargetByContainer("radarr")
	if err != nil || gotNew.ID != newTg.ID {
		t.Fatalf("new entry must be untouched: %+v, %v", gotNew, err)
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written on refusal")
	}
}

// TestTakeOverContainerRefusesForeignOrphanedSnapshot: no row owns the new
// name, but a container:<new> snapshot whose formerly: tag names another entry
// exists. That history cannot be proven to be the entry's own, so the takeover
// is refused and nothing changes.
func TestTakeOverContainerRefusesForeignOrphanedSnapshot(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	// Its formerly: tag names someone else, not radarr-movies.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr", "formerly:someone-else"}},
	}}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err = svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr")
	if err == nil {
		t.Fatal("an orphaned snapshot from an unrelated entry must refuse the takeover")
	}
	if !strings.Contains(err.Error(), "unrelated entry") {
		t.Fatalf("an orphaned snapshot must be named in the refusal so the operator can tell it apart from a live owning entry, got: %v", err)
	}
	gotOld, err := st.GetTargetByContainer("radarr-movies")
	if err != nil || gotOld.ID != old.ID {
		t.Fatalf("old entry must be untouched: %+v, %v", gotOld, err)
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("no row must have been created for the new name on refusal")
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written on refusal")
	}
}

// TestTakeOverContainerAllowsOwnFormerSnapshot: after a takeover and an unlink,
// a container:<new> snapshot tagged formerly:<old> is the entry's own earlier
// work, so taking over again succeeds.
func TestTakeOverContainerAllowsOwnFormerSnapshot(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	// Left by an earlier takeover onto radarr that was later unlinked.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:radarr", "formerly:radarr-movies"}},
	}}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer must allow the round trip: %v", err)
	}
	got, err := st.GetTargetByContainer("radarr")
	if err != nil || got.ID != old.ID {
		t.Fatalf("entry after takeover = %+v, %v", got, err)
	}
}

// TestTakeOverContainerChainOntoFurtherName: a chain of takeovers works, and the
// formerly: match counts every alias the entry has collected, not only its
// current name.
func TestTakeOverContainerChainOntoFurtherName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo, err := paths.Resolve(dir, s.ContainersPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := st.UpsertTarget(store.Target{ContainerName: "A"})
	if err != nil {
		t.Fatal(err)
	}
	// The entry's own snapshot from a time it answered to C, tagged with the
	// name A, which becomes an alias after the first hop.
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:C", "formerly:A"}},
	}}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "B"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	// Hop 1: A -> B (no container:B snapshot exists, so this is unaffected).
	if err := svc.TakeOverContainer(context.Background(), "A", "B"); err != nil {
		t.Fatalf("first takeover: %v", err)
	}
	// Hop 2: B -> C. The formerly:A snapshot matches through the alias A.
	d.listOut = []dockercli.ContainerInfo{{Name: "C"}}
	if err := svc.TakeOverContainer(context.Background(), "B", "C"); err != nil {
		t.Fatalf("second takeover onto a further name: %v", err)
	}
	got, err := st.GetTargetByContainer("C")
	if err != nil || got.ID != old.ID {
		t.Fatalf("entry after chained takeover = %+v, %v", got, err)
	}
	names, _ := st.AliasNames("container", old.ID)
	if len(names) != 2 {
		t.Fatalf("alias chain = %v, want 2 entries (A, B)", names)
	}
}

// TestTakeOverContainerChecksTheEntrysOwnRepositoryToo: the entry keeps its
// repository override through a takeover and reads container:<new> snapshots
// there, so the gate checks that repository too, not only the one the new
// name resolves to.
func TestTakeOverContainerChecksTheEntrysOwnRepositoryToo(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(dir, "backups", "containers")
	cold := filepath.Join(dir, "backups", "cold")
	for _, p := range []string{own, cold} {
		if err := os.MkdirAll(p, 0o755); err != nil { //nolint:gosec // G301: test temp dir
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "config"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	named, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
		Role: store.RoleRepo, Name: "Cold", Repo: "backups/cold", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WritePlacement(store.ItemRef{Domain: "containers", Key: "radarr-movies"}, &store.HomeWrite{Repo: named.ID, Choice: store.RepoChosen}, nil, nil); err != nil {
		t.Fatal(err)
	}
	// The stranger's snapshot is only in radarr-movies's cold repository, not
	// in the domain repository that "radarr" alone would resolve to.
	eng := &fakeResticEngine{snapsByRepo: map[string][]restic.Snapshot{
		filepath.ToSlash(cold): {{ID: "aaaa1111", Tags: []string{"container:radarr", "p1"}}},
	}}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err = svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr")
	if err == nil {
		t.Fatal("a stranger's snapshot in the entry's own target repository must refuse the takeover")
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written on refusal")
	}
}

// TestTakeOverContainerFailsClosedOnRepoResolutionError: an error while checking
// for foreign backups refuses the takeover instead of reading as "no backups",
// since this gate guards an irreversible merge. A ContainersPath outside
// HostMountRoot makes the repo resolution fail without touching the filesystem.
func TestTakeOverContainerFailsClosedOnRepoResolutionError(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "../outside"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err == nil {
		t.Fatal("a repo-resolution error must refuse the takeover, not be treated as \"no backups\"")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatal("the old entry must be untouched")
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("no alias must be written when the check itself failed")
	}
}

// TestTakeOverContainerRefusesWhenNewNotInstalled: without an installed
// container under the new name there is nothing to take over onto.
func TestTakeOverContainerRefusesWhenNewNotInstalled(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err == nil {
		t.Fatal("a new name that is not installed must be refused")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatal("the old entry must be untouched")
	}
}

// TestTakeOverContainerRefusesWhenOldInstalledAgain: a real container answers
// to the old name again, so taking its entry over would orphan that
// container's history.
func TestTakeOverContainerRefusesWhenOldInstalledAgain(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}, {Name: "radarr-movies"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err == nil {
		t.Fatal("an old name that is installed again must be refused")
	}
	if _, err := st.GetTargetByContainer("radarr-movies"); err != nil {
		t.Fatal("the old entry must be untouched")
	}
}

// TestTakeOverContainerRefusesWhenOldHasNoEntry: there is nothing to take over
// when the old name never had a target row.
func TestTakeOverContainerRefusesWhenOldHasNoEntry(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err == nil {
		t.Fatal("an old name with no entry must be refused")
	}
}

// TestTakeOverContainerRejectsInvalidNames: an alias name ends up in a
// formerly:<name> restic tag, where a comma would split it into several tags,
// and RenameTargetWithAlias validates nothing, so both names are checked here.
func TestTakeOverContainerRejectsInvalidNames(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr,movies", "radarr"); err == nil {
		t.Fatal("a comma in the old name must be refused before it can reach an alias/restic tag")
	}
	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr,new"); err == nil {
		t.Fatal("a comma in the new name must be refused")
	}
}

// TestTakeOverContainerRewritesDefinitionAndStopLists: a restore before the next
// backup must recreate the container under its new name, and other entries
// that stop it during their backups must keep stopping the right one.
func TestTakeOverContainerRewritesDefinitionAndStopLists(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	defJSON, err := marshalDefinition(model.Inspect{Name: "/radarr-movies", Image: "radarr:latest"}, "<Container><Name>radarr-movies</Name></Container>", "/host/appdata/radarr")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "sonarr"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetStopContainers("sonarr", []string{"radarr-movies", "postgres"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}

	got, err := st.GetTargetByContainer("radarr")
	if err != nil {
		t.Fatal(err)
	}
	var def struct {
		Inspect     model.Inspect `json:"inspect"`
		TemplateXML string        `json:"template_xml"`
	}
	if err := json.Unmarshal([]byte(got.Definition), &def); err != nil {
		t.Fatalf("unmarshal rewritten definition: %v", err)
	}
	if def.Inspect.Name != "/radarr" {
		t.Fatalf("Inspect.Name = %q, want %q (else a restore would recreate the container under the old name)", def.Inspect.Name, "/radarr")
	}
	if !strings.Contains(def.TemplateXML, "<Name>radarr</Name>") || strings.Contains(def.TemplateXML, "radarr-movies") {
		t.Fatalf("template <Name> not rewritten: %q", def.TemplateXML)
	}

	sonarr, err := st.GetTargetByContainer("sonarr")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"radarr", "postgres"}
	if len(sonarr.StopContainers) != len(want) || sonarr.StopContainers[0] != want[0] || sonarr.StopContainers[1] != want[1] {
		t.Fatalf("sonarr.StopContainers = %v, want %v", sonarr.StopContainers, want)
	}
}

// TestTakeOverContainerLocksBeforeReadingForForeignBackups: the foreign-backups
// gate runs under the containers domain lock, or a backup of the new name that
// finishes between the check and the lock would slip past it. While another
// operation holds the lock, the takeover fails busy without reading any
// repository.
func TestTakeOverContainerLocksBeforeReadingForForeignBackups(t *testing.T) {
	dir := t.TempDir()
	root := filepath.ToSlash(dir)
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: root}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}

	eng := &fakeResticEngine{
		snaps:          []restic.Snapshot{{ID: "aaaa1111", Tags: []string{"container:plex"}}},
		blockRestore:   make(chan struct{}),
		restoreEntered: make(chan struct{}, 1),
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}, {Name: "plex"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)
	ctx := context.Background()

	// Hold the "containers" domain lock with an in-flight (blocked) restore.
	if _, started, err := svc.StartRestoreToPath(ctx, "plex", "local", "aaaa1111", "user/restore/plex"); err != nil || !started {
		t.Fatalf("restore should start: started=%v err=%v", started, err)
	}
	select {
	case <-eng.restoreEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("restore never reached the engine")
	}

	listedBefore := len(eng.listedRepos)
	if err := svc.TakeOverContainer(ctx, "radarr-movies", "radarr"); err == nil {
		t.Fatal("a takeover against a busy containers domain must be refused")
	}
	if len(eng.listedRepos) != listedBefore {
		t.Fatalf("the foreign-backups gate read the repository (listedRepos %d -> %d) before the domain lock refused the takeover: the lock must be acquired first", listedBefore, len(eng.listedRepos))
	}

	close(eng.blockRestore) // let the restore finish
	waitForBackupDone(t, svc)
}

// TestUnlinkContainerAlias: unlinking reverses a takeover, so the entry goes
// back to its old name and the alias is gone.
func TestUnlinkContainerAlias(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	old, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}

	if err := svc.UnlinkContainerAlias(context.Background(), "radarr-movies"); err != nil {
		t.Fatalf("UnlinkContainerAlias: %v", err)
	}
	got, err := st.GetTargetByContainer("radarr-movies")
	if err != nil || got.ID != old.ID {
		t.Fatalf("entry after unlink = %+v, %v", got, err)
	}
	if _, err := st.GetTargetByContainer("radarr"); err == nil {
		t.Fatal("the taken-over name must no longer have an entry of its own")
	}
	if _, err := st.AliasByOldName("container", "radarr-movies"); err == nil {
		t.Fatal("the alias must be gone after unlink")
	}
}

// TestUnlinkContainerAliasRefusesUnknownName: a name that was never taken over
// is refused rather than silently ignored.
func TestUnlinkContainerAliasRefusesUnknownName(t *testing.T) {
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: t.TempDir()}
	st := newMemStore(t)
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.UnlinkContainerAlias(context.Background(), "never-linked"); err == nil {
		t.Fatal("a name that was never taken over must be refused")
	}
}

// TestUnlinkContainerAliasRewritesDefinitionAndStopLists: unlink undoes the
// takeover's definition and stop-list rewrites, name for name.
func TestUnlinkContainerAliasRewritesDefinitionAndStopLists(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	defJSON, err := marshalDefinition(model.Inspect{Name: "/radarr-movies"}, "<Container><Name>radarr-movies</Name></Container>")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies", Definition: string(defJSON)}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "sonarr"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetStopContainers("sonarr", []string{"radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}
	if err := svc.UnlinkContainerAlias(context.Background(), "radarr-movies"); err != nil {
		t.Fatalf("UnlinkContainerAlias: %v", err)
	}

	got, err := st.GetTargetByContainer("radarr-movies")
	if err != nil {
		t.Fatal(err)
	}
	var def struct {
		Inspect     model.Inspect `json:"inspect"`
		TemplateXML string        `json:"template_xml"`
	}
	if err := json.Unmarshal([]byte(got.Definition), &def); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if def.Inspect.Name != "/radarr-movies" {
		t.Fatalf("Inspect.Name = %q, want %q", def.Inspect.Name, "/radarr-movies")
	}
	if !strings.Contains(def.TemplateXML, "<Name>radarr-movies</Name>") {
		t.Fatalf("template <Name> not rewritten back: %q", def.TemplateXML)
	}
	sonarr, err := st.GetTargetByContainer("sonarr")
	if err != nil {
		t.Fatal(err)
	}
	if len(sonarr.StopContainers) != 1 || sonarr.StopContainers[0] != "radarr-movies" {
		t.Fatalf("sonarr.StopContainers = %v, want [radarr-movies]", sonarr.StopContainers)
	}
}

// TestTakeOverContainerMovesDRDrillTarget: the DR drill pins a container by
// name, so a takeover moves the pin with the entry, or drills would keep
// verifying an ever older snapshot under a name nothing answers to.
func TestTakeOverContainerMovesDRDrillTarget(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.DRDrillTarget = "radarr-movies"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.DRDrillTarget != "radarr" {
		t.Fatalf("DRDrillTarget = %q, want %q (moved with the takeover)", got.DRDrillTarget, "radarr")
	}
}

func TestTakeOverContainerLeavesUnrelatedDRDrillTargetAlone(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.DRDrillTarget = "sonarr"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.DRDrillTarget != "sonarr" {
		t.Fatalf("DRDrillTarget = %q, want unchanged %q", got.DRDrillTarget, "sonarr")
	}
}

func TestUnlinkContainerAliasMovesDRDrillTargetBack(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr-movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "radarr"}); err != nil {
		t.Fatal(err)
	}
	d := &fakeServiceDocker{listOut: []dockercli.ContainerInfo{{Name: "radarr"}}}
	svc := api.NewService(cfg, st, d, fakeVirsh{}, &fakeResticEngine{})
	t.Cleanup(svc.WaitForSamples)

	if err := svc.TakeOverContainer(context.Background(), "radarr-movies", "radarr"); err != nil {
		t.Fatalf("TakeOverContainer: %v", err)
	}
	// An operator pins the drill to the current name after the takeover.
	s := mustSettings(t, st)
	s.DRDrillTarget = "radarr"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	if err := svc.UnlinkContainerAlias(context.Background(), "radarr-movies"); err != nil {
		t.Fatalf("UnlinkContainerAlias: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.DRDrillTarget != "radarr-movies" {
		t.Fatalf("DRDrillTarget = %q, want %q (moved back)", got.DRDrillTarget, "radarr-movies")
	}
}

// A dump snapshot lives in the container's own repository, so a named
// repository holds it next to the volume snapshots. Narrowing the off-site copy
// to "container:" alone leaves every dump behind, and nobody notices until the
// off-site copy is the only one left.
func TestOffsiteCopyNarrowingKeepsDumps(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "1111aaaa", Tags: []string{"container:plex"}},
		{ID: "2222bbbb", Tags: []string{"dbdump:plex"}},
		{ID: "3333cccc", Tags: []string{"vm:win11"}},
	}}
	svc, st, _, cold := twoRepoDomain(t, eng)
	eng.snapsByRepo = map[string][]restic.Snapshot{
		"rest:http://192.168.1.2:8000/containers": nil,
	}

	s := mustSettings(t, st)
	s.ContainersOffsite = "rest:http://192.168.1.2:8000/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}

	if err := svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatalf("ReplicateOffsite: %v", err)
	}
	narrowed := false
	for i, c := range eng.copied {
		src := filepath.ToSlash(strings.SplitN(c, "->", 2)[0])
		if src != filepath.ToSlash(cold) {
			continue
		}
		narrowed = true
		got := eng.copiedIDs[i]
		if len(got) != 2 || !contains(got, "1111aaaa") || !contains(got, "2222bbbb") {
			t.Fatalf("the named repository was copied with ids %v, want the container snapshot and its dump.\n"+
				"A dump that never reaches off-site is missing exactly when the off-site copy is all there is.", got)
		}
	}
	if !narrowed {
		t.Fatalf("the named repository was never copied: %v", eng.copied)
	}
}

// A database container whose data sits under a compose working directory has no
// volume backup of its own. Its dumps are the only trace it leaves, so a
// discovery that reads "container:" alone cannot rebuild it after a /config
// loss.
func TestDiscoverFindsDumpOnlyContainer(t *testing.T) {
	eng := &fakeResticEngine{snapsByRepo: map[string][]restic.Snapshot{}}
	svc, st, own, _ := twoRepoDomain(t, eng)
	eng.snapsByRepo[filepath.ToSlash(own)] = []restic.Snapshot{
		{ID: "1111aaaa", Tags: []string{"dbdump:immich_pg"}},
	}
	writeDiscoverableDef(t, filepath.Join(own, "def"), "immich_pg")

	res, err := svc.Discover(context.Background(), false)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if res.Found != 1 {
		t.Fatalf("Discover found %d items, want the dump-only container", res.Found)
	}
	if _, err := st.GetTargetByContainer("immich_pg"); err != nil {
		t.Fatalf("the rebuilt target is missing: %v", err)
	}
}

// Newest wins across both identities, not within each: a container whose volume
// backup is old and whose dumps are current belongs to the repository the dumps
// are in, which is where its next backup goes.
func TestDiscoverNewestWinsAcrossPrefixes(t *testing.T) {
	eng := &fakeResticEngine{snapsByRepo: map[string][]restic.Snapshot{}}
	svc, st, own, cold := twoRepoDomain(t, eng)
	eng.snapsByRepo[filepath.ToSlash(own)] = []restic.Snapshot{
		{ID: "1111aaaa", Time: "2026-01-01T00:00:00Z", Tags: []string{"container:sonarr"}},
	}
	eng.snapsByRepo[filepath.ToSlash(cold)] = []restic.Snapshot{
		{ID: "2222bbbb", Time: "2026-09-01T00:00:00Z", Tags: []string{"dbdump:sonarr"}},
	}
	writeDiscoverableDef(t, filepath.Join(own, "def"), "sonarr")

	if _, err := svc.Discover(context.Background(), false); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	tg, err := st.GetTargetByContainer("sonarr")
	if err != nil {
		t.Fatalf("the rebuilt target is missing: %v", err)
	}
	named, err := st.ListNamedRepos()
	if err != nil || len(named) != 1 {
		t.Fatalf("ListNamedRepos: %v (%d rows)", err, len(named))
	}
	if tg.Repo != named[0].ID {
		t.Errorf("sonarr was attributed to repository %q, want the named one %q holding its newest snapshot",
			tg.Repo, named[0].ID)
	}
}

// "Add tag" writes a tag onto a snapshot of the operator's choosing. A tag with
// a prefix BombVault reads as an identity would put a volume snapshot into a
// dump list or into another item's retention series.
func TestTagSnapshotRefusesReservedPrefixes(t *testing.T) {
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:plex"}},
	}}
	svc := diffTagTestService(t, eng)

	reserved := []string{
		"dbdump:x", "bvrun:1", "dbengine:postgres", "dbimage:postgres:16", "dbversion:1",
		"dbname:x", "dbitems:3", "container:y", "vm:y", "fileset:y", "stack:z", "vmrun:1",
	}
	for _, tag := range reserved {
		err := svc.TagBackup(context.Background(), "containers", "plex", "local", "aaaa1111", []string{tag}, nil)
		if err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("tag %q was accepted (%v), want a refusal naming the reserved prefix", tag, err)
		}
	}
	if len(eng.taggedSnaps) != 0 {
		t.Fatalf("a refused tag must not reach the engine, got %v", eng.taggedSnaps)
	}
	if err := svc.TagBackup(context.Background(), "containers", "plex", "local", "aaaa1111", []string{"keep"}, nil); err != nil {
		t.Fatalf("an ordinary tag must still be accepted: %v", err)
	}
}

// Deleting a container's backups leaves nothing behind, dumps included: a dump
// left in the repository is invisible in the interface and pruned by nothing.
func TestDeleteBackupsForgetsDumps(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(dir, "backups", "containers")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "config"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "pg", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "aaaa1111", Tags: []string{"container:pg", "p1"}},
		{ID: "bbbb2222", Tags: []string{"dbdump:pg", "p1"}},
		{ID: "cccc3333", Tags: []string{"container:sonarr", "p1"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	if err := svc.DeleteBackups(context.Background(), "pg", "local"); err != nil {
		t.Fatalf("DeleteBackups: %v", err)
	}
	if len(eng.forgotten) != 2 || !contains(eng.forgotten, "aaaa1111") || !contains(eng.forgotten, "bbbb2222") {
		t.Fatalf("forgot %v, want the container's snapshots and its dumps", eng.forgotten)
	}
}

// A container that exists only as dumps must hit the append-only refusal before
// the delete takes the domain lock or clears a lock file: the function's own
// comment names a guaranteed-refused write against a protected repository as
// the defect.
func TestDeleteBackupsDumpOnlyRefusedBeforeAnyLock(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir}
	st := newMemStore(t)
	s := mustSettings(t, st)
	const repo = "rest:http://192.168.1.9:8000/containers"
	s.ContainersPath = repo
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "pg", AppdataPaths: []string{"/x"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertPrimaryRemoteTarget("containers", store.OffsiteTarget{Repo: repo, Immutable: true, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{
		{ID: "bbbb2222", Tags: []string{"dbdump:pg", "p1"}},
	}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)
	t.Cleanup(svc.WaitForSamples)

	err := svc.DeleteBackups(context.Background(), "pg", "local")
	if err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Fatalf("delete = %v, want an append-only refusal", err)
	}
	if len(eng.unlockedRepos) != 0 {
		t.Errorf("a refused delete cleared locks on %v", eng.unlockedRepos)
	}
	if len(eng.forgotten) != 0 {
		t.Errorf("a refused delete forgot %v", eng.forgotten)
	}
	if _, err := st.GetTargetByContainer("pg"); err != nil {
		t.Fatalf("a refused delete must not drop the container target: %v", err)
	}
}

// A DR drill against an off-site copy that is not set up has nothing to
// restore. It must refuse and leave no green row behind, for every source form.
func TestRunDRDrillRefusesWithoutOffsite(t *testing.T) {
	for _, domain := range []string{"containers", "flash", "files", "zfs"} {
		for _, source := range []string{"offsite", "local", "offsite:nope"} {
			t.Run(domain+"/"+source, func(t *testing.T) {
				eng := &fakeResticEngine{snaps: []restic.Snapshot{
					{ID: "aaaa1111bbbb2222", Time: "2026-06-01T00:00:00Z", Tags: []string{"zfs:tank/a", "container:plex"}},
				}}
				svc, st := drDrillService(t, eng, domain, "", "")
				drill, err := svc.RunRestoreDrill(context.Background(), domain, source, "dr", false)
				if err == nil || drill.OK {
					t.Fatalf("want a refusal, got drill %+v err %v", drill, err)
				}
				if len(eng.restored) != 0 {
					t.Errorf("restored %v, want nothing touched", eng.restored)
				}
				rows, dErr := st.ListRestoreDrills(domain, "offsite", 10)
				if dErr == nil && len(rows) != 0 {
					t.Errorf("recorded %d drill rows, want none", len(rows))
				}
			})
		}
	}
}
