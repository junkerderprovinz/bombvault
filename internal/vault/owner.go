//go:build linux || windows

package vault

import (
	"errors"
	"fmt"
)

// ErrNotListening means nothing listens on the protected folder's port.
var ErrNotListening = errors.New("nothing is listening on the protected folder's port")

// CheckOwner reports whether what listens on the loopback port is the vault's
// service. While the service is down any program of the user can listen there
// and answer as the vault, so a backup is only handed over after this.
func CheckOwner(port int) error { return checkOwner(port) }

func notService(who string) error {
	return fmt.Errorf("the program listening on the protected folder's port is not its service (%s), so BombVault does not trust it", who)
}
