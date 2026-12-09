package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

func nativePaths(t *testing.T, key string) config.NativePaths {
	t.Helper()
	dir := t.TempDir()
	p := config.NativePaths{
		DataDir:       filepath.Join(dir, "data"),
		KeyFile:       filepath.Join(dir, "app.key"),
		HostMountRoot: "/",
	}
	if err := os.WriteFile(p.KeyFile, []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadNativeRunsAnInstanceOfItsOwnOnTheDesktop(t *testing.T) {
	key := strings.Repeat("c", 64)
	p := nativePaths(t, key+"\n")
	c, err := config.LoadNative(p, config.KeyStore{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != config.ModeFull || c.AppKey != key || c.PlatformOverride != "desktop" {
		t.Errorf("mode %q, key %q, platform %q", c.Mode, c.AppKey, c.PlatformOverride)
	}
	if c.DataDir != p.DataDir || c.DBPath != filepath.Join(p.DataDir, "bombvault.sqlite") {
		t.Errorf("data dir %q, database %q", c.DataDir, c.DBPath)
	}
	if c.HostMountRoot != "/" || c.HostSourceRoot != "/" {
		t.Errorf("host mount root %q, source root %q, want both /", c.HostMountRoot, c.HostSourceRoot)
	}
	if c.BindHost != "127.0.0.1" || !c.HTTPOnly {
		t.Errorf("BindHost = %q, HTTPOnly = %v, want plain HTTP on loopback", c.BindHost, c.HTTPOnly)
	}
	if c.LibvirtHost != "" || c.FlashDir != "" {
		t.Errorf("libvirt host %q, flash %q, want neither on a computer", c.LibvirtHost, c.FlashDir)
	}
}

func TestLoadNativeNamesTheDesktopFoldersBelowTheRoot(t *testing.T) {
	p := nativePaths(t, strings.Repeat("e", 64))
	dir := t.TempDir()
	p.BackupDir = filepath.Join(dir, "share", "bombvault-desktop")
	p.RestoreDir = filepath.Join(dir, "home", "BombVault", "Restored")
	c, err := config.LoadNative(p, config.KeyStore{})
	if err != nil {
		t.Fatal(err)
	}
	if c.SectionRoot == "" || strings.HasPrefix(c.SectionRoot, "/") || hostfs.Native("/"+c.SectionRoot) != p.BackupDir {
		t.Errorf("section root %q, want %s below /", c.SectionRoot, p.BackupDir)
	}
	if c.RestoreRoot == "" || strings.HasPrefix(c.RestoreRoot, "/") || hostfs.Native("/"+c.RestoreRoot) != p.RestoreDir {
		t.Errorf("restore root %q, want %s below /", c.RestoreRoot, p.RestoreDir)
	}
}

func TestLoadNativeLooksForNoDockerHost(t *testing.T) {
	defer config.StubHostProbe(func(name string) ([]string, error) {
		t.Errorf("LoadNative looked up %s", name)
		return nil, nil
	}, filepath.Join(t.TempDir(), "route"))()
	if _, err := config.LoadNative(nativePaths(t, strings.Repeat("d", 64)), config.KeyStore{}); err != nil {
		t.Fatal(err)
	}
}

func TestLoadNativeRefusesAKeyFileWithoutAnAppKey(t *testing.T) {
	if _, err := config.LoadNative(nativePaths(t, "not a key"), config.KeyStore{}); err == nil {
		t.Error("a key file without a key was taken")
	}
}

func TestTheFirstStartMakesAKeyAndTheNextKeepsIt(t *testing.T) {
	dir := t.TempDir()
	p := config.NativePaths{
		DataDir:       filepath.Join(dir, "data"),
		KeyFile:       filepath.Join(dir, "conf", "bombvault-desktop", "app.key"),
		HostMountRoot: "/",
	}
	first, err := config.LoadNative(p, config.KeyStore{})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.AppKey) != 64 || strings.Trim(first.AppKey, "0123456789abcdef") != "" {
		t.Fatalf("made key %q, want 64 lowercase hex characters", first.AppKey)
	}
	info, err := os.Stat(p.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("key file mode %v, want it readable by its owner alone", perm)
	}
	again, err := config.LoadNative(p, config.KeyStore{})
	if err != nil {
		t.Fatal(err)
	}
	if again.AppKey != first.AppKey {
		t.Errorf("the second start read %q, want the key of the first %q", again.AppKey, first.AppKey)
	}
}

func TestLoadNativeKeepsTheKeyWhereTheKeyStoreSays(t *testing.T) {
	sealed := map[string][]byte{}
	ks := config.KeyStore{
		Load: func(path string) ([]byte, error) {
			if k, ok := sealed[path]; ok {
				return k, nil
			}
			return nil, os.ErrNotExist
		},
		Save: func(path string, key []byte) error {
			sealed[path] = key
			return nil
		},
	}
	p := config.NativePaths{DataDir: t.TempDir(), KeyFile: "vault:app", HostMountRoot: "/"}
	c, err := config.LoadNative(p, ks)
	if err != nil {
		t.Fatal(err)
	}
	if string(sealed["vault:app"]) != c.AppKey {
		t.Errorf("saved %q, loaded %q", sealed["vault:app"], c.AppKey)
	}
	if _, err := os.Stat("vault:app"); err == nil {
		t.Error("the key went into a plain file beside the key store")
	}
}

func TestLoadNativeStopsWhenTheKeyCannotBeRead(t *testing.T) {
	broken := errors.New("the key store is locked")
	ks := config.KeyStore{
		Load: func(string) ([]byte, error) { return nil, broken },
		Save: func(string, []byte) error {
			t.Error("a key that could not be read was replaced")
			return nil
		},
	}
	p := config.NativePaths{DataDir: t.TempDir(), KeyFile: "vault:app", HostMountRoot: "/"}
	if _, err := config.LoadNative(p, ks); !errors.Is(err, broken) {
		t.Errorf("err = %v, want the key store's", err)
	}
}
