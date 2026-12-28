# Aus anderen Programmen übernehmen

All das findest du auf der Seite **Wiederherstellung** unter **Andere Quellen**.

## Plugin Appdata.Backup {#appdata-backup}

1. Sichere jeden Container einmal mit BombVault. So kennt BombVault die Einstellungen des Containers.
2. Klicke auf **Aus dem Appdata.Backup-Plugin übernehmen** und wähle den Sicherungsordner des Plugins.

Jedes Archiv wird zu einem Wiederherstellungspunkt mit seinem alten Datum. Die Archive selbst bleiben, wie sie sind, und ein zweiter Import überspringt, was schon da ist. Aufbewahrungsregeln löschen importierte Wiederherstellungspunkte nie, also entfernst du sie selbst, wenn du sie nicht mehr brauchst.

## Aufträge aus Duplicati, Duplicacy oder Borg {#jobs}

BombVault übernimmt die Einstellungen dieser Aufträge als Ordner-Sets und macht dann eine eigene erste Sicherung. Die alten Sicherungen liest es nicht. Die bleiben beim alten Programm.

1. Klicke auf **Aufträge aus Duplicati, Duplicacy oder Borg**.
2. Wähle die Dateien oder den Ordner:

    | Programm | Was du wählst |
    |---|---|
    | **Duplicati** | Jeden Auftrag, exportiert als `.json`. Verschlüssele die Datei beim Export nicht. Lässt du Duplicati die gespeicherten Passwörter mit hineinschreiben, musst du die Zugangsdaten nicht neu eingeben. |
    | **Duplicacy** | Den Ordner von Duplicacy Web mit `duplicacy.json` oder einen Ordner mit `.duplicacy`. |
    | **borgmatic** | Den Konfigurationsordner, etwa `/etc/borgmatic.d`. |
    | **Vorta** | Jedes Profil, exportiert als `.json` ohne sein Passwort. |

3. Prüfe die Vorschau. Wo BombVault einen Ordner nicht gefunden hat, wählst du ihn selbst, und fehlende Zugangsdaten gibst du ein.

    ![Die Vorschau eines Duplicati-Auftrags mit Ordner, Zeitplan und Speicherort.](assets/screenshots/restore/import-jobs-dark.png#only-dark)
    ![Die Vorschau eines Duplicati-Auftrags mit Ordner, Zeitplan und Speicherort.](assets/screenshots/restore/import-jobs-light.png#only-light)

4. Bestätige.

Ordner, die meisten Ausschlüsse, die Größengrenze und der Zeitplan kommen mit. Sets aus borgmatic folgen dem Zeitplan für Ordner. Notizen unter jedem Auftrag sagen dir, was nicht mitgekommen ist.

Die neuen Sicherungen kommen in einen Ordner `bombvault`, den BombVault am bisherigen Ziel anlegt. Das klappt, wenn dieses Ziel ein lokaler Ordner, S3, B2, SFTP oder rclone ist. Bei Borg liegt der neue Ordner neben dem alten Repository, und ein Borg-Server muss SFTP anbieten.

## Ein altes BombVault {#old-bombvault}

Siehe [Aus einem alten Sicherungsordner](restore-other-server.md#old-backup-folder).
