package desktop

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/keystore"
)

// No test reaches the credential store of the machine it runs on.
func TestMain(m *testing.M) {
	systemKeys = &memKeys{}
	os.Exit(m.Run())
}

// memKeys is a credential store in memory that fails the way a real one can.
type memKeys struct {
	values map[string]string
	getErr error
	setErr error
	// garble makes Set keep a secret other than the one it was given.
	garble bool
	sets   int
}

func (m *memKeys) Get(service, user string) (string, error) {
	if m.getErr != nil {
		return "", m.getErr
	}
	v, ok := m.values[service+"/"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memKeys) Set(service, user, secret string) error {
	m.sets++
	if m.setErr != nil {
		return m.setErr
	}
	if m.garble {
		secret = strings.Repeat("0", len(secret))
	}
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[service+"/"+user] = secret
	return nil
}

func (m *memKeys) Delete(service, user string) error {
	if _, ok := m.values[service+"/"+user]; !ok {
		return keyring.ErrNotFound
	}
	delete(m.values, service+"/"+user)
	return nil
}

var (
	keyA = strings.Repeat("a", 64)
	keyB = strings.Repeat("b", 64)
)

// keyAt says what the store or the key file should hold after a start.
type keyAt int

const (
	nothing keyAt = iota
	theKeyInUse
	whatItHeld
)

func TestTheKeyGoesIntoTheSystemKeyStore(t *testing.T) {
	refused := errors.New("refused")
	for _, tc := range []struct {
		name    string
		file    string
		stored  string
		store   memKeys
		want    string
		inStore keyAt
		inFile  keyAt
		logs    int
	}{
		{
			name:    "a new install makes its key straight in the store",
			inStore: theKeyInUse,
		},
		{
			name:    "a key file moves into the store and is removed",
			file:    keyA,
			want:    keyA,
			inStore: theKeyInUse,
			logs:    1,
		},
		{
			name:    "a key in the store is used",
			stored:  keyA,
			want:    keyA,
			inStore: theKeyInUse,
		},
		{
			name:    "a key file the store already holds is removed",
			file:    keyA,
			stored:  keyA,
			want:    keyA,
			inStore: theKeyInUse,
		},
		{
			name:    "the store's key wins over another in the file, which is left alone",
			file:    keyB,
			stored:  keyA,
			want:    keyA,
			inStore: theKeyInUse,
			inFile:  whatItHeld,
			logs:    1,
		},
		{
			name:   "a store that refuses the key leaves it in the file",
			file:   keyA,
			store:  memKeys{setErr: refused},
			want:   keyA,
			inFile: whatItHeld,
			logs:   1,
		},
		{
			name:   "a store that refuses a new key leaves it in a new file",
			store:  memKeys{setErr: refused},
			inFile: theKeyInUse,
			logs:   1,
		},
		{
			name:   "a store that gives back another key is emptied and the file kept",
			file:   keyA,
			store:  memKeys{garble: true},
			want:   keyA,
			inFile: whatItHeld,
			logs:   1,
		},
		{
			name:   "a store that cannot be reached leaves the key in the file",
			file:   keyA,
			store:  memKeys{getErr: refused},
			want:   keyA,
			inFile: whatItHeld,
			logs:   1,
		},
		{
			name:   "a new install makes its key in the file while the store cannot be reached",
			store:  memKeys{getErr: refused},
			inFile: theKeyInUse,
			logs:   1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tempPaths(t)
			store := tc.store
			if tc.stored != "" {
				store.values = map[string]string{keyringService + "/" + p.KeyFile: tc.stored}
			}
			if tc.file != "" {
				if err := keystore.Save(p.KeyFile, []byte(tc.file)); err != nil {
					t.Fatal(err)
				}
			}
			var logged []string
			logf := func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }

			c, err := config.LoadNative(p, appKeyStore(&store, filepath.Join(p.DataDir, "bombvault.sqlite"), logf))
			if err != nil {
				t.Fatal(err)
			}
			if len(c.AppKey) != 64 || tc.want != "" && c.AppKey != tc.want {
				t.Fatalf("got key %q, want %q", c.AppKey, tc.want)
			}

			stored, ok := store.values[keyringService+"/"+p.KeyFile]
			switch tc.inStore {
			case nothing:
				if ok {
					t.Errorf("the store holds %q", stored)
				}
			case theKeyInUse:
				if stored != c.AppKey {
					t.Errorf("the store holds %q, not the key in use", stored)
				}
			}

			body, err := keystore.Load(p.KeyFile)
			switch tc.inFile {
			case nothing:
				if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("the key file is still there: %q, %v", body, err)
				}
			case theKeyInUse:
				if string(body) != c.AppKey {
					t.Errorf("the key file holds %q, not the key in use", body)
				}
			case whatItHeld:
				if string(body) != tc.file {
					t.Errorf("the key file holds %q, want %q", body, tc.file)
				}
			}

			if len(logged) != tc.logs {
				t.Errorf("logged %d lines, want %d: %q", len(logged), tc.logs, logged)
			}
		})
	}
}

func TestNoKeyIsMadeForADatabaseWhoseKeyIsGone(t *testing.T) {
	for name, store := range map[string]*memKeys{
		"the store is empty":          {},
		"the store cannot be reached": {getErr: errors.New("no secret service")},
	} {
		t.Run(name, func(t *testing.T) {
			p := tempPaths(t)
			db := filepath.Join(p.DataDir, "bombvault.sqlite")
			if err := os.MkdirAll(p.DataDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(db, []byte("SQLite format 3\x00"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := config.LoadNative(p, appKeyStore(store, db, t.Logf)); err == nil {
				t.Error("a new key was made although the database was made with the one that is gone")
			}
			if store.sets > 0 {
				t.Errorf("the store was given %d keys", store.sets)
			}
			if _, err := os.Stat(p.KeyFile); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a key file was written: %v", err)
			}
		})
	}
}

func TestAKeyFileWithoutAKeyStaysOutOfTheStore(t *testing.T) {
	p := tempPaths(t)
	if err := keystore.Save(p.KeyFile, []byte("not a key")); err != nil {
		t.Fatal(err)
	}
	store := &memKeys{}
	if _, err := config.LoadNative(p, appKeyStore(store, filepath.Join(p.DataDir, "bombvault.sqlite"), t.Logf)); err == nil {
		t.Error("a key file without a key was taken")
	}
	if store.sets > 0 {
		t.Error("the store was given what the file held")
	}
	if body, err := keystore.Load(p.KeyFile); err != nil || string(body) != "not a key" {
		t.Errorf("the key file holds %q, %v", body, err)
	}
}

func TestAnInstanceKeepsItsKeyInTheSystemKeyStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	store := &memKeys{}
	systemKeys = store
	t.Cleanup(func() { systemKeys = &memKeys{} })
	p := tempPaths(t)
	in, err := Open(p, Tools{})
	if err != nil {
		t.Fatal(err)
	}
	in.Close(false)
	if !isAppKey(store.values[keyringService+"/"+p.KeyFile]) {
		t.Errorf("the store holds %q", store.values)
	}
	if _, err := os.Stat(p.KeyFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a key file was written: %v", err)
	}
}
