# Handy-Sicherungen im Detail

Was gesichert wird, hängt von Root ab. Wie du das einrichtest, steht unter [Android-App](android.md#phone).

## Die Teile einer App {#apps}

| Teil | Was darin steckt | Braucht Root |
|---|---|---|
| App | Die APK und ihre Split-APKs | Nein |
| Daten | Einstellungen, Konten, Spielstände | Ja |
| Geschützte Daten | Der geräteverschlüsselte Datenordner | Ja |
| Geteilte Daten | `Android/data/<package>` | Ja |
| Medien und OBB | `Android/media/<package>` und `Android/obb/<package>` | Ja |
| Berechtigungen | Die erteilten Berechtigungen und die Geräte-ID | Ja |

Jeden Teil kannst du einzeln zurückholen.

Apps, die schon beim Handy dabei waren, bleiben außen vor.

Mit Root stoppt BombVault eine App, bevor es ihre Dateien liest.

## Nachrichten, Anrufe, Kontakte und Kalender {#records}

Das klappt mit und ohne Root. Jedes davon hat unter **Sichern** einen eigenen Schalter.

| Schalter | Was gesichert wird | Was draußen bleibt |
|---|---|---|
| **SMS** | Empfangene und gesendete Textnachrichten | Bilder, Entwürfe und nicht gesendete Nachrichten |
| **Anrufliste** | Nummer, Zeit und Dauer jedes Anrufs | |
| **Kontakte** | Nur auf dem Handy gespeicherte Kontakte, mit Foto | Kontakte eines Kontos wie Google und Kontaktgruppen |
| **Kalender** | Nur auf dem Handy gespeicherte Termine, mit Erinnerungen und Gästen | Kalender eines Kontos wie Google |

Die Kontakte und Termine eines Kontos kommen beim Synchronisieren von selbst zurück.

Zeigt ein Schalter **Von Android nicht erlaubt**, schalte ihn noch einmal ein. Android fragt dann erneut oder öffnet die Einstellungsseite der App, wo du es unter **Berechtigungen** erlaubst. Entziehst du später eine Berechtigung, schlägt die Sicherung fehl und sagt, welche fehlt.

## Eine App wiederherstellen {#restore}

BombVault installiert die App, stoppt sie und schreibt ihre Daten zurück. Bei manchen Apps musst du dich neu anmelden. Ohne Root fragt Android dich bei jeder App, und BombVault muss dabei geöffnet bleiben.

## Root {#root}

Es funktionieren Magisk und seine Forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch und SuperSU.

- **Magisk, SuperSU:** Schalte unter **Einstellungen > Zugriff** die Option **Root nutzen** ein und bestätige.
- **KernelSU, APatch und Forks:** Erlaube BombVault zuerst im Root-Manager und schalte dann **Root nutzen** ein.

## Shizuku {#shizuku}

Ohne Root installiert [Shizuku](https://shizuku.rikka.app/) wiederhergestellte Apps, ohne jedes Mal zu fragen. Es gibt auch Berechtigungen zurück, die eine frühere Sicherung mit Root gespeichert hat. Für die Daten der Apps braucht es trotzdem Root. Starte Shizuku nach jedem Neustart des Handys erneut.

Seine letzte Version ist von Mai 2025. Für neue Android-Versionen probiere [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) oder [den Fork von HSSkyBoy](https://github.com/HSSkyBoy/Shizuku).

## Berechtigungen und Geräte-ID {#permissions}

Eine App bekommt ihre früheren Berechtigungen zurück, wenn sie noch danach fragt. Das Protokoll des Laufs nennt alle, die das System verweigert hat.

Manche Apps erkennen das Handy an seiner Geräte-ID. Mit Root kannst du die IDs übernehmen. Am Ende startet das Handy einmal neu.

## WLAN-Netze {#wifi}

Mit Root werden gespeicherte Netze samt Passwörtern gesichert, außer Firmennetze mit Benutzernamen. Beim Wiederherstellen kommen die Netze dazu, die das Handy noch nicht kennt. Android 10 kann das nicht.
