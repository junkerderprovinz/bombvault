// Package androidapps backs up and restores the apps of an Android phone: their
// APKs, their data folders and what they keep on shared storage, and with them
// the messages, calls, contacts, calendars and Wi-Fi networks of the phone.
// Everything that touches the system goes through a Runner and everything that
// touches the repository through a Repo, so the order of the steps can be
// tested without a phone.
package androidapps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// App is one installed app as the Android app lists it in apps.json.
type App struct {
	Package                string   `json:"package"`
	Label                  string   `json:"label"`
	VersionName            string   `json:"versionName"`
	VersionCode            int64    `json:"versionCode"`
	UID                    int      `json:"uid"`
	System                 bool     `json:"system"`
	APKs                   []string `json:"apks"`
	DataDir                string   `json:"dataDir"`
	DeviceProtectedDataDir string   `json:"deviceProtectedDataDir"`
	Icon                   string   `json:"icon"`
	// UpdatedAt and InstalledAt are Unix milliseconds, zero when the phone
	// did not say.
	UpdatedAt   int64 `json:"lastUpdateTime"`
	InstalledAt int64 `json:"firstInstallTime"`
	// MinSDK is the oldest Android the app runs on.
	MinSDK int `json:"minSdk"`
	// Installer is the app that installed it, such as a store, empty when the
	// phone does not know.
	Installer string `json:"installer"`
}

// Part is one piece of an app that can be backed up on its own.
type Part string

const (
	PartAPK        Part = "apk"
	PartData       Part = "data"
	PartDeviceData Part = "devdata"
	PartExternal   Part = "extdata"
	PartMedia      Part = "media"
	// PartPermissions is the runtime permissions the app was granted.
	PartPermissions Part = "perms"
	// PartWifi is the phone's saved Wi-Fi networks, kept under WifiPackage.
	PartWifi Part = "wifi"
	// The text messages, the call log, the contacts and the calendars of the
	// phone.
	PartMessages Part = "sms"
	PartCalls    Part = "calls"
	PartContacts Part = "contacts"
	PartCalendar Part = "calendar"
)

// AllParts lists the parts in the order a restore needs them: the app has to
// exist before its data is put back.
var AllParts = []Part{PartAPK, PartData, PartDeviceData, PartExternal, PartMedia, PartPermissions}

// ParseParts turns names into parts, each once, in restore order.
func ParseParts(names []string) ([]Part, error) {
	if len(names) == 0 {
		return nil, errors.New("pick at least one part")
	}
	var out []Part
	for _, n := range names {
		if !slices.Contains(AllParts, Part(n)) {
			return nil, fmt.Errorf("unknown part %q", n)
		}
	}
	for _, p := range AllParts {
		if slices.Contains(names, string(p)) {
			out = append(out, p)
		}
	}
	return out, nil
}

// ListPath is where the Android app leaves the app list below the data folder.
func ListPath(dataDir string) string { return filepath.Join(dataDir, "android", "apps.json") }

// InstallDir is where a restore without root leaves the APKs for the Android
// app to install.
func InstallDir(dataDir string) string { return filepath.Join(dataDir, "android", "install") }

// IconDir is the folder the icons named in the list lie in.
func IconDir(dataDir string) string { return filepath.Join(dataDir, "android", "icons") }

// Load reads the app list. A phone whose app has not written it yet has no
// apps, which is no error.
func Load(dataDir string) ([]App, error) {
	raw, err := os.ReadFile(ListPath(dataDir)) //nolint:gosec // G304: the list the Android app writes in the data folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []App
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("apps.json: %w", err)
	}
	seen := map[string]bool{}
	apps := all[:0]
	for _, a := range all {
		if a.Package == "" || seen[a.Package] {
			continue
		}
		seen[a.Package] = true
		apps = append(apps, a)
	}
	return apps, nil
}

// RawStorage is the folder below /data/media that holds the same files as the
// shared storage root, or "" when storage is not a user folder of the primary
// volume. Android 11 and later hide the Android/data and Android/obb folders
// of other apps in the storage layer, also from root, but not here.
func RawStorage(storage string) string {
	rest, ok := strings.CutPrefix(strings.TrimRight(storage, "/"), "/storage/emulated/")
	if !ok || rest == "" || strings.Trim(rest, "0123456789") != "" {
		return ""
	}
	return "/data/media/" + rest
}

// PartPaths are the places part of a lives in. storage is the shared storage
// root, such as /storage/emulated/0.
func (a App) PartPaths(part Part, storage string) []string {
	switch part {
	case PartAPK:
		return slices.Clone(a.APKs)
	case PartData:
		if a.DataDir != "" {
			return []string{a.DataDir}
		}
		return []string{path.Join("/data/data", a.Package)}
	case PartDeviceData:
		if a.DeviceProtectedDataDir != "" {
			return []string{a.DeviceProtectedDataDir}
		}
		return []string{path.Join("/data/user_de/0", a.Package)}
	case PartExternal:
		return []string{path.Join(storage, "Android/data", a.Package)}
	case PartMedia:
		return []string{path.Join(storage, "Android/media", a.Package), path.Join(storage, "Android/obb", a.Package)}
	}
	return nil
}
