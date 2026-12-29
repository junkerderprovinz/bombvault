package androidapps

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// section returns the lines that sit below the first line whose text is
// header, indented deeper than it.
func section(dump, header string) []string {
	lines := strings.Split(strings.ReplaceAll(dump, "\r\n", "\n"), "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) != header {
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " \t"))
		var out []string
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" || len(next)-len(strings.TrimLeft(next, " \t")) <= indent {
				break
			}
			out = append(out, strings.TrimSpace(next))
		}
		return out
	}
	return nil
}

// GrantedPermissions lists the runtime permissions the first user has
// granted, from the output of dumpsys package.
func GrantedPermissions(dump string) []string {
	var out []string
	for _, l := range section(dump, "runtime permissions:") {
		name, rest, ok := strings.Cut(l, ":")
		if ok && strings.Contains(rest, "granted=true") {
			out = append(out, name)
		}
	}
	return out
}

// RequestedPermissions lists the permissions the installed app declares in its
// manifest, from the output of dumpsys package.
func RequestedPermissions(dump string) []string {
	var out []string
	for _, l := range section(dump, "requested permissions:") {
		name, _, _ := strings.Cut(l, ":")
		out = append(out, name)
	}
	return out
}

type permissionFile struct {
	Package string   `json:"package"`
	Granted []string `json:"granted"`
	// SSAID is the app's device ID, recorded while root can read it.
	SSAID string `json:"ssaid,omitempty"`
}

const permissionsFile = "permissions.json"

func (e *Engine) note(format string, args ...any) {
	if e.Note != nil {
		e.Note(fmt.Sprintf(format, args...))
	}
}

func (e *Engine) backupPermissions(ctx context.Context, app App) (PartResult, error) {
	dump, err := e.Runner.Run(ctx, sysBin+"dumpsys", "package", app.Package)
	if err != nil {
		return PartResult{}, fmt.Errorf("%s: reading the permissions: %w", app.Package, err)
	}
	saved := permissionFile{Package: app.Package, Granted: GrantedPermissions(dump)}
	ssaid, err := e.readSSAID(ctx, app.Package)
	if err != nil {
		e.note("%s: the device ID could not be read: %v", displayName(app), err)
	}
	saved.SSAID = ssaid
	body, err := json.Marshal(saved)
	if err != nil {
		return PartResult{}, err
	}
	return e.backupScratchFile(ctx, filepath.Join(e.Scratch, "perms", app.Package), permissionsFile, body, Tags(app.Package, PartPermissions))
}

// backupScratchFile writes body to a file in dir, backs it up and removes it
// again, so nothing it holds stays on the phone outside the repository.
func (e *Engine) backupScratchFile(ctx context.Context, dir, name string, body []byte, tags []string) (PartResult, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return PartResult{}, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, body, 0o600); err != nil { //nolint:gosec // G703: file lies in the folder made above
		return PartResult{}, err
	}
	res, err := e.Repo.Backup(ctx, []string{file}, tags, nil)
	if err != nil {
		return PartResult{}, err
	}
	return PartResult{Snapshot: res.SnapshotID, Bytes: res.Bytes}, nil
}

// restoreScratchFile returns the content of the file called name in a snapshot.
func (e *Engine) restoreScratchFile(ctx context.Context, snapshot, name string) ([]byte, error) {
	var body []byte
	err := e.withRestored(ctx, snapshot, name, func(file string) (err error) {
		body, err = os.ReadFile(file) //nolint:gosec // G304: a file this restore just wrote into its own folder
		return err
	})
	return body, err
}

// withRestored restores a snapshot into a scratch folder and hands use the
// path of the file called name in it.
func (e *Engine) withRestored(ctx context.Context, snapshot, name string, use func(file string) error) error {
	dir, err := os.MkdirTemp(e.Scratch, "restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // scratch space
	if err := e.Repo.Restore(ctx, snapshot, dir); err != nil {
		return err
	}
	var found string
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == name {
			found = p
		}
		return err
	})
	if err != nil {
		return err
	}
	if found == "" {
		return fmt.Errorf("the backup holds no %s", name)
	}
	return use(found)
}

// restorePermissions grants what the backup holds and the installed app
// declares, and notes the rest.
func (e *Engine) restorePermissions(ctx context.Context, app App, snapshot string) error {
	raw, err := e.restoreScratchFile(ctx, snapshot, permissionsFile)
	if err != nil {
		return fmt.Errorf("%s: restoring the permissions: %w", app.Package, err)
	}
	var saved permissionFile
	if err := json.Unmarshal(raw, &saved); err != nil {
		return fmt.Errorf("%s: reading the permissions: %w", app.Package, err)
	}
	if e.RestoreSSAID && saved.SSAID != "" {
		e.queueSSAID(ctx, app, saved.SSAID)
	}
	dump, err := e.Runner.Run(ctx, sysBin+"dumpsys", "package", app.Package)
	if err != nil {
		return fmt.Errorf("%s: reading the permissions the app declares: %w", app.Package, err)
	}
	declared := RequestedPermissions(dump)
	var skipped, refused []string
	for _, perm := range saved.Granted {
		if len(declared) > 0 && !containsString(declared, perm) {
			skipped = append(skipped, short(perm))
			continue
		}
		if _, err := e.Runner.Run(ctx, sysBin+"pm", "grant", app.Package, perm); err != nil {
			refused = append(refused, short(perm))
		}
	}
	label := displayName(app)
	if len(skipped) > 0 {
		e.note("%s: skipped permissions the installed app does not declare: %s", label, strings.Join(skipped, ", "))
	}
	if len(refused) > 0 {
		e.note("%s: the system did not grant: %s", label, strings.Join(refused, ", "))
	}
	return nil
}

func displayName(app App) string {
	if app.Label == "" {
		return app.Package
	}
	return app.Label
}

func short(perm string) string { return strings.TrimPrefix(perm, "android.permission.") }

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
