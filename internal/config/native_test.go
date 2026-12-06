package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func nativePaths(t *testing.T, key string) config.NativePaths {
	t.Helper()
	dir := t.TempDir()
	p := config.NativePaths{
		DataDir:       filepath.Join(dir, "data"),
		KeyFile:       filepath.Join(dir, "node.key"),
		HostMountRoot: "/home/anna",
	}
	if err := os.WriteFile(p.KeyFile, []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadNativeRunsANodeOnTheDesktop(t *testing.T) {
	key := strings.Repeat("c", 64)
	p := nativePaths(t, key+"\n")
	c, err := config.LoadNative(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != config.ModeNode || c.AppKey != key || c.PlatformOverride != "desktop" {
		t.Errorf("mode %q, key %q, platform %q", c.Mode, c.AppKey, c.PlatformOverride)
	}
	if c.DataDir != p.DataDir || c.DBPath != filepath.Join(p.DataDir, "bombvault.sqlite") {
		t.Errorf("data dir %q, database %q", c.DataDir, c.DBPath)
	}
	if c.HostMountRoot != "/home/anna" || c.HostSourceRoot != "/home/anna" {
		t.Errorf("host mount root %q, source root %q, want both the home folder", c.HostMountRoot, c.HostSourceRoot)
	}
	if c.BindHost != "127.0.0.1" {
		t.Errorf("BindHost = %q, want loopback", c.BindHost)
	}
	if c.LibvirtHost != "" || c.FlashDir != "" {
		t.Errorf("libvirt host %q, flash %q, want neither on a computer", c.LibvirtHost, c.FlashDir)
	}
}

func TestLoadNativeLooksForNoDockerHost(t *testing.T) {
	defer config.StubHostProbe(func(name string) ([]string, error) {
		t.Errorf("LoadNative looked up %s", name)
		return nil, nil
	}, filepath.Join(t.TempDir(), "route"))()
	if _, err := config.LoadNative(nativePaths(t, strings.Repeat("d", 64))); err != nil {
		t.Fatal(err)
	}
}

func TestLoadNativeRefusesAKeyFileWithoutAnAppKey(t *testing.T) {
	if _, err := config.LoadNative(nativePaths(t, "not a key")); err == nil {
		t.Error("a key file without a key was taken")
	}
	p := nativePaths(t, "")
	p.KeyFile = filepath.Join(t.TempDir(), "missing.key")
	if _, err := config.LoadNative(p); err == nil {
		t.Error("a missing key file was taken")
	}
}
