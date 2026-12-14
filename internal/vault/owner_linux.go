package vault

import (
	"fmt"
	"os"
)

// checkOwner accepts a listener of root, which is what the service runs as.
func checkOwner(port int) error {
	table, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return fmt.Errorf("read the open ports: %w", err)
	}
	uid, ok := listenerUID(string(table), port)
	if !ok {
		return ErrNotListening
	}
	if uid != 0 {
		return notService(fmt.Sprintf("user %d", uid))
	}
	return nil
}
