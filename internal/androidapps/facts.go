package androidapps

import (
	"archive/zip"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Facts are what the tags of a snapshot say about the app in it, so another
// phone that finds the backup knows them too.
type Facts struct {
	VersionCode int64
	VersionName string
	// MinSDK is the oldest Android the app runs on, zero when unknown.
	MinSDK int
	// ABIs are the processors the app has native code for, empty for an app
	// that runs on any.
	ABIs []string
	// Installer is the app that installed it, such as a store.
	Installer string
}

const (
	versionTag   = "appversion:"
	needsTag     = "appneeds:"
	installerTag = "appstore:"
)

// tagsOf are the tags of a part plus the facts about the app. restic splits a
// tag at a comma.
func tagsOf(app App, part Part) []string {
	tags := Tags(app.Package, part)
	if app.VersionCode != 0 {
		tags = append(tags, fmt.Sprintf("%s%d:%s", versionTag, app.VersionCode, strings.ReplaceAll(app.VersionName, ",", " ")))
	}
	if part != PartAPK {
		return tags
	}
	if abis := abisOf(app.APKs); app.MinSDK != 0 || len(abis) > 0 {
		tags = append(tags, fmt.Sprintf("%s%d:%s", needsTag, app.MinSDK, strings.Join(abis, "+")))
	}
	if app.Installer != "" {
		tags = append(tags, installerTag+app.Installer)
	}
	return tags
}

// FactsOf reads the facts out of the tags of a snapshot.
func FactsOf(tags []string) Facts {
	var f Facts
	for _, t := range tags {
		if rest, ok := strings.CutPrefix(t, versionTag); ok {
			code, name, _ := strings.Cut(rest, ":")
			f.VersionCode, _ = strconv.ParseInt(code, 10, 64)
			f.VersionName = name
		}
		if rest, ok := strings.CutPrefix(t, needsTag); ok {
			sdk, abis, _ := strings.Cut(rest, ":")
			f.MinSDK, _ = strconv.Atoi(sdk)
			f.ABIs = strings.FieldsFunc(abis, func(r rune) bool { return r == '+' })
		}
		if rest, ok := strings.CutPrefix(t, installerTag); ok {
			f.Installer = rest
		}
	}
	return f
}

// abisOf lists the processors the APKs of an app hold native code for. An APK
// that cannot be read is no reason to leave its backup out.
func abisOf(apks []string) []string {
	var abis []string
	for _, apk := range apks {
		r, err := zip.OpenReader(apk)
		if err != nil {
			continue
		}
		for _, f := range r.File {
			dir := strings.Split(f.Name, "/")
			if len(dir) == 3 && dir[0] == "lib" && !slices.Contains(abis, dir[1]) {
				abis = append(abis, dir[1])
			}
		}
		r.Close() //nolint:errcheck,gosec // read only
	}
	slices.Sort(abis)
	return abis
}
