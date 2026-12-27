# Sicherungen empfangen und holen

## Einen Empfangsserver betreiben {#receiving-server}

Ein Empfangsserver nimmt die Kopien der anderen Server an und verweigert das Löschen. BombVault startet ihn als Container `rest-server`.

1. Öffne auf der Seite **Instanzen** auf der Karte dieses Servers **Empfangsserver**.
2. Wähle einen Ordner auf einem Share und einen Port. Voreingestellt ist 8000.
3. Bestätige. BombVault startet den Container und testet, ob er das Löschen verweigert.

    ![Das Fenster des Empfangsservers: nur anhängen, mit Adresse, Ordner und einem Partner mit eigenem Zugang.](assets/screenshots/offsite/receiver-dark.png#only-dark)
    ![Das Fenster des Empfangsservers: nur anhängen, mit Adresse, Ordner und einem Partner mit eigenem Zugang.](assets/screenshots/offsite/receiver-light.png#only-light)

Die anderen Server finden ihn bei **Speicherort hinzufügen** unter **Aus deiner Gruppe**. Jeder bekommt eigene Anmeldedaten und einen eigenen Ordner. **Anmeldedaten entziehen** nimmt sie wieder weg, die Kopien bleiben.

- **BombVault hat eine eigene IP**, zum Beispiel auf `br0`: Fülle **Adresse für Partner** aus.
- **Der andere Server steht woanders:** Er muss diese Adresse direkt erreichen, zum Beispiel über ein VPN. Das Relay transportiert keine Sicherungen.
- **Ein Server außerhalb deiner Gruppe** kann **Anmeldedaten für jemanden außerhalb der Gruppe** nutzen. Das Passwort erscheint nur einmal.

## Im Blick behalten, was ankommt {#receiver}

Die empfangende Kiste kann die Kopien selbst prüfen, so merkst du, wenn vom Absender nichts mehr kommt.

1. Schalte **Empfänger** unter **Einstellungen > Instanzen** ein.
2. Öffne auf der Seite **Instanzen** die **Details** des Absenders.
3. Füge das empfangene Repository hinzu. Du brauchst keinen Schlüssel, denn die Gruppe liefert ihn.

Du siehst, was angekommen ist und wie alt es ist. BombVault prüft das Repository dort und warnt dich, wenn es beschädigt oder nicht lesbar ist oder in der von dir gesetzten Zeit nichts bekommen hat. Es schreibt nie hinein.

## Holen statt empfangen {#fetcher}

Mit **Holen** bekommt ein Server die Sicherungen eines anderen von selbst.

1. Schalte **Holen** unter **Einstellungen > Instanzen** ein.
2. Füge in den **Details** des anderen Servers eine Quelle hinzu: das Repository, die Art der Sicherung und wie oft.
3. Warte auf den Zeitplan oder klicke auf **Jetzt holen**.

- Der andere Server muss nicht laufen. Nur sein Repository muss erreichbar sein.
- `rclone:`-Adressen funktionieren hier nicht.
- Schlägt das Holen fehl, wird es am nächsten Tag erneut versucht, und du bekommst eine Meldung.
- Geholte Kopien wachsen nur. BombVault räumt sie nicht auf. Sie liegen in `pulled/<source id>` im eigenen Ordner des Bereichs. Lösche diesen Ordner, um neu anzufangen.

Wie du etwas zurückholst, steht unter [Geholte Sicherungen](restore-other-server.md#fetched).
