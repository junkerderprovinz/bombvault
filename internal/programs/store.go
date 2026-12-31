package programs

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const maxManifest = 1 << 20

// storeID starts the ID of an app from the Store.
const storeID = "store:"

// windowsOwn are the packages Windows looks after itself although the Start
// menu lists them.
var windowsOwn = []string{"Microsoft.WindowsStore", "Microsoft.SecHealthUI", "Microsoft.DesktopAppInstaller"}

// storePackage is an app from the Microsoft Store.
type storePackage struct {
	// family names its folder, and root is where the app itself is.
	family, name, root string
}

// manifest is the part of an AppxManifest.xml that says what a person sees.
type manifest struct {
	Name string      `xml:"Properties>DisplayName"`
	Logo string      `xml:"Properties>Logo"`
	Apps []storeTile `xml:"Applications>Application>VisualElements"`
}

type storeTile struct {
	List string `xml:"AppListEntry,attr"`
	Logo string `xml:"Square44x44Logo,attr"`
}

// storeApps are the apps from the Microsoft Store that the Start menu lists.
// Parts of Windows come as such packages too and are never listed.
func (s system) storeApps() []Program {
	if s.store == nil {
		return nil
	}
	var found []Program
	seen := map[string]bool{}
	for _, pkg := range s.store() {
		name, _, _ := strings.Cut(pkg.family, "_")
		if seen[pkg.family] || !oneName(pkg.family) || !onDrive(pkg.root) || slices.Contains(windowsOwn, name) {
			continue
		}
		raw, err := readRegular(filepath.Join(pkg.root, "AppxManifest.xml"), maxManifest)
		if err != nil {
			continue
		}
		var m manifest
		if err := xml.Unmarshal(raw, &m); err != nil {
			continue
		}
		listed := slices.IndexFunc(m.Apps, func(t storeTile) bool { return t.List != "none" })
		if listed < 0 {
			continue
		}
		dir, ok := s.ownFolder(s.local, filepath.Join("Packages", pkg.family))
		if !ok {
			continue
		}
		seen[pkg.family] = true
		found = append(found, Program{
			ID: storeID + pkg.family, Name: storeName(pkg, m), Dir: dir,
			IconFile: storeLogo(pkg.root, m.Apps[listed].Logo, m.Logo),
		})
	}
	return found
}

// storeName is what Windows calls the app. A name it could not look up is
// left as a reference, and then the package's own has to do.
func storeName(pkg storePackage, m manifest) string {
	for _, name := range []string{shown(pkg.name), shown(m.Name)} {
		if name != "" && !strings.HasPrefix(name, "ms-resource:") && !strings.HasPrefix(name, "@{") {
			return name
		}
	}
	name, _, _ := strings.Cut(pkg.family, "_")
	return name[strings.LastIndex(name, ".")+1:]
}

// logoVariants are what stands between the name of a logo and its extension,
// the best for a tile first. The manifest names the file without.
var logoVariants = []string{".targetsize-256", ".targetsize-96", ".scale-400", ".scale-200", ".targetsize-48", ".scale-150", ".scale-125", ".scale-100", ""}

func storeLogo(root string, logos ...string) IconFile {
	for _, logo := range logos {
		logo = filepath.FromSlash(strings.ReplaceAll(logo, `\`, "/"))
		stem, ok := strings.CutSuffix(logo, ".png")
		if !ok || !filepath.IsLocal(logo) {
			continue
		}
		for _, variant := range logoVariants {
			if icon := existing(filepath.Join(root, stem+variant+".png")); icon.Path != "" {
				return icon
			}
		}
	}
	return IconFile{}
}

// folderNames are the folders in dir. A link is none.
func folderNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}
