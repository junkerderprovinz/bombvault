package keystore_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/keystore"
)

func TestAKeySurvivesSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "node.key")
	key := []byte("0123456789abcdef0123456789abcdef")

	if err := keystore.Save(path, key); err != nil {
		t.Fatal(err)
	}
	got, err := keystore.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, key) {
		t.Fatalf("Load = %q, want %q", got, key)
	}
}

func TestSaveReplacesTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	for _, key := range []string{"first key", "second key"} {
		if err := keystore.Save(path, []byte(key)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := keystore.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second key" {
		t.Fatalf("Load = %q, want the second key", got)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".key-*")); len(left) > 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
}

func TestAMissingKeyIsNotExist(t *testing.T) {
	_, err := keystore.Load(filepath.Join(t.TempDir(), "node.key"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestAnEmptyFileDoesNotLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := keystore.Load(path); err == nil {
		t.Fatal("an empty file loaded")
	}
}

func TestAnEmptyKeyIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	if err := keystore.Save(path, nil); err == nil {
		t.Fatal("an empty key was saved")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat after the refusal: %v, want no file", err)
	}
}
