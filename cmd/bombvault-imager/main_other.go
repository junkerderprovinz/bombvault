//go:build !linux

// Command bombvault-imager is the root helper for whole-disk images on Linux.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "bombvault-imager runs on Linux only")
	os.Exit(1)
}
