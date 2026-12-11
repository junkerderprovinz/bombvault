// Package autorun names the entry that has Windows start BombVault's desktop
// app when a person signs in.
package autorun

// Value names BombVault's entry below Key.
const Value = "BombVault"

// Key is where Windows looks up the programs it starts when a person signs
// in, below that person's hive.
var Key = `Software\Microsoft\Windows\CurrentVersion\Run`
