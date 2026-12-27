package flatpak

import (
	"os"
	"path/filepath"
	"testing"
)

const appID = "io.github.junkerderprovinz.bombvault"

// sandboxInfo stands in for the file Flatpak puts at the sandbox's root.
func sandboxInfo(t *testing.T, content string) {
	t.Helper()
	was := infoFile
	infoFile = filepath.Join(t.TempDir(), ".flatpak-info")
	t.Cleanup(func() { infoFile = was })
	if content == "" {
		return
	}
	if err := os.WriteFile(infoFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheEnvironmentNamesTheApp(t *testing.T) {
	sandboxInfo(t, "")
	t.Setenv("FLATPAK_ID", appID)
	if got := ID(); got != appID {
		t.Errorf("ID() = %q, want %q", got, appID)
	}
}

func TestTheSandboxFileNamesTheAppWithoutTheEnvironment(t *testing.T) {
	sandboxInfo(t, "[Application]\nname="+appID+"\nruntime=runtime/org.gnome.Platform/x86_64/51\n\n[Instance]\ninstance-id=1\n")
	t.Setenv("FLATPAK_ID", "")
	if got := ID(); got != appID {
		t.Errorf("ID() = %q, want %q", got, appID)
	}
}

func TestOutsideASandboxThereIsNoID(t *testing.T) {
	sandboxInfo(t, "")
	t.Setenv("FLATPAK_ID", "")
	if got := ID(); got != "" {
		t.Errorf("ID() = %q outside a Flatpak", got)
	}
}
