package api

import (
	"context"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// What the import preview says about the backup key a file brings.
const (
	importKeySame    = "same"
	importKeyReplace = "replace"
)

// exportBackupKey puts this install's backup key into a password-locked
// export. A node's backups are under a key home keeps, so it leaves it out, and
// so does an install whose key does not open.
func (h *Handler) exportBackupKey(exp *settingsExport) {
	if h.cfg.Mode == config.ModeNode {
		return
	}
	if key, err := h.svc.backupKey(); err == nil {
		exp.BackupKey = key
	}
}

// importBackupKey says whether the file's backup key is the one this install
// backs up under, "" when the file brings none.
func (h *Handler) importBackupKey(exp settingsExport) string {
	if exp.BackupKey == "" || h.cfg.Mode == config.ModeNode {
		return ""
	}
	if key, err := h.svc.backupKey(); err == nil && key == exp.BackupKey {
		return importKeySame
	}
	return importKeyReplace
}

// settingsKeySession is the emergency a file's backup key opens: the places the
// file names, tried with the file's own sign-in.
func settingsKeySession(exp settingsExport) *emergencySession {
	sess := &emergencySession{
		source: store.KeyFromKit, backupKey: exp.BackupKey, sealingKey: exp.BackupKey, places: []emergencyPlace{},
	}
	if exp.Credentials != nil {
		sess.creds = exp.Credentials.Cloud
	}
	var seen []string
	add := func(place string) {
		place = strings.TrimSpace(place)
		if place == "" || slices.Contains(seen, place) {
			return
		}
		seen = append(seen, place)
		loc := kitLocation{Kind: kitLocal, Location: place, Folder: place}
		if restic.IsRemoteRepo(place) {
			loc.Kind, loc.Folder = kitOffsite, ""
		}
		sess.places = append(sess.places, emergencyPlace{kitLocation: loc})
	}
	s := exp.Settings
	for _, place := range []string{
		s.ContainersPath, s.VMsPath, s.FlashPath, s.ConfigPath, s.FilesPath, s.ZFSPath,
		s.ContainersOffsite, s.VMsOffsite, s.FlashOffsite, s.ConfigOffsite, s.FilesOffsite, s.ZFSOffsite,
	} {
		add(place)
	}
	for _, list := range [][]offsiteTargetView{exp.OffsiteTargets, exp.NamedRepos, exp.Destinations} {
		for _, t := range list {
			add(t.Repo)
		}
	}
	return sess
}

// checkImportedBackupKey decides before anything is written whether the file's
// backup key may be taken over, by the rules of an emergency. It returns the
// session to adopt afterwards, nil when the file brings no different key.
func (h *Handler) checkImportedBackupKey(ctx context.Context, exp settingsExport) (*emergencySession, error) {
	if h.importBackupKey(exp) != importKeyReplace {
		return nil, nil
	}
	if !foreignKeyRe.MatchString(exp.BackupKey) {
		return nil, &importProblem{code: "import-unreadable", msg: "damaged settings file: the backup key in it is not valid"}
	}
	sess := settingsKeySession(exp)
	if err := h.svc.probePlaces(ctx, sess, true); err != nil {
		return nil, err
	}
	if err := h.svc.adoptionRefusal(sess, h.svc.BackupInProgress()); err != nil {
		return nil, &importProblem{code: emergencyCode(err), msg: err.Error()}
	}
	return sess, nil
}
