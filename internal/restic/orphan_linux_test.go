package restic

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// processRuns reads the state from /proc, since an orphan nobody reaps stays
// a zombie that a signal still reaches. A process reaped between the open and
// the read of its stat file fails the read with ESRCH.
func processRuns(t *testing.T, pid int) bool {
	t.Helper()
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	return fields[0] != "Z" && fields[0] != "X"
}
