package restic

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

// processRuns reads the state from /proc, since an orphan nobody reaps stays
// a zombie that a signal still reaches.
func processRuns(t *testing.T, pid int) bool {
	t.Helper()
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	return fields[0] != "Z" && fields[0] != "X"
}
