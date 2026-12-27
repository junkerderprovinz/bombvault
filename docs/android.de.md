# Android-App

Die App sichert das Handy selbst und steuert deine BombVault-Server. Nutze eins davon oder beides.

![Die Android-App beim ersten Start.](assets/screenshots/android/start-dark.png#only-dark)
![Die Android-App beim ersten Start.](assets/screenshots/android/start-light.png#only-light)

## Installieren {#install}

| Quelle | Gut zu wissen |
|---|---|
| [Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design) | Dieselbe Signatur wie die APK, du kannst also zwischen beiden wechseln. |
| [APK](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) | **Einstellungen > Apps** auf deinem Server zeigt dafür einen QR-Code. |
| [F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/) | Ein paar Tage später als die anderen. Deinstalliere die APK, bevor du wechselst. |

Du brauchst Android 10 oder neuer, und zum Sichern des Handys ein Handy mit 64-Bit-ARM. Server brauchen Version 9.7.0 oder neuer.

Wie du deine Server vom Handy aus steuerst, steht unter [Deine Server in der App](android-server.md).

## Das Handy sichern {#phone}

1. Öffne die App und wähle **Dieses Handy sichern**.
2. Wähle einen **Speicherort** (Tabelle unten).
3. Wähle unter **Sichern** die Apps und Ordner und was sonst noch mitkommt.
4. Lege den Plan fest. Er kann auf WLAN, das Ladegerät oder genug Akku warten.
5. Schreib dir den **Wiederherstellungsschlüssel** auf.

!!! danger "Schreib die zwölf Wörter auf Papier"
    Du findest sie unter **Einstellungen > Wiederherstellungsschlüssel**. Ist das Handy weg, kann ohne sie niemand die Sicherung öffnen, nicht einmal du.

| Speicherort | Beispiele |
|---|---|
| **Handy** | Handy-Speicher, SD-Karte, USB-Stick |
| **Netzwerk** | SMB, SFTP, WebDAV |
| **Cloud** | Google Drive, OneDrive, Dropbox, Nextcloud, MEGA, Proton Drive |
| **Objektspeicher** | Amazon S3, Backblaze B2, Azure, **Eigenes S3** |

Ist der Speicherort voll, listet **Platz schaffen** Sicherungen auf, die du löschen kannst. Geschützte Sicherungen und die neueste bleiben.

## Was gesichert wird {#plans}

- **Apps, die du installiert hast.** Mit Root auch ihre Daten und Berechtigungen. Apps, die schon beim Handy dabei waren, werden nicht gesichert.
- **Ordner**, die du auswählst.
- **SMS, Anrufliste, Kontakte und Kalender.** Schalte jedes davon unter **Sichern** ein. Ohne Root fragt Android dich um Erlaubnis.
- **WLAN-Netze.** Dafür braucht es Root.

Mehr dazu steht unter [Handy-Sicherungen im Detail](phone-backups.md).

Behalten werden die letzten drei Sicherungen einer App und jede Sicherung eines Ordners. Die Zahl änderst du im Plan. Im **Verlauf** kannst du eine Sicherung schützen oder eine Notiz dazuschreiben.

Steckt der Stick oder die Karte nicht, wartet die Sicherung und startet, sobald es wieder da ist.

!!! note "Android 12 und älter, mit Root"
    Öffne nach einer Sicherung einmal deinen Messenger und deinen Wecker. Bis dahin hält Android ihre Alarme zurück.

## Im Hintergrund laufen lassen {#access}

Unter **Einstellungen > Zugriff**:

| Einstellung | Warum |
|---|---|
| **Alle Dateien** | Ohne sie sieht BombVault deine Ordner nicht. |
| **Akku-Optimierung** | Schalte sie für BombVault aus, sonst beendet Android vielleicht nachts eine Sicherung. |
| **Hintergrundregeln des Handys** | Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung und Asus haben eigene Regeln. Erlaube BombVault dort. |
| **Root** | Sichert auch die Daten der Apps. |
| **Shizuku** | Installiert wiederhergestellte Apps, ohne jedes Mal zu fragen. |

## Wiederherstellen {#restore}

Wähle unter **Wiederherstellen** eine Sicherung und was zurückkommen soll, an den alten Platz oder in einen Ordner.

- Die Daten einer App kommen so zurück, wie sie waren. Was die App seitdem gespeichert hat, ist weg.
- SMS, Anrufe, Kontakte und Termine kommen zu dem dazu, was schon auf dem Handy ist, und nichts erscheint doppelt.
- Für SMS ohne Root fragt Android, ob BombVault deine SMS-App sein darf. Sag Ja. Gleich danach übernimmt wieder deine eigene SMS-App. Mit Shizuku kommt diese Frage nicht.
- WLAN-Netze kommen ab Android 11 zurück.
- Ohne Root oder Shizuku fragt Android dich bei jeder App.

## Auf ein neues Handy umziehen {#move}

1. Installiere die App auf dem neuen Handy und tippe auf **Von einem alten Handy übernehmen**.
2. Steck die Karte oder den Stick ein, oder verbinde dich mit dem Speicherort.
3. Gib die zwölf Wörter des alten Handys ein.
4. Wähle, was mitkommen soll.

## Einstellungen der App {#settings}

- **Aussehen** ändert den Look auf diesem Handy und schaltet einzelne Arten von Benachrichtigungen aus.
- **App-Sperre** fragt nach Fingerabdruck, Gesicht oder Bildschirmsperre.
- Die **Kachel „Jetzt sichern“** legt einen Knopf in die Schnelleinstellungen.
- **Einstellungssicherung** speichert die Einstellungen der App in eine Datei.
- **Info** zeigt die Version und hat einen **Fehlerbericht**. Der Bericht enthält keine Passwörter und keine Schlüssel.

Die App hat keine Konten, keine Werbung und kein Tracking. Siehe die [Datenschutzerklärung](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md).
