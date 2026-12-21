//go:build !windows

package locstate

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// writable asks the kernel whether dir takes writes, without writing.
func writable(dir string) error {
	if err := unix.Access(dir, unix.W_OK); err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	return nil
}
