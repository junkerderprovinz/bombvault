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

Beim Empfangsserver eines gekoppelten BombVault ist das schon erledigt.

1. Bereite den Speicherort vor. Einen eigenen rest-server startest du mit `--append-only`, wie im [Beispiel zum rest-server](example-rest-server.md). Bei S3 schaltest du Versionierung und Object Lock beim Anbieter ein.
2. Öffne in BombVault die Seite des Speicherorts und schalte **Löschschutz (append-only)** ein.
3. Klicke neben **Löschschutz jetzt testen** auf **Testen**. Danach sollte **Zuletzt: Löschen verweigert** dastehen.

    ![Die Karte Löschschutz eines Speicherorts nach einem Test: Löschen verweigert.](assets/screenshots/storage/protection-dark.png#only-dark)
    ![Die Karte Löschschutz eines Speicherorts nach einem Test: Löschen verweigert.](assets/screenshots/storage/protection-light.png#only-light)

!!! warning "Alte Sicherungen werden dort nicht aufgeräumt"
    BombVault kann einen geschützten Speicherort nicht aufräumen. Setze ein [Wachstumsbudget](offsite-copies.md#growth-budget), damit du gewarnt wirst, bevor er voll ist. Lösche dort nie Dateien von Hand, das zerstört die Sicherungen.

Wird der Platz knapp, hebst du den Schutz kurz auf:

1. Einen eigenen rest-server entfernst du mit `docker rm -f rest-server` und startest ihn mit demselben Befehl ohne `--append-only`. Die Sicherungen bleiben. Bei S3 entfällt dieser Schritt.
2. Schalte in BombVault **Löschschutz (append-only)** aus und klicke unter **Off-site-Kopien** beim Bereich auf **Jetzt replizieren**. BombVault räumt dabei nach deiner [Regel](retention.md) auf.
3. Mach beides wieder rückgängig und klicke auf **Testen**.

Bei S3 wird der Platz erst frei, wenn die Sperre der Daten abgelaufen ist und der Anbieter alte Versionen löscht.

## Der Manipulationstest {#tamper-test}

BombVault versucht, etwas zu löschen, das es gar nicht gibt. Weigert sich der Server, ist der Speicherort geschützt. Den Zeitplan dafür findest du unter **Einstellungen > Prüfung > Automatische Prüfungen > Löschschutz prüfen**.

| Ergebnis | Bedeutung |
|---|---|
| **Zuletzt: Löschen verweigert** | Geschützt |
| **Zuletzt: Löschen nicht verweigert** | Nicht geschützt, meist weil `--append-only` fehlt. Du bekommst eine Nachricht. |
| Kein klares Ergebnis | Der Server hat nicht geantwortet. Das letzte Ergebnis bleibt stehen. |

Eine Ausnahme ist normal: Im Unterordner `/locks/` darf restic, das Sicherungsprogramm in BombVault, seine eigenen Sperrdateien löschen. Sicherungen liegen dort nicht.

## Absichtlich ohne Schutz {#accept}

Schalte auf der Seite des Speicherorts **Ohne Löschschutz akzeptieren** ein. Auf der **Übersicht** wird dann unter **Schutzstatus** der Ring für den Löschschutz grau, und die Warnung verschwindet. Die Sicherungen dort lassen sich weiterhin löschen.

## Beweis, dass du wiederherstellen kannst {#dr-drills}

| Prüfung | Was sie macht |
|---|---|
| **Sicherungen prüfen** | Liest einen Teil deiner lokalen Sicherungen und prüft ihn, in einer neuen Installation einmal pro Woche. Den Zeitplan findest du unter **Einstellungen > Prüfung > Automatische Prüfungen**. |
| **Probe-Wiederherstellung** | Stellt einen echten Eintrag aus der Off-site-Kopie in einen abgeschotteten Ordner wieder her, vergleicht jede Datei und räumt auf. Klicke unter **Schutzstatus** auf einen Bereich, um sie zu starten. |
| **Start-Test** | Startet eine Kopie eines Containers aus seiner neuesten Sicherung und lädt seinen neuesten Datenbank-Dump in eine leere Datenbank. Jede geplante Prüfung testet einen Container. Siehe [Tab Prüfung](entry.md#verify-tab). |
