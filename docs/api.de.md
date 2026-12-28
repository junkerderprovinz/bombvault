# API und Anbindungen

Skripte und Dashboards können lesen, wie es um deine Sicherungen steht, und eine starten. Wiederherstellen, Löschen und Einstellungen bleiben in der Weboberfläche.

## Ein Token holen {#tokens}

1. Öffne **Einstellungen > Anbindungen > API-Tokens** und klicke auf **Token anlegen**.
2. Gib einen Namen ein, etwa „Uptime Kuma“.
3. Schalte **Sicherungen starten erlauben** ein, wenn es welche starten soll.
4. Klicke noch einmal auf **Token anlegen** und kopiere das Token. Es erscheint nur einmal.

![Die Karte API-Tokens mit zwei Tokens, von denen eines Sicherungen starten darf.](assets/screenshots/integrations/api-tokens-dark.png#only-dark)
![Die Karte API-Tokens mit zwei Tokens, von denen eines Sicherungen starten darf.](assets/screenshots/integrations/api-tokens-light.png#only-light)

Jede Anfrage braucht ein Token, auch ohne Anmeldepasswort. Stellst du die Einstellungen von BombVault wieder her, werden alle Tokens ungültig.

## Probiere es aus {#examples}

Gib die Befehle in einem Terminal ein. Ersetze vorher `$BOMBVAULT_TOKEN` durch dein Token und `tower` durch den Namen oder die IP deines Servers.

```sh
# How are the backups doing?
curl -s -H "Authorization: Bearer $BOMBVAULT_TOKEN" https://tower:3443/api/v1/status

# Back up one container.
curl -s -X POST -H "Authorization: Bearer $BOMBVAULT_TOKEN" \
  -H "Content-Type: application/json" -d '{"domain":"containers","item":"plex"}' \
  https://tower:3443/api/v1/backups
```

Nutzt BombVault noch das Zertifikat, das es selbst ausgestellt hat, hänge `--cacert bombvault-cert.pem` an. Öffne BombVault dafür unter derselben Adresse wie im Befehl und geh zu **Einstellungen > Anbindungen > MCP-Server**. Steht dort **Diese Adresse ins Zertifikat eintragen**, klicke zuerst darauf. **Zertifikat herunterladen** gibt dir dann die Datei. Statt `Authorization: Bearer <token>` geht auch `X-API-Key: <token>`.

## Routen {#endpoints}

| Route | Was sie tut |
|---|---|
| `GET /api/v1/health` | Version und was dieses Token darf |
| `GET /api/v1/status` | Schutz je Bereich und die nächsten Läufe |
| `GET /api/v1/activity` | Was gerade läuft |
| `GET /api/v1/items` | Jeder Eintrag. Filter `domain` |
| `GET /api/v1/runs` | Vergangene Läufe. Filter `limit`, `domain`, `item`, `status`, `kind`, `since` |
| `GET /api/v1/anomalies` | Funde. Filter `state`, `severity`, `domain`, `limit` |
| `GET /api/v1/anomalies/{id}` | Ein Fund |
| `GET /api/v1/storage/{domain}` | Größe, Wachstum und freier Platz |
| `POST /api/v1/backups` | Sichert einen Eintrag, oder mit nur `domain` einen Bereich |
| `POST /api/v1/backups/everything` | Sichert alles |
| `POST /api/v1/runs/{id}/cancel` | Bricht eine Sicherung ab, die dieses Token gestartet hat |

`domain` ist `containers`, `vms`, `files`, `zfs`, `flash` oder `config`. Zeiten sind Unix-Sekunden. Eine Sicherungsanfrage antwortet sofort, und `activity` zeigt, wie es läuft.

Die volle Beschreibung liegt unter `/api/v1/openapi.json` (OpenAPI 3.1, ohne Token). Lade sie in Postman oder Swagger UI.

Die Routen für Knoten stehen unter [Knoten in der API](api-nodes.md).

## Fehler und Limits {#errors}

Fehler sehen so aus: `{"error": {"code": "...", "message": "..."}}`.

| Status | Codes | Bedeutung |
|---|---|---|
| 400 | `invalid_argument`, `ambiguous` | Ein Wert fehlt oder ist falsch. |
| 401 | `no_token`, `invalid_token` | Kein gültiges Token. |
| 403 | `not_permitted`, `forbidden_origin` | Das Token darf nur lesen oder hat diesen Lauf nicht gestartet. Oder eine Webseite unter einer anderen Adresse hat die Anfrage geschickt. |
| 404 | `not_found` | Das gibt es nicht. |
| 409 | `busy`, `domain_off`, `nothing_to_back_up`, `not_running` | Etwas anderes läuft, oder es gibt nichts zu tun. |
| 415 | | `Content-Type: application/json` fehlt. |
| 429 | `throttled`, `rate_limited`, `cooldown`, `retention_guard` | Ein Limit ist erreicht. `Retry-After` sagt, wann du es wieder versuchen kannst. |

Die [Limits](mcp-tools.md#starting-backups) sind dieselben wie bei MCP: je Token 120 Anfragen pro Minute und 12 Starts pro Stunde, und 15 Minuten zwischen zwei Starts eines Eintrags.

## Home Assistant {#home-assistant}

BombVault erscheint über MQTT als Gerät. Siehe [Home Assistant](home-assistant.md).

## Prometheus {#metrics}

Prometheus ist ein Programm, das Messwerte sammelt. Schalte unter **Einstellungen > Anbindungen > Dienste** **/metrics bereitstellen** ein, dann holt es sich unter `/metrics` Status, Größen und Zeiten. Damit das sonst niemand kann, denk dir bei **Scrape-Token (optional)** ein Passwort aus und trage es auch in Prometheus ein. Die API-Tokens von oben gelten hier nicht.

## Dashboard-Widget {#dashboard-widget}

Klicke unter **Einstellungen > Anbindungen > Dashboard-Widget** auf **Token erzeugen**. Du bekommst eine Adresse für Homepage, Heimdall, Organizr oder jedes Dashboard, das eine andere Webseite einbetten kann (iframe). Das Widget zeigt das Live-Log und sonst nichts. **Deaktivieren** beendet es.

## BombVault über seinen Namen finden {#mdns}

Öffne `https://bombvault.local:3443`. Das klappt, wenn der Container im Netzwerk `br0` oder `host` läuft. Welches er nutzt, siehst du in Unraid beim Bearbeiten des Containers unter **Network Type**. Im voreingestellten `bridge` geht der Name nicht, nimm dort die Adresse des Servers.

Ist der Name belegt, nutzt BombVault `bombvault-2.local`. Der Schalter heißt **Im lokalen Netz ankündigen** und liegt in der Karte **Dienste**.
