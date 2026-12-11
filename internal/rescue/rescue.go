// Package rescue is BombVault Rescue, the stick a computer starts from when
// its disk is empty or broken: it joins the network, finds the backups by one
// of several ways, and writes a disk image back onto a disk the person names,
// with the boot repair after.
package rescue

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// Runner runs a program and returns what it printed. RunInput hands it input
// on stdin, which keeps a password out of the process list.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
	RunInput(ctx context.Context, input, name string, args ...string) (string, error)
}

// Exec runs programs on this system.
type Exec struct{}

func (Exec) Run(ctx context.Context, name string, args ...string) (string, error) {
	return Exec{}.RunInput(ctx, "", name, args...)
}

func (Exec) RunInput(ctx context.Context, input, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the rescue's own programs
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Repo is a repository the stick reads images from, with what opens it.
type Repo struct {
	Name     string
	Location string
	Mode     restic.Mode
}

// Image is one image of a disk set: its disks at one moment.
type Image struct {
	ID   string
	Repo Repo
	// Host is the restic host the image was written under, one per install.
	Host string
	// Computer is the name the computer gave itself, "" when the image does
	// not say.
	Computer string
	SetID    string
	SetName  string
	At       time.Time
	// Added is what the image added to the repository.
	Added int64
	// Keys name the folder of each disk in the snapshot, Disks their layout.
	Keys  []string
	Disks []diskimage.Layout
	// Stored is the bytes of data each disk holds, 0 where unknown.
	Stored []int64
}

// Catalog reads the images of a repository and writes one back. The image
// core answers it.
type Catalog interface {
	Images(ctx context.Context, repo Repo) ([]Image, error)
	// Plan works out how disk of img goes onto a disk like target, grown
	// as diskimage.GrowNone or GrowSystem say.
	Plan(ctx context.Context, img Image, disk int, target diskimage.Identity, grow string) (*diskimage.Plan, error)
	// Restore writes the disk of plan onto t. With twoWay it reads t first
	// and writes only the segments that differ. report gets the share done.
	Restore(ctx context.Context, img Image, plan *diskimage.Plan, t diskimage.Target, twoWay bool, report func(done float64)) error
	// Open reads disk of img as the image stores it, for its files.
	Open(ctx context.Context, img Image, disk int) (io.ReaderAt, error)
	// Backup writes an image of disks from src into repo as disk set set.
	Backup(ctx context.Context, repo Repo, set string, src diskimage.Source, disks []diskimage.Identity) (diskimage.BackupResult, error)
	// Records reads the records disk of img keeps beside its layout.
	Records(ctx context.Context, img Image, disk int) (map[string][]byte, error)
	// RestoreFiles restores the file set snap of img into the folder target.
	RestoreFiles(ctx context.Context, img Image, snap linuxdisk.FileSnapshot, target string, report func(done float64)) error
}

// Deposit is the key deposit of an install that a member of the group keeps.
type Deposit struct {
	MemberID, MemberName string
	OwnerID, OwnerName   string
	Newest               bool
}

// Group is what the stick asks of the instance it runs to come in through
// the twelve words: join the group as a member for a while, list the
// deposits the members keep, and open one with the recovery code.
type Group interface {
	Join(ctx context.Context, phrase string) error
	Leave(ctx context.Context) error
	Deposits(ctx context.Context) ([]Deposit, error)
	// OpenDeposit asks memberID for the deposit of ownerID and opens it with
	// code. release is the state of the request there; once it is "allowed"
	// the repositories of the kit inside are open.
	OpenDeposit(ctx context.Context, memberID, ownerID, code string, ask bool) (release string, err error)
	ReadKit(ctx context.Context, text, identity string) error
	Repos(ctx context.Context) ([]Repo, string, error)
}

// Prober tells whether a repository opens with what is given.
type Prober interface {
	Opens(ctx context.Context, repo string, m restic.Mode) error
}

// Options are what a Service is built from.
type Options struct {
	// Root is where the system's /sys, /proc, /run and /dev lie, "/" but in
	// tests.
	Root    string
	Run     Runner
	Catalog Catalog
	Group   Group
	Probe   Prober
	// Work is a folder on the stick's memory for mount points.
	Work    string
	Version string
	// OpenTarget opens a disk for a restore through every safety check of
	// diskimage.OpenDeviceTarget, which it stands in for in tests.
	OpenTarget func(dev diskimage.BlockDevice, want diskimage.Identity, typed string, need int64) (diskimage.Target, error)
	// Screen starts the stick's screen again, for a new keyboard layout.
	Screen func(ctx context.Context) error
}

// Service is the rescue as the screens drive it.
type Service struct {
	Options
	mu sync.Mutex
	// images are the images found so far, by id.
	images map[string]Image
	// locked are the computers the twelve words found whose deposit is not
	// open yet, by owner id.
	locked map[string]Deposit
	joined bool
	// mounts are the partitions the stick mounted to look into, rw those of
	// them it mounted writable, by partition name.
	mounts []string
	rw     map[string]bool
	// browsing is the image whose files the kernel has mounted, guarded by
	// imageMu for as long as a request reads it.
	browsing *browse
	imageMu  sync.Mutex
	job      *job
}

// New builds the rescue.
func New(o Options) *Service {
	if o.Root == "" {
		o.Root = "/"
	}
	return &Service{Options: o, images: map[string]Image{}, locked: map[string]Deposit{}, rw: map[string]bool{}}
}

// Close leaves the group the stick joined, so no member keeps it, and lets
// go of the partitions it looked into.
func (s *Service) Close(ctx context.Context) error {
	s.imageMu.Lock()
	imageErr := s.closeImage(ctx)
	s.imageMu.Unlock()
	s.mu.Lock()
	joined, mounts := s.joined, s.mounts
	s.joined, s.mounts, s.rw = false, nil, map[string]bool{}
	s.mu.Unlock()
	errs := []error{imageErr}
	for _, at := range slices.Backward(mounts) {
		if _, err := s.Run.Run(ctx, "umount", at); err != nil {
			errs = append(errs, err)
		}
	}
	if joined && s.Group != nil {
		errs = append(errs, s.Group.Leave(ctx))
	}
	return errors.Join(errs...)
}
