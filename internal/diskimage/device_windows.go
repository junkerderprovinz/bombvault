package diskimage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ioctlDiskGetDriveGeometryEx    = 0x000700A0
	ioctlDiskGetDriveLayoutEx      = 0x00070050
	ioctlDiskGetLengthInfo         = 0x0007405C
	ioctlDiskUpdateProperties      = 0x00070140
	ioctlDiskSetDiskAttributes     = 0x0007C0F4
	ioctlStorageQueryProperty      = 0x002D1400
	ioctlStorageGetDeviceNumber    = 0x002D1080
	ioctlVolumeGetVolumeDiskExtent = 0x00560000
	fsctlLockVolume                = 0x00090018
	fsctlUnlockVolume              = 0x0009001C
	fsctlDismountVolume            = 0x00090020
	fsctlGetNTFSVolumeData         = 0x00090064
	fsctlGetVolumeBitmap           = 0x0009006F
	fsctlGetRetrievalPointers      = 0x00090073
	fsctlAllowExtendedDASDIO       = 0x00090083
)

// readUnit is the size of one read from a disk or shadow copy. Reads bypass
// the cache, so they have to be whole sectors into aligned memory.
const readUnit = 4 << 20

// ioctl calls DeviceIoControl and grows out until the answer fits.
func ioctl(h windows.Handle, code uint32, in []byte, size int) ([]byte, error) {
	for {
		out := make([]byte, size)
		var n uint32
		var inp *byte
		if len(in) > 0 {
			inp = &in[0]
		}
		err := windows.DeviceIoControl(h, code, inp, uint32(len(in)), &out[0], uint32(len(out)), &n, nil) //nolint:gosec // G115: buffers stay below 64 MiB
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) || errors.Is(err, windows.ERROR_MORE_DATA) {
			size *= 2
			if size > 64<<20 {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		return out[:n], nil
	}
}

func openDevice(path string, access uint32, flags uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	h, err := windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return windows.InvalidHandle, fmt.Errorf("open %s: %w", path, err)
	}
	return h, nil
}

func physicalDrive(n int) string { return fmt.Sprintf(`\\.\PhysicalDrive%d`, n) }

func deviceLength(h windows.Handle) (int64, error) {
	out, err := ioctl(h, ioctlDiskGetLengthInfo, nil, 8)
	if err != nil {
		return 0, err
	}
	return i64(out), nil
}

var bufPool = sync.Pool{New: func() any {
	b := alignedBuf(readUnit)
	return &b
}}

// alignedBuf returns n bytes that start on a page boundary. The Go heap does
// not move objects, so the alignment holds for the slice's life.
func alignedBuf(n int) []byte {
	const page = 4096
	b := make([]byte, n+page)
	skip := (page - int(uintptr(unsafe.Pointer(&b[0]))%page)) % page //nolint:gosec // G103: the address only, to align the buffer
	return b[skip : skip+n : skip+n]
}

// sectorReader reads a disk or volume opened without buffering at any
// offset and length, through aligned whole-sector reads.
type sectorReader struct {
	f      *os.File
	sector int64
	size   int64
}

func openSectorReader(path string, sector int) (*sectorReader, error) {
	h, err := openDevice(path, windows.GENERIC_READ, windows.FILE_FLAG_NO_BUFFERING)
	if err != nil {
		return nil, err
	}
	// Without this a volume handle stops at the end of the file system, one
	// sector short of the partition, where NTFS keeps its spare boot sector.
	var n uint32
	_ = windows.DeviceIoControl(h, fsctlAllowExtendedDASDIO, nil, 0, nil, 0, &n, nil)
	size, err := deviceLength(h)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("size of %s: %w", path, err)
	}
	return &sectorReader{f: os.NewFile(uintptr(h), path), sector: int64(sector), size: size}, nil
}

func (r *sectorReader) handle() windows.Handle { return windows.Handle(r.f.Fd()) }

func (r *sectorReader) ReadAt(p []byte, off int64) (int, error) {
	bp := bufPool.Get().(*[]byte)
	defer bufPool.Put(bp)
	buf := *bp
	done := 0
	for done < len(p) {
		pos := off + int64(done)
		if pos >= r.size {
			return done, io.EOF
		}
		start := pos - pos%r.sector
		want := min(int64(len(p)-done)+pos-start, int64(len(buf)), r.size-start)
		want = (want + r.sector - 1) / r.sector * r.sector
		// A shadow copy can report a read as complete without filling every
		// range of it, which leaves whatever the pooled buffer held before.
		clear(buf[:want])
		n, err := r.f.ReadAt(buf[:want], start)
		skip := int(pos - start)
		if n <= skip {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return done, err
		}
		done += copy(p[done:], buf[skip:n])
		if err != nil && done < len(p) {
			return done, err
		}
	}
	return done, nil
}

func (r *sectorReader) Close() error { return r.f.Close() }

// lockVolume keeps every other writer off the volume at path until the
// function it returns runs.
func lockVolume(path string) (func(), error) {
	h, err := openDevice(path, windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
	if err != nil {
		return nil, err
	}
	var k uint32
	if err := windows.DeviceIoControl(h, fsctlLockVolume, nil, 0, nil, 0, &k, nil); err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return func() {
		_ = windows.DeviceIoControl(h, fsctlUnlockVolume, nil, 0, nil, 0, &k, nil)
		_ = windows.CloseHandle(h)
	}, nil
}
