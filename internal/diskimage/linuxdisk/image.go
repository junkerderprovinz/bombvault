package linuxdisk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Records an image of a Linux disk set keeps in the layout of each disk.
const (
	RecordStack = "stack.json"
	RecordPlan  = "plan.json"
	// RecordFiles lists the snapshot of each file set of a file mode image.
	RecordFiles = "files.json"
)

// FileSnapshot is the restic snapshot that holds one file set of a file
// mode image, and the folder in it the files lie in.
type FileSnapshot struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	// Bytes is how much the file set held, for the progress of a restore.
	Bytes int64 `json:"bytes,omitempty"`
}

// FileRepo is the restic repository the file sets of an image go into:
// where it lies, the environment restic opens it with as KEY=value, and the
// host and tags of the snapshots.
type FileRepo struct {
	Location string
	Env      []string
	Host     string
	Tags     []string
}

// Image is what an image of a Linux disk set keeps beside its blocks.
type Image struct {
	Stack Stack
	Plan  Plan
	// Files holds the snapshot of each file set of Plan, in its order.
	Files   []FileSnapshot
	Records map[string][]byte
}

// ErrNoFiles is a file mode image taken without its file sets, which can
// never bring them back.
var ErrNoFiles = errors.New("this image holds the layout of the disk but not the files of its mounted file systems, so a restore can't bring them back. Take a new image of the disk set and restore that one")

// ReadImage reads the records of one disk of an image. ok is false for a
// disk that holds no Linux disk set, such as one imaged on Windows.
func ReadImage(records map[string][]byte) (im Image, ok bool, err error) {
	b, found := records[RecordStack]
	if !found {
		return Image{}, false, nil
	}
	im.Records = records
	if err := json.Unmarshal(b, &im.Stack); err != nil {
		return Image{}, true, fmt.Errorf("the image's record of the disk set: %w", err)
	}
	if err := json.Unmarshal(records[RecordPlan], &im.Plan); err != nil {
		return Image{}, true, fmt.Errorf("the image's record of how it was taken: %w", err)
	}
	if im.Plan.Mode != ModeFiles {
		return im, true, nil
	}
	b, found = records[RecordFiles]
	if !found {
		return Image{}, true, ErrNoFiles
	}
	if err := json.Unmarshal(b, &im.Files); err != nil {
		return Image{}, true, fmt.Errorf("the image's record of its files: %w", err)
	}
	if len(im.Files) != len(im.Plan.Files) {
		return Image{}, true, ErrNoFiles
	}
	return im, true, nil
}

// Secrets are the passphrases a restore of the image asks for. It fails
// when the image can't come back onto one disk.
func (im Image) Secrets() ([]Secret, error) {
	targets := map[string]string{}
	for _, d := range im.Stack.Disks() {
		targets[d.Name] = d.Name
	}
	rp, err := ImageRestore{Image: im, Targets: targets, Mount: "/restore", Keys: map[string][]byte{"*": nil}}.plan()
	return rp.Secrets, err
}

// PassphraseError says a passphrase a restore needs is missing or doesn't
// open its volume.
type PassphraseError string

func (e PassphraseError) Error() string { return string(e) }

// CheckKeys tries the passphrase in keys of each LUKS container the image
// asks for on the header it kept of that container, before anything is
// written. dir holds each header while it is tried.
func CheckKeys(ctx context.Context, im Image, keys map[string][]byte, dir string, run func(ctx context.Context, stdin []byte, name string, args ...string) error) error {
	secrets, err := im.Secrets()
	if err != nil {
		return err
	}
	for _, sec := range secrets {
		key, ok := keys[sec.ID]
		if !ok {
			key, ok = keys["*"]
		}
		if !ok {
			return PassphraseError(fmt.Sprintf("the passphrase for %s is missing", sec.what()))
		}
		header, kept := im.Records["luks/"+sec.ID+".img"]
		if sec.Kind != SecretLUKS || !kept {
			continue
		}
		p := filepath.Join(dir, "luks-"+sec.ID+".img")
		if err := os.WriteFile(p, header, 0o600); err != nil {
			return err
		}
		err := run(ctx, key, "cryptsetup", "open", "--test-passphrase", "--key-file", "-", p)
		_ = os.Remove(p)
		if err != nil {
			return PassphraseError(fmt.Sprintf("the passphrase given for %s doesn't open it", sec.what()))
		}
	}
	return nil
}

// ErrNoZFS is a ZFS pool in an image where the ZFS module doesn't load.
var ErrNoZFS = errors.New("the ZFS kernel module doesn't load here, so the pools of this image can't be made")

// CheckZFS loads the ZFS module when im holds a pool, so a restore that
// can't make it stops before anything is written.
func CheckZFS(ctx context.Context, im Image, run func(ctx context.Context, stdin []byte, name string, args ...string) error) error {
	if len(im.Stack.Pools) == 0 {
		return nil
	}
	if err := run(ctx, nil, "modprobe", "zfs"); err != nil {
		return fmt.Errorf("%w: %w", ErrNoZFS, err)
	}
	return nil
}

// ImageRestore is a restore of what a file mode image keeps as files, onto
// the disk its blocks went to already.
type ImageRestore struct {
	Image Image
	// Targets names the disk the blocks of each disk of the image went
	// onto, by the image's name of it. Live is the stack of the machine now,
	// with those disks among it.
	Targets map[string]string
	Live    Stack
	// Mount is a folder the restored system is put together under.
	Mount string
	Keys  map[string][]byte
	// Machine is the firmware's ID of the machine the restore runs on.
	Machine string
	// FirmwareEntry adds the boot entry of the restored system to the
	// firmware of this machine.
	FirmwareEntry bool
	Run           func(ctx context.Context, stdin []byte, name string, args ...string) error
	// Files restores snap into the folder target and reports the share of
	// it done.
	Files func(ctx context.Context, snap FileSnapshot, target string, progress func(done float64)) error
	// Progress hears how far the restore got: phase "files" while the file
	// systems come back, "boot" while the system is readied for its start.
	Progress func(phase string, done float64)
}

func (o ImageRestore) plan() (RestorePlan, error) {
	im := o.Image
	if len(im.Plan.Volumes) > 0 {
		return RestorePlan{}, errors.New("this image holds ZFS volumes beside its disks, and BombVault can't restore those yet")
	}
	targets, sizes := map[string]string{}, map[string]int64{}
	var onto []string
	for _, d := range im.Stack.Disks() {
		name, ok := o.Targets[d.Name]
		if !ok {
			return RestorePlan{}, fmt.Errorf("this image spans %d disks, and the restore names no disk for %s of them", len(im.Stack.Disks()), d.Name)
		}
		dev, size := "/dev/"+name, int64(0)
		if l, ok := o.Live.Device(name); ok {
			if l.Path != "" {
				dev = l.Path
			}
			size = l.Size
		}
		targets[d.Name], sizes[d.Name] = dev, max(size, d.Size)
		onto = append(onto, name)
	}
	return PlanRestore(im.Stack, im.Plan, RestoreOptions{
		Targets:       targets,
		Sizes:         sizes,
		Records:       im.Records,
		Keys:          o.Keys,
		Mount:         o.Mount,
		Taken:         o.Live.takenBesides(onto...),
		FirmwareEntry: o.FirmwareEntry,
		OtherHardware: OtherHardware(im.Stack, o.Machine),
	})
}

// RestoreImage rebuilds the stack of a file mode image on the disk its
// blocks went onto, brings the files back and readies the system on it for
// its start. It returns what the person should know about the result.
func RestoreImage(ctx context.Context, o ImageRestore) ([]Note, error) {
	rp, err := o.plan()
	if err != nil {
		return nil, err
	}
	if err := CheckZFS(ctx, o.Image, o.Run); err != nil {
		return nil, err
	}
	sets, lastFiles := 0, -1
	for i, s := range rp.Steps {
		if s.Kind == StepFiles {
			sets, lastFiles = sets+1, i
		}
	}
	boot := len(rp.Steps) - lastFiles - 1
	report := func(phase string, done float64) {
		if o.Progress != nil {
			o.Progress(phase, min(max(done, 0), 1))
		}
	}
	filesDone, ran := 0, 0
	h := Hooks{
		Run: o.Run,
		// The blocks are on the target before the restore starts.
		Blocks: func(context.Context, string, string) error { return nil },
		Files: func(ctx context.Context, set int, target string) error {
			if set < 0 || set >= len(o.Image.Files) {
				return fmt.Errorf("the image holds no snapshot of file set %d", set)
			}
			return o.Files(ctx, o.Image.Files[set], target, func(done float64) {
				report("files", (float64(filesDone)+done)/float64(sets))
			})
		},
		Step: func(s Step, done bool, _ error) {
			if !done {
				return
			}
			ran++
			switch {
			case s.Kind == StepFiles:
				filesDone++
				report("files", float64(filesDone)/float64(sets))
			case ran > lastFiles+1 && ran <= len(rp.Steps) && boot > 0:
				report("boot", float64(ran-lastFiles-1)/float64(boot))
			}
		},
	}
	report("files", 0)
	if err := Execute(ctx, rp, o.Image.Records, h); err != nil {
		return nil, err
	}
	return rp.Notes, nil
}

// takenBesides is what the disks of s other than disks hold, which a
// restore onto disks must not take as well.
func (s *Stack) takenBesides(disks ...string) Taken {
	var t Taken
	elsewhere := func(dev string) bool {
		on := s.DiskOf(dev)
		return len(on) > 0 && !slices.ContainsFunc(on, func(d string) bool { return slices.Contains(disks, d) })
	}
	for _, d := range s.Devices {
		if d.UUID != "" && elsewhere(d.Name) {
			t.UUIDs = append(t.UUIDs, d.UUID)
		}
	}
	for _, g := range s.Groups {
		mine := false
		for _, pv := range g.PVs {
			if elsewhere(pv.Device) {
				t.PVs = append(t.PVs, pv.UUID)
			} else {
				mine = true
			}
		}
		if !mine {
			t.Groups = append(t.Groups, g.Name)
		}
	}
	for _, p := range s.Pools {
		if slices.ContainsFunc(p.Members(), elsewhere) {
			t.Pools = append(t.Pools, p.Name)
		}
	}
	return t
}
