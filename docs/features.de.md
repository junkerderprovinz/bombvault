# Funktionen

Was BombVault kann, mit einem Link zu jeder Seite.

## Sichern {#backup-scope}

| | |
|---|---|
| [Container](backups.md#what-is-saved) | Appdata und Definition, mit [Datenbank-Dumps](database-dumps.md) |
| [VMs](vm-methods.md) | Heruntergefahren oder live, oder nur geänderte Blöcke |
| [Flash-Stick](entry.md#settings-tab) | Der ganze Boot-Stick, auch als ZIP |
| [Ordner](backups.md#add) | Jeder Ordner auf dem Server |
| [ZFS-Datasets](zfs-datasets.md) | Ein ganzer Baum aus einem Snapshot, wenn du magst mit [Replik](zfs-replica.md) |
| [Handy](android.md) und [Computer](desktop.md) | Apps, Ordner und Festplattenabbilder |

## Planen {#storage-scheduling}

- [Pläne](schedules.md) für alles, einen Bereich oder einen Eintrag
- [Warten](app-busy.md), während jemand einen Film schaut
- [Kurze Stopps](stop-containers.md) für einzelne Container und für ganze Stacks, also Container, die zusammengehören
- [Updates](stop-containers.md#updates) nach einer guten Sicherung

## Speichern {#storage}

- [Speicherorte](storage-locations.md): NAS, rest-server, SFTP, S3 und Cloud-Laufwerke
- [Off-site-Kopien](offsite-copies.md) mit Tempolimits
- [Aufbewahrungsregeln](retention.md) je Speicherort
- [Löschschutz](delete-protection.md) mit Test

## Wiederherstellen {#restore}

- [Ein Fenster](restore.md) für jede Art, von Haus aus neben das Original
- [Einzelne Dateien](restore.md#example-single-file), [mehrere Einträge](restore.md#several) und [Stacks](restore.md#stacks)
- [Suche](find-a-file.md) nach einer Datei in allen Sicherungen
- [Notfall-Assistent](emergency.md) für einen neuen Server
- [Import](import.md) aus Appdata.Backup, Duplicati, Duplicacy und Borg

## Im Blick behalten {#insight-verification-monitoring}

- [Übersicht](overview.md) mit allem, was dich braucht
- [Anomalien](anomalies.md), die auf Ransomware oder verlorene Daten hindeuten
- Eine Prüfung der [SQLite-Dateien](anomalies.md#sqlite) in deinen Sicherungen, die eine beschädigte meldet, solange es noch eine gute Sicherung gibt
- [Wiederherstellungsprüfungen und Start-Tests](entry.md#verify-tab)
- [Benachrichtigungen](notifications.md) an zehn Arten von Kanälen
- [API](api.md), [Home Assistant](home-assistant.md), Prometheus und [MCP](mcp.md)

## Mehrere Server {#several-servers}

- [Koppeln](pairing.md) mit zwölf Wörtern
- [Rollen](roles.md): Empfänger, Abholer, ZFS-Server, Schlüsselhüter
- [Knoten](nodes.md): Plane die Sicherungen eines VPS oder Computers von zu Hause
- [Gemeinsames Repository](shared-repository.md) für Daten, die mehrere Server gemeinsam haben

## Sicherheit {#ransomware-protection}

- [Verschlüsselte Sicherungen](encryption.md) und Einstellungen
- [Zwei-Faktor-Authentifizierung und Passkeys](login.md)
- [Recovery-Kit](recovery-kit.md) und [Schlüsselhüter](key-keeper.md)
