# Datei finden

Nimm das, wenn du den Namen einer Datei kennst, aber nicht weißt, wo sie lag.

1. Öffne **Wiederherstellung**.
2. Tippe den Namen bei **Datei finden** ein und klicke auf **Suchen**.

    ![Die Karte Datei finden mit zwei gefundenen Dateien und den Sicherungen, in denen sie stecken.](assets/screenshots/restore/find-file-dark.png#only-dark)
    ![Die Karte Datei finden mit zwei gefundenen Dateien und den Sicherungen, in denen sie stecken.](assets/screenshots/restore/find-file-light.png#only-light)

3. Klicke in den Ergebnissen auf eine Sicherung. Das Fenster zur Wiederherstellung öffnet sich, und die Datei ist angehakt.

| Du tippst | Gefunden wird |
|---|---|
| `invoice` | Jeder Name, der das enthält, etwa `Invoice-2024.pdf` |
| `*.pdf` | Jede PDF. Mit `*` oder `?` muss das Muster zum ganzen Namen passen. |

Tippe nur den Namen ein, ohne Ordner. Die Suche listet die ersten 200 Dateien auf. Eine als **unverändert** markierte Sicherung enthält dieselbe Datei wie die davor.

## Was durchsucht wird {#scope}

Durchsucht werden Container, Ordner-Sets, ZFS-Datasets und der Flash. VMs nicht, weil ihre Platten am Stück gespeichert werden. Die Selbstsicherung und die Sicherungen anderer Server bleiben auch außen vor.

BombVault liest die Orte auf deinem Server und in deinem Netzwerk. Schalte **Auch Off-site-Speicherorte durchsuchen** ein, um S3, B2 oder SFTP dazuzunehmen. Das kann lange dauern, und manche Anbieter berechnen den Download.

Steht bei einem Ort **konnte nicht gelesen werden**, erklärt sein (i) den Grund. Die anderen werden trotzdem durchsucht.
