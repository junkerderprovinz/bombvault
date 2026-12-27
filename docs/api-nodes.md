# Nodes in the API

These routes look after [nodes](nodes.md). They need a signed-in browser session once a login password is set. API tokens and MCP keys do not work here.

| Route | What it does |
|---|---|
| `GET /api/nodes` | All nodes with state, version, plans, last backup and errors |
| `GET /api/nodes/candidates` | Group members and whether home can take them: `open`, `taken`, `yours` or `standalone` |
| `POST /api/nodes` | Takes a member on: `{"memberId":"<id>"}`, `name` is optional |
| `PUT /api/nodes/{id}/planned` | `{"planned":true}` lets home plan it, `false` gives the plan back |
| `POST /api/nodes/{id}/placement` | Sets where its backups go, see below |
| `PUT /api/nodes/{id}/schedule` | Sets plans: `{"containers":"daily 03:00","files":"off"}` |
| `PUT /api/nodes/{id}/copy-onward` | `{"on":true}` copies its backups off-site with home's |
| `POST /api/nodes/{id}/replace` | Another member takes the place of a lost node: `{"memberId":"<id>"}` |
| `POST /api/nodes/{id}/compose` | The values of a node from a compose file. Others answer `409` with `node-paired-by-phrase`. |
| `DELETE /api/nodes/{id}` | Releases it |
| `GET /api/nodes/routes` | The routes of a node that home may call |
| `GET`, `POST`, `PATCH /api/nodes/{id}/api/{path}` | Calls one of them on the node |
| `PUT /api/receiver/node-address` | Sets **Address for nodes**: `{"url":"https://…","caPem":""}` |

The placements:

```json
{"kind": "receiver"}
{"kind": "location", "location": "<storage location id>", "signIn": "<sign-in id>"}
{"kind": "node", "address": "https://203.0.113.7:8443"}
```

## Call a node {#pass-through}

- `GET /api/nodes/{id}/api/runs?limit=20` returns the node's last 20 runs.
- `POST /api/nodes/{id}/api/containers/nextcloud/backup` backs up its container `nextcloud`.

A request can hold 32 KiB.

| Status | Meaning |
|---|---|
| `403` | The route is not on the list. |
| `409` `node-not-adopted` | The node has not answered yet, or is being released. |
| `502` `node-away` | The node is offline. |
