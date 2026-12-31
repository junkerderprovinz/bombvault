---
hero:
  claim: Ein Backup einwerfen.
  accent: Eine Wiederherstellung zünden.
  text: Sicherung und vollständige Wiederherstellung für Unraid und andere Docker-Hosts. Container, VMs, Ordner, ZFS-Datasets und der Flash-Stick kommen so zurück, wie sie waren.
  buttons:
    - { text: Erste Schritte, link: getting-started/, primary: true }
    - { text: Praxisbeispiele, link: guides/ }
    - { text: Quellcode, link: "https://github.com/junkerderprovinz/bombvault" }
---

# BombVault

![Die Übersicht: der Statuskopf, was dich braucht, der Schutz jedes Bereichs und die Speicherorte.](assets/screenshots/overview/home-dark.png#only-dark)
![Die Übersicht: der Statuskopf, was dich braucht, der Schutz jedes Bereichs und die Speicherorte.](assets/screenshots/overview/home-light.png#only-light)

BombVault sichert deinen Server und holt ihn zurück: Docker-Container, virtuelle KVM-Maschinen, Ordner, ZFS-Datasets und den Unraid-Flash-Stick. Es läuft als ein einziger Docker-Container auf Unraid, TrueNAS SCALE, ZimaOS oder jedem anderen Docker-Host, und du bedienst es im Browser. Die Sicherungen laufen über [restic](https://restic.net), sie sind also verschlüsselt, inkrementell und dedupliziert.

## Wo du anfängst {#quick-start}

- **Neu hier?** [Installiere BombVault](getting-started.md) und starte dann deine [erste Sicherung](first-backup.md).
- **Du brauchst etwas zurück?** Geh zu [Wiederherstellung](restore.md). Ist der ganze Server weg, hilft der [Notfall-Assistent](emergency.md).
- **Du willst eine zweite Kopie anderswo?** [Füge einen Speicherort hinzu](storage-locations.md).
- **Etwas klappt nicht?** Die [Fehlersuche](troubleshooting.md) nennt die üblichen Ursachen.
- **Du liest lieber am Beispiel?** Die [Praxisbeispiele](guides.md) gehen echte Aufgaben mit Namen und Zahlen durch.

## Was gesichert wird {#what-bombvault-protects}

| Bereich | Was gesichert wird |
|---|---|
| **Container** | Der appdata-Ordner und die Container-Definition: Image, Variablen, Ports, Labels, Volumes. |
| **VMs** | Disk-Images, XML-Definition und UEFI-NVRAM, über SSH gelesen. |
| **Flash** | Der ganze Unraid-USB-Stick (`/boot`): Lizenz, Array-Konfiguration, Freigaben, Netzwerk, Plugins. |
| **Ordner** | Jeder Ordner auf dem Server. |
| **ZFS-Datasets** | Ein Dataset mit allen Datasets darunter, aus einem Snapshot gelesen. |
| **Selbstsicherung** | BombVaults eigene Einstellungen und Anmeldedaten. |

Jeder Container, jede VM, jedes Ordner-Set und jedes Dataset ist ein **Eintrag** mit einer eigenen Seite. Mehr Begriffe erklärt das [Glossar](glossary.md).

## Was eine Wiederherstellung dir bringt {#restore-is-the-star}

Ein Container kommt mit Image, Einstellungen und Daten in den Docker-Tab zurück. Eine VM kommt mit Disks und NVRAM in den VM Manager zurück, auch wenn sie gelöscht war. Normalerweise landet die Sicherung neben dem Original, und am Original ändert sich nichts. **Original ersetzen** sichert zuerst den jetzigen Stand, damit du zurück kannst.

!!! warning "Zwei Dinge solltest du beachten"
    - **Sichere dein Recovery-Kit.** Ohne den Schlüssel, dein Anmeldepasswort oder das Kit kann niemand die verschlüsselten Sicherungen öffnen. Siehe [Recovery-Kit](recovery-kit.md).
    - **Halte die Weboberfläche privat.** Wer sie öffnet, hat über den Docker-Socket und SSH praktisch Root auf dem Host. Setze ein Anmeldepasswort und lass den Port nicht ins Internet. Siehe [Sicherheit](security.md).

## So funktioniert es {#how-it-works}

```
Browser --HTTPS--> BombVault container
                   |- /var/run/docker.sock  -> stops, inspects and recreates containers
                   |- qemu+ssh://host       -> VMs, over SSH
                   |- /mnt/ -> /host/user   -> appdata, VM disks and local backups
                   |- /boot/ -> /host/boot  -> Unraid flash
                   |- /config               -> BombVault's own settings
                   '- storage locations     -> restic repositories, local or remote
```

## Mitwirkende {#credits}

- [VolumeVault](https://github.com/Darkdragon14/VolumeVault) von [@Darkdragon14](https://github.com/Darkdragon14) (Apache-2.0) gab BombVault die Ausgangsidee: Docker-Container mit einem Klick sichern und automatisch neu installieren.
- [restic](https://restic.net/) ist die Sicherungs-Engine, und [rclone](https://rclone.org/) liefert die Cloud-Anbindungen.
- Aus der Liste von [Mackup](https://github.com/lra/mackup) (GPL-3.0) weiß die Desktop-App, wo Programme unter Linux und macOS ihre Einstellungen speichern.
- Die meisten Symbole auf den Knöpfen stammen aus dem freien Set Core Solid von [Streamline](https://streamlinehq.com) ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), [Quelle](https://github.com/webalys-hq/streamline-vectors)). Die anderen kommen aus Font Awesome Free, Material Design Icons, Simple Icons und Tabler Icons oder wurden für das Projekt gezeichnet.

## Lizenz {#license}

Copyright (C) 2026 Junker der Provinz. BombVault ist freie Software unter der [GNU Affero General Public License v3.0](https://github.com/junkerderprovinz/bombvault/blob/main/LICENSE). Du darfst es ausführen, untersuchen, weitergeben und ändern. Wenn du es verteilst oder eine geänderte Version als Netzwerkdienst betreibst, musst du deinen Quellcode unter derselben Lizenz veröffentlichen und die Urheber- und Namensnennungen behalten.

Der Name „BombVault“, sein Logo und sein Erscheinungsbild fallen nicht unter die Lizenz. Ein Fork braucht einen eigenen Namen und ein eigenes Erscheinungsbild.

## Links {#links}

- [Quellcode](https://github.com/junkerderprovinz/bombvault) und [Issues](https://github.com/junkerderprovinz/bombvault/issues)
- [Unraid-Support-Thread](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/)
