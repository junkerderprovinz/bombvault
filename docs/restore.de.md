# Wiederherstellung

Von Haus aus landet die Sicherung neben dem Original, so ändert sich nichts an dem, was du jetzt hast.

![Die Seite Wiederherstellung mit den Bereichen als Kacheln, der Suche und der Karte Stacks.](assets/screenshots/restore/page-dark.png#only-dark)
![Die Seite Wiederherstellung mit den Bereichen als Kacheln, der Suche und der Karte Stacks.](assets/screenshots/restore/page-light.png#only-light)

## Schritt für Schritt {#window}

1. Öffne **Wiederherstellung** und wähle einen Bereich.
2. Tippe bei **Was willst du zurückholen?** einen Namen ein und klicke auf den Eintrag.
3. **Sicherung:** Die beste ist schon gewählt. Das ist die neueste. Hat BombVault etwas Verdächtiges gemeldet, eine [Anomalie](anomalies.md), ist es die letzte davor. **Vergleichen** zeigt, was sich zwischen zwei Sicherungen geändert hat.
4. **Quelle:** Liegt die Sicherung an mehreren Orten, suche dir einen aus. **Lokal** geht am schnellsten.
5. **Was:** Nimm **Alles** oder **Einzelne Dateien** und hake an, was du brauchst.
6. **Wohin:** siehe unten.
7. Lies **Was passiert** und klicke dann auf **Wiederherstellen**.

![Das Fenster zur Wiederherstellung beim Schritt Was, mit einzelnen angehakten Dateien.](assets/screenshots/restore/window-what-dark.png#only-dark)
![Das Fenster zur Wiederherstellung beim Schritt Was, mit einzelnen angehakten Dateien.](assets/screenshots/restore/window-what-light.png#only-light)

| Wohin | Was es macht |
|---|---|
| **Neben das Original** | Die Voreinstellung. Du bekommst einen zweiten Container `<name>-restored` mit eigenen Ports oder einen Ordner, der auf `-restored` endet. |
| **Original ersetzen** | Überschreibt, was dort liegt. **Vorher den heutigen Zustand sichern** ist an, damit du zurück kannst. Schlägt diese Sicherung fehl, startet die Wiederherstellung nicht. |
| **In einen Ordner** | Schreibt nur die Dateien. |
| **Als ZIP herunterladen** | Für den Flash, also den USB-Stick, von dem Unraid startet. Auf den laufenden Stick schreibt BombVault nie eine ganze Sicherung. |
| **In ein neues Dataset**, **In das Dataset zurückschreiben** | Für ZFS, siehe [Ein Dataset wiederherstellen](zfs-restore.md). |

Ist **Wiederherstellen** gesperrt, sagt dir sein (i) warum, etwa weil das Ziel zu voll oder ein Port belegt ist. Das Fenster listet auch auf, welche Dateien neu, ersetzt oder unverändert sind. Dateien am Ziel, die nicht in der Sicherung sind, bleiben.

Du kannst das Fenster schließen. Die Wiederherstellung läuft unter **Läuft gerade** weiter, und dort kannst du sie auch abbrechen.

## Beispiel: eine Datei zurückholen {#example-single-file}

Jemand hat die `config.php` von Nextcloud bearbeitet, und Nextcloud startet nicht mehr. Die Sicherung von 03:00 hat die heile Datei.

1. Öffne **Wiederherstellung**, wähle **Container** und tippe `nextcloud` ein.
2. Klicke auf `nextcloud`. Die Sicherung von 03:00 ist gewählt.
3. Lass **Quelle** auf **Lokal**.
4. Wähle bei **Was** den Punkt **Einzelne Dateien**, klappe die Ordner bis `config` auf und hake `config.php` an.
5. Wähle bei **Wohin** den Punkt **In einen Ordner** und nimm `user/restore`.
6. Klicke auf **Wiederherstellen**.

Die Datei liegt jetzt in `/mnt/user/restore/config.php`. Ersetze damit die alte `config.php` im Appdata-Ordner von Nextcloud, auf Unraid meist `/mnt/user/appdata/nextcloud`. Das geht mit dem Dateimanager deines Servers. Starte Nextcloud dann neu.

Willst du sie direkt zurückschreiben, wähle in Schritt 5 **Original ersetzen**. BombVault stoppt Nextcloud, schreibt nur die angehakte Datei und startet Nextcloud wieder.

![Das Fenster zur Wiederherstellung bei Was passiert, mit Original ersetzen ausgewählt.](assets/screenshots/restore/window-replace-dark.png#only-dark)
![Das Fenster zur Wiederherstellung bei Was passiert, mit Original ersetzen ausgewählt.](assets/screenshots/restore/window-replace-light.png#only-light)

Bricht eine Wiederherstellung mittendrin ab, bleibt der Container gestoppt, weil eine Datei halb geschrieben sein kann. Der Lauf sagt dir das.

## Mehrere Einträge auf einmal {#several}

1. Wähle die Einträge mit Strg+Klick, Umschalt+Klick oder **Auswählen** aus.
2. Klicke auf **Wiederherstellen**.
3. **Welche Sicherung:** **Empfohlene** oder **Ein Zeitpunkt für alle** mit Datum und Uhrzeit. Dann nimmt jeder Eintrag seine neueste Sicherung bis zu diesem Zeitpunkt.
4. **Wohin:** **Neben das Original** oder **Original ersetzen**.

Sie laufen nacheinander. **Nach diesem anhalten** beendet den Lauf früher, und **Fehlgeschlagene wiederholen** holt nur das Fehlgeschlagene nach. ZFS-Datasets stellst du einzeln wieder her. Die Selbstsicherung, also die Einstellungen von BombVault, holst du mit dem [Notfall-Assistenten](emergency.md) zurück.

![Mehrere Einträge wiederherstellen: eine Zeile je Eintrag mit ihrem Fortschritt.](assets/screenshots/restore/several-dark.png#only-dark)
![Mehrere Einträge wiederherstellen: eine Zeile je Eintrag mit ihrem Fortschritt.](assets/screenshots/restore/several-light.png#only-light)

## Ein ganzer Stack {#stacks}

Die Karte **Stacks** listet Compose-Projekte mit mindestens zwei gesicherten Containern. Ein Klick auf eines öffnet ein Fenster. Dort wählst du die Quelle und siehst das Ergebnis der Prüfung. Erst **Stack wiederherstellen** legt los und ersetzt alle Container des Projekts und seinen Projektordner durch die letzte Sicherung. Willst du den jetzigen Stand behalten, sichere die Container vorher. Mit **Nach der Wiederherstellung in Abhängigkeitsreihenfolge starten** starten die Datenbanken vor den Apps, die sie brauchen.

Lässt sich der Projektordner nicht wiederherstellen, kommen die Container zurück, bleiben aber gestoppt. Auch eine Datenbank, die nur einen Dump und keine Dateien hat, bleibt gestoppt, samt allem, was von ihr abhängt. Starte sie, [importiere den Dump](database-dumps.md#import) und starte dann den Rest.

## Danach {#after}

- Ein zweiter Container neben dem Original wird nicht von selbst gesichert. Willst du ihn behalten, öffne ihn unter **Sicherungen** und schalte im Tab **Einstellungen** den Schalter **Im Zeitplan** ein.
- Was während der Sicherung lief, startet wieder. Was gestoppt war, bleibt gestoppt.
- Soll ein Container oder eine VM nach **Original ersetzen** aus bleiben, schalte im Fenster unter **Wohin** die Option **Danach gestoppt lassen** ein.

## Wo die Dateien landen {#folders}

Unter **Einstellungen > Wiederherstellung > Ordner für Wiederherstellungen** legst du den **Standardordner für Wiederherstellungen** fest, auf Wunsch mit einer Ausnahme je Bereich. Solange du keinen wählst, landen die Dateien meist neben deinen Sicherungen, im Ordner `restore`. BombVault lehnt Ordner ab, die nicht auf eingehängtem Speicher liegen, denn auf Unraid wären sie nach einem Neustart weg.

## Weitere Wege {#page}

| Du willst | Hier geht's weiter |
|---|---|
| eine Datei, deren Ort du vergessen hast | [Datei finden](find-a-file.md) |
| wissen, was genau zurückkommt | [Was zurückkommt](restore-kinds.md) |
| einen neuen Server aus deinen Sicherungen | [Notfall-Assistent](emergency.md) |
| Sicherungen eines anderen Servers | [Von einem anderen Server wiederherstellen](restore-other-server.md) |
| Sicherungen eines anderen Programms | [Aus anderen Programmen übernehmen](import.md) |
