package lockbox

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// sealMark starts every sealed file.
var sealMark = []byte("BOMBVAULT SEALED 1\n")

// fileLabel keeps the files' key apart from everything else derived from the
// server's.
const fileLabel = "bombvault sealed files v1"

func fileCipher(key []byte) cipher.AEAD { return cipherFor(key, fileLabel) }

// cipherFor seals with a key of its own for every label.
func cipherFor(key []byte, label string) cipher.AEAD {
	derived, err := hkdf.Key(sha256.New, key, nil, label, 32)
	if err != nil {
		panic(err) // only for a length hkdf cannot give
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		panic(err) // only for a key of the wrong size
	}
	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err) // only for a cipher that is not AES
	}
	return gcm
}

// Seal returns data sealed with key.
func Seal(key, data []byte) []byte {
	return fileCipher(key).Seal(bytes.Clone(sealMark), nil, data, sealMark) //nolint:gosec // G407: the cipher draws a random nonce itself
}

// IsSealed reports whether data came from Seal.
func IsSealed(data []byte) bool { return bytes.HasPrefix(data, sealMark) }

// Unseal opens what Seal returned. Data that was never sealed comes back as it
// is.
func Unseal(key, data []byte) ([]byte, error) {
	if !IsSealed(data) {
		return data, nil
	}
	if len(key) == 0 {
		return nil, errors.New("the file is sealed, and there is no key to open it")
	}
	plain, err := fileCipher(key).Open(nil, nil, data[len(sealMark):], sealMark)
	if err != nil {
		return nil, errors.New("the key does not open the sealed file")
	}
	return plain, nil
}

// ReadFile reads the file at path, sealed or not. A lent file is read from its
// sealed copy where the readable one is gone.
func (b *Box) ReadFile(path string) ([]byte, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: a file of the server's own data folder
	if errors.Is(err, fs.ErrNotExist) {
		if copied, copyErr := os.ReadFile(path + SealedSuffix); copyErr == nil { //nolint:gosec // G304: as above
			raw, err = copied, nil
		}
	}
	if err != nil {
		return nil, err
	}
	plain, err := Unseal(b.Key(), raw)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return plain, nil
}

// WriteFile replaces the file at path in the form in use.
func (b *Box) WriteFile(path string, data []byte, perm fs.FileMode) error {
	if b == nil {
		return Replace(path, data, perm)
	}
	b.writing.Lock()
	defer b.writing.Unlock()
	return b.write(path, data, perm)
}

func (b *Box) write(path string, data []byte, perm fs.FileMode) error {
	if b.Sealed() {
		data = Seal(b.Key(), data)
	}
	return Replace(path, data, perm)
}

// Rewrite brings the file at path into the form in use. A missing one is fine.
func (b *Box) Rewrite(path string) error {
	b.writing.Lock()
	defer b.writing.Unlock()
	raw, err := os.ReadFile(path) //nolint:gosec // G304: a file of the server's own data folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if IsSealed(raw) == b.Sealed() {
		return nil
	}
	plain, err := Unseal(b.Key(), raw)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return b.write(path, plain, info.Mode().Perm())
}

// RewriteDir brings every file below dir into the form in use. A missing
// folder is fine.
func (b *Box) RewriteDir(dir string) error {
	var errs []error
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			errs = append(errs, err)
		case d.Type().IsRegular():
			errs = append(errs, b.Rewrite(path))
		}
		return nil
	})
	return errors.Join(append(errs, err)...)
}

// Replace writes the file at path as it is, in one step. A reader or a crash
// meets the old file or the new one.
func Replace(path string, data []byte, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closed := tmp.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = rename(tmp.Name(), path)
	}
	return err
}

// renameWait is how long rename waits for a file somebody else has open.
const renameWait = 3 * time.Second

// rename moves from onto to. Windows refuses while a virus scanner or a reader
// holds either file, which is over soon.
func rename(from, to string) error {
	err := os.Rename(from, to)
	for until := time.Now().Add(renameWait); err != nil && runtime.GOOS == "windows" && !errors.Is(err, fs.ErrNotExist) && time.Now().Before(until); {
		time.Sleep(20 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}
