package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// privateDir creates dir for the current user, SYSTEM and Administrators
// alone, with nothing inherited. A dir one of them owns that lets anybody
// else in is closed the same way, unless something in it belongs to someone
// else or leads elsewhere.
func privateDir(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	u := user.String()
	want, err := windows.SecurityDescriptorFromString("O:" + u + "D:P(A;OICI;FA;;;" + u + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: want}
	if err := windows.CreateDirectory(name, sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errFolderShared
	}
	got, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	allowed := folderOwners(user)
	if !ownedBy(got, allowed) {
		return errFolderShared
	}
	if closed(got, allowed) {
		return nil
	}
	dacl, _, err := want.DACL()
	if err != nil {
		return err
	}
	return closeDir(dir, dacl, allowed)
}

// closeDir gives dir the access list dacl and checks everything in it, since
// others could put files there while it stood open. Setting the list hands it
// down to every entry that only inherits; an entry with a list of its own
// that lets others in gets dacl too.
func closeDir(dir string, dacl *windows.ACL, allowed []*windows.SID) error {
	if err := setDACL(dir, dacl); err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if (!fi.IsDir() && !fi.Mode().IsRegular()) || !ownedHere(p, fi) {
			return errFolderShared
		}
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			return err
		}
		if own, _, err := sd.DACL(); err == nil && onlyFor(own, allowed) {
			return nil
		}
		return setDACL(p, dacl)
	})
}

func setDACL(p string, dacl *windows.ACL) error {
	return windows.SetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// ownedBy reports whether one of allowed owns what sd describes.
func ownedBy(sd *windows.SECURITY_DESCRIPTOR, allowed []*windows.SID) bool {
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && allowedSID(owner, allowed)
}

// closed reports whether sd lets nobody but allowed in and takes nothing from
// the folder above.
func closed(sd *windows.SECURITY_DESCRIPTOR, allowed []*windows.SID) bool {
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return false
	}
	dacl, _, err := sd.DACL()
	return err == nil && onlyFor(dacl, allowed)
}

// onlyFor reports whether dacl grants nothing to anybody but allowed. Without
// an access list everybody may do everything.
func onlyFor(dacl *windows.ACL, allowed []*windows.SID) bool {
	if dacl == nil {
		return false
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return false
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			if !allowedSID(aceSID(ace), allowed) {
				return false
			}
		default:
			return false
		}
	}
	return true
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
	return err == nil && owner != nil && allowedSID(owner, folderOwners(user))
}

func currentUserSID() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

// folderOwners are who may own and open the folders BombVault keeps to itself.
func folderOwners(user *windows.SID) []*windows.SID {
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
