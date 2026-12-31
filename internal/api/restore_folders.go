package api

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/hostfs"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// restoreFolders is where a restore of each section into the restore folder
// lands, keyed by section.
func restoreFolders(s store.Settings) map[string]string {
	out := make(map[string]string, len(offsiteConfigDomains))
	for _, section := range offsiteConfigDomains {
		out[section] = s.RestoreFolderFor(section)
	}
	return out
}

// rejectInvalidRestoreFolders holds a section's own restore folder to what the
// shared one has to be: a relative path under the mount root.
func rejectInvalidRestoreFolders(in map[string]string, mountRoot, sourceRoot string) error {
	for section, folder := range in {
		if !slices.Contains(offsiteConfigDomains, section) {
			return fmt.Errorf("restoreFolderOverrides: %q is not a section", section)
		}
		folder = strings.TrimSpace(folder)
		if folder == "" {
			continue
		}
		if restic.IsRemoteRepo(folder) {
			return errRestoreFolderRemote
		}
		if err := localPathRefusal(mountRoot, sourceRoot, folder); err != nil {
			return err
		}
	}
	return nil
}

// applyRestoreFolders stores the submitted switch and the sections' own
// folders. An empty folder puts its section back on the shared one. v must
// have passed rejectInvalidRestoreFolders.
func applyRestoreFolders(cur *store.Settings, v settingsView) {
	if v.RestoreFolderPerSection != nil {
		cur.RestoreFolderPerSection = *v.RestoreFolderPerSection
	}
	if v.RestoreFolderOverrides == nil {
		return
	}
	own := make(map[string]string, len(v.RestoreFolderOverrides))
	for section, folder := range v.RestoreFolderOverrides {
		if folder = strings.TrimSpace(folder); folder != "" {
			own[section] = folder
		}
	}
	cur.SetOwnRestoreFolders(own)
}

// SettleRestoreFolder moves the restore folder of an existing installation
// beside its backups, see restoreBesideBackups.
func SettleRestoreFolder(st *store.Repo, mountRoot string) error {
	if _, err := st.MutateSettings(func(cur *store.Settings) error {
		restoreBesideBackups(cur, mountRoot)
		return nil
	}); err != nil {
		return fmt.Errorf("SettleRestoreFolder: %w", err)
	}
	return nil
}

// restoreBesideBackups gives an instance whose backups lie elsewhere a restore
// folder next to them. The default would otherwise make Unraid create a share
// for restored files alone. A folder somebody chose stays, and so does the
// default while store.ServerSectionRoot holds anything.
func restoreBesideBackups(cur *store.Settings, mountRoot string) {
	if cur.RestoreFolderChosen || cur.RestoreFolder != store.ServerRestoreFolder {
		return
	}
	if folder := folderBesideBackups(cur); folder != "" && serverFolderUnused(mountRoot) {
		cur.RestoreFolder = folder
	}
}

// folderBesideBackups is the folder "restore" next to the first section's
// repository outside store.ServerSectionRoot, "" when there is none.
func folderBesideBackups(cur *store.Settings) string {
	var homes []string
	for _, domain := range offsiteConfigDomains {
		if raw := strings.TrimSpace(domainPathRaw(domain, *cur)); raw != "" && !restic.IsRemoteRepo(raw) {
			homes = append(homes, path.Clean(raw))
		}
	}
	for _, home := range homes {
		parent := path.Dir(home)
		// A folder right below user or a disk is a share of its own on Unraid.
		if pathWithin(home, store.ServerSectionRoot) || !strings.Contains(parent, "/") {
			continue
		}
		folder := path.Join(parent, "restore")
		if !slices.ContainsFunc(homes, func(h string) bool { return pathWithin(folder, h) }) {
			return folder
		}
	}
	return ""
}

// serverFolderUnused reports whether store.ServerSectionRoot is missing or
// holds an empty restore folder at most.
func serverFolderUnused(mountRoot string) bool {
	inside := func(rel string) ([]os.DirEntry, bool) {
		entries, err := os.ReadDir(hostfs.Native(path.Join(mountRoot, rel)))
		return entries, err == nil || errors.Is(err, os.ErrNotExist)
	}
	entries, ok := inside(store.ServerSectionRoot)
	if !ok || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() != path.Base(store.ServerRestoreFolder) }) {
		return false
	}
	restored, ok := inside(store.ServerRestoreFolder)
	return ok && len(restored) == 0
}
