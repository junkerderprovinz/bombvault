// Package bootdrill starts an image of a disk set in a throwaway virtual
// machine and watches whether the system on it comes up. It writes image
// files only and never touches a real disk.
package bootdrill

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
)

// Outcomes of a start test.
const (
	Started = "started"
	Loops   = "loops"
	Failed  = "failed"
)

// Why a start test failed, when the machine ran but the system did not come
// up.
const (
	ReasonDark      = "dark"
	ReasonOff       = "off"
	ReasonUnsettled = "unsettled"
)

// Spec is the machine a runner starts.
type Spec struct {
	Name string
	// Disk is the raw image the machine starts from, as this process sees
	// it, and Extra the other disks of a system that spans them.
	Disk  string
	Extra []string
	// NVMe attaches the disk as an NVMe drive instead of a SATA one, for a
	// system that was installed on NVMe and may lack the SATA driver at
	// start.
	NVMe      bool
	MemoryMiB int
	CPUs      int
	// Dir holds the runner's own files, such as the firmware's variables.
	Dir string
}

// Machine is a started virtual machine.
type Machine interface {
	// Resets is how often the guest reset itself since it started.
	Resets(ctx context.Context) (int, error)
	// Running reports whether the machine is still on.
	Running(ctx context.Context) (bool, error)
	// Screenshot returns the screen as PPM or PNG.
	Screenshot(ctx context.Context) ([]byte, error)
	// Close switches the machine off and removes everything the runner
	// made for it. It has to work on a machine that is off already.
	Close(ctx context.Context) error
}

// Runner starts machines. A failed Start leaves nothing behind.
type Runner interface {
	Name() string
	Start(ctx context.Context, s Spec) (Machine, error)
}

// Watch says how a start is judged.
type Watch struct {
	// Timeout is how long the system has to come up.
	Timeout time.Duration
	// Poll is how often the machine is looked at.
	Poll time.Duration
	// Settle is how long the screen has to stay the same to count as up.
	Settle time.Duration
	// Resets within Window make a loop.
	Resets int
	Window time.Duration
}

// DefaultWatch gives a Windows that sets itself up for new hardware enough
// time, and catches a loop within a few starts.
var DefaultWatch = Watch{Timeout: 10 * time.Minute, Poll: 2 * time.Second, Settle: 20 * time.Second, Resets: 3, Window: 3 * time.Minute}

// Options is one start test.
type Options struct {
	Repo     diskimage.Repo
	Snapshot string
	// Dir is where the disk file goes. It needs room for the used part of
	// the disk, and a libvirt runner's host has to see it.
	Dir       string
	Runner    Runner
	MemoryMiB int
	Watch     Watch
	// Files restores what a file mode image keeps as files into the disk
	// files paths, which hold the blocks of disks by then.
	Files func(ctx context.Context, disks []diskimage.SnapshotDisk, paths []string) error

	clock clock
}

// ErrFiles refuses a file mode image when the start test has no Files to
// restore what it keeps as files.
var ErrFiles = errors.New("the image keeps its file systems as files")

// Result is what a start test saw.
type Result struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
	Resets  int    `json:"resets"`
	Runner  string `json:"runner"`
	// Disk is the key of the disk of the image that was started.
	Disk string `json:"disk"`
	// Screenshot is the last screen as PNG, nil when none was taken.
	Screenshot []byte `json:"-"`
}

// OK reports whether the system came up.
func (r Result) OK() bool { return r.Outcome == Started }

type clock struct {
	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

func realClock() clock {
	return clock{now: time.Now, sleep: func(ctx context.Context, d time.Duration) error {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			return nil
		}
	}}
}

// closeWait bounds how long removing a machine may take once the test is
// over, cancelled or not.
const closeWait = time.Minute

// Run restores the start disk of a snapshot into a file, starts it and
// watches it come up. The machine and the file are gone when it returns.
// An error means the test could not run; a start that did not come up is a
// Result that is not OK.
func Run(ctx context.Context, o Options) (Result, error) {
	if o.Runner == nil {
		return Result{}, errors.New("no machine to start the image in")
	}
	if o.clock.now == nil {
		o.clock = realClock()
	}
	if o.Watch == (Watch{}) {
		o.Watch = DefaultWatch
	}
	disks, err := diskimage.SnapshotDisks(ctx, o.Repo, o.Snapshot)
	if err != nil {
		return Result{}, err
	}
	start, ok := startDisk(disks)
	if !ok {
		return Result{}, errors.New("the image holds no disk")
	}
	disk := disks[start]
	files := slices.ContainsFunc(disks, func(d diskimage.SnapshotDisk) bool { return d.Layout.System["linux.mode"] == linuxdisk.ModeFiles })
	if files && o.Files == nil {
		return Result{}, ErrFiles
	}
	res := Result{Runner: o.Runner.Name(), Disk: disk.Manifest.Key}

	dir, err := os.MkdirTemp(o.Dir, "bootdrill-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // nothing to do about a file that stays
	// The machine may run as another user, such as libvirt's qemu, which has
	// to reach the disk file but not list the folder.
	if err := os.Chmod(dir, 0o711); err != nil { //nolint:gosec // G302: traverse only
		return res, err
	}
	// The files of a file mode image may lie on any disk of the set, so
	// every disk comes back.
	if !files {
		disks, start = disks[start:start+1], 0
	}
	paths := make([]string, len(disks))
	for i, d := range disks {
		paths[i] = filepath.Join(dir, fmt.Sprintf("disk%d.img", i))
		if err := restore(ctx, o, d, paths[i]); err != nil {
			return res, fmt.Errorf("write the image into the machine's disk: %w", err)
		}
	}
	if files {
		if err := o.Files(ctx, disks, paths); err != nil {
			return res, fmt.Errorf("restore the files of the image: %w", err)
		}
	}

	m, err := o.Runner.Start(ctx, Spec{
		Name:      "bombvault-boot-" + randomHex(4),
		Disk:      paths[start],
		Extra:     slices.Delete(slices.Clone(paths), start, start+1),
		NVMe:      strings.EqualFold(disk.Manifest.Identity.Bus, "nvme"),
		MemoryMiB: cmp.Or(o.MemoryMiB, 4096),
		CPUs:      2,
		Dir:       dir,
	})
	if err != nil {
		return res, fmt.Errorf("start the machine: %w", err)
	}
	defer func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeWait)
		defer cancel()
		_ = m.Close(cctx)
	}()
	seen, err := watch(ctx, m, o.Watch, o.clock)
	seen.Runner, seen.Disk = res.Runner, res.Disk
	return seen, err
}

// startDisk picks the disk the firmware would start from: the first one
// with an EFI system partition, else the first one.
func startDisk(disks []diskimage.SnapshotDisk) (int, bool) {
	if len(disks) == 0 {
		return 0, false
	}
	i := slices.IndexFunc(disks, func(d diskimage.SnapshotDisk) bool {
		return slices.ContainsFunc(d.Layout.Partitions, func(p diskimage.Partition) bool { return p.Role == diskimage.RoleESP })
	})
	return max(i, 0), true
}

func restore(ctx context.Context, o Options, d diskimage.SnapshotDisk, file string) error {
	id := diskimage.Identity{Serial: "bootdrill", Model: "BombVault start test", Size: d.Manifest.Size, Sector: d.Manifest.Identity.Sector}
	plan, err := diskimage.PlanRestore(ctx, o.Repo, o.Snapshot, d.Manifest.Key, id, diskimage.GrowNone)
	if err != nil {
		return err
	}
	t, err := diskimage.CreateImageTarget(file, id)
	if err != nil {
		return err
	}
	_, err = diskimage.Restore(ctx, diskimage.RestoreOptions{Repo: o.Repo, Plan: plan, Target: t})
	if cErr := t.Close(); err == nil {
		err = cErr
	}
	return err
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// watch looks at the machine until the system is up, loops, switches off or
// runs out of time. A screen that stays the same for Settle after the last
// reset counts as up, as long as it shows something.
func watch(ctx context.Context, m Machine, w Watch, c clock) (Result, error) {
	start := c.now()
	var (
		resets  []time.Time
		seen    int
		last    frame
		since   time.Time
		shot    []byte
		blank   = true
		settled = func(now time.Time) bool { return !blank && !since.IsZero() && now.Sub(since) >= w.Settle }
	)
	result := func(outcome, reason string) Result {
		return Result{Outcome: outcome, Reason: reason, Resets: seen, Screenshot: shot}
	}
	for {
		if err := c.sleep(ctx, w.Poll); err != nil {
			return result(Failed, ""), err
		}
		now := c.now()
		n, err := m.Resets(ctx)
		if err != nil {
			return result(Failed, ""), err
		}
		if n > seen {
			for ; seen < n; seen++ {
				resets = append(resets, now)
			}
			last, since = frame{}, time.Time{}
		}
		resets = slices.DeleteFunc(resets, func(t time.Time) bool { return now.Sub(t) > w.Window })
		if len(resets) >= w.Resets {
			return result(Loops, ""), nil
		}
		on, err := m.Running(ctx)
		if err != nil {
			return result(Failed, ""), err
		}
		if !on {
			return result(Failed, ReasonOff), nil
		}
		raw, err := m.Screenshot(ctx)
		if err != nil {
			return result(Failed, ""), fmt.Errorf("take a picture of the screen: %w", err)
		}
		f, err := decodeFrame(raw)
		if err != nil {
			return result(Failed, ""), err
		}
		if f.sum != last.sum || since.IsZero() {
			last, since, shot, blank = f, now, f.png, f.blank
		}
		if settled(now) {
			return result(Started, ""), nil
		}
		if now.Sub(start) >= w.Timeout {
			switch {
			case seen >= 2:
				return result(Loops, ""), nil
			case blank:
				return result(Failed, ReasonDark), nil
			default:
				return result(Failed, ReasonUnsettled), nil
			}
		}
	}
}
