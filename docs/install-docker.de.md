# Mit Docker installieren

BombVault läuft auf jedem Linux-Host mit Docker.

## Mit Docker Compose {#compose}

1. Lege auf dem Server einen Ordner an und speichere das darin als `docker-compose.yml`. Ersetze `/srv/appdata` an beiden Stellen durch den Ordner mit den Daten deiner Container. Im Handbuch heißt er Host Data.

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: bombvault
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
          TZ: Europe/Berlin
        ports:
          - "3443:3443"
    ```

2. Öffne in diesem neuen Ordner ein Terminal und führe `docker compose up -d` aus.
3. Öffne `https://<host-ip>:3443/` und bestätige die Zertifikatswarnung.
4. Weiter geht es mit deiner [ersten Sicherung](first-backup.md).

Setze `TZ` auf deine Zeitzone, sonst laufen alle Zeitpläne in UTC. Im Repository liegt eine [längere Datei mit Kommentaren](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml), auch mit den Zeilen für VM-Sicherungen.

## Was anders ist als bei Unraid {#differences}

- **Kein Flash-Bereich.** Es gibt keinen Boot-Stick. Ist Host Data bei dir das ganze System (`/`), kannst du stattdessen auf der Seite **Sicherungen** über **Hinzufügen** die **Systemkonfiguration** sichern.
- **Keine Unraid-Benachrichtigungen.** Nimm einen der anderen [Kanäle](notifications.md).
- **VMs** sichert BombVault nur, wenn dein Host sie mit libvirt betreibt, einer verbreiteten VM-Verwaltung für Linux. BombVault muss den Host außerdem über SSH erreichen.
- **Die Daten eines Containers** findet BombVault über den Ordnernamen, Docker-Volumes, den Projektordner von Compose und ein Label. Siehe [So findet BombVault Container-Daten](configuration.md#backup-source-detection).

## Docker-Volumes {#volumes}

Ein Volume ist ein Speicher, den Docker selbst verwaltet. Liegt es außerhalb deines Datenordners, sichert BombVault es über einen Hilfscontainer. Der Container von BombVault braucht dafür das Recht `SYS_CHROOT`, das Docker von Haus aus vergibt.

Fehlt das Recht auf deinem Host, lässt die Sicherung das Volume aus und nennt es im Lauf. Binde dann einen Ordner ein, der deine Daten und Dockers Datenverzeichnis enthält, und setze `HOST_SOURCE_ROOT` darauf. Auf den meisten Hosts ist das `/`. So siehst du Dockers Datenverzeichnis:

```sh
docker info -f '{{.DockerRootDir}}'
```

## Andere Systeme {#other-hosts}

| System | So geht's |
|---|---|
| **ZimaOS, CasaOS** | Füge den [Community-Store](https://github.com/junkerderprovinz/zimaos-apps#install) hinzu und installiere BombVault daraus. Host Data ist `/DATA`. |
| **MOS** | Installiere es aus dem [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Host Data ist `/mnt/cache`. |
| **Synology** | Lege im Container Manager (DSM 7.2 oder neuer) ein Projekt aus der Compose-Datei an. |
| **Proxmox** | Lass es in einer VM oder einem LXC-Container mit Docker laufen. |
