# Probleme mit dem Speicher

## Die Off-site-Kopie ist nicht gelaufen {#my-off-site-copy-did-not-happen-after-a-backup}

1. Schau auf der Übersicht unter **Braucht dich** nach. Eine fehlgeschlagene Kopie sagt, warum.
2. Öffne die Seite des Speicherorts und prüfe **Wann kopieren**. Der Bereich kann auch unter **Einstellungen > Zeitplan > Off-site-Kopien pro Bereich** einen Plan haben.
3. Klicke in der Karte **Off-site-Kopien** auf **Jetzt replizieren**.

## Kopien warten auf eine Entscheidung {#copies-paused}

BombVault wurde neu eingerichtet und weiß nicht, welche Einträge du ausgelassen hattest. Siehe [Nach einem Neuaufbau](offsite-copies.md#after-a-rebuild).

## Die Off-site-Kopie der letzten Sicherung läuft noch {#copy-still-running}

Warte, bis die Übersicht nicht mehr **Off-site-Kopie läuft** zeigt. Eine erste Kopie kann Stunden dauern.

## Ein Speicherort lässt sich nicht speichern {#location-refused}

| Grund | Was du tust |
|---|---|
| Er liegt in einem anderen Repository oder enthält eines | Wähle einen anderen Ordner. |
| Er ist der eigene Ordner eines Bereichs | Wähle einen anderen Ort. Eine Kopie auf sich selbst bringt nichts. |
| Er ist ein Repository, das du eingerichtet hast | Wähle einen anderen Ort, oder entferne zuerst das Repository. |
| Ein voller Pfad wie `/mnt/user/backups` | Gib `user/backups` ein. |
| Kein Off-site-Ziel dieses Bereichs | Aktualisiere BombVault. |

## Das Repository ist weg {#repository-gone}

Meist ist die entfernte Platte nicht eingehängt. Hänge sie ein und sichere noch einmal. Nur wenn du sie absichtlich geleert hast, klicke auf **Hier ein neues Repository anlegen**.

## Einem Zertifikat wird nicht vertraut {#a-rest-servers-certificate-is-not-trusted}

Kopiere das Zertifikat des Servers als PEM-Datei nach `/config/certs` (auf Unraid `appdata/bombvault/certs`) und teste noch einmal.

## Eine Cloud-Anmeldung ist abgelaufen {#cloud-sign-in-expired}

Klicke auf der Seite des Speicherorts auf **Verbindung ändern** und melde dich neu an. Deine Sicherungen bleiben.

- **iCloud Drive** beendet jede Anmeldung nach 30 Tagen.
- **OneDrive** fragt vielleicht, welches Laufwerk du nehmen willst.

## Der freie Platz wirkt falsch {#the-disk-space-warning-does-not-match-the-unraid-dashboard}

Bei `/mnt/user` ist es der freie Platz des ganzen Arrays. S3, B2 und rest-server melden keinen, deshalb steht dort **Größe unbekannt**.

## Eine ZFS-Replik stoppt, weil das Ziel neuer ist {#replica-target-newer}

Die Karte **Replik** nennt unter **Ziel zurücksetzen auf** einen Snapshot. Führe auf dem Ziel `zfs rollback -r` auf ihn aus und klicke dann auf **Jetzt replizieren**. Siehe [Beide Seiten zurücksetzen](zfs-replica-use.md#rollback).

## Ein anderer Benutzer kann die lokalen Sicherungen nicht lesen {#repository-permissions}

Aktualisiere BombVault. Nur die Selbstsicherung bleibt allein für root lesbar, weil sie deine Einstellungen enthält.
