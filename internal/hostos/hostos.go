// Package hostos names the operating system BombVault runs on the way its
// owner knows it, such as "Windows 11" or "Debian GNU/Linux 12 (bookworm)".
package hostos

import "runtime"

// Name is the name of this computer's operating system, or the bare GOOS
// when the system does not tell.
func Name() string {
	if n := name(); n != "" {
		return n
	}
	return runtime.GOOS
}
