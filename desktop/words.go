package main

import "strings"

// words are the tray menu's labels and the icon's tooltips.
type words struct {
	open, backUpNow, quit string
	tipIdle, tipRunning   string
}

func wordsFor(lang string) words {
	if strings.HasPrefix(lang, "de") {
		return words{
			open:       "Öffnen",
			backUpNow:  "Jetzt sichern",
			quit:       "Beenden",
			tipIdle:    "BombVault",
			tipRunning: "BombVault sichert gerade",
		}
	}
	return words{
		open:       "Open",
		backUpNow:  "Back up now",
		quit:       "Quit",
		tipIdle:    "BombVault",
		tipRunning: "BombVault is backing up",
	}
}
