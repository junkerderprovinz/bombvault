package main

import "strings"

// words are the tray menu's labels. The situations carry the headings the
// window shows for them, so a pick in the menu reads like what appears.
type words struct {
	open, preview, copyCode, quit string
	situations                    map[string]string
}

func wordsFor(lang string) words {
	if strings.HasPrefix(lang, "de") {
		return words{
			open:     "Öffnen",
			preview:  "Vorschau: Zustand",
			copyCode: "Vorschau: Kopplungscode kopieren",
			quit:     "Beenden",
			situations: map[string]string{
				"unpaired":    "Nicht verbunden",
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
		open:     "Open",
		preview:  "Preview: state",
		copyCode: "Preview: copy a pairing code",
		quit:     "Quit",
		situations: map[string]string{
			"unpaired":    "Not connected",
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
