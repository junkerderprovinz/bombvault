package imager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// waitDelay bounds how long Exec waits for the output pipes after the tool
// itself has exited, so a background child that inherited them cannot hold
// the helper up.
const waitDelay = 5 * time.Second

// Exec runs a program of the system and returns its stdout; a failure
// carries the last of what it printed on stderr.
func Exec(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: the helper's own fixed programs
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.WaitDelay = waitDelay
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	logRun(name, args)
	start := time.Now()
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrWaitDelay) {
		// The tool exited fine; only a leftover child kept the pipes open.
		err = nil
	}
	logExit(name, cmd, err, start)
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return out, fmt.Errorf("%s: %w: %s", name, err, msg)
	}
	return out, nil
}

func logRun(name string, args []string) {
	log.Printf("imager: run %s %s", name, redact(args))
}

func logExit(name string, cmd *exec.Cmd, err error, start time.Time) {
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if err != nil && code <= 0 {
		log.Printf("imager: exit %d %s in %s: %v", code, name, time.Since(start).Round(time.Millisecond), err)
		return
	}
	log.Printf("imager: exit %d %s in %s", code, name, time.Since(start).Round(time.Millisecond))
}

var urlUser = regexp.MustCompile(`(://)[^/@\s]+@`)

// redact joins args for the journal and hides the user and password of any
// URL among them, such as a repository address.
func redact(args []string) string {
	return urlUser.ReplaceAllString(strings.Join(args, " "), "${1}***@")
}
