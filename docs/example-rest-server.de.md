# Beispiel: ein eigener rest-server

Ein rest-server im Append-only-Modus verweigert das Löschen, deshalb übersteht seine Kopie einen Angriff auf deinen Server. Du brauchst eine zweite Kiste mit Docker, zum Beispiel bei Freunden. Läuft dort auch BombVault, macht ein [Empfangsserver](receiver.md#receiving-server) weniger Arbeit.

## Auf der zweiten Kiste {#example-rest-server}

```sh
docker run -d --name rest-server --restart unless-stopped \
  -p 8000:8000 \
  -v /mnt/user/backups/rest-server:/data \
  -e OPTIONS="--append-only --private-repos" \
  restic/rest-server
docker exec -it rest-server create_user bombvault
```

Die letzte Zeile fragt nach einem Passwort für den Benutzer `bombvault`.

## In BombVault {#in-bombvault}

1. Öffne **Einstellungen > Speicherorte**, klicke auf **NAS oder Server** und wähle **rest-server**.
2. Gib die Adresse mit dem Benutzer am Ende ein, etwa `http://192.168.2.20:8000/bombvault`, dann **Benutzername** und **Passwort**.
3. Klicke auf **Verbindung testen**.
4. Schalte **Löschschutz (append-only)** ein.
5. Hake die Bereiche an und klicke auf **Speicherort speichern**.
6. Öffne nach der ersten Kopie die Seite des Speicherorts und klicke auf **Löschschutz jetzt testen**. Dann sollte **Zuletzt: Löschen verweigert** erscheinen. Wenn nicht, fehlt `--append-only`.
7. Klicke unter **Off-site-Kopien** in der Zeile des Bereichs auf **Bearbeiten** und lege ein **Wachstumsbudget** fest. BombVault kann diese Kopie nicht aufräumen, also willst du gewarnt werden, bevor die Platte voll ist.

Über das Internet gehört der Server hinter HTTPS oder ein VPN. Für ein eigenes Zertifikat siehe [Hinweise je Dienst](storage-locations.md#service-notes).
