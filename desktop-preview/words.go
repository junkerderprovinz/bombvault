package main

import "strings"

// words are the tray menu's labels. The modes and situations carry what the
// windows show for them, so a pick in the menu reads like what appears.
type words struct {
	open, mode, situation, copyPhrase, quit string
	modes, situations                       map[string]string
}

func wordsFor(lang string) words {
	if strings.HasPrefix(lang, "de") {
		return words{
			open:       "BombVault öffnen",
			mode:       "Vorschau: Betrieb",
			situation:  "Vorschau: Lage",
			copyPhrase: "Vorschau: zwölf Wörter kopieren",
			quit:       "Beenden",
			modes: map[string]string{
				"first":   "Erster Start",
				"alone":   "Nur dieser Computer",
				"member":  "Mit dem Server verbunden, plant selbst",
				"planned": "Vom Server geplant",
			},
			situations: map[string]string{
				"ok":          "Alles gesichert",
				"running":     "Sichert gerade",
				"failed":      "Die letzte Sicherung ist fehlgeschlagen",
				"never":       "Noch nicht gesichert",
				"battery":     "Wartet auf Strom",
				"metered":     "Wartet auf ein anderes Netz",
				"paused":      "Sicherungen pausiert",
				"unreachable": "Ziel nicht erreichbar",
			},
		}
	}
	return words{
		open:       "Open BombVault",
		mode:       "Preview: how it runs",
		situation:  "Preview: situation",
		copyPhrase: "Preview: copy the twelve words",
		quit:       "Quit",
		modes: map[string]string{
			"first":   "First start",
			"alone":   "Just this computer",
			"member":  "Joined a server, plans itself",
			"planned": "Planned by the server",
		},
		situations: map[string]string{
			"ok":          "All backed up",
			"running":     "Backing up now",
			"failed":      "The last backup failed",
			"never":       "Not backed up yet",
			"battery":     "Waiting for power",
			"metered":     "Waiting for another network",
			"paused":      "Backups are paused",
			"unreachable": "Backup target out of reach",
		},
	}
}
