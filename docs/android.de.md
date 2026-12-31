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

Du brauchst Android 10 oder neuer. Das Handy selbst sichern kann die App nur auf einem 64-Bit-ARM-Prozessor, und den hat fast jedes Handy. Server brauchen Version 9.7.0 oder neuer.

Wie du deine Server vom Handy aus steuerst, steht unter [Deine Server in der App](android-server.md).

## Das Handy sichern {#phone}

1. Öffne die App und wähle **Dieses Handy sichern**.
2. Wähle einen **Speicherort** (Tabelle unten).
3. Wähle unter **Sichern** die Apps und Ordner und was sonst noch mitkommt.
4. Schreib dir den **Wiederherstellungsschlüssel** auf.
5. Tippe auf der **Übersicht** auf **Jetzt sichern**.

Danach sichert die App von selbst, ab Werk täglich um 02:00, wenn das Handy im WLAN ist und lädt. Das änderst du unter **Einstellungen > Zeitplan**.

!!! danger "Schreib die zwölf Wörter auf Papier"
    Du findest sie unter **Einstellungen > Wiederherstellungsschlüssel**. Ist das Handy weg, kann ohne sie niemand die Sicherung öffnen, nicht einmal du.

| Speicherort | Beispiele |
|---|---|
| **Handy** | Handy-Speicher, SD-Karte, USB-Stick |
| **Netzwerk** | SMB, SFTP, WebDAV |
| **Cloud** | Google Drive, OneDrive, Dropbox, Nextcloud, MEGA, Proton Drive |
| **Objektspeicher** | Amazon S3, Backblaze B2, Azure, **Eigenes S3** |

Ist der Speicherort voll, listet **Platz schaffen** Sicherungen auf, die du löschen kannst. Geschützte Sicherungen und die neueste bleiben.

Einmal im Monat liest das Handy einen Teil deiner Sicherungen zurück und prüft, ob alles heil ist. Das passiert nach einer Sicherung, wenn es lädt und in einem WLAN ohne Datenlimit ist. Du hörst nur davon, wenn etwas beschädigt ist. Abschalten kannst du das mit **Einmal im Monat prüfen** unter **Einstellungen > Speicherort**.

Wie viel jede Prüfung liest, stellst du dort mit **Datenstichprobe** ein, auch für Prüfungen, die du selbst startest. Voreingestellt sind 5 %, bei einer Prüfung im Monat ist also nach 20 Monaten alles einmal gelesen. Bei Werten wie 7 % oder 30 %, die nicht alles in gleiche Teile zerlegen, wählt die Prüfung zufällig und kann manches lange auslassen. Bei 100 % liest sie jedes Mal alles. Liegen deine Sicherungen in einer Cloud, lädt das Handy herunter, was es liest, und manche Anbieter verlangen Geld dafür.

## Was gesichert wird {#plans}

- **Apps, die du installiert hast.** Mit Root auch ihre Daten und Berechtigungen. Root ist der volle Zugriff auf das Handy. Hast du ihn nie selbst freigeschaltet, hast du ihn nicht. Apps, die schon beim Handy dabei waren, werden nicht gesichert.
- **Ordner**, die du auswählst.
- **SMS, Anrufliste, Kontakte und Kalender.** Schalte jedes davon unter **Sichern** ein. Ohne Root fragt Android dich um Erlaubnis.
- **WLAN-Netze.** Dafür braucht es Root.

Mehr dazu steht unter [Handy-Sicherungen im Detail](phone-backups.md).

Von jeder App bleiben die letzten drei Sicherungen, von Ordnern bleiben alle. Sichert dein Handy mehrmals am Tag, bleibt außerdem die jeweils neueste Sicherung der letzten drei Tage. Soll eine andere Zahl als drei gelten, stell sie unter **Einstellungen > Zeitplan** bei **Sicherungen behalten** ein. Sie gilt dann auch für Ordner. Im **Verlauf** kannst du eine Sicherung schützen oder eine Notiz dazuschreiben.

Steckt der Stick oder die Karte nicht, wartet die Sicherung und startet, sobald es wieder da ist.

!!! note "Android 12 und älter, mit Root"
    BombVault beendet jede App, bevor es ihre Daten sichert. Bei diesen Versionen löscht Android dabei ihre Wecker und Erinnerungen, bis du die App wieder öffnest. Öffne nach einer Sicherung also deinen Wecker, deinen Messenger und alles, was sich von selbst melden soll.

## Im Hintergrund laufen lassen {#access}

Unter **Einstellungen > Zugriff**:

| Einstellung | Warum |
|---|---|
| **Alle Dateien** | Ohne sie sieht BombVault deine Ordner nicht. |
| **Akku-Optimierung** | Schalte sie für BombVault aus, sonst beendet Android vielleicht nachts eine Sicherung. |
| **Hintergrundregeln des Handys** | Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung und Asus haben eigene Regeln. Erlaube BombVault dort. |
| **Root** | Sichert auch die Daten der Apps. |
| **Shizuku** | Eine eigene App für Handys ohne Root. Mit ihr installiert BombVault wiederhergestellte Apps, ohne jedes Mal zu fragen. Siehe [Shizuku](phone-backups.md#shizuku). |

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

- **Aussehen** ändert Farben und Darstellung auf diesem Handy.
- **Benachrichtigungen** legt fest, welche Meldungen die App dir schickt.
- **App-Sperre** fragt nach Fingerabdruck, Gesicht oder Bildschirmsperre. Welches Bild dabei erscheint, wählst du unter **Aussehen**.
- Die **Kachel „Jetzt sichern“** legt einen Knopf in die Schnelleinstellungen.
- **Einstellungssicherung** speichert die Einstellungen der App in eine Datei.
- **Info** zeigt die Version und hat einen **Fehlerbericht**. Der Bericht enthält keine Passwörter und keine Schlüssel.

Die App hat keine Konten, keine Werbung und kein Tracking. Siehe die [Datenschutzerklärung](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md).
