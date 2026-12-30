# Fehlersuche

Klicke zuerst auf der Übersicht auf **Anpassen** und füge die Karte **Host-Integration** hinzu. Sie prüft Docker, SSH, restic und alle Mounts und nennt, was fehlt.

## Finde dein Problem {#index}

| Thema | Seite |
|---|---|
| BombVault öffnet oder startet nicht, Anmeldung, Handy, Knoten | Diese Seite |
| Eine Sicherung, ein Dump oder eine Wiederherstellung ist fehlgeschlagen | [Probleme mit Sicherungen](troubleshooting-backups.md) |
| Ein Speicherort oder eine Kopie funktioniert nicht | [Probleme mit dem Speicher](troubleshooting-storage.md) |
| VMs verbinden sich nicht | [VM-Sicherungen einrichten](vm-backup-ssh-setup.md#troubleshooting) |
| Ein ZFS-Code | [ZFS-Probleme](zfs-problems.md) |
| Ein KI-Assistent verbindet sich nicht | [MCP-Tools und Limits](mcp-tools.md#troubleshooting) |

## Die Seite öffnet sich nicht {#i-cannot-reach-the-web-ui}

Öffne `https://<server-ip>:3443`, mit `https`, und akzeptiere die Zertifikatswarnung. Nur wenn du beim Container `HTTP_ONLY` auf `true` gestellt hast, ist es `http://<server-ip>:3000`.

## Der Container startet nicht {#container-does-not-start}

| Was du siehst | Was du tust |
|---|---|
| Er startet immer wieder neu, und im Log steht `APP_KEY is set but is not a key` oder `APP_KEY must be exactly 64 lowercase hex characters` | Bis Version 10.9.0 brauchte BombVault einen eigenen Schlüssel von dir. Aktualisiere auf die neueste Version. Bei einer Neuinstallation entferne auch die Variable `APP_KEY`: Klicke auf Unraid auf das Symbol von BombVault und dann auf **Edit**. |
| Er startet gar nicht, und das Log ist leer | Docker hat den Start abgelehnt. Der Grund steht in dem Fenster, das Unraid beim Installieren oder Bearbeiten des Containers zeigt. |
| In diesem Fenster steht `port is already allocated` | Ein anderer Container belegt den Port, der in der Meldung steht. Trage bei **WebUI Port (HTTPS)** oder **WebUI Port (HTTP)** eine freie Nummer ein. |
| Das Log-Fenster schließt sich sofort | Öffne oben rechts in Unraid mit dem Symbol `>_` das Terminal und gib `docker logs BombVault` ein. |

## Ich habe das Anmeldepasswort vergessen {#i-forgot-the-login-password}

Klicke auf der Anmeldeseite auf **Passwort vergessen?**. Der Code steht im Log des Containers. Siehe [Passwort vergessen](login.md#forgotten).

## Ich habe meinen APP_KEY verloren {#i-lost-my-app_key}

Dein Anmeldepasswort, das [Recovery-Kit](recovery-kit.md) oder eine [Schlüsselhinterlegung](key-keeper.md) öffnet die Sicherungen noch. Nimm den [Notfall-Assistenten](emergency.md). Ohne eines davon sind verschlüsselte Sicherungen verloren.

## BombVault fragt nach dem Passwort, bevor es startet {#locked-after-a-move}

`/config` kommt von einem anderen Rechner, oder das Mainboard wurde getauscht. Gib das Anmeldepasswort oder einen Wiederherstellungscode aus der Karte **Verschlüsselung** ein. Hast du beides nicht, trage den Schlüssel aus deinem Recovery-Kit beim Container als Variable `APP_KEY` ein und starte neu. Auf Unraid bearbeitest du dafür den Container und klickst unten auf **Add another Path, Port, Variable, Label or Device**.

## Es heißt, app.key fehlt {#app-key-missing}

- **Du hast eine Kopie der Datei:** Lege sie als `app.key` in den Ordner `/config` zurück, auf Unraid `appdata/bombvault`, und starte neu.
- **Du hast nur das Recovery-Kit:** Trage dessen Schlüssel als Variable `APP_KEY` ein, wie im Abschnitt darüber, und starte neu. Melde dich einmal mit deinem Passwort an und entferne die Variable dann wieder.

## Sicherungen stehen still, der Schlüssel lässt sich nicht mehr öffnen {#backups-stopped-and-say-the-key-can-no-longer-be-opened}

`APP_KEY` wurde geändert, nachdem du einen anderen Server übernommen hast. Setze ihn zurück, oder lade das Recovery-Kit unter **Wiederherstellung > Notfall** noch einmal.

## Das Handy kommt nicht rein {#android-cannot-open}

| Du siehst | Was du tust |
|---|---|
| Die Anmeldeseite | Aktualisiere die App. Öffne auf der Seite **Instanzen** des Servers die **Details** des Handys und schalte unter **Überwachung** **Diese Instanz abfragen** ein. |
| **Nicht erreichbar** | Weder der Server noch das [Relay](pairing.md#relay) antwortet. Das Relay verbindet das Handy unterwegs mit dem Server. Prüfe, ob der Server läuft. |
| **Zertifikat geändert**, **Schlüssel der Instanz geändert** | Vertraue nur, wenn du den Grund kennst, etwa nach einer Neuinstallation. |

## Benachrichtigungen kommen nicht an {#notifications-do-not-arrive}

Klicke beim Kanal auf **Test senden** und lies die Zeile darunter.

- **Es wird nichts gesendet:** Prüfe, ob der Kanal an ist und was bei **Benachrichtigen** steht. **Nur bei Fehler** bleibt nach einem guten Lauf still.
- **Du hast die Adresse geändert:** Gib Token oder Passwort noch einmal ein.
- **Gotify:** Die **Server-URL** hat kein `/message` am Ende. Kopiere das App-Token noch einmal.
- **Discord:** Nimm einen Kanal **Discord**, nicht **Webhook**.
- **Webhook:** Prüfe die Schreibweise der Platzhalter, etwa `%%title%%`.
- **Unraid:** Teste zuerst **Einstellungen > Anbindungen > Host-SSH**.
- **E-Mail:** Nimm **STARTTLS** mit Port 587 und **TLS** mit 465.

## Ein Knoten funktioniert nicht {#node-waiting}

Ein [Knoten](nodes.md) ist ein BombVault, dessen Sicherungen du von hier aus planst.

- **Wartet auf den Knoten:** Prüfe, ob er läuft und das Relay erreicht.
- **Der Knoten erreicht sein Repository nicht:** Klicke auf der Karte des Knotens auf **Ziel ändern** und kopiere die **Adresse für Knoten**. Führe auf dem Server des Knotens im Terminal `curl <Adresse>` aus. Kommt eine Antwort, speichere das Ziel noch einmal. Kommt keine, stimmt die Adresse nicht oder eine Firewall sperrt sie. Bei einem Knoten, der seine Sicherungen selbst behält, öffne den Port in seiner Firewall.
- **Du hast einen Knoten freigegeben und willst ihn zurück:** Füge ihn mit **Hinzufügen** wieder hinzu. Ein Knoten aus einer Compose-Datei braucht einen leeren Ordner `config` und weder `MODE` noch `NODE_HOME`.

Ein Knoten aus einer Compose-Datei schreibt den Grund in sein Log (`docker logs bombvault-node`):

| Logzeile | Was du tust |
|---|---|
| `node mode, waiting for home` | Er läuft. Prüfe, ob der Server das Relay erreicht. |
| `NODE_HOME is not set` | Trage `APP_KEY` und `NODE_HOME` wieder ein. [Die API](api-nodes.md) gibt sie zurück. |
| `NODE_HOME does not belong to this APP_KEY` | Nimm beide Werte vom selben Knoten. |
| `this node belongs to the home ...` | Gib ihn beim anderen Zuhause frei, oder starte mit einem leeren Ordner `config`. |
| `MODE=... is neither full nor node` | Setze `MODE: node`. |

## Geht immer noch nicht? {#still-stuck}

1. Öffne **Einstellungen > Info > Hilfe** und klicke auf **Fehlerbericht**. Dafür braucht es ein Anmeldepasswort. Passwörter und Schlüssel werden aus der Datei entfernt.
2. Frage im [Unraid-Support-Thread](https://forums.unraid.net/topic/199509-support-junkerderprovinz-bombvault/) oder eröffne ein [GitHub-Issue](https://github.com/junkerderprovinz/bombvault/issues).
