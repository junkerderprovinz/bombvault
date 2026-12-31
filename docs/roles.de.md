# Instanzen und Rollen

Die Seite **Instanzen** zeigt deine Gruppe: wer was für wen macht, und eine Karte je Server. Um sie zu sehen, schalte unter **Einstellungen > Instanzen** auf der Karte **Mehrere Server** den Punkt **Instanzen** ein. Dann steht sie im Menü.

![Die Seite Instanzen: die Gruppe als Netz und je Instanz eine Karte mit ihren Rollenkacheln, eine davon Inaktiv.](assets/screenshots/offsite/instances-dark.png#only-dark)
![Die Seite Instanzen: die Gruppe als Netz und je Instanz eine Karte mit ihren Rollenkacheln, eine davon Inaktiv.](assets/screenshots/offsite/instances-light.png#only-light)

## Einem Server eine Rolle geben {#roles}

1. Öffne auf deinem Server **Instanzen** und schalte die Rolle auf der Karte des anderen Servers ein.
2. Wechsle zum anderen Server und öffne dort **Instanzen**. Die Karte deines Servers hat ein Abzeichen.
3. Öffne auf dieser Karte **Details** und klicke auf **Erlauben**.

| Rolle | Was der andere Server für deinen tut |
|---|---|
| **Empfänger** | Nimmt nach jeder Sicherung Kopien an und weigert sich, sie zu löschen. |
| **Abholer** | Holt Sicherungen nach seinem eigenen Zeitplan. Schalte dafür auf dem anderen Server **Einstellungen > Instanzen > Holen** ein. |
| **ZFS-Server** | Nimmt [ZFS-Repliken](zfs-replica.md) an. |
| **Schlüsselhüter** | Bewahrt eine [versiegelte Kopie des Recovery-Kits](key-keeper.md) auf. |

Der andere Server kann eine Rolle jederzeit zurücknehmen. Eine gestrichelte Linie im Bild ist eine Anfrage, die noch wartet.

## Auf einer Karte {#cards}

- **Jetzt prüfen** bittet einen Server, einen Bereich zu überprüfen.
- **Details** zeigt seine empfangenen Repositories, Quellen und Speicherangebote.
- **Inaktiv** heißt, dass der Server aus oder eine Handy-App geschlossen ist. **Entfernen** nimmt ihn von der Seite.
- **Ohne Instanz** zeigt Einträge, die zu keinem Server deiner Gruppe gehören, etwa ein empfangenes Repository aus der Zeit vor der Kopplung. Steht dort **Neu koppeln**, [kopple](pairing.md) zuerst beide Server. Klicke dann bei dem Eintrag auf **Bearbeiten** und wähle die Instanz.

Ein Server kann einem anderen Platz für seine Kopien anbieten. Das Angebot erscheint auf dem anderen Server unter **Details**. Dort kannst du es annehmen oder ablehnen.

Mitglieder können beieinander nichts starten, wiederherstellen oder löschen. [Knoten](nodes.md) sind die Ausnahme. Ein Handy kann einem Server erlauben, [seinen Zeitplan und seine Auswahl zu ändern](android-server.md#phone-plan).
