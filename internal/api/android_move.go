package api

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// A move brings the backups of an old phone to this one. Looking only reads
// the place. Once the person confirms, this phone takes over the key, restores
// what they chose and goes on backing up where the old one stopped.

// What looking into the place of an old phone can end in.
const (
	codeMoveWrongKey    = "move-wrong-key"
	codeMoveNothing     = "move-nothing-found"
	codeMoveUnreachable = "move-unreachable"
)

// moveLookLongest ends a look before the app's own request gives up, so the
// person reads that the place did not answer. Tests shorten it.
var moveLookLongest = 50 * time.Second

var (
	errMoveWrongKey = errors.New("the recovery key does not open the backups in this place")
	errMoveNothing  = errors.New("there is no backup of a phone in this place")
)

// moveUnreachable is a place that could not be read at all.
type moveUnreachable struct{ err error }

func (e *moveUnreachable) Error() string {
	return "the place cannot be reached: " + scrubError(e.err)
}
func (e *moveUnreachable) Unwrap() error { return e.err }

func moveCode(err error) string {
	if _, ok := errors.AsType[*moveUnreachable](err); ok {
		return codeMoveUnreachable
	}
	switch {
	case errors.Is(err, errMoveWrongKey):
		return codeMoveWrongKey
	case errors.Is(err, errMoveNothing):
		return codeMoveNothing
	}
	return emergencyCode(err)
}

// oldApp is the newest backup of an app of the old phone.
type oldApp struct {
	Package string             `json:"package"`
	Label   string             `json:"label"`
	Parts   []androidapps.Part `json:"parts"`
	At      int64              `json:"at"`
	Bytes   int64              `json:"bytes"`
	// MinSDK and ABIs are what a phone needs to run the app.
	MinSDK    int      `json:"minSdk,omitempty"`
	ABIs      []string `json:"abis,omitempty"`
	installer string
	snaps     map[androidapps.Part]string
}

// oldSet is the newest backup of a folder of the old phone.
type oldSet struct {
	Name string `json:"name"`
	// Path is where the folder lay below the shared storage, empty when it lay
	// elsewhere, such as on a card this phone may not have.
	Path  string `json:"path"`
	At    int64  `json:"at"`
	Bytes int64  `json:"bytes"`
	snap  string
}

// oldPhone is what a place holds of an old phone.
type oldPhone struct {
	Device string   `json:"device"`
	At     int64    `json:"at"`
	Apps   []oldApp `json:"apps"`
	Sets   []oldSet `json:"sets"`
	Wifi   bool     `json:"wifi"`
	// Records are the messages, calls, contacts and calendars it holds.
	Records []androidapps.Part `json:"records"`
	// Settings are the choices of the old app, null for a backup without them.
	Settings map[string]string `json:"settings"`

	repo string
	// own are the newest snapshots of what belongs to the phone itself.
	own   map[androidapps.Part]string
	snaps []restic.Snapshot
}

// lookAtOldPhone opens the place repoID names with key and lists the newest
// backup of everything in it. It writes nothing, not even a lock.
func (s *Service) lookAtOldPhone(ctx context.Context, repoID, key string) (oldPhone, error) {
	key = cleanMoveKey(key)
	if !foreignKeyRe.MatchString(key) {
		return oldPhone{}, errMoveWrongKey
	}
	repo, mode, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return oldPhone{}, err
	}
	if localRepoMissing(repo) {
		if folder := filepath.Dir(hostfs.Native(repo)); nearestFolder(folder) != folder {
			return oldPhone{}, &moveUnreachable{errors.New("the folder is not there")}
		}
		return oldPhone{}, errMoveNothing
	}
	mode.Encrypted, mode.Password, mode.NoLock = true, restickey.Derive(key), true
	ctx, cancel := context.WithTimeout(ctx, moveLookLongest)
	defer cancel()
	snaps, err := s.engine.Snapshots(ctx, repo, mode)
	switch {
	case isWrongKey(err):
		return oldPhone{}, errMoveWrongKey
	case isRepoUninitialized(err):
		return oldPhone{}, errMoveNothing
	case err != nil:
		return oldPhone{}, &moveUnreachable{err}
	}
	old := s.sortOldPhone(snaps)
	old.repo = repo
	if len(old.Apps) == 0 && len(old.Sets) == 0 {
		return oldPhone{}, errMoveNothing
	}
	s.nameOldPhone(ctx, &old, mode)
	return old, nil
}

// cleanMoveKey reads a key the way people type it, in blocks and in capitals.
func cleanMoveKey(key string) string {
	return strings.ToLower(strings.Join(strings.Fields(key), ""))
}

// sortOldPhone picks the newest backup of every app and folder out of snaps.
func (s *Service) sortOldPhone(snaps []restic.Snapshot) oldPhone {
	old := oldPhone{Apps: []oldApp{}, Sets: []oldSet{}, Records: []androidapps.Part{}, own: map[androidapps.Part]string{}, snaps: slices.DeleteFunc(slices.Clone(snaps), func(sn restic.Snapshot) bool {
		pkg, _ := appOfTags(sn.Tags)
		return pkg != "" && pkg == s.cfg.AndroidPackage
	})}
	slices.SortStableFunc(old.snaps, func(a, b restic.Snapshot) int {
		return parseSnapshotTime(b.Time).Compare(parseSnapshotTime(a.Time))
	})
	for _, sn := range old.snaps {
		at, size := parseSnapshotTime(sn.Time).Unix(), int64(0)
		if sn.Summary != nil {
			size = clampToInt64(sn.Summary.TotalBytesProcessed)
		}
		if pkg, part := appOfTags(sn.Tags); pkg != "" {
			old.At = max(old.At, at)
			if androidapps.OfPhone(pkg) {
				part := androidapps.Part(pkg)
				if old.own[part] == "" && part != androidapps.PartWifi {
					old.Records = append(old.Records, part)
				}
				old.Wifi = old.Wifi || part == androidapps.PartWifi
				old.own[part] = cmp.Or(old.own[part], sn.ID)
				continue
			}
			i := slices.IndexFunc(old.Apps, func(a oldApp) bool { return a.Package == pkg })
			if i < 0 {
				old.Apps = append(old.Apps, oldApp{Package: pkg, Label: pkg, At: at, snaps: map[androidapps.Part]string{}})
				i = len(old.Apps) - 1
			}
			a := &old.Apps[i]
			if _, newer := a.snaps[androidapps.Part(part)]; !newer {
				a.Parts, a.Bytes = append(a.Parts, androidapps.Part(part)), a.Bytes+size
				a.snaps[androidapps.Part(part)] = sn.ID
				if androidapps.Part(part) == androidapps.PartAPK {
					facts := androidapps.FactsOf(sn.Tags)
					a.MinSDK, a.ABIs, a.installer = facts.MinSDK, facts.ABIs, facts.Installer
				}
			}
			continue
		}
		for _, tag := range sn.Tags {
			name, ok := strings.CutPrefix(tag, "fileset:")
			if !ok {
				continue
			}
			old.At = max(old.At, at)
			if !slices.ContainsFunc(old.Sets, func(o oldSet) bool { return o.Name == name }) {
				old.Sets = append(old.Sets, oldSet{Name: name, Path: s.belowStorage(commonAncestor(sn.Paths)), At: at, Bytes: size, snap: sn.ID})
			}
		}
	}
	return old
}

// belowStorage is path relative to the shared storage, empty when it is not in
// there.
func (s *Service) belowStorage(path string) string {
	rest, ok := below(filepath.ToSlash(path), s.cfg.AndroidStorage)
	if !ok {
		return ""
	}
	return strings.Trim(rest, "/")
}

// nameOldPhone adds the names and settings the old phone left beside its
// backups. Without them the backups restore just as well.
func (s *Service) nameOldPhone(ctx context.Context, old *oldPhone, mode restic.Mode) {
	i := slices.IndexFunc(old.snaps, func(sn restic.Snapshot) bool { return slices.Contains(sn.Tags, phoneProfileTag) })
	if i >= 0 {
		p, err := s.readPhoneProfile(ctx, old.repo, old.snaps[i].ID, mode)
		if err != nil {
			log.Printf("android: reading the profile of the old phone: %v", scrubError(err))
		}
		old.Device, old.Settings = p.Device, p.Settings
		for i := range old.Apps {
			old.Apps[i].Label = cmp.Or(p.Labels[old.Apps[i].Package], old.Apps[i].Package)
		}
	}
	slices.SortStableFunc(old.Apps, func(a, b oldApp) int {
		return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
}

// moveSet is a folder to bring over and the excludes its backups use here.
type moveSet struct {
	Name     string   `json:"name"`
	Excludes []string `json:"excludes"`
}

type moveRequest struct {
	Repo    string    `json:"repo"`
	Key     string    `json:"key"`
	Apps    []string  `json:"apps"`
	Sets    []moveSet `json:"sets"`
	Wifi    bool      `json:"wifi"`
	Records []string  `json:"records"`
	Confirm bool      `json:"confirm"`
}

// The steps of a move, in the order it takes them.
const (
	moveApps  = "apps"
	moveFiles = "files"
)

// androidMove is the running move, or the last one.
type androidMove struct {
	Running  bool     `json:"running"`
	Step     string   `json:"step,omitempty"`
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Current  string   `json:"current,omitempty"`
	Installs int      `json:"installs"`
	Errors   []string `json:"errors"`
	EndedAt  int64    `json:"endedAt,omitempty"`
}

func (s *Service) setAndroidMove(f func(*androidMove)) {
	s.android.mu.Lock()
	f(&s.android.move)
	s.android.mu.Unlock()
}

func (s *Service) androidMoveNow() androidMove {
	s.android.mu.Lock()
	defer s.android.mu.Unlock()
	m := s.android.move
	m.Errors = append([]string{}, m.Errors...)
	if m.Running && m.Step == moveApps {
		m.Done, m.Current, m.Installs = s.android.job.Done, s.android.job.Current, s.android.job.Installs
	}
	return m
}

// plannedSet is a folder the move restores, with the entry it goes by here.
type plannedSet struct {
	entry store.FileSet
	old   oldSet
}

// startAndroidMove takes over the key of the old phone, lists its backups here
// and restores what was chosen in the background.
func (s *Service) startAndroidMove(ctx context.Context, req moveRequest) error {
	if !req.Confirm {
		return backup.ErrNotConfirmed
	}
	if s.androidJobNow().Running || !s.batchActive.CompareAndSwap(false, true) {
		return errAdoptBusy
	}
	started := false
	defer func() {
		if !started {
			s.batchActive.Store(false)
		}
	}()
	old, err := s.lookAtOldPhone(ctx, req.Repo, req.Key)
	if err != nil {
		return err
	}
	if err := s.takeOverPhoneKey(old.repo, cleanMoveKey(req.Key)); err != nil {
		return err
	}
	repoID := strings.TrimSpace(req.Repo)
	if err := s.importPhoneVersions(repoID, old); err != nil {
		return err
	}
	var problems []string
	run := s.moveRun(repoID, old, req, &problems)
	var sets []plannedSet
	for _, want := range req.Sets {
		i := slices.IndexFunc(old.Sets, func(o oldSet) bool { return o.Name == want.Name })
		if i < 0 {
			problems = append(problems, want.Name+": there is no backup of this folder")
			continue
		}
		entry, err := s.moveEntry(repoID, old.Sets[i], want)
		if err != nil {
			problems = append(problems, want.Name+": "+scrubError(err))
			continue
		}
		sets = append(sets, plannedSet{entry: entry, old: old.Sets[i]})
	}
	var appsCtx context.Context
	if len(run.items) > 0 {
		if appsCtx, err = s.claimAndroidRun(run); err != nil {
			return err
		}
	}
	s.setAndroidMove(func(m *androidMove) {
		*m = androidMove{Running: true, Step: moveFiles, Total: len(sets), Errors: problems}
		if appsCtx != nil {
			m.Step, m.Total = moveApps, len(run.items)
		}
	})
	started = true
	go func() {
		defer s.batchActive.Store(false)
		defer s.setAndroidMove(func(m *androidMove) { m.Running, m.Current, m.EndedAt = false, "", time.Now().Unix() })
		defer s.recoverOperation("move from an old phone", nil, func(msg string) {
			s.setAndroidMove(func(m *androidMove) { m.Errors = append(m.Errors, msg) })
		})
		if appsCtx != nil {
			s.runAndroid(appsCtx, run)
			job := s.androidJobNow()
			s.setAndroidMove(func(m *androidMove) { m.Installs, m.Errors = job.Installs, append(m.Errors, job.Errors...) })
		}
		s.restoreMovedSets(s.StopContext(), repoID, sets)
	}()
	return nil
}

// takeOverPhoneKey makes key the key of this phone's backups. A phone that has
// backups of its own keeps its key, or it could not open them any more.
func (s *Service) takeOverPhoneKey(repo, key string) error {
	sess := &emergencySession{
		source: store.KeyFromTyped, backupKey: key, sealingKey: key, encrypted: true,
		places: []emergencyPlace{{kitLocation: kitLocation{Location: repo}, State: placeReadable}},
	}
	err := s.adoptionRefusal(sess, false)
	if errors.Is(err, errAdoptSameKey) {
		return nil
	}
	if err != nil {
		return err
	}
	own, err := s.store.AndroidAppBackups()
	if err != nil {
		return err
	}
	if len(own) > 0 {
		return errAdoptOwnBackups
	}
	return s.storeAdoption(sess)
}

// importPhoneVersions lists the app backups of the old phone as versions of this
// one, so they can be restored one by one and cleaned up later.
func (s *Service) importPhoneVersions(repoID string, old oldPhone) error {
	known := map[string][]store.AndroidAppVersion{}
	for _, sn := range old.snaps {
		pkg, part := appOfTags(sn.Tags)
		if pkg == "" {
			continue
		}
		if _, read := known[pkg]; !read {
			rows, err := s.store.AndroidAppVersions(pkg)
			if err != nil {
				return err
			}
			known[pkg] = rows
		}
		if slices.ContainsFunc(known[pkg], func(v store.AndroidAppVersion) bool { return v.Repo == repoID && sameSnapshot(v.SnapshotID, sn.ID) }) {
			continue
		}
		b := store.AndroidAppBackup{Package: pkg, Part: part, Repo: repoID, SnapshotID: sn.ID, At: parseSnapshotTime(sn.Time).Unix(), Imported: true}
		facts := androidapps.FactsOf(sn.Tags)
		b.VersionCode, b.VersionName = facts.VersionCode, facts.VersionName
		b.MinSDK, b.ABIs, b.Installer = facts.MinSDK, joinABIs(facts.ABIs), facts.Installer
		if i := slices.IndexFunc(old.Apps, func(a oldApp) bool { return a.Package == pkg }); i >= 0 {
			b.Label = old.Apps[i].Label
		}
		if sn.Summary != nil {
			b.Bytes = clampToInt64(sn.Summary.TotalBytesProcessed)
		}
		if err := s.store.RecordAndroidAppBackup(b); err != nil {
			return err
		}
		if slices.Contains(sn.Tags, restic.ProtectedTag) {
			if err := s.protectImported(b); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) protectImported(b store.AndroidAppBackup) error {
	rows, err := s.store.AndroidAppVersions(b.Package)
	if err != nil {
		return err
	}
	for _, v := range rows {
		if v.Repo == b.Repo && v.SnapshotID == b.SnapshotID {
			return s.store.UpdateAndroidAppVersion(v.ID, v.Note, true)
		}
	}
	return nil
}

// moveRun is the restore of the chosen apps and of what belongs to the phone
// itself, each from its newest backup and without the parts this phone cannot
// write.
func (s *Service) moveRun(repoID string, old oldPhone, req moveRequest, problems *[]string) androidRun {
	run := androidRun{kind: "restore"}
	for _, pkg := range req.Apps {
		i := slices.IndexFunc(old.Apps, func(a oldApp) bool { return a.Package == pkg })
		if i < 0 {
			*problems = append(*problems, pkg+": there is no backup of this app")
			continue
		}
		it := androidItem{app: androidapps.App{Package: pkg, Label: old.Apps[i].Label, Installer: old.Apps[i].installer}, repoID: repoID, snaps: map[androidapps.Part]string{}}
		for part, id := range old.Apps[i].snaps {
			if s.androidTakes(run.kind, part) {
				it.snaps[part] = id
				it.parts = append(it.parts, part)
			}
		}
		if len(it.snaps) == 0 {
			*problems = append(*problems, old.Apps[i].Label+": this backup needs root")
			continue
		}
		run.items = append(run.items, it)
	}
	wanted, err := androidapps.ParseRecords(req.Records)
	if err != nil {
		*problems = append(*problems, err.Error())
	}
	if req.Wifi {
		wanted = append(wanted, androidapps.PartWifi)
	}
	for _, part := range wanted {
		id := old.own[part]
		if id == "" {
			continue
		}
		it := phoneItem(part, repoID)
		if !s.androidTakes(run.kind, part) {
			*problems = append(*problems, it.app.Label+": this backup needs root")
			continue
		}
		it.snaps = map[androidapps.Part]string{part: id}
		run.items = append(run.items, it)
	}
	return run
}

// moveEntry is the folder entry the old backups go on under here, created when
// this phone has none.
func (s *Service) moveEntry(repoID string, old oldSet, want moveSet) (store.FileSet, error) {
	if old.Path == "" {
		return store.FileSet{}, errors.New("the folder lay outside the phone's storage")
	}
	have, err := s.store.GetFileSetByName(old.Name)
	if err == nil {
		if have.Repo != repoID {
			return store.FileSet{}, errors.New("a folder with this name is backed up to another place")
		}
		return have, nil
	}
	entry := store.FileSet{Name: old.Name, Path: old.Path, Excludes: want.Excludes, Enabled: true, Repo: repoID, RepoChosen: store.RepoChosen}
	if err := s.validateFileSet(entry, false); err != nil {
		return store.FileSet{}, err
	}
	return s.createFileSet(entry, nil)
}

// restoreMovedSets puts the folders back where they lay. What the new phone
// has there stays, unless the backup holds a file of the same name.
func (s *Service) restoreMovedSets(ctx context.Context, repoID string, sets []plannedSet) {
	s.setAndroidMove(func(m *androidMove) { m.Step, m.Total, m.Done = moveFiles, len(sets), 0 })
	for _, set := range sets {
		s.setAndroidMove(func(m *androidMove) { m.Current = set.entry.Name })
		err := s.restoreMovedSet(ctx, set)
		s.setAndroidMove(func(m *androidMove) {
			m.Done++
			if err != nil {
				m.Errors = append(m.Errors, set.entry.Name+": "+scrubError(err))
			}
		})
	}
	if len(sets) > 0 {
		log.Printf("android: %d folders of the old phone restored from %q", len(sets), repoID)
	}
}

func (s *Service) restoreMovedSet(ctx context.Context, set plannedSet) error {
	plan, err := s.prepareRestoreFileSet(ctx, set.entry.ID, set.old.snap, "local", set.old.Path, true)
	if err != nil {
		return err
	}
	runID := s.beginRestoreRunAs(ctx, plan.setID)
	key := "files:" + plan.setName
	pctx, startedAt := s.progBegin(ctx, key, "restore")
	err = s.runRestoreFileSet(pctx, plan)
	return s.concludeFileSetRestore(runID, key, plan.snapshotID, err, startedAt)
}

func phoneMoveFail(w http.ResponseWriter, err error) {
	if code := moveCode(err); code != "" {
		writeJSON(w, http.StatusOK, codedFailEnvelope(err, code))
		return
	}
	writeJSON(w, http.StatusOK, failEnvelope(err))
}

// POST /api/android/move/look
func (h *Handler) handleAndroidMoveLook(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	var body struct {
		Repo string `json:"repo"`
		Key  string `json:"key"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	old, err := h.svc.lookAtOldPhone(r.Context(), body.Repo, body.Key)
	if err != nil {
		phoneMoveFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"phone": old}))
}

// POST /api/android/move
func (h *Handler) handleStartAndroidMove(w http.ResponseWriter, r *http.Request) {
	if !h.onlyOnAndroid(w) || !h.requireSignIn(w, r, "taking over the backups of another phone") {
		return
	}
	var body moveRequest
	if !decodeBody(w, r, &body) {
		return
	}
	if !h.staysHome(w, r, func() (bool, error) { return h.svc.otherBackupKey(cleanMoveKey(body.Key)), nil }) {
		return
	}
	ctx, cancel := h.svc.outlastRequest(r.Context())
	defer cancel()
	if err := h.svc.startAndroidMove(ctx, body); err != nil {
		phoneMoveFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"started": true}))
}

// GET /api/android/move
func (h *Handler) handleAndroidMove(w http.ResponseWriter, _ *http.Request) {
	if !h.onlyOnAndroid(w) {
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"move": h.svc.androidMoveNow()}))
}
