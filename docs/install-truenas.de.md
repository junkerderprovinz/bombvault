# Auf TrueNAS SCALE installieren

Es gibt zwei Wege. Nimm die Custom App, wenn du ZFS-Datasets sichern willst.

## Aus dem Katalog {#catalog}

Öffne **Apps > Discover Apps**, suche nach BombVault und installiere es. Diese App kann keine ZFS-Datasets sichern, weil der Katalog die nötige Mount-Einstellung nicht erlaubt.

## Als Custom App {#custom-app}

1. Öffne **Apps > Discover Apps** und wähle dann **Install via YAML** im Menü neben **Custom App**.
2. Füge das ein und setze deinen Pool anstelle von `tank` ein:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        hostname: bombvault
        restart: unless-stopped
        cap_drop: [ALL]
        cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
        environment:
          PLATFORM: truenas
          HOST_SOURCE_ROOT: /mnt/tank
          HOST_MOUNT_ROOT: /mnt/tank
          # For VM backups:
          # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
        volumes:
          - /mnt/tank/apps/bombvault:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - type: bind
            source: /mnt/tank
            target: /mnt/tank
            bind:
              propagation: rslave
        ports:
          - "30624:3443"
    ```

3. Öffne `https://<truenas-ip>:30624/`.

Behalte alle sieben Capabilities. Ohne `SETPCAP` schlagen VM-Sicherungen fehl. Ohne `SYS_CHROOT` bleiben Container während ihrer ganzen Sicherung gestoppt.

## Bevor du dich darauf verlässt {#data}

!!! warning "Daten in einem ixVolume werden nicht gesichert"
    Eine App mit ixVolume-Speicher hält ihre Daten unter `/mnt/.ix-apps`, und da kommt BombVault nicht hin. Es sichert dann nur die Definition der App und nennt die Ordner, die es ausgelassen hat. Wähle für jede App, deren Daten du sichern willst, den Speicher **Host Path** unterhalb deines Ordners für Host Data.

## VMs und ZFS-Datasets {#ssh}

BombVault erreicht TrueNAS über SSH als root.

1. Schalte unter **System > Services** den SSH-Dienst ein.
2. Kopiere in BombVault den öffentlichen Schlüssel unter **Einstellungen > Anbindungen > Host-SSH**.
3. Trage ihn unter **Credentials > Users** beim Benutzer root ein.
4. Für VMs setzt du außerdem `LIBVIRT_URI` wie im YAML oben.

Mehr dazu: [VMs auf TrueNAS](vm-truenas.md) und [ZFS-Datasets auf TrueNAS](zfs-datasets.md#truenas). Eine [Replik](zfs-replica.md) nutzt einen eigenen Schlüssel, den ihr Dialog anzeigt.

## Eine App wiederherstellen {#restore}

- **Eine gelöschte App:** Installiere sie zuerst in TrueNAS unter demselben Namen neu und stelle dann ihre Daten in BombVault wieder her. Bis dahin lehnt die Wiederherstellung ab und nennt das fehlende Netzwerk.
- **Neben das Original** ergibt einen schlichten Docker-Container. Er läuft, aber die Seite Apps führt ihn nicht auf.
- **Importierst du einen Datenbank-Dump** in einen Datenordner, der ein eigenes Dataset ist, wandert der alte Inhalt in einen Ordner daneben. Das Dataset darüber braucht dafür Platz.

Was sonst noch anders ist als bei Unraid, steht unter [Mit Docker installieren](install-docker.md#differences).
