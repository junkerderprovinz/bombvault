package restic

import (
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// ReasonRepoLeft begins the failure of a backup whose local repository was gone
// from its folder when restic finished, while the folder was still there.
const ReasonRepoLeft = "backup failed: the storage location disappeared during the backup, and what it wrote may be in this folder on the computer's own disk"

// ReasonRepoGone is the failure of a backup whose local repository folder was
// gone when restic finished, as a drive letter that went away leaves it.
// Nothing was written in its place.
const ReasonRepoGone = "backup failed: the storage location went away during the backup"

// ErrRepoLeft is the failure of either backup.
var ErrRepoLeft = errors.New(ReasonRepoLeft)

// repoLeftErr names the folder, which is the one place to look for what the
// backup wrote, so its message reaches the run record whole. gone is a folder
// that went away with the repository.
type repoLeftErr struct {
	dir  string
	gone bool
}

func (e *repoLeftErr) Error() string {
	if e.gone {
		return ReasonRepoGone
	}
	return ReasonRepoLeft + ": " + e.dir
}

func (e *repoLeftErr) Is(target error) bool { return target == ErrRepoLeft }

// RunReason is the message as the run record keeps it.
func (e *repoLeftErr) RunReason() string { return e.Error() }

// watchRepo notes which file the config of the local repository in args is
// before a backup writes there. A drive pulled during the run leaves its mount
// point behind as an empty folder on the system disk, restic writes on into it
// and reports success, so only the config tells the two apart afterwards. The
// returned check answers ErrRepoLeft when the config is no longer the same
// file.
func watchRepo(args []string) func() error {
	i := slices.Index(args, "-r")
	if i < 0 || i+1 >= len(args) || IsRemoteRepo(args[i+1]) {
		return func() error { return nil }
	}
	dir := hostfs.Native(args[i+1])
	before, err := os.Stat(filepath.Join(dir, "config"))
	if err != nil {
		return func() error { return nil }
	}
	return func() error {
		after, err := os.Stat(filepath.Join(dir, "config"))
		if err == nil && os.SameFile(before, after) {
			return nil
		}
		_, err = os.Stat(dir)
		return &repoLeftErr{dir: dir, gone: err != nil}
	}
}
