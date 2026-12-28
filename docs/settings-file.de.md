# Einstellungen sichern und umziehen

BombVault kann alle Einstellungen in eine Datei schreiben, für den Umzug auf einen neuen Server oder um einen Fehler rückgängig zu machen.

## Automatisch {#automatic}

Hat sich etwas geändert, sichert BombVault um 03:00 seine Einstellungen und behält die letzten sieben Dateien. Das stellst du unter **Einstellungen > System > Automatische Sicherungen** ein.

Die Dateien liegen in `/config/settings-copies`, auf Unraid ist das `/mnt/user/appdata/bombvault/settings-copies`. Um einen Fehler rückgängig zu machen, kopiere eine davon auf deinen Computer und wähle sie mit **Einstellungen importieren** aus.

![Die Karte Automatische Sicherungen: täglich um 03:00, sieben Dateien bleiben, darunter die Knöpfe zum Exportieren und Importieren der Einstellungen.](assets/screenshots/settings/export-import-dark.png#only-dark)
![Die Karte Automatische Sicherungen: täglich um 03:00, sieben Dateien bleiben, darunter die Knöpfe zum Exportieren und Importieren der Einstellungen.](assets/screenshots/settings/export-import-light.png#only-light)

## Auf einen neuen Server umziehen {#portable-settings-export-and-import}

1. Setze auf dem alten Server unter **Einstellungen > Sicherheit** ein Anmeldepasswort, falls er keines hat. Es sperrt die Datei.
2. Öffne **Einstellungen > System**, schalte **Zugangsdaten** ein und klicke auf **Einstellungen exportieren**.
3. Klicke auf dem neuen Server vor der ersten Sicherung auf **Einstellungen importieren**. Gib das Passwort ein, prüfe **Diese Datei enthält** und bestätige.

!!! warning "Ohne Passwort oder Zugangsdaten fehlt der Schlüssel"
    Nur eine gesperrte Datei mit Zugangsdaten enthält auch den Schlüssel deiner Sicherungen. Fehlt er, melden deine Repositories **wrong password**. Verloren ist nichts. Übernimm ihn mit dem [Notfall-Assistenten](emergency.md).

- Ein älteres BombVault kann eine gesperrte Datei nicht lesen.
- Ein Import ändert keine Sicherungen. Wird gerade eine [ZFS-Replik](zfs-replica.md) gesendet, warte, bis sie fertig ist.
- Verweise auf Speicherorte, die es nicht mehr gibt, bleiben weg, und die Vorschau nennt sie.
