//go:build !windows

package programs

func uninstallEntries() []uninstallEntry { return nil }

func storePackages() []storePackage { return nil }
