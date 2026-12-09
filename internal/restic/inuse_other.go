//go:build !windows

package restic

// heldOpen is false here: another program cannot keep restic from reading a
// file.
func heldOpen(string) bool { return false }
