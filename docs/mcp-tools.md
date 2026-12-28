# MCP tools and limits

MCP is how an AI assistant talks to BombVault. How to connect one is under [MCP server](mcp.md).

## Tools {#tools}

| Tool | What it does |
|---|---|
| `get_health` | Version, and what this key may do |
| `get_status` | Protection per section and the next runs |
| `get_coverage` | What is protected, what is not, and why |
| `list_items` | Every entry with plan, last backup and what a backup stops |
| `list_runs` | Past runs |
| `list_restore_points` | Backups of one entry in its first repository. Off-site copies are not listed. |
| `get_activity` | What runs right now |
| `get_storage_stats` | Size, growth and free space |
| `get_size_breakdown` | Which folders take the space |
| `search_files` | Finds files by name. Remote places only when asked. |
| `list_anomalies`, `get_anomaly` | Findings |
| `start_backup`, `start_domain_backup`, `start_backup_everything` | Start a backup. Needs **Allow starting backups**. |
| `cancel_backup` | Cancels a backup this key started |
| `request_restore`, `get_restore_request` | Ask for a restore. Needs **Allow restore requests**. |

## Limits {#starting-backups}

| Limit | Value |
|---|---|
| Started backups per key | 12 an hour |
| Pause between two starts of the same entry | 15 minutes |
| Starts of one entry | 4 in 24 hours |
| Requests per key | 120 a minute |
| Wrong keys per address | 5 a minute |
| Open restore requests per key | 5 |
| Active keys | 10 |

**Retention guard:** if you keep only a fixed number of backups, each new one deletes the oldest. An assistant can never start so many that the last backup made by you or the schedule goes. At that point it has to wait for the next scheduled backup. With only one backup kept, it cannot back up at all.

The [API](api.md) and [Home Assistant](home-assistant.md) count towards the limits per entry too.

## Security {#security}

- Every request needs a key, also from `localhost` and without a login password.
- BombVault stores only a fingerprint of a key.
- You get a notification when a key is created, changed or revoked.
- Runs started by an assistant are marked in the log with the key's name.

## When something does not work {#troubleshooting}

| You see | What to do |
|---|---|
| `404` | Create a key under **Settings > Integrations > Connected clients**. If you have one, check the address in the assistant. It ends in `/mcp`. |
| `401` | Check the key. Behind a [reverse proxy](configuration.md#network) it can get lost on the way. Then enter it in the assistant as `X-API-Key` instead of `Authorization`, see [Any other client](mcp-clients.md#other-clients). After a changed `APP_KEY`, use **Replace key**. With OAuth, sign in again. |
| `403` | The assistant runs as a web page in your browser. BombVault refuses such requests. Use an assistant you install on your computer. |
| `405` on GET | Normal. Only `POST` works. |
| `400` with `Accept` | Update the assistant. |
| `400` with `batch` | Update the assistant. It sends several messages at once, and BombVault takes only one per request. If the error stays, use another one. |
| `429` | Wait a minute. Check whether the assistant is stuck in a loop. |
| Certificate errors | See [Certificates](mcp-clients.md#tls). |
| `busy` | Another backup runs. Try later. |
| `cooldown` | Wait 15 minutes. |
| `rate_limited` | 12 starts this hour are used up. |
| `retention_guard` | See above. You can still start it yourself. |
| `not_permitted` | Switch on **Allow starting backups** or **Allow restore requests**. For a cancel: another key started the run. |
| `not_restorable` | Open the restore in BombVault. The check there says why. |
| `too_many` | Answer the open restore requests. |
| `domain_off` | Switch the section on under **Settings > General**. |
| `not_found` | Add the entry in BombVault first. |
| No authorization server found | Switch on **Sign-in through OAuth** under **Settings > Integrations > MCP server**. Assistants in the cloud then sign in with your password, so set one. Your proxy has to let `/.well-known/` through. See [Assistants in the cloud](mcp-cloud.md#oauth). |
| Return address not registered | Remove the connector in the client and add it again. |

Do not set the variable `MCPGODEBUG`. A wrong value keeps BombVault from starting.
