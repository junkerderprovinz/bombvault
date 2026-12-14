package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// rootlessPodmanMounts is a mount table without a Host Data bind: the
// container root is the only storage there is.
func rootlessPodmanMounts(t *testing.T) {
	t.Helper()
	prev := folderOnStorage
	folderOnStorage = (*Service).restoreTargetMounted
	t.Cleanup(func() { folderOnStorage = prev })
	lines := "620 589 0:51 / / rw,relatime - overlay overlay rw,lowerdir=/home/u/.local/share/containers/storage/overlay/l/AAA,upperdir=/x,workdir=/y,userxattr\n" +
		"621 620 0:55 / /proc rw,nosuid,nodev,noexec,relatime - proc proc rw\n" +
		"622 620 0:56 / /dev rw,nosuid - tmpfs tmpfs rw,size=65536k,mode=755,uid=1000,gid=1000\n"
	file := filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(file, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(SetMountinfoPath(file))
}

func TestDrillSandboxWorksWithoutAHostDataBindOnAPlainContainerHost(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	rootlessPodmanMounts(t)
	s := &Service{store: newAliasLinkStore(t), cfg: config.Config{HostMountRoot: root}}
	s.SetPlatform(platform.Generic{})

	sandbox, cleanup, err := s.newDrillSandbox(store.Settings{RestoreFolder: store.ServerRestoreFolder}, "bombvault-probe")
	if err != nil {
		t.Fatalf("sandbox without a host bind: %v", err)
	}
	cleanup()
	if _, err := os.Stat(sandbox); !os.IsNotExist(err) {
		t.Fatalf("cleanup left %s behind: %v", sandbox, err)
	}
}

func TestDrillSandboxStillRefusesAnUnmountedFolderOnUnraid(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	rootlessPodmanMounts(t)
	s := &Service{store: newAliasLinkStore(t), cfg: config.Config{HostMountRoot: root}}
	s.SetPlatform(platform.Unraid{})

	if _, _, err := s.newDrillSandbox(store.Settings{RestoreFolder: store.ServerRestoreFolder}, "bombvault-probe"); !isDestinationRefusal(err) {
		t.Fatalf("got %v; want a destination refusal", err)
	}
}

func TestStartTestIsBlockedWithoutAHostDataBindOnAPlainContainerHost(t *testing.T) {
	rootlessPodmanMounts(t)
	d := &startTestDocker{}
	s, tg, _ := newStartTestService(t, d, whoamiRecipe())
	s.SetPlatform(platform.Generic{})

	_, err := s.RunStartTest(context.Background(), tg.ID)
	var blocked startTestBlocked
	if !errors.As(err, &blocked) || blocked.Code != "no-host-data" {
		t.Fatalf("err = %v, want the no-host-data refusal", err)
	}
	if len(d.networks)+len(d.started) != 0 {
		t.Fatal("nothing may be created without a Host Data bind")
	}
}
