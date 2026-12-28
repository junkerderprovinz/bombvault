# API and integrations

Scripts and dashboards can read how your backups are doing and start one. Restores, deletes and settings stay in the web interface.

## Get a token {#tokens}

1. Open **Settings > Integrations > API tokens** and click **Create token**.
2. Type a name, such as "Uptime Kuma".
3. Switch on **Allow starting backups** if it should start some.
4. Click **Create token** again and copy the token. It shows only once.

![The API tokens card with two tokens, one of them allowed to start backups.](assets/screenshots/integrations/api-tokens-dark.png#only-dark)
![The API tokens card with two tokens, one of them allowed to start backups.](assets/screenshots/integrations/api-tokens-light.png#only-light)

Every request needs a token, even without a login password. After you restore BombVault's settings, none of the old tokens work.

## Try it {#examples}

Type the commands into a terminal. First replace `$BOMBVAULT_TOKEN` with your token and `tower` with the name or IP of your server.

```sh
# How are the backups doing?
curl -s -H "Authorization: Bearer $BOMBVAULT_TOKEN" https://tower:3443/api/v1/status

# Back up one container.
curl -s -X POST -H "Authorization: Bearer $BOMBVAULT_TOKEN" \
  -H "Content-Type: application/json" -d '{"domain":"containers","item":"plex"}' \
  https://tower:3443/api/v1/backups
```

If BombVault still uses the certificate it issued itself, add `--cacert bombvault-cert.pem`. To get the file, open BombVault at the same address as in the command and go to **Settings > Integrations > MCP server**. If you see **Add this address to the certificate** there, click that first. **Download certificate** then gives you the file. `X-API-Key: <token>` works in place of `Authorization: Bearer <token>`.

## Routes {#endpoints}

| Route | What it does |
|---|---|
| `GET /api/v1/health` | Version, and what this token may do |
| `GET /api/v1/status` | Protection per section and the next runs |
| `GET /api/v1/activity` | What runs right now |
| `GET /api/v1/items` | Every entry. Filter `domain` |
| `GET /api/v1/runs` | Past runs. Filters `limit`, `domain`, `item`, `status`, `kind`, `since` |
| `GET /api/v1/anomalies` | Findings. Filters `state`, `severity`, `domain`, `limit` |
| `GET /api/v1/anomalies/{id}` | One finding |
| `GET /api/v1/storage/{domain}` | Size, growth and free space |
| `POST /api/v1/backups` | Backs up one entry, or a section with only `domain` |
| `POST /api/v1/backups/everything` | Backs up everything |
| `POST /api/v1/runs/{id}/cancel` | Cancels a backup this token started |

`domain` is one of `containers`, `vms`, `files`, `zfs`, `flash` and `config`. Times are unix seconds. A backup request answers at once, and `activity` shows how it goes.

The full description is at `/api/v1/openapi.json` (OpenAPI 3.1, no token needed). Load it into Postman or Swagger UI.

Routes for nodes are on [Nodes in the API](api-nodes.md).

## Errors and limits {#errors}

Errors look like `{"error": {"code": "...", "message": "..."}}`.

| Status | Codes | Meaning |
|---|---|---|
| 400 | `invalid_argument`, `ambiguous` | A value is missing or wrong. |
| 401 | `no_token`, `invalid_token` | No valid token. |
| 403 | `not_permitted`, `forbidden_origin` | The token may only read, or did not start this run. Or a web page on another address sent the request. |
| 404 | `not_found` | It does not exist. |
| 409 | `busy`, `domain_off`, `nothing_to_back_up`, `not_running` | Something else runs, or there is nothing to do. |
| 415 | | `Content-Type: application/json` is missing. |
| 429 | `throttled`, `rate_limited`, `cooldown`, `retention_guard` | A limit was reached. `Retry-After` says when to try again. |

The [limits](mcp-tools.md#starting-backups) are the same as for MCP: 120 requests a minute and 12 starts an hour per token, and 15 minutes between two starts of an entry.

## Home Assistant {#home-assistant}

BombVault shows up as a device over MQTT. See [Home Assistant](home-assistant.md).

## Prometheus {#metrics}

Prometheus is a program that collects measurements. Switch on **Expose /metrics** under **Settings > Integrations > Services**, and it can fetch status, sizes and times at `/metrics`. To keep others out, make up a password for **Scrape token (optional)** and enter it in Prometheus too. The API tokens from above do not work here.

## Dashboard widget {#dashboard-widget}

Click **Generate token** under **Settings > Integrations > Dashboard widget**. You get an address for Homepage, Heimdall, Organizr or any dashboard that can embed another web page (iframe). The widget shows the live log and nothing else. **Disable** ends it.

## Find BombVault by name {#mdns}

Open `https://bombvault.local:3443`. This works if the container runs on the `br0` or `host` network. On Unraid, edit the container and look at **Network Type** to see which one it uses. On the default `bridge` the name does not work, so use the server's address.

If the name is taken, BombVault uses `bombvault-2.local`. The switch is **Announce on the local network** in the **Services** card.
