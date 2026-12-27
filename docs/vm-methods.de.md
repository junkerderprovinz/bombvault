# Wie VMs gesichert werden

Öffne unter **Sicherungen** eine VM und dann **Einstellungen**. Auf der Karte **VM** triffst du die Wahl.

## Eine Methode wählen {#per-vm-method}

| Methode | Was passiert | Voraussetzung |
|---|---|---|
| **Graceful (Herunterfahren)** | Die VM fährt herunter, wird gesichert und startet wieder. Das ist die Vorgabe und immer konsistent. | Ein Gast, der innerhalb von 10 Minuten herunterfährt |
| **Live-Snapshot** | Die VM läuft weiter. | Ihre Disk liegt auf `/mnt/cache` oder `/mnt/diskX`, nicht auf `/mnt/user`. Mit dem qemu Guest Agent wird die Sicherung sauberer. |

BombVault schaltet eine VM nie hart aus. Fährt der Gast nicht herunter, schlägt die Sicherung fehl und sagt das auch. Ist kein Live-Snapshot möglich, schlägt sie ebenfalls fehl, und die VM läuft weiter.

## Nur lesen, was sich geändert hat {#changed-blocks}

**Nur geänderte Blöcke** macht Sicherungen großer VMs schnell. Der erste Lauf liest alles, spätere nur die Änderungen. Jede Sicherung ist trotzdem vollständig.

Dafür braucht es:

- qcow2-Disks. Unraid legt von Haus aus raw-Disks an.
- eine VM, die während der Sicherung läuft
- libvirt mit der Backup-API, wie auf Unraid 7.3
- bis zu 4 GiB freien Platz unter `/config`

Fehlt etwas, nimmt BombVault die Methode von oben. Die Karte zeigt, welchen Weg der letzte Lauf genommen hat und warum.

Beim Wiederherstellen bekommst du eine einzelne flache qcow2-Datei mit demselben Inhalt, ohne Unraid-Snapshots. Dafür braucht jede Disk Platz in voller Größe, bei qcow2 doppelt.

!!! note "Checkpoints anderer Programme"
    Hat ein anderes Programm libvirt-Checkpoints an der VM hinterlassen, lösche sie vor dem Wiederherstellen.

## Was eine Sicherung auslässt {#left-out}

Der Lauf nennt diese Dinge:

- **Von außen durchgereichte Disks**, etwa eine `lun` oder eine Netzwerk-Disk, und Disks, die nur lesbar sind. Ein reines Blockgerät lässt die Sicherung fehlschlagen. ZFS-zvols funktionieren.
- **Den Zustand eines emulierten TPM.** Windows mit BitLocker fragt nach dem Wiederherstellen dann vielleicht nach seinem Wiederherstellungsschlüssel. Bewahre diesen Schlüssel gut auf.

## Eine VM wiederherstellen {#restore-fails}

- BombVault schreibt zuerst die Disks und zuletzt die Einstellungen der VM.
- Schlägt das Wiederherstellen fehl, nachdem die Disks schon verändert sind, bleibt die VM aus. Stelle dieselbe Sicherung noch einmal wieder her.
- Mit `virsh` erstellte Snapshots verhindern das Wiederherstellen an Ort und Stelle. Lösche sie vorher. [Die Snapshots von Unraid](vm-snapshots.md) sind kein Problem.
- Thin-Disks bleiben thin. Während eine geschrieben wird, kann sie ihre volle Größe belegen.
