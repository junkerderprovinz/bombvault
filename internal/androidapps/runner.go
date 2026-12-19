package androidapps

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Runner runs one system command and returns what it printed. The engine
// runs as root, so a command needs no su in front of it.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs the commands on this system.
type ExecRunner struct{}

// Run starts name with args and returns its trimmed output.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the commands are the engine's own fixed ones, with package names from the app list
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		reason := strings.TrimSpace(errOut.String())
		if reason == "" {
			reason = strings.TrimSpace(out.String())
		}
		return "", fmt.Errorf("%s: %w: %s", name, err, reason)
	}
	return strings.TrimSpace(out.String()), nil
}
