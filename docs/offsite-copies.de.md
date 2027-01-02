# Off-site-Kopien

BombVault kopiert jede neue Sicherung gleich danach an deine anderen Speicherorte. Schlägt eine Kopie fehl, schadet das der lokalen Sicherung nie.

## Eine Kopie einrichten {#set-up}

1. [Füge einen Speicherort](storage-locations.md) außer Haus hinzu.
2. Hake im letzten Schritt, **Für welche Bereiche**, an, was dorthin soll.
3. Warte auf die nächste Sicherung oder klicke unter **Einstellungen > Speicherorte** in der Karte **Off-site-Kopien** auf **Jetzt replizieren**.

Ein Bereich kann an mehrere Orte gleichzeitig kopieren.

## Wann kopiert wird {#when}

- **Ein Speicherort:** Öffne seine Seite und stelle in der Karte **Kopieren** bei **Wann kopieren** ein: **Nach jeder Sicherung** oder einen Plan.
- **Ein Bereich:** Klicke unter **Einstellungen > Zeitplan > Off-site-Kopien pro Bereich** auf **Ausnahme**, wähle den Bereich und stelle seinen Plan ein.

## Tempo begrenzen {#bandwidth}

- **Überall:** **Off-site-Bandbreite** unter **Einstellungen > Speicherorte**.
- **Ein Speicherort:** **Upload-Limit** und **Download-Limit** in seiner Karte **Kopieren**.

Ein leeres Feld heißt ohne Limit. 1024 KB/s sind 1 MB/s.

### Bremsen, während jemand streamt {#streaming}

Schalte in der Karte **Streaming** die Option **Off-site-Kopien beim Streaming bremsen** ein und stelle **Upload-Grenze beim Streaming** ein. Plex, Jellyfin und Emby werden am Namen ihres Images erkannt, und unter **Mediaserver** kannst du andere wählen. Ein paar Minuten nach dem Ende des Streams gilt wieder das normale Tempo.

Läuft dein Mediaserver im Netzwerk `host`, merkt BombVault nicht, dass jemand streamt, denn Docker zählt dort keinen Verkehr. Eine Kopie per SFTP oder in einen lokalen Ordner lässt sich nicht mittendrin bremsen. Die Grenze gilt dort erst für den nächsten Teil der Kopie.

## Speicherklasse, Kompression, Verbindungen {#connection}

Das alles findest du in der Karte **Verbindung** eines Speicherorts.

| Einstellung | Was sie macht |
|---|---|
| **Speicherklasse** | Nur S3. Wählt eine günstigere Klasse. Glacier Flexible Retrieval und Deep Archive gibt es nicht zur Wahl, weil restic daraus nicht wiederherstellen kann. |
| **Kompression** | **Aus**, **Automatisch** oder **Maximum**. |
| **Gleichzeitige Verbindungen** | 1 bis 32, leer heißt 5. Probiere bei einer weiten Leitung mehr, bei einem bremsenden Anbieter weniger. |

## Auf eine kleinere Platte kopieren {#smaller-disk}

Ist eine Platte kleiner als deine Daten, schick nur einen Teil deiner [Einträge](glossary.md) dorthin, zum Beispiel das Ordner-Set mit deinen Fotos:

1. Soll von einem großen Ordner-Set nur ein Teil dorthin, öffne zuerst **Ordner**, klicke auf **Ordner-Set hinzufügen** und leg ein zweites Set nur mit diesen Ordnern an.
2. [Füge die Platte](storage-locations.md) als Speicherort hinzu. Lass im letzten Schritt alle Bereiche ohne Haken, sonst geht der ganze Bereich dorthin.
3. Öffne einen Eintrag, der dorthin soll. Schalte in seinem Tab **Einstellungen** in der Karte **Zeitplan und Speicherort** die Platte ein. Mach das bei jedem dieser Einträge.
4. Wähle auf der Seite der Platte unter [**Wie lange aufheben**](retention.md), wie viele Sicherungen dort bleiben.

### Wenn der Platz ausgeht {#almost-full}

BombVault hält eine Kopie an, bevor der Speicherort voll ist. 2 % seiner Größe bleiben frei, ab 500 GB sind es immer 10 GB. Beim Lauf steht dann, dass der Speicherort fast voll ist. Alte Sicherungen, die deine Regel dort nicht mehr braucht, räumt BombVault trotzdem weg, und die nächste Kopie macht mit dem weiter, was fehlt.

Das klappt, wo BombVault den freien Platz sieht: auf Platten, über SFTP und bei den meisten Cloud-Speichern. S3-Dienste, Backblaze B2 und ein rest-server melden ihn nicht. Setze dafür ein [Wachstumsbudget](#growth-budget). Es warnt dich, hält aber keine Kopie an.

## Warnung, bevor es zu groß wird {#growth-budget}

Klicke bei **Off-site-Kopien** in der Zeile des Bereichs auf **Bearbeiten** und setze ein **Wachstumsbudget**. BombVault warnt dich oberhalb dieser Größe und löscht nichts. Hat eine Kopie Löschschutz, brauchst du es auf jeden Fall, denn dort räumt BombVault nicht auf, und sie wächst immer weiter.

## Alles im Haus behalten {#no-off-site}

Schalte am Ende der Karte **Off-site-Kopien** die Option **Keine Off-site-Kopien** ein. Die Übersicht zeigt die fehlende Kopie dann in Grau.

## Nach einem Neuaufbau {#after-a-rebuild}

Nach **Sicherungen entdecken** oder einem Notfall ohne die alten Einstellungen weiß BombVault nicht, welche Einträge im Haus bleiben sollten. Die Kopien der betroffenen Bereiche warten deshalb, bis du entscheidest.

![Braucht dich nach einem Neuaufbau: Die Ordner-Sets haben Sicherungen aus der Zeit vor dieser Datenbank gefunden, und ihre Off-site-Kopien warten auf die Entscheidung.](assets/screenshots/offsite/copy-decision-dark.png#only-dark)
![Braucht dich nach einem Neuaufbau: Die Ordner-Sets haben Sicherungen aus der Zeit vor dieser Datenbank gefunden, und ihre Off-site-Kopien warten auf die Entscheidung.](assets/screenshots/offsite/copy-decision-light.png#only-light)

1. Klicke auf der Übersicht unter **Braucht dich** auf **Erst die Regeln prüfen** und schau, wohin jeder Eintrag geht.
2. Klicke auf **Als eigene dieses Servers übernehmen**. Du siehst, was der nächste Lauf kopiert. Hake Namen an, zu denen es hier keinen Eintrag gibt, wenn sie nicht mitkopiert werden sollen.

Importierst du eine [Einstellungsdatei](settings-file.md), kommen die Regeln zurück, bestätigen musst du trotzdem.
