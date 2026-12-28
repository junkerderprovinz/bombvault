# Wenn die App beschäftigt ist

Eine Sicherung stoppt ihren Container. Mit dieser Karte wartet eine geplante Sicherung, solange jemand die App nutzt, und versucht es später noch einmal. Eine Sicherung, die du selbst startest, wartet nie.

![Die Karte Wenn die App beschäftigt ist eines Plex-Containers mit eingerichteter Aktivitätsprüfung.](assets/screenshots/backups/app-busy-dark.png#only-dark)
![Die Karte Wenn die App beschäftigt ist eines Plex-Containers mit eingerichteter Aktivitätsprüfung.](assets/screenshots/backups/app-busy-light.png#only-light)

## Einrichten {#app-busy}

Öffne den Container unter **Sicherungen**, dann seinen Tab **Einstellungen**, und geh zu **Wenn die App beschäftigt ist**.

| Einstellung | Was sie macht |
|---|---|
| **Aktivitätsprüfung** | Fragt Plex, Jellyfin oder Emby, ob gerade jemand schaut. Für Plex musst du nichts weiter eintragen. Bei Jellyfin und Emby erstellst du im Dashboard einen API-Schlüssel, also ein Passwort für Programme, und trägst ihn bei **API-Schlüssel** ein. |
| **Pausierte Sitzungen ignorieren nach** | Nach dieser Zeit zählt ein pausierter Film nicht mehr. |
| **Sichern, wenn der Server nicht antwortet** | An: Die Sicherung läuft. Aus: Sie wartet. |
| **Warten, solange der Container Daten sendet** | Für andere Apps. Die Sicherung wartet, bis der Container eine Weile kaum noch Daten sendet. Die Grenze stellst du bei **Beschäftigt ab** ein, die Minuten bei **Ruhig für**. |
| **Neuer Versuch alle** | Die Zeit zwischen zwei Versuchen. |
| **Nur in einem Zeitfenster versuchen** | Beschränkt die Versuche auf diese Stunden. |
| **Höchstens warten** | Die längste Wartezeit. |
| **Am Ende der Wartezeit** | **Aufgeben** lässt sie ausfallen und meldet das auf der Übersicht unter **Braucht dich**. **Trotzdem sichern** stoppt den Container. |

Eine wartende Sicherung zeigt **Zurückgestellt** mit der Uhrzeit des nächsten Versuchs. Der Rest des Laufs geht weiter. Du bekommst eine Nachricht, wenn das Warten beginnt, und eine, wenn es endet.

## Beispiel: Plex wartet, solange jemand schaut {#example-plex}

Die Gesamtsicherung läuft um 03:00. Kein Film soll abbrechen, aber Plex soll noch vor dem Morgen gesichert werden.

1. Öffne **Sicherungen**, klicke auf `plex`, dann **Einstellungen**.
2. Stelle **Aktivitätsprüfung** auf **Plex**.
3. Stelle **Pausierte Sitzungen ignorieren nach** auf `30` min.
4. Stelle **Neuer Versuch alle** auf `15` min.
5. Schalte **Nur in einem Zeitfenster versuchen** ein und setze es auf `22:00` und `06:00`.
6. Stelle **Höchstens warten** auf `3` h und **Am Ende der Wartezeit** auf **Trotzdem sichern**.

Um 03:00 schaut noch jemand, also wartet die Sicherung. Der Film endet um 04:10, und der Versuch um 04:15 sichert Plex. Liefe der Film bis 06:00, würde Plex dann trotzdem gesichert.

## Deine eigene Prüfung {#own-check}

Kennst du einen Befehl, der zeigt, ob die App beschäftigt ist? Dann trage ihn im selben Tab unter **Befehle vorher und nachher** bei **Befehl vor der Sicherung** ein. Er läuft im Container. Dieses Beispiel ist für einen Spielserver, der die Zahl der Spieler in die Datei `/tmp/players` schreibt:

```sh
[ "$(cat /tmp/players)" = 0 ] || exit 75
```

Ersetze `cat /tmp/players` durch einen Befehl, der `0` ausgibt, wenn niemand die App nutzt. Gibt er etwas anderes aus, endet die Zeile mit dem Code 75, und die Sicherung wartet. Jeder andere Code außer 0 lässt sie fehlschlagen.

## Ein einfacherer Weg {#idle}

**Warten, bis die App ruht** im selben Tab startet die Sicherung, sobald die App ruhig ist. Was als ruhig gilt, stellst du unter **Einstellungen > Zeitplan > Ruhe vor der Sicherung** ein: **CPU unter**, **Verkehr unter** und **Mindestens**. Bei einem Container im Host-Netz zählt nur die CPU.

Etwas klappt nicht? Siehe [Eine Sicherung steht auf Zurückgestellt](troubleshooting-backups.md#deferred-backups).
