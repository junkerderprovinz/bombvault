package api

import (
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/zfs"
)

// FakeViews makes the views a test's Docker starts show up as processes below
// proc, entered with enter's answer instead of a chroot, and has mounted as
// the folders mounted into this container.
func FakeViews(t *testing.T, proc string, enter error, mounted ...string) {
	t.Helper()
	previousProc, previousWait, previousEnter := procDir, viewPIDWait, snapViewEnter
	previousRecs, previousReal := zfsMountRecords, zfsRealPath
	t.Cleanup(func() {
		procDir, viewPIDWait, snapViewEnter = previousProc, previousWait, previousEnter
		zfsMountRecords, zfsRealPath = previousRecs, previousReal
	})
	procDir, viewPIDWait = proc, 50*time.Millisecond
	snapViewEnter = func(string) error { return enter }
	recs := []zfs.MountRecord{{MountPoint: "/"}}
	for _, m := range mounted {
		recs = append(recs, zfs.MountRecord{MountPoint: m})
	}
	zfsMountRecords = func() []zfs.MountRecord { return recs }
	zfsRealPath = func(p string) string { return p }
}
