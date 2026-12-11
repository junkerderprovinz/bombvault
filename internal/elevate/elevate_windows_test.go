package elevate

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestAnElevatedAccountCountsAsAdministrator(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an elevated test run")
	}
	if !IsAdmin() {
		t.Error("an elevated account was not taken for an administrator")
	}
}
