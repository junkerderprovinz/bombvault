package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveProbeCallsAnOpenFileUnprotected(t *testing.T) {
	f := filepath.Join(t.TempDir(), "canary")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	protected, err := RemoveProbe(f)
	if err != nil || protected {
		t.Fatalf("RemoveProbe of a file anybody may delete = %v, %v, want unprotected", protected, err)
	}
}

func TestRemoveProbeIsInconclusiveWithoutTheFile(t *testing.T) {
	if _, err := RemoveProbe(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing file proves nothing, RemoveProbe should say so")
	}
}

func TestRemoveProbeCallsARefusedDeleteProtected(t *testing.T) {
	f := lockedFile(t)
	protected, err := RemoveProbe(f)
	if err != nil || !protected {
		t.Fatalf("RemoveProbe of a file nobody here may delete = %v, %v, want protected", protected, err)
	}
}
