package api

import (
	"bufio"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// mountinfoPath is a var so tests can point it at a fixture. Host Data is
// mounted with slave propagation, so a disk the host mounts after Docker starts
// still shows up in this table.
var mountinfoPath = "/proc/self/mountinfo"

// destinationMounted reports whether a local repo sits on a mount of its own
// below HostMountRoot. Stat or a test write cannot answer that, because an
// unmounted mountpoint directory is usually still writable.
//
// A mount point counts when it is the repo or one of its ancestors and lies
// strictly below HostMountRoot. "/" and the host bind at HostMountRoot are
// always in the table and would make every repo look mounted. With
// HostMountRoot=/host/user:
//   - a disk mounted at /host/user/disks/X: a repo below it is mounted
//   - an unmounted share: only "/" and /host/user are listed, so not mounted
//   - a repo at /host/user/bombvault: the nearest mount is the host bind, so
//     it is treated as not mounted, which errs on the safe side
//   - a tmpfs or ramfs, such as the small one Unassigned Devices keeps at
//     /mnt/disks so that a disk which did not mount cannot fill RAM, is no
//     storage and does not count
//
// Only HostMountRoot is consulted, so this works both when HostSourceRoot is
// translated (Unraid: /mnt becomes /host/user) and when the two are the same
// path, such as /data. HostMountRoot "/" is not supported.
//
// Remote repos report false. So does any error reading the mount table, which
// keeps a not-mounted marker from being cleared on uncertainty.
func (s *Service) destinationMounted(repo string) bool {
	if restic.IsRemoteRepo(repo) {
		return false
	}
	mounts, ok := mountTable()
	if !ok {
		return false
	}
	_, on := s.storageMountOf(mounts, repo)
	return on
}

// storageMountOf returns the deepest mount below HostMountRoot that holds p
// and is real storage, not a tmpfs or ramfs.
func (s *Service) storageMountOf(mounts map[string]string, p string) (string, bool) {
	// Mount records use forward slashes, so both paths are normalised the same
	// way.
	root := path.Clean(filepath.ToSlash(s.cfg.HostMountRoot))
	for q := path.Clean(filepath.ToSlash(p)); isStrictSubpath(root, q); q = path.Dir(q) {
		if fsType, ok := mounts[q]; ok && !inMemoryFS(fsType) {
			return q, true
		}
	}
	return "", false
}

// inMemoryFS reports whether a filesystem type keeps its files in RAM.
func inMemoryFS(fsType string) bool {
	return fsType == "tmpfs" || fsType == "ramfs"
}

// restoreTargetMounted is destinationMounted for a folder a cross-instance
// restore writes into. On a plain Docker host the Host Data bind at
// HostMountRoot is the storage itself, so a folder below it counts as long as
// that bind is mounted. On Unraid the bind is /mnt, where a folder outside a
// mounted share lives in RAM, so there only a mount below the root counts. A
// computer or a phone keeps no share in RAM, so any folder it can write to
// will do.
func (s *Service) restoreTargetMounted(p string) bool {
	if k := s.platformFn().Kind(); k == platform.KindDesktop || k == platform.KindAndroid || s.destinationMounted(p) {
		return true
	}
	if s.platformFn().Kind() != platform.KindGeneric {
		return false
	}
	mounts, ok := mountTable()
	if !ok {
		return false
	}
	root := path.Clean(filepath.ToSlash(s.cfg.HostMountRoot))
	_, bound := mounts[root]
	return bound && isStrictSubpath(root, path.Clean(filepath.ToSlash(p)))
}

// inHostMemory reports whether a folder would land in the host's RAM: on Unraid
// the Host Data bind is /mnt, which lives in memory, so a folder on no mount below
// it is a pool that is down. An existing repository there proves nothing, since
// it is what an earlier write into that folder left behind. Any other bind, a
// host that keeps its data on the bind itself, and a mount table that cannot be
// read leave the answer at no.
func (s *Service) inHostMemory(p string) bool {
	if restic.IsRemoteRepo(p) || path.Clean(s.cfg.HostSourceRoot) != "/mnt" {
		return false
	}
	mounts, ok := mountTable()
	if !ok {
		return false
	}
	if _, bound := mounts[path.Clean(filepath.ToSlash(s.cfg.HostMountRoot))]; !bound {
		return false
	}
	if _, on := s.storageMountOf(mounts, p); on {
		return false
	}
	return s.platformFn().Kind() == platform.KindUnraid
}

// errRepoInHostMemory refuses a repository inHostMemory answers yes for. It is a
// not-mounted refusal, with the reason the person can act on.
type errRepoInHostMemory struct{}

func (errRepoInHostMemory) Error() string {
	return "this folder is on no mounted pool or share, so a backup there would be written into the host's memory. Mount the pool and back up again"
}

func (errRepoInHostMemory) Is(target error) bool { return target == ErrBackupPathNotMounted }

// folderOnStorage is the check guardRestoreFolder makes. The test binary
// swaps it, because its temp folders lie on no mount of their own.
var folderOnStorage = (*Service).restoreTargetMounted

// guardRestoreFolder refuses a folder a restore writes into that is not on a
// mounted pool or share. On Unraid such a folder lives in RAM: the restore
// reports success, a large one runs the host out of memory, and the files are
// gone after a reboot or hidden under the disk once it is mounted again.
func (s *Service) guardRestoreFolder(target string) error {
	if folderOnStorage(s, target) {
		return nil
	}
	return destinationRefusal("%s is not on a mounted pool or share, so a restore there would be written into the host's memory. Pick a folder on real storage", s.toHostPath(target))
}

// guardDrillFolder is guardRestoreFolder for a throwaway sandbox that is
// deleted again. Without a Host Data bind on a plain container host the folder
// is scratch space in the container's own storage, which is disk and not RAM,
// and nothing outside the container needs to reach it.
func (s *Service) guardDrillFolder(target string) error {
	err := s.guardRestoreFolder(target)
	if err != nil && s.withoutHostData() {
		return nil
	}
	return err
}

// withoutHostData reports whether this is a plain container host whose mount
// table shows no Host Data bind, as in a rootless Podman container started
// without one.
func (s *Service) withoutHostData() bool {
	if s.platformFn().Kind() != platform.KindGeneric {
		return false
	}
	_, readable := mountTable()
	return readable && !s.hostDataMounted()
}

// hostDataMounted reports whether the Host Data bind at HostMountRoot is in
// the mount table.
func (s *Service) hostDataMounted() bool {
	mounts, ok := mountTable()
	if !ok {
		return false
	}
	_, bound := mounts[path.Clean(filepath.ToSlash(s.cfg.HostMountRoot))]
	return bound
}

// mountTable reads the mount table as mount point to filesystem type; false
// means it could not be read.
func mountTable() (map[string]string, bool) {
	f, err := os.Open(mountinfoPath) //nolint:gosec // G304: mountinfoPath is a fixed package var (/proc/self/mountinfo), overridden only by tests
	if err != nil {
		return nil, false
	}
	defer f.Close() //nolint:errcheck // read-only handle
	return parseMounts(f), true
}

// isStrictSubpath reports whether p lies below root and is not root itself.
// Both paths must already be cleaned.
func isStrictSubpath(root, p string) bool {
	if p == root {
		return false
	}
	prefix := root
	if prefix != "/" {
		prefix += "/"
	}
	return strings.HasPrefix(p, prefix)
}

// parseMounts returns the mount points in mountinfo records read from r with
// their filesystem types, empty for a record without one. Malformed lines are
// skipped.
func parseMounts(r io.Reader) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		left, right, _ := strings.Cut(sc.Text(), " - ")
		fields := strings.Fields(left)
		// id, parent, major:minor, root, mount point, options, ...
		if len(fields) < 5 {
			continue
		}
		fsType := ""
		if rest := strings.Fields(right); len(rest) > 0 {
			fsType = rest[0]
		}
		out[path.Clean(unescapeOctal(fields[4]))] = fsType
	}
	return out
}

// unescapeOctal decodes the \NNN escapes the kernel writes into mountinfo
// paths for space, tab, newline and backslash.
func unescapeOctal(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) &&
			s[i+1] >= '0' && s[i+1] <= '7' &&
			s[i+2] >= '0' && s[i+2] <= '7' &&
			s[i+3] >= '0' && s[i+3] <= '7' {
			b.WriteByte((s[i+1]-'0')<<6 | (s[i+2]-'0')<<3 | (s[i+3] - '0'))
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// zfsPoolAt returns the ZFS pool that holds path, read from mountinfo records.
//
// Every dataset of a pool is a filesystem of its own with its own device
// number while they all draw on the same free space, so keying a volume by the
// device would split one pool into as many volumes as it has datasets. The
// pool is the part of the mount source before the first slash.
func zfsPoolAt(r io.Reader, target string) (string, bool) {
	clean := strings.TrimRight(path.Clean(filepath.ToSlash(target)), "/")
	pool, deepest := "", -1
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		left, right, ok := strings.Cut(sc.Text(), " - ")
		if !ok {
			continue
		}
		fields, rest := strings.Fields(left), strings.Fields(right)
		if len(fields) < 5 || len(rest) < 2 || rest[0] != "zfs" {
			continue
		}
		point := strings.TrimRight(path.Clean(unescapeOctal(fields[4])), "/")
		if len(point) <= deepest || (clean != point && !strings.HasPrefix(clean, point+"/")) {
			continue
		}
		pool, deepest = strings.Split(unescapeOctal(rest[1]), "/")[0], len(point)
	}
	return pool, pool != ""
}

// fsTypeAt returns the filesystem type of the deepest mount that holds target,
// read from mountinfo records, such as "cifs" for an SMB share.
func fsTypeAt(r io.Reader, target string) string {
	clean := strings.TrimRight(path.Clean(filepath.ToSlash(target)), "/")
	fsType, deepest := "", -1
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		left, right, ok := strings.Cut(sc.Text(), " - ")
		if !ok {
			continue
		}
		fields, rest := strings.Fields(left), strings.Fields(right)
		if len(fields) < 5 || len(rest) < 1 {
			continue
		}
		point := strings.TrimRight(path.Clean(unescapeOctal(fields[4])), "/")
		if len(point) <= deepest || (clean != point && point != "" && !strings.HasPrefix(clean, point+"/")) {
			continue
		}
		fsType, deepest = rest[0], len(point)
	}
	return fsType
}

// volumeSource names what measured a local repository's volume. A share
// mounted over the network reports the server's free space through statfs, and
// naming it tells a reader the figure is the share's, not a local disk's.
func volumeSource(fsType string) string {
	switch fsType {
	case "cifs", "smb3", "smbfs":
		return "smb"
	case "nfs", "nfs4":
		return "nfs"
	}
	return "statfs"
}
