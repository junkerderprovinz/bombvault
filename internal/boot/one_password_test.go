package boot_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/boot"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/lockbox"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/selfrestore"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	serverKey      = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	serverPassword = "a long enough password"
	// The three names stand for what a stolen data folder must not give away.
	secretName   = "plum-orchard"
	secretRclone = "rclone-secret-of-the-orchard"
	secretSSH    = "ssh-secret-of-the-orchard"
)

// server is an install whose data folder outlives its starts.
type server struct {
	dir, root string
	// envKey is the APP_KEY variable of the container.
	envKey string
	board  string
}

// newServer makes one in a folder with a relative path, since a restore
// repeats the path below the staging folder, where a drive letter cannot be.
func newServer(t *testing.T, name, envKey, board string) *server {
	t.Helper()
	root, err := filepath.Abs("host")
	if err != nil {
		t.Fatal(err)
	}
	return &server{dir: name, root: root, envKey: envKey, board: board}
}

func inTempDir(t *testing.T) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			panic(err)
		}
	})
}

func (s *server) box(t *testing.T) *lockbox.Box {
	t.Helper()
	box, err := lockbox.Open(s.dir, lockbox.Options{EnvKey: s.envKey, Machine: func() []string { return []string{s.board} }})
	if err != nil {
		t.Fatal(err)
	}
	return box
}

type running struct {
	*boot.Core
	cfg     config.Config
	router  http.Handler
	session *http.Cookie
}

// start runs the server the way the program does, once its key is open.
func (s *server) start(t *testing.T) *running {
	t.Helper()
	return s.startWith(t, s.box(t))
}

func (s *server) startWith(t *testing.T, box *lockbox.Box) *running {
	t.Helper()
	cfg := config.Config{DataDir: s.dir, DBPath: filepath.Join(s.dir, "bombvault.sqlite"), HostMountRoot: s.root, HostSourceRoot: s.root, HTTPOnly: true, Box: box}
	if err := cfg.TakeKey(); err != nil {
		t.Fatal(err)
	}
	st, err := boot.OpenStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	core := boot.Start(cfg, st, boot.Host{})
	h := api.NewHandler(cfg, st, nil, core.Service, nil, nil)
	if err := h.OpenSignIn(); err != nil {
		t.Fatal(err)
	}
	return &running{Core: core, cfg: cfg, router: h.Router()}
}

func (r *running) stop(t *testing.T) {
	t.Helper()
	r.cfg.Box.Wait()
	r.Service.WaitForSamples()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}

func (r *running) ask(t *testing.T, method, path string, body map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if r.session != nil {
		req.AddCookie(r.session)
	}
	w := httptest.NewRecorder()
	r.router.ServeHTTP(w, req)
	for _, c := range w.Result().Cookies() {
		if c.Name == "bombvault_session" && c.Value != "" {
			r.session = c
		}
	}
	if w.Code != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func (r *running) setPassword(t *testing.T) {
	t.Helper()
	r.ask(t, http.MethodPut, "/api/signin/v1/me/password", map[string]any{"next": serverPassword})
	r.cfg.Box.Wait()
}

// fill gives the instance something of every kind a data folder holds.
func (r *running) fill(t *testing.T) {
	t.Helper()
	if _, err := r.Store.MutateSettings(func(s *store.Settings) error {
		s.InstanceName, s.ConfigEnabled, s.ConfigPath = secretName, true, "backups/config"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Service.SetRcloneConf("[orchard]\ntype = sftp\npass = " + secretRclone + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.cfg.DataDir, "ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.cfg.DataDir, "ssh", "id_ed25519"), []byte(secretSSH), 0o600); err != nil {
		t.Fatal(err)
	}
}

// holds checks that the instance has everything fill put in.
func (r *running) holds(t *testing.T) {
	t.Helper()
	s, err := r.Store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.InstanceName != secretName {
		t.Errorf("the settings hold the name %q", s.InstanceName)
	}
	conf, err := lockbox.OpenRclone(r.cfg.AppKey, mustRead(t, filepath.Join(r.cfg.DataDir, "rclone.conf")))
	if err != nil || !bytes.Contains(conf, []byte(secretRclone)) {
		t.Errorf("rclone.conf: %q, %v", conf, err)
	}
	key, err := r.cfg.Box.ReadFile(filepath.Join(r.cfg.DataDir, "ssh", "id_ed25519"))
	if err != nil || string(key) != secretSSH {
		t.Errorf("the SSH key: %q, %v", key, err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// given returns the files below dir that spell one of words.
func given(t *testing.T, dir string, words ...string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		raw, err := os.ReadFile(path) //nolint:gosec // test file
		if err != nil {
			return err
		}
		for _, w := range words {
			if bytes.Contains(raw, []byte(w)) {
				found = append(found, path+" has "+w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
}

// oldInstall is a data folder an older version left: the key in the variable
// or in its file as text, and a readable database.
func oldInstall(t *testing.T, name, envKey string) *server {
	t.Helper()
	s := newServer(t, name, envKey, "board")
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if envKey == "" {
		if err := os.WriteFile(filepath.Join(s.dir, lockbox.KeyFile), []byte(serverKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Open(filepath.Join(s.dir, "bombvault.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnUpgradeKeepsTheKeyAndSealsOnceAPasswordIsSet(t *testing.T) {
	for name, env := range map[string]string{"with the variable": serverKey, "with the key file": ""} {
		t.Run(name, func(t *testing.T) {
			inTempDir(t)
			s := oldInstall(t, "config", env)
			first := s.start(t)
			if first.cfg.AppKey != serverKey {
				t.Fatalf("the key became %s", first.cfg.AppKey)
			}
			first.fill(t)
			if len(given(t, s.dir, secretRclone)) == 0 {
				t.Error("the files are sealed without a password")
			}
			first.setPassword(t)
			first.stop(t)
			if found := given(t, s.dir, secretName, secretRclone, serverKey); len(found) > 0 {
				t.Errorf("the data folder gives away: %v", found)
			}

			second := s.start(t)
			if second.cfg.AppKey != serverKey {
				t.Fatalf("after a restart the key is %s", second.cfg.AppKey)
			}
			second.holds(t)
			second.stop(t)

			// The variable goes, as the template asks.
			s.envKey = ""
			third := s.start(t)
			third.holds(t)
			third.stop(t)
		})
	}
}

func TestACopiedDataFolderOpensWithThePasswordOrACodeAlone(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	r.setPassword(t)
	codes, _ := r.ask(t, http.MethodPost, "/api/encryption/codes", map[string]any{})["codes"].([]any)
	if len(codes) != 5 {
		t.Fatalf("codes: %v", codes)
	}
	r.stop(t)

	for name, secret := range map[string]string{"password": serverPassword, "code": codes[1].(string)} {
		t.Run(name, func(t *testing.T) {
			there := *s
			there.dir, there.board = "copy-"+name, "another board"
			copyDir(t, s.dir, there.dir)
			box := there.box(t)
			if !box.Locked() {
				t.Fatal("the copy opens by itself")
			}
			if err := box.Unlock("a guess at the password"); err == nil {
				t.Fatal("a wrong password opens it")
			}
			if err := box.Unlock(secret); err != nil {
				t.Fatal(err)
			}
			moved := there.startWith(t, box)
			moved.holds(t)
			moved.stop(t)

			again := there.start(t)
			again.holds(t)
			again.stop(t)
		})
	}
}

func TestTheKeyFromTheRecoveryKitOpensACopiedDataFolder(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	key := r.cfg.AppKey
	r.setPassword(t)
	r.stop(t)

	there := *s
	there.dir, there.board, there.envKey = "copy", "another board", key
	copyDir(t, s.dir, there.dir)
	if err := os.Remove(filepath.Join(there.dir, lockbox.KeyFile)); err != nil {
		t.Fatal(err)
	}
	moved := there.start(t)
	moved.holds(t)
	moved.ask(t, http.MethodPost, "/api/signin/v1/login", map[string]any{"password": serverPassword})
	moved.stop(t)
	if found := given(t, there.dir, secretName, secretRclone, key); len(found) > 0 {
		t.Errorf("after the next sign-in the data folder gives away: %v", found)
	}
}

func TestWithoutItsPasswordAnInstallLiesOpenAndMovesFreely(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	r.setPassword(t)
	r.ask(t, http.MethodDelete, "/api/signin/v1/me/password", map[string]any{"current": serverPassword})
	r.cfg.Box.Wait()
	r.stop(t)
	if len(given(t, s.dir, secretRclone)) == 0 {
		t.Error("the files stayed sealed")
	}

	there := *s
	there.dir, there.board = "copy", "another board"
	copyDir(t, s.dir, there.dir)
	moved := there.start(t)
	moved.holds(t)
	moved.stop(t)
}

func TestAnInstallWithoutAPasswordStaysReadableForAnOlderVersion(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	key := r.cfg.AppKey
	oldVersionReads := func(when string) {
		t.Helper()
		if text := strings.TrimSpace(string(mustRead(t, filepath.Join(s.dir, lockbox.KeyFile)))); text != key {
			t.Errorf("%s the key's file holds %q", when, text)
		}
		if head := mustRead(t, filepath.Join(s.dir, "bombvault.sqlite")); !bytes.HasPrefix(head, []byte("SQLite format 3")) {
			t.Errorf("%s the database is sealed", when)
		}
	}
	oldVersionReads("before a password")
	r.setPassword(t)
	if raw := mustRead(t, filepath.Join(s.dir, lockbox.KeyFile)); bytes.Contains(raw, []byte(key)) {
		t.Fatal("the password left the key readable")
	}
	r.ask(t, http.MethodDelete, "/api/signin/v1/me/password", map[string]any{"current": serverPassword})
	r.stop(t)
	oldVersionReads("after the password")
}

func TestAMissingKeyFileIsNotReplacedByANewKey(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	key := r.cfg.AppKey
	r.setPassword(t)
	r.stop(t)
	path := filepath.Join(s.dir, lockbox.KeyFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	open := func() error {
		_, err := lockbox.Open(s.dir, lockbox.Options{EnvKey: s.envKey, Machine: func() []string { return []string{s.board} }})
		return err
	}
	if err := open(); err == nil || !strings.Contains(err.Error(), "recovery kit") {
		t.Errorf("without the key: %v", err)
	}
	s.envKey = strings.Repeat("ab", 32)
	if err := open(); err == nil || !strings.Contains(err.Error(), "recovery kit") {
		t.Errorf("with another key: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a key was written: %v", err)
	}

	s.envKey = key
	back := s.start(t)
	back.holds(t)
	back.stop(t)
}

func TestAFileThatCannotBeConvertedIsNamedUntilItIs(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	conf := filepath.Join(s.dir, "rclone.conf")
	if err := os.MkdirAll(filepath.Join(conf, "in-the-way"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.setPassword(t)
	state := r.ask(t, http.MethodGet, "/api/encryption", nil)
	if left, _ := state["unconverted"].([]any); state["encrypted"] != false || len(left) != 1 || left[0] != "signIns" {
		t.Errorf("with a file left over: %v", state)
	}
	r.stop(t)

	if err := os.RemoveAll(conf); err != nil {
		t.Fatal(err)
	}
	again := s.start(t)
	again.ask(t, http.MethodPost, "/api/signin/v1/login", map[string]any{"password": serverPassword})
	state = again.ask(t, http.MethodGet, "/api/encryption", nil)
	if left, _ := state["unconverted"].([]any); state["encrypted"] != true || len(left) != 0 {
		t.Errorf("after the next start: %v", state)
	}
	again.stop(t)
}

// needRestic returns the restic on the PATH and skips the test without one. A
// test calls it before it starts anything, as a skip leaves the database open.
func needRestic(t *testing.T) string {
	t.Helper()
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("no restic")
	}
	return bin
}

// backUp takes a settings backup with restic and returns the folder a plain
// restic restore of it gives.
func (s *server) backUp(t *testing.T, r *running, name string) string {
	t.Helper()
	bin := needRestic(t)
	if _, err := r.Service.BackupConfig(context.Background()); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-r", filepath.Join(s.root, "backups", "config"), "restore", "latest", "--target", name) //nolint:gosec // the restic of the test
	cmd.Env = append(os.Environ(), "RESTIC_PASSWORD="+restickey.Derive(r.cfg.AppKey))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	held := ""
	_ = filepath.WalkDir(name, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "bombvault.sqlite" {
			held = filepath.Dir(path)
		}
		return nil
	})
	if held == "" {
		t.Fatal("the backup holds no database")
	}
	return held
}

// takeBack stages a settings backup for the next start, as a restore does.
func (s *server) takeBack(t *testing.T, held string) {
	t.Helper()
	staged := selfrestore.RestoredSnapshotDir(s.dir)
	if err := os.RemoveAll(selfrestore.StagingRoot(s.dir)); err != nil {
		t.Fatal(err)
	}
	copyDir(t, held, staged)
	if err := selfrestore.WriteMarker(s.dir); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsBackupsFromBeforeAndAfterThePasswordComeBackEitherWay(t *testing.T) {
	needRestic(t)
	inTempDir(t)
	s := oldInstall(t, "config", serverKey)
	r := s.start(t)
	r.fill(t)
	before := s.backUp(t, r, "before")
	if len(given(t, before, secretRclone)) == 0 {
		t.Error("the backup without a password is sealed")
	}
	r.setPassword(t)
	after := s.backUp(t, r, "after")
	if found := given(t, after, secretName, secretRclone, secretSSH, serverKey); len(found) > 0 {
		t.Errorf("the backup gives away: %v", found)
	}
	r.stop(t)

	change := func(t *testing.T, r *running) {
		t.Helper()
		if _, err := r.Store.MutateSettings(func(s *store.Settings) error { s.InstanceName = "changed"; return nil }); err != nil {
			t.Fatal(err)
		}
		r.stop(t)
	}
	for _, held := range []string{after, before, after} {
		change(t, s.start(t))
		s.takeBack(t, held)
		back := s.start(t)
		back.holds(t)
		back.cfg.Box.Wait()
		back.stop(t)
	}

	// The kit names the key, and that is all a new machine has.
	for name, held := range map[string]string{"new-before": before, "new-after": after} {
		fresh := newServer(t, name, serverKey, "another board")
		change(t, fresh.start(t))
		fresh.takeBack(t, held)
		back := fresh.start(t)
		back.holds(t)
		back.stop(t)
	}
}

func TestASettingsBackupOfAnotherKeyLeavesTheLiveSettings(t *testing.T) {
	needRestic(t)
	inTempDir(t)
	other := newServer(t, "other", strings.Repeat("ab", 32), "board")
	r := other.start(t)
	r.fill(t)
	r.setPassword(t)
	held := other.backUp(t, r, "held")
	r.stop(t)

	s := newServer(t, "config", serverKey, "board")
	first := s.start(t)
	first.fill(t)
	first.stop(t)
	s.takeBack(t, held)
	second := s.start(t)
	second.holds(t)
	second.stop(t)
	if _, err := os.Stat(selfrestore.MarkerPath(s.dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the next start tries again: %v", err)
	}
}

func TestAStartAfterACrashFinishesTheChangeOfForm(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", "", "board")
	r := s.start(t)
	r.fill(t)
	r.setPassword(t)
	r.stop(t)

	// The process died after the key took the password and before any file
	// followed, with half a converted database beside the real one.
	db, err := store.OpenKeyed(filepath.Join(s.dir, "bombvault.sqlite"), lockbox.Bytes(r.cfg.AppKey), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(s.dir, "rclone.conf")
	plain, err := lockbox.OpenRclone(r.cfg.AppKey, mustRead(t, conf))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	if len(given(t, s.dir, secretName, secretRclone)) < 2 {
		t.Fatal("the files are still sealed")
	}
	for _, left := range []string{"bombvault.sqlite.converted", ".rclone.conf.writing-1", "app.key.sealing"} {
		if err := os.WriteFile(filepath.Join(s.dir, left), []byte("half"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	back := s.start(t)
	back.holds(t)
	back.stop(t)
	if found := given(t, s.dir, secretName, secretRclone); len(found) > 0 {
		t.Errorf("still open: %v", found)
	}
}
