// Package firewall keeps the Windows firewall rule that lets the desktop app
// hear the instances of its group and the members of its fortress announce
// themselves on the local network.
package firewall

// The UDP ports the rule opens: the one group.Multicast announces on and the
// one fortress.Multicast does. The installer takes this package in, and the
// group package with its dependencies would be a lot to carry for two
// numbers.
const (
	GroupPort    = 8751
	FortressPort = 8753
)
