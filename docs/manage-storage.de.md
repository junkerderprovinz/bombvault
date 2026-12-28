# Speicherort verwalten

Klicke unter **Einstellungen > Speicherorte** auf einen Ort, um seine Seite zu öffnen. Sie zeigt nur die Karten, die passen.

![Die Seite eines Speicherorts: Eigene Ordner, Verbindung und Anmeldedaten.](assets/screenshots/storage/location-page-dark.png#only-dark)
![Die Seite eines Speicherorts: Eigene Ordner, Verbindung und Anmeldedaten.](assets/screenshots/storage/location-page-light.png#only-light)

## Die Karten {#location-page}

| Karte | Was du dort machst |
|---|---|
| **Eigene Ordner** | Sehen, welche Bereiche (etwa Container oder VMs) zuerst hierher sichern, und [einen verschieben](own-folder.md). |
| **Sichert direkt hierher** | Sehen, was sofort hierher sichert, ohne erst eine Sicherung auf deinem Server abzulegen. Siehe [Direkte Repositorys](placement.md#direct-repositories). |
| **Verbindung** | Den Ort umbenennen, seine Adresse ändern, Kompression, [Speicherklasse und Verbindungen](offsite-copies.md#connection) einstellen. **Verfügbar** aus stoppt alle Schreibvorgänge hierher. |
| **Anmeldedaten** | Bei S3-Diensten und rest-servern den Schlüssel oder das Passwort ändern. Bei allen anderen Orten klickst du dafür in der Karte **Verbindung** auf **Ändern**. |
| **rclone.conf** | Die Konfiguration eines rclone-Orts lesen, nicht ändern. |
| **Löschschutz** | Ihn einschalten und testen. Siehe [Löschschutz](delete-protection.md). |
| **Kopieren** | Einstellen, wann und wie schnell Kopien laufen. Siehe [Off-site-Kopien](offsite-copies.md). |
| **Wie lange aufheben** | Die [Aufbewahrungsregel](retention.md) festlegen. |
| **Liegt schon unter diesem Speicherort** | Die Karte erscheint, wenn du für einen Bereich eine [Adresse von Hand eingetippt](own-folder.md#remote-primary-repositories) hast, die in diesem Ort liegt. **Übernehmen** gibt dem Bereich Anmeldedaten und Löschschutz dieses Orts. Die Daten bleiben, wo sie sind. |
| **Regeln je Bereich** | Einem Bereich hier ein eigenes Repository, eine eigene Aufbewahrungsregel oder Kompression geben. **Auf den Speicherort zurücksetzen** macht das rückgängig. |

Ein Bild zeigt, wie voll der Ort ist und wann er voll sein wird. Orte, die keine Größe melden, sagen **Größe unbekannt**.

## Die Kopie eines Bereichs umziehen {#move}

Klicke auf **Umziehen** und wähle dann den Bereich und den neuen Ort. Der ganze Verlauf zieht mit, und der alte Ort behält seine Sicherungen. Zwischen lokalen Platten dauert das etwa 9 Minuten pro 100 GB, über eine langsame Leitung Stunden.

## Einen Speicherort entfernen {#move-remove}

1. Klicke auf **Speicherort entfernen**.
2. Wähle aus:
    - **Speicherort entfernen, Sicherungen behalten.** Du kannst sie später noch mit [Aus einem alten Sicherungsordner](restore-other-server.md#old-backup-folder) lesen.
    - **Speicherort entfernen und Sicherungen dort löschen.** Das Fenster listet auf, was wegkommt und was es sonst nirgends gibt.
3. Liegt dort der eigene Ordner eines Bereichs, wähle einen neuen Ordner dafür.
4. Bestätige.

!!! danger "Gelöschte Sicherungen sind weg"
    Das Fenster listet die Einträge, die ihre einzige Sicherung verlieren. Auch die verschwinden, wenn du mit **Wirklich löschen, letzte Sicherungen eingeschlossen?** bestätigst.

## Wenn BombVault nicht schreiben will {#refusals}

| Meldung | Was du tust |
|---|---|
| Das Repository ist weg | Vielleicht ist auf dem Gerät, auf dem der Speicherort liegt, die Platte nicht eingehängt. Hänge sie dort wieder ein. Klicke nur dann auf **Hier ein neues Repository anlegen**, wenn du sie absichtlich geleert hast. |
| **Diesen Bucket gibt es auf dem Server nicht** | Prüfe den Namen des Buckets. BombVault legt ihn nicht an. |
| **Hier liegt schon ein restic-Repository, und der Schlüssel dieser Instanz öffnet es nicht** | Die Sicherungen gehören einem anderen BombVault. Wähle einen anderen Ordner. |

Fügst du einen Ort wieder hinzu, an dem noch deine Sicherungen liegen, erscheinen sie sofort unter **Wiederherstellung**. Neue Kopien gehen erst dorthin, wenn du beim Hinzufügen unter **Für welche Bereiche** einen Bereich anhakst oder ihn später in der Karte **Speicherorte je Bereich** einschaltest.

![Dieselbe Seite auf dem Handy.](assets/screenshots/storage/location-page-phone-dark.png#only-dark)
![Dieselbe Seite auf dem Handy.](assets/screenshots/storage/location-page-phone-light.png#only-light)
