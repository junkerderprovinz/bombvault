package main

import (
	"log"

	"golang.org/x/sys/windows"
)

// failStart shows err in a message box before the app ends, since on Windows
// it has no console to print it to.
func failStart(err error) {
	text, _ := windows.UTF16PtrFromString(err.Error())
	caption, _ := windows.UTF16PtrFromString("BombVault")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_OK|windows.MB_ICONERROR)
	log.Fatal(err)
}
