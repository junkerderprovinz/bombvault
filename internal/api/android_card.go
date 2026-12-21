package api

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
)

// errCardMissing refuses a place on a memory card or stick that is not in the
// phone, before restic would take the empty folder for a lost repository.
var errCardMissing = errors.New("the card or stick that holds this place is not in the phone")

// codeCardMissing is the code a refusal by errCardMissing carries.
const codeCardMissing = "card-missing"

// cardFolder reads loc as a folder on a memory card or stick, a volume Android
// mounts beside the shared storage, as /storage/1234-ABCD lies beside
// /storage/emulated/0. volume is the root of that card.
func cardFolder(storage, loc string) (folder, volume string, ok bool) {
	emulated := path.Dir(storage)
	if storage == "" || path.Base(emulated) != "emulated" {
		return "", "", false
	}
	folder = path.Clean(filepath.ToSlash(strings.TrimSpace(loc)))
	rest, found := strings.CutPrefix(folder, path.Dir(emulated)+"/")
	name, _, _ := strings.Cut(rest, "/")
	if !found || name == "emulated" || name == "self" {
		return "", "", false
	}
	return folder, path.Dir(emulated) + "/" + name, true
}

// cardRepo is the repository at folder, or errCardMissing while the card
// volume is out of the phone.
func cardRepo(folder, volume string) (string, error) {
	if _, err := os.Stat(hostfs.Native(volume)); err != nil { //nolint:gosec // G703: volume is a card this phone mounts
		return "", errCardMissing
	}
	return folder, nil
}
