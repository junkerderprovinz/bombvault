package api

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// An emergency brings the backups of an install that is gone to this one. The
// person shows the key of those backups, with the recovery kit, through the
// group or typed. It is held in memory while they look at what it opens, and
// kept, sealed, only once they adopt it.

// emergencyTTL is how long the keys of an emergency stay in memory.
const emergencyTTL = 30 * time.Minute

// placeProbe is how long one place has to answer.
const placeProbe = 30 * time.Second

// The kinds the runs of store.KeyTargetID have on the server that takes a key
// over.
const (
	keyEventRead    = "keyread"
	keyEventAdopt   = "keyadopt"
	keyEventUndo    = "keyundo"
	keyEventSignIns = "keysignins"
)

// What a place an emergency looked into answered.
const (
	placeReadable    = "readable"
	placeMissing     = "missing"
	placeWrongKey    = "wrong-key"
	placeUnreachable = "unreachable"
	// placeNeedsSignIn is a remote place the emergency has no sign-in for, or
	// one that refused the sign-in it was tried with.
	placeNeedsSignIn = "sign-in"
)

var (
	errNoEmergency      = errors.New("the emergency has ended or was never started. Show the key again")
	errAdoptOwnBackups  = errors.New("this server has backups of its own, and taking over another key would leave them unreadable. To read the old backups without taking them over, open them from the Restore page")
	errAdoptSameKey     = errors.New("this server already backs up under that key, so there is nothing to take over")
	errAdoptNothingRead = errors.New("the key opens none of the places it was tried on, so it was not taken over")
	errAdoptInUse       = errors.New("backups were written under the key that was taken over, so it stays")
	errEmergencyKey     = errors.New("enter the password of the server that made the backups")
	errAdoptBusy        = errors.New("a backup or a restore is running. Wait until it has ended, then try again")
	// errSignInsExist is storing the sign-ins of a kit over ones this server
	// has, without the person having said so.
	errSignInsExist = errors.New("this server has sign-ins of its own, which the ones in the recovery kit would replace. Confirm that they may be replaced")
)

var emergencyCodes = []struct {
	err  error
	code string
}{
	{errNoEmergency, "emergency-ended"},
	{errAdoptOwnBackups, "adopt-own-backups"},
	{errAdoptSameKey, "adopt-same-key"},
	{errAdoptNothingRead, "adopt-nothing-readable"},
	{errAdoptInUse, "adopt-in-use"},
	{errEmergencyKey, "emergency-key"},
	{errPasswordNoKey, "password-no-key"},
	{errBackupKeyLocked, "backup-key-locked"},
	{errAdoptBusy, "adopt-busy"},
	{errSignInsExist, "sign-ins-exist"},
}

// emergencyPlace is one repository an emergency looked into.
type emergencyPlace struct {
	kitLocation
	State string `json:"state"`
}

// emergencySession is the emergency in progress. It lives in memory and ends
// with the process, on finish, on cancel and when its time is up.
type emergencySession struct {
	// id names the emergency in every request that acts on it, so that one
	// started in the meantime is not acted on in its place.
	id                    string
	source                string
	backupKey, sealingKey string
	// password is the login password typed in place of a key, until a place
	// was found that has the two keys for it.
	password   string
	origin     kitOrigin
	encrypted  bool
	creds      CloudCreds
	rcloneConf string
	// signIns are the saved sign-ins of the kit. byHand names the places the
	// person entered a sign-in for after the kit's did not open them, so those
	// go by handCreds, this server's default, from then on.
	signIns   []kitSignIn
	byHand    map[string]bool
	handCreds CloudCreds
	places    []emergencyPlace
	// place is where the person said the backups are. The places are what was
	// found there.
	place string
	// setUp says this server had backups or settings of its own when the
	// emergency began.
	setUp bool
	// signInsStored says the kit's sign-ins are this server's, so a place
	// behind an rclone remote can be looked into.
	signInsStored bool
	expires       time.Time
	timer         *time.Timer
}

// signInFor is the saved sign-in of the kit that place opens with, nil when it
// goes by the default.
func (sess *emergencySession) signInFor(place string) *kitSignIn {
	if sess.byHand[place] {
		return nil
	}
	for i, in := range sess.signIns {
		if in.holds(place) {
			return &sess.signIns[i]
		}
	}
	return nil
}

// credsFor are the keys place is tried with.
func (sess *emergencySession) credsFor(place string) CloudCreds {
	if sess.byHand[place] && sess.handCreds != (CloudCreds{}) {
		return sess.handCreds
	}
	if in := sess.signInFor(place); in != nil {
		return in.creds
	}
	return sess.creds
}

// emergencyView is what the routes of an emergency answer with. It names no
// key.
type emergencyView struct {
	// BackupKey is the state GET /api/status has under the same name.
	BackupKey string `json:"backupKey"`
	// Source and AdoptedAt describe the key that was taken over.
	Source    string `json:"source,omitempty"`
	AdoptedAt int64  `json:"adoptedAt,omitempty"`
	// Undoable says DELETE /api/emergency would put the server back under its
	// own key: one was taken over and no backup was written under it.
	Undoable bool `json:"undoable"`
	// Lost names what the old install had stored sealed that the settings
	// restore could not bring over, until POST /api/emergency/finish.
	Lost    *sealedLoss           `json:"lost,omitempty"`
	Session *emergencySessionView `json:"session,omitempty"`
}

// kitOrigin says whose kit an emergency reads and how old it is, as far as
// the kit or the deposit it came out of says. A typed key has no origin.
type kitOrigin struct {
	// OwnerID is the install a deposit was sealed by, empty for a kit that
	// was uploaded.
	OwnerID string `json:"ownerId,omitempty"`
	// Server is the name the install gave itself.
	Server string `json:"server,omitempty"`
	// WrittenAt is when the kit was written or the deposit sealed, in Unix
	// seconds, zero when the kit does not say.
	WrittenAt int64 `json:"writtenAt,omitempty"`
	// NewerWith names a member that lists a newer deposit of the same
	// install than the one that was opened.
	NewerWith string `json:"newerWith,omitempty"`
}

// signInsReplaced names the sign-ins of this server that storing the ones of
// the kit would replace.
type signInsReplaced struct {
	CloudSignIn  bool `json:"cloudSignIn"`
	RcloneConfig bool `json:"rcloneConfig"`
}

type emergencySessionView struct {
	// ID goes back with every request that acts on this emergency.
	ID     string `json:"id"`
	Source string `json:"source"`
	// Kit is shown to the person before anything is taken over.
	Kit       kitOrigin        `json:"kit"`
	Encrypted bool             `json:"encrypted"`
	Places    []emergencyPlace `json:"places"`
	ExpiresAt int64            `json:"expiresAt"`
	// CloudSignIn and RcloneConfig say the kit carries the shared sign-in of
	// its remote repositories, which POST /api/emergency/sign-ins stores.
	CloudSignIn  bool `json:"cloudSignIn"`
	RcloneConfig bool `json:"rcloneConfig"`
	// Replaces is what storing them would replace on this server.
	Replaces signInsReplaced `json:"replaces"`
	// SetUp says this server had backups or settings of its own before the
	// emergency, which taking over would replace.
	SetUp bool `json:"setUp"`
	// Refusal is the code adopting would be refused with, empty when it would
	// go through.
	Refusal string `json:"refusal,omitempty"`
}

func emergencyCode(err error) string {
	for _, c := range emergencyCodes {
		if errors.Is(err, c.err) {
			return c.code
		}
	}
	return ""
}

// keyRefusalCode is the code a refusal of a key route answers with, empty for
// an error that has none.
func keyRefusalCode(err error) string {
	return cmp.Or(emergencyCode(err), depositCode(err), kitCode(err))
}

// keyEvent writes one line about a key into the activity log, as a run of its
// own kind on a target of its own, and into the server log. It carries what
// happened and why it failed, never a key. A refusal with a code is stored as
// the code, so that the page says it in the reader's language.
func (s *Service) keyEvent(ctx context.Context, kind string, err error) {
	status, why := "success", ""
	if err != nil {
		status, why = "failed", cmp.Or(keyRefusalCode(err), truncateRunErr(err))
		log.Printf("api: %s refused: %s", kind, scrubError(err)) //nolint:gosec // G706: kind is a fixed literal and the error scrubbed
	} else {
		log.Printf("api: %s", kind) //nolint:gosec // G706: kind is a fixed literal
	}
	if s.store == nil {
		return
	}
	id, rErr := s.startRun(ctx, store.KeyTargetID, kind)
	if rErr == nil {
		rErr = s.store.FinishRun(id, status, "", 0, why)
	}
	if rErr != nil {
		log.Printf("api: %s is missing from the activity log: %v", kind, rErr) //nolint:gosec // G706: kind is a fixed literal
	}
}

// probePlaces tries the key on every place and says what each answered. A
// password that opens places and leads to no key is an error.
func (s *Service) probePlaces(ctx context.Context, sess *emergencySession, typed bool) error {
	if sess.place != "" {
		return s.lookBelow(ctx, sess)
	}
	return s.tryPlaces(ctx, sess, typed)
}

// tryPlaces is probePlaces for places that are known by their address.
func (s *Service) tryPlaces(ctx context.Context, sess *emergencySession, typed bool) error {
	if sess.password != "" {
		if err := s.keysFromPassword(ctx, sess); err != nil || sess.password != "" {
			return err
		}
	}
	encrypted := make([]bool, len(sess.places))
	eachPlace(sess.places, func(i int, p emergencyPlace) {
		sess.places[i].State, encrypted[i] = s.probePlace(ctx, sess, p.kitLocation, typed)
	})
	sess.encrypted = sess.encrypted || slices.Contains(encrypted, true)
	return nil
}

// eachPlace asks all places at once, so one that is out of reach costs its
// timeout and no more.
func eachPlace(places []emergencyPlace, ask func(int, emergencyPlace)) {
	var wg sync.WaitGroup
	for i, p := range places {
		wg.Go(func() { ask(i, p) })
	}
	wg.Wait()
}

// keysFromPassword looks for a place that has the keys for the password of
// sess, which takes their place. The password stays with sess while none has,
// so that a place that answers later can be asked again.
func (s *Service) keysFromPassword(ctx context.Context, sess *emergencySession) error {
	keys, errs := make([]serverKeys, len(sess.places)), make([]error, len(sess.places))
	eachPlace(sess.places, func(i int, p emergencyPlace) {
		repo, mode, state := s.reachPlace(sess, p.kitLocation)
		if state != "" {
			sess.places[i].State = state
			return
		}
		pctx, cancel := context.WithTimeout(ctx, placeProbe)
		defer cancel()
		if keys[i], errs[i] = s.keysBehind(pctx, repo, mode, sess.password); errs[i] != nil {
			sess.places[i].State = placeRefusal(errs[i])
		}
	})
	if at := slices.IndexFunc(keys, func(k serverKeys) bool { return k.BackupKey != "" }); at >= 0 {
		sess.backupKey, sess.sealingKey, sess.password = keys[at].BackupKey, keys[at].SealingKey, ""
		return nil
	}
	if slices.ContainsFunc(errs, func(err error) bool { return errors.Is(err, errPasswordNoKey) }) {
		return errPasswordNoKey
	}
	return nil
}

// reachPlace is how the repository at a place is opened, without a password,
// or the state of a place there is no point in asking. A local place is looked
// for below this server's mount under the folder it had on the old one.
func (s *Service) reachPlace(sess *emergencySession, loc kitLocation) (repo string, mode restic.Mode, state string) {
	repo = loc.Location
	if !restic.IsRemoteRepo(repo) {
		if loc.Folder == "" {
			return "", restic.Mode{}, placeMissing
		}
		resolved, err := s.resolveRepo(loc.Folder)
		if err != nil || localRepoMissing(resolved) {
			return "", restic.Mode{}, placeMissing
		}
		repo = resolved
	} else if isRcloneLocation(repo) {
		if !sess.signInsStored {
			return "", restic.Mode{}, placeNeedsSignIn
		}
	} else if len(cloudEnv(sess.credsFor(repo))) == 0 && !strings.Contains(repo, "@") {
		return "", restic.Mode{}, placeNeedsSignIn
	}
	// This server's rclone config goes along only once it is the kit's.
	return repo, restic.Mode{
		Env: cloudEnv(sess.credsFor(repo)), NoLock: true, NoAmbientCreds: !sess.signInsStored || !isRcloneLocation(repo),
	}, ""
}

// probePlace tries the key of sess on one place. encrypted says that it was
// the key that opened a place for a typed one, which says nothing about
// encryption itself.
func (s *Service) probePlace(ctx context.Context, sess *emergencySession, loc kitLocation, typed bool) (state string, encrypted bool) {
	repo, mode, state := s.reachPlace(sess, loc)
	if state != "" {
		return state, false
	}
	mode.Encrypted, mode.Password = sess.encrypted || typed, restickey.Derive(sess.backupKey)
	opens := func(m restic.Mode) error {
		pctx, cancel := context.WithTimeout(ctx, placeProbe)
		defer cancel()
		return s.engine.RepoOpensErr(pctx, repo, m)
	}
	err := opens(mode)
	if err == nil {
		return placeReadable, mode.Encrypted
	}
	if typed && !isRepoDefinitelyAbsent(err) {
		mode.Encrypted, mode.Password = false, ""
		if err = opens(mode); err == nil {
			return placeReadable, false
		}
	}
	return placeRefusal(err), false
}

// placeRefusal is the state of a place that did not open.
func placeRefusal(err error) string {
	switch {
	case isWrongKey(err):
		return placeWrongKey
	case signInRefused(err):
		return placeNeedsSignIn
	case isRepoDefinitelyAbsent(err):
		return placeMissing
	}
	return placeUnreachable
}

// signInRefused reports whether a remote answered that the sign-in is wrong,
// which says nothing about the key or the backups behind it.
func signInRefused(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return isAuthRefusal(low) || strings.Contains(low, "access denied") || strings.Contains(low, "forbidden") ||
		strings.Contains(low, "invalidaccesskeyid") || strings.Contains(low, "signaturedoesnotmatch")
}

// beginEmergency replaces the emergency in progress with sess.
func (s *Service) beginEmergency(sess *emergencySession) error {
	id, err := randomHex(16)
	if err != nil {
		return err
	}
	if sess.setUp, err = s.setUp(); err != nil {
		return err
	}
	s.emergencyMu.Lock()
	defer s.emergencyMu.Unlock()
	if s.emergency != nil {
		s.emergency.timer.Stop()
	}
	sess.id = id
	sess.expires = time.Now().Add(emergencyTTL)
	sess.timer = time.AfterFunc(emergencyTTL, func() { s.endEmergency(sess) })
	s.emergency = sess
	return nil
}

// endEmergency drops the keys of sess, or of whatever emergency is in progress
// when sess is nil.
func (s *Service) endEmergency(sess *emergencySession) {
	s.emergencyMu.Lock()
	defer s.emergencyMu.Unlock()
	if s.emergency == nil || (sess != nil && s.emergency != sess) {
		return
	}
	s.emergency.timer.Stop()
	s.emergency = nil
}

func (s *Service) currentEmergency() (*emergencySession, error) {
	s.emergencyMu.Lock()
	defer s.emergencyMu.Unlock()
	if s.emergency == nil || time.Now().After(s.emergency.expires) {
		return nil, errNoEmergency
	}
	return s.emergency, nil
}

// setUp reports whether this server has backups or settings of its own, which
// the ones an emergency brings back would replace.
func (s *Service) setUp() (bool, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return false, err
	}
	signIn, _ := s.decodeCloud(settings)
	if signIn != (CloudCreds{}) || settings.RcloneConf != "" {
		return true, nil
	}
	return s.store.HasOwnSetup()
}

// emergencyByID returns the emergency in progress when id names it. A
// request that carries the id of an emergency another one replaced, or none,
// acts on nothing.
func (s *Service) emergencyByID(id string) (*emergencySession, error) {
	sess, err := s.currentEmergency()
	if err != nil || id == "" || sess.id != id {
		return nil, errNoEmergency
	}
	return sess, nil
}

// backedUpSince reports whether this server wrote a backup at or after since:
// a run says so, or a repository that is none of places was created or
// opened for one. The runs of an entry go when the entry is deleted, and its
// repository stays.
func (s *Service) backedUpSince(places []emergencyPlace, since int64) (bool, error) {
	written, err := s.store.BackupsWrittenSince(since)
	if err != nil || written {
		return written, err
	}
	repos, err := s.store.RepoEstablishedSince(since)
	if err != nil {
		return false, err
	}
	named := map[string]bool{}
	for _, p := range places {
		if restic.IsRemoteRepo(p.Location) {
			named[p.Location] = true
		}
		if p.Folder != "" {
			if resolved, err := s.resolveRepo(p.Folder); err == nil {
				named[resolved] = true
			}
		}
	}
	return slices.ContainsFunc(repos, func(repo string) bool { return !named[repo] }), nil
}

// emergencyPlaces are the places the emergency in progress names, none
// without one.
func (s *Service) emergencyPlaces() []emergencyPlace {
	sess, err := s.currentEmergency()
	if err != nil {
		return nil
	}
	return sess.places
}

// adoptionRefusal says why the key of sess may not be taken over, nil when it
// may. running is false for the settings restore, which is the operation in
// progress itself.
func (s *Service) adoptionRefusal(sess *emergencySession, running bool) error {
	now := s.currentBackupKey()
	if now.unread {
		return errBackupKeyUnread
	}
	if running {
		return errAdoptBusy
	}
	if now.state != backupKeyLocked && sess.backupKey == now.key {
		return errAdoptSameKey
	}
	if !slices.ContainsFunc(sess.places, func(p emergencyPlace) bool { return p.State == placeReadable }) {
		return errAdoptNothingRead
	}
	// A locked key is the one case where the backups this server has are the
	// ones the new key is meant to open again.
	if now.state == backupKeyLocked {
		return nil
	}
	written, err := s.backedUpSince(sess.places, now.adoptedAt)
	if err != nil {
		return err
	}
	if written {
		return errAdoptOwnBackups
	}
	return nil
}

// signInsToReplace says which of this server's own sign-ins the ones of the
// emergency would replace.
func (s *Service) signInsToReplace(sess *emergencySession) (signInsReplaced, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return signInsReplaced{}, err
	}
	var out signInsReplaced
	if sess.creds != (CloudCreds{}) {
		own, _ := s.decodeCloud(settings)
		out.CloudSignIn = own != (CloudCreds{}) && own != sess.creds
	}
	if kit := strings.TrimSpace(sess.rcloneConf); kit != "" && settings.RcloneConf != "" {
		own, _ := s.decodeRcloneConf(settings)
		out.RcloneConfig = strings.TrimSpace(own) != kit
	}
	return out, nil
}

// EmergencyState describes the backup key and the emergency in progress.
func (s *Service) EmergencyState() (emergencyView, error) {
	now := s.currentBackupKey()
	view := emergencyView{BackupKey: now.state}
	if now.state != backupKeyOwn {
		view.Source, view.AdoptedAt = now.source, now.adoptedAt
		written, err := s.backedUpSince(s.emergencyPlaces(), now.adoptedAt)
		if err != nil {
			return emergencyView{}, err
		}
		view.Undoable = !written
		adopted, _, err := s.store.AdoptedKey()
		if err != nil {
			return emergencyView{}, err
		}
		view.Lost = readSealedLoss(adopted.Lost)
	}
	sess, err := s.currentEmergency()
	if err != nil {
		return view, nil //nolint:nilerr // no emergency in progress is an answer
	}
	replaces, err := s.signInsToReplace(sess)
	if err != nil {
		return emergencyView{}, err
	}
	view.Session = &emergencySessionView{
		ID: sess.id, Source: sess.source, Kit: sess.origin, Encrypted: sess.encrypted, Places: sess.places,
		ExpiresAt: sess.expires.Unix(), Refusal: emergencyCode(s.adoptionRefusal(sess, s.BackupInProgress())),
		CloudSignIn: sess.creds != (CloudCreds{}) || len(sess.signIns) > 0, RcloneConfig: strings.TrimSpace(sess.rcloneConf) != "",
		Replaces: replaces, SetUp: sess.setUp,
	}
	return view, nil
}

// emergencyRead is what the person shows to start an emergency: a recovery
// kit, with the age identity that opens a sealed one, or the login password or
// the key of the server that made the backups, with where they are and the
// sign-in there. Place is looked through for sections, Places are repositories
// themselves.
type emergencyRead struct {
	Kit      string      `json:"kit"`
	Identity string      `json:"identity"`
	Key      string      `json:"key"`
	Place    string      `json:"place"`
	Places   []string    `json:"places"`
	Creds    *CloudCreds `json:"creds"`
}

// ReadEmergency starts an emergency from what the person showed and tries the
// key on the places it names. Nothing is stored.
func (s *Service) ReadEmergency(ctx context.Context, in emergencyRead) error {
	sess := &emergencySession{}
	typed := in.Kit == ""
	if typed {
		// The key is shown in blocks of eight, and people type it that way.
		key, password := strings.Join(strings.Fields(in.Key), ""), strings.TrimSpace(in.Key)
		sess.source = store.KeyFromTyped
		switch {
		case password == "":
			return errEmergencyKey
		case foreignKeyRe.MatchString(key):
			sess.backupKey, sess.sealingKey = key, key
		default:
			sess.password = password
		}
		if in.Creds != nil {
			sess.creds = *in.Creds
		}
		for _, place := range in.Places {
			if place = strings.TrimSpace(place); place != "" {
				sess.places = append(sess.places, emergencyPlace{kitLocation: typedLocation(place)})
			}
		}
		sess.place = strings.TrimSpace(in.Place)
	} else {
		kit, err := uploadedKit(in.Kit, in.Identity)
		if err != nil {
			return err
		}
		return s.beginEmergencyFromKit(ctx, kit, store.KeyFromKit, kitOrigin{})
	}
	if sess.places == nil {
		sess.places = []emergencyPlace{}
	}
	if err := s.probePlaces(ctx, sess, typed); err != nil {
		return err
	}
	return s.beginEmergency(sess)
}

// beginEmergencyFromKit starts an emergency from a recovery kit, whether it
// was uploaded or came out of a deposit. origin carries what only a deposit
// says; the name and the time come from the kit.
func (s *Service) beginEmergencyFromKit(ctx context.Context, kit recoveryKit, source string, origin kitOrigin) error {
	if !kit.HasKey {
		return errKitHasNoKey
	}
	origin.Server, origin.WrittenAt = kit.Server, kit.WrittenAt
	sess := &emergencySession{
		source: source, backupKey: kit.appKey, sealingKey: kit.sealingKey, origin: origin,
		encrypted: kit.Encrypted, creds: kit.creds, rcloneConf: kit.rcloneConf, signIns: kit.signIns,
		places: []emergencyPlace{},
	}
	for _, loc := range kit.Locations {
		sess.places = append(sess.places, emergencyPlace{kitLocation: loc})
	}
	if err := s.probePlaces(ctx, sess, false); err != nil {
		return err
	}
	return s.beginEmergency(sess)
}

// AdoptEmergencyKey makes the key of the emergency id names the key of this
// server's backups. It is the first thing an emergency stores: the key,
// sealed under APP_KEY, and whether the repositories carry a password.
func (s *Service) AdoptEmergencyKey(id string) error {
	sess, err := s.emergencyByID(id)
	if err != nil {
		return err
	}
	if err := s.adoptionRefusal(sess, s.BackupInProgress()); err != nil {
		return err
	}
	return s.storeAdoption(sess)
}

// storeAdoption keeps the key of sess as the key of this server's backups.
func (s *Service) storeAdoption(sess *emergencySession) error {
	enc, err := secret.Encrypt(s.cfg.AppKey, []byte(sess.backupKey))
	if err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	if err := s.store.SetAdoptedKey(enc, sess.source, settings.EncryptionEnabled); err != nil {
		return err
	}
	s.forgetBackupKey()
	_, err = s.store.MutateSettings(func(settings *store.Settings) error {
		settings.EncryptionEnabled = sess.encrypted
		return nil
	})
	return err
}

// CancelEmergency ends the emergency id names and stores nothing. What an
// earlier emergency took over stays as it is.
func (s *Service) CancelEmergency(id string) error {
	sess, err := s.emergencyByID(id)
	if err != nil {
		return err
	}
	s.endEmergency(sess)
	return nil
}

// FinishEmergency ends the emergency and keeps what it took over. After the
// restart a settings restore ends in there is no emergency left to name, and
// the call only closes the list of what could not be brought over.
func (s *Service) FinishEmergency(id string) error {
	if _, err := s.currentEmergency(); err == nil {
		sess, err := s.emergencyByID(id)
		if err != nil {
			return err
		}
		s.endEmergency(sess)
	}
	if err := s.store.ClearReplacedSignIns(); err != nil {
		return err
	}
	return s.store.ClearAdoptedLoss()
}

// restoreReplacedSignIns puts back the sign-ins an emergency stored a kit's
// over: the default sign-in's keys, or none when there was no default, and
// the rclone config. What it added goes: the off-site targets it made for the
// kit's places, then the saved sign-ins nothing names any more.
func (s *Service) restoreReplacedSignIns() error {
	before, found, err := s.store.ReplacedSignIns()
	if err != nil || !found {
		return err
	}
	creds, err := s.decodeSharedBlob(before.CloudConf)
	if err != nil {
		return err
	}
	if err := s.writeDefaultSignIn(creds, false); err != nil {
		return err
	}
	if _, err := s.store.MutateSettings(func(settings *store.Settings) error {
		settings.RcloneConf = before.RcloneConf
		return nil
	}); err != nil {
		return err
	}
	if err := s.writeRcloneFile(before.RcloneConf); err != nil {
		return err
	}
	for _, id := range before.Added.Targets {
		if err := s.store.DeleteOffsiteTarget(id); err != nil {
			return err
		}
	}
	for _, id := range before.Added.SignIns {
		s.removeCredSet(id)
	}
	for _, id := range before.Added.SharedRepos {
		if err := s.store.DeleteSharedRepo(id); err != nil {
			return err
		}
	}
	return s.store.ClearReplacedSignIns()
}

// UndoAdoption puts the server back under its own key and its own sign-ins
// and ends the emergency. A key that backups were written under stays, since
// those would be lost.
func (s *Service) UndoAdoption() error {
	if s.BackupInProgress() {
		return errAdoptBusy
	}
	now := s.currentBackupKey()
	if now.state != backupKeyOwn {
		written, err := s.backedUpSince(s.emergencyPlaces(), now.adoptedAt)
		if err != nil {
			return err
		}
		if written {
			return errAdoptInUse
		}
		adopted, _, err := s.store.AdoptedKey()
		if err != nil {
			return err
		}
		if err := s.store.ClearAdoptedKey(); err != nil {
			return err
		}
		s.forgetBackupKey()
		if before := adopted.EncryptionBefore; before != nil {
			if _, err := s.store.MutateSettings(func(settings *store.Settings) error {
				settings.EncryptionEnabled = *before
				return nil
			}); err != nil {
				return err
			}
		}
	}
	if err := s.restoreReplacedSignIns(); err != nil {
		return err
	}
	s.endEmergency(nil)
	return nil
}

// StoreEmergencySignIns saves the sign-ins the kit of the emergency carries, so
// the places it names can be reached before any settings come back, and looks
// into those places again. They are sealed under APP_KEY like every sign-in
// typed in by hand. Sign-ins this server has of its own are replaced only with
// replace, and kept for an undo.
func (s *Service) StoreEmergencySignIns(ctx context.Context, id string, replace bool) error {
	sess, err := s.emergencyByID(id)
	if err != nil {
		return err
	}
	replaces, err := s.signInsToReplace(sess)
	if err != nil {
		return err
	}
	if (replaces.CloudSignIn || replaces.RcloneConfig) && !replace {
		return errSignInsExist
	}
	if err := s.keepSignInsForUndo(); err != nil {
		return err
	}
	if sess.creds != (CloudCreds{}) {
		if err := s.SetCloudCreds(sess.creds); err != nil {
			return err
		}
	}
	if strings.TrimSpace(sess.rcloneConf) != "" {
		if err := s.SetRcloneConf(sess.rcloneConf); err != nil {
			return err
		}
	}
	if err := s.storeKitSignIns(sess); err != nil {
		return err
	}
	sess.signInsStored = true
	return s.probePlaces(ctx, sess, sess.source == store.KeyFromTyped)
}

// keepSignInsForUndo remembers what this server has, once per emergency.
func (s *Service) keepSignInsForUndo() error {
	// The copy kept for an undo has to hold the tokens rclone refreshed.
	if err := s.WriteRcloneConfFile(); err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	own, err := s.decodeCloud(settings)
	if err != nil {
		return err
	}
	sealed, err := s.sealSharedBlob(own)
	if err != nil {
		return err
	}
	return s.store.KeepReplacedSignIns(store.ReplacedSignIns{CloudConf: sealed, RcloneConf: settings.RcloneConf})
}

// storeKitSignIns saves the kit's saved sign-ins. One with the keys of a saved
// sign-in this server has is that one.
func (s *Service) storeKitSignIns(sess *emergencySession) error {
	var added []string
	err := s.editCloudCredSets(func(sets []CloudCredSet) []CloudCredSet {
		added = nil
		for i := range sess.signIns {
			in := &sess.signIns[i]
			if at := slices.IndexFunc(sets, func(c CloudCredSet) bool { return c.KeptFor == "" && c.CloudCreds == in.creds }); at >= 0 {
				in.id = sets[at].ID
				continue
			}
			in.id = newCredSetID()
			added = append(added, in.id)
			sets = append(sets, CloudCredSet{ID: in.id, Name: freeSetName(sets, cmp.Or(in.name, defaultSignInName)), CloudCreds: in.creds})
		}
		return sets
	})
	if err != nil {
		return err
	}
	return s.store.NoteAddedInEmergency(store.AddedInEmergency{SignIns: added})
}

// TryEmergencyPlacesAgain looks into the places of the emergency again after
// the person did something about the ones that did not open. One that refused
// its sign-in goes by this server's default sign-in and rclone config from then
// on, whatever the kit says for it.
func (s *Service) TryEmergencyPlacesAgain(ctx context.Context, id string) error {
	sess, err := s.emergencyByID(id)
	if err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	if sess.handCreds, err = s.decodeCloud(settings); err != nil {
		return err
	}
	if sess.byHand == nil {
		sess.byHand = map[string]bool{}
	}
	for _, p := range sess.places {
		if p.State == placeNeedsSignIn {
			sess.byHand[p.Location] = true
		}
	}
	sess.signInsStored = true
	return s.probePlaces(ctx, sess, sess.source == store.KeyFromTyped)
}

// AttachEmergencyPlaces gives this server the off-site targets of the places a
// kit names, with the sign-in each opens with, for a section's copies and for a
// self-backup that lies in a storage location. Without a settings backup they
// are all it learns about the old install's copies. A target at the place
// already keeps what it has, apart from a sign-in it lacks.
func (s *Service) AttachEmergencyPlaces(ctx context.Context, id string) error {
	sess, err := s.emergencyByID(id)
	if err != nil {
		return err
	}
	// A place can read through the sign-ins in memory, which the targets cannot.
	// What would replace this server's own waits for the person to agree.
	if !sess.signInsStored {
		err := s.StoreEmergencySignIns(ctx, id, false)
		if err != nil && !errors.Is(err, errSignInsExist) {
			return err
		}
	}
	if err := s.keepSignInsForUndo(); err != nil {
		return err
	}
	var added, shared []string
	for _, p := range sess.places {
		ref := ""
		if in := sess.signInFor(p.Location); in != nil {
			ref = in.id
		}
		if p.Kind == kitShared {
			recorded, made, err := s.attachSharedPlace(ctx, p, ref)
			if err != nil {
				return err
			}
			if recorded != "" {
				shared = append(shared, recorded)
			}
			added = append(added, made...)
			continue
		}
		if p.Domain == "" || !restic.IsRemoteRepo(p.Location) {
			continue
		}
		if p.Kind == kitLocal && p.Domain != "config" {
			if err := s.attachOwnFolder(p, ref); err != nil {
				return err
			}
			continue
		}
		made, err := s.attachOffsiteTarget(p, ref)
		if err != nil {
			return err
		}
		if made != "" {
			added = append(added, made)
		}
	}
	return s.store.NoteAddedInEmergency(store.AddedInEmergency{Targets: added, SharedRepos: shared})
}

// attachOffsiteTarget makes sure a section has a target at the place and says
// which one it made, empty when it was there.
func (s *Service) attachOffsiteTarget(p emergencyPlace, ref string) (string, error) {
	targets, err := s.store.OffsiteTargetsForDomain(p.Domain)
	if err != nil {
		return "", err
	}
	if at := slices.IndexFunc(targets, func(t store.OffsiteTarget) bool { return sameRepoLocation(t.Repo, p.Location) }); at >= 0 {
		t := targets[at]
		signIn := ref != "" && t.CredsRef == ""
		// Only the server that holds a shared repository forgets there.
		appendOnly := p.Kind == kitShared && !t.Immutable
		if !signIn && !appendOnly {
			return "", nil
		}
		if signIn {
			t.CredsRef = ref
		}
		t.Immutable = t.Immutable || appendOnly
		_, err := s.store.UpsertOffsiteTarget(t)
		return "", err
	}
	name, err := s.freeTargetName(cmp.Or(p.Name, locationName(p.Location)), "")
	if err != nil {
		return "", err
	}
	order, err := s.nextOffsiteSortOrder(p.Domain)
	if err != nil {
		return "", err
	}
	made, err := s.store.UpsertOffsiteTarget(store.OffsiteTarget{
		Domain: p.Domain, Name: name, Repo: p.Location, CredsRef: ref, Enabled: true, SortOrder: order,
		Immutable: p.Kind == kitShared,
	})
	return made.ID, err
}

// attachOwnFolder gives a section whose own folder lies at a remote place the
// sign-in that opens it.
func (s *Service) attachOwnFolder(p emergencyPlace, ref string) error {
	if ref == "" {
		return nil
	}
	row, ok, err := s.store.PrimaryRemoteTarget(p.Domain)
	if err != nil || (ok && row.CredsRef != "") {
		return err
	}
	row.Repo, row.CredsRef, row.Enabled = p.Location, ref, true
	_, err = s.store.UpsertPrimaryRemoteTarget(p.Domain, row)
	return err
}

func (h *Handler) answerEmergency(w http.ResponseWriter, ctx context.Context, kind string, err error) {
	if kind != "" {
		h.svc.keyEvent(ctx, kind, err)
	}
	if err != nil {
		if code := emergencyCode(err); code != "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error(), "code": code})
			return
		}
		kitFail(w, err)
		return
	}
	view, err := h.svc.EmergencyState()
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"emergency": view}))
}

// handleEmergencyState serves GET /api/emergency.
func (h *Handler) handleEmergencyState(w http.ResponseWriter, r *http.Request) {
	h.answerEmergency(w, r.Context(), "", nil)
}

// handleEmergencyRead serves POST /api/emergency/read with the body
// {kit, identity} or {key, place, creds}, with places in place of place for
// repositories known by their address.
func (h *Handler) handleEmergencyRead(w http.ResponseWriter, r *http.Request) {
	var body emergencyRead
	if !decodeBody(w, r, &body) {
		return
	}
	h.answerEmergency(w, r.Context(), keyEventRead, h.svc.ReadEmergency(r.Context(), body))
}

// emergencyAct is the body of the requests that act on an emergency: the id
// its read answered with and, for the sign-ins, that this server's own may be
// replaced.
type emergencyAct struct {
	Session string `json:"session"`
	Replace bool   `json:"replace"`
}

// handleEmergencyAdopt serves POST /api/emergency/adopt with the body
// {session}.
func (h *Handler) handleEmergencyAdopt(w http.ResponseWriter, r *http.Request) {
	var body emergencyAct
	if !decodeBody(w, r, &body) || !h.requirePerson(w, r, "taking over a backup key") {
		return
	}
	h.answerEmergency(w, r.Context(), keyEventAdopt, h.svc.AdoptEmergencyKey(body.Session))
}

// handleEmergencyFinish serves POST /api/emergency/finish with the body
// {session}: the keys of the emergency leave memory and what was taken over
// stays.
func (h *Handler) handleEmergencyFinish(w http.ResponseWriter, r *http.Request) {
	var body emergencyAct
	if !decodeBody(w, r, &body) {
		return
	}
	h.answerEmergency(w, r.Context(), "", h.svc.FinishEmergency(body.Session))
}

// handleEmergencySignIns serves POST /api/emergency/sign-ins with the body
// {session, replace}.
func (h *Handler) handleEmergencySignIns(w http.ResponseWriter, r *http.Request) {
	var body emergencyAct
	if !decodeBody(w, r, &body) || !h.requirePerson(w, r, "storing the sign-ins of a recovery kit") {
		return
	}
	h.answerEmergency(w, r.Context(), keyEventSignIns, h.svc.StoreEmergencySignIns(r.Context(), body.Session, body.Replace))
}

// handleEmergencyTryAgain serves POST /api/emergency/try-again with the body
// {session}.
func (h *Handler) handleEmergencyTryAgain(w http.ResponseWriter, r *http.Request) {
	var body emergencyAct
	if !decodeBody(w, r, &body) || !h.requirePerson(w, r, "trying the sign-ins of this server on the places of a recovery kit") {
		return
	}
	h.answerEmergency(w, r.Context(), keyEventSignIns, h.svc.TryEmergencyPlacesAgain(r.Context(), body.Session))
}

// handleEmergencyAttach serves POST /api/emergency/attach with the body
// {session}.
func (h *Handler) handleEmergencyAttach(w http.ResponseWriter, r *http.Request) {
	var body emergencyAct
	if !decodeBody(w, r, &body) || !h.requirePerson(w, r, "taking over the storage locations of a recovery kit") {
		return
	}
	h.answerEmergency(w, r.Context(), "", h.svc.AttachEmergencyPlaces(r.Context(), body.Session))
}

// handleEmergencyCancel serves DELETE /api/emergency?session=: the emergency
// ends and nothing is stored or undone.
func (h *Handler) handleEmergencyCancel(w http.ResponseWriter, r *http.Request) {
	if !sameSiteOnly(w, r) {
		return
	}
	h.answerEmergency(w, r.Context(), "", h.svc.CancelEmergency(r.URL.Query().Get("session")))
}

// handleEmergencyUndo serves POST /api/emergency/undo: the key that was taken
// over and the sign-ins that were replaced go back to what they were.
func (h *Handler) handleEmergencyUndo(w http.ResponseWriter, r *http.Request) {
	if !crossOriginGuard(w, r) || !h.requirePerson(w, r, "putting the backup key back") {
		return
	}
	h.answerEmergency(w, r.Context(), keyEventUndo, h.svc.UndoAdoption())
}
