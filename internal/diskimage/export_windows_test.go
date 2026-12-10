package diskimage

import (
	"errors"
	"os"
	"path/filepath"
)

// IdentifyForTest reads the identity of disk number n.
func IdentifyForTest(n int) (Identity, error) { return identify(n) }

// OpenTargetDiskForTest opens disk number n for a restore.
func OpenTargetDiskForTest(n int) (Target, error) { return openTargetDisk(n) }

// LeaveShadowSetForTest snapshots the NTFS volumes of disk n as a run that
// crashed would leave them, with its marker in dir. It returns the device of
// one snapshot and a function that lets go of the set.
func LeaveShadowSetForTest(n int, dir string) (string, func(), error) {
	vols, err := volumesOn(map[int]bool{n: true})
	if err != nil {
		return "", nil, err
	}
	var ntfs []volume
	for _, v := range vols {
		if v.fs == "ntfs" {
			ntfs = append(ntfs, v)
		}
	}
	if len(ntfs) == 0 {
		return "", nil, errors.New("no NTFS volume on the disk")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	set, err := createShadowSet(ntfs, filepath.Join(dir, "shadow-set"))
	if err != nil {
		return "", nil, err
	}
	release := func() { _ = com.do(func() error { set.c.Release(); return nil }) }
	return set.devices[ntfs[0].path], release, nil
}

// DropShadowSetForTest deletes the shadow set under an open disk, as
// Windows does when the room for changes runs out.
func DropShadowSetForTest(d Disk) error {
	id := d.(*winDisk).sess.set.id
	return com.do(func() error {
		c, err := newComponents(vssCtxAll)
		if err != nil {
			return err
		}
		defer c.Release()
		return c.deleteSnapshots(id, vssObjectSnapshotSet)
	})
}

// VolumeOfMountForTest returns the GUID path of the volume mounted at
// mount, which ends in a backslash.
func VolumeOfMountForTest(mount string) (string, error) { return volumeOfPath(mount) }
