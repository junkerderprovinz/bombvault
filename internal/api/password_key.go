package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The login password opens this server's backups after a total loss. Every
// repository of its own has a second restic key for that password. restic
// alone gives the data back that way, but the definitions and the settings
// are sealed with keys of their own, so the user name of the password's key
// carries those, locked with the same password.

// passwordKeyUser starts the user name of every key added for a login
// password. The locked keys follow it.
const passwordKeyUser = "bombvault-password:"

// maxRepoKeys is how many keys a repository may have before none is added for
// a password. restic tries twenty and then gives up, so a repository that
// keeps every old key would shut out this server itself.
const maxRepoKeys = 16

const (
	passwordKeyListing = time.Minute
	// A key is added and removed under a lock restic waits five minutes for.
	passwordKeyChange = 6 * time.Minute
	passwordKeysEvery = time.Hour
)

// heardPassword is the login password somebody set or signed in with last. It
// stays in memory alone, for the places that take it later.
type heardPassword struct {
	password, mark string
}

// errPasswordNoKey is a repository whose password opens it and leads nowhere
// else, such as one restic made with a password of its own.
var errPasswordNoKey = errors.New("this password opens the repository, but it does not lead to the key of the server that made it. Use that server's APP_KEY or its recovery kit")

// serverKeys are the two keys a restore needs: the one the backups and the
// definitions are under, and the APP_KEY the settings are sealed with. They
// are the backupKey and sealingKey of an emergency.
type serverKeys struct {
	BackupKey  string `json:"backupKey"`
	SealingKey string `json:"sealingKey"`
}

// lock returns the user name of a key for password.
func (k serverKeys) lock(password string) (string, error) {
	plain, err := json.Marshal(k)
	if err != nil {
		return "", err
	}
	locked, err := lockWith(plain, password, exportLockWork)
	if err != nil {
		return "", err
	}
	return passwordKeyUser + base64.StdEncoding.EncodeToString(locked), nil
}

// unlockServerKeys reads the user name of a key added for password.
func unlockServerKeys(user, password string) (serverKeys, bool) {
	locked, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(user, passwordKeyUser))
	if err != nil {
		return serverKeys{}, false
	}
	plain, err := unlockPart(locked, password)
	if err != nil {
		return serverKeys{}, false
	}
	var k serverKeys
	if json.Unmarshal(plain, &k) != nil || !foreignKeyRe.MatchString(k.BackupKey) || !foreignKeyRe.MatchString(k.SealingKey) {
		return serverKeys{}, false
	}
	return k, true
}

// keysBehind opens repo with a login password and returns the keys that
// password leads to. An append-only repository can hold several keys for one
// password, and the newest has the keys that counted last.
func (s *Service) keysBehind(ctx context.Context, repo string, mode restic.Mode, typed string) (serverKeys, error) {
	eng, err := s.sharedEngine()
	if err != nil {
		return serverKeys{}, err
	}
	mode.Encrypted, mode.Password = true, strings.TrimSpace(typed)
	keys, err := eng.Keys(ctx, repo, mode)
	if err != nil {
		return serverKeys{}, err
	}
	keys = slices.DeleteFunc(keys, func(k restic.Key) bool { return !strings.HasPrefix(k.UserName, passwordKeyUser) })
	slices.SortStableFunc(keys, func(a, b restic.Key) int { return cmp.Compare(b.Created, a.Created) })
	for _, k := range keys[:min(len(keys), maxRepoKeys)] {
		if found, ok := unlockServerKeys(k.UserName, mode.Password); ok {
			return found, nil
		}
	}
	return serverKeys{}, errPasswordNoKey
}

// passwordMark stands for the login password and the backup key in what is
// stored about the keys, empty without a password and on a node, which has no
// login of its own. It is made from the salted hash, so it gives nothing to
// guess the password against.
func (s *Service) passwordMark() (string, error) {
	if s.cfg.Mode == config.ModeNode {
		return "", nil
	}
	hash, err := s.store.PasswordHashOf(ownerID)
	if err != nil || hash == "" {
		return "", err
	}
	sum := sha256.Sum256([]byte(hash + "\n" + s.resticHost()))
	return hex.EncodeToString(sum[:]), nil
}

// passwordPlaces are the repositories the login password is to open: this
// server's own encrypted ones that are there. What a home placed here is under
// another password, and a storage location that is switched off is left alone.
func (s *Service) passwordPlaces() ([]RepoMode, error) {
	if _, err := s.backupKey(); err != nil {
		return nil, nil //nolint:nilerr // without its key this server opens no repository
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	off := map[string]bool{}
	for _, domain := range offsiteConfigDomains {
		if own, err := s.ownRepoFor(settings, domain); err == nil && own != "" && s.refuseOwnFolderOff(settings, domain) != nil {
			off[own] = true
		}
	}
	repos, err := s.OwnRepos()
	if err != nil {
		return nil, err
	}
	password := s.backupPassword()
	return slices.DeleteFunc(repos, func(r RepoMode) bool {
		return !r.Mode.Encrypted || r.Mode.Password != password || r.Mode.Sharing != restic.SharingNone ||
			off[r.Repo] || !s.repoIsThere(r.Repo)
	}), nil
}

// repoIsThere reports whether a repository was made at repo, reachable or not.
func (s *Service) repoIsThere(repo string) bool {
	return s.recordedEstablishment(repo) != repoNeverEstablished || (!restic.IsRemoteRepo(repo) && !localRepoMissing(repo))
}

// openBackupsWith gives the repositories a key for the login password typed,
// in the background, and removes the keys of the passwords before it. A place
// that does not answer is tried again every hour.
func (s *Service) openBackupsWith(typed string) {
	mark, err := s.passwordMark()
	if err != nil {
		log.Printf("api: the login password does not open the backups yet: %v", err)
		return
	}
	// restic trims the file a password comes in.
	s.heardPassword.Store(&heardPassword{password: strings.TrimSpace(typed), mark: mark})
	s.passwordKeyWork.Go(func() { s.tidyPasswordKeys(s.StopContext()) })
}

// addPasswordKeys sees to every place the password heard does not open yet. A
// password heard meanwhile takes over from it. The caller holds passwordKeyMu.
func (s *Service) addPasswordKeys(ctx context.Context) error {
	heard := s.heardPassword.Load()
	if heard == nil {
		return nil
	}
	current := func() bool {
		mark, err := s.passwordMark()
		return err == nil && mark != "" && mark == heard.mark && ctx.Err() == nil && s.heardPassword.Load() == heard
	}
	if !current() {
		return nil
	}
	places, err := s.passwordPlaces()
	if err != nil {
		return err
	}
	known, err := s.passwordKeysByRepo()
	if err != nil {
		return err
	}
	places = slices.DeleteFunc(places, func(r RepoMode) bool { return known[r.Repo].Mark == heard.mark })
	if len(places) == 0 {
		return nil
	}
	eng, err := s.sharedEngine()
	if err != nil {
		return err
	}
	for _, r := range places {
		if !current() {
			return nil
		}
		if err := s.addPasswordKey(ctx, eng, r, *heard, current); err != nil {
			log.Printf("api: %s does not open with the login password yet: %s", shortRepoName(r.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
	return nil
}

func (s *Service) passwordKeysByRepo() (map[string]store.PasswordKey, error) {
	rows, err := s.store.PasswordKeys()
	if err != nil {
		return nil, err
	}
	out := make(map[string]store.PasswordKey, len(rows))
	for _, k := range rows {
		out[k.Repo] = k
	}
	return out, nil
}

// addPasswordKey has the password open the repository of r and no older one,
// where its server lets go of the older key. The place stays unsettled when
// current ends meanwhile, since the mark can then stand for a newer password.
func (s *Service) addPasswordKey(ctx context.Context, eng sharedEngine, r RepoMode, heard heardPassword, current func() bool) error {
	keys, err := s.keysOf(ctx, eng, r)
	if err != nil {
		return err
	}
	want := serverKeys{SealingKey: s.cfg.AppKey}
	if want.BackupKey, err = s.backupKey(); err != nil {
		return err
	}
	if err := s.store.SavePasswordKey(store.PasswordKey{Repo: r.Repo, State: store.PasswordKeyUnsettled, At: time.Now().Unix()}); err != nil {
		return err
	}
	ours := s.passwordKeysIn(keys)
	at := slices.IndexFunc(ours, func(k restic.Key) bool {
		found, ok := unlockServerKeys(k.UserName, heard.password)
		return ok && found == want
	})
	if at < 0 {
		if len(keys) >= maxRepoKeys {
			return fmt.Errorf("it has %d keys already", len(keys))
		}
		user, err := want.lock(heard.password)
		if err != nil {
			return err
		}
		kctx, cancel := context.WithTimeout(ctx, passwordKeyChange)
		err = eng.AddKey(kctx, r.Repo, r.Mode, heard.password, s.resticHost(), user)
		cancel()
		if err != nil {
			return err
		}
		if keys, err = s.keysOf(ctx, eng, r); err != nil {
			return err
		}
		ours = s.passwordKeysIn(keys)
		if at = slices.IndexFunc(ours, func(k restic.Key) bool { return k.UserName == user }); at < 0 {
			return errors.New("the key was added and is not listed")
		}
	}
	row := store.PasswordKey{Repo: r.Repo, KeyID: ours[at].ID, State: store.PasswordKeyHeld, Mark: heard.mark, At: time.Now().Unix()}
	if s.removeKeys(ctx, eng, r, slices.Delete(ours, at, at+1)) > 0 {
		row.State = store.PasswordKeyOlder
	}
	if !current() {
		return nil
	}
	return s.store.SavePasswordKey(row)
}

// keysOf lists the keys of a repository. A remote that refused its sign-in is
// left alone, as every run leaves it.
func (s *Service) keysOf(ctx context.Context, eng sharedEngine, r RepoMode) ([]restic.Key, error) {
	if remote := remoteOfRcloneRepo(r.Repo); remote != "" && s.restingSignIns.resting(remote, time.Now()) {
		return nil, errSignInResting{remote: remote}
	}
	ctx, cancel := context.WithTimeout(ctx, passwordKeyListing)
	defer cancel()
	return eng.Keys(ctx, r.Repo, r.Mode)
}

// passwordKeysIn picks the keys this server added for a login password.
func (s *Service) passwordKeysIn(keys []restic.Key) []restic.Key {
	var ours []restic.Key
	for _, k := range keys {
		if k.HostName == s.resticHost() && strings.HasPrefix(k.UserName, passwordKeyUser) {
			ours = append(ours, k)
		}
	}
	return ours
}

// removeKeys takes keys out of a repository and returns how many stay. An
// append-only one is not asked, since it refuses.
func (s *Service) removeKeys(ctx context.Context, eng sharedEngine, r RepoMode, keys []restic.Key) (left int) {
	if r.AppendOnly {
		return len(keys)
	}
	for _, k := range keys {
		kctx, cancel := context.WithTimeout(ctx, passwordKeyChange)
		err := eng.RemoveKey(kctx, r.Repo, r.Mode, k.ID)
		cancel()
		if err != nil {
			left++
			log.Printf("api: %s keeps the key of an older login password: %s", shortRepoName(r.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
	return left
}

// forgetLoginPassword takes the keys back in the background once the login has
// no password any more.
func (s *Service) forgetLoginPassword() {
	if mark, err := s.passwordMark(); err != nil || mark != "" {
		return
	}
	s.heardPassword.Store(nil)
	s.passwordKeyWork.Go(func() { s.tidyPasswordKeys(s.StopContext()) })
}

// StartPasswordKeys keeps trying the places that did not take the login
// password or kept the key of an older one, until the service stops.
func (s *Service) StartPasswordKeys() {
	go func() {
		ctx := s.StopContext()
		tick := time.NewTicker(passwordKeysEvery)
		defer tick.Stop()
		for {
			s.tidyPasswordKeys(ctx)
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

// tidyPasswordKeys has the login password open every place and removes what it
// does not need: the keys older passwords still have beside it, or all of them
// where there is no password.
func (s *Service) tidyPasswordKeys(ctx context.Context) {
	s.passwordKeyMu.Lock()
	defer s.passwordKeyMu.Unlock()
	if err := s.addPasswordKeys(ctx); err != nil {
		log.Printf("api: the login password does not open every backup yet: %s", scrubError(err)) //nolint:gosec // G706: the error is scrubbed
	}
	opens, err := s.passwordMark()
	if err != nil {
		log.Printf("api: the keys of the login password: %v", err)
		return
	}
	rows, err := s.store.PasswordKeys()
	if err != nil {
		log.Printf("api: the keys of the login password: %v", err)
		return
	}
	for _, row := range rows {
		if opens != "" && (row.State != store.PasswordKeyOlder || row.Mark != opens) {
			continue
		}
		if now, err := s.passwordMark(); err != nil || now != opens || ctx.Err() != nil {
			return
		}
		if err := s.tidyPasswordKey(ctx, row, opens != ""); err != nil {
			log.Printf("api: %s may still open with a login password that is gone: %s", shortRepoName(row.Repo), scrubError(err)) //nolint:gosec // G706: the name is shortened and the error scrubbed
		}
	}
}

// tidyPasswordKey removes the keys of login passwords from one repository, all
// but the one row names when that is to stay.
func (s *Service) tidyPasswordKey(ctx context.Context, row store.PasswordKey, stays bool) error {
	r, known, err := s.repoOfPasswordKey(row.Repo)
	if err != nil {
		return err
	}
	if r.AppendOnly {
		if row.State == store.PasswordKeyOlder {
			return nil
		}
		row.State = store.PasswordKeyOlder
		return s.store.SavePasswordKey(row)
	}
	if !restic.IsRemoteRepo(row.Repo) && localRepoMissing(row.Repo) && (!s.repoEstablished(row.Repo) || s.destinationMounted(row.Repo)) {
		return s.store.ForgetPasswordKey(row.Repo)
	}
	if !stays {
		row.State, row.Mark = store.PasswordKeyUnsettled, ""
		if err := s.store.SavePasswordKey(row); err != nil {
			return err
		}
	}
	eng, err := s.sharedEngine()
	if err != nil {
		return err
	}
	keys, err := s.keysOf(ctx, eng, r)
	if err != nil {
		if !known {
			return errors.Join(err, s.store.ForgetPasswordKey(row.Repo))
		}
		return err
	}
	unwanted := slices.DeleteFunc(s.passwordKeysIn(keys), func(k restic.Key) bool { return stays && k.ID == row.KeyID })
	switch left := s.removeKeys(ctx, eng, r, unwanted); {
	case left > 0:
		return nil
	case stays:
		row.State, row.At = store.PasswordKeyHeld, time.Now().Unix()
		return s.store.SavePasswordKey(row)
	}
	return s.store.ForgetPasswordKey(row.Repo)
}

// repoOfPasswordKey is how a repository with a password's key opens. known is
// false for one the settings name no more, which is tried once with the
// default sign-in. Every such repository is under the backup password, even
// after encryption was switched off for new ones.
func (s *Service) repoOfPasswordKey(repo string) (r RepoMode, known bool, err error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return RepoMode{}, false, err
	}
	repos, err := s.OwnRepos()
	if err != nil {
		return RepoMode{}, false, err
	}
	targets, err := s.store.ListOffsiteTargets()
	if err != nil {
		return RepoMode{}, false, err
	}
	for _, t := range targets {
		if loc, err := s.resolveRepo(t.Repo); err == nil {
			repos = append(repos, RepoMode{Repo: loc, Mode: s.offsiteModeForTarget(settings, t), AppendOnly: t.Immutable})
		}
	}
	if named, ok := s.namedRepoForLocation(repo); ok {
		repos = append(repos, RepoMode{Repo: repo, Mode: s.primaryModeFor(settings, "", repo), AppendOnly: named.Immutable})
	}
	r = RepoMode{Repo: repo, Mode: s.ModeFor(settings)}
	if at := slices.IndexFunc(repos, func(o RepoMode) bool { return o.Repo == repo }); at >= 0 {
		r, known = repos[at], true
	}
	r.Mode.Encrypted, r.Mode.Password = true, s.backupPassword()
	return r, known, nil
}

// passwordWaits names the storage locations the login password does not open
// and that need a sign-in to take it. While the password is known they take it
// by themselves.
func (s *Service) passwordWaits() ([]string, error) {
	waits := []string{}
	mark, err := s.passwordMark()
	if err != nil || mark == "" {
		return waits, err
	}
	if heard := s.heardPassword.Load(); heard != nil && heard.mark == mark {
		return waits, nil
	}
	places, err := s.passwordPlaces()
	if err != nil {
		return nil, err
	}
	known, err := s.passwordKeysByRepo()
	if err != nil {
		return nil, err
	}
	locations, err := s.StorageLocations()
	if err != nil {
		return nil, err
	}
	for _, r := range places {
		if known[r.Repo].Mark == mark {
			continue
		}
		name := scrubRepoLocation(s.toHostPath(r.Repo))
		if i := slices.IndexFunc(locations, func(l storageLocation) bool { return slices.Contains(l.repos, r.Repo) }); i >= 0 {
			name = locations[i].Name
		}
		if !slices.Contains(waits, name) {
			waits = append(waits, name)
		}
	}
	return waits, nil
}
