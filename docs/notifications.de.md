# Benachrichtigungen

BombVault sagt dir Bescheid, wenn eine Sicherung fehlschlägt, überfällig ist oder klappt. Du richtest das unter **Einstellungen > Benachrichtigungen** ein.

![Einstellungen, Benachrichtigungen mit ausgefülltem Gotify-Kanal.](assets/screenshots/notifications/gotify-dark.png#only-dark)
![Einstellungen, Benachrichtigungen mit ausgefülltem Gotify-Kanal.](assets/screenshots/notifications/gotify-light.png#only-light)

## Einen Kanal hinzufügen {#channels}

1. Klicke bei **Kanäle** auf **Kanal hinzufügen** und wähle einen Dienst.
2. Füll die Felder aus.
3. Wähle bei **Benachrichtigen**, wann er sich meldet: **Nie**, **Nur bei Fehler** oder **Bei Erfolg und Fehler**. Ein neuer Kanal steht auf **Nur bei Fehler**. Als Fehler zählt auch eine Sicherung, die etwas ausgelassen hat.
4. Schalte den Kanal ein.
5. Klicke auf **Test senden**. Die Zeile darunter sagt dir, ob es geklappt hat.

| Kanal | Was du brauchst |
|---|---|
| **Unraid-Benachrichtigungen** | Die [SSH-Verbindung zum Host](vm-backup-ssh-setup.md). Nur auf Unraid. |
| **ntfy** | Die Adresse mit deinem Topic, einem Kanalnamen, den du dir ausdenkst. Ein Token nur für geschützte Topics. |
| **Gotify** | Serveradresse und App-Token |
| **Discord**, **Slack** | Eine Webhook-Adresse |
| **Matrix** | Homeserver, Access-Token, Raum-ID. Das Konto muss im Raum sein. |
| **E-Mail (SMTP)** | Server, Port, Zugangsdaten und Adressen |
| **Apprise** | Bei **Apprise-API-URL** die Adresse deines Apprise-API-Containers. Sind deine Dienste dort gespeichert, endet sie auf `/notify/<key>`, und mit **Tags** wählst du einige davon aus. Sonst endet sie auf `/notify`, und du trägst die Dienste bei **Apprise-Adressen** ein, etwa `tgram://` für Telegram. |
| **Webhook** | Eine beliebige Adresse, siehe [unten](#webhook) |
| **Healthchecks** | Eine Ping-Adresse, siehe [unten](#healthchecks) |

Du kannst mehrere Kanäle derselben Art anlegen. Eine fehlgeschlagene Nachricht wird bis zu dreimal versucht.

## Was gemeldet wird {#what}

| Schalter | Was er macht |
|---|---|
| **Geplante Läufe zusammenfassen** | Schickt eine Nachricht je Lauf statt eine je Eintrag. Dringendes, etwa eine eingefrorene VM, geht trotzdem sofort raus. |
| **Bei Container-Update benachrichtigen** | Sagt dir, wenn ein Container nach seiner Sicherung aktualisiert wurde. |
| **Überfällige Sicherungen melden** | Sucht täglich um 09:00 nach Einträgen, deren letzte gute Sicherung mehr als doppelt so lange her ist, wie ihr Plan vorsieht. |
| **Wochenbericht** | Schickt einmal pro Woche eine Zusammenfassung. |

Welche Anomalien gemeldet werden, stellst du unter [Anomalien](anomalies.md#settings) ein.

## Beispiel: Gotify auf dem Handy {#example-gotify}

Fehler sollen klingeln, Erfolge sollen still bleiben.

1. Öffne in Gotify **Apps**, lege `BombVault` an und kopiere das Token.
2. Schalte in BombVault **Geplante Läufe zusammenfassen** ein.
3. Klicke auf **Kanal hinzufügen** und wähle **Gotify**.
4. Trage `https://gotify.example.com` als **Server-URL** ein und füge das Token bei **App-Token** ein.
5. Stelle **Benachrichtigen** auf **Bei Erfolg und Fehler**. Lass die Prioritäten bei 8 für Fehler und 5 für Erfolge. Die Android-App von Gotify macht ab 8 einen Ton.
6. Schalte den Kanal ein und klicke auf **Test senden**.

## Beispiel: ntfy ohne Konto {#example-ntfy}

1. Klicke auf **Kanal hinzufügen** und wähle **ntfy**.
2. Gib eine Adresse mit einem schwer zu erratenden Topic ein, etwa `https://ntfy.sh/bombvault-tower-7f3k`. Wer sie kennt, kann mitlesen.
3. Abonniere dasselbe Topic in der ntfy-App.
4. Schalte den Kanal ein und klicke auf **Test senden**.

## Healthchecks {#healthchecks}

[Healthchecks.io](https://healthchecks.io) schlägt Alarm, wenn BombVault verstummt. Lege einen Kanal **Healthchecks** an und füge die **Ping-URL** ein. BombVault pingt sie am Anfang und am Ende jeder Sicherung an.

Alle Bereiche nutzen dieselbe Adresse und damit denselben Check, so heißt bei Healthchecks eine überwachte Aufgabe. Er bleibt rot, bis der fehlgeschlagene Eintrag eine gute Sicherung hat oder du den Fehler unter **Braucht dich** quittierst. Soll ein Bereich seinen eigenen Check haben, klicke in den Einstellungen dieses Kanals auf **Ausnahme** und trage dessen Ping-URL ein.

## Webhook {#webhook}

Wähle **Methode**, **Header** und **Inhalt**. Diese Platzhalter funktionieren in der Adresse, den Headern und im Inhalt:

| Platzhalter | Wird zu |
|---|---|
| `%%title%%`, `%%body%%` | Titel und Text |
| `%%ok%%` | `true`, oder `false` bei einem Fehler |
| `%%event%%` | Was passiert ist, etwa `container.failed` |
| `%%severity%%` | `info`, `success`, `warning`, `failure` oder `critical` |
| `%%importance%%` | `normal`, `warning` oder `alert` |
| `%%key%%` | Der Bereich, etwa `container` |
| `%%link%%` | Ein Link, falls es einen gibt |
| `%%time%%` | Die Zeit in UTC |
| `%%source%%` | `BombVault` |

Der Standardinhalt ist `{"title":"%%title%%","message":"%%body%%","ok":%%ok%%}`.

## Gut zu wissen {#secrets}

Tokens und Passwörter werden verschlüsselt gespeichert und nie wieder angezeigt. Änderst du die Adresse eines Kanals, gib sein Token neu ein.

Kommt nichts an? Siehe [Benachrichtigungen kommen nicht an](troubleshooting.md#notifications-do-not-arrive).
