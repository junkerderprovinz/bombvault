package api_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestANewRepoFolderIsMadeAtItsWindowsPath(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: "/"}
	svc := api.NewService(cfg, newMemStore(t), &fakeServiceDocker{}, fakeVirsh{}, &fakeResticEngine{})
	repo := hostfs.Virtual(filepath.Join(dir, "repo"))
	_ = svc.EnsureRepo(context.Background(), repo, restic.Mode{})
	if _, err := os.Stat(filepath.Join(dir, "repo")); err != nil {
		t.Errorf("EnsureRepo(%s) made no folder at %s: %v", repo, filepath.Join(dir, "repo"), err)
	}
}
