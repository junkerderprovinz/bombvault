# MCP-Tools und Limits

## Tools {#tools}

| Tool | Was es tut |
|---|---|
| `get_health` | Version und was dieser Schlüssel darf |
| `get_status` | Schutz je Bereich und die nächsten Läufe |
| `get_coverage` | Was geschützt ist, was nicht, und warum |
| `list_items` | Jeder Eintrag mit Plan, letzter Sicherung und dem, was eine Sicherung stoppt |
| `list_runs` | Vergangene Läufe |
| `list_restore_points` | Sicherungen eines Eintrags in seinem ersten Repository. Off-site-Kopien fehlen darin. |
| `get_activity` | Was gerade läuft |
| `get_storage_stats` | Größe, Wachstum und freier Platz |
| `get_size_breakdown` | Welche Ordner den Platz belegen |
| `search_files` | Findet Dateien nach Namen. Entfernte Orte nur auf Nachfrage. |
| `list_anomalies`, `get_anomaly` | Funde |
| `start_backup`, `start_domain_backup`, `start_backup_everything` | Starten eine Sicherung. Brauchen **Sicherungen starten erlauben**. |
| `cancel_backup` | Bricht eine Sicherung ab, die dieser Schlüssel gestartet hat |
| `request_restore`, `get_restore_request` | Bitten um eine Wiederherstellung. Brauchen **Wiederherstellungsanfragen erlauben**. |

## Limits {#starting-backups}

| Limit | Wert |
|---|---|
| Gestartete Sicherungen je Schlüssel | 12 pro Stunde |
| Pause zwischen zwei Starts desselben Eintrags | 15 Minuten |
| Starts eines Eintrags | 4 in 24 Stunden |
| Anfragen je Schlüssel | 120 pro Minute |
| Falsche Schlüssel je Adresse | 5 pro Minute |
| Offene Wiederherstellungsanfragen je Schlüssel | 5 |
| Aktive Schlüssel | 10 |

**Aufbewahrungsschutz:** Behältst du nur eine feste Zahl von Sicherungen, kann ein Assistent die letzte, die du oder der Plan gemacht hat, nicht verdrängen. Er muss auf die nächste geplante Sicherung warten. Behältst du nur eine Sicherung, kann er gar nicht sichern.

Auch die [API](api.md) und [Home Assistant](home-assistant.md) zählen für die Limits je Eintrag mit.

## Sicherheit {#security}

- Jede Anfrage braucht einen Schlüssel, auch von `localhost` und ohne Anmeldepasswort.
- BombVault speichert nur einen Fingerabdruck eines Schlüssels.
- Du bekommst eine Benachrichtigung, wenn ein Schlüssel angelegt, geändert oder widerrufen wird.
- Läufe, die ein Assistent gestartet hat, tragen im Log den Namen des Schlüssels.

## Wenn etwas nicht klappt {#troubleshooting}

| Du siehst | Was du tust |
|---|---|
| `404` | Lege einen Schlüssel an, oder prüfe die Adresse. Sie endet auf `/mcp`. |
| `401` | Prüfe den Schlüssel. Verwirft der Proxy `Authorization`, nimm `X-API-Key`. Nach einem geänderten `APP_KEY` nimm **Schlüssel ersetzen**. Mit OAuth melde dich neu an. |
| `403` | Eine Webseite unter einer anderen Adresse hat die Anfrage geschickt. Nimm einen Desktop-Client. |
| `405` bei GET | Normal. Nur `POST` geht. |
| `400` mit `Accept` | Aktualisiere den Client. |
| `400` mit `batch` | Der Client muss eine Nachricht pro Anfrage schicken. |
| `429` | Warte eine Minute. Prüfe, ob der Assistent in einer Schleife hängt. |
| Zertifikatsfehler | Siehe [Zertifikate](mcp-clients.md#tls). |
| `busy` | Eine andere Sicherung läuft. Versuch es später. |
| `cooldown` | Warte 15 Minuten. |
| `rate_limited` | Die 12 Starts dieser Stunde sind aufgebraucht. |
| `retention_guard` | Siehe oben. Selbst starten kannst du sie trotzdem. |
| `not_permitted` | Schalte **Sicherungen starten erlauben** oder **Wiederherstellungsanfragen erlauben** ein. Beim Abbrechen: Ein anderer Schlüssel hat den Lauf gestartet. |
| `not_restorable` | Öffne die Wiederherstellung in BombVault. Die Prüfung dort sagt, warum. |
| `too_many` | Beantworte die offenen Wiederherstellungsanfragen. |
| `domain_off` | Schalte den Bereich unter **Einstellungen > Allgemein** ein. |
| `not_found` | Lege den Eintrag zuerst in BombVault an. |
| Kein Autorisierungsserver gefunden | Schalte OAuth ein, setze ein Passwort und lass `/.well-known/` durch den Proxy. |
| Rücksprungadresse nicht registriert | Entferne den Connector im Client und füge ihn neu hinzu. |

Setze die Variable `MCPGODEBUG` nicht. Ein falscher Wert verhindert, dass BombVault startet.
