# Löschschutz

Ein Angreifer, der deinen Server übernimmt, kann jede Sicherung löschen, die der Server erreicht. Ein Speicherort mit Löschschutz lässt das nicht zu.

## Was schützen kann {#what-protects}

| Ort | Schutz |
|---|---|
| rest-server mit `--append-only` | Ja, und BombVault testet ihn. |
| [Empfangsserver](receiver.md#receiving-server) eines gekoppelten BombVault | Ja, ist für dich eingerichtet. |
| S3-Bucket mit Versionierung und Object Lock | Möglich, aber BombVault kann es nicht testen. |
| Cloud-Laufwerk | Nein |
| Ordner auf diesem Server | Nein |

## Einschalten {#delete-protection-append-only}

1. Starte die Gegenseite mit `--append-only`. Das [Beispiel zum rest-server](example-rest-server.md) zeigt, wie das geht.
2. Öffne die Seite des Speicherorts und schalte **Löschschutz (append-only)** ein.
3. Klicke neben **Löschschutz jetzt testen** auf **Testen**. Danach sollte **Zuletzt: Löschen verweigert** dastehen.

    ![Die Karte Löschschutz eines Speicherorts nach einem Test: Löschen verweigert.](assets/screenshots/storage/protection-dark.png#only-dark)
    ![Die Karte Löschschutz eines Speicherorts nach einem Test: Löschen verweigert.](assets/screenshots/storage/protection-light.png#only-light)

!!! warning "Alte Sicherungen werden dort nicht aufgeräumt"
    BombVault kann einen geschützten Speicherort nicht aufräumen. Räume auf der Gegenseite auf und setze ein [Wachstumsbudget](offsite-copies.md#growth-budget), damit du gewarnt wirst, bevor er voll ist.

## Der Manipulationstest {#tamper-test}

BombVault versucht, etwas zu löschen, das es gar nicht gibt. Weigert sich der Server, ist der Speicherort geschützt. Den Zeitplan dafür findest du unter **Einstellungen > Prüfung > Automatische Prüfungen > Löschschutz prüfen**.

| Ergebnis | Bedeutung |
|---|---|
| **Zuletzt: Löschen verweigert** | Geschützt |
| **Zuletzt: Löschen nicht verweigert** | Nicht geschützt, meist weil `--append-only` fehlt. Du bekommst eine Nachricht. |
| Kein klares Ergebnis | Der Server hat nicht geantwortet. Das letzte Ergebnis bleibt stehen. |

Unter `/locks/` geht Löschen auch mit Schutz. restic braucht das für seine eigenen Sperren.

## Absichtlich ohne Schutz {#accept}

Schalte auf der Seite des Speicherorts **Ohne Löschschutz akzeptieren** ein. Die Übersicht zeigt dann einen grauen Ring. Die Sicherungen dort lassen sich weiterhin löschen.

## Beweis, dass du wiederherstellen kannst {#dr-drills}

| Prüfung | Was sie macht |
|---|---|
| **Sicherungen prüfen** | Liest einen Teil deiner lokalen Sicherungen und prüft ihn. Den Zeitplan findest du unter **Einstellungen > Prüfung > Automatische Prüfungen**. |
| **Probe-Wiederherstellung** | Stellt einen echten Eintrag aus der Off-site-Kopie in einen abgeschotteten Ordner wieder her, vergleicht jede Datei und räumt auf. Klicke unter **Schutzstatus** auf einen Bereich, um sie zu starten. |
