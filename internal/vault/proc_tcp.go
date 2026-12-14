package vault

import (
	"strconv"
	"strings"
)

// listenerUID is the owner of the socket listening on the loopback port in a
// /proc/net/tcp table.
func listenerUID(table string, port int) (uid int, found bool) {
	for _, line := range strings.Split(table, "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 8 || f[3] != "0A" {
			continue
		}
		addr, p, ok := strings.Cut(f[1], ":")
		if !ok || addr != "0100007F" {
			continue
		}
		if n, err := strconv.ParseInt(p, 16, 32); err != nil || int(n) != port {
			continue
		}
		if u, err := strconv.Atoi(f[7]); err == nil {
			return u, true
		}
	}
	return 0, false
}
