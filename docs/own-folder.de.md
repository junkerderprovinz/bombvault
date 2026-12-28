# Den eigenen Ordner eines Bereichs verschieben

Ein Bereich ist alles einer Art, etwa alle Container oder alle VMs. Jeder Bereich sichert zuerst in seinen eigenen Ordner. Von dort kopiert BombVault die Sicherungen an deine anderen Speicherorte. Bei Neuinstallationen liegt er auf diesem Server unter `/mnt/user/bombvault`. Du kannst ihn auf ein NAS, einen rest-server oder einen Bucket verschieben. Dann gehen die Sicherungen direkt dorthin.

## Schritt für Schritt {#move-own-folder}

1. Öffne den Speicherort, der ihn aufnehmen soll.
2. Klicke auf **Als eigenen Ordner nutzen** und hake die Bereiche an.
3. Lies **Was passiert**. Dort steht, wohin neue Sicherungen gehen und was vorher kopiert wird.
4. Lass **Bisherige Sicherungen mitnehmen** an.
5. Klicke auf **Umstellen**.

![Das Fenster zum Verschieben eines eigenen Ordners, mit ausgefülltem Was passiert für einen Bereich.](assets/screenshots/storage/move-own-folder-dark.png#only-dark)
![Das Fenster zum Verschieben eines eigenen Ordners, mit ausgefülltem Was passiert für einen Bereich.](assets/screenshots/storage/move-own-folder-light.png#only-light)

BombVault kopiert die alten Sicherungen im Hintergrund und stellt dann um. Der alte Ordner bleibt, und nichts darin wird gelöscht.

- **Du schaltest das Kopieren aus:** Die alten Sicherungen stehen nicht mehr beim Eintrag. Lesen kannst du sie weiter mit [Aus einem alten Sicherungsordner](restore-other-server.md#old-backup-folder).
- **Weniger aufheben? erscheint:** Der neue Ort behält weniger Sicherungen. Soll die heutige Regel weiter gelten, schalte im selben Fenster **Bisherige Werte für Container unter Regeln je Bereich behalten** ein. Statt „Container“ steht dort der Name deines Bereichs.
- **Ab dann** gelten Anmeldedaten, Löschschutz, Tempolimits und Aufbewahrungsregel des neuen Orts.

Um mehrere Bereiche auf einmal zu verschieben, öffne den Speicherort **Lokal** und klicke auf **Eigene Ordner verschieben**.

## Beispiel: Container ziehen auf ein NAS {#example-own-folder}

Der Cache-Pool läuft voll. Du hast schon einen Speicherort `nas`, eine SMB-Freigabe auf einem zweiten Gerät. Die Container haben 61 Sicherungen auf diesem Server und Kopien bei Backblaze B2.

1. Öffne **Speicherorte**, dann `nas`, und klicke auf **Als eigenen Ordner nutzen**.
2. Hake **Container** an.
3. **Was passiert** sagt, dass neue Sicherungen nach `nas` gehen, dass die 61 Sicherungen vorher dorthin kopiert werden und dass die Kopien weiter nach B2 gehen.
4. Klicke auf **Umstellen**.

Die nächste Sicherung landet auf `nas`, und von dort geht die Kopie nach B2. Der alte Ordner auf diesem Server bleibt.

## Eine Adresse von Hand eintippen {#remote-primary-repositories}

Klicke in der Karte **Verbindung** des Speicherorts **Lokal** neben einem Bereich auf **Ändern** und wähle **Remote**. Das Feld nimmt eine restic-Adresse wie `s3:...`, `rest:http://host:8000/repo`, `sftp:user@host:/repo` oder `rclone:remote:bucket/path` und meldet sich mit den Standard-Anmeldedaten an. Ein Speicherort mit **Als eigenen Ordner nutzen** ist einfacher, weil er zuerst deine Sicherungen prüft.
