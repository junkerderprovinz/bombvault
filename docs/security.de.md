# Sicherheit

!!! danger "Wer BombVault kontrolliert, kontrolliert deinen Server"
    Es hat den Docker-Socket und, für VMs, root über SSH. Setze ein [Anmeldepasswort](login.md) und stelle BombVault nicht ins Internet.

## Was du tun solltest {#checklist}

1. Setze ein langes [Anmeldepasswort](login.md).
2. Bewahre das [Recovery-Kit](recovery-kit.md) getrennt vom Server auf.
3. Behalte eine Kopie dort, wo niemand sie löschen kann. Siehe [Löschschutz](delete-protection.md).
4. Für den Zugriff von außen nimm die [Handy-App](android-server.md), ein VPN oder einen Reverse Proxy mit eigener Anmeldung.

Ohne Passwort darf jeder in deinem Netzwerk alles, auch wiederherstellen und löschen.

## Was eine Anmeldung braucht {#sign-in-needed}

Mit gesetztem Passwort brauchst du dafür eine Anmeldung direkt am Server:

- Sicherungen löschen
- das Recovery-Kit, Schlüsselhinterlegungen und neue Wiederherstellungscodes
- Exporte des Flash-Sticks oder der Selbstsicherung, und den Fehlerbericht
- Einstellungsdateien mit Zugangsdaten
- Knoten und Rollen für andere Server

Gespeicherte Passwörter werden nie angezeigt. Ein Speicherort liest sich als `rest:https://[redacted]@host/repo`. Soll er auf einen anderen Server zeigen, tippe das Passwort neu ein.

## Handys und Gruppenmitglieder {#phones-and-members}

- **Die zwölf Wörter sind ein Passwort.** Wer sie hat, kann um Aufnahme bitten. Freigeben musst du trotzdem selbst.
- **Ein gekoppeltes Handy** erreicht nur, was die App zeigt. Es kann keine Sicherungen löschen und keine Schlüssel lesen. Siehe [Was ein Handy darf](android-server.md#sign-in).
- **Mitglieder** signieren ihre Anfragen mit einem eigenen Schlüssel. Wurde ein Mitglied neu eingerichtet und wird abgelehnt, klicke in seinen **Details** auf **Schlüssel vergessen**.
- **Ein Mitglied mit BombVault 9.x** kann nicht signieren, also kann sich jeder mit den Wörtern dafür ausgeben. Aktualisiere es.

## Knoten {#nodes}

- **Wird die Heiminstanz übernommen,** kontrolliert der Angreifer alle ihre Knoten.
- **Wird ein Knoten übernommen,** erreicht der Angreifer keine anderen Knoten. Auf einem Empfangsserver lassen sich alte Sicherungen nicht löschen. Der Knoten kann die Platte füllen, gib dem Empfangsserver also genug Platz.

## Wer das Container-Log lesen kann {#log}

Wer es lesen kann, kann [das Passwort zurücksetzen](login.md#forgotten). Dazu zählen Log-Viewer wie Dozzle und jeder Container mit dem Docker-Socket.

## Für Skripte {#scripts}

Anfragen, die etwas ändern, brauchen `Content-Type: application/json`. Ohne das antwortet BombVault mit `415`. Siehe [API](api.md).
