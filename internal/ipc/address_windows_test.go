package ipc_test

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func testAddress(t *testing.T) string {
	return fmt.Sprintf(`\\.\pipe\bombvault-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
}
