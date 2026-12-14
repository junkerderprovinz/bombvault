package winsvc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestAServiceErrorReachesTheEventLog(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("registering an event source needs administrator rights")
	}
	s := Service{Name: fmt.Sprintf("BombVault Test Events %d", os.Getpid())}
	if err := s.RegisterEvents(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.RemoveEvents() })

	s.ReportError(errors.New("the port is taken"))

	script := fmt.Sprintf("Get-WinEvent -FilterHashtable @{LogName='Application'; ProviderName='%s'} -MaxEvents 1 | ForEach-Object Message", s.Name)
	out, err := exec.Command("powershell", "-NoProfile", "-Command", script).CombinedOutput() //nolint:gosec // G204: a query built from the test's own source name
	if err != nil || !strings.Contains(string(out), "the port is taken") {
		t.Errorf("event log = %q, %v, want the reported error", out, err)
	}
}

func TestRemovingEventsTwiceIsFine(t *testing.T) {
	s := Service{Name: "BombVault Test Events Missing"}
	if err := s.RemoveEvents(); err != nil {
		t.Errorf("RemoveEvents of a source that is not there = %v, want nil", err)
	}
}
