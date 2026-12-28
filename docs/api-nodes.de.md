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
| `POST /api/nodes/{id}/compose` | Liefert `APP_KEY`, `NODE_HOME` und die übrigen Werte für die Compose-Datei des Knotens. Kam der Knoten über die zwölf Wörter dazu, gibt es keine, und die Antwort ist `409` mit `node-paired-by-phrase`. |
| `DELETE /api/nodes/{id}` | Gibt ihn frei |
| `GET /api/nodes/routes` | Die Routen eines Knotens, die die Heiminstanz aufrufen darf |
| `GET`, `POST`, `PATCH /api/nodes/{id}/api/{path}` | Ruft eine davon auf dem Knoten auf |
| `PUT /api/receiver/node-address` | Setzt die **Adresse für Knoten**: `{"url":"https://…","caPem":""}` |

An `/placement` schickst du eines dieser [Ziele](node-placement.md): den Empfangsserver der Heiminstanz, einen Speicherort oder den Knoten selbst.

```json
{"kind": "receiver"}
{"kind": "location", "location": "<storage location id>", "signIn": "<sign-in id>"}
{"kind": "node", "address": "https://203.0.113.7:8443"}
```

Die IDs der Speicherorte liefert `GET /api/offsite/destinations`, die der Anmeldedaten `GET /api/cloud/creds-sets`.

## Eine Route ausprobieren {#try}

Melde dich im Browser an BombVault an. Eine `GET`-Route öffnest du im selben Browser als Adresse, etwa `https://tower:3443/api/nodes`. Sie zeigt auch die `id` jedes Knotens, die du für `<id>` einsetzt. Für die anderen Routen öffnest du auf der BombVault-Seite mit F12 die Konsole:

```js
await (await fetch("/api/nodes/<id>/schedule", {
  method: "PUT",
  headers: {"Content-Type": "application/json"},
  body: JSON.stringify({containers: "daily 03:00"}),
})).json()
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
