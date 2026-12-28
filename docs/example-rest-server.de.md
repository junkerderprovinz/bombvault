# Beispiel: ein eigener rest-server

Ein rest-server im Append-only-Modus verweigert das Löschen, deshalb übersteht seine Kopie einen Angriff auf deinen Server. Du brauchst eine zweite Kiste mit Docker, zum Beispiel bei Freunden. Läuft dort auch BombVault, macht ein [Empfangsserver](receiver.md#receiving-server) weniger Arbeit.

## Auf der zweiten Kiste {#example-rest-server}

Öffne dort das Terminal. Ersetze `/mnt/user/backups/rest-server` durch einen Ordner auf dieser Kiste und führe das aus:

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
2. Gib die IP der zweiten Kiste mit Port 8000 und dem Benutzer am Ende ein, etwa `http://192.168.2.20:8000/bombvault`, dann **Benutzername** und **Passwort**.
3. Klicke auf **Verbindung testen**.
4. Schalte **Löschschutz (append-only)** ein.
5. Hake an, was dorthin kopiert werden soll, etwa Container oder VMs, und klicke auf **Speicherort speichern**.
6. Öffne nach der ersten Kopie die Seite des Speicherorts und klicke auf **Löschschutz jetzt testen**. Dann sollte **Zuletzt: Löschen verweigert** erscheinen. Wenn nicht, fehlt `--append-only`.
7. BombVault kann diese Kopie nicht aufräumen, also lass dich warnen, bevor die Platte voll ist. Klicke unter **Einstellungen > Speicherorte** in der Karte **Off-site-Kopien** beim Bereich auf **Bearbeiten**, dann beim rest-server noch einmal. Trage bei **Wachstumsbudget** ein, ab wie viel GB du die Warnung willst, und speichere.

Steht die Kiste bei Freunden, verbinde beide über ein VPN wie Tailscale oder WireGuard und nimm in Schritt 2 die VPN-Adresse. HTTPS geht auch. Für ein eigenes Zertifikat siehe [Hinweise je Dienst](storage-locations.md#service-notes).
