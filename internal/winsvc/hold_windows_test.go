package winsvc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// TestServeAsAService is the program of the service the hold tests
// install. Run by go test it has nothing to do.
func TestServeAsAService(t *testing.T) {
	if in, err := svc.IsWindowsService(); err != nil || !in {
		t.Skip("runs only when the control manager starts it")
	}
	if err := (Service{Name: os.Args[len(os.Args)-1]}).Run(untilCancelled); err != nil {
		t.Fatal(err)
	}
}

func installTestService(t *testing.T) Service {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return installTestServiceFrom(t, exe)
}

func installTestServiceFrom(t *testing.T, exe string) Service {
	t.Helper()
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("installing a service needs an administrator")
	}
	s := Service{Name: fmt.Sprintf("BombVault Test %d", os.Getpid()), Description: "Test service."}
	if err := s.Install(exe, "-test.run=^TestServeAsAService$", s.Name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Uninstall(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			t.Errorf("remove the test service: %v", err)
		}
	})
	return s
}

func state(t *testing.T, s Service) svc.State {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	h, err := m.OpenService(s.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close() //nolint:errcheck // the handle only
	st, err := h.Query()
	if err != nil {
		t.Fatal(err)
	}
	return st.State
}

func waitState(t *testing.T, s Service, want svc.State) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for state(t, s) != want {
		if time.Now().After(deadline) {
			t.Fatalf("%s is in state %d, want %d", s.Name, state(t, s), want)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestAHeldServiceStopsAndRunsAgainOnRelease(t *testing.T) {
	s := installTestService(t)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, svc.Running)

	release, err := s.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if got := state(t, s); got != svc.Stopped {
		t.Fatalf("state %d while held, want stopped", got)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, svc.Running)
}

func TestAStoppedServiceStaysStoppedOnRelease(t *testing.T) {
	s := installTestService(t)
	release, err := s.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if got := state(t, s); got != svc.Stopped {
		t.Fatalf("state %d after the release, want stopped", got)
	}
}

func TestHoldingAServiceThatIsNotInstalledDoesNothing(t *testing.T) {
	release, err := Service{Name: "BombVault Test Missing"}.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestReleasingAServiceWhoseProgramWentRemovesIt(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "service.exe")
	copyFile(t, self, exe)
	s := installTestServiceFrom(t, exe)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, svc.Running)

	release, err := s.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !gone(t, s) {
		t.Fatal("the service is still installed without its program")
	}
}

func TestReleasingAStoppedServiceWhoseProgramWentRemovesIt(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), "service.exe")
	copyFile(t, self, exe)
	s := installTestServiceFrom(t, exe)

	release, err := s.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(exe); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if !gone(t, s) {
		t.Fatal("the stopped service is still installed without its program")
	}
}

func TestTheProgramIsReadFromTheServicesCommandLine(t *testing.T) {
	for line, want := range map[string]string{
		`"C:\Program Files\BombVault\BombVault.exe" serve-imager`: `C:\Program Files\BombVault\BombVault.exe`,
		`C:\BombVault\BombVault.exe serve-imager`:                 `C:\BombVault\BombVault.exe`,
		`C:\BombVault\BombVault.exe`:                              `C:\BombVault\BombVault.exe`,
	} {
		if got := program(line); got != want {
			t.Errorf("program(%s) = %s, want %s", line, got, want)
		}
	}
}

// gone waits for Windows to remove s after a delete, which it does once the
// last handle to the service is closed.
func gone(t *testing.T, s Service) bool {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Disconnect() //nolint:errcheck // nothing left to do with the manager
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		h, err := m.OpenService(s.Name)
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return true
		}
		if err == nil {
			h.Close() //nolint:errcheck,gosec // the handle only
		}
	}
	return false
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from) //nolint:gosec // G304: the test binary
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()          //nolint:errcheck // read-only
	out, err := os.Create(to) //nolint:gosec // G304: under the test's temp folder
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRunningTellsARunningServiceFromAMissingOne(t *testing.T) {
	if running, err := (Service{Name: "EventLog"}).Running(); err != nil || !running {
		t.Errorf("EventLog: running %v, %v", running, err)
	}
	if running, err := (Service{Name: "BombVault Test Missing"}).Running(); err != nil || running {
		t.Errorf("a missing service: running %v, %v", running, err)
	}
}
