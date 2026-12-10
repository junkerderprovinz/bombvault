package rescue

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
)

// The reasons a search found nothing, which the screens explain.
const (
	ReasonPhrase   = "phrase"
	ReasonGroup    = "group"
	ReasonCode     = "code"
	ReasonDeclined = "declined"
	ReasonLimit    = "limit"
	ReasonKit      = "kit"
	ReasonNothing  = "other"
)

// Refusal is a search that found nothing, with the reason the screens show.
type Refusal struct {
	Reason string
	Err    error
}

func (r *Refusal) Error() string { return r.Err.Error() }
func (r *Refusal) Unwrap() error { return r.Err }

func refuse(reason string, err error) error { return &Refusal{Reason: reason, Err: err} }

// ReasonOf is the reason a refusal carries, ReasonNothing for any other
// error.
func ReasonOf(err error) string {
	if r, ok := errors.AsType[*Refusal](err); ok {
		return r.Reason
	}
	return ReasonNothing
}

// Find opens the backups one way: "phrase" with the twelve words, "kit"
// with a recovery kit file, "local" on the disks of this computer, "smb",
// "rest" or "s3" with an address and the password of the storage location.
func (s *Service) Find(ctx context.Context, way string, f map[string]string) ([]FoundComputer, error) {
	switch way {
	case "phrase":
		return s.findByPhrase(ctx, f["phrase"])
	case "kit":
		return s.findByKit(ctx, f["file"], f["password"])
	}
	repos, err := s.reposFor(ctx, way, f)
	if err != nil {
		return nil, err
	}
	return s.computersIn(ctx, repos, "")
}

// depositWait bounds how long the stick waits for the members of a group it
// just joined to answer.
var depositWait = 45 * time.Second

func (s *Service) findByPhrase(ctx context.Context, phrase string) ([]FoundComputer, error) {
	if s.Group == nil {
		return nil, refuse(ReasonGroup, errors.New("this stick cannot join a group"))
	}
	if err := s.Group.Join(ctx, phrase); err != nil {
		return nil, refuse(ReasonPhrase, err)
	}
	s.mu.Lock()
	s.joined = true
	s.mu.Unlock()
	deadline := time.Now().Add(depositWait)
	for {
		deps, err := s.Group.Deposits(ctx)
		if err == nil && len(deps) > 0 {
			return s.lockedComputers(deps), nil
		}
		if time.Now().After(deadline) {
			return nil, refuse(ReasonGroup, cmp.Or(err, errors.New("no member of the group keeps a key deposit")))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// lockedComputers lists the installs the group keeps the newest deposit of,
// which their recovery code opens.
func (s *Service) lockedComputers(deps []Deposit) []FoundComputer {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []FoundComputer
	for _, d := range deps {
		if !d.Newest {
			continue
		}
		if _, seen := s.locked[d.OwnerID]; seen {
			continue
		}
		s.locked[d.OwnerID] = d
		out = append(out, FoundComputer{
			ID: d.OwnerID, Name: d.OwnerName, Sets: []SetView{}, Images: []ImageView{},
			Locked: true, Member: d.MemberName,
		})
	}
	slices.SortFunc(out, func(a, b FoundComputer) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Open opens the deposit of the computer owner with the recovery code. Until
// the member that keeps it allows the request, it returns no computer and
// the state of the request.
func (s *Service) Open(ctx context.Context, owner, code string, ask bool) (*FoundComputer, string, error) {
	s.mu.Lock()
	d, ok := s.locked[owner]
	s.mu.Unlock()
	if !ok {
		return nil, "", refuse(ReasonGroup, errors.New("no deposit of that computer was found"))
	}
	release, err := s.Group.OpenDeposit(ctx, d.MemberID, owner, code, ask)
	if err != nil {
		low := strings.ToLower(err.Error())
		switch {
		case strings.Contains(low, "recovery code"):
			return nil, release, refuse(ReasonCode, err)
		case release == "declined":
			return nil, release, refuse(ReasonDeclined, err)
		case strings.Contains(low, "too many"):
			return nil, release, refuse(ReasonLimit, err)
		}
		return nil, release, refuse(ReasonGroup, err)
	}
	if release != "allowed" {
		return nil, release, nil
	}
	repos, name, err := s.Group.Repos(ctx)
	if err != nil {
		return nil, release, err
	}
	found, err := s.computersIn(ctx, repos, cmp.Or(name, d.OwnerName))
	if err != nil {
		return nil, release, err
	}
	merged := mergeComputers(owner, cmp.Or(name, d.OwnerName), found)
	return &merged, release, nil
}

func (s *Service) findByKit(ctx context.Context, file, identity string) ([]FoundComputer, error) {
	if s.Group == nil {
		return nil, refuse(ReasonKit, errors.New("this stick cannot read a kit"))
	}
	text, err := s.readKit(ctx, file)
	if err != nil {
		return nil, refuse(ReasonKit, err)
	}
	if err := s.Group.ReadKit(ctx, text, identity); err != nil {
		return nil, refuse(ReasonKit, err)
	}
	repos, name, err := s.Group.Repos(ctx)
	if err != nil {
		return nil, err
	}
	found, err := s.computersIn(ctx, repos, name)
	if err != nil {
		return nil, err
	}
	return []FoundComputer{mergeComputers("kit", name, found)}, nil
}

// kitName is how the app names the recovery kit it writes.
var kitName = regexp.MustCompile(`(?i)^bombvault-recovery-kit.*\.md(\.age)?$`)

// readKit reads the kit file the person named: a path as it is, or else a
// file of that name, or any kit, on a disk or stick of this computer.
func (s *Service) readKit(ctx context.Context, file string) (string, error) {
	if filepath.IsAbs(file) {
		if b, err := readSmall(file); err == nil {
			return b, nil
		}
	}
	dirs, err := s.mountAll(ctx)
	if err != nil {
		return "", err
	}
	want := filepath.Base(filepath.FromSlash(strings.ReplaceAll(file, `\`, "/")))
	var named, any string
	for _, dir := range dirs {
		_ = walkDepth(dir, 3, func(p string, d fs.DirEntry) bool {
			if d.IsDir() {
				return true
			}
			switch {
			case strings.EqualFold(d.Name(), want) && named == "":
				named = p
			case kitName.MatchString(d.Name()) && any == "":
				any = p
			}
			return true
		})
	}
	p := cmp.Or(named, any)
	if p == "" {
		return "", errors.New("no recovery kit was found on the disks and sticks of this computer")
	}
	return readSmall(p)
}

func readSmall(p string) (string, error) {
	f, err := os.Open(p) //nolint:gosec // G304: a kit the person pointed at
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read only
	b := make([]byte, 1<<20)
	n, err := f.Read(b)
	if err != nil && n == 0 {
		return "", err
	}
	return string(b[:n]), nil
}

var appKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// passwordModes are the ways a repository may take the password the person
// typed: as the APP_KEY of the install, the password restic was given, or
// none for a repository without encryption.
func passwordModes(pw string, env []string) []restic.Mode {
	base := restic.Mode{Env: env, NoLock: true, NoAmbientCreds: true}
	var out []restic.Mode
	if pw = strings.TrimSpace(pw); appKey.MatchString(strings.ToLower(pw)) {
		m := base
		m.Encrypted, m.Password = true, restickey.Derive(strings.ToLower(pw))
		out = append(out, m)
	}
	if pw != "" {
		m := base
		m.Encrypted, m.Password = true, pw
		out = append(out, m)
	}
	return append(out, base)
}

// openRepo finds the mode location opens with, of those pw allows.
func (s *Service) openRepo(ctx context.Context, name, location, pw string, env []string) (Repo, error) {
	var last error
	for _, m := range passwordModes(pw, env) {
		pctx, cancel := context.WithTimeout(ctx, time.Minute)
		last = s.Probe.Opens(pctx, location, m)
		cancel()
		if last == nil {
			return Repo{Name: name, Location: location, Mode: m}, nil
		}
	}
	return Repo{}, last
}

func (s *Service) reposFor(ctx context.Context, way string, f map[string]string) ([]Repo, error) {
	switch way {
	case "local":
		return s.scanLocal(ctx, f["password"])
	case "rest", "s3":
		loc := strings.TrimSpace(f["url"])
		if !strings.HasPrefix(loc, way+":") {
			loc = way + ":" + loc
		}
		var env []string
		if way == "s3" {
			env = []string{"AWS_ACCESS_KEY_ID=" + f["key"], "AWS_SECRET_ACCESS_KEY=" + f["secret"]}
		}
		repo, err := s.openRepo(ctx, way, loc, f["password"], env)
		if err != nil {
			return nil, refuse(ReasonNothing, err)
		}
		return []Repo{repo}, nil
	case "smb":
		loc, err := s.smbLocation(ctx, f["share"], f["user"], f["secret"])
		if err != nil {
			return nil, refuse(ReasonNothing, err)
		}
		repo, err := s.openRepo(ctx, "smb", loc, f["password"], nil)
		if err != nil {
			return nil, refuse(ReasonNothing, err)
		}
		return []Repo{repo}, nil
	}
	return nil, fmt.Errorf("unknown way %q", way)
}

// smbLocation is the repository on an SMB share as restic reaches it through
// rclone, which takes the password only obscured.
func (s *Service) smbLocation(ctx context.Context, share, user, password string) (string, error) {
	share = strings.TrimLeft(strings.ReplaceAll(strings.TrimSpace(share), `\`, "/"), "/")
	host, path, ok := strings.Cut(share, "/")
	if !ok || host == "" || path == "" {
		return "", errors.New("the share needs a server and a share name, such as //nas/backup")
	}
	opts := []string{"smb", "host=" + host}
	if user != "" {
		opts = append(opts, "user="+user)
	}
	if password != "" {
		obscured, err := s.Run.RunInput(ctx, password+"\n", "rclone", "obscure", "-")
		if err != nil {
			return "", err
		}
		opts = append(opts, "pass="+strings.TrimSpace(obscured))
	}
	return "rclone::" + strings.Join(opts, ",") + ":" + path, nil
}

// scanLocal looks for repositories on every disk and stick of this computer,
// mounted read only, and opens those the password opens.
func (s *Service) scanLocal(ctx context.Context, pw string) ([]Repo, error) {
	dirs, err := s.mountAll(ctx)
	if err != nil {
		return nil, err
	}
	var repos []Repo
	for _, dir := range dirs {
		_ = walkDepth(dir, 4, func(p string, d fs.DirEntry) bool {
			if !d.IsDir() || !isRepo(p) {
				return true
			}
			if repo, err := s.openRepo(ctx, filepath.Base(p), p, pw, nil); err == nil {
				repos = append(repos, repo)
			}
			return false
		})
	}
	if len(repos) == 0 {
		return nil, refuse(ReasonNothing, errors.New("no storage location on this computer opens with that password"))
	}
	return repos, nil
}

// isRepo says whether dir looks like a restic repository.
func isRepo(dir string) bool {
	for _, name := range []string{"config", "data", "keys", "snapshots"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// walkDepth walks root no deeper than depth folders and calls fn for every
// entry; fn returns false to skip a folder.
func walkDepth(root string, depth int, fn func(string, fs.DirEntry) bool) error {
	base := strings.Count(filepath.Clean(root), string(filepath.Separator))
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		if !fn(p, d) && d.IsDir() {
			return fs.SkipDir
		}
		if d.IsDir() && strings.Count(p, string(filepath.Separator))-base >= depth {
			return fs.SkipDir
		}
		return nil
	})
}

// mountAll mounts every partition with a file system of the disks and
// sticks of this computer read only, apart from the stick it runs from, and
// returns where they lie. A partition mounted before stays as it is.
func (s *Service) mountAll(ctx context.Context) ([]string, error) {
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, d := range disks {
		if d.view.System {
			continue
		}
		for _, name := range d.dev.Partitions {
			if s.mount(ctx, name, false) == nil {
				dirs = append(dirs, filepath.Join(s.media(), name))
			}
		}
	}
	return dirs, nil
}

// mountSticks mounts the partitions of every stick and USB disk writable, so
// files rescued from an image can go there. The disks inside the computer
// stay read only.
func (s *Service) mountSticks(ctx context.Context) error {
	disks, err := s.liveDisks(ctx)
	if err != nil {
		return err
	}
	for _, d := range disks {
		if d.view.System || d.dev.Identity.Bus != "usb" && !d.dev.Removable {
			continue
		}
		for _, name := range d.dev.Partitions {
			_ = s.mount(ctx, name, true)
		}
	}
	return nil
}

// media is where the stick mounts partitions, /media of the system.
func (s *Service) media() string { return filepath.Join(s.Root, "media") }

// mount mounts partition name below media, writable when rw says so. A
// partition mounted read only before is mounted again writable.
func (s *Service) mount(ctx context.Context, name string, rw bool) error {
	at := filepath.Join(s.media(), name)
	s.mu.Lock()
	known, writable := slices.Contains(s.mounts, at), s.rw[name]
	s.mu.Unlock()
	switch {
	case known && (writable || !rw):
		return nil
	case known:
		if _, err := s.Run.Run(ctx, "mount", "-o", "remount,rw", at); err != nil {
			return err
		}
	default:
		if err := os.MkdirAll(at, 0o700); err != nil {
			return err
		}
		args := []string{"-o", "ro", "/dev/" + name, at}
		if rw {
			args = args[2:]
		}
		if _, err := s.Run.Run(ctx, "mount", args...); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !known {
		s.mounts = append(s.mounts, at)
	}
	s.rw[name] = rw
	return nil
}

// writable reports whether the stick mounted partition name writable.
func (s *Service) writable(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return name != "" && s.rw[name]
}

// computersIn lists the computers whose images the repositories hold and
// keeps the images for the restore. name names a computer the images do not
// name themselves.
func (s *Service) computersIn(ctx context.Context, repos []Repo, name string) ([]FoundComputer, error) {
	var all []Image
	var errs []error
	for _, r := range repos {
		imgs, err := s.Catalog.Images(ctx, r)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.Name, err))
			continue
		}
		all = append(all, imgs...)
	}
	if len(all) == 0 && len(errs) > 0 {
		return nil, refuse(ReasonNothing, errors.Join(errs...))
	}
	s.mu.Lock()
	for _, img := range all {
		s.images[img.ID] = img
	}
	s.mu.Unlock()
	return groupComputers(all, name), nil
}
