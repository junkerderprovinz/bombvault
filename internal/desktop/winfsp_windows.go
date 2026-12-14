package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows/registry"
)

const winfspUsage = `  install-winfsp  install WinFsp, which mounting disk images as drives needs,
                  unless it is there already
`

// winfspDLL is the file cgofuse loads, named for the processor.
func winfspDLL() string {
	switch runtime.GOARCH {
	case "arm64":
		return "winfsp-a64.dll"
	case "386":
		return "winfsp-x86.dll"
	}
	return "winfsp-x64.dll"
}

// winfspInstalled looks WinFsp up the way cgofuse does, which panics when it
// cannot load the library.
func winfspInstalled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\WinFsp`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if err != nil {
		return false
	}
	defer k.Close() //nolint:errcheck // a key opened for reading
	dir, _, err := k.GetStringValue("InstallDir")
	return err == nil && winfspLibraryIn(dir, winfspDLL())
}

func runMsiexec(args ...string) (int, error) {
	err := exec.Command("msiexec.exe", args...).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// installWinFsp installs the package the installer put next to this program.
func installWinFsp(stdout, stderr io.Writer) int {
	exe, err := os.Executable()
	if err == nil {
		err = ensureWinFsp(winfspInstalled(), filepath.Join(filepath.Dir(exe), winfspMSI), runMsiexec)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "WinFsp is installed")
	return 0
}
