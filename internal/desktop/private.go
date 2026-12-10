package desktop

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

// errFolderShared refuses a folder that someone other than the user BombVault
// runs as could read or change.
var errFolderShared = errors.New("someone else on this computer can open or change this folder")

// ownedHere reports whether the user BombVault runs as, or on Windows SYSTEM
// or the Administrators, own the file at path.
var ownedHere = ownFile

// PrepareFolders makes the data folder and the folder of the key private to
// the user BombVault runs as. A folder of theirs that still stands open to
// others is closed where it lies, files and all.
func PrepareFolders(paths config.NativePaths) error {
	for _, dir := range []string{paths.DataDir, filepath.Dir(paths.KeyFile)} {
		if err := privateDir(dir); err != nil {
			if errors.Is(err, errFolderShared) {
				return fmt.Errorf("%s: %w, so BombVault won't keep its data there. Move the folder somewhere else, or ask an administrator to, and start BombVault again", dir, err)
			}
			return err
		}
	}
	return nil
}
