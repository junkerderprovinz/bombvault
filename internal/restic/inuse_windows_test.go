package restic

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"golang.org/x/sys/windows"
)

// restic quotes Windows, so the reason for a file another program holds open
// comes in the language of the system, behind the long path prefix.
func TestAFileHeldOpenIsNamedByItsPath(t *testing.T) {
	var e restoreJSONError
	e.MessageType, e.During, e.Item = "error", "archival", `C:\Users\Anna\src\locked.db`
	e.Error.Message = `open \\?\C:\Users\Anna\src\locked.db: ` + windows.ERROR_SHARING_VIOLATION.Error()
	line, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	inUse, rest := FilesInUse(unreadableItems(string(line)))
	if !slices.Equal(inUse, []string{"/C/Users/Anna/src/locked.db"}) || rest != "" {
		t.Fatalf("in use %q, rest %q", inUse, rest)
	}
}

func TestABackupNamesTheFileAnotherProgramHoldsOpen(t *testing.T) {
	needsRestic(t)
	repo := newRepo(t)
	src := t.TempDir()
	locked := filepath.Join(src, "locked.db")
	if err := os.WriteFile(locked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	name, err := windows.UTF16PtrFromString(locked)
	if err != nil {
		t.Fatal(err)
	}
	// Held for writing and shared with nobody, as a database keeps its file.
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck // the test's own handle

	sum, err := Restic{Bin: "restic"}.Backup(context.Background(), repo, []string{src}, nil, Mode{})
	if err != nil {
		t.Fatal(err)
	}
	inUse, rest := FilesInUse(sum.Unreadable)
	if want := hostfs.Virtual(locked); !slices.Equal(inUse, []string{want}) || rest != "" {
		t.Fatalf("unreadable = %q, want only %s named as in use", sum.Unreadable, want)
	}
}
