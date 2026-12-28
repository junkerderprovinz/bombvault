# Wie lange aufheben

Jeder Speicherort hat eine Regel, wie viele Sicherungen bleiben. Du stellst sie auf seiner Seite unter **Wie lange aufheben** ein.

![Wie lange aufheben mit Ausgewogen: Die Punkte zeigen, welche der 40 Beispielsicherungen bleiben.](assets/screenshots/storage/keep-dark.png#only-dark)
![Wie lange aufheben mit Ausgewogen: Die Punkte zeigen, welche der 40 Beispielsicherungen bleiben.](assets/screenshots/storage/keep-light.png#only-light)

## Eine Regel wählen {#keep}

Eine Regel behält von jedem Tag, jeder Woche, jedem Monat und jedem Jahr die neueste Sicherung. Wie weit das zurückreicht, stellst du ein.

| Regel | Tage | Wochen | Monate | Jahre |
|---|---|---|---|---|
| **Kurz** | 7 | 4 | 3 | 0 |
| **Ausgewogen** | 7 | 4 | 6 | 2 |
| **Lang** | 14 | 8 | 12 | 3 |

Mit **Eigene Werte** setzt du die Zahlen selbst, auch wie viele der letzten Sicherungen bleiben. Eine 0 schaltet eine Zählung ab. Steht alles auf 0, bleibt alles.

- **Ein Bereich soll abweichen:** Klicke unter **Regeln je Bereich** auf **Regeln ändern**.
- **Sehen, was als Nächstes wegkommt:** Öffne **Wie lange aufheben** unter **Einstellungen > Speicherorte** und schau bei **Was der nächste Lauf entfernen würde**. Dabei ändert sich nichts.
- **Vor dem Verkürzen nachfragen** ist an und fragt nach, bevor eine Änderung Sicherungen entfernt.

## Wann nichts gelöscht wird {#exceptions}

- An einem Speicherort mit Löschschutz. Dort entscheidet die Gegenseite.
- Solange ein Eintrag eine offene kritische [Anomalie](anomalies.md#retention-hold) zu verlorenen Daten hat.
- Nach einer unvollständigen Sicherung, etwa wenn ein Ordner fehlte oder Dateien nicht lesbar waren. Die älteren bleiben, bis eine vollständige durchläuft, und du bekommst eine Nachricht.

## Beispiel: was Ausgewogen behält {#example-retention}

Ein Container wurde seit dem 1. Oktober 2024 jede Nacht gesichert. Am Mittwoch, dem 4. November 2026, sind das 765 Sicherungen. **Ausgewogen** behält 14 davon:

| Regel | Sicherungen, die dazukommen |
|---|---|
| 7 Tage | 29., 30. und 31. Okt, 1., 2., 3. und 4. Nov |
| 4 Wochen | 18. und 25. Okt |
| 6 Monate | 30. Jun, 31. Jul, 31. Aug, 30. Sep |
| 2 Jahre | 31. Dez 2025 |

Eine Sicherung, die von mehreren Zählungen gewählt wird, bleibt nur einmal. Das laufende Jahr zählt als Jahr, also reichen **2** Jahre bis zum Ende des Vorjahres zurück.

| Regel | Behaltene Sicherungen | Älteste behaltene Sicherung |
|---|---|---|
| **Kurz** | 10 | 30. September 2026 |
| **Ausgewogen** | 14 | 31. Dezember 2025 |
| **Lang** | 30 | 31. Dezember 2024 |

Ein Wechsel von **Ausgewogen** zu **Kurz** würde vier davon endgültig löschen: 30. Juni, 31. Juli, 31. August und 31. Dezember 2025.
