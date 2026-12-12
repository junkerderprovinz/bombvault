package nowindow

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// TestMain plays two roles for the test: an app without a console, like the
// desktop app, and the program it starts, which reports whether it got a
// console window.
func TestMain(m *testing.M) {
	switch os.Getenv("NOWINDOW_ROLE") {
	case "app":
		_, _, _ = kernel32.NewProc("FreeConsole").Call()
		cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: this test binary
		cmd.Env = append(os.Environ(), "NOWINDOW_ROLE=program")
		Hide(cmd)
		var exit *exec.ExitError
		if err := cmd.Run(); errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		} else if err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "program":
		window, _, _ := kernel32.NewProc("GetConsoleWindow").Call()
		if window != 0 {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestAProgramStartedFromAnAppWithoutConsoleGetsNoWindow(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: this test binary
	cmd.Env = append(os.Environ(), "NOWINDOW_ROLE=app")
	if err := cmd.Run(); err != nil {
		t.Fatalf("the program got a console window: %v", err)
	}
}
