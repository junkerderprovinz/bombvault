# Handy-Sicherungen im Detail

Was gesichert wird, hängt davon ab, ob dein Handy Root hat, also Vollzugriff auf das System. Ab Werk hat das kein Handy, und BombVault geht auch ohne. Wie du die Sicherung einrichtest, steht unter [Android-App](android.md#phone).

## Die Teile einer App {#apps}

| Teil | Was darin steckt | Braucht Root |
|---|---|---|
| App | Die Installationsdateien der App (APK) | Nein |
| Daten | Einstellungen, Konten, Spielstände | Ja |
| Geschützte Daten | Was die App schon vor dem ersten Entsperren braucht, etwa ein Wecker seine Alarme | Ja |
| Geteilte Daten | `Android/data/<package>` | Ja |
| Medien und OBB | Große Spieldaten und Medien: `Android/media/<package>` und `Android/obb/<package>` | Ja |
| Berechtigungen | Die erteilten Berechtigungen und die Geräte-ID | Ja |

Jeden Teil kannst du einzeln zurückholen.

Apps, die schon beim Handy dabei waren, bleiben außen vor.

Mit Root stoppt BombVault eine App, bevor es ihre Dateien liest.

## Nachrichten, Anrufe, Kontakte und Kalender {#records}

Das klappt mit und ohne Root. Jedes davon hat unter **Sichern** einen eigenen Schalter.

| Schalter | Was gesichert wird | Was draußen bleibt |
|---|---|---|
| **SMS** | Empfangene und gesendete Texte, Bildnachrichten (MMS) und Gruppennachrichten, mit allen Anhängen | Entwürfe, nicht gesendete Nachrichten und MMS, die du nie heruntergeladen hast |
| **Anrufliste** | Nummer, Zeit und Dauer jedes Anrufs | |
| **Kontakte** | Nur auf dem Handy gespeicherte Kontakte, mit Foto | Kontaktgruppen, und Kontakte eines Kontos wie Google, solange **Auch aus Konten** aus ist |
| **Kalender** | Nur auf dem Handy gespeicherte Termine, mit Erinnerungen und Gästen | Kalender eines Kontos wie Google, solange **Auch aus Konten** aus ist |

Die Kontakte und Termine eines Kontos kommen beim Synchronisieren von selbst zurück. Willst du sie trotzdem sichern, schalte unter dem Schalter **Auch aus Konten** ein. Beim Wiederherstellen kommt dann dazu, was auf dem Handy fehlt, aber nicht ins Konto. Melde dich auf einem neuen Handy zuerst beim Konto an und warte, bis es synchronisiert ist. Sonst erscheinen manche Einträge doppelt.

Kann das Handy ein Bild nicht lesen, sichert BombVault die Nachricht ohne das Bild. Im Verlauf steht dann, wie viele fehlen.

Während BombVault deine Nachrichten sichert, liegen Kopien der Bilder auf dem Handy. Ist es dafür zu voll, schlägt die Sicherung der Nachrichten fehl und sagt, wie viel Platz fehlt.

Zeigt ein Schalter **Von Android nicht erlaubt**, schalte ihn noch einmal ein. Android fragt dann erneut oder öffnet die Einstellungsseite der App, wo du es unter **Berechtigungen** erlaubst. Entziehst du später eine Berechtigung, schlägt die Sicherung fehl und sagt, welche fehlt.

## Eine App wiederherstellen {#restore}

Wähle die Sicherung und die App unter **Wiederherstellen**, wie in [Android-App](android.md#restore) beschrieben. BombVault installiert die App, stoppt sie und schreibt ihre Daten zurück. Bei manchen Apps musst du dich neu anmelden. Ohne Root fragt Android dich bei jeder App, und BombVault muss dabei geöffnet bleiben.

## Root {#root}

Es funktionieren Magisk und seine Forks, KernelSU, KernelSU-Next, SukiSU-Ultra, APatch und SuperSU.

- **Magisk, SuperSU:** Schalte unter **Einstellungen > Zugriff** die Option **Root nutzen** ein und bestätige.
- **KernelSU, APatch und Forks:** Erlaube BombVault zuerst im Root-Manager und schalte dann **Root nutzen** ein.

## Shizuku {#shizuku}

Ohne Root installiert [Shizuku](https://shizuku.rikka.app/) wiederhergestellte Apps, ohne jedes Mal zu fragen. Es gibt auch Berechtigungen zurück, die eine frühere Sicherung mit Root gespeichert hat. Für die Daten der Apps braucht es trotzdem Root. Starte Shizuku nach jedem Neustart des Handys erneut.

Seine letzte Version ist von Mai 2025. Für neue Android-Versionen probiere [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) oder [den Fork von HSSkyBoy](https://github.com/HSSkyBoy/Shizuku).

## Berechtigungen und Geräte-ID {#permissions}

Eine App bekommt ihre früheren Berechtigungen zurück, wenn sie noch danach fragt. Das Protokoll des Laufs nennt alle, die das System verweigert hat.

Manche Apps erkennen das Handy an seiner Geräte-ID. Mit Root kannst du die alte ID mitnehmen: Schalte beim Wiederherstellen unter **Für Fortgeschrittene** die Option **Geräte-ID der Apps übernehmen** ein. Ist alles zurück, startet das Handy einmal neu.

## WLAN-Netze {#wifi}

Mit Root werden gespeicherte Netze samt Passwörtern gesichert, außer Firmennetze mit Benutzernamen. Beim Wiederherstellen kommen die Netze dazu, die das Handy noch nicht kennt. Android 10 kann das nicht.
