//go:build !windows

package ipc_test

import (
	"path/filepath"
	"testing"
)

func testAddress(t *testing.T) string {
	return filepath.Join(t.TempDir(), "bombvault.sock")
}
