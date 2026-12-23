package store_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/parleyport/kit/sealeddb"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

var (
	testKey  = bytes.Repeat([]byte{7}, 32)
	otherKey = bytes.Repeat([]byte{8}, 32)
)

func inTheClear(t *testing.T, path string) bool {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	return bytes.HasPrefix(raw, []byte("SQLite format 3\x00"))
}

func openSealed(t *testing.T, path string, key []byte, sealed bool) *store.Repo {
	t.Helper()
	db, err := store.OpenKeyed(path, key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db.DB); err != nil {
		t.Fatal(err)
	}
	return store.NewKeyed(db)
}

func TestADatabaseKeepsItsContentWhenItIsSealedAndOpenedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bombvault.sqlite")
	r := openSealed(t, path, testKey, false)
	if err := r.SetKeyCheck("kept"); err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Close(); err != nil {
		t.Fatal(err)
	}
	if !inTheClear(t, path) {
		t.Fatal("the database was sealed without being asked to")
	}

	r = openSealed(t, path, testKey, true)
	if inTheClear(t, path) {
		t.Fatal("the database is still in the clear")
	}
	if got, err := store.KeyCheckIn(r.DB()); err != nil || got != "kept" {
		t.Fatalf("key check = %q, %v", got, err)
	}
	if err := r.DB().Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.OpenKeyed(path, otherKey, true); !errors.Is(err, sealeddb.ErrKey) {
		t.Fatalf("another key: %v, want ErrKey", err)
	}
}

func TestAnOpenDatabaseChangesItsForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bombvault.sqlite")
	r := openSealed(t, path, testKey, false)
	for _, sealed := range []bool{true, false} {
		if err := r.Reseal(context.Background(), sealed); err != nil {
			t.Fatal(err)
		}
		if inTheClear(t, path) == sealed {
			t.Fatalf("sealed = %v had no effect", sealed)
		}
		if err := r.SetKeyCheck("written after"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestASnapshotTakesTheFormAskedFor(t *testing.T) {
	dir := t.TempDir()
	r := openSealed(t, filepath.Join(dir, "bombvault.sqlite"), testKey, true)
	if err := r.SetKeyCheck("copied"); err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string][]byte{"clear": nil, "sealed": testKey} {
		dst := filepath.Join(dir, name)
		if err := r.CopyTo(context.Background(), dst, key); err != nil {
			t.Fatal(err)
		}
		if inTheClear(t, dst) != (key == nil) {
			t.Fatalf("%s copy has the wrong form", name)
		}
		db, err := store.OpenStaged(dst, testKey)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := store.KeyCheckIn(db); err != nil || got != "copied" {
			t.Fatalf("%s copy: key check = %q, %v", name, got, err)
		}
		if err := store.CloseStaged(db); err != nil {
			t.Fatal(err)
		}
		if inTheClear(t, dst) != (key == nil) {
			t.Fatalf("%s copy changed its form", name)
		}
	}
	if _, err := store.OpenStaged(filepath.Join(dir, "sealed"), otherKey); !errors.Is(err, sealeddb.ErrKey) {
		t.Fatalf("another key: %v, want ErrKey", err)
	}
}
