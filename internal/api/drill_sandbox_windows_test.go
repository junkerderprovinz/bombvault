package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// A desktop keeps its restore folder as C/Users/..., below the root of every
// drive, and the restore check after the first backup works in a folder
// there.
func TestTheRestoreCheckWorksInTheRestoreFolderOnItsOwnDrive(t *testing.T) {
	f := newPlacementFixture(t)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/", "/"
	restored := filepath.Join(t.TempDir(), "Restored")
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.RestoreFolder = strings.TrimPrefix(hostfs.Virtual(restored), "/")

	sandbox, cleanup, err := f.svc.newDrillSandbox(settings, "bombvault-probe")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if filepath.Dir(sandbox) != restored {
		t.Fatalf("sandbox %s, want a folder in %s", sandbox, restored)
	}
	if _, err := os.Stat(filepath.Join(restored, filepath.Base(sandbox), drillMarkerName)); err != nil {
		t.Fatalf("no marked sandbox in %s: %v", restored, err)
	}
}
