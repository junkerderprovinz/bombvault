//go:build linux

package androidapps

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

const selinuxLabel = "security.selinux"

// copyOwner gives f the owner and the security label of the file at path, whose
// info is given.
func copyOwner(f *os.File, path string, info os.FileInfo) error {
	st := info.Sys().(*syscall.Stat_t)
	if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	label := make([]byte, 256)
	n, err := unix.Getxattr(path, selinuxLabel, label)
	if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.ENOTSUP) {
		return nil
	}
	if err != nil {
		return err
	}
	return unix.Fsetxattr(int(f.Fd()), selinuxLabel, label[:n], 0)
}
