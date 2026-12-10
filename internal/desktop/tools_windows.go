package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// writeRights are the rights on a folder that let someone put a program of
// their own in it, directly or by first making the folder theirs.
const writeRights = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA |
	0x40 | // FILE_DELETE_CHILD
	windows.FILE_WRITE_ATTRIBUTES | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER |
	windows.GENERIC_WRITE | windows.GENERIC_ALL

// makeToolDir creates dir for the current user, SYSTEM and Administrators
// alone, with nothing inherited, or checks that a dir already there is kept
// as closely.
func makeToolDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	u := user.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + u + "D:P(A;OICI;FA;;;" + u + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err := windows.CreateDirectory(name, sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return errors.Join(errToolDirShared, err)
	}
	got, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	return judgeToolDir(got, user)
}

// judgeToolDir refuses a folder owned by anyone but user, SYSTEM or the
// Administrators, or one that grants anybody else a right to write to it. An
// entry its files only inherit counts too, since the programs are its files.
func judgeToolDir(sd *windows.SECURITY_DESCRIPTOR, user *windows.SID) error {
	allowed := toolOwners(user)
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !allowedSID(owner, allowed) {
		return errToolDirShared
	}
	// Without an access list everybody may do everything.
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return errToolDirShared
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return err
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			if ace.Mask&writeRights != 0 && !allowedSID(aceSID(ace), allowed) {
				return errToolDirShared
			}
		default:
			return errToolDirShared
		}
	}
	return nil
}

// ownFile reports whether user, SYSTEM or the Administrators own the file at
// path.
func ownFile(path string, _ fs.FileInfo) bool {
	user, err := currentUserSID()
	if err != nil {
		return false
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && allowedSID(owner, toolOwners(user))
}

func currentUserSID() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

// toolOwners are who may own and change the folder of the programs.
func toolOwners(user *windows.SID) []*windows.SID {
	owners := []*windows.SID{user}
	for _, known := range []windows.WELL_KNOWN_SID_TYPE{windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid} {
		if sid, err := windows.CreateWellKnownSid(known); err == nil {
			owners = append(owners, sid)
		}
	}
	return owners
}

func allowedSID(sid *windows.SID, allowed []*windows.SID) bool {
	for _, a := range allowed {
		if windows.EqualSid(sid, a) {
			return true
		}
	}
	return false
}

func aceSID(ace *windows.ACCESS_ALLOWED_ACE) *windows.SID {
	return (*windows.SID)(unsafe.Pointer(&ace.SidStart)) //nolint:gosec // G103: the SID starts at SidStart, as Windows lays the entry out
}
