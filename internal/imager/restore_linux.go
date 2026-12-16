package imager

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// diskInUse says whether the running system starts from disk name of st,
// where the first thing on it is mounted and whether any of it is swap.
func diskInUse(st linuxdisk.Stack, name string) (system bool, mounted string, swap bool) {
	var walk func(name string)
	walk = func(name string) {
		dev, _ := st.Device(name)
		for _, m := range dev.Mounts {
			system = system || m.Target == "/"
			if mounted == "" {
				mounted = m.Target
			}
		}
		swap = swap || dev.Swap
		for _, c := range st.Children(name) {
			walk(c.Name)
		}
	}
	walk(name)
	return system, mounted, swap
}

// restoreTarget returns the device of disk name once a restore may write
// onto it: a whole disk, a loop device only in the lab, that the running
// system neither starts from nor uses.
func restoreTarget(st linuxdisk.Stack, name string, loops bool) (string, error) {
	d, ok := st.Device(name)
	if !ok || d.Kind != linuxdisk.KindDisk || d.Path == "" || strings.HasPrefix(name, "loop") && !loops {
		return "", &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s isn't a disk of this computer", name)}
	}
	switch system, mounted, swap := diskInUse(st, name); {
	case system:
		return "", &Error{Code: CodeDenied, Msg: fmt.Sprintf("This computer runs from %s, so a restore can't write to it. Start the rescue stick for that", name)}
	case mounted != "":
		return "", &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is mounted at %s. Unmount it, then try again", name, mounted)}
	case swap:
		return "", &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is in use as swap. Switch that off, then try again", name)}
	}
	return d.Path, nil
}

// openTarget opens disk name for a restore and hands the instance a
// descriptor to write the image's blocks through. The session keeps the
// disk open until the restore of its files or the end of the session, and
// takes more disks for an image that spans them.
func (x *session) openTarget(ctx context.Context, cn conn, name string) error {
	if x.written[name] {
		return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is open for this restore already", name)}
	}
	st, err := x.srv.probe(ctx)
	if err != nil {
		return err
	}
	path, err := restoreTarget(st, name, x.srv.Loops || x.attached[name])
	if err != nil {
		return err
	}
	// The exclusive open fails while anything holds the disk, which also
	// covers what changed since the probe.
	f, err := os.OpenFile(path, os.O_RDWR|unix.O_EXCL|unix.O_CLOEXEC, 0) //nolint:gosec // G304: a disk the checks let through
	if errors.Is(err, unix.EBUSY) {
		return &Error{Code: CodeBusy, Msg: fmt.Sprintf("%s is in use. Close what holds it, then try again", name)}
	}
	if err != nil {
		return err
	}
	fd, err := unix.Dup(int(f.Fd())) //nolint:gosec // G115: a file descriptor fits an int
	if err != nil {
		_ = f.Close()
		return err
	}
	defer closeAll([]int{fd})
	if x.targets == nil {
		x.targets, x.written = map[string]*os.File{}, map[string]bool{}
	}
	x.targets[name], x.written[name] = f, true
	return cn.send(Response{FDs: []string{"target:" + name}}, []int{fd})
}

// syncTarget flushes the open target name and has the kernel read the
// partition table the image wrote, which takes rights the instance lacks.
func (x *session) syncTarget(cn conn, name string) error {
	f := x.targets[name]
	if f == nil {
		return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is not open for a restore", name)}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	err := unix.IoctlSetInt(int(f.Fd()), unix.BLKRRPART, 0) //nolint:gosec // G115: a file descriptor fits an int
	if err != nil && !errors.Is(err, unix.ENOTTY) && !errors.Is(err, unix.EINVAL) {
		return fmt.Errorf("re-read the partition table: %w", err)
	}
	return cn.send(Response{}, nil)
}

func (x *session) closeTargets() {
	for name, f := range x.targets {
		_ = f.Close()
		delete(x.targets, name)
	}
}

// restore rebuilds the stack of a file mode image on the disks its blocks
// went onto, restores its files from the repository and readies the system
// on them for its start, sending how far it got as events. Only disks this
// session opened for the image's blocks take it.
func (x *session) restore(ctx context.Context, cn conn, r RestoreRequest) error {
	if len(r.Devices) == 0 {
		return &Error{Code: CodeInvalid, Msg: "the restore names no disk"}
	}
	for _, name := range r.Devices {
		if !x.written[name] {
			return &Error{Code: CodeInvalid, Msg: fmt.Sprintf("%s is not a disk this restore wrote the image onto", name)}
		}
	}
	// The steps claim the partitions of the disks, which their open wholes
	// would refuse them.
	x.closeTargets()
	im, ok, err := linuxdisk.ReadImage(r.Records)
	if err != nil {
		return &Error{Code: CodeInvalid, Msg: err.Error()}
	}
	if !ok || im.Plan.Mode != linuxdisk.ModeFiles {
		return &Error{Code: CodeInvalid, Msg: "the image keeps no file systems as files"}
	}
	st, err := x.probe(ctx)
	if err != nil {
		return err
	}
	for _, name := range r.Devices {
		if _, err := restoreTarget(st, name, x.srv.Loops || x.attached[name]); err != nil {
			return err
		}
	}
	var sendErr error
	notes, err := linuxdisk.RestoreImage(ctx, linuxdisk.ImageRestore{
		Image: im, Targets: r.Devices, Live: st, Keys: r.Keys,
		Mount:   filepath.Join(x.srv.StateDir, "restore"),
		Machine: linuxdisk.MachineID(x.srv.Root),
		Run:     x.srv.runStep(),
		Files: func(ctx context.Context, snap linuxdisk.FileSnapshot, target string, progress func(float64)) error {
			return x.srv.resticRestore(ctx, r, snap, target, progress)
		},
		Progress: func(phase string, done float64) {
			if sendErr != nil {
				return
			}
			b, _ := json.Marshal(RestoreEvent{Phase: phase, Done: done})
			sendErr = cn.send(Response{Event: string(b)}, nil)
		},
	})
	if sendErr != nil {
		return sendErr
	}
	if err != nil {
		return err
	}
	return cn.send(Response{Notes: notes}, nil)
}

// checkKeys tries the passphrases of r on the LUKS headers its image kept.
func (x *session) checkKeys(ctx context.Context, cn conn, r RestoreRequest) error {
	im, ok, err := linuxdisk.ReadImage(r.Records)
	if err != nil || !ok {
		return &Error{Code: CodeInvalid, Msg: "the image keeps no file systems as files"}
	}
	if err := linuxdisk.CheckKeys(ctx, im, r.Keys, x.srv.StateDir, x.srv.runStep()); errors.As(err, new(linuxdisk.PassphraseError)) {
		return &Error{Code: CodeKey, Msg: err.Error()}
	} else if err != nil {
		return err
	}
	return cn.send(Response{}, nil)
}

func (s *Server) runStep() func(ctx context.Context, stdin []byte, name string, args ...string) error {
	if s.RunStep != nil {
		return s.RunStep
	}
	return linuxdisk.RunCommand
}

// resticRestore has restic, as root, restore snap into target, so every
// file gets its owner back.
func (s *Server) resticRestore(ctx context.Context, r RestoreRequest, snap linuxdisk.FileSnapshot, target string, progress func(float64)) error {
	_, rcloneErr := os.Stat(s.Rclone)
	args, err := ResticRestoreArgs(r, snap, target, rcloneErr == nil)
	if err != nil {
		return &Error{Code: CodeInvalid, Msg: err.Error()}
	}
	cmd := exec.CommandContext(ctx, s.Restic, args...) //nolint:gosec // G204: the root-owned restic, arguments from ResticRestoreArgs
	cmd.Env = ResticEnv(r.Env)
	cmd.Dir = "/"
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr tail
	cmd.Stderr = &stderr
	logRun(s.Restic, args)
	began := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var line struct {
			Type string  `json:"message_type"`
			Done float64 `json:"percent_done"`
		}
		if json.Unmarshal(sc.Bytes(), &line) == nil && line.Type == "status" {
			progress(line.Done)
		}
	}
	err = cmd.Wait()
	logExit(s.Restic, cmd, err, began)
	if err != nil {
		return fmt.Errorf("restic restore of %s: %w: %s", snap.Path, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
