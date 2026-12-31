package programs

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	packagesKey  = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`
)

// uninstallEntries reads what is installed for the user and for the whole
// computer, the latter as 64-bit and as 32-bit programs see it.
func uninstallEntries() []uninstallEntry {
	var out []uninstallEntry
	for _, from := range []struct {
		root registry.Key
		view uint32
	}{
		{registry.CURRENT_USER, 0},
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
	} {
		eachKey(from.root, uninstallKey, from.view, func(_ string, k registry.Key) {
			out = append(out, uninstallEntryIn(k))
		})
	}
	return out
}

// eachKey hands over every key below path.
func eachKey(root registry.Key, path string, view uint32, visit func(name string, k registry.Key)) {
	parent, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|view)
	if err != nil {
		return
	}
	defer func() { _ = parent.Close() }()
	names, _ := parent.ReadSubKeyNames(-1)
	for _, name := range names {
		k, err := registry.OpenKey(parent, name, registry.QUERY_VALUE|view)
		if err != nil {
			continue
		}
		visit(name, k)
		_ = k.Close()
	}
}

func uninstallEntryIn(k registry.Key) uninstallEntry {
	system, _, _ := k.GetIntegerValue("SystemComponent")
	fixed, _, _ := k.GetIntegerValue("NoRemove")
	e := uninstallEntry{
		name: text(k, "DisplayName"), publisher: text(k, "Publisher"),
		location: text(k, "InstallLocation"), icon: text(k, "DisplayIcon"), uninstall: text(k, "UninstallString"),
	}
	e.part = system == 1 || text(k, "ParentKeyName") != "" || (e.uninstall == "" && fixed != 1)
	return e
}

func text(k registry.Key, name string) string {
	value, kind, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	if kind == registry.EXPAND_SZ {
		if expanded, err := registry.ExpandString(value); err == nil {
			return expanded
		}
	}
	return value
}

// storePackages reads the packages of the user. Those Windows is made of are
// below its own folder.
func storePackages() []storePackage {
	var out []storePackage
	own := system{goos: "windows"}
	eachKey(registry.CURRENT_USER, packagesKey, 0, func(full string, k registry.Key) {
		// Name_Version_Architecture_Resource_Publisher
		parts := strings.Split(full, "_")
		root := text(k, "PackageRootFolder")
		if len(parts) != 5 || parts[3] != "" || own.within(os.Getenv("SystemRoot"), root) {
			return
		}
		out = append(out, storePackage{family: parts[0] + "_" + parts[4], name: lookedUp(text(k, "DisplayName"), full), root: root})
	})
	return out
}

var loadIndirectString = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHLoadIndirectString")

// lookedUp is the name behind a reference into the resources of the package
// full, as in "@{Package?ms-resource://...}" or, short, "ms-resource:AppName".
// A reference of another form would have Windows load a library to read it.
func lookedUp(name, full string) string {
	if key, ok := strings.CutPrefix(name, "ms-resource:"); ok {
		if !strings.Contains(key, "/") {
			key = "Resources/" + key
		}
		if !strings.HasPrefix(key, "/") {
			short, _, _ := strings.Cut(full, "_")
			key = "//" + short + "/" + key
		}
		name = "@{" + full + "?ms-resource:" + key + "}"
	}
	if !strings.HasPrefix(name, "@{") {
		return name
	}
	source, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var buf [512]uint16
	if hr, _, _ := loadIndirectString.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); hr != 0 { //nolint:gosec // G103: the call takes pointers
		return ""
	}
	return windows.UTF16ToString(buf[:])
}
