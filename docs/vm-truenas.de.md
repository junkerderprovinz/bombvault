# VMs auf TrueNAS

## Einrichten {#truenas-socket}

1. Schalte unter **System > Services** den SSH-Dienst ein.
2. Kopiere in BombVault den öffentlichen Schlüssel unter **Einstellungen > Anbindungen > Host-SSH**. Trage ihn unter **Credentials > Users** bei **root** ein.
3. Setze `LIBVIRT_URI` im YAML der App, mit der Adresse deines TrueNAS:

    ```sh
    LIBVIRT_URI=qemu+ssh://root@192.168.1.30/system?socket=/run/truenas_libvirt/libvirt-sock
    ```

4. Gib der App die Capability `SETPCAP`. Das [YAML für TrueNAS](install-truenas.md#custom-app) enthält sie schon.
5. Klicke unter **Einstellungen > Anbindungen > Host-SSH** auf **Verbindung testen**.

`LIBVIRT_HOST`, `LIBVIRT_SSH_USER` und `LIBVIRT_SSH_PORT` brauchst du nicht. BombVault liest sie aus der Adresse. Für einen anderen Benutzer als root nimm ein Admin-Konto mit sudo. ZFS-Datasets brauchen dann [mehr Rechte](zfs-datasets.md#truenas).

!!! warning "TrueNAS rechnet mit seinen eigenen Werkzeugen"
    BombVault ändert VMs mit `virsh`, an der Oberfläche von TrueNAS vorbei. TrueNAS kann so eine Änderung später überschreiben.

## Disks auf zvols {#truenas-zvols}

BombVault erstellt einen ZFS-Snapshot, liest die Disk daraus und entfernt den Snapshot wieder. Unveränderte Blöcke werden nicht noch einmal gespeichert.

Bevor beim Wiederherstellen ein zvol überschrieben wird, erstellt BombVault den Snapshot `<dataset>@bombvault-before-restore-<time>`. Entferne ihn mit `zfs destroy`, sobald die VM läuft.

- **VM exportieren** lässt zvols aus.
- **Auf einem anderen Server** braucht das Wiederherstellen einen Ziel-Pool. Im Fenster gibt es dafür kein Feld. Nimm den Parameter `zvolPool` von `POST /api/foreign/restore`.

## TPM {#truenas-vtpm}

Der Zustand eines emulierten TPM, wie ihn Gäste mit Windows 11 haben, ist nicht in der Sicherung. Der Lauf weist darauf hin. Bewahre den BitLocker-Wiederherstellungsschlüssel auf.

## Namen {#truenas-names}

TrueNAS gibt VMs interne Namen, etwa `1_debian`, oder unter TrueNAS 26 eine UUID. Die Liste zeigt den Namen, den du gewählt hast. Legt TrueNAS 26 eine VM neu an, gilt sie als neuer Eintrag.
