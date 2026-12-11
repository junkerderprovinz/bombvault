package diskimage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// diskTarget writes a restore onto a connected disk. A restore of the whole
// disk claims it at its first read or write: the disk must hold neither the
// running Windows nor a page file, and its volumes stay locked and
// dismounted until Close. A restore of one partition locks only the volume
// it writes into.
type diskTarget struct {
	number int
	id     Identity
	f      *os.File
	sector int64

	mu      sync.Mutex
	claimed bool
	locked  []windows.Handle
	online  bool
}

// OpenTarget opens the connected disk that matches id for a restore.
func (s *vssSource) OpenTarget(_ context.Context, id Identity) (Target, error) {
	disks, err := listDisks()
	if err != nil {
		return nil, err
	}
	d, err := findDisk(disks, id)
	if err != nil {
		return nil, err
	}
	return openTargetDisk(d.number)
}

// openTargetDisk opens disk number n for a restore.
func openTargetDisk(n int) (Target, error) {
	id, err := identifyDisk(n)
	if err != nil {
		return nil, err
	}
	h, err := openDevice(physicalDrive(n), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH)
	if err != nil {
		return nil, err
	}
	return &diskTarget{number: n, id: id, sector: int64(max(id.Sector, 512)), f: os.NewFile(uintptr(h), physicalDrive(n))}, nil
}

// claim takes the whole disk from Windows for a restore of all of it.
func (t *diskTarget) claim() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed {
		return nil
	}
	if err := refuseInUse(t.number); err != nil {
		return err
	}
	vols, err := volumesOn(map[int]bool{t.number: true})
	if err != nil {
		return err
	}
	for _, v := range vols {
		h, err := dismountVolume(v)
		if err != nil {
			return errors.Join(err, t.unlock())
		}
		t.locked = append(t.locked, h)
	}
	// Writing the partition table makes Windows read it again and mount the
	// new volumes, after which writes under them fail. An offline disk gets
	// no volumes until Close brings it back.
	if err := setOffline(windows.Handle(t.f.Fd()), true); err != nil {
		return errors.Join(fmt.Errorf("take the disk offline: %w", err), t.unlock())
	}
	t.claimed = true
	return nil
}

// LockPartition locks and dismounts the volume in p, if Windows mounted
// one, and leaves the rest of the disk to Windows.
func (t *diskTarget) LockPartition(_ context.Context, p Partition) (func() error, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.claimed {
		return func() error { return nil }, nil
	}
	vols, err := volumesOn(map[int]bool{t.number: true})
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(vols, func(v volume) bool { return v.start == p.Start })
	if i < 0 {
		t.claimed, t.online = true, true
		return func() error { return nil }, nil
	}
	inUse, err := inUseVolumes()
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(inUse, func(path string) bool { return strings.EqualFold(path, vols[i].path) }) {
		return nil, errors.New("this partition holds the running Windows or its page file, so BombVault can't write a restore into it while Windows runs from it")
	}
	h, err := dismountVolume(vols[i])
	if err != nil {
		return nil, err
	}
	t.claimed, t.online = true, true
	return func() error {
		var k uint32
		_ = windows.DeviceIoControl(h, fsctlUnlockVolume, nil, 0, nil, 0, &k, nil)
		return windows.CloseHandle(h)
	}, nil
}

// dismountVolume locks v against every other user and dismounts it, so writes
// under it reach the disk and nothing cached of it stays.
func dismountVolume(v volume) (windows.Handle, error) {
	h, err := openDevice(v.device(), windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
	if err != nil {
		return 0, err
	}
	var k uint32
	if err := windows.DeviceIoControl(h, fsctlLockVolume, nil, 0, nil, 0, &k, nil); err != nil {
		_ = windows.CloseHandle(h)
		return 0, fmt.Errorf("%s is in use; close the programs that have files open on it and try again: %w", v.name(), err)
	}
	if err := windows.DeviceIoControl(h, fsctlDismountVolume, nil, 0, nil, 0, &k, nil); err != nil {
		_ = windows.DeviceIoControl(h, fsctlUnlockVolume, nil, 0, nil, 0, &k, nil)
		_ = windows.CloseHandle(h)
		return 0, fmt.Errorf("dismount %s: %w", v.name(), err)
	}
	return h, nil
}

// setOffline takes a disk offline or back online until the next boot.
func setOffline(h windows.Handle, offline bool) error {
	const diskAttributeOffline = 1
	in := make([]byte, 40)
	le.PutUint32(in[0:], 40)
	if offline {
		le.PutUint64(in[8:], diskAttributeOffline)
	}
	le.PutUint64(in[16:], diskAttributeOffline)
	var n uint32
	return windows.DeviceIoControl(h, ioctlDiskSetDiskAttributes, &in[0], 40, nil, 0, &n, nil)
}

// refuseInUse refuses the disk Windows runs from and any disk with a page
// file on it: their volumes can't be locked, and writing under them would
// wreck the running system.
func refuseInUse(n int) error {
	paths, err := inUseVolumes()
	if err != nil {
		return err
	}
	for _, p := range paths {
		ext, err := describeVolume(p)
		if err != nil {
			continue
		}
		for _, e := range ext {
			if e.disk == n {
				return errors.New("this disk holds the running Windows or its page file, so BombVault can't write a restore onto it while Windows runs from it")
			}
		}
	}
	return nil
}

// inUseVolumes are the volume paths of the running Windows and its page
// files.
func inUseVolumes() ([]string, error) {
	sys, err := systemVolume()
	if err != nil {
		return nil, err
	}
	paths := []string{sys}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`, registry.QUERY_VALUE); err == nil {
		files, _, _ := k.GetStringsValue("ExistingPageFiles")
		_ = k.Close()
		for _, f := range files {
			f = strings.TrimPrefix(f, `\??\`)
			if len(f) >= 2 && f[1] == ':' {
				if v, err := volumeOfPath(f[:2] + `\`); err == nil {
					paths = append(paths, v)
				}
			}
		}
	}
	return paths, nil
}

func (t *diskTarget) Identity() Identity { return t.id }

// WriteAt writes through whole aligned sectors; a write that starts or ends
// inside a sector reads that sector first.
func (t *diskTarget) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 || off+int64(len(p)) > t.id.Size {
		return 0, fmt.Errorf("write at %d of %d bytes runs past the end of the disk", off, len(p))
	}
	if err := t.claim(); err != nil {
		return 0, err
	}
	bp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bp)
	buf := *bp
	done := 0
	for done < len(p) {
		pos := off + int64(done)
		start := pos - pos%t.sector
		end := min(start+int64(len(buf)), (pos+int64(len(p)-done)+t.sector-1)/t.sector*t.sector)
		chunk := buf[:end-start]
		skip := int(pos - start)
		n := min(len(p)-done, len(chunk)-skip)
		if skip != 0 || (skip+n)%int(t.sector) != 0 {
			if _, err := t.f.ReadAt(chunk, start); err != nil {
				return done, fmt.Errorf("read before write at %d: %w", start, err)
			}
		}
		copy(chunk[skip:], p[done:done+n])
		if _, err := t.f.WriteAt(chunk, start); err != nil {
			return done, err
		}
		done += n
	}
	return done, nil
}

// ReadAt reads the disk back, which a two-way restore needs to find the
// segments it can leave alone.
func (t *diskTarget) ReadAt(p []byte, off int64) (int, error) {
	if err := t.claim(); err != nil {
		return 0, err
	}
	r := sectorReader{f: t.f, sector: t.sector, size: t.id.Size}
	return r.ReadAt(p, off)
}

func (t *diskTarget) Sync() error { return t.f.Sync() }

// GrowFileSystem makes the NTFS volume of p fill its partition. Windows
// grows a volume only on a disk that is online, which a copy next to the
// disk it was imaged from can't be.
func (t *diskTarget) GrowFileSystem(ctx context.Context, p Partition) error {
	boot := make([]byte, t.sector)
	if _, err := t.ReadAt(boot, p.Start); err != nil {
		return err
	}
	switch fs, _, locked := bootSectorFS(boot); {
	case locked:
		return fmt.Errorf("%w: the volume is encrypted with BitLocker", ErrGrowUnsafe)
	case fs != "ntfs":
		return fmt.Errorf("%w: Windows grows only NTFS here", ErrGrowNotHere)
	}
	if t.hasTwin() {
		return fmt.Errorf("%w: the disk it was imaged from is connected", ErrGrowNotHere)
	}
	if err := t.bringOnline(); err != nil {
		return err
	}
	return GrowNTFSVolume(ctx, t.number, p.Index)
}

// bringOnline lets go of the old volumes and has Windows read the partition
// table that is on the disk now and mount what it finds.
func (t *diskTarget) bringOnline() error {
	if t.online {
		return nil
	}
	h := windows.Handle(t.f.Fd())
	if err := errors.Join(t.f.Sync(), t.unlock(), setOffline(h, false)); err != nil {
		return err
	}
	var k uint32
	if err := windows.DeviceIoControl(h, ioctlDiskUpdateProperties, nil, 0, nil, 0, &k, nil); err != nil {
		return err
	}
	t.online = true
	return nil
}

// Close flushes the disk and brings it online. A copy of a disk that is
// still connected stays offline: online, Windows would give it new disk and
// partition IDs, and the boot entries of a system disk name the old ones.
func (t *diskTarget) Close() error {
	if !t.claimed {
		return t.f.Close()
	}
	errs := []error{t.f.Sync()}
	if !t.hasTwin() {
		errs = append(errs, t.bringOnline())
	}
	errs = append(errs, t.f.Close(), t.unlock())
	return errors.Join(errs...)
}

// hasTwin says whether another connected disk has the partition table ID
// the restore wrote.
func (t *diskTarget) hasTwin() bool {
	l, err := ReadLayout(t, t.id)
	if err != nil || l.Identity.GUID == "" {
		return false
	}
	disks, err := listDisks()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(disks, func(d diskInfo) bool {
		return d.number != t.number && strings.EqualFold(d.identity.GUID, l.Identity.GUID)
	})
}

func (t *diskTarget) unlock() error {
	var errs []error
	for _, h := range t.locked {
		var k uint32
		_ = windows.DeviceIoControl(h, fsctlUnlockVolume, nil, 0, nil, 0, &k, nil)
		errs = append(errs, windows.CloseHandle(h))
	}
	t.locked = nil
	return errors.Join(errs...)
}
