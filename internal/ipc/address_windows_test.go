package ipc_test

import (
	"fmt"
	"os"
	"sync/atomic"
	"testing"
)

// pipes numbers the test pipes, since the clock can repeat a reading between
// two tests run back to back.
var pipes atomic.Int64

func testAddress(t *testing.T) string {
	return fmt.Sprintf(`\\.\pipe\bombvault-test-%d-%d`, os.Getpid(), pipes.Add(1))
}
