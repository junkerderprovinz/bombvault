package keystore_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/keystore"
)

func TestTheFileHoldsASealedBlob(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	key := []byte("0123456789abcdef0123456789abcdef")
	if err := keystore.Save(path, key); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, key) {
		t.Fatal("the file holds the key in clear")
	}
}

func TestADamagedBlobDoesNotLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	if err := keystore.Save(path, []byte("secret")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // G703: a file of the test
		t.Fatal(err)
	}
	if _, err := keystore.Load(path); err == nil {
		t.Fatal("a damaged blob loaded")
	}
}
