package lockbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"
	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// sealingSuffix is added to the key's file while its sealed form is made.
const sealingSuffix = ".sealing"

// keyFile is the key in its file. On a server without a password the file holds
// the 64 characters alone, which every version of BombVault reads. Otherwise it
// is the kit's.
type keyFile struct {
	opts sealedkey.Options

	mu sync.RWMutex
	// bare is the key while the file holds nothing else, and box is nil then.
	bare []byte
	box  *sealedkey.Box
}

// openKeyFile opens the key in opts.Path. Where there is none it takes over
// envKey or draws one.
func openKeyFile(opts sealedkey.Options, envKey string) (*keyFile, error) {
	k := &keyFile{opts: opts}
	if err := removeIfThere(opts.Path + sealingSuffix); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(opts.Path)
	if errors.Is(err, fs.ErrNotExist) {
		if !opts.Sole {
			return k, k.create(envKey)
		}
		opts.Adopt = Bytes(envKey)
		k.box, err = sealedkey.Open(opts)
		return k, err
	}
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(raw))
	if ValidKey(text) {
		if envKey != "" && envKey != text {
			return nil, otherKey(opts.Path)
		}
		k.bare = Bytes(text)
		if opts.Sole {
			return k, k.seal(func(*sealedkey.Box) error { return nil })
		}
		return k, nil
	}
	if !strings.HasPrefix(text, "{") {
		return nil, fmt.Errorf("%s does not hold 64 lowercase hex characters", opts.Path)
	}
	if k.box, err = sealedkey.Open(opts); err != nil {
		return nil, err
	}
	if envKey != "" && !opts.Sole {
		err := k.box.UnlockKey(Bytes(envKey))
		if errors.Is(err, sealedkey.ErrWrong) {
			return nil, otherKey(opts.Path)
		}
		if err != nil && !errors.Is(err, sealedkey.ErrLocked) {
			return nil, err
		}
	}
	return k, k.unseal()
}

func (k *keyFile) create(envKey string) error {
	if err := fitsDatabase(filepath.Dir(k.opts.Path), envKey); err != nil {
		return err
	}
	key := Bytes(envKey)
	if len(key) == 0 {
		key = make([]byte, sealedkey.KeySize)
		_, _ = rand.Read(key)
	}
	return k.writeBare(key)
}

func (k *keyFile) writeBare(key []byte) error {
	if err := Replace(k.opts.Path, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		return err
	}
	// Makes the rename durable where a folder can be synced, since a database
	// may follow that only this key opens.
	if d, err := os.Open(filepath.Dir(k.opts.Path)); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	k.bare, k.box = key, nil
	return nil
}

// unseal writes the bare key once no password is left. The file it replaces
// holds the key in the clear by then, so a crash in between loses nothing.
func (k *keyFile) unseal() error {
	if s := k.box.State(); !s.Readable || s.Recoverable {
		return nil
	}
	key, err := k.box.Key()
	if err != nil {
		return err
	}
	return k.writeBare(key)
}

func (k *keyFile) state() sealedkey.State {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return sealedkey.State{Readable: true}
	}
	return k.box.State()
}

func (k *keyFile) key() ([]byte, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return bytes.Clone(k.bare), nil
	}
	return k.box.Key()
}

func (k *keyFile) unlock(secret string) error {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return nil
	}
	return k.box.Unlock(secret)
}

func (k *keyFile) newCodes() ([]string, error) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return nil, sealedkey.ErrNoPassword
	}
	return k.box.NewCodes()
}

func (k *keyFile) useCode(code string) error {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return sealedkey.ErrWrong
	}
	return k.box.UseCode(code)
}

func (k *keyFile) dropCodes() error {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.box == nil {
		return nil
	}
	return k.box.DropCodes()
}

func (k *keyFile) setPassword(account, password string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	set := func(b *sealedkey.Box) error { return b.SetPassword(account, password) }
	if k.box != nil {
		return set(k.box)
	}
	return k.seal(set)
}

// seal turns the bare key into the kit's file, with lock applied to it. The new
// file is complete before it takes the old one's place, so a crash leaves one
// that opens.
func (k *keyFile) seal(lock func(*sealedkey.Box) error) error {
	taking := k.opts
	taking.Path += sealingSuffix
	taking.Adopt = k.bare
	if err := removeIfThere(taking.Path); err != nil {
		return err
	}
	next, err := sealedkey.Open(taking)
	if err != nil {
		return err
	}
	if err := lock(next); err != nil {
		return err
	}
	if err := rename(taking.Path, k.opts.Path); err != nil {
		return err
	}
	box, err := sealedkey.Open(k.opts)
	if err != nil {
		return err
	}
	k.box, k.bare = box, nil
	return nil
}

func (k *keyFile) removePassword(account string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.box == nil {
		return nil
	}
	if err := k.box.RemovePassword(account); err != nil {
		return err
	}
	return k.unseal()
}

// databaseFile is the name of the database in the data folder.
const databaseFile = "bombvault.sqlite"

// fitsDatabase refuses to start without the key's file on an encrypted
// database that envKey does not open. A new key would only hide the one that
// is missing.
func fitsDatabase(dataDir, envKey string) error {
	path := filepath.Join(dataDir, databaseFile)
	sealed, err := databaseSealed(path)
	if err != nil || !sealed {
		return err
	}
	if envKey == "" {
		return fmt.Errorf("%s is missing, and %s is encrypted with the key it held. Set the APP_KEY variable to the APP_KEY in your recovery kit and start again. Nothing was changed", filepath.Join(dataDir, KeyFile), path)
	}
	db, err := sealeddb.Open(context.Background(), path, sealeddb.Options{Key: Bytes(envKey)})
	if errors.Is(err, sealeddb.ErrKey) {
		return fmt.Errorf("APP_KEY does not open %s, which is encrypted with another key. Set the variable to the APP_KEY in your recovery kit and start again. Nothing was changed", path)
	}
	if err != nil {
		return err
	}
	return db.Close()
}

// databaseSealed reports whether there is a database at path that does not
// start as a readable one does.
func databaseSealed(path string) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the server's own database
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close() //nolint:errcheck // only read
	head := make([]byte, 16)
	_, err = io.ReadFull(f, head)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return false, nil
	}
	return string(head) != "SQLite format 3\x00", err
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
