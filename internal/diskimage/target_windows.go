package diskimage

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// diskTarget writes a restore onto a whole disk that holds neither the
// running Windows nor a page file. Its volumes stay locked and dismounted
// until Close, so nothing writes to them in between.
type diskTarget struct {
	number int
	id     Identity
	f      *os.File
	sector int64
	locked []windows.Handle
}

// OpenTarget opens the connected disk that matches id for a restore.
func OpenTarget(id Identity) (Target, error) {
	disks, err := listDisks()
	if err != nil {
		return nil, err
	}
	d, err := findDisk(disks, id)
	if err != nil {
		return nil, err
	}
	return OpenTargetDisk(d.number)
}

// OpenTargetDisk opens disk number n for a restore.
func OpenTargetDisk(n int) (Target, error) {
	if err := refuseInUse(n); err != nil {
		return nil, err
	}
	id, err := identify(n)
	if err != nil {
		return nil, err
	}
	vols, err := volumesOn(map[int]bool{n: true})
	if err != nil {
		return nil, err
	}
	t := &diskTarget{number: n, id: id, sector: int64(max(id.Sector, 512))}
	for _, v := range vols {
		h, err := openDevice(v.device(), windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
		if err != nil {
			return nil, errors.Join(err, t.unlock())
		}
		var k uint32
		if err := windows.DeviceIoControl(h, fsctlLockVolume, nil, 0, nil, 0, &k, nil); err != nil {
			_ = windows.CloseHandle(h)
			return nil, errors.Join(fmt.Errorf("%s is in use; close the programs that have files open on it and try again: %w", v.name(), err), t.unlock())
		}
		t.locked = append(t.locked, h)
		if err := windows.DeviceIoControl(h, fsctlDismountVolume, nil, 0, nil, 0, &k, nil); err != nil {
			return nil, errors.Join(fmt.Errorf("dismount %s: %w", v.name(), err), t.unlock())
		}
	}
	h, err := openDevice(physicalDrive(n), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH)
	if err != nil {
		return nil, errors.Join(err, t.unlock())
	}
	t.f = os.NewFile(uintptr(h), physicalDrive(n))
	return t, nil
}

// refuseInUse refuses the disk Windows runs from and any disk with a page
// file on it: their volumes can't be locked, and writing under them would
// wreck the running system.
func refuseInUse(n int) error {
	sys, err := systemVolume()
	if err != nil {
		return err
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

func (t *diskTarget) Identity() Identity { return t.id }

// WriteAt writes through whole aligned sectors; a write that starts or ends
// inside a sector reads that sector first.
func (t *diskTarget) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 || off+int64(len(p)) > t.id.Size {
		return 0, fmt.Errorf("write at %d of %d bytes runs past the end of the disk", off, len(p))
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

func (t *diskTarget) Sync() error { return t.f.Sync() }

// Close flushes the disk, lets go of its volumes and has Windows read the
// partition table that is on it now.
func (t *diskTarget) Close() error {
	errs := []error{t.f.Sync()}
	h := windows.Handle(t.f.Fd())
	var k uint32
	errs = append(errs, windows.DeviceIoControl(h, ioctlDiskUpdateProperties, nil, 0, nil, 0, &k, nil))
	errs = append(errs, t.f.Close(), t.unlock())
	return errors.Join(errs...)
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
