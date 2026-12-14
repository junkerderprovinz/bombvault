package vault

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// lockedFile is a file in a folder that denies its owner the right to delete
// what lies in it.
func lockedFile(t *testing.T) string {
	t.Helper()
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("an administrator holds the backup privilege, which deletes past any list")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "canary")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	u := user.User.Sid.String()
	// DELETE and FILE_DELETE_CHILD are denied, which together are what removing a file takes.
	sd, err := windows.SecurityDescriptorFromString("D:P(D;OICI;0x10040;;;" + u + ")(A;OICI;FA;;;" + u + ")")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{f, dir} {
		if err := windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		open, _ := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + u + ")")
		d, _, _ := open.DACL()
		_ = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, d, nil)
		_ = windows.SetNamedSecurityInfo(f, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, d, nil)
	})
	return f
}
