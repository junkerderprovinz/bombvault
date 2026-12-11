// Package firewall keeps the Windows firewall rule that lets the desktop app
// hear the instances of its group announce themselves on the local network.
package firewall

// Port is the UDP port the rule opens, the one group.Multicast announces on.
// The installer takes this package in, and the group package with its
// dependencies would be a lot to carry for one number.
const Port = 8751

// ruleName is what the rule goes by in the firewall's list.
var ruleName = "BombVault local network"
