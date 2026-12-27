# Knoten in der API

Diese Routen kümmern sich um [Knoten](nodes.md). Ist ein Anmeldepasswort gesetzt, brauchen sie eine angemeldete Browser-Sitzung. API-Tokens und MCP-Schlüssel gelten hier nicht.

| Route | Was sie tut |
|---|---|
| `GET /api/nodes` | Alle Knoten mit Zustand, Version, Plänen, letzter Sicherung und Fehlern |
| `GET /api/nodes/candidates` | Gruppenmitglieder und ob die Heiminstanz sie aufnehmen kann: `open`, `taken`, `yours` oder `standalone` |
| `POST /api/nodes` | Nimmt ein Mitglied auf: `{"memberId":"<id>"}`, `name` ist freiwillig |
| `PUT /api/nodes/{id}/planned` | `{"planned":true}` lässt die Heiminstanz planen, `false` gibt den Plan zurück |
| `POST /api/nodes/{id}/placement` | Legt fest, wohin seine Sicherungen gehen, siehe unten |
| `PUT /api/nodes/{id}/schedule` | Setzt Pläne: `{"containers":"daily 03:00","files":"off"}` |
| `PUT /api/nodes/{id}/copy-onward` | `{"on":true}` kopiert seine Sicherungen mit denen der Heiminstanz off-site |
| `POST /api/nodes/{id}/replace` | Ein anderes Mitglied ersetzt einen verlorenen Knoten: `{"memberId":"<id>"}` |
| `POST /api/nodes/{id}/compose` | Die Werte eines Knotens aus einer Compose-Datei. Andere antworten mit `409` und `node-paired-by-phrase`. |
| `DELETE /api/nodes/{id}` | Gibt ihn frei |
| `GET /api/nodes/routes` | Die Routen eines Knotens, die die Heiminstanz aufrufen darf |
| `GET`, `POST`, `PATCH /api/nodes/{id}/api/{path}` | Ruft eine davon auf dem Knoten auf |
| `PUT /api/receiver/node-address` | Setzt die **Adresse für Knoten**: `{"url":"https://…","caPem":""}` |

Die Ziele:

```json
{"kind": "receiver"}
{"kind": "location", "location": "<storage location id>", "signIn": "<sign-in id>"}
{"kind": "node", "address": "https://203.0.113.7:8443"}
```

## Einen Knoten aufrufen {#pass-through}

- `GET /api/nodes/{id}/api/runs?limit=20` liefert die letzten 20 Läufe des Knotens.
- `POST /api/nodes/{id}/api/containers/nextcloud/backup` sichert seinen Container `nextcloud`.

Eine Anfrage fasst 32 KiB.

| Status | Bedeutung |
|---|---|
| `403` | Die Route steht nicht auf der Liste. |
| `409` `node-not-adopted` | Der Knoten hat noch nicht geantwortet oder wird gerade freigegeben. |
| `502` `node-away` | Der Knoten ist offline. |
