package boot_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// nativeConfig is the configuration of an instance installed on a computer
// whose root is root. Its key is made on the first start.
func nativeConfig(t *testing.T, root string) config.Config {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.LoadNative(config.NativePaths{
		DataDir:       filepath.Join(dir, "state"),
		KeyFile:       filepath.Join(dir, "conf", "app.key"),
		HostMountRoot: root,
	}, config.KeyStore{})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestADesktopStartsWithoutDockerAndLeavesTheHomeFolderAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DOCKER_HOST", "unix://"+filepath.ToSlash(filepath.Join(t.TempDir(), "docker.sock")))
	cfg := nativeConfig(t, home)

	core, err := boot.Native(cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Close() })

	if _, err := os.Stat(cfg.DBPath); err != nil {
		t.Errorf("the database: %v", err)
	}
	if _, err := core.Service.ListFileSetViews(context.Background()); err != nil {
		t.Errorf("listing folder sets: %v", err)
	}
	if got := core.Service.Sections(); !slices.Equal(got, []string{"files", "disks"}) {
		t.Errorf("sections = %v, want [files disks]", got)
	}
	s, err := core.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !s.FilesEnabled || s.ContainersEnabled || s.VMsEnabled || s.FlashEnabled || s.ConfigEnabled || s.ZFSEnabled {
		t.Errorf("switched on: files %v, containers %v, vms %v, flash %v, config %v, zfs %v, want folders alone",
			s.FilesEnabled, s.ContainersEnabled, s.VMsEnabled, s.FlashEnabled, s.ConfigEnabled, s.ZFSEnabled)
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "config")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("~/.ssh/config: %v, want none written", err)
	}
	left, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("the start left %s in the home folder", e.Name())
	}
}

func TestOpenStoreRefusesADataDirItCannotWriteTo(t *testing.T) {
	cfg := nativeConfig(t, t.TempDir())
	if err := os.WriteFile(cfg.DataDir, []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := boot.OpenStore(cfg); err == nil {
		_ = st.DB().Close()
		t.Error("a data dir that is a file was taken")
	}
}

func TestADesktopBacksUpAFolderAndRestoresAFileFromIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a Windows desktop names its folders by virtual paths, which this test does not set up")
	}
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("no restic")
	}
	root := t.TempDir()
	docs := filepath.Join(root, "home", "anna", "Documents")
	if err := os.MkdirAll(docs, 0o750); err != nil {
		t.Fatal(err)
	}
	const letter = "Dear Bert, the plums are ripe.\n"
	if err := os.WriteFile(filepath.Join(docs, "letter.txt"), []byte(letter), 0o600); err != nil {
		t.Fatal(err)
	}

	core, err := boot.Native(nativeConfig(t, root), bin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Close() })
	t.Cleanup(core.Service.WaitForSamples)
	if _, err := core.Store.MutateSettings(func(s *store.Settings) error {
		s.FilesPath = "media/anna/Backup/bombvault"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	set, err := core.Store.CreateFileSet(store.FileSet{Name: "Documents", Path: "home/anna/Documents", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := core.Service.BackupFileSet(ctx, set.ID); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if err := os.Remove(filepath.Join(docs, "letter.txt")); err != nil {
		t.Fatal(err)
	}
	snaps, err := core.Service.SnapshotsFileSet(ctx, set.ID, "local")
	if err != nil || len(snaps) != 1 || len(snaps[0].Paths) != 1 {
		t.Fatalf("snapshots = %+v, %v, want one of the folder", snaps, err)
	}
	picked := snaps[0].Paths[0] + "/letter.txt"
	if _, started, err := core.Service.StartRestoreFileSetFiles(ctx, set.ID, "local", snaps[0].ID, []string{picked}, "home/anna/Restored", true); err != nil || !started {
		t.Fatalf("restore: started %v, %v", started, err)
	}
	deadline := time.Now().Add(time.Minute)
	for core.Service.BackupInProgress() {
		if time.Now().After(deadline) {
			t.Fatal("the restore never finished")
		}
		time.Sleep(20 * time.Millisecond)
	}

	var restored []string
	_ = filepath.WalkDir(filepath.Join(root, "home", "anna", "Restored"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "letter.txt" {
			restored = append(restored, p)
		}
		return nil
	})
	if len(restored) != 1 {
		run, _ := core.Store.LastRunForTarget(set.ID)
		t.Fatalf("restored letters %v, want one; last run %+v", restored, run)
	}
	got, err := os.ReadFile(restored[0])
	if err != nil || string(got) != letter {
		t.Errorf("restored letter = %q, %v, want %q", got, err, letter)
	}
}
