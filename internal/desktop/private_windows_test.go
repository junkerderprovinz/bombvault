package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"golang.org/x/sys/windows"
)

// programData is the access list Windows gives C:\ProgramData: Users may read
// what lies below it and create files and folders in it.
const programData = "D:PAI(A;OICIIO;GA;;;CO)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)(A;CI;DCLCRPCR;;;BU)"

// dataPaths are the folders of a desktop instance below a parent that carries
// the access list of ProgramData.
func dataPaths(t *testing.T) config.NativePaths {
	t.Helper()
	parent := t.TempDir()
	giveDACL(t, parent, programData)
	data := filepath.Join(parent, "BombVault Desktop")
	return config.NativePaths{DataDir: data, KeyFile: filepath.Join(data, "app.key")}
}

// othersMayReach fails when anybody but the user, SYSTEM and the
// Administrators has an entry on p.
func othersMayReach(t *testing.T, p string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("%s has no access list: %v", p, err)
	}
	allowed := folderOwners(currentUser(t))
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if sid := aceSID(ace); !allowedSID(sid, allowed) {
			t.Errorf("%s may reach %s", sid, p)
		}
	}
}

func TestTheDataFolderAndTheKeyAreTheUsersAloneUnderProgramData(t *testing.T) {
	paths := dataPaths(t)
	if err := PrepareFolders(paths); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.KeyFile, []byte("sealed"), 0o600); err != nil {
		t.Fatal(err)
	}
	othersMayReach(t, paths.DataDir)
	othersMayReach(t, paths.KeyFile)
}

func TestTheToolFolderInsideTheDataFolderPassesEveryStart(t *testing.T) {
	data := filepath.Join(t.TempDir(), "Data")
	paths := config.NativePaths{DataDir: data, KeyFile: filepath.Join(data, "app.key")}
	bin := filepath.Join(data, "bin")
	packed := packedTools(t, "restic", "rclone")

	// Unpacking first closes the tool folder before the data folder around it.
	if _, err := UnpackTools(packed, bin); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := PrepareFolders(paths); err != nil {
			t.Fatal(err)
		}
		if _, err := UnpackTools(packed, bin); err != nil {
			t.Fatal(err)
		}
	}
	othersMayReach(t, data)
	othersMayReach(t, bin)
	othersMayReach(t, filepath.Join(bin, exeName("restic")))
}

func TestADataFolderOfTheUserIsClosedInPlaceWithItsFiles(t *testing.T) {
	paths := dataPaths(t)
	db := filepath.Join(paths.DataDir, "bombvault.sqlite")
	if err := os.MkdirAll(filepath.Join(paths.DataDir, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{paths.KeyFile: "sealed", db: "rows", filepath.Join(paths.DataDir, "logs", "desktop.log"): "lines"} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// A file with an access list of its own keeps it when the folder changes.
	giveDACL(t, filepath.Join(paths.DataDir, "logs", "desktop.log"), "D:P(A;;FA;;;"+currentUser(t).String()+")(A;;FR;;;BU)")

	if err := PrepareFolders(paths); err != nil {
		t.Fatal(err)
	}

	for p, want := range map[string]string{paths.KeyFile: "sealed", db: "rows"} {
		if got, err := os.ReadFile(p); err != nil || string(got) != want { //nolint:gosec // G304: the test's own file
			t.Errorf("%s holds %q, %v after the move, want %q", p, got, err, want)
		}
		othersMayReach(t, p)
	}
	othersMayReach(t, filepath.Join(paths.DataDir, "logs", "desktop.log"))
}

func TestADataFolderHoldingAFileOfSomeoneElseIsRefused(t *testing.T) {
	paths := dataPaths(t)
	planted := filepath.Join(paths.DataDir, "bombvault.sqlite")
	if err := os.MkdirAll(paths.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(planted, []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev := ownedHere
	ownedHere = func(p string, fi os.FileInfo) bool { return p != planted && prev(p, fi) }
	t.Cleanup(func() { ownedHere = prev })

	if err := PrepareFolders(paths); !errors.Is(err, errFolderShared) {
		t.Fatalf("PrepareFolders = %v, want the folder refused", err)
	}
}

func TestADataFolderWithALinkInsideIsRefused(t *testing.T) {
	paths := dataPaths(t)
	if err := os.MkdirAll(paths.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	junction(t, filepath.Join(paths.DataDir, "webview"), t.TempDir())

	if err := PrepareFolders(paths); !errors.Is(err, errFolderShared) {
		t.Fatalf("PrepareFolders = %v, want the folder refused", err)
	}
}

// junction plants a junction at link that leads to target.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // G204: both paths are the test's own
		t.Fatalf("mklink: %v: %s", err, out)
	}
}
