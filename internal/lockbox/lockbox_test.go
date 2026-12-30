package lockbox_test

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

const (
	oldKey   = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	otherKey = "ff23456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	password = "a long enough password"
)

type machine []string

func (m machine) open(t *testing.T, dir, envKey string) *lockbox.Box {
	t.Helper()
	b, err := lockbox.Open(dir, lockbox.Options{EnvKey: envKey, Machine: func() []string { return m }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Wait)
	return b
}

func appKey(t *testing.T, b *lockbox.Box) string {
	t.Helper()
	key, err := b.AppKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func keyFile(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "app.key")) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheKeyOfAnInstallNeverChanges(t *testing.T) {
	for name, start := range map[string]struct{ file, env string }{
		"only the variable":       {env: oldKey},
		"only the file":           {file: oldKey + "\n"},
		"the variable and a file": {file: oldKey, env: oldKey},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if start.file != "" {
				if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(start.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			here := machine{"board"}
			if got := appKey(t, here.open(t, dir, start.env)); got != oldKey {
				t.Fatalf("the first start uses %s", got)
			}
			if got := appKey(t, here.open(t, dir, start.env)); got != oldKey {
				t.Fatalf("the second start uses %s", got)
			}
			if got := appKey(t, here.open(t, dir, "")); got != oldKey {
				t.Fatalf("without the variable it is %s", got)
			}
		})
	}
}

func TestANewInstallDrawsItsOwnKey(t *testing.T) {
	a, b := appKey(t, machine{"board"}.open(t, t.TempDir(), "")), appKey(t, machine{"board"}.open(t, t.TempDir(), ""))
	if raw, err := hex.DecodeString(a); err != nil || len(raw) != 32 || a == b {
		t.Fatalf("keys %s and %s", a, b)
	}
}

func TestAVariableWithAnotherKeyStopsTheStart(t *testing.T) {
	dir := t.TempDir()
	machine{"board"}.open(t, dir, oldKey)
	before := keyFile(t, dir)
	b, err := lockbox.Open(dir, lockbox.Options{EnvKey: otherKey, Machine: func() []string { return machine{"board"} }})
	if err == nil {
		_, err = b.AppKey()
	}
	if err == nil || !strings.Contains(err.Error(), "APP_KEY") {
		t.Fatalf("err = %v", err)
	}
	if keyFile(t, dir) != before {
		t.Fatal("the refused start changed the key's file")
	}
	for _, bad := range []string{"short", strings.ToUpper(oldKey)} {
		_, err := lockbox.Open(t.TempDir(), lockbox.Options{EnvKey: bad})
		if err == nil {
			t.Fatalf("APP_KEY=%s was taken", bad)
		}
		if !strings.Contains(err.Error(), "remove the variable") || strings.Contains(err.Error(), bad) {
			t.Fatalf("APP_KEY=%s: err = %v", bad, err)
		}
	}
}

func TestADamagedKeyFileStopsTheStartAndStays(t *testing.T) {
	for _, damaged := range []string{"", oldKey[:40], `{"version":1`} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(damaged), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := lockbox.Open(dir, lockbox.Options{}); err == nil {
			t.Fatalf("%q was taken for a key", damaged)
		}
		if keyFile(t, dir) != damaged {
			t.Fatalf("%q was replaced", damaged)
		}
	}
}

func TestAStartAfterACrashWhileTheKeyWasTakenOverFindsIt(t *testing.T) {
	for _, leftover := range []string{"", `{"version":1,"ke`} {
		dir := t.TempDir()
		for name, content := range map[string]string{"app.key": oldKey, "app.key.sealing": leftover} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := appKey(t, machine{"board"}.open(t, dir, "")); got != oldKey {
			t.Fatalf("key = %s", got)
		}
		if _, err := os.Stat(filepath.Join(dir, "app.key.sealing")); !os.IsNotExist(err) {
			t.Fatalf("the leftover stayed: %v", err)
		}
	}
}

func TestWithoutAPasswordTheFileIsOneAnOlderVersionReads(t *testing.T) {
	for name, start := range map[string]struct{ file, env string }{
		"a new install":     {},
		"only the variable": {env: oldKey},
		"only the file":     {file: oldKey + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if start.file != "" {
				if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(start.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			b := machine{"board"}.open(t, dir, start.env)
			bare := keyFile(t, dir)
			if strings.TrimSpace(bare) != appKey(t, b) || (start.file != "" && bare != start.file) {
				t.Fatalf("the first start leaves %q", bare)
			}
			if err := b.SetPassword("owner", password); err != nil {
				t.Fatal(err)
			}
			if lockbox.ValidKey(strings.TrimSpace(keyFile(t, dir))) {
				t.Fatal("the first password leaves the bare key")
			}
			if err := b.RemovePassword("owner"); err != nil {
				t.Fatal(err)
			}
			if got := keyFile(t, dir); got != strings.TrimSpace(bare) {
				t.Fatalf("without the last password the file holds %q", got)
			}
			if err := b.SetPassword("owner", password); err != nil || !b.Sealed() {
				t.Fatalf("a password after that: sealed %v, %v", b.Sealed(), err)
			}
		})
	}
}

func TestOnePasswordOfTwoKeepsTheKeySealed(t *testing.T) {
	dir := t.TempDir()
	b := machine{"board"}.open(t, dir, "")
	for _, account := range []string{"owner", "guest"} {
		if err := b.SetPassword(account, password); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.RemovePassword("owner"); err != nil {
		t.Fatal(err)
	}
	if !b.Sealed() || strings.Contains(keyFile(t, dir), appKey(t, b)) {
		t.Fatal("the key lies open while a password is left")
	}
}

func TestAStartAfterACrashWhileTheLastPasswordWentWritesTheBareKey(t *testing.T) {
	dir := t.TempDir()
	key, err := sealedkey.Open(sealedkey.Options{Path: filepath.Join(dir, "app.key"), Machine: func() []string { return machine{"board"} }, Adopt: lockbox.Bytes(oldKey)})
	if err != nil {
		t.Fatal(err)
	}
	if s := key.State(); !s.Readable {
		t.Fatalf("state = %+v", s)
	}
	if got := appKey(t, machine{"another board"}.open(t, dir, "")); got != oldKey {
		t.Fatalf("key = %s", got)
	}
	if got := keyFile(t, dir); got != oldKey {
		t.Fatalf("the file holds %q", got)
	}
}

// sealedDatabase puts a database encrypted with oldKey into dir.
func sealedDatabase(t *testing.T, dir string) {
	t.Helper()
	db, err := sealeddb.Open(t.Context(), filepath.Join(dir, "bombvault.sqlite"), sealeddb.Options{Key: lockbox.Bytes(oldKey)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE settings (name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAnEncryptedDatabaseWithoutItsKeyStopsTheStart(t *testing.T) {
	dir := t.TempDir()
	sealedDatabase(t, dir)
	for env, wants := range map[string][]string{
		"":       {"app.key", "APP_KEY", "recovery kit"},
		otherKey: {"APP_KEY", "recovery kit"},
	} {
		_, err := lockbox.Open(dir, lockbox.Options{EnvKey: env, Machine: func() []string { return machine{"board"} }})
		if err == nil {
			t.Fatalf("APP_KEY=%s: it started", env)
		}
		for _, want := range wants {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("APP_KEY=%s: %q does not name %s", env, err, want)
			}
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Errorf("APP_KEY=%s: the folder holds %v", env, entries)
		}
	}
	if got := appKey(t, machine{"board"}.open(t, dir, oldKey)); got != oldKey {
		t.Fatalf("with the right variable the key is %s", got)
	}
}

func TestWithAPasswordTheFolderAloneDoesNotHoldTheKey(t *testing.T) {
	dir := t.TempDir()
	here := machine{"board"}
	b := here.open(t, dir, oldKey)
	if b.Sealed() {
		t.Fatal("sealed without a password")
	}
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	if !b.Sealed() {
		t.Fatal("not sealed with a password")
	}
	file := keyFile(t, dir)
	if strings.Contains(file, oldKey) || strings.Contains(file, `"key"`) {
		t.Fatal("the key is readable in its file")
	}
	if got := appKey(t, here.open(t, dir, "")); got != oldKey {
		t.Fatalf("a restart gets %s", got)
	}
}

func TestOnAnotherMachineThePasswordOrACodeOpensTheKey(t *testing.T) {
	dir := t.TempDir()
	b := machine{"board"}.open(t, dir, oldKey)
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	codes, err := b.NewCodes()
	if err != nil {
		t.Fatal(err)
	}
	moved := keyFile(t, dir)
	for name, secret := range map[string]string{"password": password, "code": codes[2]} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(moved), 0o600); err != nil {
				t.Fatal(err)
			}
			there := machine{"another board"}
			b := there.open(t, dir, "")
			if !b.Locked() {
				t.Fatal("another machine opened the key by itself")
			}
			if _, err := b.AppKey(); !errors.Is(err, sealedkey.ErrLocked) {
				t.Fatalf("err = %v, want ErrLocked", err)
			}
			if err := b.Unlock("wrong"); !errors.Is(err, sealedkey.ErrWrong) {
				t.Fatalf("err = %v, want ErrWrong", err)
			}
			if err := b.Unlock(secret); err != nil {
				t.Fatal(err)
			}
			if got := appKey(t, b); got != oldKey {
				t.Fatalf("key = %s", got)
			}
			if there.open(t, dir, "").Locked() {
				t.Fatal("the machine does not open it after a restart")
			}
		})
	}
}

func TestWhoeverStillHasTheVariableSetMovesWithoutAPassword(t *testing.T) {
	dir := t.TempDir()
	if err := (machine{"board"}).open(t, dir, oldKey).SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	b := machine{"another board"}.open(t, dir, oldKey)
	if b.Locked() {
		t.Fatal("the variable did not open the key")
	}
	if got := appKey(t, b); got != oldKey {
		t.Fatalf("key = %s", got)
	}
}

func TestTheVariableOpensAMovedFolderOnceForGood(t *testing.T) {
	dir := t.TempDir()
	if err := (machine{"board"}).open(t, dir, "").SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	key := appKey(t, machine{"board"}.open(t, dir, ""))
	sealed := keyFile(t, dir)

	there := machine{"another board"}
	_, err := lockbox.Open(dir, lockbox.Options{EnvKey: otherKey, Machine: func() []string { return there }})
	if err == nil || !strings.Contains(err.Error(), "APP_KEY is set") {
		t.Fatalf("another key: %v", err)
	}
	if keyFile(t, dir) != sealed {
		t.Fatal("the refused start changed the key's file")
	}

	b := there.open(t, dir, key)
	if b.Locked() || !b.Sealed() {
		t.Fatalf("with the key set: %+v", b.State())
	}
	if there.open(t, dir, "").Locked() {
		t.Fatal("the key is locked once the variable is gone")
	}
}

func TestTheKeyFollowsDisksReplacedOneByOne(t *testing.T) {
	dir := t.TempDir()
	if err := (machine{"disk 1", "disk 2"}).open(t, dir, oldKey).SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	for _, disks := range []machine{{"disk 2", "disk 3"}, {"disk 3", "disk 4"}, {"disk 4"}} {
		if disks.open(t, dir, "").Locked() {
			t.Fatalf("locked with %v", disks)
		}
	}
}

func TestAPhoneKeepsNoReadableKeyInItsFolder(t *testing.T) {
	dir := t.TempDir()
	phone := lockbox.Options{EnvKey: oldKey, EnvOnly: true}
	b, err := lockbox.Open(dir, phone)
	if err != nil {
		t.Fatal(err)
	}
	if appKey(t, b) != oldKey || !b.Sealed() {
		t.Fatal("the phone keeps its files in the clear")
	}
	if strings.Contains(keyFile(t, dir), `"key"`) {
		t.Fatal("the key is readable in its file")
	}
	if b, err = lockbox.Open(dir, phone); err != nil || appKey(t, b) != oldKey {
		t.Fatalf("the second start: %v", err)
	}
	if _, err := lockbox.Open(dir, lockbox.Options{EnvKey: otherKey, EnvOnly: true}); err == nil {
		t.Fatal("another key was taken")
	}
}

func TestFollowersHearWhenTheFormChanges(t *testing.T) {
	b := machine{"board"}.open(t, t.TempDir(), "")
	var heard []bool
	b.Follow("test", func(sealed bool) error {
		heard = append(heard, sealed)
		return nil
	})
	for _, step := range []func() error{
		func() error { return b.SetPassword("owner", password) },
		func() error { return b.SetPassword("owner", password+" two") },
		func() error { return b.RemovePassword("owner") },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
		b.Wait()
	}
	if len(heard) != 3 || heard[0] || !heard[1] || heard[2] {
		t.Fatalf("heard %v, want false, true, false", heard)
	}
}

func TestAnInstallWithoutABoxKeepsEverythingInTheClear(t *testing.T) {
	var b *lockbox.Box
	path := filepath.Join(t.TempDir(), "file")
	if err := b.WriteFile(path, []byte("open"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := b.ReadFile(path); err != nil || string(got) != "open" {
		t.Fatalf("read %q, %v", got, err)
	}
	if b.Sealed() || b.Locked() {
		t.Fatal("a missing box is sealed or locked")
	}
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	if err := b.RemovePassword("owner"); err != nil {
		t.Fatal(err)
	}
	b.Follow("test", func(sealed bool) error {
		if sealed {
			t.Error("told to seal")
		}
		return nil
	})
	b.Wait()
}

func TestWhatCouldNotChangeItsFormIsNamedUntilItDoes(t *testing.T) {
	b := machine{"board"}.open(t, t.TempDir(), "")
	broken, held := false, make(chan struct{})
	b.Follow("settings", func(sealed bool) error {
		if sealed {
			<-held
		}
		return nil
	})
	b.Follow("sshKey", func(bool) error {
		if broken {
			return errors.New("no space left")
		}
		return nil
	})
	state := func() string {
		failed, changing := b.Behind()
		return fmt.Sprint(failed, changing)
	}
	if got := state(); got != "[] false" {
		t.Fatalf("after the start: %s", got)
	}
	broken = true
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "[] true" {
		t.Errorf("during the change: %s", got)
	}
	close(held)
	b.Wait()
	if got := state(); got != "[sshKey] false" {
		t.Errorf("after the change: %s", got)
	}
	broken = false
	if err := b.RemovePassword("owner"); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	if got := state(); got != "[] false" {
		t.Errorf("after the way back: %s", got)
	}
}
