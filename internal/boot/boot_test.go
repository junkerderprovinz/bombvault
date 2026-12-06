package boot_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/config"
)

// nativeConfig is the configuration of a node installed for a user whose
// home folder is home.
func nativeConfig(t *testing.T, home string) config.Config {
	t.Helper()
	dir := t.TempDir()
	key := filepath.Join(dir, "node.key")
	if err := os.WriteFile(key, []byte(strings.Repeat("e", 64)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadNative(config.NativePaths{DataDir: filepath.Join(dir, "state"), KeyFile: key, HostMountRoot: home})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestANativeNodeStartsWithoutDockerAndLeavesTheHomeFolderAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DOCKER_HOST", "unix://"+filepath.ToSlash(filepath.Join(t.TempDir(), "docker.sock")))
	cfg := nativeConfig(t, home)

	core, err := boot.Native(cfg)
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
