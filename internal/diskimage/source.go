// Package diskimage backs up whole disks into the segment layout that
// changed-block VM backups use, and writes them back onto a disk.
package diskimage

import (
	"context"
	"io"

	"github.com/junkerderprovinz/bombvault/internal/backup"
)

// Range is a byte range in disk offsets.
type Range = backup.Range

// Identity tells two disks apart across runs and machines. Serial and Model
// come from the device; GUID is the GPT disk GUID or the MBR signature as hex.
type Identity struct {
	Serial     string `json:"serial"`
	Model      string `json:"model"`
	Bus        string `json:"bus"`
	GUID       string `json:"guid"`
	Size       int64  `json:"size"`
	Sector     int    `json:"sector"`
	PhysSector int    `json:"physSector"`
}

// Partition is one entry of a disk's partition table. Role is one of the
// Role constants, FS the file system as the source detected it ("ntfs",
// "vfat", "ext4", "luks", "lvm", "" when unknown). Mount is where the running
// system has it, such as "C:" or "/home", and Used the bytes it holds in use;
// a backup fills Used from the used ranges when the source leaves it zero.
type Partition struct {
	Index     int    `json:"index"`
	Start     int64  `json:"start"`
	Size      int64  `json:"size"`
	Type      string `json:"type"`
	GUID      string `json:"guid"`
	Name      string `json:"name"`
	Attrs     uint64 `json:"attrs"`
	FS        string `json:"fs"`
	FSUUID    string `json:"fsUUID"`
	Label     string `json:"label"`
	Role      string `json:"role"`
	BitLocker bool   `json:"bitlocker"`
	Mount     string `json:"mount,omitempty"`
	Used      int64  `json:"used,omitempty"`
}

// Partition roles a restore treats differently.
const (
	RoleSystem   = "system"
	RoleESP      = "esp"
	RoleMSR      = "msr"
	RoleRecovery = "recovery"
	RoleBIOSBoot = "biosboot"
	RoleSwap     = "swap"
	RoleData     = "data"
)

// Layout is what a restore needs to recreate a disk before any data goes
// back: the raw regions that hold the partition table and the table parsed.
// Head is the start of the disk (LBA 0 to 33, or the first MiB for MBR),
// Tail the last 33 sectors of a GPT disk.
type Layout struct {
	Identity   Identity    `json:"identity"`
	Scheme     string      `json:"scheme"`
	Head       []byte      `json:"-"`
	Tail       []byte      `json:"-"`
	Partitions []Partition `json:"partitions"`
	// System records what boot repair and the restore warnings need, such as
	// "windows.build", "firmware", "secureboot" or "linux.distro".
	System map[string]string `json:"system,omitempty"`
	// Files are records a source keeps beside the table, by slash-separated
	// name, such as an sfdisk dump, LVM metadata or a LUKS header. They are
	// stored under layout/ inside the repository and nowhere else.
	Files map[string][]byte `json:"-"`
}

// Disk is one disk frozen at a point in time: a shadow set on Windows, a
// snapshot or an unmounted disk elsewhere. Reads past Used ranges return
// zeros or stale data; the core never stores them.
type Disk interface {
	io.ReaderAt
	Layout() Layout
	// Used lists the byte ranges that hold data, in disk offsets, sorted and
	// not overlapping. Areas the source cannot judge are listed whole.
	Used(ctx context.Context) ([]Range, error)
	Close() error
}

// Source opens the disks of a disk set for one run. Every Disk it returns
// shows the same moment; closing them all releases that moment. Open returns
// one Disk for each identity, in order, and after them any disk that lives
// inside those, such as a ZFS volume of a pool on them; each of those is
// imaged under a key made from its own identity.
type Source interface {
	List(ctx context.Context) ([]Identity, error)
	Open(ctx context.Context, disks []Identity) ([]Disk, error)
}

// Target is a disk a restore writes to. The core writes Head and Tail first,
// then the segments, and calls Sync before it reports success.
type Target interface {
	io.WriterAt
	Identity() Identity
	Sync() error
	Close() error
}

// FileSystemGrower is a Target that can make the file system of a partition
// fill it. A restore calls it after Sync for each partition it made bigger,
// with the partition where it lies now. ErrGrowUnsafe in the error says the
// file system was left alone on purpose, such as an encrypted one.
type FileSystemGrower interface {
	GrowFileSystem(ctx context.Context, p Partition) error
}

// PartitionLocker is a Target that takes a partition away from the running
// system before a restore writes into it, so nothing else writes there or
// keeps stale data cached. The restore calls unlock once it has synced,
// whether the writing worked or not.
type PartitionLocker interface {
	LockPartition(ctx context.Context, p Partition) (unlock func() error, err error)
}
