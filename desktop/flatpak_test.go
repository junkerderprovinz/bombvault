package main

import "testing"

func TestTheAppGoesByTheFlatpaksIDInsideOne(t *testing.T) {
	const id = "io.github.junkerderprovinz.bombvault"
	for _, tc := range []struct{ flatpak, applicationID, programName string }{
		{id, id, id},
		{"", "", "BombVault"},
	} {
		t.Setenv("FLATPAK_ID", tc.flatpak)
		opts := linuxOptions()
		if opts.ApplicationID != tc.applicationID || opts.ProgramName != tc.programName {
			t.Errorf("in the Flatpak %q the app is %q and %q, want %q and %q",
				tc.flatpak, opts.ApplicationID, opts.ProgramName, tc.applicationID, tc.programName)
		}
		if !opts.DisableQuitOnLastWindowClosed {
			t.Error("closing the window would end the program while the tray still shows it")
		}
	}
}
