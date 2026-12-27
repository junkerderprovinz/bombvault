# Knoten

Ein Knoten ist ein weiteres BombVault, dessen Sicherungen du von hier aus planst, zum Beispiel auf einem VPS oder einem Computer. Der Server, der plant, heißt auf dieser Seite Heiminstanz.

![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-dark.png#only-dark)
![Die Karte des Knotens vps-falkenstein auf der Seite Instanzen: Verbunden, seine Version, seine Sicherungen auf dem Empfangsserver und wann jeder Bereich sichert.](assets/screenshots/nodes/card-light.png#only-light)

## Was ein Knoten kann {#how-it-works}

- Ein Server sichert Container und Ordner. Ein Computer sichert Ordner.
- Er braucht keinen offenen Port, außer er bewahrt seine Sicherungen selbst auf.
- Seine Sicherungen gehen direkt zum Speicherort, nie über das Relay.
- Ein BombVault, das selbst Knoten hat, kann keiner werden.

## Einen Knoten hinzufügen {#add}

Du brauchst ein Anmeldepasswort auf der Heiminstanz und BombVault [auf dem anderen Server](install-docker.md) oder die [Desktop-App](desktop.md) auf dem Computer.

1. Öffne auf der Heiminstanz **Instanzen** und klicke auf **Hinzufügen**.
2. Wähle **Server mit BombVault** oder **Computer**, dann **Weiter**.
3. Klicke auf **Phrase zeigen**. Öffne auf dem neuen Gerät **Einstellungen > Kopplung**, klicke auf **Phrase eingeben** und gib die zwölf Wörter ein. Auf einem Computer nimmst du beim ersten Start **Mit meinem Server verbinden**.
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

- **Jetzt sichern** im Menü startet eine Sicherung auf dem Knoten.
- **Wiederherstellen** auf der Seite des Eintrags schreibt ihn auf den Knoten zurück und ersetzt, was dort liegt.
- **Ordner-Set hinzufügen** legt einen Ordner auf dem Knoten an.

![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Die Seite von nextcloud auf vps-falkenstein mit seinen Sicherungen und einem Knopf Wiederherstellen neben jeder.](assets/screenshots/nodes/entry-light.png#only-light)

Einstellungen, Schlüssel und Speicher des Knotens bleiben für die Heiminstanz unerreichbar, und löschen kann sie dort nicht.

## Von Problemen erfahren {#watch}

![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Die Karte Knoten in der Übersicht: einer von drei Knoten verbunden, zwei Fehler, eine Anomalie und ein inaktiver Knoten.](assets/screenshots/nodes/overview-card-light.png#only-light)

Die Heiminstanz schickt eine Nachricht, wenn die Sicherung oder Kopie eines Knotens fehlschlägt oder wenn sie 26 Stunden nichts von ihm gehört hat. Ein Knoten ohne Ziel für seine Sicherungen gilt schon nach 6 Stunden als verschollen.

## Einen Knoten ersetzen oder freigeben {#replace-release}

**Der Server wurde neu aufgesetzt oder ersetzt:** Installiere dort BombVault, klicke auf der Karte auf **Neu verbinden** und gib die Wörter ein. Der Knoten bekommt seinen Schlüssel, seine Ordner-Sets und seine Sicherungen zurück. Fahre vorher den alten Server herunter. Hatte der neue schon einen eigenen Plan, schalte **Von diesem Server planen lassen** ein.

**Ein Knoten aus einer Compose-Datei** kommt mit demselben `APP_KEY` und `NODE_HOME` zurück. Lass nie zwei Server mit demselben Schlüssel laufen.

**Du willst ihn nicht mehr:** Klicke auf **Freigeben**. Seine Sicherungen und Kopien bleiben.

!!! warning "Schütze die Heiminstanz"
    Wer die Heiminstanz übernimmt, steuert alle ihre Knoten. Nutze ein Anmeldepasswort und halte sie vom Internet fern. Mehr dazu unter [Sicherheit](security.md#nodes).
