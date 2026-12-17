package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// NativePaths are where an instance installed on a computer keeps its files.
type NativePaths struct {
	// DataDir holds the database, the restic cache and the certificates.
	DataDir string
	// KeyFile names where the instance's APP_KEY is kept.
	KeyFile string
	// HostMountRoot is the folder everything the instance backs up lies
	// under.
	HostMountRoot string
	// BackupDir holds the repositories of the user's own folders until they
	// pick another storage location, and RestoreDir is where a restore to a
	// folder writes unless they pick another.
	BackupDir  string
	RestoreDir string
	// CacheDir holds restic's cache. Empty keeps it below DataDir.
	CacheDir string
	// ToolsDir holds the restic and rclone programs the app unpacks. It has
	// to be a folder only the user the app runs as can change.
	ToolsDir string
}

// KeyStore loads and saves the APP_KEY at a path. A nil Load or Save keeps
// it in a plain file only its owner can read.
type KeyStore struct {
	Load func(path string) ([]byte, error)
	Save func(path string, key []byte) error
}

func (ks KeyStore) load(path string) ([]byte, error) {
	if ks.Load != nil {
		return ks.Load(path)
	}
	return os.ReadFile(path) //nolint:gosec // G304: the key path is the instance's own
}

func (ks KeyStore) save(path string, key []byte) error {
	if ks.Save != nil {
		return ks.Save(path, key)
	}
	return writeKeyFile(path, key)
}

// LoadNative is the configuration of a BombVault instance installed on a
// computer rather than in a container. It reads no environment, and on the
// first start it makes the instance's APP_KEY and saves it through ks.
func LoadNative(p NativePaths, ks KeyStore) (Config, error) {
	key, err := resolveKey(p.KeyFile, "", ks)
	if err != nil {
		return Config{}, err
	}
	return Config{
		AppKey:   key,
		DataDir:  p.DataDir,
		CacheDir: p.CacheDir,
		// What the instance backs up lies at the same path for it and for
		// the computer, so nothing is translated.
		HostMountRoot:    p.HostMountRoot,
		HostSourceRoot:   p.HostMountRoot,
		SectionRoot:      belowRoot(p.HostMountRoot, p.BackupDir),
		RestoreRoot:      belowRoot(p.HostMountRoot, p.RestoreDir),
		DataRootSegments: defaultDataRootSegments,
		PlatformOverride: "desktop",
		// Only this computer reaches the interface, so there is no network
		// to protect with TLS.
		BindHost: "127.0.0.1",
		HTTPOnly: true,
		Mode:     ModeFull,
		DBPath:   filepath.Join(p.DataDir, "bombvault.sqlite"),
	}, nil
}

// macPaths are where a desktop instance on macOS keeps its files, in the
// folders Mac apps use below home.
func macPaths(home string) NativePaths {
	app := path.Join(home, "Library", "Application Support", "BombVault")
	data := path.Join(app, "Data")
	return NativePaths{
		DataDir:       data,
		KeyFile:       path.Join(app, "Config", "app.key"),
		HostMountRoot: "/",
		BackupDir:     path.Join(app, "Backups"),
		RestoreDir:    path.Join(home, "BombVault", "Restored"),
		CacheDir:      path.Join(home, "Library", "Caches", "BombVault"),
		ToolsDir:      path.Join(data, "bin"),
	}
}

// belowRoot is the folder dir as a path relative to root, the form the
// settings keep folders in, or "" when dir lies outside root.
func belowRoot(root, dir string) string {
	if dir == "" {
		return ""
	}
	rel, ok := strings.CutPrefix(hostfs.Virtual(dir), strings.TrimSuffix(root, "/")+"/")
	if !ok {
		return ""
	}
	return rel
}

// resolveKey is the APP_KEY of an instance that keeps it at path. A key given
// in envKey is copied to path when there is none yet, and has to match the one
// there otherwise. With neither, it makes a new key.
func resolveKey(path, envKey string, ks KeyStore) (string, error) {
	if envKey != "" && !appKeyRe.MatchString(envKey) {
		return "", fmt.Errorf("APP_KEY must be exactly 64 lowercase hex characters")
	}
	raw, err := ks.load(path)
	if errors.Is(err, fs.ErrNotExist) {
		if envKey != "" {
			return saveKey(path, envKey, ks)
		}
		return newKey(path, ks)
	}
	if err != nil {
		return "", fmt.Errorf("read the instance's key: %w", err)
	}
	key := strings.TrimSpace(string(raw))
	if !appKeyRe.MatchString(key) {
		return "", fmt.Errorf("the instance's key in %s is not 64 lowercase hex characters", path)
	}
	if envKey != "" && envKey != key {
		return "", fmt.Errorf("APP_KEY is set and %s holds a different key. Remove the APP_KEY variable to use the key in the file, or delete the file to use the variable. Neither was changed", path)
	}
	return key, nil
}

func newKey(path string, ks KeyStore) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return saveKey(path, hex.EncodeToString(b), ks)
}

func saveKey(path, key string, ks KeyStore) (string, error) {
	if err := ks.save(path, []byte(key)); err != nil {
		return "", fmt.Errorf("save the instance's key: %w", err)
	}
	return key, nil
}

// writeKeyFile replaces the file at path in one step, so a crash leaves the
// old key or the new one and never half of it.
func writeKeyFile(path string, key []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone after the rename
	if _, err := f.Write(key); err != nil {
		f.Close() //nolint:errcheck,gosec // the write error is the one to report
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close() //nolint:errcheck,gosec // the sync error is the one to report
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
