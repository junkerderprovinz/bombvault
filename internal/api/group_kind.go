package api

import (
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/hostos"
	"github.com/junkerderprovinz/bombvault/internal/platform"
)

// groupKind is where this instance runs, in the words the members of a group
// and the other apps of a fortress use for it.
func (s *Service) groupKind() string {
	switch s.platformFn().Kind() {
	case platform.KindDesktop, platform.KindRescue, platform.KindAndroid:
		return "desktop"
	}
	if s.cfg.Mode == config.ModeNode {
		return "server"
	}
	return "container"
}

// canServeRelay reports whether the others can reach this instance at all. The
// desktop app and the rescue stick answer on their own machine alone.
func (s *Service) canServeRelay() bool { return s.groupKind() != "desktop" }

// groupSystem is the system this instance runs on, as its owner knows it, or
// "" where it cannot tell. A container sees the system of its image, so only
// a host that is named by the platform counts for one.
func (s *Service) groupSystem() string {
	switch s.platformFn().Kind() {
	case platform.KindUnraid:
		return "Unraid"
	case platform.KindTrueNAS:
		return "TrueNAS"
	case platform.KindAndroid:
		return "Android"
	case platform.KindDesktop, platform.KindRescue:
		return hostos.Name()
	}
	if s.cfg.Mode == config.ModeNode {
		return hostos.Name()
	}
	return ""
}
