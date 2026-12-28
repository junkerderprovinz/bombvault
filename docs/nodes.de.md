# Knoten

Ein Knoten ist ein weiteres BombVault, dessen Sicherungen du von hier aus planst, zum Beispiel auf einem Computer oder einem VPS, einem gemieteten Server im Internet. Der Server, der plant, heißt auf dieser Seite Heiminstanz.

![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-dark.png#only-dark)
![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-light.png#only-light)

## Was ein Knoten kann {#how-it-works}

- Ein Server sichert Container und Ordner. Ein Computer sichert Ordner.
- Er braucht keinen offenen Port, außer er bewahrt seine Sicherungen selbst auf.
- Seine Sicherungen gehen direkt zum Speicherort, nie über das [Relay](pairing.md#relay), den Vermittlungsserver deiner Gruppe.
- Ein BombVault, das selbst schon Knoten plant, kann nicht der Knoten eines anderen werden.

## Einen Knoten hinzufügen {#add}

Du brauchst ein Anmeldepasswort auf der Heiminstanz und BombVault [auf dem anderen Server](install-docker.md) oder die [Desktop-App](desktop.md) auf dem Computer.

1. Öffne auf der Heiminstanz **Einstellungen > Instanzen > Öffnen** und klicke auf **Hinzufügen**.
2. Wähle **Server mit BombVault** oder **Computer**, dann **Weiter**.
3. Klicke auf **Phrase zeigen**. Hat die Heiminstanz noch keine, heißt der Knopf **Phrase generieren**. Öffne auf dem neuen Gerät **Einstellungen > Kopplung**, klicke auf **Phrase eingeben** und gib die zwölf Wörter ein. Auf einem Computer nimmst du beim ersten Start **Mit meinem Server verbinden**.
4. Sobald gemeldet wird, dass der Server beigetreten ist, klicke auf **Weiter**.
5. Lass **Von diesem Server planen lassen** an. Wähle, [wohin die Sicherungen gehen](node-placement.md), und stelle **Sichert täglich um** ein.

    ![Der Schritt Planen: der Empfangsserver gewählt, Adresse für Knoten mit einer https-Adresse ausgefüllt und Sichert täglich um 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Der Schritt Planen: der Empfangsserver gewählt, Adresse für Knoten mit einer https-Adresse ausgefüllt und Sichert täglich um 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

6. Klicke auf **Fertig**.

Ist **Von diesem Server planen lassen** aus, bleibt der Knoten in deiner Gruppe und folgt seinem eigenen Plan. Ein komplettes Beispiel: [Ein VPS als Knoten](example-vps.md).

## Den Plan ändern {#schedule}

Klicke auf der Karte des Knotens auf einen Plan. Jeder Bereich hat seinen eigenen.

![Der Plan für die Container eines Knotens, von seiner Karte aus geöffnet, mit Aus, Täglich, Wöchentlich, Alle N Tage und Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Der Plan für die Container eines Knotens, von seiner Karte aus geöffnet, mit Aus, Täglich, Wöchentlich, Alle N Tage und Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- Ein Knoten, der aus war, holt alles nach, sobald er zurück ist.
- Ein Computer wartet, solange er auf Akku läuft, in einem getakteten Netz hängt oder pausiert wurde. Die Karte zeigt **Sicherung wartet** mit dem Grund.
- Alte Sicherungen werden sonntags um 03:00 nach den Regeln der Heiminstanz aufgeräumt. In dieser Zeit wartet der Knoten.

## Seine Einträge sichern und wiederherstellen {#entries}

Die Einträge des Knotens haben in der Liste **Sicherungen** einen eigenen Abschnitt.

![Der Abschnitt des Knotens vps-falkenstein in der Liste Container: nextcloud, nextcloud-db, caddy und uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Der Abschnitt des Knotens vps-falkenstein in der Liste Container: nextcloud, nextcloud-db, caddy und uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

- **Jetzt sichern** startet eine Sicherung auf dem Knoten. Du findest es auf der Seite des Eintrags und mit einem Rechtsklick auf den Eintrag in der Liste.
- **Wiederherstellen** auf der Seite des Eintrags schreibt einen Container auf den Knoten zurück und ersetzt, was dort liegt. Bei einem Ordner-Set wählst du vorher, wohin die Dateien kommen.
- **Ordner-Set hinzufügen** nimmt einen weiteren Ordner des Knotens in die Sicherung auf.

![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-light.png#only-light)

An die Einstellungen, Schlüssel und Speicherorte des Knotens kommt die Heiminstanz nicht heran. Sie kann auf dem Knoten auch keine Einträge oder Sicherungen löschen.

## Von Problemen erfahren {#watch}

![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-light.png#only-light)

Die Heiminstanz schickt eine Nachricht, wenn die Sicherung oder Kopie eines Knotens fehlschlägt oder wenn sie 26 Stunden nichts von ihm gehört hat. Ein Knoten ohne Ziel für seine Sicherungen gilt schon nach 6 Stunden als verschollen.

## Einen Knoten ersetzen oder freigeben {#replace-release}

**Der Server wurde neu aufgesetzt oder ersetzt:** Fahre zuerst den alten Server herunter, falls er noch läuft. Installiere dann BombVault auf dem neuen. Klicke auf der Heiminstanz auf der Karte des Knotens auf **Neu verbinden** und gib die zwölf Wörter auf dem neuen Server ein. Der Knoten bekommt seinen Schlüssel, seine Ordner-Sets und seine Sicherungen zurück. Hatte der neue schon einen eigenen Plan, schalte **Von diesem Server planen lassen** ein.

**In der Compose-Datei des Knotens steht `MODE: node`:** Starte dieselbe Datei auf dem neuen Server. An `APP_KEY`, seinem Schlüssel, und `NODE_HOME`, der Angabe zur Heiminstanz, erkennt ihn die Heiminstanz wieder. Fehlen dir die Werte, gibt [die API](api-nodes.md) sie zurück. Lass nie zwei Server mit demselben Schlüssel laufen.

**Du willst ihn nicht mehr:** Klicke auf **Freigeben**. Seine Sicherungen und Kopien bleiben.

!!! warning "Schütze die Heiminstanz"
    Wer die Heiminstanz übernimmt, steuert alle ihre Knoten. Nutze ein Anmeldepasswort und halte sie vom Internet fern. Mehr dazu unter [Sicherheit](security.md#nodes).
