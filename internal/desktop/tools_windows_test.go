package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// setDACL gives dir the access list the SDDL string sddl describes, with no
// entries inherited from its parent.
func setDACL(t *testing.T, dir, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func currentUser(t *testing.T) *windows.SID {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid
}

func TestTheToolFolderIsMadeForThisUserAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil {
		t.Fatal(err)
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		t.Error("the folder takes entries from its parent")
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	allowed := toolOwners(currentUser(t))
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		sid := aceSID(ace)
		if !allowedSID(sid, allowed) {
			t.Errorf("%s may reach the folder", sid)
		}
	}
}

func TestAToolFolderOtherUsersMayChangeIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	setDACL(t, dir, "D:P(A;OICI;FA;;;"+currentUser(t).String()+")(A;OICI;0x1301bf;;;BU)")

	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); !errors.Is(err, errToolDirShared) {
		t.Fatalf("UnpackTools = %v, want the folder refused", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) > 0 {
		t.Errorf("a refused folder got %s", entries[0].Name())
	}
}

func TestAToolFolderOfAnotherOwnerIsRefused(t *testing.T) {
	user := currentUser(t)
	for sddl, want := range map[string]error{
		"O:BUD:P(A;OICI;FA;;;SY)":                       errToolDirShared,
		"O:" + user.String() + "D:P(A;OICI;FA;;;BA)":    nil,
		"O:SYD:P(A;OICI;FA;;;" + user.String() + ")":    nil,
		"O:BAD:P(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)": nil,
		"O:BAD:P(A;OICI;FA;;;SY)(A;IO;GA;;;WD)":         errToolDirShared,
		"O:BA":                                          errToolDirShared,
	} {
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			t.Fatal(err)
		}
		if err := judgeToolDir(sd, user); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", sddl, err, want)
		}
	}
}
