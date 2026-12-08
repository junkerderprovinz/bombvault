package hostfs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

func TestVirtualPutsTheDriveFirst(t *testing.T) {
	for native, want := range map[string]string{
		`C:\Users\x`:          "/C/Users/x",
		`c:\Users\x`:          "/C/Users/x",
		`C:/Users/x`:          "/C/Users/x",
		`C:\Users\..\x`:       "/C/x",
		`D:\`:                 "/D",
		`D:`:                  "/D",
		`\\?\C:\Users\x`:      "/C/Users/x",
		`Users\x`:             "Users/x",
		`\\server\share\x`:    "",
		`\\?\UNC\server\s\x`:  "",
		`\\.\C:\Users\x`:      "",
		`C:Users`:             "",
		`\Users\x`:            "",
		`C:\..\..\Windows\x`:  "/C/Windows/x",
		`C:\Users\x\`:         "/C/Users/x",
		`\\?\C:\Users\x\..\y`: "/C/Users/y",
		`\\?\C:`:              "/C",
	} {
		if got := hostfs.Virtual(native); got != want {
			t.Errorf("Virtual(%q) = %q, want %q", native, got, want)
		}
	}
}

func TestNativeTurnsTheFirstElementIntoTheDrive(t *testing.T) {
	for virtual, want := range map[string]string{
		"/C/Users/x": `C:\Users\x`,
		"/c/Users/x": `C:\Users\x`,
		"/D":         `D:\`,
		"/D/":        `D:\`,
		"Users/x":    "Users/x",
		`C:\Users`:   `C:\Users`,
		"/":          "/",
		"/host/user": "/host/user",
		"/ab/x":      "/ab/x",
		"//server/s": "//server/s",
	} {
		if got := hostfs.Native(virtual); got != want {
			t.Errorf("Native(%q) = %q, want %q", virtual, got, want)
		}
	}
}

func TestPathsSurviveTheRoundTrip(t *testing.T) {
	for _, native := range []string{`C:\Users\x`, `D:\`, `Z:\a b\c.txt`} {
		if got := hostfs.Native(hostfs.Virtual(native)); got != native {
			t.Errorf("Native(Virtual(%q)) = %q", native, got)
		}
	}
	for _, virtual := range []string{"/C/Users/x", "/D", "/Z/a b/c.txt", "rel/dir"} {
		if got := hostfs.Virtual(hostfs.Native(virtual)); got != virtual {
			t.Errorf("Virtual(Native(%q)) = %q", virtual, got)
		}
	}
}

func TestALongPathSurvivesTheRoundTrip(t *testing.T) {
	native := filepath.Join(t.TempDir(), strings.Repeat("a", 100), strings.Repeat("b", 100), strings.Repeat("c", 100))
	virtual := hostfs.Virtual(native)
	if got := hostfs.Native(virtual); !strings.EqualFold(got, native) {
		t.Fatalf("Native(Virtual(%q)) = %q", native, got)
	}
	if err := os.MkdirAll(hostfs.Native(virtual), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := hostfs.Virtual(`\\?\` + native); got != virtual {
		t.Errorf("the extended-length form gave %q, want %q", got, virtual)
	}
}

func TestTheVirtualRootListsTheDrives(t *testing.T) {
	system := strings.ToUpper(os.Getenv("SystemDrive")[:1])
	for _, root := range []string{"", "/"} {
		entries, err := hostfs.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, e := range entries {
			if len(e.Name()) != 1 || !e.IsDir() || !e.Type().IsDir() {
				t.Errorf("ReadDir(%q) listed %q, want a drive letter that is a directory", root, e.Name())
			}
			if e.Name() == system {
				found = true
				if _, err := e.Info(); err != nil {
					t.Errorf("Info of drive %s: %v", system, err)
				}
			}
		}
		if !found {
			t.Errorf("ReadDir(%q) left out the system drive %s", root, system)
		}
	}
}

func TestADriveListsItsFolders(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := hostfs.ReadDir(hostfs.Virtual(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "inside" {
		t.Fatalf("ReadDir(%q) = %v, want the one folder inside", hostfs.Virtual(dir), entries)
	}
}
