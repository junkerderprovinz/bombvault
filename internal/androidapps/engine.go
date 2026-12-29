package androidapps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Repo is the repository the parts go to. Every part is its own snapshot,
// found again by its tags.
type Repo interface {
	Backup(ctx context.Context, paths, tags, excludes []string) (Result, error)
	// Latest returns the newest snapshot that carries all of tags, or "".
	Latest(ctx context.Context, tags []string) (string, error)
	// Restore writes the snapshot below target. Restoring into "/" puts every
	// file back where it was backed up from.
	Restore(ctx context.Context, snapshot, target string) error
	// Replace is Restore into "/" that also removes the files the snapshot
	// does not hold from the folders it writes.
	Replace(ctx context.Context, snapshot string) error
	// Drop removes a snapshot.
	Drop(ctx context.Context, snapshot string) error
	// Extract writes what the snapshot holds straight into dir, without the
	// folders that led to it.
	Extract(ctx context.Context, snapshot, dir string) error
}

// Protector is a Repo that can mark a snapshot as one a keep rule spares. The
// snapshot may get a new id, which is returned.
type Protector interface {
	// SetProtected returns the new id of each of the snapshots.
	SetProtected(ctx context.Context, snapshots []string, on bool) (map[string]string, error)
}

// Result is what one backed up part left in the repository.
type Result struct {
	SnapshotID string
	Bytes      uint64
	// Files is nil when the repository did not say what it read.
	Files *FileCounts
}

// FileCounts are the files of a backup, Total of them, against the one before.
type FileCounts struct{ Total, New, Changed int64 }

// Engine backs up and restores apps.
type Engine struct {
	Runner  Runner
	Repo    Repo
	Storage string
	// RawStorage, when set, is where the files of Storage lie on the data
	// partition. App folders on shared storage are read and restored there.
	RawStorage string
	// Scratch holds the APKs of a restore until they are installed.
	Scratch string
	// Exists reports whether a path is there. Nil asks the file system.
	Exists func(string) bool
	// InstallDir, when set, is where a restore leaves the APKs of an app for
	// the Android app to install. A phone without root has no other way to
	// install them, and no app data can be restored there.
	InstallDir string
	// Handed is called once for each app whose APKs were left in InstallDir.
	Handed func()
	// Note receives what a restore skipped without failing, for the run log.
	Note func(string)
	// WifiStores are the files the saved Wi-Fi networks are read from. Nil
	// means the places Android keeps them.
	WifiStores []string
	// APK is the app the engine came with, which holds the helper for the
	// messages, calls, contacts and calendars.
	APK string
	// RecordsSocket, when set, is the address where the Android app reads and
	// adds the records in place of the helper, which needs root.
	RecordsSocket string
	// Accounts are the records a backup reads from the accounts on the phone
	// too, and not only what no sync brings back.
	Accounts []Part
	// SSAIDFile replaces the system's file of per-app device IDs.
	SSAIDFile string
	// RestoreSSAID makes a restore of permissions queue the device ID the
	// backup holds, for WriteSSAID.
	RestoreSSAID bool
	// Shizuku says the Android app can run commands as the shell user, which
	// grants permissions to an app on a phone without root.
	Shizuku bool

	ssaid []ssaidEntry
}

// PartResult is the outcome for one part of an app.
type PartResult struct {
	Part     Part   `json:"part"`
	Snapshot string `json:"snapshot,omitempty"`
	Bytes    uint64 `json:"bytes"`
	// Files is nil where nothing was counted, which includes the parts that
	// are one file the engine writes itself.
	Files *FileCounts `json:"-"`
	// Facts are what the snapshot says about the app.
	Facts Facts `json:"-"`
	// Skipped is a part the app does not have, such as media of an app that
	// never wrote any.
	Skipped bool `json:"skipped,omitempty"`
	// Unread is how many attachments of messages the phone lists and cannot
	// read any more, so the snapshot is without them.
	Unread int `json:"-"`
}

// Report is the outcome for one app.
type Report struct {
	Package string       `json:"package"`
	Parts   []PartResult `json:"parts"`
}

// Tags are the tags the snapshot of a part carries: one for the app and one
// for the part of it, which restic matches whole, so a keep rule on it ages
// that part alone.
func Tags(pkg string, part Part) []string {
	return []string{"app:" + pkg, "app:" + pkg + ":" + string(part)}
}

func (e *Engine) paths(app App, part Part) []string {
	if (part == PartExternal || part == PartMedia) && e.RawStorage != "" {
		return app.PartPaths(part, e.RawStorage)
	}
	return app.PartPaths(part, e.Storage)
}

func (e *Engine) exists(p string) bool {
	if e.Exists != nil {
		return e.Exists(p)
	}
	_, err := os.Stat(p)
	return err == nil
}

// stop ends the app and reports whether its alarms and jobs survived that. Only
// Android 13 and later know the gentle way, a forced stop cancels them until
// the app is opened again.
func (e *Engine) stop(ctx context.Context, app App) (gentle bool, err error) {
	if _, err := e.Runner.Run(ctx, sysBin+"am", "stop-app", app.Package); err == nil {
		return true, nil
	}
	return false, e.forceStop(ctx, app)
}

func (e *Engine) forceStop(ctx context.Context, app App) error {
	if _, err := e.Runner.Run(ctx, sysBin+"am", "force-stop", app.Package); err != nil {
		return fmt.Errorf("%s: stopping the app: %w", app.Package, err)
	}
	return nil
}

var errWritten = errors.New("written")

// writtenBetween is whether something below paths changed after from and until
// to, apart from excludes. Looking for the app's processes would miss one that
// has a name of its own or that ended again before the check. A file dated
// ahead of the clock would count as changed in every backup.
func writtenBetween(paths, excludes []string, from, to time.Time) bool {
	return slices.ContainsFunc(paths, func(root string) bool {
		return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if p == root && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return errWritten
			}
			if slices.Contains(excludes, filepath.ToSlash(p)) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := d.Info()
			if err != nil || info.ModTime().After(from) && !info.ModTime().After(to) {
				return errWritten
			}
			return nil
		}) != nil
	})
}

// BackupApp stops the app, so nothing writes while its files are read, and
// then backs up each part as a snapshot of its own. An app that a message woke
// up and that wrote meanwhile is stopped for good and the part is read again.
func (e *Engine) BackupApp(ctx context.Context, app App, parts []Part) (Report, error) {
	rep := Report{Package: app.Package}
	canWake := false
	if needsStop(parts) {
		var err error
		if canWake, err = e.stop(ctx, app); err != nil {
			return rep, err
		}
	}
	for _, part := range parts {
		if part == PartPermissions || slices.Contains(phoneParts, part) {
			var res PartResult
			var err error
			switch part {
			case PartPermissions:
				res, err = e.backupPermissions(ctx, app)
			case PartWifi:
				res, err = e.backupWifi(ctx)
			default:
				res, err = e.backupRecords(ctx, part)
			}
			if err != nil {
				return rep, fmt.Errorf("%s: backing up %s: %w", app.Package, part, err)
			}
			res.Part = part
			rep.Parts = append(rep.Parts, res)
			continue
		}
		var paths []string
		for _, p := range e.paths(app, part) {
			if e.exists(p) {
				paths = append(paths, p)
			}
		}
		if len(paths) == 0 {
			rep.Parts = append(rep.Parts, PartResult{Part: part, Skipped: true})
			continue
		}
		tags := tagsOf(app, part)
		excludes := cacheExcludes(paths, part)
		since := time.Now()
		res, err := e.Repo.Backup(ctx, paths, tags, excludes)
		if err == nil && canWake && needsStop([]Part{part}) && writtenBetween(paths, excludes, since, time.Now()) {
			canWake = false
			// The torn copy goes first, or the second read would count its files against
			// it, and a cancelled run must not leave it as the newest one.
			_ = e.Repo.Drop(context.WithoutCancel(ctx), res.SnapshotID)
			if err = e.forceStop(ctx, app); err == nil {
				res, err = e.Repo.Backup(ctx, paths, tags, excludes)
			}
		}
		if err != nil {
			return rep, fmt.Errorf("%s: backing up %s: %w", app.Package, part, err)
		}
		rep.Parts = append(rep.Parts, PartResult{Part: part, Snapshot: res.SnapshotID, Bytes: res.Bytes, Files: res.Files, Facts: FactsOf(tags)})
	}
	return rep, nil
}

// needsStop is whether parts include files an app writes while it runs. The
// APK files do not change under a running app.
func needsStop(parts []Part) bool {
	return slices.ContainsFunc(parts, func(p Part) bool {
		return p == PartData || p == PartDeviceData || p == PartExternal || p == PartMedia
	})
}

// cacheExcludes leaves out what an app rebuilds by itself. The lib link in a
// data folder points at the native libraries the install made.
func cacheExcludes(paths []string, part Part) []string {
	if part != PartData && part != PartDeviceData && part != PartExternal {
		return nil
	}
	var out []string
	for _, p := range paths {
		out = append(out, path.Join(p, "cache"), path.Join(p, "code_cache"), path.Join(p, "lib"))
	}
	return out
}

// RestoreApp puts parts of app back: it installs the APKs, stops the app,
// writes the data into place and gives it to the app's user again. It
// refuses before touching anything when a part has no backup.
func (e *Engine) RestoreApp(ctx context.Context, app App, parts []Part) error {
	if err := e.checkParts(app, parts); err != nil {
		return err
	}
	snaps := map[Part]string{}
	for _, part := range parts {
		id, err := e.Repo.Latest(ctx, Tags(app.Package, part))
		if err != nil {
			return fmt.Errorf("%s: looking for the %s backup: %w", app.Package, part, err)
		}
		if id == "" {
			return fmt.Errorf("%s: no backup of %s yet", app.Package, part)
		}
		snaps[part] = id
	}
	return e.RestoreAppFrom(ctx, app, snaps)
}

// RestoreAppFrom is RestoreApp for the given snapshot of each part, so an
// older version can be put back.
func (e *Engine) RestoreAppFrom(ctx context.Context, app App, snaps map[Part]string) error {
	var parts []Part
	for _, part := range append(slices.Clone(AllParts), phoneParts...) {
		if _, ok := snaps[part]; ok {
			parts = append(parts, part)
		}
	}
	if err := e.checkParts(app, parts); err != nil {
		return err
	}
	if e.InstallDir != "" && !OfPhone(app.Package) {
		return e.handOff(ctx, app, snaps[PartAPK], snaps[PartPermissions])
	}
	if id, ok := snaps[PartAPK]; ok {
		if err := e.install(ctx, app, id); err != nil {
			return err
		}
	} else if app.UID == 0 && needsStop(parts) {
		if _, there := e.installedUID(ctx, app); !there {
			return fmt.Errorf("%s: the app is not on the phone, restore the app itself with its data", app.Package)
		}
	}
	if needsStop(parts) || slices.Contains(parts, PartAPK) {
		if err := e.forceStop(ctx, app); err != nil {
			return err
		}
	}
	for _, part := range parts {
		switch part {
		case PartAPK:
			continue
		case PartPermissions:
			if err := e.restorePermissions(ctx, app, snaps[part]); err != nil {
				return err
			}
			continue
		case PartWifi:
			if err := e.restoreWifi(ctx, snaps[part]); err != nil {
				return err
			}
			continue
		case PartMessages, PartCalls, PartContacts, PartCalendar:
			if err := e.restoreRecords(ctx, part, snaps[part]); err != nil {
				return fmt.Errorf("%s: %w", displayName(app), err)
			}
			continue
		}
		if err := e.putBack(ctx, app, part, snaps[part]); err != nil {
			return fmt.Errorf("%s: restoring %s: %w", app.Package, part, err)
		}
		uid := e.uid(ctx, app)
		owner := fmt.Sprintf("%d:%d", uid, uid)
		external := part == PartExternal || part == PartMedia
		if external {
			// Shared storage hands out the group itself, so only the owner follows a new install.
			owner = strconv.Itoa(uid)
		}
		for _, p := range e.paths(app, part) {
			if external && !e.exists(p) {
				continue
			}
			if _, err := e.Runner.Run(ctx, sysBin+"chown", "-R", owner, p); err != nil {
				return fmt.Errorf("%s: giving %s to the app: %w", app.Package, part, err)
			}
			// Without -D Android skips private app data, whose labels carry the user id
			// of the app, and a newly installed app could not read its own files.
			if _, err := e.Runner.Run(ctx, sysBin+"restorecon", "-RD", p); err != nil {
				return fmt.Errorf("%s: resetting the security labels of %s: %w", app.Package, part, err)
			}
		}
	}
	return nil
}

// putBack writes the files of a part where they came from. The private data ends
// up exactly as it was backed up, since a database next to the journal of a
// newer one is broken. The shared folders keep what came later, such as photos.
func (e *Engine) putBack(ctx context.Context, app App, part Part, snapshot string) error {
	if part != PartData && part != PartDeviceData {
		return e.Repo.Restore(ctx, snapshot, "/")
	}
	// The backup leaves out the link the install made to the native libraries.
	links := map[string]string{}
	for _, p := range e.paths(app, part) {
		lib := path.Join(p, "lib")
		if to, err := os.Readlink(lib); err == nil {
			links[lib] = to
		}
	}
	err := e.Repo.Replace(ctx, snapshot)
	// Also after a failure, since the next attempt would find no link to keep.
	for lib, to := range links {
		if linkErr := os.Symlink(to, lib); linkErr != nil && !errors.Is(linkErr, fs.ErrExist) {
			err = errors.Join(err, linkErr)
		}
	}
	return err
}

// folderOf names the folder a part is written to when it goes into a folder of
// the person instead of back into the app. A part without one has no files.
var folderOf = map[Part]string{PartAPK: "app", PartData: "data", PartDeviceData: "protected", PartExternal: "shared", PartMedia: "media"}

// ExtractApp writes the files of the given snapshots into a folder of the app
// below dir. It leaves the app itself alone and so needs no root.
func (e *Engine) ExtractApp(ctx context.Context, app App, snaps map[Part]string, dir string) error {
	if err := checkPackage(app.Package); err != nil {
		return err
	}
	for _, part := range AllParts {
		snap, folder := snaps[part], folderOf[part]
		if snap == "" || folder == "" {
			continue
		}
		if err := e.Repo.Extract(ctx, snap, path.Join(dir, app.Package, folder)); err != nil {
			return fmt.Errorf("%s: restoring %s: %w", app.Package, part, err)
		}
	}
	return nil
}

// checkPackage refuses a name that would lead out of the folder it names.
func checkPackage(pkg string) error {
	if pkg == "" || filepath.Base(pkg) != pkg || pkg == ".." {
		return fmt.Errorf("%q is no package name", pkg)
	}
	return nil
}

// checkParts refuses parts a restore without root cannot put back. The Android
// app grants permissions when it has Shizuku and adds records when it listens.
func (e *Engine) checkParts(app App, parts []Part) error {
	if e.InstallDir == "" {
		return nil
	}
	for _, p := range parts {
		if p == PartAPK || p == PartPermissions && e.Shizuku || slices.Contains(RecordParts, p) && e.RecordsSocket != "" {
			continue
		}
		return fmt.Errorf("%s: restoring %s needs root", app.Package, p)
	}
	return nil
}

// handOff restores the APKs of a snapshot into a folder of the Android app,
// which installs them through the system installer, and lists the permissions
// of a permissions snapshot for it to grant. The request file comes last, so
// the app never reads a half written folder.
func (e *Engine) handOff(ctx context.Context, app App, snapshot, permissions string) error {
	if err := checkPackage(app.Package); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(e.Scratch, "apk-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // scratch space
	var apks, grants []string
	if snapshot != "" {
		if err := e.Repo.Restore(ctx, snapshot, tmp); err != nil {
			return fmt.Errorf("%s: restoring the APKs: %w", app.Package, err)
		}
		err = filepath.WalkDir(tmp, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".apk") {
				apks = append(apks, p)
			}
			return err
		})
		if err != nil {
			return err
		}
		if len(apks) == 0 {
			return fmt.Errorf("%s: the APK backup holds no APK", app.Package)
		}
	}
	if permissions != "" {
		raw, err := e.restoreScratchFile(ctx, permissions, permissionsFile)
		if err != nil {
			return fmt.Errorf("%s: restoring the permissions: %w", app.Package, err)
		}
		var saved permissionFile
		if err := json.Unmarshal(raw, &saved); err != nil {
			return fmt.Errorf("%s: reading the permissions: %w", app.Package, err)
		}
		grants = saved.Granted
	}
	dir := filepath.Join(e.InstallDir, app.Package)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names := make([]string, 0, len(apks))
	for _, apk := range apks {
		name := filepath.Base(apk)
		if err := os.Rename(apk, filepath.Join(dir, name)); err != nil {
			return err
		}
		names = append(names, name)
	}
	body, err := json.Marshal(map[string]any{"package": app.Package, "label": app.Label, "files": names, "grants": grants})
	if err != nil {
		return err
	}
	pending := filepath.Join(dir, "request.json.new")
	if err := os.WriteFile(pending, body, 0o600); err != nil {
		return err
	}
	if err := os.Rename(pending, filepath.Join(dir, "request.json")); err != nil {
		return err
	}
	if e.Handed != nil && !e.Shizuku {
		e.Handed()
	}
	return nil
}

// sysBin is where Android keeps the tools the engine runs. They are started by
// absolute path because a lookup on PATH is killed by seccomp on Android 10
// and 11.
const sysBin = "/system/bin/"

var sessionRe = regexp.MustCompile(`\[(\d+)\]`)

// install restores the APKs of a snapshot into the scratch folder and
// installs them as one session, so split APKs belong together.
func (e *Engine) install(ctx context.Context, app App, snapshot string) error {
	dir, err := os.MkdirTemp(e.Scratch, "apk-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	if err := e.Repo.Restore(ctx, snapshot, dir); err != nil {
		return fmt.Errorf("%s: restoring the APKs: %w", app.Package, err)
	}
	var apks []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".apk") {
			apks = append(apks, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	if len(apks) == 0 {
		return fmt.Errorf("%s: the APK backup holds no APK", app.Package)
	}
	create := []string{"install-create", "-r", "-d"}
	if app.Installer != "" {
		create = append(create, "-i", app.Installer)
	}
	out, err := e.Runner.Run(ctx, sysBin+"pm", create...)
	if err != nil {
		return fmt.Errorf("%s: starting the install: %w", app.Package, err)
	}
	m := sessionRe.FindStringSubmatch(out)
	if m == nil {
		return fmt.Errorf("%s: the install did not start: %s", app.Package, out)
	}
	session := m[1]
	for _, apk := range apks {
		fi, err := os.Stat(apk)
		if err != nil {
			return e.abandon(ctx, session, err)
		}
		if _, err := e.Runner.Run(ctx, sysBin+"pm", "install-write", "-S", strconv.FormatInt(fi.Size(), 10), session, filepath.Base(apk), apk); err != nil {
			return e.abandon(ctx, session, fmt.Errorf("%s: writing %s: %w", app.Package, filepath.Base(apk), err))
		}
	}
	out, err = e.Runner.Run(ctx, sysBin+"pm", "install-commit", session)
	if err != nil {
		return fmt.Errorf("%s: installing: %w", app.Package, err)
	}
	if !strings.HasPrefix(out, "Success") {
		return fmt.Errorf("%s: installing: %s", app.Package, out)
	}
	return nil
}

func (e *Engine) abandon(ctx context.Context, session string, cause error) error {
	_, _ = e.Runner.Run(ctx, sysBin+"pm", "install-abandon", session)
	return cause
}

var uidRe = regexp.MustCompile(`uid:(\d+)`)

// uid is the user id the app runs under now. A reinstall may have given it a
// new one, so the system's answer outranks the list's.
func (e *Engine) uid(ctx context.Context, app App) int {
	uid, _ := e.installedUID(ctx, app)
	return uid
}

// installedUID is the user id of the installed app, the listed one when the
// system gives none, and whether the app is installed at all.
func (e *Engine) installedUID(ctx context.Context, app App) (int, bool) {
	out, err := e.Runner.Run(ctx, sysBin+"pm", "list", "packages", "-U", app.Package)
	if err != nil {
		return app.UID, false
	}
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "package:"+app.Package+" ") {
			continue
		}
		if m := uidRe.FindStringSubmatch(line); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil {
				return n, true
			}
		}
		return app.UID, true
	}
	return app.UID, false
}

// ErrNoRoot is what the engine reports when a run asks for more than a phone
// without root can do.
var ErrNoRoot = errors.New("data, permissions and Wi-Fi need root")
