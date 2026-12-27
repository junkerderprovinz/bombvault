# VMs mit Unraid-Snapshots

Ein Snapshot im VM Manager von Unraid legt zur Disk eine weitere Datei an. Eine Disk mit zwei Snapshots besteht aus drei Dateien.

## Was BombVault macht {#unraid-snapshots}

- **Sicherung:** Gesichert werden alle Dateien und die Snapshot-Liste von Unraid. Fehlt eine Datei, schlägt die Sicherung fehl und nennt sie.
- **Live-Snapshot:** Deine Snapshots bleiben, wie sie sind.
- **Original ersetzen:** Alle Dateien und die Snapshot-Liste kommen zurück.
- **Neben das Original:** Die Kopie hat eigene Dateien und startet, aber der VM Manager zeigt für sie keine Snapshots.
- **Nur geänderte Blöcke:** Beim Wiederherstellen entsteht eine einzelne Datei ohne Snapshots.

Du bekommst die Disk immer so, wie sie in der gewählten Sicherung war, auch wenn du seitdem Snapshots erstellt oder zusammengeführt hast.

## Beispiel: eine VM mit zwei Snapshots {#example-unraid-snapshots}

`homeassistant` hat zwei Snapshots und läuft ständig.

**Sichern**

1. Öffne **Sicherungen**, klicke auf `homeassistant` und dann auf **Einstellungen**.
2. Stelle **Methode** auf **Live-Snapshot** und lass **Nur geänderte Blöcke** aus.
3. Klicke auf **Jetzt sichern**. Die VM läuft weiter, und danach sind beide Snapshots noch da.

**Den Stand von gestern ansehen**

1. Öffne **Wiederherstellung**, wähle **VMs** und klicke auf `homeassistant`.
2. Behalte die ausgewählte Sicherung und wähle **Neben das Original**.
3. Klicke auf **Wiederherstellen**. Du bekommst eine zweite VM, deren Name auf `-restored` endet.

**Zurücksetzen**

Wähle stattdessen **Original ersetzen**. BombVault sichert den jetzigen Stand, fährt die VM herunter, schreibt die Dateien zurück und startet sie wieder.
