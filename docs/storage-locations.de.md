# Speicherort hinzufügen

Ein Speicherort ist ein Platz für Sicherungen: ein Ordner, ein NAS, ein Server oder ein Cloud-Dienst. Du richtest ihn einmal ein und nutzt ihn für jeden Bereich.

![Die Seite Speicherorte: die Liste der Orte und die Grafik, welcher Bereich wohin geht.](assets/screenshots/storage/locations-dark.png#only-dark)
![Die Seite Speicherorte: die Liste der Orte und die Grafik, welcher Bereich wohin geht.](assets/screenshots/storage/locations-light.png#only-light)

## Schritt für Schritt {#add}

1. Öffne **Einstellungen > Speicherorte** und klicke unter **Speicherort hinzufügen** auf die Art des Orts.
2. **Anbieter:** Wähle den Dienst.

    ![Speicherort hinzufügen: der erste Schritt mit den Cloud-Diensten als Kacheln.](assets/screenshots/storage/add-providers-dark.png#only-dark)
    ![Speicherort hinzufügen: der erste Schritt mit den Cloud-Diensten als Kacheln.](assets/screenshots/storage/add-providers-light.png#only-light)

3. **Anmelden:** Gib die Schlüssel oder das Passwort ein und klicke auf **Verbindung testen**. Bei Cloud-Laufwerken wie Google Drive siehst du stattdessen einen Befehl. Installiere [rclone](https://rclone.org) auf deinem Computer, führe den Befehl dort im Terminal aus und melde dich im Browser an. rclone gibt danach einen langen Text aus, das Token. Füge ihn bei **Token** ein.

    ![Speicherort hinzufügen: der Schritt Anmelden nach einem erfolgreichen Test.](assets/screenshots/storage/add-signin-dark.png#only-dark)
    ![Speicherort hinzufügen: der Schritt Anmelden nach einem erfolgreichen Test.](assets/screenshots/storage/add-signin-light.png#only-light)

4. **Ordner:** Nimm einen leeren Ordner oder lege mit **Neuer Ordner** einen an. BombVault legt darin je Bereich einen Ordner an.
5. **Schutz:** Schalte **Löschschutz (append-only)** nur ein, wenn die Gegenseite das Löschen wirklich verweigert. Siehe [Löschschutz](delete-protection.md).
6. **Für welche Bereiche:** Hake die Bereiche an, die hierher sichern, und speichere.

Hast du schon Sicherungen, nimmt die erste Kopie auch alle älteren an den neuen Ort mit. Ganze Beispiele: [Backblaze B2](example-backblaze.md) und [ein eigener rest-server](example-rest-server.md).

## Welcher Ort passt {#kinds}

| Art | Beispiele | Gut zu wissen |
|---|---|---|
| **Lokaler Ordner** | Eine zweite Platte, eine eingehängte NFS-Freigabe | Übersteht keinen Brand |
| **NAS oder Server** | rest-server, Hetzner Storage Box, SFTP, SMB, WebDAV | Ein rest-server kann das Löschen verweigern |
| **S3-Dienst** | Backblaze B2, Wasabi, Cloudflare R2, Hetzner, Amazon S3 oder ein eigener Server wie Garage | Schnell, und du zahlst, was du nutzt |
| **Cloud-Speicher** | OneDrive, Google Drive, Dropbox, pCloud, Nextcloud | Wird bei vielen Anfragen langsam, kann das Löschen nicht verweigern |
| **Aus deiner Gruppe** | Ein gekoppeltes BombVault | Siehe [Empfangsserver](receiver.md#receiving-server) |

Für alles andere gibt es **Eigene rclone-Konfiguration**, dort fügst du Remotes aus einer `rclone.conf` ein und löschst sie wieder, sobald nichts sie mehr verwendet.

## Hinweise je Dienst {#service-notes}

| Dienst | Was du wissen solltest |
|---|---|
| **SFTP, Storage Box** | **Schlüssel hinterlegen** installiert den Schlüssel von BombVault mit dem Passwort deines Kontos, das einmal benutzt und nicht gespeichert wird. BombVault merkt sich den Fingerabdruck des Servers und lehnt später einen anderen ab. |
| **S3 mit einem Schlüssel für einen Bucket** | Tippe den Namen des Buckets bei **Bucket** ein. |
| **S3-Adressen** | Füge eine Adresse samt Bucket ein, und BombVault teilt sie auf. IDrive e2 braucht den Endpoint aus seinem Dashboard. |
| **Google Drive, OneDrive** | Aufgeräumte Daten landen nicht im Papierkorb, wo sie dein Kontingent belegen würden. Eine geteilte Ablage von Google trägst du unter **Weitere Einstellungen** ein. |
| **SMB** | Listet der Server seine Freigaben nicht auf, tippe den Namen bei **Freigabe** ein. |
| **WebDAV, Nextcloud, ownCloud, OpenCloud** | Die Adresse des Servers reicht, etwa `https://cloud.example.com`. Den WebDAV-Pfad findet BombVault selbst. Läuft die Cloud in einem Unterordner des Servers, gib die ganze WebDAV-Adresse ein. Bei Nextcloud ist das `https://example.com/cloud/remote.php/dav/files/USER/` mit deinem Benutzernamen am Ende. |
| **FTP** | Wähle die **Verschlüsselung**, die der Server anbietet. |
| **NFS** | Hänge es auf dem Host ein und füge es als **Lokaler Ordner** hinzu. |
| **Eigenes Zertifikat** | Lege die PEM-Datei nach `/config/certs` (`appdata/bombvault/certs` auf Unraid). Ein Neustart ist nicht nötig. |

!!! warning "Hänge dafür keine SMB-Freigabe ein"
    Füge eine Freigabe von Windows oder einem NAS nicht als **Lokaler Ordner** hinzu. restic, das Programm hinter den Sicherungen, rät davon ab. Nimm unter **NAS oder Server** die Kachel **SMB**. Dafür musst du nichts einhängen.

## Gespeicherte Zugangsdaten ändern {#sign-ins}

![Die Karte Anmeldedaten: alle gespeicherten Anmeldedaten mit dem, was sie nutzt, und dem Stern beim Standard.](assets/screenshots/storage/signins-dark.png#only-dark)
![Die Karte Anmeldedaten: alle gespeicherten Anmeldedaten mit dem, was sie nutzt, und dem Stern beim Standard.](assets/screenshots/storage/signins-light.png#only-light)

Die Karte **Anmeldedaten** enthält die Schlüssel für S3-Dienste und rest-server. Ein Eintrag kann für mehrere Speicherorte gelten.

- **Bearbeiten** ändert ihn für alle. **Prüfen** probiert ihn vorher aus.
- Der Stern markiert den Standard. BombVault nimmt ihn überall, wo du keine anderen Anmeldedaten gewählt hast.
- Entfernen kannst du ihn nur, wenn ihn nichts mehr nutzt.

Die Anmeldedaten für SMB, WebDAV, SFTP und Cloud-Laufwerke änderst du auf der Seite des Speicherorts. Klicke dort in der Karte **Verbindung** auf **Ändern**.

Was du danach mit einem Speicherort anstellen kannst, steht unter [Speicherort verwalten](manage-storage.md).
