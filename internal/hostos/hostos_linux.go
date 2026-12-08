package hostos

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

func name() string {
	return osRelease("/etc/os-release")
}

// osRelease reads PRETTY_NAME from the os-release file at path.
func osRelease(path string) string {
	f, err := os.Open(path) //nolint:gosec // G304: a fixed system file
	if err != nil {
		return ""
	}
	defer f.Close() //nolint:errcheck // read only
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME=")
		if !ok {
			continue
		}
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return strings.Trim(v, `"'`)
	}
	return ""
}
