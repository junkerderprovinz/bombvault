package api

import (
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/paths"
	"github.com/junkerderprovinz/bombvault/internal/programs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// programOffer is a program found on this computer as the form for a new
// folder fills it in, with its path below the host mount.
type programOffer struct {
	// ID is the program without the way it was installed, which its logo goes by.
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Group    string   `json:"group"`
	Path     string   `json:"path"`
	Excludes []string `json:"excludes"`
	// Elsewhere are profiles outside the folder, which a backup of it misses.
	Elsewhere []string `json:"elsewhere"`
	// Bound is set for a program whose saved passwords another computer cannot
	// read, and CloseFirst for one that keeps files from being read while open.
	Bound      bool `json:"bound"`
	CloseFirst bool `json:"closeFirst"`
}

// programOffers lists the programs whose data can be backed up as one folder.
// A server has none, since the home it runs in is nobody's.
func (s *Service) programOffers() []programOffer {
	offers := []programOffer{}
	if !s.onDesktop() {
		return offers
	}
	for _, p := range programs.Find() {
		rel, ok := below(hostfs.Virtual(p.Dir), s.cfg.HostMountRoot)
		if !ok {
			continue
		}
		offers = append(offers, programOffer{
			ID: p.ID, Name: p.Name, Group: p.Group, Path: rel,
			Excludes: p.Excludes(), Elsewhere: append([]string{}, p.Elsewhere()...),
			Bound: p.Bound(), CloseFirst: p.CloseFirst(),
		})
	}
	return offers
}

// programOf is the ID of the program whose folder the set backs up, or empty
// for any other folder.
func (s *Service) programOf(set store.FileSet) string {
	if !s.onDesktop() || set.Path == "" {
		return ""
	}
	dir, err := paths.Resolve(s.cfg.HostMountRoot, set.Path)
	if err != nil {
		return ""
	}
	p, _ := programs.At(hostfs.Native(dir))
	return p.ID
}

// programOpenErr refuses a restore into the folder of a program that runs. It
// would write over files the program has open.
type programOpenErr struct{ name string }

func (e *programOpenErr) Error() string {
	return e.name + " is open. Close it, then restore again"
}

// closedProgramAt is the program that keeps its data in dir, or nil when none
// does. One that runs is refused.
func (s *Service) closedProgramAt(dir string) (*programs.Program, error) {
	if !s.onDesktop() {
		return nil, nil
	}
	p, ok := programs.At(hostfs.Native(dir))
	if !ok {
		return nil, nil
	}
	if p.Open() {
		return nil, &programOpenErr{p.Name}
	}
	return &p, nil
}

const programAsideSuffix = ".bombvault-before-restore"

// planProgram has a restore of a program's whole folder move the one that is
// there out of the way. Its databases keep unfinished changes in files next to
// them, which would be applied to the restored ones. A backup of only some of
// its folders leaves the rest where it is.
func (s *Service) planProgram(plan *fileSetRestorePlan, snaps []restic.Snapshot) error {
	dir := plan.folder()
	p, err := s.closedProgramAt(dir)
	if p == nil || err != nil {
		return err
	}
	plan.program = p
	whole := slices.Contains(chosenSnapshot(snaps, plan.snapshotID).Paths, plan.subtree) &&
		(plan.inPlace == "" || plan.inPlace == plan.subtree)
	if whole && !plan.file && !paths.EmptyOrMissing(dir) {
		plan.aside = unusedName(p.Dir + programAsideSuffix)
	}
	return nil
}

// unusedName is name, or name with the first number behind it nothing has yet.
func unusedName(name string) string {
	free := name
	for n := 2; ; n++ {
		if _, err := os.Lstat(free); err != nil {
			return free
		}
		free = name + "-" + strconv.Itoa(n)
	}
}

// setAside moves the program's folder to where the plan says. The returned
// function puts it back in place of whatever the restore left.
func (p fileSetRestorePlan) setAside() (putBack func() error, err error) {
	dir := p.program.Dir
	if err := os.Rename(dir, p.aside); err != nil {
		return nil, fmt.Errorf("move the %s folder out of the way: %w", p.program.Name, err)
	}
	return func() error {
		err := os.RemoveAll(dir)
		if err == nil {
			err = os.Rename(p.aside, dir)
		}
		if err != nil {
			return destinationRefusal("the restore failed and the %s folder from before could not be put back. It is in %s", p.program.Name, p.aside)
		}
		return nil
	}, nil
}
