package api

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/hostos"
	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestAnInstanceSaysWhereItRuns(t *testing.T) {
	cases := []struct {
		name     string
		platform platform.Platform
		mode     config.Mode
		want     string
	}{
		{"the desktop app", platform.Desktop{}, config.ModeFull, "desktop"},
		{"a phone", platform.Android{}, config.ModeFull, "desktop"},
		{"the rescue stick", platform.Rescue{}, config.ModeFull, "desktop"},
		{"a container on Unraid", platform.Unraid{}, config.ModeFull, "container"},
		{"a container on any other host", platform.Generic{}, config.ModeFull, "container"},
		{"a node on its own", platform.Generic{}, config.ModeNode, "server"},
	}
	for _, c := range cases {
		s := &Service{cfg: config.Config{Mode: c.mode}}
		s.SetPlatform(c.platform)
		if got := s.groupKind(); got != c.want {
			t.Errorf("%s says %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAContainerNamesTheHostItsSystemIsKnownFor(t *testing.T) {
	cases := []struct {
		name     string
		platform platform.Platform
		want     string
	}{
		{"Unraid", platform.Unraid{}, "Unraid"},
		{"TrueNAS", platform.TrueNAS{}, "TrueNAS"},
		{"another host", platform.Generic{}, ""},
	}
	for _, c := range cases {
		s := &Service{}
		s.SetPlatform(c.platform)
		if got := s.groupSystem(); got != c.want {
			t.Errorf("%s says %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAComputerNamesItsOwnSystem(t *testing.T) {
	s := &Service{}
	s.SetPlatform(platform.Desktop{})
	if got, want := s.groupSystem(), hostos.Name(); got != want {
		t.Errorf("the desktop app says %q, want %q", got, want)
	}
}
