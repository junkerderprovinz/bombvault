# Mit Docker installieren

BombVault läuft auf jedem Linux-Host mit Docker.

## Mit Docker Compose {#compose}

1. Speichere das als `docker-compose.yml`. Setze an beiden Stellen den Ordner mit den Daten deiner Container anstelle von `/srv/appdata` ein:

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

2. Führe `docker compose up -d` aus.
3. Öffne `https://<host-ip>:3443/` und bestätige die Zertifikatswarnung.
4. Weiter geht es mit deiner [ersten Sicherung](first-backup.md).

Setze `TZ` auf deine Zeitzone, sonst laufen alle Zeitpläne in UTC. Im Repository liegt eine [längere Datei mit Kommentaren](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml), auch mit den Zeilen für VM-Sicherungen.

## Was anders ist als bei Unraid {#differences}

- **Kein Flash-Bereich.** Es gibt keinen Boot-Stick. Reicht Host Data bis `/etc`, bietet **Hinzufügen** auf der Seite Sicherungen stattdessen **Systemkonfiguration** als Ordner-Set an.
- **Keine Unraid-Benachrichtigungen.** Nimm einen der anderen [Kanäle](notifications.md).
- **VMs brauchen einen libvirt-Host**, den BombVault über SSH erreicht.
- **Die Daten eines Containers** findet BombVault über den Ordnernamen, Docker-Volumes, den Projektordner von Compose und ein Label. Siehe [So findet BombVault Container-Daten](configuration.md#backup-source-detection).

## Docker-Volumes {#volumes}

BombVault sichert auch benannte Volumes außerhalb deines Datenordners, über einen kurzlebigen Hilfscontainer. Der braucht die Capability `SYS_CHROOT`, die Docker von Haus aus gewährt.

Entzieht dein Host diese Capability, binde einen Ordner ein, der deine Daten und Dockers Datenverzeichnis enthält, und setze `HOST_SOURCE_ROOT` darauf. Auf den meisten Hosts ist das `/`. So siehst du Dockers Datenverzeichnis:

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
