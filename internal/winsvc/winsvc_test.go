package winsvc_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/winsvc"
)

func TestEventsHaveNames(t *testing.T) {
	for e, want := range map[winsvc.Event]string{
		winsvc.Suspend:     "suspend",
		winsvc.Resume:      "resume",
		winsvc.PreShutdown: "preshutdown",
		winsvc.Event(0):    "unknown",
	} {
		if got := e.String(); got != want {
			t.Errorf("Event(%d) = %q, want %q", e, got, want)
		}
	}
}
