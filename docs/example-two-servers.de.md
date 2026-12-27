# Beispiel: zwei Server bewahren gegenseitig Kopien auf

Auf **TOWER** laufen die Container. **VAULT** ist eine zweite Unraid-Kiste, die die Kopien annimmt und sich weigert, sie zu löschen.

## Schritt für Schritt {#worked-example-two-unraid-boxes-end-to-end}

1. **Setze** auf beiden ein **Anmeldepasswort**.
2. **Kopple sie.** Öffne auf TOWER **Einstellungen > Kopplung** und klicke auf **Phrase generieren**. Klicke auf VAULT auf **Phrase eingeben** und gib die zwölf Wörter ein. Gib auf jedem den anderen frei.
3. **Stell die Anfrage.** Öffne auf TOWER **Instanzen** und schalte auf der Karte von VAULT **Empfänger** ein. Wähle die Bereiche und den **Empfangsserver von VAULT**.
4. **Erlaube sie.** Öffne auf VAULT **Instanzen** und klicke auf der Karte von TOWER auf **Erlauben**. Beim ersten Mal fragt VAULT nach einem Ordner, etwa `user/appdata/rest-server`, und startet den Server.
5. **Prüfe.** Auf TOWER steht der neue Speicherort unter **Speicherorte** mit eingeschaltetem Löschschutz. Nach der nächsten Sicherung ist die Kopie da.

Meldet der Test **Nicht geschützt**, fehlt `--append-only` beim rest-server. **Prüfung ohne Ergebnis** bedeutet meist eine falsche Adresse oder Anmeldung.

## Die Kopien auf VAULT im Blick {#watch}

Schalte auf VAULT **Empfänger** unter **Einstellungen > Instanzen** ein. Öffne die **Details** von TOWER und füge das empfangene Repository aus der Liste hinzu.

## Die andere Richtung {#mutual}

Wiederhole die Schritte 3 bis 5 von VAULT aus. Dann bewahrt jede Kiste die Kopien der anderen auf, und keine kann sie löschen.

!!! tip "Ordner gibst du ohne `/mnt` ein"
    Tippe `user/appdata/rest-server`, nicht `/mnt/user/appdata/rest-server`. Fügst du einen vollständigen Pfad ein, sagt dir BombVault den richtigen.
