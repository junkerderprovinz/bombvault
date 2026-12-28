# VMs auf TrueNAS

## Einrichten {#truenas-socket}

1. Schalte in TrueNAS unter **System > Services** den SSH-Dienst ein.
2. Kopiere in BombVault den öffentlichen Schlüssel unter **Einstellungen > Anbindungen > Host-SSH**. Bearbeite dann in TrueNAS unter **Credentials > Users** den Benutzer **root** und füge ihn in das Feld für den öffentlichen SSH-Schlüssel ein.
3. Öffne in TrueNAS **Apps**, wähle BombVault und klicke auf **Edit**. Trage im YAML unter `environment:` diese Zeile mit der IP deines TrueNAS ein, eingerückt wie die anderen dort:

    ```yaml
    LIBVIRT_URI: qemu+ssh://root@192.168.1.30/system?socket=/run/truenas_libvirt/libvirt-sock
    ```

4. Gib der App die Capability `SETPCAP`. Das [YAML für TrueNAS](install-truenas.md#custom-app) enthält sie schon.
5. Klicke unter **Einstellungen > Anbindungen > Host-SSH** auf **Verbindung testen**.

`LIBVIRT_HOST`, `LIBVIRT_SSH_USER` und `LIBVIRT_SSH_PORT` brauchst du nicht. BombVault liest sie aus der Adresse. Willst du nicht root benutzen, nimm ein Admin-Konto, das Befehle als Verwalter ausführen darf (`sudo`). ZFS-Datasets brauchen dann [mehr Rechte](zfs-datasets.md#truenas).

!!! warning "Prüfe eine wiederhergestellte VM in TrueNAS"
    BombVault stellt VMs an der Oberfläche von TrueNAS vorbei wieder her, und TrueNAS kann die Einstellungen später überschreiben. Öffne die VM nach dem Wiederherstellen in TrueNAS. Fehlt dort eine Einstellung, trage sie nach.

## Disks auf zvols {#truenas-zvols}

TrueNAS speichert die Disks von VMs meist als zvol, ein Volume direkt in ZFS statt einer Datei. BombVault erstellt einen ZFS-Snapshot, liest die Disk daraus und entfernt den Snapshot wieder. Gespeichert wird nur, was sich geändert hat.

Bevor beim Wiederherstellen ein zvol überschrieben wird, erstellt BombVault den Snapshot `<dataset>@bombvault-before-restore-<time>`. Entferne ihn mit `zfs destroy`, sobald die VM läuft.

- **VM exportieren** lässt zvols aus.
- **Auf einem anderen Server** gibt es den ZFS-Pool der Disks vielleicht nicht. Holst du die VM [aus einem alten Sicherungsordner](restore-other-server.md#old-backup-folder) zurück, stehen in ihrer Zeile dann die Pools dieses Servers. Wähle den, in den die Disks sollen. Ihr Pfad im Pool bleibt gleich. Hat der Server nur einen Pool, ist er schon ausgewählt.

## TPM {#truenas-vtpm}

Der Zustand eines emulierten TPM, wie ihn Gäste mit Windows 11 haben, ist nicht in der Sicherung. Der Lauf weist darauf hin. Bewahre den BitLocker-Wiederherstellungsschlüssel auf.

## Namen {#truenas-names}

TrueNAS gibt VMs interne Namen, etwa `1_debian`, oder unter TrueNAS 26 eine UUID. Die Liste zeigt den Namen, den du gewählt hast. Legt TrueNAS 26 eine VM neu an, gilt sie als neuer Eintrag.
