// Package lockbox holds a server's key and seals with it what the server keeps
// in its data folder. While a password opens the key on another machine as
// well, the folder alone gives nothing away. Without one it stays in the
// clear, since a new mainboard would lose it otherwise. A phone, whose system
// key store holds the key, keeps the folder sealed from the start.
package lockbox

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	key  *keyFile
	path string
	env  string
	// envOnly is Options.EnvOnly.
	envOnly bool

	mu        sync.Mutex
	followers []*follower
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
	// due is set until fn has run for the form in use, and err is what the
	// last run failed with.
	due bool
	err error
}

// Open opens the key in dataDir, taking over the one of an older version. A box
// this machine cannot open comes back locked and without an error.
func Open(dataDir string, o Options) (*Box, error) {
	if o.EnvKey != "" && !ValidKey(o.EnvKey) {
		return nil, errors.New("APP_KEY is set but is not a key. A key has exactly 64 characters, 0 to 9 and a to f in lower case. A new install needs none: remove the variable and start again. To open an earlier install, enter the key from its recovery kit")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create the data folder: %w", err)
	}
	path := filepath.Join(dataDir, KeyFile)
	ids := o.machine()
	key, err := openKeyFile(sealedkey.Options{Path: path, Machine: func() []string { return ids }, Sole: o.EnvOnly}, o.EnvKey)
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
	if o.EnvOnly {
		return []string{"APP_KEY " + o.EnvKey}
	}
	if o.Machine != nil {
		return o.Machine()
	}
	return sealedkey.MachineIDs()
}

func otherKey(path string) error {
	return fmt.Errorf("APP_KEY is set and %s holds a different key. Remove the APP_KEY variable to use the key in the file, or delete the file to use the variable. Neither was changed", path)
}

// Locked reports whether the key waits for a password or a recovery code.
func (b *Box) Locked() bool { return b != nil && b.key.state().Locked }

// Sealed reports whether what lies in the data folder is written sealed. On a
// phone it always is, since nothing but the system's key store opens the key.
func (b *Box) Sealed() bool { return b != nil && (b.envOnly || b.key.state().Recoverable) }

// Movable reports whether the key can open on another machine at all. On a
// phone or the desktop the system's key store keeps it.
func (b *Box) Movable() bool { return b != nil && !b.envOnly }

// State is what the settings show about the key.
func (b *Box) State() sealedkey.State {
	if b == nil {
		return sealedkey.State{Readable: true}
	}
	return b.key.state()
}

// Key is the key, or nil while the box is locked.
func (b *Box) Key() []byte {
	if b == nil {
		return nil
	}
	key, _ := b.key.key()
	return key
}

// AppKey is the key in the form of an APP_KEY.
func (b *Box) AppKey() (string, error) {
	key, err := b.key.key()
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
func (b *Box) Unlock(secret string) error { return b.key.unlock(secret) }

// NewCodes makes the recovery codes anew, as sealedkey does.
func (b *Box) NewCodes() ([]string, error) {
	if b == nil {
		return nil, sealedkey.ErrNoPassword
	}
	return b.key.newCodes()
}

// UseCode uses up a recovery code that stands in for something other than the
// key, such as the authenticator app. Anything but a code is sealedkey.ErrWrong.
func (b *Box) UseCode(code string) error { return b.key.useCode(code) }

// DropCodes ends every recovery code.
func (b *Box) DropCodes() error { return b.key.dropCodes() }

// CodesLeft is how many recovery codes are unused.
func (b *Box) CodesLeft() int { return b.State().Codes }

// SetPassword lets the password of account open the key. It is called with
// every password somebody sets or signs in with.
func (b *Box) SetPassword(account, password string) error {
	if !b.Movable() {
		return nil
	}
	return b.change(func() error { return b.key.setPassword(account, password) })
}

// RemovePassword ends that for an account whose password is gone.
func (b *Box) RemovePassword(account string) error {
	if !b.Movable() {
		return nil
	}
	return b.change(func() error { return b.key.removePassword(account) })
}

// change runs edit and tells the followers if it changed the form.
func (b *Box) change(edit func() error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	was := b.Sealed()
	// An edit that failed halfway can have changed the form all the same.
	err := edit()
	if b.Sealed() == was {
		return err
	}
	followers := slices.Clone(b.followers)
	for _, f := range followers {
		f.due = true
	}
	b.pending.Add(1)
	// In the background, since the history of a busy server takes a while and
	// the database is still in use by whoever changed the password.
	go func() {
		defer b.pending.Done()
		b.working.Lock()
		defer b.working.Unlock()
		for _, f := range followers {
			b.run(f)
		}
	}()
	return err
}

func (b *Box) run(f *follower) {
	sealed := b.Sealed()
	err := f.fn(sealed)
	if err != nil {
		log.Printf("lockbox: %s: the form stays as it was until the next start: %v", f.name, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	f.err, f.due = err, b.Sealed() != sealed
}

// Behind names what is not in the form in use because the change failed, and
// reports whether a change is still going on.
func (b *Box) Behind() (failed []string, changing bool) {
	if b == nil {
		return nil, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, f := range b.followers {
		if f.err != nil && !f.due {
			failed = append(failed, f.name)
		}
		changing = changing || f.due
	}
	slices.Sort(failed)
	return failed, changing
}

// Follow has fn bring what name stands for into the form in use, at once and
// after every change of it.
func (b *Box) Follow(name string, fn func(sealed bool) error) {
	if b == nil {
		if err := fn(false); err != nil {
			log.Printf("lockbox: %s: %v", name, err)
		}
		return
	}
	f := &follower{name: name, fn: fn, due: true}
	b.mu.Lock()
	b.followers = append(b.followers, f)
	b.mu.Unlock()
	b.working.Lock()
	defer b.working.Unlock()
	b.run(f)
}

// Wait returns once every follower has caught up.
func (b *Box) Wait() {
	if b != nil {
		b.pending.Wait()
	}
}
