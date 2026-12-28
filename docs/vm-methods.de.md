# Wie VMs gesichert werden

Öffne unter **Sicherungen** eine VM und dann **Einstellungen**. Auf der Karte **VM** triffst du die Wahl.

## Eine Methode wählen {#per-vm-method}

| Methode | Was passiert | Voraussetzung |
|---|---|---|
| **Graceful (Herunterfahren)** | Die VM fährt herunter, wird gesichert und startet wieder. Das ist die Vorgabe und immer konsistent. | Ein Gast, der innerhalb von 10 Minuten herunterfährt |
| **Live-Snapshot** | Die VM läuft weiter. | Ihre Disk liegt auf `/mnt/cache` oder einer einzelnen Platte wie `/mnt/disk1`, nicht auf `/mnt/user`. Den Pfad zeigt Unraid beim Bearbeiten der VM. Läuft in der VM das Hilfsprogramm qemu Guest Agent, wird die Sicherung sauberer. |

BombVault schaltet eine VM nie hart aus. Fährt der Gast nicht herunter, schlägt die Sicherung fehl und sagt das auch. Ist kein Live-Snapshot möglich, schlägt sie ebenfalls fehl, und die VM läuft weiter.

## Nur lesen, was sich geändert hat {#changed-blocks}

**Nur geänderte Blöcke** macht Sicherungen großer VMs schnell. Der erste Lauf liest alles, spätere nur die Änderungen. Jede Sicherung ist trotzdem vollständig.

Dafür braucht es:

- Disks im Format qcow2. Unraid nimmt von Haus aus das Format raw. Welches deine VM hat, steht dort beim Bearbeiten der VM.
- eine VM, die während der Sicherung läuft
- eine Version von libvirt, dem Programm hinter den VMs, die geänderte Blöcke ausgeben kann, wie auf Unraid 7.3
- bis zu 4 GiB freien Platz unter `/config`

Fehlt etwas, nimmt BombVault von selbst die Methode von oben. Die Karte zeigt, welchen Weg der letzte Lauf genommen hat und warum.

Beim Wiederherstellen bekommst du eine einzelne flache qcow2-Datei mit demselben Inhalt, ohne Unraid-Snapshots. Dafür braucht jede Disk Platz in voller Größe, bei qcow2 doppelt.

!!! note "Checkpoints anderer Programme"
    Hat ein anderes Programm libvirt-Checkpoints an der VM hinterlassen, lösche sie vor dem Wiederherstellen. Im Terminal des Servers zeigt `virsh checkpoint-list <vm>` ihre Namen, und `virsh checkpoint-delete <vm> <name>` löscht einen.

## Was eine Sicherung auslässt {#left-out}

Der Lauf nennt diese Dinge:

- **Von außen durchgereichte Disks**, etwa eine `lun` oder eine Netzwerk-Disk, und Disks, die nur lesbar sind.
- **Den Zustand eines emulierten TPM.** Windows mit BitLocker fragt nach dem Wiederherstellen dann vielleicht nach seinem Wiederherstellungsschlüssel. Bewahre diesen Schlüssel gut auf.

Reichst du der VM eine echte Festplatte als Gerät durch, etwa `/dev/disk/by-id/...`, schlägt die ganze Sicherung fehl. ZFS-Volumes (zvols) werden mitgesichert.

## Eine VM wiederherstellen {#restore-fails}

- BombVault schreibt zuerst die Disks und zuletzt die Einstellungen der VM.
- Schlägt das Wiederherstellen fehl, nachdem die Disks schon verändert sind, bleibt die VM aus. Stelle dieselbe Sicherung noch einmal wieder her.
- Mit `virsh` oder auf der Seite [**Snapshots**](snapshots.md) erstellte Snapshots verhindern das Wiederherstellen an Ort und Stelle. Lösche sie vorher auf dieser Seite. [Die Snapshots von Unraid](vm-snapshots.md) sind kein Problem.
- Disks, die nur den benutzten Platz belegen (thin), bleiben so. Während eine geschrieben wird, kann sie ihre volle Größe belegen.
