package diskimage

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// shadowTimeout bounds creating or finishing a shadow set. Writers such as
// SQL Server can take minutes to freeze.
const shadowTimeout = 10 * time.Minute

// roomNeeded is the least room for changes a volume's shadow storage has to
// offer before a run starts; less and Windows would likely drop the shadow
// copy halfway through the read. A tenth of the volume, between the 320 MiB
// VSS itself insists on and 1 GiB.
func roomNeeded(size int64) int64 {
	return min(max(size/10, 320<<20), 1<<30)
}

// shadowSet is one VSS shadow set over the volumes of the disks a run reads.
// The snapshots belong to the backup components that made them; releasing
// those deletes them.
type shadowSet struct {
	c       *vssComponents
	id      windows.GUID
	devices map[string]string
	shots   map[string]windows.GUID
	marker  string
}

// ShadowStorageError says a volume has too little room for the changes
// Windows keeps while a shadow copy exists.
type ShadowStorageError struct {
	Volume string
	Room   int64
	Need   int64
}

func (e *ShadowStorageError) Error() string {
	return fmt.Sprintf("there isn't enough room for shadow copies on %s (%s free, %s needed). Free up some space on that drive, or give it more shadow storage, and try again", e.Volume, sizeText(e.Room), sizeText(e.Need))
}

// ShadowLostError means Windows deleted a shadow copy while the run read it,
// most often because the room for changes on the volume ran out.
type ShadowLostError struct {
	Volume string
}

func (e *ShadowLostError) Error() string {
	return fmt.Sprintf("Windows dropped the shadow copy of %s during the backup, most likely because the drive ran out of room for changes. Free up some space on it and try again", e.Volume)
}

// changeRoom is how much a volume's shadow storage can still take: what the
// store volume has free, capped by the association's maximum.
func changeRoom(areas []diffArea, free func(volume string) (int64, error), volume string) (int64, error) {
	if len(areas) == 0 {
		return free(volume)
	}
	room := int64(-1)
	for _, a := range areas {
		f, err := free(a.Store)
		if err != nil {
			return 0, err
		}
		r := f + max(a.Allocate-a.Used, 0)
		if a.Max >= 0 {
			r = min(r, a.Max-a.Used)
		}
		room = max(room, r)
	}
	return room, nil
}

func freeSpace(volume string) (int64, error) {
	p, err := windows.UTF16PtrFromString(volume)
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return 0, fmt.Errorf("free space on %s: %w", volume, err)
	}
	return int64(free), nil
}

// checkShadowStorage refuses to start when a volume's shadow storage could
// not take a run's worth of changes.
func checkShadowStorage(vols []volume) error {
	for _, v := range vols {
		var areas []diffArea
		if err := com.do(func() (err error) { areas, err = diffAreasFor(v.path); return err }); err != nil {
			return err
		}
		room, err := changeRoom(areas, freeSpace, v.path)
		if err != nil {
			return err
		}
		if need := roomNeeded(v.size); room < need {
			return &ShadowStorageError{Volume: v.name(), Room: room, Need: need}
		}
	}
	return nil
}

// name is how a person knows the volume: its drive letter or folder, else
// its label.
func (v volume) name() string {
	if len(v.mounts) > 0 {
		return strings.TrimSuffix(v.mounts[0], `\`)
	}
	if v.label != "" {
		return fmt.Sprintf("the volume %q", v.label)
	}
	return "a volume without a drive letter"
}

// createShadowSet snapshots every volume at once. marker names the file
// that keeps the set's ID until it is deleted, so a run after a crash can
// sweep it away.
func createShadowSet(vols []volume, marker string) (*shadowSet, error) {
	s := &shadowSet{devices: map[string]string{}, shots: map[string]windows.GUID{}, marker: marker}
	err := com.do(func() error {
		deadline := time.Now().Add(shadowTimeout)
		c, err := newComponents(vssCtxBackup)
		if err != nil {
			return err
		}
		fail := func(err error, abort bool) error {
			if abort {
				c.abortBackup()
			}
			c.Release()
			return err
		}
		// A copy backup leaves the writers' own backup history alone, so a
		// SQL Server or Exchange log chain does not notice the image.
		if err := c.setBackupState(vssBtCopy); err != nil {
			return fail(err, false)
		}
		if err := c.run("GatherWriterMetadata", c.vtbl.gatherWriterMetadata, deadline); err != nil {
			return fail(err, false)
		}
		for {
			s.id, err = c.startSnapshotSet()
			if !errors.Is(err, vssESnapshotSetInProgress) || time.Now().After(deadline) {
				break
			}
			time.Sleep(5 * time.Second)
		}
		if err != nil {
			return fail(err, false)
		}
		if err := os.WriteFile(marker, []byte(s.id.String()+"\n"), 0o600); err != nil { //nolint:gosec // G703: the marker sits in the service's own folder
			return fail(err, false)
		}
		for _, v := range vols {
			id, err := c.addToSnapshotSet(v.path)
			if err != nil {
				return fail(fmt.Errorf("%s: %w", v.name(), err), false)
			}
			s.shots[v.path] = id
		}
		if err := c.run("PrepareForBackup", c.vtbl.prepareForBackup, deadline); err != nil {
			return fail(err, true)
		}
		if err := c.run("DoSnapshotSet", c.vtbl.doSnapshotSet, deadline); err != nil {
			return fail(err, true)
		}
		for path, id := range s.shots {
			dev, err := c.snapshotDevice(id)
			if err != nil {
				_ = c.deleteSnapshots(s.id, vssObjectSnapshotSet)
				return fail(err, true)
			}
			s.devices[path] = dev
		}
		s.c = c
		return nil
	})
	if err != nil {
		_ = os.Remove(marker) //nolint:gosec // G703: the marker sits in the service's own folder
		if errors.Is(err, vssEInsufficientStorage) {
			return nil, errors.New("shadow copies failed because a drive is short of space. Free up some space and try again")
		}
		if errors.Is(err, eAccessDenied) {
			return nil, errors.New("shadow copies need backup rights, which the BombVault service has; make sure it is installed and running")
		}
		return nil, fmt.Errorf("shadow copies failed: %w", err)
	}
	return s, nil
}

// alive says whether the snapshot of volume path still exists.
func (s *shadowSet) alive(path string) bool {
	id, ok := s.shots[path]
	if !ok {
		return false
	}
	return com.do(func() error {
		_, err := s.c.snapshotDevice(id)
		return err
	}) == nil
}

// delete deletes the set and releases the components.
func (s *shadowSet) delete() error {
	err := com.do(func() error {
		deadline := time.Now().Add(shadowTimeout)
		// BackupComplete tells the writers the copy is over; its result
		// does not keep the snapshots from going.
		_ = s.c.run("BackupComplete", s.c.vtbl.backupComplete, deadline)
		err := s.c.deleteSnapshots(s.id, vssObjectSnapshotSet)
		if errors.Is(err, vssEObjectNotFound) {
			err = nil
		}
		s.c.Release()
		return err
	})
	if err == nil {
		_ = os.Remove(s.marker)
	}
	return err
}

// sweepShadowSets deletes the sets a run that ended without cleaning up
// left behind, and only those: their IDs are in the marker file.
func sweepShadowSets(marker string) error {
	b, err := os.ReadFile(marker) //nolint:gosec // G304: the source's own state file
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	err = com.do(func() error {
		c, err := newComponents(vssCtxAll)
		if err != nil {
			return err
		}
		defer c.Release()
		for _, line := range strings.Fields(string(b)) {
			id, err := windows.GUIDFromString(line)
			if err != nil {
				continue
			}
			if err := c.deleteSnapshots(id, vssObjectSnapshotSet); err != nil && !errors.Is(err, vssEObjectNotFound) {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove the shadow copies an earlier run left behind: %w", err)
	}
	return os.Remove(marker) //nolint:gosec // G703: the marker sits in the service's own folder
}
