# Beispiel: ein VPS als Knoten

Der Unraid-Server `tower` zu Hause plant die Sicherungen eines gemieteten Servers im Internet (VPS). Der VPS heißt dann [Knoten](nodes.md) und `tower` Heiminstanz.

`tower` hat einen [Empfangsserver](receiver.md#receiving-server) unter `https://backup.tower.example.org`. Auf dem VPS `vps-helsinki` laufen Nextcloud und Caddy mit Daten in `/srv/appdata`.

## Auf dem VPS {#example-vps}

1. Melde dich in einem Terminal mit `ssh vps-helsinki` auf dem VPS an. Führe `mkdir bombvault && cd bombvault && nano docker-compose.yml` aus, füge das hier ein und speichere mit Strg+O, Enter und Strg+X. Der Port ist nur auf dem VPS selbst offen, nicht im Internet.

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

2. Führe in diesem Ordner `docker compose up -d` aus.
3. Führe auf deinem Computer in einem zweiten Terminal `ssh -L 3443:localhost:3443 vps-helsinki` aus und lass es offen. Unter `https://localhost:3443` öffnest du dann das BombVault des VPS.

## Verbinden {#connect}

1. Setze auf `tower` unter **Einstellungen > Sicherheit** ein Anmeldepasswort, falls er keines hat. Öffne dann **Einstellungen > Instanzen > Öffnen**, wähle **Hinzufügen > Server mit BombVault** und klicke auf **Phrase zeigen**. Beim ersten Mal heißt der Knopf **Phrase generieren**.
2. Öffne auf dem VPS **Einstellungen > Kopplung > Phrase eingeben** und gib die Wörter ein.
3. Sobald auf `tower` **vps-helsinki ist diesem Server beigetreten.** steht, klicke dort auf **Weiter**.
4. Wähle **Empfangsserver dieser Instanz** und gib unter **Adresse für Knoten** `https://backup.tower.example.org` ein.
5. Lass bei **Sichert täglich um** die vorgeschlagene Uhrzeit stehen und klicke auf **Fertig**.

Am nächsten Morgen zeigt die Karte von `vps-helsinki` seine letzte Sicherung, und **Sicherungen** listet seine Container.

## Auch nach B2 kopieren {#example-copy-onward}

`tower` kopiert seine Container jede Nacht nach B2. Damit die des VPS mitgehen, klicke auf seiner Karte auf **Ziel ändern** und schalte **Mit den Sicherungen dieser Instanz off-site kopieren** ein. Behält die Heiminstanz 7 Sicherungen je Container und B2 14, liegen auf B2 14 von `tower` und 7 vom VPS.
