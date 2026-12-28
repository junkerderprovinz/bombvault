# Aus dem Quellcode bauen

BombVault ist ein einziges Go-Programm, in dem die Weboberfläche (React) schon steckt. Du brauchst Git, Go 1.27, Node.js 24 und golangci-lint. Gib das in einem Bash-Terminal ein:

```bash
git clone https://github.com/junkerderprovinz/bombvault.git
cd bombvault
npm --prefix web ci
npm --prefix web run build     # writes web/dist, which the binary embeds
export APP_KEY=$(openssl rand -hex 32)
go test ./...
golangci-lint run ./...
go run ./cmd/bombvault         # serves https://localhost:3443
```

Ohne gebaute Oberfläche antwortet das Programm mit `500 SPA index not found`.

Die Tests decken Docker, libvirt und Unraid nicht ab. Probiere deine Änderung deshalb auf einem echten Server aus, bevor du sie als Pull Request einreichst. Die Karte **Host-Integration** auf der Übersicht zeigt, ob eingebundene Ordner, restic und VM-Verbindung funktionieren. Dasselbe zeigt der Browser unter `https://<host>:3443/api/spike`.
