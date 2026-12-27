# Beispiel: ein VPS als Knoten

Die Heiminstanz ist die Unraid-Kiste `tower` mit einem [Empfangsserver](receiver.md#receiving-server) hinter `https://backup.tower.example.org`. Auf dem VPS `vps-helsinki` laufen Nextcloud und Caddy mit Daten in `/srv/appdata`.

## Auf dem VPS {#example-vps}

1. Speichere das als `docker-compose.yml`. Der Port lauscht nur auf dem VPS selbst, so bleibt BombVault aus dem Internet draußen.

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. Führe `docker compose up -d` aus.
3. Führe auf deinem Computer `ssh -L 3443:localhost:3443 vps-helsinki` aus und öffne `https://localhost:3443`.

## Verbinden {#connect}

1. Öffne auf `tower` **Instanzen > Hinzufügen > Server mit BombVault** und klicke auf **Phrase zeigen**.
2. Öffne auf dem VPS **Einstellungen > Kopplung > Phrase eingeben** und gib die Wörter ein.
3. Klicke auf `tower` auf **Weiter**, sobald dort **vps-helsinki ist diesem Server beigetreten.** steht.
4. Wähle **Empfangsserver dieser Instanz** und gib unter **Adresse für Knoten** `https://backup.tower.example.org` ein.
5. Lass die vorgeschlagene Zeit und klicke auf **Fertig**.

Am nächsten Morgen zeigt die Karte von `vps-helsinki` seine letzte Sicherung, und **Sicherungen** listet seine Container.

## Auch nach B2 kopieren {#example-copy-onward}

`tower` kopiert seine Container jede Nacht nach B2. Ist **Mit den Sicherungen dieser Instanz off-site kopieren** an, gehen die Container des VPS mit. Behält die Heiminstanz 7 Sicherungen je Container und B2 14, liegen auf B2 14 von `tower` und 7 vom VPS.
