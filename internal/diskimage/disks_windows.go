package diskimage

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

var guidDevinterfaceDisk = windows.GUID{Data1: 0x53f56307, Data2: 0xb6bf, Data3: 0x11d0, Data4: [8]byte{0x94, 0xf2, 0x00, 0xa0, 0xc9, 0x1e, 0xfb, 0x8b}}

// diskInfo is a disk as Windows numbers it, with the identity it reports.
type diskInfo struct {
	number   int
	iface    string
	identity Identity
}

// listDisks returns every disk Windows has present, by device number.
func listDisks() ([]diskInfo, error) {
	const presentOnly = 0
	ifaces, err := windows.CM_Get_Device_Interface_List("", &guidDevinterfaceDisk, presentOnly)
	if err != nil {
		return nil, fmt.Errorf("list disks: %w", err)
	}
	var out []diskInfo
	for _, iface := range ifaces {
		n, err := deviceNumber(iface)
		if err != nil {
			continue
		}
		id, err := identify(n)
		if err != nil {
			continue
		}
		out = append(out, diskInfo{number: n, iface: iface, identity: id})
	}
	slices.SortFunc(out, func(a, b diskInfo) int { return a.number - b.number })
	return out, nil
}

func deviceNumber(path string) (int, error) {
	h, err := openDevice(path, 0, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only query handle
	out, err := ioctl(h, ioctlStorageGetDeviceNumber, nil, 12)
	if err != nil {
		return 0, err
	}
	return int(le.Uint32(out[4:8])), nil
}

// identify reads what tells disk n apart: serial, model, bus, partition
// table ID, size and sector sizes.
func identify(n int) (Identity, error) {
	h, err := openDevice(physicalDrive(n), 0, 0)
	if err != nil {
		return Identity{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only query handle
	return identifyHandle(h)
}

func identifyHandle(h windows.Handle) (Identity, error) {
	var id Identity
	geo, err := ioctl(h, ioctlDiskGetDriveGeometryEx, nil, 256)
	if err != nil {
		return id, fmt.Errorf("disk geometry: %w", err)
	}
	id.Sector = int(le.Uint32(geo[20:24]))
	id.Size = i64(geo[24:32])
	id.PhysSector = id.Sector
	query := make([]byte, 12)
	if desc, err := ioctl(h, ioctlStorageQueryProperty, query, 1024); err == nil {
		id.Serial, id.Model, id.Bus = parseDeviceDescriptor(desc)
	}
	const storageAccessAlignmentProperty = 6
	le.PutUint32(query, storageAccessAlignmentProperty)
	if a, err := ioctl(h, ioctlStorageQueryProperty, query, 28); err == nil && len(a) >= 24 {
		if phys := int(le.Uint32(a[20:24])); phys > 0 {
			id.PhysSector = phys
		}
	}
	if lay, err := ioctl(h, ioctlDiskGetDriveLayoutEx, nil, 48+128*144); err == nil {
		if d, err := parseDriveLayout(lay); err == nil {
			id.GUID = d.guid
		}
	}
	return id, nil
}

// sameDisk says whether a disk found now is the one a disk set names. The
// partition table ID decides when both have one, else serial and model.
// The size has to match either way.
func sameDisk(want, got Identity) bool {
	if want.Size != got.Size {
		return false
	}
	if want.GUID != "" && got.GUID != "" {
		return strings.EqualFold(want.GUID, got.GUID)
	}
	return want.Serial != "" && want.Serial == got.Serial && want.Model == got.Model
}

func findDisk(disks []diskInfo, want Identity) (diskInfo, error) {
	var hits []diskInfo
	for _, d := range disks {
		if sameDisk(want, d.identity) {
			hits = append(hits, d)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return diskInfo{}, fmt.Errorf("the disk %s isn't connected", describe(want))
	}
	return diskInfo{}, fmt.Errorf("more than one connected disk looks like %s", describe(want))
}

func describe(id Identity) string {
	name := id.Model
	if name == "" {
		name = "disk"
	}
	return fmt.Sprintf("%s (%s)", name, sizeText(id.Size))
}

func sizeText(n int64) string {
	switch {
	case n >= 1000<<30:
		return fmt.Sprintf("%.1f TB", float64(n)/(1<<40))
	case n >= 10<<30:
		return fmt.Sprintf("%.0f GB", float64(n)/(1<<30))
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

// volume is a mounted volume that lies on one of the disks being imaged.
type volume struct {
	path   string // \\?\Volume{...}\
	disk   int
	start  int64
	size   int64
	fs     string
	label  string
	serial uint32
	mounts []string
}

// device is the volume's path without the trailing backslash, the form
// CreateFile opens as the volume itself.
func (v volume) device() string { return strings.TrimSuffix(v.path, `\`) }

// volumesOn lists the volumes whose extents lie on the given disks. A volume
// that spans disks refuses the whole set, since an image of one disk can't
// hold it.
func volumesOn(disks map[int]bool) ([]volume, error) {
	buf := make([]uint16, windows.MAX_PATH)
	h, err := windows.FindFirstVolume(&buf[0], windows.MAX_PATH)
	if err != nil {
		return nil, fmt.Errorf("list volumes: %w", err)
	}
	defer windows.FindVolumeClose(h) //nolint:errcheck // enumeration handle
	var out []volume
	for {
		path := windows.UTF16ToString(buf)
		v, err := describeVolume(path)
		if err == nil && len(v) > 0 {
			on := 0
			for _, e := range v {
				if disks[e.disk] {
					on++
				}
			}
			if on > 0 && on < len(v) || on > 1 {
				return nil, errUnsupported("a volume on this disk spans more than one disk, and BombVault can only image volumes that sit on a single disk")
			}
			if on == 1 {
				out = append(out, volumeAt(path, v[0]))
			}
		}
		if err := windows.FindNextVolume(h, &buf[0], windows.MAX_PATH); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				return out, nil
			}
			return nil, fmt.Errorf("list volumes: %w", err)
		}
	}
}

func describeVolume(path string) ([]diskExtent, error) {
	h, err := openDevice(strings.TrimSuffix(path, `\`), 0, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // read-only query handle
	out, err := ioctl(h, ioctlVolumeGetVolumeDiskExtent, nil, 8+24*4)
	if err != nil {
		return nil, err
	}
	return parseDiskExtents(out), nil
}

func volumeAt(path string, e diskExtent) volume {
	v := volume{path: path, disk: e.disk, start: e.start, size: e.size}
	p, _ := windows.UTF16PtrFromString(path)
	label := make([]uint16, windows.MAX_PATH+1)
	fs := make([]uint16, windows.MAX_PATH+1)
	if windows.GetVolumeInformation(p, &label[0], windows.MAX_PATH+1, &v.serial, nil, nil, &fs[0], windows.MAX_PATH+1) == nil {
		v.label = windows.UTF16ToString(label)
		v.fs = fsName(windows.UTF16ToString(fs))
	}
	const namesLen = 4096
	names := make([]uint16, namesLen)
	var n uint32
	if windows.GetVolumePathNamesForVolumeName(p, &names[0], namesLen, &n) == nil {
		v.mounts = splitMulti(names[:n])
	}
	return v
}

// splitMulti splits a list of strings that each end in a zero.
func splitMulti(u []uint16) []string {
	var out []string
	start := 0
	for i, c := range u {
		if c == 0 {
			if i > start {
				out = append(out, windows.UTF16ToString(u[start:i]))
			}
			start = i + 1
		}
	}
	return out
}

// systemVolume is the volume that holds the running Windows.
func systemVolume() (string, error) {
	dir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return "", err
	}
	return volumeOfPath(filepath.VolumeName(dir) + `\`)
}

func volumeOfPath(mount string) (string, error) {
	p, err := windows.UTF16PtrFromString(mount)
	if err != nil {
		return "", err
	}
	const bufLen = 64
	buf := make([]uint16, bufLen)
	if err := windows.GetVolumeNameForVolumeMountPoint(p, &buf[0], bufLen); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf), nil
}
