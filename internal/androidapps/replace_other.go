//go:build !linux

package androidapps

import "os"

// copyOwner does nothing outside Linux, which Android runs on.
func copyOwner(*os.File, string, os.FileInfo) error { return nil }
