# Übersicht

Die Übersicht beantwortet zwei Fragen: Ist alles gesichert, und braucht dich etwas?

![Die Übersicht nach ein paar Tagen: der Statuskopf, Braucht dich mit einer Warnung, der Schutz jedes Bereichs und die Speicherorte.](assets/screenshots/overview/home-dark.png#only-dark)
![Die Übersicht nach ein paar Tagen: der Statuskopf, Braucht dich mit einer Warnung, der Schutz jedes Bereichs und die Speicherorte.](assets/screenshots/overview/home-light.png#only-light)

## Der Statuskopf {#status-head}

| Da steht | Was es bedeutet |
|---|---|
| **Alles gesichert** | Jeder Eintrag hat eine aktuelle Sicherung. |
| **Gesichert, mit Hinweisen** | Jeder Eintrag hat eine aktuelle Sicherung, aber etwas solltest du dir ansehen. Vielleicht fehlen einzelne Dateien, die nicht lesbar waren, oder eine Prüfung unter **Schutzstatus** ist gelb oder rot. |
| **Noch nicht alles geschützt** | Manche Einträge haben keine aktuelle Sicherung, zum Beispiel weil sie noch auf ihre erste warten. |
| **3 Sachen brauchen dich** | Etwas ist fehlgeschlagen oder wartet auf eine Entscheidung. |
| **Sichert gerade** | Eine Sicherung läuft. **Lauf ansehen** öffnet sie. |
| **Off-site-Kopie läuft** | Eine Kopie läuft. Einen Prozentwert gibt es dabei nicht. |

## Braucht dich {#needs-you}

Diese Karte listet auf, was du dir ansehen solltest, das Neueste zuerst. Jede Zeile hat ihren eigenen Ausweg:

| Zeile | Was du anklickst |
|---|---|
| Eine Sicherung ist fehlgeschlagen | **Fehler ansehen**, dann **Erneut versuchen** |
| Off-site-Kopie fehlgeschlagen | **Jetzt replizieren** |
| Eine Anomalie | **Prüfen** |
| Ein neuer Container, den noch nichts sichert | **Ab jetzt sichern** oder **Nicht sichern** |
| Eine Sicherung hat aufgegeben, weil ihre App beschäftigt war | **Erneut versuchen**, siehe [Wenn die App beschäftigt ist](app-busy.md) |
| Sicherungen aus der Zeit vor dieser Datenbank, also von vor einer Neuinstallation | **Erst die Regeln prüfen**, dann **Als eigene dieses Servers übernehmen**, siehe [Nach einem Neuaufbau](offsite-copies.md#after-a-rebuild) |
| Sichere dein Recovery-Kit | Herunterladen, ablegen und auf **Sicher aufbewahrt** klicken |
| Deine Sicherungen werden nicht automatisch geprüft | **Einschalten**, dann werden einmal pro Woche 5 % deiner lokalen Sicherungen gelesen, oder **Aus lassen** |

## Schutzstatus {#protection-status}

Jeder Bereich hat eine Zeile mit vier Prüfungen:

| Prüfung | Grün, wenn |
|---|---|
| **Lokal** | die letzte Sicherung aktuell ist und die letzte Prüfung keine Schäden gefunden hat |
| **Off-site** | die letzte Kopie außer Haus aktuell ist |
| **Löschschutz** | ein Test gezeigt hat, dass die Gegenseite Löschen verweigert |
| **Probe-Wiederherstellung** | eine Wiederherstellung aus der Off-site-Kopie geklappt hat |

Ein grauer Ring heißt, dass die Prüfung nicht zählt, etwa weil der Schalter **Keine Off-site-Kopien** an ist oder du einen Ort ohne Löschschutz akzeptiert hast. Ein Klick auf einen Bereich erklärt jede Prüfung im Einzelnen. Dort startest du auch eine Probe-Wiederherstellung.

![Das Schutzfenster des Bereichs Container mit seinen ausgeschriebenen Prüfungen.](assets/screenshots/overview/protection-window-dark.png#only-dark)
![Das Schutzfenster des Bereichs Container mit seinen ausgeschriebenen Prüfungen.](assets/screenshots/overview/protection-window-light.png#only-light)

**Was als geschützt zählt:** ein Eintrag, den ein Zeitplan erreicht und der eine Sicherung hat. Eine alte Sicherung eines Eintrags, den du aus dem Zeitplan genommen hast, zählt nicht. Einträge mit **Nicht sichern** werden nicht mitgezählt.

**Wann ein Bereich überfällig ist:** wenn bei einem seiner Einträge die letzte Sicherung mehr als doppelt so alt ist, wie der Plan vorsieht. Bei einem täglichen Plan ist das nach zwei Tagen so. Ein Bereich, der auf seinen ersten geplanten Lauf wartet, zeigt **Noch keine Sicherung** und ist nicht überfällig.

## Speicherorte {#storage-locations}

Die Karte zeigt, wie voll jeder Speicherort ist, wie schnell er wächst und wann er voll sein wird. S3, B2 und rest-server melden ihren freien Platz nicht, dort siehst du also nur das Wachstum.

## Verlauf {#history}

**Läufe** listet jeden Lauf mit Ergebnis und Dauer auf. **Protokoll** zeigt jede Zeile, die BombVault geschrieben hat. Eine orange Zeile heißt, dass die Sicherung geklappt, aber etwas ausgelassen hat, und die Zeile nennt es.

## Karten anordnen {#customize}

Klicke auf **Anpassen** und ziehe, vergrößere oder verstecke dann Karten. **Fertig** beendet das. Die Anordnung wird in diesem Browser gespeichert.

![Der Anpassen-Modus: Die Karten lassen sich ziehen, in der Größe ändern und verstecken.](assets/screenshots/overview/customize-dark.png#only-dark)
![Der Anpassen-Modus: Die Karten lassen sich ziehen, in der Größe ändern und verstecken.](assets/screenshots/overview/customize-light.png#only-light)

Diese Karten sind anfangs versteckt:

| Karte | Zeigt |
|---|---|
| **Anomalien** | offene Funde |
| **Nicht gesichert** | alles, was kein Zeitplan abdeckt, mit dem Grund |
| **Kalender** | die letzten 90 Tage, ein Quadrat pro Tag |
| **Speicher** | die Größe jedes Bereichs und wie viel Platz es spart, dass gleiche Daten nur einmal gespeichert werden |
| **Überblick** | den ältesten Snapshot, die nächste Sicherung, die letzte |
| **Statistik** | die Zahl der Container, VMs, Fehler und Pläne |
| **Host-Integration** | ob BombVault Docker, libvirt, restic und rclone erreicht |
