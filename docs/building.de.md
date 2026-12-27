# Aus dem Quellcode bauen

BombVault ist eine einzelne statische Go-Datei mit eingebetteter React-Oberfläche. Bau zuerst die Oberfläche:

```bash
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443
```

Ohne gebaute Oberfläche antwortet das Programm mit `500 SPA index not found`.

Die Tests decken Docker, libvirt und Unraid nicht ab. Prüfe vor einem Pull Request die Mounts, restic und die VM-Verbindung auf einem echten Host, mit der Karte **Host-Integration** auf der Übersicht oder mit `GET /api/spike`.
