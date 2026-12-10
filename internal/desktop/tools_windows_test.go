package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// giveDACL gives dir the access list the SDDL string sddl describes, with no
// entries inherited from its parent.
func giveDACL(t *testing.T, dir, sddl string) {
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
	othersMayReach(t, dir)
}

func TestAToolFolderOfTheUserThatOthersMayChangeIsClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	giveDACL(t, dir, "D:P(A;OICI;FA;;;"+currentUser(t).String()+")(A;OICI;0x1301bf;;;BU)")

	if _, err := UnpackTools(packedTools(t, "restic", "rclone"), dir); err != nil {
		t.Fatal(err)
	}
	othersMayReach(t, dir)
}

func TestAFolderIsJudgedByItsOwnerAndWhoMayOpenIt(t *testing.T) {
	user := currentUser(t).String()
	type verdict struct{ owned, closed bool }
	for sddl, want := range map[string]verdict{
		"O:BUD:P(A;OICI;FA;;;SY)":                       {false, true},
		"O:" + user + "D:P(A;OICI;FA;;;BA)":             {true, true},
		"O:SYD:P(A;OICI;FA;;;" + user + ")":             {true, true},
		"O:" + user + "D:(A;OICI;FA;;;" + user + ")":    {true, false},
		"O:BAD:P(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)": {true, false},
		"O:BAD:P(A;OICI;FA;;;SY)(A;IO;GA;;;WD)":         {true, false},
		"O:BAD:P(D;OICI;FA;;;WD)(A;OICI;FA;;;SY)":       {true, true},
		"O:BA": {true, false},
	} {
		sd, err := windows.SecurityDescriptorFromString(sddl)
		if err != nil {
			t.Fatal(err)
		}
		allowed := folderOwners(currentUser(t))
		if got := (verdict{ownedBy(sd, allowed), closed(sd, allowed)}); got != want {
			t.Errorf("%s: owned, closed = %v, want %v", sddl, got, want)
		}
	}
}
