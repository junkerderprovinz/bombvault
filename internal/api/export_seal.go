package api

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/junkerderprovinz/bombvault/internal/ageseal"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// exportSeal is what a plain export is sealed with: the password of the
// sign-in, the age keys the owner configured, or both. The zero value seals
// nothing.
type exportSeal struct {
	to       []age.Recipient
	keyFiles []keyFile
}

// keyFile is an age identity file locked with a password. "age -d -i" takes it
// and asks for the password, so an export opens without BombVault.
type keyFile struct{ name, body string }

// exportSeal returns what seals the plain exports. What is configured but
// cannot seal is an error, so nothing is written in the clear instead.
func (s *Service) exportSeal(settings store.Settings) (exportSeal, error) {
	to, _, err := s.exportRecipients(settings)
	if err != nil {
		return exportSeal{}, err
	}
	locks, err := s.exportLocks()
	if err != nil {
		return exportSeal{}, err
	}
	classic := false
	if len(to) > 0 {
		_, postQuantum := to[0].(*age.HybridRecipient)
		classic = !postQuantum
	}
	seal := exportSeal{to: to}
	for _, l := range locks {
		key := l.Recipient
		if classic {
			key = l.Classic
		}
		r, err := ageseal.ParseRecipients(key)
		if err != nil {
			return exportSeal{}, fmt.Errorf("read what locks the exports: %w", err)
		}
		seal.to = append(seal.to, r...)
		seal.keyFiles = append(seal.keyFiles, l.keyFile())
	}
	return seal, nil
}

// keyFile names the opener after its key. A new password makes a new key, and
// earlier exports still need the old file beside them.
func (l exportLock) keyFile() keyFile {
	sum := sha256.Sum256([]byte(l.Recipient))
	return keyFile{name: "open-with-password-" + hex.EncodeToString(sum[:4]) + ".key", body: l.Opener}
}

// ownKeysSeal returns what seals a database dump or an app's own backup for a
// signed-in person. They take those to load them somewhere else right away, so
// only age keys they configured seal them.
func (s *Service) ownKeysSeal(settings store.Settings) (exportSeal, error) {
	to, _, err := s.exportRecipients(settings)
	return exportSeal{to: to}, err
}

func (e exportSeal) on() bool { return len(e.to) > 0 }

// putKeyFiles writes the key files into the folder of an export. It goes
// before the export, so none is ever there without the key that opens it.
func (e exportSeal) putKeyFiles(dir string) error {
	for _, k := range e.keyFiles {
		dest := filepath.Join(dir, k.name)
		if there, err := os.ReadFile(dest); err == nil && string(there) == k.body { //nolint:gosec // G304: a fixed name under the export folder the operator chose
			continue
		}
		if _, err := publishExport(dest, nil, func(w io.Writer) error {
			_, err := io.WriteString(w, k.body)
			return err
		}); err != nil {
			return fmt.Errorf("write the key file of the export: %w", err)
		}
	}
	return nil
}

// attachment names a download of the file called name and gives its content
// type, which is plain while nothing seals it.
func (e exportSeal) attachment(name, plain string) (attachment, contentType string) {
	switch {
	case len(e.keyFiles) > 0:
		stem := name
		for slices.Contains([]string{".gz", ".sql", ".archive", ".rdb", ".zip"}, path.Ext(stem)) {
			stem = strings.TrimSuffix(stem, path.Ext(stem))
		}
		return stem + "-locked.zip", "application/zip"
	case e.on():
		return name + ".age", "application/octet-stream"
	}
	return name, plain
}

// stream returns what a download of the file called name is written through.
// A browser saves a single file, so one that opens with the password is a zip
// of the sealed file and its key file.
func (e exportSeal) stream(dst io.Writer, name func() string) io.WriteCloser {
	return &sealedStream{dst: dst, seal: e, name: name}
}

// sealedStream starts the zip and the age stream with the first byte restic
// delivers. Both write a header at once, and a header sent before restic has
// read a byte turns a backup that cannot be read into a download that looks
// finished.
type sealedStream struct {
	dst  io.Writer
	seal exportSeal
	name func() string
	// w is nil until the first byte, and stays nil when no stream can start.
	w io.Writer
	// closers end the streams from the innermost out.
	closers []io.Closer
}

func (s *sealedStream) start() error {
	if s.w != nil {
		return nil
	}
	w := s.dst
	if len(s.seal.keyFiles) > 0 {
		z := zip.NewWriter(s.dst)
		s.closers = append(s.closers, z)
		for _, k := range s.seal.keyFiles {
			f, err := z.CreateHeader(&zip.FileHeader{Name: k.name, Modified: time.Now()})
			if err != nil {
				return err
			}
			if _, err := io.WriteString(f, k.body); err != nil {
				return err
			}
		}
		f, err := z.CreateHeader(&zip.FileHeader{Name: s.name() + ".age", Modified: time.Now()})
		if err != nil {
			return err
		}
		w = f
	}
	if s.seal.on() {
		sealed, err := ageseal.WrapWriter(w, s.seal.to)
		if err != nil {
			return err
		}
		w, s.closers = sealed, append([]io.Closer{sealed}, s.closers...)
	}
	s.w = w
	return nil
}

func (s *sealedStream) Write(p []byte) (int, error) {
	if err := s.start(); err != nil {
		return 0, err
	}
	return s.w.Write(p)
}

// Close starts an empty stream too, so it still opens to nothing.
func (s *sealedStream) Close() error {
	if err := s.start(); err != nil {
		return err
	}
	for _, c := range s.closers {
		if err := c.Close(); err != nil {
			return err
		}
	}
	return nil
}
