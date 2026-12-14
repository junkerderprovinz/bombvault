package main

import (
	"log"
	"os/exec"
)

// failStart shows err in an alert before the app ends, since a program
// opened from Finder has no console to print it to.
func failStart(err error) {
	script := []string{"-e", "on run argv", "-e", `display alert "BombVault" message (item 1 of argv)`, "-e", "end run", err.Error()}
	_ = exec.Command("osascript", script...).Run()
	log.Fatal(err)
}
