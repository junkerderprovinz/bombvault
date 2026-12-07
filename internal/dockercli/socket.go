package dockercli

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/moby/moby/client"
)

// defaultHost is where New reaches Docker when DOCKER_HOST is unset.
const defaultHost = "unix:///var/run/docker.sock"

// MissingSocket names the unix socket New would connect to when nothing is
// there, and is "" when it is or when DOCKER_HOST names a network address.
func MissingSocket() string {
	host := os.Getenv(client.EnvOverrideHost)
	if host == "" {
		host = defaultHost
	}
	path, ok := strings.CutPrefix(host, "unix://")
	if !ok {
		return ""
	}
	fi, err := os.Stat(path) //nolint:gosec // G703: the path is the operator's DOCKER_HOST or the default socket
	if errors.Is(err, fs.ErrNotExist) || (err == nil && fi.IsDir()) {
		return path
	}
	return ""
}
