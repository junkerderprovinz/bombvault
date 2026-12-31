package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"sync"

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
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
	// Path is empty for a program whose folder was not found.
	Path     string   `json:"path"`
	Excludes []string `json:"excludes"`
	// Elsewhere are profiles and files outside the folder, which a backup of it
	// misses.
	Elsewhere []string `json:"elsewhere"`
	// Tried is set for a program somebody brought back by hand, and Icon where
	// handleProgramIcon has a picture for one of the others.
	Tried bool `json:"tried"`
	Icon  bool `json:"icon"`
	// Bound is set for a program whose saved passwords another computer cannot
	// read, and CloseFirst for one that keeps files from being read while open.
	Bound      bool `json:"bound"`
	CloseFirst bool `json:"closeFirst"`
}

// findPrograms is a variable so tests can say what is installed.
var findPrograms = programs.Find

// foundPrograms are the programs of the last look at this computer. Their
// icons are read from here, so a request names a program and never a file.
type foundPrograms struct {
	mu  sync.Mutex
	all []programs.Program
}

func (f *foundPrograms) look() []programs.Program {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.all = findPrograms()
	return f.all
}

// untried is the program of that ID which nobody has brought back by hand.
func (f *foundPrograms) untried(id string) (programs.Program, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.all == nil {
		f.all = findPrograms()
	}
	i := slices.IndexFunc(f.all, func(p programs.Program) bool { return p.ID == id && !p.Tried() })
	if i < 0 {
		return programs.Program{}, false
	}
	return f.all[i], true
}

// programOffers lists the programs whose data can be backed up as one folder.
// A server has none, since the home it runs in is nobody's.
func (s *Service) programOffers() []programOffer {
	offers := []programOffer{}
	if !s.onDesktop() {
		return offers
	}
	for _, p := range s.found.look() {
		rel, ok := below(hostfs.Virtual(p.Dir), s.cfg.HostMountRoot)
		if !ok && p.Dir != "" {
			continue
		}
		offers = append(offers, programOffer{
			ID: p.ID, Name: p.Name, Group: p.Group, Path: rel,
			Excludes: append([]string{}, p.Excludes()...), Elsewhere: append([]string{}, p.Elsewhere()...),
			Tried: p.Tried(), Icon: !p.Tried() && p.HasIcon(),
			Bound: p.Bound(), CloseFirst: p.CloseFirst(),
		})
	}
	return offers
}

// setProgram is what a new set keeps of the program it is made for.
func (s *Service) setProgram(id string) (store.SetProgram, error) {
	p, ok := programs.Program{}, false
	if s.onDesktop() {
		p, ok = s.found.untried(id)
	}
	if !ok {
		return store.SetProgram{}, errors.New("this program was not found on this computer")
	}
	rel, _ := below(hostfs.Virtual(p.Dir), s.cfg.HostMountRoot)
	return store.SetProgram{ID: p.ID, Name: p.Name, Path: rel}, nil
}

// handleProgramIcon serves the program's own icon, which comes from whoever
// made the program. The headers keep it a picture when its address is opened
// on its own.
// GET /api/files/programs/icon?id=
func (h *Handler) handleProgramIcon(w http.ResponseWriter, r *http.Request) {
	if !h.svc.onDesktop() {
		http.NotFound(w, r)
		return
	}
	p, ok := h.svc.found.untried(r.URL.Query().Get("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	pic, err := p.Icon()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", pic.Type)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(pic.Data)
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
	if p, ok := programs.At(hostfs.Native(dir)); ok {
		return p.ID
	}
	return set.Program.ID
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

// madeFor is the program a set was made for. A set that names none, or that
// only a repository knows, goes by the backup being restored.
func (s *Service) madeFor(setID, name string, snap *restic.Snapshot) (store.SetProgram, error) {
	if setID != "" {
		set, err := s.store.GetFileSet(setID)
		if err != nil || set.Program.ID != "" {
			return set.Program, err
		}
	}
	return s.recoveredProgram(name, snap.Tags), nil
}

// untriedProgramAt is the program a set was made for, where a restore writes
// into its folder. found is false for a folder somebody chose, which may hold
// more than the program's data.
func (s *Service) untriedProgramAt(made store.SetProgram, dir string, inPlace bool) (p *programs.Program, found bool) {
	if made.ID == "" || !s.onDesktop() {
		return nil, false
	}
	at := programs.Untried(made.ID, made.Name, hostfs.Native(dir))
	if own, err := paths.Resolve(s.cfg.HostMountRoot, made.Path); err == nil && made.Path != "" {
		found = at.In(hostfs.Native(own))
	}
	// Another computer may keep it somewhere else.
	found = found || slices.ContainsFunc(s.found.look(), func(p programs.Program) bool { return p.ID == at.ID && p.Dir != "" && at.In(p.Dir) })
	if !found && !inPlace {
		return nil, false
	}
	return &at, found
}

const programAsideSuffix = ".bombvault-before-restore"

// planProgram has a restore of a program's whole folder move the one that is
// there out of the way. Its databases keep unfinished changes in files next to
// them, which would be applied to the restored ones. A backup of only some of
// its folders leaves the rest where it is.
func (s *Service) planProgram(plan *fileSetRestorePlan, snaps []restic.Snapshot) error {
	dir := plan.folder()
	snap := chosenSnapshot(snaps, plan.snapshotID)
	p, err := s.closedProgramAt(dir)
	if err != nil {
		return err
	}
	found := p != nil
	if !found {
		made, err := s.madeFor(plan.setID, plan.setName, snap)
		if err != nil {
			return err
		}
		if p, found = s.untriedProgramAt(made, dir, plan.inPlace != ""); p == nil {
			return nil
		}
	}
	plan.program = p
	whole := found && slices.Contains(snap.Paths, plan.subtree) &&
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
