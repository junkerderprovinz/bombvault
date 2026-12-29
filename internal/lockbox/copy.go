package lockbox

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/junkerderprovinz/parleyport/kit/sealedkey"
)

// copyLabel keeps the key of the copies apart from everything else derived
// from the server's.
const copyLabel = "bombvault copy for recovery codes v1"

var (
	// ErrNoCodes is returned while no recovery code is unused, so a copy would
	// open for nobody.
	ErrNoCodes = errors.New("this server has no unused recovery code")
	// ErrNotACopy is returned for bytes SealCopy did not make.
	ErrNotACopy = errors.New("this is not a copy sealed for recovery codes")
)

// sealedCopy is what a recovery code opens away from the server: the server's
// key as the codes seal it, and the content under that key.
type sealedCopy struct {
	Seals   json.RawMessage `json:"seals"`
	Content []byte          `json:"content"`
}

// codeSeals cuts the key's file down to what a recovery code opens. Whoever
// keeps a copy can try secrets on it at leisure, which a password would not
// withstand for long.
func codeSeals(file []byte) ([]byte, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(file, &all); err != nil {
		return nil, err
	}
	if all["codes"] == nil {
		return nil, ErrNoCodes
	}
	kept := map[string]json.RawMessage{}
	for _, name := range []string{"version", "codes", "check"} {
		if part, ok := all[name]; ok {
			kept[name] = part
		}
	}
	return json.Marshal(kept)
}

// CodeSeals returns the server's key as the unused recovery codes seal it. It
// changes whenever the codes do, and with nothing else.
func (b *Box) CodeSeals() ([]byte, error) {
	if b.CodesLeft() == 0 {
		return nil, ErrNoCodes
	}
	raw, err := os.ReadFile(b.path)
	if err != nil {
		return nil, err
	}
	return codeSeals(raw)
}

// SealCopy seals plain so that every code of seals opens it.
func (b *Box) SealCopy(seals, plain []byte) ([]byte, error) {
	key, err := b.key.key()
	if err != nil {
		return nil, err
	}
	content := cipherFor(key, copyLabel).Seal(nil, nil, plain, seals) //nolint:gosec // G407: the cipher draws a random nonce itself
	return json.Marshal(sealedCopy{Seals: seals, Content: content})
}

// OpenCopy opens what SealCopy made with a recovery code of the server it came
// from. Any other secret is sealedkey.ErrWrong.
func OpenCopy(sealed []byte, code string) ([]byte, error) {
	var c sealedCopy
	if err := json.Unmarshal(sealed, &c); err != nil {
		return nil, ErrNotACopy
	}
	// A key in the clear would open for any code, so what the keeper handed
	// over is cut down once more.
	seals, err := codeSeals(c.Seals)
	if err != nil {
		return nil, ErrNotACopy
	}
	key, err := keyOf(seals, code)
	if err != nil {
		return nil, err
	}
	plain, err := cipherFor(key, copyLabel).Open(nil, nil, c.Content, c.Seals)
	if err != nil {
		return nil, ErrNotACopy
	}
	return plain, nil
}

// keyOf opens seals with a recovery code in a folder of its own, since the kit
// reads the key from a file and writes it back.
func keyOf(seals []byte, code string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "bombvault-copy-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // nothing in it opens without a code
	path := filepath.Join(dir, KeyFile)
	if err := os.WriteFile(path, seals, 0o600); err != nil {
		return nil, err
	}
	// With nothing to seal the opened key to, the kit would write it in the
	// clear.
	once := []string{rand.Text()}
	box, err := sealedkey.Open(sealedkey.Options{Path: path, Machine: func() []string { return once }, Sole: true})
	if err != nil {
		return nil, ErrNotACopy
	}
	if err := box.Unlock(code); err != nil {
		return nil, err
	}
	return box.Key()
}
