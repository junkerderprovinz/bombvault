package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultSetupHandsRootACopyOutOfTheAppsMount(t *testing.T) {
	run := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", run)
	mount := t.TempDir()
	exe := filepath.Join(mount, "bombvault-desktop")
	if err := os.WriteFile(exe, []byte("app"), 0o700); err != nil { //nolint:gosec // G306: a program
		t.Fatal(err)
	}
	var staged string
	pkexec := func(_ context.Context, args ...string) ([]byte, error) {
		staged = args[len(args)-2]
		sum := args[len(args)-1]
		if strings.HasPrefix(staged, mount) {
			t.Errorf("root is told to read %s inside the app's mount", staged)
		}
		if !strings.HasPrefix(staged, run) {
			t.Errorf("%s is not below the runtime folder %s", staged, run)
		}
		b, err := os.ReadFile(staged) //nolint:gosec // G304: the staged copy
		if err != nil {
			t.Fatal(err)
		}
		want := sha256.Sum256(b)
		if sum != hex.EncodeToString(want[:]) {
			t.Errorf("hash %s does not match the staged bytes", sum)
		}
		return nil, nil
	}
	if err := installVaultFrom(context.Background(), exe, pkexec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staged); err == nil {
		t.Error("the staged copy is still there")
	}
}

func TestVaultInstallScriptChecksTheCopyBeforeUsingIt(t *testing.T) {
	i := strings.Index(vaultInstallScript, "sha256sum -c")
	j := strings.Index(vaultInstallScript, "\nmv -f")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("the hash is not checked before the move:\n%s", vaultInstallScript)
	}
}
