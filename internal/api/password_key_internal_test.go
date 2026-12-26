package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age/armor"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/schedule"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	longPassword  = "correct horse battery"
	otherPassword = "a second long password"
)

// keyEngine is what the tests need of restic, the real one or fakeKeys.
type keyEngine interface {
	ResticEngine
	sharedEngine
}

// fakeKeys stands in for restic where only the keys of a repository matter.
type fakeKeys struct {
	ResticEngine
	repos map[string][]fakeKey
	// keeps holds the repositories whose server refuses to delete a key.
	keeps map[string]bool
}

type fakeKey struct {
	restic.Key
	password string
}

func newFakeKeys() *fakeKeys {
	return &fakeKeys{repos: map[string][]fakeKey{}, keeps: map[string]bool{}}
}

func (r *fakeKeys) add(repo string, k restic.Key, password string) {
	n := 0
	for _, keys := range r.repos {
		n += len(keys)
	}
	k.ID, k.Created = fmt.Sprintf("%064d", n+1), fmt.Sprintf("2026-01-01 00:00:%02d", n)
	r.repos[repo] = append(r.repos[repo], fakeKey{Key: k, password: password})
}

func (r *fakeKeys) Init(_ context.Context, repo string, m restic.Mode) error {
	r.repos[repo] = nil
	r.add(repo, restic.Key{HostName: m.Host, UserName: "root"}, m.Password)
	return os.WriteFile(filepath.Join(filepath.FromSlash(repo), "config"), []byte("x"), 0o600)
}

func (r *fakeKeys) Keys(_ context.Context, repo string, m restic.Mode) ([]restic.Key, error) {
	if len(r.repos[repo]) == 0 {
		return nil, restic.ErrRepositoryNotExist
	}
	var keys []restic.Key
	opens := false
	for _, k := range r.repos[repo] {
		k.Current = !opens && m.Encrypted && k.password == m.Password
		opens = opens || k.Current
		keys = append(keys, k.Key)
	}
	if !opens {
		return nil, restic.ErrWrongPassword
	}
	return keys, nil
}

func (r *fakeKeys) AddKey(_ context.Context, repo string, _ restic.Mode, password, host, user string) error {
	r.add(repo, restic.Key{HostName: host, UserName: user}, password)
	return nil
}

func (r *fakeKeys) RemoveKey(_ context.Context, repo string, _ restic.Mode, id string) error {
	if r.keeps[repo] {
		return errors.New("unexpected HTTP response (403): 403 Forbidden")
	}
	r.repos[repo] = slices.DeleteFunc(r.repos[repo], func(k fakeKey) bool { return k.ID == id })
	return nil
}

func (r *fakeKeys) RepoOpensErr(ctx context.Context, repo string, m restic.Mode) error {
	_, err := r.Keys(ctx, repo, m)
	return err
}

func (r *fakeKeys) RepoOpens(ctx context.Context, repo string, m restic.Mode) bool {
	return r.RepoOpensErr(ctx, repo, m) == nil
}

func (r *fakeKeys) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	return nil, nil
}

func (r *fakeKeys) SnapshotsOfEveryHost(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	return nil, nil
}

// watchedEngine counts the questions about keys and cuts off the repositories
// in down. beforeAdd runs once, before the next key is added.
type watchedEngine struct {
	keyEngine
	mu        sync.Mutex
	calls     int
	down      map[string]bool
	beforeAdd func()
}

func (w *watchedEngine) reach(repo string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls++
	if w.down[repo] {
		return errors.New("dial tcp: connection refused")
	}
	return nil
}

func (w *watchedEngine) cutOff(repo string, off bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.down[repo] = off
}

func (w *watchedEngine) asked() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls
}

func (w *watchedEngine) Keys(ctx context.Context, repo string, m restic.Mode) ([]restic.Key, error) {
	if err := w.reach(repo); err != nil {
		return nil, err
	}
	return w.keyEngine.Keys(ctx, repo, m)
}

func (w *watchedEngine) RepoOpensErr(ctx context.Context, repo string, m restic.Mode) error {
	if err := w.reach(repo); err != nil {
		return err
	}
	return w.keyEngine.RepoOpensErr(ctx, repo, m)
}

func (w *watchedEngine) AddKey(ctx context.Context, repo string, m restic.Mode, password, host, user string) error {
	if err := w.reach(repo); err != nil {
		return err
	}
	if before := w.beforeAdd; before != nil {
		w.beforeAdd = nil
		before()
	}
	return w.keyEngine.AddKey(ctx, repo, m, password, host, user)
}

func (w *watchedEngine) RemoveKey(ctx context.Context, repo string, m restic.Mode, id string) error {
	if err := w.reach(repo); err != nil {
		return err
	}
	return w.keyEngine.RemoveKey(ctx, repo, m, id)
}

// passwordKeyFixture is an instance with encryption on, a short password and
// a files repository below its mount.
type passwordKeyFixture struct {
	*instance
	t      *testing.T
	engine *watchedEngine
	repo   string
}

func newPasswordKeyFixture(t *testing.T) (*passwordKeyFixture, *fakeKeys) {
	t.Helper()
	fake := newFakeKeys()
	return passwordKeyFixtureWith(t, fake), fake
}

func newResticPasswordKeyFixture(t *testing.T) *passwordKeyFixture {
	t.Helper()
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("restic is not on PATH")
	}
	return passwordKeyFixtureWith(t, restic.Restic{Bin: "restic", CacheDir: t.TempDir()})
}

func passwordKeyFixtureWith(t *testing.T, engine keyEngine) *passwordKeyFixture {
	t.Helper()
	in := newInstance(t, "tower", strings.Repeat("a1", 32))
	in.svc.passwordKeyWork.Wait()
	f := &passwordKeyFixture{instance: in, t: t, engine: &watchedEngine{keyEngine: engine, down: map[string]bool{}}}
	in.svc.engine = f.engine
	in.h.scheduler = schedule.New(func(string) error { return nil }, in.st.ListTargets)
	in.svc.cfg.HostMountRoot = filepath.ToSlash(t.TempDir())
	f.set(func(s *store.Settings) {
		s.EncryptionEnabled, s.FilesEnabled, s.FilesPath = true, true, "backups/files"
	})
	f.repo = f.makeRepo("files")
	return f
}

func (f *passwordKeyFixture) set(change func(*store.Settings)) {
	f.t.Helper()
	if _, err := f.st.MutateSettings(func(s *store.Settings) error { change(s); return nil }); err != nil {
		f.t.Fatal(err)
	}
}

// makeRepo has the service create the repository of a section.
func (f *passwordKeyFixture) makeRepo(domain string) string {
	f.t.Helper()
	settings, err := f.st.GetSettings()
	if err != nil {
		f.t.Fatal(err)
	}
	repo, err := f.svc.ownRepoFor(settings, domain)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.svc.EnsureRepo(context.Background(), repo, f.svc.primaryModeFor(settings, domain, repo)); err != nil {
		f.t.Fatal(err)
	}
	return repo
}

// change replaces the login password as the page does and waits for the work
// that follows.
func (f *passwordKeyFixture) change(from, to string) {
	f.t.Helper()
	f.session = sessionFrom(f.t, kitRequest(f.t, f.router, http.MethodPut, "me/password", f.session, map[string]any{"current": from, "next": to}))
	f.svc.passwordKeyWork.Wait()
}

// adoptOldKey puts the backups under oldKey, as an emergency does, and has the
// files go to a new repository under it.
func (f *passwordKeyFixture) adoptOldKey() string {
	f.t.Helper()
	enc, err := secret.Encrypt(f.appKey, []byte(oldKey))
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.st.SetAdoptedKey(enc, store.KeyFromTyped, true); err != nil {
		f.t.Fatal(err)
	}
	f.svc.forgetBackupKey()
	f.set(func(s *store.Settings) { s.FilesPath = "backups/old-files" })
	return f.makeRepo("files")
}

func (f *passwordKeyFixture) signIn(password string) {
	f.t.Helper()
	f.session = signInWith(f.t, f.router, password)
	f.svc.passwordKeyWork.Wait()
}

// opens reports whether restic opens repo with password.
func (f *passwordKeyFixture) opens(repo, password string) bool {
	f.t.Helper()
	err := f.engine.keyEngine.RepoOpensErr(context.Background(), repo, f.typed(password))
	if err != nil && !isWrongKey(err) {
		f.t.Fatal(err)
	}
	return err == nil
}

func (f *passwordKeyFixture) typed(password string) restic.Mode {
	return restic.Mode{Encrypted: true, Password: password, NoLock: true, Env: f.svc.ModeFor(f.settings()).Env}
}

func (f *passwordKeyFixture) settings() store.Settings {
	f.t.Helper()
	settings, err := f.st.GetSettings()
	if err != nil {
		f.t.Fatal(err)
	}
	return settings
}

func (f *passwordKeyFixture) keys(repo string) []restic.Key {
	f.t.Helper()
	keys, err := f.engine.keyEngine.Keys(context.Background(), repo, f.svc.ModeFor(f.settings()))
	if err != nil {
		f.t.Fatal(err)
	}
	return keys
}

// card is what the encryption card reads about the login password.
func (f *passwordKeyFixture) card() (on, tooShort bool, places map[string]string) {
	f.t.Helper()
	code, out := f.do(f.t, http.MethodGet, "/api/encryption", nil)
	if code != http.StatusOK || out["ok"] != true {
		f.t.Fatalf("the encryption card: %d %v", code, out)
	}
	return readCard(f.t, out)
}

func readCard(t *testing.T, out map[string]any) (on, tooShort bool, places map[string]string) {
	t.Helper()
	view, _ := out["passwordKey"].(map[string]any)
	list, ok := view["places"].([]any)
	if !ok {
		t.Fatalf("the card names no places: %v", out)
	}
	places = map[string]string{}
	for _, p := range list {
		place, _ := p.(map[string]any)
		places[place["location"].(string)] = place["state"].(string)
	}
	return view["on"] == true, view["tooShort"] == true, places
}

func (f *passwordKeyFixture) wantPlaces(want map[string]string) {
	f.t.Helper()
	if _, _, got := f.card(); !maps.Equal(got, want) {
		f.t.Fatalf("the card shows %v, want %v", got, want)
	}
}

func TestTheLoginPasswordAloneOpensABackupAndYieldsBothKeys(t *testing.T) {
	f := newResticPasswordKeyFixture(t)
	f.change(testPassword, longPassword)

	if !f.opens(f.repo, longPassword) {
		t.Fatal("the login password does not open the repository")
	}
	keys, err := f.svc.keysBehind(context.Background(), f.repo, f.typed(longPassword), longPassword)
	if err != nil {
		t.Fatal(err)
	}
	if keys.BackupKey != f.appKey || keys.SealingKey != f.appKey {
		t.Fatalf("the password leads to %+v", keys)
	}
	for _, k := range f.keys(f.repo) {
		if strings.Contains(k.UserName, f.appKey) {
			t.Fatal("a key's user names APP_KEY in the clear")
		}
	}
	on, tooShort, places := f.card()
	if !on || tooShort || places["backups"] != "held" {
		t.Fatalf("on %v, too short %v, places %v", on, tooShort, places)
	}
}

func TestThePasswordLeadsToAnAdoptedBackupKeyAndToTheOwnAppKey(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	repo := f.adoptOldKey()
	f.change(testPassword, longPassword)

	keys, err := f.svc.keysBehind(context.Background(), repo, f.typed(longPassword), longPassword)
	if err != nil {
		t.Fatal(err)
	}
	if keys.BackupKey != oldKey || keys.SealingKey != f.appKey {
		t.Fatal("the password does not lead to the adopted key and this server's own")
	}
}

func TestSigningInWithEverythingInPlaceAsksNoStorage(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	before := f.engine.asked()
	f.signIn(longPassword)
	if got := f.engine.asked() - before; got != 0 {
		t.Fatalf("a sign-in with the key in place ran restic %d times", got)
	}
}

func TestAKeyAnotherPassLeftInPlaceIsFoundRatherThanAddedAgain(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	before := f.keys(f.repo)
	if err := f.st.ForgetPasswordKey(f.repo); err != nil {
		t.Fatal(err)
	}
	f.signIn(longPassword)
	if after := f.keys(f.repo); len(after) != len(before) {
		t.Fatalf("%d keys, there were %d", len(after), len(before))
	}
	f.wantPlaces(map[string]string{"backups": "held"})
}

func TestANewPasswordReplacesTheKeyOfTheLastAndNoOther(t *testing.T) {
	f := newResticPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	ctx, own := context.Background(), f.svc.ModeFor(f.settings())
	for host, user := range map[string]string{f.svc.resticHost(): "root", "bv-000000000000": passwordKeyUser + "sealed elsewhere"} {
		if err := f.engine.keyEngine.AddKey(ctx, f.repo, own, "somebody else's "+user, host, user); err != nil {
			t.Fatal(err)
		}
	}
	f.change(longPassword, otherPassword)

	if f.opens(f.repo, longPassword) || !f.opens(f.repo, otherPassword) {
		t.Fatal("the repository opens with the old password or not with the new one")
	}
	for _, user := range []string{"root", passwordKeyUser + "sealed elsewhere"} {
		if !slices.ContainsFunc(f.keys(f.repo), func(k restic.Key) bool { return k.UserName == user }) {
			t.Errorf("the key of %q is gone", user)
		}
	}
}

func TestASignInWithTheOldPasswordDuringTheChangeDoesNotCountForTheNewOne(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.engine.cutOff(f.repo, true)
	f.change(testPassword, otherPassword)
	f.engine.cutOff(f.repo, false)

	f.engine.beforeAdd = func() { f.svc.openBackupsWith(otherPassword) }
	f.svc.openBackupsWith(longPassword)
	f.svc.passwordKeyWork.Wait()

	if !f.opens(f.repo, otherPassword) || f.opens(f.repo, longPassword) {
		t.Fatal("the old password opens the backup in place of the new one")
	}
}

func TestAPasswordTypedWithSpacesAroundItOpensTheBackupWithoutThem(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, "  "+longPassword+" ")
	if !f.opens(f.repo, longPassword) {
		t.Fatal("restic trims the password and the key was added for another one")
	}
	if _, err := f.svc.keysBehind(context.Background(), f.repo, f.typed(longPassword), longPassword+"  "); err != nil {
		t.Fatal(err)
	}
}

func TestAnUnreachablePlaceWaitsAndIsCaughtUpWithThePassword(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.set(func(s *store.Settings) { s.FlashEnabled, s.FlashPath = true, "elsewhere/flash" })
	flash := f.makeRepo("flash")
	f.engine.cutOff(flash, true)
	f.change(testPassword, longPassword)
	f.wantPlaces(map[string]string{"backups": "held", "elsewhere": "waiting"})

	f.engine.cutOff(flash, false)
	code, out := f.do(t, http.MethodPost, "/api/encryption/password-key", map[string]string{"password": longPassword})
	if code != http.StatusOK || out["ok"] != true {
		t.Fatalf("catch up: %d %v", code, out)
	}
	if _, _, places := readCard(t, out); places["elsewhere"] != "held" {
		t.Fatalf("the answer shows %v", places)
	}
	if !f.opens(flash, longPassword) {
		t.Fatal("the place that was out of reach does not open with the password")
	}
}

func TestAWrongPasswordCatchesNothingUp(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	code, out := f.do(t, http.MethodPost, "/api/encryption/password-key", map[string]string{"password": longPassword})
	f.svc.passwordKeyWork.Wait()
	if code != http.StatusUnauthorized || out["error"] != "wrongPassword" {
		t.Fatalf("a wrong password: %d %v", code, out)
	}
	if f.opens(f.repo, longPassword) {
		t.Fatal("a password that is not the login's opens the repository")
	}
}

func TestWithoutALoginPasswordThereIsNothingToCatchUpWith(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	removePasswordOn(t, f.router, f.session, testPassword)
	code, out := f.do(t, http.MethodPost, "/api/encryption/password-key", map[string]string{"password": longPassword})
	if code != http.StatusConflict || out["code"] != "encryption-needs-password" {
		t.Fatalf("without a password: %d %v", code, out)
	}
}

func TestAShortPasswordOpensNoBackupAndTakesTheKeyOfTheLongOneAway(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	f.change(longPassword, "  eleven char  ")
	if on, tooShort, places := f.card(); !on || !tooShort || len(places) != 0 {
		t.Fatalf("on %v, too short %v, places %v", on, tooShort, places)
	}
	if f.opens(f.repo, longPassword) || f.opens(f.repo, "eleven char") {
		t.Fatal("the repository still opens with a login password")
	}

	f.change("  eleven char  ", otherPassword)
	if _, tooShort, places := f.card(); tooShort || places["backups"] != "held" {
		t.Fatalf("after a long one: too short %v, places %v", tooShort, places)
	}
}

func TestRemovingThePasswordRemovesItsKeysAsSoonAsAPlaceAnswers(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.set(func(s *store.Settings) { s.FlashEnabled, s.FlashPath = true, "elsewhere/flash" })
	flash := f.makeRepo("flash")
	f.change(testPassword, longPassword)
	f.engine.cutOff(flash, true)
	removePasswordOn(t, f.router, f.session, longPassword)
	f.svc.passwordKeyWork.Wait()

	if f.opens(f.repo, longPassword) {
		t.Fatal("the removed password still opens a repository in reach")
	}
	f.wantPlaces(map[string]string{"elsewhere": "removal"})

	f.engine.cutOff(flash, false)
	f.svc.tidyPasswordKeys(context.Background())
	if f.opens(flash, longPassword) {
		t.Fatal("the removed password still opens the repository that came back")
	}
	f.wantPlaces(map[string]string{})
}

func TestSwitchedOffThePasswordOpensNoBackup(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	save := func(on any) {
		t.Helper()
		_, m := f.do(t, http.MethodGet, "/api/settings", nil)
		settings, _ := m["settings"].(map[string]any)
		delete(settings, "passwordOpensBackups")
		if on != nil {
			settings["passwordOpensBackups"] = on
		}
		if code, out := f.do(t, http.MethodPut, "/api/settings", settings); code != http.StatusOK || out["ok"] != true {
			t.Fatalf("save the settings: %d %v", code, out)
		}
		f.svc.passwordKeyWork.Wait()
	}

	save(false)
	if on, _, places := f.card(); on || len(places) != 0 || f.opens(f.repo, longPassword) {
		t.Fatalf("switched off: on %v, places %v", on, places)
	}
	save(nil)
	if on, _, _ := f.card(); on {
		t.Fatal("a page that does not know the switch turned it on")
	}
	f.signIn(longPassword)
	if f.opens(f.repo, longPassword) {
		t.Fatal("a sign-in added the key while the switch is off")
	}

	save(true)
	f.wantPlaces(map[string]string{"backups": "waiting"})
	f.signIn(longPassword)
	f.wantPlaces(map[string]string{"backups": "held"})
}

func TestTheCardSaysWhileKeysAreBeingAdded(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	busy := func() bool {
		_, out := f.do(t, http.MethodGet, "/api/encryption", nil)
		return out["passwordKey"].(map[string]any)["busy"] == true
	}
	adding := false
	f.engine.beforeAdd = func() { adding = busy() }
	f.change(testPassword, longPassword)
	if !adding || busy() {
		t.Fatal("the card is busy at the wrong time")
	}
}

func TestANodeOffersNoPasswordForItsBackups(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.h.cfg.Mode = config.ModeNode
	if _, out := f.do(t, http.MethodGet, "/api/encryption", nil); out["ok"] != true || out["passwordKey"] != nil {
		t.Fatalf("the card of a node: %v", out)
	}
}

func TestASharedRepositoryGetsNoPasswordKey(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	if _, err := f.st.PutSharedRepo(store.SharedRepo{Repo: f.repo, Owner: f.id(t)}); err != nil {
		t.Fatal(err)
	}
	f.change(testPassword, longPassword)
	if f.opens(f.repo, longPassword) {
		t.Fatal("the login password opens a repository shared with other servers")
	}
	f.wantPlaces(map[string]string{})
}

func TestARepositoryThatDoesNotExistYetIsNotCreatedForThePassword(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.set(func(s *store.Settings) { s.FlashEnabled, s.FlashPath = true, "elsewhere/flash" })
	f.change(testPassword, longPassword)
	f.wantPlaces(map[string]string{"backups": "held"})
	if _, err := os.Stat(filepath.Join(f.svc.cfg.HostMountRoot, "elsewhere")); !os.IsNotExist(err) {
		t.Fatalf("the folder of the repository: %v", err)
	}
}

func TestARepositoryMadeAnewWaitsForThePasswordAgain(t *testing.T) {
	f, fake := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	if err := os.RemoveAll(filepath.FromSlash(f.repo)); err != nil {
		t.Fatal(err)
	}
	if err := f.st.ClearRepoEstablished(f.repo); err != nil {
		t.Fatal(err)
	}
	delete(fake.repos, f.repo)
	f.makeRepo("files")
	f.wantPlaces(map[string]string{"backups": "waiting"})
	f.signIn(longPassword)
	if !f.opens(f.repo, longPassword) {
		t.Fatal("the password does not open the repository made anew")
	}
}

// restServerTarget points the off-site copy of the files at an append-only
// rest-server and creates the repository there.
func (f *passwordKeyFixture) restServerTarget() string {
	f.t.Helper()
	bin, err := exec.LookPath("rest-server")
	if err != nil {
		f.t.Skip("rest-server is not on PATH")
	}
	host, stop := startRestServer(f.t, bin, "tower", "rest-secret")
	f.t.Cleanup(stop)
	if err := f.svc.SetCloudCreds(CloudCreds{RESTUser: "tower", RESTPassword: "rest-secret"}); err != nil {
		f.t.Fatal(err)
	}
	target := f.keepRow(f.t, store.OffsiteTarget{Domain: "files", Name: "Vault", Repo: "rest:http://" + host + "/tower/files", Immutable: true})
	if err := f.svc.EnsureRepo(context.Background(), target.Repo, f.svc.offsiteModeForTarget(f.settings(), target)); err != nil {
		f.t.Fatal(err)
	}
	return target.Repo
}

func TestAnAppendOnlyLocationKeepsTheOlderPasswordAndSaysSo(t *testing.T) {
	f := newResticPasswordKeyFixture(t)
	repo := f.restServerTarget()
	f.change(testPassword, longPassword)
	f.wantPlaces(map[string]string{"backups": "held", "Vault": "held"})

	f.change(longPassword, otherPassword)
	if !f.opens(repo, longPassword) || !f.opens(repo, otherPassword) {
		t.Fatal("an append-only location opens with the old and the new password")
	}
	f.wantPlaces(map[string]string{"backups": "held", "Vault": "older"})
	before := f.engine.asked()
	f.signIn(otherPassword)
	if got := f.engine.asked() - before; got != 0 {
		t.Fatalf("a sign-in tried again what append-only refuses, %d times", got)
	}

	removePasswordOn(t, f.router, f.session, otherPassword)
	f.svc.passwordKeyWork.Wait()
	f.wantPlaces(map[string]string{"Vault": "older"})
}

func TestAServerThatRefusesToDeleteWithoutBeingMarkedSoSaysSoToo(t *testing.T) {
	f, fake := newPasswordKeyFixture(t)
	fake.keeps[f.repo] = true
	f.change(testPassword, longPassword)
	f.change(longPassword, otherPassword)
	if !f.opens(f.repo, longPassword) || !f.opens(f.repo, otherPassword) {
		t.Fatal("the location opens with the old and the new password")
	}
	f.wantPlaces(map[string]string{"backups": "older"})

	fake.keeps[f.repo] = false
	f.svc.tidyPasswordKeys(context.Background())
	if f.opens(f.repo, longPassword) || !f.opens(f.repo, otherPassword) {
		t.Fatal("once the server lets go, the new password alone opens the location")
	}
	f.wantPlaces(map[string]string{"backups": "held"})
}

func TestARepositoryWithAlmostAsManyKeysAsResticTriesGetsNoFurtherOne(t *testing.T) {
	f, fake := newPasswordKeyFixture(t)
	for range maxRepoKeys - 1 {
		fake.add(f.repo, restic.Key{HostName: "elsewhere", UserName: "root"}, "somebody else's")
	}
	f.change(testPassword, longPassword)
	if got := len(f.keys(f.repo)); got != maxRepoKeys {
		t.Fatalf("%d keys, want %d", got, maxRepoKeys)
	}
	f.wantPlaces(map[string]string{"backups": "waiting"})
}

func TestTheCardShowsNoCredentials(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	const remote = "rest:https://me:hidden@box.example/files"
	f.keepRow(t, store.OffsiteTarget{Domain: "files", Repo: remote})
	if err := f.st.MarkRepoEstablished(remote); err != nil {
		t.Fatal(err)
	}
	f.engine.cutOff(remote, true)
	f.change(testPassword, longPassword)
	_, _, places := f.card()
	if len(places) != 2 {
		t.Fatalf("the card shows %v, want both places", places)
	}
	for name := range places {
		if strings.Contains(name, "hidden") {
			t.Fatalf("the card names a password: %q", name)
		}
	}
}

func TestWithTheSignInOffAStrangerCatchesNothingUp(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	signInOff(t, f.instance)
	f.session = ""
	if code, out := f.do(t, http.MethodPost, "/api/encryption/password-key", map[string]string{"password": "a guess that is long"}); code != http.StatusUnauthorized || out["error"] != "wrongPassword" {
		t.Fatalf("a guess: %d %v", code, out)
	}
	if code, out := f.do(t, http.MethodPost, "/api/encryption/password-key", map[string]string{}); code != http.StatusForbidden || out["code"] != codeSignInOff {
		t.Fatalf("no password: %d %v", code, out)
	}
}

func TestAPasswordWithTwoFactorIsTakenFromTheSignInAlone(t *testing.T) {
	o := newOldInstall(t, strings.Repeat("c4", 32))
	_, router := o.open(t)
	session := signInWithCode(t, router, o)
	r := httptest.NewRequest(http.MethodPost, "/api/encryption/password-key", strings.NewReader(`{"password":"no matter what is typed"}`))
	r.Host = "localhost"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.AddCookie(sessionCookieFor(session))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"passwordKey"`) {
		t.Fatalf("right after signing in: %d %s", w.Code, w.Body)
	}
}

// freshInstall is a new server with an empty data folder that sees the
// storage of f.
func (f *passwordKeyFixture) freshInstall() *placementFixture {
	fresh := newPlacementFixture(f.t)
	fresh.svc.engine = f.engine
	fresh.svc.cfg.HostMountRoot = f.svc.cfg.HostMountRoot
	return fresh
}

func TestAfterATotalLossThePasswordBringsBackDefinitionsAndSettings(t *testing.T) {
	f := newResticPasswordKeyFixture(t)
	f.adoptOldKey()
	f.change(testPassword, longPassword)
	definition, err := f.svc.sealDefinition([]byte("plex as it was"))
	if err != nil {
		t.Fatal(err)
	}
	settings := settingsOfTheOldInstall(t, f.appKey)
	saved, err := store.Open(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.New(saved).SavePasswordKey(store.PasswordKey{Repo: f.repo, State: store.PasswordKeyHeld, Mark: "of that day"}); err != nil {
		t.Fatal(err)
	}
	if err := saved.Close(); err != nil {
		t.Fatal(err)
	}
	sealSettings(t, settings, f.appKey)

	fresh := f.freshInstall()
	staged := fresh.stage(settings)
	res, view := fresh.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"key": " " + longPassword + "\n", "places": []string{"backups/old-files", "backups/nowhere"}})
	if res["ok"] != true || view.Session == nil || view.Session.Places[0].State != placeReadable || view.Session.Places[1].State != placeMissing || view.Session.Refusal != "" {
		t.Fatalf("the emergency: %v", res)
	}
	if err := fresh.svc.takeOverStagedSettings(fresh.inEmergency()); err != nil {
		t.Fatalf("the settings backup: %v", err)
	}
	db, err := store.OpenKeyed(staged, lockbox.Bytes(fresh.svc.cfg.AppKey), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck // test database
	if back, err := store.NewKeyed(db).GetSettings(); err != nil || back.InstanceName != "tower" {
		t.Fatalf("the settings read %q, %v", back.InstanceName, err)
	}
	if keys, err := store.NewKeyed(db).PasswordKeys(); err != nil || len(keys) != 1 || keys[0].Mark != "" {
		t.Fatalf("the keys of that day are taken as they were: %+v, %v", keys, err)
	}

	if res, _ := fresh.emergency(http.MethodPost, "/api/emergency/adopt", nil); res["ok"] != true {
		t.Fatalf("adopt: %v", res)
	}
	if plain, err := fresh.svc.openDefinition(definition); err != nil || string(plain) != "plex as it was" {
		t.Fatalf("the definition reads %q, %v", plain, err)
	}
}

func TestAnEmergencyWithAPasswordSaysWhatEveryPlaceAnswered(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.set(func(s *store.Settings) { s.FlashEnabled, s.FlashPath = true, "elsewhere/flash" })
	flash := f.makeRepo("flash")
	f.change(testPassword, longPassword)
	fresh := f.freshInstall()
	read := func(password string) emergencyView {
		t.Helper()
		res, view := fresh.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"key": password, "places": []string{"elsewhere/flash", "backups/files"}})
		if res["ok"] != true || view.Session == nil {
			t.Fatalf("the emergency: %v", res)
		}
		return view
	}
	want := func(view emergencyView, flash, files string) {
		t.Helper()
		if got := view.Session.Places; got[0].State != flash || got[1].State != files {
			t.Fatalf("the places answered %q and %q, want %q and %q", got[0].State, got[1].State, flash, files)
		}
	}

	f.engine.cutOff(flash, true)
	view := read(otherPassword)
	want(view, placeUnreachable, placeWrongKey)
	if view.Session.Refusal != "adopt-nothing-readable" {
		t.Fatalf("a wrong password could be adopted: %q", view.Session.Refusal)
	}
	want(read(longPassword), placeUnreachable, placeReadable)
	f.engine.cutOff(flash, false)
	want(read(longPassword), placeReadable, placeReadable)
}

func TestAPlaceThatAnswersLaterStillTakesThePassword(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	fresh := f.freshInstall()
	f.engine.cutOff(f.repo, true)
	if _, view := fresh.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"key": longPassword, "places": []string{"backups/files"}}); view.Session.Places[0].State != placeUnreachable {
		t.Fatalf("out of reach: %+v", view.Session)
	}
	f.engine.cutOff(f.repo, false)
	if err := fresh.svc.TryEmergencyPlacesAgain(context.Background(), fresh.sessionID()); err != nil {
		t.Fatal(err)
	}
	if err := fresh.svc.AdoptEmergencyKey(fresh.sessionID()); err != nil {
		t.Fatalf("adopt: %v", err)
	}
	if key, err := fresh.svc.backupKey(); err != nil || key != f.appKey {
		t.Fatalf("the adopted key is not the old install's: %v", err)
	}
}

func TestAPasswordThatLeadsToNoServerKeyIsToldApartFromAWrongOne(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	plain := f.repo + "-by-hand"
	if err := os.MkdirAll(filepath.FromSlash(plain), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := f.engine.Init(context.Background(), plain, restic.Mode{Encrypted: true, Password: longPassword}); err != nil {
		t.Fatal(err)
	}
	fresh := f.freshInstall()
	if res, _ := fresh.emergency(http.MethodPost, "/api/emergency/read", map[string]any{"key": longPassword, "places": []string{"backups/files-by-hand"}}); res["ok"] != false || res["code"] != "password-no-key" {
		t.Fatalf("the emergency: %v", res)
	}
	if res := fresh.do(http.MethodPost, "/api/foreign/open", map[string]any{"location": "backups/files-by-hand", "key": longPassword}); res["ok"] != false || res["code"] != "password-no-key" {
		t.Fatalf("another server's repository: %v", res)
	}
}

func TestAnotherServersRepositoryOpensWithItsLoginPassword(t *testing.T) {
	f, _ := newPasswordKeyFixture(t)
	f.change(testPassword, longPassword)
	fresh := f.freshInstall()
	open := func(password string) map[string]any {
		t.Helper()
		return fresh.do(http.MethodPost, "/api/foreign/open", map[string]any{"location": "backups/files", "key": password})
	}
	res := open(longPassword)
	id, _ := res["session"].(string)
	sess, err := fresh.svc.foreignSession(id)
	if err != nil || sess.key != f.appKey {
		t.Fatalf("with the password: %v, %v", res, err)
	}
	t.Cleanup(fresh.svc.stopForeignJanitor)
	if res := open(otherPassword); res["ok"] != false || res["code"] != placeWrongKey {
		t.Fatalf("with a wrong one: %v", res)
	}
	f.engine.cutOff(f.repo, true)
	if res := open(longPassword); res["ok"] != false || res["code"] != placeUnreachable {
		t.Fatalf("out of reach: %v", res)
	}
}

func TestTooCostlyALockIsNotOpened(t *testing.T) {
	keys := serverKeys{BackupKey: oldKey, SealingKey: oldKey}
	user, err := keys.lock(longPassword)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := unlockServerKeys(user, longPassword); !ok || got != keys {
		t.Fatalf("the lock opens to %+v, %v", got, ok)
	}
	locked, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(user, passwordKeyUser))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(armor.NewReader(bytes.NewReader(locked)))
	if err != nil {
		t.Fatal(err)
	}
	var costly bytes.Buffer
	w := armor.NewWriter(&costly)
	if _, err := w.Write(regexp.MustCompile(`(-> scrypt \S+) 4\n`).ReplaceAll(raw, []byte("$1 30\n"))); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, ok := unlockServerKeys(passwordKeyUser+base64.StdEncoding.EncodeToString(costly.Bytes()), longPassword); ok || time.Since(started) > 5*time.Second {
		t.Fatal("a lock that takes minutes to open was tried")
	}
}

func TestTheSwitchForThePasswordTravelsWithTheSettingsFile(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	if s, err := srcStore.GetSettings(); err != nil || !s.PasswordOpensBackups {
		t.Fatalf("a new install has it switched off: %v", err)
	}
	if _, err := srcStore.MutateSettings(func(s *store.Settings) error { s.PasswordOpensBackups = false; return nil }); err != nil {
		t.Fatal(err)
	}
	body, _ := doExport(t, src, "")
	var older map[string]any
	if err := json.Unmarshal(body, &older); err != nil {
		t.Fatal(err)
	}
	delete(older["settings"].(map[string]any), "passwordOpensBackups")
	withoutIt, err := json.Marshal(older)
	if err != nil {
		t.Fatal(err)
	}

	dst, dstStore := newPortableHandler(t, appKeyB)
	for _, file := range [][]byte{body, withoutIt} {
		if env := doImport(t, dst, file, "?apply=true"); env["ok"] != true {
			t.Fatalf("import = %v", env)
		}
		if s, err := dstStore.GetSettings(); err != nil || s.PasswordOpensBackups {
			t.Fatalf("after the import the password opens backups: %v, %v", s.PasswordOpensBackups, err)
		}
	}
}
