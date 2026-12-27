# Instanzen und Rollen

Die Seite **Instanzen** zeigt deine Gruppe: wer was für wen macht, und eine Karte je Server. Du schaltest sie unter **Einstellungen > Instanzen > Mehrere Server** ein.

![Die Seite Instanzen: die Gruppe als Netz und je Instanz eine Karte mit ihren Rollenkacheln, eine davon Inaktiv.](assets/screenshots/offsite/instances-dark.png#only-dark)
![Die Seite Instanzen: die Gruppe als Netz und je Instanz eine Karte mit ihren Rollenkacheln, eine davon Inaktiv.](assets/screenshots/offsite/instances-light.png#only-light)

## Einem Server eine Rolle geben {#roles}

1. Schalte die Rolle auf der Karte des anderen Servers ein.
2. Öffne auf diesem Server **Instanzen**. Dort hat die Karte deines Servers ein Abzeichen.
3. Öffne ihre **Details** und klicke auf **Erlauben**.

| Rolle | Was der andere Server für diesen tut |
|---|---|
| **Empfänger** | Nimmt nach jeder Sicherung Kopien an und weigert sich, sie zu löschen. |
| **Abholer** | Holt Sicherungen, wenn es ihm passt. Dafür muss **Holen** eingeschaltet sein. |
| **ZFS-Server** | Nimmt [ZFS-Repliken](zfs-replica.md) an. |
| **Schlüsselhüter** | Bewahrt eine [versiegelte Kopie des Recovery-Kits](key-keeper.md) auf. |

Der andere Server kann eine Rolle jederzeit zurücknehmen. Eine gestrichelte Linie im Bild ist eine Anfrage, die noch wartet.

## Auf einer Karte {#cards}

- **Jetzt prüfen** bittet einen Server, einen Bereich zu überprüfen.
- **Details** zeigt seine empfangenen Repositories, Quellen und Speicherangebote.
- **Inaktiv** heißt, dass der Server aus oder eine Handy-App geschlossen ist. **Entfernen** nimmt ihn von der Seite.
- **Ohne Instanz** listet Verknüpfungen, die zu keinem Mitglied gehören. Steht bei einem Eintrag **Neu koppeln**, kopple beide Server, bearbeite ihn dann und wähle die Instanz.

Ein Server kann einem anderen Platz für seine Kopien anbieten. Wer den anderen verwaltet, findet das Angebot unter **Details** und nimmt es an oder lehnt es ab.

Mitglieder können beieinander nichts starten, wiederherstellen oder löschen. [Knoten](nodes.md) sind die Ausnahme.
