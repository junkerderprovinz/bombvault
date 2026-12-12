package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A restore of C:\Users brings its access list along, which lets an ordinary
// user only read the folder. The probe created it, so it hands the folder back
// to itself before the sandbox goes.
func TestTheSandboxHandsAFolderWithTheAccessListOfUsersBackToItsOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bombvault-probe-1")
	locked := filepath.Join(dir, "C", "Users")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;;0x1200a9;;;BU)(A;;0x1200a9;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(locked, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if err := loosenSandbox(dir); err != nil {
		t.Fatalf("loosen: %v", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	got, err := windows.GetNamedSecurityInfo(locked, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if want := "(A;;FA;;;" + user.User.Sid.String() + ")"; !strings.Contains(got.String(), want) || strings.Contains(got.String(), ";;;BU)") {
		t.Errorf("access list after loosen = %s, want %s and no entry for Users", got.String(), want)
	}
}
