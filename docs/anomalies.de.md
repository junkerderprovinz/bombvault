# Anomalien

BombVault vergleicht jede Sicherung mit den früheren desselben Eintrags. Sind plötzlich die meisten Daten neu oder weg, warnt es dich. Dahinter kann Ransomware stecken, eine kaputte App oder etwas, das du selbst getan hast.

![Die Seite Anomalien mit einem offenen kritischen Fund.](assets/screenshots/anomalies/page-dark.png#only-dark)
![Die Seite Anomalien mit einem offenen kritischen Fund.](assets/screenshots/anomalies/page-light.png#only-light)

## Was du mit einem Fund machst {#closing}

1. Öffne den Fund auf der Seite **Anomalien**.
2. Klicke auf **Mit der Sicherung davor vergleichen**. Du siehst die Ordner, in denen Dateien verschwunden, dazugekommen oder geändert sind.
3. Entscheide:

| Es war | Das tust du |
|---|---|
| ein Schaden oder ein Angriff | Stelle zuerst die letzte gute Sicherung wieder her. Der Fund verlinkt sie. Dann **Quittieren**. |
| du selbst, etwa nach dem Aufräumen | **Als erwartet markieren**. Die neue Größe gilt nach 10 Sicherungen als normal. |
| nichts Wichtiges | **Quittieren**. Solange die Ursache bleibt, warnt BombVault dich nicht noch einmal. Verschwindet sie und kehrt zurück, bekommst du eine neue Warnung. |

Warnungen schließen sich von selbst, sobald ihre Ursache weg ist. Kritische Funde zu verlorenen Daten oder einer volllaufenden Platte bleiben, bis du handelst. Ein Fund zu einer beschädigten SQLite-Datei schließt sich von selbst, sobald eine Sicherung wieder eine heile Datei enthält.

## Alte Sicherungen bleiben so lange {#retention-hold}

Solange ein Fund zu verlorenen Daten, neu geschriebenen Daten oder einer beschädigten SQLite-Datei offen ist, löscht BombVault keine alten Sicherungen dieses Eintrags.

!!! warning "Erst wiederherstellen, dann schließen"
    Sobald du den Fund im Browser schließt, löscht das nächste Aufräumen wieder alte Sicherungen nach den Aufbewahrungsregeln. Schließt du ihn auf dem Handy, bleiben sie. Klicke dann im Browser unter **Geschlossen in den letzten 30 Tagen** auf **Alte Sicherungen nicht mehr zurückhalten**.

## Was geprüft wird {#checks}

- Wie viele neue Daten eine Sicherung gespeichert hat
- Wie groß die Quelle ist und wie viele Dateien sie hat
- Wie lange die Sicherung gedauert hat
- Sicherungen und Wiederherstellungsprüfungen, die fehlschlagen
- Ob die [SQLite-Dateien](#sqlite) in einer Sicherung beschädigt sind
- Wie bald ein Speicherort voll ist. S3, B2 und rest-server melden keinen freien Platz.

Ein Eintrag lernt aus seinen ersten 10 Sicherungen. Eine fast leere Quelle, neu geschriebene Daten und Fehler werden von Anfang an gemeldet. **Lernfortschritt** zeigt, wie weit jeder Eintrag ist.

Ein ZFS-Eintrag kann mehrere Datasets enthalten, also eigenständige Bereiche eines ZFS-Speichers. BombVault prüft jedes für sich. Siehe [ZFS-Probleme](zfs-problems.md#anomalies).

## Beschädigte SQLite-Dateien {#sqlite}

Sonarr, Radarr, Home Assistant und viele andere Apps speichern alles in einer einzigen SQLite-Datei. Geht sie kaputt, läuft die App oft noch tagelang weiter, und jede neue Sicherung enthält die kaputte Datei. BombVault sucht danach in den Sicherungen von Containern und Ordner-Sets.

Nach einer Sicherung kopiert es die Datenbankdateien aus der Sicherung in den Wiederherstellungsordner und lässt sie dort von SQLite prüfen. Die Datei der App selbst öffnet es nie. Der Fund nennt die Datei und, wenn BombVault sie kennt, die letzte Sicherung, in der sie noch heil war.

Das tust du: Stoppe die App, stelle die letzte gute Sicherung wieder her und starte die App wieder. Mach das auch dann, wenn die App noch zu laufen scheint. Nennt der Fund keine letzte gute Sicherung, hat BombVault die Datei noch nie heil gesehen oder diese Sicherung nicht mehr. Stell dann eine ältere Sicherung wieder her, starte die App und sichere sie neu. Bleibt der Fund offen, war die Datei auch dort schon beschädigt, und du gehst weiter zurück.

BombVault prüft eine Datei nur dann erneut, wenn sie sich seit der letzten Prüfung geändert hat. Wie oft, hängt von der Größe der Datei ab und davon, wo ihre Sicherung liegt:

| Größe der Datei | Sicherung an einem lokalen Speicherort | Sicherung an einem entfernten Speicherort |
|---|---|---|
| Bis 100 MB | Nach jeder Sicherung | Einmal pro Woche |
| 100 MB bis 200 MB | Nach jeder Sicherung | Nie |
| 200 MB bis 4 GB | Einmal pro Woche | Nie |
| Größer als 4 GB | Nie | Nie |

Wo in der Tabelle einmal pro Woche steht, wartet BombVault bei einer beschädigten Datei nicht so lange. Es prüft sie schon nach der nächsten Sicherung wieder, in der sie sich geändert hat. So siehst du bald, ob sie wieder heil ist.

Schreibt eine App in ihre Datei, während die Sicherung sie liest, überspringt BombVault die Datei und versucht es nach der nächsten Sicherung noch einmal.

BombVault sucht nach Dateien, die auf `.db`, `.db3`, `.sqlite` oder `.sqlite3` enden, und behält je Eintrag die 200 größten im Blick. Eine neue Datei prüft es ab der zweiten Sicherung. Schreibt eine App ständig, lass BombVault sie [für die Sicherung stoppen](stop-containers.md). Dann lässt sich auch ihre Datei prüfen.

## Einstellungen {#settings}

**Einstellungen > Prüfung > Anomalien**:

| Einstellung | Standard | Was sie macht |
|---|---|---|
| **Anomalien erkennen** | An | Aus blendet auch die Seite aus. |
| **Empfindlichkeit** | Ausgewogen | Streng meldet kleinere Änderungen, Nachsichtig nur große. |
| **Benachrichtigen bei** | Nur kritische Funde | Ab dieser Stufe geht eine Nachricht raus. |
| **Alte Sicherungen behalten, solange eine ernste Anomalie offen ist** | An | Ernst heißt verlorene Daten, neu geschriebene Daten oder eine beschädigte SQLite-Datei. |

Ein Eintrag kann in seinem Tab **Prüfung** eine eigene Empfindlichkeit haben.
