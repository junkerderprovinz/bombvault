package api

import (
	"context"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// A section that has no storage location has no repository to measure. The
// pages say so where it matters, so the measurements after every backup and
// at the start leave the log alone.
func TestMeasuringASectionWithoutAStorageLocationLogsNothing(t *testing.T) {
	_, st := newSyncTestService(t)
	dir := t.TempDir()
	cfg := config.Config{AppKey: strings.Repeat("a", 64), DataDir: dir, HostMountRoot: dir, HostSourceRoot: dir}
	svc := NewService(cfg, st, dockercli.Absent{}, virshcli.Absent{}, &restic.Restic{})
	t.Cleanup(svc.WaitForSamples)
	if _, err := st.MutateSettings(func(cur *store.Settings) error {
		cur.FilesEnabled, cur.FilesPath = true, ""
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	logged := captureLog(t, func() {
		svc.sampleInBackground(context.Background(), "files", "local")
		svc.sampleVolumesFor(context.Background(), "files")
	})
	if strings.Contains(logged, "no storage location") {
		t.Errorf("logged:\n%s", logged)
	}
}
