//go:build !windows

package keystore_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/keystore"
)

func TestOnlyTheOwnerCanReadTheKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	if err := keystore.Save(path, []byte("secret")); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
}
