// Package lockbox holds a server's key and seals with it what the server keeps
// in its data folder. While a password opens the key on another machine as
// well, the folder alone gives nothing away. Without one it stays in the
// clear, since a new mainboard would lose it otherwise.
package lockbox

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// KeyFile is the name of the key's file in the data folder.
const KeyFile = "app.key"

var hexKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidKey reports whether key has the form of an APP_KEY.
func ValidKey(key string) bool { return hexKey.MatchString(key) }

// Bytes is the key an APP_KEY spells, or nil for text that is none.
func Bytes(appKey string) []byte {
	key, err := hex.DecodeString(appKey)
	if err != nil {
		return nil
	}
	return key
}

// Options is where Open finds the key besides its file.
type Options struct {
	// EnvKey is the APP_KEY variable. It is taken over where there is no file
	// and opens the file on any machine, so an install that still sets it goes
	// on by itself.
	EnvKey string
	// EnvOnly makes EnvKey the only way in, for a phone, whose system key
	// store keeps it.
	EnvOnly bool
	// Machine returns what identifies this machine. Nil asks the kit.
	Machine func() []string
}

// Box is the key of one install and what follows from who can open it. A nil
// Box is an install that keeps everything in the clear.
type Box struct {
	key  *sealedkey.Box
	path string
	env  string
	// envOnly is Options.EnvOnly.
	envOnly bool

	mu        sync.Mutex
	followers []follower
	pending   sync.WaitGroup
	// working keeps one change of form from starting inside another.
	working sync.Mutex
	// writing keeps the writers of the sealed files apart.
	writing sync.Mutex
	lendDir string
}

type follower struct {
	name string
	fn   func(sealed bool) error
}

// Open opens the key in dataDir, taking over the one of an older version. A box
// this machine cannot open comes back locked and without an error.
func Open(dataDir string, o Options) (*Box, error) {
	if o.EnvKey != "" && !ValidKey(o.EnvKey) {
		return nil, errors.New("APP_KEY must be exactly 64 lowercase hex characters")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create the data folder: %w", err)
	}
	path := filepath.Join(dataDir, KeyFile)
	opts := sealedkey.Options{Path: path, Machine: o.machine, Sole: o.EnvOnly}
	if o.EnvKey != "" {
		opts.Adopt = Bytes(o.EnvKey)
	}
	if err := sealPlainKey(opts, o.EnvKey); err != nil {
		return nil, err
	}
	key, err := sealedkey.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open the server's key: %w", err)
	}
	b := &Box{key: key, path: path, env: o.EnvKey, envOnly: o.EnvOnly}
	if o.EnvOnly && b.Locked() {
		return nil, otherKey(path)
	}
	return b, nil
}

func (o Options) machine() []string {
	env := "APP_KEY " + o.EnvKey
	if o.EnvOnly {
		return []string{env}
	}
	ask := o.Machine
	if ask == nil {
		ask = sealedkey.MachineIDs
	}
	ids := ask()
	// Sealed to the variable alone, the key would lock itself as soon as
	// somebody takes the variable away.
	if o.EnvKey != "" && len(ids) > 0 {
		ids = append(ids, env)
	}
	return ids
}

// sealPlainKey turns a file that holds the bare key into the kit's. The new
// file is complete before it takes the old one's place, so a crash leaves one
// that opens.
func sealPlainKey(opts sealedkey.Options, envKey string) error {
	next := opts.Path + ".sealing"
	if err := os.Remove(next); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("take over the server's key: %w", err)
	}
	raw, err := os.ReadFile(opts.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the server's key: %w", err)
	}
	plain := strings.TrimSpace(string(raw))
	if strings.HasPrefix(plain, "{") {
		return nil
	}
	if !ValidKey(plain) {
		return fmt.Errorf("the server's key in %s is not 64 lowercase hex characters", opts.Path)
	}
	if envKey != "" && envKey != plain {
		return otherKey(opts.Path)
	}
	taking := opts
	taking.Path = next
	taking.Adopt = Bytes(plain)
	if _, err := sealedkey.Open(taking); err != nil {
		return fmt.Errorf("take over the server's key: %w", err)
	}
	if err := rename(next, opts.Path); err != nil {
		return fmt.Errorf("take over the server's key: %w", err)
	}
	return nil
}

func otherKey(path string) error {
	return fmt.Errorf("APP_KEY is set and %s holds a different key. Remove the APP_KEY variable to use the key in the file, or delete the file to use the variable. Neither was changed", path)
}

// Locked reports whether the key waits for a password or a recovery code.
func (b *Box) Locked() bool { return b != nil && b.key.State().Locked }

// Sealed reports whether what lies in the data folder is written sealed.
func (b *Box) Sealed() bool { return b != nil && b.key.State().Recoverable }

// Movable reports whether the key can open on another machine at all. On a
// phone or the desktop the system's key store keeps it.
func (b *Box) Movable() bool { return b != nil && !b.envOnly }

// State is what the settings show about the key.
func (b *Box) State() sealedkey.State {
	if b == nil {
		return sealedkey.State{Readable: true}
	}
	return b.key.State()
}

// Key is the key, or nil while the box is locked.
func (b *Box) Key() []byte {
	if b == nil {
		return nil
	}
	key, _ := b.key.Key()
	return key
}

// AppKey is the key in the form of an APP_KEY.
func (b *Box) AppKey() (string, error) {
	key, err := b.key.Key()
	if err != nil {
		return "", err
	}
	out := hex.EncodeToString(key)
	if b.env != "" && b.env != out {
		return "", otherKey(b.path)
	}
	return out, nil
}

// Unlock opens the key with a password or a recovery code. Any other secret is
// sealedkey.ErrWrong.
func (b *Box) Unlock(secret string) error { return b.key.Unlock(secret) }

// NewCodes makes the recovery codes anew, as sealedkey does.
func (b *Box) NewCodes() ([]string, error) {
	if b == nil {
		return nil, sealedkey.ErrNoPassword
	}
	return b.key.NewCodes()
}

// SetPassword lets the password of account open the key. It is called with
// every password somebody sets or signs in with.
func (b *Box) SetPassword(account, password string) error {
	if !b.Movable() {
		return nil
	}
	return b.change(func() error { return b.key.SetPassword(account, password) })
}

// RemovePassword ends that for an account whose password is gone.
func (b *Box) RemovePassword(account string) error {
	if !b.Movable() {
		return nil
	}
	return b.change(func() error { return b.key.RemovePassword(account) })
}

// change runs edit and tells the followers if it changed the form.
func (b *Box) change(edit func() error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	was := b.Sealed()
	if err := edit(); err != nil {
		return err
	}
	if b.Sealed() == was {
		return nil
	}
	followers := append([]follower(nil), b.followers...)
	b.pending.Add(1)
	// In the background, since the history of a busy server takes a while and
	// the database is still in use by whoever changed the password.
	go func() {
		defer b.pending.Done()
		b.working.Lock()
		defer b.working.Unlock()
		for _, f := range followers {
			f.run(b.Sealed())
		}
	}()
	return nil
}

func (f follower) run(sealed bool) {
	if err := f.fn(sealed); err != nil {
		log.Printf("lockbox: the %s keep their form until the next start: %v", f.name, err)
	}
}

// Follow has fn bring what name stands for into the form in use, at once and
// after every change of it.
func (b *Box) Follow(name string, fn func(sealed bool) error) {
	f := follower{name: name, fn: fn}
	if b == nil {
		f.run(false)
		return
	}
	b.mu.Lock()
	b.followers = append(b.followers, f)
	b.mu.Unlock()
	b.working.Lock()
	defer b.working.Unlock()
	f.run(b.Sealed())
}

// Wait returns once every follower has caught up.
func (b *Box) Wait() {
	if b != nil {
		b.pending.Wait()
	}
}
