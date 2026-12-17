package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func serverEnv(t *testing.T, appKey string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	t.Setenv("APP_KEY", appKey)
	return dir
}

func TestServerMakesItsOwnKeyOnFirstStart(t *testing.T) {
	dir := serverEnv(t, "")
	c, err := config.LoadFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.AppKey) != 64 {
		t.Fatalf("key %q, want 64 characters", c.AppKey)
	}
	saved, err := os.ReadFile(filepath.Join(dir, "app.key")) //nolint:gosec // G304: a file the test wrote
	if err != nil || strings.TrimSpace(string(saved)) != c.AppKey {
		t.Fatalf("app.key = %q, %v, want the made key", saved, err)
	}
	again, err := config.LoadFromEnv()
	if err != nil || again.AppKey != c.AppKey {
		t.Errorf("second start key %q, %v, want %q", again.AppKey, err, c.AppKey)
	}
}

func TestServerReadsTheKeyFileWhenNoVariableIsSet(t *testing.T) {
	dir := serverEnv(t, "")
	want := strings.Repeat("ab", 32)
	if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(want+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFromEnv()
	if err != nil || c.AppKey != want {
		t.Errorf("key %q, %v, want %q", c.AppKey, err, want)
	}
}

func TestServerCopiesTheVariableIntoTheKeyFile(t *testing.T) {
	want := strings.Repeat("cd", 32)
	dir := serverEnv(t, want)
	c, err := config.LoadFromEnv()
	if err != nil || c.AppKey != want {
		t.Fatalf("key %q, %v, want %q", c.AppKey, err, want)
	}
	saved, err := os.ReadFile(filepath.Join(dir, "app.key")) //nolint:gosec // G304: a file the test wrote
	if err != nil || strings.TrimSpace(string(saved)) != want {
		t.Errorf("app.key = %q, %v, want the variable's key", saved, err)
	}
	t.Setenv("APP_KEY", "")
	again, err := config.LoadFromEnv()
	if err != nil || again.AppKey != want {
		t.Errorf("without the variable: key %q, %v, want %q", again.AppKey, err, want)
	}
}

func TestServerRefusesAVariableThatDiffersFromTheKeyFile(t *testing.T) {
	fileKey := strings.Repeat("11", 32)
	dir := serverEnv(t, strings.Repeat("22", 32))
	path := filepath.Join(dir, "app.key")
	if err := os.WriteFile(path, []byte(fileKey), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := config.LoadFromEnv()
	if err == nil {
		t.Fatal("two different keys were accepted")
	}
	for _, part := range []string{"APP_KEY", path, "Remove"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not mention %q", err, part)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != fileKey { //nolint:gosec // G304: a file the test wrote
		t.Errorf("app.key was changed to %q", got)
	}
}

func TestServerAcceptsAVariableThatMatchesTheKeyFile(t *testing.T) {
	key := strings.Repeat("33", 32)
	dir := serverEnv(t, key)
	if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err := config.LoadFromEnv(); err != nil || c.AppKey != key {
		t.Errorf("key %q, %v, want %q", c.AppKey, err, key)
	}
}

func TestServerRefusesAMalformedVariableAndKeyFile(t *testing.T) {
	dir := serverEnv(t, "short")
	if _, err := config.LoadFromEnv(); err == nil {
		t.Error("a malformed APP_KEY was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "app.key")); err == nil {
		t.Error("a malformed APP_KEY was written to app.key")
	}
	t.Setenv("APP_KEY", "")
	if err := os.WriteFile(filepath.Join(dir, "app.key"), []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadFromEnv(); err == nil {
		t.Error("a malformed app.key was accepted")
	}
}

func TestServerLeavesNoTempFilesBesideTheKey(t *testing.T) {
	dir := serverEnv(t, "")
	if _, err := config.LoadFromEnv(); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "app.key" {
		t.Errorf("config dir holds %v, want only app.key", entries)
	}
}
