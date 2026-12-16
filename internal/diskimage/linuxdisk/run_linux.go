package linuxdisk

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

// RunCommand runs a program of the system for a restore step, feeding it
// stdin, and fails with the last line it printed on stderr. Stdin never
// reaches the log, since it can carry a key.
func RunCommand(ctx context.Context, stdin []byte, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the steps of a restore plan
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	log.Printf("imager: run %s %s", name, strings.Join(args, " ")) //nolint:gosec // G706: the helper's own restore steps
	start := time.Now()
	err := cmd.Run()
	log.Printf("imager: exit %d %s in %s", cmd.ProcessState.ExitCode(), name, time.Since(start).Round(time.Millisecond)) //nolint:gosec // G706: a program name from the restore plan
	if err != nil {
		msg := strings.TrimSpace(out.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return fmt.Errorf("%s: %w: %s", name, err, msg)
	}
	return nil
}
