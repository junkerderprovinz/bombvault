package lockbox_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

func sealedBox(t *testing.T, dir string) *lockbox.Box {
	t.Helper()
	b := machine{"board"}.open(t, dir, oldKey)
	if err := b.SetPassword("owner", password); err != nil {
		t.Fatal(err)
	}
	b.Wait()
	return b
}

func onDisk(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestASealedFileReadsBackAndHidesItsContent(t *testing.T) {
	dir := t.TempDir()
	b := sealedBox(t, dir)
	path := filepath.Join(dir, "my-app.xml")
	secret := []byte("DB_PASSWORD=hunter2")
	if err := b.WriteFile(path, secret, 0o600); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(onDisk(t, path), secret) {
		t.Fatal("the file is in the clear")
	}
	if got, err := b.ReadFile(path); err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("read %q, %v", got, err)
	}
	var none *lockbox.Box
	if _, err := none.ReadFile(path); err == nil {
		t.Fatal("a sealed file was handed out as it is")
	}
}

func TestFilesFollowTheFormBothWays(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-app.xml")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := sealedBox(t, dir)
	for range 2 {
		if err := b.Rewrite(path); err != nil {
			t.Fatal(err)
		}
		if !lockbox.IsSealed(onDisk(t, path)) {
			t.Fatal("the file is still in the clear")
		}
	}
	if err := b.RemovePassword("owner"); err != nil {
		t.Fatal(err)
	}
	if err := b.Rewrite(path); err != nil {
		t.Fatal(err)
	}
	if got := onDisk(t, path); string(got) != "before" {
		t.Fatalf("the file holds %q", got)
	}
	if err := b.Rewrite(filepath.Join(dir, "missing")); err != nil {
		t.Fatal(err)
	}
}

func TestAChangedOrForeignSealIsRefused(t *testing.T) {
	key, other := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	sealed := lockbox.Seal(key, []byte("content"))
	if got, err := lockbox.Unseal(key, sealed); err != nil || string(got) != "content" {
		t.Fatalf("read %q, %v", got, err)
	}
	if _, err := lockbox.Unseal(other, sealed); err == nil {
		t.Fatal("another key opened it")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := lockbox.Unseal(key, sealed); err == nil {
		t.Fatal("a changed file was taken")
	}
	if got, err := lockbox.Unseal(key, []byte("never sealed")); err != nil || string(got) != "never sealed" {
		t.Fatalf("read %q, %v", got, err)
	}
}

func TestAWriteWaitsForAReaderThatHoldsTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "held")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	b := sealedBox(t, dir)
	f, err := os.Open(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() { _ = f.Close() })
	if err := b.WriteFile(path, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := b.ReadFile(path); err != nil || string(got) != "after" {
		t.Fatalf("read %q, %v", got, err)
	}
	left, err := filepath.Glob(filepath.Join(dir, "*.writing*"))
	if err != nil || len(left) > 0 {
		t.Fatalf("left behind: %v, %v", left, err)
	}
}
