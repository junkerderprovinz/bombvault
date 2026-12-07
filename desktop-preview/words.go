package main

import "strings"

// words are the tray menu's labels and the icon's tooltips.
type words struct {
	open, backUpNow, pause, quit   string
	tipIdle, tipRunning, tipPaused string
}

func wordsFor(lang string) words {
	if strings.HasPrefix(lang, "de") {
		return words{
			open:       "Öffnen",
			backUpNow:  "Jetzt sichern",
			pause:      "Pausieren",
			quit:       "Beenden",
			tipIdle:    "BombVault",
			tipRunning: "BombVault sichert gerade",
			tipPaused:  "BombVault: Sicherungen pausiert",
		}
	}
	return words{
		open:       "Open",
		backUpNow:  "Back up now",
		pause:      "Pause",
		quit:       "Quit",
		tipIdle:    "BombVault",
		tipRunning: "BombVault is backing up",
		tipPaused:  "BombVault: backups are paused",
	}
}
