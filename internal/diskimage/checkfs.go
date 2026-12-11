package diskimage

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
)

// Problems a check can find, as CheckFailure.Problem.
const (
	ProblemDamaged   = "damaged"
	ProblemFileTable = "file-table"
	ProblemRegistry  = "registry"
	ProblemBootFiles = "boot-files"
	ProblemFstab     = "fstab"
	ProblemKernel    = "kernel"
	ProblemFileSet   = "file-set"
)

// CheckFailure is a problem a check found in an image, with the partition,
// file or fstab entry it found it at as Subject.
type CheckFailure struct {
	Problem string
	Subject string
	msg     string
}

func (f *CheckFailure) Error() string { return f.msg }

func checkFailure(problem, subject, format string, args ...any) *CheckFailure {
	return &CheckFailure{Problem: problem, Subject: subject, msg: fmt.Sprintf(format, args...)}
}

// systemHive is where Windows keeps the registry hive it starts with.
const systemHive = "Windows/System32/config/SYSTEM"

// fstabLimit caps how much of an fstab a check reads.
const fstabLimit = 1 << 20

// fsID is what fstab can name a file system by.
type fsID struct {
	kind, uuid, label string
	part              Partition
	disk              string
	// files holds the file system when the image keeps it as files.
	files *SnapshotFiles
}

// identify reads the kind, UUID and label of the file system in a
// partition, in the form fstab writes them. The kind is empty when it is not
// one fstab names by UUID.
func identify(r io.ReaderAt, p Partition) fsID {
	id := fsID{part: p}
	head := make([]byte, 0x10200)
	n, _ := r.ReadAt(head[:min(int64(len(head)), p.Size)], p.Start)
	head = head[:n]
	at := func(off, l int) []byte {
		if off+l > len(head) {
			return nil
		}
		return head[off : off+l]
	}
	if v, err := OpenExt4(r, p.Start, p.Size); err == nil {
		id.kind, id.uuid, id.label = "ext4", v.UUID(), v.Label()
		return id
	}
	if b := at(3, 8); string(b) == "NTFS    " {
		id.kind, id.uuid = "ntfs", fmt.Sprintf("%016X", binary.LittleEndian.Uint64(at(0x48, 8)))
		return id
	}
	if b := at(0, 512); b != nil && b[510] == 0x55 && b[511] == 0xAA {
		serial, label := 0x27, 0x2B
		if string(b[0x52:0x57]) == "FAT32" {
			serial, label = 0x43, 0x47
		}
		if string(b[0x36:0x39]) == "FAT" || serial == 0x43 {
			s := binary.LittleEndian.Uint32(b[serial:])
			id.kind, id.uuid = "vfat", fmt.Sprintf("%04X-%04X", s>>16, s&0xFFFF)
			if l := strings.TrimSpace(string(b[label : label+11])); l != "NO NAME" {
				id.label = l
			}
			return id
		}
	}
	for _, page := range []int{4096, 8192, 16384, 65536} {
		if string(at(page-10, 10)) == "SWAPSPACE2" {
			id.kind, id.uuid, id.label = "swap", formatUUID(at(0x40C, 16)), cString(at(0x41C, 16))
			return id
		}
	}
	if string(at(0, 4)) == "XFSB" {
		id.kind, id.uuid, id.label = "xfs", formatUUID(at(32, 16)), cString(at(108, 12))
		return id
	}
	if string(at(0x10040, 8)) == "_BHRfS_M" {
		label := make([]byte, 256)
		_, _ = r.ReadAt(label, p.Start+0x1012B)
		id.kind, id.uuid, id.label = "btrfs", formatUUID(at(0x10020, 16)), cString(label)
	}
	return id
}

// checkWindows reads the file table of every NTFS volume of a disk and the
// registry of each one that holds Windows. It returns how many file tables
// it read and whether it found a registry.
func checkWindows(r io.ReaderAt, vols []fsID) (int, bool, error) {
	tables, registry := 0, false
	for _, id := range vols {
		if id.kind != "ntfs" {
			continue
		}
		subject := fmt.Sprintf("p%d", id.part.Index)
		v, err := OpenVolume(r, id.part.Start, id.part.Size)
		if err == nil {
			_, _, err = v.List("", "", 1)
		}
		if err != nil {
			return 0, false, checkFailure(ProblemFileTable, subject, "the file table of the NTFS volume on partition %d cannot be read: %v", id.part.Index, err)
		}
		tables++
		if _, _, err := v.List("Windows/System32", "", 1); err != nil {
			continue
		}
		f, _, err := v.Open(systemHive)
		if err != nil {
			return 0, false, checkFailure(ProblemRegistry, subject, "the Windows on partition %d has no system registry: %v", id.part.Index, err)
		}
		head := make([]byte, 512)
		if _, err := io.ReadFull(f, head); err != nil || !validHive(head) {
			return 0, false, checkFailure(ProblemRegistry, subject, "the system registry of the Windows on partition %d is damaged", id.part.Index)
		}
		registry = true
	}
	return tables, registry, nil
}

// validHive reports whether b starts with a registry hive's base block whose
// checksum, the XOR of its first 127 words, matches.
func validHive(b []byte) bool {
	if len(b) < 512 || string(b[:4]) != "regf" {
		return false
	}
	var sum uint32
	for i := 0; i < 508; i += 4 {
		sum ^= binary.LittleEndian.Uint32(b[i:])
	}
	switch sum {
	case 0:
		sum = 1
	case 0xFFFFFFFF:
		sum = 0xFFFFFFFE
	}
	return sum == binary.LittleEndian.Uint32(b[508:])
}

// linuxRoot is an ext4 volume of an image that holds an fstab.
type linuxRoot struct {
	disk int
	vol  interface {
		Names(p string) ([]string, error)
	}
	fstab []byte
}

// fstabEntry is a line of an fstab a check can follow.
type fstabEntry struct {
	spec, mount, kind string
}

// fstabEntries are the lines of an fstab that name a file system by UUID,
// label or partition and that the system needs to start: entries marked
// noauto or nofail are left out.
func fstabEntries(b []byte) []fstabEntry {
	var out []fstabEntry
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) > 3 && slices.ContainsFunc(strings.Split(f[3], ","), func(o string) bool { return o == "noauto" || o == "nofail" }) {
			continue
		}
		spec := f[0]
		for prefix, tag := range map[string]string{"/dev/disk/by-uuid/": "UUID=", "/dev/disk/by-label/": "LABEL=", "/dev/disk/by-partuuid/": "PARTUUID=", "/dev/disk/by-partlabel/": "PARTLABEL="} {
			if rest, ok := strings.CutPrefix(spec, prefix); ok {
				spec = tag + rest
			}
		}
		if _, value, ok := strings.Cut(spec, "="); !ok || value == "" {
			continue
		}
		out = append(out, fstabEntry{spec: spec, mount: f[1], kind: f[2]})
	}
	return out
}

// resolve finds the file system an fstab spec names among ids.
func resolve(spec string, ids []fsID) (fsID, bool) {
	tag, value, _ := strings.Cut(spec, "=")
	value = strings.Trim(value, `"`)
	i := slices.IndexFunc(ids, func(id fsID) bool {
		switch tag {
		case "UUID":
			return id.kind != "" && strings.EqualFold(id.uuid, value)
		case "LABEL":
			return id.kind != "" && id.label == value
		case "PARTUUID":
			return strings.EqualFold(id.part.GUID, value)
		case "PARTLABEL":
			return id.part.Name == value
		}
		return false
	})
	if i < 0 {
		return fsID{}, false
	}
	return ids[i], true
}

// checkLinux follows the fstab of root: every entry the system needs to
// start must name a file system of the image, and its boot folder must hold
// a kernel with a matching initramfs. An entry may stay unfound when the
// image has partitions whose file systems the check cannot read, such as
// LVM or LUKS, since it could live inside them. It returns how many entries
// it found and the kernel's version, empty when /boot lies on a file system
// it cannot read.
func checkLinux(root linuxRoot, ids []fsID, open func(disk string) (io.ReaderAt, error)) (int, string, error) {
	blind := slices.ContainsFunc(ids, func(id fsID) bool {
		return id.kind == "" && id.part.Role != RoleMSR && id.part.Role != RoleBIOSBoot
	})
	found := 0
	var boot *fsID
	for _, e := range fstabEntries(root.fstab) {
		id, ok := resolve(e.spec, ids)
		if !ok {
			if blind {
				continue
			}
			return 0, "", checkFailure(ProblemFstab, e.spec, "fstab mounts %s from %s, and no file system of the image has that", e.mount, e.spec)
		}
		found++
		if e.mount == "/boot" {
			boot = &id
		}
	}
	names, err := root.vol.Names("/boot")
	if boot != nil {
		names, err = bootNames(*boot, open)
		if errors.Is(err, errUnreadableBoot) {
			return found, "", nil
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, "", err
	}
	kernel, err := matchKernel(names)
	if err != nil {
		return 0, "", err
	}
	return found, kernel, nil
}

var errUnreadableBoot = errors.New("the boot partition has a file system the check cannot read")

// bootNames lists the root folder of a separate boot partition.
func bootNames(id fsID, open func(disk string) (io.ReaderAt, error)) ([]string, error) {
	if id.files != nil {
		return id.files.Names("/")
	}
	r, err := open(id.disk)
	if err != nil {
		return nil, err
	}
	switch id.kind {
	case "ext4":
		v, err := OpenExt4(r, id.part.Start, id.part.Size)
		if err != nil {
			return nil, err
		}
		return v.Names("/")
	case "vfat":
		v, err := openFAT(r, id.part.Start, id.part.Size)
		if err != nil {
			return nil, err
		}
		return v.list("/")
	}
	return nil, errUnreadableBoot
}

// kernelPrefixes and initramfsNames are how distributions name a kernel of
// version v and the initramfs that goes with it.
var (
	kernelPrefixes = []string{"vmlinuz-", "vmlinux-", "kernel-"}
	initramfsNames = []string{"initrd.img-%s", "initramfs-%s.img", "initrd-%s", "initramfs-%s", "initrd-%s.img"}
)

// matchKernel finds the newest kernel among the names of a boot folder that
// has an initramfs of the same version.
func matchKernel(names []string) (string, error) {
	var versions []string
	for _, n := range names {
		for _, p := range kernelPrefixes {
			if v, ok := strings.CutPrefix(n, p); ok && v != "" {
				versions = append(versions, v)
			}
		}
	}
	if len(versions) == 0 {
		return "", checkFailure(ProblemKernel, "", "the boot folder holds no kernel")
	}
	slices.Sort(versions)
	for _, v := range slices.Backward(versions) {
		for _, f := range initramfsNames {
			if slices.Contains(names, fmt.Sprintf(f, v)) {
				return v, nil
			}
		}
	}
	newest := versions[len(versions)-1]
	return "", checkFailure(ProblemKernel, newest, "kernel %s has no initramfs next to it", newest)
}
