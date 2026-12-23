package lockbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// SealedSuffix is added to the name of a lent file for its sealed content.
const SealedSuffix = ".sealed"

// memoryDir is a file system in memory on every Linux host and container.
const memoryDir = "/dev/shm"

// LendFrom sets the folder Lend puts readable files into, in place of one in
// memory only this process's user can enter.
func (b *Box) LendFrom(dir string) { b.lendDir = dir }

func (b *Box) lentTo() (string, error) {
	if b.lendDir == "" {
		dir, err := os.MkdirTemp(memoryDir, "bombvault-")
		if err != nil {
			return "", err
		}
		b.lendDir = dir
	}
	return b.lendDir, nil
}

// Lend brings a file into the form in use that other programs read by its path,
// such as ssh its key. While files are sealed the content lies beside path, and
// path links to a readable copy in memory. After a restart Lend has to run
// before anybody reads path. Where it fails, the file stays as it was.
func (b *Box) Lend(path string) error {
	if b == nil {
		return nil
	}
	b.writing.Lock()
	defer b.writing.Unlock()
	plain, err := b.lent(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	was, _ := os.Readlink(path)
	if !b.Sealed() {
		return giveBack(path, plain, was)
	}
	copied := ""
	dir, err := b.lentTo()
	if err == nil {
		copied = filepath.Join(dir, filepath.Base(path))
		err = replace(copied, plain, 0o600)
	}
	if err != nil {
		return fmt.Errorf("keep %s outside the data folder: %w", filepath.Base(path), err)
	}
	if err := replace(path+SealedSuffix, Seal(b.Key(), plain), 0o600); err != nil {
		return err
	}
	link := path + ".link"
	_ = os.Remove(link)
	if err := os.Symlink(copied, link); err != nil {
		return fmt.Errorf("keep %s outside the data folder: %w", filepath.Base(path), err)
	}
	if err := rename(link, path); err != nil {
		return err
	}
	if was != "" && was != copied {
		_ = os.Remove(was)
	}
	return nil
}

// giveBack puts a lent file back into the folder. was is where path linked to.
func giveBack(path string, plain []byte, was string) error {
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		if err := replace(path, plain, 0o600); err != nil {
			return err
		}
	}
	if was != "" {
		_ = os.Remove(was)
	}
	if err := os.Remove(path + SealedSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// lent returns the content of a file Lend looks after. A file in the folder
// itself is newer than the sealed one beside it, since only a restore or
// somebody by hand puts one there.
func (b *Box) lent(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil && info.Mode().IsRegular() {
		return os.ReadFile(path) //nolint:gosec // G304: a file of the server's own data folder
	}
	raw, err := os.ReadFile(path + SealedSuffix) //nolint:gosec // G304: as above
	if err != nil {
		return nil, err
	}
	plain, err := Unseal(b.Key(), raw)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return plain, nil
}
