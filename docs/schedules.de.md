# Zeitpläne

Unter **Einstellungen > Zeitplan** liegen alle Pläne. Von Haus aus läuft jede Nacht eine Gesamtsicherung.

![Einstellungen, Zeitplan: oben die Karte Woche, darunter die Gesamtsicherung und die Pläne pro Bereich.](assets/screenshots/schedule/week-dark.png#only-dark)
![Einstellungen, Zeitplan: oben die Karte Woche, darunter die Gesamtsicherung und die Pläne pro Bereich.](assets/screenshots/schedule/week-light.png#only-light)

## Ändern, wann Sicherungen laufen {#full-backup}

1. Öffne **Einstellungen > Zeitplan**.
2. Klicke unter **Gesamtsicherung** auf den Plan neben **Wann die Sicherungen laufen**.
3. Wähle einen Modus:

| Modus | Was du einstellst |
|---|---|
| **Aus** | Nichts. Es laufen nur Einträge und Bereiche mit eigenem Plan. |
| **Täglich** | Die Uhrzeit |
| **Wöchentlich** | Tage und Uhrzeit |
| **Alle N Tage** | Die Zahl der Tage und die Uhrzeit |
| **Cron** | Fünf Felder, etwa `0 */6 * * *` für alle 6 Stunden. Das Fenster zeigt die nächsten Läufe. |

Die Zeiten gelten in der Zeitzone des Servers. Unraid setzt sie für dich. Sonst trägst du sie beim Container als Variable `TZ` ein, in der Compose-Datei zum Beispiel als `TZ: Europe/Berlin`. Ohne sie gilt die Weltzeit UTC, und die Sicherungen starten zur falschen Stunde.

Zwei weitere Einstellungen auf dieser Karte:

- **Verpasste Sicherungen nach dem Start nachholen** holt eine verpasste Gesamtsicherung etwa zwei Minuten nach dem Start von BombVault nach.
- **Befehl vor der Gesamtsicherung** und **Befehl nach der Gesamtsicherung** laufen mit `sh -c` auf dem Server. Die Sicherung läuft auch dann, wenn der erste fehlschlägt.

## Ein Plan für einen Bereich {#plans-per-section}

Klicke unter **Pläne pro Bereich** auf **Ausnahme**, wähle den Bereich und stelle seinen Plan ein. Er fällt dann aus der Gesamtsicherung heraus, so wird nichts doppelt gesichert. **Ausnahme entfernen** schickt ihn zurück.

**Off-site-Kopien pro Bereich** macht dasselbe für Kopien. Ohne Ausnahme laufen die Kopien direkt nach jeder Sicherung.

## Ein Plan für einen Eintrag {#own-plan}

Öffne den Eintrag unter **Sicherungen**, dann **Einstellungen**, und schalte **Eigener Plan** ein. Der Eintrag fällt aus der Gesamtsicherung und aus dem Plan seines Bereichs heraus.

## Wählen, was mitmacht {#scheduled-entries}

- **Einträge im Zeitplan** zählt die Einträge pro Bereich. **Einträge** öffnet die Liste, in der jeder einen Schalter **Im Zeitplan** hat.
- **Neue Container automatisch sichern** nimmt Container in den Zeitplan, über die du noch nicht entschieden hast. Von Haus aus ist das aus.

## Die Reihenfolge festlegen {#order}

Ziehe Container und VMs auf der Karte **Reihenfolge** an ihren Platz. Geplante Läufe folgen ihr. Was du nicht einsortiert hast, kommt danach. Dabei ist zuerst dran, was am längsten nicht gesichert wurde.

## Die Woche ansehen {#week}

Die Karte **Woche** zeichnet jede geplante Sicherung, Kopie und Prüfung ein. Sie markiert Stellen, an denen drei Pläne innerhalb von zwei Stunden starten.

## Beispiel: drei Pläne, die zusammenpassen {#example}

Die meisten Container können nachts laufen, die VMs sind groß und ändern sich langsam, und Immich bekommt den ganzen Tag neue Fotos.

1. Stelle unter **Gesamtsicherung** **Täglich** um `03:00` ein.
2. Klicke unter **Pläne pro Bereich** auf **Ausnahme**, wähle **VMs** und stelle **Wöchentlich**, Sonntag, `04:00` ein.
3. Klicke unter **Off-site-Kopien pro Bereich** auf **Ausnahme**, wähle **VMs** und stelle **Wöchentlich**, Sonntag, `06:00` ein.
4. Öffne `immich` unter **Sicherungen**, dann **Einstellungen**. Stelle **Eigener Plan** auf **Cron** mit `0 */6 * * *`.

| Wann | Was läuft |
|---|---|
| Jeden Tag um 03:00 | Alles außer den VMs und `immich` |
| Sonntag um 04:00 | Die VMs |
| Sonntag um 06:00 | Die Off-site-Kopie der VMs |
| 00:00, 06:00, 12:00, 18:00 | `immich` |

Was rund um den Stopp eines Containers passiert, steht unter [Wie Container gestoppt werden](stop-containers.md).
