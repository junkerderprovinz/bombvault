package imager

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// snapPrefix starts the name of every logical volume snapshot the helper
// takes, so a sweep never touches anyone else's.
const snapPrefix = "bombvault-snap-"

// btrfsSnapName is the read-only snapshot beside each backed up subvolume.
// Being a subvolume of its own, it stays out of a --one-file-system backup
// of its parent.
const btrfsSnapName = ".bombvault-snapshot"

// zfsSnapName is the recursive snapshot of each pool a run reads its
// datasets from.
const zfsSnapName = "bombvault-image"

// Server answers the requests of one user on the helper's socket.
type Server struct {
	// UID is the only user, apart from root, the helper answers.
	UID     int
	Version string
	// Polkit asks polkit about every connection.
	Polkit bool
	Loops  bool
	Run    linuxdisk.Runner
	Root   fs.FS
	// Restic and Rclone are the root-owned programs a backup runs.
	Restic, Rclone string
	// RunStep runs a step of a restore, or the program itself when nil.
	RunStep func(ctx context.Context, stdin []byte, name string, args ...string) error
	// PartcloneDir holds partclone.<fs>; empty looks on PATH.
	PartcloneDir string
	// WorkDir holds the copies of boot partitions, StateDir the records
	// and the mounts of snapshots.
	WorkDir, StateDir string
	// Idle ends Serve after this long without a connection; 0 never does.
	Idle time.Duration

	mu     sync.Mutex
	active int
}

// Serve answers connections on ln until ctx ends or the helper sat idle.
func (s *Server) Serve(ctx context.Context, ln *net.UnixListener) error {
	s.Sweep(ctx)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		if s.Idle > 0 {
			_ = ln.SetDeadline(time.Now().Add(s.Idle))
		}
		c, err := ln.AcceptUnix()
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				s.mu.Lock()
				busy := s.active > 0
				s.mu.Unlock()
				if busy {
					continue
				}
				return nil
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		s.mu.Lock()
		s.active++
		s.mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				s.mu.Lock()
				s.active--
				s.mu.Unlock()
			}()
			s.handle(ctx, c)
		}()
	}
}

// peer is who is on the other end of a connection.
type peer struct {
	pid, uid, gid int
}

func peerOf(c *net.UnixConn) (peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return peer{}, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return peer{}, err
	}
	if credErr != nil {
		return peer{}, credErr
	}
	return peer{pid: int(cred.Pid), uid: int(cred.Uid), gid: int(cred.Gid)}, nil
}

func (s *Server) handle(ctx context.Context, c *net.UnixConn) {
	defer c.Close() //nolint:errcheck // the peer may be gone already
	cn := conn{c: c}
	p, err := peerOf(c)
	if err == nil && p.uid != s.UID && p.uid != 0 {
		err = fmt.Errorf("user %d may not use the disk image helper", p.uid)
	}
	if err == nil && s.Polkit && p.uid != 0 {
		err = s.authorize(ctx, p)
	}
	if err != nil {
		log.Printf("imager: connection refused: %v", err)
		_ = cn.send(Response{Error: err.Error(), Code: CodeDenied}, nil)
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sess := &session{srv: s, peer: p}
	defer sess.release(context.WithoutCancel(ctx))
	for {
		var req Request
		fds, err := cn.recv(&req)
		if err != nil {
			closeAll(fds)
			if !errClosed(err) {
				log.Printf("imager: %v", err)
			}
			return
		}
		log.Printf("imager: %s start", req.Verb)
		began := time.Now()
		err = sess.do(ctx, cn, req, fds)
		took := time.Since(began).Round(time.Millisecond)
		if err == nil {
			log.Printf("imager: %s done in %s", req.Verb, took)
		} else {
			log.Printf("imager: %s failed after %s: %v", req.Verb, took, err)
			if errClosed(err) {
				return
			}
			var e *Error
			if !errors.As(err, &e) {
				e = &Error{Code: CodeFailed, Msg: err.Error()}
			}
			if err := cn.send(Response{Error: e.Msg, Code: e.Code}, nil); err != nil {
				return
			}
		}
	}
}

// authorize asks polkit whether the peer process may use the helper. The
// policy lets the active session's user through without a prompt.
func (s *Server) authorize(ctx context.Context, p peer) error {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", p.pid))
	if err != nil {
		return err
	}
	start, err := procStart(string(stat))
	if err != nil {
		return err
	}
	subject := fmt.Sprintf("%d,%s,%d", p.pid, start, p.uid)
	if _, err := s.Run(ctx, "pkcheck", "--action-id", Action, "--process", subject); err != nil {
		return fmt.Errorf("polkit did not allow whole-disk backups for this session: %w", err)
	}
	return nil
}

// procStart is the start time field of /proc/<pid>/stat, which follows the
// command name in parentheses that may itself hold spaces.
func procStart(stat string) (string, error) {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return "", errors.New("unreadable process status")
	}
	f := strings.Fields(stat[i+1:])
	// Field 22 counts from the pid; after the name the state is field 3.
	if len(f) < 20 {
		return "", errors.New("short process status")
	}
	return f[19], nil
}

// session is what one connection holds: the snapshots, mounts and copies
// of an open disk set, all released when it ends.
type session struct {
	srv     *Server
	peer    peer
	opened  *Opened
	snaps   map[string]string
	pools   map[string]bool
	undo    []func(context.Context) error
	sources map[string]bool
	// targets are the disks open for a restore, by their names, and
	// written those this session opened for one.
	targets map[string]*os.File
	written map[string]bool
	// attached are the loop devices over image files of the instance.
	attached map[string]bool
}

// do answers req. Of the descriptors fds that came with it, a write takes
// the first as its image, and the rest are closed.
func (x *session) do(ctx context.Context, cn conn, req Request, fds []int) error {
	var img *os.File
	if (req.Verb == VerbWrite || req.Verb == VerbAttach) && len(fds) > 0 {
		img = os.NewFile(uintptr(fds[0]), "image")
		defer img.Close() //nolint:errcheck // read only
		fds = fds[1:]
	}
	closeAll(fds)
	switch req.Verb {
	case VerbHello:
		return cn.send(Response{Hello: &Hello{Protocol: Protocol, Version: x.srv.Version}}, nil)
	case VerbProbe:
		st, err := x.srv.probe(ctx)
		if err != nil {
			return err
		}
		return cn.send(Response{Stack: &st}, nil)
	case VerbOpen:
		return x.open(ctx, cn, req.Disks, req.Mode)
	case VerbMap:
		return x.mapUsed(ctx, cn, req.Device, req.FSType)
	case VerbBackup:
		if req.Backup == nil {
			return &Error{Code: CodeInvalid, Msg: "backup without details"}
		}
		return x.backup(ctx, cn, *req.Backup)
	case VerbRelease:
		x.release(ctx)
		return cn.send(Response{}, nil)
	case VerbWrite:
		return x.writeStick(ctx, cn, req.Device, img)
	case VerbAttach:
		return x.attach(cn, img)
	case VerbTarget:
		return x.openTarget(ctx, cn, req.Device)
	case VerbSync:
		return x.syncTarget(cn, req.Device)
	case VerbRestore:
		if req.Restore == nil {
			return &Error{Code: CodeInvalid, Msg: "restore without details"}
		}
		return x.restore(ctx, cn, *req.Restore)
	case VerbKeys:
		if req.Restore == nil {
			return &Error{Code: CodeInvalid, Msg: "passphrases without an image"}
		}
		return x.checkKeys(ctx, cn, *req.Restore)
	}
	return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("unknown request %q", req.Verb)}
}

func (s *Server) probe(ctx context.Context) (linuxdisk.Stack, error) {
	return linuxdisk.Probe(ctx, s.Run, s.Root, linuxdisk.ProbeOptions{Loops: s.Loops})
}

// open freezes the disk set: records first, while the volume groups hold
// no snapshot of ours, then the snapshots, the mounts of file sets and the
// boot partition copies, and hands over a descriptor for each. A set that
// asks for block mode and can't have it is refused.
func (x *session) open(ctx context.Context, cn conn, disks []string, mode string) error {
	if x.opened != nil {
		return &Error{Code: CodeInvalid, Msg: "a disk set is open already"}
	}
	all, err := x.srv.probe(ctx)
	if err != nil {
		return err
	}
	st, err := all.Select(disks)
	if err != nil {
		return &Error{Code: CodeInvalid, Msg: err.Error()}
	}
	plan := linuxdisk.PlanSet(st)
	if err := blockRefusal(plan, mode); err != nil {
		return err
	}
	if plan.Mode == linuxdisk.ModeFiles {
		for _, f := range plan.Files {
			if f.Via == linuxdisk.ViaLive {
				if busy := packageManagerBusy(); busy != "" {
					return &Error{Code: CodeBusy, Msg: busy + " is installing or updating software right now"}
				}
				break
			}
		}
	}
	var names []string
	var fds []int
	done := false
	defer func() {
		closeAll(fds)
		if !done {
			x.release(context.WithoutCancel(ctx))
		}
	}()
	add := func(name string, fd int) {
		names = append(names, name)
		fds = append(fds, fd)
	}
	recs, err := x.srv.records(ctx, st)
	if err != nil {
		return err
	}
	for _, r := range recs {
		add("file:"+r.name, r.fd)
	}
	x.snaps = map[string]string{}
	x.sources = map[string]bool{}
	for _, sn := range plan.Snapshots {
		dev, err := x.snapshot(ctx, sn)
		if err != nil {
			return err
		}
		x.snaps[sn.Device] = dev
		fd, err := unix.Open(dev, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		add("snapshot:"+sn.Device, fd)
	}
	if plan.Mode == linuxdisk.ModeBlock {
		if err := x.holdArrays(ctx, st); err != nil {
			return err
		}
	}
	opened := &Opened{Stack: st, Plan: plan}
	for _, f := range plan.Files {
		path, err := x.fileSetPath(ctx, st, f)
		if err != nil {
			return err
		}
		opened.Paths = append(opened.Paths, path)
	}
	for _, ds := range plan.Volumes {
		dev, err := x.volumePath(ctx, ds)
		if err != nil {
			return err
		}
		fd, err := unix.Open(dev, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		add("zvol:"+ds, fd)
	}
	for _, name := range plan.Raw {
		d, _ := st.Device(name)
		if len(d.Mounts) == 0 {
			continue
		}
		fd, err := x.srv.stableCopy(ctx, d)
		if err != nil {
			return err
		}
		add("raw:"+name, fd)
	}
	for _, d := range st.Disks() {
		fd, err := unix.Open(d.Path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		add("disk:"+d.Name, fd)
	}
	for _, d := range st.Devices {
		x.sources[d.Name] = true
	}
	x.opened = opened
	done = true
	return cn.send(Response{Open: opened, FDs: names}, fds)
}

// blockRefusal says why a disk set that asks for block images can't have
// one while the system runs.
func blockRefusal(p linuxdisk.Plan, mode string) error {
	if mode != linuxdisk.ModeBlock || p.Mode == linuxdisk.ModeBlock {
		return nil
	}
	why := "A file system of this disk set is mounted and isn't on LVM"
	switch p.Reason {
	case linuxdisk.ReasonNoFreeExtents:
		why = "The volume group of this disk set has no free room for a snapshot"
	case linuxdisk.ReasonZFS:
		why = "This disk set holds a ZFS pool"
	case linuxdisk.ReasonStackedGroup:
		why = "A mounted logical volume of this disk set lies on a RAID array or a LUKS container"
	}
	return &Error{Code: CodeInvalid, Msg: why + ", so BombVault can't take a block image while the system runs. Switch the set to layout and files, or take the image from the rescue stick"}
}

type record struct {
	name string
	fd   int
}

// records collects what a restore rebuilds the stack from: the sfdisk dump
// of each disk, the metadata of each volume group and each LUKS header. Each
// goes to a file in the state folder that is gone from the folder before
// its descriptor leaves.
func (s *Server) records(ctx context.Context, st linuxdisk.Stack) ([]record, error) {
	var out []record
	fail := func(err error) ([]record, error) {
		for _, r := range out {
			_ = unix.Close(r.fd)
		}
		return nil, err
	}
	keep := func(name, path string) error {
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		_ = os.Remove(path)
		if err != nil {
			return err
		}
		out = append(out, record{name: name, fd: fd})
		return nil
	}
	tmp := func() (string, error) {
		f, err := os.CreateTemp(s.StateDir, "record-")
		if err != nil {
			return "", err
		}
		_ = f.Close()
		return f.Name(), nil
	}
	for _, d := range st.Disks() {
		if d.PTType == "" {
			continue
		}
		b, err := s.Run(ctx, "sfdisk", "--dump", d.Path)
		if err != nil {
			return fail(fmt.Errorf("partition table of %s: %w", d.Path, err))
		}
		p, err := tmp()
		if err != nil {
			return fail(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return fail(err)
		}
		if err := keep("sfdisk/"+d.Name+".dump", p); err != nil {
			return fail(err)
		}
	}
	for _, g := range st.Groups {
		p, err := tmp()
		if err != nil {
			return fail(err)
		}
		if _, err := s.Run(ctx, "vgcfgbackup", "-f", p, g.Name); err != nil {
			_ = os.Remove(p)
			return fail(fmt.Errorf("metadata of volume group %s: %w", g.Name, err))
		}
		if err := keep("lvm/"+g.Name+".vg", p); err != nil {
			return fail(err)
		}
	}
	for _, c := range st.Crypts {
		d, _ := st.Device(c.Device)
		p := filepath.Join(s.StateDir, "luks-"+strconv.FormatInt(time.Now().UnixNano(), 36))
		if _, err := s.Run(ctx, "cryptsetup", "luksHeaderBackup", d.Path, "--header-backup-file", p); err != nil {
			_ = os.Remove(p)
			return fail(fmt.Errorf("LUKS header of %s: %w", d.Path, err))
		}
		if err := keep("luks/"+c.UUID+".img", p); err != nil {
			return fail(err)
		}
	}
	return out, nil
}

func (x *session) snapshot(ctx context.Context, sn linuxdisk.SnapshotLV) (string, error) {
	name := snapPrefix + sn.LV
	if _, err := x.srv.Run(ctx, "lvcreate", "--snapshot", "--yes", "--name", name, "--size", strconv.FormatInt(sn.Size, 10)+"b", sn.Group+"/"+sn.LV); err != nil {
		return "", fmt.Errorf("snapshot of %s/%s: %w", sn.Group, sn.LV, err)
	}
	lv := sn.Group + "/" + name
	x.undo = append(x.undo, func(ctx context.Context) error {
		_, err := x.srv.Run(ctx, "lvremove", "--yes", lv)
		return err
	})
	return "/dev/" + lv, nil
}

// arrayCalm is how long an array in use may take to settle clean once its
// resync is frozen.
var arrayCalm = 10 * time.Second

// holdArrays keeps every array of st from writing while its member disks
// are read one after another, so their superblocks agree in the image. An
// array nothing holds open goes read-only; one under a volume group still
// takes writes, so its resync is frozen and it has to settle clean.
func (x *session) holdArrays(ctx context.Context, st linuxdisk.Stack) error {
	for _, a := range st.Arrays {
		d, _ := st.Device(a.Device)
		path := d.Path
		if _, err := x.srv.Run(ctx, "mdadm", "--readonly", path); err == nil {
			x.undo = append(x.undo, func(ctx context.Context) error {
				_, err := x.srv.Run(ctx, "mdadm", "--readwrite", path)
				return err
			})
			continue
		}
		if _, err := x.srv.Run(ctx, "mdadm", "--action=frozen", path); err != nil {
			return fmt.Errorf("freezing %s: %w", path, err)
		}
		x.undo = append(x.undo, func(ctx context.Context) error {
			_, err := x.srv.Run(ctx, "mdadm", "--action=idle", path)
			return err
		})
		if err := x.waitClean(ctx, path); err != nil {
			return err
		}
	}
	return nil
}

// waitClean waits until mdadm reports the array at path clean.
func (x *session) waitClean(ctx context.Context, path string) error {
	until := time.Now().Add(arrayCalm)
	for {
		out, err := x.srv.Run(ctx, "mdadm", "--detail", path)
		if err != nil {
			return err
		}
		if arrayState(out) == "clean" {
			return nil
		}
		if time.Now().After(until) {
			return &Error{Code: CodeBusy, Msg: "The RAID array " + path + " keeps taking writes, so its disks can't be read as one image. Stop what writes to it, or take the image from the rescue stick"}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(arrayCalm / 50):
		}
	}
}

// arrayState is the first word of the State line of mdadm --detail.
func arrayState(detail []byte) string {
	for line := range strings.Lines(string(detail)) {
		k, v, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(k) == "State" {
			first, _, _ := strings.Cut(v, ",")
			return strings.TrimSpace(first)
		}
	}
	return ""
}

// fileSetPath makes the file set f readable as files and says where.
func (x *session) fileSetPath(ctx context.Context, st linuxdisk.Stack, f linuxdisk.FileSet) (string, error) {
	switch f.Via {
	case linuxdisk.ViaBtrfs:
		snap := filepath.Join(f.Target, btrfsSnapName)
		if _, err := os.Stat(snap); err == nil {
			_, _ = x.srv.Run(ctx, "btrfs", "subvolume", "delete", snap)
		}
		if _, err := x.srv.Run(ctx, "btrfs", "subvolume", "snapshot", "-r", f.Target, snap); err != nil {
			return "", fmt.Errorf("btrfs snapshot of %s: %w", f.Target, err)
		}
		x.undo = append(x.undo, func(ctx context.Context) error {
			_, err := x.srv.Run(ctx, "btrfs", "subvolume", "delete", snap)
			return err
		})
		return snap, nil
	case linuxdisk.ViaZFS:
		if err := x.snapshotPool(ctx, f.Device); err != nil {
			return "", err
		}
		// The snapshot is mounted on its own rather than read through
		// .zfs/snapshot: automounting one snapshot from several threads at
		// once, as restic does, can panic the ZFS module.
		mnt := filepath.Join(x.srv.StateDir, "mnt", mountName(f))
		if err := os.MkdirAll(mnt, 0o700); err != nil {
			return "", err
		}
		if _, err := x.srv.Run(ctx, "mount", "-t", "zfs", "-o", "ro", f.Device+"@"+zfsSnapName, mnt); err != nil {
			return "", fmt.Errorf("mount the ZFS snapshot of %s: %w", f.Device, err)
		}
		x.undo = append(x.undo, func(ctx context.Context) error {
			_, err := x.srv.Run(ctx, "umount", mnt)
			return err
		})
		return mnt, nil
	case linuxdisk.ViaLVM:
		dev, ok := x.snaps[f.Device]
		if !ok {
			return "", fmt.Errorf("no snapshot of %s", f.Device)
		}
		mnt := filepath.Join(x.srv.StateDir, "mnt", mountName(f))
		if err := os.MkdirAll(mnt, 0o700); err != nil {
			return "", err
		}
		opts := "ro"
		switch f.FSType {
		case "ext3", "ext4":
			opts = "ro,noload"
		case "xfs":
			opts = "ro,norecovery,nouuid"
		}
		if _, err := x.srv.Run(ctx, "mount", "-t", f.FSType, "-o", opts, dev, mnt); err != nil {
			return "", fmt.Errorf("mount the snapshot of %s: %w", f.Device, err)
		}
		x.undo = append(x.undo, func(ctx context.Context) error {
			_, err := x.srv.Run(ctx, "umount", mnt)
			return err
		})
		return mnt, nil
	}
	return f.Target, nil
}

// snapshotPool takes the recursive snapshot of the pool dataset ds lies
// in, once per session.
func (x *session) snapshotPool(ctx context.Context, ds string) error {
	pool, _, _ := strings.Cut(ds, "/")
	if x.pools[pool] {
		return nil
	}
	// A snapshot left by a run that died goes first.
	_, _ = x.srv.Run(ctx, "zfs", "destroy", "-r", pool+"@"+zfsSnapName)
	if _, err := x.srv.Run(ctx, "zfs", "snapshot", "-r", pool+"@"+zfsSnapName); err != nil {
		return fmt.Errorf("ZFS snapshot of %s: %w", pool, err)
	}
	if x.pools == nil {
		x.pools = map[string]bool{}
	}
	x.pools[pool] = true
	x.undo = append(x.undo, func(ctx context.Context) error {
		return x.srv.destroyZFSSnapshot(ctx, pool)
	})
	return nil
}

// volumePath clones the snapshot of the ZFS volume ds and returns the
// clone's device. A snapshot has no device of its own unless snapdev is
// set on the volume, and volmode=dev keeps the kernel from reading a
// partition table inside it.
func (x *session) volumePath(ctx context.Context, ds string) (string, error) {
	if err := x.snapshotPool(ctx, ds); err != nil {
		return "", err
	}
	clone := ds + "-" + zfsSnapName
	if _, err := x.srv.Run(ctx, "zfs", "clone", "-o", "readonly=on", "-o", "volmode=dev", ds+"@"+zfsSnapName, clone); err != nil {
		return "", fmt.Errorf("clone the ZFS snapshot of %s: %w", ds, err)
	}
	x.undo = append(x.undo, func(ctx context.Context) error {
		_, err := x.srv.Run(ctx, "zfs", "destroy", clone)
		return err
	})
	dev := "/dev/zvol/" + clone
	if _, err := x.srv.Run(ctx, "udevadm", "wait", "--settle", "--timeout=60", dev); err != nil {
		return "", fmt.Errorf("the device of %s did not show up: %w", ds, err)
	}
	return dev, nil
}

// mountName is a folder name for a file set that stays the same from run
// to run, so restic finds its parent snapshot by path.
func mountName(f linuxdisk.FileSet) string {
	if f.UUID != "" {
		return f.UUID
	}
	return strings.ReplaceAll(f.Device, "/", "_")
}

// stableCopy copies a mounted boot partition to an unlinked file and reads
// the partition again to make sure nothing wrote to it meanwhile.
func (s *Server) stableCopy(ctx context.Context, d linuxdisk.Device) (int, error) {
	for range 3 {
		if err := ctx.Err(); err != nil {
			return -1, err
		}
		fd, sum, err := s.copyOnce(d)
		if err != nil {
			return -1, err
		}
		again, err := hashDevice(d.Path)
		if err != nil {
			_ = unix.Close(fd)
			return -1, err
		}
		if again == sum {
			return fd, nil
		}
		_ = unix.Close(fd)
	}
	return -1, &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s kept changing while it was read, please try again in a moment", d.Path)}
}

func (s *Server) copyOnce(d linuxdisk.Device) (int, [32]byte, error) {
	var sum [32]byte
	src, err := os.Open(d.Path)
	if err != nil {
		return -1, sum, err
	}
	defer src.Close() //nolint:errcheck // read only
	fd, err := unix.Open(s.WorkDir, unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return -1, sum, err
	}
	dst := os.NewFile(uintptr(fd), "copy")
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(dst, h), src); err != nil {
		_ = dst.Close()
		return -1, sum, err
	}
	copy(sum[:], h.Sum(nil))
	dup, err := unix.Dup(fd)
	_ = dst.Close()
	if err != nil {
		return -1, sum, err
	}
	return dup, sum, nil
}

func hashDevice(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path) //nolint:gosec // G304: a device of the stack
	if err != nil {
		return sum, err
	}
	defer f.Close() //nolint:errcheck // read only
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

// mapUsed runs partclone on an unmounted device of the open set, or on the
// snapshot of a busy volume.
func (x *session) mapUsed(ctx context.Context, cn conn, device, fstype string) error {
	if x.opened == nil || !x.sources[device] {
		return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is not part of the open disk set", device)}
	}
	path, ok := x.snaps[device]
	if !ok {
		d, _ := x.opened.Stack.Device(device)
		if x.opened.Stack.Mounted(device) {
			return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is mounted", device)}
		}
		path = d.Path
		fstype = d.FSType
	}
	rs, err := linuxdisk.PartcloneUsed(ctx, x.srv.PartcloneDir, path, fstype)
	if err != nil {
		return err
	}
	return cn.send(Response{Ranges: rs}, nil)
}

// backup runs restic over one file set as the peer's own user, with the one
// extra right of reading every file. Each line restic prints goes back as
// an event.
func (x *session) backup(ctx context.Context, cn conn, b BackupRequest) error {
	if x.opened == nil || b.Set < 0 || b.Set >= len(x.opened.Paths) {
		return &Error{Code: CodeInvalid, Msg: "no such file set in the open disk set"}
	}
	_, rcloneErr := os.Stat(x.srv.Rclone)
	args, err := ResticArgs(b, x.opened.Paths[b.Set], rcloneErr == nil)
	if err != nil {
		return &Error{Code: CodeInvalid, Msg: err.Error()}
	}
	u, err := user.LookupId(strconv.Itoa(x.peer.uid))
	if err != nil {
		return err
	}
	var groups []uint32
	if ids, err := u.GroupIds(); err == nil {
		for _, id := range ids {
			if n, err := strconv.ParseUint(id, 10, 32); err == nil {
				groups = append(groups, uint32(n))
			}
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, x.srv.Restic, args...) //nolint:gosec // G204: the root-owned restic, arguments from ResticArgs
	cmd.Env = ResticEnv(b.Env)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential:  &syscall.Credential{Uid: uint32(x.peer.uid), Gid: uint32(x.peer.gid), Groups: groups}, //nolint:gosec // G115: ids from the kernel
		AmbientCaps: []uintptr{unix.CAP_DAC_READ_SEARCH},
		Pdeathsig:   syscall.SIGKILL,
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr tail
	cmd.Stderr = &stderr
	logRun(x.srv.Restic, args)
	began := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var sendErr error
	for sc.Scan() {
		if sendErr == nil {
			if sendErr = cn.send(Response{Event: sc.Text()}, nil); sendErr != nil {
				cancel()
			}
		}
	}
	err = cmd.Wait()
	logExit(x.srv.Restic, cmd, err, began)
	if sendErr != nil {
		return sendErr
	}
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return err
		}
		code = ee.ExitCode()
	}
	resp := Response{Exit: &code}
	if code != 0 {
		resp.Error = strings.TrimSpace(stderr.String())
	}
	return cn.send(resp, nil)
}

// tail keeps the last few KiB written to it.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 8<<10 {
		t.b = t.b[len(t.b)-8<<10:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

// release undoes everything the session set up, newest first.
func (x *session) release(ctx context.Context) {
	for i := len(x.undo) - 1; i >= 0; i-- {
		if err := x.undo[i](ctx); err != nil {
			log.Printf("imager: cleanup: %v", err)
		}
	}
	x.closeTargets()
	x.written = nil
	x.attached = nil
	x.undo = nil
	x.opened = nil
	x.snaps = nil
	x.pools = nil
	x.sources = nil
}

// Sweep removes what an earlier helper left when it died mid-run: its
// volume snapshots, the mounts of them, the btrfs snapshots beside the
// subvolumes, the clones of ZFS volumes and the ZFS snapshots of the pools.
func (s *Server) Sweep(ctx context.Context) {
	if out, err := s.Run(ctx, "findmnt", "-J", "-o", "TARGET,FSTYPE"); err == nil {
		var m struct {
			Filesystems []findmntNode `json:"filesystems"`
		}
		if json.Unmarshal(out, &m) == nil {
			for _, n := range flattenMounts(m.Filesystems) {
				if strings.HasPrefix(n.Target, filepath.Join(s.StateDir, "mnt")+"/") {
					_, _ = s.Run(ctx, "umount", n.Target)
				}
				if n.FSType == "btrfs" {
					snap := filepath.Join(n.Target, btrfsSnapName)
					if _, err := os.Stat(snap); err == nil {
						_, _ = s.Run(ctx, "btrfs", "subvolume", "delete", snap)
					}
				}
			}
		}
	}
	if out, err := s.Run(ctx, "zfs", "list", "-H", "-t", "volume", "-o", "name,origin"); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			name, origin, _ := strings.Cut(line, "\t")
			if vol, snap, ok := strings.Cut(origin, "@"); ok && snap == zfsSnapName && name == vol+"-"+zfsSnapName {
				if _, err := s.Run(ctx, "zfs", "destroy", name); err != nil {
					log.Printf("imager: remove %s: %v", name, err)
				}
			}
		}
	}
	if out, err := s.Run(ctx, "zfs", "list", "-H", "-t", "snapshot", "-o", "name"); err == nil {
		for _, name := range strings.Fields(string(out)) {
			if pool, snap, ok := strings.Cut(name, "@"); ok && snap == zfsSnapName && !strings.Contains(pool, "/") {
				if err := s.destroyZFSSnapshot(ctx, pool); err != nil {
					log.Printf("imager: remove %s: %v", name, err)
				}
			}
		}
	}
	out, err := s.Run(ctx, "lvs", "--noheadings", "--separator", "/", "-o", "vg_name,lv_name")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		lv := strings.TrimSpace(line)
		if _, name, ok := strings.Cut(lv, "/"); ok && strings.HasPrefix(name, snapPrefix) {
			if _, err := s.Run(ctx, "lvremove", "--yes", lv); err != nil {
				log.Printf("imager: remove %s: %v", lv, err)
			}
		}
	}
}

// destroyZFSSnapshot drops the recursive snapshot of pool. A mounted
// snapshot is busy, so anything that mounted one under .zfs is unmounted
// first.
func (s *Server) destroyZFSSnapshot(ctx context.Context, pool string) error {
	if out, err := s.Run(ctx, "findmnt", "-J", "-l", "-t", "zfs", "-o", "TARGET,SOURCE"); err == nil {
		var m struct {
			Filesystems []struct {
				Target string `json:"target"`
				Source string `json:"source"`
			} `json:"filesystems"`
		}
		if json.Unmarshal(out, &m) == nil {
			for i := len(m.Filesystems) - 1; i >= 0; i-- {
				f := m.Filesystems[i]
				ds, snap, _ := strings.Cut(f.Source, "@")
				if snap == zfsSnapName && (ds == pool || strings.HasPrefix(ds, pool+"/")) {
					_, _ = s.Run(ctx, "umount", f.Target)
				}
			}
		}
	}
	_, err := s.Run(ctx, "zfs", "destroy", "-r", pool+"@"+zfsSnapName)
	return err
}

type findmntNode struct {
	Target   string        `json:"target"`
	FSType   string        `json:"fstype"`
	Children []findmntNode `json:"children"`
}

func flattenMounts(ns []findmntNode) []findmntNode {
	var out []findmntNode
	for _, n := range ns {
		out = append(out, n)
		out = append(out, flattenMounts(n.Children)...)
	}
	return out
}
