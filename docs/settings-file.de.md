# Einstellungen sichern und umziehen

BombVault kann alle Einstellungen in eine Datei schreiben, für den Umzug auf einen neuen Server oder um einen Fehler rückgängig zu machen.

## Automatisch {#automatic}

Jeden Tag um 03:00 sichert BombVault seine Einstellungen und behält die letzten sieben Dateien. Das änderst du unter **Einstellungen > System > Automatische Sicherungen**.

![Die Karte Automatische Sicherungen: täglich um 03:00, sieben Dateien bleiben, darunter die Knöpfe zum Exportieren und Importieren der Einstellungen.](assets/screenshots/settings/export-import-dark.png#only-dark)
![Die Karte Automatische Sicherungen: täglich um 03:00, sieben Dateien bleiben, darunter die Knöpfe zum Exportieren und Importieren der Einstellungen.](assets/screenshots/settings/export-import-light.png#only-light)

## Auf einen neuen Server umziehen {#portable-settings-export-and-import}

1. Öffne auf dem alten Server **Einstellungen > System** und klicke auf **Einstellungen exportieren**. Schalte **Zugangsdaten** ein, um sie mitzunehmen.
2. Trage auf dem neuen Server vor dem ersten Start den alten `APP_KEY` in die Vorlage ein.
3. Klicke auf **Einstellungen importieren**, prüfe **Diese Datei enthält** und bestätige.

!!! warning "Der Schlüssel steckt nicht in der Datei"
    Mit einem anderen `APP_KEY` melden deine Repositories **wrong password**. Verloren ist nichts. Setze den alten Schlüssel, oder übernimm ihn mit dem [Notfall-Assistenten](emergency.md).

- Mit einem Anmeldepasswort ist die Datei damit gesperrt. Ohne eines enthält sie nie Zugangsdaten.
- Ein älteres BombVault kann eine gesperrte Datei nicht lesen.
- Ein Import ändert keine Sicherungen. Läuft gerade eine ZFS-Replik, wird er abgelehnt.
- Verweise auf Speicherorte, die es nicht mehr gibt, bleiben weg, und die Vorschau nennt sie.
