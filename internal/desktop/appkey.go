package desktop

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/keystore"
)

// The instance key lives in the operating system's credential store (Windows
// Credential Manager, the macOS Keychain, the Secret Service on Linux) under
// this service, with the key file's path as the account, so a second data
// folder of the same user keeps a key of its own.
const keyringService = "BombVault"

// secretStore is the part of go-keyring the key needs, so a test can stand in
// for the operating system's store.
type secretStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

type osKeyring struct{}

func (osKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (osKeyring) Set(service, user, secret string) error   { return keyring.Set(service, user, secret) }
func (osKeyring) Delete(service, user string) error        { return keyring.Delete(service, user) }

// systemKeys is the store an instance keeps its key in, which the tests
// replace.
var systemKeys secretStore = osKeyring{}

// appKeyStore keeps the instance key in store and moves the key file into it.
// While the store cannot be used the key stays in the file, sealed with DPAPI
// on Windows. No new key is made while the database at db exists, since it was
// made with the key that is missing.
func appKeyStore(store secretStore, db string, logf func(string, ...any)) config.KeyStore {
	k := &keyKeeper{store: store, db: db, logf: logf}
	return config.KeyStore{Load: k.load, Save: k.save}
}

type keyKeeper struct {
	store secretStore
	db    string
	logf  func(string, ...any)
	// fileOnly is set once the store failed to answer, so a new key goes
	// straight to the file.
	fileOnly bool
}

func (k *keyKeeper) load(path string) ([]byte, error) {
	stored, err := k.store.Get(keyringService, path)
	switch {
	case err == nil:
		k.dropKeyFile(path, stored)
		return []byte(stored), nil
	case errors.Is(err, keyring.ErrNotFound):
		return k.moveIntoStore(path)
	}
	k.fileOnly = true
	k.logf("the key stays in %s, since the system's key store cannot be used: %v", path, err)
	key, err := keystore.Load(path)
	if errors.Is(err, fs.ErrNotExist) && k.dbExists() {
		return nil, fmt.Errorf("the system's key store cannot be used and %s holds no key, but %s was made with one: unlock the key store and start again", path, k.db)
	}
	return key, err
}

// dropKeyFile removes a key file that holds the stored key, which is what a
// start that ended while moving the key leaves behind. A file with another
// key in it is left for whoever put it there.
func (k *keyKeeper) dropKeyFile(path, stored string) {
	key, err := keystore.Load(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err == nil && strings.TrimSpace(string(key)) == stored:
		if err := os.Remove(path); err != nil {
			k.logf("remove %s: %v", path, err)
		}
	default:
		k.logf("%s does not hold the key in the system's key store, which is the one in use, so the file is left as it is", path)
	}
}

// moveIntoStore puts the key from the file into the store. The file goes
// only once the store has given the key back unchanged, since a key lost is
// every secret sealed with it lost.
func (k *keyKeeper) moveIntoStore(path string) ([]byte, error) {
	key, err := keystore.Load(path)
	if errors.Is(err, fs.ErrNotExist) && k.dbExists() {
		return nil, fmt.Errorf("neither the system's key store nor %s holds a key, but %s was made with one: put the key file back", path, k.db)
	}
	hex := strings.TrimSpace(string(key))
	if err != nil || !isAppKey(hex) {
		return key, err
	}
	if err := k.keep(path, hex); err != nil {
		k.logf("the key stays in %s, since the system's key store did not keep it: %v", path, err)
		return key, nil
	}
	if err := os.Remove(path); err != nil {
		k.logf("the key is in the system's key store, but %s could not be removed: %v", path, err)
		return key, nil
	}
	k.logf("moved the key from %s into the system's key store", path)
	return key, nil
}

func (k *keyKeeper) save(path string, key []byte) error {
	if k.fileOnly {
		return keystore.Save(path, key)
	}
	if err := k.keep(path, string(key)); err != nil {
		k.logf("the key goes into %s, since the system's key store did not keep it: %v", path, err)
		return keystore.Save(path, key)
	}
	return nil
}

// keep leaves the store empty unless it gives the key back unchanged.
func (k *keyKeeper) keep(path, key string) error {
	if err := k.store.Set(keyringService, path, key); err != nil {
		return err
	}
	back, err := k.store.Get(keyringService, path)
	if err == nil && back != key {
		err = errors.New("it gave back another key")
	}
	if err != nil {
		return errors.Join(err, k.store.Delete(keyringService, path))
	}
	return nil
}

func (k *keyKeeper) dbExists() bool {
	_, err := os.Stat(k.db)
	return err == nil
}

func isAppKey(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}
