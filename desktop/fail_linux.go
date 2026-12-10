package main

import "log"

// failStart ends the app with err, which the journal of its unit keeps.
func failStart(err error) {
	log.Fatal(err)
}
