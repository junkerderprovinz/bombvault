# Sicherungen empfangen und holen

## Einen Empfangsserver betreiben {#receiving-server}

Ein Empfangsserver nimmt die Kopien der anderen Server an und verweigert das Löschen. BombVault startet ihn als Container `rest-server`.

1. Schalte unter **Einstellungen > Instanzen** auf der Karte **Mehrere Server** den Punkt **Instanzen** ein. Dann steht die Seite im Menü.
2. Öffne auf der Seite **Instanzen** auf der Karte dieses Servers **Empfangsserver**.
3. Wähle einen Ordner auf einem Share und einen Port. Voreingestellt ist 8000.
4. Bestätige. BombVault startet den Container und testet, ob er das Löschen verweigert.

    ![Das Fenster des Empfangsservers: nur anhängen, mit Adresse, Ordner und einem Partner mit eigenem Zugang.](assets/screenshots/offsite/receiver-dark.png#only-dark)
    ![Das Fenster des Empfangsservers: nur anhängen, mit Adresse, Ordner und einem Partner mit eigenem Zugang.](assets/screenshots/offsite/receiver-light.png#only-light)

Die anderen Server finden ihn bei **Speicherort hinzufügen** unter **Aus deiner Gruppe**. Jeder bekommt eigene Anmeldedaten und einen eigenen Ordner. **Anmeldedaten entziehen** nimmt sie wieder weg, die Kopien bleiben.

- **Der Container von BombVault hat eine eigene IP-Adresse**, auf Unraid etwa mit dem Netzwerk `br0`: Trage bei **Adresse für Partner** die IP-Adresse deines Servers ein, nicht die des Containers. Partner sind die anderen Server.
- **Der andere Server steht woanders:** Er muss diese Adresse direkt erreichen, zum Beispiel über ein VPN. Das Relay transportiert keine Sicherungen.
- **Ein Server außerhalb deiner Gruppe** kann **Anmeldedaten für jemanden außerhalb der Gruppe** nutzen. Das Passwort erscheint nur einmal.

## Im Blick behalten, was ankommt {#receiver}

Der Server, der die Kopien empfängt, kann sie selbst prüfen. So merkst du, wenn vom anderen nichts mehr kommt. Mach diese Schritte auf dem empfangenden Server:

1. Schalte **Empfänger** unter **Einstellungen > Instanzen** ein.
2. Öffne auf der Seite **Instanzen** die **Details** des Servers, der die Kopien schickt.
3. Klicke auf **Repository hinzufügen** und gib einen Namen ein. Ein Repository ist der Ordner, in dem die Sicherungen liegen. Wähle ihn unter **Speicherorte, die diese Instanz meldet**. Du brauchst keinen Schlüssel, denn die Gruppe liefert ihn.

Du siehst, was angekommen ist und wie alt es ist. BombVault warnt dich, wenn das Repository beschädigt oder nicht lesbar ist oder in der von dir gesetzten Zeit nichts bekommen hat. Es schreibt nie hinein.

## Holen statt empfangen {#fetcher}

Mit **Holen** bekommt ein Server die Sicherungen eines anderen von selbst. Mach diese Schritte auf dem Server, der holen soll:

1. Schalte **Holen** unter **Einstellungen > Instanzen** ein.
2. Öffne auf der Seite **Instanzen** die **Details** des anderen Servers und klicke auf **Quelle hinzufügen**.
3. Gib einen Namen ein und wähle unter **Speicherorte, die diese Instanz meldet**, was geholt werden soll. Stelle dann die Art der Sicherung und den Zeitplan ein und speichere.
4. Warte auf den Zeitplan oder klicke auf **Jetzt holen**.

- Der andere Server muss nicht laufen. Nur der Ort, an dem seine Sicherungen liegen, muss erreichbar sein.
- Orte, deren Adresse mit `rclone:` beginnt, gehen hier nicht. Das sind zum Beispiel Cloud-Laufwerke wie Google Drive.
- Schlägt das Holen fehl, wird es am nächsten Tag erneut versucht, und du bekommst eine Meldung.
- Geholte Kopien wachsen nur, denn BombVault räumt sie nicht auf. Sie liegen dort, wo auch der [eigene Ordner](own-folder.md) dieser Art von Sicherungen ist, im Unterordner `pulled/<source id>`. Willst du neu anfangen, lösche nur diesen Unterordner. Welche `id` zu welcher Quelle gehört, siehst du im Browser, in dem du angemeldet bist, unter `https://tower:3443/api/pull/sources`. Ersetze `tower` durch deinen Server.

Wie du etwas zurückholst, steht unter [Geholte Sicherungen](restore-other-server.md#fetched).
