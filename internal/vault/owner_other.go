//go:build !linux && !windows

package vault

import "errors"

// ErrNotListening is what CheckOwner reports where nothing listens.
var ErrNotListening = errors.New("nothing is listening on the protected folder's port")

// CheckOwner has nothing to check where the vault is not offered.
func CheckOwner(int) error { return nil }
