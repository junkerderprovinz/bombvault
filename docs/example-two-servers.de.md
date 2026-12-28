# Beispiel: zwei Server bewahren gegenseitig Kopien auf

Auf **TOWER** laufen die Container. **VAULT** ist eine zweite Unraid-Kiste, die die Kopien annimmt und sich weigert, sie zu löschen.

## Schritt für Schritt {#worked-example-two-unraid-boxes-end-to-end}

1. **Bereite beide vor.** Setze unter **Einstellungen > Sicherheit** ein Anmeldepasswort. Schalte unter **Einstellungen > Instanzen** den Punkt **Instanzen** ein, dann steht die Seite im Menü.
2. **Kopple sie.** Öffne auf TOWER **Einstellungen > Kopplung** und klicke auf **Phrase generieren**. Gibt es schon eine, nimm **Phrase zeigen**. Klicke auf VAULT auf **Phrase eingeben** und gib die zwölf Wörter ein. Klicke dann auf beiden unter **Wartet auf Freigabe** auf **Freigeben**.
3. **Stell die Anfrage.** Öffne auf TOWER **Instanzen** und schalte auf der Karte von VAULT **Empfänger** ein. Wähle, was kopiert werden soll, etwa Container, und als Ort den **Empfangsserver von VAULT**. Klicke auf **Anfrage senden**.
4. **Erlaube sie.** Öffne auf VAULT **Instanzen** und klicke auf der Karte von TOWER auf **Erlauben**. Beim ersten Mal fragt VAULT nach einem Ordner, etwa `user/appdata/rest-server`. Klicke auf **Einrichten und weiter**, dann startet der Empfangsserver.
5. **Prüfe.** Auf TOWER steht der neue Speicherort unter **Speicherorte** mit eingeschaltetem Löschschutz. Nach der nächsten Sicherung ist die Kopie da.

Den Schutz prüfst du auf der Seite des Speicherorts mit **Löschschutz jetzt testen**. Bei **Nicht geschützt** fehlt dem Container `rest-server` auf VAULT die Option `--append-only`. Ist der Test nicht eindeutig, stimmt meist die Adresse oder die Anmeldung nicht.

## Die Kopien auf VAULT im Blick {#watch}

Schalte auf VAULT unter **Einstellungen > Instanzen** den Schalter **Empfänger** ein. Er ist ein anderer als der in Schritt 3. Öffne dann im Menü **Instanzen** die **Details** von TOWER, klicke auf **Repository hinzufügen** und wähle das empfangene Repository.

## Die andere Richtung {#mutual}

Wiederhole die Schritte 3 bis 5 von VAULT aus. Dann bewahrt jede Kiste die Kopien der anderen auf, und keine kann sie löschen.

!!! tip "Ordner gibst du ohne `/mnt` ein"
    Tippe `user/appdata/rest-server`, nicht `/mnt/user/appdata/rest-server`. Fügst du einen vollständigen Pfad ein, sagt dir BombVault den richtigen.
